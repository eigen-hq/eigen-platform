package controller

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// hostLabel names the app that reserved a host.
const hostLabel = "cell.internal/host-of"

// claimHost reserves the app's subdomain and extra hosts before anything is
// set up for them. A host that another route serves (an app from before
// reservations, a route added by hand) stays with it. An app keeps its
// hosts until its routes left them. wait says why the app has to wait for
// a host.
func (r *AppReconciler) claimHost(ctx context.Context, app *cellv1.App, host string, extra []extraHost, domains []string) (wait string, err error) {
	subs := map[string]string{host: app.Spec.Access.Subdomain}
	for _, h := range extra {
		subs[h.FQDN] = h.Subdomain
	}
	for _, d := range domains {
		subs[d] = "" // reserved by its full name below
	}
	var ings networkingv1.IngressList
	if err := r.List(ctx, &ings); err != nil {
		return "", err
	}
	for _, ing := range ings.Items {
		// The app's own routes.
		if ing.Namespace == Namespace(app.Name) {
			continue
		}
		for _, rule := range ing.Spec.Rules {
			if _, ok := subs[rule.Host]; ok {
				return fmt.Sprintf("host %s is served by %s/%s", rule.Host, ing.Namespace, ing.Name), nil
			}
		}
	}
	// A Traefik TCP route of a chart takes its name on 443 as well.
	var tcp unstructured.UnstructuredList
	tcp.SetGroupVersionKind(gvkRouteTCP.GroupVersion().WithKind(gvkRouteTCP.Kind + "List"))
	if err := r.List(ctx, &tcp); err != nil && !apimeta.IsNoMatchError(err) {
		return "", err
	}
	for _, rt := range tcp.Items {
		for fqdn := range subs {
			if rt.GetNamespace() != Namespace(app.Name) && matchesSNI(rt, fqdn) {
				return fmt.Sprintf("host %s is served by %s/%s", fqdn, rt.GetNamespace(), rt.GetName()), nil
			}
		}
	}
	for _, sub := range slices.Sorted(maps.Values(subs)) {
		if sub == "" {
			continue
		}
		if wait, err := r.reserve(ctx, app, "host-"+sub, hostLabel, "subdomain "+sub); err != nil || wait != "" {
			return wait, err
		}
	}
	for _, d := range domains {
		if wait, err := r.reserve(ctx, app, "domain-"+d, hostLabel, "domain "+d); err != nil || wait != "" {
			return wait, err
		}
	}
	return "", nil
}

// matchesSNI tells whether a Traefik TCP route matches fqdn by SNI.
func matchesSNI(rt unstructured.Unstructured, fqdn string) bool {
	routes, _, _ := unstructured.NestedSlice(rt.Object, "spec", "routes")
	for _, x := range routes {
		m, _ := x.(map[string]any)
		if match, _ := m["match"].(string); strings.Contains(match, "`"+fqdn+"`") {
			return true
		}
	}
	return false
}

// routedPorts are the ports of the app's own service that its published
// routes reach.
func (r *AppReconciler) routedPorts(ctx context.Context, app *cellv1.App) ([]int32, error) {
	ns := Namespace(app.Name)
	var ports []int32
	var ing networkingv1.Ingress
	switch err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: app.Name}, &ing); {
	case err == nil:
		for _, rule := range ing.Spec.Rules {
			if rule.HTTP == nil {
				continue
			}
			for _, p := range rule.HTTP.Paths {
				if b := p.Backend.Service; b != nil && b.Name == app.Name && b.Port.Number != 0 {
					ports = append(ports, b.Port.Number)
				}
			}
		}
	case !apierrors.IsNotFound(err):
		return nil, err
	}
	route := obj(gvkRouteTCP, ns, hostRoutes).(*unstructured.Unstructured)
	switch err := r.Get(ctx, client.ObjectKeyFromObject(route), route); {
	case err == nil:
		routes, _, _ := unstructured.NestedSlice(route.Object, "spec", "routes")
		for _, rt := range routes {
			m, _ := rt.(map[string]any)
			services, _, _ := unstructured.NestedSlice(m, "services")
			for _, s := range services {
				if s, _ := s.(map[string]any); s["name"] == app.Name {
					if n, ok := s["port"].(int64); ok {
						ports = append(ports, int32(n))
					}
				}
			}
		}
	case !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err):
		return nil, err
	}
	return ports, nil
}

// hostStates are the addresses the app's extra hosts serve.
func hostStates(extra []extraHost, own map[string]*cellv1.DomainStatus) []cellv1.HostStatus {
	var states []cellv1.HostStatus
	for _, h := range extra {
		name := cmp.Or(h.Own, h.FQDN)
		addr := "https://" + name
		if h.Kind == "tcp" {
			addr = name + ":443"
		}
		states = append(states, cellv1.HostStatus{Name: h.Name, Address: addr, Domain: own[h.Name]})
	}
	return states
}

// hostNames maps each extra host's name to its host, for templates: its
// own name once that is live (E-442).
func hostNames(extra []extraHost) map[string]any {
	m := map[string]any{}
	for _, h := range extra {
		m[h.Name] = cmp.Or(h.Own, h.FQDN)
	}
	return m
}
