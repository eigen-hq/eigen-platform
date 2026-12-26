package controller

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin's order to end the cell reaches the server, once, and no other
// machine; without an order nothing is labelled (E-1430).
func TestEndCell(t *testing.T) {
	ctx := context.Background()
	server := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}}}
	joined := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m2"}}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.CellEnd}}
	c := fakeClient(k8s.Scheme(), server, joined, cm)
	h := &HealthChecker{Client: c, Reader: c}
	at := time.Unix(1795000000, 0)
	pass := func(at time.Time) {
		t.Helper()
		if err := h.endCell(ctx, at); err != nil {
			t.Fatal(err)
		}
		for _, o := range []client.Object{server, joined, cm} {
			if err := c.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
				t.Fatal(err)
			}
		}
	}
	pass(at)
	if server.Labels[cell.LabelEnd] != "" {
		t.Fatal("the server is told to end the cell without an order")
	}
	give := func(at time.Time) {
		t.Helper()
		cm.Data = map[string]string{"mode": cell.EndKeepData, "at": at.UTC().Format(time.RFC3339)}
		if err := c.Update(ctx, cm); err != nil {
			t.Fatal(err)
		}
	}
	give(at)
	pass(at)
	pass(at.Add(time.Minute))
	if server.Labels[cell.LabelEnd] != "1795000000" || joined.Labels[cell.LabelEnd] != "" || cm.Data["due"] != "1795000000" {
		t.Errorf("server %v, joined %v, order %v", server.Labels, joined.Labels, cm.Data)
	} // Another order, with the label of the first still there: its pod goes
	// before the new one comes.
	at = at.Add(10 * time.Minute)
	give(at)
	if pass(at); server.Labels[cell.LabelEnd] != "" {
		t.Errorf("the pod of the order before is still there: %v", server.Labels)
	}
	if pass(at.Add(time.Minute)); server.Labels[cell.LabelEnd] != cm.Data["due"] || cm.Data["due"] != "1795000600" {
		t.Errorf("the second order: server %v, order %v", server.Labels, cm.Data)
	}
	// Nobody took it in time: it never runs later, by surprise.
	pass(at.Add(time.Hour))
	if server.Labels[cell.LabelEnd] != "" || cm.Data["mode"] != "" || cm.Data["due"] != "" || cm.Data["failed"] != cell.EndStuck {
		t.Errorf("a late order: server %v, order %v", server.Labels, cm.Data)
	}
	cm.Data = map[string]string{"mode": cell.EndPurgeBackups}
	if err := c.Update(ctx, cm); err != nil {
		t.Fatal(err)
	}
	if pass(at); server.Labels[cell.LabelEnd] != "" || cm.Data["mode"] != "" {
		t.Errorf("an order without its time: server %v, order %v", server.Labels, cm.Data)
	}
}
