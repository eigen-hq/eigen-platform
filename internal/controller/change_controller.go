package controller

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// changeFinalizer keeps a running change until it ended.
var changeFinalizer = cellv1.GroupVersion.Group + "/change"

// ChangeReconciler executes ChangeRequests, one per app at a time: wait for
// approval, back up, apply the patch, wait for the health check and roll
// back to the backup (spec and data) if it does not pass in time.
type ChangeReconciler struct {
	client.Client
	// Reader reads the backup gateway's lock past the cache.
	Reader client.Reader
	Now    func() time.Time
	// Metrics is the metrics store the checks ask (cell.MetricsURL if
	// empty).
	Metrics string
	// Logs is the log store the logLineGone checks ask (cell.LogsURL if
	// empty, E-317).
	Logs string
	// Buckets reaches the object storage (Garage if nil).
	Buckets Buckets
	// ResticImage fetches a copy of the mail server's store (E-276).
	ResticImage string
	// Command runs an app's admin command in its container (E-531).
	Command Run
	// CommandInput runs one that takes a new password on its input (E-635).
	CommandInput RunInput
	// SQL runs direct SQL in an app's MariaDB or MySQL (E-603); nil means
	// on the server itself.
	SQL SQLRun
	// passes holds each change's last pass over the store.
	passes sync.Map
}

func (r *ChangeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// A change waits for its backup, its app and its restore.
	byChange := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
		name := o.GetLabels()[labelChange]
		if rs, ok := o.(*cellv1.Restore); ok {
			name = rs.Spec.Change
		}
		if name == "" {
			return nil
		}
		return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
	})
	return ctrl.NewControllerManagedBy(mgr).For(&cellv1.ChangeRequest{}).
		Watches(&cellv1.Backup{}, byChange).
		Watches(&cellv1.Restore{}, byChange).
		Watches(&cellv1.App{}, handler.EnqueueRequestsFromMapFunc(r.changesOf)).
		Complete(r)
}

// copiedFrom is the app an install would make a copy of (E-318), "" for
// any other change.
func copiedFrom(cr *cellv1.ChangeRequest) string {
	var spec struct {
		CopyOf cellv1.CopyOf `json:"copyOf"`
	}
	if cr.Spec.Action != actionInstall || cr.Spec.Patch == nil || json.Unmarshal(cr.Spec.Patch.Raw, &spec) != nil {
		return ""
	}
	return spec.CopyOf.App
}

// changesOf maps an app to its running changes, and to those that would
// copy it.
func (r *ChangeReconciler) changesOf(ctx context.Context, o client.Object) []reconcile.Request {
	var changes cellv1.ChangeRequestList
	if err := r.List(ctx, &changes, client.UnsafeDisableDeepCopy); err != nil {
		return nil
	}
	var reqs []reconcile.Request
	for _, cr := range changes.Items {
		if !finished(cr.Status.Phase) && (cr.Spec.App == o.GetName() || copiedFrom(&cr) == o.GetName()) {
			reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKey{Name: cr.Name}})
		}
	}
	return reqs
}

// patched is the app spec a change makes of spec, read as it applies it.
func patched(spec, patch []byte) (cellv1.AppSpec, error) {
	var out cellv1.AppSpec
	next, err := jsonpatch.MergePatch(spec, patch)
	if err != nil {
		return out, fmt.Errorf("patch: %w", err)
	}
	if err := json.Unmarshal(next, &out); err != nil {
		return out, fmt.Errorf("patched spec: %w", err)
	}
	return out, nil
}

func (r *ChangeReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// rollbackRestore names the restore a rollback runs, "none" where the
// change left the data as it was (KeepsData).
func rollbackRestore(cr *cellv1.ChangeRequest) string {
	var before cellv1.AppSpec
	if p := cr.Status.PreviousSpec; p != nil {
		_ = json.Unmarshal(p.Raw, &before)
	}
	if cr.Status.Backup == "none" || cr.Spec.KeepsData(before) {
		return "none"
	}
	return cr.Name + "-rollback"
}

// sameJSON compares two JSON documents by value, numbers as written: a
// float would make two large integers one.
func sameJSON(a, b []byte) bool {
	var x, y any
	read := func(raw []byte, v *any) error {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		return dec.Decode(v)
	}
	if read(a, &x) != nil || read(b, &y) != nil {
		return false
	}
	return equality.Semantic.DeepEqual(x, y)
}

// fluxGrace is how long a change waits for Flux to be done with its spec
// before the health window starts anyway: a Helm action waits up to five
// minutes by default, and Flux may first finish other apps' actions.
const (
	fluxGrace = 10 * time.Minute
	// certGrace is how long the certificate of a change's app may take
	// before the health window starts anyway: it is asked for only once the
	// program runs, and nothing the app does makes it come sooner (E-908, E-948).
	certGrace  = 10 * time.Minute
	rollingOut = "waiting for the change to roll out"
)

// healthFrom is when the health window of the applied spec started, nil
// while the operator or Flux is not done with that spec yet: a slow Flux
// does not count against the app. It waits at most fluxGrace. since is when
// the app began to come up with the change; a certificate on its way starts
// the window anew once it is there, up to certGrace after that.
func (r *ChangeReconciler) healthFrom(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, since time.Time) (*metav1.Time, error) {
	if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c != nil && c.Status == metav1.ConditionFalse && (c.Message == certPrefix+beingIssued || strings.HasPrefix(c.Message, certPrefix+problemOfTheirs)) &&
		c.ObservedGeneration >= cr.Status.AppliedGeneration && r.now().Sub(since) < certGrace {
		if cr.Status.HealthFrom == nil {
			return nil, nil
		}
		cr.Status.HealthFrom = nil
		return nil, r.Status().Update(ctx, cr)
	}
	if cr.Status.HealthFrom != nil {
		return cr.Status.HealthFrom, nil
	}
	gen := cr.Status.AppliedGeneration
	w := apimeta.FindStatusCondition(app.Status.Conditions, condWorkload)
	busy := app.Status.ObservedGeneration < gen || w != nil && w.Reason == reasonFluxPending && w.ObservedGeneration >= gen
	if busy && r.now().Sub(since) < fluxGrace {
		return nil, nil
	}
	cr.Status.HealthFrom = ptr(metav1.NewTime(r.now()))
	return cr.Status.HealthFrom, r.Status().Update(ctx, cr)
}

// appReadyAt reports whether the app passed its health check for the given
// spec generation (or a newer one).
func appReadyAt(app *cellv1.App, generation int64) bool {
	c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
	return app.Status.ObservedGeneration >= generation && c != nil && c.Status == metav1.ConditionTrue && c.ObservedGeneration >= generation
}

// cancelBackup deletes the change's backup while it runs (deleting cancels
// it) and reports whether it still exists unfinished.
func (r *ChangeReconciler) cancelBackup(ctx context.Context, cr *cellv1.ChangeRequest) (bool, error) {
	if cr.Status.Backup == "" || cr.Status.Backup == "none" {
		return false, nil
	}
	var b cellv1.Backup
	if err := r.Get(ctx, client.ObjectKey{Name: cr.Status.Backup}, &b); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if b.Labels[labelRun] != string(cr.UID) || finished(b.Status.Phase) {
		return false, nil
	}
	if b.DeletionTimestamp.IsZero() {
		if err := r.Delete(ctx, &b); client.IgnoreNotFound(err) != nil {
			return false, err
		}
	}
	return true, nil
}

// Actions of a ChangeRequest.
const (
	actionUpdate  = "update"
	actionInstall = "install"
	actionRemove  = "remove"
	actionRestore = "restore"
	actionRestart = "restart"
	// actionIsolate cuts an app off from the network, actionReconnect puts it
	// back (E-463).
	actionIsolate   = "isolate"
	actionReconnect = "reconnect"
	// actionCommand runs one of the app's admin commands (E-531).
	actionCommand = "command"
	// actionDirect reaches the app's files or database directly (E-536).
	actionDirect = "direct"
	// actionCall records an agent's call inside the app that a rule let
	// run by itself (E-608).
	actionCall = "call"
	// actionPassword gives the app's own admin a new password (E-635).
	actionPassword = "password"
	// commandSettle is how long a command that changes or deletes waits
	// before the health check: two of the app's probes.
	commandSettle = time.Minute
)

type (
	setFunc func(ctx context.Context, phase cellv1.RunPhase, msg string, after time.Duration) (ctrl.Result, error)
	endFunc func(ctx context.Context, phase cellv1.RunPhase, msg string) (ctrl.Result, error)
)

// install creates the app with the change's spec, already held by the
// change, so nothing else starts on it before its first health check.
func (r *ChangeReconciler) install(ctx context.Context, cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, holder string, set setFunc, end endFunc) (ctrl.Result, error) {
	if !gone && app.Annotations[lockKey] != holder {
		return end(ctx, cellv1.RunFailed, "There is already an app called "+cr.Spec.App+". Nothing changed. Pick another name.")
	}
	if gone {
		// A removal outlives its app (deleting the data comes last); a new
		// install of the name waits for it instead of adopting the data.
		var changes cellv1.ChangeRequestList
		if err := r.List(ctx, &changes, client.UnsafeDisableDeepCopy); err != nil {
			return ctrl.Result{}, err
		}
		for _, other := range changes.Items {
			if other.Spec.App == cr.Spec.App && other.Spec.Action == actionRemove && other.Status.Phase == cellv1.RunRunning {
				cr.Status.Code = ""
				return set(ctx, cellv1.RunPending, "waiting until the app of this name from before is gone", 5*time.Second)
			}
		}
		if cr.Spec.Patch == nil {
			return end(ctx, cellv1.RunFailed, "There is nothing to install in this. Start the install again.")
		}
		var spec cellv1.AppSpec
		if err := json.Unmarshal(cr.Spec.Patch.Raw, &spec); err != nil {
			return end(ctx, cellv1.RunFailed, "The platform cannot read what to install. Start the install again. Details: "+err.Error())
		}
		// Started before its app exists: deleting the change as it was
		// read while it waited then fails, so no app stays behind it.
		if cr.Status.Phase != cellv1.RunRunning {
			// It starts only where it fits, and waits until it does (E-791):
			// a machine that joins or an app that goes lets it on.
			f, err := roomFor(ctx, apiReader(r.Reader, r), cr.Spec.App, &spec)
			if err != nil {
				return ctrl.Result{}, err
			}
			if f.Fits == room.No && f.Code != room.Placement {
				cr.Status.Code = cellv1.CodeNoRoom
				return set(ctx, cellv1.RunPending, "Waits for room. "+f.Why+" It starts by itself once there is room.", 30*time.Second)
			}
			cr.Status.StartedAt = ptr(metav1.NewTime(r.now()))
			return set(ctx, cellv1.RunRunning, "installing the app", time.Second)
		}
		// Data an earlier install left behind is set up only when its
		// namespace says so; anything else waits for its setup.
		// An app a move brings back is set up: its data comes (E-508).
		movedIn := cr.Labels[cellv1.LabelMovedIn]
		var kept corev1.Namespace
		if err := r.Get(ctx, client.ObjectKey{Name: Namespace(cr.Spec.App)}, &kept); err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		} else if movedIn == "" && (err != nil || !setUp(&kept, &spec)) {
			guardNew(&spec)
		}
		annotations := map[string]string{lockKey: holder}
		if movedIn != "" {
			annotations[cellv1.AnnotationMovedIn] = movedIn
			if b := cr.Annotations[cellv1.AnnotationMovedInBackup]; b != "" {
				annotations[cellv1.AnnotationMovedInBackup] = b
			}
		}
		if by := r.installer(ctx, cr); by != "" {
			annotations[cellv1.AnnotationInstalledBy] = by
		}
		*app = cellv1.App{
			ObjectMeta: metav1.ObjectMeta{Name: cr.Spec.App, Annotations: annotations},
			Spec:       spec,
		}
		if err := r.Create(ctx, app); err != nil {
			if apierrors.IsInvalid(err) {
				return end(ctx, cellv1.RunFailed, "The platform does not take these settings, so nothing was installed. Details: "+err.Error())
			}
			return ctrl.Result{}, err
		}
	}
	now := ptr(metav1.NewTime(r.now()))
	cr.Status.StartedAt, cr.Status.AppUID, cr.Status.Backup = now, string(app.UID), "none"
	cr.Status.AppliedGeneration, cr.Status.AppliedAt = app.Generation, now
	return set(ctx, cellv1.RunRunning, "checking that everything works", 5*time.Second)
}

// guardNew keeps a new company app whose first admin a visitor could claim
// with the cell's admins until one marks its setup done (E-420). A copy
// carries the original's set-up data; a database has no visitors; a
// personal app is its owner's alone anyway.
func guardNew(spec *cellv1.AppSpec) {
	if spec.Owner != "" || spec.CopyOf != nil || spec.Source.Image == nil && spec.Source.Helm == nil || !spec.Claimable() {
		return
	}
	if spec.FirstSignIn == nil {
		spec.FirstSignIn = &cellv1.FirstSignIn{}
	}
	spec.FirstSignIn.Pending = true
}

// installer is the person an install is for (E-420): its requester, or the
// person whose task an agent installed it for; "" when none is known.
func (r *ChangeReconciler) installer(ctx context.Context, cr *cellv1.ChangeRequest) string {
	if cr.Spec.Requester.Kind == "Human" {
		return cr.Spec.Requester.Name
	}
	var t cellv1.Task
	if cr.Spec.Task == "" || r.Get(ctx, client.ObjectKey{Name: cr.Spec.Task}, &t) != nil || t.Spec.Requester.Kind != "Human" {
		return ""
	}
	return t.Spec.Requester.Name
}

// installed ends an install with the app's first health check. An app that
// does not become healthy stays installed for diagnosis.
func (r *ChangeReconciler) installed(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	since := cr.Status.AppliedAt.Time
	if neverRuns(app, cr.Status.AppliedGeneration) {
		f := broken(cr, app)
		f.State = stayed(app)
		return end(ctx, cellv1.RunFailed, f.String())
	}
	// An app that starts with data from a backup is installed once it runs
	// with it (E-908): the data takes as long as it takes, and the restore
	// has its own limits.
	if name := fillName(app); name != "" && cr.Status.CheckedFrom == nil && !app.Spec.Paused {
		var rs cellv1.Restore
		if err := r.Get(ctx, client.ObjectKey{Name: name}, &rs); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		switch rs.Status.Phase {
		case cellv1.RunCompleted:
			if rs.Status.CompletedAt != nil {
				since = rs.Status.CompletedAt.Time
			}
		case cellv1.RunFailed:
			why, raw, _ := strings.Cut(rs.Status.Message, cell.CauseDetails)
			return end(ctx, cellv1.RunFailed, cell.Failure{What: subject(cr, app) + " stopped", Why: "the data did not come back from the backup", State: stayed(app), Raw: cmp.Or(raw, why)}.String())
		case cellv1.RunRunning:
			// Nobody waits for the data of a copy they throw away (E-1250).
			// What another app gets back is its only data: that ends first.
			if app.Spec.CopyOf != nil {
				if res, ended, err := r.makesWay(ctx, cr, app, end); ended || err != nil {
					return res, err
				}
			}
			return set(ctx, cellv1.RunRunning, "bringing the data back from the backup", 5*time.Second)
		default:
			if res, ended, err := r.makesWay(ctx, cr, app, end); ended || err != nil {
				return res, err
			}
			// Not begun: the app is not set up for it yet.
			timeout := fluxGrace + healthDeadline(app, cr.Status.AppliedGeneration)
			if r.now().Sub(since) < timeout {
				return set(ctx, cellv1.RunRunning, "setting the app up for its data", 5*time.Second)
			}
			f := unhealthy(cr, app, cr.Status.AppliedGeneration, timeout)
			if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c == nil || c.Status == metav1.ConditionTrue {
				f.Why, f.Raw = "bringing back its data did not begin", rs.Status.Message
			}
			f.State = stayed(app)
			return end(ctx, cellv1.RunFailed, f.String())
		}
	}
	if ready := appReadyAt(app, cr.Status.AppliedGeneration); cr.Status.CheckedFrom != nil || ready {
		const healthy = "app installed and healthy"
		// A failed check would undo nothing, so the checks hold up nobody:
		// the next change of the app starts now (E-840).
		if cr.Status.CheckedFrom != nil && ready {
			next, err := r.nextWaits(ctx, cr, "")
			if err != nil {
				return ctrl.Result{}, err
			}
			if next {
				return end(ctx, cellv1.RunSucceeded, healthy+"; its checks stopped early, because the next change starts")
			}
		}
		res, err := r.verify(ctx, cr, app, cr.Status.AppliedGeneration, healthy, func(ctx context.Context, f cell.Failure) (ctrl.Result, error) {
			f.State = stayed(app)
			return end(ctx, cellv1.RunFailed, f.String())
		}, set, end)
		// Nothing wakes this change when another one comes.
		if !finished(cr.Status.Phase) && res.RequeueAfter > makeWayEvery {
			res.RequeueAfter = makeWayEvery
		}
		return res, err
	}
	if res, ended, err := r.makesWay(ctx, cr, app, end); ended || err != nil {
		return res, err
	}
	from, err := r.healthFrom(ctx, cr, app, since)
	if err != nil {
		return ctrl.Result{}, err
	}
	if from == nil {
		return set(ctx, cellv1.RunRunning, rollingOut, 5*time.Second)
	}
	timeout := healthDeadline(app, cr.Status.AppliedGeneration)
	if r.now().Sub(from.Time) < timeout {
		return set(ctx, cellv1.RunRunning, "checking that everything works", 5*time.Second)
	}
	f := unhealthy(cr, app, cr.Status.AppliedGeneration, timeout)
	f.State = stayed(app)
	return end(ctx, cellv1.RunFailed, f.String())
}

// makeWayEvery is how often an install in its checks looks for a change of
// its app that waits for it.
const makeWayEvery = 10 * time.Second

// makesWay ends an install whose app someone removes before it runs: nobody
// waits for an app they no longer want (E-1249).
func (r *ChangeReconciler) makesWay(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, end endFunc) (ctrl.Result, bool, error) {
	if removed, err := r.nextWaits(ctx, cr, actionRemove); err != nil || !removed {
		return ctrl.Result{}, false, err
	}
	res, err := end(ctx, cellv1.RunFailed, "The install stopped, because someone removes "+cmp.Or(app.Spec.Title, app.Name)+" again.")
	return res, true, err
}

// nextWaits tells whether another change of cr's app, of the given action if
// any, may run and waits for its turn.
func (r *ChangeReconciler) nextWaits(ctx context.Context, cr *cellv1.ChangeRequest, action string) (bool, error) {
	var all cellv1.ChangeRequestList
	if err := r.List(ctx, &all, client.UnsafeDisableDeepCopy); err != nil {
		return false, err
	}
	for _, o := range all.Items {
		if o.Name != cr.Name && o.Spec.App == cr.Spec.App && (action == "" || o.Spec.Action == action) && o.Status.Phase == cellv1.RunPending && o.DeletionTimestamp.IsZero() {
			return true, nil
		}
	}
	return false, nil
}

// stayForDiagnosis is the state a failed install leaves.
const stayForDiagnosis = "The app stays installed, so an agent can find out why"

// stayed is stayForDiagnosis of app; of a copy, people first want to know
// that the app they copied is as it was.
func stayed(app *cellv1.App) string {
	if app.Spec.CopyOf == nil {
		return stayForDiagnosis
	}
	of := strings.TrimSuffix(cmp.Or(app.Spec.Title, app.Spec.CopyOf.App), " (copy)")
	return of + " itself was not touched. The copy stays, so an agent can find out why; remove it to try again"
}

// broken says why the app never runs as the change made it (neverRuns).
func broken(cr *cellv1.ChangeRequest, app *cellv1.App) cell.Failure {
	c := apimeta.FindStatusCondition(app.Status.Conditions, condWorkload)
	why, raw := cell.PlainCause(string(cell.PartWorkload) + ": " + c.Message)
	return cell.Failure{What: subject(cr, app) + " stopped", Why: why, Raw: raw}
}

// unhealthy says why the app missed its health check (E-519): a step of
// the platform before the workload of an image app, so the change never
// reached the app, or the app itself. A chart's workload generation waits
// for its readiness, so a chart is always the app.
func unhealthy(cr *cellv1.ChangeRequest, app *cellv1.App, gen int64, timeout time.Duration) cell.Failure {
	reason := ""
	if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c != nil {
		reason = c.Message
	}
	why, raw := cell.PlainCause(reason)
	f := cell.TimedOut(subject(cr, app), timeout, "the app did not become healthy, because "+why, "", "")
	if app.Spec.Source.Image != nil && app.Status.WorkloadGeneration < gen {
		f.Why = "the platform could not prepare the app (" + why + "), so the change never reached it"
	}
	f.Raw = raw
	return f
}

// removeApp deletes the app once its backup is done. The change then lets
// go of the app (see Reconcile); nothing new starts on an app that is being
// removed.
func (r *ChangeReconciler) removeApp(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	if cr.Status.AppliedAt == nil {
		// The spec it removes: deleteData reads whose app it was.
		prev, err := json.Marshal(app.Spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		cr.Status.PreviousSpec = &apiextensionsv1.JSON{Raw: prev}
		cr.Status.AppliedAt = ptr(metav1.NewTime(r.now()))
		return set(ctx, cellv1.RunRunning, "removing the app", time.Second)
	}
	// An expiry resumed after an outage may meet an app opened since: the
	// next look at the sign-ins decides again.
	if a := cr.Spec.Approval; a.By == cellv1.PolicyExpiry && app.DeletionTimestamp.IsZero() &&
		(a.At == nil || r.now().Sub(a.At.Time) > expiryFresh) {
		return end(ctx, cellv1.RunFailed, "the app stays: it was opened again, or the decision is too old. The platform looks again by itself")
	}
	if err := r.Delete(ctx, app, client.Preconditions{UID: &app.UID}); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: time.Second}, nil
}

// deleteData ends a removal: with DeleteData, the namespace the removed app
// left behind goes too (volumes, database, secrets).
func (r *ChangeReconciler) deleteData(ctx context.Context, cr *cellv1.ChangeRequest, set setFunc, end endFunc) (ctrl.Result, error) {
	var prev cellv1.AppSpec
	if cr.Status.PreviousSpec != nil {
		if err := json.Unmarshal(cr.Status.PreviousSpec.Raw, &prev); err != nil {
			return end(ctx, cellv1.RunFailed, "The app is removed, its data is still here: what it was does not read any more. Details: "+err.Error())
		}
	}
	// A personal app or a copy took its own namespace and bucket along
	// (E-189, E-318): a namespace here holds what another app left.
	if prev.Owner != "" || prev.CopyOf != nil {
		return end(ctx, cellv1.RunSucceeded, "app and its data removed")
	}
	if !cr.Spec.DeleteData {
		return end(ctx, cellv1.RunSucceeded, "app removed; its data stays in the cell")
	}
	var ns corev1.Namespace
	if err := r.Get(ctx, client.ObjectKey{Name: Namespace(cr.Spec.App)}, &ns); err != nil {
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		// The bucket lives in the object storage, not in the namespace.
		done, err := dropBuckets(ctx, r.Client, apiReader(r.Reader, r), orGarage(r.Buckets), Namespace(cr.Spec.App))
		if err != nil {
			return ctrl.Result{}, err
		}
		if !done {
			return set(ctx, cellv1.RunRunning, "deleting the objects of the app's bucket", time.Second)
		}
		return end(ctx, cellv1.RunSucceeded, "app and its data removed; its backups stay")
	}
	if !ns.DeletionTimestamp.IsZero() {
		return set(ctx, cellv1.RunRunning, "deleting the app's data", 5*time.Second)
	}
	if ns.Labels[cellv1.LabelRetained] != "true" {
		return end(ctx, cellv1.RunFailed, "The app is removed, its data is still here. The cell was not sure it may go, so it kept it. Delete it under Machines and storage.")
	}
	// A reinstall by any path adopts the namespace by applying it without
	// the retained label, which changes its resourceVersion: the delete
	// then conflicts and the next pass finds the app back and keeps the data.
	if err := r.Delete(ctx, &ns, client.Preconditions{UID: &ns.UID, ResourceVersion: &ns.ResourceVersion}); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	return set(ctx, cellv1.RunRunning, "deleting the app's data", 5*time.Second)
}

// restore brings back a backup's data under the change's hold, after the
// change's own backup of the current state. A restore that fails while
// replacing data is rolled back onto that backup, once (E-185).
func (r *ChangeReconciler) restore(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, removing bool, set setFunc, end endFunc) (ctrl.Result, error) {
	// To a moment, only the database comes back (E-534).
	what := "backup " + cr.Spec.Backup
	if cr.Spec.At != nil {
		what = "the database as of " + cr.Spec.At.UTC().Format(cell.Stamp)
	}
	if cr.Status.Restore == "" {
		cr.Status.Restore = cr.Name + "-restore"
		return set(ctx, cellv1.RunRunning, "restoring "+what, time.Second)
	}
	// While rolling back, the message keeps why; the change ends Failed.
	rollback := cr.Status.Restore == cr.Name+"-rollback"
	backup, at, done, restored := cr.Spec.Backup, cr.Spec.At, cellv1.RunSucceeded, what+" restored"
	if rollback {
		backup, at, done, restored = cr.Status.Backup, nil, cellv1.RunFailed, cr.Status.Message+"; backup "+cr.Status.Backup+" restored"
	}
	rs := &cellv1.Restore{
		ObjectMeta: metav1.ObjectMeta{Name: cr.Status.Restore, Labels: runLabels(map[string]string{cellv1.LabelApp: app.Name}, labelChange, cr.Name)},
		Spec:       cellv1.RestoreSpec{App: app.Name, Backup: backup, Change: cr.Name, At: at},
	}
	if ok, err := ensureChild(ctx, r, rs, string(cr.UID)); err != nil || !ok {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	}
	switch rs.Status.Phase {
	case cellv1.RunCompleted:
	case cellv1.RunFailed:
		if rollback {
			return end(ctx, cellv1.RunFailed, cr.Status.Message+"; rollback failed: "+rs.Status.Message)
		}
		if (rs.Status.Step == stepVolumes || rs.Status.Step == stepDatabase) && cr.Status.Backup != "none" {
			cr.Status.Restore = cr.Name + "-rollback"
			return set(ctx, cellv1.RunRunning, fmt.Sprintf("restore failed at step %s (%s), rolling back to backup %s", rs.Status.Step, rs.Status.Message, cr.Status.Backup), time.Second)
		}
		return end(ctx, cellv1.RunFailed, "The backup did not come back. "+rs.Status.Message)
	default:
		if rollback {
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
		return set(ctx, cellv1.RunRunning, "restoring "+what, 5*time.Second)
	}
	if removing {
		return end(ctx, cellv1.RunFailed, restored+", but app "+app.Name+" was removed")
	}
	if appReadyAt(app, app.Generation) {
		restored += ", app healthy"
		if cr.Status.Backup == "none" {
			restored += "; what was there before did not run and could not be copied"
		}
		return end(ctx, done, restored)
	}
	timeout := healthDeadline(app, app.Generation)
	if rs.Status.CompletedAt != nil && r.now().Sub(rs.Status.CompletedAt.Time) > timeout {
		reason := "no condition"
		if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c != nil {
			reason = c.Message
		}
		why, raw := cell.PlainCause(reason)
		state := "Backup " + cr.Status.Backup + " holds the state before the restore"
		if cr.Status.Backup == "none" {
			state = "Its other backups are as they were"
		}
		return end(ctx, cellv1.RunFailed, cell.Failure{What: fmt.Sprintf("%s, but the app is not healthy after %s", restored, cell.Took(timeout)), Why: why,
			State: state, Next: "Ask an agent why the app does not start", Raw: raw}.String())
	}
	if rollback {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	return set(ctx, cellv1.RunRunning, "the backup is back, checking that everything works", 5*time.Second)
}

// restartedAt is the pod template annotation `kubectl rollout restart`
// sets: a new value makes Deployments and StatefulSets roll out new pods.
// Neither the operator nor a chart applies it, so it stays.
const restartedAt = "kubectl.kubernetes.io/restartedAt"

// restartFieldManager owns the annotation a restart sets.
const restartFieldManager = "cell-restart"

// restart rolls out new pods of every workload in the app's namespace, then
// waits until they all run the new template and the app is healthy. Spec
// and data stay as they are, so there is neither backup nor rollback.
func (r *ChangeReconciler) restart(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	if cr.Status.AppliedAt == nil {
		cr.Status.Backup, cr.Status.AppliedAt = "none", ptr(metav1.NewTime(r.now()))
		return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, cr)
	}
	// A restart that failed a check changed neither spec nor data, so the
	// app is not marked as needing attention for it: the agent is asked
	// here, unless the task that proposed it follows it (E-109). The task
	// opens before the status that ends the change is written, so its
	// cause names no measured value or health message: a pass that retries
	// opens no second task.
	verify := func() (ctrl.Result, error) {
		return r.verify(ctx, cr, app, app.Generation, "app restarted and healthy", func(ctx context.Context, f cell.Failure) (ctrl.Result, error) {
			why := f.String()
			if cr.Spec.Task == "" {
				var err error
				if i := slices.IndexFunc(cr.Status.Checks, func(res cellv1.CheckResult) bool { return res.State == checkFailed }); i >= 0 {
					err = r.diagnoseCheck(ctx, cr, i)
				} else {
					err = openDiagnose(ctx, r, app.Name, "change "+cr.Name+": unhealthy again while checked", why+"\n\nThe change: "+cr.Spec.Reason, "")
				}
				if err != nil {
					return ctrl.Result{}, err
				}
			}
			f.State = "Its settings and data are as before, so there is nothing to roll back"
			return end(ctx, cellv1.RunFailed, f.String())
		}, set, end)
	}
	if cr.Status.CheckedFrom != nil {
		return verify()
	}
	// The recorded time and the change's name mark the restart: a pass after
	// an operator restart patches nothing twice and finds its own rollout,
	// and two restarts in the same second still differ.
	stamp := cr.Status.AppliedAt.UTC().Format(time.RFC3339) + " " + cr.Name
	ns := Namespace(app.Name)
	// Past the cache: a workload read before the patch must not count as
	// rolled out.
	rd := apiReader(r.Reader, r)
	var deploys appsv1.DeploymentList
	if err := rd.List(ctx, &deploys, client.InNamespace(ns)); err != nil {
		return ctrl.Result{}, err
	}
	var sets appsv1.StatefulSetList
	if err := rd.List(ctx, &sets, client.InNamespace(ns)); err != nil {
		return ctrl.Result{}, err
	}
	if len(deploys.Items)+len(sets.Items) == 0 {
		return end(ctx, cellv1.RunFailed, app.Name+" has nothing to restart. No part of it runs right now.")
	}
	patch := client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`, restartedAt, stamp))
	done := true
	bump := func(obj client.Object, template map[string]string, rolledOut bool) error {
		if template[restartedAt] != stamp {
			done = false
			return client.IgnoreNotFound(r.Patch(ctx, obj, patch, client.FieldOwner(restartFieldManager)))
		}
		done = done && rolledOut
		return nil
	}
	for i := range deploys.Items {
		d := &deploys.Items[i]
		// The cache keeps its data only in memory (queued jobs, sessions):
		// a restart nobody asked for leaves it running (E-205).
		if d.Name == cacheName && cr.Spec.Approval.By == cellv1.PolicyAutonomy && cr.Spec.AskedFor == "" {
			continue
		}
		if err := bump(d, d.Spec.Template.Annotations, rolledOut(d)); err != nil {
			return ctrl.Result{}, err
		}
	}
	for i := range sets.Items {
		s := &sets.Items[i]
		want, st := replicas(s.Spec.Replicas), s.Status
		if err := bump(s, s.Spec.Template.Annotations, st.ObservedGeneration >= s.Generation &&
			st.UpdatedReplicas == want && st.ReadyReplicas == want && st.CurrentRevision == st.UpdateRevision); err != nil {
			return ctrl.Result{}, err
		}
	}
	// A Ready condition from before the rollout says nothing about the new
	// pods: the app has to pass a health check that started after it.
	if done && cr.Status.RolledOutAt == nil {
		cr.Status.RolledOutAt = ptr(metav1.NewTime(r.now()))
		return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, cr)
	}
	if done && app.Status.RestartChecked == string(cr.UID) && appReadyAt(app, app.Generation) {
		return verify()
	}
	timeout := time.Duration(app.Spec.Health.TimeoutSeconds) * time.Second
	if timeout == 0 {
		timeout = 300 * time.Second
	}
	if r.now().Sub(cr.Status.AppliedAt.Time) < timeout {
		return set(ctx, cellv1.RunRunning, "waiting for the new pods and the health check", 5*time.Second)
	}
	why, raw := "its new pods did not become ready", ""
	if done {
		why = "its health check did not pass after its new pods started"
		if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c != nil && c.Status == metav1.ConditionFalse {
			why, raw = cell.PlainCause(c.Message)
		}
	}
	f := cell.TimedOut(subject(cr, app), timeout, why,
		"Its settings and data are as before, so there is nothing to roll back", "")
	f.Raw = raw
	return end(ctx, cellv1.RunFailed, f.String())
}

// installed is app, or nil while it is not installed.
func installed(app *cellv1.App, gone bool) *cellv1.App {
	if gone {
		return nil
	}
	return app
}

// byPolicy says why a change decided by rule must not run, or "" (E-190,
// E-192, E-205). Admission lets only the API and the operator record one;
// this checks the app it is about. A personal decision runs only on a
// personal app, and a person's only on their own; an expiry only removes
// one; an agent's change only if it applies itself.
func byPolicy(cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, now time.Time) string {
	by := cr.Spec.Approval.By
	if by == cellv1.PolicyAutonomy {
		if cr.Spec.Requester.Kind != "Agent" || cr.Labels[cellv1.LabelDeploy] != "" {
			return "decided by " + by + ", but no agent made the change: a person decides"
		}
		why := cr.Spec.WhyPerson
		if cr.Labels[cell.LabelUpdateForm] != "" {
			why = cr.Spec.WhyPersonCatalog
		}
		if why := why(installed(app, gone)); why != "" {
			return "decided by " + by + ", but " + why + ": a person decides"
		}
		return ""
	}
	if by == cellv1.PolicyMalware {
		switch {
		case cr.Spec.Action != actionIsolate && cr.Spec.Action != actionReconnect || cr.Spec.Requester.Kind != "Operator":
			return by + " only cuts an app off and puts it back after a false alarm"
		case !gone && cr.Spec.Approval.AppUID != string(app.UID):
			return "app " + cr.Spec.App + " was installed again after " + by + " decided"
		case cr.Spec.Action == actionReconnect && (app.Status.Malware == nil || !app.Status.Malware.FalseAlarm || len(cr.Spec.Accepts) > 0):
			return by + " puts an app back only after a false alarm: an admin decides"
		}
		return ""
	}
	if by == cellv1.PolicySensor {
		switch {
		case cr.Spec.Action != actionIsolate || cr.Spec.Requester.Kind != "Operator":
			return by + " only cuts an app off: an admin puts it back"
		case !gone && cr.Spec.Approval.AppUID != string(app.UID):
			return "app " + cr.Spec.App + " was installed again after " + by + " decided"
		}
		return ""
	}
	if by == cellv1.PolicyUpdates {
		return updatePolicy(cr, gone, app, now)
	}
	if by == cellv1.PolicyRoom {
		return roomPolicy(cr, gone, app, now)
	}
	if by == cellv1.PolicySource {
		return sourcePolicy(cr, gone, app, now)
	}
	if by != cellv1.PolicyPersonal && by != cellv1.PolicyExpiry {
		return ""
	}
	owner := ""
	switch {
	case cr.Spec.Action == actionInstall:
		// The install's own app exists while it runs: it holds the app.
		if !gone && app.Annotations[lockKey] != "ChangeRequest/"+cr.Name {
			return "app " + cr.Spec.App + " exists already"
		}
		var spec cellv1.AppSpec
		if cr.Spec.Patch != nil && json.Unmarshal(cr.Spec.Patch.Raw, &spec) == nil {
			owner = spec.Owner
		}
	case !gone:
		owner = app.Spec.Owner
	}
	switch {
	case owner == "":
		return "decided by " + by + ", but app " + cr.Spec.App + " is not personal: an admin decides"
	case by == cellv1.PolicyPersonal && cr.Spec.ForAdmin(installed(app, gone)) != "":
		return "decided by " + by + ", but " + cr.Spec.ForAdmin(installed(app, gone)) + ": an admin decides"
	case by == cellv1.PolicyExpiry && cr.Spec.Action != actionRemove:
		return by + " only removes an app"
	case !gone && cr.Spec.Approval.AppUID != string(app.UID) && (by == cellv1.PolicyExpiry || cr.Spec.Approval.AppUID != ""):
		// A deploy run again names the app it updates (E-195).
		return "app " + cr.Spec.App + " was installed again after " + by + " decided"
	case by == cellv1.PolicyExpiry && (cr.Spec.Approval.At == nil || now.Sub(cr.Spec.Approval.At.Time) > expiryFresh):
		// Its owner may have opened it since: the next pass looks again.
		return by + " decided too long ago; the operator looks again"
	case cr.Spec.Requester.Kind == "Human" && cr.Spec.Requester.Name != owner:
		return "app " + cr.Spec.App + " belongs to " + owner + ", not to " + cr.Spec.Requester.Name + ": an admin decides"
	}
	return ""
}

// pinned says why change cr, made for another state of app, may not run on
// it; "" when it may.
func pinned(cr *cellv1.ChangeRequest, app *cellv1.App) string {
	if g := cr.Annotations[cellv1.AnnotationAppGeneration]; g != "" && g != strconv.FormatInt(app.Generation, 10) {
		return "Someone changed " + app.Name + " meanwhile. This was made for how it was before. Make the change again."
	}
	if u := cr.Annotations[cellv1.AnnotationAppUID]; u != "" && u != string(app.UID) {
		return "This was meant for the " + app.Name + " from before. It was installed again meanwhile. Make the change again."
	}
	return ""
}

// setUp tells whether the namespace an earlier install left holds the same
// app, set up (E-440): another app under the name waits for its own setup.
func setUp(ns *corev1.Namespace, spec *cellv1.AppSpec) bool {
	return ns.DeletionTimestamp == nil && ns.Labels[cellv1.LabelSetUp] == setUpMark(spec)
}

// setUpMark names what an app runs: its image or its chart, hashed to fit a
// label.
func setUpMark(spec *cellv1.AppSpec) string {
	what := ""
	if s := spec.Source; s.Image != nil {
		what = "image " + s.Image.Repository
	} else if s.Helm != nil {
		what = "chart " + s.Helm.Repo + " " + s.Helm.Chart
	}
	sum := sha256.Sum256([]byte(what))
	return hex.EncodeToString(sum[:16])
}
