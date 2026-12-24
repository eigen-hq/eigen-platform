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
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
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
	if err := r.List(ctx, &changes); err != nil {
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

func (r *ChangeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var cr cellv1.ChangeRequest
	if err := r.Get(ctx, req.NamespacedName, &cr); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	holder := "ChangeRequest/" + cr.Name
	// A change backs up before and may restore after: it holds the backup
	// gateway's target from start to end, rollback included.
	lockUser := "change/" + cr.Name
	release := func() error {
		if err := releaseApp(ctx, r, cr.Spec.App, holder); err != nil {
			return err
		}
		return releaseGateway(ctx, r, apiReader(r.Reader, r), lockUser)
	}
	// A started change (it holds the app) is not given up halfway: deleting
	// it waits until it ended. Waiting or ended changes go at once.
	if !cr.DeletionTimestamp.IsZero() && cr.Status.Phase != cellv1.RunRunning {
		if err := release(); err != nil {
			return ctrl.Result{}, err
		}
		if controllerutil.RemoveFinalizer(&cr, changeFinalizer) {
			return ctrl.Result{}, r.Update(ctx, &cr)
		}
		return ctrl.Result{}, nil
	}
	if cr.DeletionTimestamp.IsZero() && controllerutil.AddFinalizer(&cr, changeFinalizer) {
		return ctrl.Result{RequeueAfter: time.Second}, r.Update(ctx, &cr)
	}
	if finished(cr.Status.Phase) {
		if err := release(); err != nil {
			return ctrl.Result{}, err
		}
		var res ctrl.Result
		if cr.Status.Phase == cellv1.RunSucceeded && watching(&cr) != "" {
			var err error
			if res, err = r.watch(ctx, &cr); err != nil {
				return res, err
			}
		} else {
			r.passes.Delete(passKey(&cr))
		}
		// One set aside for another option of its answer or for the
		// agent's revision: the task hears of the other one (E-247, E-527).
		if cr.Status.Phase == cellv1.RunRejected && cr.Spec.Task != "" && !cr.Spec.Approval.SetAside() {
			return r.tellRejected(ctx, &cr)
		}
		if cr.Status.FollowedBy != followTask {
			return res, nil
		}
		follow, err := r.followUp(ctx, &cr)
		if err != nil || res.RequeueAfter == 0 || (follow.RequeueAfter > 0 && follow.RequeueAfter < res.RequeueAfter) {
			return follow, err
		}
		return res, nil
	}
	set := func(phase cellv1.RunPhase, msg string, after time.Duration) (ctrl.Result, error) {
		if cr.Status.Phase == phase && cr.Status.Message == msg {
			return ctrl.Result{RequeueAfter: after}, nil
		}
		cr.Status.Phase, cr.Status.Message = phase, msg
		if phase != cellv1.RunPending {
			cr.Status.Code = ""
		}
		return ctrl.Result{RequeueAfter: after}, r.Status().Update(ctx, &cr)
	}
	end := func(phase cellv1.RunPhase, msg string) (ctrl.Result, error) {
		// The change's backup runs under the change's hold on the app: it is
		// cancelled, its job stopped, before the change lets go of the app.
		if running, err := r.cancelBackup(ctx, &cr); err != nil || running {
			if err != nil {
				return ctrl.Result{}, err
			}
			return set(cr.Status.Phase, "stopping backup "+cr.Status.Backup+" before ending: "+msg, 2*time.Second)
		}
		cr.Status.Phase, cr.Status.Message, cr.Status.Code, cr.Status.FinishedAt = phase, msg, "", ptr(metav1.NewTime(r.now()))
		// The task that proposed the change hears how it went (E-109); a
		// rejected one it hears once, with nothing to follow (E-178).
		switch {
		// A command that only read or added the call waited for: its task
		// read the outcome in its answer (E-531).
		case cr.Spec.Task != "" && phase != cellv1.RunRejected && !quietCommand(&cr):
			cr.Status.FollowedBy = followTask
		case cr.Labels[cellv1.LabelDeploy] != "" && (phase == cellv1.RunFailed || phase == cellv1.RunRolledBack):
			// A deploy's own change: its person hears it there (E-197).
			cr.Status.FollowedBy = followDeploy
		}
		if err := r.Status().Update(ctx, &cr); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, release()
	}
	wait := 5 * time.Second
	if cr.Spec.App == cell.MailBackupKey {
		return r.restoreMail(ctx, &cr, set, end)
	}

	action := cr.Spec.Action
	if action == "" {
		action = actionUpdate
	}
	var app cellv1.App
	err := r.Get(ctx, client.ObjectKey{Name: cr.Spec.App}, &app)
	gone := apierrors.IsNotFound(err)
	if err != nil && !gone {
		return ctrl.Result{}, err
	}
	// A removal that deleted the app goes on without it: its data is next.
	// So does one of the data a removed app left in the cell for a
	// reinstall (E-564).
	leftover := cr.Labels[cellv1.LabelLeftover] == "true"
	removed := action == actionRemove && (cr.Status.AppliedAt != nil || gone && leftover && cr.Spec.DeleteData)
	if !gone && leftover {
		return end(cellv1.RunFailed, "Nothing was deleted. "+cr.Spec.App+" was installed again and uses this data.")
	}
	if gone && action != actionInstall && !removed {
		return end(cellv1.RunFailed, cr.Spec.App+" is not here any more. It was removed, so nothing changed.")
	}

	removing := !gone && !app.DeletionTimestamp.IsZero()
	// Cutting an app off and putting it back change neither spec nor data:
	// they wait for no other operation (E-463).
	fencing := action == actionIsolate || action == actionReconnect
	if fencing && cr.Status.Phase == cellv1.RunRunning {
		switch {
		case removing:
			return end(cellv1.RunFailed, "Nothing changed. "+app.Name+" was removed while this ran.")
		case cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID):
			return end(cellv1.RunFailed, "This was meant for the "+app.Name+" from before. It was removed and installed again meanwhile. If you still want this, start it again.")
		case action == actionIsolate:
			return r.isolate(ctx, &cr, &app, set, end)
		}
		return r.reconnect(ctx, &cr, &app, set, end)
	}
	if cr.Status.Phase != cellv1.RunRunning {
		if from := copiedFrom(&cr); from != "" {
			if err := r.Get(ctx, client.ObjectKey{Name: from}, &cellv1.App{}); apierrors.IsNotFound(err) {
				return end(cellv1.RunFailed, "There is nothing to copy any more. The original, "+from+", was removed.")
			} else if err != nil {
				return ctrl.Result{}, err
			}
		}
		switch {
		case removing:
			return end(cellv1.RunFailed, "Nothing changed. "+app.Name+" is just being removed.")
		case cr.Spec.Approval.By == cellv1.PolicySettled:
			return end(cellv1.RunRejected, "Nothing was changed. The problem this was for is gone: "+cr.Spec.Approval.Reason+".")
		case cr.Spec.Approval.Decision == "Rejected":
			return end(cellv1.RunRejected, "rejected by "+cr.Spec.Approval.By)
		case cr.Spec.Approval.Required && cr.Spec.Approval.Decision != "Approved":
			return set(cellv1.RunWaitingForApproval, "waiting for approval", 0)
		}
		if (cr.Spec.Approval.By == cellv1.PolicyMalware || cr.Spec.Approval.By == cellv1.PolicySensor) && !gone {
			// The check wrote what it decided on just before the change.
			if err := apiReader(r.Reader, r).Get(ctx, client.ObjectKeyFromObject(&app), &app); err != nil {
				return ctrl.Result{}, err
			}
		}
		if why := byPolicy(&cr, gone, &app, r.now()); why != "" {
			return end(cellv1.RunFailed, why)
		}
		if gone && removed {
			cr.Status.StartedAt = ptr(metav1.NewTime(r.now()))
			return set(cellv1.RunRunning, "deleting the data the app left", time.Second)
		}
		if cr.Spec.Approval.By == cellv1.PolicySource {
			// The app's or the cell's choice may have changed since.
			var d cellv1.Deploy
			ok, err := false, r.Get(ctx, client.ObjectKey{Name: cr.Labels[cellv1.LabelDeploy]}, &d)
			if err == nil {
				ok, err = sourceApplies(ctx, r, &d)
			}
			if client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
			if !ok {
				return end(cellv1.RunFailed, "This update did not go in. "+app.Name+" no longer takes updates by itself. Start it again if you want it.")
			}
		}
		switch action {
		case actionInstall:
			return r.install(ctx, &cr, gone, &app, holder, set, end)
		case actionIsolate:
			return r.isolate(ctx, &cr, &app, set, end)
		case actionReconnect:
			return r.reconnect(ctx, &cr, &app, set, end)
		}
		// A restart neither backs up nor restores: it needs no target; nor
		// does a personal app, which has no backups (E-189), nor a command
		// that only reads or adds (E-531), nor a new admin password (E-635).
		if action != actionRestart && action != actionPassword && !app.Spec.OwnTrial() && !quietCommand(&cr) {
			if why, err := acquireGateway(ctx, r, apiReader(r.Reader, r), lockUser); err != nil || why != "" {
				if err != nil {
					return ctrl.Result{}, err
				}
				return set(cellv1.RunPending, why, wait)
			}
		}
		ok, current, err := acquireApp(ctx, r, &app, holder)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !ok {
			return set(cellv1.RunPending, "waiting for "+current, wait)
		}
		// A manager decides for an app of their departments. The app as it
		// is now, read past the cache, must be that app, and as it is and as
		// the change makes it, still one of them.
		if scope := cr.Spec.Approval.Scope; scope != nil {
			var now cellv1.App
			if err := apiReader(r.Reader, r).Get(ctx, client.ObjectKey{Name: app.Name}, &now); err != nil {
				return ctrl.Result{}, err
			}
			if string(now.UID) != cr.Spec.Approval.AppUID {
				return end(cellv1.RunFailed, "This was meant for the "+app.Name+" from before. It was installed again after "+cr.Spec.Approval.By+" said yes. Ask for the change again.")
			}
			ok := cellv1.Within(scope, now.Spec.Access.Groups)
			if ok && cr.Spec.Patch != nil {
				cur, err := json.Marshal(now.Spec)
				if err != nil {
					return ctrl.Result{}, err
				}
				spec, err := patched(cur, cr.Spec.Patch.Raw)
				if err != nil {
					return end(cellv1.RunFailed, err.Error())
				}
				ok = cellv1.Within(scope, spec.Access.Groups)
				if ok && (cellv1.OpensPorts(app.Name, now.Spec.Access, spec.Access) || cellv1.AddsSFU(&now.Spec, &spec)) {
					return end(cellv1.RunFailed, "This needs an admin's yes. It opens "+app.Name+" further than the departments of "+cr.Spec.Approval.By+". Ask for the change again, for an admin.")
				}
				if ok && cellv1.GrantsPlatformAPI(now.Spec.Access, spec.Access) {
					return end(cellv1.RunFailed, "This needs an admin's yes. "+app.Name+" could do more in the platform for people, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if b := cellv1.GrantsAppTools(now.Spec.Access, spec.Access); ok && b != "" {
					return end(cellv1.RunFailed, "This needs an admin's yes. "+app.Name+" could use "+b+" for more people, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if ok && cellv1.WidensReach(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. It opens "+app.Name+" to people outside the departments of "+cr.Spec.Approval.By+". Ask for the change again, for an admin.")
				}
				if ok && cellv1.AddsCommandRules(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. Agents could act in "+app.Name+" without asking, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if ok && cellv1.SetsReset(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. It decides how "+app.Name+" gets a new admin password, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if ok && cellv1.AddsMailboxes(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. "+app.Name+" could read and send people's mail, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if ok && cellv1.AddsModelTraces(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. Others could read what people write to the AI in "+app.Name+", and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if ok && cellv1.ReadsMore(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. Everyone who may open "+app.Name+" would find all that is in it, also what others keep private there, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
				if ok && cellv1.AddsTraces(&now.Spec, &spec) {
					return end(cellv1.RunFailed, "This needs an admin's yes. "+app.Name+" could read what people and agents write to each other, and "+cr.Spec.Approval.By+" may not allow that. Ask for the change again, for an admin.")
				}
			}
			if !ok {
				return end(cellv1.RunFailed, "This needs an admin's yes. More people use "+app.Name+" by now than the departments of "+cr.Spec.Approval.By+". Ask for the change again, for an admin.")
			}
		}
		// A deploy's update changes the app the deploy pins, also after an
		// admin's approval, which pins nothing (E-195).
		if dep := cr.Labels[cellv1.LabelDeploy]; dep != "" {
			var d cellv1.Deploy
			if err := r.Get(ctx, client.ObjectKey{Name: dep}, &d); err != nil {
				if apierrors.IsNotFound(err) {
					return end(cellv1.RunFailed, "Nothing changed. The install this belongs to is not there any more.")
				}
				return ctrl.Result{}, err
			}
			if pin := d.Spec.Start; pin != nil && pin.AppUID != "" {
				var now cellv1.App
				if err := apiReader(r.Reader, r).Get(ctx, client.ObjectKey{Name: app.Name}, &now); err != nil {
					return ctrl.Result{}, err
				}
				if string(now.UID) != pin.AppUID {
					return end(cellv1.RunFailed, "This was meant for the "+app.Name+" from before. It was installed again meanwhile. Start the update again.")
				}
			}
		}
		cr.Status.StartedAt, cr.Status.AppUID = ptr(metav1.NewTime(r.now())), string(app.UID)
		if action == actionRestart {
			return set(cellv1.RunRunning, "restarting the app", time.Second)
		}
		if action == actionPassword {
			return set(cellv1.RunRunning, "making a new admin password", time.Second)
		}
		if quietCommand(&cr) {
			return set(cellv1.RunRunning, "running "+cr.Spec.Command.Says(), time.Second)
		}
		if quietDirect(&cr) {
			return set(cellv1.RunRunning, "starting the direct access", time.Second)
		}
		if fileRestore(&cr) {
			return set(cellv1.RunRunning, "bringing back a file from backup "+cr.Spec.Backup, time.Second)
		}
		return set(cellv1.RunRunning, "backing up", time.Second)
	}
	if action == actionInstall && cr.Status.AppliedAt == nil {
		// Started; its app is not created yet, or not recorded.
		return r.install(ctx, &cr, gone, &app, holder, set, end)
	}
	if gone && action == actionInstall {
		// The cache may not show the app this change just created yet. A
		// deleted app keeps its finalizer until this change ends, so an app
		// that stays gone was forced out.
		if cr.Status.AppliedAt != nil && r.now().Sub(cr.Status.AppliedAt.Time) < time.Minute {
			return set(cellv1.RunRunning, "checking that everything works", time.Second)
		}
		return end(cellv1.RunFailed, "The install did not finish. "+cr.Spec.App+" was removed while it ran.")
	}
	if gone {
		return r.deleteData(ctx, &cr, set, end)
	}
	if cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID) {
		return end(cellv1.RunFailed, "This was meant for the "+app.Name+" from before. It was removed and installed again meanwhile. If you still want this, start it again.")
	}
	if removed && removing {
		// Removal waits for running operations: let go of the app.
		if err := releaseApp(ctx, r, app.Name, holder); err != nil {
			return ctrl.Result{}, err
		}
		return set(cellv1.RunRunning, "waiting for the app to be removed", wait)
	}
	// Removing the app ends the change; only a restore that is replacing
	// data runs to its end first.
	if removing && cr.Status.Restore == "" {
		return end(cellv1.RunFailed, "Nothing changed. "+app.Name+" was removed while this ran.")
	}
	if action == actionInstall {
		return r.installed(ctx, &cr, &app, set, end)
	}
	if action == actionRestart {
		return r.restart(ctx, &cr, &app, set, end)
	}
	if action == actionPassword {
		return r.newPassword(ctx, &cr, &app, end)
	}
	if quietCommand(&cr) {
		return r.command(ctx, &cr, &app, set, end)
	}
	if quietDirect(&cr) {
		return r.direct(ctx, &cr, &app, set, end)
	}
	if fileRestore(&cr) {
		return r.restoreFile(ctx, &cr, &app, set, end)
	}

	// A change made for another state of the app ends before its backup,
	// and again right before its snapshot.
	if cr.Status.PreviousSpec == nil {
		if why := pinned(&cr, &app); why != "" {
			return end(cellv1.RunFailed, why)
		}
	}

	// 1. Rollback point.
	if cr.Status.Backup == "" {
		cr.Status.Backup = "none"
		// A paused app's data has not changed since its pause backed it up,
		// and its database sleeps (E-569): its start or removal takes none.
		// Any other change still takes one, also one approved before the pause.
		start := false
		if p := cr.Spec.Patch; p != nil {
			paused, ok := cellv1.PausePatch(p.Raw)
			start = ok && !paused
		}
		// Neither does a change that never reaches the data (E-910).
		if app.Backed() && (!app.Spec.Paused || !start && action != actionRemove) && !cr.Spec.AroundApp(app.Spec) {
			// A target that cannot be read is the backup's to report.
			target, err := loadTarget(ctx, apiReader(r.Reader, r))
			if err != nil || target != nil || cr.Spec.NeedsCopy(&app) {
				cr.Status.Backup = cr.Name + "-pre"
			}
		}
		return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, &cr)
	}
	if cr.Status.PreviousSpec == nil && cr.Status.Backup != "none" {
		// The backup can wait forever for a volume lost with a machine: the
		// app's move (E-229) goes first. Checked before the backup is made,
		// so ending (which cancels it) never makes it again, and only until
		// the change's restore starts (a restore change keeps no previous spec).
		if cr.Status.Restore == "" {
			if machine, err := moveWaiting(ctx, apiReader(r.Reader, r), app.Name); err != nil || machine != "" {
				if err != nil {
					return ctrl.Result{}, err
				}
				return end(cellv1.RunFailed, "Nothing changed. "+app.Name+" is just moving away from "+machine+", which is gone. Try again once it has arrived.")
			}
		}
		// Bound to this change's UID: a backup left by an earlier change of
		// the same name is replaced, never taken as this change's.
		b := &cellv1.Backup{
			ObjectMeta: metav1.ObjectMeta{Name: cr.Status.Backup, Labels: runLabels(map[string]string{cellv1.LabelApp: app.Name}, labelChange, cr.Name)},
			Spec:       cellv1.BackupSpec{App: app.Name, Reason: "pre-change"},
		}
		if ok, err := ensureChild(ctx, r, b, string(cr.UID)); err != nil || !ok {
			return ctrl.Result{RequeueAfter: wait}, err
		}
		switch b.Status.Phase {
		case cellv1.RunCompleted:
		case cellv1.RunFailed:
			return end(cellv1.RunFailed, cell.Failure{What: subject(&cr, &app) + " did not start", Why: "the backup before it failed", State: "Nothing changed"}.String()+" "+b.Status.Message)
		default:
			return set(cellv1.RunRunning, "backing up", wait)
		}
	}

	switch action {
	case actionRemove:
		return r.removeApp(ctx, &cr, &app, set, end)
	case actionRestore:
		return r.restore(ctx, &cr, &app, removing, set, end)
	case actionCommand:
		// Ran once, the health check and its rollback follow as for an
		// update: the spec stays, a failure restores the backup.
		if cr.Status.AppliedGeneration == 0 {
			return r.command(ctx, &cr, &app, set, end)
		}
	case actionDirect:
		if cr.Status.AppliedGeneration == 0 {
			return r.direct(ctx, &cr, &app, set, end)
		}
	case actionCall:
		// Backed up, the platform API sends the call; the health check
		// follows as for a command (E-618).
		if cr.Status.AppliedGeneration == 0 {
			return r.call(ctx, &cr, &app, set, end)
		}
	}

	// 2. The change itself. The original spec is recorded before the app
	// is touched, so a restart in between resumes instead of losing it.
	if cr.Status.PreviousSpec == nil {
		if cr.Spec.Patch == nil {
			return end(cellv1.RunFailed, "There is nothing to change in this. Ask for the change again.")
		}
		if why := pinned(&cr, &app); why != "" {
			return end(cellv1.RunFailed, why)
		}
		prev, err := json.Marshal(app.Spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		cr.Status.PreviousSpec, cr.Status.BaseGeneration = &apiextensionsv1.JSON{Raw: prev}, app.Generation
		cr.Status.Message = "applying the change"
		return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, &cr)
	}
	if cr.Status.AppliedGeneration == 0 {
		var spec cellv1.AppSpec
		var err error
		if w := cr.Spec.Replace; w != nil {
			err = json.Unmarshal(w.Raw, &spec)
		} else {
			spec, err = patched(cr.Status.PreviousSpec.Raw, cr.Spec.Patch.Raw)
		}
		if err != nil {
			return end(cellv1.RunFailed, err.Error())
		}
		cur, err := json.Marshal(app.Spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		if want, _ := json.Marshal(spec); !sameJSON(cur, want) {
			// The spec is made from the snapshot: an edit since would be
			// lost. The update below fails when one comes in meanwhile.
			if app.Generation != cr.Status.BaseGeneration {
				return end(cellv1.RunFailed, "Someone changed "+app.Name+" meanwhile. This was made for how it was before. Make the change again.")
			}
			if cr.Spec.ByPerson() {
				app.Choose(spec)
			}
			app.Spec = spec
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, cellv1.AnnotationChange, string(cr.UID))
			if err := r.Update(ctx, &app); err != nil {
				if apierrors.IsInvalid(err) {
					return end(cellv1.RunFailed, "patched spec rejected: "+err.Error())
				}
				return ctrl.Result{}, err
			}
		} else if app.Generation != cr.Status.BaseGeneration &&
			(app.Annotations[cellv1.AnnotationChange] != string(cr.UID) || app.Generation != cr.Status.BaseGeneration+1) {
			// The spec is as this change would make it, but another writer
			// made it so: not this change's to check or roll back.
			return end(cellv1.RunFailed, "Someone changed "+app.Name+" meanwhile. This was made for how it was before. Make the change again.")
		}
		if app.Generation == cr.Status.BaseGeneration {
			return end(cellv1.RunSucceeded, "nothing to change")
		}
		cr.Status.AppliedGeneration, cr.Status.AppliedAt = app.Generation, ptr(metav1.NewTime(r.now()))
		cr.Status.Message = "checking that everything works"
		return ctrl.Result{RequeueAfter: wait}, r.Status().Update(ctx, &cr)
	}

	// 3. Health check and checks, or rollback once the app had its time.
	if cr.Status.Restore == "" {
		rollback := func(f cell.Failure) (ctrl.Result, error) {
			// Record the decision first: a restart from here on resumes the
			// rollback instead of mistaking the reverted app for success.
			cr.Status.Restore = rollbackRestore(&cr)
			f.State = rollingBack
			if cr.Status.Restore == "none" {
				// From here on the health window of the previous spec.
				cr.Status.HealthFrom = ptr(metav1.NewTime(r.now()))
				if cr.Status.Backup != "none" {
					f.State += " The data stays as it is; backup " + cr.Status.Backup + " holds it from before."
				}
			}
			cr.Status.Message = f.String()
			return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, &cr)
		}
		if cr.Spec.Action == actionCommand || cr.Spec.Action == actionDirect || cr.Spec.Action == actionCall {
			// The spec stays, so the app's Ready says how it was before the
			// command until its next probe, every 30 s while healthy.
			if left := commandSettle - r.now().Sub(cr.Status.AppliedAt.Time); left > 0 {
				return set(cellv1.RunRunning, "checking that everything works", left)
			}
		}
		if cr.Status.CheckedFrom != nil || appReadyAt(&app, cr.Status.AppliedGeneration) {
			healthy := "app healthy with the change"
			if cr.Spec.Action == actionCall {
				healthy = callDone(&cr)
			}
			return r.verify(ctx, &cr, &app, cr.Status.AppliedGeneration, healthy, rollback, set, end)
		}
		from, err := r.healthFrom(ctx, &cr, &app, cr.Status.AppliedAt.Time)
		if err != nil {
			return ctrl.Result{}, err
		}
		if from == nil {
			return set(cellv1.RunRunning, rollingOut, wait)
		}
		timeout := healthDeadline(&app, cr.Status.AppliedGeneration)
		if r.now().Sub(from.Time) < timeout {
			return set(cellv1.RunRunning, "checking that everything works", wait)
		}
		return rollback(unhealthy(&cr, &app, cr.Status.AppliedGeneration, timeout))
	}

	// 4. Rollback: previous spec, then the data of the backup. What the
	// change grew keeps its size: a volume does not shrink (E-383).
	var prev cellv1.AppSpec
	if err := json.Unmarshal(cr.Status.PreviousSpec.Raw, &prev); err != nil {
		return ctrl.Result{}, err
	}
	prev.KeepSizes(app.Spec)
	want, err := json.Marshal(prev)
	if err != nil {
		return ctrl.Result{}, err
	}
	if cur, err := json.Marshal(app.Spec); err != nil {
		return ctrl.Result{}, err
	} else if !sameJSON(cur, want) {
		app.Spec = prev
		if err := r.Update(ctx, &app); err != nil {
			// Refused once, refused every time: end, so the app's next
			// change, its removal too, does not wait behind this one.
			if apierrors.IsInvalid(err) {
				return end(cellv1.RunFailed, strings.Replace(cr.Status.Message, rollingBack, "The cell refused the previous version ("+err.Error()+"). Restore the backup from before the change, or ask an agent.", 1))
			}
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	if cr.Status.Restore != "none" {
		rs := &cellv1.Restore{
			ObjectMeta: metav1.ObjectMeta{Name: cr.Status.Restore, Labels: runLabels(map[string]string{cellv1.LabelApp: app.Name}, labelChange, cr.Name)},
			Spec:       cellv1.RestoreSpec{App: app.Name, Backup: cr.Status.Backup, Change: cr.Name},
		}
		if ok, err := ensureChild(ctx, r, rs, string(cr.UID)); err != nil || !ok {
			return ctrl.Result{RequeueAfter: wait}, err
		}
		switch rs.Status.Phase {
		case cellv1.RunCompleted:
		case cellv1.RunFailed:
			// A restore that failed at its start has put the data back.
			msg := "Putting the data from before back failed too: " + rs.Status.Message + "."
			if rs.Status.Step == stepStart {
				msg = "The data from before is back, but the app was not started again. " + rs.Status.Message
			}
			return end(cellv1.RunFailed, strings.Replace(cr.Status.Message, rollingBack, msg, 1))
		default:
			return ctrl.Result{RequeueAfter: wait}, nil
		}
	}
	if removing {
		return end(cellv1.RunFailed, strings.Replace(cr.Status.Message, rollingBack, "The app was removed meanwhile.", 1))
	}
	if appReadyAt(&app, app.Generation) && app.Spec.Version == app.Status.Version {
		return end(cellv1.RunRolledBack, strings.Replace(cr.Status.Message, rollingBack, "The app is back on "+cmp.Or(app.Status.Version, "the version before")+".", 1))
	}
	// A move of the app off a gone machine waits for its lock (E-229):
	// the rollback is done, the app's health comes with the move.
	if machine, err := moveWaiting(ctx, apiReader(r.Reader, r), app.Name); err != nil || machine != "" {
		if err != nil {
			return ctrl.Result{}, err
		}
		return end(cellv1.RunFailed, strings.Replace(cr.Status.Message, rollingBack, "The previous version is back, and the app moves off "+machine+", which is gone.", 1))
	}
	// Without a restore the previous spec may not run on what the change
	// left: after Flux's grace and its window, as a change gets them
	// (healthFrom), the change ends, so a person can restore.
	if cr.Status.Restore == "none" && cr.Status.HealthFrom != nil && r.now().Sub(cr.Status.HealthFrom.Time) >= fluxGrace+healthDeadline(&app, app.Generation) {
		return end(cellv1.RunFailed, notHealthyEither(cr.Status.Message))
	}
	return ctrl.Result{RequeueAfter: wait}, nil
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
	setFunc func(phase cellv1.RunPhase, msg string, after time.Duration) (ctrl.Result, error)
	endFunc func(phase cellv1.RunPhase, msg string) (ctrl.Result, error)
)

// install creates the app with the change's spec, already held by the
// change, so nothing else starts on it before its first health check.
func (r *ChangeReconciler) install(ctx context.Context, cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, holder string, set setFunc, end endFunc) (ctrl.Result, error) {
	if !gone && app.Annotations[lockKey] != holder {
		return end(cellv1.RunFailed, "There is already an app called "+cr.Spec.App+". Nothing changed. Pick another name.")
	}
	if gone {
		// A removal outlives its app (deleting the data comes last); a new
		// install of the name waits for it instead of adopting the data.
		var changes cellv1.ChangeRequestList
		if err := r.List(ctx, &changes); err != nil {
			return ctrl.Result{}, err
		}
		for _, other := range changes.Items {
			if other.Spec.App == cr.Spec.App && other.Spec.Action == actionRemove && other.Status.Phase == cellv1.RunRunning {
				cr.Status.Code = ""
				return set(cellv1.RunPending, "waiting for ChangeRequest/"+other.Name+" to finish removing the app", 5*time.Second)
			}
		}
		if cr.Spec.Patch == nil {
			return end(cellv1.RunFailed, "There is nothing to install in this. Start the install again.")
		}
		var spec cellv1.AppSpec
		if err := json.Unmarshal(cr.Spec.Patch.Raw, &spec); err != nil {
			return end(cellv1.RunFailed, "spec: "+err.Error())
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
				return set(cellv1.RunPending, "Waits for room. "+f.Why+" It starts by itself once there is room.", 30*time.Second)
			}
			cr.Status.StartedAt = ptr(metav1.NewTime(r.now()))
			return set(cellv1.RunRunning, "installing the app", time.Second)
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
				return end(cellv1.RunFailed, "spec rejected: "+err.Error())
			}
			return ctrl.Result{}, err
		}
	}
	now := ptr(metav1.NewTime(r.now()))
	cr.Status.StartedAt, cr.Status.AppUID, cr.Status.Backup = now, string(app.UID), "none"
	cr.Status.AppliedGeneration, cr.Status.AppliedAt = app.Generation, now
	return set(cellv1.RunRunning, "checking that everything works", 5*time.Second)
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
			return end(cellv1.RunFailed, cell.Failure{What: subject(cr, app) + " stopped", Why: "the data did not come back from the backup", State: stayed(app), Raw: cmp.Or(raw, why)}.String())
		case cellv1.RunRunning:
			return set(cellv1.RunRunning, "bringing the data back from the backup", 5*time.Second)
		default:
			// Not begun: the app is not set up for it yet.
			timeout := fluxGrace + healthDeadline(app, cr.Status.AppliedGeneration)
			if r.now().Sub(since) < timeout {
				return set(cellv1.RunRunning, "setting the app up for its data", 5*time.Second)
			}
			f := unhealthy(cr, app, cr.Status.AppliedGeneration, timeout)
			if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c == nil || c.Status == metav1.ConditionTrue {
				f.Why, f.Raw = "bringing back its data did not begin", rs.Status.Message
			}
			f.State = stayed(app)
			return end(cellv1.RunFailed, f.String())
		}
	}
	if ready := appReadyAt(app, cr.Status.AppliedGeneration); cr.Status.CheckedFrom != nil || ready {
		const healthy = "app installed and healthy"
		// A failed check would undo nothing, so the checks hold up nobody:
		// the next change of the app starts now (E-840).
		if cr.Status.CheckedFrom != nil && ready {
			next, err := r.nextWaits(ctx, cr)
			if err != nil {
				return ctrl.Result{}, err
			}
			if next {
				return end(cellv1.RunSucceeded, healthy+"; its checks stopped early, because the next change starts")
			}
		}
		res, err := r.verify(ctx, cr, app, cr.Status.AppliedGeneration, healthy, func(f cell.Failure) (ctrl.Result, error) {
			f.State = stayed(app)
			return end(cellv1.RunFailed, f.String())
		}, set, end)
		// Nothing wakes this change when another one comes.
		if !finished(cr.Status.Phase) && res.RequeueAfter > makeWayEvery {
			res.RequeueAfter = makeWayEvery
		}
		return res, err
	}
	from, err := r.healthFrom(ctx, cr, app, since)
	if err != nil {
		return ctrl.Result{}, err
	}
	if from == nil {
		return set(cellv1.RunRunning, rollingOut, 5*time.Second)
	}
	timeout := healthDeadline(app, cr.Status.AppliedGeneration)
	if r.now().Sub(from.Time) < timeout {
		return set(cellv1.RunRunning, "checking that everything works", 5*time.Second)
	}
	f := unhealthy(cr, app, cr.Status.AppliedGeneration, timeout)
	f.State = stayed(app)
	return end(cellv1.RunFailed, f.String())
}

// makeWayEvery is how often an install in its checks looks for a change of
// its app that waits for it.
const makeWayEvery = 10 * time.Second

// nextWaits tells whether another change of cr's app may run and waits for
// its turn.
func (r *ChangeReconciler) nextWaits(ctx context.Context, cr *cellv1.ChangeRequest) (bool, error) {
	var all cellv1.ChangeRequestList
	if err := r.List(ctx, &all); err != nil {
		return false, err
	}
	for _, o := range all.Items {
		if o.Name != cr.Name && o.Spec.App == cr.Spec.App && o.Status.Phase == cellv1.RunPending && o.DeletionTimestamp.IsZero() {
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
		return set(cellv1.RunRunning, "removing the app", time.Second)
	}
	// An expiry resumed after an outage may meet an app opened since: the
	// next look at the sign-ins decides again.
	if a := cr.Spec.Approval; a.By == cellv1.PolicyExpiry && app.DeletionTimestamp.IsZero() &&
		(a.At == nil || r.now().Sub(a.At.Time) > expiryFresh) {
		return end(cellv1.RunFailed, a.By+" decided too long ago, the app stays; the operator looks again")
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
			return end(cellv1.RunFailed, "app removed, but its spec does not read: "+err.Error())
		}
	}
	// A personal app or a copy took its own namespace and bucket along
	// (E-189, E-318): a namespace here holds what another app left.
	if prev.Owner != "" || prev.CopyOf != nil {
		return end(cellv1.RunSucceeded, "app and its data removed")
	}
	if !cr.Spec.DeleteData {
		return end(cellv1.RunSucceeded, "app removed; its data stays in the cell")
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
			return set(cellv1.RunRunning, "deleting the objects of the app's bucket", time.Second)
		}
		return end(cellv1.RunSucceeded, "app and its data removed; its backups stay")
	}
	if !ns.DeletionTimestamp.IsZero() {
		return set(cellv1.RunRunning, "deleting the app's data", 5*time.Second)
	}
	if ns.Labels[cellv1.LabelRetained] != "true" {
		return end(cellv1.RunFailed, "The app is removed, its data is still here. The cell was not sure it may go, so it kept it. Delete it under Machines and storage.")
	}
	// A reinstall by any path adopts the namespace by applying it without
	// the retained label, which changes its resourceVersion: the delete
	// then conflicts and the next pass finds the app back and keeps the data.
	if err := r.Delete(ctx, &ns, client.Preconditions{UID: &ns.UID, ResourceVersion: &ns.ResourceVersion}); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	return set(cellv1.RunRunning, "deleting the app's data", 5*time.Second)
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
		return set(cellv1.RunRunning, "restoring "+what, time.Second)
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
			return end(cellv1.RunFailed, cr.Status.Message+"; rollback failed: "+rs.Status.Message)
		}
		if (rs.Status.Step == stepVolumes || rs.Status.Step == stepDatabase) && cr.Status.Backup != "none" {
			cr.Status.Restore = cr.Name + "-rollback"
			return set(cellv1.RunRunning, fmt.Sprintf("restore failed at step %s (%s), rolling back to backup %s", rs.Status.Step, rs.Status.Message, cr.Status.Backup), time.Second)
		}
		return end(cellv1.RunFailed, "The backup did not come back. "+rs.Status.Message)
	default:
		if rollback {
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
		return set(cellv1.RunRunning, "restoring "+what, 5*time.Second)
	}
	if removing {
		return end(cellv1.RunFailed, restored+", but app "+app.Name+" was removed")
	}
	if appReadyAt(app, app.Generation) {
		return end(done, restored+", app healthy")
	}
	timeout := healthDeadline(app, app.Generation)
	if rs.Status.CompletedAt != nil && r.now().Sub(rs.Status.CompletedAt.Time) > timeout {
		reason := "no condition"
		if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c != nil {
			reason = c.Message
		}
		why, raw := cell.PlainCause(reason)
		return end(cellv1.RunFailed, cell.Failure{What: fmt.Sprintf("%s, but the app is not healthy after %s", restored, cell.Took(timeout)), Why: why,
			State: "Backup " + cr.Status.Backup + " holds the state before the restore", Next: "Ask an agent why the app does not start", Raw: raw}.String())
	}
	if rollback {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	return set(cellv1.RunRunning, "the backup is back, checking that everything works", 5*time.Second)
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
		return r.verify(ctx, cr, app, app.Generation, "app restarted and healthy", func(f cell.Failure) (ctrl.Result, error) {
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
			return end(cellv1.RunFailed, f.String())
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
		return end(cellv1.RunFailed, app.Name+" has nothing to restart. No part of it runs right now.")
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
		return set(cellv1.RunRunning, "waiting for the new pods and the health check", 5*time.Second)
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
	return end(cellv1.RunFailed, f.String())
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
		switch {
		case cr.Spec.Requester.Kind != "Agent" || cr.Labels[cellv1.LabelDeploy] != "":
			return "decided by " + by + ", but no agent made the change: a person decides"
		case cr.Spec.WhyPerson(installed(app, gone)) != "":
			return "decided by " + by + ", but " + cr.Spec.WhyPerson(installed(app, gone)) + ": a person decides"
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
