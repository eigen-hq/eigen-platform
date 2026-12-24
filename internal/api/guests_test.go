package api

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func (f *fakeIdentity) LetIn(_ context.Context, app string, _, _ []string, username string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.guests == nil {
		f.guests = map[string][]string{}
	}
	f.guests[username] = append(f.guests[username], app)
	return nil
}

func (f *fakeIdentity) ShutOut(_ context.Context, app, username string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.guests[username] = slices.DeleteFunc(f.guests[username], func(a string) bool { return a == app })
	return nil
}

func (f *fakeIdentity) GuestApps(_ context.Context, username string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.guests[username]), nil
}

// lena is a tax adviser: from outside, let in to the books.
func guestHarness(t *testing.T, more ...*cellv1.App) *harness {
	t.Helper()
	books, wiki, site, own := installed("books", "oidc"), installed("wiki", "oidc"), installed("site", "none"), installed("own", "oidc")
	books.Spec.Title, own.Spec.Owner = "The Books", "admin-user"
	h := newHarness(t, books, wiki, site, own)
	for _, a := range more {
		if err := h.kube.Create(context.Background(), a); err != nil {
			t.Fatal(err)
		}
	}
	h.server.Actions = &store.Memory{}
	h.server.Identity.(*fakeIdentity).groups[GroupGuests] = nil
	return h
}

func TestGuest(t *testing.T) {
	h := guestHarness(t)
	ident := h.server.Identity.(*fakeIdentity)
	want := func(method, path, token string, body any, code int, says string) any {
		t.Helper()
		got, answer := h.do(method, path, token, body)
		if got != code || says != "" && !strings.Contains(field(answer, "error").(string)+" "+field(answer, "detail").(string), says) {
			t.Fatalf("%s %s as %s: %d %v, want %d %q", method, path, token, got, answer, code, says)
		}
		return answer
	}
	lena := func(more map[string]any) map[string]any {
		m := map[string]any{"username": "lena.steuer", "name": "Lena Steuer", "email": "lena@steuer.example", "guest": true}
		for k, v := range more {
			m[k] = v
		}
		return m
	}
	none := func(when string) {
		t.Helper()
		if _, there := ident.users["lena.steuer"]; there {
			t.Fatalf("%s made an account all the same", when)
		}
	}

	// What does not go says why, and leaves no account behind.
	want("POST", "/v0/users", "admin", lena(map[string]any{"email": ""}), 400, "mail address is missing")
	want("POST", "/v0/users", "admin", lena(map[string]any{"machine": true}), 400, "program is not from outside")
	want("POST", "/v0/users", "admin", lena(map[string]any{"guest": false, "apps": []string{"books"}}), 400, "Single apps are for people from outside")
	want("POST", "/v0/users", "admin", lena(map[string]any{"groups": []string{GroupViewers}}), 409, "is from outside")
	want("POST", "/v0/users", "admin", lena(map[string]any{"apps": []string{"nope"}}), 404, "no such app")
	want("POST", "/v0/users", "admin", lena(map[string]any{"apps": []string{"site"}}), 409, "needs nobody let in")
	want("POST", "/v0/users", "admin", lena(map[string]any{"apps": []string{"own"}}), 409, "belongs to one person")
	want("POST", "/v0/users", "admin", lena(map[string]any{"until": "2026-11-18T12:00:00Z"}), 400, "That time is over")
	h.server.GuestGate.Store(false)
	want("POST", "/v0/users", "admin", lena(map[string]any{"apps": []string{"books"}}), 503, "Nobody from outside can come in yet")
	h.server.GuestGate.Store(true)
	none("a refused guest")

	made := want("POST", "/v0/users", "admin", lena(map[string]any{"apps": []string{"books"}, "until": "2027-01-31T17:00:00Z"}), 201, "")
	if field(made, "guest") != true || nth(field(made, "apps"), 0) != "books" || !slices.Contains(ident.users["lena.steuer"].Groups, GroupGuests) ||
		field(field(made, "leave"), "at") != "2027-01-31T17:00:00Z" {
		t.Fatalf("the tax adviser: %v", made)
	}

	// Her apps, whole: what is left out closes, and what no one can be let
	// in to stays out.
	want("PUT", "/v0/users/lena.steuer/apps", "viewer", map[string]any{"apps": []string{}}, 403, "")
	want("PUT", "/v0/users/lena.steuer/apps", "admin", map[string]any{}, 400, "No app is chosen")
	want("PUT", "/v0/users/lena.steuer/apps", "admin", map[string]any{"apps": []string{"books", "site"}}, 409, "needs nobody let in")
	if got := want("PUT", "/v0/users/lena.steuer/apps", "admin", map[string]any{"apps": []string{"wiki"}}, 200, ""); !slices.Equal(ident.guests["lena.steuer"], []string{"wiki"}) {
		t.Errorf("her apps: %v %v", got, ident.guests)
	}
	ident.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna Berg", Email: "anna@example.org", Active: true}
	want("PUT", "/v0/users/anna/apps", "admin", map[string]any{"apps": []string{"wiki"}}, 409, "Anna Berg works here")
	want("PUT", "/v0/users/nobody/apps", "admin", map[string]any{"apps": []string{"wiki"}}, 404, "")

	// She sees her apps and her account, and nothing of the company.
	ident.access = map[[2]string]bool{{"lena.steuer", "wiki"}: true}
	apps := want("GET", "/v0/me/apps", "guest:lena.steuer", nil, 200, "")
	if list, _ := apps.([]any); len(list) != 1 || field(nth(apps, 0), "name") != "wiki" {
		t.Errorf("her start page: %v", apps)
	}
	if list, _ := want("GET", "/v0/me/apps?for=books", "guest:lena.steuer", nil, 200, "").([]any); len(list) != 0 {
		t.Errorf("a search shows her an app she is not in: %v", list)
	}
	want("GET", "/v0/whoami", "guest:lena.steuer", nil, 200, "")
	for _, call := range []string{"GET /v0/context", "GET /v0/me/requests", "GET /v0/me/notes", "GET /v0/guide", "GET /v0/apps", "GET /v0/me/devices", "GET /v0/me/assistant"} {
		method, path, _ := strings.Cut(call, " ")
		want(method, path, "guest:lena.steuer", nil, 403, "only for people who work here")
	}

	// Roles and being from outside do not mix.
	ident.groups[GroupViewers] = nil
	want("PATCH", "/v0/groups/"+GroupViewers+"/members", "admin", map[string]any{"add": []string{"lena.steuer"}}, 409, "is from outside")
	want("PATCH", "/v0/groups/"+GroupGuests+"/members", "admin", map[string]any{"add": []string{"admin-user"}}, 409, "part in running the platform")
	// She works here from now on: what she was let in to by name goes.
	want("PATCH", "/v0/groups/"+GroupGuests+"/members", "admin", map[string]any{"remove": []string{"lena.steuer"}}, 200, "")
	if len(ident.guests["lena.steuer"]) != 0 {
		t.Errorf("apps by name of someone who works here: %v", ident.guests)
	}
}

// One plan makes the account, lets them in and mails the invite, and runs at
// once when the person asked for all of it (E-690).
func TestGuestPlan(t *testing.T) {
	h := guestHarness(t)
	ident := h.server.Identity.(*fakeIdentity)
	ident.setMail(keycloak.Mail{Host: "smtp.example.org", Port: 465, TLS: true, From: "cell@example.org", Username: "cell"})
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec: cellv1.TaskSpec{Kind: "ask", Input: "Our tax adviser Lena Steuer, lena@steuer.example, should get into The Books until the end of January, nothing else",
			Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	if err := h.kube.Create(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	h.agentTask, h.asked = "job", job.Spec.Input
	step := func(apps ...string) map[string]any {
		return map[string]any{"summary": "Let the tax adviser in", "steps": []any{map[string]any{"person": map[string]any{"username": "lena.steuer", "name": "Lena Steuer",
			"email": "lena@steuer.example", "invite": true, "guest": true, "apps": apps, "until": "2027-01-31T22:59:00Z"}}}}
	}
	// An app nobody named waits for a yes, and the step says what it is.
	code, body := h.do("POST", "/v0/plans", "agent", step("books", "wiki"))
	if _, there := ident.users["lena.steuer"]; code != 202 || there {
		t.Fatalf("an app nobody named: %d %v", code, body)
	}
	// Without the end they named it goes back to the agent.
	open := step("books")
	delete(nth(open["steps"], 0).(map[string]any)["person"].(map[string]any), "until")
	if code, body = h.do("POST", "/v0/plans", "agent", open); code != 400 || !strings.Contains(field(body, "error").(string), "without an open end") {
		t.Errorf("without the end they named: %d %v", code, body)
	}
	code, body = h.do("POST", "/v0/plans", "agent", step("books"))
	says, _ := field(nth(field(body, "steps"), 0), "says").(string)
	if code != 200 || !slices.Equal(ident.guests["lena.steuer"], []string{"books"}) || ident.users["lena.steuer"].Leave == nil ||
		!strings.Contains(says, "from outside, opens only The Books, until 2027-01-31 22:59 UTC") {
		t.Fatalf("the plan asked for: %d %v %v", code, body, ident.guests)
	}
	// The account is there: a step that would change nothing says so.
	if code, body = h.do("POST", "/v0/plans", "agent", step("wiki")); code != 409 || !strings.Contains(field(body, "error").(string), "already has an account") {
		t.Errorf("a second time: %d %v", code, body)
	}
}

// Someone from outside is not counted among who works here, and an account
// nobody uses any more is still said.
func TestGuestsAreNotStaff(t *testing.T) {
	long := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	u := keycloak.User{Username: "lena", Name: "Lena Steuer", Active: true, Groups: []string{GroupGuests}, Joined: long, LastLogin: &long}
	if worksHere(u) || !canSignIn(u) || len(inside([]keycloak.User{u})) != 0 {
		t.Errorf("someone from outside works here")
	}
	h := guestHarness(t)
	h.server.Identity.(*fakeIdentity).users["lena"] = u
	seen, err := h.server.unusedAccounts(context.Background())
	if err != nil || !slices.ContainsFunc(seen, func(n noticed) bool { return strings.HasPrefix(n.Says, "Lena Steuer from outside has not signed in") }) {
		t.Errorf("an unused account from outside: %v %v", seen, err)
	}
}
