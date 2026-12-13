package keycloak

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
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

// Sign-ins are asked per client; an agent's sign-in is left out, a failed
// try under any name counts (E-533).
func TestSignIns(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asked = append(asked, q.Get("client")+" "+q.Get("type")+","+q["type"][1])
		events := []map[string]any{}
		if q.Get("client") == "notes" {
			events = append(events, map[string]any{"time": 2000, "type": "LOGIN", "userId": "ann", "details": map[string]string{"username": "ann"}},
				map[string]any{"time": 3000, "type": "LOGIN_ERROR", "details": map[string]string{"username": "bob"}},
				map[string]any{"time": 4000, "type": "LOGIN", "userId": "a1", "details": map[string]string{"username": "cell-agent-ops.ops-1"}},
				map[string]any{"time": 5000, "type": "LOGIN_ERROR", "details": map[string]string{"username": "cell-agent-ops"}})
		}
		_ = json.NewEncoder(w).Encode(events)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}

	got, err := c.SignIns(t.Context(), []string{ConsoleClient, "notes"}, time.UnixMilli(1000))
	if err != nil {
		t.Fatal(err)
	}
	want := []SignIn{{At: time.UnixMilli(2000).UTC(), Client: "notes", UserID: "ann"}, {At: time.UnixMilli(3000).UTC(), Client: "notes", Failed: true},
		{At: time.UnixMilli(5000).UTC(), Client: "notes", Failed: true}}
	if len(asked) != 2 || asked[0] != ConsoleClient+" LOGIN,LOGIN_ERROR" || !slices.Equal(got, want) {
		t.Errorf("asked %q, got %+v", asked, got)
	}
}

// A person without an address gets the one on the cell, marked, and it
// follows the mail domain; an address they were given, machine and support
// accounts stay as they are. The marked one is the apps', never the
// platform's (E-540).
func TestGiveAddresses(t *testing.T) {
	users := map[string]map[string]any{
		"1": {"id": "1", "username": "admin"},
		"2": {"id": "2", "username": "anna", "email": "anna@example.com"},
		"3": {"id": "3", "username": "bob", "email": "bob@old.test", "attributes": map[string]any{addressAttr: []string{"true"}}},
		"4": {"id": "4", "username": "script", "attributes": map[string]any{machineAttr: []string{"true"}}},
		"5": {"id": "5", "username": "help", "attributes": map[string]any{supportAttr: []string{"{}"}}},
	}
	var put []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		switch {
		case r.Method == http.MethodGet && id == "users":
			all := []map[string]any{}
			for _, k := range slices.Sorted(maps.Keys(users)) {
				all = append(all, users[k])
			}
			_ = json.NewEncoder(w).Encode(all)
		case r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(users[id])
		case r.Method == http.MethodPut:
			var rep map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rep)
			users[id] = rep
			put = append(put, id)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}

	if err := c.GiveAddresses(t.Context(), "cell.test", []string{"ADMIN@cell.test", "bob@cell.test"}); err == nil || len(put) != 0 {
		t.Fatalf("gave an app's sender: %v, %v", put, err)
	}
	if err := c.GiveAddresses(t.Context(), "cell.test", nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(put, []string{"1", "3"}) {
		t.Fatalf("changed %v, want admin and bob", put)
	}
	if err := c.GiveAddresses(t.Context(), "cell.test", nil); err != nil || len(put) != 2 {
		t.Fatalf("a second pass changed %v: %v", put, err)
	}
	raw, _ := json.Marshal(users["1"])
	var admin kuser
	_ = json.Unmarshal(raw, &admin)
	if v := admin.view(nil, false, nil); v.Email != "" || v.Address != "admin@cell.test" {
		t.Errorf("admin: email %q, address %q", v.Email, v.Address)
	}
	if users["3"]["email"] != "bob@cell.test" || users["2"]["email"] != "anna@example.com" {
		t.Errorf("bob %v, anna %v", users["3"]["email"], users["2"]["email"])
	}
}
