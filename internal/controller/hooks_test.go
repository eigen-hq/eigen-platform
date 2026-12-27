package controller

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/streaming/pkg/httpstream"
	streamspdy "k8s.io/streaming/pkg/httpstream/spdy"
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
			{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(time.Now().Add(-time.Hour))}}}}}}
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
		c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), settings("14"), app.DeepCopy(), pod.DeepCopy(), b).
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
	// Its after hook fails for the same reason: no word against the copy.
	if b, _ = run("export", "wake"); strings.Contains(b.Status.Message, "after hook") {
		t.Errorf("of an app that does not run: %q", b.Status.Message)
	}
	app.Status.Conditions = []metav1.Condition{{Type: condReady, Status: metav1.ConditionTrue}}
	if b, _ = run("export"); !strings.HasPrefix(b.Status.Message, "before hook export") {
		t.Errorf("of an app that runs: %q", b.Status.Message)
	}
	// One that ran and stays closed after its copy is no app to change, also
	// when a hook before it failed that may, or had nothing to run in.
	app.Spec.Backup.Hooks = append(app.Spec.Backup.Hooks, cellv1.BackupHook{Name: "off", When: "before", Container: "worker", Command: []string{"x"}})
	for _, fails := range [][]string{{"quiet", "wake"}, {"wake"}} {
		if b, _ = run(fails...); b.Status.Phase != cellv1.RunFailed || !strings.HasSuffix(b.Status.Message, "after hook wake: command terminated with exit code 3") {
			t.Errorf("of an app that runs, %v fail: %s %q", fails, b.Status.Phase, b.Status.Message)
		}
	}
}

// An app that does not run as its copy ends does not stay in the maintenance
// mode its before hook put it in (E-1444): the backup is over at once and holds
// nothing, and the app is let out as soon as it runs and nobody works on it.
func TestAfterHooksRunOnceTheAppDoes(t *testing.T) {
	ctx := context.Background()
	start := time.Now().Truncate(time.Second)
	var (
		c    client.Client
		pod  *corev1.Pod
		b    *cellv1.Backup
		now  time.Time
		fail map[string]error // of the commands in the app
		ran  []string
		next time.Duration
	)
	look := func(t *testing.T, times int) {
		t.Helper()
		r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", Now: func() time.Time { return now },
			Exec: func(_ context.Context, _, _, _ string, command []string) error {
				if fail[command[0]] == nil {
					ran = append(ran, command[0])
				}
				return fail[command[0]]
			}}
		for range times {
			res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)})
			if err != nil {
				t.Fatal(err)
			}
			next = res.RequeueAfter
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
			t.Fatal(err)
		}
	}
	is := func(t *testing.T, ended cellv1.RunPhase, wake string, again time.Duration) {
		t.Helper()
		var hooks []string
		for _, h := range b.Status.Hooks {
			hooks = append(hooks, h.Name+" "+h.Phase)
		}
		if got := strings.Join(hooks, ", "); b.Status.Phase != ended || got != "quiet Succeeded, wake "+wake || next != again {
			t.Fatalf("backup %s %q, hooks %s, next look after %s", b.Status.Phase, b.Status.Message, got, next)
		}
	}
	do := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// starts runs the app's container since now.
	starts := func(t *testing.T) {
		t.Helper()
		pod.ResourceVersion, pod.Status.ContainerStatuses[0].State.Running.StartedAt = "", metav1.NewTime(now)
		do(t, c.Create(ctx, pod))
	}
	// copied is a backup of the app up to the moment its copy is there; just
	// before, the app stops, or something else happens.
	copied := func(t *testing.T, before func(), more ...cellv1.BackupHook) {
		t.Helper()
		var app *cellv1.App
		app, pod = hooked("quill", append([]cellv1.BackupHook{
			{Name: "quiet", When: "before", Container: "app", Command: []string{"quiet"}},
			{Name: "wake", When: "after", Container: "app", Command: []string{"wake"}}}, more...)...)
		pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill-data"}}
		b = &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", UID: "b1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
		now, fail, ran = start, nil, nil
		c = fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), settings("14"), app, pod, pvc, b).
			WithStatusSubresource(&cellv1.Backup{}, &batchv1.Job{}, &corev1.Pod{}).Build()
		look(t, 4)
		now = now.Add(time.Minute)
		before()
		endJob(t, c, jobName("backup", "quill-1"), true, `[{"short_id":"s1","id":"s1","tags":["claims=recorded","claim=quill-data"]}]`)
		look(t, 1)
	}
	stops := func() { do(t, c.Delete(ctx, pod)) }
	lock := func(t *testing.T, holder string) {
		t.Helper()
		var app cellv1.App
		do(t, c.Get(ctx, client.ObjectKey{Name: "quill"}, &app))
		app.Annotations = map[string]string{lockKey: holder}
		do(t, c.Update(ctx, &app))
	}

	t.Run("it runs again, however late", func(t *testing.T) {
		copied(t, stops)
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting", hookAgain)
		var app cellv1.App
		if do(t, c.Get(ctx, client.ObjectKey{Name: "quill"}, &app)); app.Annotations[lockKey] != "" {
			t.Errorf("the app is held by %s", app.Annotations[lockKey])
		}
		now = now.Add(20 * time.Hour)
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting", hookAgain)
		starts(t)
		look(t, 2)
		is(t, cellv1.RunCompleted, "Succeeded", 0)
		if want := []string{"quiet", "wake"}; !slices.Equal(ran, want) {
			t.Errorf("ran %v, want %v", ran, want)
		}
	})
	t.Run("nobody reaches its machine", func(t *testing.T) {
		copied(t, func() {
			fail = map[string]error{"wake": unreached{errors.New("error dialing backend: connect: no route to host")}}
		})
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting", hookAgain)
		fail = nil
		look(t, 1)
		is(t, cellv1.RunCompleted, "Succeeded", 0)
	})
	t.Run("it just started", func(t *testing.T) {
		copied(t, func() {
			stops()
			starts(t)
			fail = map[string]error{"wake": errors.New("command terminated with exit code 7")}
		})
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting", hookAgain)
		fail = nil
		look(t, 1)
		is(t, cellv1.RunCompleted, "Succeeded", 0)
	})
	t.Run("it is up and the command fails", func(t *testing.T) {
		copied(t, func() {
			stops()
			starts(t)
			fail = map[string]error{"wake": errors.New("command terminated with exit code 7")}
		})
		now = now.Add(hookWait)
		look(t, 1)
		is(t, cellv1.RunCompleted, "Failed", 0)
		copied(t, func() { fail = map[string]error{"wake": errors.New("command terminated with exit code 7")} })
		look(t, 1)
		is(t, cellv1.RunFailed, "Failed", 0)
	})
	t.Run("the second waits behind the first, and ends with it", func(t *testing.T) {
		open := cellv1.BackupHook{Name: "open", When: "after", Container: "app", Command: []string{"open"}}
		restarted := func() {
			stops()
			starts(t)
			fail = map[string]error{"wake": errors.New("command terminated with exit code 7")}
		}
		copied(t, restarted, open)
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting, open Waiting", hookAgain)
		fail = nil
		look(t, 1)
		is(t, cellv1.RunCompleted, "Succeeded, open Succeeded", 0)
		if want := []string{"quiet", "wake", "open"}; !slices.Equal(ran, want) {
			t.Errorf("ran %v, want %v", ran, want)
		}
		copied(t, restarted, open)
		look(t, 1)
		now = now.Add(hookWait)
		look(t, 1)
		is(t, cellv1.RunCompleted, "Failed, open Skipped", 0)
	})
	t.Run("a change is at it", func(t *testing.T) {
		copied(t, stops)
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "up"}, Spec: cellv1.ChangeRequestSpec{App: "quill"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning}}
		do(t, c.Create(ctx, cr))
		lock(t, "ChangeRequest/up")
		starts(t)
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting", hookAgain)
		cr.Status.Phase = cellv1.RunCompleted
		do(t, c.Update(ctx, cr))
		look(t, 1)
		is(t, cellv1.RunCompleted, "Succeeded", 0)
	})
	t.Run("it goes", func(t *testing.T) {
		copied(t, stops)
		do(t, c.Delete(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}}))
		look(t, 1)
		is(t, cellv1.RunCompleted, "Waiting", 0)
	})
}

// A command that never got to its container is told from one that failed there:
// only the first is worth another try.
func TestExecTellsWhatNeverArrived(t *testing.T) {
	exit := func(w http.ResponseWriter, r *http.Request) {
		if _, err := httpstream.Handshake(r, w, []string{"v4.channel.k8s.io"}); err != nil {
			t.Error(err)
			return
		}
		conn := streamspdy.NewResponseUpgrader().UpgradeResponse(w, r, func(s httpstream.Stream, replied <-chan struct{}) error {
			go func() {
				<-replied
				if s.Headers().Get(corev1.StreamType) == corev1.StreamTypeError {
					_, _ = io.WriteString(s, `{"status":"Failure","reason":"NonZeroExitCode","details":{"causes":[{"reason":"ExitCode","message":"7"}]}}`)
				}
				_ = s.Close()
			}()
			return nil
		})
		<-conn.CloseChan()
	}
	for _, tc := range []struct {
		name    string
		serve   http.HandlerFunc
		arrived bool
		says    string
	}{
		{"its machine does not answer", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "error dialing backend: dial tcp 10.0.0.2:10250: connect: no route to host", http.StatusInternalServerError)
		}, false, "no route to host"},
		{"it fails there", exit, true, "command terminated with exit code 7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.serve)
			defer srv.Close()
			run, err := PodExec(&rest.Config{Host: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			err = run(t.Context(), "app-quill", "quill-0", "app", []string{"wake"})
			if err == nil || !strings.Contains(err.Error(), tc.says) || errors.As(err, new(unreached)) == tc.arrived {
				t.Errorf("%T %v", err, err)
			}
		})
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
	c := fakeClient(app, rs, longhornCell())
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
	// Just started, it may not be ready for the command.
	pod.Status.ContainerStatuses[0].State.Running.StartedAt = metav1.NewTime(now)
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	ran.fail = map[string]bool{"wake": true}
	if got := step(); got.Status.Phase != cellv1.RunRunning {
		t.Fatalf("the app just started: %s %q", got.Status.Phase, got.Status.Message)
	}
	ran.fail, ran.ran = nil, nil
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

	// The first of two fails for good: the restore ends with it and lets the
	// app go, though the second still waited.
	var two cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "quill"}, &two); err != nil {
		t.Fatal(err)
	}
	two.Spec.Backup.Hooks = append(two.Spec.Backup.Hooks, cellv1.BackupHook{Name: "open", When: "after", Container: "app", Command: []string{"open"}})
	if err := c.Update(ctx, &two); err != nil {
		t.Fatal(err)
	}
	first := rs.DeepCopy()
	first.Name, first.ResourceVersion = "restore-quill-3", ""
	first.Status.AppStartedAt = ptr(metav1.NewTime(now))
	if err := c.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	pod.ResourceVersion = ""
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	rs, ran.fail = first, map[string]bool{"wake": true}
	if got := step(); got.Status.Phase != cellv1.RunRunning || len(got.Status.Hooks) != 2 {
		t.Fatalf("both wait: %s %+v", got.Status.Phase, got.Status.Hooks)
	}
	now = now.Add(hookWait)
	if got := step(); got.Status.Phase != cellv1.RunCompleted || !strings.HasSuffix(got.Status.Message, "; after hook wake: command terminated with exit code 3") ||
		got.Status.Hooks[1].Phase != "Skipped" {
		t.Errorf("the first fails for good: %s %q %+v", got.Status.Phase, got.Status.Message, got.Status.Hooks)
	}
}
