package controller

import (
	"context"
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// A machine whose system waits for a restart gets it at night by itself
// (E-1674): one at a time, the server last, and never while something runs,
// is wrong or was planned, or an admin does it by hand.
func TestRestartMachines(t *testing.T) {
	ctx := context.Background()
	night := time.Date(2026, 12, 28, 2, 0, 0, 0, time.UTC)
	node := func(name string, since int64, change func(*corev1.Node)) *corev1.Node {
		n := machine(name, corev1.ConditionTrue)
		n.Annotations = map[string]string{cell.SystemAnnotation: fmt.Sprintf("on %d set", since)}
		n.Status.Conditions[0].LastTransitionTime = metav1.NewTime(night.Add(-24 * time.Hour))
		if name == "server" {
			n.Labels["node-role.kubernetes.io/control-plane"] = "true"
		}
		if change != nil {
			change(n)
		}
		return n
	}
	config := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	well := func(at time.Time, state string) *corev1.ConfigMap {
		return config(health.ConfigMap, map[string]string{health.Key: fmt.Sprintf(`{"state":%q,"checked":%q}`, state, at.Format(time.RFC3339))})
	}
	both := []client.Object{node("server", 100, nil), node("m2", 200, nil)}
	for name, c := range map[string]struct {
		at    time.Time
		nodes []client.Object
		more  []client.Object
		state string
		want  string
	}{
		"the server last":           {nodes: both, want: "m2"},
		"then the server":           {nodes: []client.Object{node("server", 100, nil), node("m2", 0, nil)}, want: "server"},
		"nothing waits":             {nodes: []client.Object{node("server", 0, nil)}},
		"by day":                    {at: night.Add(10 * time.Hour), nodes: both},
		"the window is almost over": {at: night.Add(2*time.Hour + 45*time.Minute), nodes: both},
		"by hand":                   {nodes: both, more: []client.Object{config(cell.Updates, map[string]string{"restarts": "wait"})}},
		"the cell is not well":      {nodes: both, state: health.StateDegraded},
		"another machine is away":   {nodes: []client.Object{both[0], node("m2", 0, func(n *corev1.Node) { n.Status.Conditions[0].Status = corev1.ConditionUnknown })}},
		"another one has just come up": {nodes: []client.Object{both[0], node("m2", 0, func(n *corev1.Node) {
			n.Status.Conditions[0].LastTransitionTime = metav1.NewTime(night.Add(-5 * time.Minute))
		})}},
		"planned work":                {nodes: both, more: []client.Object{config(cell.MachinesConfig, map[string]string{"server": `{"planned":{"until":"2026-12-28T04:00:00Z","by":"anna"}}`})}},
		"a machine leaves":            {nodes: both, more: []client.Object{config(cell.MachinesConfig, map[string]string{"m2": `{"leaving":"1 anna"}`})}},
		"a backup runs":               {nodes: both, more: []client.Object{&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b"}, Status: cellv1.BackupStatus{Phase: cellv1.RunRunning}}}},
		"the platform updates":        {nodes: both, more: []client.Object{config(cell.PlatformUpdates, map[string]string{"run": `{"version":"v0.6.0","at":"2026-12-28T01:55:00Z"}`})}},
		"what was said is taken back": {at: night.Add(10 * time.Hour), nodes: []client.Object{node("server", 100, func(n *corev1.Node) { n.Annotations[cell.RestartAnnotation] = "1" })}},
	} {
		t.Run(name, func(t *testing.T) {
			at, state := c.at, c.state
			if at.IsZero() {
				at = night
			}
			if state == "" {
				state = health.StateOK
			}
			objects := []client.Object{well(at, state)}
			for _, o := range append(append([]client.Object{}, c.nodes...), c.more...) {
				objects = append(objects, o.DeepCopyObject().(client.Object))
			}
			cl := fakeClient(objects...)
			h := &HealthChecker{Client: cl, Reader: cl}
			if err := h.restartMachines(ctx, at); err != nil {
				t.Fatal(err)
			}
			var nodes corev1.NodeList
			if err := cl.List(ctx, &nodes); err != nil {
				t.Fatal(err)
			}
			for _, n := range nodes.Items {
				want := ""
				if n.Name == c.want {
					want = fmt.Sprint(at.Add(restartFor).Unix())
				}
				if got := n.Annotations[cell.RestartAnnotation]; got != want {
					t.Errorf("%s may restart until %q, want %q", n.Name, got, want)
				}
			}
		})
	}
}
