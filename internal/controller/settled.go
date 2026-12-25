package controller

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// What an agent proposed for a problem the platform found ends by itself
// once the platform sees that the problem is gone (E-841). It is taken back,
// never carried out, and stays to read with the reason. Only a cause a rule
// can check counts; what a person asked for or wrote in stays theirs.

// steadyFor is how long the cell or an app must be past its problem: within
// it, a failure that comes back is the same incident (askAgent).
const steadyFor = time.Hour

// settledLook is how often a cause is looked at again.
const settledLook = 5 * time.Minute

// waitingChanges are the changes task t proposed that nobody decided yet.
func waitingChanges(ctx context.Context, c client.Reader, t *cellv1.Task) ([]cellv1.ChangeRequest, error) {
	var all cellv1.ChangeRequestList
	if err := c.List(ctx, &all); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all.Items, func(cr cellv1.ChangeRequest) bool {
		return cr.Spec.Task != t.Name || cr.Spec.Requester.Kind != "Agent" || cr.Status.Phase != cellv1.RunWaitingForApproval || cr.Spec.Approval.Decision != ""
	}), nil
}

// ours tells whether the platform opened t and no person has written in it.
func ours(t *cellv1.Task) bool {
	return t.Spec.Kind == "diagnose" && t.Spec.Requester.Kind == "Operator" && t.Spec.Parent == "" && untouched(t)
}

// untouched tells whether no person has written in t.
func untouched(t *cellv1.Task) bool {
	r := t.Status.Reply
	return len(t.Status.Said) == 0 && len(t.Status.Queued) == 0 && (r == nil || r.By == operatorName || r.Via == cellv1.ViaPlatform)
}

// packing tells whether t is the packer's for a deploy, ended and with no
// word of a person. The deploy is a person's, the task the platform's: what
// it leaves behind is about getting that build to run.
func packing(t *cellv1.Task) bool {
	return t.Spec.Kind == "package" && t.Labels[cellv1.LabelDeploy] != "" && untouched(t) &&
		(t.Status.Phase == cellv1.RunSucceeded || t.Status.Phase == cellv1.RunFailed)
}

// causeOfTask is what the platform wrote as the cause of t, one line.
func causeOfTask(t *cellv1.Task) string {
	cause, _, _ := strings.Cut(strings.TrimPrefix(t.Spec.Input, "Cause: "), "\n")
	return cause
}

// checkable tells whether a rule can see that the problem that opened t is
// gone.
func checkable(t *cellv1.Task) bool {
	if packing(t) {
		return true
	}
	c := causeOfTask(t)
	return ours(t) && (t.Annotations[cellv1.AnnotationFinding] != "" || t.Spec.App == "" && strings.HasPrefix(t.Name, cellIncident) ||
		t.Spec.App != "" && (strings.HasPrefix(c, healthFails) || strings.HasPrefix(c, "change ")))
}

// solved says why the problem that opened t is gone, "" while it is not or
// nothing shows it.
func (r *TodoReconciler) solved(ctx context.Context, t *cellv1.Task, now time.Time) (string, error) {
	if packing(t) {
		return r.builtSince(ctx, t.Labels[cellv1.LabelDeploy])
	}
	if !checkable(t) || now.Sub(t.CreationTimestamp.Time) < steadyFor {
		return "", nil
	}
	finding := t.Annotations[cellv1.AnnotationFinding]
	if finding != "" || t.Spec.App == "" {
		st, err := health.Load(ctx, r.Reader, now)
		if err != nil || st.Stale() {
			return "", err
		}
		if finding != "" {
			if slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Task == t.Name || f.ID == finding }) {
				return "", nil
			}
			return "the cell's checks no longer find the problem", nil
		}
		// An incident of the cell: no failure is left, not even a new one.
		if st.State != health.StateOK ||
			slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Severity == health.Fail }) {
			return "", nil
		}
		return "the cell is healthy again", nil
	}
	cause := causeOfTask(t)
	if strings.HasPrefix(cause, healthFails) {
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: t.Spec.App}, &app); err != nil {
			return "", client.IgnoreNotFound(err) // settle has the removed one
		}
		c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
		if app.Status.Phase != cellv1.PhaseReady || c == nil || c.Status != metav1.ConditionTrue || now.Sub(c.LastTransitionTime.Time) < steadyFor {
			return "", nil
		}
		return "the app has been healthy since " + c.LastTransitionTime.UTC().Format(cell.Stamp), nil
	}
	if name, ok := strings.CutPrefix(cause, "change "); ok {
		name, _, _ = strings.Cut(name, ":")
		return r.madeUp(ctx, t.Spec.App, name)
	}
	return "", nil
}

// A diagnosis the platform asked for that failed is looked into again while
// its problem is open (E-1055): lookAgainAfter its end, maxLooks times. One
// that failed longer than lookedFor ago is left to the person who heard of it.
const (
	lookAgainAfter = time.Hour
	lookedFor      = 24 * time.Hour
	maxLooks       = 2
)

// mayLookAgain tells whether t is such a diagnosis.
func mayLookAgain(t *cellv1.Task, now time.Time) bool {
	if !ours(t) || t.Status.Phase != cellv1.RunFailed || t.Status.Stopped != nil || t.Status.FinishedAt == nil || now.Sub(t.Status.FinishedAt.Time) > lookedFor {
		return false
	}
	failed := 0
	for _, run := range t.Status.Runs {
		if run.Phase == cellv1.RunFailed {
			failed++
		}
	}
	return failed < maxLooks
}

// onHold tells whether t is a diagnosis the platform asked for that waits for
// its next try, such as for an AI provider: it ends with its problem too.
func onHold(t *cellv1.Task) bool {
	return ours(t) && t.Status.Phase == cellv1.RunPending && t.Status.Waits != nil
}

// lookAgain has the agent of t go on once it is time and its problem is
// certainly open. It says whether t changed.
func (r *TodoReconciler) lookAgain(ctx context.Context, t *cellv1.Task, now time.Time) (bool, error) {
	if !mayLookAgain(t, now) || now.Sub(t.Status.FinishedAt.Time) < lookAgainAfter {
		return false, nil
	}
	if finding := t.Annotations[cellv1.AnnotationFinding]; finding != "" || t.Spec.App == "" {
		st, err := health.Load(ctx, r.Reader, now)
		if err != nil || st.Stale() || finding == "" && st.State != health.StateDegraded {
			return false, err
		}
	} else if strings.HasPrefix(causeOfTask(t), healthFails) {
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: t.Spec.App}, &app); err != nil || app.Status.Phase != cellv1.PhaseNeedsAttention {
			return false, client.IgnoreNotFound(err)
		}
	}
	if why, err := cell.CannotGoOn(ctx, r, t); err != nil || why != "" {
		return false, err
	}
	t.Status.GoOn(&cellv1.TaskReply{By: operatorName, At: metav1.NewTime(now),
		Text: "The problem is still there, and your last look at it ended before an answer. Go on from what you know, check how it is now, and answer."})
	return true, nil
}

// madeUp says that a later change of app did what the failed change name was
// for: a newer version or build went in.
func (r *TodoReconciler) madeUp(ctx context.Context, app, name string) (string, error) {
	var all cellv1.ChangeRequestList
	if err := r.List(ctx, &all, client.UnsafeDisableDeepCopy); err != nil {
		return "", err
	}
	i := slices.IndexFunc(all.Items, func(cr cellv1.ChangeRequest) bool { return cr.Name == name && cr.Spec.App == app })
	if i < 0 || !newVersion(&all.Items[i]) {
		return "", nil
	}
	failed := &all.Items[i]
	for i := range all.Items {
		cr := &all.Items[i]
		if cr.Spec.App == app && cr.Status.Phase == cellv1.RunSucceeded && newVersion(cr) && failed.CreationTimestamp.Before(&cr.CreationTimestamp) && cr.Status.FinishedAt != nil {
			return "a newer version went in on " + cr.Status.FinishedAt.UTC().Format(cell.Stamp), nil
		}
	}
	return "", nil
}

// builtSince says that a later deploy put in place what deploy name did not:
// the same app from the same source, or that deploy run again.
func (r *TodoReconciler) builtSince(ctx context.Context, name string) (string, error) {
	var all cellv1.DeployList
	if err := r.List(ctx, &all); err != nil {
		return "", err
	}
	byName := map[string]*cellv1.Deploy{}
	for i := range all.Items {
		byName[all.Items[i].Name] = &all.Items[i]
	}
	d := byName[name]
	if d == nil || d.Spec.Start == nil || d.Status.Stage == cellv1.DeployReady {
		return "", nil // what it still asks is about an app that runs
	}
	for i := range all.Items {
		e := &all.Items[i]
		if e.Spec.Start == nil || e.Status.Stage != cellv1.DeployReady || !d.CreationTimestamp.Before(&e.CreationTimestamp) ||
			e.Spec.Start.Name != d.Spec.Start.Name || e.Spec.Start.Owner != d.Spec.Start.Owner {
			continue
		}
		again := false
		for f, seen := e, 0; f != nil && f.Spec.Start != nil && !again && seen < len(all.Items); seen++ {
			again = f.Spec.Start.Follows == name
			f = byName[f.Spec.Start.Follows]
		}
		a, b := d.Spec.Input, e.Spec.Input
		if again || a.Kind == "git" && b.Kind == "git" && a.Path == b.Path && cell.GitRepo(a.URL) == cell.GitRepo(b.URL) {
			return "a later build of " + d.Spec.Start.Name + " went in", nil
		}
	}
	return "", nil
}

// newVersion tells whether cr is an update to another version or build.
func newVersion(cr *cellv1.ChangeRequest) bool {
	if cr.Spec.Action != "" && cr.Spec.Action != actionUpdate {
		return false
	}
	var p struct {
		Version string `json:"version"`
	}
	return cr.Labels[cellv1.LabelDeploy] != "" || cr.Spec.Patch != nil && json.Unmarshal(cr.Spec.Patch.Raw, &p) == nil && p.Version != ""
}

// takeBack ends what t still asks of a person, because of why: its changes
// that wait, its proposal, its question, its to-dos and the rights it asked
// for. It says whether t itself changed.
func (r *TodoReconciler) takeBack(ctx context.Context, t *cellv1.Task, changes []cellv1.ChangeRequest, why string, now time.Time) (bool, error) {
	at := metav1.NewTime(now)
	for i := range changes {
		// A person's decision meanwhile makes this a conflict, and theirs stands.
		cr := &changes[i]
		cr.Spec.Approval.Decision, cr.Spec.Approval.By, cr.Spec.Approval.At, cr.Spec.Approval.Reason = "Rejected", cellv1.PolicySettled, &at, why
		if err := r.Update(ctx, cr); err != nil {
			return false, client.IgnoreNotFound(err)
		}
	}
	if onHold(t) {
		t.Status.Phase, t.Status.FinishedAt, t.Status.Waits = cellv1.RunFailed, &at, nil
		t.Status.Stopped = &cellv1.TaskStop{By: "the platform", At: at, Why: why}
		return true, nil
	}
	if !asks(t) {
		return false, nil
	}
	question := t.Status.Phase == cellv1.RunWaitingForInput
	if p := t.Status.Proposed(); p != nil && p.Sent == nil {
		p.Ended = why
		if question {
			// Its yes or no was what the task waited for.
			t.Status.Phase, question = cellv1.RunSucceeded, false
		}
	}
	t.Status.CloseTodos(why, operatorName, now)
	t.Status.EndRights(cellv1.RightOpen)
	if question {
		t.Status.Phase, t.Status.FinishedAt = cellv1.RunFailed, &at
		t.Status.Stopped = &cellv1.TaskStop{By: "the platform", At: at, Why: why}
	}
	return true, nil
}
