package controller

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Direct access runs once in a pod of its own beside the app (E-536): it
// waits for that pod, reads with secrets withheld, edits a file in place
// only where each old text occurs once, starts a crashed container again
// after a write and goes on to the health check; SQL runs as the app's
// role, a read in a read-only transaction.
func TestDirect(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 4}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{
		Volumes:  []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/var/www/html"}},
		Database: &cellv1.Database{Engine: "postgres"},
	}}}
	change := func(name string, d cellv1.ChangeDirect) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionDirect, Reason: "it does not start", Direct: &d},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Backup: "notes-pre", StartedAt: &metav1.Time{Time: time.Now()}}}
	}
	// The app's own pod holds the volume on its machine.
	holder := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-1", Namespace: "app-notes", Labels: map[string]string{cellv1.LabelApp: "notes"}},
		Spec:   corev1.PodSpec{NodeName: "m2", Volumes: []corev1.Volume{{Name: "d", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data"}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	running := func(cr *cellv1.ChangeRequest) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: cr.Name + "-pod", Namespace: "app-notes", Labels: map[string]string{"batch.kubernetes.io/job-name": jobName("direct", cr.Name)}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "direct", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	}
	file := "/var/www/html/config/config.php"
	read := change("read", cellv1.ChangeDirect{Kind: cellv1.DirectRead, Path: file})
	edit := change("edit", cellv1.ChangeDirect{Kind: cellv1.DirectEdit, Path: file, Edits: []cellv1.FileEdit{{Old: "'debug' => true;", New: "'debug' => true,"}}})
	twice := change("twice", cellv1.ChangeDirect{Kind: cellv1.DirectEdit, Path: file, Edits: []cellv1.FileEdit{{Old: "=>", New: "="}}})
	query := change("query", cellv1.ChangeDirect{Kind: cellv1.DirectQuery, SQL: "select count(*) from pages"})
	waits := change("waits", cellv1.ChangeDirect{Kind: cellv1.DirectList, Path: "/var/www/html"})
	crashing := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes", Labels: map[string]string{cellv1.LabelApp: "notes"}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}}}
	c := fakeClient(k8s.Scheme(), read, edit, twice, query, waits, running(read), running(edit), running(twice), running(query), crashing, holder)
	var ran [][]string
	content := "<?php\n$CONFIG = array (\n  'dbpassword' => 'hunter2hunter2',\n  'debug' => true;\n);\n"
	r := &ChangeReconciler{Client: c, Command: func(_ context.Context, ns, pod, container string, argv []string, _ int64) ([]byte, error) {
		if ns != "app-notes" || container != "direct" {
			t.Errorf("ran in %s/%s/%s", ns, pod, container)
		}
		ran = append(ran, argv)
		switch argv[0] {
		case "head":
			return []byte(content), nil
		case "psql":
			return []byte(" count \n-------\n     0\n"), nil
		}
		return []byte("wrote 80 bytes\n"), nil
	}}
	run := func(cr *cellv1.ChangeRequest) (phase cellv1.RunPhase, msg string) {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
			t.Fatal(err)
		}
		set := func(_ cellv1.RunPhase, m string, _ time.Duration) (ctrl.Result, error) {
			msg = m
			return ctrl.Result{}, nil
		}
		end := func(p cellv1.RunPhase, m string) (ctrl.Result, error) { phase, msg = p, m; return ctrl.Result{}, nil }
		if _, err := r.direct(ctx, cr, app, set, end); err != nil {
			t.Fatal(err)
		}
		return phase, msg
	}

	if phase, msg := run(read); phase != cellv1.RunSucceeded || !strings.Contains(read.Status.Output, "<withheld>") || strings.Contains(read.Status.Output, "hunter2") ||
		!slices.Equal(ran[0], []string{"head", "-c", "32769", "/v/config/config.php"}) {
		t.Errorf("a read: %s %q, output %q, ran %v", phase, msg, read.Status.Output, ran)
	}
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-notes", Name: jobName("direct", "read")}, &job); !apierrors.IsNotFound(err) {
		t.Errorf("the read's pod stays: %v", err)
	}
	if phase, msg := run(edit); phase != "" || edit.Status.PreviousSpec == nil || edit.Status.AppliedGeneration != 4 ||
		!slices.Equal(ran[len(ran)-1][3:], []string{"/v/config/config.php", strings.Replace(content, "true;", "true,", 1)}) {
		t.Errorf("an edit goes on to the health check: %s %q, ran %v", phase, msg, ran[len(ran)-1])
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(crashing), &corev1.Pod{}); !apierrors.IsNotFound(err) {
		t.Errorf("the crashed container waits out its back-off: %v", err)
	}
	n := len(ran)
	if phase, msg := run(twice); phase != cellv1.RunFailed || !strings.Contains(msg, "occurs 2 times") || !strings.Contains(msg, "Nothing changed") || len(ran) != n+1 {
		t.Errorf("an old text that is not unique: %s %q, ran %v", phase, msg, ran[n:])
	}
	if phase, msg := run(query); phase != cellv1.RunSucceeded || !slices.Equal(ran[len(ran)-1], []string{"psql", "-X", "-v", "ON_ERROR_STOP=1", "-1", "-c", "select count(*) from pages"}) {
		t.Errorf("a query: %s %q, ran %v", phase, msg, ran[len(ran)-1])
	}
	j, _, _ := directJob(query, app)
	env := map[string]string{}
	for _, e := range j.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
		if e.ValueFrom != nil {
			env[e.Name] = e.ValueFrom.SecretKeyRef.Name + "/" + e.ValueFrom.SecretKeyRef.Key
		}
	}
	if env["PGUSER"] != "db-credentials/username" || !strings.Contains(env["PGOPTIONS"], "default_transaction_read_only=on") {
		t.Errorf("a query runs as the app's role, read-only: %v", env)
	}
	if j, _, _ := directJob(edit, app); j.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ReadOnly || j.Spec.Template.Spec.Containers[0].VolumeMounts[0].ReadOnly {
		t.Error("an edit mounts the volume read-only")
	}
	if j, _, _ := directJob(read, app); !j.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ReadOnly {
		t.Error("a read mounts the volume to write")
	}
	n = len(ran)
	if phase, msg := run(waits); phase != "" || msg != "starting the direct access" || len(ran) != n || waits.Status.AppliedAt != nil {
		t.Errorf("before its pod runs: %s %q", phase, msg)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-notes", Name: jobName("direct", "waits")}, &job); err != nil || pinnedNode(&job.Spec.Template.Spec) != "m2" {
		t.Errorf("the access pod is not kept where the volume is: %v %q", err, pinnedNode(&job.Spec.Template.Spec))
	}
}

// A JSON file's secrets go by its keys, also a value over lines; one with
// none keeps its layout, so an edit can quote it (E-536).
func TestDirectWithheld(t *testing.T) {
	secret := "{\n  \"tokens\": [\n    \"abc\",\n    \"def\"\n  ]\n}\n"
	if got := directWithheld(secret); strings.Contains(got, "abc") {
		t.Errorf("a secret over lines: %q", got)
	}
	plain := "{\n  \"debug\": true,\n  \"name\": \"wiki\"\n}\n"
	if got := directWithheld(plain); got != plain {
		t.Errorf("a JSON file without secrets: %q", got)
	}
}
