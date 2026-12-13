package api

import (
	"errors"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app takes a reach only where it holds (E-528): the company network's
// limit covers the web alone, and the cell login in front would turn away
// an app's own clients.
func TestReachFits(t *testing.T) {
	app := func(mode string, edit func(*cellv1.Access)) *cellv1.App {
		a := installed("crm", mode)
		edit(&a.Spec.Access)
		return a
	}
	none := func(*cellv1.Access) {}
	for name, c := range map[string]struct {
		app   *cellv1.App
		reach string
		code  string
	}{
		"payroll network":     {app("proxy", none), "network", ""},
		"wiki public":         {app("proxy", none), "anyone", ""},
		"crm network":         {app("oidc", none), "network", ""},
		"ports stay open":     {app("oidc", func(a *cellv1.Access) { a.Ports = []cellv1.Port{{Name: "ssh", Port: 2222}} }), "network", "reach-open-ports"},
		"tcp host stays open": {app("oidc", func(a *cellv1.Access) { a.Hosts = []cellv1.Host{{Name: "turn", Subdomain: "turn-crm", Kind: "tcp"}} }), "network", "reach-open-ports"},
		"clients turned away": {app("oidc", func(a *cellv1.Access) { a.Clients = []cellv1.Client{{Name: "phone"}} }), "signedIn", "reach-clients"},
		"same":                {app("proxy", none), "signedIn", "reach-same"},
		"personal":            {app("proxy", func(*cellv1.Access) {}), "network", "reach-personal"},
		"no web":              {app("none", func(a *cellv1.Access) { a.Subdomain = "" }), "network", "reach-no-web"},
	} {
		if name == "personal" {
			c.app.Spec.Owner = "anna"
		}
		err := reachFits(c.app, c.reach)
		var e *Error
		if got := ""; errors.As(err, &e) {
			got = e.Code
			if got != c.code {
				t.Errorf("%s: %s", name, got)
			}
		} else if c.code != "" {
			t.Errorf("%s: no refusal (%v)", name, err)
		}
	}
}

// Anyone on an app behind the cell login drops its groups in the same
// change: nothing would check them, and they would refuse every later
// update (E-528).
func TestReachDropsGroups(t *testing.T) {
	wiki := installed("wiki", "proxy")
	wiki.Spec.Access.Groups = []string{"staff"}
	h := newHarness(t, wiki)
	code, body := h.do("PUT", "/v0/apps/wiki/reach", "admin", map[string]any{"reach": "anyone"})
	if code != 202 || field(body, "risk") != "high" || field(body, "patch", "access", "reach") != "anyone" {
		t.Fatalf("open the wiki: %d %v", code, body)
	}
	if groups, ok := field(body, "patch", "access").(map[string]any)["groups"]; !ok || groups != nil {
		t.Errorf("groups stay: %v", body)
	}
}
