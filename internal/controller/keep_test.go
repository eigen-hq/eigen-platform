package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// keepClient is a fake cluster that gives every new object a UID of its
// own and the time it was made, as the API server does: a job's pods are
// found by its UID.
func keepClient(now *time.Time, objs ...client.Object) client.Client {
	n := 0
	return fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(objs...).WithStatusSubresource(&cellv1.Backup{}).
		WithInterceptorFuncs(interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			n++
			o.SetUID(types.UID(fmt.Sprintf("uid-%d", n)))
			o.SetCreationTimestamp(metav1.NewTime(*now))
			return c.Create(ctx, o, opts...)
		}}).Build()
}

// endJob ends a Job of the app's namespace as the Job controller and
// kubelet would, with its container's termination message.
func endJob(t *testing.T, c client.Client, name string, ok bool, message string) {
	t.Helper()
	ctx := context.Background()
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: name}, &job); err != nil {
		t.Fatal(err)
	}
	cond, code := batchv1.JobComplete, int32(0)
	if !ok {
		cond, code = batchv1.JobFailed, 1
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: cond, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: name + "-" + string(job.UID),
		Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "main",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Message: message}}}}}}); err != nil {
		t.Fatal(err)
	}
}

// A kept backup is marked in the target: on the app's list of kept
// backups, its base backup by barman; a release takes both back. A
// snapshot that is gone is not kept, and tried again after a while. A
// backup on the former target is not marked, and an app's marks run one at
// a time (E-403).
func TestKeepMarksTarget(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	record := func(name string, keep, db bool, labels map[string]string) *cellv1.Backup {
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID("uid-" + name), Labels: labels, Finalizers: []string{backupFinalizer}},
			Spec: cellv1.BackupSpec{App: "quill", Keep: keep}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, VolumesSnapshot: "s-" + name}}
		if db {
			b.Status.Database = &cellv1.DatabaseBackup{ServerName: "pg-1", BackupID: "b-" + name}
		}
		return b
	}
	former := record("quill-0", true, false, map[string]string{cellv1.LabelFormerTarget: "true"})
	former.Status.KeptVolumes = true
	c := keepClient(&now, targetSecret(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}},
		record("quill-1", true, true, nil), record("quill-2", false, false, nil),
		former)
	r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", BarmanImage: "barman:test", Now: func() time.Time { return now }}
	step := func(name string) (ctrl.Result, *cellv1.Backup) {
		t.Helper()
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: name}})
		if err != nil {
			t.Fatal(err)
		}
		var b cellv1.Backup
		if err := c.Get(ctx, client.ObjectKey{Name: name}, &b); err != nil {
			t.Fatal(err)
		}
		return res, &b
	}
	job := func(name string) *batchv1.Job {
		t.Helper()
		var j batchv1.Job
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: name}, &j); apierrors.IsNotFound(err) {
			return nil
		} else if err != nil {
			t.Fatal(err)
		}
		return &j
	}
	args := func(j *batchv1.Job) string { return strings.Join(j.Spec.Template.Spec.Containers[0].Args, " ") }

	step("quill-1")
	restic, barman := job(jobName("keep", "quill-1")), job(jobName("keep-db", "quill-1"))
	if restic == nil || barman == nil {
		t.Fatalf("jobs: %v %v", restic, barman)
	}
	// A backup on the former target is neither kept nor known here: if
	// the target only got a new key, its name stays on the list.
	if env := jobEnv(restic); env["KEEP"] != "true" || env["KEEPS"] != "quill-1" || env["KNOWN"] != "quill-1 quill-2" {
		t.Errorf("restic env %v", env)
	}
	if a := args(barman); !strings.HasPrefix(a, "--target standalone ") || !strings.HasSuffix(a, " pg-1 b-quill-1") {
		t.Errorf("barman args %q", a)
	}
	endJob(t, c, restic.Name, true, "kept")
	if _, b := step("quill-1"); !b.Status.KeptVolumes || b.Kept() || job(restic.Name) != nil || job(barman.Name) == nil {
		t.Errorf("listed, its base backup not marked yet: %+v", b.Status)
	}
	endJob(t, c, barman.Name, true, "")
	if _, b := step("quill-1"); !b.Kept() || b.Status.KeepMessage != "" || job(restic.Name) != nil || job(barman.Name) != nil {
		t.Errorf("kept: %+v", b.Status)
	}

	_, b := step("quill-1")
	b.Spec.Keep = false
	if err := c.Update(ctx, b); err != nil {
		t.Fatal(err)
	}
	step("quill-1")
	restic, barman = job(jobName("release", "quill-1")), job(jobName("release-db", "quill-1"))
	if restic == nil || barman == nil || jobEnv(restic)["KEEP"] != "" || jobEnv(restic)["KEEPS"] != "" || !strings.HasPrefix(args(barman), "--release ") {
		t.Fatalf("release jobs: %v %v", restic, barman)
	}
	endJob(t, c, restic.Name, true, "released")
	endJob(t, c, barman.Name, true, "")
	if _, b := step("quill-1"); b.Status.KeptVolumes || b.Status.KeptDatabase || b.Kept() {
		t.Errorf("released: %+v", b.Status)
	}

	// The snapshot went meanwhile: not kept, tried again after a while.
	_, b = step("quill-2")
	b.Spec.Keep = true
	if err := c.Update(ctx, b); err != nil {
		t.Fatal(err)
	}
	step("quill-2")
	endJob(t, c, jobName("keep", "quill-2"), true, "missing")
	if res, b := step("quill-2"); b.Status.KeptVolumes || b.Status.KeepMessage != "keep failed: its snapshot is not in the backup target" ||
		job(jobName("keep", "quill-2")) == nil || res.RequeueAfter != keepRetry {
		t.Errorf("missing: %v %+v", res, b.Status)
	}
	now = now.Add(keepRetry)
	step("quill-2")
	if j := job(jobName("keep", "quill-2")); j != nil {
		t.Fatalf("not tried again: %+v", j.Status)
	}
	step("quill-2")
	if j := job(jobName("keep", "quill-2")); j == nil || jobFinished(j) {
		t.Fatalf("tried again: %v", j)
	}

	// Another mark of the app waits for that one.
	_, b = step("quill-1")
	b.Spec.Keep = true
	if err := c.Update(ctx, b); err != nil {
		t.Fatal(err)
	}
	if res, _ := step("quill-1"); res.RequeueAfter != 10*time.Second || job(jobName("keep", "quill-1")) != nil {
		t.Errorf("did not wait: %v", res)
	}

	// The former target is out of reach; a release there only clears
	// the wish, and the marks the cell no longer reaches.
	_, b = step("quill-0")
	b.Spec.Keep = false
	if err := c.Update(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, b := step("quill-0"); b.Status.KeptVolumes || job(jobName("release", "quill-0")) != nil ||
		b.Status.KeepMessage != "it is on the cell's former backup target, which the cell no longer writes to" {
		t.Errorf("former target released: %+v", b.Status)
	}
}

// A cell after another on the same target finds the backups the earlier
// one kept: the backup job keeps them and reports them, and the cell
// records them as kept, with their time, snapshot and base backup, which
// barman marks again (E-403).
func TestAdoptKeptBackups(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-9", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
	known := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", CreationTimestamp: metav1.NewTime(now.Add(-time.Hour))},
		Spec: cellv1.BackupSpec{App: "quill", Keep: true}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: ptr(metav1.NewTime(now.Add(-time.Hour)))}}
	c := keepClient(&now, targetSecret(), settings("14"), app, b, known)
	r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", BarmanImage: "barman:test", Now: func() time.Time { return now }}
	reconcile := func(name string) {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: name}}); err != nil {
			t.Fatal(err)
		}
	}
	var job batchv1.Job
	for range 5 {
		reconcile(b.Name)
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("backup", b.Name)}, &job); err == nil {
			break
		}
	}
	if env := jobEnv(&job); env["KNOWN"] != "quill-1 quill-9" || !slices.Contains(strings.Fields(env["KEEP_BACKUPS"]), "quill-1") {
		t.Errorf("job env %v", env)
	}
	id := strings.Repeat("a", 64)
	snap, _ := json.Marshal([]map[string]any{{"id": "s9", "tags": []string{"backup=quill-9", "claims=recorded"}}})
	endJob(t, c, job.Name, true, "removed 0: \n"+
		"kept quill-old time:2026-10-01T05:00:00.5Z db-server=pg-0 db-backup=b0 id:"+id+" \n"+
		"kept quill-gone \n"+
		string(snap)+"\nprune failed: exit 1: no room")
	reconcile(b.Name)
	if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil || b.Status.Phase != cellv1.RunCompleted || b.Status.VolumesSnapshot != "s9" ||
		b.Status.Message != "0 volumes; copies past their time were not all cleaned up, a later backup goes on with it Details: exit 1: no room" {
		t.Fatalf("backup %+v: %v", b.Status, err)
	}
	var old cellv1.Backup
	if err := c.Get(ctx, client.ObjectKey{Name: "quill-old"}, &old); err != nil {
		t.Fatal(err)
	}
	if !old.Spec.Keep || old.Spec.App != "quill" || old.Status.Phase != cellv1.RunCompleted || old.Status.VolumesSnapshot != id ||
		!old.Status.KeptVolumes || old.Status.KeptDatabase || old.Status.Database == nil || *old.Status.Database != (cellv1.DatabaseBackup{ServerName: "pg-0", BackupID: "b0"}) ||
		!old.Status.CompletedAt.Time.Equal(time.Date(2026, 10, 1, 5, 0, 0, 0, time.UTC)) {
		t.Errorf("adopted: %+v %+v", old.Spec, old.Status)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: "quill-gone"}, &cellv1.Backup{}); !apierrors.IsNotFound(err) {
		t.Errorf("a listed name without a snapshot: %v", err)
	}
	reconcile("quill-old") // its finalizer
	reconcile("quill-old")
	var marks batchv1.JobList
	if err := c.List(ctx, &marks, client.HasLabels{labelKeep}); err != nil || len(marks.Items) != 1 || marks.Items[0].Name != jobName("keep-db", "quill-old") {
		t.Errorf("marks: %v %v", marks.Items, err)
	}
}

// The keep job writes the app's list of kept backups when it changes: the
// cell's keeps and those of an earlier cell it has no record of, never a
// release. It says whether the backup's snapshot is there (E-403).
func TestKeepScript(t *testing.T) {
	for _, c := range []struct {
		lists, listed, keeps, keep string
		list                       string // the list written, "" if none
		result                     string
	}{
		{`[{"id":"k1"}]`, "notes-old notes-1 notes-2", "notes-2 notes-3", "true", "\nnotes-2\nnotes-3\nnotes-old\n", "kept"},
		{`[{"id":"k1"}]`, "notes-2 notes-old", "notes-2", "", "", "released"},
		{"[]", "", "notes-3", "true", "\nnotes-3\n", "kept"},
		// The last kept backup released: the list is empty, never no file.
		{`[{"id":"k1"}]`, "notes-3", "", "", "\n", "released"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "restic"), []byte(resticStub), 0o755); err != nil {
			t.Fatal(err)
		}
		scratch := filepath.Join(dir, "tmp")
		if err := os.Mkdir(scratch, 0o755); err != nil {
			t.Fatal(err)
		}
		script := strings.NewReplacer("/tmp/", scratch+"/", "/dev/termination-log", filepath.Join(dir, "out")).Replace(keepScript)
		cmd := exec.Command("sh", "-c", resticPrelude+script)
		cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "LOG=" + filepath.Join(dir, "log"), "APP=notes", "BACKUP=notes-3",
			"KEEP=" + c.keep, "KEEPS=" + c.keeps, "KNOWN=notes-1 notes-2 notes-3", "LISTS=" + c.lists, "LISTED=" + c.listed}
		if run, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, run)
		}
		log, _ := os.ReadFile(filepath.Join(dir, "log"))
		wrote := strings.Contains(string(log), "backup --retry-lock 10m --host notes.keeps --stdin-from-command --stdin-filename keeps -- cat "+scratch+"/new")
		list, _ := os.ReadFile(filepath.Join(scratch, "new"))
		out, _ := os.ReadFile(filepath.Join(dir, "out"))
		if wrote != (c.list != "") || (wrote && string(list) != c.list) || strings.TrimSpace(string(out)) != c.result {
			t.Errorf("keeps %q: wrote %v %q, result %q; calls:\n%s", c.keeps, wrote, list, out, log)
		}
	}
}
