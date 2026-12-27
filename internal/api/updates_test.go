package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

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
	if z, err := h.server.zone(context.Background()); err != nil || z.String() != "UTC" {
		t.Errorf("the zone while nobody set one: %v %v", z, err)
	}
	if code, body := h.do("PUT", "/v0/update-settings", "admin", map[string]any{"timeZone": "America/New_York"}); code != 200 || field(body, "start") != float64(2) || field(body, "timeZone") != "America/New_York" {
		t.Fatalf("zone: %d %v", code, body)
	}
	if z, err := h.server.zone(context.Background()); err != nil || z.String() != "America/New_York" {
		t.Errorf("what is remembered of the zone right after it was set: %v %v", z, err)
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

// The notes are of the project the app comes from, whatever it is called here:
// neither missing for one under another name, nor another project's for a
// company's own app that is called like an entry (E-636).
func TestNotesOfTheAppsProject(t *testing.T) {
	// The entry notes runs example/notes and names no page of its project.
	own := installed("notes", "none")
	own.Spec.Source.Image.Repository = "registry.example.com/our/notes"
	h := newHarness(t, installed("cloud", "oidc"), own)
	why := func(app string) string {
		t.Helper()
		code, body := h.do("GET", "/v0/updates/"+app+"/notes?version=2.0", "admin", nil)
		if code != 200 {
			t.Fatalf("the notes of %s: %d %v", app, code, body)
		}
		return fmt.Sprint(field(body, "why"))
	}
	if got := why("cloud"); !strings.Contains(got, "The catalog does not say") {
		t.Errorf("the catalog's app under another name: %s", got)
	}
	if got := why("notes"); !strings.Contains(got, "does not come from the catalog") {
		t.Errorf("an own app called like an entry: %s", got)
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

// backupsSet is the status of a cell that has a place for backups.
func backupsSet() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus},
		Data: map[string]string{cell.BackupTargetStatusKey: `{"configured":true}`}}
}

// Without a place for backups a new version of an app with data is refused
// with the way out, while who may open the app and its settings change as
// ever (E-910).
func TestNoPlaceForBackups(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}
	patch := func(h *harness, p map[string]any) (int, any) {
		return h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": p})
	}
	h := newHarness(t, notes.DeepCopy())
	h.haveGroups("marketing")
	if code, body := patch(h, map[string]any{"version": "1.1"}); code != 409 || field(body, "code") != "no-backup-place" || field(nth(field(body, "next").([]any), 0), "operation") != "setBackupTarget" {
		t.Errorf("a new version: %d %v", code, body)
	}
	for _, p := range []map[string]any{{"title": "Our notes"}, {"access": map[string]any{"groups": []any{"marketing"}}}, {"paused": true}} {
		if code, body := patch(h, p); code != 202 {
			t.Errorf("%v: %d %v", p, code, body)
		}
	}
	if code, body := patch(newHarness(t, notes.DeepCopy(), backupsSet()), map[string]any{"version": "1.1"}); code != 202 {
		t.Errorf("with a place: %d %v", code, body)
	}
	notes.Spec.Needs.Volumes = nil
	if code, body := patch(newHarness(t, notes), map[string]any{"version": "1.1"}); code != 202 {
		t.Errorf("an app without data: %d %v", code, body)
	}
}

// An update to the catalog's version brings what that needs beside it, as
// nobody's setting, and leaves what would let the app do more to a question of
// its own; another version, or another image of it, goes alone (E-1170). An
// agent's brings the same and still applies itself (E-1250).
func TestUpdateBringsTheForm(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.UsedFor = "Notes"
	h := newHarness(t, notes, backupsSet())
	entry := notes.DeepCopy()
	entry.Spec.Version, entry.Spec.UsedFor = "1.1", "Notes and lists"
	entry.Spec.Source.Image.Env = append(entry.Spec.Source.Image.Env, corev1.EnvVar{Name: "TOOLS_URL", Value: "{{ .auth.appTools.url }}"})
	entry.Spec.Access.AppTools = []cellv1.AppTools{{App: "office"}}
	manifest, err := yaml.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	h.server.Catalog = fstest.MapFS{"notes/manifest.yaml": {Data: manifest}}
	update := func(who, version string, digest ...string) cellv1.ChangeRequest {
		t.Helper()
		patch := map[string]any{"version": version}
		for _, d := range digest {
			patch["digests"] = map[string]any{version: d}
		}
		code, body := h.do("PATCH", "/v0/apps/notes", who, map[string]any{"patch": patch, "reason": "newer"})
		if code != 202 {
			t.Fatalf("%s to %s: %d %v", who, version, code, body)
		}
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil {
			t.Fatal(err)
		}
		return cr
	}
	cr := update("admin", "1.1")
	next, _, err := cr.Spec.Next(notes)
	if err != nil {
		t.Fatal(err)
	}
	if env := next.Source.Image.Env; next.Version != "1.1" || len(env) == 0 || env[len(env)-1].Name != "TOOLS_URL" || len(next.Access.AppTools) != 0 || next.UsedFor != "Notes and lists" {
		t.Errorf("the update makes %+v", next)
	}
	if cr.Labels[cell.LabelUpdateForm] == "" || cr.Annotations[cellv1.AnnotationAppGeneration] == "" || changeTitle(&cr, nil) != "Update notes to 1.1" {
		t.Errorf("recorded as %q: %+v", changeTitle(&cr, nil), cr.ObjectMeta)
	}
	for _, cr := range []cellv1.ChangeRequest{update("admin", "1.0.9"), update("admin", "1.1", "sha256:"+strings.Repeat("ab", 32))} {
		if cr.Labels[cell.LabelUpdateForm] != "" || strings.Contains(string(cr.Spec.Patch.Raw), "TOOLS_URL") {
			t.Errorf("what is not the catalog's brings %s", cr.Spec.Patch.Raw)
		}
	}
	all := h
	h = newHarness(t, notes.DeepCopy(), backupsSet())
	h.server.Catalog = all.server.Catalog
	h.inPerson()
	cr = update("agent", "1.1")
	if cr.Labels[cell.LabelUpdateForm] == "" || !strings.Contains(string(cr.Spec.Patch.Raw), "TOOLS_URL") || cr.Spec.Approval.By != cellv1.PolicyAutonomy {
		t.Errorf("an agent's update brings %s, decided by %+v", cr.Spec.Patch.Raw, cr.Spec.Approval)
	}
	h = all
	// What the app could not run with is refused before anyone says yes, and
	// an entry that asks for it brings the version alone (E-1171).
	mail := []corev1.EnvVar{{Name: "SMTP", Value: "{{ .mail.host }}"}}
	code, body := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"reason": "mail",
		"patch": map[string]any{"source": map[string]any{"image": map[string]any{"env": mail}}}})
	if said := fmt.Sprint(body); code != 400 || !strings.Contains(said, "would stop with this change") || !strings.Contains(said, "needs mail. Notes does not have that.") {
		t.Errorf("a setting nothing fills: %d %v", code, body)
	}
	entry.Spec.Access.Auth.AdminKey = &cellv1.AdminKey{}
	entry.Spec.Source.Image.Env = append(entry.Spec.Source.Image.Env, corev1.EnvVar{Name: "KEY", Value: "{{ .adminKey.secretName }}"})
	entry.Spec.Access.Auth.Mode = "proxy"
	if manifest, err = yaml.Marshal(entry); err != nil {
		t.Fatal(err)
	}
	h.server.Catalog = fstest.MapFS{"notes/manifest.yaml": {Data: manifest}}
	if cr := update("admin", "1.1"); cr.Labels[cell.LabelUpdateForm] != "" || strings.Contains(string(cr.Spec.Patch.Raw), "KEY") {
		t.Errorf("an entry for another sign-in brings %s", cr.Spec.Patch.Raw)
	}
}
