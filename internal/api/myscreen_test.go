package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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

// A person watches the screen of their assistant, takes it over and gives it
// back; the picture passes as it comes and ends with the window.
func TestMyScreen(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	const view = "window-0001"
	var mu sync.Mutex
	hands, typed, pieces, off := "assistant", "", []string{"RFB 003.008\n", "", "picture"}, false
	const waits, other = "talk-aaaaaaaaaaaaaaaa", "talk-bbbbbbbbbbbbbbbb"
	last, went := "Sign in for me, please: [Take over](https://start.example.com/screen)", []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		q := r.URL.Query()
		if r.Header.Get("Authorization") != "Bearer k1" {
			t.Errorf("%s without the key", r.URL)
		}
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, deskAt) {
		case "GET /api/sessions":
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"%s","last_active":%d},{"id":"%s","last_active":%d}]}`, other, h.server.now().Unix(), waits, h.server.now().Unix())
		case "GET /api/sessions/" + other + "/messages":
			_, _ = io.WriteString(w, `{"data":[{"role":"user","content":"Thanks"},{"role":"assistant","content":"Gladly."}]}`)
		case "GET /api/sessions/" + waits + "/messages":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"role": "user", "content": "Order paper"}, {"role": "assistant", "content": last}}})
		case "POST /v1/runs":
			went = append(went, string(body))
			_, _ = io.WriteString(w, `{"run_id":"run_1"}`)
		case "GET /v1/runs/run_1":
			_, _ = io.WriteString(w, `{"status":"running"}`)
		case "PUT /screen":
			hands = map[bool]string{true: "you", false: "assistant"}[strings.Contains(string(body), "true")]
			fallthrough
		case "GET /screen":
			_ = json.NewEncoder(w).Encode(map[string]any{"on": true, "hands": hands})
		case "GET /screen/picture":
			switch {
			case off:
				w.WriteHeader(http.StatusServiceUnavailable)
			case len(pieces) == 0:
				w.WriteHeader(http.StatusGone)
			case (q.Get("new") == "1") != (len(pieces) == 3) || q.Get("view") != view || q.Get("n") != "1":
				t.Errorf("asked for %s with %d left", r.URL, len(pieces))
			default:
				if pieces[0] == "" {
					w.WriteHeader(http.StatusNoContent)
				}
				_, _ = io.WriteString(w, pieces[0])
				pieces = pieces[1:]
			}
		case "POST /screen/input":
			if q.Get("n") != "1" {
				w.WriteHeader(http.StatusGone)
				return
			}
			typed += string(body)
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
	const at = "/v0/me/assistant/screen"
	is := func(who, method, path, body string, want int, holds string) {
		t.Helper()
		req := httptest.NewRequest(method, at+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		rec := httptest.NewRecorder()
		h.server.Handler().ServeHTTP(rec, req)
		if rec.Code != want || !strings.Contains(rec.Body.String(), holds) {
			t.Errorf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
	}
	is("none", "GET", "", "", 200, `"hands":"assistant"`)
	is("none", "PUT", "/"+view, `{"yours":true}`, 200, `"hands":"you"`)
	// Given back, the assistant goes on where it waited for them, once (E-1651).
	is("none", "PUT", "/"+view, `{"yours":false}`, 200, `"talk":"`+waits+`"`)
	is("none", "PUT", "/"+view, `{"yours":false}`, 200, `"talk":"`+waits+`"`)
	mu.Lock()
	if len(went) != 1 || !strings.Contains(went[0], waits) || !strings.Contains(went[0], "go on") {
		t.Errorf("it goes on with %q", went)
	}
	last = "The paper is ordered."
	mu.Unlock()
	is("none", "PUT", "/"+view, `{"yours":false}`, 200, `{"on":true,"hands":"assistant"}`)
	is("none", "PUT", "/short", `{"yours":true}`, 400, "window is not known")
	is("none", "GET", "/"+view+"/picture?n=1", "", 200, "RFB 003.008\npicture")
	is("none", "GET", "/"+view+"/picture?n=1", "", 410, "The picture stopped")
	is("none", "POST", "/"+view+"/input?n=1", "\x04key", 204, "")
	is("none", "POST", "/"+view+"/input?n=2", "late", 410, "The picture stopped")
	if typed != "\x04key" {
		t.Errorf("typed %q", typed)
	}
	mu.Lock()
	off = true
	mu.Unlock()
	is("none", "GET", "/"+view+"/picture?n=1", "", 503, "does not come on")
	// Nobody else has a way to it, whatever their role.
	is("admin", "GET", "/"+view+"/picture?n=1", "", 404, "no assistant")
}
