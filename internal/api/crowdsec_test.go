package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestCaughtDays: a finished day is asked for once, today comes from the
// last 24 hours (E-585).
func TestCaughtDays(t *testing.T) {
	now := time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)
	at := func(days, hour int) csAlert {
		return csAlert{CreatedAt: time.Date(2026, 12, 19-days, hour, 0, 0, 0, time.UTC)}
	}
	var mu sync.Mutex // days are asked for side by side
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/watchers/login" {
			writeJSON(w, http.StatusOK, map[string]any{"token": "t", "expire": time.Now().Add(time.Hour)})
			return
		}
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.Query().Get("since")+" "+r.URL.Query().Get("until"))
		writeJSON(w, http.StatusOK, []csAlert{at(0, 3), at(0, 1), at(1, 23), at(2, 1), at(2, 0), at(3, 23)})
	}))
	defer srv.Close()
	c := &CrowdSec{URL: srv.URL, HTTP: srv.Client()}
	for i := range 2 {
		got, err := c.caughtDays(t.Context(), 3, now, []csAlert{at(0, 3), at(0, 1), at(1, 23)})
		if err != nil || !slices.Equal(got, []int{2, 1, 2}) {
			t.Errorf("time %d: %v, %v", i, got, err)
		}
	}
	// The next day asks only for the one that ended since.
	got, err := c.caughtDays(t.Context(), 3, now.Add(24*time.Hour), nil)
	if err != nil || !slices.Equal(got, []int{1, 2, 0}) {
		t.Errorf("the next day: %v, %v", got, err)
	}
	slices.Sort(asked)
	if !slices.Equal(asked, []string{"1801m 359m", "1801m 359m", "3241m 1799m"}) {
		t.Errorf("asked for %v", asked)
	}
}

// TestDayCount: a day counts only when its answer came whole (E-592).
func TestDayCount(t *testing.T) {
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	for body, want := range map[string]int{"null": 0, "[]": 0, `[{"created_at":"2026-12-18T23:00:00Z","events":[{}]},{"created_at":"2026-12-19T00:00:00Z"}]`: 1,
		`[{"created_at":"2026-12-18T23:00:00Z"}`: -1, `{"message":"no"}`: -1, "": -1} {
		c := dayCount{day: day}
		if err := c.read(strings.NewReader(body)); (err != nil) != (want < 0) || err == nil && c.n != want {
			t.Errorf("%q: %d, %v", body, c.n, err)
		}
	}
}
