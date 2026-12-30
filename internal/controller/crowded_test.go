package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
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
		{[2]float64{1.43, 1.88}, [2]bool{true, false}}, // no room for a browser: the test cell on 2026-12-29
		{[2]float64{1.7, 1.88}, [2]bool{true, false}},  // better, but not by much
		{[2]float64{1.8, 1.88}, [2]bool{false, false}},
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

// A computer nobody works on leaves a machine without room for its browser
// (E-1644); one at work, one nobody knows about, and one with nowhere to go stay.
func TestRestElsewhere(t *testing.T) {
	ctx := context.Background()
	for what, c := range map[string]struct {
		busy, unseen, full, trusted, moves bool
	}{
		"rests": {moves: true}, "works": {busy: true}, "is new": {unseen: true}, "no room elsewhere": {full: true}, "may not run elsewhere": {trusted: true},
	} {
		cl := fakeClient()
		for i, name := range []string{"n1", "n2"} {
			n := machine(name, corev1.ConditionTrue)
			n.Status.Capacity = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi")}
			n.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("5Gi")}
			if i == 1 && c.full {
				n.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")}
			}
			if err := cl.Create(ctx, n); err != nil {
				t.Fatal(err)
			}
		}
		if err := cl.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-lena"}, Spec: cellv1.AppSpec{Owner: "lena"}}); err != nil {
			t.Fatal(err)
		}
		if c.trusted {
			var n cell.Machine
			n.Trusted = true
			raw, err := json.Marshal(n)
			if err != nil {
				t.Fatal(err)
			}
			if err := cl.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MachinesConfig}, Data: map[string]string{"n2": string(raw)}}); err != nil {
				t.Fatal(err)
			}
		}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-lena", Name: "cell-computer-1", Labels: map[string]string{componentLabel: computerName}},
			Spec: corev1.PodSpec{NodeName: "n1", Containers: []corev1.Container{{Name: "computer",
				Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("96Mi")}}}}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning}}
		if err := cl.Create(ctx, pod); err != nil {
			t.Fatal(err)
		}
		one := []cell.Series{{Metric: map[string]string{"namespace": pod.Namespace}, Value: []any{1.0, "1"}}}
		h := &HealthChecker{Client: cl, Reader: cl, Metrics: func(_ context.Context, q string) ([]cell.Series, error) {
			switch {
			case q == computersSeen && !c.unseen, q == computersBusy && c.busy:
				return one, nil
			case q == machineUsual:
				return []cell.Series{{Metric: map[string]string{"node": "n1"}, Value: []any{1.0, "7200000000"}}, {Metric: map[string]string{"node": "n2"}, Value: []any{1.0, "6000000000"}}}, nil
			}
			return nil, nil
		}}
		if err := h.spreadByUse(ctx); err != nil {
			t.Fatal(err)
		}
		err := cl.Get(ctx, client.ObjectKeyFromObject(pod), &corev1.Pod{})
		if apierrors.IsNotFound(err) != c.moves {
			t.Errorf("%s: moved %v, want %v (%v)", what, !c.moves, c.moves, err)
		}
	}
}
