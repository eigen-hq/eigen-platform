package controller

import (
	"context"
	"errors"

	corev1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// crowded is on a machine that runs short of memory while another has more:
// the scheduler puts new pods there last (E-1643). It goes by what pods ask
// for, which is what they hold while nobody uses them, so a machine full of
// busy ones looks to it as good as an idle one. It keeps no pod out: where
// nothing else fits, they start there as before.
var crowded = corev1.Taint{Key: "node-restriction.kubernetes.io/cell-crowded", Effect: corev1.TaintEffectPreferNoSchedule}

// machineUsual is what each machine had in use over 10 minutes: no spike.
const machineUsual = `avg_over_time(node_memory_working_set_bytes[10m])`

const (
	// crowdedFree is how little memory a crowded machine has free, and
	// crowdedLess by how much another has to have more.
	crowdedFree int64 = 1 << 30
	crowdedLess int64 = 512 << 20
)

// spreadByUse marks the machines whose memory others have more of.
func (h *HealthChecker) spreadByUse(ctx context.Context) error {
	if h.Metrics == nil {
		return nil
	}
	told, err := h.Metrics(ctx, machineUsual)
	if err != nil {
		// A store that does not answer changes nothing.
		ctrl.Log.Error(err, "reading what the machines use")
		return nil
	}
	used := map[string]int64{}
	for _, s := range told {
		if _, v, ok := cell.Sample(s.Value); ok {
			used[s.Metric["node"]] = int64(v)
		}
	}
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes); err != nil {
		return err
	}
	free, most := map[string]int64{}, int64(0)
	for i := range nodes.Items {
		n := &nodes.Items[i]
		u, ok := used[n.Name]
		if !ok {
			continue
		}
		free[n.Name] = n.Status.Capacity.Memory().Value() - u
		if cell.NodeReady(n) && !n.Spec.Unschedulable {
			most = max(most, free[n.Name])
		}
	}
	var errs []error
	for i := range nodes.Items {
		n := &nodes.Items[i]
		left, known := free[n.Name]
		short, less := crowdedFree, crowdedLess
		if hasTaint(n, crowded) {
			// Half as much again, so it does not come and go.
			short, less = short*3/2, less/2
		}
		errs = append(errs, h.taint(ctx, n, crowded, known && left < short && most-left >= less))
	}
	return errors.Join(errs...)
}
