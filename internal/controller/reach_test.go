package controller

import (
	"net/netip"
	"slices"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Each reach puts its middlewares on the app's route (E-528): the company
// network's limit first, then the cell login; an app that trusts the login's
// headers loses them where no login stands in front.
func TestIngressReach(t *testing.T) {
	cellNet := cellv1.Network{Machines: []netip.Addr{netip.MustParseAddr("203.0.113.5"), netip.MustParseAddr("2a01:4f8:1:2::5")}}
	for _, c := range []struct {
		mode, reach, chain string
	}{
		{"proxy", "", "app-crm-no-login-headers@kubernetescrd,app-crm-login@kubernetescrd"},
		{"proxy", "network", "app-crm-inside@kubernetescrd,app-crm-no-login-headers@kubernetescrd,app-crm-login@kubernetescrd"},
		{"proxy", "anyone", "app-crm-no-login-headers@kubernetescrd"},
		{"oidc", "", ""},
		{"oidc", "network", "app-crm-inside@kubernetescrd"},
		{"oidc", "signedIn", "app-crm-login@kubernetescrd"},
		{"none", "signedIn", "app-crm-login@kubernetescrd"},
	} {
		app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "crm", Port: 80, Reach: c.reach, Auth: cellv1.Auth{Mode: c.mode}}}}
		app.Name = "crm"
		objs := ingress(app, "crm.cell.example", "crm", nil, "", cellNet.Inside(true), cell.UnderAttack{}, false)
		if proxied(app) {
			objs = append(objs, loginProxyObjects(app, "crm.cell.example", "", "auth.cell.example")...)
		}
		find := func(kind, name string) client.Object {
			i := slices.IndexFunc(objs, func(o client.Object) bool {
				return o.GetName() == name && (kind == "Ingress" && isIngress(o) || kind == "Middleware" && !isIngress(o) && o.(*unstructured.Unstructured).GetKind() == "Middleware")
			})
			if i < 0 {
				return nil
			}
			return objs[i]
		}
		if got := find("Ingress", "crm").GetAnnotations()[routerMiddlewares]; got != c.chain {
			t.Errorf("%s %q: route takes %q", c.mode, c.reach, got)
		}
		inside := find("Middleware", insideMiddle)
		if (inside != nil) != (c.reach == "network") {
			t.Errorf("%s %q: inside %v", c.mode, c.reach, inside)
		}
		if inside != nil {
			ranges, _, _ := unstructured.NestedStringSlice(inside.(*unstructured.Unstructured).Object, "spec", "ipAllowList", "sourceRange")
			if !slices.Contains(ranges, "10.0.0.0/8") || !slices.Contains(ranges, "2a01:4f8:1:2::/64") || slices.ContainsFunc(ranges, func(r string) bool { return r == "203.0.113.5/32" }) {
				t.Errorf("%s %q: inside takes %v", c.mode, c.reach, ranges)
			}
			if cb := find("Ingress", loginProxy); cb != nil && cb.GetAnnotations()[routerMiddlewares] != "app-crm-inside@kubernetescrd" {
				t.Errorf("%s %q: the sign-in's paths answer outside: %v", c.mode, c.reach, cb.GetAnnotations())
			}
		}
		if strip := find("Middleware", stripMiddle); strip != nil {
			drop, _, _ := unstructured.NestedStringMap(strip.(*unstructured.Unstructured).Object, "spec", "headers", "customRequestHeaders")
			if v, ok := drop["X-Auth-Request-User"]; !ok || v != "" {
				t.Errorf("strip drops %v", drop)
			}
		}
	}
}

func isIngress(o client.Object) bool {
	_, ok := o.(*networkingv1.Ingress)
	return ok
}

// A cell on a public address takes people only from its own networks,
// where the mesh's router arrives from: a provider's private network and a
// rented server's IPv6 network may hold others' machines (E-528).
func TestInsidePublicCell(t *testing.T) {
	cellNet := cellv1.Network{Machines: []netip.Addr{netip.MustParseAddr("2a01:4f8:1:2::5")}}
	got := cellNet.Inside(false)
	if !slices.Contains(got, "10.42.0.0/16") || !slices.Contains(got, "fd42::/56") ||
		slices.Contains(got, "10.0.0.0/8") || slices.Contains(got, "192.168.0.0/16") || slices.Contains(got, "2a01:4f8:1:2::/64") {
		t.Errorf("a public cell takes %v", got)
	}
}
