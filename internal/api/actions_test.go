package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A call whose handler aborts, such as a followed log that broke, still
// closes its record, as failed, and the abort goes on to the server. So does
// what the platform does by itself; its panic is a failure like any other.
func TestActionRecordEndsOnAbort(t *testing.T) {
	h := newHarness(t)
	mem := &store.Memory{}
	h.server.Actions = mem
	rt := route{method: "GET", path: "/v0/apps/{name}/logs", role: RoleViewer, handle: func(w http.ResponseWriter, r *http.Request, c *Caller) error {
		panic(http.ErrAbortHandler)
	}}
	r := httptest.NewRequest("GET", "/v0/apps/notes/logs", nil)
	func() {
		defer func() {
			if p := recover(); p != http.ErrAbortHandler {
				t.Errorf("the abort did not go on: %v", p)
			}
		}()
		h.server.act(rt, httptest.NewRecorder(), r, &Caller{Username: "sam", Role: RoleSupportLook})
	}()
	if err := h.server.asOperator(t.Context(), "endSupport", "user/sam", "", func() error { panic("gone") }); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("a panic in what the platform does by itself: %v", err)
	}
	as := actionsOf(t, mem)
	if len(as) != 2 || slices.ContainsFunc(as, func(a store.Action) bool { return a.Outcome != store.Failed || a.EndedAt == nil }) {
		t.Errorf("records after an abort: %+v", as)
	}
}

// An internal error is recorded by its status only: its text may name
// anything inside the cell, and auditors read the record.
func TestActionRecordKeepsInternalErrorsOut(t *testing.T) {
	h := newHarnessWith(t, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
		return errors.New("etcd at 10.0.0.7 is away")
	}}, installed("notes", "oidc"))
	mem := &store.Memory{}
	h.server.Actions = mem
	if code, body := h.do("POST", "/v0/apps/notes/restart", "admin", map[string]any{}); code != 500 {
		t.Fatalf("restart: %d %v", code, body)
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	if len(all) != 1 || all[0].Outcome != store.Failed || all[0].Detail != "the platform could not do it (error 500)" {
		t.Errorf("recorded %+v", all)
	}
}

// A changing call the API refuses a known caller is recorded as failed,
// with the refusal; reads and calls without a valid token are not.
func TestActionRecordKeepsRefusals(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"), installed("wiki", "oidc"))
	mem := &store.Memory{}
	h.server.Actions = mem
	for _, call := range []struct{ method, path, token string }{
		{"POST", "/v0/apps/notes/restart", "viewer"},
		{"POST", "/v0/apps/notes/restart", "none"},
		{"POST", "/v0/apps/wiki/restart", "agent"}, // its task is about notes
		{"GET", "/v0/users", "viewer"},
		{"POST", "/v0/apps/notes/restart", ""},
		{"POST", "/v0/apps/notes/restart", "forged"},
		{"POST", "/v0/apps/wiki/restart", "viewer"}, // a repeat in the same minute
	} {
		var body any // a GET has none
		if call.method == "POST" {
			body = map[string]any{}
		}
		if code, _ := h.do(call.method, call.path, call.token, body); code != 401 && code != 403 {
			t.Fatalf("%s %s as %q: %d", call.method, call.path, call.token, code)
		}
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	if len(all) != 3 {
		t.Fatalf("recorded %d actions: %+v", len(all), all)
	}
	agent, none, viewer := all[0], all[1], all[2]
	for _, a := range all {
		if a.Outcome != store.Failed || a.Action != "restartApp" || a.EndedAt == nil || !strings.HasPrefix(a.Key, "refused/") {
			t.Errorf("refusal: %+v", a)
		}
	}
	if viewer.Actor != "viewer-user" || viewer.ActorKind != store.ByPerson || !strings.Contains(viewer.Detail, "takes the role") ||
		!slices.Equal(viewer.Targets, []string{"app/notes"}) {
		t.Errorf("viewer: %+v", viewer)
	}
	if none.Actor != "none-user" || !strings.Contains(none.Detail, "Hand it to them") || strings.Contains(none.Detail, "cell-") {
		t.Errorf("none: %+v", none)
	}
	if agent.ActorKind != store.ByAgent || agent.Task != agentWork || !strings.Contains(agent.Detail, "not wiki") ||
		!slices.Equal(agent.Targets, []string{"app/wiki"}) {
		t.Errorf("agent: %+v", agent)
	}

	// A refusal that cannot be recorded is still a refusal.
	h.server.Actions = brokenRecord{mem}
	if code, _ := h.do("POST", "/v0/apps/notes/restart", "viewer", map[string]any{}); code != 403 {
		t.Errorf("without a record: %d", code)
	}
}

type brokenRecord struct{ *store.Memory }

func (brokenRecord) RecordAction(context.Context, store.Action) (bool, error) {
	return false, errors.New("database down")
}

type brokenActions struct{ *store.Memory }

func (brokenActions) StartAction(context.Context, store.Action) (int64, error) {
	return 0, errors.New("database down")
}

// Every changing call of a person or an agent is recorded, before it runs,
// with who made it, what it acted on and how it ended, never with its body.
// A call that cannot be recorded does not run.
func TestActionRecord(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"))
	mem := &store.Memory{}
	h.server.Actions = mem
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob", "password": "hunter2hunter2", "groups": []string{"staff"}}); code != 201 {
		t.Fatalf("create user: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/users", "admin", map[string]any{"username": "No Body", "name": "Nobody"}); code != 400 {
		t.Fatalf("create user with a name that does not work: %d", code)
	}
	code, body := h.do("POST", "/v0/apps/notes/restart", "agent", map[string]any{"reason": "hangs"})
	if code != 202 {
		t.Fatalf("restart: %d %v", code, body)
	}
	change := field(body, "name").(string)
	h.do("GET", "/v0/apps", "admin", nil) // reads leave no record

	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	if len(all) != 3 {
		t.Fatalf("recorded %d actions: %+v", len(all), all)
	}
	restart, failed, created := all[0], all[1], all[2] // newest first, by id when they start together
	if created.ActorKind != store.ByPerson || created.Actor != "admin-user" || created.Action != "createUser" ||
		!slices.Equal(created.Targets, []string{"user/bob", "group/staff"}) || created.Outcome != store.Succeeded || created.EndedAt == nil ||
		// The groups go on the part too, so a plan or a proposal that carried
		// the account can be read as making an admin (E-1352).
		len(created.Parts) != 1 || !slices.Equal(created.Parts[0].Targets, []string{"user/bob", "group/staff"}) {
		t.Errorf("created: %+v", created)
	}
	if failed.Outcome != store.Failed || !strings.Contains(failed.Detail, "does not work as a username") || !slices.Equal(failed.Targets, []string{"cell"}) {
		t.Errorf("failed: %+v", failed)
	}
	if restart.ActorKind != store.ByAgent || restart.Actor != opsAccount || restart.Action != "restartApp" || restart.Task != agentWork ||
		!slices.Equal(restart.Targets, []string{"app/notes", "change/" + change}) || restart.Outcome != store.Accepted {
		t.Errorf("restart: %+v", restart)
	}
	if raw, _ := json.Marshal(all); strings.Contains(string(raw), "hunter2") {
		t.Errorf("a password is in the record: %s", raw)
	}

	// Pages follow on from next; the record is for admins.
	code, body = h.do("GET", "/v0/actions?limit=2", "admin", nil)
	if code != 200 || len(field(body, "actions").([]any)) != 2 || field(body, "next") != field(body, "actions").([]any)[1].(map[string]any)["id"] {
		t.Fatalf("first page: %d %v", code, body)
	}
	code, body = h.do("GET", "/v0/actions?limit=2&before="+field(body, "next").(string), "admin", nil)
	if code != 200 || len(field(body, "actions").([]any)) != 1 || field(body, "next") != nil {
		t.Errorf("last page: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/actions?since=2026-11-20T00:00:00Z", "admin", nil); code != 200 {
		t.Errorf("since: %d", code)
	}
	for _, q := range []string{"limit=0", "limit=1001", "before=x", "since=yesterday"} {
		if code, _ := h.do("GET", "/v0/actions?"+q, "admin", nil); code != 400 {
			t.Errorf("%s: %d", q, code)
		}
	}
	if code, _ := h.do("GET", "/v0/actions", "viewer", nil); code != 403 {
		t.Errorf("viewer: %d", code)
	}

	h.server.Actions = brokenActions{mem}
	if code, _ := h.do("POST", "/v0/users", "admin", map[string]any{"username": "carol", "name": "Carol"}); code != 503 {
		t.Errorf("without a record: %d", code)
	}
	if _, ok := h.server.Identity.(*fakeIdentity).users["carol"]; ok {
		t.Error("a call ran that could not be recorded")
	}
}

// The record is closed when the call answers. Who reads it later gets what
// became of it: only what still waits for a yes says so (E-1361).
func TestActionsSayWhatBecameOfThem(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"))
	mem := &store.Memory{}
	h.server.Actions = mem
	read := func() (string, bool, string) {
		t.Helper()
		code, body := h.do("GET", "/v0/actions?limit=1", "admin", nil)
		if code != 200 {
			t.Fatal(code, body)
		}
		a := field(body, "actions").([]any)[0]
		outcome, _ := field(a, "outcome").(string)
		detail, _ := field(a, "detail").(string)
		return outcome, field(a, "endedAt") != nil, detail
	}
	code, body := h.do("POST", "/v0/apps/notes/restart", "agent", map[string]any{"reason": "hangs"})
	if code != 202 {
		t.Fatal(code, body)
	}
	name := field(body, "name").(string)
	for _, c := range []struct {
		phase    cellv1.RunPhase
		decision string
		outcome  string
		ended    bool
	}{
		{"", "", store.Accepted, true},
		{cellv1.RunWaitingForApproval, "", store.Accepted, true},
		{cellv1.RunPending, "Approved", "", false},
		{cellv1.RunRunning, "Approved", "", false},
		{cellv1.RunSucceeded, "Approved", store.Succeeded, true},
		{cellv1.RunFailed, "Approved", store.Failed, true},
		{cellv1.RunRolledBack, "Approved", store.RolledBack, true},
		{cellv1.RunRejected, "Rejected", store.Failed, true},
	} {
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
			t.Fatal(err)
		}
		cr.Spec.Approval.Decision, cr.Status.Phase = c.decision, c.phase
		if err := h.kube.Update(t.Context(), &cr); err != nil {
			t.Fatal(err)
		}
		if outcome, ended, detail := read(); outcome != c.outcome || ended != c.ended || (detail == noYes) != (c.phase == cellv1.RunRejected) {
			t.Errorf("%s: %q, ended %v, %q", c.phase, outcome, ended, detail)
		}
	}
	// A change that left the cluster since does not wait any more.
	if err := h.kube.Delete(t.Context(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}}); err != nil {
		t.Fatal(err)
	}
	if outcome, _, _ := read(); outcome != store.Succeeded {
		t.Errorf("gone: %q", outcome)
	}

	// A setting the agent proposed waits in its task instead.
	if code, body := h.do("PUT", "/v0/mail", "agent", map[string]any{"host": "smtp.example.com", "from": "cell@example.com"}); code != 202 {
		t.Fatal(code, body)
	}
	if outcome, _, _ := read(); outcome != store.Accepted {
		t.Errorf("proposed: %q", outcome)
	}
	var task cellv1.Task
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Status.Proposal = nil
	if err := h.kube.Status().Update(t.Context(), &task); err != nil {
		t.Fatal(err)
	}
	if outcome, _, detail := read(); outcome != store.Failed || detail != noYes {
		t.Errorf("nobody approved: %q %q", outcome, detail)
	}
	at := h.server.now()
	id, _ := mem.StartAction(t.Context(), store.Action{ActorKind: store.ByPerson, Actor: "admin-user", Action: "approveProposal", Targets: []string{"task/" + agentWork}, Task: agentWork, StartedAt: at})
	if err := mem.EndAction(t.Context(), id, at, store.Succeeded, "", nil); err != nil {
		t.Fatal(err)
	}
	_, body = h.do("GET", "/v0/actions?limit=2", "admin", nil)
	if got := field(body, "actions").([]any)[1]; field(got, "action") != "setMail" || field(got, "outcome") != store.Succeeded {
		t.Errorf("approved: %v", got)
	}
}

// The operator's runs are recorded once each has ended, once also when
// the API starts again: approved changes and their rollbacks, scheduled
// and manual backups, but no change's own backup.
func TestRecordRuns(t *testing.T) {
	at := metav1.NewTime(time.Date(2026, 11, 19, 3, 0, 0, 0, time.UTC))
	done := metav1.NewTime(at.Add(time.Minute))
	change := func(name, uid string, phase cellv1.RunPhase) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID(uid)},
			Spec:   cellv1.ChangeRequestSpec{App: "notes", Action: "update", Task: "notes-update-1"},
			Status: cellv1.ChangeRequestStatus{Phase: phase, Message: "health check failed, rolled back", StartedAt: &at, FinishedAt: &done}}
	}
	backup := func(name, uid, reason string) *cellv1.Backup {
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID(uid)}, Spec: cellv1.BackupSpec{App: "notes", Reason: reason},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, Message: "2 volumes", StartedAt: &at, CompletedAt: &done}}
	}
	node := func(name, uid string) *corev1.Node {
		return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID(uid), CreationTimestamp: at}}
	}
	n2 := node("n2", "m2")
	h := newHarness(t, change("notes-update-a", "c1", cellv1.RunRolledBack), change("notes-update-b", "c2", cellv1.RunRunning),
		backup("notes-1", "b1", "scheduled"), backup("notes-2", "b2", "pre-change"), node("n1", "m1"), n2)
	mem := &store.Memory{}
	h.server.Actions = mem
	for range 2 { // a new API process forgets what it saw
		if err := h.server.recordRuns(context.Background(), map[string]bool{}); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	if len(all) != 4 {
		t.Fatalf("recorded %d runs: %+v", len(all), all)
	}
	byKey := map[string]store.Action{}
	for _, a := range all {
		byKey[a.Key] = a
	}
	c := byKey["change/c1"]
	if c.ActorKind != store.ByOperator || c.Actor != operator || c.Action != "update" || c.Outcome != store.RolledBack || c.Task != "notes-update-1" ||
		!slices.Equal(c.Targets, []string{"app/notes", "change/notes-update-a"}) || !c.StartedAt.Equal(at.Time) || !c.EndedAt.Equal(done.Time) || c.Detail != "" {
		t.Errorf("change: %+v", c)
	}
	// Status messages stay out: auditors read the record, viewers never see them.
	if b := byKey["backup/b1"]; b.Action != "backup" || b.Outcome != store.Succeeded || b.Detail != "scheduled" {
		t.Errorf("backup: %+v", b)
	}
	if j := byKey["join/m2"]; j.ActorKind != store.ByMachine || j.Actor != "n2" || j.Action != "join" ||
		!slices.Equal(j.Targets, []string{"node/n2"}) || !j.StartedAt.Equal(at.Time) {
		t.Errorf("join: %+v", j)
	}

	// A machine that is gone has left, once, when it was first seen gone,
	// also when a thousand machines joined after it.
	for i := range 1000 {
		later := at.Add(time.Duration(i+1) * time.Second)
		if _, err := mem.RecordAction(context.Background(), store.Action{Key: fmt.Sprintf("join/x%d", i), ActorKind: store.ByMachine,
			Actor: fmt.Sprintf("x%d", i), Action: "join", Targets: []string{"node/x"}, Outcome: store.Succeeded, StartedAt: later, EndedAt: &later}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.kube.Delete(context.Background(), n2); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.server.recordRuns(context.Background(), map[string]bool{}); err != nil {
			t.Fatal(err)
		}
	}
	leaves, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10, KeyPrefix: "leave/m"})
	if len(leaves) != 1 || leaves[0].Key != "leave/m2" || leaves[0].Actor != "n2" || leaves[0].Action != "leave" ||
		leaves[0].ActorKind != store.ByMachine || !leaves[0].StartedAt.Equal(h.server.now()) {
		t.Errorf("leaves: %+v", leaves)
	}
}

// A username that still owns a personal app, or a personal deploy under
// way, is taken, also when written so that the identity provider would
// trim it to the same name (E-189).
// Nobody has to think of a username: the name of the person makes one.
func TestUsernameFromTheName(t *testing.T) {
	h := newHarness(t)
	for _, c := range [][2]string{
		{"Jürgen Weiß", "juergen"}, {"Juergen Otto", "juergen.otto"}, {"Juergen Otto", "juergen.otto2"}, {"Jo Berg", "jo.berg"}, {"Backup script", "backup"},
	} {
		if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"name": c[0]}); code != 201 || field(body, "username") != c[1] {
			t.Errorf("%s becomes %d %v, want %s", c[0], code, body, c[1])
		}
	}
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"name": "李伟"}); code != 400 || !strings.Contains(fmt.Sprint(body), "needs a name to sign in with") {
		t.Errorf("a name without a letter of a username: %d %v", code, body)
	}
}

func TestCreateUserOwnerName(t *testing.T) {
	deploy := func(name, owner, stage string) *cellv1.Deploy {
		return &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec:   cellv1.DeploySpec{Start: &cellv1.DeployStart{By: owner, Name: "notes-" + owner, Mode: "personal", Owner: owner}},
			Status: cellv1.DeployStatus{Stage: stage}}
	}
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "memo"}, Spec: cellv1.AppSpec{Owner: "ada"}},
		deploy("dep-cy", "cyr", cellv1.DeployBuild), deploy("dep-di", "dia", cellv1.DeployFailed))
	for name, want := range map[string]int{"ada": 409, " ada ": 400, "Ada": 400, "ada\n": 400, "bea": 201, "cyr": 409, "dia": 201} {
		if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": name, "name": "A"}); code != want {
			t.Errorf("username %q: %d %v, want %d", name, code, body, want)
		}
	}
	// A removal under way says when the name is free.
	if err := h.kube.Create(context.Background(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "memo-remove-x"},
		Spec: cellv1.ChangeRequestSpec{App: "memo", Action: "remove", Reason: "r", Risk: "high"}}); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "ada", "name": "A"})
	if m, _ := body.(map[string]any); code != 409 || m["code"] != "name-held" || m["evidence"] != "/v0/changes/memo-remove-x" ||
		m["detail"] != "A new person of the name would own it and its data. Its removal, change memo-remove-x, is under way." {
		t.Errorf("held while its removal runs: %d %v", code, body)
	}
}

// A person's assistant calls everything the contract does not close, as
// the person; the record says it came through the assistant (E-141, E-710).
func TestAssistantCalls(t *testing.T) {
	done := pendingTask("done")
	done.UID = "u-done"
	done.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount}
	h := newHarness(t, installed("notes", "oidc"), done)
	mem := &store.Memory{}
	h.server.Actions = mem
	ts := &store.Memory{}
	h.server.Transcripts = ts
	if err := ts.Append(context.Background(), "u-done", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
		t.Fatal(err)
	}
	// A task the assistant opened or answered is its person's (E-710).
	marked := func(name string) bool {
		t.Helper()
		var task cellv1.Task
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: name}, &task); err != nil {
			t.Fatal(err)
		}
		return task.Annotations[assistantAnnotation] == "true"
	}
	if code, body := h.do("POST", "/v0/tasks/done/reply", "assistant", map[string]any{"text": "And?"}); code != 200 || marked("done") {
		t.Errorf("assistant reply: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/whoami", "assistant", nil); code != 200 || body.(map[string]any)["via"] != "assistant" {
		t.Errorf("assistant whoami: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/apps", "assistant", nil); code != 200 {
		t.Errorf("list apps: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks", "assistant", map[string]any{"kind": "ask", "app": "notes", "input": "why is notes slow?"}); code != 201 || marked(field(body, "name").(string)) {
		t.Errorf("ask: %d %v", code, body)
	}
	for call, want := range map[[2]string]int{{"GET", "/v0/users"}: 200, {"POST", "/v0/apps/notes/restart"}: 202, {"POST", "/v0/changes/x/approve"}: 404,
		// Closed to every AI, and what goes through callOperation alone.
		{"POST", "/v0/speech"}: 403, {"POST", "/v0/users/bea/tokens"}: 403} {
		if code, body := h.do(call[0], call[1], "assistant", nil); code != want {
			t.Errorf("%s %s: %d %v, want %d", call[0], call[1], code, body, want)
		}
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	slices.SortFunc(all, func(a, b store.Action) int { return strings.Compare(a.Action, b.Action) })
	if len(all) != 6 || all[0].Action != "approveChange" || all[1].Action != "createTask" || all[2].Action != "createUserToken" || all[3].Action != "replyTask" || all[4].Action != "restartApp" || all[5].Action != "speak" {
		t.Fatalf("recorded %+v", all)
	}
	for _, a := range all {
		if a.Actor != "admin-user" || a.ActorKind != store.ByPerson || !strings.HasPrefix(a.Detail, "via assistant") {
			t.Errorf("record %+v", a)
		}
	}
}

func (f *fakeIdentity) RegisterAssistant(_ context.Context, clientName string, redirects []string) (string, string, error) {
	if len(redirects) == 0 || slices.ContainsFunc(redirects, func(r string) bool { return strings.Contains(r, "evil") }) {
		return "", "", fmt.Errorf("%w: %v", keycloak.ErrRedirect, redirects)
	}
	return keycloak.AssistantPrefix + "x1", clientName + " on this computer", nil
}

func (f *fakeIdentity) DocumentFetched(_ context.Context, address string) (time.Time, bool, error) {
	_, ok := f.docs[address]
	return time.Time{}, ok, nil
}

func (f *fakeIdentity) EnsureDocument(_ context.Context, d keycloak.Document) error {
	if f.docs == nil {
		f.docs = map[string]keycloak.Document{}
	}
	f.docs[d.URL] = d
	return nil
}

func (f *fakeIdentity) Discovery(context.Context) (map[string]any, error) {
	realm := "https://auth.example.test/realms/cell"
	return map[string]any{"issuer": realm, "authorization_endpoint": realm + "/protocol/openid-connect/auth",
		"token_endpoint": realm + "/protocol/openid-connect/token", "code_challenge_methods_supported": []string{"S256"}}, f.away
}

// Every account has two assistants: its own name's and ChatGPT; and its
// assistant in the cell once it agreed to it.
func (f *fakeIdentity) AssistantsOf(ctx context.Context, ids []string) (out [][]keycloak.Assistant, err error) {
	users, _ := f.ListUsers(ctx)
	for _, id := range ids {
		i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.UID == id })
		as, _ := f.Assistants(ctx, users[i].Username)
		out = append(out, as)
	}
	return out, nil
}

func (f *fakeIdentity) Assistants(_ context.Context, username string) ([]keycloak.Assistant, error) {
	since := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	out := []keycloak.Assistant{
		{ID: keycloak.AssistantPrefix + "a", Name: "ChatGPT", Since: since.Add(time.Hour), LastUsed: &since},
		{ID: keycloak.AssistantPrefix + "b", Name: username + " on this computer", Since: since},
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, who := range f.own {
		if who == username {
			out = append(out, keycloak.Assistant{ID: id, Name: "Your assistant in the cell", Since: since})
		}
	}
	return out, nil
}

func (f *fakeIdentity) OwnAssistant(_ context.Context, clientID, _, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.own == nil {
		f.own = map[string]string{}
	}
	if _, ok := f.own[clientID]; !ok {
		f.own[clientID] = ""
	}
	return nil
}

func (f *fakeIdentity) KeepAssistant(context.Context, string, string) error { return nil }

// RedeemAssistant takes "code-<username>" as that person's consent.
func (f *fakeIdentity) RedeemAssistant(_ context.Context, clientID, code, verifier, _ string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.own[clientID]; !ok || verifier == "" || !strings.HasPrefix(code, "code-") {
		return "", "", fmt.Errorf("%w: client %s", keycloak.ErrNotFound, clientID)
	}
	f.own[clientID] = strings.TrimPrefix(code, "code-")
	return "refresh-" + f.own[clientID], f.own[clientID], nil
}

func (f *fakeIdentity) RemoveOwnAssistant(_ context.Context, clientID string) error {
	if f.slow != nil {
		<-f.slow
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.own, clientID)
	return nil
}

func (f *fakeIdentity) SignOutAssistant(_ context.Context, _, clientID string) error {
	if clientID != keycloak.AssistantPrefix+"a" && clientID != keycloak.AssistantPrefix+"b" {
		return fmt.Errorf("assistant %q: %w", clientID, keycloak.ErrNotFound)
	}
	return nil
}

func (f *fakeIdentity) SignOutAssistants(ctx context.Context, username string) (int, error) {
	as, err := f.Assistants(ctx, username)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signedOut = append(f.signedOut, username)
	return len(as), err
}

func (f *fakeIdentity) PruneAssistants(context.Context, time.Time, []string) (int, error) {
	return 0, nil
}

func (f *fakeIdentity) EndOutsideAssistants(context.Context, time.Time) (int, error) { return 0, nil }

func (f *fakeIdentity) SignedInAssistant(_ context.Context, _, clientID string, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.own[clientID] != "", nil
}

// Anyone signed in sees and ends their own assistants' sign-ins, in the
// console: an assistant cannot sign the person out.
func TestOwnAssistants(t *testing.T) {
	h := newHarness(t)
	mem := &store.Memory{}
	h.server.Actions = mem
	if code, body := h.do("GET", "/v0/me/assistants", "none", nil); code != 200 || len(body.([]any)) != 2 || field(body.([]any)[0], "name") != "ChatGPT" {
		t.Errorf("list: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/me/assistants/"+keycloak.AssistantPrefix+"a", "viewer", nil); code != 204 {
		t.Errorf("sign out one: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/me/assistants/forgejo", "viewer", nil); code != 404 {
		t.Errorf("sign out a client that is no assistant: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/me/assistants", "viewer", nil); code != 200 || field(body, "signedOut") != float64(2) {
		t.Errorf("sign out all: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/me/assistants", "assistant", nil); code != 200 {
		t.Errorf("assistant signs out: %d %v", code, body)
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	if !slices.ContainsFunc(all, func(a store.Action) bool {
		return a.Action == "signOutAssistants" && slices.Equal(a.Targets, []string{"user/viewer-user"}) && a.Outcome == store.Succeeded
	}) || !slices.ContainsFunc(all, func(a store.Action) bool { return a.Action == "signOutAssistant" && a.Outcome == store.Succeeded }) {
		t.Errorf("recorded %+v", all)
	}
}

// An MCP client registers without a token and gets a client of its own
// (RFC 7591); an address the cell refuses answers invalid_redirect_uri.
func TestRegisterAssistant(t *testing.T) {
	h := newHarness(t)
	// With the action log on, as in the cell: no one signed in registers.
	h.server.Actions = &store.Memory{}
	code, body := h.do("POST", RegistrationPath, "", map[string]any{"client_name": "Codex", "redirect_uris": []string{"http://127.0.0.1:1455/auth/callback"}})
	if code != 201 || field(body, "client_id") != keycloak.AssistantPrefix+"x1" || field(body, "client_name") != "Codex on this computer" || field(body, "token_endpoint_auth_method") != "none" {
		t.Errorf("register: %d %v", code, body)
	}
	if code, body := h.do("POST", RegistrationPath, "", map[string]any{"redirect_uris": []string{"http://evil.example/cb"}}); code != 400 || field(body, "error") != "invalid_redirect_uri" {
		t.Errorf("refused address: %d %v", code, body)
	}
	if code, body := h.do("POST", RegistrationPath, "", "not json"); code != 400 || field(body, "error") != "invalid_client_metadata" {
		t.Errorf("no metadata: %d %v", code, body)
	}
}

// A call without a person behind it has no one to record: every changing
// route without a role is unrecorded, or its call would break on the
// missing caller.
func TestOpenRoutesUnrecorded(t *testing.T) {
	for _, rt := range (&Server{}).routes() {
		if op := rt.method + " " + rt.path; rt.role == "" && rt.method != http.MethodGet && !unrecorded[op] {
			t.Errorf("%s has no caller but is not in unrecorded", op)
		}
	}
}

// An action called with no body reads it as {}: its own checks decide. A
// PUT sets what its body says, so an empty one is refused with the fields
// the call takes; a field it does not take is named in plain words.
func TestEmptyBody(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"))
	if code, body := h.do("POST", "/v0/apps/notes/restart", "admin", nil); code != http.StatusAccepted {
		t.Errorf("restart without a body: %d %v", code, body)
	}
	code, body := h.do("PUT", "/v0/apps/notes/access", "admin", nil)
	if m, _ := body.(map[string]any); code != http.StatusBadRequest || m["error"] != "This call needs a JSON body" || m["detail"] != "It takes groups, people and reason." {
		t.Errorf("access without a body: %d %v", code, body)
	}
	code, body = h.do("POST", "/v0/apps/notes/restart", "admin", map[string]any{"reasons": "x"})
	if m, _ := body.(map[string]any); code != http.StatusBadRequest || m["detail"] != `It has the field "reasons", which this call does not take.` {
		t.Errorf("unknown field: %d %v", code, body)
	}
}

// A support account's reads are recorded through statusWriter; its live
// events must still stream instead of failing with "streaming not supported".
func TestRecordedCallsCanStream(t *testing.T) {
	rec := httptest.NewRecorder()
	f, ok := any(&statusWriter{ResponseWriter: rec}).(http.Flusher)
	if !ok {
		t.Fatal("statusWriter hides the Flusher")
	}
	f.Flush()
	if !rec.Flushed {
		t.Fatal("the flush did not reach the connection")
	}
}
