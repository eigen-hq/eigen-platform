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

// endCell hands an admin's order to end the cell (cell.CellEnd, E-1430) to the
// server: from the label on, the cell-end pod runs cell-remove there. An order
// is handed over once; cell-remove does the rest or says why it did not.
func (h *HealthChecker) endCell(ctx context.Context, now time.Time) error {
	var cm corev1.ConfigMap
	if err := h.Reader.Get(ctx, system(cell.CellEnd), &cm); err != nil {
		return client.IgnoreNotFound(err)
	}
	if cm.Data["mode"] == "" {
		return nil
	}
	if cm.Data["due"] == "" {
		patch, err := json.Marshal(map[string]any{"data": map[string]string{"due": strconv.FormatInt(now.Unix(), 10)}})
		if err != nil {
			return err
		}
		// Before the label, as the pod reads it when it starts.
		if err := h.Patch(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.CellEnd}},
			client.RawPatch(types.MergePatchType, patch)); err != nil {
			return err
		}
	}
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes, client.HasLabels{"node-role.kubernetes.io/control-plane"}); err != nil {
		return err
	}
	for i := range nodes.Items {
		n := &nodes.Items[i]
		if n.Labels[cell.LabelEnd] != "" {
			continue
		}
		base := n.DeepCopy()
		n.Labels[cell.LabelEnd] = "true"
		if err := h.Patch(ctx, n, client.MergeFrom(base)); err != nil {
			return err
		}
	}
	return nil
}
