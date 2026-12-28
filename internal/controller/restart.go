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

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

const (
	// restartFor is how long the word holds that a machine may restart. The
	// watchdog, which looks once a minute, acts on it only in its last three
	// and a half: by then the operator looked again and did not take it back,
	// and whatever starts work has seen it (E-1674).
	restartFor = 5 * time.Minute
	// restartAgain is how long a machine that let its word pass waits for the
	// next one: what the word holds up, the night's updates and backups, goes
	// on meanwhile.
	restartAgain = time.Hour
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
		until, want := cell.MayRestart(n), "null"
		switch {
		case n.Name == next && !until.After(now):
			want = strconv.Quote(strconv.FormatInt(now.Add(restartFor).Unix(), 10))
		case n.Name == next, n.Annotations[cell.RestartAnnotation] == "", passed(n, now):
			continue
		}
		patch := fmt.Sprintf(`{"metadata":{"annotations":{%q:%s}}}`, cell.RestartAnnotation, want)
		errs = append(errs, client.IgnoreNotFound(h.Patch(ctx, n, client.RawPatch(types.MergePatchType, []byte(patch)))))
	}
	return errors.Join(errs...)
}

// passed tells whether n let its last word pass within restartAgain.
func passed(n *corev1.Node, now time.Time) bool {
	until := cell.MayRestart(n)
	return !until.After(now) && now.Before(until.Add(restartAgain))
}

// machineRestarts tells whether a machine restarts now or may at any moment:
// what starts by the clock waits for it, a few minutes at most (E-1674).
func machineRestarts(ctx context.Context, rd client.Reader, now time.Time) (bool, error) {
	var nodes corev1.NodeList
	if err := rd.List(ctx, &nodes); err != nil {
		return false, err
	}
	return slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool {
		if cell.MayRestart(&n).After(now) {
			return true
		}
		w := cell.PlannedWork(&n, cell.Machine{}, now)
		return w != nil && w.Kind == "shutdown"
	}), nil
}

// queued tells whether a change, a backup, a restore or an export is about
// to start.
func queued(ctx context.Context, c client.Reader) (bool, error) {
	var changes cellv1.ChangeRequestList
	var backups cellv1.BackupList
	var restores cellv1.RestoreList
	var exports cellv1.ExportList
	for _, l := range []client.ObjectList{&changes, &backups, &restores, &exports} {
		if err := c.List(ctx, l); err != nil {
			return false, err
		}
	}
	soon := func(p cellv1.RunPhase) bool { return p == "" || p == cellv1.RunPending }
	return slices.ContainsFunc(changes.Items, func(c cellv1.ChangeRequest) bool {
		// One with a code waits for something else, such as room, maybe for weeks.
		return c.Spec.Approval.Decision == "Approved" && soon(c.Status.Phase) && c.Status.Code == ""
	}) || slices.ContainsFunc(backups.Items, func(b cellv1.Backup) bool { return soon(b.Status.Phase) }) ||
		slices.ContainsFunc(restores.Items, func(r cellv1.Restore) bool { return soon(r.Status.Phase) }) ||
		slices.ContainsFunc(exports.Items, func(e cellv1.Export) bool { return soon(e.Status.Phase) }), nil
}

// nextRestart names the machine that may restart at now, "" for none.
func (h *HealthChecker) nextRestart(ctx context.Context, nodes []corev1.Node, now time.Time) (string, error) {
	waits := slices.DeleteFunc(slices.Clone(nodes), func(n corev1.Node) bool { return cell.WaitsForRestart(&n).IsZero() || passed(&n, now) })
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
	if soon, err := queued(ctx, h.Client); err != nil || soon {
		return "", err
	}
	// Also what is not confirmed yet: a volume still builds its second copy
	// after the machine before this one restarted.
	st, err := health.Load(ctx, h.Reader, now)
	if err != nil || slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Severity == health.Fail }) {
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
