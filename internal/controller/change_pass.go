package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// errNext is what a step of a pass returns when it has nothing left to do:
// the next step goes on. Any other answer ends the pass.
var errNext = errors.New("the next step goes on")

// steps runs the steps of a pass in order until one ends it.
func steps(ctx context.Context, all ...func(context.Context) (ctrl.Result, error)) (ctrl.Result, error) {
	for _, step := range all {
		if res, err := step(ctx); !errors.Is(err, errNext) {
			return res, err
		}
	}
	return ctrl.Result{}, errNext
}

// removeWithin is how long a change waits for its app to be gone: longer than
// a chart's uninstall may take, with what it retries.
const removeWithin = time.Hour

// changeWait is how long a change waits for what it cannot watch.
const changeWait = 5 * time.Second

// changePass is one look at one change: the change, its app as the look
// found it, and how the change's state is written down.
type changePass struct {
	*ChangeReconciler
	cr *cellv1.ChangeRequest
	// holder holds the app, lockUser the backup gateway's target. A change
	// backs up before and may restore after: it holds the target from start
	// to end, rollback included.
	holder, lockUser string

	// What load found.
	action string
	app    *cellv1.App
	// gone: there is no app of this name. removing: it is just being removed.
	gone, removing bool
	// removed: the change's removal deleted the app and goes on with its data.
	removed bool
	// fencing changes neither spec nor data: it waits for no other operation (E-463).
	fencing bool
}

func (r *ChangeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var cr cellv1.ChangeRequest
	if err := r.Get(ctx, req.NamespacedName, &cr); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	p := &changePass{ChangeReconciler: r, cr: &cr, holder: "ChangeRequest/" + cr.Name, lockUser: "change/" + cr.Name}
	res, err := steps(ctx, p.leave, p.ended, p.mail, p.load, p.fence, p.begin, p.resume,
		p.pull, p.rollbackPoint, p.backUp, p.act, p.snapshot, p.apply, p.check, p.rollBack)
	if errors.Is(err, errNext) {
		return ctrl.Result{RequeueAfter: changeWait}, nil
	}
	return res, err
}

// release lets go of the app and the backup target.
func (p *changePass) release(ctx context.Context) error {
	if err := releaseApp(ctx, p, p.app, p.cr.Spec.App, p.holder); err != nil {
		return err
	}
	return releaseGateway(ctx, p, apiReader(p.Reader, p), p.lockUser)
}

// set writes down where the change is and looks again after a while.
func (p *changePass) set(ctx context.Context, phase cellv1.RunPhase, msg string, after time.Duration) (ctrl.Result, error) {
	if p.cr.Status.Phase == phase && p.cr.Status.Message == msg {
		return ctrl.Result{RequeueAfter: after}, nil
	}
	p.cr.Status.Phase, p.cr.Status.Message = phase, msg
	if phase != cellv1.RunPending {
		p.cr.Status.Code = ""
	}
	return ctrl.Result{RequeueAfter: after}, p.Status().Update(ctx, p.cr)
}

// end writes down how the change went and lets go of the app.
func (p *changePass) end(ctx context.Context, phase cellv1.RunPhase, msg string) (ctrl.Result, error) {
	// The change's backup runs under the change's hold on the app: it is
	// cancelled, its job stopped, before the change lets go of the app.
	if running, err := p.cancelBackup(ctx, p.cr); err != nil || running {
		if err != nil {
			return ctrl.Result{}, err
		}
		return p.set(ctx, p.cr.Status.Phase, "stopping backup "+p.cr.Status.Backup+" before ending: "+msg, 2*time.Second)
	}
	p.cr.Status.Phase, p.cr.Status.Message, p.cr.Status.Code, p.cr.Status.FinishedAt = phase, msg, "", ptr(metav1.NewTime(p.now()))
	// The task that proposed the change hears how it went (E-109); a
	// rejected one it hears once, with nothing to follow (E-178).
	switch {
	// A command that only read or added the call waited for: its task
	// read the outcome in its answer (E-531), unless it waited for its turn
	// longer than the call did (E-1289).
	case p.cr.Spec.Task != "" && phase != cellv1.RunRejected && (!quietCommand(p.cr) || p.cr.Annotations[cellv1.AnnotationAfter] != ""):
		p.cr.Status.FollowedBy = followTask
	case p.cr.Labels[cellv1.LabelDeploy] != "" && (phase == cellv1.RunFailed || phase == cellv1.RunRolledBack):
		// A deploy's own change: its person hears it there (E-197).
		p.cr.Status.FollowedBy = followDeploy
	}
	if err := p.Status().Update(ctx, p.cr); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, p.release(ctx)
}

// leave lets a deleted change go, and holds a new one until it ended.
func (p *changePass) leave(ctx context.Context) (ctrl.Result, error) {
	// A started change (it holds the app) is not given up halfway: deleting
	// it waits until it ended. Waiting or ended changes go at once.
	if !p.cr.DeletionTimestamp.IsZero() && p.cr.Status.Phase != cellv1.RunRunning {
		if err := p.release(ctx); err != nil {
			return ctrl.Result{}, err
		}
		if controllerutil.RemoveFinalizer(p.cr, changeFinalizer) {
			return ctrl.Result{}, p.Update(ctx, p.cr)
		}
		return ctrl.Result{}, nil
	}
	if p.cr.DeletionTimestamp.IsZero() && controllerutil.AddFinalizer(p.cr, changeFinalizer) {
		return ctrl.Result{RequeueAfter: time.Second}, p.Update(ctx, p.cr)
	}
	return ctrl.Result{}, errNext
}

// ended is all that is left to do for a change that ended: watch what it
// changed for a while and tell the task that made it.
func (p *changePass) ended(ctx context.Context) (ctrl.Result, error) {
	if !finished(p.cr.Status.Phase) {
		return ctrl.Result{}, errNext
	}
	if err := p.release(ctx); err != nil {
		return ctrl.Result{}, err
	}
	var res ctrl.Result
	if p.cr.Status.Phase == cellv1.RunSucceeded && watching(p.cr) != "" {
		var err error
		if res, err = p.watch(ctx, p.cr); err != nil {
			return res, err
		}
	} else {
		p.passes.Delete(passKey(p.cr))
	}
	// One set aside for another option of its answer or for the
	// agent's revision: the task hears of the other one (E-247, E-527).
	if p.cr.Status.Phase == cellv1.RunRejected && p.cr.Spec.Task != "" && !p.cr.Spec.Approval.SetAside() {
		return p.tellRejected(ctx, p.cr)
	}
	if p.cr.Status.FollowedBy != followTask {
		return res, nil
	}
	follow, err := p.followUp(ctx, p.cr)
	if err != nil || res.RequeueAfter == 0 || (follow.RequeueAfter > 0 && follow.RequeueAfter < res.RequeueAfter) {
		return follow, err
	}
	return res, nil
}

// mail runs a change of the mail server's store, which is no app.
func (p *changePass) mail(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Spec.App != cell.MailBackupKey {
		return ctrl.Result{}, errNext
	}
	return p.restoreMail(ctx, p.cr, p.set, p.end)
}

// load finds the change's app and what a missing one means.
func (p *changePass) load(ctx context.Context) (ctrl.Result, error) {
	p.action, p.app = cmp.Or(p.cr.Spec.Action, actionUpdate), &cellv1.App{}
	err := p.Get(ctx, client.ObjectKey{Name: p.cr.Spec.App}, p.app)
	p.gone = apierrors.IsNotFound(err)
	if err != nil && !p.gone {
		return ctrl.Result{}, err
	}
	// A removal that deleted the app goes on without it: its data is next.
	// So does one of the data a removed app left in the cell for a
	// reinstall (E-564).
	leftover := p.cr.Labels[cellv1.LabelLeftover] == "true"
	p.removed = p.action == actionRemove && (p.cr.Status.AppliedAt != nil || p.gone && leftover && p.cr.Spec.DeleteData)
	if !p.gone && leftover {
		return p.end(ctx, cellv1.RunFailed, "Nothing was deleted. "+p.cr.Spec.App+" was installed again and uses this data.")
	}
	if p.gone && p.action != actionInstall && !p.removed {
		return p.end(ctx, cellv1.RunFailed, p.cr.Spec.App+" is not here any more. It was removed, so nothing changed.")
	}
	p.removing = !p.gone && !p.app.DeletionTimestamp.IsZero()
	p.fencing = p.action == actionIsolate || p.action == actionReconnect
	return ctrl.Result{}, errNext
}

// fence cuts the app off or puts it back once the change started.
func (p *changePass) fence(ctx context.Context) (ctrl.Result, error) {
	if !p.fencing || p.cr.Status.Phase != cellv1.RunRunning {
		return ctrl.Result{}, errNext
	}
	switch {
	case p.removing:
		return p.end(ctx, cellv1.RunFailed, "Nothing changed. "+p.app.Name+" was removed while this ran.")
	case p.cr.Status.AppUID != "" && p.cr.Status.AppUID != string(p.app.UID):
		return p.end(ctx, cellv1.RunFailed, "This was meant for the "+p.app.Name+" from before. It was removed and installed again meanwhile. If you still want this, start it again.")
	case p.action == actionIsolate:
		return p.isolate(ctx, p.cr, p.app, p.set, p.end)
	}
	return p.reconnect(ctx, p.cr, p.app, p.set, p.end)
}

// begin starts a change that waits: once it may, nothing else holds the
// app and the app is still the one it is for.
func (p *changePass) begin(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.Phase == cellv1.RunRunning {
		return ctrl.Result{}, errNext
	}
	if from := copiedFrom(p.cr); from != "" {
		if err := p.Get(ctx, client.ObjectKey{Name: from}, &cellv1.App{}); apierrors.IsNotFound(err) {
			return p.end(ctx, cellv1.RunFailed, "There is nothing to copy any more. The original, "+from+", was removed.")
		} else if err != nil {
			return ctrl.Result{}, err
		}
	}
	switch {
	case p.removing:
		return p.end(ctx, cellv1.RunFailed, "Nothing changed. "+p.app.Name+" is just being removed.")
	case p.cr.Spec.Approval.By == cellv1.PolicySettled:
		return p.end(ctx, cellv1.RunRejected, "Nothing was changed. The problem this was for is gone: "+p.cr.Spec.Approval.Reason+".")
	case p.cr.Spec.Approval.Decision == "Rejected":
		return p.end(ctx, cellv1.RunRejected, "rejected by "+p.cr.Spec.Approval.By)
	case p.cr.Spec.Approval.Required && p.cr.Spec.Approval.Decision != "Approved":
		return p.set(ctx, cellv1.RunWaitingForApproval, "waiting for approval", 0)
	}
	if (p.cr.Spec.Approval.By == cellv1.PolicyMalware || p.cr.Spec.Approval.By == cellv1.PolicySensor) && !p.gone {
		// The check wrote what it decided on just before the change.
		if err := apiReader(p.Reader, p).Get(ctx, client.ObjectKeyFromObject(p.app), p.app); err != nil {
			return ctrl.Result{}, err
		}
	}
	if why := byPolicy(p.cr, p.gone, p.app, p.now()); why != "" {
		return p.end(ctx, cellv1.RunFailed, why)
	}
	if stopped, err := p.taskStopped(ctx); err != nil {
		return ctrl.Result{}, err
	} else if stopped {
		return p.neverStarts(ctx, "This did not start, because the work it belongs to was stopped. Nothing changed.")
	}
	if turn, res, err := p.itsTurn(ctx); err != nil || !turn {
		return res, err
	}
	if p.gone && p.removed {
		p.cr.Status.StartedAt = ptr(metav1.NewTime(p.now()))
		return p.set(ctx, cellv1.RunRunning, "deleting the data the app left", time.Second)
	}
	if ok, err := p.sourceApplies(ctx); err != nil {
		return ctrl.Result{}, err
	} else if !ok {
		return p.end(ctx, cellv1.RunFailed, "This update did not go in. "+p.app.Name+" no longer takes updates by itself. Start it again if you want it.")
	}
	switch p.action {
	case actionInstall:
		return p.install(ctx, p.cr, p.gone, p.app, p.holder, p.set, p.end)
	case actionIsolate:
		return p.isolate(ctx, p.cr, p.app, p.set, p.end)
	case actionReconnect:
		return p.reconnect(ctx, p.cr, p.app, p.set, p.end)
	}
	// A restart neither backs up nor restores: it needs no target; nor
	// does a personal app, which has no backups (E-189), nor a command
	// that only reads or adds (E-531), nor a new admin password (E-635).
	if p.action != actionRestart && p.action != actionPassword && !p.app.Spec.OwnTrial() && !quietCommand(p.cr) {
		if why, err := acquireGateway(ctx, p, apiReader(p.Reader, p), p.lockUser); err != nil || why != "" {
			if err != nil {
				return ctrl.Result{}, err
			}
			return p.set(ctx, cellv1.RunPending, why, changeWait)
		}
	}
	ok, current, err := acquireApp(ctx, p, p.app, p.holder)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ok {
		return p.set(ctx, cellv1.RunPending, "waiting for "+current, changeWait)
	}
	for _, refused := range []func(context.Context) (string, error){p.outOfScope, p.otherApp, p.unfilled} {
		if why, err := refused(ctx); err != nil {
			return ctrl.Result{}, err
		} else if why != "" {
			return p.end(ctx, cellv1.RunFailed, why)
		}
	}
	return p.begun(ctx)
}

// itsTurn tells whether the change of the app that the same request had before
// this one ended well (E-1289). When it did not, this one never starts: what it builds on is
// not there. The task hears of the one that failed, and that is enough.
func (p *changePass) itsTurn(ctx context.Context) (bool, ctrl.Result, error) {
	name := p.cr.Annotations[cellv1.AnnotationAfter]
	if name == "" {
		return true, ctrl.Result{}, nil
	}
	var before cellv1.ChangeRequest
	if err := p.Get(ctx, client.ObjectKey{Name: name}, &before); err != nil {
		return apierrors.IsNotFound(err), ctrl.Result{}, client.IgnoreNotFound(err)
	}
	switch {
	case !finished(before.Status.Phase):
		res, err := p.set(ctx, cellv1.RunPending, "starts right after the step before it", changeWait)
		return false, res, err
	case before.Status.Phase == cellv1.RunSucceeded:
		// It was made for the app from before that step: what the step left is
		// no change by someone else.
		left := before.Annotations[cellv1.AnnotationAppGeneration]
		if g := before.Status.AppliedGeneration; g > 0 {
			left = strconv.FormatInt(g, 10)
		}
		made := p.cr.Annotations[cellv1.AnnotationAppGeneration]
		if made != "" && made != left && left == strconv.FormatInt(p.app.Generation, 10) {
			p.cr.Annotations[cellv1.AnnotationAppGeneration] = left
			return false, ctrl.Result{RequeueAfter: time.Second}, p.Update(ctx, p.cr)
		}
		return true, ctrl.Result{}, nil
	}
	res, err := p.neverStarts(ctx, "This did not start, because the step before it did not work. Nothing changed.")
	return false, res, err
}

// neverStarts ends a change that did nothing yet; its task hears nothing of it.
func (p *changePass) neverStarts(ctx context.Context, why string) (ctrl.Result, error) {
	p.cr.Status.Phase, p.cr.Status.Code, p.cr.Status.FinishedAt = cellv1.RunFailed, cellv1.CodeStepBefore, ptr(metav1.NewTime(p.now()))
	p.cr.Status.Message = why
	return ctrl.Result{}, p.Status().Update(ctx, p.cr)
}

// taskStopped tells whether the change's task was stopped after the yes to
// the change: then what did not start yet stays undone, whatever it waits for.
// A change no person said yes to never starts while its task is stopped: the
// stop may come first, while the API still records what the agent sent just
// before. The task is read past the cache, which may not know of a stop from
// this very second. Cutting an app off guards the cell and goes on.
func (p *changePass) taskStopped(ctx context.Context) (bool, error) {
	if p.cr.Spec.Task == "" || p.fencing {
		return false, nil
	}
	var t cellv1.Task
	if err := apiReader(p.Reader, p).Get(ctx, client.ObjectKey{Name: p.cr.Spec.Task}, &t); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if p.cr.Spec.Approval.By == cellv1.PolicyAutonomy {
		return t.Status.Stopped != nil, nil
	}
	yes := &p.cr.CreationTimestamp
	if at := p.cr.Spec.Approval.At; yes.Before(at) {
		yes = at
	}
	return t.Status.Stopped != nil && !t.Status.Stopped.At.Before(yes), nil
}

// begun writes down that the change runs and what it does first.
func (p *changePass) begun(ctx context.Context) (ctrl.Result, error) {
	p.cr.Status.StartedAt, p.cr.Status.AppUID = ptr(metav1.NewTime(p.now())), string(p.app.UID)
	if p.action == actionRestart {
		return p.set(ctx, cellv1.RunRunning, "restarting the app", time.Second)
	}
	if p.action == actionPassword {
		return p.set(ctx, cellv1.RunRunning, "making a new admin password", time.Second)
	}
	if quietCommand(p.cr) {
		return p.set(ctx, cellv1.RunRunning, "running "+p.cr.Spec.Command.Says(), time.Second)
	}
	if quietDirect(p.cr) {
		return p.set(ctx, cellv1.RunRunning, "starting the direct access", time.Second)
	}
	if fileRestore(p.cr) {
		return p.set(ctx, cellv1.RunRunning, "restoring a file from backup "+p.cr.Spec.Backup, time.Second)
	}
	return p.set(ctx, cellv1.RunRunning, "backing up", time.Second)
}

// sourceApplies reports whether an update an app's source brought by itself
// still may: the app's or the cell's choice may have changed since.
func (p *changePass) sourceApplies(ctx context.Context) (bool, error) {
	if p.cr.Spec.Approval.By != cellv1.PolicySource {
		return true, nil
	}
	var d cellv1.Deploy
	ok, err := false, p.Get(ctx, client.ObjectKey{Name: p.cr.Labels[cellv1.LabelDeploy]}, &d)
	if err == nil {
		ok, err = sourceApplies(ctx, p, &d)
	}
	return ok, client.IgnoreNotFound(err)
}

// outOfScope says why a manager's yes does not carry the change: a manager
// decides for an app of their departments. The app as it is now, read past
// the cache, must be that app, and as it is and as the change makes it,
// still one of them.
func (p *changePass) outOfScope(ctx context.Context) (string, error) {
	scope := p.cr.Spec.Approval.Scope
	if scope == nil {
		return "", nil
	}
	var now cellv1.App
	if err := apiReader(p.Reader, p).Get(ctx, client.ObjectKey{Name: p.app.Name}, &now); err != nil {
		return "", err
	}
	name, by := p.app.Name, p.cr.Spec.Approval.By
	if string(now.UID) != p.cr.Spec.Approval.AppUID {
		return "This was meant for the " + name + " from before. It was installed again after " + by + " said yes. Ask for the change again.", nil
	}
	const wider = "This needs an admin's approval. "
	outside := wider + "More people use " + name + " by now than the departments of " + by + ". Ask for the change again, for an admin."
	if !cellv1.Within(scope, now.Spec.Access.Groups) {
		return outside, nil
	}
	if p.cr.Spec.Patch == nil {
		return "", nil
	}
	cur, err := json.Marshal(now.Spec)
	if err != nil {
		return "", err
	}
	spec, err := patched(cur, p.cr.Spec.Patch.Raw)
	if err != nil {
		return err.Error(), nil
	}
	if !cellv1.Within(scope, spec.Access.Groups) {
		return outside, nil
	}
	mayNot := ", and " + by + " may not allow that. Ask for the change again, for an admin."
	tools := cellv1.GrantsAppTools(now.Spec.Access, spec.Access)
	found := "all that is in it, also what others keep private there"
	if spec.Knowledge != nil && len(spec.Knowledge.Shared) > 0 {
		found = "in Knowledge what everyone sees there"
	}
	for _, w := range []struct {
		widens bool
		why    string
	}{
		{cellv1.OpensPorts(name, now.Spec.Access, spec.Access) || cellv1.AddsSFU(&now.Spec, &spec),
			"It opens " + name + " further than the departments of " + by + ". Ask for the change again, for an admin."},
		{cellv1.GrantsPlatformAPI(now.Spec.Access, spec.Access), name + " could do more in the platform for people" + mayNot},
		{tools != "", name + " could use " + tools + " for more people" + mayNot},
		{cellv1.WidensReach(&now.Spec, &spec), "It opens " + name + " to people outside the departments of " + by + ". Ask for the change again, for an admin."},
		{cellv1.AddsCommandRules(&now.Spec, &spec), "Agents could act in " + name + " without asking" + mayNot},
		{cellv1.SetsReset(&now.Spec, &spec), "It decides how " + name + " gets a new admin password" + mayNot},
		{cellv1.AddsMailboxes(&now.Spec, &spec), name + " could read and send people's mail" + mayNot},
		{cellv1.AddsModelTraces(&now.Spec, &spec), "Others could read what people write to the AI in " + name + mayNot},
		{cellv1.ReadsMore(&now.Spec, &spec), "Everyone who may open " + name + " would find " + found + mayNot},
		{cellv1.AddsTraces(&now.Spec, &spec), name + " could read what people and agents write to each other" + mayNot},
	} {
		if w.widens {
			return wider + w.why, nil
		}
	}
	return "", nil
}

// otherApp says why a deploy's update does not go in: it changes the app
// the deploy pins, also after an admin's approval, which pins nothing (E-195).
func (p *changePass) otherApp(ctx context.Context) (string, error) {
	dep := p.cr.Labels[cellv1.LabelDeploy]
	if dep == "" {
		return "", nil
	}
	var d cellv1.Deploy
	if err := p.Get(ctx, client.ObjectKey{Name: dep}, &d); err != nil {
		if apierrors.IsNotFound(err) {
			return "Nothing changed. The install this belongs to is not there any more.", nil
		}
		return "", err
	}
	pin := d.Spec.Start
	if pin == nil || pin.AppUID == "" {
		return "", nil
	}
	var now cellv1.App
	if err := apiReader(p.Reader, p).Get(ctx, client.ObjectKey{Name: p.app.Name}, &now); err != nil {
		return "", err
	}
	if string(now.UID) != pin.AppUID {
		return "This was meant for the " + p.app.Name + " from before. It was installed again meanwhile. Start the update again.", nil
	}
	return "", nil
}

// unfilled says why a change does not go in: afterwards the app would read
// something the cell has no value for, and stop. Better before its backup
// than as an outage the rollback ends (E-1171).
func (p *changePass) unfilled(context.Context) (string, error) {
	next, ok, err := p.cr.Spec.Next(p.app)
	if !ok || err != nil {
		return "", nil // it changes no setting, or apply says why it cannot
	}
	is := cellv1.App{ObjectMeta: p.app.ObjectMeta, Spec: next}
	at := is.Unfilled()
	if at == "" || p.app.Unfilled() != "" {
		return "", nil
	}
	name := cmp.Or(p.app.Spec.Title, p.app.Name)
	return "Nothing was changed, and " + name + " runs on as before. One of the new settings needs " + cellv1.Lacks(at) + ". " + name + " does not have that and would have stopped. Details: no value for " + at, nil
}

// resume goes on with a change that runs: it ends one whose app went or was
// replaced, and runs the actions that need no rollback point.
func (p *changePass) resume(ctx context.Context) (ctrl.Result, error) {
	if p.action == actionInstall && p.cr.Status.AppliedAt == nil {
		// Started; its app is not created yet, or not recorded.
		return p.install(ctx, p.cr, p.gone, p.app, p.holder, p.set, p.end)
	}
	if p.gone && p.action == actionInstall {
		// The cache may not show the app this change just created yet. A
		// deleted app keeps its finalizer until this change ends, so an app
		// that stays gone was forced out.
		if p.cr.Status.AppliedAt != nil && p.now().Sub(p.cr.Status.AppliedAt.Time) < time.Minute {
			return p.set(ctx, cellv1.RunRunning, "checking that everything works", time.Second)
		}
		return p.end(ctx, cellv1.RunFailed, "The install did not finish. "+p.cr.Spec.App+" was removed while it ran.")
	}
	if p.gone {
		return p.deleteData(ctx, p.cr, p.set, p.end)
	}
	if p.cr.Status.AppUID != "" && p.cr.Status.AppUID != string(p.app.UID) {
		return p.end(ctx, cellv1.RunFailed, "This was meant for the "+p.app.Name+" from before. It was removed and installed again meanwhile. If you still want this, start it again.")
	}
	if p.removed && p.removing {
		// Removal waits for running operations: let go of the app, and of the
		// backup target, which it needs no more.
		if err := p.release(ctx); err != nil {
			return ctrl.Result{}, err
		}
		// What the app's own uninstall holds up may never come: the change
		// ends, the operator goes on with the removal (E-1243).
		if p.now().Sub(p.app.DeletionTimestamp.Time) > removeWithin {
			return p.end(ctx, cellv1.RunFailed, cell.Failure{What: subject(p.cr, p.app) + " did not finish", Why: "a part of it has not gone within " + cell.Took(removeWithin),
				State: "Its data is still there, and the platform keeps trying to remove the rest", Next: "Ask an agent what holds it up"}.String())
		}
		return p.set(ctx, cellv1.RunRunning, "waiting for the app to be removed", changeWait)
	}
	// Removing the app ends the change; only a restore that is replacing
	// data runs to its end first.
	if p.removing && p.cr.Status.Restore == "" {
		return p.end(ctx, cellv1.RunFailed, "Nothing changed. "+p.app.Name+" was removed while this ran.")
	}
	if p.action == actionInstall {
		return p.installed(ctx, p.cr, p.app, p.set, p.end)
	}
	if p.action == actionRestart {
		return p.restart(ctx, p.cr, p.app, p.set, p.end)
	}
	if p.action == actionPassword {
		return p.newPassword(ctx, p.cr, p.app, p.end)
	}
	if quietCommand(p.cr) {
		return p.command(ctx, p.cr, p.app, p.set, p.end)
	}
	if quietDirect(p.cr) {
		return p.direct(ctx, p.cr, p.app, p.set, p.end)
	}
	if fileRestore(p.cr) {
		return p.restoreFile(ctx, p.cr, p.app, p.set, p.end)
	}
	return ctrl.Result{}, errNext
}

// rollbackPoint decides whether the change backs the app up first.
func (p *changePass) rollbackPoint(ctx context.Context) (ctrl.Result, error) {
	// A change made for another state of the app ends before its backup,
	// and again right before its snapshot.
	if p.cr.Status.PreviousSpec == nil {
		if why := pinned(p.cr, p.app); why != "" {
			return p.end(ctx, cellv1.RunFailed, why)
		}
	}
	if p.cr.Status.Backup == "" {
		p.cr.Status.Backup = "none"
		// A paused app's data has not changed since its pause backed it up,
		// and its database sleeps (E-569): its start or removal takes none.
		// Any other change still takes one, also one approved before the pause.
		start := false
		if patch := p.cr.Spec.Patch; patch != nil {
			paused, ok := cellv1.PausePatch(patch.Raw)
			start = ok && !paused
		}
		// Neither does a change that never reaches the data (E-910).
		if p.app.Backed() && (!p.app.Spec.Paused || !start && p.action != actionRemove) && !p.cr.Spec.AroundApp(p.app.Spec) {
			// A target that cannot be read is the backup's to report.
			target, err := loadTarget(ctx, apiReader(p.Reader, p))
			if err != nil || target != nil || p.cr.Spec.NeedsCopy(p.app) {
				p.cr.Status.Backup = p.cr.Name + "-pre"
			}
		}
		return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.cr)
	}
	return ctrl.Result{}, errNext
}

// backUp waits for the backup the change rolls back to.
func (p *changePass) backUp(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.PreviousSpec != nil || p.cr.Status.Backup == "none" {
		return ctrl.Result{}, errNext
	}
	// The backup can wait forever for a volume lost with a machine: the
	// app's move (E-229) goes first. Checked before the backup is made,
	// so ending (which cancels it) never makes it again, and only until
	// the change's restore starts (a restore change keeps no previous spec).
	if p.cr.Status.Restore == "" {
		if machine, err := moveWaiting(ctx, apiReader(p.Reader, p), p.app.Name); err != nil || machine != "" {
			if err != nil {
				return ctrl.Result{}, err
			}
			return p.end(ctx, cellv1.RunFailed, "Nothing changed. "+p.app.Name+" is just moving away from "+machine+", which is gone. Try again once it has arrived.")
		}
	}
	// Bound to this change's UID: a backup left by an earlier change of
	// the same name is replaced, never taken as this change's.
	b := &cellv1.Backup{
		ObjectMeta: metav1.ObjectMeta{Name: p.cr.Status.Backup, Labels: runLabels(map[string]string{cellv1.LabelApp: p.app.Name}, labelChange, p.cr.Name)},
		Spec:       cellv1.BackupSpec{App: p.app.Name, Reason: preChange},
	}
	if ok, err := ensureChild(ctx, p, b, string(p.cr.UID)); err != nil || !ok {
		return ctrl.Result{RequeueAfter: changeWait}, err
	}
	switch b.Status.Phase {
	case cellv1.RunCompleted:
	case cellv1.RunFailed:
		if p.goesWithout() {
			p.cr.Status.Backup, p.cr.Status.Message = "none", "no copy of the app as it is could be made; going on without"
			return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.cr)
		}
		f := cell.Failure{What: subject(p.cr, p.app) + " did not start", Why: "the backup before it failed", State: "Nothing changed"}
		if p.action == actionRemove {
			f.Next = "Remove it and keep its data. If you are sure that nobody needs the data, delete it afterwards under Storage"
		}
		return p.end(ctx, cellv1.RunFailed, f.String()+" "+b.Status.Message)
	default:
		return p.set(ctx, cellv1.RunRunning, "backing up", changeWait)
	}
	return ctrl.Result{}, errNext
}

// goesWithout tells whether the change goes on though the backup before it
// failed (E-1243): an app that does not run cannot always be backed up, and it
// is brought back, set right, paused or removed because it does not run.
func (p *changePass) goesWithout() bool {
	broken, spec := !isReady(p.app), p.cr.Spec
	switch p.action {
	case actionRestore:
		return broken
	case actionRemove:
		// What is removed stays in the cell, unless its data goes too.
		return !spec.DeleteData
	}
	if spec.NeedsCopy(p.app) {
		return false
	}
	if spec.Patch != nil {
		if paused, ok := cellv1.PausePatch(spec.Patch.Raw); ok && paused {
			return true
		}
	}
	return broken
}

// isReady tells whether the app passed its last health check.
func isReady(app *cellv1.App) bool {
	return apimeta.IsStatusConditionTrue(app.Status.Conditions, condReady)
}

// act runs the actions that are no change of the spec.
func (p *changePass) act(ctx context.Context) (ctrl.Result, error) {
	switch p.action {
	case actionRemove:
		return p.removeApp(ctx, p.cr, p.app, p.set, p.end)
	case actionRestore:
		return p.restore(ctx, p.cr, p.app, p.removing, p.set, p.end)
	case actionCommand:
		// Ran once, the health check and its rollback follow as for an
		// update: the spec stays, a failure restores the backup.
		if p.cr.Status.AppliedGeneration == 0 {
			return p.command(ctx, p.cr, p.app, p.set, p.end)
		}
	case actionDirect:
		if p.cr.Status.AppliedGeneration == 0 {
			return p.direct(ctx, p.cr, p.app, p.set, p.end)
		}
	case actionCall:
		// Backed up, the platform API sends the call; the health check
		// follows as for a command (E-618).
		if p.cr.Status.AppliedGeneration == 0 {
			return p.call(ctx, p.cr, p.app, p.set, p.end)
		}
	}
	return ctrl.Result{}, errNext
}

// snapshot records the original spec before the app is touched, so a
// restart in between resumes instead of losing it.
func (p *changePass) snapshot(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.PreviousSpec != nil {
		return ctrl.Result{}, errNext
	}
	if p.cr.Spec.Patch == nil {
		return p.end(ctx, cellv1.RunFailed, "There is nothing to change in this. Ask for the change again.")
	}
	if why := pinned(p.cr, p.app); why != "" {
		return p.end(ctx, cellv1.RunFailed, why)
	}
	prev, err := json.Marshal(p.app.Spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	p.cr.Status.PreviousSpec, p.cr.Status.BaseGeneration = &apiextensionsv1.JSON{Raw: prev}, p.app.Generation
	p.cr.Status.Message = "applying the change"
	return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.cr)
}

// apply writes the changed spec to the app.
func (p *changePass) apply(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.AppliedGeneration != 0 {
		return ctrl.Result{}, errNext
	}
	var spec cellv1.AppSpec
	var err error
	if w := p.cr.Spec.Replace; w != nil {
		err = json.Unmarshal(w.Raw, &spec)
	} else {
		spec, err = patched(p.cr.Status.PreviousSpec.Raw, p.cr.Spec.Patch.Raw)
	}
	if err != nil {
		return p.end(ctx, cellv1.RunFailed, err.Error())
	}
	cur, err := json.Marshal(p.app.Spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	if want, _ := json.Marshal(spec); !sameJSON(cur, want) {
		// The spec is made from the snapshot: an edit since would be
		// lost. The update below fails when one comes in meanwhile.
		if p.app.Generation != p.cr.Status.BaseGeneration {
			return p.end(ctx, cellv1.RunFailed, "Someone changed "+p.app.Name+" meanwhile. This was made for how it was before. Make the change again.")
		}
		// What an update brought from the catalog is nobody's choice (E-1170).
		if p.cr.Spec.ByPerson() && p.cr.Labels[cell.LabelUpdateForm] == "" {
			p.app.Choose(spec)
		} else if p.cr.Spec.Requester.Kind == "Agent" {
			// An agent renames an app only once a person agreed: the name is
			// theirs (E-1250).
			named := *p.app.Spec.DeepCopy()
			named.Title = spec.Title
			p.app.Choose(named)
		}
		p.app.Spec = spec
		metav1.SetMetaDataAnnotation(&p.app.ObjectMeta, cellv1.AnnotationChange, string(p.cr.UID))
		if err := p.Update(ctx, p.app); err != nil {
			if apierrors.IsInvalid(err) {
				return p.end(ctx, cellv1.RunFailed, "patched spec rejected: "+err.Error())
			}
			return ctrl.Result{}, err
		}
	} else if p.app.Generation != p.cr.Status.BaseGeneration &&
		(p.app.Annotations[cellv1.AnnotationChange] != string(p.cr.UID) || p.app.Generation != p.cr.Status.BaseGeneration+1) {
		// The spec is as this change would make it, but another writer
		// made it so: not this change's to check or roll back.
		return p.end(ctx, cellv1.RunFailed, "Someone changed "+p.app.Name+" meanwhile. This was made for how it was before. Make the change again.")
	}
	if p.app.Generation == p.cr.Status.BaseGeneration {
		return p.end(ctx, cellv1.RunSucceeded, "nothing to change")
	}
	p.cr.Status.AppliedGeneration, p.cr.Status.AppliedAt = p.app.Generation, ptr(metav1.NewTime(p.now()))
	p.cr.Status.Message = "checking that everything works"
	return ctrl.Result{RequeueAfter: changeWait}, p.Status().Update(ctx, p.cr)
}

// check waits for the app's health with the change, and for the checks that
// follow, or rolls back once the app had its time.
func (p *changePass) check(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.Restore != "" {
		return ctrl.Result{}, errNext
	}
	if p.cr.Spec.Action == actionCommand || p.cr.Spec.Action == actionDirect || p.cr.Spec.Action == actionCall {
		// The spec stays, so the app's Ready says how it was before the
		// command until its next probe, every 30 s while healthy.
		if left := commandSettle - p.now().Sub(p.cr.Status.AppliedAt.Time); left > 0 {
			return p.set(ctx, cellv1.RunRunning, "checking that everything works", left)
		}
	}
	if p.cr.Status.CheckedFrom != nil || appReadyAt(p.app, p.cr.Status.AppliedGeneration) {
		healthy := "app healthy with the change"
		if p.cr.Spec.Action == actionCall {
			healthy = callDone(p.cr)
		}
		return p.verify(ctx, p.cr, p.app, p.cr.Status.AppliedGeneration, healthy, p.giveUp, p.set, p.end)
	}
	if neverRuns(p.app, p.cr.Status.AppliedGeneration) {
		return p.giveUp(ctx, broken(p.cr, p.app))
	}
	from, err := p.healthFrom(ctx, p.cr, p.app, p.cr.Status.AppliedAt.Time)
	if err != nil {
		return ctrl.Result{}, err
	}
	if from == nil {
		return p.set(ctx, cellv1.RunRunning, rollingOut, changeWait)
	}
	timeout := healthDeadline(p.app, p.cr.Status.AppliedGeneration)
	if p.now().Sub(from.Time) < timeout {
		return p.set(ctx, cellv1.RunRunning, "checking that everything works", changeWait)
	}
	return p.giveUp(ctx, unhealthy(p.cr, p.app, p.cr.Status.AppliedGeneration, timeout))
}

// giveUp decides that the change rolls back, because of f.
func (p *changePass) giveUp(ctx context.Context, f cell.Failure) (ctrl.Result, error) {
	// Record the decision first: a restart from here on resumes the
	// rollback instead of mistaking the reverted app for success.
	p.cr.Status.Restore = rollbackRestore(p.cr)
	f.State = rollingBack
	if p.cr.Status.Restore == "none" {
		// From here on the health window of the previous spec.
		p.cr.Status.HealthFrom = ptr(metav1.NewTime(p.now()))
		if p.cr.Status.Backup != "none" {
			f.State += " The data stays as it is; backup " + p.cr.Status.Backup + " holds it from before."
		}
	}
	p.cr.Status.Message = f.String()
	return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.cr)
}

// rollBack brings back the previous spec, then the data of the backup, and
// ends the change once the app runs as before. What the change grew keeps
// its size: a volume does not shrink (E-383).
func (p *changePass) rollBack(ctx context.Context) (ctrl.Result, error) {
	var prev cellv1.AppSpec
	if err := json.Unmarshal(p.cr.Status.PreviousSpec.Raw, &prev); err != nil {
		return ctrl.Result{}, err
	}
	prev.KeepSizes(p.app.Spec)
	want, err := json.Marshal(prev)
	if err != nil {
		return ctrl.Result{}, err
	}
	if cur, err := json.Marshal(p.app.Spec); err != nil {
		return ctrl.Result{}, err
	} else if !sameJSON(cur, want) {
		p.app.Spec = prev
		if err := p.Update(ctx, p.app); err != nil {
			// Refused once, refused every time: end, so the app's next
			// change, its removal too, does not wait behind this one.
			if apierrors.IsInvalid(err) {
				return p.end(ctx, cellv1.RunFailed, strings.Replace(p.cr.Status.Message, rollingBack, "The cell refused the previous version ("+err.Error()+"). Restore the backup from before the change, or ask an agent.", 1))
			}
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	if res, err := p.restoreData(ctx); !errors.Is(err, errNext) {
		return res, err
	}
	if p.removing {
		return p.end(ctx, cellv1.RunFailed, strings.Replace(p.cr.Status.Message, rollingBack, "The app was removed meanwhile.", 1))
	}
	if appReadyAt(p.app, p.app.Generation) && p.app.Spec.Version == p.app.Status.Version {
		return p.end(ctx, cellv1.RunRolledBack, strings.Replace(p.cr.Status.Message, rollingBack, "The app is back on "+cmp.Or(p.app.Status.Version, "the version before")+".", 1))
	}
	// A move of the app off a gone machine waits for its lock (E-229):
	// the rollback is done, the app's health comes with the move.
	if machine, err := moveWaiting(ctx, apiReader(p.Reader, p), p.app.Name); err != nil || machine != "" {
		if err != nil {
			return ctrl.Result{}, err
		}
		return p.end(ctx, cellv1.RunFailed, strings.Replace(p.cr.Status.Message, rollingBack, "The previous version is back, and the app moves off "+machine+", which is gone.", 1))
	}
	// The previous spec may not run either, on what the change left or on the
	// data it got back: after Flux's grace and its window, as a change gets
	// them (healthFrom), the change ends and lets go of the app, so an agent
	// or a person can go on.
	if p.cr.Status.HealthFrom != nil && p.now().Sub(p.cr.Status.HealthFrom.Time) >= fluxGrace+healthDeadline(p.app, p.app.Generation) {
		return p.end(ctx, cellv1.RunFailed, notHealthyEither(p.cr.Status.Message, p.cr.Status.Restore != "none"))
	}
	return ctrl.Result{}, errNext
}

// restoreData puts back the data of the backup from before the change.
func (p *changePass) restoreData(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.Restore == "none" {
		return ctrl.Result{}, errNext
	}
	rs := &cellv1.Restore{
		ObjectMeta: metav1.ObjectMeta{Name: p.cr.Status.Restore, Labels: runLabels(map[string]string{cellv1.LabelApp: p.app.Name}, labelChange, p.cr.Name)},
		Spec:       cellv1.RestoreSpec{App: p.app.Name, Backup: p.cr.Status.Backup, Change: p.cr.Name},
	}
	if ok, err := ensureChild(ctx, p, rs, string(p.cr.UID)); err != nil || !ok {
		return ctrl.Result{RequeueAfter: changeWait}, err
	}
	switch rs.Status.Phase {
	case cellv1.RunCompleted:
		// The previous spec's health window starts with its data.
		p.cr.Status.HealthFrom = rs.Status.CompletedAt
	case cellv1.RunFailed:
		// A restore that failed at its start has put the data back.
		msg := "Putting the data from before back failed too: " + rs.Status.Message + "."
		if rs.Status.Step == stepStart {
			msg = "The data from before is back, but the app was not started again. " + rs.Status.Message
		}
		return p.end(ctx, cellv1.RunFailed, strings.Replace(p.cr.Status.Message, rollingBack, msg, 1))
	default:
		return ctrl.Result{RequeueAfter: changeWait}, nil
	}
	return ctrl.Result{}, errNext
}
