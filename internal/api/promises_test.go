package api

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An agent's "I'll come back" is a promise with a time (E-555): its person
// sees it and may let the agent off; at its time the platform wakes the
// task with a reply of its own, once the task is free; a task that cannot
// take it misses it, with the reason.
func TestPromises(t *testing.T) {
	ctx := context.Background()
	done := pendingTask("done")
	done.UID = "u-done"
	done.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	before := metav1.NewTime(time.Now().Add(-time.Hour).Truncate(time.Second))
	done.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount, FinishedAt: &before, Result: "All is well.", Answer: &cellv1.TaskAnswer{Summary: "All is well."}}
	stopped := pendingTask("stopped")
	stopped.Status = cellv1.TaskStatus{Phase: cellv1.RunFailed, Assignee: opsAccount, Stopped: &cellv1.TaskStop{By: "admin-user"}}
	h := newHarness(t, done, stopped)
	if code, _ := h.do("GET", "/v0/me/promises", "admin", nil); code != 503 {
		t.Errorf("without a database: %d", code)
	}
	mem := &store.Memory{}
	h.server.Promises = mem
	if err := h.server.Transcripts.Append(ctx, "u-done", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
		t.Fatal(err)
	}
	now := h.server.now()
	promise := func(token string, due time.Time, what string) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/promises", token, map[string]any{"due": due.Format(time.RFC3339), "what": what})
	}
	code, body := promise("agent", now.Add(time.Hour), "  Check whether   notes runs again ")
	if code != 201 || field(body, "person") != "admin-user" || field(body, "what") != "Check whether notes runs again" || field(body, "state") != "open" || field(body, "task") != agentWork {
		t.Fatalf("promise: %d %v", code, body)
	}
	id := field(body, "id").(string)
	for _, c := range []struct {
		token string
		due   time.Time
		what  string
		code  int
	}{
		{"agent", now.Add(-time.Minute), "x", 400},
		{"agent", now.Add(31 * 24 * time.Hour), "x", 400},
		{"agent", now.Add(time.Hour), " ", 400},
		{"admin", now.Add(time.Hour), "x", 403},
	} {
		if code, body := promise(c.token, c.due, c.what); code != c.code {
			t.Errorf("%s %s %q: %d %v, want %d", c.token, c.due, c.what, code, body, c.code)
		}
	}
	if code, body := h.do("GET", "/v0/me/promises", "admin", nil); code != 200 || len(body.([]any)) != 1 {
		t.Errorf("admin's: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/me/promises", "viewer", nil); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("viewer's: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/promises", "admin", nil); code != 200 || len(body.([]any)) != 1 || field(body.([]any)[0], "private") != nil {
		t.Errorf("everyone's: %d %v", code, body)
	}
	// What a private task promised its person, another admin does not read.
	secret := pendingTask("secret")
	secret.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "ben", ID: "uid-ben"}
	secret.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Private: true}
	if err := h.kube.Create(ctx, secret); err != nil {
		t.Fatal(err)
	}
	hidden, err := mem.AddPromise(ctx, store.Promise{Task: "secret", Agent: opsAccount, Person: "ben", PersonID: "uid-ben", What: "Check Ben's salary file", Due: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/promises", "admin", nil); code != 200 || len(body.([]any)) != 2 ||
		field(body.([]any)[1], "what") != "" || field(body.([]any)[1], "private") != true {
		t.Errorf("a private task's: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/me/promises/"+strconv.FormatInt(hidden.ID, 10)+"/release", "admin", nil); code != 200 || field(body, "what") != "" {
		t.Errorf("released by an admin: %d %v", code, body)
	}
	if _, err := mem.EndPromise(ctx, hidden.ID, store.PromiseReleased, store.PromiseOpen, "test", "", nil); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("POST", "/v0/me/promises/"+id+"/release", "viewer", nil); code != 404 {
		t.Errorf("released by someone else: %d", code)
	}
	if code, body := h.do("POST", "/v0/me/promises/"+id+"/release", "admin", nil); code != 200 || field(body, "state") != "released" {
		t.Errorf("released: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/me/promises/"+id+"/release", "admin", nil); code != 409 {
		t.Errorf("released twice: %d", code)
	}
	if code, body := h.do("POST", "/v0/me/promises/"+id+"/restore", "admin", nil); code != 200 || field(body, "state") != "open" {
		t.Errorf("taken back: %d %v", code, body)
	}

	// Due: the finished task wakes, the running one waits, the stopped
	// and the gone ones miss it.
	due := func(task string) store.Promise {
		p, err := mem.AddPromise(ctx, store.Promise{Task: task, Agent: opsAccount, What: "look at " + task, Due: now.Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	ps := []store.Promise{due("done"), due(agentWork), due("stopped"), due("gone")}
	if err := h.server.keepPromises(ctx); err != nil {
		t.Fatal(err)
	}
	var tk cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "done"}, &tk); err != nil {
		t.Fatal(err)
	}
	if r := tk.Status.Reply; tk.Status.Phase != cellv1.RunPending || r == nil || r.By != operator || r.Via != ViaPlatform || !strings.HasPrefix(r.Text, "It is time: look at done (promise ") {
		t.Errorf("woken: %s %+v", tk.Status.Phase, r)
	}
	// It was settled meanwhile (E-945): the conversation stands as before,
	// and nobody gets a mail about nothing.
	if tk.Annotations[newsAnnotation] == "" {
		t.Error("a kept promise is news")
	}
	h.agentTask = ""
	h.server.Now = func() time.Time { return now.Add(time.Minute) }
	if code, body := h.do("POST", "/v0/tasks/done/claim", "agent", nil); code != 200 || field(body, "clock") != nil {
		t.Fatalf("claim: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/done/finish", "agent", map[string]any{"answer": map[string]any{"summary": "Quiet."}}); code != 200 || field(body, "result") != "All is well." || field(body, "answer", "summary") != "All is well." {
		t.Errorf("a quiet end: %d %v", code, body)
	}
	if got := h.taskNow("done"); got.Status.Phase != cellv1.RunSucceeded || !got.Status.FinishedAt.Time.Equal(before.Time) || got.Status.Run() != 1 {
		t.Errorf("after a quiet end: %+v", got.Status)
	}
	h.server.Now = func() time.Time { return now }
	for said, want := range map[string]bool{"quiet": true, "**quiet**": true, "Quiet. The move was stopped.": true, "Quiet hours are set.": false, "The quiet one runs.": false, "": false} {
		if got := endsQuiet(&tk, said) || quietly.MatchString(said); got != want {
			t.Errorf("%q is quiet: %v", said, got)
		}
	}
	if endsQuiet(h.taskNow("stopped"), "quiet") {
		t.Error("quiet ends only what a promise woke")
	}
	all, err := mem.Promises(ctx, store.PromiseFilter{})
	if err != nil {
		t.Fatal(err)
	}
	state := map[int64]store.Promise{}
	for _, p := range all {
		state[p.ID] = p
	}
	if p := state[ps[0].ID]; p.State != store.PromiseKept {
		t.Errorf("done: %+v", p)
	}
	if p := state[ps[1].ID]; p.State != store.PromiseOpen {
		t.Errorf("running: %+v", p)
	}
	if p := state[ps[2].ID]; p.State != store.PromiseMissed || p.Why != "task stopped was stopped" {
		t.Errorf("stopped: %+v", p)
	}
	if p := state[ps[3].ID]; p.State != store.PromiseMissed || p.Why != "task gone is gone" {
		t.Errorf("gone: %+v", p)
	}
}
