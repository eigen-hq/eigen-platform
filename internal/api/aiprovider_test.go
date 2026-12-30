package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A new key that gets no answer says which it is, with the page in the
// account there that ends it, and nothing is saved (E-1138).
func TestNewProviderSaysWhatIsWrong(t *testing.T) {
	openai := map[string]any{"name": "openai", "provider": "openai", "baseUrl": "https://api.openai.com/v1", "apiKey": "k1", "model": "big", "fast": "small"}
	other := map[string]any{"name": "other", "provider": "openai", "baseUrl": "https://ai.example.com/v1", "apiKey": "k1", "model": "big"}
	own := map[string]any{"name": "own", "provider": "openai", "baseUrl": "http://gpu.lan:8000/v1", "model": "big"}
	no := func(why string, status int) error {
		return &cell.ProviderRefusal{Why: why, Host: "api.openai.com", Status: status}
	}
	for name, c := range map[string]struct {
		set map[string]any
		// big and small are what the two models answer, list what the list does.
		big, small, list error
		code             int
		says, error      string
		// next is the first step and the operation that does or shows it.
		next, operation string
	}{
		"both answer":               {set: openai, code: 200},
		"a wrong key":               {openai, no(cell.NoKey, 401), no(cell.NoKey, 401), nil, 400, "ai-key", "OpenAI does not take this key", "Make a new key at OpenAI.", "getStepElsewhere"},
		"no credit":                 {openai, no(cell.NoCredit, 429), nil, nil, 400, "ai-credit", "Your account at OpenAI has no credit", "Add credit at OpenAI.", "getStepElsewhere"},
		"no credit somewhere else":  {other, no(cell.NoCredit, 402), nil, nil, 400, "ai-credit", "Your account at the provider has no credit", "Add credit at the provider.", "getStepElsewhere"},
		"too few rights":            {openai, no(cell.NoRights, 403), nil, nil, 400, "ai-rights", "This key has too few rights", "Make a key with all rights at OpenAI.", "getStepElsewhere"},
		"its fast model is closed":  {openai, nil, no(cell.NoModel, 404), nil, 400, "ai-model", "OpenAI does not answer with small", "Choose another model.", "askOfferedModels"},
		"it refuses for itself":     {openai, no(cell.NoReason, 400), nil, nil, 400, "ai-refused", "OpenAI does not answer with big", "Choose another model.", "askOfferedModels"},
		"nothing of the kind":       {other, no(cell.NoPlace, 404), nil, nil, 400, "ai-address", "There is no AI at this address", "Compare the address with the one your provider names.", ""},
		"an outage":                 {openai, no(cell.Down, 503), nil, nil, 502, "ai-down", "OpenAI does not answer right now", "Try again in a few minutes.", ""},
		"nobody at that address":    {other, errors.New("no route to host"), nil, nil, 502, "ai-down", "The AI provider does not answer", "Check the address for a typo, or try again in a few minutes.", ""},
		"one of their own loads":    {own, fmt.Errorf("asked: %w", context.DeadlineExceeded), nil, nil, 200, "", "", "", ""},
		"one of their own is off":   {own, nil, nil, errors.New("connection refused"), 502, "ai-down", "The AI provider does not answer", "Check the address for a typo, or try again in a few minutes.", ""},
		"one of their own lacks it": {own, no(cell.NoModel, 404), nil, nil, 400, "ai-model", "The AI provider does not answer with big", "Choose another model.", "askOfferedModels"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}})
			h.server.ListModels = func(context.Context, cell.ModelProvider) ([]cell.OfferedModel, error) { return nil, c.list }
			h.server.AskModel = func(_ context.Context, _ cell.ModelProvider, model string) error {
				return map[string]error{"big": c.big, "small": c.small}[model]
			}
			code, body := h.do("PUT", "/v0/models", "admin", c.set)
			if code != c.code {
				t.Fatalf("%d %v", code, body)
			}
			if c.code == 200 {
				return
			}
			steps, _ := field(body, "next").([]any)
			if field(body, "code") != c.says || field(body, "error") != c.error || len(steps) == 0 {
				t.Fatalf("says %v", body)
			}
			step := steps[0].(map[string]any)
			if op, _ := step["operation"].(string); step["text"] != c.next || op != c.operation {
				t.Errorf("the step is %v", step)
			}
			// Trouble of the provider is no fault of the key.
			if c.says == "ai-down" && !strings.Contains(field(body, "detail").(string), "Your key is not the reason") {
				t.Errorf("why: %v", field(body, "detail"))
			}
		})
	}
}

// The first setup and a refusal call the known providers the same.
func TestProviderNames(t *testing.T) {
	setup, err := os.ReadFile("../../console/src/lib/keyhelp.ts")
	if err != nil {
		t.Fatal(err)
	}
	for host, name := range providerNames {
		if !strings.Contains(string(setup), `title: "`+name+`"`) {
			t.Errorf("the setup does not name %s", name)
		}
		if countryOf(host) == "" {
			t.Errorf("no country for %s", host)
		}
	}
	if n := strings.Count(string(setup), "title: \""); n != len(providerNames) {
		t.Errorf("the setup knows %d providers, a refusal %d", n, len(providerNames))
	}
}
