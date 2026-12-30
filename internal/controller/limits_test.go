package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// The watchdog ends a command that uses no CPU and moves no bytes, puts
// what it did last in the termination message and exits 124; a command
// that ends by itself keeps its exit code (E-520).
func TestWatchdogScript(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cpu := write("cpu.stat", "usage_usec 1000\nuser_usec 800\n")
	net := write("net.dev", "Inter-|   Receive\n face |bytes\n  eth0:     152       2    0    0    0     0          0         0       42       1    0    0    0     0       0          0\n")
	// The container's PID 1 and all its processes are this shell and its
	// command here, never the machine's.
	script := strings.NewReplacer("/sys/fs/cgroup/cpu.stat", cpu, "/proc/net/dev", net, "/tmp/", dir+"/",
		"/dev/termination-log", filepath.Join(dir, "log"), "kill -TERM -1", ":", "kill -KILL -1", ":").Replace(watchdogScript)
	if strings.Contains(script, " -1") {
		t.Fatal("the script would signal every process of the machine")
	}
	run := func(command string) (int, string) {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, "log"))
		_ = os.Remove(filepath.Join(dir, "stalled"))
		cmd := exec.Command("sh", "-c", script, "watchdog", "the copy to the export", "sh", "-c", command)
		cmd.Env = append(os.Environ(), "STALL=2", "TICK=1", "STEP="+filepath.Join(dir, "step"))
		err := cmd.Run()
		code := 0
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		log, _ := os.ReadFile(filepath.Join(dir, "log"))
		return code, string(log)
	}
	if code, log := run(`printf %s "the copy of volume data" > "$STEP"; sleep 30`); code != stalledExit || !strings.HasSuffix(log, "\nstalled 2 the copy of volume data\n") {
		t.Errorf("a stalled copy: exit %d, %q", code, log)
	}
	if code, log := run("exit 3"); code != 3 || log != "" {
		t.Errorf("a failed command: exit %d, %q", code, log)
	}
	// What the command reported stays first.
	if code, log := run("echo partial > " + filepath.Join(dir, "log") + "; sleep 30"); code != stalledExit || !strings.HasPrefix(log, "partial\n") {
		t.Errorf("a report before the stall: exit %d, %q", code, log)
	}
	if _, step, idle := cutStalled("removed 0: \n{\"x\":1}\nstalled 600 the copy to the backup target\n"); step != "the copy to the backup target" || idle != 10*time.Minute {
		t.Errorf("cutStalled: %q %v", step, idle)
	}
	if rest, step, _ := cutStalled("restic says: installed 3"); step != "" || rest != "restic says: installed 3" {
		t.Errorf("a message without the line: %q %q", rest, step)
	}
}

// A database's dump is watched; its load on a restore is not: the server
// builds its indexes while the client waits, which looks like no progress
// (E-520).
func TestLimitedDatabaseLoad(t *testing.T) {
	for _, restore := range []bool{false, true} {
		job := &batchv1.Job{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "database", Command: []string{"sh", "-c", "load"}}}}}}}
		limited(job, copyLimit, true, restore)
		watched := job.Spec.Template.Spec.Containers[0].Command[2] == literal(watchdogScript)
		if watched == restore || *job.Spec.ActiveDeadlineSeconds != int64(copyLimit/time.Second) {
			t.Errorf("restore %v: watched %v, deadline %d", restore, watched, *job.Spec.ActiveDeadlineSeconds)
		}
	}
}

// A backup whose copy made no progress ends Failed with what happened, and
// lets the app go; one whose pod never started ends too, its Job gone
// (E-520).
func TestBackupStopsAtTimeLimit(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill-uid"},
		Spec: cellv1.AppSpec{Title: "Quill", Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill-data"}}
	run := func(t *testing.T, end func(c client.Client, job *batchv1.Job)) (*cellv1.Backup, client.Client) {
		t.Helper()
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", UID: "b-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
		c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), settings("14"), app.DeepCopy(), pvc.DeepCopy(), b).
			WithStatusSubresource(&cellv1.Backup{}, &batchv1.Job{}).Build()
		clock := now
		r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", Now: func() time.Time { return clock }}
		reconcile := func() {
			t.Helper()
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
				t.Fatal(err)
			}
		}
		var job batchv1.Job
		for range 6 {
			reconcile()
			if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("backup", b.Name)}, &job); err == nil {
				break
			}
		}
		if job.Spec.ActiveDeadlineSeconds == nil || *job.Spec.ActiveDeadlineSeconds != int64(copyLimit/time.Second) || job.Spec.PodFailurePolicy == nil || len(job.Spec.PodFailurePolicy.Rules) != 2 {
			t.Fatalf("the backup's Job has no limits: %+v", job.Spec)
		}
		if cmd := job.Spec.Template.Spec.Containers[0].Command; len(cmd) < 5 || cmd[2] != literal(watchdogScript) || cmd[4] != "reaching the backup target" {
			t.Fatalf("the copy runs without the watchdog: %q", cmd)
		}
		clock = now.Add(30 * time.Minute)
		end(c, &job)
		for range 3 {
			reconcile()
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
			t.Fatal(err)
		}
		return b, c
	}

	t.Run("no progress", func(t *testing.T) {
		b, c := run(t, func(c client.Client, job *batchv1.Job) {
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy}}
			if err := c.Status().Update(ctx, job); err != nil {
				t.Fatal(err)
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: job.Name + "-x", Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
				Status: corev1.PodStatus{Phase: corev1.PodFailed, ContainerStatuses: []corev1.ContainerStatus{{Name: "restic", State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{ExitCode: stalledExit, Message: "removed 0: \n\nstalled 600 the copy to the backup target\n"}}}}}}
			if err := c.Create(ctx, pod); err != nil {
				t.Fatal(err)
			}
		})
		want := "The backup of Quill stopped after 30 minutes: the copy to the backup target made no progress for 10 minutes. Nothing in the app changed. Try again, or ask Ops."
		if b.Status.Phase != cellv1.RunFailed || b.Status.Message != want {
			t.Errorf("backup %s: %q\nwant %q", b.Status.Phase, b.Status.Message, want)
		}
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("backup", b.Name)}, &batchv1.Job{}); err != nil {
			t.Errorf("the job of a backup that failed is gone, and with it what it said: %v", err)
		}
		var a cellv1.App
		if err := c.Get(ctx, client.ObjectKey{Name: "quill"}, &a); err != nil || a.Annotations[lockKey] != "" {
			t.Errorf("the app stays held: %q %v", a.Annotations[lockKey], err)
		}
	})

	t.Run("never started", func(t *testing.T) {
		b, c := run(t, func(c client.Client, job *batchv1.Job) {
			job.Status.StartTime = &metav1.Time{Time: now}
			if err := c.Status().Update(ctx, job); err != nil {
				t.Fatal(err)
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: job.Name + "-x", Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
				Status: corev1.PodStatus{Phase: corev1.PodPending}}
			ev := &corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "e1"}, Type: corev1.EventTypeWarning,
				InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: pod.Name}, LastTimestamp: metav1.Time{Time: now.Add(time.Minute)},
				Message: "0/2 nodes are available: 2 Insufficient memory."}
			for _, o := range []client.Object{pod, ev} {
				if err := c.Create(ctx, o); err != nil {
					t.Fatal(err)
				}
			}
		})
		if b.Status.Phase != cellv1.RunFailed || !strings.Contains(b.Status.Message, "stopped after 30 minutes: its job did not start within 15 minutes: there is no room for it on the machine.") ||
			!strings.HasSuffix(b.Status.Message, " Details: 0/2 nodes are available: 2 Insufficient memory.") {
			t.Errorf("backup %s: %q", b.Status.Phase, b.Status.Message)
		}
		var job batchv1.Job
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("backup", b.Name)}, &job); err == nil && job.DeletionTimestamp.IsZero() {
			t.Error("the Job that never started stays")
		}
	})
}

// A backup of an app whose database stopped full, or paused its archive, ends
// at once and says how it goes on (E-1050): it would hold the change that
// gives the database its room.
func TestBackupOfADatabaseWithoutRoom(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		db   *unstructured.Unstructured
		says []string
	}{
		{pausedDatabase("app-quill", now.Add(-2*time.Hour)), []string{"on 2026-12-25 01:00 UTC its database stopped collecting", "its newest backup, from 2026-12-24 03:00 UTC", "go on by themselves"}},
		{stoppedFull(postgresAt("app-quill", dbCluster, "1Gi", "crypt-20261201t030000")), []string{"its database ran out of room and stopped. It gets more room"}},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill-uid"},
			Spec: cellv1.AppSpec{Title: "Quill", Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
		good := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-0"}, Spec: cellv1.BackupSpec{App: "quill"},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: ptr(metav1.NewTime(now.Add(-24 * time.Hour)))}}
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", UID: "b-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
		c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), settings("14"), app, good, b, tc.db).
			WithStatusSubresource(&cellv1.Backup{}).Build()
		r := &BackupReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		for range 5 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
			t.Fatal(err)
		}
		for _, want := range append(tc.says, "The backup of Quill did not run") {
			if b.Status.Phase != cellv1.RunFailed || !strings.Contains(b.Status.Message, want) {
				t.Errorf("%s: %q, without %q", b.Status.Phase, b.Status.Message, want)
			}
		}
	}
}

// An export's part that made no progress ends Failed with what happened,
// its key gone and the app let go; the export goes on (E-520).
func TestExportStopsAtTimeLimit(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	quill := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}, Spec: cellv1.AppSpec{Title: "Quill", Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill-data"}}
	ex := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "export-1", UID: "ex-1"}, Spec: cellv1.ExportSpec{Folder: "example.org-2026-12-12-1200"}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), quill, pvc, ex).
		WithStatusSubresource(&cellv1.Export{}, &cellv1.App{}, &batchv1.Job{}).Build()
	clock := now
	// The store takes kubernetes.yaml (E-617) and forgets it.
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	r := &ExportReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return clock },
		Store: &s3.Client{URL: srv.URL, Region: "us-east-1", KeyID: "k", Secret: "s", HTTP: srv.Client()}}
	reconcile := func() {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(ex)}); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(ex), ex); err != nil {
			t.Fatal(err)
		}
	}
	var job batchv1.Job
	for range 6 {
		reconcile()
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("export", ex.Name)}, &job); err == nil {
			break
		}
	}
	if job.Spec.PodFailurePolicy == nil || job.Spec.ActiveDeadlineSeconds == nil {
		t.Fatalf("the export's Job has no limits: %+v", job.Spec)
	}
	job.Status.StartTime = &metav1.Time{Time: now}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: job.Name + "-x", Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: exportMain, State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: stalledExit, Message: "\nstalled 600 the copy to the export\n"}}}}}}); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(25 * time.Minute)
	for range 3 {
		reconcile()
	}
	want := "The export of Quill stopped after 25 minutes: the copy to the export made no progress for 10 minutes. Nothing in the app changed; this export holds no complete copy of it. Export again, or ask Ops."
	if q := exportedApp(ex, "quill"); q == nil || q.Phase != cellv1.RunFailed || q.Message != want || !ex.Status.AppsDone {
		t.Fatalf("quill: %+v\nwant %q", q, want)
	}
	var a cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "quill"}, &a); err != nil || a.Annotations[lockKey] != "" {
		t.Errorf("the app stays held: %q %v", a.Annotations[lockKey], err)
	}
}

// A restore that put the data back waits for the operator to prepare the
// app for its spec only as long as a change does: an owner who is gone
// fails the app's sign-in each time, and the restore once waited a day for
// it (E-526).
func TestRestoreStartGivesUp(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wren", UID: "wren-uid", Generation: 3},
		Spec: cellv1.AppSpec{Title: "Wren"},
		Status: cellv1.AppStatus{Conditions: []metav1.Condition{
			{Type: condWorkload, Status: metav1.ConditionTrue, Reason: "Ready"},
			{Type: condReady, Status: metav1.ConditionFalse, Reason: "Unhealthy", ObservedGeneration: 3,
				Message: `login: user "pat": not found`}}}}
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "wren-rollback", Finalizers: []string{restoreFinalizer}},
		Spec: cellv1.RestoreSpec{App: "wren"},
		Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: stepStart, AppUID: "wren-uid",
			Resolved: &cellv1.ResolvedBackup{Backup: "wren-pre", ClaimsRecorded: true}}}
	c := fakeClient(app, rs, longhornCell())
	withTarget(t, c, app)
	now := time.Now().Truncate(time.Second)
	r := &RestoreReconciler{Client: c, Now: func() time.Time { return now }}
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
	if got := step(); got.Status.Phase != cellv1.RunRunning || got.Status.PrepareFrom == nil {
		t.Fatalf("first wait: %s %v", got.Status.Phase, got.Status.PrepareFrom)
	}
	now = now.Add(14 * time.Minute)
	if got := step(); got.Status.Phase != cellv1.RunRunning {
		t.Fatalf("within the limit: %s %q", got.Status.Phase, got.Status.Message)
	}
	now = now.Add(2 * time.Minute)
	got := step()
	want := "The restore of Wren stopped after 16 minutes: the platform could not prepare the app for its spec (its sign-in could not be set up), so it was not started. " +
		"Its data is back from wren-pre; the app starts once the platform can prepare it. Fix the cause on the app's page, or ask an agent. " +
		`Details: user "pat": not found.`
	if got.Status.Phase != cellv1.RunFailed || !got.Status.Blocked || got.Status.Message != want {
		t.Errorf("past the limit: %s blocked=%v\n%q\nwant\n%q", got.Status.Phase, got.Status.Blocked, got.Status.Message, want)
	}
}
