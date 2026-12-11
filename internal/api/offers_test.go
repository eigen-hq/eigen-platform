package api

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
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
