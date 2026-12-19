package keycloak

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// TestKnownSignIns: sign-ins are read once, then one call brings the new
// ones for everyone; after too many new ones they are read anew (E-593).
func TestKnownSignIns(t *testing.T) {
	now := time.Now().Truncate(time.Millisecond).UTC()
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	// The identity's log, newest first.
	log := []login{{"LOGIN", ago(time.Hour), "ann", "wiki"}, {"LOGIN", ago(40 * 24 * time.Hour), "bob", "wiki"}}
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		q := r.URL.Query()
		from, _ := strconv.ParseInt(q.Get("dateFrom"), 10, 64)
		most, _ := strconv.Atoi(q.Get("max"))
		out := []login{}
		for _, e := range log {
			if e.Type == q.Get("type") && e.Time >= from && (!q.Has("user") || q.Get("user") == e.UserID) && (!q.Has("client") || q.Get("client") == e.ClientID) && len(out) < most {
				out = append(out, e)
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	people := []kuser{{ID: "ann"}, {ID: "bob"}, {ID: "eve"}}
	check := func(what string, calls int, ann, bob, eve time.Duration, wiki ...string) {
		t.Helper()
		asked.Store(0)
		last, err := c.lastLogins(t.Context(), people)
		if err != nil {
			t.Fatal(err)
		}
		in, err := c.SignedIn(t.Context(), []string{"wiki", "chat"}, now.Add(-30*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for id, d := range map[string]time.Duration{"ann": ann, "bob": bob, "eve": eve} {
			if at, ok := last[id]; ok != (d >= 0) || ok && !at.Equal(now.Add(-d)) {
				t.Errorf("%s: %s last signed in %v", what, id, at)
			}
		}
		slices.Sort(in["wiki"])
		if !slices.Equal(in["wiki"], wiki) || len(in["chat"]) > 0 {
			t.Errorf("%s: signed in %v", what, in)
		}
		if n := int(asked.Load()); n != calls {
			t.Errorf("%s: %d calls, want %d", what, n, calls)
		}
	}
	const never = -1
	// Three people and two apps, and the second question catches up once.
	check("at first", 6, time.Hour, 40*24*time.Hour, never, "ann")
	check("nothing new", 2, time.Hour, 40*24*time.Hour, never, "ann")
	log = slices.Insert(log, 0, login{"LOGIN", ago(time.Minute), "eve", "wiki"}, login{"LOGIN", ago(2 * time.Minute), "ann", "console"})
	check("two more", 2, 2*time.Minute, 40*24*time.Hour, time.Minute, "ann", "eve")
	for i := range logMost {
		log = slices.Insert(log, 0, login{"LOGIN", ago(0), fmt.Sprint("agent-", i), "api"})
	}
	log = slices.Insert(log, 0, login{"LOGIN", ago(0), "bob", "wiki"})
	// Bob is among the new ones; the two others and both apps are asked for.
	check("too many to carry on", 6, 2*time.Minute, 0, time.Minute, "ann", "bob", "eve")
}

// TestAssistantsOfGone: someone removed a moment ago takes nobody else's
// assistants off the list (E-593).
func TestAssistantsOfGone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v any = []any{}
		switch r.URL.Path[len("/admin/realms/cell/"):] {
		case "users/gone/consents":
			w.WriteHeader(http.StatusNotFound)
			return
		case "users/ann/consents":
			v = []map[string]any{{"clientId": AssistantPrefix + "desk", "createdDate": 1000}}
		case "clients":
			v = []map[string]any{{"id": "c", "clientId": AssistantPrefix + "desk", "name": "Desk"}}
		case "users/ann/offline-sessions/c":
			v = []map[string]any{{"lastAccess": 2000}}
		}
		_ = json.NewEncoder(w).Encode(v)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	of, err := c.AssistantsOf(t.Context(), []string{"gone", "ann"})
	if err != nil || len(of[0]) != 0 || len(of[1]) != 1 || of[1][0].Name != "Desk" || of[1][0].LastUsed == nil || !of[1][0].LastUsed.Equal(time.UnixMilli(2000)) {
		t.Errorf("%+v, %v", of, err)
	}
}
