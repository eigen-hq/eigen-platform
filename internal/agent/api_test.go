package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// A read of something that still starts, such as the search on the web, is
// asked again as the API says (E-943); a change is not, and neither is what
// names no time.
func TestAPIWaitsForWhatStarts(t *testing.T) {
	calls, again := 0, "0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
			return
		}
		if calls++; calls < 3 {
			if again != "" {
				w.Header().Set("Retry-After", again)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	c := &API{URL: srv.URL, TokenURL: srv.URL + "/token", HTTP: srv.Client()}
	for _, want := range []struct {
		method, again string
		code, calls   int
	}{{"GET", "0", 200, 3}, {"POST", "0", 503, 1}, {"GET", "", 503, 1}} {
		calls, again = 0, want.again
		if code, _, err := c.Do(context.Background(), want.method, "/v0/web/search", "", nil); err != nil || code != want.code || calls != want.calls {
			t.Errorf("%s, again after %q: %d after %d calls, %v", want.method, want.again, code, calls, err)
		}
	}
}

// While the API is away, as an update restarts it, a read is asked again, and
// so is a tool call that changes something, under its key, so it runs once
// (E-1055). What the harness itself sends goes out once: its caller knows
// whether to send it again. A tool does not wait long for a read that fails.
// What the API says it did not begin, as while an update is at the cell's
// data, everybody sends again until it is done (E-1580).
func TestAPIAway(t *testing.T) {
	const cutOff, updating = 0, -1
	tool := withCall(context.Background(), 7)
	for name, tc := range map[string]struct {
		ctx         context.Context
		method      string
		fails       []int // what the first calls get, in turn
		code, calls int
	}{
		"a read":              {context.Background(), "GET", []int{cutOff, 503}, 200, 3},
		"a tool's change":     {tool, "POST", []int{cutOff}, 200, 2},
		"the harness's post":  {context.Background(), "POST", []int{cutOff}, 0, 1},
		"a change that fails": {tool, "POST", []int{500}, 500, 1},
		"a tool's read":       {tool, "GET", []int{500, 500, 500, 500}, 500, 3},
		"during an update":    {context.Background(), "POST", []int{updating, updating, updating, updating, updating}, 200, 6},
		"a tool in an update": {tool, "POST", []int{updating, updating, updating, updating, updating}, 200, 6},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var keys []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/token" {
					_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
					return
				}
				mu.Lock()
				defer mu.Unlock()
				keys = append(keys, r.Header.Get(CallHeader))
				if len(keys) > len(tc.fails) {
					return
				}
				switch code := tc.fails[len(keys)-1]; code {
				case cutOff:
				case updating:
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(`{"error":"The platform updates itself right now","code":"updating"}`))
					return
				default:
					w.WriteHeader(code)
					return
				}
				conn, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				_ = conn.Close()
			}))
			defer srv.Close()
			c := &API{URL: srv.URL, TokenURL: srv.URL + "/token", HTTP: srv.Client(), Patience: 5 * time.Second}
			code, _, err := c.Do(tc.ctx, tc.method, "/v0/apps", "a-task", nil)
			mu.Lock()
			defer mu.Unlock()
			if code != tc.code || len(keys) != tc.calls || (err != nil) != (tc.code == 0) || len(slices.Compact(keys)) != 1 {
				t.Errorf("%d after calls with the keys %q, %v; want %d after %d", code, keys, err, tc.code, tc.calls)
			}
			if err != nil && stuck(err).Again == nil {
				t.Errorf("a task does not wait for the platform after %v", err)
			}
		})
	}
	if stuck(&platformError{403, context.Canceled}).Again != nil {
		t.Error("a task waits for a platform that refused it")
	}
}
