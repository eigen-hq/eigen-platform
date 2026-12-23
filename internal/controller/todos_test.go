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

// What a task asked about an app ends once the app is removed, and stays on
// the task to read; what it asks after the removal, and a to-do, which may
// matter without the app, do not end by a rule.
func TestRemovedAppsAskNothing(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	ago := func(d time.Duration) metav1.Time { return metav1.NewTime(now.Add(-d)) }
	removal := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "whoami-remove"}, Spec: cellv1.ChangeRequestSpec{App: "whoami", Action: actionRemove},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppliedAt: ptr(ago(2 * time.Hour))}}
	wiki := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}}
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"ask"}, Apps: []string{"*"}}}
	model := func(at metav1.Time) *cellv1.TaskProposal {
		return &cellv1.TaskProposal{Operation: "setCellModel", Values: `{"name":"small"}`, Step: 1, At: at}
	}
	plan := func(steps string) *cellv1.TaskProposal {
		return &cellv1.TaskProposal{Operation: "runPlan", Values: `{"steps":[{"group":{"name":"Sales"}},` + steps + `]}`, Step: 1, At: ago(3 * time.Hour)}
	}
	right := []cellv1.TaskRight{{ID: 1, Right: cellv1.Right{Tool: "appLogs", App: "whoami"}, What: "w", Why: "w", State: cellv1.RightOpen, AskedAt: ago(3 * time.Hour)}}
	todo := []cellv1.TaskTodo{{ID: 1, Title: "Change the password at the provider", Why: "w", Who: "you", Steps: []string{"s"}, State: cellv1.TodoOpen}}
	for name, tc := range map[string]struct {
		app      string
		phase    cellv1.RunPhase
		finished metav1.Time
		proposal *cellv1.TaskProposal
		rights   []cellv1.TaskRight
		todos    []cellv1.TaskTodo
		want     string
	}{
		"a proposal":                   {"whoami", cellv1.RunSucceeded, ago(3 * time.Hour), model(ago(3 * time.Hour)), nil, nil, "Succeeded withdrawn"},
		"a proposal it waits for":      {"whoami", cellv1.RunWaitingForInput, ago(3 * time.Hour), model(ago(3 * time.Hour)), nil, nil, "Succeeded withdrawn"},
		"one made after the removal":   {"whoami", cellv1.RunSucceeded, ago(time.Hour), model(ago(time.Hour)), nil, nil, "Succeeded proposed"},
		"one about an app that runs":   {"wiki", cellv1.RunSucceeded, ago(3 * time.Hour), model(ago(3 * time.Hour)), nil, nil, "Succeeded proposed"},
		"while the agent works":        {"whoami", cellv1.RunRunning, ago(3 * time.Hour), model(ago(3 * time.Hour)), nil, nil, "Running proposed"},
		"a plan with a step in it":     {"", cellv1.RunSucceeded, ago(3 * time.Hour), plan(`{"command":{"app":"wiki"}},{"access":{"app":"whoami"}}`), nil, nil, "Succeeded withdrawn"},
		"a plan for others":            {"", cellv1.RunSucceeded, ago(3 * time.Hour), plan(`{"call":{"app":"wiki"}}`), nil, nil, "Succeeded proposed"},
		"a question":                   {"whoami", cellv1.RunWaitingForInput, ago(3 * time.Hour), nil, nil, nil, "Failed settled"},
		"a question after the removal": {"whoami", cellv1.RunWaitingForInput, ago(time.Hour), nil, nil, nil, "WaitingForInput"},
		"a right":                      {"", cellv1.RunSucceeded, ago(3 * time.Hour), nil, right, nil, "Succeeded right ended"},
		"a to-do: the agent looks":     {"whoami", cellv1.RunSucceeded, ago(3 * time.Hour), nil, nil, todo, "Pending to-do open"},
		"a to-do: it looked":           {"whoami", cellv1.RunSucceeded, ago(time.Hour), nil, nil, todo, "Succeeded to-do open"},
		"a question and a to-do":       {"whoami", cellv1.RunWaitingForInput, ago(3 * time.Hour), nil, nil, todo, "Pending to-do open"},
	} {
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "t", CreationTimestamp: ago(4 * time.Hour)},
			Spec: cellv1.TaskSpec{Kind: "ask", App: tc.app, Requester: cellv1.Requester{Kind: "Human", Name: "anna"}},
			Status: cellv1.TaskStatus{Phase: tc.phase, FinishedAt: &tc.finished, Assignee: cell.AgentAccount("ops", "ops-1"), Result: "what I propose",
				Proposal: tc.proposal, Rights: tc.rights, Todos: tc.todos}}
		c := fakeClient(healthScheme(), task.DeepCopy(), ops.DeepCopy(), wiki.DeepCopy(), removal.DeepCopy())
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		for range 3 { // what one look writes, the next finds settled
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: "t"}}); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		var x cellv1.Task
		if err := c.Get(ctx, client.ObjectKey{Name: "t"}, &x); err != nil {
			t.Fatal(err)
		}
		got := string(x.Status.Phase)
		if p := x.Status.Proposal; p != nil && p.Ended == "the app whoami was removed" {
			got += " withdrawn"
		} else if p != nil {
			got += " proposed"
		}
		if s := x.Status.Stopped; s != nil && s.Why == "the app whoami was removed" {
			got += " settled"
		}
		for _, y := range x.Status.Rights {
			got += " right " + y.State
		}
		for _, d := range x.Status.Todos {
			got += " to-do " + d.State
		}
		if got != tc.want || x.Status.Result != "what I propose" {
			t.Errorf("%s: %s, want %s (%q)", name, got, tc.want, x.Status.Result)
		}
		if strings.HasPrefix(tc.want, "Pending") && (x.Status.Reply == nil || !strings.HasPrefix(x.Status.Reply.Text, "The app whoami was removed from the cell.")) {
			t.Errorf("%s: %+v", name, x.Status.Reply)
		}
	}
}

// A proposal nobody can carry out ends although no removal was recorded and
// a person asked for it: its app is not in the cell (E-844). One that would
// bring the app, and one for an app on its way or in any phase, stay.
func TestProposalsForMissingApps(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	at := metav1.NewTime(now.Add(-10 * 24 * time.Hour))
	app := func(name string, phase cellv1.Phase) client.Object {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: cellv1.AppStatus{Phase: phase}}
	}
	change := func(action string, phase cellv1.RunPhase) client.Object {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "c"}, Spec: cellv1.ChangeRequestSpec{App: "cloud", Action: action}, Status: cellv1.ChangeRequestStatus{Phase: phase}}
	}
	deploy := func(stage string) client.Object {
		return &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "d"}, Status: cellv1.DeployStatus{Stage: stage, Name: "cloud"}}
	}
	restart := `{"steps":[{"operation":{"operation":"restartApp","path":{"name":"cloud"}}}]}`
	for name, tc := range map[string]struct {
		app, op, values string
		with            client.Object
		set             func(*cellv1.Task)
		ends            bool
	}{
		"its task's app is gone":             {"cloud", "setCellModel", `{"name":"small"}`, nil, nil, true},
		"a plan's call on it":                {"", "runPlan", restart, nil, nil, true},
		"a plan's step in it":                {"", "runPlan", `{"steps":[{"command":{"app":"cloud"}}]}`, nil, nil, true},
		"a key for it":                       {"", "setMyAppKey", `{"app":"cloud"}`, nil, nil, true},
		"an install that failed":             {"cloud", "runPlan", restart, change(actionInstall, cellv1.RunFailed), nil, true},
		"an old deploy of it":                {"cloud", "runPlan", restart, deploy(cellv1.DeployReady), nil, true},
		"it is there":                        {"cloud", "runPlan", restart, app("cloud", cellv1.PhaseReady), nil, false},
		"it is paused":                       {"cloud", "runPlan", restart, app("cloud", cellv1.PhasePaused), nil, false},
		"it is restored":                     {"cloud", "runPlan", restart, app("cloud", cellv1.PhaseRestoring), nil, false},
		"it is being installed":              {"cloud", "runPlan", restart, change(actionInstall, cellv1.RunRunning), nil, false},
		"its install waits for a yes":        {"cloud", "runPlan", restart, change(actionInstall, cellv1.RunWaitingForApproval), nil, false},
		"it comes back":                      {"cloud", "runPlan", restart, change(actionRestore, cellv1.RunRunning), nil, false},
		"a deploy of it is under way":        {"cloud", "runPlan", restart, deploy(cellv1.DeployWaitingForYou), nil, false},
		"it would install it":                {"", "createDeploy", `{"app":"cloud"}`, nil, nil, false},
		"a plan that installs it first":      {"", "runPlan", `{"steps":[{"operation":{"operation":"installApp"}},{"access":{"app":"cloud"}}]}`, nil, nil, false},
		"a call on no app":                   {"", "runPlan", `{"steps":[{"operation":{"operation":"setLeave","path":{"name":"cloud"}}}]}`, nil, nil, false},
		"a child of an app not here yet":     {"cloud", "setCellModel", `{"name":"small"}`, nil, func(x *cellv1.Task) { x.Spec.Parent = "cloud-package-1" }, false},
		"a packer's for an app not here yet": {"cloud", "setCellModel", `{"name":"small"}`, nil, func(x *cellv1.Task) { x.Spec.Kind = "package" }, false},
		"while the agent works":              {"cloud", "runPlan", restart, nil, func(x *cellv1.Task) { x.Status.Phase = cellv1.RunRunning }, false},
	} {
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "t", CreationTimestamp: at}, Spec: cellv1.TaskSpec{Kind: "ask", App: tc.app, Requester: cellv1.Requester{Kind: "Human", Name: "anna"}},
			Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, FinishedAt: &at, Result: "what I propose", Proposal: &cellv1.TaskProposal{Operation: tc.op, Values: tc.values, Step: 1, At: at},
				Todos: []cellv1.TaskTodo{{ID: 1, Title: "Add a machine", State: cellv1.TodoOpen}}}}
		if tc.set != nil {
			tc.set(task)
		}
		objs := []client.Object{task}
		if tc.with != nil {
			objs = append(objs, tc.with)
		}
		c := fakeClient(healthScheme(), objs...)
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var x cellv1.Task
		if err := c.Get(ctx, client.ObjectKeyFromObject(task), &x); err != nil {
			t.Fatal(err)
		}
		if ended := x.Status.Proposal.Ended; (ended == "the app cloud is not in the cell any more") != tc.ends || !tc.ends && ended != "" {
			t.Errorf("%s: ended %q", name, ended)
		}
		if x.Status.Todos[0].State != cellv1.TodoOpen || x.Status.Result != "what I propose" {
			t.Errorf("%s: %+v", name, x.Status)
		}
	}
}
