package api

import (
	"cmp"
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
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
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
	key            string // "" is k1
	self           bool   // it wrote one by itself
	runs           []string
	messages       string
	question       string   // what an app asks
	answers        []string // and what it heard
	asked          []string
}

func (p *talkProgram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.Lock()
	defer p.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+cmp.Or(p.key, "k1") {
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
		p.denied = fmt.Sprint(in["choice"], in["request_id"], in["execution_generation"], len(in))
		// Two may say no to the same command; the second one starts nothing anew.
		if p.status == "waiting_for_approval" {
			p.status = "running"
		}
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
	case path == "/api/sessions" && p.self:
		out(`{"data":[{"id":"talk-0selfaaaaaaaaaaa","title":"Weber moved the call","last_active":1798452626.2}]}`)
	case path == "/api/sessions/talk-0selfaaaaaaaaaaa":
		out(`{"session":{"id":"talk-0selfaaaaaaaaaaa","title":"Weber moved the call","started_at":1798452620.6}}`)
	case path == "/api/sessions":
		out(`{"data":[{"id":"api_1","title":"not ours"},{"id":"` + p.runs[0] + `","title":"Weber","last_active":1798452626.2}]}`)
	case len(p.runs) > 0 && path == "/api/sessions/"+p.runs[0]:
		out(`{"session":{"id":"` + p.runs[0] + `","title":"Weber","started_at":1798452620.6}}`)
	case path == deskAt+"/asked" && p.question != "" && r.URL.Query().Get("talk") == p.runs[0]:
		switch {
		case r.Method == "GET":
			out(`{"id":"q1","text":"` + p.question + `"}`)
		case in["id"] != "q1":
			http.Error(w, "{}", http.StatusConflict)
		default:
			p.answers = append(p.answers, fmt.Sprint(in["yes"]))
			p.question, p.status = "", "running"
			out("{}")
		}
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
	// What the cluster itself is asked, and not the memory of the API.
	var asks []string
	noted := func(ctx context.Context, o runtime.Object, name string) {
		if !fromMemory(ctx, o) {
			asks = append(asks, fmt.Sprintf("%T %s", o, name))
		}
	}
	h := newHarnessWith(t, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			noted(ctx, o, key.Name)
			return c.Get(ctx, key, o, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			noted(ctx, l, "")
			return c.List(ctx, l, opts...)
		},
	}, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	p := &talkProgram{status: "running", key: "k1"}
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
	asked := func(body any) (n int) {
		t.Helper()
		said, _ := field(body, "entries").([]any)
		for _, e := range said {
			if it := field(e, "item"); field(it, "role") == "user" && strings.Contains(fmt.Sprint(field(it, "parts")), "When can Weber come?") {
				n++
			}
		}
		return n
	}
	if code != 201 || field(body, "state") != "running" || field(body, "queued") != nil || asked(body) != 1 {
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
	if _, body = h.do("GET", at, "none", nil); asked(body) != 1 || field(body, "title") != "Weber" {
		t.Errorf("before it wrote down the question: %v", body)
	}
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

	// More, and stopped: what its program says of that in English is not shown.
	p.Lock()
	p.status = "running"
	p.messages += `,{"role":"assistant","content":"Operation interrupted: waiting for model response (0.3s elapsed).","timestamp":1798452625,"finish_reason":"interrupted"}`
	p.Unlock()
	if code, body = h.do("POST", at+"/messages", "none", map[string]any{"text": "Book it"}); code != 200 || field(body, "state") != "running" || field(body, "next") != nil || strings.Contains(fmt.Sprint(body), "interrupted") || len(field(body, "entries").([]any)) != 6 {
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

	// What it wrote by itself is a conversation too: it began it, and the note
	// that tells its program so is not shown.
	p.Lock()
	was := p.messages
	p.self, p.messages = true, `{"role":"user","content":"[System note: nobody asked you]","timestamp":1798452620},{"role":"assistant","content":"At 4 pm now.","timestamp":1798452621}`
	p.Unlock()
	if code, body = h.do("GET", talks, "none", nil); code != 200 || field(body.([]any)[0], "unasked") != true {
		t.Errorf("what it wrote by itself, listed: %d %v", code, body)
	}
	if code, body = h.do("GET", talks+"/talk-0selfaaaaaaaaaaa", "none", nil); code != 200 || field(body, "unasked") != true || len(field(body, "entries").([]any)) != 1 || !strings.Contains(fmt.Sprint(body), "At 4 pm now.") {
		t.Errorf("what it wrote by itself: %d %v", code, body)
	}
	p.Lock()
	p.self, p.messages = false, was
	p.Unlock()

	// A cluster under load holds up no word to it (E-1630): once it was seen to
	// answer, the next conversation asks the cluster for one thing, whether an
	// update is at its data (E-1580), as each write does.
	app.Status.Phase = cellv1.PhaseReady
	if err := h.kube.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Email: "mia@home.test", Active: true}
	ident.own = map[string]string{keycloak.AssistantPrefix + app.Name: "none-user"}
	if code, body = h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "running" {
		t.Fatalf("it runs: %d %v", code, body)
	}
	p.Lock()
	p.status = "running"
	p.Unlock()
	asks = nil
	if code, body = h.do("POST", talks, "none", map[string]any{"text": "And Tuesday?"}); code != 201 || fmt.Sprint(asks) != "[*v1.ConfigMap cell-format]" {
		t.Errorf("a new conversation: %d %v, asked the cluster for %q", code, body, asks)
	}
	// Its key changed: the next word reads the new one.
	var sec corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: "app-assistant-none", Name: cell.AssistantKeySecret}, &sec); err != nil {
		t.Fatal(err)
	}
	sec.Data[cell.AssistantKey] = []byte("k2")
	if err := h.kube.Update(ctx, &sec); err != nil {
		t.Fatal(err)
	}
	p.Lock()
	p.key = "k2"
	p.Unlock()
	if code, body = h.do("POST", talks, "none", map[string]any{"text": "And Friday?"}); code != 201 || p.asked[len(p.asked)-1] != "And Friday?" {
		t.Errorf("with another key: %d %v", code, body)
	}
	p.Lock()
	p.status = "stopped"
	p.Unlock()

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
		if _, err := h.server.changeTalk(context.Background(), a, "talk-1", func(k *talkKeep) { *k = x.keep }); err != nil {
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

// What a colleague of the cell works on for them opens no way in either, nor
// does a plan (E-1603).
func TestTalksAreNoAgents(t *testing.T) {
	h := colleagueHarness(t)
	for op, in := range map[string]any{"listMyTalks": map[string]any{}, "getMyTalk": map[string]any{"path": map[string]string{"id": "talk-aaaaaaaaaaaaaaaa"}}, "startMyTalk": map[string]any{"body": map[string]string{"text": "x"}}} {
		if code, body := h.do("POST", "/v0/operations/"+op, "agent", in); code != 403 {
			t.Errorf("%s: %d %v", op, code, body)
		}
	}
}

// Whatever is said while a conversation is read, or while another pod looks at
// it, stays; what a pod left behind goes on, and what is kept of an assistant
// that is gone goes (E-1603).
func TestTalksKeepEveryWord(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	told := &toldNotices{Memory: &store.Memory{}}
	h.server.Notices = told
	a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none", UID: "u-mine"}, Spec: cellv1.AppSpec{Title: "Mika", Owner: "none-user", Assistant: &cellv1.AssistantSettings{}}}
	for _, o := range []client.Object{a, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-none", Name: cell.AssistantKeySecret}, Data: map[string][]byte{cell.AssistantKey: []byte("k1")}}} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	h.server.Identity.(*fakeIdentity).users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Active: true}
	const id = "talk-aaaaaaaaaaaaaaaa"
	say := func() {
		if _, err := h.server.changeTalk(ctx, a, id, func(k *talkKeep) { k.Runs, k.End = append(k.Runs, talkRun{ID: "late", Text: "one more"}), "" }); err != nil {
			t.Error(err)
		}
	}
	p := &talkProgram{status: "completed", runs: []string{id}, messages: talkMessages}
	during := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if during != "" && strings.HasSuffix(r.URL.Path, during) {
			during = ""
			say()
		}
		p.ServeHTTP(w, r)
	}))
	defer srv.Close()
	h.server.Apps = srv.URL
	for path, before := range map[string]talkKeep{"/messages": {End: "done"}, "/v1/runs/first": {Runs: []talkRun{{ID: "first", Text: "a"}}}} {
		if _, err := h.server.changeTalk(ctx, a, id, func(k *talkKeep) { *k = before }); err != nil {
			t.Fatal(err)
		}
		during = path
		if code, body := h.do("GET", "/v0/me/assistant/talks/"+id, "none", nil); code != 200 {
			t.Fatalf("%d %v", code, body)
		}
		if k, err := h.server.keptTalk(ctx, a, id); err != nil || len(k.Runs) != 1 || k.Runs[0].ID != "late" || k.Read {
			t.Errorf("said during %s: %+v %v", path, k, err)
		}
	}

	// Its pod is gone. The next passes find the end, and tell of it once.
	at := h.server.now()
	h.server.Now = func() time.Time { return at }
	gone := "talk/u-gone/" + id
	if err := h.server.shared().PutState(ctx, gone, []byte(`{"runs":[{"id":"r","text":"private"}]}`)); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, true, false} {
		told.looked = false
		if err := h.server.PassTalks(ctx); err != nil || told.looked != want {
			t.Errorf("pass %d: told %v %v", i, told.looked, err)
		}
		at = at.Add(2 * talkLeft)
	}
	if all, err := h.server.shared().States(ctx, "talk/"); err != nil || len(all) != 1 || strings.Contains(string(all["talk/u-mine/"+id]), "one more") {
		t.Errorf("kept: %s %v", all, err)
	}
}

// What an app asks stands with the conversation once the answer is there: a yes
// goes to the assistant and on in the conversation, a no begins nothing, and
// each counts once (E-1659).
func TestMyTalkAsks(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	p := &talkProgram{status: "running", messages: talkMessages}
	srv := httptest.NewServer(p)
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
	for _, o := range []client.Object{app, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-none", Name: cell.AssistantKeySecret}, Data: map[string][]byte{cell.AssistantKey: []byte("k1")}}} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	const talks = "/v0/me/assistant/talks"
	_, body := h.do("POST", talks, "none", map[string]any{"text": "Write to Weber"})
	at := talks + "/" + field(body, "id").(string)
	asks := func(question, status string) any {
		t.Helper()
		p.Lock()
		p.question, p.status = question, status
		p.Unlock()
		code, body := h.do("GET", at, "none", nil)
		if code != 200 {
			t.Fatalf("read: %d %v", code, body)
		}
		return body
	}
	if body := asks("Send to Weber?", "running"); field(body, "asks") != nil {
		t.Errorf("while it works: %v", body)
	}
	if body := asks("Send to Weber?", "completed"); field(field(body, "asks"), "text") != "Send to Weber?" || field(body, "next") != nil {
		t.Errorf("asked: %v", body)
	}
	for _, x := range []struct {
		in   map[string]any
		want int
	}{{map[string]any{"id": "q1"}, 400}, {map[string]any{"id": "q0", "yes": true}, 409}, {map[string]any{"id": "q1", "yes": false}, 200}, {map[string]any{"id": "q1", "yes": true}, 409}} {
		if code, body := h.do("POST", at+"/answer", "none", x.in); code != x.want {
			t.Errorf("%v: %d %v", x.in, code, body)
		}
	}
	if len(p.runs) != 1 {
		t.Errorf("a no began something: %v", p.asked)
	}
	asks("Send to Weber?", "completed")
	if code, body := h.do("POST", at+"/answer", "none", map[string]any{"id": "q1", "yes": true}); code != 200 || field(body, "state") != "running" {
		t.Errorf("yes: %d %v", code, body)
	}
	if fmt.Sprint(p.answers) != "[false true]" || len(p.runs) != 2 || p.asked[1] != "Yes, do it." {
		t.Errorf("it heard %v and %q", p.answers, p.asked)
	}
	if got := routineName(context.WithValue(ctx, languageKey{}, "de"), "Morning brief"); got != "Morgenbrief" {
		t.Errorf("the brief in German: %s", got)
	}
}
