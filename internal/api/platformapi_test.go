package api

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// An app calls the platform for the person signed in to it (E-445): only
// the operations its manifest names, only those open to assistants, and
// only as an app of the cell with its own login.
func TestAppCallsOnlyWhatItDeclares(t *testing.T) {
	office := installed("office", "oidc")
	office.Spec.Title = "Office"
	office.Spec.Access.PlatformAPI = []string{"listMyApps", "listDeploys"}
	proxied := installed("wiki", "proxy")
	proxied.Spec.Title = "Wiki"
	proxied.Spec.Access.PlatformAPI = []string{"listMyApps"} // the cluster refuses this; the API does too
	closed := installed("payroll", "oidc")
	closed.Spec.Title = "Payroll"
	leaving := installed("leaving", "oidc")
	now := metav1.Now()
	leaving.DeletionTimestamp, leaving.Finalizers = &now, []string{"cell.internal/x"}
	h := newHarness(t, office, proxied, closed, leaving)
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{
		{"admin-user", "office"}: true, {"admin-user", "wiki"}: true, {"admin-user", "leaving"}: true}

	code, body := h.do("GET", "/v0/me/apps", "app:office", nil)
	if code != 200 {
		t.Fatalf("declared operation: %d %v", code, body)
	}
	var titles []string
	for _, a := range body.([]any) {
		titles = append(titles, field(a, "title").(string))
	}
	if strings.Join(titles, ",") != "Office,Wiki" || field(nth(body, 0), "url") != "https://office.cell.localhost" {
		t.Errorf("my apps: %v", body)
	}
	for _, c := range []struct{ token, path, says string }{
		{"app:office", "/v0/apps", "may not call listApps"},                 // not declared
		{"app:office", "/v0/deploys", "open to a person's assistant"},       // declared, not for assistants
		{"app:wiki", "/v0/me/apps", "may not call listMyApps"},              // no login of its own
		{"app:ghost", "/v0/me/apps", "no app of the cell"},                  // no such app
		{"app:payroll", "/v0/me/apps", "names no operation in access.plat"}, // declares none
	} {
		code, body := h.do("GET", c.path, c.token, nil)
		if msg, _ := field(body, "error").(string); code != 403 || !strings.Contains(msg, c.says) {
			t.Errorf("%s %s: %d %v", c.token, c.path, code, body)
		}
	}
	// The person's own sign-ins call it as before.
	if code, body := h.do("GET", "/v0/me/apps", "none", nil); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("a person without access: %d %v", code, body)
	}
	// The admin who approves the app reads what it calls, in the contract's words.
	code, body = h.do("GET", "/v0/apps/office", "admin", nil)
	if code != 200 || field(nth(field(body, "platformApi"), 0), "operation") != "listMyApps" ||
		field(nth(field(body, "platformApi"), 0), "path") != "/v0/me/apps" || !strings.HasPrefix(field(nth(field(body, "platformApi"), 0), "says").(string), "The apps the caller may open") {
		t.Errorf("app view: %d %v", code, field(body, "platformApi"))
	}
}

// An install names only operations an app may call, so the admin approves
// a list that works.
func TestInstallRefusesUnknownPlatformOperations(t *testing.T) {
	h := newHarness(t)
	manifest := map[string]any{"version": "1", "source": map[string]any{"image": map[string]any{"repository": "example/office"}},
		"access": map[string]any{"subdomain": "office", "port": 80, "auth": map[string]any{"mode": "oidc", "redirectPaths": []string{"/cb"}},
			"platformApi": []string{"listMyApps", "approveChange"}}}
	code, body := h.do("POST", "/v0/apps", "admin", map[string]any{"name": "office", "manifest": manifest})
	if msg, _ := field(body, "error").(string); code != 400 || !strings.Contains(msg, "approveChange is no operation an app may call") {
		t.Fatalf("install: %d %v", code, body)
	}
	manifest["access"].(map[string]any)["platformApi"] = []string{"listMyApps"}
	code, body = h.do("POST", "/v0/apps", "admin", map[string]any{"name": "office", "manifest": manifest})
	if code != 202 || field(nth(field(body, "platformApi"), 0), "says") == "" {
		t.Fatalf("install: %d %v", code, body)
	}
}
