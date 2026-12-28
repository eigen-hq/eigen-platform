package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// outsideTool is a tool outside the cell with its own sign-in, as MCP
// describes both.
type outsideTool struct {
	*httptest.Server
	mu sync.Mutex
	// access and refresh are what holds now; n counts what was handed out.
	access, refresh string
	n               int
	challenge, back string
	registers       bool
	// knownOnly is by what it lets in only programs it knows, "" for all.
	knownOnly string
	revoked   []string
	resources []string
	redeemed  []string
}

func newOutsideTool(t *testing.T) *outsideTool {
	t.Helper()
	o := &outsideTool{registers: true}
	o.Server = httptest.NewTLSServer(http.HandlerFunc(o.serve))
	t.Cleanup(o.Close)
	was := webClient
	webClient = &http.Client{Transport: o.Client().Transport, CheckRedirect: was.CheckRedirect}
	t.Cleanup(func() { webClient = was })
	return o
}

func (o *outsideTool) serve(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	answer := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	switch r.URL.Path {
	case "/meta":
		answer(map[string]any{"resource": o.URL + "/mcp", "authorization_servers": []string{o.URL + "/signin"}, "scopes_supported": []string{"read", "write"}})
	case "/.well-known/oauth-authorization-server/signin":
		m := map[string]any{"issuer": o.URL + "/signin", "authorization_endpoint": o.URL + "/authorize?hint=1", "token_endpoint": o.URL + "/token", "revocation_endpoint": o.URL + "/revoke",
			"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"client_secret_post", "none"}, "scopes_supported": []string{"read", "offline_access"}}
		if o.registers {
			m["registration_endpoint"] = o.URL + "/register"
		}
		answer(m)
	case "/register":
		var in struct {
			Back []string `json:"redirect_uris"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if o.knownOnly == "address" {
			http.Error(w, `{"error":"invalid_redirect_uri"}`, http.StatusBadRequest)
			return
		}
		if o.knownOnly != "" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		o.back = strings.Join(in.Back, " ")
		w.WriteHeader(http.StatusCreated)
		answer(map[string]any{"client_id": "client-1"})
	case "/token":
		_ = r.ParseForm()
		o.resources = append(o.resources, r.Form.Get("resource"))
		o.redeemed = append(o.redeemed, r.Form.Get("grant_type")+" "+r.Form.Get("client_id")+" "+r.Form.Get("client_secret"))
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		ok := r.Form.Get("grant_type") == "refresh_token" && o.refresh != "" && r.Form.Get("refresh_token") == o.refresh ||
			r.Form.Get("grant_type") == "authorization_code" && r.Form.Get("code") == "code-1" && base64.RawURLEncoding.EncodeToString(sum[:]) == o.challenge
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			answer(map[string]any{"error": "invalid_grant", "error_description": "the code " + r.Form.Get("code")})
			return
		}
		o.n++
		o.access, o.refresh = fmt.Sprintf("access-%d", o.n), fmt.Sprintf("refresh-%d", o.n)
		answer(map[string]any{"access_token": o.access, "refresh_token": o.refresh, "expires_in": 3600, "token_type": "Bearer"})
	case "/revoke":
		_ = r.ParseForm()
		o.revoked = append(o.revoked, r.Form.Get("token"))
	case "/mcp":
		// GitHub refuses what does not look like a key of its own so.
		if strings.HasSuffix(r.Header.Get("Authorization"), "malformed") {
			http.Error(w, "bad request: Authorization header is badly formatted", http.StatusBadRequest)
			return
		}
		if o.access == "" || r.Header.Get("Authorization") != "Bearer "+o.access {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", resource_metadata="`+o.URL+`/meta"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		o.mcp(w, r)
	case "/open":
		o.mcp(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (o *outsideTool) mcp(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		} `json:"params"`
	}
	_ = json.Unmarshal(raw, &req)
	w.Header().Set("Content-Type", "application/json")
	result := map[string]string{
		"server/discover": `{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}`,
		"tools/list": `{"tools":[{"name":"find_mail","description":"Finds mail.","annotations":{"readOnlyHint":true},"inputSchema":{"type":"object","properties":{"words":{"type":"string"}},"required":["words"]}},` +
			`{"name":"write_draft","description":"Writes a draft.","inputSchema":{"type":"object"}}]}`,
		"tools/call": `{"content":[{"type":"text","text":"` + req.Params.Name + ` ` + req.Params.Arguments["words"] + `"}]}`,
	}[req.Method]
	if result == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, req.ID, result)
}

// A person connects a tool of theirs outside the cell with one sign-in, and
// their assistants work in it; nobody else does (E-1602).
func TestMyTools(t *testing.T) {
	h := newHarness(t, cellConfigured())
	o := newOutsideTool(t)
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	h.server.Now = func() time.Time { return now }

	start := func(body map[string]any) url.Values {
		t.Helper()
		code, got := h.do("POST", "/v0/me/tools", "none", body)
		if code != 200 {
			t.Fatalf("connect: %d %v", code, got)
		}
		u, err := url.Parse(field(got, "authorizeUrl").(string))
		if err != nil || !strings.HasPrefix(u.String(), o.URL+"/authorize?") {
			t.Fatalf("authorize: %v %v", u, err)
		}
		q := u.Query()
		if q.Get("client_id") != "client-1" || q.Get("redirect_uri") != "https://console.example.test/assistant" || q.Get("resource") != o.URL+"/mcp" ||
			q.Get("scope") != "read write offline_access" || q.Get("code_challenge_method") != "S256" || q.Get("hint") != "1" || !strings.HasPrefix(q.Get("state"), "tool.") {
			t.Fatalf("authorize query: %v", q)
		}
		o.challenge = q.Get("code_challenge")
		return q
	}
	finish := func(who, state string, more map[string]any) (int, any) {
		body := map[string]any{"code": "code-1", "state": state}
		for k, v := range more {
			body[k] = v
		}
		return h.do("POST", "/v0/me/tools/signin", who, body)
	}
	address := map[string]any{"address": o.URL + "/mcp"}

	// One that lets in only the programs on its own list says so, not to try again.
	for _, by := range []string{"name", "address"} {
		o.knownOnly = by
		if code, body := h.do("POST", "/v0/me/tools", "none", address); code != 409 || !strings.Contains(fmt.Sprint(body), "lets in only programs it knows") {
			t.Fatalf("a tool that does not know it: %d %v", code, body)
		}
	}
	o.knownOnly = ""

	// Somebody else's browser, another sign-in's answer, and a second time end nothing.
	if code, body := finish("viewer", start(address).Get("state"), nil); code != 409 {
		t.Fatalf("another person ends it: %d %v", code, body)
	}
	if code, body := finish("none", start(address).Get("state"), map[string]any{"iss": "https://elsewhere.example"}); code != 409 {
		t.Fatalf("an answer from elsewhere: %d %v", code, body)
	}
	q := start(address)
	code, body := finish("none", q.Get("state"), map[string]any{"iss": o.URL + "/signin"})
	if code != 200 || len(field(body, "tools").([]any)) != 1 {
		t.Fatalf("connected: %d %v", code, body)
	}
	if code, _ := finish("none", q.Get("state"), nil); code != 409 {
		t.Fatalf("a second time: %d", code)
	}
	name := field(body, "tools").([]any)[0].(map[string]any)["name"].(string)
	if raw := fmt.Sprint(body); strings.Contains(raw, "access-") || strings.Contains(raw, "refresh-") || o.back != "https://console.example.test/assistant" {
		t.Fatalf("what the person sees: %v, back to %q", raw, o.back)
	}

	// Their assistants find its tools and use them; others know nothing of it.
	name = "my--" + name
	tools := "/v0/apps/" + name + "/tools"
	if code, body := h.do("GET", tools, "none", nil); code != 200 || len(field(body, "tools").([]any)) != 2 {
		t.Fatalf("its tools: %d %v", code, body)
	}
	find := func() (int, any) {
		return h.do("POST", tools+"/find_mail", "none", map[string]any{"arguments": map[string]any{"words": "Weber"}})
	}
	if code, body := find(); code != 200 || !strings.Contains(fmt.Sprint(body), "find_mail Weber") {
		t.Fatalf("a call: %d %v", code, body)
	}
	for _, who := range []string{"viewer", "admin"} {
		if code, _ := h.do("GET", tools, who, nil); code != 404 {
			t.Errorf("%s sees it: %d", who, code)
		}
		if _, body := h.do("GET", "/v0/me/tools", who, nil); len(field(body, "tools").([]any)) != 0 {
			t.Errorf("%s has it: %v", who, body)
		}
	}
	for _, c := range []*Caller{{ID: "uid-none-user", Role: RoleAgent}, {ID: "uid-none-user", Via: ViaApp, App: "crm"}, {ID: "uid-none-user", Support: "x"}} {
		if ownTools(c) {
			t.Errorf("%+v reaches a person's own tools", c)
		}
	}
	offers, _, err := h.server.offersFor(context.Background(), whom{ID: "uid-none-user", Username: "none-user", Outside: true})
	if err != nil || !slices.ContainsFunc(offers, func(a appOffer) bool { return a.app.Name == name }) {
		t.Fatalf("an assistant's offers: %v %v", offers, err)
	}
	if says, err := h.server.outsideSays(context.Background(), whom{ID: "uid-none-user", Outside: true}); err != nil || !strings.Contains(says, "("+name+")") {
		t.Fatalf("what an assistant hears: %q %v", says, err)
	}

	// The whole way an assistant goes: it finds the tool with its words, and uses it by name.
	if says, refused := h.useTool("none", "findOperation", map[string]any{"query": "find mail"}); refused || !strings.Contains(says, name) || !strings.Contains(says, "find_mail") {
		t.Fatalf("an assistant looks for it: %v %s", refused, says)
	}
	for _, tool := range []string{"readAppTool", "callAppTool"} {
		if says, refused := h.useTool("none", tool, map[string]any{"app": name, "tool": "find_mail", "arguments": map[string]any{"words": "Weber"}}); refused || !strings.Contains(says, "find_mail Weber") {
			t.Fatalf("an assistant's %s: %v %s", tool, refused, says)
		}
	}

	// An access that ends is renewed, by one call for all of them.
	now = now.Add(2 * time.Hour)
	before := o.n
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if code, body := find(); code != 200 {
				t.Errorf("after it ended: %d %v", code, body)
			}
		})
	}
	wg.Wait()
	if o.n != before+1 {
		t.Errorf("%d renewals", o.n-before)
	}
	// One the tool took back early is renewed too.
	o.access = "taken-back"
	if code, body := find(); code != 200 || o.n != before+2 {
		t.Fatalf("after it was taken back: %d %v", code, body)
	}
	if slices.ContainsFunc(o.resources, func(r string) bool { return r != o.URL+"/mcp" }) {
		t.Errorf("asked for %v", o.resources)
	}

	// Its sign-in is over: the person hears how to get it back, once and in words.
	o.access, o.refresh = "", ""
	if code, body := find(); code != 409 || field(body, "code") != codeToolOut || field(body, "next").([]any)[0].(map[string]any)["operation"] != "connectMyTool" {
		t.Fatalf("signed out: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/me/tools", "none", nil); field(body, "tools").([]any)[0].(map[string]any)["state"] != "signedOut" {
		t.Fatalf("its state: %v", body)
	}
	if code, body := finish("none", start(map[string]any{"name": name}).Get("state"), nil); code != 200 || len(field(body, "tools").([]any)) != 1 {
		t.Fatalf("signed in again: %d %v", code, body)
	}
	if code, body := find(); code != 200 {
		t.Fatalf("after signing in again: %d %v", code, body)
	}

	// Disconnected, the access is given back and nothing is kept.
	last := o.refresh
	if code, _ := h.do("DELETE", "/v0/me/tools/"+name, "none", nil); code != 204 || !slices.Contains(o.revoked, last) {
		t.Fatalf("disconnect: %d, given back %v", code, o.revoked)
	}
	if code, _ := find(); code != 404 {
		t.Fatalf("a call after that: %d", code)
	}
	if data, err := h.server.secretData(context.Background(), myToolsSecret("uid-none-user")); err != nil || len(data) != 0 {
		t.Fatalf("still kept: %v %v", data, err)
	}

	// A tool without a sign-in is there at once.
	if code, body := h.do("POST", "/v0/me/tools", "none", map[string]any{"address": o.URL + "/open"}); code != 200 || len(field(body, "tools").([]any)) != 1 {
		t.Fatalf("one without a sign-in: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/me/tools", "none", map[string]any{"address": o.URL + "/nothing"}); code != 502 || strings.Contains(fmt.Sprint(field(body, "error")), o.URL) {
		t.Fatalf("one that is none: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/me/tools", "none", map[string]any{"address": "http://10.0.0.1/mcp"}); code != 400 {
		t.Fatalf("without https: %d", code)
	}
}

// A tool without a sign-in for programs takes a key only the person enters,
// until it no longer does (E-1618).
func TestMyToolKey(t *testing.T) {
	h := newHarness(t, cellConfigured())
	o := newOutsideTool(t)
	o.registers, o.access = false, "key-1"
	connect := func(who string, more map[string]any) (int, any) {
		body := map[string]any{"address": o.URL + "/mcp"}
		for k, v := range more {
			body[k] = v
		}
		return h.do("POST", "/v0/me/tools", who, body)
	}
	if code, body := connect("none", nil); code != 409 || field(body, "code") != "tool-wants-key" {
		t.Fatalf("without a key: %d %v", code, body)
	}
	for _, key := range []string{"wrong", "malformed"} {
		if code, body := connect("none", map[string]any{"key": key}); code != 409 || !strings.Contains(fmt.Sprint(body), "does not take this key") {
			t.Fatalf("a %s key: %d %v", key, code, body)
		}
	}
	if code, body := connect("none", map[string]any{"key": "two words"}); code != 400 {
		t.Fatalf("no key: %d %v", code, body)
	}
	// An assistant hands over the page, and never a key.
	call := func(body map[string]any) (string, bool) {
		return h.useTool("assistant", "callOperation", map[string]any{"operation": "connectMyTool", "body": body})
	}
	if link, refused := call(map[string]any{"address": o.URL + "/mcp"}); refused || !strings.Contains(link, "console.example.test/assistant?connect=") {
		t.Fatalf("an assistant gets no link: %v %s", refused, link)
	}
	if says, refused := call(map[string]any{"address": o.URL + "/mcp", "key": "key-1"}); !refused {
		t.Fatalf("an assistant enters a key: %s", says)
	}
	code, body := connect("none", map[string]any{"key": " key-1 "})
	if code != 200 || strings.Contains(fmt.Sprint(body), "key-1") {
		t.Fatalf("with the key: %d %v", code, body)
	}
	mine := field(body, "tools").([]any)[0].(map[string]any)
	if mine["key"] != true || mine["state"] != "connected" {
		t.Fatalf("it reads %v", mine)
	}
	find := func() (string, bool) {
		return h.useTool("none", "readAppTool", map[string]any{"app": outsidePrefix + mine["name"].(string), "tool": "find_mail", "arguments": map[string]any{"words": "Weber"}})
	}
	if says, refused := find(); refused || !strings.Contains(says, "find_mail Weber") {
		t.Fatalf("an assistant uses it: %v %s", refused, says)
	}
	o.access = "key-2"
	if says, refused := find(); !refused || !strings.Contains(says, "no longer takes your key") {
		t.Fatalf("a key that ended: %v %s", refused, says)
	}
	if code, body := h.do("POST", "/v0/me/tools", "none", map[string]any{"name": mine["name"], "key": "key-2"}); code != 200 || len(field(body, "tools").([]any)) != 1 {
		t.Fatalf("a new key: %d %v", code, body)
	}
	if says, refused := find(); refused {
		t.Fatalf("with the new key: %s", says)
	}
}

// A maker that lets nobody sign up by themselves wants the company to
// register once; then everyone connects its tools.
func TestToolLogin(t *testing.T) {
	h := newHarness(t, cellConfigured())
	o := newOutsideTool(t)
	o.registers = false
	was := knownTools
	t.Cleanup(func() { knownTools = was })
	knownTools = []knownTool{{Name: "mail", Title: "Mail", For: "mail", URL: o.URL + "/mcp", Login: "google", Scopes: []string{"read"}, Extra: map[string]string{"access_type": "offline"}}}

	mail := map[string]any{"name": "mail"}
	for who, next := range map[string]string{"none": "createMyRequest", "admin": "setToolLogin"} {
		if code, body := h.do("POST", "/v0/me/tools", who, mail); code != 409 || field(body, "code") != "tool-not-registered" || field(body, "next").([]any)[0].(map[string]any)["operation"] != next {
			t.Fatalf("%s before: %d %v", who, code, body)
		}
	}
	if _, body := h.do("GET", "/v0/me/tools", "none", nil); field(body, "offers").([]any)[0].(map[string]any)["login"] != "google" || field(body, "back") != nil {
		t.Fatalf("what they see before: %v", body)
	}
	login := map[string]any{"clientId": "company-1", "clientSecret": "s3cret"}
	if code, _ := h.do("PUT", "/v0/tool-logins/google", "none", login); code != 403 {
		t.Fatalf("someone registers the company: %d", code)
	}
	if code, body := h.do("PUT", "/v0/tool-logins/google", "admin", login); code != 200 || strings.Contains(fmt.Sprint(body), "s3cret") || field(body, "back") != "https://console.example.test/assistant" {
		t.Fatalf("register: %d %v", code, body)
	}
	// Slack's page comes filled in, with where the browser goes back to.
	var slack map[string]any
	_, seen := h.do("GET", "/v0/me/tools", "admin", nil)
	for _, l := range field(seen, "logins").([]any) {
		if l := l.(map[string]any); l["name"] == "slack" {
			slack = l
		}
	}
	if page, err := url.Parse(fmt.Sprint(slack["page"])); err != nil || slack["filled"] != true || !strings.Contains(page.Query().Get("manifest_json"), `"redirect_urls":["https://console.example.test/assistant"]`) {
		t.Fatalf("Slack's page: %v", slack)
	}
	code, body := h.do("POST", "/v0/me/tools", "none", mail)
	if code != 200 {
		t.Fatalf("connect: %d %v", code, body)
	}
	u, _ := url.Parse(field(body, "authorizeUrl").(string))
	q := u.Query()
	if q.Get("client_id") != "company-1" || q.Get("scope") != "read" || q.Get("access_type") != "offline" {
		t.Fatalf("authorize query: %v", q)
	}
	o.challenge = q.Get("code_challenge")
	if code, body := h.do("POST", "/v0/me/tools/signin", "none", map[string]any{"code": "code-1", "state": q.Get("state")}); code != 200 || !slices.Contains(o.redeemed, "authorization_code company-1 s3cret") {
		t.Fatalf("connected: %d %v %v", code, body, o.redeemed)
	}
	if data, err := h.server.secretData(context.Background(), cell.ToolLogins); err != nil || len(data) != 1 {
		t.Fatalf("kept: %v %v", data, err)
	}
}

// A person gives the address, so the cell's own network and the company's are
// out of reach.
func TestMyToolsStayOutside(t *testing.T) {
	for _, at := range []string{"https://127.0.0.1/mcp", "https://10.0.0.1/mcp", "https://192.168.1.1/mcp", "https://[::1]/mcp"} {
		if _, err := findSignin(context.Background(), at); err == nil {
			t.Errorf("%s was asked", at)
		}
	}
}

func cellConfigured() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.test"}}
}
