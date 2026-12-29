package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin sets providers by name; a kept key stays, another provider's
// goes; the order decides which serves the cell's model (E-280).
func TestSetModels(t *testing.T) {
	waiting := pendingTask("waiting")
	waiting.Status = cellv1.TaskStatus{Phase: cellv1.RunPending, Waits: &cellv1.TaskWaits{Reason: cellv1.WaitCredit, Until: metav1.NewTime(time.Now().Add(time.Hour))}}
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}}, waiting,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsRefused}, Data: map[string]string{"anthropic": `{"reason":"credit"}`, "other": `{"reason":"refused"}`}})
	ctx := context.Background()
	// An agent gets budgetReached even then: it tells that usage counts.
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != false || field(body, "budgetReached") != "" {
		t.Fatalf("before: %d %v", code, body)
	}
	// An agent only proposes it, without the key (E-202).
	if code, _ := h.do("PUT", "/v0/models", "agent", map[string]any{"apiKey": "k1"}); code != 400 {
		t.Errorf("agent sends the key: %d", code)
	}
	// Its key is tried with a question before anything is kept.
	checks := 0
	h.server.AskModel = func(context.Context, cell.ModelProvider, string) error {
		checks++
		return &cell.ProviderRefusal{Why: cell.NoKey, Host: "api.anthropic.com", Status: 401}
	}
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"apiKey": "k1"}); code != 400 || field(body, "code") != "ai-key" || checks != 1 {
		t.Errorf("failed check: %d %v", code, body)
	}
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, &corev1.Secret{}); client.IgnoreNotFound(err) != nil || err == nil {
		t.Errorf("a refused key left settings: %v", err)
	}
	checks = 0
	h.server.AskModel = func(context.Context, cell.ModelProvider, string) error { checks++; return nil }
	// A cell- name is one the cell runs: a hosted model under it would be
	// counted free and never reached (E-230). A provider's name never
	// looks like one of the cell's.
	for _, req := range []map[string]any{{"provider": "openai", "baseUrl": "https://models.example.com/v1", "model": "cell-support"},
		{"name": "cellar", "apiKey": "k"}, {"name": "default", "apiKey": "k"}, {"name": "a/b", "apiKey": "k"}} {
		if code, _ := h.do("PUT", "/v0/models", "admin", req); code != 400 || checks != 0 {
			t.Errorf("%v: %d", req, code)
		}
	}
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"apiKey": "k1", "monthly": 0}); code != 200 || field(body, "model") != "anthropic/"+cell.DefaultModel || field(body, "apiKey") != nil {
		t.Fatalf("set: %d %v", code, body)
	}
	secret := func() corev1.Secret {
		var s corev1.Secret
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	settings := func() map[string][]byte { return secret().Data }
	if d := settings(); string(d["anthropic.apiKey"]) != "k1" || string(d["anthropic.provider"]) != "anthropic" || string(d["order"]) != "anthropic" {
		t.Errorf("settings %v", d)
	}
	// What refused before starts anew, and what waits tries now (E-1055).
	var kept corev1.ConfigMap
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsRefused}, &kept); err != nil || kept.Data["anthropic"] != "" || kept.Data["other"] == "" {
		t.Errorf("refusals after a save: %v, %v", kept.Data, err)
	}
	if err := h.kube.Get(ctx, client.ObjectKeyFromObject(waiting), waiting); err != nil || waiting.Status.Waits.Until.After(time.Now()) {
		t.Errorf("a waiting task after a save: %+v, %v", waiting.Status.Waits, err)
	}
	// What the operator would tell.
	tell := func(v cell.ModelsView) {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		status := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}}
		err = h.kube.Get(ctx, client.ObjectKeyFromObject(status), status)
		status.Data = map[string]string{cell.ModelsStatusKey: string(raw), cell.ModelsVersionKey: secret().ResourceVersion}
		if err == nil {
			err = h.kube.Update(ctx, status)
		} else {
			err = h.kube.Create(ctx, status)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	told := func() {
		t.Helper()
		v := cell.ReadModels(settings()).View()
		v.Configured = true
		tell(v)
	}
	told()
	// A person reads which provider refuses and what to do; an agent calls the gateway anyway.
	at := time.Now().UTC().Truncate(time.Second)
	h.server.Now = func() time.Time { return at }
	kept.Data["anthropic"] = fmt.Sprintf(`{"reason":"credit","since":%q,"last":%[1]q}`, at.Format(time.RFC3339))
	if err := h.kube.Update(ctx, &kept); err != nil {
		t.Fatal(err)
	}
	for who, tells := range map[string]bool{"admin": true, "agent": false} {
		code, body := h.do("GET", "/v0/models", who, nil)
		if raw, _ := json.Marshal(body); code != 200 || strings.Contains(string(raw), `"reason":"credit"`) != tells || strings.Contains(string(raw), "no credit left") != tells || strings.Contains(string(raw), "add credit in your account at anthropic") != tells {
			t.Errorf("refused, to the %s: %d %s", who, code, raw)
		}
	}
	// It stands while calls are refused, noted once an hour, and a day more.
	noted := func() (n cell.NotedRefusal) {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKeyFromObject(&kept), &kept); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal([]byte(kept.Data["anthropic"]), &n)
		return n
	}
	refuses := func() int {
		t.Helper()
		out, err := cell.RefusedProviders(ctx, h.kube, at)
		if err != nil {
			t.Fatal(err)
		}
		return len(out)
	}
	begun, by := at, context.WithValue(ctx, agentKey{}, &cellv1.Agent{})
	for _, step := range []struct{ after, last time.Duration }{{30 * time.Minute, 0}, {time.Hour, time.Hour}, {24 * time.Hour, 24 * time.Hour}} {
		at = begun.Add(step.after)
		h.server.noteProviders(by, &cellv1.Task{}, "", map[string]string{"anthropic": cellv1.WaitCredit})
		if n := noted(); !n.Since.Equal(begun) || !n.Last.Equal(begun.Add(step.last)) || refuses() != 1 {
			t.Errorf("refused after %s: %+v", step.after, n)
		}
	}
	if at = at.Add(24 * time.Hour); refuses() != 0 {
		t.Error("a provider nobody called for a day still refuses")
	}
	// One without the cell's model is known until that model answers.
	h.server.noteProviders(by, &cellv1.Task{}, "", map[string]string{"anthropic": cellv1.WaitUnknown})
	h.server.noteProviders(by, &cellv1.Task{Spec: cellv1.TaskSpec{Model: "anthropic/other"}}, "anthropic", nil)
	if n := noted(); n.Reason != cellv1.WaitUnknown || refuses() != 1 {
		t.Errorf("after another model answered: %+v", n)
	}
	h.server.noteProviders(by, &cellv1.Task{}, "anthropic", nil)
	if refuses() != 0 {
		t.Error("after its model answered it still refuses")
	}
	h.server.Now = nil
	// The open model's name answers only while a provider runs it.
	var agent cellv1.Agent
	setModel := func(m string) {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &agent); err != nil {
			t.Fatal(err)
		}
		agent.Spec.Model = m
		if err := h.kube.Update(ctx, &agent); err != nil {
			t.Fatal(err)
		}
	}
	setModel(cell.LocalModelPrefix + cell.DefaultOpenModel)
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != false {
		t.Errorf("open model under anthropic: %d %v", code, body)
	}
	// Set on the resource itself, a name no Model can have does not run,
	// nor a model of a provider not set.
	for _, m := range []string{"cell-qwen/", "gone/m"} {
		setModel(m)
		if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != false {
			t.Errorf("%s: %d %v", m, code, body)
		}
	}
	setModel("")
	if code, _ := h.do("PUT", "/v0/models", "admin", map[string]any{"model": "claude-sonnet-5-5"}); code != 200 || checks != 1 {
		t.Errorf("keep key: %d, %d checks", code, checks)
	}
	if d := settings(); string(d["anthropic.apiKey"]) != "k1" || string(d["anthropic.model"]) != "claude-sonnet-5-5" {
		t.Errorf("kept %v", d)
	}
	told()
	// The status lags behind: another address was set since. Its key must
	// not go to the one the status still tells.
	other := secret()
	other.Data["anthropic.baseUrl"], other.Data["anthropic.apiKey"] = []byte("https://other.example.com"), []byte("k2")
	if err := h.kube.Update(ctx, &other); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("PUT", "/v0/models", "admin", map[string]any{"model": "claude-sonnet-5-5"}); code != 409 {
		t.Errorf("keep on a stale status: %d", code)
	}
	if d := settings(); string(d["anthropic.baseUrl"]) != "https://other.example.com" || string(d["anthropic.apiKey"]) != "k2" {
		t.Errorf("stale keep wrote %v", d)
	}
	told()
	// The Anthropic address is given without /v1; the gateway adds it.
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"baseUrl": "https://api.anthropic.com/v1/", "apiKey": "k3"}); code != 200 || field(nth(field(body, "providers"), 0), "baseUrl") != "https://api.anthropic.com" {
		t.Errorf("anthropic address: %d %v", code, body)
	}
	if code, _ := h.do("PUT", "/v0/models", "admin", map[string]any{"baseUrl": "https://elsewhere.example.com"}); code != 400 {
		t.Errorf("kept key to a new address: %d", code)
	}
	if code, _ := h.do("PUT", "/v0/models", "admin", map[string]any{"name": "spare", "provider": "openai", "model": "qwen3"}); code != 400 {
		t.Errorf("openai without baseUrl: %d", code)
	}
	// A second provider comes last; it has a key of its own.
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"name": "spare", "provider": "openai", "baseUrl": "http://llm.app-models.svc/v1/", "model": "qwen3"}); code != 200 ||
		field(body, "model") != "anthropic/"+cell.DefaultModel || field(nth(field(body, "providers"), 1), "name") != "spare" || field(body, "pending") != true {
		t.Errorf("openai: %d %v", code, body)
	}
	if d := settings(); d["spare.apiKey"] != nil || string(d["spare.baseUrl"]) != "http://llm.app-models.svc/v1" || string(d["order"]) != "anthropic spare" || string(d["anthropic.apiKey"]) != "k3" {
		t.Errorf("second provider: %v", d)
	}
	told()

	// The order, the model for long conversations and the limit.
	routing := func(req map[string]any) (int, any) { return h.do("PUT", "/v0/models/routing", "admin", req) }
	for _, bad := range []map[string]any{{"order": []string{"spare"}}, {"order": []string{"spare", "spare"}}, {"order": []string{"spare", "nobody"}},
		{"longContext": map[string]any{"model": "nobody/m", "tokens": 1000}}, {"longContext": map[string]any{"model": "spare/m", "tokens": 0}}, {"tokensPerHour": -5}} {
		if code, _ := routing(bad); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
	if code, body := routing(map[string]any{"order": []string{"spare", "anthropic"}, "tokensPerHour": 30, "longContext": map[string]any{"model": "anthropic/claude-big", "tokens": 1000000}}); code != 200 ||
		field(body, "model") != "spare/qwen3" || field(body, "longContext", "model") != "anthropic/claude-big" {
		t.Errorf("routing: %d %v", code, body)
	}
	if d := settings(); string(d["order"]) != "spare anthropic" || string(d["tokensPerHour"]) != "30" || string(d["longContext.tokens"]) != "1000000" || string(d["anthropic.apiKey"]) != "k3" {
		t.Errorf("routing stored %v", d)
	}
	told()

	// An agent's model names its provider; while it does, the provider
	// stays where it is.
	if code, _ := h.do("PATCH", "/v0/agents/ops", "admin", map[string]any{"model": "gpt-6"}); code != 400 {
		t.Errorf("a model of no provider: %d", code)
	}
	if code, body := h.do("PATCH", "/v0/agents/ops", "admin", map[string]any{"model": "spare/vendor/m"}); code != 200 {
		t.Errorf("a provider's model: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != true || field(body, "agentModel") != "spare/vendor/m" {
		t.Errorf("agent on spare: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"name": "spare", "provider": "openai", "baseUrl": "https://elsewhere.example.com/v1", "model": "qwen3"}); code != 400 || !strings.Contains(fmt.Sprint(body), "ops") {
		t.Errorf("moving a provider in use: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/models/providers/spare", "admin", nil); code != 400 {
		t.Errorf("removing a provider in use: %d", code)
	}
	// A task asks for a model of its own; its agent gets that one.
	if code, _ := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "ask", "input": "hi", "model": "nobody/m"}); code != 400 {
		t.Errorf("a task on no provider: %d", code)
	}
	code, body := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "ask", "input": "hi", "model": "anthropic/claude-haiku-5-5"})
	if code != 201 || field(body, "model") != "anthropic/claude-haiku-5-5" {
		t.Fatalf("task with a model: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/models?task="+field(body, "name").(string), "agent", nil); code != 200 || field(body, "agentModel") != "anthropic/claude-haiku-5-5" {
		t.Errorf("the task's model: %d %v", code, body)
	}
	setModel("")
	if code, _ := h.do("DELETE", "/v0/models/providers/nobody", "admin", nil); code != 404 {
		t.Errorf("removing no provider: %d", code)
	}
	if code, body := h.do("DELETE", "/v0/models/providers/spare", "admin", nil); code != 200 || field(body, "model") != "anthropic/"+cell.DefaultModel {
		t.Errorf("remove: %d %v", code, body)
	}
	if d := settings(); string(d["order"]) != "anthropic" || d["spare.provider"] != nil || d["spare.baseUrl"] != nil {
		t.Errorf("removed %v", d)
	}
	told()
	// The long conversations' model names its provider: that one stays.
	if code, _ := h.do("DELETE", "/v0/models/providers/anthropic", "admin", nil); code != 409 {
		t.Errorf("removing the long conversations' provider: %d", code)
	}

	// The open model in the cell (E-211) takes no address, key or other
	// model, and nothing to check; it runs once.
	for _, req := range []map[string]any{{"provider": "cell", "apiKey": "k"}, {"provider": "cell", "baseUrl": "http://x/v1"}, {"provider": "cell", "model": "qwen3"}} {
		if code, _ := h.do("PUT", "/v0/models", "admin", req); code != 400 {
			t.Errorf("%v: %d", req, code)
		}
	}
	checks = 0
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"provider": "cell"}); code != 200 || checks != 0 || field(nth(field(body, "providers"), 1), "name") != "open" || field(nth(field(body, "providers"), 1), "model") != cell.LocalModelPrefix+cell.DefaultOpenModel {
		t.Errorf("cell: %d %v, %d checks", code, body, checks)
	}
	if code, _ := h.do("PUT", "/v0/models", "admin", map[string]any{"name": "again", "provider": "cell"}); code != 400 {
		t.Errorf("the open model twice: %d", code)
	}
	// Until the operator tells it, the cell tells the saved providers, not
	// yet configured: an agent waits for them instead of reaching the ones
	// before.
	if code, body := h.do("GET", "/v0/models", "admin", nil); code != 200 || field(body, "configured") != false || field(body, "pending") != true {
		t.Errorf("saved, not told: %d %v", code, body)
	}
	if p, ok := (Budget{Prices: map[string]Price{cell.LocalModelPrefix + cell.DefaultOpenModel: {Input: 1}}}).price(cell.LocalModelPrefix + cell.DefaultOpenModel); !ok || p != (Price{}) {
		t.Errorf("the open model costs %v %v", p, ok)
	}
	told()
	// The cell runs it from then on, and it goes only once nothing thinks
	// with it.
	setModel(cell.LocalModelPrefix + cell.DefaultOpenModel)
	if code, _ := h.do("DELETE", "/v0/models/cell/"+cell.DefaultOpenModel, "admin", nil); code != 409 {
		t.Errorf("the cell's own model removed under it: %d", code)
	}
	// An agent on it keeps it without the provider.
	if code, body := h.do("DELETE", "/v0/models/providers/open", "admin", nil); code != 200 {
		t.Errorf("leaving the cell's own model: %d %v", code, body)
	}
	// An agent on a model the cell runs waits for it, not for the
	// providers.
	setModel("cell-gemma")
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != false || field(body, "pending") != nil {
		t.Errorf("its model not there: %d %v", code, body)
	}
	gemma := &cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: "gemma"}}
	if err := h.kube.Create(ctx, gemma); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != false || field(body, "pending") != true {
		t.Errorf("its model downloads: %d %v", code, body)
	}
	gemma.Status.Ready = 1
	if err := h.kube.Update(ctx, gemma); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != true || field(body, "agentModel") != "cell-gemma" {
		t.Errorf("its model answers: %d %v", code, body)
	}
}

// Usage sums the gateway's token counts per account; the limit is stored
// and 0 takes it away.
func TestModelsUsageAndLimit(t *testing.T) {
	metrics, err := os.ReadFile("testdata/gateway-metrics.txt")
	if err != nil {
		t.Fatal(err)
	}
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(metrics) }))
	defer gw.Close()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}})
	h.server.ModelsMetrics = gw.URL
	if code, _ := h.do("GET", "/v0/models/usage", "agent", nil); code != 403 {
		t.Errorf("agent reads usage: %d", code)
	}
	code, body := h.do("GET", "/v0/models/usage", "admin", nil)
	// Per model with its answered requests; a failed one counts nothing, and
	// the speech model and the voice count requests alone (E-447).
	want := `[{"account":"app-wiki","inputTokens":40,"models":[` +
		`{"inputTokens":40,"model":"claude-opus-5-5","operation":"chat","outputTokens":7,"requests":1},` +
		`{"inputTokens":0,"model":"parakeet-tdt-0.6b-v3","operation":"transcription","outputTokens":0,"requests":4},` +
		`{"inputTokens":0,"model":"text-to-speech","operation":"speech","outputTokens":0,"requests":2}],"outputTokens":7},` +
		`{"account":"cell-agent","inputTokens":120,"models":[{"inputTokens":120,"model":"claude-opus-5-5","operation":"chat","outputTokens":21,"requests":3}],"outputTokens":21}]`
	if got, _ := json.Marshal(field(body, "accounts")); code != 200 || string(got) != want {
		t.Errorf("usage: %d %s", code, got)
	}

	if code, _ := h.do("PUT", "/v0/models", "admin", map[string]any{"apiKey": "k1"}); code != 200 {
		t.Fatalf("provider: %d", code)
	}
	if code, body := h.do("PUT", "/v0/models/routing", "admin", map[string]any{"tokensPerHour": 50000}); code != 200 || field(body, "tokensPerHour") != float64(50000) {
		t.Errorf("limit: %d %v", code, body)
	}
	var s corev1.Secret
	key := client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}
	if err := h.kube.Get(context.Background(), key, &s); err != nil || string(s.Data["tokensPerHour"]) != "50000" {
		t.Fatalf("stored %v %v", s.Data, err)
	}
	if code, _ := h.do("PUT", "/v0/models/routing", "admin", map[string]any{}); code != 200 {
		t.Errorf("no limit: %d", code)
	}
	if err := h.kube.Get(context.Background(), key, &s); err != nil || s.Data["tokensPerHour"] != nil {
		t.Errorf("limit stays %v %v", s.Data, err)
	}
}

// A cut-off sample is an error, not a crash.
func TestTokenUsageUnreadable(t *testing.T) {
	for _, in := range []string{
		`agentgateway_gen_ai_client_token_usage_sum{account="a",gen_ai_token_type="input"} `,
		`agentgateway_gen_ai_client_token_usage_sum{account="a",gen_ai_token_type="input"`,
		`agentgateway_gen_ai_client_token_usage_sum{account="a",gen_ai_token_type="input"} x`,
	} {
		if _, err := tokenSeries(strings.NewReader(in)); err == nil {
			t.Errorf("no error for %q", in)
		}
	}
}

// The first provider that costs money comes with a limit for the month, the
// one asked for or 50; nothing else changes a budget (E-897). One
// whose price nobody knows brings it too (E-935).
func TestFirstLimit(t *testing.T) {
	anthropic := map[string]any{"apiKey": "k1"}
	unknown := map[string]any{"name": "own", "provider": "openai", "baseUrl": "https://llm.example.com/v1", "model": "qwen3"}
	with := func(m map[string]any, monthly float64) map[string]any {
		out := map[string]any{"monthly": monthly}
		maps.Copy(out, m)
		return out
	}
	for name, c := range map[string]struct {
		before string // the budget
		has    []cell.ProviderView
		set    map[string]any
		code   int
		want   float64
	}{
		"by itself":               {set: anthropic, code: 200, want: 50},
		"asked for":               {set: with(anthropic, 20), code: 200, want: 20},
		"none wanted":             {set: with(anthropic, 0), code: 200, want: 0},
		"no price known":          {set: unknown, code: 200, want: 50},
		"asked for, no price":     {set: with(unknown, 20), code: 200, want: 20},
		"a server of their own":   {set: map[string]any{"name": "own", "provider": "openai", "baseUrl": "http://10.0.0.5:8000/v1", "model": "qwen3"}, code: 200, want: 0},
		"free, in the cell":       {set: map[string]any{"provider": "cell"}, code: 200, want: 0},
		"after a free one":        {has: []cell.ProviderView{{Name: "open", Provider: cell.ProviderCell, Model: cell.LocalModelPrefix + cell.DefaultOpenModel}}, set: anthropic, code: 200, want: 50},
		"not the first":           {has: []cell.ProviderView{{Name: "main", Provider: cell.ProviderOpenAI, BaseURL: "https://a.example.com/v1", Model: "m"}}, set: anthropic, code: 200, want: 0},
		"a budget there":          {before: `{"currency":"USD","monthly":300}`, set: anthropic, code: 200, want: 300},
		"another budget there":    {before: `{"currency":"USD","agents":{"ops":10}}`, set: anthropic, code: 200, want: 0},
		"less than nothing asked": {set: with(anthropic, -1), code: 400, want: 0},
	} {
		t.Run(name, func(t *testing.T) {
			budget := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}}
			if c.before != "" {
				budget.Data = map[string]string{cell.BudgetKey: c.before}
			}
			raw, err := json.Marshal(cell.ModelsView{Configured: len(c.has) > 0, Providers: c.has})
			if err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, budget, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: string(raw)}})
			if code, body := h.do("PUT", "/v0/models", "admin", c.set); code != c.code {
				t.Fatalf("set: %d %v", code, body)
			}
			if _, now := h.do("GET", "/v0/models/budget", "admin", nil); field(now, "monthly") != c.want && (c.want != 0 || field(now, "monthly") != nil) {
				t.Errorf("the month's limit: %v, want %v", field(now, "monthly"), c.want)
			} else if own, first := field(now, "ownApps"), c.code == 200 && len(c.has) == 0 && c.before == ""; (own == 5.0) != first {
				t.Errorf("a month for each person's own apps: %v, the first provider: %t", own, first)
			}
		})
	}
}

// An assistant lifts what AI may spend only once its person said yes to
// exactly that, also where the limit comes along with a provider (E-1481).
func TestAnAssistantLiftsNoLimitUnasked(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}, Data: map[string]string{cell.BudgetKey: `{"currency":"USD","monthly":50}`}})
	monthly := func() any {
		_, b := h.do("GET", "/v0/models/budget", "admin", nil)
		return field(b, "monthly")
	}
	for _, c := range []struct {
		monthly any
		confirm bool
		code    int
		want    float64
	}{
		{0, false, 409, 50}, {500, false, 409, 50}, {nil, false, 200, 50}, {40, false, 200, 40}, {60, true, 200, 60},
	} {
		body := map[string]any{"provider": "cell"}
		if c.monthly != nil {
			body["monthly"] = c.monthly
		}
		code, out := h.do("POST", "/v0/operations/setModels", "assistant", map[string]any{"body": body, "confirmed": c.confirm})
		if code != c.code || code == 409 && field(out, "code") != "needs-yes" || monthly() != c.want {
			t.Errorf("monthly %v, confirmed %v: %d %v, the limit is %v", c.monthly, c.confirm, code, out, monthly())
		}
	}
	// A plan says so before its first step runs, a link before they enter the key.
	step := func(body map[string]any) any {
		return map[string]any{"operation": map[string]any{"operation": "setModels", "body": body}}
	}
	lower, none := map[string]any{"provider": "cell", "monthly": 30}, map[string]any{"provider": "cell", "monthly": 0}
	if code, out := h.do("POST", "/v0/plans", "assistant", map[string]any{"steps": []any{step(lower), step(none)}}); code != 400 || monthly() != 60.0 {
		t.Errorf("a plan: %d %v, the limit is %v", code, out, monthly())
	}
	code, out := h.do("POST", "/v0/operations/setModels", "assistant", map[string]any{"body": map[string]any{"provider": "openai", "baseUrl": "http://llm.test/v1", "model": "qwen3", "monthly": 0}, "enter": []string{"apiKey"}})
	if yes, _ := field(out, "needsYes").(string); code != 202 || !strings.Contains(yes, "without a limit") {
		t.Errorf("a link: %d %v", code, out)
	}
}
