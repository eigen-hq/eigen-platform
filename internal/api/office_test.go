package api

import (
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// An address that stays closed whatever a manifest says is refused with
// the reason, before anyone approves it (E-417).
func TestOfficeRefused(t *testing.T) {
	machine := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Addresses: []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "192.168.1.10"}}}}
	h := newHarness(t, installed("docs", "oidc"), machine)
	reach := func(address string) (int, string) {
		code, body := h.do("PATCH", "/v0/apps/docs", "admin", map[string]any{"patch": map[string]any{"needs": map[string]any{"outbound": []any{
			map[string]any{"address": address, "port": 445, "purpose": "Office file server"}}}}})
		return code, fmt.Sprint(body)
	}
	for address, want := range map[string]string{"169.254.169.254": "link-local", "192.168.1.10": "one of the cell's own machines", "10.43.0.10": "the cell's own network", "8.8.8.8": "leave the address out"} {
		if code, body := reach(address); code != 400 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", address, code, body)
		}
	}
	if code, body := reach("192.168.1.20"); code != 202 {
		t.Errorf("the office's file server: %d %s", code, body)
	}
}
