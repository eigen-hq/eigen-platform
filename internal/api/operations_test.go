package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/notify"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// closedToAI are the operations no AI calls (E-710). A new one goes in here
// only when a person could not want an AI to do it for them: the agents'
// own bookkeeping, a stream, a microphone. "It is delicate" is no
// reason: x-needs-yes, x-credential and x-for-person are for that.
var closedToAI = []string{
	"claimTask", "finishTask", "appendTaskItems", "postTaskProgress", "requestRight", "createTodo", "checkTodo", "createPromise", "reportProblem",
	"prepareRequest", "sortAlert", "events", "streamTask", "takeAssistantScreen", "watchAssistantScreen", "typeOnAssistantScreen", "streamMyTalk", "transcribe", "speak", "finishAssistantSignin", "finishMyTool", "finishMyHandoff", "connectMyNotices",
	"startExportDownload", "serveTools",
}

// secret is a field that looks like one. A key somebody sends is one too; in
// an answer the word names an entry.
var secret = regexp.MustCompile(`(?i)^(password|secret|token|apiKey|privateKey|secretKey|accessKey|credentials?|passphrase)$`)

func sendsSecret(name string) bool { return secret.MatchString(name) || name == "key" }

var saysNoAI = regexp.MustCompile(`(?i)not\s+for\s+assistants|\bno\s+(?:agent\s+and\s+no\s+)?assistant\s+(?:or|decides)|never\s+(?:an\s+agent|through\s+an\s+assistant\s+or)|assistant\s+or\s+an\s+app\s+is\s+refused|at\s+the\s+console\s+only`)

// What a person can do in the cell, an AI does for them: every operation
// is open to it, says what it does in words and keeps what
// is the person's own with them (E-710).
func TestEverythingIsOpenToAI(t *testing.T) {
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(apidoc.OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	seen := map[string]bool{}
	for _, rt := range s.routes() {
		if rt.role == "" {
			continue // a program's own way in, or public: no person calls it
		}
		of, err := operationOf(rt)
		if err != nil {
			t.Fatal(err)
		}
		op := ops[of.ID]
		if op == nil {
			t.Errorf("%s %s: the contract does not name it, so no AI finds it", rt.method, rt.path)
			continue
		}
		seen[op.ID] = true
		if closed := slices.Contains(closedToAI, op.ID); closed != (op.Closed != "") {
			t.Errorf("%s: x-closed is %q, on the test's list %v. Everything a person can do, an AI must be able to do (docs/guardrails.md, 14)", op.ID, op.Closed, closed)
		}
		if op.Closed != "" {
			continue
		}
		// An AI that reads it is refused declines what its person asks for.
		if m := saysNoAI.FindString(op.Description); m != "" {
			t.Errorf("%s is open to assistants, its description says %q", op.ID, m)
		}
		if strings.TrimSpace(op.Description) == "" {
			t.Errorf("%s: without a description no AI knows what it does", op.ID)
		}
		paths, _ := doc["paths"].(map[string]any)
		item, _ := paths[op.Path].(map[string]any)
		o, _ := item[strings.ToLower(op.Method)].(map[string]any)
		responses, _ := o["responses"].(map[string]any)
		for code, answer := range responses {
			if code[0] != '2' {
				continue
			}
			walkFields(doc, jsonBody(answer), "", 0, func(field string, p map[string]any) {
				if name := field[strings.LastIndex(field, ".")+1:]; secret.MatchString(name) && (p["type"] == nil || p["type"] == "string") && !op.ForPerson && !answersNoSecret[op.ID+" "+field] {
					t.Errorf("%s answers %s, which looks like a secret: mark it x-for-person, or name it in answersNoSecret", op.ID, field)
				}
			})
		}
		body := jsonBody(o["requestBody"])
		walkFields(doc, body, "", 0, func(field string, p map[string]any) {
			name := field[strings.LastIndex(field, ".")+1:]
			if sendsSecret(name) && p["type"] != "boolean" && p["x-credential"] != true && !asksNoSecret[op.ID+" "+field] {
				t.Errorf("%s: %s looks like a secret: mark it x-credential, or name it in asksNoSecret", op.ID, field)
			}
		})
	}
	for _, id := range closedToAI {
		if !seen[id] {
			t.Errorf("%s is closed but no operation", id)
		}
	}
}

// asksNoSecret are request fields that only look like a secret.
var asksNoSecret = map[string]bool{}

// answersNoSecret are answers' fields that only look like one: an S3 access
// key is the name beside the secret, and an SSO client's secret is there only
// when it is registered, which x-for-person covers.
var answersNoSecret = map[string]bool{
	"listSSOClients secret": true, "updateSSOClient secret": true,
	"getBackupTarget accessKey": true, "getBackupTarget places.accessKey": true,
	"setBackupPlace accessKey": true, "setBackupPlace places.accessKey": true,
	"removeBackupPlace accessKey": true, "removeBackupPlace places.accessKey": true,
}

func walkFields(doc map[string]any, schema map[string]any, at string, depth int, visit func(string, map[string]any)) {
	if depth > 6 {
		return
	}
	if ref, ok := schema["$ref"].(string); ok {
		components, _ := doc["components"].(map[string]any)
		schemas, _ := components["schemas"].(map[string]any)
		schema, _ = schemas[strings.TrimPrefix(ref, "#/components/schemas/")].(map[string]any)
	}
	props, _ := schema["properties"].(map[string]any)
	for name, v := range props {
		p, _ := v.(map[string]any)
		visit(at+name, p)
		if p["x-credential"] != true {
			walkFields(doc, p, at+name+".", depth+1, visit)
		}
	}
	if items, ok := schema["items"].(map[string]any); ok {
		walkFields(doc, items, at, depth+1, visit)
	}
}

// A person's assistant finds and calls whatever the person may do; what
// needs their yes or their hand waits for exactly that (E-710).
func TestAssistantDoesEverything(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.test"}})
	h.server.Domain = "cell.test"
	mem := &store.Memory{}
	h.server.Actions = mem
	call := func(token, op string, body map[string]any) (int, any) {
		t.Helper()
		if body == nil {
			body = map[string]any{}
		}
		return h.do("POST", "/v0/operations/"+op, token, body)
	}

	for words, want := range map[string]string{"create a group": "createGroup", "lock a user": "lockUser", "warning channel": "setChannel", "invite someone": "inviteUser",
		"share with everyone": "createContextEntry", "share a note": "createContextEntry", "share knowledge": "createContextEntry"} {
		code, body := h.do("GET", "/v0/operations?for="+strings.ReplaceAll(words, " ", "%20"), "assistant", nil)
		found, _ := field(body, "found").([]any)
		if code != 200 || !slices.ContainsFunc(found, func(f any) bool { return field(f, "operation") == want }) {
			var ids []any
			for _, f := range found {
				ids = append(ids, field(f, "operation"))
			}
			t.Errorf("%q: %d %v, want %s", words, code, ids, want)
		}
	}
	if code, body := h.do("GET", "/v0/operations?operation=createUser", "viewer", nil); code != 200 || field(nth(field(body, "found"), 0), "closed") != notTheirs || field(nth(field(body, "next"), 0), "operation") != "createTask" {
		t.Errorf("one a viewer may not call: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/operations", "assistant", nil); code != 200 || len(field(body, "areas").(map[string]any)) < 20 {
		t.Errorf("all: %d", code)
	}

	if code, body := call("assistant", "listUsers", nil); code != 200 || len(body.([]any)) == 0 {
		t.Errorf("read: %d %v", code, body)
	}
	if code, body := call("assistant", "createGroup", map[string]any{"body": map[string]any{"name": "Finance"}}); code >= 300 {
		t.Errorf("a change: %d %v", code, body)
	}
	for op, c := range map[string]struct {
		body map[string]any
		code int
		says string
	}{
		"createGroup":   {map[string]any{"body": map[string]any{"colour": "x"}}, 400, "takes no colour"},
		"nothing":       {nil, 404, "no operation"},
		"speak":         {nil, 403, "no AI"},
		"findOperation": {nil, 400, "directly"},
		"setChannel":    {map[string]any{"path": map[string]any{"name": "slack"}, "body": map[string]any{"url": "https://x"}}, 400, "only the person enters"},
		"purgeNote":     {map[string]any{"path": map[string]any{"id": 7}}, 409, "say yes"},
	} {
		if code, body := call("assistant", op, c.body); code != c.code || !strings.Contains(fmt.Sprint(body), c.says) || strings.Contains(fmt.Sprint(body), "additionalProperties") {
			t.Errorf("%s: %d %v, want %d %s", op, code, body, c.code, c.says)
		}
	}
	if code, _ := call("viewer", "createGroup", map[string]any{"body": map[string]any{"name": "Mine"}}); code != 403 {
		t.Errorf("past a viewer's role: %d", code)
	}
	if code, _ := call("app:notes", "listUsers", nil); code != 403 {
		t.Errorf("an app: %d", code)
	}
	// Deleting data for good needs the yes even where the call itself may
	// not need it.
	gone := map[string]any{"path": map[string]any{"name": "notes"}, "query": map[string]any{"deleteData": true}}
	if code, body := call("assistant", "removeApp", gone); code != 409 || field(body, "code") != "needs-yes" {
		t.Errorf("delete without a yes: %d %v", code, body)
	}
	gone["confirmed"] = true
	if code, body := call("assistant", "removeApp", gone); code != 202 || field(body, "approval", "decision") != "Approved" {
		t.Errorf("delete once approved: %d %v", code, body)
	}

	all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 50})
	if !slices.ContainsFunc(all, func(a store.Action) bool {
		return a.Action == "createGroup" && a.Actor == "admin-user" && a.Outcome == store.Succeeded && strings.HasPrefix(a.Detail, "via assistant")
	}) || slices.ContainsFunc(all, func(a store.Action) bool { return a.Action == "callOperation" }) {
		t.Errorf("recorded %+v", all)
	}
}

// What an agent wants to do for good waits for the person's own word: on the
// console that is the button, an assistant has to say that they agreed to
// exactly this, and an app that acts for them cannot at all (E-710).
func TestForGoodNeedsTheirWord(t *testing.T) {
	remove := func(h *harness) (map[string]any, func() bool) {
		code, body := h.do("DELETE", "/v0/apps/notes?deleteData=true&reason=asked", "agent", nil)
		if code != 202 {
			t.Fatalf("deleting waits: %d %v", code, body)
		}
		name := field(body, "name").(string)
		var notes cellv1.App
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "notes"}, &notes); err != nil {
			t.Fatal(err)
		}
		return map[string]any{"path": map[string]any{"name": name}, "body": map[string]any{"revision": revisionOf(&notes)}}, func() bool {
			cr, err := h.server.change(t.Context(), name)
			if err != nil {
				t.Fatal(err)
			}
			return cr.Spec.Approval.Decision == "Approved"
		}
	}
	leaves := func(h *harness) (map[string]any, func() bool) {
		if code, body := h.do("POST", "/v0/operations/removeUser", "agent", map[string]any{"path": map[string]any{"name": "ben"}}); code != 202 {
			t.Fatalf("a plan: %d %v", code, body)
		}
		var talk cellv1.Task
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
			t.Fatal(err)
		}
		return map[string]any{"path": map[string]any{"name": "talk"}, "body": map[string]any{"step": talk.Status.Proposal.Step}}, func() bool {
			return !h.server.Identity.(*fakeIdentity).users["ben"].Active
		}
	}
	for op, c := range map[string]struct {
		wants func(*harness) (map[string]any, func() bool)
		path  string
	}{
		"approveChange":   {remove, "/v0/changes/%s/approve"},
		"approveProposal": {leaves, "/v0/tasks/%s/proposal/approve"},
	} {
		for _, who := range []struct {
			name, token       string
			direct, confirmed bool
			code              int
		}{
			{name: "the person", token: "admin", direct: true, code: 200},
			{name: "their assistant", token: "assistant", direct: true, code: 409},
			{name: "their assistant, through callOperation", token: "assistant", code: 409},
			{name: "their assistant, once they agreed", token: "assistant", confirmed: true, code: 200},
			{name: "an app that acts for them", token: "app:wiki", direct: true, code: 403},
		} {
			wiki := installed("wiki", "oidc")
			wiki.Spec.Access.PlatformAPI = []string{op}
			h := yesHarness(t, wiki)
			call, done := c.wants(h)
			h.answered("talk", cellv1.RunSucceeded)
			path := "/v0/operations/" + op
			if who.direct {
				path = fmt.Sprintf(c.path, call["path"].(map[string]any)["name"])
				call, _ = call["body"].(map[string]any)
			} else if who.confirmed {
				call["confirmed"] = true
			}
			code, body := h.do("POST", path, who.token, call)
			if code != who.code || done() != (who.code == 200) || code == 409 && field(body, "code") != "needs-yes" {
				t.Errorf("%s by %s: %d, done %v, want %d: %v", op, who.name, code, done(), who.code, body)
			}
		}
	}
}

// What only the person enters or reads goes through a link of theirs, and
// never through the assistant (E-710).
func TestHandoff(t *testing.T) {
	h := newHarness(t)
	h.server.Domain = "cell.test"
	code, body := h.do("POST", "/v0/operations/createUser", "assistant", map[string]any{"body": map[string]any{"username": "cleo", "name": "Cleo"}, "enter": []string{"password"}})
	id, _ := field(body, "id").(string)
	if code != 202 || field(body, "link") != "https://console.cell.test/finish/"+id || len(id) != 32 {
		t.Fatalf("link: %d %v", code, body)
	}
	ident := h.server.Identity.(*fakeIdentity)
	if _, there := ident.users["cleo"]; there {
		t.Fatal("it ran before the person finished it")
	}
	at := "/v0/me/handoffs/" + id
	if code, _ := h.do("GET", at, "viewer", nil); code != 404 {
		t.Errorf("someone else's: %d", code)
	}
	if code, _ := h.do("POST", at, "assistant", map[string]any{"enter": map[string]string{"password": "x"}}); code != 403 {
		t.Errorf("the assistant finishes it: %d", code)
	}
	for _, enter := range []map[string]string{{}, {"username": "eve"}} {
		if code, _ := h.do("POST", at, "admin", map[string]any{"enter": enter}); code != 400 {
			t.Errorf("enter %v: %d", enter, code)
		}
	}
	if code, body := h.do("POST", at, "admin", map[string]any{"enter": map[string]string{"password": "correct horse battery"}}); code >= 300 {
		t.Fatalf("finish: %d %v", code, body)
	}
	if _, there := ident.users["cleo"]; !there {
		t.Error("it did not run")
	}
	if code, body := h.do("GET", at, "assistant", nil); code != 200 || field(body, "done") == nil || strings.Contains(fmt.Sprint(body), "horse") {
		t.Errorf("the assistant sees that it is done: %d %v", code, body)
	}
	if code, _ := h.do("POST", at, "admin", map[string]any{"enter": map[string]string{"password": "again"}}); code != 409 {
		t.Errorf("twice: %d", code)
	}
	// A token is only for the person's eyes; a failed call can be tried again.
	code, body = h.do("POST", "/v0/operations/createUserToken", "assistant", map[string]any{"path": map[string]any{"name": "nobody"}})
	if code != 202 || field(body, "reads") != true {
		t.Fatalf("an answer for the person: %d %v", code, body)
	}
	at = "/v0/me/handoffs/" + field(body, "id").(string)
	if code, _ := h.do("POST", at, "admin", map[string]any{}); code != 404 {
		t.Errorf("no such account: %d", code)
	}
	if code, body := h.do("GET", at, "admin", nil); code != 200 || field(body, "done") != nil {
		t.Errorf("after it failed: %d %v", code, body)
	}
}

// An agent does what its person may do: a read at once, a change at once
// when they asked for it by its names, else as a plan they approve (E-710).
func TestAgentCallsAnyOperation(t *testing.T) {
	ctx := context.Background()
	var pinged []string
	outside := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { pinged = append(pinged, r.URL.Path) }))
	defer outside.Close()
	defer func(c types.HTTPClient) { notify.HTTPClient = c }(notify.HTTPClient)
	notify.HTTPClient = outside.Client()
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec: cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"},
			Input: "Ping " + outside.URL + "/ours every minute. Lock Anna Berg. Create the group Finance. Take the Slack channel away. Approve the change for Notes. Give her more rights. Set up an account for a program called Export"},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	wait := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-restart"},
		Spec:   cellv1.ChangeRequestSpec{App: "notes", Action: "restart", Risk: "low", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Required: true}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	h := newHarness(t, job, wait, installed("notes", "oidc"))
	h.server.Domain, h.agentTask = "cell.test", "job"
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna Berg", Active: true}
	ident.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben", Active: true}
	call := func(asked, op string, body map[string]any) (int, any) {
		t.Helper()
		h.asked = asked
		return h.do("POST", "/v0/operations/"+op, "agent", body)
	}
	proposal := func() *cellv1.TaskProposal {
		t.Helper()
		var task cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &task); err != nil {
			t.Fatal(err)
		}
		return task.Status.Proposal
	}

	if code, body := call("", "getLoginPolicy", map[string]any{}); code != 200 {
		t.Errorf("a read: %d %v", code, body)
	}
	if code, body := call("", "listUsers", map[string]any{}); code != 200 || len(body.([]any)) == 0 {
		t.Errorf("a tool of its own: %d %v", code, body)
	}
	lock := func(who string) map[string]any {
		return map[string]any{"path": map[string]any{"name": who}}
	}
	if code, body := call("Lock Anna Berg", "lockUser", lock("anna")); code != 200 || ident.users["anna"].Active || field(nth(field(body, "steps"), 0), "outcome") != "done" {
		t.Errorf("asked for: %d %v", code, body)
	}
	if code, body := call("Lock Anna Berg", "lockUser", lock("ben")); code != 202 || !ident.users["ben"].Active || proposal() == nil {
		t.Errorf("someone they did not name: %d %v", code, body)
	}
	var kept plan
	if p := proposal(); p == nil || json.Unmarshal([]byte(p.Values), &kept) != nil || kept.Steps[0].Says != "Lock Ben" {
		t.Errorf("the plan: %+v", kept)
	}
	// A decision is made for them only when they asked for it.
	_, waits := h.do("GET", "/v0/changes/notes-restart", "admin", nil)
	yes := map[string]any{"path": map[string]any{"name": "notes-restart"}, "body": map[string]any{"revision": field(waits, "revision")}}
	if code, body := call("", "approveChange", yes); code != 409 || field(body, "code") != "theirs-to-decide" {
		t.Errorf("a decision nobody asked for: %d %v", code, body)
	}
	if code, body := call("Approve the change for Notes", "approveChange", yes); code != 200 {
		t.Errorf("a decision asked for: %d %v", code, body)
	} else if out := field(nth(field(body, "steps"), 0), "outcome"); out != "done" {
		t.Errorf("a decision asked for: %v", body)
	}
	// What gives rights names whom, and what cannot be undone waits.
	if code, body := call("Give her more rights", "changeGroupMembers", map[string]any{"path": map[string]any{"name": "cell-admins"}, "body": map[string]any{"add": []string{"anna"}}}); code != 202 {
		t.Errorf("rights without a name: %d %v", code, body)
	}
	if code, body := call("Lock Anna Berg", "removeUser", map[string]any{"path": map[string]any{"name": "anna"}}); code != 202 || ident.users["anna"].Username == "" {
		t.Errorf("for good: %d %v", code, body)
	}
	// It calls outside only where they said (E-1054).
	for path, want := range map[string]int{"/ours": 200, "/theirs": 202} {
		if code, body := call("Ping "+outside.URL+"/ours every minute", "setPingAddress", map[string]any{"body": map[string]any{"url": outside.URL + path}}); code != want {
			t.Errorf("a ping of %s: %d %v", path, code, body)
		}
	}
	if strings.Join(pinged, " ") != "/ours" {
		t.Errorf("called: %v", pinged)
	}
	// Something new goes by the name they gave it (E-894).
	program := func(name string) map[string]any {
		return map[string]any{"body": map[string]any{"username": strings.ToLower(name), "name": name, "machine": true}}
	}
	if code, body := call("Set up an account for a program called Export", "createUser", program("Export")); code != 200 || !ident.users["export"].Machine {
		t.Errorf("an account for a program: %d %v", code, body)
	}
	if code, body := call("Set up an account for a program called Export", "createUser", program("Import")); code != 202 || ident.users["import"].Username != "" {
		t.Errorf("an account nobody asked for: %d %v", code, body)
	}
	// A password goes past the agent.
	if code, body := call("", "createUser", map[string]any{"body": map[string]any{"username": "cleo", "name": "Cleo"}, "enter": []string{"password"}}); code != 202 || field(body, "task") != "job" || field(body, "link") == nil {
		t.Errorf("a link: %d %v", code, body)
	}
	if code, body := call("", "stopTask", map[string]any{"path": map[string]any{"name": "job"}}); code != 403 {
		t.Errorf("its own task: %d %v", code, body)
	}
}

// A sentence about an app is the yes to a change of it only when it asks for
// that change, as it waits (E-866).
func TestAgentApprovesOnlyWhatWasAsked(t *testing.T) {
	const restart, approve = "Please restart Notes.", "Approve the change for Notes."
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}, Input: restart + " " + approve + " Approve deleting anna in Notes. Ja, genehmige das Löschen von Notes."},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	title := cellv1.ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"title":"Notes 2"}`)}}
	rules := cellv1.ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"commandRules":[{"argv":["occ","x"]}]}`)}}
	command := func(effect string) cellv1.ChangeRequestSpec {
		return cellv1.ChangeRequestSpec{Action: "command", Command: &cellv1.ChangeCommand{Argv: []string{"occ", "user:delete", "anna"}, Effect: effect}}
	}
	for _, c := range []struct {
		name, asked string
		spec        cellv1.ChangeRequestSpec
		body        map[string]any
		second, ok  bool
	}{
		{"a restart asked for", restart, cellv1.ChangeRequestSpec{Action: "restart"}, nil, true, true},
		{"rewritten to open the app", restart, title, map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{}}}}, false, false},
		{"rewritten, though approved", approve, title, map[string]any{"patch": map[string]any{"title": "x"}}, false, false},
		{"without its checks", approve, title, map[string]any{"checks": []any{}}, false, false},
		{"made a rule", approve, command(cellv1.EffectChange), map[string]any{"trust": map[string]any{}}, false, false},
		{"a command that deletes", restart, command(cellv1.EffectDelete), nil, false, false},
		{"a command that deletes, approved", approve, command(cellv1.EffectDelete), nil, false, false},
		{"a command that deletes, approved as that", "Approve deleting anna in Notes.", command(cellv1.EffectDelete), nil, false, true},
		{"a removal with its data, approved as that", "Ja, genehmige das Löschen von Notes.", cellv1.ChangeRequestSpec{Action: "remove", DeleteData: true}, nil, false, true},
		{"a removal with its data, approved", approve, cellv1.ChangeRequestSpec{Action: "remove", DeleteData: true}, nil, false, false},
		{"command rules", restart, rules, nil, false, false},
		{"approved by name", approve, title, nil, false, true},
		{"approved, but which", approve, rules, nil, true, false},
	} {
		wait := func(name string, spec cellv1.ChangeRequestSpec) *cellv1.ChangeRequest {
			spec.App, spec.Risk, spec.Requester, spec.Approval = "notes", "low", cellv1.Requester{Kind: "Agent", Name: "ops"}, cellv1.Approval{Required: true}
			return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
		}
		objs := []client.Object{job.DeepCopy(), wait("waits", c.spec), installed("notes", "oidc")}
		if c.second {
			objs = append(objs, wait("other", title))
		}
		h := newHarness(t, objs...)
		h.server.Domain, h.agentTask = "cell.test", "job"
		_, seen := h.do("GET", "/v0/changes/waits", "admin", nil)
		body := map[string]any{"revision": field(seen, "revision")}
		maps.Copy(body, c.body)
		h.asked = c.asked
		code, out := h.do("POST", "/v0/operations/approveChange", "agent", map[string]any{"path": map[string]any{"name": "waits"}, "body": body})
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "waits"}, &cr); err != nil {
			t.Fatal(err)
		}
		if approved := cr.Spec.Approval.Decision == "Approved"; approved != c.ok || !c.ok && (code != 409 || field(out, "code") != "theirs-to-decide") {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}
}

// Opening the app a task is about through setAccess counts as asked for as
// it does through updateApp: the groups it has already need no word, one
// nobody named waits (E-795).
func TestAgentOpensItsApp(t *testing.T) {
	ctx := context.Background()
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", App: "books", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}, Input: "Please open the wiki for marketing."},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	books := installed("books", "oidc")
	books.Spec.Access.Groups = []string{"engineering"}
	h := newHarness(t, job, books)
	h.agentTask, h.asked = "job", "Please open the wiki for marketing."
	h.server.Identity.(*fakeIdentity).groups["marketing"] = nil
	h.server.Identity.(*fakeIdentity).groups["engineering"] = nil
	h.server.Identity.(*fakeIdentity).groups["sales"] = nil
	open := func(groups ...string) (int, any) {
		return h.do("POST", "/v0/operations/setAccess", "agent", map[string]any{"path": map[string]any{"name": "books"}, "body": map[string]any{"groups": groups}})
	}
	for _, more := range [][]string{{"engineering", "marketing", "sales"}, {}} {
		code, body := open(more...)
		var all cellv1.ChangeRequestList
		if err := h.kube.List(ctx, &all); err != nil {
			t.Fatal(err)
		}
		if code != 202 || len(all.Items) > 0 {
			t.Errorf("more than they asked for, %v: %d %v", more, code, body)
		}
	}
	code, body := open("engineering", "marketing")
	name, _ := field(nth(field(body, "steps"), 0), "change").(string)
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil || cr.Spec.Approval.Decision != "Approved" {
		t.Errorf("what they asked for: %d %v, %v %+v", code, body, err, cr.Spec.Approval)
	}
}

// What a run waits for goes to an outside agent as data, and its answer
// runs as the person who signed it in (E-710).
func TestA2ADecisions(t *testing.T) {
	ctx := context.Background()
	done := metav1.Now()
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "x", Agent: "ops", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount, Result: "I would restart it.", FinishedAt: &done}}
	wait := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-restart"},
		Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restart", Reason: "It hangs.", Risk: "low", Task: "job", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
			Approval: cellv1.Approval{Required: true}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	h := newHarness(t, job, wait, installed("notes", "oidc"))
	get := func() any {
		return field(h.rpc("ops", "admin", "GetTask", map[string]any{"id": "job-1"}), "result")
	}
	task := get()
	parts, _ := field(task, "status", "message", "parts").([]any)
	if field(task, "status", "state") != "TASK_STATE_INPUT_REQUIRED" || len(parts) != 2 || field(nth(field(parts[1], "data", "decisions"), 0), "id") != "change:notes-restart" {
		t.Fatalf("waits: %v", task)
	}
	answer := func(d map[string]any) any {
		return h.rpc("ops", "admin", "SendMessage", map[string]any{"message": map[string]any{"messageId": "m", "taskId": "job-1", "role": "ROLE_USER", "parts": []any{map[string]any{"data": map[string]any{"decision": d}}}}})
	}
	if body := answer(map[string]any{"id": "change:other", "answer": "yes"}); field(body, "error") == nil {
		t.Errorf("one that does not wait: %v", body)
	}
	if body := answer(map[string]any{"id": "change:notes-restart", "answer": "yes"}); field(body, "error") != nil || field(body, "result", "task", "status", "state") != "TASK_STATE_COMPLETED" {
		t.Errorf("answered: %v", body)
	}
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "notes-restart"}, &cr); err != nil || cr.Spec.Approval.Decision != "Approved" || cr.Spec.Approval.By != "admin-user" {
		t.Errorf("the change: %v %+v", err, cr.Spec.Approval)
	}
}

// Models call an app by "app": that is its name, in the path as elsewhere
// (E-1219).
func TestAnotherNameInThePath(t *testing.T) {
	op, err := callableOf("restartApp")
	if err != nil {
		t.Fatal(err)
	}
	p := planOperation{Operation: "restartApp", Path: strs{"app": "nextcloud"}}
	op.place(&p)
	if err := op.check(p, nil); err != nil || p.Path["name"] != "nextcloud" || len(p.Path) != 1 {
		t.Errorf("%v: %v", p.Path, err)
	}
}
