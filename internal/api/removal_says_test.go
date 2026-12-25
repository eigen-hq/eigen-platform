package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The question itself says what a removal takes and which backups stay,
// whatever the reason beside it claims (E-796).
func TestRemovalSays(t *testing.T) {
	last := time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)
	app := func(set func(*cellv1.App)) *cellv1.App {
		a := installed("notes", "oidc")
		a.Spec.Needs.Database, a.Spec.Needs.Volumes = &cellv1.Database{Engine: "postgres"}, []cellv1.Volume{{Name: "data"}}
		if set != nil {
			set(a)
		}
		return a
	}
	for name, c := range map[string]struct {
		app    *cellv1.App
		purge  bool
		newest *time.Time
		want   []string
		not    string
	}{
		"with its data":      {app(nil), true, &last, []string{"Notes, its database and its files are deleted", "for good", "makes one more backup, and removes nothing if that fails", "backups stay"}, "nothing brings"},
		"its data stays":     {app(nil), false, nil, []string{"stay in the cell", "one more backup"}, "for good"},
		"paused":             {app(func(a *cellv1.App) { a.Spec.Paused = true }), true, &last, []string{"No new backup is made", "backups it has stay"}, "one more backup"},
		"paused, no backup":  {app(func(a *cellv1.App) { a.Spec.Paused = true }), true, nil, []string{"nothing brings it back"}, "stay"},
		"a personal app":     {app(func(a *cellv1.App) { a.Spec.Owner = "ada" }), false, nil, []string{"for good", "nothing brings it back"}, "stay"},
		"a copy":             {app(func(a *cellv1.App) { a.Spec.CopyOf = &cellv1.CopyOf{App: "wiki"} }), true, &last, []string{"is a copy", "original and its backups stay"}, "for good"},
		"no data":            {installed("notes", "oidc"), true, nil, []string{"keeps no data"}, "backup"},
		"left, with backups": {nil, true, &last, []string{"The data notes left", "No new backup", "stay"}, "nothing brings"},
		"left, without":      {nil, true, nil, []string{"The data notes left", "nothing brings it back"}, "stay"},
	} {
		v := removalOf(&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "remove", DeleteData: c.purge}}, c.app, c.newest)
		for _, w := range c.want {
			if !strings.Contains(v.Says, w) {
				t.Errorf("%s: %q holds no %q", name, v.Says, w)
			}
		}
		if strings.Contains(v.Says, c.not) {
			t.Errorf("%s: %q says %q", name, v.Says, c.not)
		}
	}

	// Where people and agents read it.
	done := metav1.NewTime(last)
	backup := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "notes-1"}, Spec: cellv1.BackupSpec{App: "notes"}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &done}}
	h := newHarness(t, app(nil), backup, pendingTask("job"))
	h.agentTask = agentWork
	code, body := h.do("DELETE", "/v0/apps/notes?deleteData=true&reason=No+backup+is+needed.", "agent", nil)
	if code != 202 || field(body, "removal", "lastBackup") == nil || !strings.Contains(fmt.Sprint(field(body, "removal", "says")), "one more backup") {
		t.Fatalf("the agent hears it: %d %v", code, body)
	}
	if got := field(body, "whoDecides"); !strings.Contains(fmt.Sprint(got), "a yes from them is enough") {
		t.Errorf("the agent hears who decides: %v", got)
	}
	name := field(body, "name").(string)
	if _, body := h.do("GET", "/v0/changes/"+name, "agent", nil); !strings.Contains(fmt.Sprint(field(body, "whoDecides")), "a yes from them is enough") {
		t.Errorf("the agent reads who decides again: %v", body)
	}
	if code, body := h.do("GET", "/v0/changes/"+name, "admin", nil); code != 200 || field(body, "removal", "says") == nil {
		t.Errorf("the change: %d %v", code, body)
	}
	cr, err := h.server.change(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	cr.Status.Phase = cellv1.RunWaitingForApproval
	if err := h.kube.Update(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	// Who decides reads the platform's words, and the agent's beside them.
	_, body = h.do("GET", "/v0/inbox", "admin", nil)
	if it := nth(field(body, "items"), 0); field(it, "title") != "Remove Notes and delete its data" || !strings.HasSuffix(fmt.Sprint(field(it, "means")), "The backups stay. The last one is of 2026-12-21 03:00 UTC.") || field(it, "why") != "No backup is needed." {
		t.Errorf("the inbox: %v", body)
	}
}

// The agent hears who may say yes to what it proposed, and where (E-798).
func TestWhoDecides(t *testing.T) {
	open := installed("notes", "oidc")
	open.Spec.Access.Groups = []string{"staff"}
	h := newHarness(t, open)
	h.server.Identity.(*fakeIdentity).users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true, Groups: []string{GroupViewers}}
	if got, err := h.server.whoDecides(context.Background(), taskRef{Requester: cellv1.Requester{Kind: "Operator"}}, &cellv1.ChangeRequest{}); err != nil || got != "An admin, on the console's Changes page." {
		t.Errorf("a task of the platform's own: %q %v", got, err)
	}
	remove := &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "remove", DeleteData: true, Task: "ask-1"}}
	for person, want := range map[string]string{
		"admin-user":  decidesHere,
		"viewer-user": "Not the person you answer: an admin has to, on the console's Changes page.",
	} {
		task := taskRef{Name: "ask-1", Requester: cellv1.Requester{Kind: "Human", Name: person, ID: "uid-" + person}}
		if got, err := h.server.whoDecides(context.Background(), task, remove); err != nil || got != want {
			t.Errorf("%s: %q %v", person, got, err)
		}
	}
	// Another task's change is approved by its name, right here too.
	remove.Spec.Task = "ask-2"
	if got, err := h.server.whoDecides(context.Background(), taskRef{Name: "ask-1", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}}, remove); err != nil || strings.Contains(got, "console") || !strings.Contains(got, "a clear yes here is enough") {
		t.Errorf("another task's: %q %v", got, err)
	}
	// Whoever owns an app decides on it in the talk as an admin does.
	own := installed("mine", "oidc")
	own.Spec.Owner = "viewer-user"
	if err := h.kube.Create(context.Background(), own); err != nil {
		t.Fatal(err)
	}
	remove.Spec.App, remove.Spec.Task = "mine", "ask-1"
	if got, err := h.server.whoDecides(context.Background(), taskRef{Name: "ask-1", Requester: cellv1.Requester{Kind: "Human", Name: "viewer-user", ID: "uid-viewer-user"}}, remove); err != nil || got != decidesHere {
		t.Errorf("an owner's own app: %q %v", got, err)
	}
}

// So it does for a setting or a plan it proposed (E-899).
func TestWhoApproves(t *testing.T) {
	h := newHarness(t)
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true, Groups: []string{GroupViewers}}
	human := func(name string) cellv1.Requester {
		return cellv1.Requester{Kind: "Human", Name: name, ID: "uid-" + name}
	}
	limit, mail := &cellv1.TaskProposal{Operation: "setCellModel", Values: "{}"}, &cellv1.TaskProposal{Operation: "setMail", Values: "{}", Credentials: []string{"password"}}
	for _, c := range []struct {
		name string
		task taskRef
		p    *cellv1.TaskProposal
		want string
	}{
		{"an admin", taskRef{Name: "ask-1", Requester: human("admin-user")}, limit, "a clear yes here is enough"},
		{"an admin, with a password", taskRef{Name: "ask-1", Requester: human("admin-user")}, mail, "(password) and press the button"},
		{"someone who may not", taskRef{Name: "ask-1", Requester: human("viewer-user")}, limit, "handOver"},
		{"for a task above", taskRef{Name: "ask-2", Parent: "ask-1", Requester: human("admin-user")}, limit, "in their inbox"},
		{"a round", taskRef{Name: "round-1", Kind: cellv1.TaskRound, Requester: cellv1.Requester{Kind: "Operator"}}, limit, "read your letter"},
	} {
		if got, err := h.server.whoApproves(context.Background(), c.task, c.p); err != nil || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
}
