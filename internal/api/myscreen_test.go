package api

import (
	"context"
	"encoding/json"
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		q := r.URL.Query()
		if r.Header.Get("Authorization") != "Bearer k1" {
			t.Errorf("%s without the key", r.URL)
		}
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, deskAt) {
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
