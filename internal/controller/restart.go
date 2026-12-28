package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const (
	// restartFor is how long a machine may take the word that it restarts:
	// the operator renews it with each check, and the watchdog looks once a
	// minute.
	restartFor = 3 * time.Minute
	// restartRoom is how much of the update window has to be left.
	restartRoom = 30 * time.Minute
	// restartSettle is how long every machine has to be back before the next
	// one goes: a restarted one's apps start, and its watchdog looks again.
	restartSettle = 12 * time.Minute
)

// restartMachines lets a machine whose system waits for a restart after an
// update have it (E-1674): in the update window, one machine at a time, the
// server last, and only while the cell is well and nothing runs that a
// restart would break off. The machine's watchdog does it, and looks itself
// for what only the machine knows (deploy/node.sh). An admin's no and planned
// work on any machine hold it.
func (h *HealthChecker) restartMachines(ctx context.Context, now time.Time) error {
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes); err != nil {
		return err
	}
	next, err := h.nextRestart(ctx, nodes.Items, now)
	errs := []error{err}
	for i := range nodes.Items {
		n := &nodes.Items[i]
		have, want := n.Annotations[cell.RestartAnnotation], "null"
		if n.Name == next {
			want = strconv.Quote(strconv.FormatInt(now.Add(restartFor).Unix(), 10))
		} else if have == "" {
			continue
		}
		patch := fmt.Sprintf(`{"metadata":{"annotations":{%q:%s}}}`, cell.RestartAnnotation, want)
		errs = append(errs, client.IgnoreNotFound(h.Patch(ctx, n, client.RawPatch(types.MergePatchType, []byte(patch)))))
	}
	return errors.Join(errs...)
}

// nextRestart names the machine that may restart at now, "" for none.
func (h *HealthChecker) nextRestart(ctx context.Context, nodes []corev1.Node, now time.Time) (string, error) {
	waits := slices.DeleteFunc(slices.Clone(nodes), func(n corev1.Node) bool { return cell.WaitsForRestart(&n).IsZero() })
	if len(waits) == 0 {
		return "", nil
	}
	w, err := cell.ReadUpdateWindow(ctx, h.Reader)
	if err != nil || w.Restarts != cell.SourceApply || !w.Open(now) || !w.Open(now.Add(restartRoom)) {
		return "", err
	}
	said, err := cell.ReadMachines(ctx, h.Reader)
	if err != nil {
		return "", err
	}
	for i := range nodes {
		n := &nodes[i]
		m := said[n.Name]
		if !cell.NodeReady(n) || m.Leaving != "" || cell.PlannedWork(n, m, now) != nil || now.Sub(readySince(n)) < restartSettle {
			return "", nil
		}
	}
	u, err := cell.ReadPlatformUpdate(ctx, h.Reader)
	if err != nil || u.Active(now) {
		return "", err
	}
	if why, err := busy(ctx, h.Client, h.Reader, now, false); err != nil || why != "" {
		return "", err
	}
	server := func(n corev1.Node) int {
		if _, ok := n.Labels["node-role.kubernetes.io/control-plane"]; ok {
			return 1
		}
		return 0
	}
	first := slices.MinFunc(waits, func(a, b corev1.Node) int {
		if d := server(a) - server(b); d != 0 {
			return d
		}
		return cell.WaitsForRestart(&a).Compare(cell.WaitsForRestart(&b))
	})
	return first.Name, nil
}

// readySince is when n last became ready.
func readySince(n *corev1.Node) time.Time {
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.LastTransitionTime.Time
		}
	}
	return time.Time{}
}
