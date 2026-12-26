package api

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin ends the cell with what should stay, typed with its own domain;
// what kept the server from it comes back in words, and the cell a host runs
// ends at the host (E-1430).
func TestEndCell(t *testing.T) {
	ctx := context.Background()
	order := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.CellEnd}}
	server := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "server-1", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}}}
	h := newHarness(t, order, server, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}},
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "z-box"}})
	now := time.Now().UTC().Truncate(time.Second)
	h.server.Now = func() time.Time { return now }
	read := func() map[string]string {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKeyFromObject(order), order); err != nil {
			t.Fatal(err)
		}
		return order.Data
	}
	code, body := h.do("GET", "/v0/end", "admin", nil)
	domain, _ := field(body, "domain").(string)
	if code != 200 || domain == "" || nth(field(body, "machines"), 1) != "server-1" || field(body, "ordered") != nil || field(body, "failed") != nil {
		t.Fatalf("the plan: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/end", "viewer", map[string]any{"stays": "data", "domain": domain}); code != 403 {
		t.Errorf("a viewer ends the cell: %d", code)
	}
	for _, in := range []map[string]any{{"stays": "nothing", "domain": "other.example"}, {"stays": "nothing"}, {"stays": "all", "domain": domain}, {"domain": domain}} {
		if code, body := h.do("POST", "/v0/end", "admin", in); code != 400 || read()["mode"] != "" {
			t.Errorf("%v: %d %v %v", in, code, body, order.Data)
		}
	}
	// Their assistant hears first what it means.
	if code, body := h.do("POST", "/v0/operations/endCell", "assistant", map[string]any{"body": map[string]any{"stays": "nothing", "domain": domain}}); code != 409 || read()["mode"] != "" {
		t.Errorf("an assistant without the person's yes: %d %v", code, body)
	}
	if code, body = h.do("POST", "/v0/end", "admin", map[string]any{"stays": "backups", "domain": " " + domain}); code != 202 || field(field(body, "ordered"), "stays") != "backups" || read()["mode"] != cell.EndPurge {
		t.Fatalf("the order: %d %v %v", code, body, order.Data)
	}
	if code, _ = h.do("POST", "/v0/end", "admin", map[string]any{"stays": "nothing", "domain": domain}); code != 409 || read()["mode"] != cell.EndPurge {
		t.Errorf("a second order beside the first: %d %v", code, order.Data)
	}
	// The server did not take it: the next order is free.
	now = now.Add(time.Hour)
	if _, body = h.do("GET", "/v0/end", "admin", nil); field(body, "ordered") != nil || field(field(body, "failed"), "what") == nil {
		t.Errorf("a late order still runs: %v", body)
	}
	delete(order.Data, "mode")
	order.Data["failed"], order.Data["raw"] = cell.EndStorage, "AccessDenied"
	if err := h.kube.Update(ctx, order); err != nil {
		t.Fatal(err)
	}
	if _, body = h.do("GET", "/v0/end", "admin", nil); field(field(body, "failed"), "raw") != "AccessDenied" || field(field(body, "failed"), "todo") == "" {
		t.Errorf("why it did not end: %v", body)
	}
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile},
		Data: map[string]string{"planName": "Eigen Hosting", "planURL": "https://host.example/plan"}}); err != nil {
		t.Fatal(err)
	}
	if code, body = h.do("POST", "/v0/end", "admin", map[string]any{"stays": "data", "domain": domain}); code != 409 || read()["mode"] != "" {
		t.Errorf("a cell a host runs ends here: %d %v", code, body)
	}
}
