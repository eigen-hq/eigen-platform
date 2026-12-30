package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// askingApp is app notes that speaks MCP 2026-07-28 and asks a person before
// it sends something, and before it keeps an amount over 100. did are the
// calls it carried out.
type askingApp struct {
	*harness
	title    string // what it asks now
	did      []string
	heard    []map[string]any
	stumbles int // how often it still answers with an error
}

func newAskingApp(t *testing.T) *askingApp {
	app := installed("notes", "oidc")
	app.Spec.MCP = &cellv1.MCP{Path: "/mcp"}
	app.Status.MCPEndpoint = "http://notes.app-notes.svc.cluster.local:80/mcp"
	a := &askingApp{harness: newHarness(t, app), title: "Send invoice 41 to Weber Architects"}
	a.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"admin-user", "notes"}: true}
	const asks, amount = `"_meta":{"cell.internal/asks":true}`, `"inputSchema":{"type":"object","properties":{"amount":{"type":"number"},"at":{"type":"string","x-mcp-header":"At"}}}`
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg struct {
			Method string `json:"method"`
			Params struct {
				Name      string                    `json:"name"`
				Arguments map[string]any            `json:"arguments"`
				Meta      map[string]any            `json:"_meta"`
				Responses map[string]map[string]any `json:"inputResponses"`
				State     string                    `json:"requestState"`
			} `json:"params"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &msg)
		if a.stumbles > 0 {
			a.stumbles--
			http.Error(w, "starting", http.StatusBadGateway)
			return
		}
		p, result := msg.Params, ""
		modern := p.Meta[metaVersion] == "2026-07-28"
		if modern && (r.Header.Get("Mcp-Protocol-Version") != "2026-07-28" || r.Header.Get("Mcp-Method") != msg.Method || r.Header.Get("Mcp-Name") != p.Name || p.Meta[metaCapabilities] == nil ||
			p.Arguments["at"] != nil && r.Header.Get("Mcp-Param-At") != p.Arguments["at"]) {
			t.Errorf("headers %v do not fit %s", r.Header, raw)
		}
		able, _ := p.Meta[metaCapabilities].(map[string]any)
		question := func(schema string) string {
			return fmt.Sprintf(`{"resultType":"input_required","inputRequests":{"yes":{"method":"elicitation/create","params":{"mode":"form","message":%q,"requestedSchema":%s}}},"requestState":"s:%s"}`, a.title, schema, a.title)
		}
		switch msg.Method {
		case "server/discover":
			result = `{"resultType":"complete","supportedVersions":["2026-07-28","2025-06-18"],"capabilities":{"tools":{}},"instructions":"Ask before you send."}`
		case "tools/list":
			result = `{"resultType":"complete","tools":[` +
				`{"name":"send","title":"Send","inputSchema":{"type":"object"},"annotations":{"destructiveHint":false,"openWorldHint":true},` + asks + `},` +
				`{"name":"keep",` + amount + `,"annotations":{"destructiveHint":false,"openWorldHint":false},` + asks + `},` +
				`{"name":"quiet","inputSchema":{"type":"object"},"annotations":{"destructiveHint":true}},` +
				`{"name":"form","inputSchema":{"type":"object"},"annotations":{"destructiveHint":false},` + asks + `}]}`
		case "tools/call":
			a.heard = append(a.heard, map[string]any{"name": p.Name, "only": p.Meta[metaAskOnly], "asks": able["elicitation"] != nil})
			amount, _ := p.Arguments["amount"].(float64)
			waits := p.Name != "keep" || amount > 100
			yes := p.State == "s:"+a.title && p.Responses["yes"]["action"] == "accept"
			switch {
			case p.Name == "form":
				result = question(`{"type":"object","properties":{"code":{"type":"string"}},"required":["code"]}`)
			case waits && able["elicitation"] == nil:
				result = `{"content":[{"type":"text","text":"a card waits"}]}`
			case waits && !yes:
				result = question(`{"type":"object","properties":{}}`)
			case p.Meta[metaAskOnly] == true:
				result = `{"resultType":"complete","content":[]}`
			default:
				a.did = append(a.did, p.Name)
				result = `{"resultType":"complete","content":[{"type":"text","text":"done"}]}`
			}
		}
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":%s}`, result)
	}))
	t.Cleanup(gw.Close)
	a.server.AppTools, a.server.Exchange = gw.URL, fakeExchange{}
	a.lastSaid(time.Now())
	return a
}

func (a *askingApp) carriedOut(want ...string) {
	a.t.Helper()
	if fmt.Sprint(a.did) != fmt.Sprint(want) {
		a.t.Errorf("the app did %v, want %v", a.did, want)
	}
	a.did = nil
}

func stepWith(tool string, more map[string]any) map[string]any {
	t := map[string]any{"app": "notes", "tool": tool}
	for k, v := range more {
		t[k] = v
	}
	return map[string]any{"steps": []any{map[string]any{"tool": t}}}
}

// One yes is enough, and it is a yes to what the app really does: the card
// shows the app's own question, and the yes answers it (E-1205).
func TestAppAsksFirst(t *testing.T) {
	a := newAskingApp(t)
	a.stumbles = 1 // as it starts: no reason to take it for one that cannot ask
	call := func(tool string, args map[string]any) (int, any) {
		return a.do("POST", "/v0/apps/notes/tools/"+tool, "agent", map[string]any{"arguments": args})
	}
	// What needs no yes runs at once, what does comes back as the question.
	if code, body := call("keep", map[string]any{"amount": 5, "at": "noon"}); code != 200 {
		t.Errorf("keep 5: %d %v", code, body)
	}
	a.carriedOut("keep")
	for tool, args := range map[string]map[string]any{"send": {}, "keep": {"amount": 500}} {
		code, body := call(tool, args)
		if code != 403 || field(body, "code") != "propose-step" || field(body, "error") != "Notes asks first: "+a.title ||
			!strings.Contains(fmt.Sprint(field(body, "next")), `{"tool":{"app":"notes","tool":"`+tool+`"`) {
			t.Errorf("%s: %d %v", tool, code, body)
		}
	}
	if code, body := call("form", nil); code != 409 || field(body, "code") != "wants-more" {
		t.Errorf("form: %d %v", code, body)
	}
	a.carriedOut()

	// The agent cannot put words into the app's mouth.
	code, body := a.do("POST", "/v0/plans", "agent", stepWith("send", map[string]any{"asks": "Look at invoice 41"}))
	st := nth(field(body, "values", "steps"), 0)
	if code != 202 || field(st, "says") != "Notes: "+a.title || field(st, "tool", "asks") != a.title {
		t.Fatalf("plan: %d %v", code, body)
	}
	if last := a.heard[len(a.heard)-1]; last["only"] != true {
		t.Errorf("for the card the app heard %v", last)
	}
	a.carriedOut()
	yes := func() string {
		a.t.Helper()
		var task cellv1.Task
		if err := a.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil {
			t.Fatal(err)
		}
		task.Status.Phase = cellv1.RunSucceeded
		if err := a.kube.Status().Update(context.Background(), &task); err != nil {
			t.Fatal(err)
		}
		code, body := a.do("POST", "/v0/tasks/"+agentWork+"/proposal/approve", "admin", map[string]any{"step": task.Status.Proposal.Step})
		if code != 200 {
			t.Fatalf("approve: %d %v", code, body)
		}
		return fmt.Sprint(field(body, "reply", "text"))
	}
	if says := yes(); !strings.Contains(says, "Notes: "+a.title+": done") {
		t.Errorf("after the yes: %s", says)
	}
	a.carriedOut("send")
}

// Whoever asks for something in an app has not said yes to what the app asks
// them itself: only the app knows whether it is the same.
func TestAppAsksAlsoWhoAsked(t *testing.T) {
	a := newAskingApp(t)
	const words = "Keep the amounts in Notes, as they stand in the mail"
	job := askedJob(words)
	job.UID = "uid-job"
	if err := a.kube.Create(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	job.Status = askedJob("").Status
	if err := a.kube.Status().Update(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	mem := &store.Memory{}
	a.server.Transcripts, a.server.Actions, a.agentTask, a.asked = mem, mem, "job", words
	for amount, want := range map[int]int{5: 200, 500: 202} {
		if code, body := a.do("POST", "/v0/plans", "agent", stepWith("keep", map[string]any{"arguments": map[string]any{"amount": amount}})); code != want {
			t.Errorf("keep %d: %d %v, want %d", amount, code, body, want)
		}
	}
	a.carriedOut("keep")
}

// A yes is to what the person saw: what the app asks for by then, and nobody
// has seen, does not run.
func TestAppAsksAnew(t *testing.T) {
	a := newAskingApp(t)
	for _, c := range []struct {
		why, tool, saw, says string
		does                 bool
	}{
		{"the same", "send", a.title, "", true},
		{"something else", "send", "Send invoice 41 to Weber", "since they approved: Send invoice 41 to Weber", false},
		{"nobody saw it", "send", "", "Nobody has seen its question yet", false},
		{"it did not say that it asks", "quiet", "", "", true},
		{"a yes is not enough", "form", "", "wants to know more", false},
	} {
		more := map[string]any{}
		if c.saw != "" {
			more["asks"] = c.saw
		}
		code, body := a.do("POST", "/v0/plans", "admin", stepWith(c.tool, more))
		st := nth(field(body, "steps"), 0)
		if code != 200 || (field(st, "outcome") == "done") != c.does || !strings.Contains(fmt.Sprint(field(st, "detail")), c.says) {
			t.Errorf("%s: %d %v", c.why, code, body)
		}
		if c.does {
			a.carriedOut(c.tool)
		} else {
			a.carriedOut()
		}
	}
}

// What an app says no with reaches the person in its words, never as the
// object it came in, which stays as evidence.
func TestAppSaysNo(t *testing.T) {
	app := installed("notes", "")
	for _, c := range []struct{ body, want string }{
		{`{"error":"The paper could not be written","code":"no-paper","detail":"It stays a draft.","next":"Ask me","raw":"BR-CO-26"}`, "It says: The paper could not be written. It stays a draft."},
		{`{"type":"about:blank","title":"Not found","status":404,"detail":"No page has that number"}`, "It says: Not found. No page has that number."},
		{`{"error":{"code":7,"message":"The date is in the past"}}`, "It says: The date is in the past."},
		{`{"code":7}`, `It says: {"code":7}.`},
		{"Nobody is called that", "It says: Nobody is called that."},
	} {
		err := saidNo(app, []byte(c.body)).(*Error)
		if err.Detail != c.want || err.Raw != c.body {
			t.Errorf("%s: %q, with %q", c.body, err.Detail, err.Raw)
		}
	}
}

// An assistant whose program can ask its person gets the app's question as it
// is and passes the answer on; for any other the app finds its own way.
func TestAssistantPassesTheQuestionOn(t *testing.T) {
	a := newAskingApp(t)
	ask := func(can, more map[string]any) any {
		params := map[string]any{"name": "notes_send", "arguments": map[string]any{},
			"_meta": map[string]any{metaVersion: "2026-07-28", metaClient: map[string]any{"name": "x", "version": "1"}, metaCapabilities: can}}
		for k, v := range more {
			params[k] = v
		}
		return a.mcp("admin", "tools/call", params)
	}
	able := map[string]any{"elicitation": map[string]any{}}
	got := ask(able, nil)
	if field(got, "resultType") != "input_required" || field(got, "inputRequests", "yes", "params", "message") != a.title {
		t.Fatalf("the question: %v", got)
	}
	a.carriedOut()
	got = ask(able, map[string]any{"requestState": field(got, "requestState"), "inputResponses": map[string]any{"yes": map[string]any{"action": "accept", "content": map[string]any{}}}})
	if field(got, "resultType") != "complete" || field(nth(field(got, "content"), 0), "text") != "done" {
		t.Errorf("the answer: %v", got)
	}
	a.carriedOut("send")
	for _, can := range []map[string]any{{}, {"elicitation": map[string]any{"url": map[string]any{}}}} {
		if got := ask(can, nil); field(nth(field(got, "content"), 0), "text") != "a card waits" {
			t.Errorf("one that can do %v: %v", can, got)
		}
	}
	a.carriedOut()
}
