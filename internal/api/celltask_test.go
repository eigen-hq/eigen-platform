package api

import (
	"context"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A task about the whole cell reads an app's page, as the list of apps
// shows it every app (E-602); its logs stay with a task about the app, and
// a task about one app reads no other (E-462).
func TestCellTaskReadsAnApp(t *testing.T) {
	ask := pendingTask("cell-ask")
	ask.Spec.Kind, ask.Spec.App = "ask", ""
	ask.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, installed("notes", "oidc"), installed("other", "none"), ask)

	h.agentTask = "cell-ask"
	if code, body := h.do("GET", "/v0/apps/other", "agent", nil); code != 200 {
		t.Errorf("a task about the cell reads an app: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/apps/other/logs", "agent", nil); code != 403 {
		t.Errorf("a task about the cell reads its logs: %d", code)
	}

	h.agentTask = agentWork // about notes
	if code, _ := h.do("GET", "/v0/apps/other", "agent", nil); code != 403 {
		t.Errorf("a task about one app reads another: %d", code)
	}
}

// A task about the cell keeps a note of an app it worked in, and corrects
// it; an app it only read, was refused in or never touched gets none
// (E-602).
func TestCellTaskNotesOfAppsItWorkedIn(t *testing.T) {
	ask := pendingTask("cell-ask")
	ask.Spec.Kind, ask.Spec.App = "ask", ""
	ask.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, installed("notes", "oidc"), installed("other", "none"), ask)
	h.server.Notes = &store.Memory{}
	h.agentTask = "cell-ask"
	var tk cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "cell-ask"}, &tk); err != nil {
		t.Fatal(err)
	}
	did := func(call string, code int) {
		t.Helper()
		n, _, err := h.server.Transcripts.AddStep(context.Background(), string(tk.UID), store.Step{At: time.Now(), Call: call}, 200, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.server.Transcripts.AnswerStep(context.Background(), string(tk.UID), n, code, ""); err != nil {
			t.Fatal(err)
		}
	}
	note := func(app string) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/notes", "agent", map[string]any{"text": "occ lives in /var/www/html (step 3).", "app": app})
	}

	if code, _ := note("notes"); code != 403 {
		t.Errorf("an app it did nothing in: %d", code)
	}
	did("GET /v0/apps/notes", 200)
	did("POST /v0/apps/notes/commands", 403)
	if code, _ := note("notes"); code != 403 {
		t.Errorf("an app it only read or was refused in: %d", code)
	}
	did("POST /v0/apps/notes/commands", 202)
	code, body := note("notes")
	if code != 201 || field(body, "scope", "kind") != "app" || field(body, "scope", "name") != "notes" {
		t.Fatalf("an app it worked in: %d %v", code, body)
	}
	if code, _ := note("other"); code != 403 {
		t.Errorf("another app: %d", code)
	}
	if code, _ := note("../notes"); code != 403 {
		t.Errorf("no app name: %d", code)
	}
	id := field(body, "id").(string)
	code, body = h.do("PUT", "/v0/notes/"+id, "agent", map[string]any{"text": "occ lives in /var/www/html/occ (step 3)."})
	if code != 200 {
		t.Fatalf("it corrects its note: %d %v", code, body)
	}
	id = field(body, "id").(string)
	// A task about the app itself changes it too; one about the cell that
	// never worked there does not.
	h.agentTask = agentWork // about notes
	if code, _ := h.do("PUT", "/v0/notes/"+id, "agent", map[string]any{"text": "occ is /var/www/html/occ."}); code != 200 {
		t.Errorf("the task about the app itself: %d", code)
	}
}

// A task about the cell that never worked in the app cannot change its note.
func TestCellTaskKeepsOffOtherAppsNotes(t *testing.T) {
	ask := pendingTask("cell-ask")
	ask.Spec.Kind, ask.Spec.App = "ask", ""
	ask.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, installed("notes", "oidc"), ask)
	h.server.Notes = &store.Memory{}
	// A note of app notes, kept by a task about it.
	code, body := h.do("POST", "/v0/notes", "agent", map[string]any{"text": "x"})
	if code != 201 {
		t.Fatalf("a note of the app: %d %v", code, body)
	}
	h.agentTask = "cell-ask"
	if code, _ := h.do("PUT", "/v0/notes/"+field(body, "id").(string), "agent", map[string]any{"text": "y"}); code != 403 {
		t.Errorf("a task about the cell changes a note of an app it never worked in: %d", code)
	}
}
