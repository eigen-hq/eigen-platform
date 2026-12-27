package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What a company app asks its AI models, for the apps that take traces
// (E-777). The model gateway sends each call of the apps an admin switched on
// (traceModels); here it gets the words of the conventions the agents'
// answers have (E-774) and goes on to every app that asks for traces.

// maxModelTraces is the most the gateway sends at once, in bytes: a few
// seconds of calls with everything said in them.
const maxModelTraces = 32 << 20

// ModelTraces takes the model calls the gateway sends. Only the gateway
// reaches its port. A call the receiving app misses is not sent again:
// nothing of it is kept here.
func ModelTraces(kube client.WithWatch, log *slog.Logger) http.Handler {
	s := &Server{Kube: kube, Log: log}
	return http.HandlerFunc(s.takeModelTraces)
}

func (s *Server) takeModelTraces(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxModelTraces))
	if err != nil {
		s.log().Warn("model calls left out of the traces", "error", err)
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	var in tracepb.TracesData
	if err := proto.Unmarshal(raw, &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := s.passModelTraces(r.Context(), &in); err != nil {
		s.log().Error("passing on model calls", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/x-protobuf")
}

func (s *Server) passModelTraces(ctx context.Context, in *tracepb.TracesData) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	byAccount := map[string]*cellv1.App{}
	for i := range apps.Items {
		// Asked again: the switch may have gone since the gateway read it.
		if a := &apps.Items[i]; a.Spec.TracesModels() {
			byAccount[cell.AppAccountPrefix+a.Name] = a
		}
	}
	calls := map[string][]*tracepb.Span{}
	for _, res := range in.ResourceSpans {
		for _, scope := range res.ScopeSpans {
			for _, sp := range scope.Spans {
				if app := byAccount[attrOf(sp, cell.TraceAccount)]; app != nil {
					if call := modelCall(app, sp); call != nil {
						calls[app.Name] = append(calls[app.Name], call)
					}
				}
			}
		}
	}
	var wg sync.WaitGroup
	for i := range apps.Items {
		to := &apps.Items[i]
		if !takesTraces(to) || to.Status.Phase != cellv1.PhaseReady {
			continue
		}
		out := &tracepb.TracesData{}
		for _, name := range slices.Sorted(maps.Keys(calls)) {
			// What it asks a model itself, to score an answer, say, is no
			// news to it.
			if name == to.Name {
				continue
			}
			out.ResourceSpans = append(out.ResourceSpans, &tracepb.ResourceSpans{
				Resource:   &resourcepb.Resource{Attributes: []*commonpb.KeyValue{attr("service.name", name)}},
				ScopeSpans: []*tracepb.ScopeSpans{{Scope: &commonpb.InstrumentationScope{Name: "cell"}, Spans: calls[name]}},
			})
		}
		if len(out.ResourceSpans) == 0 {
			continue
		}
		wg.Go(func() {
			if err := s.postTraces(ctx, to, out); err != nil {
				s.log().Warn("an app did not take the model calls of others", "app", to.Name, "error", err)
			}
		})
	}
	wg.Wait()
	return nil
}

func attrOf(sp *tracepb.Span, key string) string {
	for _, kv := range sp.Attributes {
		if kv.Key == key {
			return kv.Value.GetStringValue()
		}
	}
	return ""
}

// modelCall is the gateway's span of a model call of app as the conventions
// for generative AI have it, nil for one that is none. It starts with the
// app's name, which tells the calls apart in a list. Calls the app says
// belong together (traceparent) stay one trace; its own spans, which nobody
// here has, are no parent.
func modelCall(app *cellv1.App, sp *tracepb.Span) *tracepb.Span {
	op := attrOf(sp, "gen_ai.operation.name")
	// Only what was asked and answered: a search that turns a thousand pages
	// into numbers (embeddings) says nothing to a reader.
	if op != "chat" {
		return nil
	}
	out := &tracepb.Span{TraceId: sp.TraceId, SpanId: sp.SpanId, Kind: tracepb.Span_SPAN_KIND_CLIENT,
		Name:              strings.TrimSpace(cmp.Or(app.Spec.Title, app.Name) + ": " + op + " " + attrOf(sp, "gen_ai.request.model")),
		StartTimeUnixNano: sp.StartTimeUnixNano, EndTimeUnixNano: sp.EndTimeUnixNano, Attributes: []*commonpb.KeyValue{attr("cell.app", app.Name)}}
	for _, kv := range sp.Attributes {
		switch {
		case strings.HasPrefix(kv.Key, "gen_ai."):
			out.Attributes = append(out.Attributes, kv)
		case kv.Key == "http.response.status_code" && kv.Value.GetIntValue() >= 400:
			out.Status = &tracepb.Status{Code: tracepb.Status_STATUS_CODE_ERROR, Message: fmt.Sprintf("The model answered %d %s", kv.Value.GetIntValue(), http.StatusText(int(kv.Value.GetIntValue())))}
		}
	}
	var prompt []struct{ Role, Content string }
	if json.Unmarshal([]byte(attrOf(sp, cell.TracePrompt)), &prompt) == nil && len(prompt) > 0 {
		var said []traceMessage
		for _, m := range prompt {
			said = append(said, saidText(m.Role, m.Content))
		}
		out.Attributes = append(out.Attributes, attrMessages("gen_ai.input.messages", said...))
	}
	var texts []string
	var tools []struct {
		ID, Name  string
		Arguments json.RawMessage
	}
	_ = json.Unmarshal([]byte(attrOf(sp, cell.TraceCompletion)), &texts)
	_ = json.Unmarshal([]byte(attrOf(sp, cell.TraceToolCalls)), &tools)
	var answer []traceMessage
	for _, t := range texts {
		if t != "" {
			answer = append(answer, saidText("assistant", t))
		}
	}
	for _, t := range tools {
		answer = append(answer, traceMessage{Role: "assistant", Parts: []tracePart{{Type: "tool_call", ID: t.ID, Name: t.Name, Arguments: asJSON(string(t.Arguments))}}})
	}
	if len(answer) > 0 {
		out.Attributes = append(out.Attributes, attrMessages("gen_ai.output.messages", joined(answer)...))
	}
	return out
}

// canTraceModels refuses to show the model calls of an app that makes none
// through the cell, or while no app is there to show them.
func (s *Server) canTraceModels(ctx context.Context, app *cellv1.App, spec *cellv1.AppSpec) error {
	name := cmp.Or(app.Spec.Title, app.Name)
	if spec.Owner != "" || spec.CopyOf != nil {
		return errorf(http.StatusConflict, "What people write in %s stays with its owner | Only a company app can show what it asks AI models. | Make it a company app first.", name)
	}
	if !spec.Needs.ModelKey() {
		return errorf(http.StatusConflict, "%s asks no AI model through the cell | If it uses a provider of its own, the cell does not see those calls. | Send them from the app itself: the guide says how, under AI quality (getContextEntry)", name)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	if !slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return takesTraces(&a) && a.Name != app.Name }) {
		return errorf(http.StatusConflict, "There is no app here yet that shows it | What %s asks its AI needs a place to be looked at, such as Langfuse from the catalog. | Install Langfuse first (listCatalog)", name)
	}
	return nil
}
