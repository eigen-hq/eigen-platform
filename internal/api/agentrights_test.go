package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/sensor"
)

// rightsHarness has Agent ops working on app notes for an admin, and Agent
// reader, which has two tools, on another task about it.
func rightsHarness(t *testing.T) (h *harness, right func(token string, req map[string]any) (int, any), task func(string) *cellv1.Task) {
	t.Helper()
	reader := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "reader", UID: "reader-1"},
		Spec: cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"*"}, Tools: []string{"getApp", "requestRight"}}}
	reading := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "reading", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "diagnose", App: "notes", Requester: cellv1.Requester{Kind: "Operator", Name: "cell-operator"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: "cell-agent-reader.reader-1"}}
	h = newHarness(t, installed("notes", "oidc"), installed("plain", "none"), installed("other", "none"), reader, reading)
	right = func(token string, req map[string]any) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/rights", token, req)
	}
	task = func(name string) *cellv1.Task {
		t.Helper()
		var x cellv1.Task
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: name}, &x); err != nil {
			t.Fatal(err)
		}
		return &x
	}
	return h, right, task
}

func ask(with string, v any) map[string]any {
	return map[string]any{with: v, "what": "Read what plain says", "why": "Notes gets its data from it."}
}

// A refused call becomes a request, an admin gives exactly that for the
// task, and it ends when it is taken back or the task is over (E-462).
func TestRightForATask(t *testing.T) {
	ctx := context.Background()
	h, right, task := rightsHarness(t)
	answer := func(token, id, what string) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/tasks/"+agentWork+"/rights/"+id, token, map[string]any{"answer": what})
	}
	if code, _ := h.do("GET", "/v0/apps/notes", "agent", nil); code != 200 { // step 1
		t.Fatalf("its own app: %d", code)
	}
	code, body := h.do("GET", "/v0/apps/plain", "agent", nil) // step 2
	if code != 403 || !strings.Contains(fmt.Sprint(field(body, "next")), "requestRight with step 2") {
		t.Fatalf("another app: %d %v", code, body)
	}

	// Only for what was refused, in this run, and only by the agent.
	if code, _ := right("admin", ask("step", 2)); code != 403 {
		t.Errorf("a person asks: %d", code)
	}
	if code, _ := right("agent", ask("step", 1)); code != 409 {
		t.Errorf("a step that was not refused: %d", code)
	}
	if code, _ := right("agent", ask("step", 99)); code != 404 {
		t.Errorf("a step the run does not have: %d", code)
	}
	if code, _ := right("agent", ask("tool", "getApp")); code != 409 {
		t.Errorf("a tool it has: %d", code)
	}
	for _, tool := range []string{"approveChange", "answerRight", "takeRight", "updateAgent"} {
		if code, _ := right("agent", ask("tool", tool)); code != 409 {
			t.Errorf("%s, which needs no right: %d", tool, code)
		}
	}
	code, body = right("agent", ask("step", 2))
	if code != 201 || field(body, "tool") != "getApp" || field(body, "app") != "plain" || field(body, "taskApp") != "notes" || field(body, "agent") != "ops" || field(body, "state") != "open" {
		t.Fatalf("the request: %d %v", code, body)
	}
	if code, _ := right("agent", ask("step", 2)); code != 409 {
		t.Errorf("the same again: %d", code)
	}

	// Only an admin answers.
	for _, who := range []string{"viewer", "auditor", "manager:eng", "agent", "app:notes", "support:ext"} {
		if code, _ := answer(who, "1", "task"); code != 403 {
			t.Errorf("%s gives a right: %d", who, code)
		}
	}
	if code, _ := h.do("GET", "/v0/apps/plain", "agent", nil); code != 403 {
		t.Fatalf("before the answer: %d", code)
	}
	if code, body := answer("admin", "1", "task"); code != 200 || field(body, "state") != "task" || field(body, "by") != "admin-user" {
		t.Fatalf("given: %d %v", code, body)
	}
	if code, _ := answer("admin", "1", "always"); code != 409 {
		t.Errorf("answered twice: %d", code)
	}
	if q := task(agentWork).Status.Queued; len(q) != 1 || !strings.Contains(q[0].Text, "gave you the right to call getApp about app plain, in this task only") || q[0].Via != cellv1.ViaPlatform {
		t.Errorf("the agent did not hear it: %+v", q)
	}

	// It reads that app now, and nothing else changed.
	if code, body := h.do("GET", "/v0/apps/plain", "agent", nil); code != 200 {
		t.Errorf("after the answer: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/changes?app=plain", "agent", nil); code != 200 {
		t.Errorf("its changes: %d", code)
	}
	if code, _ := h.do("PATCH", "/v0/apps/plain", "agent", map[string]any{"patch": map[string]any{"title": "x"}, "reason": "x"}); code != 403 {
		t.Errorf("a right to read changes the app: %d", code)
	}
	if code, _ := h.do("GET", "/v0/apps/other", "agent", nil); code != 403 {
		t.Errorf("a third app: %d", code)
	}
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil || len(ops.Spec.Rights) != 0 {
		t.Errorf("a right for the task is on the agent: %v %+v", err, ops.Spec.Rights)
	}

	// Taken back, its next call is refused, and it does not ask again.
	if code, body := h.do("DELETE", "/v0/tasks/"+agentWork+"/rights/1", "admin", nil); code != 200 || field(body, "state") != "taken" {
		t.Fatalf("taken back: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/apps/plain", "agent", nil); code != 403 {
		t.Errorf("after it was taken back: %d", code)
	}
	if code, _ := right("agent", ask("step", 2)); code != 409 {
		t.Errorf("asks again after it was taken back: %d", code)
	}

	// A no is a no for this task, and the task hears it.
	_, body = h.do("GET", "/v0/apps/other", "agent", nil)
	n, err := refusedStep(body)
	if err != nil {
		t.Fatalf("the refusal names no step: %v", body)
	}
	if code, body := right("agent", ask("step", n)); code != 201 {
		t.Fatalf("another app, step %d: %d %v", n, code, body)
	}
	if code, _ := answer("admin", "2", "no"); code != 200 {
		t.Fatalf("no: %d", code)
	}
	if code, _ := right("agent", ask("step", n)); code != 409 {
		t.Errorf("asks again after a no: %d", code)
	}
	if code, _ := h.do("GET", "/v0/apps/other", "agent", nil); code != 403 {
		t.Errorf("after a no: %d", code)
	}
}

// A right for good stays with the agent, for that tool and app only, and an
// admin takes it back from the agent.
func TestRightForGood(t *testing.T) {
	h, right, task := rightsHarness(t)
	h.agentTask = "reading"
	if code, _ := h.do("POST", "/v0/apps/notes/restart", "agent-reader", map[string]any{"reason": "x"}); code != 403 {
		t.Fatalf("a tool it lacks: %d", code)
	}
	if code, body := right("agent-reader", ask("tool", "restartApp")); code != 201 || field(body, "app") != "notes" {
		t.Fatalf("the request: %d %v", code, body)
	}
	// Once the agent ended, the answer wakes the task.
	x := task("reading")
	x.Status.Phase = cellv1.RunSucceeded
	if err := h.kube.Status().Update(context.Background(), x); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/reading/rights/1", "admin", map[string]any{"answer": "always"}); code != 200 || field(body, "state") != "always" {
		t.Fatalf("for good: %d %v", code, body)
	}
	if x := task("reading").Status; x.Phase != cellv1.RunPending || x.Reply == nil || !strings.Contains(x.Reply.Text, "in every task from now on") {
		t.Fatalf("the task did not go on: %+v", x)
	}
	if code, body := h.do("GET", "/v0/whoami", "agent-reader", nil); code != 200 || field(nth(field(body, "agent", "rights"), 0), "tool") != "restartApp" {
		t.Errorf("whoami: %d %v", code, body)
	}
	// In another task of the agent, the change runs under the usual rules.
	next := task("reading").DeepCopy()
	next.ObjectMeta = metav1.ObjectMeta{Name: "reading-2", Annotations: map[string]string{assistantAnnotation: "false"}}
	next.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: "cell-agent-reader.reader-1"}
	if err := h.kube.Create(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Status().Update(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "reading-2"
	if code, body := h.do("POST", "/v0/apps/notes/restart", "agent-reader", map[string]any{"reason": "x"}); code != 202 || field(body, "requester", "kind") != "Agent" {
		t.Errorf("with the right: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/apps/plain/restart", "agent-reader", map[string]any{"reason": "x"}); code != 403 {
		t.Errorf("another app with the right: %d", code)
	}
	if code, _ := h.do("GET", "/v0/apps/notes/logs", "agent-reader", nil); code != 403 {
		t.Errorf("a reading tool it lacks: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/agents/reader/rights/restartApp?app=plain", "admin", nil); code != 404 {
		t.Errorf("a right it does not have: %d", code)
	}
	for _, who := range []string{"viewer", "agent-reader"} {
		if code, _ := h.do("DELETE", "/v0/agents/reader/rights/restartApp?app=notes", who, nil); code != 403 {
			t.Errorf("%s takes a right back: %d", who, code)
		}
	}
	if code, body := h.do("DELETE", "/v0/agents/reader/rights/restartApp?app=notes", "admin", nil); code != 200 || field(body, "rights") != nil {
		t.Fatalf("taken back: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/apps/notes/restart", "agent-reader", map[string]any{"reason": "x"}); code != 403 {
		t.Errorf("after it was taken back: %d", code)
	}
}

// No right gives an agent more than the person who gave it the task may
// do, lets out what only one person reads, or goes to a child task.
func TestRightsNobodyCanGive(t *testing.T) {
	ctx := context.Background()
	h, right, task := rightsHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	id.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true, Groups: []string{GroupViewers}}
	set := func(name string, change func(*cellv1.Task)) {
		t.Helper()
		x := task(name)
		change(x)
		st := x.Status
		if err := h.kube.Update(ctx, x); err != nil {
			t.Fatal(err)
		}
		x.Status = st
		if err := h.kube.Status().Update(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	h.agentTask = "reading"
	set("reading", func(x *cellv1.Task) {
		x.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "viewer-user", ID: "uid-viewer-user"}
	})
	if code, body := right("agent-reader", ask("tool", "restartApp")); code != 403 || !strings.Contains(field(body, "error").(string), "viewer-user") {
		t.Errorf("more than the person may do: %d %v", code, body)
	}
	// Nor does a right given before help once the person lost the role.
	set("reading", func(x *cellv1.Task) {
		x.Status.Rights = []cellv1.TaskRight{{ID: 1, Right: cellv1.Right{Tool: "restartApp", App: "notes"}, What: "x", Why: "x", State: cellv1.RightTask, AskedAt: metav1.Now()}}
	})
	if code, body := h.do("POST", "/v0/apps/notes/restart", "agent-reader", map[string]any{"reason": "x"}); code != 403 || !strings.Contains(field(body, "error").(string), "viewer-user") {
		t.Errorf("a right past the person's role: %d %v", code, body)
	}

	set("reading", func(x *cellv1.Task) {
		x.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
		x.Status.Private, x.Status.Rights = true, nil
	})
	for _, tool := range []string{"createNote", "readWebPage", "callMCPTool"} {
		if code, _ := right("agent-reader", ask("tool", tool)); code != 403 {
			t.Errorf("%s in a private task: %d", tool, code)
		}
	}
	set("reading", func(x *cellv1.Task) { x.Status.Private = false })
	if code, body := right("agent-reader", ask("tool", "webSearch")); code != 409 || !strings.Contains(fmt.Sprint(body), "may not go online") {
		t.Errorf("the web while it is off: %d %v", code, body)
	}
	set("reading", func(x *cellv1.Task) { x.Spec.Parent, x.Spec.Ancestors = agentWork, []string{"ops"} })
	if code, _ := right("agent-reader", ask("tool", "restartApp")); code != 409 {
		t.Errorf("a task another agent asked for: %d", code)
	}
	// Nor does the child reach what it was given for good: the agent above
	// it would read it there.
	var reader cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "reader"}, &reader); err != nil {
		t.Fatal(err)
	}
	reader.Spec.Rights = []cellv1.AgentRight{{Right: cellv1.Right{Tool: "getApp", App: "plain"}, By: "admin-user", At: metav1.Now()}}
	if err := h.kube.Update(ctx, &reader); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("GET", "/v0/apps/plain", "agent-reader", nil); code != 403 {
		t.Errorf("a child task uses a right for good: %d", code)
	}
	set("reading", func(x *cellv1.Task) { x.Spec.Parent, x.Spec.Ancestors = "", nil })
	if code, _ := h.do("GET", "/v0/apps/plain", "agent-reader", nil); code != 200 {
		t.Errorf("a right for good in a task of its own: %d", code)
	}

	// A right that would open nothing is not asked for.
	set("reading", func(x *cellv1.Task) { x.Spec.App = "" })
	if code, _ := right("agent-reader", ask("tool", "restartApp")); code != 409 {
		t.Errorf("a tool of one app in a task about the cell: %d", code)
	}
	h.agentTask = agentWork
	_, body := h.do("POST", "/v0/apps/plain/copy", "agent", map[string]any{})
	step, err := refusedStep(body)
	if err != nil {
		t.Fatalf("the refusal names no step: %v", body)
	}
	if code, _ := right("agent", ask("step", step)); code != 409 {
		t.Errorf("a copy of another app: %d", code)
	}
}

// A right for the task ends with it: stopped, failed, or answered with
// nothing left that brings it back.
func TestRightsEndWithTheTask(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		end  func(h *harness) int
		want []string
	}{
		"stopped": {end: func(h *harness) int { code, _ := h.do("POST", "/v0/tasks/reading/stop", "admin", nil); return code }, want: []string{cellv1.RightEnded, cellv1.RightEnded}},
		"failed": {end: func(h *harness) int {
			code, _ := h.do("POST", "/v0/tasks/reading/finish", "agent-reader", map[string]any{"result": "x", "failed": true})
			return code
		}, want: []string{cellv1.RightEnded, cellv1.RightOpen}},
		"answered, a request waits": {end: func(h *harness) int {
			code, _ := h.do("POST", "/v0/tasks/reading/finish", "agent-reader", map[string]any{"result": "x"})
			return code
		}, want: []string{cellv1.RightTask, cellv1.RightOpen}},
	} {
		h, _, task := rightsHarness(t)
		h.agentTask = "reading"
		x := task("reading")
		x.Status.Rights = []cellv1.TaskRight{
			{ID: 1, Right: cellv1.Right{Tool: "restartApp", App: "notes"}, What: "x", Why: "x", State: cellv1.RightTask, AskedAt: metav1.Now()},
			{ID: 2, Right: cellv1.Right{Tool: "appLogs", App: "notes"}, What: "x", Why: "x", State: cellv1.RightOpen, AskedAt: metav1.Now()}}
		if err := h.kube.Status().Update(ctx, x); err != nil {
			t.Fatal(err)
		}
		if code := c.end(h); code != 200 {
			t.Fatalf("%s: %d", name, code)
		}
		var got []string
		for _, r := range task("reading").Status.Rights {
			got = append(got, r.State)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}

	h, _, task := rightsHarness(t)
	h.agentTask = "reading"
	x := task("reading")
	x.Status.Rights = []cellv1.TaskRight{{ID: 1, Right: cellv1.Right{Tool: "restartApp", App: "notes"}, What: "x", Why: "x", State: cellv1.RightTask, AskedAt: metav1.Now()}}
	if err := h.kube.Status().Update(ctx, x); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/reading/finish", "agent-reader", map[string]any{"result": "x"}); code != 200 || field(nth(field(body, "rights"), 0), "state") != "ended" {
		t.Errorf("answered: %d %v", code, body)
	}

	// One kept for a to-do ends once the to-do closed without the agent and
	// a person starts anew.
	h, _, task = rightsHarness(t)
	h.agentTask = "reading"
	x = task("reading")
	x.Status.Phase = cellv1.RunSucceeded
	x.Status.Rights = []cellv1.TaskRight{{ID: 1, Right: cellv1.Right{Tool: "restartApp", App: "notes"}, What: "x", Why: "x", State: cellv1.RightTask, AskedAt: metav1.Now()}}
	x.Status.Todos = []cellv1.TaskTodo{{ID: 1, Title: "x", Why: "x", Who: "x", Steps: []string{"x"}, State: cellv1.TodoClosed}}
	if err := h.kube.Status().Update(ctx, x); err != nil {
		t.Fatal(err)
	}
	if err := h.server.Transcripts.Append(ctx, string(x.UID), 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"assistant"}`)}); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/reading/reply", "admin", map[string]any{"text": "And now?"}); code != 200 || field(nth(field(body, "rights"), 0), "state") != "ended" {
		t.Errorf("a person goes on later: %d %v", code, body)
	}
}

// refusedStep is the step a refusal's next step asks the right for.
func refusedStep(body any) (int, error) {
	text, _ := field(nth(field(body, "next"), 0), "text").(string)
	return strconv.Atoi(strings.TrimSuffix(text[strings.LastIndex(text, " ")+1:], "."))
}

// What the agent reads through callOperation it reads as an admin, and still
// of its task's app only: another app's command lines and files stay out. Its
// app's copy it reads, as with its own tools (E-319).
func TestOneAppThroughCallOperation(t *testing.T) {
	alert := func(app string) *cellv1.Alert {
		return &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: app + "-shell", Labels: map[string]string{cellv1.LabelApp: app}},
			Spec: cellv1.AlertSpec{App: app, Rule: sensor.RuleShell, Command: "sh -c " + app}}
	}
	night := func(app string) *cellv1.Backup {
		at := metav1.Now()
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: app + "-1"}, Spec: cellv1.BackupSpec{App: app},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &at, VolumesSnapshot: "a", Claims: []string{"data"}}}
	}
	h := newHarness(t, installed("notes", "oidc"), installed("notes-copy", "none"), installed("other", "none"),
		alert("notes"), alert("notes-copy"), alert("other"), night("notes"), night("other"))
	call := func(op string, req map[string]any) (int, string) {
		t.Helper()
		code, body := h.do("POST", "/v0/operations/"+op, "agent", req)
		return code, fmt.Sprint(body)
	}
	if code, body := call("listAlerts", map[string]any{}); code != 200 || !strings.Contains(body, "sh -c notes") || strings.Contains(body, "sh -c other") {
		t.Errorf("the alerts: %d %s", code, body)
	}
	if code, body := call("listAlerts", map[string]any{"query": map[string]any{"app": "notes-copy"}}); code != 200 || !strings.Contains(body, "sh -c notes-copy") {
		t.Errorf("the copy's alerts: %d %s", code, body)
	}
	if code, body := call("getBackupChanges", map[string]any{"path": map[string]any{"name": "notes-1"}}); code != 200 {
		t.Errorf("what changed in its files: %d %s", code, body)
	}
	if code, body := call("getBackupChanges", map[string]any{"path": map[string]any{"name": "other-1"}}); code != 403 {
		t.Errorf("what changed in another app's files: %d %s", code, body)
	}
	if code, body := call("getUpdateNotes", map[string]any{"path": map[string]any{"name": "other"}, "query": map[string]any{"version": "2"}}); code != 403 {
		t.Errorf("another app's update: %d %s", code, body)
	}
	// A person reads the whole cell.
	if code, body := h.do("GET", "/v0/alerts", "admin", nil); code != 200 || !strings.Contains(fmt.Sprint(body), "sh -c other") {
		t.Errorf("an admin's alerts: %d %v", code, body)
	}
}
