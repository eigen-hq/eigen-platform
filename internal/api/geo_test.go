package api

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The ingress asks per visitor whether their country passes a route's
// filter (E-547); the page of who is kept out carries the data's credit.
func TestGeoPass(t *testing.T) {
	s := &Server{Country: func(_ context.Context, a netip.Addr) (string, error) {
		return map[string]string{"198.51.100.1": "DE", "198.51.100.2": "CN"}[a.String()], nil
	}}
	pass := func(query, from string) (int, string) {
		t.Helper()
		r := httptest.NewRequest("GET", "/v0/geo/pass?"+query, nil)
		r.Host = strings.TrimPrefix(cell.APIURL, "http://") // the ingress's forwardAuth caller
		r.Header.Set("X-Forwarded-For", from)
		r.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		if err := s.geoPass(w, r, nil); err != nil {
			var e *Error
			if !errors.As(err, &e) {
				t.Fatal(err)
			}
			return e.Status, e.Code
		}
		return w.Code, w.Body.String()
	}
	for _, c := range []struct {
		query, from string
		want        int
	}{
		{"allow=DE%2CAT", "198.51.100.1", 200},
		{"allow=DE%2CAT", "198.51.100.2", 403},
		{"allow=DE%2CAT", "192.0.2.9", 403}, // a country nobody knows
		{"allow=DE%2CAT", "10.42.0.5", 200}, // the cell's own
		{"deny=CN", "198.51.100.2", 403},
		{"deny=CN", "198.51.100.1", 200},
		{"deny=CN", "192.0.2.9", 200},
		{"deny=CN", "", 400},
		{"", "198.51.100.1", 400},
	} {
		if code, _ := pass(c.query, c.from); code != c.want {
			t.Errorf("%s from %q: %d, want %d", c.query, c.from, code, c.want)
		}
	}
	if _, page := pass("deny=CN", "198.51.100.2"); !strings.Contains(page, "registered in your country") {
		t.Errorf("the page does not say why: %s", page)
	}
}

// Nobody signs in for the country check, so only the ingress gets an answer:
// a visitor who asked it at a public name made a cell without a country rule
// fetch the data (E-547).
func TestOnlyTheIngressAsksForCountries(t *testing.T) {
	looked := 0
	s := &Server{Country: func(context.Context, netip.Addr) (string, error) { looked++; return "US", nil }}
	for host, want := range map[string]int{
		strings.TrimPrefix(cell.APIURL, "http://"): http.StatusForbidden,
		"api.acme.example":                         http.StatusNotFound, "console.acme.example": http.StatusNotFound, "start.acme.example:443": http.StatusNotFound,
	} {
		looked = 0
		r := httptest.NewRequest("GET", "/v0/geo/pass?allow=DE", nil)
		r.Host = host
		r.Header.Set("X-Forwarded-For", "8.8.8.8")
		err := s.geoPass(httptest.NewRecorder(), r, nil)
		var e *Error
		if !errors.As(err, &e) || e.Status != want || looked != map[bool]int{true: 1}[want == http.StatusForbidden] {
			t.Errorf("%s: %v, looked %d times", host, err, looked)
		}
	}
}

// With no data, a failed fetch waits a minute before the next try.
func TestGeoReaderKeeps(t *testing.T) {
	var g geoData
	g.checked = time.Now()
	g.err = errors.New("offline")
	if _, err := g.reader(context.Background()); err == nil {
		t.Fatal("no data and a fresh failure: want the failure")
	}
}

// While the data's host is silent, a visitor reads within a moment that the cell
// cannot tell where they come from, and everyone else's question goes on; with
// data from before, nobody notices (E-547, E-1244).
func TestSilentCountryData(t *testing.T) {
	asked := make(chan struct{}, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-r.Context().Done()
	}))
	defer srv.Close()
	defer srv.CloseClientConnections()
	defer func(url string, wait time.Duration) { geoSumURL, geoWait = url, wait }(geoSumURL, geoWait)
	geoSumURL, geoWait = srv.URL, 100*time.Millisecond
	s := &Server{}
	start := time.Now()
	var visitors sync.WaitGroup
	for range 5 {
		visitors.Go(func() {
			r := httptest.NewRequest("GET", "/v0/geo/pass?allow=DE", nil)
			r.Host = strings.TrimPrefix(cell.APIURL, "http://")
			r.Header.Set("X-Forwarded-For", "198.51.100.1")
			if e := (*Error)(nil); !errors.As(s.geoPass(httptest.NewRecorder(), r, nil), &e) || e.Status != http.StatusServiceUnavailable {
				t.Errorf("without data: %v", e)
			}
		})
	}
	visitors.Wait()
	if took := time.Since(start); took > 5*time.Second || len(asked) != 1 {
		t.Errorf("the visitors waited %s, and the host was asked %d times", took, len(asked))
	}
	old := &maxminddb.Reader{}
	late := geoData{db: old}
	if db, err := late.reader(t.Context()); db != old || err != nil {
		t.Errorf("data from before while a newer one is looked for: %v %v", db, err)
	}
	<-asked
	<-asked // the second look began, too
}

// A daily look that fails takes nothing away: with data from before, nobody
// outside is locked out until the next one (E-1244).
func TestFailedCountryData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "away", http.StatusBadGateway)
	}))
	defer srv.Close()
	defer func(url string) { geoSumURL = url }(geoSumURL)
	geoSumURL = srv.URL
	old := &maxminddb.Reader{}
	g := geoData{db: old}
	if db, err := g.reader(t.Context()); db != old || err != nil {
		t.Fatalf("while it looks: %v %v", db, err)
	}
	g.mu.Lock()
	ends := g.loading
	g.mu.Unlock()
	if ends != nil {
		<-ends
	}
	if db, err := g.reader(t.Context()); db != old || err != nil {
		t.Errorf("after it failed: %v %v", db, err)
	}
}

// The data is taken only when its bytes match the published checksum, and
// fetched again only when that changed.
func TestFetchGeoChecksum(t *testing.T) {
	data := []byte("not the published data")
	sum := sha256.Sum256([]byte("the published data"))
	fetched := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sha256") {
			_, _ = fmt.Fprintf(w, "%x  iptoasn-country.mmdb\n", sum)
			return
		}
		fetched++
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	geoURL, geoSumURL = srv.URL+"/iptoasn-country.mmdb", srv.URL+"/iptoasn-country.mmdb.sha256"
	if _, _, err := fetchGeo(context.Background(), ""); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("bytes that do not match: %v", err)
	}
	db, had, err := fetchGeo(context.Background(), fmt.Sprintf("%x", sum))
	if db != nil || err != nil || had != fmt.Sprintf("%x", sum) || fetched != 1 {
		t.Errorf("unchanged data: %v %q %v, fetched %d", db, had, err, fetched)
	}
}
