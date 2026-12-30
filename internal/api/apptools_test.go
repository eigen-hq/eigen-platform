package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func (f *fakeIdentity) CheckAccess(_ context.Context, app, username string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.starting[app] {
		return false, fmt.Errorf("client %q: %w", app, keycloak.ErrNotFound)
	}
	if f.mute[app] {
		return false, keycloak.ErrAway
	}
	return f.access[[2]string{username, app}], nil
}

// toolsHarness has app notes with an MCP endpoint behind a fake gateway
// listener that records what reached it and answers as an event stream,
// with a notification before the answer.
func toolsHarness(t *testing.T, access bool) (*harness, *[]*http.Request, *[]map[string]any) {
	t.Helper()
	app := installed("notes", "oidc")
	app.Spec.MCP = &cellv1.MCP{Path: "/mcp"}
	app.Status.MCPEndpoint = "http://notes.app-notes.svc.cluster.local:80/mcp"
	h := newHarness(t, app)
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"admin-user", "notes"}: access}
	var reqs []*http.Request
	var bodies []map[string]any
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg map[string]any
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &msg)
		reqs, bodies = append(reqs, r), append(bodies, msg)
		w.Header().Set("Content-Type", "text/event-stream")
		result := `{"tools":[{"name":"whoami","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}],"nextCursor":"p2"}`
		if params, _ := msg["params"].(map[string]any); params["cursor"] == "p2" {
			result = `{"tools":[{"name":"fails","inputSchema":{"type":"object"},"annotations":{"destructiveHint":false}},` +
				`{"name":"wipe","inputSchema":{"type":"object"}},{"name":"archive_note","inputSchema":{"type":"object"},"annotations":{"openWorldHint":false}},` +
				`{"name":"reset_cache","inputSchema":{"type":"object"},"annotations":{"destructiveHint":true}},` +
				`{"name":"send_mail","inputSchema":{"type":"object"},"annotations":{"openWorldHint":true}},` +
				`{"name":"post_message","inputSchema":{"type":"object"},"annotations":{"destructiveHint":false,"openWorldHint":true}},` +
				`{"name":"fetch_page","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true,"openWorldHint":true}},` +
				`{"name":"add_contact","inputSchema":{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]},"annotations":{"destructiveHint":false}}]}`
		}
		if msg["method"] == "initialize" {
			result = `{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"notes","version":"1"},"instructions":"A note has one topic."}`
		}
		if msg["method"] == "tools/call" {
			result = `{"content":[{"type":"text","text":"admin-user"}],"isError":false}`
			if params, _ := msg["params"].(map[string]any); params["name"] == "fails" {
				result = `{"content":[{"type":"text","text":"authentication required"}],"isError":true}`
			}
		}
		_, _ = io.WriteString(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{}}\n\n"+
			"event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":"+result+"}\n\n")
	}))
	t.Cleanup(gw.Close)
	h.server.AppTools = gw.URL
	// The admin gave the agent work, so it works as them (E-1211).
	h.server.Exchange = fakeExchange{}
	h.lastSaid(time.Now())
	return h, &reqs, &bodies
}

func TestAppToolsActForTheRequester(t *testing.T) {
	h, reqs, bodies := toolsHarness(t, true)
	mem := &store.Memory{}
	h.server.Actions = mem
	// All pages at once, a line each; one by its name with what it takes.
	code, body := h.do("GET", "/v0/apps/notes/tools", "agent", nil)
	if list, _ := field(body, "tools").([]any); code != 200 || len(list) != 9 || field(list[0], "tool") != "whoami" || field(list[0], "reads") != true || field(list[8], "tool") != "add_contact" {
		t.Fatalf("list: %d %v", code, body)
	}
	code, body = h.do("GET", "/v0/operations?operation=notes+add_contact", "agent", nil)
	if list, _ := field(body, "inApps").([]any); code != 200 || len(list) != 1 || field(list[0], "takes") != "{name: string}" || field(list[0], "says") != "add contact" {
		t.Fatalf("one tool: %d %v", code, body)
	}
	code, body = h.do("POST", "/v0/apps/notes/tools/whoami", "agent", map[string]any{"arguments": map[string]any{"verbose": true}})
	if code != 200 || field(body, "isError") != false {
		t.Fatalf("call: %d %v", code, body)
	}
	// Which MCP it speaks, two pages, whether it only stumbled and what it says of itself, asked once,
	// then the call.
	if len(*reqs) != 6 {
		t.Fatalf("%d requests reached the gateway, want 6", len(*reqs))
	}
	r := (*reqs)[5]
	if r.URL.Path != "/apps/notes/mcp" || r.Header.Get(cell.UserHeader) != "admin-user" || r.Header.Get("Authorization") != "Bearer notes-token-for:uid-admin-user" {
		t.Errorf("gateway got %s user %q auth %q", r.URL.Path, r.Header.Get(cell.UserHeader), r.Header.Get("Authorization"))
	}
	params, _ := (*bodies)[5]["params"].(map[string]any)
	if (*bodies)[5]["method"] != "tools/call" || params["name"] != "whoami" || field(params, "arguments", "verbose") != true {
		t.Errorf("gateway got %v", (*bodies)[5])
	}
	if steps := h.steps(agentWork); len(steps) != 3 {
		t.Errorf("task steps: %v", steps)
	}
	// A tool that reports an error: its answer reaches the agent, the
	// record says it failed.
	code, body = h.do("POST", "/v0/apps/notes/tools/fails", "agent", map[string]any{})
	if code != 200 || field(body, "isError") != true {
		t.Fatalf("failing tool: %d %v", code, body)
	}
	// A tool without marks may destroy data: no agent calls it.
	n := len(*reqs)
	if code, body := h.do("POST", "/v0/apps/notes/tools/wipe", "agent", map[string]any{}); code != 403 {
		t.Errorf("destructive tool: %d %v", code, body)
	}
	for _, b := range (*bodies)[n:] {
		if b["method"] == "tools/call" {
			t.Errorf("destructive tool reached the app: %v", b)
		}
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10})
	slices.SortFunc(all, func(a, b store.Action) int { return strings.Compare(a.Targets[1], b.Targets[1]) })
	if len(all) != 3 || all[1].Action != "callAppTool" || !strings.HasPrefix(all[1].Detail, "for admin-user, with admin-user's word of ") || all[1].Outcome != store.Succeeded ||
		!slices.Equal(all[1].Targets, []string{"app/notes", "tool/whoami"}) || all[0].Outcome != store.Failed || all[2].Outcome != store.Failed {
		t.Errorf("recorded %+v", all)
	}
	// The tool as findOperation names it, called as an operation, with what it
	// takes as the body or in its arguments (E-1287).
	for _, sent := range []map[string]any{{"body": map[string]any{"verbose": true}}, {"path": map[string]any{"name": "notes"}, "body": map[string]any{"arguments": map[string]any{"verbose": true}}}} {
		code, body = h.do("POST", "/v0/operations/notes%20whoami", "agent", sent)
		if params, _ := (*bodies)[len(*bodies)-1]["params"].(map[string]any); code != 200 || field(body, "isError") != false || params["name"] != "whoami" || field(params, "arguments", "verbose") != true || len(params["arguments"].(map[string]any)) != 1 {
			t.Errorf("called as an operation with %v: %d %v, the app got %v", sent, code, body, params)
		}
	}
}

// An app without a login has nothing to check: it is open unless it names
// access groups, which then cannot be enforced.
func TestMayUseWithoutLogin(t *testing.T) {
	s, app := &Server{}, installed("notes", "none")
	if ok, err := s.mayUse(context.Background(), "bob", app); !ok || err != nil {
		t.Errorf("open app: %v %v", ok, err)
	}
	app.Spec.Access.Groups = []string{"team"}
	if ok, err := s.mayUse(context.Background(), "bob", app); ok || err == nil {
		t.Errorf("app with groups: %v %v", ok, err)
	}
}

// What the identity said about a person holds for half a minute, but not past
// a change of who may open the app.
func TestMayUseFollowsAccess(t *testing.T) {
	id, now := &fakeIdentity{access: map[[2]string]bool{{"bob", "notes"}: true}}, time.Now()
	s, app := &Server{Identity: id, Now: func() time.Time { return now }}, installed("notes", "oidc")
	may := func(want bool, when string) {
		t.Helper()
		if ok, err := s.mayUse(context.Background(), "bob", app); ok != want || err != nil {
			t.Errorf("%s: %v %v, want %v", when, ok, err, want)
		}
	}
	may(true, "let in")
	id.access = nil
	may(true, "seconds later")
	app.Status.ObservedGeneration++
	may(false, "once the identity knows the new groups")
	id.access = map[[2]string]bool{{"bob", "notes"}: true}
	may(false, "seconds later")
	now = now.Add(rightsTTL)
	may(true, "let in elsewhere, half a minute later")
}

// After the agent restarts, a call of a tool that only reads runs again; one
// that adds runs once (E-184).
func TestAppToolsReplay(t *testing.T) {
	h, _, _ := toolsHarness(t, true)
	for _, try := range []struct {
		call, tool string
		codes      [2]int
	}{{"4", "whoami", [2]int{200, 200}}, {"5", "fails", [2]int{200, 409}}} {
		h.call = try.call
		for i, want := range try.codes {
			code, body := h.do("POST", "/v0/apps/notes/tools/"+try.tool, "agent", map[string]any{})
			if e, _ := field(body, "error").(string); code != want || want == 409 && !strings.Contains(e, "already ran as step") {
				t.Fatalf("%s, call %d: %d %v, want %d", try.tool, i, code, body, want)
			}
		}
	}
}

func TestAppToolsRefused(t *testing.T) {
	// The requester does not pass the app's login.
	h, reqs, _ := toolsHarness(t, false)
	if code, body := h.do("GET", "/v0/apps/notes/tools", "agent", nil); code != 403 {
		t.Errorf("requester without access: %d %v", code, body)
	}
	// A task no person opened.
	var task cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.Requester = cellv1.Requester{Kind: "Operator", Name: "cell-operator"}
	if err := h.kube.Update(context.Background(), &task); err != nil {
		t.Fatal(err)
	}
	h.server.Identity.(*fakeIdentity).access[[2]string{"cell-operator", "notes"}] = true
	if code, body := h.do("GET", "/v0/apps/notes/tools", "agent", nil); code != 403 {
		t.Errorf("operator task: %d %v", code, body)
	}
	// Another app than the task's.
	if code, body := h.do("GET", "/v0/apps/other/tools", "agent", nil); code != 403 {
		t.Errorf("other app: %d %v", code, body)
	}
	if len(*reqs) != 0 {
		t.Errorf("%d refused calls reached the gateway", len(*reqs))
	}
}

// An app with its own login that refuses the person's token from the
// identity takes only its own keys: the agent learns why and what the
// person can do (E-535). Without a word of theirs nothing reaches the app.
func TestAppToolsTokenCheckingApp(t *testing.T) {
	h, reqs, _ := toolsHarness(t, true)
	h.lastSaid(time.Time{})
	code, body := h.do("GET", "/v0/apps/notes/tools", "agent", nil)
	if code != 409 || field(body, "code") != "no-sign-in" || len(*reqs) != 0 {
		t.Errorf("no word of theirs: %d %v, %d requests", code, body, len(*reqs))
	}
	h.lastSaid(time.Now())
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(gw.Close)
	h.server.AppTools = gw.URL
	code, body = h.do("GET", "/v0/apps/notes/tools", "agent", nil)
	if code != 502 || field(body, "code") != "app-refused-sign-in" || field(nth(field(body, "next"), 0), "operation") != "setMyAppKey" {
		t.Errorf("refusal: %d %v", code, body)
	}
}

func (f *fakeIdentity) SetMailboxes(_ context.Context, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mailboxes = []string{}
	for _, u := range f.users {
		if slices.Contains(ids, u.UID) {
			f.mailboxes = append(f.mailboxes, u.Username)
		}
	}
	return nil
}
