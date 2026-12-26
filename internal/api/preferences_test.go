package api

import (
	"context"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

func (f *fakeIdentity) SetPreferences(_ context.Context, username string, p cell.Preferences) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	u.Preferences = p
	f.users[username] = u
	return u, nil
}

func (f *fakeIdentity) SetCompanies(_ context.Context, username string, l []cell.OtherCompany) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	u.Companies = l
	f.users[username] = u
	return u, nil
}

func (f *fakeIdentity) SetAddress(_ context.Context, username, address string, mailbox bool, next *keycloak.NewAddress) (keycloak.User, error) {
	return f.setAddress(username, next, func(u *keycloak.User) { u.Email, u.Address, u.AtMailbox = address, address, mailbox })
}

func (f *fakeIdentity) SetNewAddress(_ context.Context, username string, next *keycloak.NewAddress) (keycloak.User, error) {
	return f.setAddress(username, next, func(*keycloak.User) {})
}

func (f *fakeIdentity) setAddress(username string, next *keycloak.NewAddress, change func(*keycloak.User)) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	change(&u)
	u.NewAddress = next
	f.users[username] = u
	return u, nil
}

// A person sets how agents answer them and when the platform mails them
// (E-554): the defaults until then; their next task's claim carries their
// length and words; an admin in their quiet hours gets no request mail.
func TestPreferences(t *testing.T) {
	waiting := pendingTask("ask-prefs")
	waiting.Spec.Kind, waiting.Spec.Requester = "ask", cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	h := newHarness(t, waiting)
	code, body := h.do("GET", "/v0/me/preferences", "admin", nil)
	if code != 200 || field(body, "length") != "normal" || field(body, "words") != "plain" || field(body, "quietFrom") != 0.0 ||
		field(body, "quietUntil") != 0.0 || field(body, "emergency") != "mail" || field(body, "warned") != true || field(body, "timeZone") != "UTC" {
		t.Fatalf("defaults: %d %v", code, body)
	}
	set := map[string]any{"length": "short", "words": "technical", "quietFrom": 22, "quietUntil": 6, "emergency": "channels"}
	if code, body := h.do("PUT", "/v0/me/preferences", "admin", set); code != 200 || field(body, "length") != "short" || field(body, "quietUntil") != 6.0 {
		t.Fatalf("set: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/me/preferences", "admin", nil); code != 200 || field(body, "words") != "technical" {
		t.Errorf("read back: %d %v", code, body)
	}
	for _, c := range []struct {
		token string
		body  map[string]any
		code  int
	}{
		{"admin", map[string]any{"length": "tiny", "words": "plain", "quietFrom": 1, "quietUntil": 2, "emergency": "mail"}, 400},
		{"admin", map[string]any{"length": "short", "words": "plain", "quietFrom": 1, "quietUntil": 2, "emergency": "call"}, 400},
		{"admin", map[string]any{"length": "short", "words": "plain", "quietFrom": 24, "quietUntil": 2, "emergency": "mail"}, 400},
		{"assistant", set, 200},
		{"agent", set, 403},
	} {
		if code, body := h.do("PUT", "/v0/me/preferences", c.token, c.body); code != c.code {
			t.Errorf("%s %v: %d %v, want %d", c.token, c.body, code, body, c.code)
		}
	}
	h.agentTask = ""
	if code, body := h.do("POST", "/v0/tasks/ask-prefs/claim", "agent", nil); code != 200 ||
		field(body, "person", "length") != "short" || field(body, "person", "words") != "technical" || field(body, "person", "name") != "admin-user" {
		t.Errorf("claim: %d %v", code, body)
	}

	// The quiet hours, 22 to 6 in the cell's zone, hold a request's mail.
	quiet, err := h.server.quietNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	u := h.server.Identity.(*fakeIdentity).users["admin-user"]
	if quiet(u) { // the harness's noon
		t.Error("quiet at noon")
	}
	u.Preferences.QuietFrom, u.Preferences.QuietUntil = 10, 14
	if !quiet(u) {
		t.Error("not quiet from 10 to 14 at noon")
	}
}
