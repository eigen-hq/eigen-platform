package cell

import (
	"context"
	"slices"

	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The platform's page at an address where nothing answers (E-1061): the
// operator leads the address there, and the API, which writes the page, takes
// it away too once something answers again and the operator is not there to
// see it.
const (
	// LoginProxy is an app's own proxy of the cell's sign-in, and its Ingress.
	LoginProxy = "login-proxy"
	// AttackCheck is the check in front of an app under attack.
	AttackCheck = "anubis"
	// EdgeService names the app's own service on its Ingress while its routes
	// lead to the check.
	EdgeService = "cell.internal/service"
	// SignInService is the cell's sign-in: its Deployment, Service and Ingress.
	SignInService = "keycloak"
	// SignInDoor is the page's route at the sign-in's address.
	SignInDoor = "cell-door-sign-in"
)

// AppDoor is the page's route at an app's addresses.
func AppDoor(app string) string { return "door-" + app }

// Taken says whether a pod behind s takes requests.
func Taken(s *discoveryv1.EndpointSlice) bool {
	return slices.ContainsFunc(s.Endpoints, func(e discoveryv1.Endpoint) bool {
		return len(e.Addresses) > 0 && (e.Conditions.Ready == nil || *e.Conditions.Ready)
	})
}

// Answering are the services of ns behind which a pod takes requests.
func Answering(ctx context.Context, c client.Reader, ns string) (map[string]bool, error) {
	var behind discoveryv1.EndpointSliceList
	if err := c.List(ctx, &behind, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	up := map[string]bool{}
	for i := range behind.Items {
		if s := &behind.Items[i]; Taken(s) {
			up[s.Labels[discoveryv1.LabelServiceName]] = true
		}
	}
	return up, nil
}

// SilentHosts are the addresses of app in ns behind which nothing answers,
// and whether its own is one of them. An address behind the cell's sign-in
// needs the sign-in's proxy too. Those of a paused app count from the moment
// it is paused: the page stands before the pods go, so nobody meets the
// ingress alone in between. While the cell moves to a new server every address
// counts.
func SilentHosts(ctx context.Context, c client.Reader, ns string, app *cellv1.App) (hosts []string, own bool, err error) {
	var ings networkingv1.IngressList
	if err := c.List(ctx, &ings, client.InNamespace(ns)); err != nil {
		return nil, false, err
	}
	up, err := Answering(ctx, c, ns)
	if err != nil {
		return nil, false, err
	}
	// What somebody writes from here on would not move along (E-1862).
	moving, err := MovingOut(ctx, c)
	if err != nil {
		return nil, false, err
	}
	for i := range ings.Items {
		ing := &ings.Items[i]
		if ing.Name != app.Name && ing.Name != LoginProxy {
			continue // a limited path leads where the address does
		}
		for n, rule := range ing.Spec.Rules {
			if rule.HTTP == nil || len(rule.HTTP.Paths) == 0 || rule.HTTP.Paths[0].Backend.Service == nil {
				continue
			}
			svc := rule.HTTP.Paths[0].Backend.Service.Name
			// Under attack the check stands before the app, and answers for it.
			if !app.Spec.Paused && moving.IsZero() && up[svc] && (svc != AttackCheck || up[ing.Annotations[EdgeService]]) {
				continue
			}
			hosts = append(hosts, rule.Host)
			own = own || n == 0
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts), own, nil
}
