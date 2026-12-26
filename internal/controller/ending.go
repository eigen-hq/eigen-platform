package controller

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// endFor is how long an order may wait for the server: whoever gave it was
// told by then that it did not come to it, and nothing ends by surprise.
const endFor = 30 * time.Minute

// endCell hands an admin's order to end the cell (cell.CellEnd, E-1430) to the
// server: from the label on, the cell-end pod runs cell-remove there. An order
// is handed over once; cell-remove does the rest or says why it did not. The
// label holds when the order was given: one left from an earlier order goes
// first, with its pod, and the next pass sets the new one.
func (h *HealthChecker) endCell(ctx context.Context, now time.Time) error {
	var cm corev1.ConfigMap
	if err := h.Reader.Get(ctx, system(cell.CellEnd), &cm); err != nil {
		return client.IgnoreNotFound(err)
	}
	order := ""
	if cm.Data["mode"] != "" {
		set := map[string]any{"mode": nil, "due": nil, "failed": cell.EndStuck}
		if at, err := time.Parse(time.RFC3339, cm.Data["at"]); err == nil && now.Sub(at) < endFor {
			order = strconv.FormatInt(at.Unix(), 10)
			set = map[string]any{"due": order}
		}
		if order == "" || cm.Data["due"] != order {
			patch, err := json.Marshal(map[string]any{"data": set})
			if err != nil {
				return err
			}
			// Before the label, as the pod reads it when it starts.
			if err := h.Patch(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.CellEnd}},
				client.RawPatch(types.MergePatchType, patch)); err != nil {
				return err
			}
		}
	}
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes, client.HasLabels{"node-role.kubernetes.io/control-plane"}); err != nil {
		return err
	}
	for i := range nodes.Items {
		n := &nodes.Items[i]
		if n.Labels[cell.LabelEnd] == order {
			continue
		}
		base := n.DeepCopy()
		if n.Labels[cell.LabelEnd] != "" {
			delete(n.Labels, cell.LabelEnd)
		} else {
			n.Labels[cell.LabelEnd] = order
		}
		if err := h.Patch(ctx, n, client.MergeFrom(base)); err != nil {
			return err
		}
	}
	return nil
}
