package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
