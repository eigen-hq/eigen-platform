package controller

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// idleSince on a shared service's Deployment is when the last app that used
// it went; idleGrace later it pauses.
const (
	idleSince = "cell.internal/unused-since"
	idleGrace = 10 * time.Minute
)

// idleServices are the shared services apps ask for, by what asks (E-576).
// The scanner and the web search follow their own use already (E-470,
// E-359); the mesh and the build registry serve the cell itself.
var idleServices = []struct {
	name string
	uses func(*cellv1.AppSpec) bool
}{
	{bucketBlock, func(s *cellv1.AppSpec) bool { return s.Needs.Bucket }},
	// A call server hands out credentials of the app's TURN secret too.
	{cell.TurnSecret, func(s *cellv1.AppSpec) bool { return s.Needs.Turn || s.Needs.SFU != nil }},
}

// IdleReconciler pauses a shared service no app uses (guardrail 10, E-576):
// idleGrace after the last app that needed it went, it is scaled to nothing
// with its data kept, and the first app that needs it again wakes it. The
// grace spares a restart when an app is removed and installed again, and
// lets the removal of a removed app's data finish first.
type IdleReconciler struct {
	client.Client
}

func (r *IdleReconciler) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: system("idle")}}
	})
	names := make([]string, 0, len(idleServices))
	for _, s := range idleServices {
		names = append(names, s.name)
	}
	return ctrl.NewControllerManagedBy(mgr).Named("idle").
		For(&appsv1.Deployment{}, named(names...)).
		Watches(&cellv1.App{}, one).
		Complete(reconcile.Func(func(ctx context.Context, _ reconcile.Request) (reconcile.Result, error) {
			return r.sync(ctx, time.Now())
		}))
}

func (r *IdleReconciler) sync(ctx context.Context, now time.Time) (ctrl.Result, error) {
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	var next time.Duration
	for _, s := range idleServices {
		used := false
		for i := range apps.Items {
			// One still being removed counts: its removal may need it.
			used = used || s.uses(&apps.Items[i].Spec)
		}
		var d appsv1.Deployment
		if err := r.Get(ctx, system(s.name), &d); apierrors.IsNotFound(err) {
			continue // never started, or the cell runs none (TURN needs an address of its own)
		} else if err != nil {
			return ctrl.Result{}, err
		}
		paused := d.Spec.Replicas != nil && *d.Spec.Replicas == 0
		since, marked := d.Annotations[idleSince]
		switch {
		case used:
			if paused || marked {
				if err := wake(ctx, r.Client, s.name); err != nil {
					return ctrl.Result{}, err
				}
			}
		case paused:
		case !marked:
			if err := patchService(ctx, r.Client, s.name, fmt.Sprintf(`{"metadata":{"annotations":{%q:%q}}}`, idleSince, now.UTC().Format(time.RFC3339))); err != nil {
				return ctrl.Result{}, err
			}
			next = shortest(next, idleGrace)
		default:
			at, err := time.Parse(time.RFC3339, since)
			if left := at.Add(idleGrace).Sub(now); err == nil && left > 0 {
				next = shortest(next, left)
				continue
			}
			ctrl.LoggerFrom(ctx).Info("pausing a service no app uses", "service", s.name)
			if err := patchService(ctx, r.Client, s.name, `{"spec":{"replicas":0}}`); err != nil {
				return ctrl.Result{}, err
			}
		}
	}
	return ctrl.Result{RequeueAfter: next}, nil
}

// wake runs a paused shared service again and clears its idle mark.
func wake(ctx context.Context, c client.Client, name string) error {
	return patchService(ctx, c, name, fmt.Sprintf(`{"metadata":{"annotations":{%q:null}},"spec":{"replicas":1}}`, idleSince))
}

func patchService(ctx context.Context, c client.Client, name, body string) error {
	d := &appsv1.Deployment{}
	d.Namespace, d.Name = cell.SystemNamespace, name
	return client.IgnoreNotFound(c.Patch(ctx, d, client.RawPatch("application/merge-patch+json", []byte(body))))
}

func shortest(a, b time.Duration) time.Duration {
	if a == 0 || b < a {
		return b
	}
	return a
}
