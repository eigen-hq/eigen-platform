package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What a company app asks its models goes to every app that takes traces
// once an admin switched it on (E-777), in the words the agents' answers
// have; a person's own app, one not switched on and the gateway's own
// details never do.
func TestModelTraces(t *testing.T) {
	app := func(name string, set func(*cellv1.AppSpec)) *cellv1.App {
		a := installed(name, "oidc")
		a.Spec.Title = strings.ToUpper(name[:1]) + name[1:]
		a.Status.Phase = cellv1.PhaseReady
		a.Spec.Needs.Models = []cellv1.AppModel{{Name: "default"}}
		set(&a.Spec)
		return a
	}
	on := func(s *cellv1.AppSpec) { s.TraceModels = true }
	takes := func(s *cellv1.AppSpec) {
		s.Needs.Traces, s.TraceModels = &cellv1.Traces{Path: "/v1/traces"}, true
	}
	key := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + name, Name: cell.AppTracesSecret}, Data: map[string][]byte{cell.AppTracesKey: []byte(name)}}
	}
	h := newHarness(t, app("wiki", on), app("silent", func(*cellv1.AppSpec) {}), app("mine", func(s *cellv1.AppSpec) { s.TraceModels, s.Owner = true, "uid-ann" }),
		app("watch", takes), app("other", takes), key("watch"), key("other"))
	got := map[string][]*tracepb.Span{}
	var names []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var d tracepb.TracesData
		if err := proto.Unmarshal(raw, &d); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		for _, res := range d.ResourceSpans {
			to := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			got[to] = append(got[to], res.ScopeSpans[0].Spans...)
			for _, sp := range res.ScopeSpans[0].Spans {
				names = append(names, to+" "+sp.Name)
			}
		}
	}))
	defer srv.Close()
	h.server.Apps = srv.URL

	call := func(account string, more ...*commonpb.KeyValue) *tracepb.Span {
		return &tracepb.Span{TraceId: bytes.Repeat([]byte{1}, 16), SpanId: bytes.Repeat([]byte{2}, 8), ParentSpanId: bytes.Repeat([]byte{3}, 8), Attributes: append([]*commonpb.KeyValue{
			attr(cell.TraceAccount, account), attr("client.address", "10.42.0.9"), attr("gen_ai.operation.name", "chat"), attr("gen_ai.request.model", "m1"), attrInt("gen_ai.usage.input_tokens", 10)}, more...)}
	}
	in := &tracepb.TracesData{ResourceSpans: []*tracepb.ResourceSpans{{ScopeSpans: []*tracepb.ScopeSpans{{Spans: []*tracepb.Span{
		call("app-wiki", attr(cell.TracePrompt, `[{"role":"user","content":"where is the plan?"}]`), attr(cell.TraceCompletion, `["In Plans."]`), attr(cell.TraceToolCalls, `[{"id":"c1","name":"find","arguments":{"q":1}}]`)),
		call("app-wiki", attrInt("http.response.status_code", 429)),
		call("app-silent"), call("app-mine"), call("cell-agent-ops-1"), call("app-watch"),
		{Name: "embeddings", Attributes: []*commonpb.KeyValue{attr(cell.TraceAccount, "app-wiki"), attr("gen_ai.operation.name", "embeddings")}},
		{Name: "POST", Attributes: []*commonpb.KeyValue{attr("http.method", "POST")}},
	}}}}}}
	raw, err := proto.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	send := func(body []byte) int {
		w := httptest.NewRecorder()
		h.server.takeModelTraces(w, httptest.NewRequest("POST", cell.ModelTracesPath, bytes.NewReader(body)))
		return w.Code
	}
	if code := send([]byte("no traces")); code != http.StatusBadRequest {
		t.Errorf("what is no trace: %d", code)
	}
	if code := send(raw); code != http.StatusOK {
		t.Fatalf("taken: %d", code)
	}
	slices.Sort(names)
	if want := []string{"other Watch: chat m1", "other Wiki: chat m1", "other Wiki: chat m1", "watch Wiki: chat m1", "watch Wiki: chat m1"}; !slices.Equal(names, want) {
		t.Fatalf("passed on %q, want %q", names, want)
	}
	sp := got["watch"][0]
	if in, out := attrOf(sp, "gen_ai.input.messages"), attrOf(sp, "gen_ai.output.messages"); in != `[{"role":"user","parts":[{"type":"text","content":"where is the plan?"}]}]` ||
		!strings.Contains(out, "In Plans.") || !strings.Contains(out, `"arguments":{"q":1}`) || attrOf(sp, "client.address") != "" || sp.ParentSpanId != nil {
		t.Errorf("the call: %v", sp)
	}
	if st := got["watch"][1].Status; st.GetCode() != tracepb.Status_STATUS_CODE_ERROR || !strings.Contains(st.GetMessage(), "429") {
		t.Errorf("a call without an answer: %v", st)
	}
}

// Turning it on needs an app that shows it and one that asks the cell's
// models; an admin decides.
func TestTurnOnModelTraces(t *testing.T) {
	talks := installed("wiki", "oidc")
	talks.Spec.Needs.Models = []cellv1.AppModel{{Name: "default"}}
	h := newHarness(t, talks, installed("notes", "oidc"))
	on := func(app string) (int, string) {
		code, body := h.do("PATCH", "/v0/apps/"+app, "admin", map[string]any{"patch": map[string]any{"traceModels": true}, "reason": "look into it"})
		said, _ := field(body, "error").(string)
		return code, said
	}
	if code, said := on("wiki"); code != 409 || !strings.Contains(said, "no app here yet") {
		t.Errorf("nothing shows it: %d %s", code, said)
	}
	shows := installed("watch", "oidc")
	shows.Spec.Needs.Traces = &cellv1.Traces{Path: "/v1/traces"}
	if err := h.kube.Create(t.Context(), shows); err != nil {
		t.Fatal(err)
	}
	if code, said := on("notes"); code != 409 || !strings.Contains(said, "no AI model") {
		t.Errorf("an app without AI: %d %s", code, said)
	}
	if code, said := on("wiki"); code != 202 {
		t.Errorf("turned on: %d %s", code, said)
	}
}
