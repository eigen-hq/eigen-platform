package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
)

// What a provider has for the search: the cheapest first, no free ones and
// no variant of one that is there; a server of the company's own names all
// its models with a tag (E-483).
func TestEmbedders(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct {
		url, models, want string
	}{
		{"https://api.openai.com/v1", "gpt-5 text-embedding-3-large text-embedding-3-small text-embedding-ada-002", "text-embedding-3-small text-embedding-ada-002 text-embedding-3-large"},
		{"https://api.mistral.ai/v1", "mistral-large-latest codestral-embed mistral-embed", "mistral-embed codestral-embed"},
		{"https://generativelanguage.googleapis.com/v1beta/openai", "models/gemini-embedding-2 models/gemini-embedding-001", "models/gemini-embedding-001 models/gemini-embedding-2"},
		{"http://ollama.example:11434/v1", "qwen3:4b nomic-embed-text:latest", "nomic-embed-text:latest"},
		{"http://ollama.example:11434/v1", "x-embed x-embed:batch", "x-embed"},
		{"https://api.groq.com/openai/v1", "llama-3.3-70b-versatile", ""},
	} {
		var ms []cell.OfferedModel
		for _, m := range strings.Fields(c.models) {
			ms = append(ms, cell.OfferedModel{Name: m})
		}
		os, err := h.server.offers(cell.ProviderView{Provider: cell.ProviderOpenAI, BaseURL: c.url}, ms)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, o := range embedders(os) {
			got = append(got, o.Name)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %s", c.url, got, c.want)
		}
	}
}

// The two models suggested for a provider, on what the providers' lists
// said in December 2026: the newest of its price range, by no name
// (E-485).
func TestSuggest(t *testing.T) {
	type m struct {
		name     string
		created  int64
		in, out  float64
		kind     string
		toolless bool
	}
	openai := []m{{"gpt-6.2-astra", 38, 8, 40, "", false}, {"gpt-6.2-sol", 37, 2, 10, "", false}, {"gpt-6.2-sol-healthcare", 38, 2, 10, "", false}, {"gpt-6.1-terra", 30, 1, 5, "", false},
		{"gpt-6-luna", 20, 0.1, 0.5, "", false}, {"gpt-6-luna-2026-09-22", 20, 0.1, 0.5, "", false}, {"gpt-6-sol", 19, 2, 10, "", false}, {"gpt-5.4-nano", 5, 0.2, 1.25, "", false},
		{"gpt-audio-mini", 36, 0.6, 2.4, "", true}, {"text-embedding-3-small", 1, 0.02, 0, cell.ModelEmbeds, false}}
	many := []m{{"openai/gpt-6-sol", 19, 2, 10, "", false}, {"openai/gpt-6-luna", 20, 0.1, 0.5, "", false}, {"openai/gpt-6-luna:batch", 21, 0.05, 0.25, "", false}, {"qwen/qwen4-35b", 40, 0.02, 0.14, "", false}}
	// A next version at the price of the one before it, as Anthropic lists them.
	versions := []m{{"claude-sonnet-5", 30, 2, 10, "", false}, {"claude-sonnet-5-5", 40, 2, 10, "", false}, {"claude-sonnet-5-5-20261201", 41, 2, 10, "", false}, {"claude-opus-5", 25, 5, 25, "", false},
		{"claude-opus-5-5", 39, 4, 20, "", false}, {"claude-fable-5-2", 42, 8, 40, "", false}, {"claude-haiku-4-5-20251001", 10, 1, 5, "", false}, {"claude-haiku-5-5", 38, 0.1, 0.5, "", false}}
	for _, c := range []struct {
		name        string
		has         []m
		chosen      string
		usual, fast string
	}{
		{"one maker's, nothing chosen", openai, "", "gpt-6.2-sol", "gpt-6-luna"},
		{"the usual one an admin chose stays", openai, "gpt-6.2-astra", "gpt-6.2-astra", "gpt-6-luna"},
		{"a small one chosen has none below", openai, "gpt-6-luna", "gpt-6-luna", ""},
		{"many makers': only for the one chosen, of its maker", many, "openai/gpt-6-sol", "openai/gpt-6-sol", "openai/gpt-6-luna"},
		{"many makers', nothing chosen", many, "", "", ""},
		{"only cheap ones", []m{{"v4-pro", 9, 0.4, 1.5, "", false}, {"v4-flash", 8, 0.1, 0.2, "", false}, {"r1", 2, 0.5, 2.1, "", false}}, "", "v4-pro", "v4-flash"},
		{"the next version of one at its price", versions, "", "claude-sonnet-5-5", "claude-haiku-5-5"},
		{"one nobody lists", openai, "my-own", "my-own", ""},
	} {
		var os []offer
		for _, x := range c.has {
			o := offer{Name: x.name, Kind: cell.ModelChats, Input: new(x.in), Output: new(x.out), created: x.created, tools: !x.toolless}
			if x.kind != "" {
				o.Kind = x.kind
			}
			os = append(os, o)
		}
		if usual, fast := suggest(os, c.chosen); usual != c.usual || fast != c.fast {
			t.Errorf("%s: %q and %q, want %q and %q", c.name, usual, fast, c.usual, c.fast)
		}
	}
}

// An admin sees what a provider has and sets its fast model; agents and
// tasks ask for fast by name, and a budget holds for what answers it
// (E-485).
func TestFastModel(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}})
	var asked []cell.ModelProvider
	h.server.ListModels = func(_ context.Context, p cell.ModelProvider) ([]cell.OfferedModel, error) {
		asked = append(asked, p)
		return []cell.OfferedModel{{Name: "claude-opus-5-5", Created: 5}, {Name: "claude-haiku-5-5", Created: 6}}, nil
	}
	code, body := h.do("POST", "/v0/models/offered", "admin", map[string]any{"provider": "anthropic", "apiKey": "k1"})
	if code != 200 || field(body, "usual") != "claude-opus-5-5" || field(body, "fast") != "claude-haiku-5-5" || len(asked) != 1 || asked[0].APIKey != "k1" {
		t.Fatalf("asked before it is set: %d %v, %v", code, body, asked)
	}
	// The one a cell takes by itself is suggested, also where a dearer one is
	// newer; a chosen one stays (E-778).
	h.server.ListModels = func(context.Context, cell.ModelProvider) ([]cell.OfferedModel, error) {
		return []cell.OfferedModel{{Name: cell.DefaultModel, Created: 5}, {Name: "claude-opus-5-6", Created: 7}, {Name: "claude-haiku-5-5", Created: 6}}, nil
	}
	for chosen, want := range map[string]string{"": cell.DefaultModel, "claude-opus-5-6": "claude-opus-5-6"} {
		if code, body := h.do("POST", "/v0/models/offered", "admin", map[string]any{"apiKey": "k1", "model": chosen}); code != 200 || field(body, "usual") != want || field(body, "fast") != "claude-haiku-5-5" {
			t.Errorf("suggested with %q chosen: %d %v", chosen, code, body)
		}
	}
	for _, token := range []string{"agent", "viewer", "auditor"} {
		if code, _ := h.do("POST", "/v0/models/offered", token, map[string]any{"apiKey": "k"}); code != 403 {
			t.Errorf("%s asks a provider: %d", token, code)
		}
	}

	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"apiKey": "k1", "fast": "cell-x"}); code != 400 {
		t.Errorf("a model of the cell as the provider's fast one: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"name": "fast", "apiKey": "k1"}); code != 400 {
		t.Errorf("a provider named fast: %d %v", code, body)
	}
	set := map[string]any{"name": "claude", "apiKey": "k1", "model": "claude-opus-5-5", "fast": "claude-haiku-5-5"}
	// A budget an admin saves while the provider answers stays.
	h.server.AskModel = func(_ context.Context, _ cell.ModelProvider, model string) error {
		if model == "claude-haiku-5-5" {
			return nil
		}
		if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "knowledge": 7}); code != 200 {
			t.Errorf("the budget meanwhile: %d %v", code, body)
		}
		return nil
	}
	code, body = h.do("PUT", "/v0/models", "admin", set)
	if code != 200 || field(body.(map[string]any)["providers"].([]any)[0], "fast") != "claude-haiku-5-5" {
		t.Fatalf("set: %d %v", code, body)
	}
	var s corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, &s); err != nil || string(s.Data["claude.fast"]) != "claude-haiku-5-5" {
		t.Errorf("settings %v, %v", s.Data, err)
	}
	// Both prices went into the budget, so one can be set at once.
	code, body = h.do("GET", "/v0/models/budget", "admin", nil)
	if code != 200 || field(body, "knowledge") != 7.0 || field(body, "prices", "claude-haiku-5-5", "output") != 0.5 || field(body, "prices", "claude-opus-5-5", "output") != 20.0 {
		t.Errorf("prices: %d %v", code, body)
	}

	// The operator tells the settings and what the provider has.
	m := cell.ReadModels(s.Data)
	tell := func(m cell.Models) {
		t.Helper()
		v := m.View()
		v.Configured = true
		raw, _ := json.Marshal(v)
		offered, _ := json.Marshal(cell.Offered{From: v.Providers[0].From(), Models: []cell.OfferedModel{{Name: "claude-opus-5-5", Created: 5}, {Name: "claude-haiku-5-5", Created: 6}}})
		if err := h.server.shared().PutState(ctx, modelsSaved, nil); err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string]map[string]string{cell.ModelsStatus: {cell.ModelsStatusKey: string(raw)}, cell.ModelsOffered: {"claude": string(offered)}} {
			cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
			_ = h.kube.Delete(ctx, cm.DeepCopy())
			if err := h.kube.Create(ctx, cm); err != nil {
				t.Fatal(err)
			}
		}
	}
	tell(m)
	if code, body := h.do("GET", "/v0/models/offered", "admin", nil); code != 200 || field(body.([]any)[0], "fast") != "claude-haiku-5-5" || len(field(body.([]any)[0], "models").([]any)) != 2 {
		t.Errorf("what it has: %d %v", code, body)
	}
	if code, body := h.do("PATCH", "/v0/agents/ops", "admin", map[string]any{"model": "fast"}); code != 200 || field(body, "model") != "fast" {
		t.Fatalf("an agent on fast: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "agentModel") != "fast" || field(body, "configured") != true || field(body, "budgetReached") != "" {
		t.Errorf("what the agent calls: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "ask", "input": "How many apps run?", "model": "fast"}); code != 201 || field(body, "model") != "fast" {
		t.Errorf("a task on fast: %d %v", code, body)
	}

	// A budget in US dollars takes the list's prices of the models it
	// leaves out, so nobody types what is known.
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "agents": map[string]any{"ops": 5}}); code != 200 || field(body, "prices", "claude-haiku-5-5", "output") != 0.5 || field(body, "prices", "claude-opus-5-5", "output") != 20.0 {
		t.Errorf("a budget without prices: %d %v", code, body)
	}
	// In euros too, a little above the rate of the day, and a price an admin
	// types stays (E-935).
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "EUR", "agents": map[string]any{"ops": 5}, "prices": map[string]any{"claude-opus-5-5": map[string]any{"input": 3, "output": 19}}}); code != 200 || field(body, "prices", "claude-haiku-5-5", "output") != (modelprices.Price{Output: 0.5}).In("EUR").Output || field(body, "prices", "claude-opus-5-5", "output") != 19.0 {
		t.Errorf("a budget in euros: %d %v", code, body)
	}
	m.Providers[0].Fast = ""
	tell(m)
	if code, body := h.do("GET", "/v0/models", "agent", nil); code != 200 || field(body, "configured") != true || field(body, "budgetReached") != "" {
		t.Errorf("without a fast model the usual one answers: %d %v", code, body)
	}
}
