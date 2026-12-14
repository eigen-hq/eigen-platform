package api

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Countries of visitors (E-547): DB-IP's free country data (CC BY 4.0),
// loaded on its first use, so a cell whose rules name no country never
// fetches it, and again each month. It needs no account or key.
const (
	geoURL = "https://download.db-ip.com/free/dbip-country-lite-%s.mmdb.gz"
	// geoCredit is the attribution CC BY asks for, where a result shows.
	geoCredit = "IP geolocation by DB-IP (db-ip.com), CC BY 4.0"
	geoLink   = "https://db-ip.com"
)

// geoData holds the country data once loaded.
type geoData struct {
	mu      sync.Mutex
	db      *maxminddb.Reader
	month   string // the data's month, "2006-01"
	tried   time.Time
	loading bool
	err     error
}

// country is the country (ISO code) the address is in, "" where the data
// knows none.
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

// reader is the country data. The first lookup waits for it: this
// month's, or the last until this one comes out in its first days. A newer
// month loads beside the data in use, at most once an hour; with none, a
// failed fetch is tried again after a minute.
func (g *geoData) reader(ctx context.Context) (*maxminddb.Reader, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	month := now.Format("2006-01")
	if g.db != nil {
		if g.month != month && !g.loading && now.Sub(g.tried) >= time.Hour {
			g.loading, g.tried = true, now
			go g.refresh(month)
		}
		return g.db, nil
	}
	if now.Sub(g.tried) < time.Minute {
		return nil, g.err
	}
	g.tried = now
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	for _, m := range []string{month, now.AddDate(0, 0, -now.Day()).Format("2006-01")} {
		db, err := fetchGeo(ctx, fmt.Sprintf(geoURL, m))
		if err == nil {
			g.db, g.month, g.err = db, m, nil
			return db, nil
		}
		g.err = err
	}
	return nil, g.err
}

// refresh loads a newer month beside the data in use.
func (g *geoData) refresh(month string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := fetchGeo(ctx, fmt.Sprintf(geoURL, month))
	g.mu.Lock()
	defer g.mu.Unlock()
	g.loading = false
	if err == nil {
		g.db, g.month = db, month
	}
}

func fetchGeo(ctx context.Context, url string) (*maxminddb.Reader, error) {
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
	z, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	data, err := io.ReadAll(io.LimitReader(z, 256<<20))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	return maxminddb.OpenBytes(data)
}

// geoPass answers the ingress whether a visitor's country passes a route's
// filter (E-547): allow names the countries that pass, deny those that do
// not. The ingress names the connection's own address in X-Forwarded-For;
// the cell's own pass, and a country the data does not know passes a deny
// but no allow, as the rules say.
func (s *Server) geoPass(w http.ResponseWriter, r *http.Request, _ *Caller) error {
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
// out, with the data's credit.
func refusedByCountry(w http.ResponseWriter, r *http.Request) error {
	const title, text = "Not from where you are", "This page does not take visitors from your country. If you should reach it, ask whoever sent you here."
	if strings.Contains(r.Header.Get("Accept"), "application/json") || !strings.Contains(r.Header.Get("Accept"), "text/html") {
		return &Error{Status: http.StatusForbidden, Code: "refused-country", Msg: title, Detail: text + " " + geoCredit + "."}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	return refusedPage.Execute(w, map[string]string{"Title": title, "Text": text, "Credit": geoCredit, "Link": geoLink})
}
