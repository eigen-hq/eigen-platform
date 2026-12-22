package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// A to-do ends by itself (E-461): a warning's when the cell's checks no
// longer find it, without an agent; any other when its agent, woken once
// its time comes, sees that it is done.
func TestTodosEndByThemselves(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	due, later := metav1.NewTime(now.Add(-time.Minute)), metav1.NewTime(now.Add(5*time.Hour))
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"*"}}}
	for _, tc := range []struct {
		name    string
		finding bool // the task is a warning's
		found   bool // the warning is still found
		checkAt metav1.Time
		phase   cellv1.RunPhase
		state   string
		after   cellv1.RunPhase
		again   time.Duration
	}{
		{"the warning is gone", true, false, later, cellv1.RunSucceeded, cellv1.TodoClosed, cellv1.RunSucceeded, 0},
		{"the warning is still there", true, true, later, cellv1.RunSucceeded, cellv1.TodoOpen, cellv1.RunSucceeded, todoLook},
		{"not yet", false, false, later, cellv1.RunSucceeded, cellv1.TodoOpen, cellv1.RunSucceeded, 5 * time.Hour},
		{"time to look", false, false, due, cellv1.RunSucceeded, cellv1.TodoOpen, cellv1.RunPending, 0},
		{"time to look, agent at work", false, false, due, cellv1.RunRunning, cellv1.TodoOpen, cellv1.RunRunning, followWait},
		{"time to look, a question waits", false, false, due, cellv1.RunWaitingForInput, cellv1.TodoOpen, cellv1.RunWaitingForInput, followWait},
	} {
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "t"}, Spec: cellv1.TaskSpec{Kind: "diagnose", Requester: cellv1.Requester{Kind: "Operator"}},
			Status: cellv1.TaskStatus{Phase: tc.phase, Assignee: cell.AgentAccount("ops", "ops-1"), Result: "r",
				Todos:  []cellv1.TaskTodo{{ID: 1, Title: "Set the address", Why: "w", Who: "you", Steps: []string{"s"}, State: cellv1.TodoOpen, CheckAt: &tc.checkAt}},
				Rights: []cellv1.TaskRight{{ID: 1, Right: cellv1.Right{Tool: "appLogs", App: "wiki"}, What: "w", Why: "w", State: cellv1.RightOpen}}}}
		findings := "[]"
		if tc.finding {
			task.Annotations = map[string]string{cellv1.AnnotationFinding: "cert/app-wiki/wiki-tls"}
		}
		if tc.found {
			findings = `[{"id":"cert/app-wiki/wiki-tls","task":"t"}]`
		}
		c := fakeClient(healthScheme(), task, ops.DeepCopy(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap},
			Data: map[string]string{health.Key: `{"state":"ok","checked":"` + now.Format(time.RFC3339) + `","findings":` + findings + `}`}})
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: "t"}})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got cellv1.Task
		if err := c.Get(ctx, client.ObjectKey{Name: "t"}, &got); err != nil {
			t.Fatal(err)
		}
		d := got.Status.Todos[0]
		if d.State != tc.state || got.Status.Phase != tc.after || res.RequeueAfter != tc.again {
			t.Errorf("%s: to-do %s, task %s, again in %v", tc.name, d.State, got.Status.Phase, res.RequeueAfter)
		}
		// A request for a right ends with the warning too (E-462).
		if want := tc.state == cellv1.TodoClosed; (got.Status.Rights[0].State == cellv1.RightEnded) != want {
			t.Errorf("%s: request %s", tc.name, got.Status.Rights[0].State)
		}
		if tc.after == cellv1.RunPending && (d.Checks != 1 || d.CheckAt == nil || d.CheckAt.Sub(now) != 48*time.Hour ||
			got.Status.Reply.By != operatorName || !strings.Contains(got.Status.Reply.Text, "To-do 1: Set the address")) {
			t.Errorf("%s: %+v, reply %+v", tc.name, d, got.Status.Reply)
		}
	}
}

// A to-do a person called done never stays on the list for good: a run that
// ended without a word on it is followed by another look, and with nobody
// left to look the person's word counts.
func TestDoneTodosEnd(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	due := metav1.NewTime(now.Add(-time.Minute))
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"*"}}}
	for _, tc := range []struct {
		name    string
		agent   string
		checkAt *metav1.Time
		checks  int32
		phase   cellv1.RunPhase
		state   string
		after   cellv1.RunPhase
		again   time.Duration
	}{
		{"the agent still checks", "ops-1", nil, 0, cellv1.RunRunning, cellv1.TodoDone, cellv1.RunRunning, 0},
		{"not reported", "ops-1", nil, 0, cellv1.RunSucceeded, cellv1.TodoDone, cellv1.RunSucceeded, doneLook},
		{"time to look again", "ops-1", &due, 0, cellv1.RunSucceeded, cellv1.TodoDone, cellv1.RunPending, 0},
		{"looked often enough", "ops-1", nil, cellv1.MaxTodoChecks, cellv1.RunSucceeded, cellv1.TodoClosed, cellv1.RunSucceeded, 0},
		{"nobody left to look", "gone", &due, 0, cellv1.RunSucceeded, cellv1.TodoClosed, cellv1.RunSucceeded, 0},
	} {
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "t"}, Spec: cellv1.TaskSpec{Kind: "diagnose", Requester: cellv1.Requester{Kind: "Operator"}},
			Status: cellv1.TaskStatus{Phase: tc.phase, Assignee: cell.AgentAccount("ops", tc.agent), Result: "r",
				Todos: []cellv1.TaskTodo{{ID: 1, Title: "Set the address", Why: "w", Who: "you", Steps: []string{"s"}, State: cellv1.TodoDone, By: "anna", CheckAt: tc.checkAt, Checks: tc.checks}}}}
		c := fakeClient(healthScheme(), task, ops.DeepCopy())
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: "t"}})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got cellv1.Task
		if err := c.Get(ctx, client.ObjectKey{Name: "t"}, &got); err != nil {
			t.Fatal(err)
		}
		if d := got.Status.Todos[0]; d.State != tc.state || got.Status.Phase != tc.after || res.RequeueAfter != tc.again {
			t.Errorf("%s: to-do %s, task %s, again in %v", tc.name, d.State, got.Status.Phase, res.RequeueAfter)
		}
	}
}
