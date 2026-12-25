package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The platform's page stands at an app's address only while no pod takes
// requests there (E-1061), so nothing the app answers is ever replaced. No
// slice says so either: envtest has nobody who writes one.
func TestDoorStandsWhileNothingAnswers(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "porch"},
		Spec: cellv1.AppSpec{
			Version: "1.0", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access: cellv1.Access{Subdomain: "porch", Port: 80, Auth: cellv1.Auth{Mode: "none"}},
			Health: cellv1.Health{TimeoutSeconds: 60},
			Backup: cellv1.BackupPolicy{Schedule: "none"},
		},
	}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, app)
	kubelet(t, "app-porch", "porch") // an app gets its address once it ran
	stands := func(want bool) {
		t.Helper()
		eventually(t, func() error {
			route, err := get(ctx, gvkRoute, cell.SystemNamespace, "door-porch")
			if client.IgnoreNotFound(err) != nil {
				return err
			}
			var now cellv1.App
			if err := k8s.Get(ctx, client.ObjectKey{Name: "porch"}, &now); err != nil {
				return err
			}
			if there := err == nil; there != want || (now.Status.Away != nil) != want {
				return fmt.Errorf("the page stands: %v, away since %v, want %v", there, now.Status.Away, want)
			}
			if match := matchOf(t, route); want && match != "(Host(`porch.cell.localhost`))" {
				return errors.New("the page stands at " + match)
			}
			return nil
		})
	}
	stands(true)
	pods := &discoveryv1.EndpointSlice{
		ObjectMeta:  metav1.ObjectMeta{Name: "porch-1", Namespace: "app-porch", Labels: map[string]string{discoveryv1.LabelServiceName: "porch"}},
		AddressType: discoveryv1.AddressTypeIPv4,
		Endpoints:   []discoveryv1.Endpoint{{Addresses: []string{"10.42.0.9"}, Conditions: discoveryv1.EndpointConditions{Ready: ptr(false)}}},
	}
	if err := k8s.Create(ctx, pods); err != nil {
		t.Fatal(err)
	}
	stands(true) // a pod that is not ready yet
	turn := func(ready bool) {
		t.Helper()
		pods.Endpoints[0].Conditions.Ready = &ready
		if err := k8s.Update(ctx, pods); err != nil {
			t.Fatal(err)
		}
	}
	turn(true)
	stands(false)
	// Paused: the page stands while the pods still answer, so nobody meets the
	// ingress alone once they go.
	pause := func(on bool) {
		t.Helper()
		if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			var now cellv1.App
			if err := k8s.Get(ctx, client.ObjectKey{Name: "porch"}, &now); err != nil {
				return err
			}
			now.Spec.Paused = on
			return k8s.Update(ctx, &now)
		}); err != nil {
			t.Fatal(err)
		}
	}
	pause(true)
	stands(true)
	pause(false)
	stands(false)
	turn(false)
	stands(true)
	if err := k8s.Delete(ctx, pods); err != nil {
		t.Fatal(err)
	}
	stands(true)
}

func matchOf(t *testing.T, route *unstructured.Unstructured) string {
	t.Helper()
	routes, _, err := unstructured.NestedSlice(route.Object, "spec", "routes")
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) == 0 {
		return ""
	}
	return routes[0].(map[string]any)["match"].(string)
}

// Which of an app's addresses get the page, and for whom.
func TestDoorHosts(t *testing.T) {
	ctx := context.Background()
	rule := func(host, svc string) networkingv1.IngressRule {
		return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: svc}}}}}}}
	}
	ingress := func(name string, notes map[string]string, rules ...networkingv1.IngressRule) client.Object {
		return &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "app-crm", Annotations: notes}, Spec: networkingv1.IngressSpec{Rules: rules}}
	}
	up := func(svc string) client.Object {
		return &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Name: svc + "-1", Namespace: "app-crm", Labels: map[string]string{discoveryv1.LabelServiceName: svc}},
			Endpoints: []discoveryv1.Endpoint{{Addresses: []string{"10.42.0.9"}}}}
	}
	inside := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "traefik.io/v1alpha1", "kind": "Middleware",
		"metadata": map[string]any{"name": insideMiddle, "namespace": "app-crm"},
		"spec":     map[string]any{"ipAllowList": map[string]any{"sourceRange": []any{"10.0.0.0/24", "100.64.0.0/10"}}}}}
	for name, c := range map[string]struct {
		access cellv1.Access
		has    []client.Object
		hosts  string
		own    bool
		match  string
	}{
		"two addresses, one part down": {has: []client.Object{ingress("crm", nil, rule("crm.x", "crm"), rule("files.x", "crm-files")), up("crm")},
			hosts: "files.x", match: "(Host(`files.x`))"},
		"the sign-in in front is down": {access: cellv1.Access{Auth: cellv1.Auth{Mode: "proxy"}},
			has:   []client.Object{ingress("crm", nil, rule("crm.x", "crm")), ingress(loginProxy, nil, rule("crm.x", loginProxy)), up("crm")},
			hosts: "crm.x", own: true, match: "(Host(`crm.x`)) && !PathPrefix(`/oauth2`)"},
		"the check under attack answers for it": {has: []client.Object{ingress("crm", map[string]string{edgeService: "crm"}, rule("crm.x", anubis)), up(anubis)},
			hosts: "crm.x", own: true, match: "(Host(`crm.x`))"},
		"only in the network": {access: cellv1.Access{Reach: cellv1.AppReachNetwork},
			has:   []client.Object{ingress("crm", nil, rule("crm.x", "crm")), inside},
			hosts: "crm.x", own: true, match: "(Host(`crm.x`)) && (ClientIP(`10.0.0.0/24`) || ClientIP(`100.64.0.0/10`))"},
		"only in the network, whose bounds are not written yet": {access: cellv1.Access{Reach: cellv1.AppReachNetwork},
			has: []client.Object{ingress("crm", nil, rule("crm.x", "crm"))}, hosts: "crm.x", own: true},
		"all answer": {has: []client.Object{ingress("crm", nil, rule("crm.x", "crm")), up("crm")}},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm", UID: "u"}, Spec: cellv1.AppSpec{Access: c.access}}
		r := &DoorReconciler{Client: fakeClient(k8s.Scheme(), c.has...)}
		hosts, own, err := cell.SilentHosts(ctx, r, "app-crm", &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm"}})
		if err != nil {
			t.Fatal(name, err)
		}
		slices.Sort(hosts)
		if strings.Join(hosts, " ") != c.hosts || own != c.own {
			t.Errorf("%s: %v, its own %v", name, hosts, own)
		}
		route, err := r.route(ctx, app, hosts)
		if err != nil {
			t.Fatal(name, err)
		}
		if got := ""; route != nil || c.match != "" {
			if route != nil {
				got = matchOf(t, route)
			}
			if got != c.match {
				t.Errorf("%s: at %s", name, got)
			}
		}
	}
	// An app that goes takes its page along.
	r := &DoorReconciler{Client: fakeClient(k8s.Scheme())}
	route, err := r.route(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm", UID: "u"}}, []string{"crm.x"})
	if err != nil || len(route.GetOwnerReferences()) != 1 || route.GetOwnerReferences()[0].UID != "u" {
		t.Errorf("%v %v", route, err)
	}
	if _, err := get(ctx, gvkRoute, cell.SystemNamespace, "door-crm"); !apierrors.IsNotFound(err) {
		t.Error(err)
	}
}

// The sign-in has the page too while it does not answer, on the paths that
// lead to it.
func TestDoorAtTheSignIn(t *testing.T) {
	ctx := context.Background()
	path := func(p, svc string) networkingv1.HTTPIngressPath {
		return networkingv1.HTTPIngressPath{Path: p, Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: svc}}}
	}
	ing := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: cell.SignInService, Namespace: cell.SystemNamespace},
		Spec: networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{{Host: "auth.x", IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{path("/realms/cell", cell.SignInService), path("/more", "other"), path("/resources", cell.SignInService)}}}}}}}
	pods := &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Name: "k-1", Namespace: cell.SystemNamespace, Labels: map[string]string{discoveryv1.LabelServiceName: cell.SignInService}},
		Endpoints: []discoveryv1.Endpoint{{Addresses: []string{"10.42.0.9"}, Conditions: discoveryv1.EndpointConditions{Ready: ptr(false)}}}}
	kube := fakeClient(k8s.Scheme(), ing, pods)
	r := &DoorReconciler{Client: kube}
	for _, ready := range []bool{false, true, true} {
		pods.Endpoints[0].Conditions.Ready = &ready
		if err := kube.Update(ctx, pods); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: system(cell.SignInDoor)}); err != nil {
			t.Fatal(err)
		}
		route := obj(gvkRoute, cell.SystemNamespace, cell.SignInDoor)
		err := kube.Get(ctx, client.ObjectKeyFromObject(route), route)
		if ready {
			if !apierrors.IsNotFound(err) {
				t.Errorf("the page stands before a sign-in that answers: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := matchOf(t, route.(*unstructured.Unstructured)); got != "Host(`auth.x`) && (PathPrefix(`/realms/cell`) || PathPrefix(`/resources`))" {
			t.Errorf("the page stands at %s", got)
		}
	}
}
