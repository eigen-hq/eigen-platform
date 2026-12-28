package controller

import (
	"cmp"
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
	well := func(at time.Time, state, findings string) *corev1.ConfigMap {
		return config(health.ConfigMap, map[string]string{health.Key: fmt.Sprintf(`{"state":%q,"checked":%q,"findings":%s}`, state, at.Format(time.RFC3339), cmp.Or(findings, "[]"))})
	}
	word := func(left time.Duration) func(*corev1.Node) {
		return func(n *corev1.Node) { n.Annotations[cell.RestartAnnotation] = fmt.Sprint(night.Add(left).Unix()) }
	}
	both := []client.Object{node("server", 100, nil), node("m2", 200, nil)}
	for name, c := range map[string]struct {
		at    time.Time
		nodes []client.Object
		more  []client.Object
		state string
		want  string
		// until is how long the word holds, restartFor by default.
		until time.Duration
		// kept lets a machine have the word it let pass.
		kept     string
		findings string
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
		"planned work":                         {nodes: both, more: []client.Object{config(cell.MachinesConfig, map[string]string{"server": `{"planned":{"until":"2026-12-28T04:00:00Z","by":"anna"}}`})}},
		"a machine leaves":                     {nodes: both, more: []client.Object{config(cell.MachinesConfig, map[string]string{"m2": `{"leaving":"1 anna"}`})}},
		"a backup runs":                        {nodes: both, more: []client.Object{&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b"}, Status: cellv1.BackupStatus{Phase: cellv1.RunRunning}}}},
		"an approved change is about to start": {nodes: both, more: []client.Object{&cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "c"}, Spec: cellv1.ChangeRequestSpec{Approval: cellv1.Approval{Decision: "Approved"}}}}},
		"a backup is about to start":           {nodes: both, more: []client.Object{&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b"}}}},
		"a volume builds its copy again":       {nodes: both, findings: `[{"id":"volumes","severity":"fail"}]`},
		"the word stands as it was given":      {nodes: []client.Object{both[0], node("m2", 200, word(2*time.Minute))}, want: "m2", until: 2 * time.Minute},
		"who let it pass waits, the next goes": {nodes: []client.Object{both[0], node("m2", 200, word(-2*time.Minute))}, want: "server", kept: "m2"},
		"and gets it again later":              {nodes: []client.Object{node("server", 0, nil), node("m2", 200, word(-61*time.Minute))}, want: "m2"},
		"the platform updates":                 {nodes: both, more: []client.Object{config(cell.PlatformUpdates, map[string]string{"run": `{"version":"v0.6.0","at":"2026-12-28T01:55:00Z"}`})}},
		"what was said is taken back":          {at: night.Add(10 * time.Hour), nodes: []client.Object{node("server", 100, func(n *corev1.Node) { n.Annotations[cell.RestartAnnotation] = "1" })}},
	} {
		t.Run(name, func(t *testing.T) {
			at, state := c.at, c.state
			if at.IsZero() {
				at = night
			}
			if state == "" {
				state = health.StateOK
			}
			objects := []client.Object{well(at, state, c.findings)}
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
					want = fmt.Sprint(at.Add(cmp.Or(c.until, restartFor)).Unix())
				}
				if n.Name == c.kept {
					continue
				}
				if got := n.Annotations[cell.RestartAnnotation]; got != want {
					t.Errorf("%s may restart until %q, want %q", n.Name, got, want)
				}
			}
		})
	}
}

// What starts by the clock waits while a machine restarts or may at any
// moment, and only then (E-1674).
func TestMachineRestarts(t *testing.T) {
	now := time.Date(2026, 12, 28, 2, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		annotations map[string]string
		away, want  bool
	}{
		"nothing":               {},
		"it may":                {annotations: map[string]string{cell.RestartAnnotation: fmt.Sprint(now.Add(time.Minute).Unix())}, want: true},
		"it let it pass":        {annotations: map[string]string{cell.RestartAnnotation: fmt.Sprint(now.Add(-time.Minute).Unix())}},
		"it is on its way":      {annotations: map[string]string{cell.PlannedAnnotation: fmt.Sprintf("%d shutdown %[1]d", now.Add(-time.Minute).Unix())}, away: true, want: true},
		"it does not come back": {annotations: map[string]string{cell.PlannedAnnotation: fmt.Sprintf("%d shutdown %[1]d", now.Add(-time.Hour).Unix())}, away: true},
	} {
		n := machine("m1", corev1.ConditionTrue)
		if c.away {
			n.Status.Conditions[0].Status = corev1.ConditionUnknown
		}
		n.Annotations = c.annotations
		if got, err := machineRestarts(t.Context(), fakeClient(n), now); err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", name, got, err, c.want)
		}
	}
}
