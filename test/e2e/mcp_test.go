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
	"html"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An MCP client sees the tools of two installed apps through the one
// endpoint of the cell's gateway. An account without access to an app sees
// none of its tools and cannot call them. The apps are two Memos from the
// catalog, one for everyone, one for a group.
func TestMCPGateway(t *testing.T) {
	tc := newTestCell(t)
	tc.passwordOnly(t)
	admin := tc.adminAPI(t)
	member := admin.account(t, "e2e-mcp-member", e2ePassword, "e2e-mcp-team", "cell-viewers")
	outsider := admin.account(t, "e2e-mcp-outsider", e2ePassword)
	admin.installedAs(t, "notes", refApp(t, "memos", map[string]any{"name": "notes", "subdomain": "notes"}), 10*time.Minute)
	admin.installedAs(t, "journal", refApp(t, "memos", map[string]any{"name": "journal", "subdomain": "journal",
		"groups": []string{"e2e-mcp-team"}}), 10*time.Minute)

	memberToken, outsiderToken := member.gatewayToken(t), outsider.gatewayToken(t)
	// Tokens for the gateway are short-lived (E-74).
	if d := lifetime(t, memberToken); d <= 0 || d > 5*time.Minute {
		t.Errorf("a token for the gateway lasts %s, want at most 5m", d)
	}
	const list, call = "notes_memo_list_memos", "journal_memo_list_memos"
	// The operator writes the gateway's configuration; the kubelet takes
	// about a minute to hand it to the gateway.
	waitFor(t, 3*time.Minute, func() error {
		code, msg := tc.mcp(t, memberToken, "tools/list", nil)
		if names := toolNames(msg); code != http.StatusOK || !slices.Contains(names, list) || !slices.Contains(names, call) {
			return fmt.Errorf("member sees HTTP %d %v", code, names)
		}
		return nil
	})
	// The wait may have used up most of the tokens' lifetime.
	memberToken, outsiderToken = member.gatewayToken(t), outsider.gatewayToken(t)
	_, msg := tc.mcp(t, memberToken, "tools/list", nil)
	t.Logf("through https://%s/mcp a member of e2e-mcp-team sees %d tools of notes and journal, e.g. %s", tc.cfg.Host("mcp"), len(toolNames(msg)), call)
	code, msg := tc.mcp(t, outsiderToken, "tools/list", nil)
	names := toolNames(msg)
	if code != http.StatusOK || !slices.Contains(names, list) {
		t.Fatalf("outsider: HTTP %d %v", code, msg)
	}
	for _, n := range names {
		if !strings.HasPrefix(n, "notes_") && !strings.HasPrefix(n, "cell-api_") {
			t.Errorf("outsider sees %s", n)
		}
	}
	t.Logf("an account outside the group sees %d tools, all of notes and the API", len(names))

	// A call to an app the account may not use does not reach the app.
	code, msg = tc.mcp(t, outsiderToken, "tools/call", map[string]any{"name": call, "arguments": map[string]any{}})
	if msg["error"] == nil || msg["result"] != nil {
		t.Errorf("outsider calls %s: HTTP %d %v", call, code, msg)
	}
	// The member's call reaches Memos. Memos wants a token of its own,
	// which the gateway does not have (O-18), and says so as the tool's
	// answer; the user's token for the gateway does not reach the app.
	code, msg = tc.mcp(t, memberToken, "tools/call", map[string]any{"name": call, "arguments": map[string]any{}})
	text, _ := json.Marshal(field(msg, "result", "content"))
	if code != http.StatusOK || field(msg, "result", "isError") != true || !strings.Contains(string(text), "authentication required") {
		t.Errorf("member calls %s: HTTP %d %v", call, code, msg)
	}

	// Only tokens for the gateway count: none, or one for the API, is
	// refused.
	for _, token := range []string{"", member.bearer(t)} {
		if code, _ := tc.mcp(t, token, "tools/list", nil); code != http.StatusUnauthorized {
			t.Errorf("tools/list with token %.10q: HTTP %d, want 401", token, code)
		}
	}
	tc.assistantSignIn(t)

	// A person's own assistant (E-141, E-142): the API's tools act as the person,
	// with the person's token, and only for the operations the contract
	// opens to assistants.
	code, msg = tc.mcp(t, memberToken, "tools/call", map[string]any{"name": "cell-api_whoami", "arguments": map[string]any{}})
	if text, _ := json.Marshal(field(msg, "result", "content")); code != http.StatusOK || field(msg, "result", "isError") == true ||
		!strings.Contains(string(text), "e2e-mcp-member") || !strings.Contains(string(text), "assistant") {
		t.Errorf("member calls cell-api_whoami: HTTP %d %v", code, msg)
	}
	// A path parameter reaches the API: a viewer reads one app.
	code, msg = tc.mcp(t, memberToken, "tools/call", map[string]any{"name": "cell-api_getApp", "arguments": map[string]any{"path": map[string]any{"name": "notes"}}})
	if text, _ := json.Marshal(field(msg, "result", "content")); code != http.StatusOK || field(msg, "result", "isError") == true ||
		!strings.Contains(string(text), "phase") || !strings.Contains(string(text), "notes.") {
		t.Errorf("member calls cell-api_getApp for notes: HTTP %d %v", code, msg)
	}
	for path, want := range map[string]int{"/v0/whoami": http.StatusOK, "/v0/me/assistants": http.StatusForbidden} {
		method := http.MethodGet
		if want == http.StatusForbidden {
			method = http.MethodDelete // signing assistants out is the person's, in the console
		}
		req, _ := http.NewRequest(method, "https://"+tc.cfg.Host("api")+path, nil)
		req.Header.Set("Authorization", "Bearer "+memberToken)
		resp, err := tc.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if body := readBody(t, resp); resp.StatusCode != want {
			t.Errorf("%s %s with a gateway token: HTTP %d %.200s, want %d", method, path, resp.StatusCode, body, want)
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
	t.Logf("the member's assistant calls cell-api_whoami as the member; its token opens only the assistant's operations at the API")

	// An agent reaches app tools only through the API, in a task and for
	// the person who opened it (E-143); its own token gets none of them at
	// the gateway. The cell's own agent would claim the same task.
	tc.pauseAgent(t, "ops")
	worker := tc.agentAccount(t, "e2e-tools", cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"notes"},
		Tools: []string{"listAppTools", "callAppTool"}, Paused: true})
	agentToken := worker.gatewayToken(t)
	if code, msg := tc.mcp(t, agentToken, "tools/list", nil); code != http.StatusOK || msg["result"] == nil || len(toolNames(msg)) != 0 {
		t.Errorf("an agent's own token lists at the gateway: HTTP %d %v", code, msg)
	}
	if code, msg := tc.mcp(t, agentToken, "tools/call", map[string]any{"name": list, "arguments": map[string]any{}}); msg["error"] == nil || msg["result"] != nil {
		t.Errorf("an agent's own token calls %s: HTTP %d %v", list, code, msg)
	}
	// The gateway's listener for the API trusts the username header, so
	// only the API reaches it; a pod beside it reaches the public one.
	agentsURL := fmt.Sprintf("http://cell-mcp.cell-system.svc.cluster.local:%d/apps/notes/mcp", cell.AppToolsPort)
	if got := probe(t, "cell-system", "e2e-probe-mcp", "http://cell-mcp.cell-system.svc.cluster.local/mcp"); got != "reached" {
		t.Errorf("the public listener from a pod in cell-system: %s", got)
	}
	if got := probe(t, "cell-system", "e2e-probe-mcp", agentsURL); got != "blocked" {
		t.Errorf("%s from a pod other than the API: %s", agentsURL, got)
	}
	worker = worker.working(t, admin, "notes")
	var tool string
	for _, v := range field(worker.do(t, http.MethodGet, "/v0/apps/notes/tools", nil, http.StatusOK), "tools").([]any) {
		if n, _ := field(v, "name").(string); strings.HasSuffix(n, "memo_list_memos") {
			tool = n
		}
	}
	if tool == "" {
		t.Fatal("the API lists no memo_list_memos of notes")
	}
	out := worker.do(t, http.MethodPost, "/v0/apps/notes/tools/"+tool, map[string]any{"arguments": map[string]any{}}, http.StatusOK)
	if text, _ := json.Marshal(field(out, "content")); field(out, "isError") != true || !strings.Contains(string(text), "authentication required") {
		t.Errorf("agent calls %s of notes: %v", tool, out)
	}
	if code, out := worker.call(t, http.MethodGet, "/v0/apps/journal/tools", nil); code != http.StatusForbidden {
		t.Errorf("agent lists the tools of another app than its task's: HTTP %d %v", code, out)
	}
	t.Logf("in task %s the agent calls %s of notes through the API; its own token gets no tools at the gateway", worker.task, tool)
}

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
	resp, err = tc.hc.Post(metadata+"/client-registration", "application/json", strings.NewReader(`{"redirect_uris":["http://example.com/cb"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "invalid_redirect_uri") {
		t.Errorf("registration of a plain http address: HTTP %d %.300s", resp.StatusCode, body)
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

// registerAssistant registers an MCP client at the cell (RFC 7591) and
// returns its client ID.
func (tc *testCell) registerAssistant(t *testing.T, redirect string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "e2e", "redirect_uris": []string{redirect}})
	resp, err := tc.hc.Post("https://"+tc.cfg.Host("auth")+"/.well-known/oauth-authorization-server/realms/"+keycloak.Realm+"/client-registration", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var reg struct {
		ClientID string `json:"client_id"`
	}
	if data := readBody(t, resp); resp.StatusCode != http.StatusCreated || json.Unmarshal([]byte(data), &reg) != nil {
		t.Fatalf("client registration: HTTP %d %.300s", resp.StatusCode, data)
	}
	t.Cleanup(func() {
		if err := tc.ident.Delete(context.Background(), reg.ClientID); err != nil {
			t.Errorf("remove client %s: %v", reg.ClientID, err)
		}
	})
	return reg.ClientID
}

// consentForm and consentCode find the identity's consent page and the code
// it carries (Keycloak's login-oauth-grant.ftl).
var (
	consentForm = regexp.MustCompile(`<form class="form-actions" action="([^"]+)"`)
	consentCode = regexp.MustCompile(`<input type="hidden" name="code" value="([^"]+)"`)
)

// gatewayToken signs the account in to the MCP gateway as a person's
// assistant does (E-430): registration, code with PKCE at the identity, the
// password form, the consent page, back to a loopback address. An
// assistant's client takes no password grant.
func (a *apiClient) gatewayToken(t *testing.T) string {
	t.Helper()
	return a.gatewayTokenIn(t, a.tc.browser(t))
}

// gatewayTokenIn is gatewayToken in a browser that may be signed in already.
func (a *apiClient) gatewayTokenIn(t *testing.T, b *http.Client) string {
	t.Helper()
	const redirect = "http://127.0.0.1/callback"
	client := a.tc.registerAssistant(t, redirect)
	b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Hostname() == "127.0.0.1" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	issuer := keycloak.Issuer("https://" + a.tc.cfg.Host("auth"))
	verifier := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	resp, err := b.Get(issuer + "/protocol/openid-connect/auth?" + url.Values{"response_type": {"code"}, "client_id": {client},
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
		"code": {back.Query().Get("code")}, "redirect_uri": {redirect}, "client_id": {client}, "code_verifier": {verifier}})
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
	return tok.AccessToken
}

// totpForm and totpSecret find the page that sets up a second factor and the
// secret it offers (Keycloak's login-config-totp.ftl).
var (
	totpForm   = regexp.MustCompile(`<form action="([^"]+)"[^>]*id="kc-totp-settings-form"`)
	totpSecret = regexp.MustCompile(`id="totpSecret" name="totpSecret" value="([^"]+)"`)
)

// signIn goes through the identity's pages as the person does, from the one
// resp shows until it leaves the identity: the password, a second factor to
// set up where the cell asks for one, and the consent to an assistant.
func (a *apiClient) signIn(t *testing.T, b *http.Client, resp *http.Response) *http.Response {
	t.Helper()
	for range 5 {
		if resp.StatusCode/100 == 3 || resp.Request.URL.Host != a.tc.cfg.Host("auth") {
			return resp
		}
		page := readBody(t, resp)
		var target string
		fields := url.Values{}
		if m := loginForm.FindStringSubmatch(page); m != nil {
			target, fields = m[1], url.Values{"username": {a.username}, "password": {a.password}, "credentialId": {""}}
		} else if m := totpForm.FindStringSubmatch(page); m != nil {
			secret := totpSecret.FindStringSubmatch(page)
			if secret == nil {
				t.Fatalf("no secret on the second factor's page: %.300s", page)
			}
			raw := html.UnescapeString(secret[1])
			target, fields = m[1], url.Values{"totp": {totp(raw, time.Now())}, "totpSecret": {raw}, "userLabel": {"e2e"}}
		} else if m := consentForm.FindStringSubmatch(page); m != nil {
			target = m[1]
			fields.Set("accept", "Yes")
			if c := consentCode.FindStringSubmatch(page); c != nil {
				fields.Set("code", html.UnescapeString(c[1]))
			}
		} else {
			t.Fatalf("signing %s in: no form at %s (HTTP %d): %.300s", a.username, resp.Request.URL.Path, resp.StatusCode, page)
		}
		action, err := resp.Request.URL.Parse(html.UnescapeString(target))
		if err != nil {
			t.Fatal(err)
		}
		if resp, err = b.PostForm(action.String(), fields); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("signing %s in does not end: still at %s", a.username, resp.Request.URL.Path)
	return nil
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
