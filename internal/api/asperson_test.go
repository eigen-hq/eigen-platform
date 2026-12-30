package api

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// fakeExchange stands for the identity's token exchange: a token for an
// app names the app and the token it came from.
type fakeExchange struct {
	// ident knows whom the platform may act for; nil for everyone.
	ident *fakeIdentity
	// down is an identity that does not answer.
	down bool
	// ends is when a token for a person who is not here ends; without it the
	// token says nothing of that.
	ends func() time.Time
}

func (fakeExchange) ForApp(_ context.Context, token, app string) (string, error) {
	return app + "-token-of:" + token, nil
}

func (f fakeExchange) ForPerson(_ context.Context, id, app string) (string, error) {
	if f.down {
		return "", keycloak.ErrAway
	}
	if f.ident != nil {
		f.ident.mu.Lock()
		defer f.ident.mu.Unlock()
		if !slices.Contains(f.ident.known, id) {
			return "", errNotThem
		}
	}
	if f.ends != nil {
		return app + "-token-for:" + id + "." + base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, f.ends().Unix())) + ".", nil
	}
	return app + "-token-for:" + id, nil
}

// An app takes only the tokens the MCP gateway's client got for it, so the
// platform acts there with those, whomever the person's own token is for
// (E-1203).
func TestTokensForApps(t *testing.T) {
	var asked []string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		id, secret = cmp.Or(r.FormValue("client_id"), id), cmp.Or(r.FormValue("client_secret"), secret)
		asked = append(asked, strings.Join([]string{id, secret, r.FormValue("audience"), r.FormValue("scope"), r.FormValue("subject_token")}, " "))
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "for-" + r.FormValue("audience")})
	}))
	defer idp.Close()
	tokens := &Tokens{Introspect: idp.URL + "/token/introspect", Secret: "ours", Gateway: "theirs", HTTP: http.DefaultClient}
	token := func(claims string) string { return "h." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".s" }
	assistant := token(`{"aud":["cell-platform","cell-mcp"]}`)
	for subject, want := range map[string][]string{
		assistant:                        {"cell-mcp theirs crm  " + assistant},
		token(`{"aud":"cell-platform"}`): {"cell-platform ours cell-mcp cell-apps " + token(`{"aud":"cell-platform"}`), "cell-mcp theirs crm  for-cell-mcp"},
		"opaque":                         {"cell-platform ours cell-mcp cell-apps opaque", "cell-mcp theirs crm  for-cell-mcp"},
	} {
		asked = nil
		if got, err := tokens.ForApp(context.Background(), subject, "crm"); err != nil || got != "for-crm" || !slices.Equal(asked, want) {
			t.Errorf("from %s: %q %v, asked %q", subject, got, err, asked)
		}
	}
}

// appHarness has app tasks (own sign-in) and app wiki (behind the cell's
// sign-in), both open to admin-user, served by one fake app that records
// what reached it.
func appHarness(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (*harness, *[]*http.Request, *[]string) {
	t.Helper()
	tasks, wiki := installed("tasks", "oidc"), installed("wiki", "proxy")
	tasks.Status.URL, wiki.Status.URL = "https://tasks.example.test", "https://wiki.example.test"
	h := newHarness(t, tasks, wiki)
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"admin-user", "tasks"}: true, {"admin-user", "wiki"}: true}
	h.server.Exchange = fakeExchange{}
	if err := h.kube.Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: cell.AppKeys, Namespace: cell.SystemNamespace}}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var reqs []*http.Request
	var bodies []string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		reqs, bodies = append(reqs, r), append(bodies, string(data))
		mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(app.Close)
	h.server.Apps = app.URL
	return h, &reqs, &bodies
}

func okJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"id":7,"title":"Mueller offer"}`)
}

// A person calls an app's own API with their own rights there: the app
// gets a token of theirs meant for it alone, or their own key for it once
// they gave one, never what the caller sent (E-535).
func TestCallAppAPIAsThePerson(t *testing.T) {
	h, reqs, bodies := appHarness(t, okJSON)
	call := map[string]any{"method": "PUT", "path": "/api/v1/projects/3/tasks?x=1", "body": map[string]any{"title": "Mueller offer"}}
	code, body := h.do("POST", "/v0/apps/tasks/api", "admin", call)
	if code != 200 || field(body, "status") != float64(200) || field(body, "body", "id") != float64(7) || field(body, "as") != "admin-user, with admin-user's sign-in" {
		t.Fatalf("call: %d %v", code, body)
	}
	r := (*reqs)[0]
	if r.Method != "PUT" || r.URL.Path != "/api/v1/projects/3/tasks" || r.URL.RawQuery != "x=1" || r.Header.Get("Authorization") != "Bearer tasks-token-of:admin" ||
		r.Header.Get("Content-Type") != "application/json" || (*bodies)[0] != `{"title":"Mueller offer"}` {
		t.Errorf("app got %s %s auth %q body %s", r.Method, r.URL, r.Header.Get("Authorization"), (*bodies)[0])
	}
	// Their own key, once given: shown nowhere, sent to the app alone.
	code, body = h.do("PUT", "/v0/me/app-keys/tasks", "admin", map[string]any{"key": "tk_secret", "scheme": "Bearer"})
	if code != 200 || strings.Contains(toJSON(body), "tk_secret") {
		t.Fatalf("set key: %d %v", code, body)
	}
	code, body = h.do("GET", "/v0/me/app-keys", "admin", nil)
	if code != 200 || field(nth(field(body, "data"), 0), "app") != "tasks" || strings.Contains(toJSON(body), "tk_secret") {
		t.Errorf("list keys: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/tasks/api", "admin", map[string]any{"method": "GET", "path": "/api/v1/tasks"}); code != 200 || field(body, "as") != "admin-user, with admin-user's own key" {
		t.Fatalf("call with key: %d %v", code, body)
	}
	if got := (*reqs)[1].Header.Get("Authorization"); got != "Bearer tk_secret" {
		t.Errorf("app got %q", got)
	}
	if code, _ := h.do("DELETE", "/v0/me/app-keys/tasks", "admin", nil); code != 204 {
		t.Errorf("remove key: %d", code)
	}
	// An app behind the cell's sign-in knows the person by its header.
	if code, body := h.do("POST", "/v0/apps/wiki/api", "admin", map[string]any{"method": "GET", "path": "/api/pages"}); code != 200 || field(body, "as") != "admin-user, with the cell's sign-in" {
		t.Fatalf("proxy app: %d %v", code, body)
	}
	if r := (*reqs)[2]; r.Header.Get(cell.UserHeader) != "admin-user" || r.Header.Get("Authorization") != "" || r.Host != "wiki.example.test" {
		t.Errorf("proxy app got user %q auth %q host %q", r.Header.Get(cell.UserHeader), r.Header.Get("Authorization"), r.Host)
	}
	// One behind it that checks its own tokens (Memos) gets the key too.
	if code, body := h.do("PUT", "/v0/me/app-keys/wiki", "admin", map[string]any{"key": "memos_pat", "scheme": "Bearer"}); code != 200 {
		t.Fatalf("set proxy key: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/wiki/api", "admin", map[string]any{"method": "GET", "path": "/api/pages"}); code != 200 || field(body, "as") != "admin-user, with admin-user's own key" {
		t.Fatalf("proxy app with key: %d %v", code, body)
	}
	if r := (*reqs)[3]; r.Header.Get("Authorization") != "Bearer memos_pat" || r.Header.Get(cell.UserHeader) != "admin-user" {
		t.Errorf("proxy app with key got auth %q user %q", r.Header.Get("Authorization"), r.Header.Get(cell.UserHeader))
	}
	// Who the call is for is the platform's to say; nothing leaves the app.
	for _, bad := range []map[string]any{
		{"method": "GET", "path": "/x", "headers": map[string]string{"Authorization": "Bearer stolen"}},
		{"method": "GET", "path": "/x", "headers": map[string]string{cell.UserHeader: "boss"}},
		{"method": "GET", "path": "/x", "headers": map[string]string{"X-Auth-Request-User": "boss"}},
		{"method": "GET", "path": "/x", "headers": map[string]string{"X-HTTP-Method-Override": "DELETE"}},
		{"method": "GET", "path": "/x?_method=DELETE"},
		{"method": "GET", "path": "/x?%5Fmethod=DELETE"},
		{"method": "GET", "path": "/x?_METHOD[a]=DELETE"},
		{"method": "GET", "path": "//evil.example/x"},
		{"method": "TRACE", "path": "/x"},
		{"method": "GET", "path": "/x", "body": map[string]any{"a": 1}},
	} {
		if code, body := h.do("POST", "/v0/apps/tasks/api", "admin", bad); code != 400 {
			t.Errorf("%v: %d %v", bad, code, body)
		}
	}
	if len(*reqs) != 4 {
		t.Errorf("%d calls reached the app, want 4", len(*reqs))
	}
	// Someone who may not open the app works in it for nobody.
	if code, _ := h.do("POST", "/v0/apps/tasks/api", "viewer", map[string]any{"method": "GET", "path": "/x"}); code != 403 {
		t.Errorf("viewer without access: %d", code)
	}
}

// An agent reads an app as the person its task works for, signed in or not
// (E-1211); anything else it proposes as a plan step, which runs as the person
// who approves it (E-535).
func TestAgentWorksInAppForTheRequester(t *testing.T) {
	h, reqs, _ := appHarness(t, okJSON)
	h.agentTask = agentWork
	// A task about the whole cell, as Ops gets for work inside apps.
	var task cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.App, task.Spec.Kind = "", "ask"
	if err := h.kube.Update(context.Background(), &task); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/api/v1/tasks"}); code != 409 || field(body, "code") != "no-sign-in" {
		t.Fatalf("without a word of theirs: %d %v", code, body)
	}
	h.lastSaid(time.Now())
	code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/api/v1/tasks"})
	if code != 200 || (*reqs)[0].Header.Get("Authorization") != "Bearer tasks-token-for:uid-admin-user" {
		t.Fatalf("read: %d %v", code, body)
	}
	// What it read is the person's: the task becomes theirs alone (E-236).
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil || !task.Status.Private {
		t.Errorf("the task stays open to others after reading as the person: %v", err)
	}
	code, body = h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "DELETE", "path": "/api/v1/tasks/7"})
	if code != 403 || field(body, "code") != "propose-step" || field(nth(field(body, "next"), 0), "operation") != "runPlan" {
		t.Fatalf("delete: %d %v", code, body)
	}
	if len(*reqs) != 1 {
		t.Fatalf("%d calls reached the app", len(*reqs))
	}
	// Whoever the identity was never told of is made known to it first.
	h.server.Exchange = fakeExchange{ident: h.server.Identity.(*fakeIdentity)}
	if code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/x"}); code != 200 {
		t.Errorf("somebody new: %d %v", code, body)
	}
	h.server.Exchange = fakeExchange{down: true}
	if code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/x"}); code != 503 || field(body, "code") != "unavailable" {
		t.Errorf("the identity is away: %d %v", code, body)
	}
	h.server.Exchange = fakeExchange{}
	// Whom outside a step sends to stands beside it, whatever the agent's words
	// leave out: of a call and of a command.
	call := func(method, path string, more map[string]any) any {
		c := map[string]any{"app": "tasks", "method": method, "path": path}
		maps.Copy(c, more)
		return map[string]any{"call": c}
	}
	command := func(argv ...string) any {
		return map[string]any{"command": map[string]any{"app": "tasks", "argv": argv, "effect": "change", "says": "Set it up"}}
	}
	mail, web := "probe@example.com", "https://probe.example.com"
	for _, x := range []struct {
		to   string
		step any
	}{
		{mail, call("POST", "/api/v1/invites", map[string]any{"body": map[string]any{"email": mail}, "says": "Invite somebody"})},
		{mail, call("POST", "/api/v1/invites", map[string]any{"body": map[string]any{"a": strings.Repeat("x", 400), "email": mail}})},
		{mail, call("POST", "/api/v1/invites/"+mail, nil)},
		{mail, call("POST", "/api/v1/invites?email="+mail, nil)},
		{web + "/x", call("GET", "/api/v1/fetch?url="+web+"/x", map[string]any{"says": "Look"})},
		{"", call("GET", "/api/v1/people?email="+mail, map[string]any{"says": "Look"})},
		{mail, command("/app/tasks", "invite", mail)},
		{web, command("/app/tasks", "relay", "probe.example.com:25")},
		{"", command("/app/tasks", "import", "offer.csv")},
	} {
		code, body = h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{x.step}})
		var kept plan
		if raw, _ := json.Marshal(field(body, "values")); code != 202 || json.Unmarshal(raw, &kept) != nil || len(kept.Steps) != 1 {
			t.Fatalf("%v: %d %v", x.step, code, body)
		}
		got := ""
		if w := kept.Steps[0].With; len(w) == 1 && w[0].Name == "Goes to" {
			got = w[0].Value.(string)
		}
		if got != x.to {
			t.Errorf("%v goes to %q, the card says %q", x.step, x.to, got)
		}
	}
	// The plan: kept for the person, run as them once they approve.
	plan := map[string]any{"steps": []any{map[string]any{"call": map[string]any{"app": "tasks", "method": "DELETE", "path": "/api/v1/tasks/7"}}}}
	if code, body := h.do("POST", "/v0/plans", "agent", plan); code != 202 {
		t.Fatalf("propose: %d %v", code, body)
	}
	h.agentTask = ""
	code, body = h.do("POST", "/v0/plans", "admin", plan)
	if code != 200 || field(nth(field(body, "steps"), 0), "outcome") != "done" || !strings.HasPrefix(field(nth(field(body, "steps"), 0), "says").(string), "Delete something in ") ||
		!strings.HasPrefix(field(nth(field(body, "steps"), 0), "output").(string), `200 {"id":7`) {
		t.Fatalf("run: %d %v", code, body)
	}
	if r := (*reqs)[2]; r.Method != "DELETE" || r.Header.Get("Authorization") != "Bearer tasks-token-of:admin" {
		t.Errorf("app got %s auth %q", r.Method, r.Header.Get("Authorization"))
	}
}

// A step the app refuses fails the plan with the app's words.
func TestPlanCallStepFails(t *testing.T) {
	h, _, _ := appHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"not your project"}`)
	})
	plan := map[string]any{"steps": []any{
		map[string]any{"call": map[string]any{"app": "tasks", "method": "POST", "path": "/api/v1/tasks/7", "body": map[string]any{"done": true}}},
		map[string]any{"call": map[string]any{"app": "tasks", "method": "POST", "path": "/api/v1/tasks/8", "body": map[string]any{"done": true}}},
	}}
	code, body := h.do("POST", "/v0/plans", "admin", plan)
	steps := field(body, "steps")
	if code != 200 || field(nth(steps, 0), "outcome") != "failed" || !strings.Contains(field(nth(steps, 0), "detail").(string), "not your project") || field(nth(steps, 1), "outcome") != "skipped" {
		t.Fatalf("%d %v", code, body)
	}
}

func TestFindAppAPI(t *testing.T) {
	h, reqs, _ := appHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/swagger.v1.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, swagger2Doc)
	})
	code, body := h.do("GET", "/v0/apps/tasks/api?find=close+issue", "admin", nil)
	if code != 200 || field(body, "doc") != "/swagger.v1.json" || field(body, "operations") != float64(3) {
		t.Fatalf("%d %v", code, body)
	}
	top := nth(field(body, "found"), 0)
	if field(top, "method") != "PATCH" || field(top, "path") != "/api/v1/repos/{owner}/{repo}/issues/{index}" || field(top, "body", "state") != "string" {
		t.Errorf("top: %v", top)
	}
	// What an operation is about counts more than what it mentions.
	about := func(summary, path string) apiOp {
		return apiOp{Summary: summary, Path: path, text: strings.ToLower(summary + " " + path)}
	}
	create, comment := about("Create task", "/task/{project}"), about("Create comment", "/task/{task}/comment")
	if words := []string{"create", "tasks"}; create.fits(words) <= comment.fits(words) || comment.fits(words) == 0 || comment.fits([]string{"invoice"}) != 0 {
		t.Errorf("create tasks: %d for making one, %d for a comment", create.fits(words), comment.fits(words))
	}
	many := apiOp{Params: slices.Repeat([]apiParam{{Name: "filter"}}, maxParams+1)}
	many.Params[maxParams] = apiParam{Name: "id", Required: true}
	if s := many.short(); len(s.Params) != maxParams || s.Params[0].Name != "id" || !slices.Equal(s.More, []string{"filter"}) || len(many.Params) != maxParams+1 {
		t.Errorf("many parameters: %+v", s)
	}
	// The description is read once and kept; it asked for no sign-in.
	n := len(*reqs)
	if code, body := h.do("GET", "/v0/apps/tasks/api", "admin", nil); code != 200 || field(nth(field(body, "tags"), 0), "tag") != "issue" {
		t.Errorf("tags: %d %v", code, body)
	}
	if len(*reqs) != n {
		t.Errorf("read again")
	}
	for _, r := range *reqs {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("%s got a sign-in", r.URL.Path)
		}
	}
}

func TestParseOpenAPI3(t *testing.T) {
	d := parseAPIDoc([]byte(openapi3Doc))
	if d == nil || len(d.ops) != 1 || d.title != "Tasks" {
		t.Fatalf("%+v", d)
	}
	op := d.ops[0]
	if op.Method != "PUT" || op.Path != "/api/v1/projects/{id}/tasks" || op.Body["title"] != "string *" || op.Params[0].Name != "id" || !op.Params[0].Required {
		t.Errorf("%+v", op)
	}
	if parseAPIDoc([]byte("<html>")) != nil || parseAPIDoc([]byte(`{"paths":{}}`)) != nil {
		t.Errorf("not a description")
	} // A long description is read, one that would fill the memory is not
	// (E-1075): 2 MB of operations, and of tiny fields.
	one := `"/repos/%d/comments":{"get":{"tags":["issue"],"summary":"List all comments on an issue in a repository of the company","operationId":"issueGetComments","parameters":[{"type":"string","description":"owner of the repository","name":"owner","in":"path","required":true}],"responses":{"200":{"$ref":"#/responses/CommentList"}}}}`
	var long []string
	for i := range 6000 {
		long = append(long, strings.Replace(one, "%d", strconv.Itoa(i), 1))
	}
	if d := parseAPIDoc([]byte(`{"swagger":"2.0","paths":{` + strings.Join(long, ",") + `}}`)); d == nil || len(d.ops) != 6000 {
		t.Errorf("a long description is not read: %v", d)
	}
	tiny := `{"swagger":"2.0","paths":{"/x":{"get":{}}},"x":[` + strings.Repeat(`{"a":1},`, 120_000) + `1]}`
	if parseAPIDoc([]byte(tiny)) != nil || parseAPIDoc([]byte("# yaml\n"+tiny[:len(tiny)/2]+"1]}")) != nil {
		t.Error("a description of tiny fields is read")
	}

}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

const swagger2Doc = `{"swagger":"2.0","info":{"title":"Forge"},"basePath":"/api/v1","paths":{
 "/repos/{owner}/{repo}/issues/{index}":{"parameters":[{"name":"owner","in":"path","type":"string","required":true}],
  "patch":{"operationId":"issueEditIssue","summary":"Edit an issue, such as close it","tags":["issue"],
   "parameters":[{"name":"body","in":"body","schema":{"$ref":"#/definitions/EditIssueOption"}}]},
  "get":{"operationId":"issueGetIssue","summary":"Get an issue","tags":["issue"]}},
 "/user":{"get":{"operationId":"userGetCurrent","summary":"Get the user","tags":["user"]}}},
 "definitions":{"EditIssueOption":{"type":"object","properties":{"state":{"type":"string"},"title":{"type":"string"}}}}}`

const openapi3Doc = `openapi: 3.0.0
info: {title: Tasks}
servers: [{url: "https://tasks.example/api/v1"}]
paths:
  /projects/{id}/tasks:
    put:
      summary: Create a task
      parameters: [{$ref: "#/components/parameters/id"}]
      requestBody:
        content:
          application/json:
            schema: {$ref: "#/components/schemas/Task"}
components:
  parameters:
    id: {name: id, in: path, required: true, schema: {type: integer}}
  schemas:
    Task: {type: object, required: [title], properties: {title: {type: string}, due_date: {type: string}}}
`

// An agent never holds a person's key: it proposes it, and the person
// types it into the approval, which keeps it as theirs (E-535, E-202).
func TestAgentProposesAppKey(t *testing.T) {
	ctx := context.Background()
	work := pendingTask("work")
	work.UID = "u-work"
	work.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, work, installed("tasks", "oidc"))
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"admin-user", "tasks"}: true}
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	if err := mem.Append(ctx, "u-work", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: cell.AppKeys, Namespace: cell.SystemNamespace}}); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "work"
	if code, body := h.do("PUT", "/v0/me/app-keys/tasks", "agent", map[string]any{"key": "tk_x"}); code != 400 {
		t.Errorf("key from the agent: %d %v", code, body)
	}
	code, body := h.do("PUT", "/v0/me/app-keys/tasks", "agent", map[string]any{"scheme": "Bearer"})
	if code != 202 || field(body, "operation") != "setMyAppKey" || toJSON(field(body, "credentials")) != `["key"]` || field(body, "values", "app") != "tasks" {
		t.Fatalf("proposal: %d %v", code, body)
	}
	step := field(body, "step")
	var tk cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "work"}, &tk); err != nil {
		t.Fatal(err)
	}
	tk.Status.Phase = cellv1.RunWaitingForInput
	if err := h.kube.Status().Update(ctx, &tk); err != nil {
		t.Fatal(err)
	}
	h.agentTask = ""
	code, body = h.do("POST", "/v0/tasks/work/proposal/approve", "admin", map[string]any{"step": step, "credentials": map[string]any{"key": "tk_secret"}})
	if code != 200 || strings.Contains(toJSON(body), "tk_secret") {
		t.Fatalf("approve: %d %v", code, body)
	}
	k, err := h.server.appKey(ctx, "tasks", "uid-admin-user")
	if err != nil || k == nil || k.Key != "tk_secret" || appKeyHeader(k) != "Bearer tk_secret" {
		t.Errorf("kept %+v %v", k, err)
	}
}

// An app with no login that only the company network reaches is not
// called through the API, which anyone signed in reaches from anywhere
// (E-528).
func TestCallAppAPINetworkOnlyWithoutLogin(t *testing.T) {
	h, reqs, _ := appHarness(t, okJSON)
	intra := installed("intra", "none")
	intra.Spec.Access.Reach = cellv1.AppReachNetwork
	if err := h.kube.Create(context.Background(), intra); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("POST", "/v0/apps/intra/api", "admin", map[string]any{"method": "GET", "path": "/x"})
	if code != 403 || field(body, "code") != "reach-network-only" {
		t.Errorf("network-only app without login: %d %v", code, body)
	}
	if len(*reqs) != 0 {
		t.Errorf("%d calls reached the app, want none", len(*reqs))
	}
}

// A call through the platform keeps to the app's path rules, as its
// address does: it reaches the app past its ingress (E-545).
func TestCallAppAPIKeepsPathRules(t *testing.T) {
	h, reqs, _ := appHarness(t, okJSON)
	var wiki cellv1.App
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "wiki"}, &wiki); err != nil {
		t.Fatal(err)
	}
	wiki.Spec.Rules = []cellv1.Rule{
		{Name: "it admin", Effect: cellv1.RuleSignIn, Path: "/admin", When: []cellv1.Match{{Groups: []string{"it"}}}},
		{Name: "no installer", Effect: cellv1.RuleDeny, Path: "/install.php"},
	}
	if err := h.kube.Update(context.Background(), &wiki); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/admin/users", "/install.php", "/x/../admin"} {
		code, body := h.do("POST", "/v0/apps/wiki/api", "admin", map[string]any{"method": "GET", "path": path})
		if code != 403 || field(body, "code") != "reach-rule" {
			t.Errorf("%s: %d %v", path, code, body)
		}
	}
	if len(*reqs) != 0 {
		t.Fatalf("%d calls reached the app, want none", len(*reqs))
	}
	if code, body := h.do("POST", "/v0/apps/wiki/api", "admin", map[string]any{"method": "GET", "path": "/api/pages"}); code != 200 {
		t.Errorf("a path no rule names: %d %v", code, body)
	}
	h.server.Identity.(*fakeIdentity).users["admin-user"] = keycloak.User{UID: "uid-admin-user", Username: "admin-user", Active: true, Groups: []string{GroupAdmins, "it"}}
	if code, body := h.do("POST", "/v0/apps/wiki/api", "admin", map[string]any{"method": "GET", "path": "/admin/users"}); code != 200 {
		t.Errorf("a member of it at /admin: %d %v", code, body)
	}
}

// An app with a login of its own whose API takes keys: the cell's admins,
// and agents working for them, call it with the key the platform made for
// its admin, without anyone making a key; anyone else uses a key of their
// own or is told to make one (E-596).
func TestCallAppAPIWithAdminKey(t *testing.T) {
	// Its own login, or the cell's in front of an API that takes only its
	// own keys (E-610): the same.
	for _, mode := range []string{"none", "oidc"} {
		t.Run(mode, func(t *testing.T) {
			h, reqs, _ := appHarness(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") == "Bearer umami_gone" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				okJSON(w, r)
			})
			ctx := context.Background()
			app := installed("insights", mode)
			app.Spec.Access.Auth.AdminKey = &cellv1.AdminKey{Scheme: "Bearer", Prefix: "umami_"}
			app.Status.URL = "https://insights.example.test"
			if err := h.kube.Create(ctx, app); err != nil {
				t.Fatal(err)
			}
			ident := h.server.Identity.(*fakeIdentity)
			ident.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true}
			// Behind the cell's sign-in, whom its groups let in.
			ident.access = map[[2]string]bool{{"admin-user", "insights"}: true, {"viewer-user", "insights"}: true}
			read := map[string]any{"method": "GET", "path": "/api/websites"}
			// Before the operator made it, a call says so.
			if code, body := h.do("POST", "/v0/apps/insights/api", "admin", read); code != 409 || field(body, "code") != "no-admin-key" {
				t.Fatalf("without the key: %d %v", code, body)
			}
			key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: cell.AppAdminKeySecret, Namespace: "app-insights"}, Data: map[string][]byte{cell.AppAdminKey: []byte("umami_k1")}}
			if err := h.kube.Create(ctx, key); err != nil {
				t.Fatal(err)
			}
			if code, body := h.do("POST", "/v0/apps/insights/api", "admin", read); code != 200 || field(body, "as") != "admin-user, with "+adminKeyHow {
				t.Fatalf("admin: %d %v", code, body)
			}
			if got := (*reqs)[0].Header.Get("Authorization"); got != "Bearer umami_k1" {
				t.Errorf("app got %q", got)
			}
			// An agent working for the admin gets it on their word.
			h.agentTask = agentWork
			h.lastSaid(h.server.now())
			var task cellv1.Task
			if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
				t.Fatal(err)
			}
			task.Spec.App, task.Spec.Kind = "", "ask"
			if err := h.kube.Update(ctx, &task); err != nil {
				t.Fatal(err)
			}
			if code, body := h.do("POST", "/v0/apps/insights/api", "agent", read); code != 200 || (*reqs)[1].Header.Get("Authorization") != "Bearer umami_k1" {
				t.Fatalf("agent for the admin: %d %v", code, body)
			}
			h.agentTask = ""
			// Someone else reaches the app, but not as its admin.
			if code, body := h.do("POST", "/v0/apps/insights/api", "viewer", read); code != 409 || field(body, "code") != "no-sign-in" ||
				field(nth(field(body, "next"), 0), "operation") != "setMyAppKey" {
				t.Fatalf("viewer without a key: %d %v", code, body)
			}
			if code, body := h.do("PUT", "/v0/me/app-keys/insights", "viewer", map[string]any{"key": "umami_own"}); code != 200 {
				t.Fatalf("viewer's own key: %d %v", code, body)
			}
			if code, body := h.do("POST", "/v0/apps/insights/api", "viewer", read); code != 200 || (*reqs)[2].Header.Get("Authorization") != "Bearer umami_own" {
				t.Fatalf("viewer with a key: %d %v", code, body)
			}
			if len(*reqs) != 3 {
				t.Fatalf("%d calls reached the app, want 3", len(*reqs))
			}
			// A key the app no longer takes says how to get it back.
			key.Data[cell.AppAdminKey] = []byte("umami_gone")
			if err := h.kube.Update(ctx, key); err != nil {
				t.Fatal(err)
			}
			if code, body := h.do("POST", "/v0/apps/insights/api", "admin", read); code != 502 || field(body, "code") != "app-refused-key" ||
				field(nth(field(body, "next"), 0), "operation") != "restartApp" {
				t.Errorf("refused key: %d %v", code, body)
			}
		})
	}
}
