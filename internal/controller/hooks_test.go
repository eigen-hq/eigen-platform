package controller

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// hooked is an app with backup hooks and a pod that runs its container.
func hooked(name string, hooks ...cellv1.BackupHook) (*cellv1.App, *corev1.Pod) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, UID: "quill-uid"}, Spec: cellv1.AppSpec{Backup: cellv1.BackupPolicy{Hooks: hooks}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(name), Name: name + "-0"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{
			{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	return app, pod
}

// calls records the commands a fake Exec ran; a command named in fail fails.
type calls struct {
	ran  []string
	fail map[string]bool
}

func (c *calls) exec(_ context.Context, _, pod, container string, command []string) error {
	cmd := strings.Join(command, " ")
	c.ran = append(c.ran, pod+"/"+container+": "+cmd)
	if c.fail[cmd] {
		return errors.New("command terminated with exit code 3")
	}
	return nil
}

// A backup runs the app's before hooks first, each result kept on it; one
// that may continue does not stop it, one that fails it does, and the
// after hooks run however the backup ends (E-402).
func TestBackupHooks(t *testing.T) {
	ctx := context.Background()
	app, pod := hooked("quill",
		cellv1.BackupHook{Name: "export", When: "before", Container: "app", Command: []string{"export"}},
		cellv1.BackupHook{Name: "quiet", When: "before", Container: "app", Command: []string{"quiet"}, OnError: "continue"},
		cellv1.BackupHook{Name: "wake", When: "after", Container: "app", Command: []string{"wake"}},
		cellv1.BackupHook{Name: "elsewhere", When: "after", Container: "worker", Command: []string{"x"}})
	reason := ""
	run := func(fail ...string) (*cellv1.Backup, *calls) {
		t.Helper()
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill", Reason: reason}}
		c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(targetSecret(), settings("14"), app.DeepCopy(), pod.DeepCopy(), b).
			WithStatusSubresource(&cellv1.Backup{}).Build()
		ran := &calls{fail: map[string]bool{}}
		for _, f := range fail {
			ran.fail[f] = true
		}
		r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", Exec: ran.exec}
		for range 6 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
				t.Fatal(err)
			}
		}
		// The target goes: the backup fails, its after hooks still run.
		if err := c.Delete(ctx, targetSecret()); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
			t.Fatal(err)
		}
		return b, ran
	}
	phases := func(b *cellv1.Backup) string {
		var out []string
		for _, h := range b.Status.Hooks {
			out = append(out, h.When+" "+h.Name+" "+h.Phase)
		}
		return strings.Join(out, ", ")
	}

	b, ran := run("quiet")
	want := []string{"quill-0/app: export", "quill-0/app: quiet", "quill-0/app: wake"}
	if !slices.Equal(ran.ran, want) {
		t.Errorf("ran %q, want %q", ran.ran, want)
	}
	if got := phases(b); got != "before export Succeeded, before quiet Failed, after wake Succeeded, after elsewhere Skipped" {
		t.Errorf("hooks: %s", got)
	}
	if b.Status.Phase != cellv1.RunFailed || !strings.Contains(b.Status.Message, "the cell has no backup target yet") {
		t.Errorf("backup: %s %q", b.Status.Phase, b.Status.Message)
	}

	// A hook that fails the backup stops it before its data is copied.
	b, ran = run("export")
	if want := []string{"quill-0/app: export", "quill-0/app: wake"}; !slices.Equal(ran.ran, want) {
		t.Errorf("ran %q, want %q", ran.ran, want)
	}
	if b.Status.Phase != cellv1.RunFailed || b.Status.Message != "before hook export: command terminated with exit code 3" {
		t.Errorf("backup: %s %q", b.Status.Phase, b.Status.Message)
	}

	// Before a change that sets right an app that does not run, what is there
	// is copied all the same (E-1243); of one that runs it is not.
	reason = preChange
	if b, _ = run("export"); !strings.Contains(b.Status.Message, "the cell has no backup target yet") {
		t.Errorf("of an app that does not run: %q", b.Status.Message)
	}
	app.Status.Conditions = []metav1.Condition{{Type: condReady, Status: metav1.ConditionTrue}}
	if b, _ = run("export"); !strings.HasPrefix(b.Status.Message, "before hook export") {
		t.Errorf("of an app that runs: %q", b.Status.Message)
	}
}

// A restore brings the data back as the before hooks left it: once the app
// runs again it runs the after hooks, and skips them when it does not run
// within a while (E-402).
func TestRestoreRunsAfterHooks(t *testing.T) {
	ctx := context.Background()
	app, pod := hooked("quill", cellv1.BackupHook{Name: "wake", When: "after", Container: "app", Command: []string{"wake"}})
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "restore-quill", Finalizers: []string{restoreFinalizer}},
		Spec: cellv1.RestoreSpec{App: "quill"},
		Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: stepStart, AppUID: "quill-uid",
			Resolved: &cellv1.ResolvedBackup{Backup: "quill-1", ClaimsRecorded: true}}}
	c := fakeClient(k8s.Scheme(), app, rs, longhornCell())
	withTarget(t, c, app)
	now := time.Now()
	ran := &calls{}
	r := &RestoreReconciler{Client: c, Exec: ran.exec, Now: func() time.Time { return now }}
	step := func() *cellv1.Restore {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(rs)}); err != nil {
			t.Fatal(err)
		}
		var got cellv1.Restore
		if err := c.Get(ctx, client.ObjectKeyFromObject(rs), &got); err != nil {
			t.Fatal(err)
		}
		return &got
	}
	for range 3 {
		if got := step(); got.Status.Phase != cellv1.RunRunning || got.Status.AppStartedAt == nil {
			t.Fatalf("before the app runs: %s %v", got.Status.Phase, got.Status.AppStartedAt)
		}
	}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	got := step()
	if got.Status.Phase != cellv1.RunCompleted || got.Status.Message != "brought back from its backup" || len(ran.ran) != 1 ||
		len(got.Status.Hooks) != 1 || got.Status.Hooks[0].Phase != "Succeeded" {
		t.Errorf("after the app runs: %s %q %v %+v", got.Status.Phase, got.Status.Message, ran.ran, got.Status.Hooks)
	}

	// An app that does not run again within the wait: the hook is skipped.
	late := rs.DeepCopy()
	late.Name, late.ResourceVersion = "restore-quill-2", ""
	late.Status.AppStartedAt = ptr(metav1.NewTime(now.Add(-hookWait - time.Minute)))
	if err := c.Delete(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, late); err != nil {
		t.Fatal(err)
	}
	rs = late
	if got := step(); got.Status.Phase != cellv1.RunCompleted || len(got.Status.Hooks) != 1 || got.Status.Hooks[0].Phase != "Skipped" {
		t.Errorf("late: %s %q %+v", got.Status.Phase, got.Status.Message, got.Status.Hooks)
	}
}
