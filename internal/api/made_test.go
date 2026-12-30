package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

var aPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

// fakeMakers is the model gateway in front of two providers: one is a server of
// the images API, two is OpenRouter. down fails one; costs is what two says.
type fakeMakers struct {
	mu    sync.Mutex
	asked []string
	down  bool
	film  string
	// empty has one answer without a picture.
	empty bool
	// hold keeps the pictures of one until it is closed.
	hold chan struct{}
}

func (m *fakeMakers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var in struct{ Model string }
	_ = json.Unmarshal(raw, &in)
	m.mu.Lock()
	m.asked = append(m.asked, r.Method+" "+r.URL.Path+" "+in.Model)
	down, empty, film, hold := m.down, m.empty, m.film, m.hold
	m.mu.Unlock()
	if hold != nil {
		<-hold
	}
	picture := `"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(aPNG) + `"}]`
	switch {
	case strings.HasPrefix(r.URL.Path, "/one/") && down:
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	case strings.HasPrefix(r.URL.Path, "/one/images/") && empty:
		_, _ = io.WriteString(w, `{"data":[{"url":"https://elsewhere.example/1.png"}]}`)
	case strings.HasPrefix(r.URL.Path, "/one/images/"):
		_, _ = io.WriteString(w, `{`+picture+`,"usage":{"input_tokens":100,"output_tokens":1000}}`)
	case r.URL.Path == "/two/images":
		_, _ = io.WriteString(w, `{`+picture+`,"usage":{"cost":0.04}}`)
	case r.URL.Path == "/two/videos/models":
		_, _ = io.WriteString(w, `{"data":[{"id":"bytedance/seedance-2.5","supported_durations":[4,8],"supported_aspect_ratios":["1:1"],"supported_frame_images":["first_frame","last_frame"]}]}`)
	case r.URL.Path == "/two/videos":
		_, _ = io.WriteString(w, `{"id":"film-1"}`)
	case r.URL.Path == "/two/videos/film-1":
		_, _ = io.WriteString(w, `{"status":"`+film+`","usage":{"cost":0.6}}`)
	case r.URL.Path == "/two/videos/film-1/content":
		_, _ = w.Write([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"))
	default:
		http.Error(w, "nothing here", http.StatusNotFound)
	}
}

// mediaHarness has the providers one and two, as the operator read them.
func mediaHarness(t *testing.T) (*harness, *fakeMakers, *store.Memory) {
	t.Helper()
	m := cell.Models{Providers: []cell.ModelProvider{
		{Name: "one", Provider: cell.ProviderOpenAI, BaseURL: "https://api.openai.com/v1", Model: "gpt-6.2-sol", APIKey: "k1"},
		{Name: "two", Provider: cell.ProviderOpenAI, BaseURL: "https://openrouter.ai/api/v1", Model: "openai/gpt-6-sol", APIKey: "k2"}}}
	told := func(p cell.ModelProvider, ms ...cell.OfferedModel) string {
		raw, _ := json.Marshal(cell.Offered{From: cell.ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.From(), Models: ms})
		return string(raw)
	}
	h := newHarness(t,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, Data: map[string][]byte{}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-budget"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsOffered}, Data: map[string]string{
			"one": told(m.Providers[0], cell.OfferedModel{Name: "gpt-6.2-sol", Kind: cell.ModelChats}, cell.OfferedModel{Name: "gpt-image-2", Created: 5}),
			"two": told(m.Providers[1], cell.OfferedModel{Name: "openai/gpt-6-sol", Kind: cell.ModelChats},
				cell.OfferedModel{Name: "google/nano-banana-pro", Kind: cell.ModelDraws}, cell.OfferedModel{Name: "bytedance/seedance-2.5", Kind: cell.ModelFilms})}})
	for _, p := range m.Providers {
		if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"name": p.Name, "provider": "openai", "baseUrl": p.BaseURL, "model": p.Model, "apiKey": p.APIKey, "monthly": 50}); code != 200 {
			t.Fatalf("provider %s: %d %v", p.Name, code, body)
		}
	}
	gw := &fakeMakers{film: "completed"}
	srv := httptest.NewServer(gw)
	t.Cleanup(srv.Close)
	db := &store.Memory{}
	h.server.Made, h.server.Usage, h.server.MediaGateway, h.server.ModelKey = db, db, srv.URL+"/", "platform"
	t.Cleanup(h.server.mediaWork.Wait)
	return h, gw, db
}

// spentOnMedia is what is on the books, in dollars, by account or agent.
func spentOnMedia(t *testing.T, h *harness) map[string]float64 {
	t.Helper()
	b, err := h.server.budget(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sp, err := h.server.spent(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{"all": sp.All, "ops": sp.Agents["ops"], "notes": sp.Apps["notes"]}
	return out
}

func mediaField(body any, name string) string {
	s, _ := field(body, name).(string)
	return s
}

func sameUSD(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// One key does all it can do by itself; whoever wants names a model for a job
// (E-1730).
func TestModelJobs(t *testing.T) {
	h, _, _ := mediaHarness(t)
	jobs := func() map[string]string {
		_, body := h.do("GET", "/v0/models/jobs", "admin", nil)
		out := map[string]string{}
		for _, j := range body.([]any) {
			var ms []string
			for _, m := range j.(map[string]any)["models"].([]any) {
				ms = append(ms, m.(map[string]any)["model"].(string))
			}
			out[mediaField(j, "job")] = strings.Join(ms, " ")
		}
		return out
	}
	got := jobs()
	for job, want := range map[string]string{"think": "one/gpt-6.2-sol two/openai/gpt-6-sol", "image": "one/gpt-image-2 two/google/nano-banana-pro", "video": "two/bytedance/seedance-2.5"} {
		if got[job] != want {
			t.Errorf("%s is done by %q, want %q", job, got[job], want)
		}
	}
	way := map[string]any{"share": true, "models": []any{map[string]any{"model": "two/google/nano-banana-pro", "weight": 70}, map[string]any{"model": "one/gpt-image-2", "weight": 30}}}
	if code, body := h.do("PUT", "/v0/models/jobs/image", "admin", way); code != 200 {
		t.Fatalf("a way: %d %v", code, body)
	}
	if got := jobs()["image"]; got != "two/google/nano-banana-pro one/gpt-image-2" {
		t.Errorf("after a choice pictures are made by %q", got)
	}
	for what, c := range map[string]struct {
		token, job, model string
		code              int
	}{
		"a model that does something else": {"admin", "image", "two/bytedance/seedance-2.5", 400},
		"one the provider has not":         {"admin", "image", "one/gone", 400},
		"no provider of this name":         {"admin", "think", "three/x", 400},
		"no job of this name":              {"admin", "smell", "one/gpt-6.2-sol", 404},
		"not an admin":                     {"viewer", "image", "one/gpt-image-2", 403},
	} {
		if c.job == "smell" {
			continue // the contract refuses it before the API does
		}
		if code, body := h.do("PUT", "/v0/models/jobs/"+c.job, c.token, map[string]any{"models": []any{map[string]any{"model": c.model}}}); code != c.code {
			t.Errorf("%s: %d %v, want %d", what, code, body, c.code)
		}
	}
	// One that becomes another kind of provider leaves the jobs, and does not
	// stand in its own way.
	if code, body := h.do("PUT", "/v0/models", "admin", map[string]any{"name": "one", "provider": "anthropic", "model": "claude-sonnet-5-6", "apiKey": "k3"}); code != 200 {
		t.Errorf("another kind: %d %v", code, body)
	}
	if v, _, _ := h.server.models(context.Background()); len(v.Ways["image"].Models) != 1 {
		t.Errorf("after it changed: %v", v.Ways)
	}
	// A provider that goes takes its models out of the jobs along.
	if code, body := h.do("DELETE", "/v0/models/providers/one", "admin", nil); code != 200 {
		t.Fatalf("removed: %d %v", code, body)
	}
	if got := jobs()["image"]; got != "two/google/nano-banana-pro" {
		t.Errorf("after the provider went pictures are made by %q", got)
	}
	if code, body := h.do("PUT", "/v0/models/jobs/image", "admin", map[string]any{}); code != 200 {
		t.Fatalf("automatic again: %d %v", code, body)
	}
	if v, _, _ := h.server.models(context.Background()); len(v.Ways) != 0 {
		t.Errorf("still set: %v", v.Ways)
	}
}

// A picture is made by whoever can, and costs whoever asked, once (E-1731).
func TestMakePicture(t *testing.T) {
	h, gw, _ := mediaHarness(t)
	ask := map[string]any{"kind": "image", "prompt": "a red bicycle", "shape": "square"}
	code, body := h.do("POST", "/v0/media", "none", ask)
	if code != 201 || field(body, "state") != "done" || field(body, "model") != "one/gpt-image-2" || field(body, "type") != "image/png" {
		t.Fatalf("a picture: %d %v", code, body)
	}
	first := spentOnMedia(t, h)["all"]
	if first <= 0 || first > 0.2 {
		t.Errorf("a picture counted by its tokens costs %v", first)
	}
	id := mediaField(body, "id")
	for token, want := range map[string]int{"none": 200, "admin": 404} {
		if code, _ := h.do("GET", "/v0/media/"+id, token, nil); code != want {
			t.Errorf("%s sees none's picture: %d, want %d", token, code, want)
		}
	}
	// The first one fails: the next does it, at what it says itself, and the
	// one that failed comes last for a while.
	gw.down = true
	if code, body = h.do("POST", "/v0/media", "none", ask); code != 201 || field(body, "model") != "two/google/nano-banana-pro" {
		t.Fatalf("with one down: %d %v", code, body)
	}
	if got := spentOnMedia(t, h)["all"] - first; !sameUSD(got, 0.04) {
		t.Errorf("the second one was booked at %v", got)
	}
	gw.asked = nil
	h.do("POST", "/v0/media", "none", map[string]any{"kind": "image", "prompt": "the same in blue", "from": []string{id}})
	if len(gw.asked) != 1 || gw.asked[0] != "POST /two/images google/nano-banana-pro" {
		t.Errorf("asked %v", gw.asked)
	}
	// Somebody else's picture is none to go by.
	if code, body := h.do("POST", "/v0/media", "admin", map[string]any{"kind": "image", "prompt": "x", "from": []string{id}}); code != 400 {
		t.Errorf("another's picture: %d %v", code, body)
	}
}

// Whoever leaves pays all the same, and nobody spends past the budget by
// asking for many at once.
func TestPicturesAndTheBudget(t *testing.T) {
	h, gw, _ := mediaHarness(t)
	gw.hold = make(chan struct{})
	ctx, leave := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = h.server.have(ctx, payer{account: "app-notes", owner: "app-notes"}, wish{Kind: "image", Prompt: "x"}, answerFor)
	}()
	waitUntil(t, func() bool { all, _ := h.server.Made.Making(context.Background()); return len(all) == 1 })
	leave()
	<-done
	// One is under way and not booked yet: it counts.
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": 0.05, "currency": "USD"}); code != 200 {
		t.Fatalf("budget: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/media", "none", map[string]any{"kind": "video", "prompt": "x"}); code != 402 || field(body, "code") != "ai-budget" {
		t.Errorf("past the budget: %d %v", code, body)
	}
	close(gw.hold)
	h.server.mediaWork.Wait()
	if got := spentOnMedia(t, h)["notes"]; got <= 0 {
		t.Error("what the app left behind is on no one's books")
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("it did not come to that in five seconds")
}

// A film is made in the background and booked once it is done (E-1731).
func TestMakeFilm(t *testing.T) {
	h, gw, _ := mediaHarness(t)
	gw.film = "in_progress"
	giveAssistant(t, h, "")
	ctx, maker := context.Background(), h.server.MediaFor("assistant-none-user")
	if pictures, films, err := maker.Can(ctx); !pictures || !films || err != nil {
		t.Fatalf("can: %v %v %v", pictures, films, err)
	}
	id, err := maker.Film(ctx, "it waves", media.File{Data: aPNG, Type: "image/png"}, 4)
	if err != nil {
		t.Fatal(err)
	}
	look := func() (MadeFile, bool) {
		if err := h.server.keepMade(ctx); err != nil {
			t.Fatal(err)
		}
		f, done, err := maker.Look(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return f, done
	}
	if _, done := look(); done || spentOnMedia(t, h)["all"] != 0 {
		t.Error("done, or paid, before it is")
	}
	gw.mu.Lock()
	gw.film = "completed"
	gw.mu.Unlock()
	f, done := look()
	if !done || f.Type != "video/mp4" || f.Model != "two/bytedance/seedance-2.5" || !sameUSD(f.Cost, 0.6) || len(f.Data) == 0 {
		t.Errorf("the film: %v %s %s %v", done, f.Type, f.Model, f.Cost)
	}
	look()
	if got := spentOnMedia(t, h)["all"]; !sameUSD(got, 0.6) {
		t.Errorf("a film of 0.60 was booked at %v", got)
	}
	if _, _, err := h.server.MediaFor("assistant-other").Look(ctx, id); err == nil {
		t.Error("another account has the film")
	}
}

// Without an AI that does it, the answer says what helps.
func TestNoAIForIt(t *testing.T) {
	h, _, _ := mediaHarness(t)
	if code, body := h.do("DELETE", "/v0/models/providers/two", "admin", nil); code != 200 {
		t.Fatalf("removed: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/media", "none", map[string]any{"kind": "video", "prompt": "x"}); code != 409 || field(body, "code") != "no-video-ai" || !strings.Contains(mediaField(body, "error"), "makes videos") {
		t.Errorf("no AI for videos: %d %v", code, body)
	}
}

// An app asks as the OpenAI API has it, behind the gateway that says whose
// key it is.
func TestMediaDoor(t *testing.T) {
	h, gw, _ := mediaHarness(t)
	door := h.server.MediaDoor()
	call := func(account, method, path, body string) (int, map[string]any) {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		if account != "" {
			r.Header.Set(cell.AccountHeader, account)
		}
		w := httptest.NewRecorder()
		door.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	code, out := call("app-notes", "POST", "/v1/images/generations", `{"model":"two/google/nano-banana-pro","prompt":"x","n":2,"size":"1024x1536"}`)
	if code != 200 || len(out["data"].([]any)) != 2 {
		t.Fatalf("an app's picture: %d %v", code, out)
	}
	// An app gets who does the job, whatever name it says.
	if got := gw.asked[0]; got != "POST /one/images/generations gpt-image-2" {
		t.Errorf("asked %s", got)
	}
	if code, _ = call("client-shop", "POST", "/v1/images/generations", `{"model":"two/google/nano-banana-pro","prompt":"x"}`); code != 200 || gw.asked[2] != "POST /two/images google/nano-banana-pro" {
		t.Errorf("a key's own choice: %d %v", code, gw.asked)
	}
	for _, account := range []string{"", "platform", "person-none-user"} {
		if code, _ := call(account, "POST", "/v1/images/generations", `{"prompt":"x"}`); code != 403 {
			t.Errorf("account %q: %d", account, code)
		}
	}
	code, out = call("app-notes", "POST", "/v1/videos", `{"prompt":"x","seconds":"4"}`)
	if code != 200 || out["object"] != "video" {
		t.Fatalf("an app's film: %d %v", code, out)
	}
	if code, _ := call("app-other", "GET", "/v1/videos/"+out["id"].(string), ""); code != 404 {
		t.Errorf("another app sees it: %d", code)
	}
	if err := h.server.keepMade(context.Background()); err != nil {
		t.Fatal(err)
	}
	if code, out = call("app-notes", "GET", "/v1/videos/"+out["id"].(string), ""); code != 200 || out["status"] != "completed" {
		t.Errorf("the film: %d %v", code, out)
	}
	if code, out = call("app-notes", "POST", "/v1/images/generations", `{"prompt":""}`); code != 400 || out["error"] == nil {
		t.Errorf("no description: %d %v", code, out)
	}
}

// What a picture costs, from the best word on it to a guess above most.
func TestPicturePrice(t *testing.T) {
	h, _, _ := mediaHarness(t)
	v, _, err := h.server.models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	one, two := jobModel{Model: "one/gpt-image-2", Provider: "one"}, jobModel{Model: "two/new/model", Provider: "two"}
	said := 0.04
	for what, c := range map[string]struct {
		x    jobModel
		kind string
		used media.Used
		made bool
		want int64
	}{
		"said by the provider":   {two, "image", media.Used{Cost: &said}, true, 40000},
		"nothing came of it":     {two, "image", media.Used{}, false, 0},
		"nobody knows":           {two, "image", media.Used{}, true, 200000},
		"a film nobody knows":    {two, "video", media.Used{Seconds: 4}, true, 2000000},
		"a film of its own time": {two, "video", media.Used{}, true, 4000000},
	} {
		if got := h.server.priced(v, c.x, c.kind, c.used, c.made); got != c.want {
			t.Errorf("%s: %d, want %d", what, got, c.want)
		}
	}
	if got := h.server.priced(v, one, "image", media.Used{Text: 100, Output: 1000}, true); got <= 1000 || got >= 200000 {
		t.Errorf("by its tokens: %d", got)
	}
}

// Each model that is asked fits the budget by its own price, one that answers
// with nothing is paid for too, and nobody gets past it by asking at once.
func TestNoWayPastTheBudget(t *testing.T) {
	h, gw, _ := mediaHarness(t)
	budget := func(monthly float64) {
		t.Helper()
		if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": monthly, "currency": "USD"}); code != 200 {
			t.Fatalf("budget: %d %v", code, body)
		}
	}
	ask := map[string]any{"kind": "image", "prompt": "x"}
	// The first model answers with a link nobody opens: paid, and the next one does it.
	gw.empty = true
	code, body := h.do("POST", "/v0/media", "none", ask)
	if code != 201 || field(body, "model") != "two/google/nano-banana-pro" {
		t.Fatalf("after an empty answer: %d %v", code, body)
	}
	spent := spentOnMedia(t, h)["all"]
	if spent <= 0.041 {
		t.Errorf("two answers cost %v", spent)
	}
	// The first fits, and once it is paid the next one does not.
	budget(spent + 0.3)
	gw.asked = nil
	if code, body := h.do("POST", "/v0/media", "none", ask); code != 201 || field(body, "state") != "failed" || !strings.Contains(mediaField(body, "problem"), "budget") {
		t.Errorf("a second one past the budget: %d %v", code, body)
	}
	if len(gw.asked) != 1 {
		t.Errorf("asked %v", gw.asked)
	}
	// Four at the same moment, and money for two.
	budget(spentOnMedia(t, h)["all"] + 9)
	var wg sync.WaitGroup
	var mu sync.Mutex
	started := 0
	for _, app := range []string{"a", "b", "c", "d"} {
		wg.Go(func() {
			err := h.server.begin(context.Background(), payer{account: "app-" + app}, store.Made{ID: app, Account: "app-" + app, Kind: "video", Model: "two/x", Micros: 4e6})
			mu.Lock()
			defer mu.Unlock()
			started += btoi(err == nil)
		})
	}
	wg.Wait()
	if started != 2 {
		t.Errorf("%d started with money for two", started)
	}
}

// giveAssistant makes the one of none-user, with this limit for the month.
func giveAssistant(t *testing.T, h *harness, limit string) {
	t.Helper()
	if err := h.kube.Create(t.Context(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none-user"}, Spec: cellv1.AppSpec{Owner: "none-user", Assistant: &cellv1.AssistantSettings{Limit: limit}}}); err != nil {
		t.Fatal(err)
	}
}

// The limit of somebody's assistant holds for each film of its figure, not
// only when the figure is ordered (E-1720).
func TestAFilmPastTheAssistantsLimit(t *testing.T) {
	h, _, _ := mediaHarness(t)
	giveAssistant(t, h, "5")
	film := func(id string) error {
		return h.server.begin(t.Context(), payer{account: "assistant-none-user"}, store.Made{ID: id, Account: "assistant-none-user", Kind: "video", Model: "two/x", Micros: 4e6})
	}
	if err := film("a"); err != nil {
		t.Fatalf("4 of 5: %v", err)
	}
	if e, ok := errors.AsType[*Error](film("b")); !ok || e.Status != 402 || !strings.Contains(e.Detail, "your assistant") || e.Next[0].Operation != "updateMyAssistant" {
		t.Errorf("8 of 5: %v", e)
	}
}

// A cell where nobody chose anything keeps its agents' whole context, also
// with a model of its own as the one that steps in (E-890).
func TestRoomOfTheFirstModel(t *testing.T) {
	v := cell.ModelsView{Providers: []cell.ProviderView{{Name: "one", Provider: cell.ProviderAnthropic, Model: "claude-sonnet-5-6"}, {Name: "cell", Provider: cell.ProviderCell, Model: "cell-qwen"}}}
	if modelRoom(v, "", false) != 0 {
		t.Error("the one that steps in sets the room")
	}
	v.Ways = map[string]cell.Way{cell.JobThink: {Models: []cell.WayModel{{Model: "one/claude-sonnet-5-6"}, {Model: "cell-qwen"}}}}
	if modelRoom(v, "", false) != cell.LocalModelContext {
		t.Error("a model that gets a part of the calls does not count")
	}
}
