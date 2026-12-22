package api

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An agent leaves a person what only they can do (E-461); a person says it
// is done, the agent goes on, checks it and closes it, or says what is
// missing. Whoever reads them over the API sees the ones that wait.
func TestTodos(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, installed("notes", "oidc"))
	todo := func(title string) map[string]any {
		return map[string]any{"title": title, "why": "The certificate ends on 19 December.", "who": "whoever manages your domain",
			"steps": []any{"Open the DNS settings of example.com", "Add an A record `notes` with `203.0.113.10`"}, "page": "/guide/addresses"}
	}
	task := func() *cellv1.Task {
		t.Helper()
		var x cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &x); err != nil {
			t.Fatal(err)
		}
		return &x
	}
	set := func(change func(*cellv1.TaskStatus)) {
		t.Helper()
		x := task()
		change(&x.Status)
		if err := h.kube.Status().Update(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := h.do("POST", "/v0/todos", "admin", todo("Set the address")); code != 403 {
		t.Errorf("a person leaves a to-do: %d %v", code, body)
	}
	for _, page := range []string{"https://evil.example", "//evil.example", "/agents/x", "/guide/../x", "javascript:x"} {
		bad := todo("Set the address")
		bad["page"] = page
		if code, _ := h.do("POST", "/v0/todos", "agent", bad); code != 400 {
			t.Errorf("page %s: %d", page, code)
		}
	}
	code, body := h.do("POST", "/v0/todos", "agent", todo("Set the address"))
	if code != 201 || field(body, "id") != 1.0 || field(body, "state") != "open" || field(body, "app") != "notes" || field(body, "agent") != "ops" ||
		field(body, "checkAt") != "2026-11-20T12:00:00Z" {
		t.Fatalf("createTodo: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/todos", "agent", todo("set the address")); code != 409 {
		t.Errorf("the same to-do again: %d", code)
	}
	for _, title := range []string{"Second", "Third"} {
		if code, body := h.do("POST", "/v0/todos", "agent", todo(title)); code != 201 {
			t.Fatalf("%s: %d %v", title, code, body)
		}
	}
	if code, _ := h.do("POST", "/v0/todos", "agent", todo("Fourth")); code != 409 {
		t.Errorf("a fourth that waits: %d", code)
	}
	list := func(token, query string) int {
		t.Helper()
		code, body := h.do("GET", "/v0/todos"+query, token, nil)
		if code != 200 {
			t.Fatalf("listTodos as %s: %d %v", token, code, body)
		}
		return len(body.([]any))
	}
	if list("admin", "") != 3 || list("assistant", "?app=notes") != 3 || list("admin", "?app=wiki") != 0 || list("agent", "") != 3 {
		t.Error("the to-dos that wait do not show")
	}
	// An agent sees the to-dos of the tasks it works on, not another's.
	set(func(s *cellv1.TaskStatus) { s.Assignee = "cell-agent-else.else-1" })
	h.agentTask = "more"
	if err := h.kube.Create(ctx, &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "more"}, Spec: task().Spec}); err != nil {
		t.Fatal(err)
	}
	var more cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "more"}, &more); err != nil {
		t.Fatal(err)
	}
	more.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	if err := h.kube.Status().Update(ctx, &more); err != nil {
		t.Fatal(err)
	}
	if n := list("agent", ""); n != 0 {
		t.Errorf("an agent sees %d to-dos of another agent's task", n)
	}
	h.agentTask = agentWork
	set(func(s *cellv1.TaskStatus) { s.Assignee = opsAccount })
	if code, _ := h.do("GET", "/v0/todos", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads to-dos: %d", code)
	}

	// While the agent works, a person's word waits for its next model call;
	// an app does not answer for them.
	answer := func(token, id string, req map[string]any) (int, any) {
		return h.do("POST", "/v0/tasks/"+agentWork+"/todos/"+id+"/answer", token, req)
	}
	if code, _ := answer("app:notes", "1", map[string]any{"outcome": "done"}); code != 403 {
		t.Errorf("an app answers a to-do: %d", code)
	}
	if code, body := answer("admin", "2", map[string]any{"outcome": "declined", "reason": "We leave that provider."}); code != 200 || field(body, "state") != "declined" {
		t.Fatalf("declined: %d %v", code, body)
	}
	if q := task().Status.Queued; len(q) != 1 || !strings.Contains(q[0].Text, "will not do to-do 2: Second.") || !strings.Contains(q[0].Text, "We leave that provider.") {
		t.Errorf("queued: %+v", q)
	}
	if code, _ := answer("admin", "2", map[string]any{"outcome": "done"}); code != 409 {
		t.Errorf("a to-do answered twice: %d", code)
	}
	// Once the agent ended, a person's word wakes the task.
	set(func(s *cellv1.TaskStatus) { s.Phase, s.Queued = cellv1.RunSucceeded, nil })
	if code, body := answer("admin", "1", map[string]any{"outcome": "done"}); code != 200 || field(body, "state") != "done" || field(body, "by") != "admin-user" || field(body, "checkAt") != nil {
		t.Fatalf("done: %d %v", code, body)
	}
	if x := task().Status; x.Phase != cellv1.RunPending || x.Reply == nil || x.Reply.Via != cellv1.ViaPlatform || !strings.Contains(x.Reply.Text, "admin-user says to-do 1 is done: Set the address.") {
		t.Fatalf("the task did not go on: %+v", x)
	}
	set(func(s *cellv1.TaskStatus) { s.Phase = cellv1.RunRunning })
	if code, body := h.do("POST", "/v0/todos/1/check", "agent", map[string]any{"done": false, "note": "The name still has no address."}); code != 200 || field(body, "state") != "open" || field(body, "note") != "The name still has no address." || field(body, "checkAt") == nil {
		t.Fatalf("not done yet: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/todos/1/check", "agent", map[string]any{"done": true, "note": "The name points at the cell."}); code != 200 || field(body, "state") != "closed" || field(body, "checkAt") != nil {
		t.Fatalf("closed: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/todos/9/check", "agent", map[string]any{"done": true, "note": "x"}); code != 404 {
		t.Errorf("a to-do of no one: %d", code)
	}
	if list("admin", "") != 1 || list("admin", "?all=true") != 3 {
		t.Error("ended to-dos show among those that wait")
	}

	// A private task's to-dos are its requester's alone.
	set(func(s *cellv1.TaskStatus) { s.Private = true })
	x := task()
	x.Spec.Requester.ID = "uid-someone"
	if err := h.kube.Update(ctx, x); err != nil {
		t.Fatal(err)
	}
	if n := list("admin", ""); n != 0 {
		t.Errorf("another admin sees %d to-dos of a private task", n)
	}
	if code, _ := answer("admin", "3", map[string]any{"outcome": "done"}); code != 403 {
		t.Errorf("another admin answers a private task's to-do: %d", code)
	}
	x.Spec.Requester.ID = "uid-admin-user"
	if err := h.kube.Update(ctx, x); err != nil {
		t.Fatal(err)
	}
	// Stopping the task takes its to-dos off the list.
	if code, body := h.do("POST", "/v0/tasks/"+agentWork+"/stop", "admin", nil); code != 200 {
		t.Fatalf("stop: %d %v", code, body)
	}
	if n := list("admin", ""); n != 0 {
		t.Errorf("%d to-dos of a stopped task wait", n)
	}
}

// A task marked private keeps the platform's word on what another admin
// decided, and drops that person's own words (E-236).
func TestPrivateTaskDropsReasons(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, installed("notes", "oidc"))
	if code, body := h.do("POST", "/v0/todos", "agent", map[string]any{"title": "Renew the domain", "why": "x", "who": "you", "steps": []any{"Renew it"}}); code != 201 {
		t.Fatalf("createTodo: %d %v", code, body)
	}
	get := func() *cellv1.Task {
		t.Helper()
		var x cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &x); err != nil {
			t.Fatal(err)
		}
		return &x
	}
	x := get()
	x.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "someone", ID: "uid-someone"}
	if err := h.kube.Update(ctx, x); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("POST", "/v0/tasks/"+agentWork+"/todos/1/answer", "admin", map[string]any{"outcome": "done", "reason": "Send the notes to me."}); code != 200 {
		t.Fatalf("answer: %d", code)
	}
	if q := get().Status.Queued; len(q) != 1 || !strings.HasSuffix(q[0].Text, "They say: Send the notes to me.") {
		t.Fatalf("queued: %+v", q)
	}
	if err := h.server.taint(ctx, agentWork); err != nil {
		t.Fatal(err)
	}
	st := get().Status
	if len(st.Queued) != 1 || !strings.Contains(st.Queued[0].Text, "to-do 1 is done") || strings.Contains(st.Queued[0].Text, "Send the notes") || st.Todos[0].Note != "" {
		t.Errorf("after the mark: %+v, note %q", st.Queued, st.Todos[0].Note)
	}
}

// Checks of a to-do nobody answers grow apart and end.
func TestTodoChecksGrowApart(t *testing.T) {
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	d := cellv1.TaskTodo{State: cellv1.TodoOpen, CreatedAt: metav1.NewTime(now)}
	for _, days := range []int{1, 2, 4, 7, 7} {
		if d.CheckNext(now, 0); d.CheckAt == nil || d.CheckAt.Sub(now) != time.Duration(days)*24*time.Hour {
			t.Errorf("after %d checks: %v, want %d days", d.Checks, d.CheckAt, days)
		}
		d.Checks++
	}
	d.Checks = cellv1.MaxTodoChecks
	if d.CheckNext(now, time.Hour); d.CheckAt != nil {
		t.Errorf("check %d at %v", d.Checks+1, d.CheckAt)
	}
}
