package api

import (
	"context"
	"strings"
	"testing"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// A person approves an agent's update with another version in one step
// (E-527): the edit gets its image's digest as a proposal does, the risk
// follows it, the proposal stays beside it, and one who may decide only
// some changes decides the change as proposed and as edited.
func TestApproveWithAnEdit(t *testing.T) {
	waiting := func(name, app, patch string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: app, Action: "update", Task: "notes-diagnose-1", Risk: "medium",
			Reason: "Fixes the login loop", Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}, Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	}
	crm := installed("crm", "oidc")
	crm.UID, crm.Spec.Access.Groups = "crm-uid", []string{"sales"}
	restart := waiting("notes-restart", "notes", "")
	restart.Spec.Action, restart.Spec.Patch = "restart", nil
	built := waiting("notes-build", "notes", `{"version":"2.5"}`)
	built.Labels = map[string]string{cellv1.LabelDeploy: "notes-deploy"}
	h := newHarness(t, installed("notes", "oidc"), crm, pendingTask("notes-diagnose-1"),
		waiting("notes-update", "notes", `{"version":"2.4"}`), waiting("crm-update", "crm", `{"version":"2.4"}`), restart, built)
	h.server.Resolve = func(_ context.Context, ref string) (*oci.Image, error) {
		return &oci.Image{Digest: pinDigest, Platforms: []string{"linux/amd64", "linux/arm64"}}, nil
	}
	id := h.server.Identity.(*fakeIdentity)
	h.haveGroups("sales", "finance")
	id.structure["sales"] = keycloak.Group{Kind: keycloak.KindDepartment}
	get := func(name string) cellv1.ChangeRequest {
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
			t.Fatal(err)
		}
		return cr
	}
	revision := func(name, who string) string {
		_, body := h.do("GET", "/v0/changes/"+name, who, nil)
		rev, _ := field(body, "revision").(string)
		return rev
	}

	// The API says where an edit can go through, by the rule that refuses it.
	for name, want := range map[string]bool{"notes-update": true, "notes-restart": false, "notes-build": false} {
		if _, body := h.do("GET", "/v0/changes/"+name, "admin", nil); field(body, "editable") != want {
			t.Errorf("%s editable: %v, want %v", name, field(body, "editable"), want)
		}
	}
	if _, body := h.do("GET", "/v0/changes/notes-update", "viewer", nil); field(body, "editable") != false {
		t.Errorf("editable for a viewer: %v", body)
	}
	rev := revision("notes-update", "admin")
	if code, body := h.do("POST", "/v0/changes/notes-build/approve", "admin", map[string]any{"revision": rev, "patch": map[string]any{"version": "2.3"}}); code != 409 || field(body, "code") != "not-editable" {
		t.Errorf("edit of a deploy's update: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/changes/notes-update/approve", "admin", map[string]any{"revision": rev + "0", "patch": map[string]any{"version": "2.3"}}); code != 409 || field(body, "code") != "app-changed" {
		t.Errorf("edit of another revision: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/changes/notes-restart/approve", "admin", map[string]any{"revision": rev, "patch": map[string]any{"version": "2.3"}}); code != 409 || field(body, "code") != "not-editable" {
		t.Errorf("edit of a restart: %d %v", code, body)
	}
	code, body := h.do("POST", "/v0/changes/notes-update/approve", "admin", map[string]any{"revision": rev, "patch": map[string]any{"version": "2.3"}})
	if code != 200 || field(body, "patch", "version") != "2.3" || field(body, "proposed", "version") != "2.4" || field(body, "approval", "by") != "admin-user" {
		t.Fatalf("approve with an edit: %d %v", code, body)
	}
	cr := get("notes-update")
	if want := `{"version":"2.3","digests":{"2.3":"` + pinDigest + `"}}`; !jsonpatch.Equal(cr.Spec.Patch.Raw, []byte(want)) {
		t.Errorf("edited patch %s, want %s", cr.Spec.Patch.Raw, want)
	}
	if cr.Spec.Risk != "medium" || cr.Spec.Reason != "Fixes the login loop" || rev != cr.Annotations[cellv1.AnnotationAppUID]+"/"+cr.Annotations[cellv1.AnnotationAppGeneration] {
		t.Errorf("edited change: risk %s, reason %q, pin %v", cr.Spec.Risk, cr.Spec.Reason, cr.Annotations)
	}
	if _, body := h.do("GET", "/v0/changes/notes-update", "viewer", nil); field(body, "proposed") != nil {
		t.Errorf("a viewer reads the proposal: %v", body)
	}

	// A manager decides the update of an app of their department, but not
	// an edit that opens it to another one.
	rev = revision("crm-update", "manager:sales")
	wider := map[string]any{"revision": rev, "patch": map[string]any{"access": map[string]any{"groups": []string{"sales", "finance"}}}}
	if code, body := h.do("POST", "/v0/changes/crm-update/approve", "manager:sales", wider); code != 403 || !strings.Contains(field(body, "error").(string), "as you edited it") {
		t.Errorf("manager widens by an edit: %d %v", code, body)
	}
	if got := get("crm-update"); got.Spec.Approval.Decision != "" || got.Spec.Proposed != nil {
		t.Errorf("refused edit was written: %+v", got.Spec)
	}
	if code, body := h.do("POST", "/v0/changes/crm-update/approve", "manager:sales", map[string]any{"revision": rev, "patch": map[string]any{"version": "2.3"}}); code != 200 || field(body, "patch", "version") != "2.3" {
		t.Errorf("manager edits the version: %d %v", code, body)
	}
}

// An admin who restored the wrong backup goes back in one call (E-527): a
// new restore of the backup the restore took first, while it is kept and
// nothing changed the app since.
func TestUndoRestore(t *testing.T) {
	now := time.Now()
	at := func(d time.Duration) *metav1.Time { return &metav1.Time{Time: now.Add(d)} }
	app := installed("notes", "oidc")
	app.UID, app.Generation = "notes-1", 4
	restore := func(name string, finished time.Duration) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restore", Backup: "notes-nightly", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user"}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, Backup: name + "-pre", AppUID: "notes-1",
				StartedAt: at(finished - time.Minute), FinishedAt: at(finished)}}
	}
	kept := func(name string) *cellv1.Backup {
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.BackupSpec{App: "notes"}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted}}
	}
	later := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-update-b"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update"},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, StartedAt: at(-2 * time.Hour)}}
	restarted := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-restart-c"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restart"},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, StartedAt: at(-10 * time.Minute)}}
	password := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-password-d"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "password"},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, StartedAt: at(-5 * time.Minute)}}
	mail := restore("mail-restore", -time.Hour)
	mail.Spec.App = cell.MailBackupKey
	gone := restore("notes-restore-gone", -30*time.Hour)
	h := newHarness(t, app, restore("notes-restore-a", -time.Hour), kept("notes-restore-a-pre"), restore("notes-restore-old", -3*time.Hour), kept("notes-restore-old-pre"),
		gone, later, restarted, password, mail)

	for name, why := range map[string]string{"notes-restore-old": "changed after", "notes-restore-gone": "is gone", "mail-restore": "mailboxes"} {
		if code, body := h.do("POST", "/v0/changes/"+name+"/undo", "admin", nil); code != 409 || !strings.Contains(field(body, "error").(string), why) {
			t.Errorf("undo of %s: %d %v", name, code, body)
		}
	}
	code, body := h.do("POST", "/v0/changes/notes-restore-a/undo", "admin", nil)
	if code != 202 || field(body, "action") != "restore" || field(body, "restores") != "notes-restore-a-pre" || field(body, "risk") != "high" ||
		field(body, "approval", "decision") != "Approved" || field(body, "approval", "by") != "admin-user" || field(body, "reason") != "Undo of notes-restore-a" {
		t.Fatalf("undo of a restore: %d %v", code, body)
	}
	var undo cellv1.ChangeRequest
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &undo); err != nil {
		t.Fatal(err)
	}
	if undo.Annotations[cellv1.AnnotationAppGeneration] != "4" || undo.Annotations[cellv1.AnnotationAppUID] != "notes-1" {
		t.Errorf("undo not pinned to the app: %v", undo.Annotations)
	}
}

// An agent's revision after a person's reply replaces its change that still
// waits (E-527); a change of the same run is another option and stays.
func TestRevisionReplaces(t *testing.T) {
	now := time.Now()
	waiting := func(name string, created time.Duration) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(now.Add(created))},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restart", Task: "notes-diagnose-1", Risk: "low", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
				Approval: cellv1.Approval{Required: true}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	}
	task := pendingTask("notes-diagnose-1")
	task.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, StartedAt: &metav1.Time{Time: now.Add(-time.Minute)}}
	h := newHarness(t, installed("notes", "oidc"), task, waiting("notes-restart-earlier", -time.Hour), waiting("notes-restart-option", -30*time.Second))
	h.server.Resolve = func(_ context.Context, ref string) (*oci.Image, error) {
		return &oci.Image{Digest: pinDigest, Platforms: []string{"linux/amd64", "linux/arm64"}}, nil
	}
	h.agentTask = "notes-diagnose-1"
	code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": map[string]any{"version": "2.3"}, "reason": "The admin asked for 2.3"})
	if code != 202 {
		t.Fatalf("revision: %d %v", code, body)
	}
	revised := field(body, "name").(string)
	approval := func(name string) cellv1.Approval {
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
			t.Fatal(err)
		}
		return cr.Spec.Approval
	}
	if a := approval("notes-restart-earlier"); a.Decision != "Rejected" || a.By != cellv1.PolicyRevised || !strings.Contains(a.Reason, revised) || !a.SetAside() {
		t.Errorf("earlier change: %+v", a)
	}
	if a := approval("notes-restart-option"); a.Decision != "" {
		t.Errorf("option of the same run: %+v", a)
	}
	if a := approval(revised); a.Decision != "" {
		t.Errorf("the revision decided itself while the earlier one waited: %+v", a)
	}
	if code, body := h.approve("notes-restart-earlier", "admin"); code != 409 || field(body, "error") != "This change was replaced" {
		t.Errorf("approve the replaced change: %d %v", code, body)
	}
}
