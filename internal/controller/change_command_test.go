package controller

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/exec"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A command in an app runs once in its container (E-531): the help of a
// CLI with --help right after the program, ending with what it printed; a
// command found out as given, going on to the health check whatever the
// agent expected; one by an admin's rule only while the app still has the
// rule; a failure says how it ended and what it printed, and a run the
// operator lost is never repeated.
func TestCommand(t *testing.T) {
	ctx := context.Background()
	rule := cellv1.CommandRule{Argv: []string{"/var/www/html/occ", "group:list"}, User: "www-data", Effect: cellv1.EffectRead}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 4}, Spec: cellv1.AppSpec{CommandRules: []cellv1.CommandRule{rule}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	change := func(name string, cmd cellv1.ChangeCommand) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Command: &cmd},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Backup: "notes-pre"}}
	}
	list := cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "group:list"}, User: "www-data", Trusted: true, Effect: cellv1.EffectRead}
	read := change("read", list)
	lost := change("lost", list)
	lost.Status.AppliedAt = &metav1.Time{Time: time.Now()}
	add := change("add", cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "group:adduser", "editors", "anna"}, User: "www-data", Effect: cellv1.EffectChange})
	help := change("help", cellv1.ChangeCommand{Help: []string{"/var/www/html/occ", "group:adduser"}, User: "www-data", Effect: cellv1.EffectRead})
	found := change("found", cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "user:disable", "anna"}, Effect: cellv1.EffectRead})
	gone := list
	gone.Argv = []string{"/var/www/html/occ", "group:list", "editors"}
	stale := change("stale", gone)
	c := fakeClient(read, lost, add, help, found, stale, pod)
	var ran [][]string
	out, fail := "editors: anna\n", error(nil)
	r := &ChangeReconciler{Client: c, Command: func(_ context.Context, ns, pod, container string, argv []string, _ int64) ([]byte, error) {
		if ns != "app-notes" || pod != "notes-0" || container != "app" {
			t.Errorf("ran in %s/%s/%s", ns, pod, container)
		}
		ran = append(ran, argv)
		return []byte(out), fail
	}}
	run := func(cr *cellv1.ChangeRequest) (phase cellv1.RunPhase, msg string) {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
			t.Fatal(err)
		}
		set := func(context.Context, cellv1.RunPhase, string, time.Duration) (ctrl.Result, error) {
			return ctrl.Result{}, nil
		}
		end := func(_ context.Context, p cellv1.RunPhase, m string) (ctrl.Result, error) {
			phase, msg = p, m
			return ctrl.Result{}, nil
		}
		if _, err := r.command(ctx, cr, app, set, end); err != nil {
			t.Fatal(err)
		}
		return phase, msg
	}

	if phase, msg := run(read); phase != cellv1.RunSucceeded || read.Status.Output != out || read.Status.AppliedAt == nil ||
		!slices.Equal(ran[0], []string{"runuser", "-u", "www-data", "--", "/var/www/html/occ", "group:list"}) {
		t.Errorf("a read by a rule: %s %q, output %q, ran %v", phase, msg, read.Status.Output, ran)
	}
	if phase, msg := run(lost); phase != cellv1.RunFailed || !strings.Contains(msg, "may have run") || len(ran) != 1 {
		t.Errorf("a run the operator lost: %s %q, %d runs", phase, msg, len(ran))
	}
	// The rule covers no value more: a trusted one it no longer covers does
	// not run.
	if phase, msg := run(stale); phase != cellv1.RunFailed || !strings.Contains(msg, "no longer lets commands like it") || len(ran) != 1 {
		t.Errorf("a rule taken back: %s %q", phase, msg)
	}
	out, fail = "user anna not found\n", exec.CodeExitError{Err: context.Canceled, Code: 1}
	if phase, msg := run(add); phase != cellv1.RunFailed || !strings.Contains(msg, "exit code 1") || !strings.Contains(msg, "user anna not found") || !strings.Contains(msg, "notes-pre") {
		t.Errorf("failed change: %s %q, ran %v", phase, msg, ran)
	}
	out, fail = "Usage: group:adduser\n", nil
	if phase, _ := run(help); phase != cellv1.RunSucceeded || help.Status.Output != out ||
		!slices.Equal(ran[len(ran)-1], []string{"runuser", "-u", "www-data", "--", "/var/www/html/occ", "--help", "group:adduser"}) {
		t.Errorf("help: %s, ran %v", phase, ran[len(ran)-1])
	}
	if phase, _ := run(found); phase != "" || found.Status.PreviousSpec == nil || found.Status.AppliedGeneration != 4 ||
		!slices.Equal(ran[len(ran)-1], []string{"/var/www/html/occ", "user:disable", "anna"}) {
		t.Errorf("a command found out goes on to the health check: %s, %+v, ran %v", phase, found.Status, ran[len(ran)-1])
	}
}

// Through the controller: the help of a CLI runs without a backup and ends
// with what it printed; a command an admin approved waits for the app's
// next probes before its health check passes it (E-531).
func TestCommandReconciles(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	ready := metav1.Condition{Type: condReady, Status: metav1.ConditionTrue, Reason: "Healthy", ObservedGeneration: 2, LastTransitionTime: metav1.NewTime(start.Add(-time.Hour))}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 2}, Status: cellv1.AppStatus{ObservedGeneration: 2, Conditions: []metav1.Condition{ready}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	change := func(name string, cmd cellv1.ChangeCommand) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Command: &cmd,
			Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyAutonomy, At: ptr(metav1.NewTime(start))}}}
	}
	read := change("read", cellv1.ChangeCommand{Help: []string{"/var/www/html/occ"}, Effect: cellv1.EffectRead})
	off := change("off", cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "user:disable", "anna"}, Effect: cellv1.EffectChange})
	off.Spec.Approval.By = "admin"
	c := fakeClient(app, pod, read, off)
	now := start
	ran := 0
	r := &ChangeReconciler{Client: c, Now: func() time.Time { return now }, Command: func(context.Context, string, string, string, []string, int64) ([]byte, error) {
		ran++
		return []byte("editors\n"), nil
	}}
	step := func(cr *cellv1.ChangeRequest) *cellv1.ChangeRequest {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
			t.Fatal(err)
		}
		var got cellv1.ChangeRequest
		if err := c.Get(ctx, client.ObjectKeyFromObject(cr), &got); err != nil {
			t.Fatal(err)
		}
		return &got
	}
	var got *cellv1.ChangeRequest
	for range 6 {
		if got = step(read); got.Status.Phase.Ended() {
			break
		}
	}
	if got.Status.Phase != cellv1.RunSucceeded || got.Status.Output != "editors\n" || got.Status.Backup != "" && got.Status.Backup != "none" || ran != 1 {
		t.Fatalf("help: %s %q, output %q, backup %q, %d runs", got.Status.Phase, got.Status.Message, got.Status.Output, got.Status.Backup, ran)
	}
	for range 6 {
		if got = step(off); got.Status.AppliedGeneration != 0 || got.Status.Phase.Ended() {
			break
		}
	}
	if got.Status.AppliedGeneration != 2 || ran != 2 {
		t.Fatalf("change: %s %q, %d runs", got.Status.Phase, got.Status.Message, ran)
	}
	// Ready is from before the command until the app was probed again.
	if got = step(off); got.Status.Phase.Ended() {
		t.Fatalf("a change passed on the app's health from before it: %s %q", got.Status.Phase, got.Status.Message)
	}
	now = start.Add(commandSettle + time.Second)
	if got = step(off); got.Status.Phase != cellv1.RunSucceeded || ran != 2 {
		t.Fatalf("after the settle: %s %q, %d runs", got.Status.Phase, got.Status.Message, ran)
	}
}

// What one request takes runs step by step (E-1289): a change waits for the one
// before it, takes the app as that one left it, though not as someone else
// did, and never starts when that one did not work.
func TestStepsOfOneRequest(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		before  cellv1.ChangeRequestStatus
		app     int64 // its generation now; both were made for 3
		phase   cellv1.RunPhase
		code    string
		started bool
		message string
	}{
		{"it still runs", cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, AppliedGeneration: 4}, 4, cellv1.RunPending, "", false, "starts right after"},
		{"it worked", cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppliedGeneration: 4}, 4, cellv1.RunRunning, "", true, ""},
		{"it changed no setting", cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded}, 3, cellv1.RunRunning, "", true, ""},
		{"someone changed the app after it", cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppliedGeneration: 4}, 5, cellv1.RunFailed, "", false, "Someone changed notes meanwhile"},
		{"its task was stopped", cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning}, 3, cellv1.RunFailed, cellv1.CodeStepBefore, false, "was stopped"},
		{"it failed", cellv1.ChangeRequestStatus{Phase: cellv1.RunFailed}, 3, cellv1.RunFailed, cellv1.CodeStepBefore, false, "did not start"},
		{"it was rolled back", cellv1.ChangeRequestStatus{Phase: cellv1.RunRolledBack, AppliedGeneration: 4}, 5, cellv1.RunFailed, cellv1.CodeStepBefore, false, "did not start"},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: c.app}, Status: cellv1.AppStatus{ObservedGeneration: c.app}}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
		change := func(name string, notes map[string]string) *cellv1.ChangeRequest {
			notes[cellv1.AnnotationAppGeneration] = "3"
			return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: notes}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Task: "job", AskedFor: "Let Anna edit",
				Command:   &cellv1.ChangeCommand{Argv: []string{"occ", "group:adduser", "editors", name}, Effect: cellv1.EffectChange},
				Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
				Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyAutonomy, At: ptr(metav1.Now())}}}
		}
		first, second := change("first", map[string]string{}), change("second", map[string]string{cellv1.AnnotationAfter: "first"})
		first.Status = c.before
		job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job"}}
		if strings.Contains(c.name, "stopped") {
			job.Status.Stopped = &cellv1.TaskStop{By: "ada", At: metav1.Now()}
		}
		k := fakeClient(app, pod, job, first, second)
		ran := 0
		r := &ChangeReconciler{Client: k, Command: func(context.Context, string, string, string, []string, int64) ([]byte, error) {
			ran++
			return nil, nil
		}}
		var got cellv1.ChangeRequest
		for range 6 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(second)}); err != nil {
				t.Fatal(err)
			}
			if err := k.Get(ctx, client.ObjectKeyFromObject(second), &got); err != nil {
				t.Fatal(err)
			}
			if got.Status.Phase.Ended() || ran > 0 {
				break
			}
		}
		if got.Status.Phase != c.phase || got.Status.Code != c.code || (ran == 1) != c.started || !strings.Contains(got.Status.Message, c.message) {
			t.Errorf("%s: %s %q %q, %d runs", c.name, got.Status.Phase, got.Status.Code, got.Status.Message, ran)
		}
	}
}

// Stop holds up every change of the task that did not start yet, also one that
// waits for no step before it, such as the first one after an install. What a
// person says yes to after they stopped the task runs (E-1289).
func TestStopHoldsWhatWaits(t *testing.T) {
	ctx := context.Background()
	at := func(d time.Duration) *metav1.Time {
		return ptr(metav1.NewTime(time.Now().Add(d).Truncate(time.Second)))
	}
	for _, c := range []struct {
		name    string
		by      string
		yes     *metav1.Time
		stopped *metav1.Time
		runs    bool
	}{
		{"nobody stopped it", cellv1.PolicyAutonomy, at(-time.Minute), nil, true},
		{"stopped while it waited", cellv1.PolicyAutonomy, at(-time.Minute), at(0), false},
		{"stopped while the agent still sent it", cellv1.PolicyAutonomy, at(0), at(-time.Second), false},
		{"stopped before the person said yes", "ada", at(0), at(-30 * time.Second), true},
		{"stopped after the person said yes", "ada", at(-30 * time.Second), at(0), false},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 3}, Status: cellv1.AppStatus{ObservedGeneration: 3}}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
		job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job"}}
		if c.stopped != nil {
			job.Status.Stopped = &cellv1.TaskStop{By: "ada", At: *c.stopped}
		}
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "open", CreationTimestamp: *at(-time.Minute)}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Task: "job", AskedFor: "Let Anna edit",
			Command:   &cellv1.ChangeCommand{Argv: []string{"occ", "group:adduser", "editors", "anna"}, Effect: cellv1.EffectChange},
			Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: c.by, At: c.yes}}}
		k := fakeClient(app, pod, job, cr)
		ran := 0
		r := &ChangeReconciler{Client: k, Command: func(context.Context, string, string, string, []string, int64) ([]byte, error) {
			ran++
			return nil, nil
		}}
		for range 6 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
				t.Fatal(err)
			}
			if err := k.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
				t.Fatal(err)
			}
			if cr.Status.Phase.Ended() || ran > 0 {
				break
			}
		}
		if (ran == 1) != c.runs || !c.runs && (cr.Status.Phase != cellv1.RunFailed || cr.Status.Code != cellv1.CodeStepBefore || !strings.Contains(cr.Status.Message, "was stopped")) {
			t.Errorf("%s: %s %q, %d runs", c.name, cr.Status.Phase, cr.Status.Message, ran)
		}
	}
}

// A command a rule lets run by itself may wait for its turn longer than the
// call that made it: then its task hears how it went, as nothing after it
// starts (E-1289).
func TestTaskHearsOfAStepInLine(t *testing.T) {
	ctx := context.Background()
	argv := []string{"occ", "group:add", "marketing"}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 3}, Status: cellv1.AppStatus{ObservedGeneration: 3}}
	app.Spec.CommandRules = []cellv1.CommandRule{{Argv: argv, Effect: cellv1.EffectAdd}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	step := func(name, after string, cc *cellv1.ChangeCommand) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{cellv1.AnnotationAppGeneration: "3", cellv1.AnnotationAfter: after}},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Task: "job", AskedFor: "Make a folder for Marketing in Notes", Command: cc,
				Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
				Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyAutonomy, At: ptr(metav1.Now())}}}
	}
	first := step("first", "", &cellv1.ChangeCommand{Argv: []string{"occ", "x"}, Effect: cellv1.EffectChange})
	first.Status = cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppliedGeneration: 3}
	quiet := step("quiet", "first", &cellv1.ChangeCommand{Argv: argv, Effect: cellv1.EffectAdd, Trusted: true})
	last := step("last", "quiet", &cellv1.ChangeCommand{Argv: []string{"occ", "folder:share", "marketing"}, Effect: cellv1.EffectChange})
	k := fakeClient(app, pod, first, quiet, last)
	r := &ChangeReconciler{Client: k, Command: func(context.Context, string, string, string, []string, int64) ([]byte, error) {
		return nil, errors.New("exit 1")
	}}
	told := false
	for _, cr := range []*cellv1.ChangeRequest{quiet, last} {
		for range 6 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
				t.Fatal(err)
			}
			if err := k.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
				t.Fatal(err)
			}
			if cr.Status.Phase.Ended() {
				break
			}
		}
		told = told || cr.Status.FollowedBy != ""
	}
	if !told {
		t.Error("two steps did not work, and the task hears of neither")
	}
}

// A call a rule let run by itself is a change like any other (E-618): it
// goes only with a backup and while the rule stands, waits for the
// platform API to send it, ends as the API says it went, or as not sent
// or as one that may have run when nothing comes, and one that went goes
// on to the health check.
func TestCallChange(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	call := cellv1.AppCall{Method: "PUT", Path: "/users/jonas/enable"}
	rule, _ := call.Rule([]string{"path/1"}, "")
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "nextcloud", Generation: 3}, Spec: cellv1.AppSpec{CommandRules: []cellv1.CommandRule{rule}}}
	ago := func(d time.Duration) *metav1.Time { return &metav1.Time{Time: now.Add(-d)} }
	for _, c := range []struct {
		name    string
		backup  string
		applied *metav1.Time
		ann     map[string]string
		rules   bool
		phase   cellv1.RunPhase
		msg     string
	}{
		{"no-backup", "none", nil, nil, true, cellv1.RunFailed, "keeps no backups"},
		{"rule-gone", "c-pre", nil, nil, false, cellv1.RunFailed, "no longer lets calls like it"},
		{"go", "c-pre", nil, nil, true, cellv1.RunRunning, "sending the call"},
		{"waits", "c-pre", ago(time.Minute), nil, true, cellv1.RunRunning, "sending the call"},
		{"untaken", "c-pre", ago(3 * time.Minute), nil, true, cellv1.RunFailed, "did not go"},
		{"lost", "c-pre", ago(5 * time.Minute), map[string]string{cellv1.AnnotationCallSent: now.Add(-3 * time.Minute).Format(time.RFC3339)}, true, cellv1.RunFailed, "may have run"},
		{"refused", "c-pre", ago(time.Minute), map[string]string{cellv1.AnnotationCallOutcome: `{"status":404,"failure":"Nextcloud answered 404"}`}, true, cellv1.RunFailed, "Backup c-pre holds"},
		{"not-sent", "c-pre", ago(time.Minute), map[string]string{cellv1.AnnotationCallOutcome: `{"notSent":true,"failure":"no sign-in"}`}, true, cellv1.RunFailed, "Nothing changed"},
		{"garbled", "c-pre", ago(time.Minute), map[string]string{cellv1.AnnotationCallOutcome: "{"}, true, cellv1.RunFailed, "may have run"},
		{"went", "c-pre", ago(time.Minute), map[string]string{cellv1.AnnotationCallOutcome: `{"status":200}`}, true, cellv1.RunRunning, "took it; checking that everything works"},
	} {
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: c.name, Annotations: c.ann},
			Spec:   cellv1.ChangeRequestSpec{App: "nextcloud", Action: actionCall, Call: &call},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Backup: c.backup, AppliedAt: c.applied}}
		a := app.DeepCopy()
		if !c.rules {
			a.Spec.CommandRules = nil
		}
		cl := fakeClient(cr)
		r := &ChangeReconciler{Client: cl, Now: func() time.Time { return now }}
		var phase cellv1.RunPhase
		var msg string
		set := func(_ context.Context, p cellv1.RunPhase, m string, _ time.Duration) (ctrl.Result, error) {
			phase, msg = p, m
			return ctrl.Result{}, nil
		}
		end := func(_ context.Context, p cellv1.RunPhase, m string) (ctrl.Result, error) {
			phase, msg = p, m
			return ctrl.Result{}, nil
		}
		if _, err := r.call(ctx, cr, a, set, end); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if phase == "" {
			phase, msg = cr.Status.Phase, cr.Status.Message
		}
		if phase != c.phase || !strings.Contains(msg, c.msg) {
			t.Errorf("%s: %s %q", c.name, phase, msg)
		}
		switch c.name {
		case "go":
			if cr.Status.AppliedAt == nil {
				t.Error("the call was not let go")
			}
		case "went":
			if cr.Status.AppliedGeneration != 3 || cr.Status.PreviousSpec == nil {
				t.Errorf("no health check follows: %+v", cr.Status)
			}
			if got := callDone(cr); !strings.Contains(got, "answered 200") || !strings.Contains(got, "backup c-pre") {
				t.Errorf("done %q", got)
			}
		}
	}
	if quietCommand(&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Action: actionCall, Call: &call}}) {
		t.Error("a call counts as quiet: it would make no backup and wake no task")
	}
}

// A call by a rule runs as a change through the operator (E-618): the
// app's lock and its backup first, then the platform API's call, then the
// health check of a command.
func TestCallReconciles(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	ready := metav1.Condition{Type: condReady, Status: metav1.ConditionTrue, Reason: "Healthy", ObservedGeneration: 2, LastTransitionTime: metav1.NewTime(start.Add(-time.Hour))}
	call := cellv1.AppCall{Method: "PUT", Path: "/users/jonas/enable"}
	rule, _ := call.Rule([]string{"path/1"}, "")
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 2},
		Spec:   cellv1.AppSpec{CommandRules: []cellv1.CommandRule{rule}, Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}},
		Status: cellv1.AppStatus{ObservedGeneration: 2, Conditions: []metav1.Condition{ready}}}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-call-x"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCall, Call: &call,
		Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Task: "t",
		Approval: cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyAutonomy, At: ptr(metav1.NewTime(start))}}}
	c := fakeClient(app, cr)
	now := start
	r := &ChangeReconciler{Client: c, Now: func() time.Time { return now }}
	step := func() *cellv1.ChangeRequest {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
			t.Fatal(err)
		}
		var got cellv1.ChangeRequest
		if err := c.Get(ctx, client.ObjectKeyFromObject(cr), &got); err != nil {
			t.Fatal(err)
		}
		return &got
	}
	var got *cellv1.ChangeRequest
	for range 8 {
		if got = step(); got.Status.Backup != "" && got.Status.Backup != "none" {
			var b cellv1.Backup
			if err := c.Get(ctx, client.ObjectKey{Name: got.Status.Backup}, &b); err == nil {
				b.Status.Phase = cellv1.RunCompleted
				if err := c.Update(ctx, &b); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
	}
	if got.Status.Backup != "notes-call-x-pre" || got.Status.AppliedAt != nil {
		t.Fatalf("before the backup: %s %q backup %q", got.Status.Phase, got.Status.Message, got.Status.Backup)
	}
	for range 4 {
		if got = step(); got.Status.AppliedAt != nil {
			break
		}
	}
	if got.Status.AppliedAt == nil || got.Status.Message != "sending the call" {
		t.Fatalf("after the backup: %s %q", got.Status.Phase, got.Status.Message)
	}
	// The platform API sent it.
	got.Annotations = map[string]string{cellv1.AnnotationCallSent: now.Format(time.RFC3339), cellv1.AnnotationCallOutcome: `{"status":200}`}
	if err := c.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	if got = step(); got.Status.AppliedGeneration != 2 || got.Status.Phase.Ended() {
		t.Fatalf("after the call: %s %q", got.Status.Phase, got.Status.Message)
	}
	now = start.Add(commandSettle + time.Second)
	if got = step(); got.Status.Phase != cellv1.RunSucceeded || !strings.Contains(got.Status.Message, "backup notes-call-x-pre") || got.Status.FollowedBy != followTask {
		t.Fatalf("after the settle: %s %q, followed by %q", got.Status.Phase, got.Status.Message, got.Status.FollowedBy)
	}
}
