package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What an assistant laid ready waits first in its person's list; their yes
// goes on as a conversation, counts once, and is done when that one ends
// (E-1652).
func TestMyWork(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	const talk = "talk-0selfaaaaaaaaaaa"
	at := float64(h.server.now().Unix())
	piece := map[string]any{"id": "w1", "state": "waits", "title": "Answer to Weber", "text": "Wednesday suits me.", "yes": "Send", "app": "office", "asked": false, "at": at}
	var mu sync.Mutex
	run, said, away := "running", []string{}, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		out := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, deskAt) {
		case "GET /work":
			out(map[string]any{"work": []any{map[string]any{"id": "w0", "state": "done", "title": "Tidied the notes", "at": at - 60, "again": 1798700400.0}, piece}, "runs": []any{map[string]any{"id": "j1", "title": "Through the day", "at": "2026-12-29T11:00:00+01:00"}}})
		case "POST /work":
			switch {
			case r.URL.Query().Get("id") != "w1":
				w.WriteHeader(http.StatusNotFound)
			case in["answer"] == "over":
				piece["state"], piece["why"] = "waits", map[string]string{"asks": "Send to Weber?"}
			case in["answer"] == "back":
				piece["state"], piece["why"] = "waits", map[string]string{"how": in["why"]}
			case piece["state"] != "waits":
				w.WriteHeader(http.StatusConflict)
			default:
				piece["state"], piece["talk"] = "running", talk
				delete(piece, "why")
			}
			out(piece)
		case "DELETE /work":
			w.WriteHeader(http.StatusOK)
		case "POST /v1/runs":
			if away {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			said = append(said, in["session_id"]+": "+in["input"])
			out(map[string]string{"run_id": "run_1"})
		case "GET /v1/runs/run_1":
			out(map[string]string{"status": run})
		case "GET /api/sessions":
			out(map[string]any{"data": []any{}})
		case "GET /api/sessions/" + talk + "/messages":
			out(map[string]any{"data": []any{map[string]any{"role": "user", "content": "Yes"}, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "c", "function": map[string]string{"name": "mcp__cell__callAppTool", "arguments": "{}"}}}}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	h.server.Apps = srv.URL
	raw, err := os.ReadFile("../../catalog/hermes/manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	app := &cellv1.App{}
	if err := yaml.Unmarshal(raw, app); err != nil {
		t.Fatal(err)
	}
	app.Name, app.UID, app.Spec.Title, app.Spec.Owner, app.Spec.Assistant = "assistant-none", "u-mine", "Mika", "none-user", &cellv1.AssistantSettings{}
	if err := h.kube.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-none", Name: cell.AssistantKeySecret}, Data: map[string][]byte{cell.AssistantKey: []byte("k1")}}); err != nil {
		t.Fatal(err)
	}
	is := func(method, path, body string, want int, holds ...string) {
		t.Helper()
		req := httptest.NewRequest(method, "/v0/me/assistant/work"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer none")
		rec := httptest.NewRecorder()
		h.server.Handler().ServeHTTP(rec, req)
		got, from := rec.Body.String(), 0
		for _, x := range holds {
			i := strings.Index(got[from:], x)
			if i < 0 {
				t.Errorf("%s %s lacks %s in its place: %s", method, path, x, got)
				return
			}
			from += i
		}
		if rec.Code != want {
			t.Errorf("%s %s: %d %s", method, path, rec.Code, got)
		}
	}
	is("GET", "", "", 200, `"id":"w1","state":"waits"`, `"yes":"Send"`, `"id":"j1","state":"running"`, `"id":"w0","state":"done"`, `"again":"2026-12-31T07:00:00Z"`)
	is("POST", "/w1/answer", `{}`, 400, "not clear what you want")
	is("POST", "/w9/answer", `{"yes":true}`, 404, "not there any more")
	// What did not reach it still waits.
	mu.Lock()
	away = true
	mu.Unlock()
	is("POST", "/w1/answer", `{"yes":true}`, 503)
	mu.Lock()
	away = false
	mu.Unlock()
	is("POST", "/w1/answer", `{"yes":true,"text":"and thank him"}`, 200, `"state":"running"`, `"talk":"`+talk+`"`)
	is("POST", "/w1/answer", `{"yes":false}`, 409, "already-answered")
	mu.Lock()
	if len(said) != 1 || said[0] != talk+": Yes, do it. and thank him" {
		t.Errorf("it heard %q", said)
	}
	mu.Unlock()
	is("GET", "", "", 200, `"id":"w1","state":"running"`, `"now":{"name":"callAppTool"`)
	mu.Lock()
	run = "completed"
	mu.Unlock()
	// What the app still asks was not done, whatever the conversation says (E-1659).
	is("GET", "", "", 200, `"id":"w1","state":"waits"`, `"why":"Not done yet. The app asks: Send to Weber?"`, `"id":"j1"`)
	mu.Lock()
	piece["state"], run = "running", "failed"
	delete(piece, "why")
	mu.Unlock()
	is("POST", "/w1/answer", `{"yes":true}`, 409)
	mu.Lock()
	piece["state"] = "waits"
	mu.Unlock()
	is("POST", "/w1/answer", `{"yes":true}`, 200, `"state":"running"`)
	is("GET", "", "", 200, `"id":"w1","state":"waits"`, `"why":"That did not work. The conversation says why."`)
	is("DELETE", "/w1", "", 204)
}
