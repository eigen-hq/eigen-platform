// Package names gives cells an address of their own under a zone we run
// (E-55): a cell registers once and gets <name>-<random>.<zone> with a
// wildcard for its apps, and proves its certificates through TXT records
// the service writes for it. It speaks the acme-dns API at /update, which
// cert-manager's acmeDNS solver uses, so no webhook is needed.
//
// The service keeps no state of its own: a cell's token is an HMAC of its
// label, and the zone says which labels exist and when each cell last told
// its address (E-453).
package names

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// DNS is the zone's record store. Names are relative to the zone; every
// record set belongs to a cell (its label).
type DNS interface {
	// Get returns the values of a record set, nil if there is none.
	Get(ctx context.Context, name, typ string) ([]string, error)
	// Set replaces a record set, creating it for the cell if needed, and
	// returns once the DNS has taken it.
	Set(ctx context.Context, cell, name, typ string, values []string, ttl int) error
	// All returns the values of every record set of a type, by name.
	All(ctx context.Context, typ string) (map[string][]string, error)
	// Delete removes a record set; one that is not there is no error.
	Delete(ctx context.Context, name, typ string) error
}

type Server struct {
	Zone string
	// Keys allow registering a cell; we hand them out.
	Keys []string
	// Secret signs the cells' tokens.
	Secret []byte
	// Blocked are labels taken away for good: their tokens count no more.
	Blocked []string
	DNS     DNS
	Rand    io.Reader
	Now     func() time.Time
	Log     *slog.Logger
	// Ports checks a cell's ports from outside (E-538).
	Ports *Ports

	// ponytail: one lock for all cells (one replica, a few cells); per-cell
	// locks if writes ever queue.
	mu sync.Mutex
}

var (
	nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?$`)
	// A cell's label: its name and a random part.
	labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?-[a-z0-9]{6}$`)
	// A host below a cell's domain, as cert-manager names it ("" is the cell
	// domain itself): one DNS label, like every host of a cell.
	subRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// outsideRe is a full host name, as an outside nameserver has.
	outsideRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// An ACME DNS-01 key authorization digest: base64url SHA-256.
	txtRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

const (
	addressTTL   = 300
	challengeTTL = 60

	// GoneAfter is how long a cell keeps its names without telling its
	// address, which it does once a day: someone else may hold it by now.
	GoneAfter = 30 * 24 * time.Hour
	// quietAfter: no cell told its address for this long, so the service
	// itself was not reachable, which says nothing of the cells.
	quietAfter = 2 * 24 * time.Hour
)

// marker is the name of a label's TXT record that says when its cell last
// told its address. It stays when the names go, so no copy of the zone
// brings them back (internal/controller/namesbackup.go).
func marker(label string) string { return "_cell." + label }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("POST /v0/cells", s.register)
	mux.HandleFunc("PUT /v0/cells/{label}", s.move)
	mux.HandleFunc("POST /update", s.update)
	mux.HandleFunc("GET /v0/address", seen)
	if s.Ports != nil {
		mux.Handle("GET /v0/ports", s.Ports)
	}
	return mux
}

// Token is the secret of a cell's label.
func (s *Server) Token(label string) string {
	m := hmac.New(sha256.New, s.Secret)
	m.Write([]byte(label))
	return hex.EncodeToString(m.Sum(nil))
}

// authorized answers a call without the label's token, or for a label that
// is blocked.
func (s *Server) authorized(w http.ResponseWriter, label, token string) bool {
	if !labelRe.MatchString(label) || !hmac.Equal([]byte(token), []byte(s.Token(label))) {
		fail(w, http.StatusUnauthorized, "wrong token for this cell")
		return false
	}
	if slices.Contains(s.Blocked, label) {
		fail(w, http.StatusForbidden, "this name was taken away from its cell")
		return false
	}
	return true
}

// seen answers the caller's own address, which a cell behind a router does
// not know (E-453). The ingress puts it in X-Real-Ip (E-436).
func seen(w http.ResponseWriter, r *http.Request) {
	ip, err := netip.ParseAddr(r.Header.Get("X-Real-Ip"))
	if err != nil {
		fail(w, http.StatusBadGateway, "the ingress named no address of the caller")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"address": ip.Unmap().String()})
}

type cellRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Address6 is the cell's IPv6 address, empty while it has none
	// (E-435): its names get AAAA records beside their A records.
	Address6 string `json:"address6,omitempty"`
	// Last is the time (At) of the newest answer the caller got: with it,
	// the call does not take the names back from a server that told its
	// address since (E-632). A new server has none, and takes them over.
	Last time.Time `json:"last,omitzero"`
}

type cellResponse struct {
	Label  string `json:"label"`
	Domain string `json:"domain"`
	Token  string `json:"token,omitempty"`
	// At is when the service noted the address, by its own clock.
	At time.Time `json:"at"`
}

// register makes a new label for a cell and points it and its wildcard at
// the cell's addresses.
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !s.knownKey(key) {
		fail(w, http.StatusUnauthorized, "a registration key is needed")
		return
	}
	var req cellRequest
	if !decode(w, r, &req) {
		return
	}
	if !nameRe.MatchString(req.Name) {
		fail(w, http.StatusBadRequest, "name: lowercase letters, digits and inner dashes, at most 30")
		return
	}
	addr, ok := address(req.Address)
	if !ok {
		fail(w, http.StatusBadRequest, "address: an IPv4 address")
		return
	}
	addr6, ok := address6(req.Address6)
	if !ok {
		fail(w, http.StatusBadRequest, "address6: an IPv6 address of the cell, or none")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for range 5 {
		label := req.Name + "-" + s.random(6)
		taken, err := s.DNS.Get(r.Context(), marker(label), "TXT")
		if err != nil {
			s.internal(w, err)
			return
		}
		if taken != nil {
			continue
		}
		at, err := s.tell(r.Context(), label, addr, addr6, []string{label, "*." + label})
		if err != nil {
			s.internal(w, err)
			return
		}
		s.log().Info("registered", "label", label)
		writeJSON(w, http.StatusCreated, cellResponse{Label: label, Domain: label + "." + s.Zone, Token: s.Token(label), At: at})
		return
	}
	fail(w, http.StatusConflict, "no free label found, try again")
}

// move points a cell's names at its addresses now: each cell calls it once
// a day (E-449). A cell without names is one the zone lost or one that was
// silent for long, as only a registered label has a token: it gets them
// again. Two servers hold the token of a cell that moved: the names stay
// with the one that came last (E-632).
func (s *Server) move(w http.ResponseWriter, r *http.Request) {
	label := r.PathValue("label")
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !s.authorized(w, label, token) {
		return
	}
	var req cellRequest
	if !decode(w, r, &req) {
		return
	}
	addr, ok := address(req.Address)
	if !ok {
		fail(w, http.StatusBadRequest, "address: an IPv4 address")
		return
	}
	addr6, ok := address6(req.Address6)
	if !ok {
		fail(w, http.StatusBadRequest, "address6: an IPv6 address of the cell, or none")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.DNS.All(r.Context(), "A")
	if err != nil {
		s.internal(w, err)
		return
	}
	owned := namesOf(all, label)
	if len(owned) == 0 {
		s.log().Info("back in the zone", "label", label)
		owned = []string{label, "*." + label}
	}
	if !req.Last.IsZero() {
		since, err := s.takenOver(r.Context(), label, addr, addr6, req.Last, all[label])
		if err != nil {
			s.internal(w, err)
			return
		}
		if !since.IsZero() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "another server holds this name", "at": since.Format(time.RFC3339)})
			return
		}
	}
	at, err := s.tell(r.Context(), label, addr, addr6, owned)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cellResponse{Label: label, Domain: label + "." + s.Zone, At: at})
}

// takenOver is when another server took the label's names, which point at
// held, over from a caller at addr that was last heard at last; zero while
// they are the caller's.
func (s *Server) takenOver(ctx context.Context, label, addr, addr6 string, last time.Time, held []string) (time.Time, error) {
	if len(held) == 0 {
		return time.Time{}, nil
	}
	held6, err := s.DNS.Get(ctx, label, "AAAA")
	if err != nil {
		return time.Time{}, err
	}
	mark, err := s.DNS.Get(ctx, marker(label), "TXT")
	if err != nil {
		return time.Time{}, err
	}
	at, ok := toldAt(mark)
	if !ok || !at.After(last) || strings.Join(held, "") == addr && strings.Join(held6, "") == addr6 {
		return time.Time{}, nil
	}
	return at, nil
}

// toldAt reads the time in a marker's record set.
func toldAt(values []string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339, strings.Trim(strings.Join(values, ""), `"`))
	return at, err == nil
}

// namesOf are the names in all that belong to a label: itself and every
// name below it.
func namesOf(all map[string][]string, label string) []string {
	var out []string
	for name := range all {
		if name == label || strings.HasSuffix(name, "."+label) {
			out = append(out, name)
		}
	}
	return out
}

// tell points a cell's names at its addresses and then marks it: a marker
// without names says the cell was taken out, not lost.
func (s *Server) tell(ctx context.Context, label, addr, addr6 string, names []string) (time.Time, error) {
	if err := s.point(ctx, label, addr, addr6, names); err != nil {
		return time.Time{}, err
	}
	return s.mark(ctx, label)
}

// mark notes that the label's cell told its address now, and answers when
// that is.
func (s *Server) mark(ctx context.Context, label string) (time.Time, error) {
	at := s.now().UTC().Truncate(time.Second)
	return at, s.DNS.Set(ctx, label, marker(label), "TXT", []string{`"` + at.Format(time.RFC3339) + `"`}, addressTTL)
}

func (s *Server) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// Sweep takes the names of the cells that are gone (silent for GoneAfter)
// and of the blocked ones out of the zone (E-453). A cell that comes back
// after it was gone gets its names again with its next call.
func (s *Server) Sweep(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := map[string]map[string][]string{}
	for _, typ := range []string{"A", "AAAA", "TXT"} {
		all, err := s.DNS.All(ctx, typ)
		if err != nil {
			return err
		}
		records[typ] = all
	}
	told := map[string]time.Time{}
	var newest time.Time
	for name, values := range records["TXT"] {
		label, ok := strings.CutPrefix(name, marker(""))
		at, read := toldAt(values)
		if !ok || !read {
			continue
		}
		if told[label] = at; at.After(newest) {
			newest = at
		}
	}
	now := s.now()
	done := map[string]bool{}
	for name := range records["A"] {
		label := name[strings.LastIndex(name, ".")+1:]
		if done[label] || !labelRe.MatchString(label) {
			continue
		}
		done[label] = true
		at, marked := told[label]
		if !marked {
			// Its time starts now; a blocked label needs the marker too.
			if _, err := s.mark(ctx, label); err != nil {
				return err
			}
			at = now
		}
		blocked := slices.Contains(s.Blocked, label)
		if !blocked && (now.Sub(at) < GoneAfter || now.Sub(newest) > quietAfter) {
			continue
		}
		// The A records last: while one is left, a failed sweep comes back.
		for _, typ := range []string{"TXT", "AAAA", "A"} {
			for _, n := range namesOf(records[typ], label) {
				if n == marker(label) {
					continue
				}
				if err := s.DNS.Delete(ctx, n, typ); err != nil {
					return err
				}
			}
		}
		s.log().Info("names removed", "label", label, "blocked", blocked, "last", at)
	}
	return nil
}

// point sets the cell's address records: A, and AAAA while it has an
// IPv6 address.
func (s *Server) point(ctx context.Context, label, addr, addr6 string, names []string) error {
	for _, name := range names {
		if err := s.DNS.Set(ctx, label, name, "A", []string{addr}, addressTTL); err != nil {
			return err
		}
		if err := s.point6(ctx, label, name, addr6); err != nil {
			return err
		}
	}
	return nil
}

// point6 sets name's AAAA record to addr6, removes it for none.
func (s *Server) point6(ctx context.Context, label, name, addr6 string) error {
	if addr6 == "" {
		return s.DNS.Delete(ctx, name, "AAAA")
	}
	return s.DNS.Set(ctx, label, name, "AAAA", []string{addr6}, addressTTL)
}

// update is the acme-dns call of cert-manager: X-Api-User is the cell's
// label, X-Api-Key its token, subdomain the host below the cell domain.
// Each host of a cell has a certificate of its own, so one challenge per
// record is enough: the newest replaces the one before.
// ponytail: a certificate for a host and its wildcard would need two values
// at once, with their order tracked outside the record set.
func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	label := r.Header.Get("X-Api-User")
	if !s.authorized(w, label, r.Header.Get("X-Api-Key")) {
		return
	}
	var req struct {
		Subdomain string `json:"subdomain"`
		TXT       string `json:"txt"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Subdomain != "" && !subRe.MatchString(req.Subdomain) {
		fail(w, http.StatusBadRequest, "subdomain: a host below the cell domain")
		return
	}
	if !txtRe.MatchString(req.TXT) {
		fail(w, http.StatusBadRequest, "txt: an ACME challenge digest")
		return
	}
	// A challenge reads the cell's address and writes it to its host: a
	// move in between must not leave the host on the old one.
	s.mu.Lock()
	defer s.mu.Unlock()
	name := "_acme-challenge." + label
	if req.Subdomain != "" {
		name = "_acme-challenge." + req.Subdomain + "." + label
		// The challenge record makes the host a node of its own, which the
		// wildcard no longer answers (RFC 4592): it gets its own addresses.
		addr, err := s.DNS.Get(r.Context(), label, "A")
		if err != nil {
			s.internal(w, err)
			return
		}
		if addr == nil {
			fail(w, http.StatusNotFound, "no such cell")
			return
		}
		addr6, err := s.DNS.Get(r.Context(), label, "AAAA")
		if err != nil {
			s.internal(w, err)
			return
		}
		if err := s.DNS.Set(r.Context(), label, req.Subdomain+"."+label, "A", addr, addressTTL); err != nil {
			s.internal(w, err)
			return
		}
		if err := s.point6(r.Context(), label, req.Subdomain+"."+label, strings.Join(addr6, "")); err != nil {
			s.internal(w, err)
			return
		}
	}
	if err := s.DNS.Set(r.Context(), label, name, "TXT", []string{`"` + req.TXT + `"`}, challengeTTL); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"txt": req.TXT})
}

func (s *Server) knownKey(key string) bool {
	for _, k := range s.Keys {
		if k != "" && hmac.Equal([]byte(key), []byte(k)) {
			return true
		}
	}
	return false
}

// random returns n characters of [a-z0-9].
func (s *Server) random(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	src := s.Rand
	if src == nil {
		src = rand.Reader
	}
	if _, err := io.ReadFull(src, b); err != nil {
		panic(fmt.Sprintf("random: %v", err)) // crypto/rand does not fail
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// address accepts an IPv4 address, also a private one: a cell inside a
// company network gets its name, and its certificate through DNS.
func address(s string) (string, bool) {
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is4() || a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() {
		return "", false
	}
	return a.String(), true
}

// address6 accepts the cell's IPv6 address, none included: one of the
// internet's or a company network's own, as address does for IPv4.
func address6(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is6() || a.Is4In6() || a.Zone() != "" || !a.IsGlobalUnicast() {
		return "", false
	}
	return a.String(), true
}

func (s *Server) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	s.log().Error("dns", "error", err)
	fail(w, http.StatusBadGateway, "the DNS did not take the change")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// Nameserver is one of the zone's own DNS servers and its addresses (E-443),
// or, without an address, an outside one that holds a copy of the zone: its
// Name is then its full host name.
type Nameserver struct {
	Name, Addr, Addr6 string
}

// ParseNameservers reads "ns1=IPv4[,IPv6] ns2=..." as bootstrap writes it,
// the machines' current public addresses; a host name alone is an outside
// nameserver.
func ParseNameservers(spec string) ([]Nameserver, error) {
	var out []Nameserver
	for _, f := range strings.Fields(spec) {
		name, addrs, ok := strings.Cut(f, "=")
		if !ok && outsideRe.MatchString(f) {
			out = append(out, Nameserver{Name: f})
			continue
		}
		ip4, ip6, _ := strings.Cut(addrs, ",")
		a4, err4 := netip.ParseAddr(ip4)
		a6, err6 := netip.ParseAddr(ip6)
		if !ok || !subRe.MatchString(name) || err4 != nil || !a4.Is4() || (ip6 != "" && (err6 != nil || !a6.Is6() || a6.Is4In6())) {
			return nil, fmt.Errorf("nameserver %q is neither name=IPv4[,IPv6] nor a host name", f)
		}
		out = append(out, Nameserver{Name: name, Addr: ip4, Addr6: ip6})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no nameserver in %q", spec)
	}
	return out, nil
}

// Nameservers points each nameserver's name at its addresses and makes them
// the zone's NS set, so the records follow the machines at every start. The
// registrar's copy of these addresses (glue) is the zone owner's to set.
func (s *Server) Nameservers(ctx context.Context, ns []Nameserver) error {
	var set []string
	for _, n := range ns {
		if n.Addr == "" {
			set = append(set, n.Name+".")
			continue
		}
		if err := s.point(ctx, n.Name, n.Addr, n.Addr6, []string{n.Name}); err != nil {
			return err
		}
		set = append(set, n.Name+"."+strings.TrimSuffix(s.Zone, ".")+".")
	}
	return s.DNS.Set(ctx, "", "", "NS", set, addressTTL)
}
