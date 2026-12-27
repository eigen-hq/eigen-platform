//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/test/e2e/signin"
)

// An MCP client reaches the tools of two installed apps through the one
// endpoint of the cell's gateway (E-1204). An account without access to an app
// hears of none of its tools and cannot call them. The apps are two Memos from
// the catalog, one for everyone, one for a group.
func TestMCPGateway(t *testing.T) {
	tc := newTestCell(t)
	tc.assistantSignIn(t)
	tc.passwordOnly(t)
	admin := tc.adminAPI(t)
	member := admin.account(t, "e2e-mcp-member", e2ePassword, "e2e-mcp-team", "cell-viewers")
	outsider := admin.account(t, "e2e-mcp-outsider", e2ePassword)
	const notes, journal, tool = "t-notes", "t-journal", "memo_list_memos"
	for name, title := range map[string]string{notes: "Notes of a test", journal: "Journal of a test"} {
		t.Cleanup(func() { admin.removed(t, name) })
		install := map[string]any{"name": name, "subdomain": name, "manifestYaml": strings.Replace(string(refManifest(t, "memos")), "title: Memos", "title: "+title, 1)}
		if name == journal {
			install["groups"] = []string{"e2e-mcp-team"}
		}
		admin.installedAs(t, name, install, 10*time.Minute)
	}

	// Tokens for the gateway are short-lived (E-74).
	if d := lifetime(t, member.gatewayToken(t)); d <= 0 || d > 5*time.Minute {
		t.Errorf("a token for the gateway lasts %s, want at most 5m", d)
	}
	offers := func(who *apiClient, app string) (bool, string) {
		return tc.tool(t, who.gatewayToken(t), "readOperation", map[string]any{"operation": "listAppTools", "path": map[string]any{"name": app}})
	}
	// The operator writes the gateway's configuration; the kubelet takes
	// about a minute to hand it to the gateway.
	waitFor(t, 3*time.Minute, func() error {
		for _, app := range []string{notes, journal} {
			if ok, says := offers(member, app); !ok || !strings.Contains(says, tool) {
				return fmt.Errorf("the tools of %s for a member of its group: %s", app, says)
			}
		}
		return nil
	})
	if ok, says := offers(outsider, journal); ok {
		t.Errorf("the tools of %s for someone outside its group: %s", journal, says)
	}
	// What an assistant gets to read first names the apps with their tools: as
	// tools of its own while they are few, else by name (E-1204). Which of the
	// two depends on what else the cell runs.
	for _, who := range []*apiClient{member, outsider} {
		code, msg := tc.mcp(t, who.gatewayToken(t), "tools/list", nil)
		list, _ := json.Marshal(msg)
		if n := len(toolNames(msg)); code != http.StatusOK || !strings.Contains(string(list), notes) || strings.Contains(string(list), journal) != (who == member) {
			t.Errorf("%s: HTTP %d, %d tools in %d bytes, names %s: %t, %s: %t", who.username, code, n, len(list), notes, strings.Contains(string(list), notes), journal, strings.Contains(string(list), journal))
		} else {
			t.Logf("through https://%s/mcp the assistant of %s has %d tools in %d bytes", tc.cfg.Host("mcp"), who.username, n, len(list))
		}
	}

	// A call to an app the account may not use does not reach the app.
	const wantsToken = "authentication required"
	if ok, says := tc.tool(t, outsider.gatewayToken(t), journal+"_"+tool, map[string]any{}); ok || strings.Contains(says, wantsToken) {
		t.Errorf("outsider calls %s of %s: %s", tool, journal, says)
	}
	// The member's call reaches Memos, by either way. Memos wants a token of
	// its own, which the gateway does not have (O-18), and says so as the
	// tool's answer; the user's token for the gateway does not reach the app.
	for name, args := range map[string]map[string]any{journal + "_" + tool: {}, "readAppTool": {"name": journal, "tool": tool, "arguments": map[string]any{}}} {
		if ok, says := tc.tool(t, member.gatewayToken(t), name, args); ok || !strings.Contains(says, wantsToken) {
			t.Errorf("member calls %s of %s with %s: %s", tool, journal, name, says)
		}
	}

	// Only tokens for the gateway count: none, or one for the API, is
	// refused.
	for _, token := range []string{"", member.bearer(t)} {
		if code, _ := tc.mcp(t, token, "tools/list", nil); code != http.StatusUnauthorized {
			t.Errorf("tools/list with token %.10q: HTTP %d, want 401", token, code)
		}
	}

	// A person's own assistant (E-141, E-142): the API's tools act as the person,
	// with the person's token.
	if ok, says := tc.tool(t, member.gatewayToken(t), "whoami", map[string]any{}); !ok || !strings.Contains(says, "e2e-mcp-member") || !strings.Contains(says, "assistant") {
		t.Errorf("member calls whoami: %s", says)
	}
	// Its arguments reach the API: a viewer reads one app.
	if ok, says := tc.tool(t, member.gatewayToken(t), "readOperation", map[string]any{"operation": "getApp", "path": map[string]any{"name": notes}}); !ok || !strings.Contains(says, "phase") || !strings.Contains(says, notes+".") {
		t.Errorf("member reads getApp for %s: %s", notes, says)
	}
	// Only what no assistant has a use for is closed to it (E-710).
	for path, want := range map[string]int{"/v0/whoami": http.StatusOK, "/v0/events": http.StatusForbidden} {
		req, _ := http.NewRequest(http.MethodGet, "https://"+tc.cfg.Host("api")+path, nil)
		req.Header.Set("Authorization", "Bearer "+member.gatewayToken(t))
		resp, err := tc.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if body := readBody(t, resp); resp.StatusCode != want {
			t.Errorf("%s with a gateway token: HTTP %d %.200s, want %d", path, resp.StatusCode, body, want)
		}
	}
	// The member signed in through assistants of their own, with a consent each.
	if as, ok := member.do(t, http.MethodGet, "/v0/me/assistants", nil, http.StatusOK).([]any); !ok || len(as) == 0 {
		t.Errorf("signed-in assistants: %v", as)
	}
	if n, _ := field(member.do(t, http.MethodDelete, "/v0/me/assistants", nil, http.StatusOK), "signedOut").(float64); n < 1 {
		t.Errorf("assistants signed out: %v", n)
	}
	if as, ok := member.do(t, http.MethodGet, "/v0/me/assistants", nil, http.StatusOK).([]any); !ok || len(as) != 0 {
		t.Errorf("signed-in assistants after signing them out: %v", as)
	}
	t.Logf("the member's assistant calls whoami as the member; its token opens only the assistant's operations at the API")

	// An agent reaches app tools only through the API, in a task and for
	// the person who opened it (E-143), who works here (E-1211); its own token
	// gets nowhere at the gateway. The cell's own agent would claim the same
	// task.
	tc.pauseAgent(t, "ops")
	boss := admin.account(t, "e2e-mcp-admin", e2ePassword, cell.AdminGroup)
	worker := tc.agentAccount(t, "e2e-tools", cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{notes},
		Tools: []string{"listAppTools", "callAppTool"}, Paused: true})
	agentToken := worker.gatewayToken(t)
	if code, msg := tc.mcp(t, agentToken, "tools/list", nil); code != http.StatusUnauthorized || msg["result"] != nil {
		t.Errorf("an agent's own token lists at the gateway: HTTP %d %v", code, msg)
	}
	if ok, says := tc.tool(t, agentToken, notes+"_"+tool, map[string]any{}); ok || strings.Contains(says, wantsToken) {
		t.Errorf("an agent's own token calls %s of %s: %s", tool, notes, says)
	}
	// The gateway's listener for the API trusts the username header, so
	// only the API reaches it; a pod beside it reaches the public one.
	if !inWorld {
		agentsURL := fmt.Sprintf("http://cell-mcp.cell-system.svc.cluster.local:%d/apps/%s/mcp", cell.AppToolsPort, notes)
		if got := probe(t, "cell-system", "e2e-probe-mcp", "http://cell-mcp.cell-system.svc.cluster.local/mcp"); got != "reached" {
			t.Errorf("the public listener from a pod in cell-system: %s", got)
		}
		if got := probe(t, "cell-system", "e2e-probe-mcp", agentsURL); got != "blocked" {
			t.Errorf("%s from a pod other than the API: %s", agentsURL, got)
		}
	}
	worker = worker.working(t, boss, notes)
	offered := asList(field(worker.do(t, http.MethodGet, "/v0/apps/"+notes+"/tools", nil, http.StatusOK), "tools"))
	if !slices.ContainsFunc(offered, func(v any) bool { return field(v, "tool") == tool }) {
		t.Errorf("the API lists no %s of %s: %v", tool, notes, offered)
	}
	out := worker.do(t, http.MethodPost, "/v0/apps/"+notes+"/tools/"+tool, map[string]any{"arguments": map[string]any{}}, http.StatusOK)
	if text, _ := json.Marshal(field(out, "content")); field(out, "isError") != true || !strings.Contains(string(text), wantsToken) {
		t.Errorf("agent calls %s of %s: %v", tool, notes, out)
	}
	if code, out := worker.call(t, http.MethodGet, "/v0/apps/"+journal+"/tools", nil); code != http.StatusForbidden {
		t.Errorf("agent lists the tools of another app than its task's: HTTP %d %v", code, out)
	}
	t.Logf("in task %s the agent calls %s of %s through the API; its own token gets nowhere at the gateway", worker.task, tool, notes)
}

// tool calls a tool as an assistant with token does: whether it went well,
// and what it answered or why it was refused.
func (tc *testCell) tool(t *testing.T, token, name string, args map[string]any) (bool, string) {
	t.Helper()
	code, msg := tc.mcp(t, token, "tools/call", map[string]any{"name": name, "arguments": args})
	var says []string
	for _, c := range asList(field(msg, "result", "content")) {
		text, _ := field(c, "text").(string)
		says = append(says, text)
	}
	if len(says) == 0 {
		says = []string{fmt.Sprintf("HTTP %d %v", code, msg)}
	}
	return code == http.StatusOK && msg["result"] != nil && field(msg, "result", "isError") != true, strings.Join(says, "\n")
}

func asList(v any) []any { l, _ := v.([]any); return l }

// mcp sends one JSON-RPC request to the cell's MCP gateway and returns the
// HTTP status and the message (from JSON or the first server-sent event);
// the message is nil if the answer is none.
func (tc *testCell) mcp(t *testing.T, token, method string, params any) (int, map[string]any) {
	t.Helper()
	if params == nil {
		params = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest(http.MethodPost, "https://"+tc.cfg.Host("mcp")+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := tc.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data := readBody(t, resp)
	for _, line := range strings.Split(data, "\n") {
		if rest, ok := strings.CutPrefix(line, "data:"); ok {
			data = rest
			break
		}
	}
	var msg map[string]any
	if json.Unmarshal([]byte(data), &msg) != nil {
		msg = nil
	}
	return resp.StatusCode, msg
}

// assistantSignIn checks what an MCP client finds the cell's login by: the
// answer to a call without a token points to the resource's metadata, which
// names the identity as its authorization server (E-140).
func (tc *testCell) assistantSignIn(t *testing.T) {
	t.Helper()
	resp, err := tc.hc.Post("https://"+tc.cfg.Host("mcp")+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	readBody(t, resp)
	if challenge := resp.Header.Get("WWW-Authenticate"); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(challenge, "resource_metadata=") {
		t.Errorf("/mcp without a token: HTTP %d, WWW-Authenticate %q", resp.StatusCode, challenge)
	}
	get := func(url string) map[string]any {
		resp, err := tc.hc.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if body := readBody(t, resp); resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &doc) != nil {
			t.Errorf("%s: HTTP %d %.300s", url, resp.StatusCode, body)
		}
		return doc
	}
	// The identity is the authorization server, whatever form of the
	// metadata a client reads, so the issuer in the login's answer is the
	// one it expects (RFC 9207, E-415).
	issuer := keycloak.Issuer("https://" + tc.cfg.Host("auth"))
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource"} {
		resource := get("https://" + tc.cfg.Host("mcp") + path)
		if servers, _ := resource["authorization_servers"].([]any); len(servers) != 1 || servers[0] != issuer || resource["resource"] != "https://"+tc.cfg.Host("mcp")+"/mcp" {
			t.Errorf("protected resource metadata at %s: %v", path, resource)
		}
	}
	// Each client registers a client of its own (E-430); an address neither
	// on https nor on this computer is refused (E-433).
	metadata := "https://" + tc.cfg.Host("auth") + "/.well-known/oauth-authorization-server/realms/" + keycloak.Realm
	if id := tc.registerAssistant(t, "http://localhost:4711/callback"); !strings.HasPrefix(id, keycloak.AssistantPrefix) {
		t.Errorf("client registration: %q", id)
	}
	if code, body := tc.register(t, "http://example.com/cb"); code != http.StatusBadRequest || !strings.Contains(body, "invalid_redirect_uri") {
		t.Errorf("registration of a plain http address: HTTP %d %.300s", code, body)
	}
	// The gateway reads the identity's metadata at its public address, which
	// a pod cannot reach on a cell under .localhost.
	if strings.HasSuffix(tc.cfg.Domain, ".localhost") || tc.cfg.Domain == "localhost" {
		t.Logf("authorization server metadata not checked on %s", tc.cfg.Domain)
		return
	}
	// The first address a client reads the metadata at (RFC 8414): its issuer
	// is the server's address (RFC 8414 3.3) and the identity's own; sign-in
	// starts at the cell's step before Keycloak's (E-438).
	server := get(metadata)
	if server["authorization_endpoint"] != "https://"+tc.cfg.Host("auth")+"/assistants/authorize" || server["issuer"] != issuer ||
		server["registration_endpoint"] != metadata+"/client-registration" {
		t.Errorf("authorization server metadata: %v", server)
	}
}

// register asks the cell to know an MCP client (RFC 7591). It takes 30 an hour
// from one address, ten of them at once, and the tests that ran before count:
// then this waits for its turn.
func (tc *testCell) register(t *testing.T, redirect string) (code int, says string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "e2e", "redirect_uris": []string{redirect}})
	waitFor(t, 3*time.Minute, func() error {
		resp, err := tc.hc.Post("https://"+tc.cfg.Host("auth")+"/.well-known/oauth-authorization-server/realms/"+keycloak.Realm+"/client-registration", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if code, says = resp.StatusCode, readBody(t, resp); code == http.StatusTooManyRequests {
			return fmt.Errorf("client registration: %s", says)
		}
		return nil
	})
	return code, says
}

// registerAssistant registers an MCP client for the test and returns its
// client ID.
func (tc *testCell) registerAssistant(t *testing.T, redirect string) string {
	t.Helper()
	var reg struct {
		ClientID string `json:"client_id"`
	}
	if code, says := tc.register(t, redirect); code != http.StatusCreated || json.Unmarshal([]byte(says), &reg) != nil {
		t.Fatalf("client registration: HTTP %d %.300s", code, says)
	}
	t.Cleanup(func() {
		if err := tc.ident.Delete(context.Background(), reg.ClientID); err != nil {
			t.Errorf("remove client %s: %v", reg.ClientID, err)
		}
	})
	return reg.ClientID
}

// gatewayToken is the token of the account's own assistant for the MCP
// gateway, got as an assistant gets it (E-430): registration, code with PKCE at
// the identity, the password form, the consent page, back to a loopback
// address. An assistant's client takes no password grant. It lasts five
// minutes; one that is two old is got anew.
func (a *apiClient) gatewayToken(t *testing.T) string {
	t.Helper()
	return a.gatewayTokenIn(t, a.tc.browser(t))
}

// gatewayTokenIn is gatewayToken in a browser that may be signed in already.
func (a *apiClient) gatewayTokenIn(t *testing.T, b *http.Client) string {
	t.Helper()
	mine := &a.assistant
	if mine.token != "" && time.Since(mine.at) < 2*time.Minute {
		return mine.token
	}
	const redirect = "http://127.0.0.1/callback"
	if mine.client == "" {
		mine.client = a.tc.registerAssistant(t, redirect)
		t.Cleanup(func() { mine.client, mine.token = "", "" })
	}
	b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Hostname() == "127.0.0.1" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	issuer := keycloak.Issuer("https://" + a.tc.cfg.Host("auth"))
	verifier := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	resp, err := b.Get(issuer + "/protocol/openid-connect/auth?" + url.Values{"response_type": {"code"}, "client_id": {mine.client},
		"redirect_uri": {redirect}, "scope": {"openid profile"}, "state": {"e2e"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	resp = a.signIn(t, b, resp)
	resp.Body.Close()
	back, err := resp.Location()
	if err != nil || back.Hostname() != "127.0.0.1" || back.Query().Get("code") == "" || back.Query().Get("state") != "e2e" {
		t.Fatalf("signing %s in to the gateway ended at HTTP %d, %v %v", a.username, resp.StatusCode, back, err)
	}
	resp, err = a.tc.hc.PostForm(issuer+"/protocol/openid-connect/token", url.Values{"grant_type": {"authorization_code"},
		"code": {back.Query().Get("code")}, "redirect_uri": {redirect}, "client_id": {mine.client}, "code_verifier": {verifier}})
	if err != nil {
		t.Fatal(err)
	}
	data := readBody(t, resp)
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(data), &tok); err != nil || tok.AccessToken == "" {
		t.Fatalf("gateway token for %s: HTTP %d %s", a.username, resp.StatusCode, data)
	}
	mine.token, mine.at = tok.AccessToken, time.Now()
	return mine.token
}

// signIn goes through the identity's pages as the person does, from the one
// resp shows until it leaves the identity: the password, a second factor to
// set up where the cell asks for one, its code from then on, and the consent to
// an assistant.
func (a *apiClient) signIn(t *testing.T, b *http.Client, resp *http.Response) *http.Response {
	t.Helper()
	for range 5 {
		if resp.StatusCode/100 == 3 || resp.Request.URL.Host != a.tc.cfg.Host("auth") {
			return resp
		}
		page := readBody(t, resp)
		var f *signin.Form
		if f = signin.With(page, "password"); f != nil {
			f.Fields.Set("username", a.username)
			f.Fields.Set("password", a.password)
		} else if f = signin.With(page, "totpSecret"); f != nil {
			a.phone.secret = f.Fields.Get("totpSecret")
			f.Fields.Set("totp", a.code())
			f.Fields.Set("userLabel", "e2e")
		} else if f = signin.With(page, "otp"); f != nil && a.phone.secret != "" {
			f.Fields.Set("otp", a.code())
		} else if f = signin.With(page, "accept"); f != nil {
			f.Fields.Set("accept", "Yes")
		} else {
			t.Fatalf("signing %s in: no form at %s (HTTP %d): %.300s", a.username, resp.Request.URL.Path, resp.StatusCode, page)
		}
		action, err := resp.Request.URL.Parse(f.Action)
		if err != nil {
			t.Fatal(err)
		}
		if resp, err = b.PostForm(action.String(), f.Fields); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("signing %s in does not end: still at %s", a.username, resp.Request.URL.Path)
	return nil
}

// code is what the account's phone shows, once it shows one that was not used.
func (a *apiClient) code() string {
	now := time.Now()
	for now.Unix()/30 == a.phone.used {
		time.Sleep(time.Second)
		now = time.Now()
	}
	a.phone.used = now.Unix() / 30
	return totp(a.phone.secret, now)
}

// totp is the code an authenticator app shows for a secret (RFC 6238, SHA-1,
// six digits, 30 seconds).
func totp(secret string, at time.Time) string {
	mac := hmac.New(sha1.New, []byte(secret))
	_ = binary.Write(mac, binary.BigEndian, at.Unix()/30)
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1000000)
}

// lifetime is how long a JWT is valid from its issue (exp - iat).
func lifetime(t *testing.T, token string) time.Duration {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %.20q", token)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct{ Exp, Iat int64 }
	if err == nil {
		err = json.Unmarshal(payload, &claims)
	}
	if err != nil {
		t.Fatalf("claims of the token: %v", err)
	}
	return time.Duration(claims.Exp-claims.Iat) * time.Second
}

func toolNames(msg map[string]any) []string {
	var names []string
	tools, _ := field(msg, "result", "tools").([]any)
	for _, tool := range tools {
		if n, ok := field(tool, "name").(string); ok {
			names = append(names, n)
		}
	}
	return names
}

// probe runs a pod in a namespace that fetches a URL and tells whether
// the network let it through: only a refused or silent connection means
// "blocked", any HTTP answer means "reached". It runs detached and is read
// from its log; a new pod may be refused for a second or two until the
// network policy knows its address, so it tries five times.
func probe(t *testing.T, ns, pod, url string) string {
	t.Helper()
	kc := func(args ...string) ([]byte, error) {
		return exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), append([]string{"-n", ns}, args...)...).CombinedOutput()
	}
	_, _ = kc("delete", "pod", pod, "--ignore-not-found", "--wait")
	defer func() { _, _ = kc("delete", "pod", pod, "--ignore-not-found", "--wait=false") }()
	if out, err := kc("run", pod, "--restart=Never", "--image=busybox:1.37", "--",
		"sh", "-c", "for i in 1 2 3 4 5; do wget -q -T 5 -O /dev/null "+url+" 2>&1 && { echo PROBE:answered; break; }; sleep 2; done; echo PROBE:done"); err != nil {
		t.Fatalf("probe in %s did not start: %v %s", ns, err, out)
	}
	out, err := kc("wait", "pod/"+pod, "--for=jsonpath={.status.phase}=Succeeded", "--timeout=3m")
	if err == nil {
		out, err = kc("logs", pod)
	}
	text := string(out)
	switch {
	case err != nil || !strings.Contains(text, "PROBE:done"):
		t.Fatalf("probe in %s did not run: %v %s", ns, err, text)
	case strings.Contains(text, "PROBE:answered") || strings.Contains(text, "server returned error"):
		return "reached"
	case strings.Contains(text, "Connection refused") || strings.Contains(text, "timed out"):
		return "blocked"
	}
	t.Fatalf("probe of %s in %s: unclear answer %s", url, ns, text)
	return ""
}
