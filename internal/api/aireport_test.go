package api

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The report counts the tasks of its days by how they ended (E-772): a
// child's cost goes with the task that asked for it, a rating down makes a
// finished task one that did not help, and what a private task said stays
// with its requester.
func TestAIReport(t *testing.T) {
	now := time.Now()
	task := func(name, kind, app string, phase cellv1.RunPhase, ago time.Duration, set ...func(*cellv1.Task)) *cellv1.Task {
		tk := pendingTask(name)
		tk.UID = types.UID("u-" + name)
		tk.CreationTimestamp = metav1.NewTime(now.Add(-ago))
		tk.Spec.Kind, tk.Spec.App = kind, app
		start, end := metav1.NewTime(now.Add(-ago)), metav1.NewTime(now.Add(-ago+time.Minute))
		tk.Status = cellv1.TaskStatus{Phase: phase, Assignee: opsAccount, StartedAt: &start, Result: "result of " + name}
		if phase.Ended() {
			tk.Status.FinishedAt = &end
		}
		for _, f := range set {
			f(tk)
		}
		return tk
	}
	objs := []client.Object{
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget},
			Data: map[string]string{cell.BudgetKey: `{"currency":"EUR","prices":{"m":{"input":1,"output":10}}}`}},
		task("good", "ask", "", cellv1.RunSucceeded, 5*time.Hour),
		task("wrong", "ask", "", cellv1.RunSucceeded, 4*time.Hour),
		task("open", "ask", "", cellv1.RunRunning, time.Hour),
		task("broke", "diagnose", "notes", cellv1.RunFailed, 3*time.Hour),
		task("halted", "diagnose", "notes", cellv1.RunFailed, 3*time.Hour, func(t *cellv1.Task) { t.Status.Stopped = &cellv1.TaskStop{By: "ann"} }),
		task("child", "diagnose", "notes", cellv1.RunFailed, 2*time.Hour, func(t *cellv1.Task) { t.Spec.Parent = "good" }),
		task("old", "ask", "", cellv1.RunSucceeded, 40*24*time.Hour),
	}
	h := newHarness(t, objs...)
	h.agentTask = ""
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Usage = mem, mem
	h.server.Now = time.Now
	ctx := context.Background()
	for _, u := range []store.Usage{
		{Task: "u-good", Model: "m", Tokens: store.Tokens{Input: 1e6}}, {Task: "u-child", Model: "m", Tokens: store.Tokens{Input: 1e6, Output: 1e5}},
		{Task: "u-wrong", Model: "free"}, {Task: "u-old", Model: "m", Tokens: store.Tokens{Input: 1e6}}, {Task: "u-gone", Model: "m", Tokens: store.Tokens{Input: 1e6}},
	} {
		if err := mem.RecordUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []store.Rating{{Task: "u-good", Seq: 1, PersonID: "a", Up: true}, {Task: "u-wrong", Seq: 1, PersonID: "a", Comment: "not my question"}} {
		if err := mem.Rate(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	code, body := h.do("GET", "/v0/ai/report", "admin", nil)
	if code != 200 {
		t.Fatalf("report: %d %v", code, body)
	}
	pick := func(v any) string {
		return fmt.Sprint(field(v, "tasks"), field(v, "helped"), field(v, "failed"), field(v, "stopped"), field(v, "open"), field(v, "up"), field(v, "down"), field(v, "spent"), field(v, "seconds"))
	}
	if got := pick(body); got != "5 1 1 1 1 1 1 3 60" {
		t.Errorf("all: %s", got)
	}
	ps := field(body, "purposes").([]any)
	if len(ps) != 2 || field(ps[0], "kind") != "ask" || pick(ps[0]) != "3 1 0 0 1 1 1 3 60" || pick(ps[1]) != "2 0 1 1 0 0 0 0 60" {
		t.Errorf("purposes: %v", ps)
	}
	if got := fmt.Sprint(field(body, "unpriced"), field(body, "currency")); got != "[free]EUR" {
		t.Errorf("prices: %s", got)
	}
	missed := func(body any) (out []string) {
		if field(body, "missed") == nil {
			t.Fatalf("no report: %v", body)
		}
		for _, m := range field(body, "missed").([]any) {
			out = append(out, fmt.Sprint(field(m, "task"), " ", field(m, "why"), " ", field(m, "said")))
		}
		return out
	}
	if got := fmt.Sprintf("%q", missed(body)); got != `["broke failed result of broke" "wrong down not my question"]` {
		t.Errorf("missed: %s", got)
	}
	for q, want := range map[string]int{"?days=0": 400, "?days=91": 400, "?days=x": 400, "?days=90": 200} {
		if code, _ := h.do("GET", "/v0/ai/report"+q, "admin", nil); code != want {
			t.Errorf("%s: %d, want %d", q, code, want)
		}
	}
	if code, _ := h.do("GET", "/v0/ai/report", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads the report: %d", code)
	}
	// An agent working on an app reads that app's work, and no other agent's words.
	h.agentTask = agentWork
	if _, body := h.do("GET", "/v0/ai/report", "agent", nil); fmt.Sprintf("%q", missed(body)) != `["broke failed "]` {
		t.Errorf("an agent's report: %v", body)
	}
}

// A list of what did not help is read by people: what a program said stays
// in the task, and a sentence stands for it (E-776).
func TestInWords(t *testing.T) {
	for result, want := range map[string]string{
		"The agent stopped: the model did not answer. Reply to let it try again. Details: HTTP 502: bad": "The agent stopped: the model did not answer. Reply to let it try again.",
		`models: GET /v0/models?task=x: HTTP 403: {"error":"task x","code":"forbidden"}`:                 "It stopped over a technical problem. Open it to see which.",
		"transcript: empty, nothing to go on from; ask again":                                            "It stopped over a technical problem. Open it to see which.",
		"I could not find the invoice you mean.":                                                         "I could not find the invoice you mean.",
		"":                                                                                               "",
	} {
		if got := inWords(result); got != want {
			t.Errorf("%q: %q", result, got)
		}
	}
}

// What the provider read from its cache and put there costs what the list
// says, not the full input price (E-773, E-1350).
func TestCostOfCachedTokens(t *testing.T) {
	b := Budget{Prices: map[string]Price{"claude-sonnet-5-5": {Input: 2, Output: 10}, "own-model": {Input: 2, Output: 10}}}
	for model, want := range map[string]float64{"claude-sonnet-5-5": 0.1*2 + 0.1*2.5 + 0.8*0.1 + 1, "own-model": 0.9*2 + 0.1*2.5 + 1} {
		p, ok := b.price(model)
		if got := p.cost(usedTokens(1e6, 8e5, 1e5, 1e5)); !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("%s: %v, want %v", model, got, want)
		}
	}
}

// Three days of the test cell, and what Anthropic billed for them: the
// count was 40 percent above it before E-1350. What the apps read from the
// cache on these days is taken from the gateway's sums since the 25th.
func TestCostIsTheProvidersBill(t *testing.T) {
	apps := func(in, out int64) store.Tokens { return usedTokens(in, in*812/1000, in*165/1000, out) }
	b := Budget{Currency: "USD", Prices: map[string]Price{"claude-sonnet-5-5": {Input: 2, Output: 10}, "claude-haiku-5-5": {Input: 0.1, Output: 0.5}}}
	for _, d := range []struct {
		day         string
		agents      store.Tokens // with a quarter of what was written in Input, as then
		sonnet      store.Tokens
		haiku       store.Tokens
		opus, newer store.Tokens
		billed      float64
	}{
		{day: "24", agents: usedTokens(19646212, 14366482, 0, 145224), sonnet: apps(5823858, 56885), haiku: apps(2192, 241), billed: 17.90},
		{day: "25", agents: usedTokens(10118704, 6924156, 0, 79021), sonnet: apps(2893303, 41459), haiku: apps(147642, 31289),
			opus: usedTokens(197209, 85895, 0, 2573), newer: usedTokens(136561, 45786, 0, 3006), billed: 10},
		{day: "26", agents: usedTokens(5038932, 3317574, 0, 44070), sonnet: apps(1876588, 23790), haiku: apps(27130, 7943), billed: 5.46},
	} {
		got := 0.0
		for model, used := range map[string][]store.Tokens{"claude-sonnet-5-5": {d.agents, d.sonnet}, "claude-haiku-5-5": {d.haiku}, "claude-opus-5-6": {d.opus}, "claude-sonnet-5-6": {d.newer}} {
			p, known := b.counts(model, "")
			if !known {
				t.Errorf("no price for %s", model)
			}
			for _, u := range used {
				got += p.cost(u)
			}
		}
		if math.Abs(got-d.billed) > 0.08*d.billed {
			t.Errorf("December %s: %.2f $, billed %.2f $", d.day, got, d.billed)
		}
	}
}
