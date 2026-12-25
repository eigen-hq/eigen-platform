package controller

import (
	"context"
	"net/netip"
	"os"
	"strings"
	"testing"

	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// TestEdgeRoutes writes the routes of four apps for test/edge.sh, which gives
// them to a real ingress and asks it as a stranger (EDGE_ROUTES is the file).
func TestEdgeRoutes(t *testing.T) {
	out := os.Getenv("EDGE_ROUTES")
	if out == "" {
		t.Skip("test/edge.sh runs it")
	}
	env := &cellv1.RuleEnv{Places: map[string][]netip.Prefix{"Office": {netip.MustParsePrefix("198.51.100.0/24")}}}
	office := []cellv1.Match{{Places: []string{"Office"}}}
	// Open to the office only, but for /public.
	wiki := ruledApp("wiki", "oidc", cellv1.Rule{Name: "offices", Effect: cellv1.RuleAllow, When: office}, cellv1.Rule{Name: "public", Effect: cellv1.RuleAllow, Path: "/public"})
	// Open, but /admin asks the sign-in and counts, and /api/keys is the office's.
	crm := ruledApp("crm", "oidc", cellv1.Rule{Name: "all", Effect: cellv1.RuleAllow}, cellv1.Rule{Name: "staff", Effect: cellv1.RuleSignIn, Path: "/admin"},
		cellv1.Rule{Name: "keys", Effect: cellv1.RuleAllow, Path: "/api/keys", When: office})
	crm.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/admin", PerMinute: 100}}
	// Trusts the login's headers: open, but for /me.
	board := ruledApp("board", "proxy", cellv1.Rule{Name: "all", Effect: cellv1.RuleAllow}, cellv1.Rule{Name: "me", Effect: cellv1.RuleSignIn, Path: "/me"})
	// No rules, a limit.
	shop := ruledApp("shop", "oidc")
	shop.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/api", PerMinute: 100}}
	var b strings.Builder
	for _, app := range []*cellv1.App{wiki, crm, board, shop} {
		host := app.Name + ".cell.example"
		objs := ingress(app, host, app.Name, nil, "", nil, cell.UnderAttack{}, false)
		if app.Spec.Rules != nil {
			if why := app.Spec.CheckRules(env, false); why != nil {
				t.Fatalf("%s: %+v", app.Name, why)
			}
			routes, err := app.Spec.WebRoutes(env, rulePaths(app, cell.UnderAttack{}, false))
			if err != nil {
				t.Fatal(err)
			}
			more, err := (&AppReconciler{}).ruleObjects(context.Background(), app, routes, []string{host}, app.Name, cell.UnderAttack{}, false, proxied(app))
			if err != nil {
				t.Fatal(err)
			}
			objs = append(objs, more...)
		}
		if proxied(app) {
			objs = append(objs, loginProxyObjects(app, host, "", "auth.cell.example")...)
		}
		for _, o := range objs {
			gvk := o.GetObjectKind().GroupVersionKind()
			if gvk.Kind == "" {
				var err error
				if gvk, err = apiutil.GVKForObject(o, clientgoscheme.Scheme); err != nil {
					t.Fatal(err)
				}
				o.GetObjectKind().SetGroupVersionKind(gvk)
			}
			// Middlewares, routes and their Services alone: no certificates, no pods.
			if gvk.Kind == "Certificate" || gvk.Kind == "Deployment" || gvk.Kind == "Service" {
				continue
			}
			y, err := yaml.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			b.WriteString("---\n" + string(y))
		}
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
