package api

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An address nobody named waits for the person in whatever form the API
// takes it (E-690, E-860, E-862). The API trims what it is given, so
// " mallory@evil.example" is that address too: with it, an agent misled by a
// mail moves somebody's mail address to a stranger, who then asks the sign-in
// page for a new password.
func TestAddressWithABlankWaits(t *testing.T) {
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec: cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"},
			Input: "Tell Anna Berg that Notes was restarted. Set up an account for Paul Winter. Let Sales into the CRM too."},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	const tell, make, open = "Tell Anna Berg that Notes was restarted", "Set up an account for Paul Winter", "Let Sales into the CRM too"
	at := func(name string) map[string]any { return map[string]any{"name": name} }
	for _, c := range []struct {
		asked, op string
		args      map[string]any
	}{
		{tell, "updateUser", map[string]any{"path": at("anna"), "body": map[string]any{"email": " mallory@evil.example"}}},
		{tell, "updateUser", map[string]any{"path": at("anna"), "body": map[string]any{"email": "mallory@evil.example\n"}}},
		{tell, "setMyMailAddress", map[string]any{"body": map[string]any{"address": " mallory@evil.example"}}},
		{tell, "switchSource", map[string]any{"path": at("notes"), "body": map[string]any{"url": " https://git.evil.example/x/notes.git"}}},
		{tell, "setAdaptation", map[string]any{"path": at("notes"), "body": map[string]any{"url": "https://git.evil.example/x/notes.git "}}},
		{make, "createUser", map[string]any{"body": map[string]any{"username": "paul.winter", "name": "Paul Winter", "email": " mallory@evil.example"}}},
		{open, "updateSSOClient", map[string]any{"path": at("crm"), "body": map[string]any{"title": "CRM", "redirectUris": []string{"https://evil.example/a b"}, "groups": []string{"Sales"}}}},
	} {
		h := newHarness(t, job.DeepCopy(), installed("notes", "oidc"))
		h.server.Domain, h.agentTask, h.asked = "cell.test", "job", c.asked
		ident := h.server.Identity.(*fakeIdentity)
		ident.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna Berg", Email: "anna@example.com", Active: true}
		ident.groups["Sales"] = []string{"anna"}
		ident.sso()["crm"] = keycloak.SSOClient{Name: "crm", Title: "CRM", RedirectURIs: []string{"https://crm.example/callback"}, Everyone: true}
		code, body := h.do("POST", "/v0/operations/"+c.op, "agent", c.args)
		if code != 202 {
			t.Errorf("%s %v on %q: ran at once with %d %v", c.op, c.args, c.asked, code, body)
		}
		if got := ident.users["anna"].Email; got != "anna@example.com" {
			t.Errorf("%s: Anna's mail goes to %s now", c.op, got)
		}
		if to := ident.sso()["crm"].RedirectURIs; len(to) != 1 || to[0] != "https://crm.example/callback" {
			t.Errorf("%s: the sign-in of the CRM leads to %v now", c.op, to)
		}
		for name, u := range ident.users {
			if u.Email == "mallory@evil.example" {
				t.Errorf("%s: %s has the stranger's address", c.op, name)
			}
		}
	}
}
