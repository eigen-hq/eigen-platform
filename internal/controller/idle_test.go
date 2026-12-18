package controller

import (
	"context"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A shared service pauses idleGrace after its last app went and wakes for
// the next app that needs it; one no app ever started stays absent.
func TestIdleServicesPauseAndWake(t *testing.T) {
	ctx := context.Background()
	one := int32(1)
	storage := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: bucketBlock},
		Spec: appsv1.DeploymentSpec{Replicas: &one}}
	c := fakeClient(healthScheme(), storage)
	r := &IdleReconciler{Client: c}
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	state := func() (int32, string) {
		t.Helper()
		var d appsv1.Deployment
		if err := c.Get(ctx, system(bucketBlock), &d); err != nil {
			t.Fatal(err)
		}
		return *d.Spec.Replicas, d.Annotations[idleSince]
	}

	res, err := r.sync(ctx, now)
	if n, mark := state(); err != nil || n != 1 || mark == "" || res.RequeueAfter != idleGrace {
		t.Fatalf("unused: replicas %d, mark %q, requeue %v, err %v; want marked, still running", n, mark, res.RequeueAfter, err)
	}
	if _, err := r.sync(ctx, now.Add(idleGrace-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, _ := state(); n != 1 {
		t.Fatalf("paused before the grace ran out")
	}
	if _, err := r.sync(ctx, now.Add(idleGrace)); err != nil {
		t.Fatal(err)
	}
	if n, _ := state(); n != 0 {
		t.Fatalf("not paused after the grace: replicas %d", n)
	}

	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "files"}}
	app.Spec.Needs.Bucket = true
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if _, err := r.sync(ctx, now.Add(2*idleGrace)); err != nil {
		t.Fatal(err)
	}
	if n, mark := state(); n != 1 || mark != "" {
		t.Fatalf("used again: replicas %d, mark %q; want woken and unmarked", n, mark)
	}
}
