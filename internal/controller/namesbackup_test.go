package controller

import (
	"context"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The zone is copied each day, an hour after a failed copy, and once the
// DNS server started after the last copy, so a lost zone comes back soon
// (E-443).
func TestNamesBackupDue(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3"), "password": []byte("pw"), "gatewayKey": []byte("gk")}}
	server := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.NamesDNS}}
	pod := func(started time.Duration) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "dns",
			Labels: map[string]string{"app.kubernetes.io/name": cell.NamesDNS}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, StartTime: &metav1.Time{Time: now.Add(-started)}}}
	}
	job := func(age time.Duration, ok bool) *batchv1.Job {
		j := namesBackupJob("knot", "restic", now.Add(-age), 30, 7)
		j.CreationTimestamp = metav1.NewTime(now.Add(-age))
		if ok {
			j.Status.Succeeded = 1
		} else {
			j.Status.Failed = 1
		}
		return j
	}
	started := func(objs ...client.Object) bool {
		c := fake.NewClientBuilder().WithObjects(objs...).Build()
		if err := (&NamesBackup{Client: c, KnotImage: "knot", ResticImage: "restic", Now: func() time.Time { return now }}).Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		var jobs batchv1.JobList
		if err := c.List(context.Background(), &jobs, client.MatchingLabels{"app.kubernetes.io/name": cell.NamesBackupJob}); err != nil {
			t.Fatal(err)
		}
		for _, j := range jobs.Items {
			if j.Name == namesBackupJobName(now) {
				return true
			}
		}
		return false
	}
	if started(server, pod(48*time.Hour)) {
		t.Error("a copy without a backup target")
	}
	if !started(target, server, pod(48*time.Hour)) {
		t.Error("no first copy")
	}
	if started(target, server, pod(48*time.Hour), job(2*time.Hour, true)) {
		t.Error("a second copy the same day")
	}
	if !started(target, server, pod(48*time.Hour), job(30*time.Hour, true)) {
		t.Error("no copy the next day")
	}
	if !started(target, server, pod(48*time.Hour), job(2*time.Hour, false)) {
		t.Error("no new try an hour after a failed copy")
	}
	if !started(target, server, pod(time.Hour), job(2*time.Hour, true)) {
		t.Error("no copy after the DNS server started anew")
	}
	if started(target, pod(48*time.Hour)) {
		t.Error("a copy in a cell without the naming service")
	}
}
