package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

type brokenNotes struct{ *store.Memory }

func (brokenNotes) Notes(context.Context, []store.Scope, bool) ([]store.Note, error) {
	return nil, errors.New("database down")
}

// Agents keep notes across tasks (E-105). The scope comes from the task: a
// task about an app reads the cell's notes and the app's and writes the
// app's, a task about the cell reads and writes the cell's. An agent
// changes only agents' notes in that scope, and every change it makes can
// be undone; an admin's note stays as the admin wrote it.
func TestNotes(t *testing.T) {
	running := func(name, kind, app string) *cellv1.Task {
		tk := pendingTask(name)
		tk.Spec.Kind, tk.Spec.App = kind, app
		tk.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
		return tk
	}
	h := newHarness(t, running("cell-ask", "ask", ""), running("wiki-diagnose", "diagnose", "wiki"), pendingTask("notes-diagnose-1"),
		pendingTask("notes-diagnose-2"))
	in := func(task string) { h.agentTask = task }
	note := func(token string, body map[string]any) (int, any) {
		h.t.Helper()
		return h.do("POST", "/v0/notes", token, body)
	}

	if code, _ := note("agent", map[string]any{"text": "x"}); code != 503 {
		t.Errorf("without a database: %d", code)
	}
	if code, body := h.do("POST", "/v0/tasks/notes-diagnose-1/claim", "agent", nil); code != 200 || len(field(body, "notes").([]any)) != 0 {
		t.Errorf("claim without a database: %d %v", code, body)
	}
	mem := &store.Memory{}
	h.server.Notes = brokenNotes{mem}
	if code, _ := h.do("POST", "/v0/tasks/notes-diagnose-2/claim", "agent", nil); code != 503 {
		t.Errorf("claim without notes: %d", code)
	}
	var tk cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "notes-diagnose-2"}, &tk); err != nil || tk.Status.Phase != "" {
		t.Errorf("a claim without notes left the task %q, %v", tk.Status.Phase, err)
	}
	h.server.Notes = mem

	in(agentWork) // about app notes
	code, body := note("agent", map[string]any{"text": "  The app needs 30s to start (step 3).  "})
	if code != 201 || field(body, "scope", "kind") != "app" || field(body, "scope", "name") != "notes" ||
		field(body, "writerKind") != "agent" || field(body, "writer") != opsAccount || field(body, "task") != agentWork ||
		field(body, "text") != "The app needs 30s to start (step 3)." {
		t.Fatalf("agent note: %d %v", code, body)
	}
	agentNote := field(body, "id").(string)
	for _, c := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"text": "x", "app": "notes"}, 201},
		{map[string]any{"text": "x", "app": "wiki"}, 403},
		{map[string]any{"text": " "}, 400},
		{map[string]any{"text": strings.Repeat("é", maxNoteText+1)}, 400},
		{map[string]any{"text": "x", "scope": "cell"}, 400},
	} {
		if code, body := note("agent", c.body); code != c.code {
			t.Errorf("agent note %v: %d %v, want %d", c.body, code, body, c.code)
		}
	}
	code, body = note("admin", map[string]any{"text": "Backups go to the office NAS."})
	if code != 201 || field(body, "scope", "kind") != "cell" || field(body, "scope", "name") != "" || field(body, "writerKind") != "person" {
		t.Fatalf("admin cell note: %d %v", code, body)
	}
	cellNote := field(body, "id").(string)
	code, body = note("admin", map[string]any{"text": "Do not restart during office hours.", "app": "notes"})
	if code != 201 || field(body, "scope", "name") != "notes" {
		t.Fatalf("admin app note: %d %v", code, body)
	}
	personNote := field(body, "id").(string)
	if code, _ := note("admin", map[string]any{"text": "x", "app": "Not An App"}); code != 400 {
		t.Errorf("admin note about no app: %d", code)
	}
	if code, _ := note("viewer", map[string]any{"text": "x"}); code != 403 {
		t.Errorf("viewer note: %d", code)
	}
	in("wiki-diagnose")
	if code, _ := note("agent", map[string]any{"text": "The wiki's cache is on disk."}); code != 201 {
		t.Errorf("wiki note: %d", code)
	}
	in("cell-ask")
	code, body = note("agent", map[string]any{"text": "The cell has one machine."})
	if code != 201 || field(body, "scope", "kind") != "cell" {
		t.Errorf("cell task note: %d %v", code, body)
	}

	// The claim hands a task the notes it reads: the cell's first, then
	// its app's, never another app's.
	code, body = h.do("POST", "/v0/tasks/notes-diagnose-2/claim", "agent", nil)
	notes, _ := field(body, "notes").([]any)
	var texts []string
	for _, n := range notes {
		texts = append(texts, field(n, "text").(string))
	}
	if want := "Backups go to the office NAS.|The cell has one machine.|The app needs 30s to start (step 3).|x|Do not restart during office hours."; code != 200 || strings.Join(texts, "|") != want {
		t.Errorf("claimed notes: %d %q, want %q", code, texts, want)
	}

	// An agent changes agents' notes about what its task is about.
	in(agentWork)
	put := func(token, id, text string) (int, any) {
		h.t.Helper()
		return h.do("PUT", "/v0/notes/"+id, token, map[string]any{"text": text})
	}
	code, body = put("agent", agentNote, "The app needs 60s to start (step 4).")
	if code != 200 || field(body, "replaces") != agentNote || field(body, "text") != "The app needs 60s to start (step 4)." {
		t.Fatalf("agent update: %d %v", code, body)
	}
	newNote := field(body, "id").(string)
	for _, c := range []struct {
		method, id string
		code       int
	}{
		{"PUT", agentNote, 409},  // retired
		{"PUT", personNote, 403}, // a person's
		{"PUT", cellNote, 403},   // another scope
		{"PUT", "999", 404},
		{"PUT", "0", 404},
		{"DELETE", personNote, 403},
		{"DELETE", cellNote, 403},
		{"DELETE", agentNote, 409},
	} {
		var code int
		if c.method == "PUT" {
			code, _ = put("agent", c.id, "y")
		} else {
			code, _ = h.do("DELETE", "/v0/notes/"+c.id, "agent", nil)
		}
		if code != c.code {
			t.Errorf("agent %s note %s: %d, want %d", c.method, c.id, code, c.code)
		}
	}
	if code, _ := h.do("DELETE", "/v0/notes/"+newNote, "agent", nil); code != 204 {
		t.Errorf("agent forgets: %d", code)
	}
	if got := h.steps(agentWork); !strings.Contains(strings.Join(got, "\n"), "DELETE /v0/notes/"+newNote) {
		t.Errorf("a note's change is a step of the task: %q", got)
	}

	// An admin sees every note, restores what an agent forgot or replaced,
	// corrects in place of an agent, and deletes a forgotten note for good.
	code, body = h.do("GET", "/v0/notes", "admin", nil)
	if all, _ := body.([]any); code != 200 || len(all) != 7 {
		t.Errorf("admin list: %d %v", code, body)
	}
	for _, token := range []string{"agent", "viewer"} {
		if code, _ := h.do("GET", "/v0/notes", token, nil); code != 403 {
			t.Errorf("%s lists notes: %d", token, code)
		}
	}
	code, body = h.do("POST", "/v0/notes/"+agentNote+"/restore", "admin", nil)
	if code != 200 || field(body, "retiredAt") != nil {
		t.Errorf("restore: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/notes/"+agentNote+"/restore", "admin", nil); code != 409 {
		t.Errorf("restore a live note: %d", code)
	}
	if code, _ := h.do("POST", "/v0/notes/"+agentNote+"/restore", "agent", nil); code != 403 {
		t.Errorf("agent restores: %d", code)
	}
	code, body = put("admin", agentNote, "Starts in 45s.")
	if code != 200 || field(body, "writerKind") != "person" {
		t.Fatalf("admin correction: %d %v", code, body)
	}
	if code, _ := put("agent", field(body, "id").(string), "z"); code != 403 {
		t.Errorf("agent changes an admin's correction: %d", code)
	}
	// Only the purge deletes for good, and only a retired note: a forget
	// sent twice (a stale screen) keeps it.
	if code, _ := h.do("POST", "/v0/notes/"+cellNote+"/purge", "admin", nil); code != 409 {
		t.Errorf("purge a live note: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/notes/"+cellNote, "admin", nil); code != 204 {
		t.Errorf("admin forgets: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/notes/"+cellNote, "admin", nil); code != 409 {
		t.Errorf("admin forgets twice: %d", code)
	}
	if code, _ := h.do("POST", "/v0/notes/"+cellNote+"/purge", "agent", nil); code != 403 {
		t.Errorf("agent purges: %d", code)
	}
	if code, _ := h.do("POST", "/v0/notes/"+cellNote+"/purge", "admin", nil); code != 204 {
		t.Errorf("admin deletes for good: %d", code)
	}
	if code, _ := h.do("POST", "/v0/notes/"+cellNote+"/purge", "admin", nil); code != 404 {
		t.Errorf("purge twice: %d", code)
	}
	if code, _ := h.do("POST", "/v0/notes/"+cellNote+"/restore", "admin", nil); code != 404 {
		t.Errorf("restore a deleted note: %d", code)
	}

	// A scope holds at most store.MaxNotes live notes.
	in("wiki-diagnose")
	for i := range store.MaxNotes - 1 {
		if code, _ := note("agent", map[string]any{"text": fmt.Sprint("fact ", i)}); code != 201 {
			t.Fatalf("note %d: %d", i, code)
		}
	}
	if code, _ := note("agent", map[string]any{"text": "one too many"}); code != 409 {
		t.Errorf("full scope: %d", code)
	}
}

// Notes have a kind, and some are about the person a task works for
// (E-557): only that person's tasks read them, the person sees and forgets
// them and brings them back, nobody else does.
func TestNotesAboutPeople(t *testing.T) {
	cellAsk := pendingTask("cell-ask")
	cellAsk.Spec.Kind, cellAsk.Spec.App = "ask", ""
	cellAsk.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	cellAsk.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	appAsk := pendingTask("app-ask")
	appAsk.Spec.Kind = "ask"
	appAsk.Spec.Requester = cellAsk.Spec.Requester
	appAsk.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, cellAsk, appAsk)
	h.server.Notes = &store.Memory{}
	// In a task about an app, what its logs say stays in its notes.
	if code, body := h.do("POST", "/v0/notes", "agent", map[string]any{"text": "x", "person": true}); code != 403 {
		t.Errorf("about the person from an app's task: %d %v", code, body)
	}
	// The task about the cell works for admin-user.
	h.agentTask = "cell-ask"
	code, body := h.do("POST", "/v0/notes", "agent", map[string]any{"text": "Decides on costs; Jonas on technology.", "person": true, "kind": "rule"})
	if code != 201 || field(body, "scope", "kind") != "person" || field(body, "scope", "name") != "uid-admin-user" || field(body, "kind") != "rule" {
		t.Fatalf("agent's note about the person: %d %v", code, body)
	}
	id := field(body, "id").(string)
	// A task about an app of the same person does not change it either.
	h.agentTask = "app-ask"
	if code, _ := h.do("PUT", "/v0/notes/"+id, "agent", map[string]any{"text": "y"}); code != 403 {
		t.Errorf("the person's note from an app's task: %d", code)
	}
	h.agentTask = "cell-ask"
	if code, body := h.do("POST", "/v0/notes", "admin", map[string]any{"text": "The cloud is Files.", "kind": "word"}); code != 201 || field(body, "kind") != "word" || field(body, "scope", "kind") != "cell" {
		t.Errorf("a word: %d %v", code, body)
	}
	for _, c := range []map[string]any{{"text": "x", "kind": "secret"}, {"text": "x", "person": true, "app": "notes"}} {
		if code, _ := h.do("POST", "/v0/notes", "admin", c); code != 400 {
			t.Errorf("%v: %d", c, code)
		}
	}
	if code, body := h.do("GET", "/v0/me/notes", "admin", nil); code != 200 || len(body.([]any)) != 1 || field(body.([]any)[0], "id") != id {
		t.Errorf("mine: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/notes", "admin", nil); code != 200 || len(body.([]any)) != 2 {
		t.Errorf("the admin's list with their own: %d %v", code, body)
	}
	harnessAuth := h.server.Authenticate
	h.server.Authenticate = func(context.Context, string) (*Caller, error) {
		return &Caller{Username: "jonas", ID: "uid-jonas", Role: RoleAdmin}, nil
	}
	if code, body := h.do("GET", "/v0/notes", "admin", nil); code != 200 || len(body.([]any)) != 1 {
		t.Errorf("another admin's list: %d %v", code, body)
	}
	// Nor does another admin change, forget, restore or purge them.
	if code, _ := h.do("PUT", "/v0/notes/"+id, "admin", map[string]any{"text": "y"}); code != 404 {
		t.Errorf("another admin corrects it: %d", code)
	}
	for _, op := range [][2]string{{"DELETE", ""}, {"POST", "/restore"}, {"POST", "/purge"}} {
		if code, _ := h.do(op[0], "/v0/notes/"+id+op[1], "admin", nil); code != 404 {
			t.Errorf("another admin %s %s: %d", op[0], op[1], code)
		}
	}
	h.server.Authenticate = harnessAuth
	if code, body := h.do("GET", "/v0/me/notes", "viewer", nil); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("a viewer's: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/me/notes/"+id, "viewer", nil); code != 404 {
		t.Errorf("forgotten by another: %d", code)
	}
	if code, body := h.do("DELETE", "/v0/me/notes/"+id, "admin", nil); code != 200 || field(body, "retiredBy") != "admin-user" {
		t.Errorf("forgotten: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/me/notes/"+id+"/restore", "viewer", nil); code != 404 {
		t.Errorf("restored by another: %d", code)
	}
	if code, body := h.do("POST", "/v0/me/notes/"+id+"/restore", "admin", nil); code != 200 || field(body, "retiredAt") != nil {
		t.Errorf("restored: %d %v", code, body)
	}
	// A task reads the notes about its own person only.
	mine := &cellv1.Task{Spec: cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}}}
	other := &cellv1.Task{Spec: cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "ben", ID: "uid-ben"}}}
	if ns, err := h.server.notesOf(context.Background(), mine, RoleAdmin); err != nil || len(ns) != 2 {
		t.Errorf("admin-user's task: %v %+v", err, ns)
	}
	if ns, err := h.server.notesOf(context.Background(), other, RoleAdmin); err != nil || len(ns) != 1 || ns[0].Kind != store.KindWord {
		t.Errorf("ben's task: %v %+v", err, ns)
	}
}
