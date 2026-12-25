package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Agents record the transcripts of their tasks (E-98): only in a task they
// work on, at positions that make a repeated call harmless, and only items
// of the four kinds. People who may read the task read its transcript, an
// agent only the transcripts of its own tasks.
func TestTranscripts(t *testing.T) {
	running := func(name, uid, assignee string) *cellv1.Task {
		tk := pendingTask(name)
		tk.UID = types.UID(uid)
		tk.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: assignee}
		return tk
	}
	other := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "other", UID: "other-1"},
		Spec: cellv1.AgentSpec{Kinds: []string{"diagnose", "package"}, Apps: []string{"*"}, Tools: []string{"*"}}}
	h := newHarness(t, running("notes-diagnose-1", "u-1", opsAccount), running("notes-diagnose-2", "u-2", "cell-agent-other.other-1"), other)
	h.agentTask = ""
	path := "/v0/tasks/notes-diagnose-1/items"
	msg := func(role, text string) map[string]any {
		return map[string]any{"type": "message", "role": role, "parts": []any{map[string]any{"mediaType": "text/plain", "text": text}}}
	}
	call := map[string]any{"type": "function_call", "callId": "c1", "name": "getApp", "arguments": `{"name":`}
	output := map[string]any{"type": "function_call_output", "callId": "c1", "output": "ok"}

	h.server.Transcripts = nil
	if code, _ := h.do("POST", path, "agent", map[string]any{"from": 0, "items": []any{msg("user", "brief")}}); code != 503 {
		t.Errorf("without a database: %d", code)
	}
	h.server.Transcripts = &store.Memory{}
	for i, tc := range []struct {
		path  string
		from  int
		items []any
		code  int
	}{
		// Arguments the model cut are kept as it sent them.
		{path, 0, []any{msg("user", "brief"), call}, 204},
		{path, 0, []any{msg("user", "brief"), call}, 204},
		{path, 1, []any{msg("assistant", "not kept"), output}, 204},
		{path, 5, []any{msg("assistant", "after a gap")}, 409},
		{path, 3, []any{msg("system", "x")}, 400},
		{path, 3, []any{map[string]any{"type": "message", "role": "user"}}, 400},
		{path, 3, []any{map[string]any{"type": "function_call", "name": "x"}}, 400},
		{path, 3, []any{map[string]any{"type": "reasoning"}}, 400},
		{path, 3, []any{map[string]any{"type": "image"}}, 400},
		{path, 3, []any{map[string]any{"type": "function_call_output", "callId": "c2", "output": strings.Repeat("x", maxItemSize)}}, 400},
		{path, 3, []any{}, 400},
		// Postgres refuses NUL in jsonb; an app's log may hold one.
		{path, 3, []any{map[string]any{"type": "function_call_output", "callId": "c2", "output": "a\x00b"}}, 204},
		{path, maxItems, []any{msg("user", "x")}, 409},
		{"/v0/tasks/notes-diagnose-2/items", 0, []any{msg("user", "brief")}, 409},
	} {
		if code, body := h.do("POST", tc.path, "agent", map[string]any{"from": tc.from, "items": tc.items}); code != tc.code {
			t.Errorf("case %d: %d %v, want %d", i, code, body, tc.code)
		}
	}

	code, body := h.do("GET", path, "admin", nil)
	items, _ := body.([]any)
	if code != 200 || len(items) != 4 || field(items[1], "item", "name") != "getApp" || field(items[2], "item", "output") != "ok" ||
		field(items[2], "seq") != 2.0 || field(items[3], "item", "output") != "a\uFFFDb" {
		t.Errorf("transcript: %d %v", code, body)
	}
	if code, _ := h.do("GET", path, "agent", nil); code != 200 {
		t.Errorf("the agent reads its task's transcript: %d", code)
	}
	if code, body := h.do("GET", "/v0/tasks/notes-diagnose-2/items", "admin", nil); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("empty transcript: %d %v", code, body)
	}
	for _, token := range []string{"viewer", "agent-other"} {
		if code, _ := h.do("GET", path, token, nil); code != 403 {
			t.Errorf("%s reads the transcript: %d", token, code)
		}
	}
}

// A person replies to the agent of a task (E-99): only an admin, only when
// the agent has answered or asked, and only while that agent can take the
// task again; a task without its transcript takes it too. The task is then pending for that agent alone, which may also
// end its next turn with a question.
func TestReply(t *testing.T) {
	task := func(name string, phase cellv1.RunPhase, assignee string) *cellv1.Task {
		tk := pendingTask(name)
		tk.UID = types.UID("u-" + name)
		tk.Status = cellv1.TaskStatus{Phase: phase, Assignee: assignee}
		return tk
	}
	full, sent := task("full", cellv1.RunSucceeded, opsAccount), task("sent", cellv1.RunWaitingForInput, opsAccount)
	sent.Status.Proposal = &cellv1.TaskProposal{Step: 1, Sent: &metav1.Time{Time: time.Now()}}
	tasks := []*cellv1.Task{task("asked", cellv1.RunWaitingForInput, opsAccount), task("done", cellv1.RunSucceeded, opsAccount),
		task("failed", cellv1.RunFailed, opsAccount), task("running", cellv1.RunRunning, opsAccount), task("pending", cellv1.RunPending, ""),
		task("gone", cellv1.RunSucceeded, "cell-agent-gone.gone-1"), task("again", cellv1.RunSucceeded, "cell-agent-ops.ops-0"),
		task("deleting", cellv1.RunSucceeded, "cell-agent-old.old-1"), task("narrow", cellv1.RunSucceeded, "cell-agent-narrow.narrow-1"),
		task("person", cellv1.RunSucceeded, "admin-user"), full, task("empty", cellv1.RunSucceeded, opsAccount), sent}
	objs := []client.Object{
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "old", UID: "old-1", DeletionTimestamp: &metav1.Time{Time: time.Now()}, Finalizers: []string{"x"}},
			Spec: cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"*"}, Tools: []string{"*"}}},
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "narrow", UID: "narrow-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"package"}, Apps: []string{"*"}}},
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "other", UID: "other-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"*"}}},
	}
	for _, tk := range tasks {
		objs = append(objs, tk)
	}
	h := newHarness(t, objs...)
	h.agentTask, h.server.Transcripts = "", nil
	reply := func(name, token, text string) (int, any) {
		h.t.Helper()
		return h.do("POST", "/v0/tasks/"+name+"/reply", token, map[string]any{"text": text})
	}
	if code, _ := reply("asked", "admin", "2.0"); code != 503 {
		t.Errorf("without a database: %d", code)
	}
	ts := &store.Memory{}
	h.server.Transcripts = ts
	brief := []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}
	for _, tk := range tasks {
		if tk.Name != "empty" && tk.Name != "sent" {
			if err := ts.Append(context.Background(), string(tk.UID), 0, brief); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A run that took all its steps does not keep the task from the next (E-245).
	for range maxSteps {
		if _, _, err := ts.AddStep(context.Background(), string(full.UID), store.Step{Run: full.Status.Run(), Call: "GET /v0/apps/notes"}, maxSteps, false); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		task, token, text string
		code              int
	}{
		{"asked", "viewer", "2.0", 403},
		{"asked", "agent", "2.0", 403},
		{"asked", "admin", " ", 400},
		{"asked", "admin", strings.Repeat("x", maxAsk+1), 400},
		{"running", "admin", "And?", 200},
		{"pending", "admin", "And?", 200},
		{"gone", "admin", "And?", 409},
		{"again", "admin", "And?", 409},
		{"deleting", "admin", "And?", 409},
		{"narrow", "admin", "And?", 409},
		{"person", "admin", "And?", 409},
		{"full", "admin", "And?", 200},
		{"empty", "admin", "And?", 200},
		{"sent", "admin", "And?", 409},
		{"missing", "admin", "And?", 404},
		{"done", "admin", "And its port?", 200},
		{"failed", "admin", "Try again.", 200},
		{"asked", "admin", " 2.0 ", 200},
	} {
		if code, body := reply(tc.task, tc.token, tc.text); code != tc.code {
			t.Errorf("reply to %s as %s: %d %v, want %d", tc.task, tc.token, code, body, tc.code)
		}
	}
	// A message while the agent works waits for its next call (E-218).
	if code, body := h.do("GET", "/v0/tasks/running", "admin", nil); code != 200 || field(body, "phase") != "Running" || field(nth(field(body, "queued"), 0), "text") != "And?" {
		t.Errorf("queued: %d %v", code, body)
	}
	code, body := h.do("GET", "/v0/tasks/asked", "admin", nil)
	if code != 200 || field(body, "phase") != "Pending" || field(body, "assignee") != opsAccount || field(body, "finishedAt") != nil ||
		field(body, "reply", "by") != "admin-user" || field(body, "reply", "text") != "2.0" {
		t.Errorf("replied task: %d %v", code, body)
	}

	// Only the task's agent takes the reply; its next turn may ask again.
	if code, body := h.do("POST", "/v0/tasks/asked/claim", "agent-other", nil); code != 409 || !strings.Contains(fmt.Sprint(field(body, "error")), "waits for") {
		t.Errorf("another agent claims the reply: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/asked/claim", "agent", nil); code != 200 || field(body, "phase") != "Running" {
		t.Fatalf("claim the reply: %d %v", code, body)
	}
	h.attempt = "0"
	if code, _ := h.do("POST", "/v0/tasks/asked/finish", "agent", map[string]any{"result": "Which?", "failed": true, "waiting": true}); code != 400 {
		t.Errorf("fail and wait: %d", code)
	}
	if code, body := h.do("POST", "/v0/tasks/asked/finish", "agent", map[string]any{"result": "Which one?", "waiting": true}); code != 200 ||
		field(body, "phase") != "WaitingForInput" || field(body, "result") != "Which one?" {
		t.Errorf("ask again: %d %v", code, body)
	}
}

// An agent narrowed after a reply came for it (E-99): its claim fails the
// task instead of leaving it pending, so the reply waits for nobody and the
// agent goes on with the tasks it takes.
func TestReplyNarrowed(t *testing.T) {
	late := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "late", UID: "late-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"diagnose", "package"}, Apps: []string{"*"}}}
	done := pendingTask("done")
	done.UID = "u-done"
	done.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: "cell-agent-late.late-1"}
	next := pendingTask("next")
	next.Spec.Kind, next.UID = "package", "u-next"
	h := newHarness(t, late, done, next)
	h.agentTask = ""
	ts := &store.Memory{}
	h.server.Transcripts = ts
	if err := ts.Append(context.Background(), "u-done", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/done/reply", "admin", map[string]any{"text": "And?"}); code != 200 {
		t.Fatalf("reply: %d %v", code, body)
	}
	if err := h.kube.Get(context.Background(), client.ObjectKeyFromObject(late), late); err != nil {
		t.Fatal(err)
	}
	late.Spec.Kinds = []string{"package"}
	if err := h.kube.Update(context.Background(), late); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/done/claim", "agent-late", nil); code != 409 {
		t.Errorf("claim the reply after narrowing: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/tasks/done", "admin", nil); code != 200 || field(body, "phase") != "Failed" ||
		!strings.Contains(fmt.Sprint(field(body, "result")), "takes no diagnose task") || field(body, "finishedAt") == nil {
		t.Errorf("the task the agent no longer takes: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/next/claim", "agent-late", nil); code != 200 || field(body, "phase") != "Running" {
		t.Errorf("the agent's next task: %d %v", code, body)
	}
}

// An admin stops a task that waits or runs (E-101): it fails at once with
// who stopped it and without the answer of an earlier run, its agent's
// calls in it are refused from then on, and a reply goes on with it.
func TestStop(t *testing.T) {
	task := func(name string, phase cellv1.RunPhase, assignee string) *cellv1.Task {
		tk := pendingTask(name)
		tk.UID = types.UID("u-" + name)
		tk.Status = cellv1.TaskStatus{Phase: phase, Assignee: assignee}
		return tk
	}
	// A follow-up runs on a task that has an answer already.
	running := task("running", cellv1.RunRunning, opsAccount)
	running.Status.Answer = &cellv1.TaskAnswer{Summary: "Earlier answer."}
	h := newHarness(t, running, task("asked", cellv1.RunWaitingForInput, opsAccount), task("pending", cellv1.RunPending, ""),
		task("fresh", "", ""), task("done", cellv1.RunSucceeded, opsAccount), task("failed", cellv1.RunFailed, opsAccount))
	h.agentTask = "running"
	ts := &store.Memory{}
	h.server.Transcripts = ts
	if err := ts.Append(context.Background(), "u-running", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		task, token string
		code        int
	}{
		{"running", "viewer", 403},
		{"running", "agent", 403},
		{"done", "admin", 409},
		{"failed", "admin", 409},
		{"missing", "admin", 404},
		{"running", "admin", 200},
		{"running", "admin", 409},
		{"asked", "admin", 200},
		{"pending", "admin", 200},
		{"fresh", "admin", 200},
	} {
		if code, body := h.do("POST", "/v0/tasks/"+tc.task+"/stop", tc.token, nil); code != tc.code {
			t.Errorf("stop %s as %s: %d %v, want %d", tc.task, tc.token, code, body, tc.code)
		}
	}
	code, body := h.do("GET", "/v0/tasks/running", "admin", nil)
	if code != 200 || field(body, "phase") != "Failed" || field(body, "stopped", "by") != "admin-user" || field(body, "answer") != nil ||
		field(body, "result") != "Stopped by admin-user." || field(body, "finishedAt") == nil {
		t.Errorf("stopped task: %d %v", code, body)
	}

	// The agent's next calls in the task are refused and leave no step.
	if code, _ := h.do("GET", "/v0/apps", "agent", nil); code != 409 {
		t.Errorf("a call in the stopped task: %d", code)
	}
	if code, _ := h.do("POST", "/v0/tasks/running/items", "agent", map[string]any{"from": 1, "items": []any{map[string]any{"type": "message", "role": "assistant", "parts": []any{map[string]any{"mediaType": "text/plain", "text": "late"}}}}}); code != 409 {
		t.Errorf("a transcript post in the stopped task: %d", code)
	}
	if code, _ := h.do("POST", "/v0/tasks/running/finish", "agent", map[string]any{"result": "Done."}); code != 409 {
		t.Errorf("a finish of the stopped task: %d", code)
	}
	if code, body := h.do("GET", "/v0/tasks/running", "admin", nil); field(body, "phase") != "Failed" || field(body, "stepCount") != float64(0) {
		t.Errorf("after the refused calls: %d %v", code, body)
	}

	// A reply goes on: the task is pending for its agent, no longer stopped.
	if code, body := h.do("POST", "/v0/tasks/running/reply", "admin", map[string]any{"text": "Go on, but only read."}); code != 200 ||
		field(body, "phase") != "Pending" || field(body, "stopped") != nil {
		t.Errorf("reply to the stopped task: %d %v", code, body)
	}
}

// The first claim names its attempt, 0, which the agent sends back.
func TestFirstClaimAttempt(t *testing.T) {
	first := pendingTask("first")
	first.UID = "u-first"
	h := newHarness(t, first)
	h.agentTask = "first"
	h.server.Transcripts = &store.Memory{}
	code, body := h.do("POST", "/v0/tasks/first/claim", "agent", nil)
	if code != 200 || field(body, "attempt") != float64(0) || field(body, "from") != float64(0) {
		t.Fatalf("claim: %d %v", code, body)
	}
	h.attempt = "0"
	post := map[string]any{"from": 0, "items": []any{map[string]any{"type": "message", "role": "user", "parts": []any{map[string]any{"mediaType": "text/plain", "text": "brief"}}}}}
	if code, body := h.do("POST", "/v0/tasks/first/items", "agent", post); code != 204 {
		t.Errorf("post with attempt 0: %d %v", code, body)
	}
}

// Once a restarted agent took a run up again, the calls of the process
// before it are refused: its tool calls, transcript posts and finish
// (E-184).
func TestSuperseded(t *testing.T) {
	running := pendingTask("running")
	running.UID = "u-running"
	running.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, From: new(int32), Attempts: 1}
	h := newHarness(t, running)
	h.agentTask = "running"
	h.server.Transcripts = &store.Memory{}
	post := map[string]any{"from": 0, "items": []any{map[string]any{"type": "message", "role": "user", "parts": []any{map[string]any{"mediaType": "text/plain", "text": "brief"}}}}}
	// A run is taken up again only at the attempt the agent read.
	for _, q := range []string{"", "?resume=0"} {
		if code, body := h.do("POST", "/v0/tasks/running/claim"+q, "agent", nil); code != 409 {
			t.Errorf("claim of the running task with %q: %d %v", q, code, body)
		}
	}
	for _, tc := range []struct {
		attempt, method, path string
		body                  any
		code                  int
	}{
		{"0", "GET", "/v0/apps", nil, 409},
		{"", "GET", "/v0/apps", nil, 409},
		{"0", "POST", "/v0/tasks/running/items", post, 409},
		{"0", "POST", "/v0/tasks/running/finish", map[string]any{"result": "Done."}, 409},
		{"1", "GET", "/v0/apps", nil, 200},
		{"1", "POST", "/v0/tasks/running/items", post, 204},
		{"1", "POST", "/v0/tasks/running/finish", map[string]any{"result": "Done."}, 200},
	} {
		h.attempt = tc.attempt
		if code, body := h.do(tc.method, tc.path, "agent", tc.body); code != tc.code {
			t.Errorf("%s %s with attempt %q: %d %v, want %d", tc.method, tc.path, tc.attempt, code, body, tc.code)
		}
	}
	var got cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "running"}, &got); err != nil {
		t.Fatal(err)
	}
	if steps := h.steps("running"); len(steps) != 1 {
		t.Errorf("steps of the refused calls went in: %v", steps)
	}
	// A follow-up keeps the attempt: the first process stays fenced.
	got.Status.Phase = cellv1.RunPending
	if err := h.kube.Status().Update(context.Background(), &got); err != nil {
		t.Fatal(err)
	}
	h.attempt = ""
	if code, body := h.do("POST", "/v0/tasks/running/claim", "agent", nil); code != 200 || field(body, "attempt") != float64(1) {
		t.Fatalf("follow-up claim: %d %v", code, body)
	}
	h.attempt = "0"
	if code, body := h.do("POST", "/v0/tasks/running/items", "agent", map[string]any{"from": 1, "items": post["items"]}); code != 409 {
		t.Errorf("post of the first process after a follow-up: %d %v", code, body)
	}
}

// A run that gets on is taken up again as often as its agent restarts, one
// that stands still three times (E-890).
func TestStalls(t *testing.T) {
	running := pendingTask("running")
	running.UID = "u-running"
	running.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, From: new(int32), Attempts: 7}
	h := newHarness(t, running)
	h.server.Transcripts = &store.Memory{}
	said := 0
	for i, tc := range []struct{ got, code int }{{1, 200}, {1, 200}, {1, 200}, {1, 200}, {0, 200}, {0, 200}, {0, 409}} {
		attempt := 7 + i
		if tc.got > 0 {
			h.attempt = strconv.Itoa(attempt)
			if code, body := h.do("POST", "/v0/tasks/running/items", "agent", map[string]any{"from": said, "items": []any{map[string]any{"type": "compaction", "text": "So far."}}}); code != 204 {
				t.Fatalf("post %d: %d %v", i, code, body)
			}
			said++
		}
		if code, body := h.do("POST", "/v0/tasks/running/claim?resume="+strconv.Itoa(attempt), "agent", nil); code != tc.code {
			t.Fatalf("restart %d: %d %v, want %d", i, code, body, tc.code)
		}
	}
}

// A run that something stopped which may pass waits and goes on where it was
// (E-1055): longer each time, as long as it got no further, for a day at most,
// and only three times where each try costs. A person's message and a change
// of the models have it try at once; one written meanwhile stays queued.
func TestWaits(t *testing.T) {
	asked, broken := pendingTask("asked"), pendingTask("broken")
	asked.UID, broken.UID = "u-asked", "u-broken"
	asked.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	h := newHarness(t, asked, broken)
	h.agentTask, h.server.Transcripts = "", &store.Memory{}
	now := time.Now().Truncate(time.Second)
	h.server.Now = func() time.Time { return now }
	post := func(path string, body any, want int) any {
		t.Helper()
		code, out := h.do("POST", "/v0/tasks/"+path, "agent", body)
		if code != want {
			t.Fatalf("%s: %d %v, want %d", path, code, out, want)
		}
		return out
	}
	say := func(name string, at int) {
		t.Helper()
		post(name+"/items", map[string]any{"from": at, "items": []any{map[string]any{"type": "compaction", "text": "So far."}}}, 204)
	}
	stop := func(name string, again map[string]any) any {
		t.Helper()
		return post(name+"/finish", map[string]any{"result": "The agent stopped.", "failed": true, "again": again}, 200)
	}
	away := map[string]any{"reason": "away"}
	claimed := post("asked/claim", nil, 200)
	say("asked", 0)
	started := field(claimed, "startedAt")
	for i, minutes := range []int{5, 10, 5, 10, 20, 40, 60, 60} {
		if i == 2 {
			say("asked", 1) // it got on: it counts anew
		}
		body := stop("asked", away)
		until := now.Add(time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339)
		if field(body, "phase") != "Pending" || field(body, "waits", "until") != until || field(body, "result") != "" || field(body, "finishedAt") != nil ||
			!strings.Contains(field(body, "waits", "for").(string), "AI provider") {
			t.Fatalf("try %d: %v, want until %s", i, body, until)
		}
		body = post("asked/claim", nil, 200)
		if field(body, "from") != 0.0 || field(body, "waits") != nil || field(body, "startedAt") != started {
			t.Fatalf("try %d goes on: %v", i, body)
		}
	}
	// The provider's own time counts, an hour at most.
	for after, until := range map[int]time.Duration{1: time.Minute, 600: 10 * time.Minute, 86400: time.Hour} {
		if body := stop("asked", map[string]any{"reason": "busy", "after": after}); field(body, "waits", "until") != now.Add(until).UTC().Format(time.RFC3339) {
			t.Errorf("after %d s: %v", after, field(body, "waits"))
		}
		post("asked/claim", nil, 200)
	}
	// A word of the person: it tries now, and reads it as it goes on.
	stop("asked", away)
	if code, body := h.do("POST", "/v0/tasks/asked/reply", "admin", map[string]any{"text": "Are you there?"}); code != 200 ||
		field(body, "waits", "until") != now.UTC().Format(time.RFC3339) || len(field(body, "queued").([]any)) != 1 {
		t.Errorf("a reply to a waiting task: %d %v", code, body)
	}
	post("asked/claim", nil, 200)
	if body := stop("asked", away); field(body, "phase") != "Pending" || len(field(body, "queued").([]any)) != 1 {
		t.Errorf("stopped again with a message queued: %v", body)
	}
	// So does a change of the models.
	h.server.tryWaiting(context.Background())
	if _, body := h.do("GET", "/v0/tasks/asked", "admin", nil); field(body, "waits", "until") != now.UTC().Format(time.RFC3339) {
		t.Errorf("after a change of the models: %v", field(body, "waits"))
	}
	// Once its time is over and no agent takes it, such as one at its budget, a
	// person reads that it waits for an agent; the agent still goes on.
	now = now.Add(takenWithin + time.Second)
	for who, waits := range map[string]bool{"admin": false, "agent": true} {
		if _, body := h.do("GET", "/v0/tasks/asked", who, nil); field(body, "phase") != "Pending" || (field(body, "waits") != nil) != waits {
			t.Errorf("past its time, to the %s: %v", who, field(body, "waits"))
		}
	}
	post("asked/claim", nil, 200)
	// The cell's own limit is no provider's, and an admin can raise it.
	if body := stop("asked", map[string]any{"reason": "limit", "after": 600}); !strings.Contains(field(body, "waits", "for").(string), "raise it on the AI page") {
		t.Errorf("at the cell's limit: %v", field(body, "waits"))
	}
	post("asked/claim", nil, 200)
	// Three tries that cost are enough, whatever came between.
	for i, reason := range []string{"cut", "away", "cut", "cut", "cut"} {
		body := stop("asked", map[string]any{"reason": reason})
		// The message queued starts the next run then, as after any other end.
		if ended := field(body, "waits") == nil && len(field(body, "queued").([]any)) == 0; ended != (i == 4) {
			t.Fatalf("cut %d: %v", i, body)
		}
		post("asked/claim", nil, 200)
	}
	// A day without getting on ends it; what the platform asked for itself
	// waits on while its problem may be open.
	post("broken/claim", nil, 200)
	say("broken", 0)
	stop("asked", away)
	stop("broken", away)
	now = now.Add(giveUp)
	post("asked/claim", nil, 200)
	post("broken/claim", nil, 200)
	if body := stop("asked", away); field(body, "phase") != "Failed" || field(body, "result") != "The agent stopped." || field(body, "waits") != nil {
		t.Errorf("after a day: %v", body)
	}
	if body := stop("broken", away); field(body, "phase") != "Pending" {
		t.Errorf("a diagnosis after a day: %v", body)
	}
}
