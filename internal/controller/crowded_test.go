package controller

import (
	"context"
	"fmt"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The scheduler puts a pod last where memory runs short while another
// machine has more (E-1643), however little the pods there ask for.
func TestSpreadByUse(t *testing.T) {
	ctx := context.Background()
	c := fakeClient()
	for _, name := range []string{"n1", "n2"} {
		n := machine(name, corev1.ConditionTrue)
		n.Status.Capacity = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi")}
		if err := c.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		free [2]float64 // of n1 and n2, in GiB
		want [2]bool
	}{
		{[2]float64{0.74, 1.5}, [2]bool{true, false}},
		{[2]float64{1.2, 1.5}, [2]bool{true, false}}, // better, but not by much
		{[2]float64{1.3, 1.5}, [2]bool{false, false}},
		{[2]float64{0.6, 0.8}, [2]bool{false, false}}, // both short: nothing to prefer
		{[2]float64{3, 0.5}, [2]bool{false, true}},
		{[2]float64{3, -1}, [2]bool{false, false}}, // one that tells nothing
	} {
		h := &HealthChecker{Client: c, Reader: c, Metrics: func(context.Context, string) ([]cell.Series, error) {
			var all []cell.Series
			for i, free := range step.free {
				if free >= 0 {
					all = append(all, cell.Series{Metric: map[string]string{"node": fmt.Sprintf("n%d", i+1)},
						Value: []any{1.0, fmt.Sprintf("%.0f", (8-free)*(1<<30))}})
				}
			}
			return all, nil
		}}
		if err := h.spreadByUse(ctx); err != nil {
			t.Fatal(err)
		}
		for i, want := range step.want {
			var n corev1.Node
			if err := c.Get(ctx, client.ObjectKey{Name: fmt.Sprintf("n%d", i+1)}, &n); err != nil {
				t.Fatal(err)
			}
			if hasTaint(&n, crowded) != want {
				t.Errorf("free %v: n%d marked %v, want %v", step.free, i+1, !want, want)
			}
		}
	}
}
