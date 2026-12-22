package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Traces for apps (E-774): what the cell's agents did, as OpenTelemetry
// traces (OTLP over HTTP) named by its conventions for generative AI, for
// every app that asks for them (needs.traces). They stay inside the cell.

// Traces keeps which answers an app has got, and reads the model calls they
// are made of; *store.DB.
type Traces interface {
	TraceWasSent(ctx context.Context, t store.TraceSent) error
	TracesSent(ctx context.Context, app string) ([]store.TraceSent, error)
	UsageOf(ctx context.Context, task string) ([]store.Usage, error)
}

const (
	// tracesBack is how far back an app gets what was before it came.
	tracesBack = 30 * 24 * time.Hour
	// maxTraceText bounds one text in a trace, in bytes.
	maxTraceText = 32 << 10
)

// SendTraces sends every app that asks for them the answers it has not got,
// every tick.
func (s *Server) SendTraces(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.sendTraces(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("sending traces", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) sendTraces(ctx context.Context) error {
	if s.Traces == nil || s.Transcripts == nil {
		return nil
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	apps.Items = slices.DeleteFunc(apps.Items, func(a cellv1.App) bool { return !takesTraces(&a) || a.Status.Phase != cellv1.PhaseReady })
	if len(apps.Items) == 0 {
		return nil
	}
	var tasks cellv1.TaskList
	if err := s.Kube.List(ctx, &tasks); err != nil {
		return err
	}
	since := s.now().Add(-tracesBack)
	var due []endedRun
	for i := range tasks.Items {
		for _, a := range endedRuns(&tasks.Items[i]) {
			if a.end.After(since) {
				due = append(due, a)
			}
		}
	}
	slices.SortFunc(due, func(a, b endedRun) int { return a.end.Compare(b.end) })
	// Side by side: one that hangs holds up no other.
	errs := make([]error, len(apps.Items))
	var wg sync.WaitGroup
	for i := range apps.Items {
		wg.Go(func() { errs[i] = s.sendTracesTo(ctx, &apps.Items[i], due) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// takesTraces: the app asks for the agents' traces and is one that gets
// them.
func takesTraces(a *cellv1.App) bool {
	return a.Spec.Needs.Traces != nil && a.Spec.Owner == "" && a.Spec.CopyOf == nil && !a.Spec.Paused && a.DeletionTimestamp.IsZero()
}

// sendTracesTo sends app what of due it has not got, oldest first. An app
// that does not answer waits as one that takes no events (E-495); an answer
// it refuses for good is left out, so it holds up none after it.
func (s *Server) sendTracesTo(ctx context.Context, app *cellv1.App, due []endedRun) error {
	listener := "traces/" + app.Name
	if s.waitsFor(listener) {
		return nil
	}
	got, err := s.Traces.TracesSent(ctx, string(app.UID))
	if err != nil {
		return err
	}
	have := make(map[store.TraceSent]bool, len(got))
	for _, t := range got {
		have[store.TraceSent{Task: t.Task, Run: t.Run}] = true
	}
	for _, a := range due {
		task := string(a.task.UID)
		if have[store.TraceSent{Task: task, Run: a.run}] {
			continue
		}
		spans, err := s.spansOf(ctx, a)
		if err != nil {
			return err
		}
		err = s.postTraces(ctx, app, spans)
		var refused refusedTrace
		if errors.As(err, &refused) {
			s.log().Warn("an app refused a trace", "app", app.Name, "task", a.task.Name, "run", a.run, "error", err)
			err = nil
		}
		s.heard(listener, err)
		if err != nil {
			s.log().Warn("an app did not take a trace", "app", app.Name, "task", a.task.Name, "run", a.run, "error", err)
			return nil // tried again
		}
		if err := s.Traces.TraceWasSent(ctx, store.TraceSent{App: string(app.UID), Task: task, Run: a.run}); err != nil {
			return err
		}
	}
	return nil
}

// refusedTrace is a trace the app will never take: sending it again helps
// nobody.
type refusedTrace string

func (e refusedTrace) Error() string { return "it answered " + string(e) }

// postTraces posts spans to the app's own service inside the cell.
func (s *Server) postTraces(ctx context.Context, app *cellv1.App, spans *tracepb.TracesData) error {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "app-" + app.Name, Name: cell.AppTracesSecret}, &sec); err != nil {
		return fmt.Errorf("its key: %w", err)
	}
	// TracesData has the wire form of ExportTraceServiceRequest, whose
	// package would bring gRPC along.
	body, err := proto.Marshal(spans)
	if err != nil {
		return err
	}
	base := s.Apps
	if base == "" {
		svc, err := cellv1.ServiceName(app.Spec.Access.Service, app.Name)
		if err != nil {
			return err
		}
		base = fmt.Sprintf("http://%s.app-%s.svc.cluster.local:%d", svc, app.Name, app.Spec.Access.Port)
	}
	to := app.Spec.Needs.Traces
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+to.Path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	key := string(sec.Data[cell.AppTracesKey])
	if to.User != "" {
		req.SetBasicAuth(to.User, key)
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	res, err := eventClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	switch {
	case res.StatusCode/100 == 2:
		return nil
	case res.StatusCode == http.StatusBadRequest, res.StatusCode == http.StatusRequestEntityTooLarge, res.StatusCode == http.StatusUnprocessableEntity:
		return refusedTrace(res.Status)
	}
	return fmt.Errorf("it answered %s", res.Status)
}

// endedRun is one ended run of a task: what a person asked for or a rule
// began, until the agent's answer.
type endedRun struct {
	task *cellv1.Task
	run  int
	// after is when the run before it ended, zero for the first. A task's
	// times are whole seconds, its transcript's are not: a run holds what
	// came within its last second.
	after, end time.Time
	failed     bool
	result     string
}

// endedRuns are the ended runs of t, oldest first.
func endedRuns(t *cellv1.Task) []endedRun {
	var out []endedRun
	var after time.Time
	add := func(run int32, phase cellv1.RunPhase, end time.Time, result string) {
		out = append(out, endedRun{task: t, run: int(run), after: after, end: end, failed: phase == cellv1.RunFailed, result: result})
		after = end.Add(time.Second)
	}
	for _, r := range t.Status.Runs {
		if r.FinishedAt != nil {
			add(r.Number, r.Phase, r.FinishedAt.Time, r.Result)
		}
	}
	if st := &t.Status; st.Phase.Ended() && st.FinishedAt != nil {
		result := st.Result
		if st.Answer != nil {
			result = st.Answer.Summary
		}
		add(st.Run(), st.Phase, st.FinishedAt.Time, result)
	}
	return out
}

// The messages of a span, as the conventions for generative AI write them.
type (
	traceMessage struct {
		Role   string      `json:"role"`
		Parts  []tracePart `json:"parts"`
		Finish string      `json:"finish_reason,omitempty"`
	}
	tracePart struct {
		Type      string `json:"type"`
		Content   string `json:"content,omitempty"`
		ID        string `json:"id,omitempty"`
		Name      string `json:"name,omitempty"`
		Arguments any    `json:"arguments,omitempty"`
		Response  string `json:"response,omitempty"`
	}
)

func saidText(role, s string) traceMessage {
	return traceMessage{Role: role, Parts: []tracePart{{Type: "text", Content: cutText(s)}}}
}

func cutText(s string) string {
	if len(s) <= maxTraceText {
		return s
	}
	return strings.ToValidUTF8(s[:maxTraceText], "") + " [cut]"
}

// asJSON is a call's arguments as they are, or as text when they are none.
func asJSON(s string) any {
	if len(s) <= maxTraceText && json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	return cutText(s)
}

func attr(key, v string) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: key, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}}}
}

func attrInt(key string, v int64) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: key, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: v}}}
}

func attrMessages(key string, ms ...traceMessage) *commonpb.KeyValue {
	raw, _ := json.Marshal(ms)
	return attr(key, string(raw))
}

// spanID names a span by what it is, so an answer sent twice is one trace.
func spanID(size int, of ...any) []byte {
	sum := sha256.Sum256([]byte(fmt.Sprint(of...)))
	return sum[:size]
}

// spansOf is the trace of a: the agent's answer, in it each model call with
// what was new to the model, and each tool call. A private task (E-236)
// says only that it happened, how long it took and what it used.
func (s *Server) spansOf(ctx context.Context, a endedRun) (*tracepb.TracesData, error) {
	uid := string(a.task.UID)
	all, err := s.Transcripts.Items(ctx, uid)
	if err != nil {
		return nil, err
	}
	calls, err := s.Traces.UsageOf(ctx, uid)
	if err != nil {
		return nil, err
	}
	until := a.end.Add(time.Second)
	type entry struct {
		seq int
		at  time.Time
		item
	}
	var items []entry
	for _, x := range all {
		if x.At.After(a.after) && !x.At.After(until) {
			e := entry{seq: x.Seq, at: x.At}
			if err := json.Unmarshal(x.Item, &e.item); err != nil {
				return nil, err
			}
			items = append(items, e)
		}
	}
	calls = slices.DeleteFunc(calls, func(u store.Usage) bool { return !u.At.After(a.after) || u.At.After(until) })

	t, private := a.task, a.task.IsPrivate()
	trace := spanID(16, uid, "/", a.run)
	name, _, _ := cell.AgentOf(t.Status.Assignee)
	if len(calls) > 0 {
		name = calls[0].Agent
	}
	common := func(op string) []*commonpb.KeyValue {
		kv := []*commonpb.KeyValue{attr("gen_ai.operation.name", op), attr("gen_ai.agent.name", name),
			attr("gen_ai.conversation.id", t.Name), attr("session.id", t.Name)}
		if t.Spec.Requester.Kind == "Human" {
			kv = append(kv, attr("user.id", t.Spec.Requester.Name))
		}
		return kv
	}
	span := func(id []byte, title string, start, end time.Time, kv []*commonpb.KeyValue) *tracepb.Span {
		if end.Before(start) {
			end = start
		}
		return &tracepb.Span{TraceId: trace, SpanId: id, ParentSpanId: spanID(8, uid, "/", a.run, "/answer"), Name: title,
			Kind: tracepb.Span_SPAN_KIND_INTERNAL, StartTimeUnixNano: uint64(start.UnixNano()), EndTimeUnixNano: uint64(end.UnixNano()), Attributes: kv}
	}

	start := t.CreationTimestamp.Time
	if !a.after.IsZero() {
		start = a.end
	}
	if len(items) > 0 && (start.After(items[0].at) || !a.after.IsZero()) {
		start = items[0].at
	}
	end := a.end
	if n := len(items); n > 0 && items[n-1].at.After(end) {
		end = items[n-1].at
	}
	var asked []traceMessage
	for _, e := range items {
		if e.Type == "message" && e.Role == "user" {
			asked = append(asked, spanMessage(e.item))
		}
	}
	if len(asked) == 0 && t.Spec.Input != "" {
		asked = append(asked, saidText("user", t.Spec.Input))
	}

	root := span(spanID(8, uid, "/", a.run, "/answer"), "invoke_agent "+name, start, end, common("invoke_agent"))
	root.ParentSpanId = nil
	root.Attributes = append(root.Attributes, attr("cell.task.kind", t.Spec.Kind))
	if t.Spec.App != "" {
		root.Attributes = append(root.Attributes, attr("cell.app", t.Spec.App))
	}
	if !private {
		root.Attributes = append(root.Attributes, attrMessages("gen_ai.input.messages", asked...), attrMessages("gen_ai.output.messages", saidText("assistant", a.result)))
	}
	if a.failed {
		root.Status = &tracepb.Status{Code: tracepb.Status_STATUS_CODE_ERROR}
		if !private {
			root.Status.Message = cutText(a.result)
		}
	}
	spans := []*tracepb.Span{root}

	// A model call's turn starts at its position and holds what the model
	// said; what came before it since the last one was new to the model.
	i, last := 0, start
	for n, u := range calls {
		var in, out []traceMessage
		for ; i < len(items) && items[i].seq < u.Seq; i++ {
			if m := spanMessage(items[i].item); m.Role != "assistant" {
				in = append(in, m)
			}
			last = items[i].at
		}
		said := u.At
		for j := i; j < len(items) && (n+1 == len(calls) || items[j].seq < calls[n+1].Seq); j++ {
			if m := spanMessage(items[j].item); m.Role == "assistant" {
				out = append(out, m)
			}
		}
		kv := append(common("chat"), attr("gen_ai.request.model", u.Model), attr("gen_ai.response.model", u.Model),
			attrInt("gen_ai.usage.input_tokens", u.Input), attrInt("gen_ai.usage.output_tokens", u.Output))
		if u.Cached > 0 {
			kv = append(kv, attrInt("gen_ai.usage.cache_read.input_tokens", u.Cached))
		}
		if !private {
			kv = append(kv, attrMessages("gen_ai.input.messages", in...), attrMessages("gen_ai.output.messages", joined(out)...))
		}
		sp := span(spanID(8, uid, "/", u.Seq, "/", u.Call), "chat "+u.Model, last, said, kv)
		sp.Kind = tracepb.Span_SPAN_KIND_CLIENT
		spans = append(spans, sp)
		last = said
	}
	for i, e := range items {
		if e.Type != "function_call" {
			continue
		}
		kv := append(common("execute_tool"), attr("gen_ai.tool.name", e.Name), attr("gen_ai.tool.call.id", e.CallID), attr("gen_ai.tool.type", "function"))
		end := e.at
		if k := slices.IndexFunc(items[i:], func(o entry) bool { return o.Type == "function_call_output" && o.CallID == e.CallID }); k >= 0 {
			end = items[i+k].at
			if !private {
				kv = append(kv, attr("gen_ai.tool.call.result", cutText(items[i+k].Output)))
			}
		}
		if !private {
			kv = append(kv, attr("gen_ai.tool.call.arguments", cutText(e.Arguments)))
		}
		spans = append(spans, span(spanID(8, uid, "/", e.seq, "/tool"), "execute_tool "+e.Name, e.at, end, kv))
	}
	return &tracepb.TracesData{ResourceSpans: []*tracepb.ResourceSpans{{
		Resource:   &resourcepb.Resource{Attributes: []*commonpb.KeyValue{attr("service.name", "cell-agents")}},
		ScopeSpans: []*tracepb.ScopeSpans{{Scope: &commonpb.InstrumentationScope{Name: "cell"}, Spans: spans}},
	}}}, nil
}

// spanMessage is a transcript item as a message of a span.
func spanMessage(it item) traceMessage {
	switch it.Type {
	case "function_call":
		return traceMessage{Role: "assistant", Parts: []tracePart{{Type: "tool_call", ID: it.CallID, Name: it.Name, Arguments: asJSON(it.Arguments)}}}
	case "function_call_output":
		return traceMessage{Role: "tool", Parts: []tracePart{{Type: "tool_call_response", ID: it.CallID, Response: cutText(it.Output)}}}
	case "reasoning":
		return traceMessage{Role: "assistant", Parts: []tracePart{{Type: "reasoning", Content: cutText(it.Text)}}}
	}
	m := traceMessage{Role: it.Role, Parts: []tracePart{}}
	for _, p := range it.Parts {
		if p.Attachment != "" {
			m.Parts = append(m.Parts, tracePart{Type: "text", Content: "[file " + p.Name + "]"})
			continue
		}
		m.Parts = append(m.Parts, tracePart{Type: "text", Content: cutText(p.Text)})
	}
	return m
}

// joined makes what the model said in one call one message.
func joined(ms []traceMessage) []traceMessage {
	if len(ms) == 0 {
		return []traceMessage{}
	}
	one := traceMessage{Role: "assistant", Finish: "stop"}
	for _, m := range ms {
		for _, p := range m.Parts {
			if p.Type == "tool_call" {
				one.Finish = "tool_call"
			}
			one.Parts = append(one.Parts, p)
		}
	}
	return []traceMessage{one}
}
