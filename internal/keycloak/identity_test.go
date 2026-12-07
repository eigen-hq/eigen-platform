package keycloak

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// An account that never signed in must not walk the whole LOGIN log, which
// the agents' sign-ins fill: the paged scan stops after a few pages and the
// rest is asked per account.
func TestLastLoginsBoundedByNeverSignedIn(t *testing.T) {
	const pages = 50
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		q := r.URL.Query()
		type ev struct {
			Time   int64  `json:"time"`
			UserID string `json:"userId"`
		}
		events := []ev{}
		switch {
		case q.Get("user") != "":
			// Only the agent ever signed in.
			if q.Get("user") == "agent" {
				events = append(events, ev{Time: 2000, UserID: "agent"})
			}
		default:
			first, _ := strconv.Atoi(q.Get("first"))
			n, _ := strconv.Atoi(q.Get("max"))
			if first/n < pages {
				for i := range n {
					events = append(events, ev{Time: int64(2000 - first - i), UserID: "agent"})
				}
			}
		}
		_ = json.NewEncoder(w).Encode(events)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}

	got, err := c.lastLogins(t.Context(), map[string]bool{"agent": true, "never": true})
	if err != nil {
		t.Fatal(err)
	}
	if requests > 5 {
		t.Errorf("%d requests for one account that never signed in", requests)
	}
	if !got["agent"].Equal(time.UnixMilli(2000).UTC()) {
		t.Errorf("agent: %v", got["agent"])
	}
	if _, ok := got["never"]; ok {
		t.Errorf("never: %v", got["never"])
	}
}
