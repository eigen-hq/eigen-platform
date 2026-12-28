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
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// talkProgram answers as the assistant's program does, in the form version
// 1.0.2 answered with when it was tried.
type talkProgram struct {
	sync.Mutex
	status, denied string
	runs           []string
	messages       string
	asked          []string
}

func (p *talkProgram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.Lock()
	defer p.Unlock()
	if r.Header.Get("Authorization") != "Bearer k1" {
		http.Error(w, "{}", http.StatusUnauthorized)
		return
	}
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	out := func(v string) { _, _ = fmt.Fprint(w, v) }
	switch path := r.URL.Path; {
	case path == "/v1/runs":
		p.asked = append(p.asked, fmt.Sprint(in["input"]))
		p.runs = append(p.runs, fmt.Sprint(in["session_id"]))
		out(fmt.Sprintf(`{"run_id":"run_%d","status":"started"}`, len(p.runs)))
	case strings.HasSuffix(path, "/approval"):
		p.denied, p.status = fmt.Sprint(in["choice"], in["request_id"], in["execution_generation"], len(in)), "running"
		out("{}")
	case strings.HasSuffix(path, "/stop"):
		p.status = "cancelled"
		out(`{"status":"stopping"}`)
	case strings.HasSuffix(path, "/events"):
		for _, e := range []string{`{"event":"message.delta","delta":"I look."}`, `{"event":"tool.started","tool":"mcp_cell_readAppTool"}`, `{"event":"tool.completed","tool":"mcp_cell_readAppTool"}`,
			`{"event":"message.delta","delta":"\n\nTen o'clock"}`, `{"event":"message.delta","delta":" fits.\n\nNe"}`, `{"event":"message.delta","delta":"xt: Book it"}`, `{"event":"run.completed","output":"x"}`} {
			out("id: 1\ndata: " + e + "\n\n")
		}
		p.status = "completed"
	case strings.HasPrefix(path, "/v1/runs/"):
		pending := "[]"
		if p.status == "waiting_for_approval" {
			pending = `[{"kind":"approval","prompt_id":"p1","execution_generation":4,"command":"rm -rf /"}]`
		}
		out(`{"status":"` + p.status + `","pending_controls":` + pending + `}`)
	case strings.HasSuffix(path, "/messages"):
		out(`{"data":[` + p.messages + `]}`)
	case path == "/api/sessions":
		out(`{"data":[{"id":"api_1","title":"not ours"},{"id":"` + p.runs[0] + `","title":"Weber","last_active":1798452626.2}]}`)
	case len(p.runs) > 0 && path == "/api/sessions/"+p.runs[0]:
		out(`{"session":{"id":"` + p.runs[0] + `","title":"Weber","started_at":1798452620.6}}`)
	default:
		http.Error(w, "{}", http.StatusNotFound)
	}
}

const talkMessages = `{"role":"user","content":"When can Weber come?","timestamp":1798452620.7,"display_kind":"internal_notification"},
{"role":"assistant","content":"I look.","timestamp":1798452621,"tool_calls":[{"id":"t1","function":{"name":"mcp_cell_readAppTool","arguments":"{\"app\":\"notes\"}"}}]},
{"role":"tool","content":"SECRET of the calendar","tool_call_id":"t1","timestamp":1798452622},
{"role":"assistant","content":"Ten o'clock fits.\n\nNext: Book it | Another day","timestamp":1798452623},
{"role":"session_meta","content":null,"timestamp":1798452624}`

// A person talks to their own assistant from their start page (E-1603): what
// they say reaches it with its key, its answer comes back as a conversation
// with what they may want to say next, and nobody else reads it.
func TestMyTalks(t *testing.T) {
	ctx := context.Background()
	wasLook, wasSoon := talkLook, readSoon
	talkLook, readSoon = 20*time.Millisecond, 50*time.Millisecond
	defer func() { talkLook, readSoon = wasLook, wasSoon }()
	h := newHarness(t, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	p := &talkProgram{status: "running"}
	srv := httptest.NewServer(p)
	defer srv.Close()
	h.server.Apps = srv.URL
	const talks = "/v0/me/assistant/talks"

	if code, body := h.do("POST", talks, "none", map[string]any{"text": "Hello"}); code != 404 || field(body, "code") != "no-assistant" {
		t.Fatalf("without an assistant: %d %v", code, body)
	}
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
	if code, body := h.do("POST", talks, "none", map[string]any{"text": "Hello"}); code != 503 || field(body, "code") != "assistant-away" {
		t.Fatalf("before its key is there: %d %v", code, body)
	}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-none", Name: cell.AssistantKeySecret}, Data: map[string][]byte{cell.AssistantKey: []byte("k1")}}); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]int{" ": 400, strings.Repeat("ä", maxAsk+1): 400} {
		if code, _ := h.do("POST", talks, "none", map[string]any{"text": text}); code != want {
			t.Errorf("%d letters: %d", len(text), code)
		}
	}

	// Said, and shown before the assistant wrote it down.
	code, body := h.do("POST", talks, "none", map[string]any{"text": "When can Weber come?"})
	if code != 201 || field(body, "state") != "running" || fmt.Sprint(field(body, "queued")) != "[When can Weber come?]" {
		t.Fatalf("start: %d %v", code, body)
	}
	id := field(body, "id").(string)
	at := talks + "/" + id
	if p.runs[0] != id || p.asked[0] != "When can Weber come?" {
		t.Fatalf("it heard %q in %q", p.asked, p.runs)
	}
	// It may not run a command that asks first, and does not wait for a yes.
	p.Lock()
	p.status = "waiting_for_approval"
	p.Unlock()
	_, _ = h.do("GET", at, "none", nil)
	p.Lock()
	if p.denied != "denyp14 3" {
		t.Errorf("a command that waits for a yes: %q", p.denied)
	}
	p.messages = talkMessages
	p.Unlock()

	// Live: its steps by their own names, its words, and not the line that
	// says what may come next.
	req, _ := http.NewRequest("GET", h.srv.URL+at+"/stream", nil)
	req.Header.Set("Authorization", "Bearer none")
	res, err := h.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	live, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	stream := string(live)
	if !strings.Contains(stream, `"STEP_STARTED","stepName":"readAppTool"`) || !strings.Contains(stream, `"delta":"Ten o'clock"`) || strings.Contains(stream, "Next") || strings.Contains(stream, "Book") || !strings.Contains(stream, "RUN_FINISHED") {
		t.Errorf("stream: %s", stream)
	}

	code, body = h.do("GET", at, "none", nil)
	all := fmt.Sprint(body)
	if code != 200 || field(body, "state") != "done" || field(body, "title") != "Weber" || fmt.Sprint(field(body, "next")) != "[Book it Another day]" || len(field(body, "entries").([]any)) != 5 ||
		strings.Contains(all, "SECRET") || strings.Contains(all, "Next:") || strings.Contains(all, "mcp_") || !strings.Contains(all, "readAppTool") {
		t.Errorf("answered: %d %v", code, body)
	}
	if code, body = h.do("GET", talks, "none", nil); code != 200 || len(body.([]any)) != 1 || field(body.([]any)[0], "id") != id {
		t.Errorf("list: %d %v", code, body)
	}

	// More, and stopped.
	p.Lock()
	p.status = "running"
	p.Unlock()
	if code, body = h.do("POST", at+"/messages", "none", map[string]any{"text": "Book it"}); code != 200 || field(body, "state") != "running" || field(body, "next") != nil {
		t.Errorf("more: %d %v", code, body)
	}
	if code, body = h.do("POST", at+"/stop", "none", nil); code != 200 || field(body, "state") != "stopped" {
		t.Errorf("stop: %d %v", code, body)
	}
	if code, _ = h.do("POST", talks+"/talk-aaaaaaaaaaaaaaaa/messages", "none", map[string]any{"text": "x"}); code != 404 {
		t.Errorf("a conversation it does not have: %d", code)
	}
	if code, _ = h.do("GET", talks+"/api_1", "none", nil); code != 404 {
		t.Errorf("a conversation of something else: %d", code)
	}

	// Nobody else: not an admin, not an app, not an agent, not itself.
	n := len(p.asked)
	for who, want := range map[string]int{"admin": 404, "viewer": 404, "member-app:notes": 403} {
		for _, call := range [][2]string{{"GET", at}, {"GET", at + "/stream"}, {"POST", at + "/messages"}, {"GET", talks}} {
			var in any
			if call[0] == "POST" {
				in = map[string]any{"text": "x"}
			}
			if code, body := h.do(call[0], call[1], who, in); code != want {
				t.Errorf("%s, %v: %d %v", who, call, code, body)
			}
		}
	}
	for _, c := range []*Caller{{Role: RoleAgent, Username: "none-user"}, {Username: "none-user", Support: "looks"}, {Username: "none-user", Via: ViaAssistant, Client: keycloak.AssistantPrefix + "assistant-none"}} {
		if _, err := h.server.talkTo(ctx, c); err == nil {
			t.Errorf("%+v reaches it", c)
		}
	}
	if len(p.asked) != n {
		t.Errorf("somebody else was heard: %q", p.asked[n:])
	}

	app.Spec.Assistant.Paused = true
	if err := h.kube.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if code, body = h.do("GET", at, "none", nil); code != 409 || field(body, "code") != "assistant-paused" {
		t.Errorf("paused: %d %v", code, body)
	}
}

// Whoever put their phone away hears that the answer is there; whoever read it
// does not.
func TestTalkTellsThePhone(t *testing.T) {
	k := talkKeep{End: "done"}
	for _, x := range []struct {
		keep talkKeep
		want bool
	}{{k, true}, {talkKeep{End: "done", Read: true}, false}, {talkKeep{End: "stopped"}, false}, {talkKeep{Runs: []talkRun{{ID: "r"}}}, false}, {talkKeep{End: "failed"}, true}} {
		h := newHarness(t, cellConfigured())
		told := &toldNotices{Memory: &store.Memory{}}
		h.server.Notices = told
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none", UID: "u"}, Spec: cellv1.AppSpec{Title: "Mika"}}
		if err := h.server.keepTalked(context.Background(), a, "talk-1", x.keep); err != nil {
			t.Fatal(err)
		}
		if err := h.server.tellAnswer(context.Background(), "uid-none", "none-user", a, "talk-1"); err != nil {
			t.Fatal(err)
		}
		if told.looked != x.want {
			t.Errorf("%+v: told %v", x.keep, told.looked)
		}
	}
}

type toldNotices struct {
	*store.Memory
	looked bool
}

func (n *toldNotices) NoticeBrowsers(context.Context, string) ([]store.NoticeBrowser, error) {
	n.looked = true
	return nil, nil
}

func TestTalkNext(t *testing.T) {
	for in, want := range map[string]string{
		"Done.\nNext: Send it | Make it shorter": "Done. [Send it Make it shorter]",
		"Next: Yes":                              " [Yes]",
		"Done.\nNext: a | b | c | d":             "Done. [a b c]",
		"Next: the plan.\nWe go on.":             "Next: the plan.\nWe go on. []",
		"All said.":                              "All said. []",
	} {
		said, next := talkNext(in)
		if got := fmt.Sprintf("%s %v", said, next); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"One.\nN": "One.\n", "One.\nNext: a": "One.\n", "One.\nNo": "One.\nNo", "N": "", "One": "One", "One.\n": "One.\n"} {
		if got := shownNow(in); got != want {
			t.Errorf("shown of %q: %q", in, got)
		}
	}
}
