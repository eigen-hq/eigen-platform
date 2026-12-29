package cell

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A provider's list is asked for where the gateway sends, with its key, and
// read in each shape providers have it.
func TestListModels(t *testing.T) {
	var asked []string
	answers := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		if r.Header.Get("x-api-key") == "bad" || r.Header.Get("Authorization") == "Bearer bad" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"key bad"}`))
			return
		}
		if answers[r.URL.RequestURI()] == "400" {
			w.WriteHeader(http.StatusBadRequest)
		}
		_, _ = w.Write([]byte(answers[r.URL.RequestURI()]))
	}))
	defer srv.Close()
	list := func(p ModelProvider) string {
		t.Helper()
		ms, err := p.List(context.Background())
		if err != nil {
			return err.Error()
		}
		var out []string
		for _, m := range ms {
			s := fmt.Sprintf("%s %s %d", m.Name, m.Kind, m.Created)
			if m.Input != nil && m.Output != nil {
				s += fmt.Sprintf(" %v/%v", *m.Input, *m.Output)
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}
	openai := ModelProvider{Provider: ProviderOpenAI, BaseURL: srv.URL + "/v1", APIKey: "k"}
	for name, c := range map[string]struct {
		p       ModelProvider
		answers map[string]string
		want    string
	}{
		"Anthropic's names its day": {ModelProvider{Provider: ProviderAnthropic, BaseURL: srv.URL, APIKey: "k"},
			map[string]string{"/v1/models?limit=1000": `{"data":[{"type":"model","id":"claude-a","created_at":"2026-01-01T00:00:00Z","capabilities":{"batch":{"supported":true}}}]}`}, "claude-a  1767225600"},
		"OpenAI's says nothing of a kind": {openai,
			map[string]string{"/v1/models": `{"object":"list","data":[{"id":"gpt-b","object":"model","created":5,"owned_by":"o"},{"id":"gpt-a","created":4}]}`}, "gpt-a  4, gpt-b  5"},
		"one with capabilities": {openai,
			map[string]string{"/v1/models": `{"data":[{"id":"small","capabilities":{"completion_chat":true}},{"id":"embed","capabilities":{"embedding":true}},{"id":"ocr","capabilities":{"ocr":true}}]}`},
			"embed embedding 0, ocr  0, small chat 0"},
		"a bare list with types and fields of another shape": {openai,
			map[string]string{"/v1/models": `[{"id":"x","type":"embedding","capabilities":["a"],"pricing":{"prompt":1}},{"id":"y","type":"chat"},{"name":"no id"}]`}, "x embedding 0, y chat 0"},
		"one that lists its embeddings when asked": {openai,
			map[string]string{"/v1/models": `{"data":[{"id":"m/talks","architecture":{"output_modalities":["text"]},"pricing":{"prompt":"0.0000015","completion":"0.0000075"}},{"id":"m/paints","architecture":{"output_modalities":["image","text"]}}]}`,
				"/v1/models?output_modalities=all": `{"data":[{"id":"m/talks","architecture":{"output_modalities":["text"]},"pricing":{"prompt":"0.0000015","completion":"0.0000075"}},{"id":"m/paints","architecture":{"output_modalities":["image","text"]}},{"id":"m/films","architecture":{"output_modalities":["video"]}},{"id":"m/embeds","architecture":{"output_modalities":["embeddings"]},"pricing":{"prompt":"0.000000004","completion":"0"}}]}`},
			"m/embeds embedding 0 0.004/0, m/films video 0, m/paints image 0, m/talks chat 0 1.5/7.5"},
		"one that does not know that question": {openai,
			map[string]string{"/v1/models": `{"data":[{"id":"talks","architecture":{"output_modalities":["text"]}}]}`, "/v1/models?output_modalities=all": "400"}, "talks chat 0"},
		"prices that are none": {openai,
			map[string]string{"/v1/models": `{"data":[{"id":"a","pricing":{"prompt":"NaN","completion":"1e30"}},{"id":"b","pricing":{"prompt":"-1","completion":"Inf"}}]}`}, "a  0, b  0"},
		"one that answers no list":         {openai, map[string]string{"/v1/models": "ok"}, ""},
		"a key refused, without its words": {ModelProvider{Provider: ProviderOpenAI, BaseURL: srv.URL + "/v1", APIKey: "bad"}, nil, strings.TrimPrefix(srv.URL, "http://") + " refused the key (401)"},
	} {
		asked, answers = nil, c.answers
		if got := list(c.p); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if len(asked) != max(1, len(c.answers)) {
			t.Errorf("%s: asked %v", name, asked)
		}
	}
}

// A server of the company's own costs nothing per token; one on the
// internet does (E-935).
func TestProviderNear(t *testing.T) {
	for url, want := range map[string]bool{
		"http://10.0.0.5:8000/v1": true, "http://192.168.1.4/v1": true, "http://100.101.7.3:11434/v1": true, "http://[fd00::5]/v1": true, "http://gpu:8000/v1": true,
		"http://llm.office.lan/v1": true, "http://vllm.ai.svc.cluster.local/v1": true,
		"https://api.openai.com/v1": false, "https://llm.example.com/v1": false, "https://8.8.8.8/v1": false, "": false,
	} {
		if got := (ProviderView{Provider: ProviderOpenAI, BaseURL: url}).Near(); got != want {
			t.Errorf("%q: %v", url, got)
		}
	}
	if (ProviderView{Provider: ProviderAnthropic}).Near() || !(ProviderView{Provider: ProviderCell}).Near() {
		t.Error("a provider by its kind")
	}
}
