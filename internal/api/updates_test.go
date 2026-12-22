package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The update settings take what a call sends and keep the rest: switching
// new builds to wait keeps the window, moving the window keeps the switch,
// and the time zone is empty until an admin's console sets it (E-380, E-385,
// E-416).
func TestUpdateSettings(t *testing.T) {
	// It ships without data (deploy/base).
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}})
	if code, body := h.do("GET", "/v0/update-settings", "admin", nil); code != 200 || field(body, "sourceUpdates") != "apply" || field(body, "start") != float64(1) || field(body, "timeZone") != "" {
		t.Fatalf("default: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"sourceUpdates": "wait"}); code != 200 || field(body, "hours") != float64(4) {
		t.Fatalf("switch: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"start": 2, "hours": 3}); code != 200 || field(body, "sourceUpdates") != "wait" {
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

// Release notes name a version as a whole number and read as plain lines (E-562).
func TestReleaseNotes(t *testing.T) {
	for s, want := range map[string]bool{"v34.0.6": true, "Nextcloud 34.0.6 released": true, "34.0.60": false, "134.0.6": false, "34.0.6.1": false, "34.0.6.": true} {
		if hasVersion(s, "34.0.6") != want {
			t.Errorf("hasVersion(%q) = %v", s, !want)
		}
	}
	lines := plainLines(`<h2>Fixed</h2><ul><li>A &amp; B</li><li>Search is faster</li></ul><p>Thanks!</p>`)
	if len(lines) != 4 || lines[0] != "Fixed" || lines[1] != "- A & B" || lines[3] != "Thanks!" {
		t.Errorf("lines %q", lines)
	}
}

// The updates list shows what the app list shows: no person's assistant, no
// restore test's copy, and one app for an agent scoped to it (E-562).
func TestUpdatesListedLikeApps(t *testing.T) {
	notes := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}}
	mine := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "hermes-anna"}, Spec: cellv1.AppSpec{Owner: "anna", Assistant: &cellv1.AssistantSettings{}}}
	test := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes-test", Labels: map[string]string{cellv1.LabelRestoreTest: "notes"}}, Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "notes"}}}
	tried := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes-copy"}, Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "notes"}}}
	for _, c := range []struct {
		a    *cellv1.App
		only string
		want bool
	}{{test, "", false}, {tried, "", true}, {notes, "", true}, {notes, "notes", true}, {notes, "wiki", false}, {mine, "", false}, {mine, "hermes-anna", false}} {
		if listed(c.a, c.only) != c.want {
			t.Errorf("listed(%s, %q) = %v", c.a.Name, c.only, !c.want)
		}
	}
}
