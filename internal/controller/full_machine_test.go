package controller

import (
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Kubernetes itself leaves what a backup asks for at nothing, although the
// app's namespace gives every container a share that names none (E-1257).
func TestBackupAsksForNothing(t *testing.T) {
	ctx := t.Context()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "full-machine", UID: "full-machine"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Bucket: true}}}
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: Namespace(app.Name)}}
	account := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: "default"}}
	for _, o := range append([]client.Object{ns, account}, appLimits(app)...) {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	job := resticJob(app, "restic:test", "backup", "true", nil, true)
	withBucket(job, "restic:test", "rclone:test", false, 0)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: "copy"}, Spec: job.Spec.Template.Spec}
	plain := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: "plain"}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "app:1"}}}}
	for p, want := range map[*corev1.Pod]int64{pod: 0, plain: cellv1.AppMemoryRequest.Value()} {
		if err := k8s.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
		if got := cell.PodMemory(p); got != want {
			t.Errorf("%s asks for %d bytes, not %d", p.Name, got, want)
		}
	}
}

// A backup whose pod does not start says why after a minute, in words, and
// goes back to its step once it runs (E-1257).
func TestBackupSaysWhyItWaits(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 12, 29, 11, 11, 0, 0, time.UTC)
	for raw, want := range map[string]string{
		"0/2 nodes are available: 1 Too many pods, 1 node(s) didn't satisfy plugin(s) [NodeAffinity].":      "there is no room for it on the machine",
		"0/2 nodes are available: 1 node(s) were unschedulable, 1 node(s) didn't satisfy plugin(s).":        "the machine it needs takes no work right now",
		"AttachVolume.Attach failed for volume \"pvc-1\" : volume pvc-1 is not ready for workloads":         "the app's storage is not connected to the machine yet",
		"Failed to pull image \"restic/restic:0.19.1\": dial tcp: lookup registry-1.docker.io: i/o timeout": "the program for it could not be downloaded",
		"": "it takes longer than usual",
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", UID: "b-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
		c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), settings("14"), app, b,
			&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill-data"}}).
			WithStatusSubresource(&cellv1.Backup{}, &batchv1.Job{}, &corev1.Pod{}).Build()
		r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", Now: func() time.Time { return now }}
		says := func() string {
			t.Helper()
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
				t.Fatal(err)
			}
			if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
				t.Fatal(err)
			}
			return string(b.Status.Phase) + " " + b.Status.Message
		}
		var job batchv1.Job
		for i := 0; c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("backup", b.Name)}, &job) != nil; i++ {
			if says(); i > 6 {
				t.Fatal("no job")
			}
		}
		job.Status.StartTime = &metav1.Time{Time: now}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: job.Name + "-x", Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}}, Status: corev1.PodStatus{Phase: corev1.PodPending}}
		if err := c.Status().Update(ctx, &job); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, "nodes") {
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Message: raw}}
		} else if raw != "" {
			if err := c.Create(ctx, &corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "e1"}, Type: corev1.EventTypeWarning,
				InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: pod.Name}, LastTimestamp: metav1.Time{Time: now}, Message: raw}); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Create(ctx, pod); err != nil {
			t.Fatal(err)
		}
		if got := says(); got != "Running volumes" {
			t.Errorf("right after the start: %q", got)
		}
		now = now.Add(sayWhyAfter)
		want = "Running It has not started yet: " + want
		if raw != "" {
			want += " Details: " + raw
		}
		if got := says(); got != want {
			t.Errorf("after a minute: %q, not %q", got, want)
		}
		pod.Status.Phase = corev1.PodRunning
		if err := c.Status().Update(ctx, pod); err != nil {
			t.Fatal(err)
		}
		if got := says(); got != "Running volumes" {
			t.Errorf("once it runs: %q", got)
		}
	}
}
