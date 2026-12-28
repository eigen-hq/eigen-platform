package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The mesh runs only while a device is in it or wants to come in (E-1468).
// Whatever leaves that open keeps it running.
func TestMeshSleepsUntilADeviceComes(t *testing.T) {
	ctx := context.Background()
	mesh := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: meshName}, Spec: appsv1.DeploymentSpec{Replicas: ptr(int32(1))}}
	router := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: meshRouterName}, Spec: appsv1.DeploymentSpec{Replicas: ptr(int32(1))}}
	use := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MeshUse}}
	c := fakeClient(mesh, router, use)
	n, asked := 1, 0
	var says error
	r := &IdleReconciler{Client: c, Reader: c, Mesh: func(context.Context) (int, error) { asked++; return n, says }}
	now := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	pass := func(what string, after time.Duration, runs int32) {
		t.Helper()
		now = now.Add(after)
		if _, err := r.sync(ctx, now); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		for _, d := range []*appsv1.Deployment{mesh, router} {
			if err := c.Get(ctx, client.ObjectKeyFromObject(d), d); err != nil {
				t.Fatal(err)
			}
			if *d.Spec.Replicas != runs {
				t.Fatalf("%s: %s has %d pods, want %d", what, d.Name, *d.Spec.Replicas, runs)
			}
		}
	}
	pass("new, marked", 0, 1)
	pass("the router is not in it yet", idleGrace, 1)
	router.Status.AvailableReplicas = 1
	if err := c.Status().Update(ctx, router); err != nil {
		t.Fatal(err)
	}
	pass("an app changed", time.Minute, 1)
	if asked != 1 {
		t.Errorf("the mesh was asked %d times within minutes", asked)
	}
	n = 2
	pass("a device is in it", time.Hour, 1)
	n, says = 1, errors.New("no answer")
	pass("it does not say", time.Hour, 1)
	says = nil
	pass("the router alone", time.Hour, 0)
	pass("it stays asleep", time.Hour, 0)

	use.Data = map[string]string{cell.MeshWanted: now.Format(time.RFC3339)}
	if err := c.Update(ctx, use); err != nil {
		t.Fatal(err)
	}
	pass("a device knocks", 0, 1)
	pass("its person signs in", cell.MeshWish-time.Minute, 1)
	pass("nobody came, marked", time.Minute, 1)
	pass("asleep again", idleGrace, 0)
}

// Waking and stopping are two steps each; an operator that ends between them
// finds the rest with its next look.
func TestMeshHalfAwake(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	for what, runs := range map[string]int32{"waking": 0, "stopping": 1} {
		one := func(name string) *appsv1.Deployment {
			return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name, Annotations: map[string]string{idleSince: now.Add(-time.Hour).Format(time.RFC3339)}},
				Spec: appsv1.DeploymentSpec{Replicas: ptr(runs)}, Status: appsv1.DeploymentStatus{AvailableReplicas: runs}}
		}
		use := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MeshUse}}
		if runs == 0 {
			use.Data = map[string]string{cell.MeshWanted: now.Format(time.RFC3339)}
		}
		patched := 0
		c := interceptor.NewClient(fakeClient(one(meshName), one(meshRouterName), use).(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, w client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
				if patched++; patched == 2 {
					return errors.New("the operator ends here")
				}
				return w.Patch(ctx, o, p, opts...)
			}})
		r := &IdleReconciler{Client: c, Reader: c, Mesh: func(context.Context) (int, error) { return 1, nil }}
		if _, err := r.sync(ctx, now); err == nil {
			t.Fatalf("%s: the second step did not fail", what)
		}
		if runs == 1 { // The half that stopped: a device comes.
			if err := c.Get(ctx, client.ObjectKeyFromObject(use), use); err != nil {
				t.Fatal(err)
			}
			use.Data = map[string]string{cell.MeshWanted: now.Format(time.RFC3339)}
			if err := c.Update(ctx, use); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.sync(ctx, now.Add(time.Minute)); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		for _, name := range []string{meshName, meshRouterName} {
			var d appsv1.Deployment
			if err := c.Get(ctx, system(name), &d); err != nil || *d.Spec.Replicas != 1 {
				t.Errorf("%s: a device came and %s has %d pods (%v)", what, name, *d.Spec.Replicas, err)
			}
		}
	}
}

func TestCountMesh(t *testing.T) {
	said := "# TYPE headscale_nodestore_nodes gauge\nheadscale_nodestore_nodes 3\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(said)) }))
	defer srv.Close()
	count := CountMesh(srv.URL, srv.Client())
	if n, err := count(context.Background()); n != 3 || err != nil {
		t.Errorf("%d members, %v", n, err)
	}
	said = "headscale_nodestore_operations_total 4\n"
	if n, err := count(context.Background()); err == nil {
		t.Errorf("%d members from figures without any", n)
	}
}
