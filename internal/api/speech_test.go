package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// record posts a recording as the console does and checks the exchange
// against the OpenAPI document.
func (h *harness) record(token, kind string, rec []byte) (int, map[string]any) {
	h.t.Helper()
	req, _ := http.NewRequest("POST", h.srv.URL+"/v0/transcriptions", bytes.NewReader(rec))
	req.Header.Set("Content-Type", kind)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	h.validate(req, rec, resp, data)
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		h.t.Fatalf("invalid JSON %q", data)
	}
	return resp.StatusCode, out
}

func TestTranscribe(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	type got struct{ file, name, model, format string }
	var seen []got
	status := http.StatusOK
	speech := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.ParseMultipartForm(1<<20) != nil {
			t.Errorf("speech server got %s %s", r.Method, r.URL)
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(f)
		seen = append(seen, got{string(data), hdr.Filename, r.FormValue("model"), r.FormValue("response_format")})
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"task":"transcribe","language":"en","duration":2.5,"text":"  Restart the notes app. Now. ",`+
			`"segments":[{"id":0,"seek":0,"start":0.4,"end":1.9,"text":" Restart the notes app.","tokens":[1]},{"id":1,"start":1.9,"end":2.5,"text":" Now."}]}`)
	}))
	t.Cleanup(speech.Close)
	h.server.Speech = speech.URL

	code, out := h.record("admin", "audio/webm;codecs=opus", []byte("opus frames"))
	want := map[string]any{"text": "Restart the notes app. Now.", "segments": []any{
		map[string]any{"start": 0.4, "end": 1.9, "text": "Restart the notes app."},
		map[string]any{"start": 1.9, "end": 2.5, "text": "Now."},
	}}
	if code != 200 || !reflect.DeepEqual(out, want) {
		t.Fatalf("transcribe: %d %v", code, out)
	}
	if len(seen) != 1 || seen[0] != (got{"opus frames", "speech.webm", cell.SpeechModelName, "verbose_json"}) {
		t.Fatalf("the speech server got %+v", seen)
	}
	// Switched off, it says so and who switches it on, and asks no model.
	off := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExtrasState}, Data: map[string]string{cell.ScanStateKey: `{"voice-input":{"phase":"off"}}`}}
	if err := h.kube.Create(t.Context(), off); err != nil {
		t.Fatal(err)
	}
	if code, out := h.record("admin", "audio/webm", []byte("opus")); code != 503 || out["code"] != "voice-input-off" || !strings.Contains(out["detail"].(string), "admin switches it on") || len(seen) != 1 {
		t.Errorf("voice input is off: %d %v, asked %d times", code, out, len(seen))
	}
	if err := h.kube.Delete(t.Context(), off); err != nil {
		t.Fatal(err)
	}
	status = http.StatusInternalServerError
	if code, out := h.record("admin", "audio/mp4", []byte("aac frames")); code != 502 {
		t.Errorf("speech model fails: %d %v", code, out)
	}
	for _, c := range []struct {
		name, token, kind string
		rec               []byte
		code              int
	}{
		{"an agent", "agent", "audio/webm", []byte("x"), 403},
		{"not audio", "admin", "application/json", []byte(`{}`), 415},
		{"empty", "admin", "audio/webm", nil, 400},
		{"too large", "admin", "audio/webm", make([]byte, maxRecording+1), 413},
	} {
		if code, out := h.record(c.token, c.kind, c.rec); code != c.code {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}
	if len(seen) != 2 {
		t.Errorf("refused recordings reached the speech server: %d calls", len(seen))
	}
}

// Voice input and reading aloud that do not run say why, and what helps
// (E-700); an admin's choice lasts and is on record.
func TestExtras(t *testing.T) {
	state := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExtrasState}, Data: map[string]string{cell.ScanStateKey: `{
		"voice-input": {"phase": "noRoom", "need": 1073741824, "free": 322122547, "machine": "m1", "why": "no machine has that much left"}, "read-aloud": {"phase": "off"}}`}}
	h := newHarness(t, state, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Extras}})
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	h.server.Speech, h.server.TTS = closed.URL, strings.TrimPrefix(closed.URL, "http://")

	code, out := h.record("admin", "audio/webm", []byte("opus frames"))
	if code != 503 || out["code"] != "voice-input-waits" || out["detail"] != "It needs 1 GB of memory, and no machine has that much left; the most a machine has free is 307 MB (m1). It starts by itself once there is room: add a machine, or remove an app nobody needs. Until then, type your question." {
		t.Fatalf("waiting: %d %v", code, out)
	}
	if code, out := h.do("POST", "/v0/speech", "admin", map[string]any{"text": "Hello"}); code != 503 || field(out, "code") != "read-aloud-off" {
		t.Errorf("off: %d %v", code, out)
	}
	for _, c := range []struct {
		who, name, mode string
		code            int
	}{{"viewer", "voice-input", "on", 403}, {"agent", "voice-input", "on", 403}, {"admin", "malware-scan", "on", 400}, {"admin", "games", "on", 404}, {"admin", "voice-input", "maybe", 400}, {"admin", "voice-input", "on", 200}} {
		if code, out := h.do("PUT", "/v0/extras/"+c.name, c.who, map[string]any{"mode": c.mode}); code != c.code {
			t.Errorf("%+v: %d %v", c, code, out)
		}
	}
	list, err := h.server.extras(t.Context())
	if err != nil || len(list) != 3 || list[0].Name != cell.MalwareScan || list[0].Phase != "idle" || list[1].Mode != "on" || list[2].Mode != "off" || !list[1].Chosen || list[2].Chosen {
		t.Errorf("the list: %+v %v", list, err)
	}
	// An app that speaks brings both, without anyone switching them on (E-797).
	phone := installed("phone", "oidc")
	phone.Spec.Needs.Speech = true
	if err := h.kube.Create(t.Context(), phone); err != nil {
		t.Fatal(err)
	}
	if list, err = h.server.extras(t.Context()); err != nil || list[1].Mode != "on" || list[2].Mode != "auto" || list[2].Chosen {
		t.Errorf("with an app that needs them: %+v %v", list, err)
	}
}
