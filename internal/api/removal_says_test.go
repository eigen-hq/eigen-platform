package api

import (
	"context"
	"encoding/json"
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
		"paused, no backup":  {app(func(a *cellv1.App) { a.Spec.Paused = true }), true, nil, []string{"nothing restores it"}, "stay"},
		"a personal app":     {app(func(a *cellv1.App) { a.Spec.Owner = "ada" }), false, nil, []string{"for good", "nothing restores it"}, "stay"},
		"a copy":             {app(func(a *cellv1.App) { a.Spec.CopyOf = &cellv1.CopyOf{App: "wiki"} }), true, &last, []string{"is a copy", "original and its backups stay"}, "for good"},
		"no data":            {installed("notes", "oidc"), true, nil, []string{"keeps no data"}, "backup"},
		"left, with backups": {nil, true, &last, []string{"The data notes left", "No new backup", "stay"}, "nothing brings"},
		"left, without":      {nil, true, nil, []string{"The data notes left", "nothing restores it"}, "stay"},
	} {
		v := removalOf(&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "remove", DeleteData: c.purge}}, c.app, "Notes", c.newest)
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
	// Asked beforehand, nothing happens and the answer is the same.
	for q, goes := range map[string]bool{"": false, "?deleteData=true": true} {
		if code, body := h.do("GET", "/v0/apps/notes/removal"+q, "viewer", nil); code != 200 || field(body, "deletesData") != goes || !strings.Contains(fmt.Sprint(field(body, "says")), "one more backup") {
			t.Errorf("before %q: %d %v", q, code, body)
		}
	}
	own := app(func(a *cellv1.App) { a.Name, a.Spec.Title, a.Spec.Owner = "tool", "Tool", "ada" })
	if err := h.kube.Create(context.Background(), own); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/apps/tool/removal", "admin", nil); code != 200 || field(body, "deletesData") != true || !strings.Contains(fmt.Sprint(field(body, "says")), "nothing restores it") {
		t.Errorf("a person's own app, asked to keep its data: %d %v", code, body)
	}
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

// Two apps with the same title are told apart wherever somebody says yes to
// deleting one of them (E-1496): in the inbox, which the start page reads too,
// in the change itself and in what an assistant asks its person.
func TestRemovalTellsAppsApart(t *testing.T) {
	crm, try := installed("crm", "oidc"), installed("crm-try", "oidc")
	crm.Spec.Title, try.Spec.Title = "Eigen CRM", "eigen CRM"
	waits := func(app string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "remove-" + app}, Spec: cellv1.ChangeRequestSpec{App: app, Action: "remove", DeleteData: true, Risk: "high",
			Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Required: true}}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	}
	h := newHarness(t, crm, try, installed("notes", "oidc"), waits("crm"), waits("crm-try"), waits("notes"))
	_, body := h.do("GET", "/v0/inbox", "admin", nil)
	raw, _ := json.Marshal(body)
	for _, want := range []string{"Remove Eigen CRM (crm) and delete its data", "Remove eigen CRM (crm-try) and delete its data", "Remove Notes and delete its data"} {
		if !strings.Contains(string(raw), `"`+want+`"`) {
			t.Errorf("the inbox lacks %q: %s", want, raw)
		}
	}
	for app, want := range map[string]any{"crm": "Eigen CRM (crm)", "crm-try": "eigen CRM (crm-try)", "notes": nil} {
		_, one := h.do("GET", "/v0/changes/remove-"+app, "admin", nil)
		if got := field(one, "called"); got != want {
			t.Errorf("%s is called %v, want %v", app, got, want)
		}
		if says := fmt.Sprint(field(one, "removal", "says")); want != nil && !strings.HasPrefix(says, want.(string)) {
			t.Errorf("%s: %s", app, says)
		}
	}
	_, all := h.do("GET", "/v0/changes?app=crm-try", "admin", nil)
	if got := field(nth(all, 0), "called"); got != "eigen CRM (crm-try)" {
		t.Errorf("in the list it is called %v", got)
	}
	for method, path := range map[string]string{"DELETE": "/v0/apps/crm-try?deleteData=true", "POST": "/v0/changes/remove-crm-try/approve"} {
		var in any
		if method == "POST" {
			in = map[string]any{"revision": revisionOf(try)}
		}
		code, asks := h.do(method, path, "assistant", in)
		if code != 409 || field(asks, "code") != "needs-yes" || !strings.HasPrefix(fmt.Sprint(field(asks, "detail")), "eigen CRM (crm-try)") {
			t.Errorf("%s %s asks the person of an assistant: %d %v", method, path, code, asks)
		}
	}
}

// What stands beside a title tells nobody that somebody else made something of
// the same name for themselves.
func TestToldApartGivesNothingAway(t *testing.T) {
	app := func(name, owner string) cellv1.App {
		return cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Title: "Plans", Owner: owner}}
	}
	mine, theirs, company := app("mine", "ben"), app("theirs", "lea"), app("plans", "")
	for _, c := range []struct {
		who  *Caller
		with []cellv1.App
		want string
	}{
		{&Caller{Username: "ben", Role: RoleNone}, []cellv1.App{theirs, company}, "Plans"},
		{&Caller{Username: "ben", Role: RoleNone}, []cellv1.App{app("other", "ben")}, "Plans (mine)"},
		{&Caller{Username: "ben", Role: RoleViewer}, []cellv1.App{theirs}, "Plans"},
		{&Caller{Username: "ben", Role: RoleViewer}, []cellv1.App{company}, "Plans (mine)"},
		{&Caller{Username: "ops", Role: RoleAgent, For: RoleNone}, []cellv1.App{theirs}, "Plans"},
		{&Caller{Username: "anna", Role: RoleAdmin}, []cellv1.App{theirs}, "Plans (mine)"},
	} {
		if got := toldApart(c.who, &mine, append(c.with, mine)); got != c.want {
			t.Errorf("%s (%s) reads %q, want %q", c.who.Username, c.who.Role, got, c.want)
		}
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
