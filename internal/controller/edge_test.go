package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A limited path gets its own route with the app's names, its limits and
// the refused page; under attack the app's routes lead to the check
// (E-541).
func TestEdge(t *testing.T) {
	body := resource.MustParse("1Mi")
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "site", Port: 80, Auth: cellv1.Auth{Mode: "none"},
		Limits: []cellv1.RouteLimit{{Path: "/api/transcribe", PerMinute: 10, PerDay: 100, MaxBody: &body}}}}}
	app.Name = "site"
	find := func(objs []client.Object, kind, name string) client.Object {
		for _, o := range objs {
			if o.GetName() != name {
				continue
			}
			if kind == "Ingress" && isIngress(o) {
				return o
			}
			if u, ok := o.(*unstructured.Unstructured); ok && u.GetKind() == kind {
				return o
			}
			if _, ok := o.(*appsv1.Deployment); ok && kind == "Deployment" {
				return o
			}
		}
		return nil
	}
	key := edgeKey("/api/transcribe")

	objs := ingress(app, "site.cell.example", "site", nil, "", nil, cell.UnderAttack{}, false)
	route, _ := find(objs, "Ingress", "edge-"+key).(*networkingv1.Ingress)
	if route == nil {
		t.Fatalf("no route for the limited path: %v", objs)
	}
	if p := route.Spec.Rules[0].HTTP.Paths[0]; p.Path != "/api/transcribe" || route.Spec.Rules[0].Host != "site.cell.example" || p.Backend.Service.Name != "site" {
		t.Errorf("route %+v", route.Spec.Rules)
	}
	mws := route.Annotations[routerMiddlewares]
	for _, want := range []string{"limit-" + key + "-minute", "limit-" + key + "-day", "limit-" + key + "-body", refusedPage} {
		if !strings.Contains(mws, want) {
			t.Errorf("route takes %q, want %s", mws, want)
		}
	}
	if strings.Index(mws, refusedPage) > strings.Index(mws, "limit-"+key+"-minute") {
		t.Errorf("the refused page does not wrap the limits: %q", mws)
	}
	minute, _ := find(objs, "Middleware", "limit-"+key+"-minute").(*unstructured.Unstructured)
	if minute == nil {
		t.Fatal("no limit a minute")
	}
	if avg, _, _ := unstructured.NestedInt64(minute.Object, "spec", "rateLimit", "average"); avg != 10 {
		t.Errorf("a minute: %v", minute.Object["spec"])
	}
	if find(objs, "Deployment", anubis) != nil {
		t.Error("the check runs without an attack")
	}

	// Under attack, the whole app: its own route goes to the check.
	attack := cell.UnderAttack{Until: time.Now().Add(time.Hour)}
	objs = ingress(app, "site.cell.example", "site", nil, "", nil, attack, true)
	own, _ := find(objs, "Ingress", "site").(*networkingv1.Ingress)
	if own == nil || own.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name != anubis {
		t.Errorf("the app's route does not lead to the check: %+v", own)
	}
	if find(objs, "Deployment", anubis) == nil {
		t.Error("no check under attack")
	}
	// The inside probe still asks the app itself.
	if svc, port := insideService(own, app); svc != "site" || port != app.Spec.Access.Port {
		t.Errorf("inside probe asks %s:%d", svc, port)
	}

	// Under attack on one path: only that path's route goes to the check.
	attack.Paths = []string{"/login"}
	objs = ingress(app, "site.cell.example", "site", nil, "", nil, attack, true)
	own, _ = find(objs, "Ingress", "site").(*networkingv1.Ingress)
	login, _ := find(objs, "Ingress", "edge-"+edgeKey("/login")).(*networkingv1.Ingress)
	if own.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name != "site" || login == nil || login.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name != anubis {
		t.Errorf("one path: app %+v, /login %+v", own.Spec.Rules, login)
	}
	if strings.Contains(login.Annotations[routerMiddlewares], refusedPage) {
		t.Errorf("a checked path without a limit takes the refused page: %q", login.Annotations[routerMiddlewares])
	}
	// A checked path below a limit keeps it: its own route is the longer one.
	attack.Paths = []string{"/api/transcribe/login"}
	objs = ingress(app, "site.cell.example", "site", nil, "", nil, attack, true)
	login, _ = find(objs, "Ingress", "edge-"+edgeKey("/api/transcribe/login")).(*networkingv1.Ingress)
	if login == nil || !strings.Contains(login.Annotations[routerMiddlewares], "limit-"+edgeKey("/api/transcribe/login")+"-minute") {
		t.Errorf("a checked path below a limit loses it: %+v", login)
	}
}

// What an app sends out: the cell's own, the app's, never past the host's
// ceiling, and 0 when the protection is off.
func TestBandwidthOf(t *testing.T) {
	for _, c := range []struct{ app, cell, ceiling, want int32 }{
		{0, 50, 0, 50}, {200, 50, 0, 200}, {200, 50, 100, 100}, {0, 0, 0, 0}, {0, 0, 100, 100}, {20, 50, 100, 20},
	} {
		s := cellv1.AppSpec{Needs: cellv1.Needs{Bandwidth: c.app}}
		if got := s.BandwidthOf(c.cell, c.ceiling); got != c.want {
			t.Errorf("app %d, cell %d, ceiling %d: %d, want %d", c.app, c.cell, c.ceiling, got, c.want)
		}
	}
}

// Every limited path of an app with its own middlewares names them once:
// a second path must not take names already rewritten for the first.
func TestEdgeSecondPathKeepsChain(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "site", Port: 80, Auth: cellv1.Auth{Mode: "proxy"},
		Limits: []cellv1.RouteLimit{{Path: "/a", PerMinute: 10}, {Path: "/b", PerMinute: 10}}}}}
	app.Name = "site"
	objs := ingress(app, "site.cell.example", "site", nil, "", nil, cell.UnderAttack{}, false)
	var want string
	for _, o := range objs {
		if isIngress(o) && o.GetName() == "site" {
			want = o.GetAnnotations()[routerMiddlewares]
		}
	}
	if want == "" {
		t.Fatalf("the app's own route takes no middlewares: %v", objs)
	}
	routes := 0
	for _, o := range objs {
		if !isIngress(o) || !strings.HasPrefix(o.GetName(), "edge-") {
			continue
		}
		routes++
		mws := o.GetAnnotations()[routerMiddlewares]
		if !strings.HasPrefix(mws, want+",") {
			t.Errorf("route %s takes %q, want it to start with %q", o.GetName(), mws, want)
		}
	}
	if routes != 2 {
		t.Fatalf("%d edge routes, want 2", routes)
	}
}

// A limit on an app with an extra host of its own service: the limit's
// route serves that host too and is no conflict, and it goes with the
// limit (E-541).
func TestLimitWithExtraHost(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("shop")
	spec.Access.Hosts = []cellv1.Host{{Name: "www", Subdomain: "www"}}
	spec.Access.Limits = []cellv1.RouteLimit{{Path: "/api", PerMinute: 10}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	kubelet(t, "app-shop", "shop")
	route := client.ObjectKey{Namespace: "app-shop", Name: "edge-" + edgeKey("/api")}
	eventually(t, func() error { return k8s.Get(ctx, route, &networkingv1.Ingress{}) })
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		app.Spec.Access.Limits = nil
		return k8s.Update(ctx, app)
	})
	eventually(t, func() error {
		if err := k8s.Get(ctx, route, &networkingv1.Ingress{}); !apierrors.IsNotFound(err) {
			return fmt.Errorf("the limit's route stays: %v", err)
		}
		return nil
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	for _, c := range app.Status.Conditions {
		if strings.Contains(c.Message, "of the app serves") {
			t.Errorf("the limit's route counts as a conflict: %s", c.Message)
		}
	}
}

// Removing an app takes all that stood in front of it: a route of its rules
// left behind would hold the host against the next app that gets it. What
// carries no mark of the operator stays.
func TestRemoveTakesEdge(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "leaky", Finalizers: []string{finalizer}}, Spec: plainSpec("leaky")}
	app.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/api", PerMinute: 10}}
	ns := Namespace(app.Name)
	foreign := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "own", Labels: map[string]string{edgeLabel: "true"}}}
	objs := []client.Object{app, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, foreign}
	edge := append(ingress(app, "leaky.cell.example", "leaky", nil, "", nil, cell.UnderAttack{Until: time.Now().Add(time.Hour), Paths: []string{"/login"}}, true),
		&unstructured.Unstructured{Object: map[string]any{
			"apiVersion": gvkRoute.GroupVersion().String(), "kind": gvkRoute.Kind,
			"metadata": map[string]any{"name": rulesRoute, "namespace": ns, "labels": toAny(edgeMeta(app, rulesRoute).Labels)},
		}})
	r := &AppReconciler{Client: fakeClient(k8s.Scheme(), append(objs, edge...)...), Identity: &fakeIdentity{}}
	if _, err := r.ensureSecret(ctx, ns, anubis, corev1.SecretTypeOpaque, map[string]string{"key": "k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.remove(ctx, app, true); err != nil {
		t.Fatal(err)
	}
	for _, o := range append(edge, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: anubis}}) {
		if err := r.Get(ctx, client.ObjectKeyFromObject(o), o); !apierrors.IsNotFound(err) {
			t.Errorf("%T %s left behind: %v", o, o.GetName(), err)
		}
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(foreign), foreign); err != nil {
		t.Errorf("an object that is not the operator's: %v", err)
	}
}
