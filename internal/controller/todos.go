package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// TodoReconciler follows what agents left for a person (E-461), so it ends
// by itself once it is done, also when nobody says so: the to-dos of a
// warning's task close when the health check no longer finds the warning (a
// rule needs no agent), and any other wakes its task for a check when its
// time comes. What a task still wants of a person about an app that was
// removed ends the same way, and so does what it wants for a problem that is
// gone (settled.go).
type TodoReconciler struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
}

// todoLook is how often a warning's to-do is held against the findings.
const todoLook = time.Minute

// doneLook is how long a to-do a person called done waits for its next
// check when the last run did not report on it.
const doneLook = 10 * time.Minute

// waits tells whether task t has a to-do for a person, or, for a warning's
// task, a right an admin has yet to give (E-462): both end with the warning.
func waits(t *cellv1.Task) bool {
	return slices.ContainsFunc(t.Status.Todos, func(d cellv1.TaskTodo) bool { return d.Waits() }) ||
		t.Annotations[cellv1.AnnotationFinding] != "" && slices.ContainsFunc(t.Status.Rights, func(x cellv1.TaskRight) bool { return x.State == cellv1.RightOpen })
}

// asks tells whether anything of task t is a person's to answer.
func asks(t *cellv1.Task) bool {
	return waits(t) || t.Status.Phase == cellv1.RunWaitingForInput || t.Status.Proposed() != nil ||
		slices.ContainsFunc(t.Status.Rights, func(x cellv1.TaskRight) bool { return x.State == cellv1.RightOpen })
}

func (r *TodoReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).Named("todos").
		For(&cellv1.Task{}, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			t, ok := o.(*cellv1.Task)
			return ok && asks(t)
		}))).
		// A removal that ended may settle what tasks ask about its app.
		Watches(&cellv1.ChangeRequest{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, o client.Object) []reconcile.Request {
			cr, ok := o.(*cellv1.ChangeRequest)
			if ok && cr.Spec.Task != "" && cr.Status.Phase == cellv1.RunWaitingForApproval {
				return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: cr.Spec.Task}}} // it may settle (E-841)
			}
			if !ok || cr.Spec.Action != actionRemove || !finished(cr.Status.Phase) {
				return nil
			}
			var tasks cellv1.TaskList
			if err := r.List(ctx, &tasks); err != nil {
				logf.FromContext(ctx).Error(err, "what tasks ask about a removed app is looked at later", "app", cr.Spec.App)
				return nil
			}
			var out []reconcile.Request
			for i := range tasks.Items {
				if asks(&tasks.Items[i]) {
					out = append(out, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&tasks.Items[i])})
				}
			}
			return out
		})).Complete(r)
}

// removedAfter is when app was removed from the cell, if that was after
// since: nil for one that is installed, or never was.
func removedAfter(ctx context.Context, c client.Reader, app string, since time.Time) (*metav1.Time, error) {
	if app == "" {
		return nil, nil
	}
	if err := c.Get(ctx, client.ObjectKey{Name: app}, &cellv1.App{}); !apierrors.IsNotFound(err) {
		return nil, err
	}
	var changes cellv1.ChangeRequestList
	if err := c.List(ctx, &changes); err != nil {
		return nil, err
	}
	var at *metav1.Time
	for i := range changes.Items {
		cr := &changes.Items[i]
		if cr.Spec.App == app && cr.Spec.Action == actionRemove && cr.Status.AppliedAt != nil && cr.Status.AppliedAt.After(since) && (at == nil || at.Before(cr.Status.AppliedAt)) {
			at = cr.Status.AppliedAt
		}
	}
	return at, nil
}

// proposedFor are the apps a proposal acts on: its own, or those of a
// plan's steps.
func proposedFor(p *cellv1.TaskProposal) []string {
	type on struct {
		App string `json:"app"`
	}
	var v struct {
		on
		Steps []struct{ Access, Command, Tool, Call on } `json:"steps"`
	}
	// Values of another form name no app.
	if json.Unmarshal([]byte(p.Values), &v) != nil {
		return nil
	}
	out := []string{v.App}
	for _, s := range v.Steps {
		out = append(out, s.Access.App, s.Command.App, s.Tool.App, s.Call.App)
	}
	return slices.DeleteFunc(out, func(a string) bool { return a == "" })
}

// settle ends what task t asked of a person about an app before that app was
// removed: its question, its proposal and the rights it asked for; gone is
// when t's own app was. All of it stays on the task to read. A to-do may
// matter without the app (a password to change at a provider), which no
// rule can know: the task's agent looks at it once. It says whether t
// changed.
func (r *TodoReconciler) settle(ctx context.Context, t *cellv1.Task, gone *metav1.Time, now time.Time) (bool, error) {
	switch t.Status.Phase {
	case cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunWaitingForInput:
	default:
		return false, nil // it ends first
	}
	if t.Status.Approving(now) {
		return false, nil
	}
	// The first app of these that was removed after at, "" for none.
	removed := func(at *metav1.Time, apps ...string) (string, error) {
		if gone != nil && at.Before(gone) {
			return t.Spec.App, nil
		}
		for _, app := range apps {
			if on, err := removedAfter(ctx, r, app, at.Time); err != nil || on != nil {
				return app, err
			}
		}
		return "", nil
	}
	changed := false
	asked := t.Status.Phase == cellv1.RunWaitingForInput
	if p := t.Status.Proposed(); p != nil && p.Sent == nil {
		// One step that cannot run is enough: a plan stops at it.
		if app, err := removed(&p.At, proposedFor(p)...); err != nil {
			return false, err
		} else if app != "" {
			p.Ended, changed = "the app "+app+" was removed", true
			if asked {
				// Its yes or no was what the task waited for.
				t.Status.Phase = cellv1.RunSucceeded
			}
		}
	}
	for i := range t.Status.Rights {
		if x := &t.Status.Rights[i]; x.State == cellv1.RightOpen {
			if app, err := removed(&x.AskedAt, x.App); err != nil {
				return false, err
			} else if app != "" {
				x.State, changed = cellv1.RightEnded, true
			}
		}
	}
	if gone == nil || t.Status.FinishedAt == nil || !t.Status.FinishedAt.Before(gone) {
		return changed, nil // its last run knew
	}
	at := metav1.NewTime(now)
	if waits(t) {
		why, err := cell.CannotGoOn(ctx, r, t)
		if err != nil {
			return false, err
		}
		for i := range t.Status.Todos {
			if d := &t.Status.Todos[i]; why == "" && d.Waits() && (d.CheckAt == nil || d.CheckAt.After(now)) {
				d.CheckAt, changed = &at, true
			}
		}
	}
	if t.Status.Phase == cellv1.RunWaitingForInput {
		changed = true
		if t.Status.Phase = cellv1.RunSucceeded; !waits(t) {
			t.Status.Phase, t.Status.FinishedAt, t.Status.Queued = cellv1.RunFailed, &at, nil
			t.Status.Stopped = &cellv1.TaskStop{By: "the platform", At: at, Why: "the app " + t.Spec.App + " was removed"}
		}
	}
	return changed, nil
}

func (r *TodoReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var t cellv1.Task
	if err := r.Get(ctx, req.NamespacedName, &t); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !t.DeletionTimestamp.IsZero() || t.Status.Stopped != nil {
		return ctrl.Result{}, nil
	}
	changes, err := waitingChanges(ctx, r, &t)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !asks(&t) && len(changes) == 0 {
		return ctrl.Result{}, nil
	}
	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	gone, err := removedAfter(ctx, r, t.Spec.App, t.CreationTimestamp.Time)
	if err != nil {
		return ctrl.Result{}, err
	}
	if changed, err := r.settle(ctx, &t, gone, now); err != nil {
		return ctrl.Result{}, err
	} else if changed {
		return ctrl.Result{}, r.Status().Update(ctx, &t)
	}
	wait := time.Duration(0)
	if checkable(&t) {
		wait = settledLook
		if p := t.Status.Phase; (p == cellv1.RunSucceeded || p == cellv1.RunFailed || p == cellv1.RunWaitingForInput) && !t.Status.Approving(now) {
			why, err := r.solved(ctx, &t, now)
			if err != nil {
				return ctrl.Result{}, err
			}
			if why != "" {
				if packing(&t) {
					changes = nil // they carry out a person's deploy
				}
				changed, err := r.takeBack(ctx, &t, changes, why, now)
				if err != nil || !changed {
					return ctrl.Result{}, err
				}
				return ctrl.Result{}, r.Status().Update(ctx, &t)
			}
		}
	}
	if !waits(&t) {
		return ctrl.Result{RequeueAfter: wait}, nil
	}
	if t.Annotations[cellv1.AnnotationFinding] != "" {
		st, err := health.Load(ctx, r.Reader, now)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !st.Stale() && !slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Task == t.Name }) {
			t.Status.CloseTodos("the cell's checks no longer find the problem", operatorName, now)
			t.Status.EndRights(cellv1.RightOpen)
			return ctrl.Result{}, r.Status().Update(ctx, &t)
		}
		wait = todoLook
	}
	p := t.Status.Phase
	ended := (p == cellv1.RunSucceeded || p == cellv1.RunFailed) && !t.Status.Approving(now)
	planned := false
	var due []*cellv1.TaskTodo
	for i := range t.Status.Todos {
		d := &t.Status.Todos[i]
		// A person said it is done, and the run that was to check it ended
		// without a word on it: another look, and after the last one the
		// person's word counts.
		if d.State == cellv1.TodoDone && d.CheckAt == nil && ended {
			if d.CheckNext(now, doneLook); d.CheckAt == nil {
				d.State = cellv1.TodoClosed
			}
			planned = true
		}
		if !d.Waits() || d.CheckAt == nil {
			continue
		}
		if left := d.CheckAt.Sub(now); left > 0 {
			if wait == 0 || left < wait {
				wait = left
			}
			continue
		}
		due = append(due, d)
	}
	if len(due) == 0 {
		if planned {
			return ctrl.Result{RequeueAfter: wait}, r.Status().Update(ctx, &t)
		}
		return ctrl.Result{RequeueAfter: wait}, nil
	}
	if !ended {
		return ctrl.Result{RequeueAfter: followWait}, nil
	}
	why, err := cell.CannotGoOn(ctx, r, &t)
	if err != nil {
		return ctrl.Result{}, err
	}
	var lines []string
	for _, d := range due {
		d.CheckAt = nil
		if why != "" && d.State == cellv1.TodoDone {
			d.State = cellv1.TodoClosed // nobody is left to check it
		}
		if why == "" {
			d.Checks++
			d.CheckNext(now, 0)
			lines = append(lines, fmt.Sprintf("To-do %d: %s", d.ID, d.Title))
		}
	}
	if why != "" {
		logf.FromContext(ctx).Info("to-do stays for the person alone", "task", t.Name, "why", why)
		return ctrl.Result{RequeueAfter: wait}, r.Status().Update(ctx, &t)
	}
	news := ""
	if gone != nil {
		news = "The app " + t.Spec.App + " was removed from the cell. "
	}
	t.Status.GoOn(&cellv1.TaskReply{By: operatorName, At: metav1.NewTime(now), Text: news + "It is time to look at this again. Check with your tools whether it is done, and report what you find with checkTodo. " +
		"If it is, go on with the task; if not, end with your answer as it was.\n" + strings.Join(lines, "\n")})
	return ctrl.Result{}, r.Status().Update(ctx, &t)
}
