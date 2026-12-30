package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// fakePerson is the person guard of the adapter: admin is a superuser,
// cell-agent-ops a service account.
func (f *fakeIdentity) fakePerson(username string) (keycloak.User, error) {
	switch username {
	case "admin":
		return keycloak.User{}, fmt.Errorf("user %q: %w", username, keycloak.ErrSuperuser)
	case "cell-agent-ops":
		return keycloak.User{}, fmt.Errorf("user %q: %w", username, keycloak.ErrNotPerson)
	}
	u, ok := f.users[username]
	if !ok {
		return u, fmt.Errorf("user %q: %w", username, keycloak.ErrNotFound)
	}
	if u.Superuser {
		return keycloak.User{}, fmt.Errorf("user %q: %w", username, keycloak.ErrSuperuser)
	}
	if u.Machine {
		return keycloak.User{}, fmt.Errorf("user %q: %w", username, keycloak.ErrNotPerson)
	}
	return u, nil
}

func (f *fakeIdentity) CheckPerson(_ context.Context, username string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.fakePerson(username)
	return err
}

func (f *fakeIdentity) UpdateUser(_ context.Context, username string, name, email *string) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	if name != nil {
		if strings.TrimSpace(*name) == "" {
			return u, keycloak.ErrInvalidName
		}
		u.Name = strings.TrimSpace(*name)
	}
	if email != nil {
		u.Email = strings.TrimSpace(*email)
	}
	f.users[username] = u
	return u, nil
}

func (f *fakeIdentity) GiveAddresses(_ context.Context, domain string, taken, _ []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taken = taken
	for name, u := range f.users {
		if !u.Machine && u.Email == "" {
			u.Address = name + "@" + domain
			f.users[name] = u
		}
	}
	return nil
}

func (f *fakeIdentity) setActive(username string, active bool) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	u.Active = active
	f.users[username] = u
	return u, nil
}

func (f *fakeIdentity) LockUser(_ context.Context, username string) (keycloak.User, error) {
	return f.setActive(username, false)
}

func (f *fakeIdentity) UnlockUser(_ context.Context, username string) (keycloak.User, error) {
	u, err := f.setActive(username, true)
	if err == nil {
		f.mu.Lock()
		if u.Removed != nil {
			u.Leave = nil
		}
		u.Removed, u.DropMailbox = nil, false
		f.users[username] = u
		f.mu.Unlock()
	}
	return u, err
}

func (f *fakeIdentity) SetLeave(_ context.Context, username string, l *keycloak.Leave) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	u.Leave = l
	f.users[username] = u
	return u, nil
}

// RemoveLater keeps the first time, as the adapter does.
func (f *fakeIdentity) RemoveLater(_ context.Context, username string, at time.Time, dropMailbox bool) (keycloak.User, error) {
	u, err := f.setActive(username, false)
	if err != nil {
		return u, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if u.Removed == nil {
		u.Removed = &at
	}
	u.DropMailbox = u.DropMailbox || dropMailbox
	f.users[username] = u
	return u, nil
}

func (f *fakeIdentity) EndSessions(_ context.Context, username string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.fakePerson(username)
	if err == nil {
		f.ended = append(f.ended, username)
	}
	return 3, err
}

func (f *fakeIdentity) Sessions(_ context.Context, username string) ([]keycloak.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.fakePerson(username)
	ss := []keycloak.Session{{ID: "laptop", Address: "203.0.113.7", Started: time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), LastSeen: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC), Stays: true, Clients: []string{"broker", keycloak.ConsoleClient, "wiki"}},
		{ID: "phone", Address: "198.51.100.7", Started: time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC), LastSeen: time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), Clients: []string{keycloak.StartClient}}}
	return slices.DeleteFunc(ss, func(s keycloak.Session) bool { return slices.Contains(f.over, s.ID) }), err
}

func (f *fakeIdentity) EndSession(ctx context.Context, username, id string) error {
	ss, err := f.Sessions(ctx, username)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ss, func(s keycloak.Session) bool { return s.ID == id }) {
		return keycloak.ErrNotFound
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.over = append(f.over, id)
	return nil
}

func (f *fakeIdentity) EndStays(_ context.Context, username string, before time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	had := len(f.stays[username])
	f.stays[username] = slices.DeleteFunc(f.stays[username], func(at time.Time) bool { return at.Before(before) })
	return had - len(f.stays[username]), nil
}

func (f *fakeIdentity) ResetSecondFactor(_ context.Context, username string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.fakePerson(username); err != nil {
		return 0, err
	}
	// It clears the factors the person had and says how many; a test that set
	// none keeps the old default of two, so earlier tests read as before.
	if n, ok := f.factors[username]; ok {
		delete(f.factors, username)
		return n, nil
	}
	return 2, nil
}

func (f *fakeIdentity) CredentialsOf(_ context.Context, username string) (keycloak.Credentials, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.fakePerson(username); err != nil {
		return keycloak.Credentials{}, err
	}
	in := keycloak.Credentials{PasswordSet: time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)}
	if at := f.passwordSet[username]; !at.IsZero() {
		in.PasswordSet = at
	}
	for i := range f.factors[username] {
		in.Factors = append(in.Factors, keycloak.Factor{ID: fmt.Sprint("phone-", i), Name: fmt.Sprint("Phone ", i), Added: in.PasswordSet.AddDate(0, i, 0)})
	}
	return in, nil
}

func (f *fakeIdentity) RemoveFactor(_ context.Context, username, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch n := f.factors[username]; {
	case !strings.HasPrefix(id, "phone-"):
		return keycloak.ErrNotFound
	case n == 1:
		return keycloak.ErrLastFactor
	default:
		f.factors[username] = n - 1
	}
	return nil
}

func (f *fakeIdentity) ReplacePassword(_ context.Context, username string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.fakePerson(username); err != nil {
		return err
	}
	f.replaced = append(f.replaced, username)
	return nil
}

func (f *fakeIdentity) SecondFactors(context.Context) (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	// As the identity: a service account signs in with a token, not a factor.
	for name, u := range f.users {
		if !u.Machine {
			out[name] = f.factors[name] > 0
		}
	}
	return out, nil
}

func (f *fakeIdentity) LoginPolicy(context.Context) (keycloak.LoginPolicy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.policyReads++
	return f.policy, nil
}

func (f *fakeIdentity) SetLoginPolicy(_ context.Context, p keycloak.LoginPolicy) (keycloak.LoginPolicy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.policyFails != nil {
		return keycloak.LoginPolicy{}, f.policyFails
	}
	f.policy = p
	return p, nil
}

// The login policy is for admins; both settings are required and the
// length has a floor and a ceiling.
func TestLoginPolicy(t *testing.T) {
	h := newHarness(t)
	for _, caller := range []string{"viewer", "agent"} {
		if code, _ := h.do("GET", "/v0/login-policy", caller, nil); code != 403 {
			t.Errorf("%s reads: %d", caller, code)
		}
		if code, _ := h.do("PUT", "/v0/login-policy", caller, map[string]any{"secondFactorRequired": true, "passwordMinLength": 12}); code != 403 {
			t.Errorf("%s changes: %d", caller, code)
		}
	}
	for _, bad := range []map[string]any{
		{"secondFactorRequired": true},
		{"passwordMinLength": 12},
		{"secondFactorRequired": true, "passwordMinLength": 7},
		{"secondFactorRequired": true, "passwordMinLength": 129},
	} {
		if code, _ := h.do("PUT", "/v0/login-policy", "admin", bad); code != 400 {
			t.Errorf("%v: %d, want 400", bad, code)
		}
	}
	if code, body := h.do("PUT", "/v0/login-policy", "admin", map[string]any{"secondFactorRequired": true, "passwordMinLength": 16}); code != 200 {
		t.Fatalf("change: %d %v", code, body)
	}
	code, body := h.do("GET", "/v0/login-policy", "admin", nil)
	if want := map[string]any{"secondFactorRequired": true, "passwordMinLength": 16.0}; code != 200 || fmt.Sprint(body) != fmt.Sprint(want) {
		t.Fatalf("read back: %d %v", code, body)
	}
}

// The security overview names active admins, people without a second
// factor and accounts unused for 90 days; locked accounts and machine
// accounts are left out of the people findings.
func TestSecurity(t *testing.T) {
	h := newHarness(t)
	for _, u := range []string{"alice", "bob", "carol", "dave"} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": u})
	}
	f := h.server.Identity.(*fakeIdentity)
	delete(f.users, "admin-user") // the harness's requester
	now := h.server.now()
	recent, old := now.Add(-24*time.Hour), now.Add(-100*24*time.Hour)
	f.mu.Lock()
	f.factors = map[string]int{"alice": 1, "dave": 2, "root": 1}
	for name, set := range map[string]func(*keycloak.User){
		"alice": func(u *keycloak.User) { u.Groups, u.Joined, u.LastLogin = []string{GroupAdmins}, old, &recent },
		"bob":   func(u *keycloak.User) { u.Joined, u.LastLogin = old, &old },
		"carol": func(u *keycloak.User) { u.Joined, u.Active = old, false },
		"dave":  func(u *keycloak.User) { u.Joined = recent },
	} {
		u := f.users[name]
		set(&u)
		f.users[name] = u
	}
	f.users["root"] = keycloak.User{Username: "root", Active: true, Superuser: true, Joined: recent}
	f.users["export"] = keycloak.User{Username: "export", Active: true, Machine: true, Groups: []string{GroupAdmins}, Joined: recent}
	f.mu.Unlock()

	if code, _ := h.do("GET", "/v0/security", "viewer", nil); code != 403 {
		t.Errorf("viewer: %d, want 403", code)
	}
	code, body := h.do("GET", "/v0/security", "admin", nil)
	want := map[string]any{"dormantAfterDays": 90.0, "admins": []any{"alice", "root"}, "adminScripts": []any{"export"}, "noSecondFactor": []any{"bob"}, "dormant": []any{"bob"}}
	if code != 200 || fmt.Sprint(body) != fmt.Sprint(want) {
		t.Fatalf("security: %d %v, want %v", code, body, want)
	}
}

// Account help is for admins, never on oneself, and a locked person gets
// no reset link.
func TestAccountHelp(t *testing.T) {
	h := newHarness(t)
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "admin-user", "name": "Admin"})
	for _, a := range []struct{ method, path string }{
		{"POST", "lock"}, {"POST", "unlock"}, {"DELETE", "sessions"}, {"DELETE", "authenticators"},
	} {
		for _, c := range []struct {
			user, caller string
			want         int
		}{
			{"alice", "viewer", 403},
			{"alice", "agent", 403},
			{"admin", "admin", 403},
			{"cell-agent-ops", "admin", 400},
			{"bob", "admin", 404},
		} {
			if code, body := h.do(a.method, "/v0/users/"+c.user+"/"+a.path, c.caller, nil); code != c.want {
				t.Errorf("%s %s of %s: %d %v, want %d", c.caller, a.path, c.user, code, body, c.want)
			}
		}
		if a.path != "unlock" {
			if code, _ := h.do(a.method, "/v0/users/admin-user/"+a.path, "admin", nil); code != 400 {
				t.Errorf("%s on oneself: %d, want 400", a.path, code)
			}
		}
	}
	if code, body := h.do("DELETE", "/v0/users/alice/sessions", "admin", nil); code != 200 || field(body, "ended") != 3.0 {
		t.Errorf("end sessions: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/users/alice/authenticators", "admin", nil); code != 200 || field(body, "removed") != 2.0 {
		t.Errorf("second factor reset: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/users/alice/lock", "admin", nil); code != 200 || field(body, "active") != false {
		t.Fatalf("lock: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/users/alice/invite", "admin", nil); code != 409 {
		t.Errorf("reset link for a locked person: %d %v, want 409", code, body)
	}
	if code, body := h.do("POST", "/v0/users/alice/unlock", "admin", nil); code != 200 || field(body, "active") != true {
		t.Fatalf("unlock: %d %v", code, body)
	}
}

// Who is locked is out with their next call, on every API pod, however short
// ago the identity vouched for their token.
func TestLockedIsOutAtOnce(t *testing.T) {
	h := newHarness(t)
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice"})
	var locked atomic.Bool
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"active": !locked.Load(), "typ": "Bearer", "sub": "uid-alice", "preferred_username": "alice",
			"azp": "cell-assistant-x1", "aud": "cell-platform", "exp": time.Now().Add(time.Hour).Unix()})
	}))
	t.Cleanup(identity.Close)
	pods := []*harness{h, h.pod()}
	for _, p := range pods {
		// Each remembers for itself, here for longer than the test runs.
		tokens, others := &Tokens{Introspect: identity.URL, HTTP: identity.Client(), TTL: time.Hour, Now: p.server.now}, p.server.Authenticate
		p.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
			if token == "alice's assistant" {
				return tokens.Check(ctx, token)
			}
			return others(ctx, token)
		}
		if code, body := p.do("GET", "/v0/whoami", "alice's assistant", nil); code != 200 || field(body, "username") != "alice" {
			t.Fatalf("before: %d %v", code, body)
		}
	}
	locked.Store(true)
	if code, body := h.do("POST", "/v0/users/alice/lock", "admin", nil); code != 200 {
		t.Fatalf("lock: %d %v", code, body)
	}
	for i, p := range pods {
		if code, body := p.do("GET", "/v0/whoami", "alice's assistant", nil); code != 401 {
			t.Errorf("pod %d still lets them in: %d %v", i+1, code, body)
		}
	}
}

// A person's open sign-ins name the apps they opened and the console, not
// the platform's other login clients.
func TestListSessions(t *testing.T) {
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice"})
	for who, want := range map[string]int{"viewer": 403, "admin": 403, "cell-agent-ops": 400, "bob": 404} {
		caller := "admin"
		if who == "viewer" {
			who, caller = "alice", "viewer"
		}
		if code, _ := h.do("GET", "/v0/users/"+who+"/sessions", caller, nil); code != want {
			t.Errorf("%s reads the sign-ins of %s: %d, want %d", caller, who, code, want)
		}
	}
	code, body := h.do("GET", "/v0/users/alice/sessions", "admin", nil)
	want := `[map[address:203.0.113.7 apps:[wiki] console:true lastSeen:2026-12-20T09:00:00Z start:false started:2026-12-20T08:00:00Z stays:true terminal:false] map[address:198.51.100.7 apps:[] console:false lastSeen:2026-12-19T09:00:00Z start:true started:2026-12-19T08:00:00Z stays:false terminal:false]]`
	if code != 200 || fmt.Sprint(body) != want {
		t.Errorf("sessions: %d %v, want %s", code, body, want)
	}
}

func TestUpdateUser(t *testing.T) {
	h := newHarness(t)
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice", "email": "a@example.org"})
	for _, c := range []struct {
		user, caller string
		body         map[string]any
		want         int
	}{
		{"alice", "viewer", map[string]any{"name": "Eve"}, 403},
		{"alice", "agent", map[string]any{"name": "Eve"}, 403},
		{"alice", "admin", map[string]any{}, 400},
		{"alice", "admin", map[string]any{"name": " "}, 400},
		{"alice", "admin", map[string]any{"role": "admin"}, 400},
		{"admin", "admin", map[string]any{"email": "x@example.org"}, 403},
		{"cell-agent-ops", "admin", map[string]any{"name": "Ops"}, 400},
		{"bob", "admin", map[string]any{"name": "Bob"}, 404},
	} {
		if code, body := h.do("PATCH", "/v0/users/"+c.user, c.caller, c.body); code != c.want {
			t.Errorf("%s changes %s with %v: %d %v, want %d", c.caller, c.user, c.body, code, body, c.want)
		}
	}
	code, body := h.do("PATCH", "/v0/users/alice", "admin", map[string]any{"name": "Alice Brown"})
	if code != 200 || field(body, "name") != "Alice Brown" || field(body, "email") != "a@example.org" {
		t.Fatalf("name change: %d %v", code, body)
	}
	code, body = h.do("PATCH", "/v0/users/alice", "admin", map[string]any{"email": ""})
	if code != 200 || field(body, "name") != "Alice Brown" || field(body, "email") != nil {
		t.Fatalf("address taken away: %d %v", code, body)
	}
}
