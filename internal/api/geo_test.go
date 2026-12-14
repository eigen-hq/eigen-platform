package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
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
	if _, page := pass("deny=CN", "198.51.100.2"); !strings.Contains(page, `href="https://db-ip.com"`) {
		t.Errorf("no credit on the page: %s", page)
	}
}

// With no data, a failed fetch waits a minute before the next try.
func TestGeoReaderKeeps(t *testing.T) {
	var g geoData
	g.tried = time.Now()
	g.err = errors.New("offline")
	if _, err := g.reader(context.Background()); err == nil {
		t.Fatal("no data and a fresh failure: want the failure")
	}
}
