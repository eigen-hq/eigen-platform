package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Countries of visitors (E-547): the country an address is registered in,
// from IPtoASN's data (public domain, PDDL 1.0) as the ip-location-db
// project publishes it on GitHub with a checksum per file. The API loads it
// on its first use, so a cell whose rules name no country never fetches it,
// and checks the checksum once a day, fetching the data again only when it
// changed. It needs no account, key or accepted terms.
var (
	geoURL    = "https://github.com/sapics/ip-location-db/releases/download/latest/iptoasn-country.mmdb"
	geoSumURL = "https://github.com/sapics/ip-location-db/releases/download/checksum/iptoasn-country.mmdb.sha256"
)

// geoWait is how long a visitor waits for data that is on its way: the ingress
// asks for every request, and a page that says why beats one that never comes.
var geoWait = 3 * time.Second

// geoData holds the country data once loaded.
type geoData struct {
	mu      sync.Mutex
	db      *maxminddb.Reader
	sum     string    // the data's published SHA-256
	checked time.Time // when the last fetch began
	// loading closes when the fetch under way ends, nil without one.
	loading chan struct{}
	err     error
}

// country is the country (ISO code) the address is registered in, ""
// where the data knows none.
func (s *Server) country(ctx context.Context, addr netip.Addr) (string, error) {
	if s.Country != nil {
		return s.Country(ctx, addr)
	}
	db, err := s.geo.reader(ctx)
	if err != nil {
		return "", err
	}
	var code string
	if err := db.Lookup(addr).DecodePath(&code, "country", "iso_code"); err != nil {
		return "", err
	}
	return code, nil
}

// reader is the country data. It loads beside the visitors, one fetch at a time
// (E-1244): the first ones wait for it, geoWait at most. Then a newer one is
// looked for once a day, and what is there stays in use until one came. With no
// data, a failed fetch is tried again after a minute.
func (g *geoData) reader(ctx context.Context) (*maxminddb.Reader, error) {
	g.mu.Lock()
	again := 24 * time.Hour
	if g.db == nil {
		again = time.Minute
	}
	if now := time.Now(); g.loading == nil && now.Sub(g.checked) >= again {
		g.checked, g.loading = now, make(chan struct{})
		go g.load(g.sum)
	}
	db, loading, err := g.db, g.loading, g.err
	g.mu.Unlock()
	if db != nil || loading == nil {
		return db, err
	}
	select {
	case <-loading:
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.db, g.err
	case <-time.After(geoWait):
		return nil, errors.New("the country data is still on its way")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// load fetches the data if it differs from had.
func (g *geoData) load(had string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, sum, err := fetchGeo(ctx, had)
	g.mu.Lock()
	defer g.mu.Unlock()
	close(g.loading)
	g.loading, g.err = nil, err
	if err == nil && db != nil {
		g.db, g.sum = db, sum
	}
}

// fetchGeo fetches the data when its published checksum differs from had
// (nil when it does not), and refuses it when its bytes do not match.
func fetchGeo(ctx context.Context, had string) (*maxminddb.Reader, string, error) {
	raw, err := fetch(ctx, geoSumURL, 1<<10)
	if err != nil {
		return nil, "", err
	}
	sum, _, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
	if len(sum) != 64 {
		return nil, "", fmt.Errorf("%s: no SHA-256 in %q", geoSumURL, raw)
	}
	if sum == had {
		return nil, sum, nil
	}
	data, err := fetch(ctx, geoURL, 256<<20)
	if err != nil {
		return nil, "", err
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != sum {
		return nil, "", fmt.Errorf("%s: SHA-256 %x, published %s", geoURL, got, sum)
	}
	db, err := maxminddb.OpenBytes(data)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", geoURL, err)
	}
	// A layout the lookup does not read would make every visitor unknown,
	// which passes every deny: refuse data that knows no well-known address.
	var code string
	if err := db.Lookup(netip.MustParseAddr("8.8.8.8")).DecodePath(&code, "country", "iso_code"); err != nil || code == "" {
		return nil, "", fmt.Errorf("%s: no country for 8.8.8.8 (%v): not the layout the cell reads", geoURL, err)
	}
	return db, sum, nil
}

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	return data, nil
}

// geoPass answers the ingress whether a visitor's country passes a route's
// filter (E-547): allow names the countries that pass, deny those that do
// not. The ingress names the connection's own address in X-Forwarded-For;
// the cell's own pass, and a country the data does not know passes a deny
// but no allow, as the rules say.
func (s *Server) geoPass(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	// Only the ingress's forwardAuth asks this, at the cell-api service,
	// where a country rule is in force; it is the one place the country
	// data is needed. A visitor who reached it at a public host (api.,
	// console., start.) would make a cell whose rules name no country
	// fetch the data all the same, against E-547, so answer no one else.
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != strings.TrimPrefix(cell.APIURL, "http://") {
		return &Error{Status: http.StatusNotFound, Code: "not-found", Msg: "There is nothing at this address",
			Detail: "This is the cell's own check at the ingress, not a page to open."}
	}
	q := r.URL.Query()
	codes := func(k string) []string {
		if v := q.Get(k); v != "" {
			return strings.Split(v, ",")
		}
		return nil
	}
	allow, deny := codes("allow"), codes("deny")
	first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ",")
	addr, err := netip.ParseAddr(strings.TrimSpace(first))
	if err != nil || allow == nil && deny == nil {
		return &Error{Status: http.StatusBadRequest, Code: "geo-what", Msg: "Say the visitor and the countries",
			Detail: "The ingress asks with the visitor's address in X-Forwarded-For and allow or deny with country codes."}
	}
	addr = addr.Unmap()
	if slices.ContainsFunc(cellv1.CellRanges, func(p netip.Prefix) bool { return p.Contains(addr) }) {
		w.WriteHeader(http.StatusOK)
		return nil
	}
	c, err := s.country(r.Context(), addr)
	if err != nil {
		s.log().Error("country data", "error", err)
		return &Error{Status: http.StatusServiceUnavailable, Code: "geo-data", Msg: "The cell cannot tell where visitors come from",
			Detail: "Its country data did not load, so the rules by country keep everyone out for now.",
			Next:   []Step{{Text: "Try again in a minute; the cell fetches the data again then."}}}
	}
	if allow != nil && !slices.Contains(allow, c) || slices.Contains(deny, c) {
		return refusedByCountry(w, r)
	}
	w.WriteHeader(http.StatusOK)
	return nil
}

// refusedByCountry is what a visitor reads whom a rule by country keeps
// out.
func refusedByCountry(w http.ResponseWriter, r *http.Request) error {
	const title, text = "Not from where you are", "This page does not take visitors whose internet address is registered in your country. If you should reach it, ask whoever sent you here."
	if strings.Contains(r.Header.Get("Accept"), "application/json") || !strings.Contains(r.Header.Get("Accept"), "text/html") {
		return &Error{Status: http.StatusForbidden, Code: "refused-country", Msg: title, Detail: text}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	return stopped{Title: title, Text: []string{text}}.write(w)
}
