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

// An app's admin command runs once in its container, from the manifest
// as it is then (E-531): a read ends with its output, a failure says how
// it ended and what it printed, a run the operator lost is never repeated,
// and a change goes on to the health check.
func TestCommand(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 4}, Spec: cellv1.AppSpec{Admin: &cellv1.AppAdmin{Commands: []cellv1.AdminCommand{
		{Name: "list-groups", Description: "Lists.", Effect: cellv1.EffectRead, Command: []string{"occ", "group:list"}},
		{Name: "add-to-group", Description: "Adds.", Effect: cellv1.EffectChange, Command: []string{"occ", "group:adduser", "{group}", "{user}"},
			Params: []cellv1.CommandParam{{Name: "group", Pattern: "[a-z]+"}, {Name: "user", Pattern: "[a-z]+"}}},
	}}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	change := func(name string, cmd cellv1.ChangeCommand) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Command: &cmd},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Backup: "notes-pre"}}
	}
	read := change("read", cellv1.ChangeCommand{Name: "list-groups", Effect: cellv1.EffectRead})
	add := change("add", cellv1.ChangeCommand{Name: "add-to-group", Effect: cellv1.EffectChange, Args: map[string]string{"group": "editors", "user": "anna"}})
	lost := change("lost", cellv1.ChangeCommand{Name: "list-groups", Effect: cellv1.EffectRead})
	lost.Status.AppliedAt = &metav1.Time{Time: time.Now()}
	c := fakeClient(k8s.Scheme(), read, add, lost, pod)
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

	if phase, msg := run(read); phase != cellv1.RunSucceeded || read.Status.Output != out || read.Status.AppliedAt == nil {
		t.Errorf("read: %s %q, output %q", phase, msg, read.Status.Output)
	}
	if phase, msg := run(lost); phase != cellv1.RunFailed || !strings.Contains(msg, "may have run") || len(ran) != 1 {
		t.Errorf("a run the operator lost: %s %q, %d runs", phase, msg, len(ran))
	}
	out, fail = "user anna not found\n", exec.CodeExitError{Err: context.Canceled, Code: 1}
	if phase, msg := run(add); phase != cellv1.RunFailed || !strings.Contains(msg, "exit code 1") || !strings.Contains(msg, "user anna not found") ||
		!strings.Contains(msg, "notes-pre") || !slices.Equal(ran[1], []string{"occ", "group:adduser", "editors", "anna"}) {
		t.Errorf("failed change: %s %q, ran %v", phase, msg, ran)
	}
	ok := change("ok", cellv1.ChangeCommand{Name: "add-to-group", Effect: cellv1.EffectChange, Args: map[string]string{"group": "editors", "user": "anna"}})
	if err := c.Create(ctx, ok); err != nil {
		t.Fatal(err)
	}
	fail = nil
	if phase, _ := run(ok); phase != "" || ok.Status.PreviousSpec == nil || ok.Status.AppliedGeneration != 4 {
		t.Errorf("a change goes on to the health check: %s, %+v", phase, ok.Status)
	}
	// The manifest as it is now: a command it marks otherwise does not run.
	stale := change("stale", cellv1.ChangeCommand{Name: "add-to-group", Effect: cellv1.EffectAdd, Args: map[string]string{"group": "editors", "user": "anna"}})
	if err := c.Create(ctx, stale); err != nil {
		t.Fatal(err)
	}
	if phase, msg := run(stale); phase != cellv1.RunFailed || !strings.Contains(msg, "now marks it change") || len(ran) != 3 {
		t.Errorf("stale effect: %s %q", phase, msg)
	}
	// The help of a CLI runs with --help right after the program, as the
	// user it names, and ends with what it printed.
	out = "Usage: group:adduser\n"
	help := change("help", cellv1.ChangeCommand{Help: []string{"/var/www/html/occ", "group:adduser"}, User: "www-data", Effect: cellv1.EffectRead})
	if err := c.Create(ctx, help); err != nil {
		t.Fatal(err)
	}
	if phase, _ := run(help); phase != cellv1.RunSucceeded || help.Status.Output != out ||
		!slices.Equal(ran[3], []string{"runuser", "-u", "www-data", "--", "/var/www/html/occ", "--help", "group:adduser"}) {
		t.Errorf("help: %s, ran %v", phase, ran[len(ran)-1])
	}
	// A command found out runs as given and goes on to the health check,
	// whatever the agent expected of it.
	found := change("found", cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "user:disable", "anna"}, Effect: cellv1.EffectRead})
	if err := c.Create(ctx, found); err != nil {
		t.Fatal(err)
	}
	if phase, _ := run(found); phase != "" || found.Status.AppliedGeneration != 4 || !slices.Equal(ran[4], []string{"/var/www/html/occ", "user:disable", "anna"}) {
		t.Errorf("a command found out: %s, %+v, ran %v", phase, found.Status, ran[len(ran)-1])
	}
}

// Through the controller: a read an agent's policy approved runs without a
// backup and ends with what it printed; a change waits for the app's next
// probes before its health check passes it (E-531).
func TestCommandReconciles(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	ready := metav1.Condition{Type: condReady, Status: metav1.ConditionTrue, Reason: "Healthy", ObservedGeneration: 2, LastTransitionTime: metav1.NewTime(start.Add(-time.Hour))}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 2}, Spec: cellv1.AppSpec{Admin: &cellv1.AppAdmin{Commands: []cellv1.AdminCommand{
		{Name: "list-groups", Description: "Lists.", Effect: cellv1.EffectRead, Command: []string{"occ", "group:list"}},
		{Name: "disable", Description: "Disables.", Effect: cellv1.EffectChange, Command: []string{"occ", "user:disable", "{user}"}, Params: []cellv1.CommandParam{{Name: "user", Pattern: "[a-z]+"}}},
	}}}, Status: cellv1.AppStatus{ObservedGeneration: 2, Conditions: []metav1.Condition{ready}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	change := func(name string, cmd cellv1.ChangeCommand) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionCommand, Command: &cmd,
			Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyAutonomy, At: ptr(metav1.NewTime(start))}}}
	}
	read := change("read", cellv1.ChangeCommand{Name: "list-groups", Effect: cellv1.EffectRead})
	off := change("off", cellv1.ChangeCommand{Name: "disable", Effect: cellv1.EffectChange, Args: map[string]string{"user": "anna"}})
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
		t.Fatalf("read: %s %q, output %q, backup %q, %d runs", got.Status.Phase, got.Status.Message, got.Status.Output, got.Status.Backup, ran)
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
