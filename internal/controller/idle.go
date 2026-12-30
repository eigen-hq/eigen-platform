package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// idleSince on a shared service's Deployment is when the last app that used
// it went; idleGrace later it pauses.
const (
	idleSince = "cell.internal/unused-since"
	idleGrace = 10 * time.Minute
)

// idleServices are the shared services apps ask for, by what asks (E-576).
// The scanner and the web search follow their own use already (E-470,
// E-359), as does the mesh (syncMesh); the build registry serves the cell itself.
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
	// Reader reads Secrets (E-70) and the room on the machines uncached.
	Reader client.Reader
	// Mail is the cell's own mail server, nil on a cell without one.
	Mail MailHeld
	// Mesh says how many are in the mesh, nil on a cell without one; meshAsk
	// is when it is asked next.
	Mesh    MeshMembers
	meshAsk time.Time
	// noCharts is since when no app comes as a Helm chart, as far as this
	// operator saw.
	noCharts time.Time
}

// Flux installs the apps that come as a Helm chart, and serves nothing else.
const fluxNamespace = "flux-system"

var fluxParts = []string{"source-controller", "helm-controller"}

// MailHeld is what the own mail server keeps for people; *stalwart.Client.
type MailHeld interface {
	HoldsMail(ctx context.Context) (bool, error)
}

func (r *IdleReconciler) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: system("idle")}}
	})
	names := []string{cell.OwnMailApp, meshName}
	for _, s := range idleServices {
		names = append(names, s.name)
	}
	flux := builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
		return o.GetNamespace() == fluxNamespace && slices.Contains(fluxParts, o.GetName())
	}))
	return ctrl.NewControllerManagedBy(mgr).Named("idle").
		For(&appsv1.Deployment{}, named(names...)).
		Watches(&appsv1.Deployment{}, one, flux).
		Watches(&cellv1.App{}, one).
		// What else uses the mail server (mailUsed).
		Watches(&corev1.ConfigMap{}, one, named(cell.OwnMail, cell.MailboxOwners, cell.SharedMailboxes, cell.MeshUse)).
		Watches(&corev1.Secret{}, one, named(cell.MailSettings)).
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
	// None waits for another: one that fails says so after all had their turn.
	flux, fluxErr := r.syncFlux(ctx, apps.Items, now)
	mail, mailErr := r.syncMail(ctx, apps.Items, now)
	mesh, meshErr := r.syncMesh(ctx, now)
	if err := errors.Join(fluxErr, mailErr, meshErr); err != nil {
		return ctrl.Result{}, err
	}
	for _, again := range []time.Duration{flux, mail, mesh} {
		if again > 0 {
			next = shortest(next, again)
		}
	}
	return ctrl.Result{RequeueAfter: next}, nil
}

// syncFlux runs Flux only while an app comes as a Helm chart (E-1129), and
// returns when to look again. An app still being removed counts: Flux takes
// its chart off. The operator may set how many pods they have and nothing else
// of them, since the installer of charts may do anything in the cluster.
func (r *IdleReconciler) syncFlux(ctx context.Context, apps []cellv1.App, now time.Time) (next time.Duration, err error) {
	used := slices.ContainsFunc(apps, func(a cellv1.App) bool { return a.Spec.Source.Helm != nil })
	switch {
	case used:
		r.noCharts = time.Time{}
	case r.noCharts.IsZero():
		r.noCharts = now
	}
	for _, name := range fluxParts {
		var d appsv1.Deployment
		if err := r.Get(ctx, types.NamespacedName{Namespace: fluxNamespace, Name: name}, &d); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return 0, err
		}
		runs := d.Spec.Replicas == nil || *d.Spec.Replicas > 0
		if used == runs {
			continue
		}
		if left := r.noCharts.Add(idleGrace).Sub(now); runs && left > 0 {
			next = left
			continue
		}
		pods := 0
		if used {
			pods = 1
		}
		ctrl.LoggerFrom(ctx).Info("setting how many pods Flux has: it serves the apps that come as a chart", "part", name, "pods", pods)
		if err := r.SubResource("scale").Patch(ctx, &d, client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"spec":{"replicas":%d}}`, pods)),
			client.WithSubResourceBody(&autoscalingv1.Scale{})); client.IgnoreNotFound(err) != nil {
			return 0, err
		}
	}
	return next, nil
}

// syncMail runs the cell's own mail server only while something uses it
// (E-797), and returns when to look again. Mail from outside cannot wake it,
// so it stops only once it says itself that it holds no mailbox and no mail
// still to be delivered. The records of whom a mailbox was made for do not
// count: they outlive it, for a restore.
func (r *IdleReconciler) syncMail(ctx context.Context, apps []cellv1.App, now time.Time) (time.Duration, error) {
	var own corev1.ConfigMap
	var d appsv1.Deployment
	for o, name := range map[client.Object]string{&own: cell.OwnMail, &d: cell.OwnMailApp} {
		if err := r.Get(ctx, system(name), o); err != nil {
			return 0, client.IgnoreNotFound(err) // the cell runs none
		}
	}
	paused := d.Spec.Replicas != nil && *d.Spec.Replicas == 0
	if !paused {
		if err := r.mailAsleep(ctx, &own, ""); err != nil {
			return 0, err
		}
	}
	// So does a move to a new server (E-1862).
	if quiet, err := cell.MovingOut(ctx, r.Reader); err != nil || !quiet.IsZero() {
		return 15 * time.Second, err
	}
	// A restore stops and starts the server itself (E-276).
	var changes cellv1.ChangeRequestList
	if err := r.List(ctx, &changes); err != nil {
		return 0, err
	}
	for _, c := range changes.Items {
		if c.Spec.App == cell.MailBackupKey && c.Status.Phase == cellv1.RunRunning {
			return time.Minute, nil
		}
	}
	// Set up for the first time, it opens its ports with its next start
	// (E-1124); by its liveness check alone that comes minutes later.
	if at := own.Data[cell.OwnMailSetUp]; !paused && at != "" && d.Spec.Template.Annotations[cell.MailSetUp] != at {
		ctrl.LoggerFrom(ctx).Info("restarting the mail server: it is set up now")
		if err := patchService(ctx, r.Client, d.Name, fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`, cell.MailSetUp, at)); err != nil {
			return 0, err
		}
	}
	used, until, err := r.mailUsed(ctx, apps, own.Data, paused, now)
	if err != nil {
		return 0, err
	}
	if paused && !used && own.Data[cell.OwnMailAsleep] == "" {
		// Somebody else stopped it: with mailboxes it runs again.
		var owners corev1.ConfigMap
		if err := r.Get(ctx, system(cell.MailboxOwners), &owners); client.IgnoreNotFound(err) != nil {
			return 0, err
		}
		used = len(owners.Data) > 0
	}
	since, marked := d.Annotations[idleSince]
	switch {
	case used:
		if paused {
			ctrl.LoggerFrom(ctx).Info("starting the mail server")
			if err := patchService(ctx, r.Client, d.Name, fmt.Sprintf(`{"metadata":{"annotations":{%q:null,%q:%q}},"spec":{"replicas":1}}`,
				idleSince, cell.MailAwake, now.UTC().Format(time.RFC3339))); err != nil {
				return 0, err
			}
		} else if marked {
			if err := patchService(ctx, r.Client, d.Name, fmt.Sprintf(`{"metadata":{"annotations":{%q:null}}}`, idleSince)); err != nil {
				return 0, err
			}
		}
		return until, r.mailAsleep(ctx, &own, "")
	case paused:
		return until, r.mailAsleep(ctx, &own, strconv.FormatInt(cell.PodMemory(&corev1.Pod{Spec: d.Spec.Template.Spec}), 10))
	case !marked:
		return idleGrace, patchService(ctx, r.Client, d.Name, fmt.Sprintf(`{"metadata":{"annotations":{%q:%q}}}`, idleSince, now.UTC().Format(time.RFC3339)))
	}
	if at, err := time.Parse(time.RFC3339, since); err == nil && at.Add(idleGrace).After(now) {
		return at.Add(idleGrace).Sub(now), nil
	}
	if r.Mail == nil {
		return 0, nil
	}
	holds, err := r.Mail.HoldsMail(ctx)
	if err != nil {
		ctrl.LoggerFrom(ctx).Info("the mail server stays: it does not say whether it holds mail", "error", err)
	}
	if err != nil || holds {
		return time.Hour, nil // mail may be at stake
	}
	ctrl.LoggerFrom(ctx).Info("stopping the mail server: nothing uses it")
	if err := r.mailAsleep(ctx, &own, strconv.FormatInt(cell.PodMemory(&corev1.Pod{Spec: d.Spec.Template.Spec}), 10)); err != nil {
		return 0, err
	}
	return 0, patchService(ctx, r.Client, d.Name, `{"spec":{"replicas":0}}`)
}

// mailUsed tells whether anything but a person's mailbox, which only the
// server knows of, uses the cell's own mail server; until is when to look
// again: somebody only asked for it, or it waits for room.
func (r *IdleReconciler) mailUsed(ctx context.Context, apps []cellv1.App, own map[string]string, paused bool, now time.Time) (used bool, until time.Duration, err error) {
	if own[cell.OwnMailDomain] != "" || own[cell.OwnMailPaused] != "" {
		return true, 0, nil
	}
	optional := false
	for i := range apps {
		if apps[i].Spec.MustHaveMail() || apps[i].Status.Mail != nil {
			return true, 0, nil
		}
		optional = optional || apps[i].Spec.UsesMail()
	}
	var shared corev1.ConfigMap
	if err := r.Get(ctx, system(cell.SharedMailboxes), &shared); client.IgnoreNotFound(err) != nil {
		return false, 0, err
	}
	if len(shared.Data) > 0 {
		return true, 0, nil
	}
	var sends corev1.Secret
	if err := r.Reader.Get(ctx, system(cell.MailSettings), &sends); client.IgnoreNotFound(err) != nil {
		return false, 0, err
	}
	if string(sends.Data["host"]) == cell.OwnMailHost {
		return true, 0, nil
	}
	if at, err := time.Parse(time.RFC3339, own[cell.OwnMailWanted]); err == nil && at.Add(cell.OwnMailWish).After(now) {
		return true, at.Add(cell.OwnMailWish).Sub(now), nil
	}
	if !optional || !paused {
		return optional, 0, nil
	}
	// An app that runs without mail too starts it only where it has room: a
	// pod that finds none helps nobody.
	m, err := roomNow(ctx, r.Reader)
	if err != nil {
		return false, 0, err
	}
	if m.Judge(room.Wish{Mail: true})[0].Fits == room.No {
		return false, idleGrace, nil
	}
	return true, 0, nil
}

// mailAsleep notes for the API and the room rule that the mail server is
// stopped and what memory it takes once it starts; "" while it runs.
func (r *IdleReconciler) mailAsleep(ctx context.Context, own *corev1.ConfigMap, need string) error {
	if own.Data[cell.OwnMailAsleep] == need {
		return nil
	}
	val := "null"
	if need != "" {
		val = strconv.Quote(need)
	}
	// Only on what this pass read: somebody who asked for the server
	// meanwhile (OwnMailWanted) comes first.
	return client.IgnoreNotFound(r.Patch(ctx, own, client.RawPatch(types.MergePatchType, []byte(fmt.Sprintf(`{"metadata":{"resourceVersion":%q},"data":{%q:%s}}`, own.ResourceVersion, cell.OwnMailAsleep, val)))))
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
