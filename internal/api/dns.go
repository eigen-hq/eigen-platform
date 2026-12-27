package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/dnszone"
)

// The cell's records at the company's own DNS (E-538): the zones it may
// update by RFC 2136 with TSIG, and every record it needs with what it
// does about it.

type dnsView struct {
	Zones []dnsZoneView `json:"zones"`
	// Records are what the cell needs, each asked of its zone's primary now.
	Records []dnszone.Step `json:"records"`
	// SetByCell are the records the cell set, with what they held before.
	SetByCell []dnszone.Managed `json:"setByCell"`
	LastRun   *dnszone.Run      `json:"lastRun,omitempty"`
}

type dnsZoneView struct {
	Zone      string    `json:"zone"`
	Server    string    `json:"server"`
	KeyName   string    `json:"keyName"`
	Algorithm string    `json:"algorithm"`
	Connected time.Time `json:"connected"`
}

type dnsZoneRequest struct {
	Server    string `json:"server"`
	KeyName   string `json:"keyName"`
	Algorithm string `json:"algorithm,omitempty"`
	Secret    string `json:"secret,omitempty"`
}

var dnsAlgorithms = []string{"hmac-sha256", "hmac-sha512", "hmac-sha384", "hmac-sha224", "hmac-sha1"}

// check checks the request but its secret, and fills in the defaults.
func (q *dnsZoneRequest) check() error {
	bad := func(format string, args ...any) error { return errorf(http.StatusBadRequest, format, args...) }
	q.Server = strings.TrimSpace(q.Server)
	host, port, err := net.SplitHostPort(q.Server)
	if err != nil {
		host, port = q.Server, "53"
	}
	if host == "" || !validHost(host) || port == "" {
		return bad("The DNS server is missing or no address | It is the one that takes changes of the domain. | Enter its name, such as ns1.example.com or ns1.example.com:53. | raw: server: %q", q.Server)
	}
	q.Server = net.JoinHostPort(host, port)
	q.KeyName = strings.TrimSuffix(strings.TrimSpace(q.KeyName), ".")
	if q.KeyName == "" || !validHost(q.KeyName) {
		return bad("The name of the key is missing or has a wrong form | The cell signs its changes with a key your DNS knows by name. | Copy the name as your DNS shows it. | raw: keyName: %q", q.KeyName)
	}
	q.Algorithm = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(q.Algorithm), "."))
	if q.Algorithm == "" {
		q.Algorithm = "hmac-sha256"
	}
	if !slices.Contains(dnsAlgorithms, q.Algorithm) {
		return bad("The cell does not know this kind of key | Your DNS shows the kind beside the key. | Choose one of these: %s. | raw: algorithm: %q", strings.Join(dnsAlgorithms, ", "), q.Algorithm)
	}
	if _, err := base64.StdEncoding.DecodeString(q.Secret); err != nil {
		return bad("This key is not complete | It is a long word that often ends in =. | Copy it again from your DNS. | raw: secret: no base64")
	}
	return nil
}

// zoneName is a zone as a person types it: lowercase, no trailing dot.
func zoneName(raw string) (string, error) {
	z, err := mailDomainName(raw)
	if err != nil {
		return "", errorf(http.StatusBadRequest, "This is no domain | It looks like example.com, without https:// and without a path. | Check it for a typo.")
	}
	return z, nil
}

func (s *Server) dnsView(ctx context.Context) (dnsView, error) {
	zones, err := dnszone.LoadZones(ctx, s.Kube)
	if err != nil {
		return dnsView{}, err
	}
	needed, err := dnszone.Needed(ctx, s.Kube)
	if err != nil {
		return dnsView{}, err
	}
	managed, run, err := dnszone.LoadStatus(ctx, s.Kube)
	if err != nil {
		return dnsView{}, err
	}
	at, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	public, err := s.publicDNS(ctx)
	if err != nil {
		return dnsView{}, err
	}
	steps := dnszone.Plan(at, zones, needed, managed)
	dnszone.Look(at, public, steps)
	v := dnsView{Zones: []dnsZoneView{}, Records: steps, SetByCell: managed, LastRun: run}
	if v.SetByCell == nil {
		v.SetByCell = []dnszone.Managed{}
	}
	for _, z := range zones {
		v.Zones = append(v.Zones, dnsZoneView{Zone: z.Zone, Server: z.Server, KeyName: z.KeyName, Algorithm: z.Algorithm, Connected: z.Connected})
	}
	return v, nil
}

func (s *Server) getDNS(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.dnsView(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// setDNSZone lets the cell update a zone with a key, once a signed update
// of a record of its own went through, and sets at once what a person's
// connecting decides: every record missing, and what the cell owns.
func (s *Server) setDNSZone(w http.ResponseWriter, r *http.Request, c *Caller) error {
	zone, err := zoneName(r.PathValue("zone"))
	if err != nil {
		return err
	}
	var q dnsZoneRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	// An agent proposes it (E-202); the person enters the secret.
	if c != nil && c.Role == RoleAgent && q.Secret != "" {
		return errorf(http.StatusBadRequest, "secret: a credential only a person enters; propose without it, the person enters it as they approve")
	}
	if err := q.check(); err != nil {
		return err
	}
	if c != nil && c.Role == RoleAgent {
		raw, err := json.Marshal(dnsZoneProposal{Zone: zone, dnsZoneRequest: q})
		if err != nil {
			return err
		}
		return s.keepProposal(w, r, "setDNSZone", raw, []string{"secret"})
	}
	zones, err := dnszone.LoadZones(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(zones, func(z dnszone.Zone) bool { return z.Zone == zone })
	if q.Secret == "" && i >= 0 && zones[i].KeyName == q.KeyName {
		q.Secret = zones[i].Secret
	}
	if q.Secret == "" {
		return errorf(http.StatusBadRequest, "This key is not complete | It is a long word that often ends in =. | Copy it again from your DNS.")
	}
	z := dnszone.Zone{Zone: zone, Server: q.Server, KeyName: q.KeyName, Algorithm: q.Algorithm, Secret: q.Secret, Connected: s.now()}
	at, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := dnszone.Check(at, z); err != nil {
		why, next := dnszone.Why(z, err)
		return &Error{Status: http.StatusBadGateway, Code: "dns-update-refused", Msg: "The cell cannot update " + zone,
			Detail: why + ".", Next: []Step{{Text: next}, {Text: "Then connect the zone again.", Operation: "setDNSZone"}}, Raw: err.Error()}
	}
	if i >= 0 {
		zones[i] = z
	} else {
		zones = append(zones, z)
	}
	if err := dnszone.SaveZones(r.Context(), s.Kube, zones); err != nil {
		return err
	}
	if _, err := s.applyDNSSteps(r.Context(), func(st dnszone.Step) bool { return st.Auto() || st.State == dnszone.Add }); err != nil {
		return err
	}
	return s.getDNS(w, r, nil)
}

func (s *Server) removeDNSZone(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	zone, err := zoneName(r.PathValue("zone"))
	if err != nil {
		return err
	}
	zones, err := dnszone.LoadZones(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(zones, func(z dnszone.Zone) bool { return z.Zone == zone })
	if i < 0 {
		return &Error{Status: http.StatusNotFound, Code: "dns-zone-unknown", Msg: "The cell has no key for " + zone,
			Next: []Step{{Text: "See the zones it can update.", Operation: "getDNS"}}}
	}
	if err := dnszone.SaveZones(r.Context(), s.Kube, slices.Delete(zones, i, i+1)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type dnsRecordsRequest struct {
	Records []struct {
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"records"`
}

func (q dnsRecordsRequest) check() error {
	if len(q.Records) == 0 || len(q.Records) > 50 {
		return errorf(http.StatusBadRequest, "records: 1 to 50 records, each its type and name as getDNS lists them")
	}
	for _, rec := range q.Records {
		if rec.Type == "" || rec.Name == "" {
			return errorf(http.StatusBadRequest, "records: each needs its type and name as getDNS lists them")
		}
	}
	return nil
}

// setDNSRecords sets the records a person picked, also where they replace
// what someone else set: the cell writes only records it needs, with its
// own values, never one a caller makes up.
func (s *Server) setDNSRecords(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var q dnsRecordsRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if err := q.check(); err != nil {
		return err
	}
	keys := map[string]bool{}
	for _, rec := range q.Records {
		keys[rec.Type+" "+strings.TrimSuffix(strings.ToLower(rec.Name), ".")] = true
	}
	return s.applyDNSAnswer(w, r, func(st dnszone.Step) bool { return keys[st.Key()] }, keys)
}

// applyDNSSteps takes the steps pick chooses and notes them.
func (s *Server) applyDNSSteps(ctx context.Context, pick func(dnszone.Step) bool) ([]dnszone.Step, error) {
	zones, err := dnszone.LoadZones(ctx, s.Kube)
	if err != nil || len(zones) == 0 {
		return nil, err
	}
	needed, err := dnszone.Needed(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	managed, _, err := dnszone.LoadStatus(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	at, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	steps := dnszone.Plan(at, zones, needed, managed)
	done := dnszone.Apply(at, steps, pick)
	return done, dnszone.Remember(ctx, s.Kube, done, nil, s.now())
}

// applyDNSAnswer applies the steps of keys and answers with the view; a
// key that names no record waiting to be set, or a record that failed, is
// an error.
func (s *Server) applyDNSAnswer(w http.ResponseWriter, r *http.Request, pick func(dnszone.Step) bool, keys map[string]bool) error {
	done, err := s.applyDNSSteps(r.Context(), pick)
	if err != nil {
		return err
	}
	var failed []string
	for _, st := range done {
		delete(keys, st.Key())
		if st.Error != "" {
			failed = append(failed, st.Key()+": "+st.Error)
		}
	}
	if len(keys) > 0 {
		return &Error{Status: http.StatusConflict, Code: "dns-record-not-waiting", Msg: "Nothing to set for " + strings.Join(slices.Sorted(maps.Keys(keys)), ", "),
			Detail: "Each record named must be one the cell needs, in a zone it can update, that waits to be added or changed.",
			Next:   []Step{{Text: "See what waits.", Operation: "getDNS"}}}
	}
	if len(failed) > 0 {
		return &Error{Status: http.StatusBadGateway, Code: "dns-update-failed", Msg: fmt.Sprintf("The cell could not set %d of the records", len(failed)),
			Detail: failed[0], Evidence: "/v0/dns", Raw: strings.Join(failed, "\n"),
			Next: []Step{{Text: "Try again.", Operation: "setDNSRecords"}, {Text: "If it stays like this, let the Ops agent look into it."}}}
	}
	return s.getDNS(w, r, nil)
}

// dnsZoneProposal is an agent's setDNSZone, with the zone of its path.
type dnsZoneProposal struct {
	Zone string `json:"zone"`
	dnsZoneRequest
}

// dnsZoneApproval makes the approved proposal, with the secret the person
// entered, setDNSZone's request.
func dnsZoneApproval(_ *Server, r *http.Request, values []byte) (*http.Request, error) {
	var q dnsZoneProposal
	if err := json.Unmarshal(values, &q); err != nil {
		return nil, fmt.Errorf("proposed zone: %w", err)
	}
	return askedWith(r, "zone", q.Zone, q.dnsZoneRequest)
}

func proposeDNSRecords(body []byte) (any, []string, error) {
	var q dnsRecordsRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	return q, nil, q.check()
}

// dnsDone says what an approval of setDNSZone or setDNSRecords did.
func dnsDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var v dnsView
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", fmt.Errorf("reading the DNS answer: %w", err)
	}
	waiting := 0
	for _, st := range v.Records {
		if (st.State == dnszone.Change || st.State == dnszone.Add) && !st.Managed {
			waiting++
		}
	}
	return fmt.Sprintf("done; %d records wait for a person's choice", waiting), nil
}
