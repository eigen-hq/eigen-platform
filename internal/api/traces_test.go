package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An app that asks for them gets each ended answer once, as OTLP with its
// key (E-774): the answer, its model calls and its tool calls. A private
// task says nothing of what was said, and one the app refuses holds up none
// after it.
func TestSendTraces(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	at := func(ago time.Duration) *metav1.Time { m := metav1.NewTime(now.Add(-ago)); return &m }
	task := func(name string, ago time.Duration) *cellv1.Task {
		tk := pendingTask(name)
		tk.UID = types.UID("u-" + name)
		tk.CreationTimestamp = *at(ago)
		tk.Spec.Kind, tk.Spec.Input = "ask", "secret question of "+name
		tk.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "ann"}
		tk.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount, Result: "secret answer", StartedAt: at(ago), FinishedAt: at(ago - 10*time.Minute)}
		return tk
	}
	app := func(name string, tr *cellv1.Traces) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID("u-" + name)},
			Spec:   cellv1.AppSpec{Version: "1", Needs: cellv1.Needs{Traces: tr}, Access: cellv1.Access{Subdomain: name, Port: 80}},
			Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	}
	private := task("private", 3*time.Hour)
	private.Status.Private = true
	open := task("open", time.Hour)
	open.Status.Phase, open.Status.FinishedAt = cellv1.RunRunning, nil
	failed := task("failed", 2*time.Hour)
	failed.Status.Phase, failed.Status.Result = cellv1.RunFailed, "no model"
	// Two runs: a reply began the second.
	twice := task("twice", 5*time.Hour)
	twice.Status.Runs = []cellv1.TaskRun{{Number: 1, Phase: cellv1.RunSucceeded, FinishedAt: at(5*time.Hour - 5*time.Minute), Result: "first answer"}}
	h := newHarness(t, twice, private, failed, open, task("old", 40*24*time.Hour),
		app("watch", &cellv1.Traces{Path: "/otlp/v1/traces", User: "pk-cell"}), app("plain", nil),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-watch", Name: cell.AppTracesSecret}, Data: map[string][]byte{cell.AppTracesKey: []byte("sk-1")}})
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Usage, h.server.Traces, h.server.Now = mem, mem, mem, func() time.Time { return now }

	var got []*tracepb.TracesData
	answer := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, key, _ := r.BasicAuth()
		raw, err := io.ReadAll(r.Body)
		var d tracepb.TracesData
		if r.URL.Path != "/otlp/v1/traces" || user != "pk-cell" || key != "sk-1" || r.Header.Get("Content-Type") != "application/x-protobuf" || err != nil || proto.Unmarshal(raw, &d) != nil {
			t.Errorf("%s %s as %s %s", r.Method, r.URL, user, key)
		}
		if answer == http.StatusOK {
			got = append(got, &d)
		}
		w.WriteHeader(answer)
	}))
	defer srv.Close()
	h.server.Apps = srv.URL
	ctx := context.Background()

	// An app that is down gets them later.
	answer = http.StatusServiceUnavailable
	if err := h.server.sendTraces(ctx); err != nil || len(got) != 0 {
		t.Fatalf("%v, %d traces", err, len(got))
	}
	if sent, _ := mem.TracesSent(ctx, "u-watch"); len(sent) != 0 {
		t.Errorf("kept as sent: %v", sent)
	}
	answer = http.StatusOK
	now = now.Add(time.Minute)
	for range 2 {
		if err := h.server.sendTraces(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 4 {
		t.Fatalf("%d traces, want each ended answer of the last 30 days once", len(got))
	}
	spans := func(d *tracepb.TracesData) []*tracepb.Span { return d.ResourceSpans[0].ScopeSpans[0].Spans }
	value := func(s *tracepb.Span, key string) string {
		i := slices.IndexFunc(s.Attributes, func(kv *commonpb.KeyValue) bool { return kv.Key == key })
		if i < 0 {
			return ""
		}
		return s.Attributes[i].Value.GetStringValue()
	}
	first, second := spans(got[0])[0], spans(got[1])[0]
	if first.Name != "invoke_agent ops" || !strings.Contains(value(first, "gen_ai.output.messages"), "first answer") || !strings.Contains(value(second, "gen_ai.output.messages"), "secret answer") ||
		string(first.TraceId) == string(second.TraceId) || value(first, "gen_ai.conversation.id") != "twice" || value(second, "session.id") != "twice" || value(first, "user.id") != "ann" {
		t.Errorf("two answers of one conversation: %v\n%v", first, second)
	}
	if raw, _ := proto.Marshal(got[2]); strings.Contains(string(raw), "secret") {
		t.Errorf("a private task's words left it: %v", got[2])
	}
	if s := spans(got[3])[0]; s.Status.GetCode() != tracepb.Status_STATUS_CODE_ERROR || s.Status.Message != "no model" {
		t.Errorf("a failed answer: %v", s)
	}

	// One it refuses for good is left out, the next one goes.
	for _, name := range []string{"n1", "n2"} {
		if err := h.kube.(client.Client).Create(ctx, task(name, 30*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	answer = http.StatusBadRequest
	if err := h.server.sendTraces(ctx); err != nil {
		t.Fatal(err)
	}
	if sent, _ := mem.TracesSent(ctx, "u-watch"); len(sent) != 6 {
		t.Errorf("%d sent or left out, want 6", len(sent))
	}
}

// The trace of an answer holds its model calls, each with what was new to
// the model and what it said, and its tool calls with their results.
func TestSpans(t *testing.T) {
	begin := time.Now().Add(-time.Hour)
	mem := &store.Memory{}
	ctx := context.Background()
	add := func(from int, items ...string) {
		t.Helper()
		var raw []json.RawMessage
		for _, i := range items {
			raw = append(raw, json.RawMessage(i))
		}
		if err := mem.Append(ctx, "u", from, raw); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	add(0, `{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"Is the wiki up?"}]}`)
	if err := mem.RecordUsage(ctx, store.Usage{Task: "u", Seq: 1, Call: "a", Agent: "ops", Model: "m", Tokens: store.Tokens{Input: 100, Cached: 80, Output: 5}}); err != nil {
		t.Fatal(err)
	}
	add(1, `{"type":"reasoning","text":"look"}`, `{"type":"function_call","callId":"c1","name":"getApp","arguments":"{\"name\":\"wiki\"}"}`)
	add(3, `{"type":"function_call_output","callId":"c1","output":"Ready"}`)
	if err := mem.RecordUsage(ctx, store.Usage{Task: "u", Seq: 4, Call: "b", Agent: "ops", Model: "m", Tokens: store.Tokens{Input: 120, Output: 3}}); err != nil {
		t.Fatal(err)
	}
	add(4, `{"type":"message","role":"assistant","parts":[{"mediaType":"text/plain","text":"Yes."}]}`)

	tk := pendingTask("t")
	tk.UID, tk.CreationTimestamp = "u", metav1.NewTime(begin)
	end := metav1.NewTime(time.Now())
	tk.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount, Result: "Yes.", FinishedAt: &end}
	s := &Server{Transcripts: mem, Traces: mem}
	d, err := s.spansOf(ctx, endedRuns(tk)[0])
	if err != nil {
		t.Fatal(err)
	}
	spans := d.ResourceSpans[0].ScopeSpans[0].Spans
	var names []string
	for _, sp := range spans {
		names = append(names, sp.Name)
		if sp.EndTimeUnixNano < sp.StartTimeUnixNano || len(sp.SpanId) != 8 || len(sp.TraceId) != 16 {
			t.Errorf("%v", sp)
		}
	}
	if want := []string{"invoke_agent ops", "chat m", "chat m", "execute_tool getApp"}; !slices.Equal(names, want) {
		t.Fatalf("spans %q, want %q", names, want)
	}
	attrs := func(sp *tracepb.Span) string {
		var b strings.Builder
		for _, kv := range sp.Attributes {
			b.WriteString(kv.Key + "=" + kv.Value.GetStringValue() + "\n")
		}
		return b.String()
	}
	for i, want := range [][]string{
		{`gen_ai.input.messages=[{"role":"user","parts":[{"type":"text","content":"Is the wiki up?"}]}]`, `"content":"Yes."`},
		{`Is the wiki up?`, `{"type":"reasoning","content":"look"}`, `{"type":"tool_call","id":"c1","name":"getApp","arguments":{"name":"wiki"}}`, `"finish_reason":"tool_call"`},
		{`gen_ai.input.messages=[{"role":"tool","parts":[{"type":"tool_call_response","id":"c1","response":"Ready"}]}]`, `"content":"Yes."`, `"finish_reason":"stop"`},
		{`gen_ai.tool.name=getApp`, `gen_ai.tool.call.result=Ready`, `gen_ai.tool.call.arguments={"name":"wiki"}`},
	} {
		for _, w := range want {
			if got := attrs(spans[i]); !strings.Contains(got, w) {
				t.Errorf("span %d lacks %s:\n%s", i, w, got)
			}
		}
	}
}
