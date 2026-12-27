//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An open model the cell runs itself, from the list to its first answer
// (E-1560): it downloads, answers as the cell's model and with a tool, stays
// while it is needed, and one whose file does not exist says so in words. It
// fetches over a gigabyte and thinks on every core, so only who asks runs it:
//
//	OPEN_MODEL=qwen-3-5-2b make e2e-world RUN=TestOpenModel
func TestOpenModel(t *testing.T) {
	name := os.Getenv("OPEN_MODEL")
	if name == "" {
		t.Skip("OPEN_MODEL names no model to download")
	}
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	if inWorld {
		resp, err := http.Post(os.Getenv("WORLD_CONTROL")+"/real?namespace="+url.QueryEscape(cell.ModelPrefix), "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if readBody(t, resp); resp.StatusCode/100 != 2 {
			t.Fatal(resp.Status)
		}
	}
	model := func(name string) any {
		for _, m := range admin.do(t, http.MethodGet, "/v0/models/cell", nil, http.StatusOK).([]any) {
			if field(m, "name") == name {
				return m
			}
		}
		return nil
	}

	if !inWorld { // nothing there has a public address, the only kind the API reads
		found := admin.do(t, http.MethodGet, "/v0/models/open?link="+url.QueryEscape("https://huggingface.co/Qwen/Qwen3.5-2B"), nil, http.StatusOK).([]any)
		if file, _ := field(found[0], "file").(string); len(found) != 1 || !strings.HasSuffix(file, ".gguf") || strings.Contains(file, "/main/") {
			t.Errorf("by the link to its page: %v", found)
		}
	}

	admin.do(t, http.MethodPut, "/v0/models/cell/e2e-gone", map[string]any{"file": "https://huggingface.co/acme/none/resolve/main/none.gguf", "memory": "1Gi", "storage": "1Gi"}, http.StatusOK)
	t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/models/cell/e2e-gone", nil) })
	waitFor(t, 5*time.Minute, func() error {
		m := model("e2e-gone")
		said, _ := field(m, "problem").(string)
		return check(strings.HasPrefix(said, "Its file does not come."), "a file that is not there: %v", m)
	})
	admin.do(t, http.MethodDelete, "/v0/models/cell/e2e-gone", nil, http.StatusNoContent)

	admin.do(t, http.MethodPut, "/v0/models", map[string]any{"provider": "cell", "model": name}, http.StatusOK)
	start := time.Now()
	waitFor(t, 15*time.Minute, func() error {
		m := model(name)
		return check(field(m, "ready") == 1.0 && field(m, "main") == true, "not there yet: %v", m)
	})
	t.Logf("%s downloaded and started in %s", name, time.Since(start).Round(time.Second))
	if code, body := admin.call(t, http.MethodDelete, "/v0/models/cell/"+name, nil); code != http.StatusConflict {
		t.Errorf("removed while the cell thinks with it: %d %s", code, body)
	}

	key := field(admin.do(t, http.MethodPost, "/v0/models/keys", map[string]any{"name": "e2e-open"}, http.StatusCreated), "key").(string)
	t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/models/keys/e2e-open", nil) })
	type answer struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Calls   []struct {
					Function struct{ Name, Arguments string } `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	ask := func(body map[string]any) (int, string, answer) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, "https://"+tc.cfg.Host("models")+"/v1/chat/completions", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		var out answer
		resp, err := tc.hc.Do(req)
		if err != nil {
			return 0, err.Error(), out
		}
		data := readBody(t, resp)
		_ = json.Unmarshal([]byte(data), &out)
		return resp.StatusCode, data, out
	}
	question := map[string]any{"model": cell.ModelAlias, "temperature": 0, "max_tokens": 40,
		"messages": []any{map[string]any{"role": "user", "content": "Wie heißt die Hauptstadt von Frankreich? Antworte mit einem Satz."}}}
	waitFor(t, 3*time.Minute, func() error {
		code, raw, out := ask(question)
		return check(code == http.StatusOK && len(out.Choices) == 1 && strings.Contains(out.Choices[0].Message.Content, "Paris"), "no answer yet: %d %.300s", code, raw)
	})
	question["messages"] = []any{map[string]any{"role": "user", "content": "Restart the app called wiki."}}
	question["tools"] = []any{map[string]any{"type": "function", "function": map[string]any{"name": "restartApp", "description": "Restarts an app.",
		"parameters": map[string]any{"type": "object", "required": []string{"name"}, "properties": map[string]any{"name": map[string]any{"type": "string"}}}}}}
	code, raw, out := ask(question)
	if code != http.StatusOK || len(out.Choices) != 1 || len(out.Choices[0].Message.Calls) != 1 || out.Choices[0].Message.Calls[0].Function.Name != "restartApp" || !strings.Contains(out.Choices[0].Message.Calls[0].Function.Arguments, "wiki") {
		t.Errorf("asked to use a tool: %d %.500s", code, raw)
	}
}
