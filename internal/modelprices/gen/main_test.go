package main

import (
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/modelprices"
)

func TestTrim(t *testing.T) {
	list := `{
 "sample_spec": {"litellm_provider": "one of https://docs.litellm.ai/docs/providers", "mode": "one of chat"},
 "claude-x": {"litellm_provider": "anthropic", "mode": "chat", "input_cost_per_token": 3e-06, "output_cost_per_token": 1.5e-05,
  "cache_read_input_token_cost": 3e-07, "cache_creation_input_token_cost": 3.75e-06, "max_tokens": 8192},
 "gpt-y": {"litellm_provider": "openai", "mode": "chat", "supports_function_calling": true, "input_cost_per_token": 2.5e-06, "output_cost_per_token": 1e-05},
 "text-embedding-z": {"litellm_provider": "openai", "mode": "embedding", "input_cost_per_token": 1e-07},
 "azure/gpt-y": {"litellm_provider": "openai", "mode": "chat", "input_cost_per_token": 1e-06, "output_cost_per_token": 1e-06},
 "mistral/embed-m": {"litellm_provider": "mistral", "mode": "embedding", "input_cost_per_token": 1e-07, "deprecation_date": "2027-01-31"},
 "other-model": {"litellm_provider": "nobody", "mode": "chat", "input_cost_per_token": 1e-06, "output_cost_per_token": 1e-06},
 "unpriced": {"litellm_provider": "anthropic", "mode": "chat"}
}`
	got, err := Trim([]byte(list))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || len(got["anthropic"]) != 1 || len(got["openai"]) != 2 || len(got["mistral"]) != 1 {
		t.Fatalf("kept: %v", got)
	}
	if p := got["anthropic"]["claude-x"]; p != (modelprices.Price{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75}) {
		t.Errorf("claude-x: %+v", p)
	}
	if p := got["openai"]["gpt-y"]; p != (modelprices.Price{Input: 2.5, Output: 10, Tools: true}) {
		t.Errorf("gpt-y: %+v", p)
	}
	if p := got["mistral"]["embed-m"]; p != (modelprices.Price{Input: 0.1, Mode: modelprices.Embedding, Until: "2027-01-31"}) {
		t.Errorf("embed-m: %+v", p)
	}
}

func TestRates(t *testing.T) {
	r, err := Rates([]byte(`<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
<Cube><Cube time='2026-12-29'><Cube currency='USD' rate='1.0662'/><Cube currency='JPY' rate='173.57'/></Cube></Cube></gesmes:Envelope>`))
	if err != nil || r.Date != "2026-12-29" || r.PerEuro["EUR"] != 1 || r.PerEuro["USD"] != 1.0662 || r.PerEuro["JPY"] != 173.57 {
		t.Errorf("read: %+v %v", r, err)
	}
	if _, err := Rates([]byte(`<html></html>`)); err == nil {
		t.Error("a page without rates passes")
	}
}
