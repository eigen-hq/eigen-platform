package controller

import (
	"context"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// edgeRoute is a route of an app's rules as the ingress gets it.
type edgeRoute struct {
	match       string
	priority    int64
	middlewares []string
	namespaces  []string
}

// rulesRoutes are the routes of app's rules, the first to be asked first.
func rulesRoutes(t *testing.T, app *cellv1.App) []edgeRoute {
	t.Helper()
	env := &cellv1.RuleEnv{Places: map[string][]netip.Prefix{"Office": {netip.MustParsePrefix("198.51.100.0/24")}}}
	routes, err := app.Spec.WebRoutes(env, rulePaths(app, cell.UnderAttack{}, false))
	if err != nil {
		t.Fatal(err)
	}
	objs, err := (&AppReconciler{}).ruleObjects(context.Background(), app, routes, []string{app.Name + ".x"}, app.Name, cell.UnderAttack{}, false, proxied(app))
	if err != nil {
		t.Fatal(err)
	}
	var out []edgeRoute
	for _, o := range objs {
		if o.GetObjectKind().GroupVersionKind().Kind != "IngressRoute" {
			continue
		}
		for _, x := range o.(interface{ UnstructuredContent() map[string]any }).UnstructuredContent()["spec"].(map[string]any)["routes"].([]any) {
			m := x.(map[string]any)
			r := edgeRoute{match: m["match"].(string), priority: m["priority"].(int64)}
			mws, _ := m["middlewares"].([]any)
			for _, mw := range mws {
				ns, _ := mw.(map[string]any)["namespace"].(string)
				r.middlewares, r.namespaces = append(r.middlewares, mw.(map[string]any)["name"].(string)), append(r.namespaces, ns)
			}
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b edgeRoute) int { return int(b.priority - a.priority) })
	return out
}

func ruledApp(name, mode string, rules ...cellv1.Rule) *cellv1.App {
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: name, Port: 80, Auth: cellv1.Auth{Mode: mode}}, Rules: rules}}
	app.Name = name
	return app
}

var pathMatchRe = regexp.MustCompile("!?Path(Prefix|Regexp)\\(`([^`]+)`\\)")

// way is what a stranger meets at path: the middlewares of the first route
// that takes them, as the ingress picks it.
func way(routes []edgeRoute, path string) string {
	for _, r := range routes {
		if strings.Contains(r.match, "ClientIP(`198.51.100") {
			continue // the office's
		}
		takes := true
		for _, m := range pathMatchRe.FindAllStringSubmatch(r.match, -1) {
			is := strings.HasPrefix(path, m[2])
			if m[1] == "Regexp" {
				is = regexp.MustCompile(m[2]).MatchString(path)
			}
			takes = takes && is != strings.HasPrefix(m[0], "!")
		}
		if takes {
			return strings.Join(r.middlewares, " ")
		}
	}
	return "none"
}

// A path that asks for something is asked for in each spelling an app may
// read as it, and nobody steps from an open path into it (E-1074). The paths
// are as the ingress sees them: it resolved /a/../b and %61 before.
func TestClosedPathInAnySpelling(t *testing.T) {
	office := []cellv1.Match{{Places: []string{"Office"}}}
	crm := rulesRoutes(t, ruledApp("crm", "oidc",
		cellv1.Rule{Name: "all", Effect: cellv1.RuleAllow},
		cellv1.Rule{Name: "staff", Effect: cellv1.RuleSignIn, Path: "/admin"},
		cellv1.Rule{Name: "office", Effect: cellv1.RuleAllow, Path: "/api/v1/keys", When: office}))
	wiki := rulesRoutes(t, ruledApp("wiki", "oidc",
		cellv1.Rule{Name: "offices", Effect: cellv1.RuleAllow, When: office},
		cellv1.Rule{Name: "public", Effect: cellv1.RuleAllow, Path: "/public"}))
	whole := rulesRoutes(t, ruledApp("code", "oidc", cellv1.Rule{Name: "offices", Effect: cellv1.RuleAllow, When: office}))
	for _, c := range []struct {
		app    []edgeRoute
		path   string
		passes string
	}{
		{crm, "/", ""}, {crm, "/shop/a%2Fb", ""}, {crm, "/api/v4/projects/group%2Fproject", ""}, {crm, "/.well-known/x", ""}, {crm, "/a/...", ""}, {crm, "/v1.2/.", refuseMiddle},
		{crm, "/admin", authMiddle}, {crm, "/admin/users", authMiddle}, {crm, "/Admin", authMiddle}, {crm, "/%2fadmin", authMiddle}, {crm, "/%2Fadmin/x", authMiddle}, {crm, `/\admin`, authMiddle},
		{crm, "/x%2f..%2fadmin", refuseMiddle}, {crm, "/x/..%2Fadmin", refuseMiddle}, {crm, `/x\..\admin`, refuseMiddle}, {crm, "/x/..;/admin", refuseMiddle}, {crm, "/.%2fadmin", refuseMiddle}, {crm, "/x/..", refuseMiddle},
		{crm, "/api/v1/keys", refuseMiddle}, {crm, "/api%2Fv1/keys", refuseMiddle}, {crm, "/API/v1//keys", refuseMiddle}, {crm, "/api;x=1/v1/keys", refuseMiddle}, {crm, "/api/v1/key", ""},
		{wiki, "/public", ""}, {wiki, "/public/a%2fb", ""}, {wiki, "/secret", refuseMiddle}, {wiki, "/public%2f..%2fsecret", refuseMiddle}, {wiki, "/PUBLIC", refuseMiddle}, {wiki, "/%2fpublic", refuseMiddle},
		{whole, "/group%2Fproject", refuseMiddle},
	} {
		if got := way(c.app, c.path); got != c.passes {
			t.Errorf("a stranger at %s meets %q, want %q", c.path, got, c.passes)
		}
	}
	// What holds on an open path holds in each spelling of it, too: a limit on
	// tries at the login. Below a closed one, only the path itself is open.
	shop := ruledApp("shop", "oidc", cellv1.Rule{Name: "all", Effect: cellv1.RuleAllow}, cellv1.Rule{Name: "staff", Effect: cellv1.RuleSignIn, Path: "/admin"},
		cellv1.Rule{Name: "help", Effect: cellv1.RuleAllow, Path: "/admin/help"})
	shop.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/login", PerMinute: 10}}
	for path, want := range map[string]string{"/login": "limit-", "/Login": "limit-", "//login": "limit-", "/cart": "", "/admin/help": "", "/admin/Help": authMiddle, "/Admin/help": authMiddle} {
		if got := way(rulesRoutes(t, shop), path); got != want && (want == "" || !strings.HasPrefix(got, want)) {
			t.Errorf("a stranger at %s meets %q, want %q", path, got, want)
		}
	}
	// An app open or closed as a whole has no path to step into, so nothing of
	// its own in front of its paths.
	for _, r := range whole {
		if strings.Contains(r.match, "PathRegexp") {
			t.Errorf("closed as a whole, and still looks at paths: %s", r.match)
		}
	}
}

// A route names middlewares of its own namespace alone: the ingress drops the
// whole route for one of another, and a path with a limit was closed for
// everyone (E-541).
func TestRulesStayInTheirNamespace(t *testing.T) {
	app := ruledApp("crm", "oidc", cellv1.Rule{Name: "all", Effect: cellv1.RuleAllow}, cellv1.Rule{Name: "staff", Effect: cellv1.RuleSignIn, Path: "/admin"})
	app.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/admin", PerMinute: 10}}
	limited := false
	for _, r := range rulesRoutes(t, app) {
		for i, mw := range r.middlewares {
			limited = limited || strings.Contains(mw, "limit-")
			if r.namespaces[i] != Namespace("crm") || strings.Contains(mw, "@") {
				t.Errorf("%s takes %s of %q", r.match, mw, r.namespaces[i])
			}
		}
	}
	if !limited {
		t.Error("no route holds the limit")
	}
}

// An app that trusts the login's headers never gets one a visitor sent, in no
// spelling it may read as one, whether the login stands in front or not; what
// only looks alike stays, an API key in api_access_token for one (E-1074).
func TestNobodySendsTheLoginsHeaders(t *testing.T) {
	drop := dropLoginHeaders()["headers"].(map[string]any)["customRequestHeaders"].(map[string]any)
	for _, h := range []string{"X-Auth-Request-User", "X_Auth_Request_User", "X-Auth_Request-User", "X.Auth.Request.Email", "X_Auth_Request_Preferred_Username", "X-Auth-Request-Groups"} {
		if v, ok := drop[h]; !ok || v != "" {
			t.Errorf("%s reaches the app", h)
		}
	}
	if len(drop) != 3*27+81 {
		t.Errorf("%d names", len(drop))
	}
	for _, r := range rulesRoutes(t, ruledApp("board", "proxy", cellv1.Rule{Name: "all", Effect: cellv1.RuleAllow}, cellv1.Rule{Name: "staff", Effect: cellv1.RuleSignIn, Path: "/admin"})) {
		i, login := slices.Index(r.middlewares, stripMiddle), slices.Index(r.middlewares, authMiddle)
		if slices.Contains(r.middlewares, refuseMiddle) || strings.Contains(r.match, "PathPrefix(`/oauth2`)") && !strings.Contains(r.match, "!PathPrefix(`/oauth2`)") {
			continue
		}
		if i < 0 || login >= 0 && login < i {
			t.Errorf("%s takes %v", r.match, r.middlewares)
		}
	}
}
