package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// mcp asks the API's own MCP server as an assistant's program does.
func (h *harness) mcp(token, method string, params any) any {
	h.t.Helper()
	code, body := h.do("POST", toolsPath, token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if code != 200 || field(body, "error") != nil {
		h.t.Fatalf("%s as %s: %d %v", method, token, code, body)
	}
	return field(body, "result")
}

// toolsOf are the tools the assistant of token's person gets, by name, and
// how many bytes its model reads for them.
func (h *harness) toolsOf(token string) (map[string]any, int) {
	h.t.Helper()
	list, _ := field(h.mcp(token, "tools/list", map[string]any{}), "tools").([]any)
	raw, _ := json.Marshal(list)
	out := map[string]any{}
	for _, v := range list {
		out[field(v, "name").(string)] = v
	}
	return out, len(raw)
}

// useTool is one tool call: what it says, and whether it is a refusal.
func (h *harness) useTool(token, tool string, args map[string]any) (string, bool) {
	h.t.Helper()
	out := h.mcp(token, "tools/call", map[string]any{"name": tool, "arguments": args})
	refused, _ := field(out, "isError").(bool)
	return fmt.Sprint(field(nth(field(out, "content"), 0), "text")), refused
}

// Each person's assistant gets the tools that person can use, and no other
// (E-1200). A list costs with every message, and a long one makes a model
// choose worse: a tool more is a decision, and what is rarely used stays
// with findOperation.
func TestToolsOfPerson(t *testing.T) {
	staff := []string{"answerMyRequest", "approveProposal", "callAppApi", "callOperation", "createMyRequest", "createTask", "describeAppData", "findAppApi",
		"findOperation", "findSoftware", "getContextEntry", "getMyHandoff", "getTask", "listChanges", "listInbox", "listMyApps", "listMyRequests", "listTasks", "queryAppData",
		"readAppApi", "readOperation", "readWebPage", "replyTask", "searchEverything", "stopTask", "webSearch", "whoami", "withdrawMyRequest"}
	owner := append(slices.Clone(staff), "approveChange", "getChange", "rejectChange")
	deploys := append(slices.Clone(staff), "cancelDeploy", "createDeploy", "getDeploy", "startDeploy")
	h := newHarness(t, cellConfigWith("example-apps.com"), installed("notes", "oidc"),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, Data: map[string]string{"who": "admins"}})
	check := func(who, token string, want []string, most int) {
		t.Helper()
		got, size := h.toolsOf(token)
		if slices.Sort(want); !slices.Equal(slices.Sorted(maps.Keys(got)), want) {
			t.Errorf("%s: %v, want %v", who, slices.Sorted(maps.Keys(got)), want)
		}
		if size > most {
			t.Errorf("%s: the tools take %d bytes, at most %d", who, size, most)
		}
	}
	check("someone from outside", "guest:gwen", []string{"listInbox", "listMyApps", "whoami"}, 2300)
	check("staff", "none", staff, 24500)
	check("support that was not let in", "support:sue", []string{"whoami"}, 1000)

	// What only some can do is there for those who can.
	mine := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "none-notes"}, Spec: cellv1.AppSpec{Owner: "none-user"}}
	if err := h.kube.Create(context.Background(), mine); err != nil {
		t.Fatal(err)
	}
	check("staff with an own app", "none", owner, 28500)
	if err := h.kube.Delete(context.Background(), mine); err != nil {
		t.Fatal(err)
	}
	var policy corev1.ConfigMap
	if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, &policy); err != nil {
		t.Fatal(err)
	}
	policy.Data = map[string]string{"who": "everyone"}
	if err := h.kube.Update(context.Background(), &policy); err != nil {
		t.Fatal(err)
	}
	check("staff who may start own apps", "none", deploys, 28500)

	admin, size := h.toolsOf("assistant")
	// No app here has tools of its own, so there is nothing to call them with.
	if all, err := assistantTools(); err != nil || len(admin) != len(all)-2 || len(all) > 52 || size > 41000 {
		t.Errorf("an admin: %d of %d tools in %d bytes: %v", len(admin), len(all), size, err)
	}

	for name, v := range admin {
		title, _ := field(v, "title").(string)
		says, _ := field(v, "description").(string)
		hints, _ := field(v, "annotations").(map[string]any)
		if title == "" || len(title) > 40 || title != hints["title"] || says == "" || strings.Contains(says, "E-") {
			t.Errorf("%s: title %q, says %q", name, title, says)
		}
		// A client takes what is not said for a tool that destroys.
		for _, h := range []string{"readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if _, ok := hints[h].(bool); !ok {
				t.Errorf("%s does not say its %s", name, h)
			}
		}
		if hints["readOnlyHint"] == true && hints["destructiveHint"] == true {
			t.Errorf("%s only reads and destroys", name)
		}
		if schema, _ := json.Marshal(field(v, "inputSchema")); strings.Contains(string(schema), "(E-") {
			t.Errorf("%s names decisions: %s", name, schema)
		}
	}
	for name, reads := range map[string]bool{"getApp": true, "queryAppData": true, "readOperation": true, "readAppApi": true, "callOperation": false, "callAppApi": false, "createTask": false, "undoChange": false} {
		if got := field(admin[name], "annotations", "readOnlyHint"); got != reads {
			t.Errorf("%s only reads: %v", name, got)
		}
	}
}

// An assistant calls a tool with its arguments side by side, learns when it
// was refused and what to do then, and is on record as itself.
func TestToolCalls(t *testing.T) {
	h := newHarness(t, cellConfigWith("example-apps.com"), installed("notes", "oidc"))
	mem := &store.Memory{}
	h.server.Actions = mem
	h.server.Transcripts = mem

	for _, c := range []struct {
		token, tool string
		args        map[string]any
		refused     bool
		says        []string
	}{
		{"assistant", "getApp", map[string]any{"name": "notes"}, false, []string{`"name":"notes"`}},
		{"assistant", "listApps", nil, false, []string{"[1 in this list]"}},
		{"assistant", "listApps", map[string]any{"for": nil}, false, []string{"[1 in this list]"}},
		{"assistant", "getApp", map[string]any{"name": "nope"}, true, []string{"nope"}},
		{"assistant", "getApp", nil, true, []string{"argument name is missing"}},
		{"assistant", "getApp", map[string]any{"path": map[string]any{"name": "notes"}}, true, []string{"no argument", "getApp takes name"}},
		{"assistant", "lockUser", map[string]any{"username": "x"}, true, []string{"no tool", "callOperation"}},
		{"assistant", "readOperation", map[string]any{"operation": "listUsers"}, false, []string{"admin-user"}},
		{"assistant", "readOperation", map[string]any{"operation": "createGroup", "body": map[string]any{"name": "Sales"}}, true, []string{"more than look", "callOperation"}},
		{"assistant", "readAppApi", map[string]any{"name": "notes", "method": "POST", "path": "/x"}, true, []string{"more than look", "callAppApi"}},
		// As some models write an object.
		{"assistant", "callOperation", map[string]any{"operation": "createGroup", "body": `{"name":"Sales"}`}, false, []string{"Sales"}},
		{"assistant", "callOperation", map[string]any{"operation": "purgeNote", "path": map[string]any{"id": 7}}, true, []string{"say yes"}},
		{"assistant", "callOperation", map[string]any{"operation": "serveTools"}, true, []string{"no AI"}},
		// Not in this person's list, and refused all the same.
		{"none", "listNodes", nil, true, []string{"those who run the IT", "createTask"}},
		{"none", "createTask", map[string]any{"kind": "ask", "input": "The wiki is slow"}, false, []string{`"name":`}},
		{"guest:gwen", "createTask", map[string]any{"kind": "ask", "input": "The wiki is slow"}, true, nil},
	} {
		says, refused := h.useTool(c.token, c.tool, c.args)
		if refused != c.refused {
			t.Errorf("%s %s %v: refused %v: %s", c.token, c.tool, c.args, refused, says)
		}
		for _, want := range c.says {
			if !strings.Contains(says, want) {
				t.Errorf("%s %s %v: %s, want %q", c.token, c.tool, c.args, says, want)
			}
		}
	}

	// Each change once, by the person, through their assistant.
	all, err := mem.Actions(context.Background(), store.ActionFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	groups := 0
	for _, a := range all {
		if strings.Contains(a.Action, "mcp") || a.Action == "serveTools" {
			t.Errorf("the way to a tool is on record: %+v", a)
		}
		if a.Action == "createGroup" && a.Outcome == "succeeded" && a.Detail == "via assistant" {
			groups++
		}
	}
	if groups != 1 {
		t.Errorf("creating one group is on record %d times: %+v", groups, all)
	}
}

// The first an assistant reads is whom it works for, where and how.
func TestToolsHello(t *testing.T) {
	h := newHarness(t, cellConfigWith("example-apps.com"),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Company}, Data: map[string]string{"name": "Müller Bau"}})
	h.server.Identity.(*fakeIdentity).users["lea"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Name: "Lea\nWolf", Active: true, Preferences: cell.Preferences{Language: "de"}}
	hello := func(token, version string) any {
		return h.mcp(token, "initialize", map[string]any{"protocolVersion": version, "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "x", "version": "1"}})
	}
	for token, wants := range map[string][]string{
		"none":       {"You work for Lea Wolf, who works at Müller Bau.", "They read German.", "plain words", "findOperation"},
		"assistant":  {"who runs the IT of Müller Bau"},
		"guest:gwen": {"does not work at Müller Bau"},
	} {
		says, _ := field(hello(token, "2025-06-18"), "instructions").(string)
		for _, want := range wants {
			if !strings.Contains(says, want) {
				t.Errorf("%s: %s, want %q", token, says, want)
			}
		}
		if len(says) > 2500 {
			t.Errorf("%s: %d bytes, read with every conversation", token, len(says))
		}
	}
	for asked, want := range map[string]string{"2025-06-18": "2025-06-18", "2025-11-25": "2025-11-25", "2031-01-01": "2025-11-25", "": "2025-11-25"} {
		if got := field(hello("none", asked), "protocolVersion"); got != want {
			t.Errorf("version %q: %v, want %s", asked, got, want)
		}
	}
	// A notification has no answer, and what is no message of MCP says so.
	if code, body := h.do("POST", toolsPath, "none", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); code != 202 {
		t.Errorf("a notification: %d %v", code, body)
	}
	if code, body := h.do("POST", toolsPath, "none", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "sampling/ask"}); code != 200 || field(body, "error", "code") != float64(rpcNoMethod) {
		t.Errorf("an unknown method: %d %v", code, body)
	}
	if code, _ := h.do("POST", toolsPath, "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); code != 401 {
		t.Errorf("without a token: %d", code)
	}

	// MCP 2026-07-28 has no greeting: each request says its version, and an
	// answer that it is whole.
	ask := func(method, version string, params map[string]any) (int, any) {
		if params == nil {
			params = map[string]any{}
		}
		params["_meta"] = map[string]any{"io.modelcontextprotocol/protocolVersion": version, "io.modelcontextprotocol/clientInfo": map[string]any{"name": "x", "version": "1"}, "io.modelcontextprotocol/clientCapabilities": map[string]any{}}
		return h.do("POST", toolsPath, "none", map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	}
	code, body := ask("server/discover", toolVersions[0], nil)
	if says, _ := field(body, "result", "instructions").(string); code != 200 || field(body, "result", "resultType") != "complete" || field(nth(field(body, "result", "supportedVersions"), 0)) != toolVersions[0] ||
		field(body, "result", "_meta", "io.modelcontextprotocol/serverInfo", "title") != "Müller Bau" || field(body, "result", "cacheScope") != "private" || !strings.Contains(says, "Lea Wolf") {
		t.Errorf("discover: %d %v", code, body)
	}
	if code, body := ask("tools/call", toolVersions[0], map[string]any{"name": "whoami", "arguments": map[string]any{}}); code != 200 || field(body, "result", "resultType") != "complete" || field(body, "result", "content") == nil {
		t.Errorf("a call: %d %v", code, body)
	}
	if code, body := ask("tools/list", toolVersions[0], nil); code != 200 || field(body, "result", "resultType") != "complete" || field(body, "result", "ttlMs") == nil {
		t.Errorf("the list: %d %v", code, body)
	}
	if code, body := ask("tools/list", "2031-01-01", nil); code != 400 || field(body, "error", "code") != float64(mcpNoVersion) || field(nth(field(body, "error", "data", "supported"), 0)) != toolVersions[0] {
		t.Errorf("a version nobody knows yet: %d %v", code, body)
	}
	if code, body := ask("sampling/ask", toolVersions[0], nil); code != 404 || field(body, "error", "code") != float64(rpcNoMethod) {
		t.Errorf("an unknown method: %d %v", code, body)
	}
}
