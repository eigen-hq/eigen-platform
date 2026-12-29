package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// fakeEars is the model gateway in front of providers that hear and speak.
type fakeEars struct {
	mu    sync.Mutex
	asked []string
	down  bool
	// hangs is a model that never answers, slow how long the others take.
	hangs string
	slow  time.Duration
}

func (e *fakeEars) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in struct{ Model, Voice string }
	if strings.HasSuffix(r.URL.Path, "/speech") {
		_ = json.NewDecoder(r.Body).Decode(&in)
	} else {
		in.Model = r.FormValue("model")
	}
	e.mu.Lock()
	e.asked = append(e.asked, strings.TrimSpace(r.URL.Path+" "+in.Model+" "+in.Voice))
	down, hangs, slow := e.down, e.hangs != "" && e.hangs == in.Model, e.slow
	e.mu.Unlock()
	time.Sleep(slow)
	if hangs {
		<-r.Context().Done()
		return
	}
	switch {
	case down:
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	case strings.HasSuffix(r.URL.Path, "/speech"):
		_, _ = w.Write(append(media.WaveHeader(24000, 2, 1, 4), 1, 0, 1, 0))
	default:
		_, _ = io.WriteString(w, `{"text":"Outside.","duration":1000}`)
	}
}

func (e *fakeEars) took() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.asked
	e.asked = nil
	return out
}

// earsHarness has a provider that hears and speaks beside the cell's own model.
func earsHarness(t *testing.T) (*harness, *fakeEars, *store.Memory, *fakeEars) {
	t.Helper()
	p := cell.ProviderView{Name: "one", Provider: cell.ProviderOpenAI, BaseURL: "https://api.openai.com/v1", Model: "gpt-6-sol"}
	told, _ := json.Marshal(cell.Offered{From: p.From(), Models: []cell.OfferedModel{{Name: "gpt-6-sol"}, {Name: "whisper-1"}, {Name: "gpt-realtime-whisper"},
		{Name: "tts-1-hd-1106", Voices: []string{"marin", "cedar"}}, {Name: "tts-1"}}})
	h := newHarness(t,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, Data: map[string][]byte{}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-budget"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExtrasState}, Data: map[string]string{cell.ScanStateKey: `{"voice-input":{"phase":"on"},"read-aloud":{"phase":"off"}}`}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsOffered}, Data: map[string]string{"one": string(told)}})
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"name": p.Name, "provider": "openai", "baseUrl": p.BaseURL, "model": p.Model, "apiKey": "k", "monthly": 50}); code != 200 {
		t.Fatalf("provider: %d %v", code, body)
	}
	out, own, db := &fakeEars{}, &fakeEars{}, &store.Memory{}
	gw, here := httptest.NewServer(out), httptest.NewServer(own)
	t.Cleanup(gw.Close)
	t.Cleanup(here.Close)
	h.server.Made, h.server.Usage, h.server.MediaGateway, h.server.ModelKey, h.server.Speech = db, db, gw.URL+"/", "platform", here.URL
	t.Cleanup(h.server.mediaWork.Wait)
	return h, out, db, own
}

func (h *harness) names(job string, models ...map[string]any) {
	h.t.Helper()
	if code, body := h.do("PUT", "/v0/models/jobs/"+job, "admin", map[string]any{"models": models}); code != 200 {
		h.t.Fatalf("%s: %d %v", job, code, body)
	}
}

// What people say stays in the cell until an admin names another model; then
// that one gets it once, at the end, and it counts in the budget (E-1732).
func TestListenOutside(t *testing.T) {
	h, out, _, own := earsHarness(t)
	jobs := func() map[string]any {
		_, body := h.do("GET", "/v0/models/jobs", "admin", nil)
		by := map[string]any{}
		for _, j := range body.([]any) {
			by[mediaField(j, "job")] = j
		}
		return by
	}
	if j := jobs(); mediaField(field(j["listen"], "models").([]any)[0], "model") != cell.TranscriptionModel || !strings.Contains(mediaField(j["speak"], "missing"), "is off") {
		t.Errorf("by itself: %v %v", j["listen"], j["speak"])
	}
	rec := []byte("opus frames")
	if code, said := h.record("admin", "audio/webm", rec); code != 200 || said["text"] != "Outside." || len(own.took()) != 1 || len(out.took()) != 0 {
		t.Fatalf("by itself: %d %v", code, said)
	}
	for _, m := range []string{"one/gpt-6-sol", "one/gpt-realtime-whisper", "one/tts-1-hd-1106", cell.SpeechModel} {
		if code, _ := h.do("PUT", "/v0/models/jobs/listen", "admin", map[string]any{"models": []any{map[string]any{"model": m}}}); code != 400 {
			t.Errorf("%s listens: %d", m, code)
		}
	}
	h.names("listen", map[string]any{"model": "one/whisper-1"}, map[string]any{"model": cell.TranscriptionModel})
	req, _ := http.NewRequest("POST", h.srv.URL+"/v0/transcriptions?part=true", bytes.NewReader(rec))
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set("Authorization", "Bearer admin")
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"whole":true`) || len(out.took())+len(own.took()) != 0 {
		t.Errorf("while the person speaks: %d %s", resp.StatusCode, raw)
	}
	if code, said := h.record("admin", "audio/webm", rec); code != 200 || said["text"] != "Outside." {
		t.Fatalf("by a provider: %d %v", code, said)
	}
	if got := out.took(); !slices.Equal(got, []string{"/one/audio/transcriptions whisper-1"}) || len(own.took()) != 0 {
		t.Errorf("asked %v", got)
	}
	// A thousand seconds at whisper-1's price.
	if got := spentOnMedia(t, h)["all"]; !sameUSD(got, 0.1) {
		t.Errorf("it cost %v", got)
	}
	// While it is down the cell's own does it, for nothing, and it goes first
	// until the other had its rest.
	out.down = true
	for range 2 {
		if code, _ := h.record("admin", "audio/webm", rec); code != 200 {
			t.Errorf("in its place: %d", code)
		}
	}
	if asked := len(out.took()); asked != 1 || len(own.took()) != 2 || !sameUSD(spentOnMedia(t, h)["all"], 0.1) {
		t.Errorf("asked it %d times, cost %v", asked, spentOnMedia(t, h))
	}
	// Alone it says what is wrong and what helps.
	h.names("listen", map[string]any{"model": "one/whisper-1"})
	if code, said := h.record("admin", "audio/webm", rec); code != 503 || said["code"] != "media-down" || said["error"] != "I could not turn this into words" {
		t.Errorf("down: %d %v", code, said)
	}
	// Nothing goes out that nobody pays for.
	out.down = false
	out.took()
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": 0.05}); code != 200 {
		t.Fatalf("budget: %d %v", code, body)
	}
	if code, said := h.record("admin", "audio/webm", rec); code != 402 || said["code"] != "ai-budget" || len(out.took()) != 0 {
		t.Errorf("past the budget: %d %v", code, said)
	}
	h.names("listen", map[string]any{"model": "one/whisper-1"}, map[string]any{"model": cell.TranscriptionModel})
	if code, _ := h.record("admin", "audio/webm", rec); code != 200 || len(own.took()) != 1 {
		t.Errorf("the cell's own costs nothing: %d", code)
	}
}

// Many at once get no further than the budget holds.
func TestSoundBudgetAtOnce(t *testing.T) {
	h, out, _, _ := earsHarness(t)
	h.names("listen", map[string]any{"model": "one/whisper-1"})
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": 0.15}); code != 200 {
		t.Fatalf("budget: %d %v", code, body)
	}
	out.slow = 200 * time.Millisecond
	// A thousand seconds, 0.10 each.
	rec := append(media.WaveHeader(4000, 2, 1, 8_000_000), make([]byte, 8_000_000)...)
	var all sync.WaitGroup
	for range 6 {
		all.Go(func() { h.record("admin", "audio/wav", rec) })
	}
	all.Wait()
	if asked := len(out.took()); asked != 1 || !sameUSD(spentOnMedia(t, h)["all"], 0.1) || len(h.server.sounds.all()) != 0 {
		t.Errorf("asked %d times, cost %v", asked, spentOnMedia(t, h))
	}
}

// One that hangs gives way to the next, and rests.
func TestSoundHangs(t *testing.T) {
	h, out, _, _ := earsHarness(t)
	was := patience
	patience = func(float64) time.Duration { return 300 * time.Millisecond }
	t.Cleanup(func() { patience = was })
	h.names("speak", map[string]any{"model": "one/tts-1-hd-1106"}, map[string]any{"model": "one/tts-1"})
	out.hangs = "tts-1-hd-1106"
	for range 2 {
		if code, _, _ := h.say("admin", "Hello there"); code != 200 {
			t.Errorf("read: %d", code)
		}
	}
	if got := out.took(); !slices.Equal(got, []string{"/one/audio/speech tts-1-hd-1106 marin", "/one/audio/speech tts-1 alloy", "/one/audio/speech tts-1 alloy"}) {
		t.Errorf("asked %v", got)
	}
}

// Reading aloud by a provider works where the cell's own voice is off, with
// the voice an admin chose.
func TestSpeakOutside(t *testing.T) {
	h, out, _, _ := earsHarness(t)
	if code, _, _ := h.say("admin", "Hello there"); code != 503 {
		t.Errorf("off: %d", code)
	}
	h.names("speak", map[string]any{"model": "one/tts-1-hd-1106"})
	if code, kind, wav := h.say("admin", "Hello there"); code != 200 || kind != "audio/wav" || !bytes.HasPrefix(wav, []byte("RIFF")) {
		t.Fatalf("read: %d %s", code, kind)
	}
	h.names("speak", map[string]any{"model": "one/tts-1-hd-1106", "voice": "cedar"})
	if code, _, _ := h.say("admin", "Hello there"); code != 200 {
		t.Fatalf("read by cedar: %d", code)
	}
	if got := out.took(); !slices.Equal(got, []string{"/one/audio/speech tts-1-hd-1106 marin", "/one/audio/speech tts-1-hd-1106 cedar"}) {
		t.Errorf("asked %v", got)
	}
	// 22 characters at 30 dollars a million.
	if got := spentOnMedia(t, h)["all"]; !sameUSD(got, 0.00066) {
		t.Errorf("it cost %v", got)
	}
	// One that has no voices of its own by name gets the app's.
	for _, c := range []struct {
		chosen, asked string
		has           []string
		want          string
	}{{"", "", nil, "alloy"}, {"", "nova", nil, "nova"}, {"", voiceGerman, nil, "alloy"}, {"ash", "nova", nil, "ash"}, {"b", "a", []string{"a", "b"}, "a"}, {"b", "x", []string{"a", "b"}, "b"}, {"", "x", []string{"a"}, "a"}} {
		if got := voiceOf(c.chosen, c.asked, c.has); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

// Apps reach the same models through the gateway, each on its own account.
func TestSoundDoor(t *testing.T) {
	h, out, _, own := earsHarness(t)
	h.names("listen", map[string]any{"model": "one/whisper-1"})
	h.names("speak", map[string]any{"model": "one/tts-1-hd-1106"})
	door := h.server.MediaDoor()
	call := func(account, path, kind string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", cell.SoundPath+path, bytes.NewReader(body))
		r.Header.Set("Content-Type", kind)
		r.Header.Set(cell.AccountHeader, account)
		w := httptest.NewRecorder()
		door.ServeHTTP(w, r)
		return w
	}
	form := func(fields map[string]string, rec string) (string, []byte) {
		var b bytes.Buffer
		f := multipart.NewWriter(&b)
		for k, v := range fields {
			_ = f.WriteField(k, v)
		}
		if rec != "" {
			p, _ := f.CreateFormFile("file", "memo.MP3")
			_, _ = io.WriteString(p, rec)
		}
		_ = f.Close()
		return f.FormDataContentType(), b.Bytes()
	}
	for answer, want := range map[string]string{"": `{"text":"Outside."}`, "text": "Outside.", "verbose_json": `"task":"transcribe"`} {
		kind, body := form(map[string]string{"model": "speech-to-text", "response_format": answer}, "sound")
		if w := call("app-notes", "/audio/transcriptions", kind, body); w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%q: %d %s", answer, w.Code, w.Body)
		}
	}
	if w := call("app-notes", "/audio/speech", "application/json", []byte(`{"model":"text-to-speech","input":"Hello","voice":"cedar"}`)); w.Code != 200 || w.Header().Get("Content-Type") != "audio/wav" {
		t.Errorf("read: %d %s", w.Code, w.Body)
	}
	if got := out.took(); len(got) != 4 || got[3] != "/one/audio/speech tts-1-hd-1106 cedar" || len(own.took()) != 0 {
		t.Errorf("asked %v", got)
	}
	if sp := spentOnMedia(t, h); !sameUSD(sp["notes"], 0.30015) {
		t.Errorf("the app paid %v", sp)
	}
	for name, c := range map[string]struct {
		account, format, rec string
		code                 int
	}{"nobody": {"", "json", "x", 403}, "a person": {"person-lea", "json", "x", 403}, "subtitles": {"app-notes", "srt", "x", 400}, "no recording": {"app-notes", "json", "", 400}} {
		kind, body := form(map[string]string{"response_format": c.format}, c.rec)
		if w := call(c.account, "/audio/transcriptions", kind, body); w.Code != c.code || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if got := out.took(); len(got) != 0 {
		t.Errorf("asked for nothing: %v", got)
	}
}

// Each kind of model is known, and costs by the minute.
func TestSoundOffers(t *testing.T) {
	h := newHarness(t)
	usd := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		host   string
		m      cell.OfferedModel
		kind   string
		minute float64
	}{
		{"https://api.openai.com/v1", cell.OfferedModel{Name: "gpt-transcribe"}, cell.ModelHears, 0.0045},
		{"https://api.openai.com/v1", cell.OfferedModel{Name: "gpt-live-transcribe"}, cell.ModelOther, 0},
		{"https://api.mistral.ai/v1", cell.OfferedModel{Name: "voxtral-mini-tts-3-1"}, cell.ModelSpeaks, 0.0117},
		{"https://openrouter.ai/api/v1", cell.OfferedModel{Name: "x/hears", Kind: cell.ModelHears, Input: usd(25), Output: usd(0)}, cell.ModelHears, 0.0015},
		{"https://openrouter.ai/api/v1", cell.OfferedModel{Name: "x/speaks", Kind: cell.ModelSpeaks, Input: usd(10), Output: usd(0)}, cell.ModelSpeaks, 0.009},
		{"https://openrouter.ai/api/v1", cell.OfferedModel{Name: "x/tokens", Kind: cell.ModelSpeaks, Input: usd(1), Output: usd(2)}, cell.ModelSpeaks, 0},
		{"http://10.0.0.4:8000/v1", cell.OfferedModel{Name: "Systran/faster-whisper-large-v3"}, cell.ModelHears, 0},
		{"http://10.0.0.4:8000/v1", cell.OfferedModel{Name: "kokoro"}, cell.ModelSpeaks, 0},
	} {
		os, err := h.server.offers(cell.ProviderView{Provider: cell.ProviderOpenAI, BaseURL: c.host}, []cell.OfferedModel{c.m})
		if err != nil || len(os) != 1 {
			t.Fatalf("%s: %v %v", c.m.Name, os, err)
		}
		got := 0.0
		if os[0].Minute != nil {
			got = *os[0].Minute
		}
		if os[0].Kind != c.kind || !sameUSD(got, c.minute) {
			t.Errorf("%s: %s, %v a minute; want %s, %v", c.m.Name, os[0].Kind, got, c.kind, c.minute)
		}
	}
}
