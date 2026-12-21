package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// The API runs one pod on one machine and two on more (E-621), and an
// update of two replaces one pod at a time.
func TestKeepAPI(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: platformAPI}}).Build()
	for _, tc := range []struct {
		machines           int
		pods               int32
		surge, unavailable int
	}{{1, 1, 1, 0}, {2, 2, 0, 1}, {3, 2, 0, 1}, {1, 1, 1, 0}} {
		if err := keepAPI(ctx, c, tc.machines); err != nil {
			t.Fatal(err)
		}
		var d appsv1.Deployment
		if err := c.Get(ctx, system(platformAPI), &d); err != nil {
			t.Fatal(err)
		}
		ru := d.Spec.Strategy.RollingUpdate
		if *d.Spec.Replicas != tc.pods || *ru.MaxSurge != intstr.FromInt(tc.surge) || *ru.MaxUnavailable != intstr.FromInt(tc.unavailable) {
			t.Errorf("%d machines: %d pods, surge %v, unavailable %v", tc.machines, *d.Spec.Replicas, ru.MaxSurge, ru.MaxUnavailable)
		}
	}
	// A cell without the API (a test of the operator alone) is left alone.
	if err := keepAPI(ctx, fake.NewClientBuilder().WithScheme(scheme).Build(), 2); err != nil {
		t.Error(err)
	}
}
