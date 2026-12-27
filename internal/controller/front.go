package controller

import (
	"fmt"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/sets"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The ingress reads an app's routes and what they name (a middleware, a
// program in front) each in its own way and time. So who has the app open
// goes on only when what a route names is there and runs before the route
// names it, and stays for a while after (E-1249).
const (
	// frontSettles is how long the ingress gets to learn of a change: it
	// takes changes in every two seconds.
	frontSettles = 5 * time.Second
	// frontWithin is how long something new in front of an app may take to
	// start. After that it goes in front all the same: people get an error
	// then, and an app that was closed is not open for longer.
	frontWithin = 2 * time.Minute
	// knownAfter is how many seconds a pod is ready before its app counts as
	// there. Whoever opens it before the ingress knows the pod reads "no
	// available server" (E-1442).
	knownAfter = 3
)

// leads tells whether o leads people to an app.
func leads(o client.Object) bool {
	switch o.GetObjectKind().GroupVersionKind().Kind {
	case "Ingress", gvkRoute.Kind, gvkRouteTCP.Kind:
		return true
	}
	_, ing := o.(*networkingv1.Ingress)
	return ing
}

// through is what the route leads through: its middlewares and its services.
func through(ing *networkingv1.Ingress) sets.Set[string] {
	out := sets.New(strings.Split(ing.Annotations[routerMiddlewares], ",")...)
	for _, r := range ing.Spec.Rules {
		if r.HTTP == nil {
			continue
		}
		for _, p := range r.HTTP.Paths {
			if s := p.Backend.Service; s != nil {
				out.Insert("service " + s.Name)
			}
		}
	}
	return out.Delete("")
}

// frontWaits says what the app's routes wait for before they lead through
// something they did not before; "" when they may. A route nobody has yet
// waits for nothing.
func (p *installPass) frontWaits(routes []client.Object) (string, error) {
	gains := slices.ContainsFunc(routes, func(o client.Object) bool {
		next, ok := o.(*networkingv1.Ingress)
		if !ok {
			return false
		}
		// The app's routes as they are (hosts).
		is := slices.IndexFunc(p.own.Items, func(cur networkingv1.Ingress) bool { return cur.Name == next.Name })
		return is >= 0 && len(through(next).Difference(through(&p.own.Items[is]))) > 0
	})
	if !gains {
		p.fronts.Delete(p.app.Name)
		return "", nil
	}
	since, _ := p.fronts.LoadOrStore(p.app.Name, p.now())
	took := p.now().Sub(since.(time.Time))
	starts := false
	for _, o := range p.published {
		if o.GetKind() != "Deployment" {
			continue
		}
		var d appsv1.Deployment
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(o.Object, &d); err != nil {
			return "", fmt.Errorf("deployment %s: %w", o.GetName(), err)
		}
		starts = starts || !rolledOut(&d)
	}
	if took < frontSettles || starts && took < frontWithin {
		return frontPrefix + "starting", nil
	}
	return "", nil
}

// letGo tells whether something the app's routes named, and name no more, may
// go now; else the operator looks again.
func (r *AppReconciler) letGo(app *cellv1.App, kind, name string) bool {
	key := app.Name + "/" + kind + "/" + name
	at, _ := r.unnamed.LoadOrStore(key, r.now())
	if left := at.(time.Time).Add(frontSettles).Sub(r.now()); left > 0 {
		r.calm.by(app.Name, r.now().Add(left))
		return false
	}
	r.unnamed.Delete(key)
	return true
}

// named notes that the app's routes name all that is published (letGo).
func (r *AppReconciler) named(app *cellv1.App, published []*unstructured.Unstructured) {
	for _, o := range published {
		r.unnamed.Delete(app.Name + "/" + o.GetKind() + "/" + o.GetName())
	}
}
