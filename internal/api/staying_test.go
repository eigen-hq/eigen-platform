package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Whoever has a role signs in again after a week, however long they stay
// signed in: a token renewed since carries the time they last typed their
// password, so it brings none of their rights back (E-1141). Colleagues
// without one stay, and so does an assistant, which signs in once.
func TestWhoHasARoleSignsInEveryWeek(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.Add(-time.Duration(days) * 24 * time.Hour) }
	type token struct {
		client, scope string
		groups        []string
		signedIn      time.Time
	}
	tokens := map[string]token{
		"admin, 6 days":                {client: keycloak.ConsoleClient, groups: []string{GroupAdmins}, signedIn: ago(6)},
		"admin, a week":                {client: keycloak.ConsoleClient, groups: []string{GroupAdmins}, signedIn: ago(7)},
		"admin, a week, renewed":       {client: keycloak.ConsoleClient, groups: []string{GroupAdmins}, signedIn: ago(7)},
		"auditor, a week":              {client: keycloak.StartClient, groups: []string{GroupAuditors}, signedIn: ago(7)},
		"an app for an admin":          {client: "crm", scope: keycloak.PlatformScope, groups: []string{GroupAdmins}, signedIn: ago(8)},
		"an assistant of an admin":     {client: "cell-assistant-x1", groups: []string{GroupAdmins}, signedIn: ago(300)},
		"nobody's boss, 29 days":       {client: keycloak.StartClient, groups: []string{"staff"}, signedIn: ago(29)},
		"an account without the claim": {client: keycloak.PlatformClient, groups: []string{GroupAgents}},
	}
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k, ok := tokens[r.PostFormValue("token")]
		info := map[string]any{"active": ok, "typ": "Bearer", "sub": "u1", "preferred_username": "jonas", "groups": k.groups, "azp": k.client, "scope": k.scope, "exp": now.Add(time.Hour).Unix(), "aud": keycloak.PlatformClient}
		if !k.signedIn.IsZero() {
			info["auth_time"] = k.signedIn.Unix()
		}
		_ = json.NewEncoder(w).Encode(info)
	}))
	defer identity.Close()
	h := newHarness(t)
	h.server.Now = func() time.Time { return now }
	h.server.Authenticate = (&Tokens{Introspect: identity.URL, ClientIDs: []string{keycloak.PlatformClient, keycloak.ConsoleClient, keycloak.StartClient}, HTTP: identity.Client(), TTL: 30 * time.Second, Now: h.server.Now}).Check
	people := h.server.Identity.(*fakeIdentity)
	for name, wants := range map[string]bool{"admin, 6 days": true, "admin, a week": false, "admin, a week, renewed": false, "auditor, a week": false,
		"an app for an admin": false, "an assistant of an admin": true, "nobody's boss, 29 days": true, "an account without the claim": true} {
		people.stays["jonas"] = []time.Time{ago(8), ago(6)}
		req, err := http.NewRequest("GET", h.srv.URL+"/v0/whoami", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+name)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var said errorBody
		_ = json.NewDecoder(resp.Body).Decode(&said)
		_ = resp.Body.Close()
		asks := resp.Header.Get("WWW-Authenticate")
		if in := resp.StatusCode != http.StatusUnauthorized; in != wants {
			t.Errorf("%s: %d %s", name, resp.StatusCode, said.Error)
		} else if !in && (said.Code != codeSignInAgain || !strings.Contains(asks, "insufficient_user_authentication") || !strings.Contains(asks, `max_age="604800"`)) {
			t.Errorf("%s: %+v, %q", name, said, asks)
		}
		// What asks again is over at the sign-in too, so nothing gets round it.
		if left := people.stays["jonas"]; wants != (len(left) == 2) || !slices.Contains(left, ago(6)) {
			t.Errorf("%s: %v are left", name, left)
		}
	}
}

// A sign-in that opens apps only never asks the API: it ends all the same.
func TestStaysOfWhoHasARoleEnd(t *testing.T) {
	h := newHarness(t)
	now := h.server.now()
	ago := func(days int) time.Time { return now.Add(-time.Duration(days) * 24 * time.Hour) }
	people := h.server.Identity.(*fakeIdentity)
	add := func(u keycloak.User) {
		u.UID = "uid-" + u.Username
		people.users[u.Username], people.stays[u.Username] = u, []time.Time{ago(29), ago(8), ago(6)}
	}
	add(keycloak.User{Username: "anna", Active: true, Groups: []string{GroupAdmins}})
	add(keycloak.User{Username: "mia", Active: true, Groups: []string{GroupManagers}})
	add(keycloak.User{Username: "first", Active: true, Superuser: true})
	add(keycloak.User{Username: "helper", Active: true, Groups: []string{GroupSupport}, Support: &keycloak.SupportGrant{}})
	add(keycloak.User{Username: "lea", Active: true, Groups: []string{"staff"}})
	add(keycloak.User{Username: "guest", Active: true, Groups: []string{GroupGuests}})
	if err := h.server.endStays(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"anna": 1, "mia": 1, "first": 1, "helper": 1, "lea": 3, "guest": 3} {
		if left := people.stays[name]; len(left) != want {
			t.Errorf("%s: %v are left, want %d", name, left, want)
		}
	}
	// Their open pages and apps hear of it, and nobody else's.
	h.server.rights.mu.Lock()
	defer h.server.rights.mu.Unlock()
	for _, name := range []string{"anna", "first"} {
		if h.server.rights.changed[name].IsZero() {
			t.Errorf("%s's checked token counts on", name)
		}
	}
	if !h.server.rights.changed["lea"].IsZero() || !h.server.rights.changed[""].IsZero() {
		t.Error("somebody is asked anew who stays")
	}
}
