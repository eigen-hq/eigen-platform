package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The records the cell needs show without a connected zone, to set by
// hand; a zone whose server does not take the key stays unconnected, with
// what to do (E-538, E-519).
func TestDNS(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "example.com", "tls": "acme", "address": "203.0.113.5"}})
	h.server.DNS = fakeDNS{}
	code, body := h.do("GET", "/v0/dns", "admin", nil)
	if s := fmt.Sprint(body); code != 200 || !strings.Contains(s, "*.example.com") || !strings.Contains(s, "state:hand") {
		t.Errorf("records: %d %s", code, s)
	}
	h.server.DNS = fakeDNS{"host:wildcard-check.example.com": {"203.0.113.5"}}
	if _, body := h.do("GET", "/v0/dns", "admin", nil); !strings.Contains(fmt.Sprint(body), "state:set") {
		t.Errorf("a record set by hand counts as missing: %v", body)
	}
	code, body = h.do("PUT", "/v0/dns/zones/example.com", "admin", map[string]any{"server": "127.0.0.1:1", "keyName": "cell", "secret": "c2VjcmV0"})
	if s := fmt.Sprint(body); code != 502 || !strings.Contains(s, "dns-update-refused") || !strings.Contains(s, "did not answer") {
		t.Errorf("an unreachable server: %d %s", code, s)
	}
	for _, bad := range []map[string]any{{"server": "", "keyName": "cell", "secret": "c2VjcmV0"}, {"server": "ns1.example.com", "keyName": "cell"},
		{"server": "ns1.example.com", "keyName": "cell", "secret": "c2VjcmV0", "algorithm": "md5"}} {
		if code, body := h.do("PUT", "/v0/dns/zones/example.com", "admin", bad); code != 400 {
			t.Errorf("%v: %d %v", bad, code, body)
		}
	}
	if code, body := h.do("DELETE", "/v0/dns/zones/example.com", "admin", nil); code != 404 || !strings.Contains(fmt.Sprint(body), "dns-zone-unknown") {
		t.Errorf("forgetting a zone it has no key for: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/dns/records", "admin", map[string]any{"records": []any{map[string]any{"type": "A", "name": "*.example.com"}}}); code != 409 {
		t.Errorf("a record in no connected zone: %d %v", code, body)
	}
	if code, _ := h.do("PUT", "/v0/dns/zones/example.com", "viewer", map[string]any{"server": "ns1.example.com", "keyName": "cell"}); code != 403 {
		t.Errorf("a viewer connected a zone: %d", code)
	}
}

// The check from outside asks the naming service and says each port in
// words; a cell without one is told what to set (E-538).
func TestOutsidePorts(t *testing.T) {
	names := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"address":"203.0.113.5","ports":[{"port":80,"state":"open"},{"port":443,"state":"silent"},{"port":25,"state":"silent"}]}`))
	}))
	defer names.Close()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "example.com", "address": "203.0.113.5", "namesUrl": names.URL}})
	code, body := h.do("GET", "/v0/ports/outside", "admin", nil)
	if s := fmt.Sprint(body); code != 200 || !strings.Contains(s, "Port 443 is blocked before your cell") || strings.Contains(s, "port:25") {
		t.Errorf("ports: %d %s", code, s)
	}
	h = newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "example.com"}})
	if code, body := h.do("GET", "/v0/ports/outside", "admin", nil); code != 409 || !strings.Contains(fmt.Sprint(body), "no-outside-check") {
		t.Errorf("no checker: %d %v", code, body)
	}
}

// An agent proposes a zone without its secret; the person's approval with
// the secret reaches setDNSZone for that zone (E-202, E-538).
func TestDNSZoneProposal(t *testing.T) {
	ctx := context.Background()
	work := pendingTask("work")
	work.UID = "u-work"
	work.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, work, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "example.com", "tls": "acme", "address": "203.0.113.5"}})
	h.agentTask = "work"
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	if err := mem.Append(ctx, "u-work", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("PUT", "/v0/dns/zones/example.com", "agent", map[string]any{"server": "127.0.0.1:1", "keyName": "cell", "secret": "c2VjcmV0"}); code != 400 {
		t.Errorf("an agent sent a secret: %d", code)
	}
	code, got := h.do("PUT", "/v0/dns/zones/example.com", "agent", map[string]any{"server": "127.0.0.1:1", "keyName": "cell"})
	if code != 202 || field(got, "operation") != "setDNSZone" || field(got, "values", "zone") != "example.com" {
		t.Fatalf("proposal: %d %v", code, got)
	}
	var tk cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "work"}, &tk); err != nil {
		t.Fatal(err)
	}
	tk.Status.Phase = cellv1.RunWaitingForInput
	if err := h.kube.Status().Update(ctx, &tk); err != nil {
		t.Fatal(err)
	}
	code, got = h.do("POST", "/v0/tasks/work/proposal/approve", "admin", map[string]any{"step": field(got, "step"), "credentials": map[string]string{"secret": "c2VjcmV0"}})
	if s := fmt.Sprint(got); code != 502 || !strings.Contains(s, "The cell cannot update example.com") {
		t.Errorf("approve: %d %s", code, s)
	}
}
