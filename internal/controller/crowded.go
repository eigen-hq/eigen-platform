package controller

import (
	"context"
	"errors"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// crowded is on a machine that runs short of memory while another has more:
// the scheduler puts new pods there last (E-1643). It goes by what pods ask
// for, which is what they hold while nobody uses them, so a machine full of
// busy ones looks to it as good as an idle one. It keeps no pod out: where
// nothing else fits, they start there as before.
var crowded = corev1.Taint{Key: "node-restriction.kubernetes.io/cell-crowded", Effect: corev1.TaintEffectPreferNoSchedule}

// machineUsual is what each machine had in use over 3 minutes: no spike, and
// soon enough that a computer at rest is elsewhere before its next browser
// (E-1655).
const machineUsual = `avg_over_time(node_memory_working_set_bytes[3m])`

const (
	// crowdedSpare is what a machine has free beside a browser before it is
	// crowded, and crowdedLess by how much another has to have more.
	crowdedSpare int64 = 256 << 20
	crowdedLess  int64 = 256 << 20
)

// computersBusy names the computers that did something over 15 minutes: a
// browser or a program holds the memory, or takes the processor.
const computersBusy = `max by (namespace) (max_over_time(container_memory_working_set_bytes{namespace=~"app-.+",pod=~"` + computerName + `-.+"}[15m])) > 100e6 or ` +
	`max by (namespace) (rate(container_cpu_usage_seconds_total{namespace=~"app-.+",pod=~"` + computerName + `-.+"}[15m])) > 0.03`

// computersSeen names the computers the store knows for 15 minutes: of one it
// does not know nobody can say that it rests.
const computersSeen = `count by (namespace) (container_memory_working_set_bytes{namespace=~"app-.+",pod=~"` + computerName + `-.+"} offset 15m)`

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
		// One more browser would bring it to where it stops pods.
		short, less := cell.MemoryLine(n.Status.Capacity.Memory().Value())+cell.BrowserMemory+crowdedSpare, crowdedLess
		if hasTaint(n, crowded) {
			// Half as much again, so it does not come and go.
			short, less = short*5/4, less/2
		}
		errs = append(errs, h.taint(ctx, n, crowded, known && left < short && most-left >= less))
	}
	return errors.Join(append(errs, h.restElsewhere(ctx, nodes.Items))...)
}

// restElsewhere moves the computers nobody works on off a crowded machine, so
// that their next browser starts where it has room (E-1644). One at a time,
// and only where the scheduler finds room for it: its disk follows it, which
// takes a minute.
func (h *HealthChecker) restElsewhere(ctx context.Context, nodes []corev1.Node) error {
	full := map[string]bool{}
	for i := range nodes {
		if hasTaint(&nodes[i], crowded) {
			full[nodes[i].Name] = true
		}
	}
	if len(full) == 0 {
		return nil
	}
	var pods corev1.PodList
	if err := h.Reader.List(ctx, &pods); err != nil {
		return err
	}
	asked := map[string]int64{}
	var here []*corev1.Pod
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		asked[p.Spec.NodeName] += cell.PodMemory(p)
		if p.Labels[componentLabel] == computerName {
			if p.Status.Phase != corev1.PodRunning || !p.DeletionTimestamp.IsZero() {
				return nil // one is on its way
			}
			if full[p.Spec.NodeName] {
				here = append(here, p)
			}
		}
	}
	if len(here) == 0 {
		return nil
	}
	seen, err := h.namespaces(ctx, computersSeen)
	if err != nil {
		return err
	}
	busy, err := h.namespaces(ctx, computersBusy)
	if err != nil {
		return err
	}
	said, err := cell.ReadMachines(ctx, h.Reader)
	if err != nil {
		return err
	}
	for _, p := range here {
		if !seen[p.Namespace] || busy[p.Namespace] {
			continue
		}
		var app cellv1.App
		if err := h.Reader.Get(ctx, client.ObjectKey{Name: strings.TrimPrefix(p.Namespace, "app-")}, &app); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		for i := range nodes {
			n := &nodes[i]
			// Where it may not run it comes back here, and goes again with the next look.
			if said[n.Name].Leaving != "" || !cell.Allows(&app.Spec, n, said[n.Name]) {
				continue
			}
			if full[n.Name] || !cell.NodeReady(n) || n.Spec.Unschedulable || n.Status.Allocatable.Memory().Value()-asked[n.Name] < cell.PodMemory(p) {
				continue
			}
			ctrl.Log.Info("moving a computer that rests off a machine short of memory", "app", p.Namespace, "from", p.Spec.NodeName)
			return client.IgnoreNotFound(h.Delete(ctx, p, client.Preconditions{UID: &p.UID}))
		}
	}
	return nil
}

func (h *HealthChecker) namespaces(ctx context.Context, query string) (map[string]bool, error) {
	told, err := h.Metrics(ctx, query)
	out := map[string]bool{}
	for _, s := range told {
		out[s.Metric["namespace"]] = true
	}
	return out, err
}
