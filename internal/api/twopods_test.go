package api

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/store"
)

// pod is another API pod of h's cell (E-620): the same cluster, identity
// and platform database, a process of its own.
func (h *harness) pod() *harness {
	h.t.Helper()
	mem, ok := h.server.Shared.(*store.Memory)
	if !ok {
		// What h kept so far is the database's.
		mem = h.server.shared().(*store.Memory)
		h.server.Shared = mem
		h.t.Cleanup(mem.Hear(h.server.Heard))
	}
	o := h.server
	s := &Server{Kube: o.Kube, Transcripts: o.Transcripts, Public: o.Public, Pods: o.Pods, Identity: o.Identity, Authenticate: o.Authenticate,
		Catalog: o.Catalog, OpenAPI: o.OpenAPI, Resolve: o.Resolve, Now: o.Now, Metrics: o.Metrics, Exchange: o.Exchange, RateLimits: o.RateLimits,
		Shared: mem}
	h.t.Cleanup(mem.Hear(s.Heard))
	p := &harness{t: h.t, kube: h.kube, srv: httptest.NewServer(s.Handler()), router: h.router, server: s, agentTask: h.agentTask, attempt: h.attempt}
	h.t.Cleanup(p.srv.Close)
	return p
}

// Two API pods give the same answers (E-620): what the agent tells one,
// a person following the task on the other sees as it comes; the pages one
// found, the other lets the agent read; and the calls to both count in
// one rate limit.
func TestTwoPods(t *testing.T) {
	h := newHarness(t)
	other := h.pod()
	path := "/v0/tasks/" + agentWork
	stream := other.streamOf("admin", path+"/stream", "RunEvent")
	events := other.streamOf("admin", "/v0/events", "Event")
	if e := next(t, stream); e["type"] != "RUN_STARTED" {
		t.Fatalf("run: %v", e)
	}
	if code, _ := h.do("POST", path+"/progress", "agent", map[string]any{"message": "m1", "text": "Hello"}); code != 204 {
		t.Fatalf("progress: %d", code)
	}
	for _, want := range []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT"} {
		if e := next(t, stream); e["type"] != want || want == "TEXT_MESSAGE_CONTENT" && e["delta"] != "Hello" {
			t.Fatalf("want %s: %v", want, e)
		}
	}
	// A step on one pod frames the call on the other, and the cell's
	// events there say that the task moved.
	if code, _ := h.do("GET", "/v0/apps", "agent", nil); code != 200 {
		t.Fatalf("step: %d", code)
	}
	for _, want := range []string{"STEP_STARTED", "STEP_FINISHED"} {
		if e := next(t, stream); e["type"] != want || e["stepName"] != "GET /v0/apps" {
			t.Fatalf("want %s: %v", want, e)
		}
	}
	for e := next(t, events); e["kind"] != "Task" || e["name"] != agentWork; e = next(t, events) {
	}
	// A reader who comes to the other pod mid-turn gets the turn so far.
	late := other.streamOf("admin", path+"/stream", "RunEvent")
	for _, want := range []string{"RUN_STARTED", "TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT"} {
		if e := next(t, late); e["type"] != want {
			t.Fatalf("late reader, want %s: %v", want, e)
		}
	}

	ctx := context.WithValue(context.Background(), taskKey{}, taskRef{Name: "web", UID: "uid-web"})
	if err := h.server.saw(ctx, "https://example.org/found."); err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{"https://example.org/found": true, "https://example.org/found/": true, "https://example.org/made-up": false} {
		if ok, err := other.server.mayRead(ctx, raw); err != nil || ok != want {
			t.Errorf("may read %s on the other pod: %v %v", raw, ok, err)
		}
	}

	l := limit{"tries", 1, time.Hour, 3}
	for i, s := range []*Server{h.server, other.server, h.server} {
		if wait := s.spend(context.Background(), l, "account a"); wait != 0 {
			t.Fatalf("call %d waits %s", i+1, wait)
		}
	}
	if wait := other.server.spend(context.Background(), l, "account a"); wait < 59*time.Minute {
		t.Errorf("the fourth call of three an hour waits %s", wait)
	}
	if wait := other.server.spend(context.Background(), l, "account b"); wait != 0 {
		t.Errorf("another caller waits %s", wait)
	}

	// The sign-in a person left the agents is the other pod's too.
	h.signIn("uid-admin-user", "r1")
	if got, err := other.server.signIn(context.Background(), "uid-admin-user"); err != nil || got != "r1" {
		t.Errorf("the other pod's sign-in: %q %v", got, err)
	}
}

// A stream shows the turn as it reads it: what came since, a new turn from
// its start, and steps as they start and end.
func TestTurnEvents(t *testing.T) {
	types := func(es []agEvent) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Type+" "+e.Delta+e.StepName)
		}
		return out
	}
	was := store.Turn{Message: "m1", Text: "Hel", Reasoning: "hm", Steps: map[int]string{1: "GET /v0/apps"}}
	for name, c := range map[string]struct {
		now  store.Turn
		want []string
	}{
		"more":     {store.Turn{Message: "m1", Text: "Hello", Reasoning: "hm", Steps: map[int]string{1: "GET /v0/apps"}}, []string{"TEXT_MESSAGE_CONTENT lo"}},
		"answered": {store.Turn{Message: "m1", Text: "Hel", Reasoning: "hm", Steps: map[int]string{2: "GET /v0/tasks"}}, []string{"STEP_FINISHED GET /v0/apps", "STEP_STARTED GET /v0/tasks"}},
		"again": {store.Turn{Message: "m2", Text: "Hi", Steps: map[int]string{1: "GET /v0/apps"}},
			[]string{"REASONING_MESSAGE_END ", "TEXT_MESSAGE_END ", "TEXT_MESSAGE_START ", "TEXT_MESSAGE_CONTENT Hi"}},
		"in the transcript": {store.Turn{Steps: map[int]string{}}, []string{"REASONING_MESSAGE_END ", "TEXT_MESSAGE_END ", "STEP_FINISHED GET /v0/apps"}},
	} {
		if got := types(turnEvents(was, c.now)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
