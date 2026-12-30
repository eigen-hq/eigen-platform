package controller

import (
	"context"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// DoorReconciler opens the platform's page at an app's address while nothing
// of the app answers there (E-1061): it starts, takes a new version, comes
// back from a backup, is down or paused. The ingress alone would say "no
// available server". The page is a route in front of the app's own, for as
// long as no pod is ready behind it, so whatever the app itself answers, a
// maintenance page of its own too, reaches people as it is.
type DoorReconciler struct {
	client.Client
	Now func() time.Time
}

// doorPriority puts the page in front of every route of an app, those of its
// reach rules too.
const doorPriority = 2 * rulesPriority

func (r *DoorReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if r.Now == nil {
		r.Now = time.Now
	}
	// Pods come and go behind an app that answers all the while: that is
	// nothing to look at.
	turned := predicate.Funcs{UpdateFunc: func(e event.UpdateEvent) bool {
		before, ok := e.ObjectOld.(*discoveryv1.EndpointSlice)
		after, ok2 := e.ObjectNew.(*discoveryv1.EndpointSlice)
		return ok && ok2 && cell.Taken(before) != cell.Taken(after)
	}}
	// An app gets its address, or other ones, or its page has to go, or it is
	// paused: its page stands before its pods go.
	addressed := predicate.Funcs{UpdateFunc: func(e event.UpdateEvent) bool {
		before, ok := e.ObjectOld.(*cellv1.App)
		after, ok2 := e.ObjectNew.(*cellv1.App)
		return ok && ok2 && (before.Status.URL != after.Status.URL || before.Status.ObservedGeneration != after.Status.ObservedGeneration ||
			before.Spec.Paused != after.Spec.Paused)
	}}
	// The cell moves to a new server: the page stands in front of every app.
	moves := predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool { return isMoveOut(e.Object) },
		DeleteFunc: func(e event.DeleteEvent) bool { return isMoveOut(e.Object) },
		UpdateFunc: func(e event.UpdateEvent) bool {
			before, ok := e.ObjectOld.(*corev1.ConfigMap)
			after, ok2 := e.ObjectNew.(*corev1.ConfigMap)
			return ok && ok2 && isMoveOut(after) && before.Data[cell.MoveQuiet] != after.Data[cell.MoveQuiet]
		},
	}
	return ctrl.NewControllerManagedBy(mgr).Named("door").
		For(&cellv1.App{}, builder.WithPredicates(addressed)).
		Watches(&discoveryv1.EndpointSlice{}, handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
			if o.GetNamespace() == cell.SystemNamespace && o.GetLabels()[discoveryv1.LabelServiceName] == cell.SignInService {
				return []reconcile.Request{{NamespacedName: system(cell.SignInDoor)}}
			}
			app, ok := strings.CutPrefix(o.GetNamespace(), Namespace(""))
			if !ok {
				return nil
			}
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: app}}}
		}), builder.WithPredicates(turned)).
		Watches(&corev1.ConfigMap{}, handler.EnqueueRequestsFromMapFunc(r.all), builder.WithPredicates(moves)).
		Complete(r)
}

func isMoveOut(o client.Object) bool {
	return o.GetNamespace() == cell.SystemNamespace && o.GetName() == cell.MoveOut
}

// all are the doors of every app.
func (r *DoorReconciler) all(ctx context.Context, _ client.Object) (out []reconcile.Request) {
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		ctrl.LoggerFrom(ctx).Error(err, "the apps whose doors the move shuts or opens")
	}
	for i := range apps.Items {
		out = append(out, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&apps.Items[i])})
	}
	return out
}

func (r *DoorReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if req.NamespacedName == system(cell.SignInDoor) {
		return ctrl.Result{}, r.signIn(ctx)
	}
	var app cellv1.App
	if err := r.Get(ctx, req.NamespacedName, &app); err != nil || !app.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, client.IgnoreNotFound(err) // its page goes with it
	}
	hosts, own, err := cell.SilentHosts(ctx, r, Namespace(app.Name), &app)
	if err != nil {
		return ctrl.Result{}, err
	}
	// The state first: the page reads it.
	if own != (app.Status.Away != nil) {
		before := app.DeepCopy()
		app.Status.Away = nil
		if own {
			app.Status.Away = &metav1.Time{Time: r.Now().Truncate(time.Second)}
		}
		if err := r.Status().Patch(ctx, &app, client.MergeFrom(before)); err != nil {
			return ctrl.Result{}, err
		}
	}
	route, err := r.route(ctx, &app, hosts)
	if err != nil {
		return ctrl.Result{}, err
	}
	if route == nil {
		return ctrl.Result{}, client.IgnoreNotFound(r.Delete(ctx, obj(gvkRoute, cell.SystemNamespace, cell.AppDoor(app.Name))))
	}
	_, err = serverApply(ctx, r.Client, route)
	return ctrl.Result{}, err
}

// signIn opens the page at the sign-in's address while the sign-in does not
// answer, on the paths that lead to it: every app sends people there, and it
// restarts with an update or when its machine does.
func (r *DoorReconciler) signIn(ctx context.Context) error {
	up, err := cell.Answering(ctx, r, cell.SystemNamespace)
	if err != nil {
		return err
	}
	var ing networkingv1.Ingress
	if !up[cell.SignInService] {
		if err := r.Get(ctx, system(cell.SignInService), &ing); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	var routes []any
	for _, rule := range ing.Spec.Rules {
		if rule.HTTP == nil {
			continue
		}
		var on []string
		for _, p := range rule.HTTP.Paths {
			if p.Backend.Service != nil && p.Backend.Service.Name == cell.SignInService {
				on = append(on, "PathPrefix(`"+p.Path+"`)")
			}
		}
		if len(on) > 0 {
			routes = append(routes, doorway("Host(`"+rule.Host+"`) && ("+strings.Join(on, " || ")+")"))
		}
	}
	if len(routes) == 0 {
		return client.IgnoreNotFound(r.Delete(ctx, obj(gvkRoute, cell.SystemNamespace, cell.SignInDoor)))
	}
	_, err = serverApply(ctx, r.Client, doorTo(map[string]any{"name": cell.SignInDoor, "namespace": cell.SystemNamespace}, routes...))
	return err
}

// doorway leads what matches to the page.
func doorway(match string) any {
	return map[string]any{"kind": "Rule", "match": match, "priority": int64(doorPriority),
		"services": []any{map[string]any{"name": platformAPI, "port": "door"}}}
}

func doorTo(meta map[string]any, routes ...any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRoute", "metadata": meta,
		// The certificate of the address: the ingress picks it by the name.
		"spec": map[string]any{"entryPoints": []any{"websecure"}, "routes": routes, "tls": map[string]any{}},
	}}
}

// route leads hosts to the platform's page; nil without any. Whom an app in
// the company's network turns away does not hear how it is either.
func (r *DoorReconciler) route(ctx context.Context, app *cellv1.App, hosts []string) (*unstructured.Unstructured, error) {
	if len(hosts) == 0 {
		return nil, nil
	}
	var on, from []string
	for _, h := range hosts {
		on = append(on, "Host(`"+h+"`)")
	}
	match := "(" + strings.Join(on, " || ") + ")"
	if app.Spec.Reach() == cellv1.AppReachNetwork {
		inside := &unstructured.Unstructured{}
		inside.SetGroupVersionKind(gvkRoute.GroupVersion().WithKind("Middleware"))
		if err := r.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: insideMiddle}, inside); err != nil {
			return nil, client.IgnoreNotFound(err)
		}
		ranges, _, err := unstructured.NestedStringSlice(inside.Object, "spec", "ipAllowList", "sourceRange")
		if err != nil || len(ranges) == 0 {
			return nil, err
		}
		for _, a := range ranges {
			from = append(from, "ClientIP(`"+a+"`)")
		}
		match += " && (" + strings.Join(from, " || ") + ")"
	}
	// Someone in the middle of signing in ends up at the page, not before it.
	if proxied(app) {
		match += " && !PathPrefix(`/oauth2`)"
	}
	return doorTo(map[string]any{"name": cell.AppDoor(app.Name), "namespace": cell.SystemNamespace, "labels": map[string]any{cellv1.LabelApp: app.Name},
		"ownerReferences": []any{map[string]any{"apiVersion": cellv1.GroupVersion.String(), "kind": "App", "name": app.Name, "uid": string(app.UID)}}},
		doorway(match)), nil
}
