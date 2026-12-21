package controller

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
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
	c := fakeClient(k8s.Scheme(), read, lost, add, help, found, stale, pod)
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
		set := func(cellv1.RunPhase, string, time.Duration) (ctrl.Result, error) { return ctrl.Result{}, nil }
		end := func(p cellv1.RunPhase, m string) (ctrl.Result, error) { phase, msg = p, m; return ctrl.Result{}, nil }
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
	c := fakeClient(k8s.Scheme(), app, pod, read, off)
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

// A call a rule let run by itself ends as the platform API says it went,
// or as one that may have run when nothing comes (E-608).
func TestCallChangeEnds(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	r := &ChangeReconciler{Now: func() time.Time { return now }}
	var phase cellv1.RunPhase
	var msg string
	set := func(p cellv1.RunPhase, m string, _ time.Duration) (ctrl.Result, error) {
		phase, msg = p, m
		return ctrl.Result{}, nil
	}
	end := func(p cellv1.RunPhase, m string) (ctrl.Result, error) { phase, msg = p, m; return ctrl.Result{}, nil }
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "c", CreationTimestamp: metav1.NewTime(now.Add(-time.Minute))},
		Spec: cellv1.ChangeRequestSpec{App: "nextcloud", Action: actionCall, Call: &cellv1.AppCall{Method: "PUT", Path: "/x"}}}
	for _, c := range []struct {
		outcome string
		age     time.Duration
		phase   cellv1.RunPhase
		msg     string
	}{
		{"", time.Minute, cellv1.RunPending, "the platform API sends the call"},
		{`{"status":200}`, time.Minute, cellv1.RunSucceeded, "nextcloud answered 200"},
		{`{"status":404,"failure":"Nextcloud answered 404"}`, time.Minute, cellv1.RunFailed, "Nextcloud answered 404"},
		{"", 3 * time.Minute, cellv1.RunFailed, "it may have run"},
		{"{", time.Minute, cellv1.RunFailed, "may have run"},
	} {
		cr.Annotations = map[string]string{cellv1.AnnotationCallOutcome: c.outcome}
		cr.CreationTimestamp = metav1.NewTime(now.Add(-c.age))
		if _, err := r.call(cr, set, end); err != nil || phase != c.phase || !strings.Contains(msg, c.msg) {
			t.Errorf("%q after %s: %s %q %v", c.outcome, c.age, phase, msg, err)
		}
	}
	if !quietCommand(cr) {
		t.Error("a call makes a backup or wakes its task")
	}
}
