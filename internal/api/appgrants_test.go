package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An app uses another app's tools for people only as an admin grants it
// (E-529): what cannot work is refused with what to do, a manager of the
// app's department takes a grant away but never makes one, and both apps
// show it.
func TestAppToolsGrant(t *testing.T) {
	invoice := installed("invoice", "oidc")
	invoice.Spec.Title, invoice.Spec.Access.Groups = "Invoices", []string{"sales"}
	billing := installed("billing", "oidc")
	billing.Spec.Title, billing.Spec.Access.Groups = "Billing", []string{"sales"}
	crm := installed("crm", "proxy")
	crm.Spec.Title, crm.Spec.MCP, crm.Status.MCPEndpoint = "CRM", &cellv1.MCP{Path: "/mcp"}, "http://crm.app-crm:80/mcp"
	billing.Spec.Access.AppTools = []cellv1.AppTools{{App: "crm", Groups: []string{"sales"}}}
	wiki := installed("wiki", "proxy")
	board := installed("board", "proxy")
	// Its maker named an app of the catalog that is not installed yet.
	desk := installed("desk", "oidc")
	desk.Spec.Access.AppTools = []cellv1.AppTools{{App: "notes"}}
	h := newHarness(t, invoice, billing, crm, wiki, board, desk,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}})
	id := h.server.Identity.(*fakeIdentity)
	id.groups["sales"] = []string{"manager-user"}
	id.structure["sales"] = keycloak.Group{Name: "sales", Kind: keycloak.KindDepartment}

	put := func(app, token string, tools ...map[string]any) (int, any) {
		return h.do("PUT", "/v0/apps/"+app+"/app-tools", token, map[string]any{"appTools": append([]map[string]any{}, tools...)})
	}
	for _, c := range []struct {
		app  string
		tool map[string]any
		code string
	}{
		{"board", map[string]any{"app": "crm"}, "needs-own-sign-in"},
		{"invoice", map[string]any{"app": "invoice"}, "uses-itself"},
		{"invoice", map[string]any{"app": "ghost"}, "no-such-app"},
		{"invoice", map[string]any{"app": "wiki"}, "offers-no-tools"},
		{"invoice", map[string]any{"app": "crm", "groups": []string{"nobody"}}, "no-such-group"},
	} {
		if code, body := put(c.app, "admin", c.tool); code != 400 || field(body, "code") != c.code || len(field(body, "next").([]any)) == 0 {
			t.Errorf("%s uses %v: %d %v", c.app, c.tool, code, body)
		}
	}

	// A grant waits for an admin: a manager of sales may not approve it.
	code, body := put("invoice", "admin", map[string]any{"app": "crm", "groups": []string{"sales"}})
	if code != 202 {
		t.Fatalf("grant: %d %v", code, body)
	}
	if code, body := h.approve(field(body, "name").(string), "manager:sales"); code != 403 {
		t.Errorf("a manager approved a grant: %d %v", code, body)
	}
	// Wider groups wait for an admin too; taking it away a manager approves.
	code, body = put("billing", "admin", map[string]any{"app": "crm"})
	if code != 202 {
		t.Fatalf("widen: %d %v", code, body)
	}
	if code, body := h.approve(field(body, "name").(string), "manager:sales"); code != 403 {
		t.Errorf("a manager approved a wider grant: %d %v", code, body)
	}
	code, body = put("billing", "agent")
	if code != 403 {
		// The harness's agent works on another app's task.
		t.Errorf("an agent outside its app: %d %v", code, body)
	}
	if code, body = put("billing", "admin"); code != 202 || field(body, "approval", "by") != "admin-user" {
		t.Fatalf("take away: %d %v", code, body)
	}

	// Both apps show it, on their pages and on In and out.
	if _, body := h.do("GET", "/v0/apps/billing", "admin", nil); field(nth(field(body, "appTools"), 0), "title") != "CRM" || field(nth(field(body, "appTools"), 0), "tools") != true {
		t.Errorf("billing uses: %v", field(body, "appTools"))
	}
	if _, body := h.do("GET", "/v0/apps/desk", "admin", nil); field(nth(field(body, "appTools"), 0), "here") != false || field(nth(field(body, "appTools"), 0), "title") != "Notes" {
		t.Errorf("desk uses: %v", field(body, "appTools"))
	}
	if _, body := h.do("GET", "/v0/apps/crm", "admin", nil); field(nth(field(body, "usedBy"), 0), "app") != "billing" {
		t.Errorf("crm used by: %v", field(body, "usedBy"))
	}
	code, body = h.do("GET", "/v0/boundary", "auditor", nil)
	if code != 200 {
		t.Fatalf("In and out: %d %v", code, body)
	}
	seen := false
	for _, a := range field(body, "apps").([]any) {
		if field(a, "name") == "crm" {
			seen = field(nth(field(a, "usedBy"), 0), "title") == "Billing"
		}
	}
	if !seen {
		t.Errorf("In and out names no app that uses crm: %v", field(body, "apps"))
	}
}

// What a change grants is an admin's: a new app, groups added or dropped
// to everyone; taking one away or narrowing it is not.
func TestGrantsAppTools(t *testing.T) {
	a := func(tools ...cellv1.AppTools) cellv1.Access { return cellv1.Access{AppTools: tools} }
	sales := cellv1.AppTools{App: "crm", Groups: []string{"sales"}}
	for _, c := range []struct {
		before, after cellv1.Access
		want          string
	}{
		{a(), a(sales), "crm"},
		{a(sales), a(sales), ""},
		{a(sales), a(), ""},
		{a(sales), a(cellv1.AppTools{App: "crm"}), "crm"},
		{a(sales), a(cellv1.AppTools{App: "crm", Groups: []string{"sales", "hr"}}), "crm"},
		{a(cellv1.AppTools{App: "crm", Groups: []string{"sales", "hr"}}), a(sales), ""},
		{a(cellv1.AppTools{App: "crm"}), a(sales), ""},
	} {
		if got := cellv1.GrantsAppTools(c.before, c.after); got != c.want {
			t.Errorf("%v to %v: %q, want %q", c.before.AppTools, c.after.AppTools, got, c.want)
		}
	}
	// A copy reaches no other app's data.
	app := installed("billing", "oidc")
	app.Spec.Access.AppTools = []cellv1.AppTools{sales}
	if spec := app.CopySpec("b1", "-try", "trying"); len(spec.Access.AppTools) != 0 {
		t.Errorf("copy: %v", spec.Access.AppTools)
	}
}
