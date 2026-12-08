package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The update settings take what a call sends and keep the rest: switching
// new builds to apply keeps the window, moving the window keeps the switch,
// and the time zone is empty until an admin's console sets it (E-380, E-385,
// E-416).
func TestUpdateSettings(t *testing.T) {
	// It ships without data (deploy/base).
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}})
	if code, body := h.do("GET", "/v0/update-settings", "admin", nil); code != 200 || field(body, "sourceUpdates") != "wait" || field(body, "start") != float64(1) || field(body, "timeZone") != "" {
		t.Fatalf("default: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"sourceUpdates": "apply"}); code != 200 || field(body, "hours") != float64(4) {
		t.Fatalf("switch: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"start": 2, "hours": 3}); code != 200 || field(body, "sourceUpdates") != "apply" {
		t.Fatalf("window: %d %v", code, body)
	}
	if code, _ := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"sourceUpdates": "maybe"}); code != 400 {
		t.Errorf("a third value: %d", code)
	}
	if code, body := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"timeZone": "America/New_York"}); code != 200 || field(body, "start") != float64(2) || field(body, "timeZone") != "America/New_York" {
		t.Fatalf("zone: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/update-settings", "viewer", nil); code != 200 || field(body, "timeZone") != "America/New_York" {
		t.Fatalf("zone kept: %d %v", code, body)
	}
	if code, _ := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"timeZone": "New York"}); code != 400 {
		t.Errorf("a city that is no zone name: %d", code)
	}
}
