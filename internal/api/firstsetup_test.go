package api

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

func setupStates(t *testing.T, body any) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, x := range field(body, "steps").([]any) {
		out[field(x, "id").(string)] = field(x, "state").(string)
	}
	return out
}

// A new cell opens with its setup; each step is done once the cell has what
// it asks for, whoever did it, and the setup ends when an admin says so.
func TestSetup(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cellSetup}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.Company}})
	now := time.Now()
	h.server.Now = func() time.Time { return now }
	id := h.server.Identity.(*fakeIdentity)
	u := id.users["admin-user"]
	u.Email = "anna@mueller-bau.de"
	id.users["admin-user"] = u
	// The built-in admin nobody signs in with is no second person.
	id.users["admin"] = keycloak.User{UID: "uid-admin", Username: "admin", Active: true, Superuser: true}

	code, body := h.do("GET", "/v0/setup", "admin", nil)
	if code != 200 || field(body, "fresh") != true {
		t.Fatalf("a new cell: %d %v", code, body)
	}
	for step, state := range setupStates(t, body) {
		if state != setupOpen {
			t.Errorf("%s: %s, want open", step, state)
		}
	}
	if got := field(field(body, "steps").([]any)[0], "suggestion"); got != "Mueller Bau" {
		t.Errorf("suggested name %v", got)
	}
	if code, body = h.do("GET", "/v0/setup", "agent", nil); code != 200 || field(field(body, "steps").([]any)[0], "suggestion") != nil {
		t.Errorf("an agent reads the state without the suggestion: %d %v", code, body)
	}
	if code, _ = h.do("GET", "/v0/setup", "viewer", nil); code != 403 {
		t.Errorf("viewer: %d", code)
	}
	if code, _ = h.do("PATCH", "/v0/setup", "agent", map[string]any{"finished": true}); code != 403 {
		t.Errorf("agent ends the setup: %d", code)
	}

	if code, _ = h.do("PATCH", "/v0/setup", "admin", map[string]any{"step": "backups", "state": "done"}); code != 400 {
		t.Errorf("done by call: %d", code)
	}
	if code, body = h.do("PATCH", "/v0/setup", "admin", map[string]any{"started": true, "step": "backups", "state": "later"}); code != 200 || setupStates(t, body)["backups"] != setupLater {
		t.Fatalf("later: %d %v", code, body)
	}
	h.do("PATCH", "/v0/setup", "admin", map[string]any{"step": "models", "state": "skipped"})
	h.do("PUT", "/v0/company", "admin", map[string]any{"name": "Mueller Bau GmbH"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "ben", "name": "Ben"})
	id.setMail(keycloak.Mail{Host: "smtp.example.org", From: "it@example.org"})
	if err := h.server.Kube.Create(context.Background(), installed("notes", "oidc")); err != nil {
		t.Fatal(err)
	}
	now = now.Add(25 * time.Hour)
	_, body = h.do("GET", "/v0/setup", "admin", nil)
	want := map[string]string{"company": setupDone, "models": setupSkipped, "backups": setupOpen, "mail": setupDone, "apps": setupDone, "people": setupDone}
	for step, state := range setupStates(t, body) {
		if state != want[step] {
			t.Errorf("a day on, %s: %s, want %s", step, state, want[step])
		}
	}
	if field(body, "fresh") != true {
		t.Error("the setup ended with the first app")
	}
	if _, body = h.do("PATCH", "/v0/setup", "admin", map[string]any{"finished": true}); field(body, "fresh") != false {
		t.Errorf("finished: %v", body)
	}
}

// A cell in use that nobody set up this way keeps its own start page.
func TestSetupOfACellInUse(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"))
	if code, body := h.do("GET", "/v0/setup", "admin", nil); code != 200 || field(body, "fresh") != false {
		t.Errorf("%d %v", code, body)
	}
}

func TestCompanyOf(t *testing.T) {
	for email, want := range map[string]string{
		"anna@mueller-bau.de": "Mueller Bau", "a@it.acme.co.uk": "Acme", "a@acme.com": "Acme",
		"a@gmail.com": "", "a@web.de": "", "": "", "admin": "", "a@localhost": "", "a@xn--mller-kva.de": "", "a@.de": "", "a@-.de": "",
	} {
		if got := companyOf(email); got != want {
			t.Errorf("%q: %q, want %q", email, got, want)
		}
	}
	if _, why := cell.CompanyName(companyOf("anna@mueller-bau.de")); why != "" {
		t.Error(why)
	}
}
