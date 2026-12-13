//go:build e2e

package e2e

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

//go:embed testdata/exchange.py
var exchangeApp string

// An app with its own login acts for a person (E-445). Through their own
// assistant its tools get a token of the person that is meant for the app
// alone; with it, or with the person's sign-in to the app, the app calls
// the platform for them, and only what its manifest names. It uses a
// second app's tools for them, for the groups it was granted (E-529).
func TestTokenExchange(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app, person, other = "t-exchange", "t-exchange-person", "t-exchange-b"

	// Their second factor is set up as they sign in (signIn): the cell's
	// sign-in rules stay as they are.
	who := &apiClient{tc: tc, username: person, password: "E2e-" + rand.Text()}
	admin.do(t, http.MethodPost, "/v0/users", map[string]any{"username": person, "name": "E2E Exchange", "email": person + "@example.org", "password": who.password}, http.StatusCreated)
	t.Cleanup(func() {
		if err := tc.ident.RemoveUser(context.Background(), person); err != nil {
			t.Errorf("remove %s: %v", person, err)
		}
	})
	// A viewer may list the cell's apps, so the refusal below is the app's.
	admin.do(t, http.MethodPatch, "/v0/groups/cell-viewers/members", map[string]any{"add": []string{person}}, http.StatusOK)

	value := func(name, v string) map[string]any { return map[string]any{"name": name, "value": v} }
	manifest := func(name string, access map[string]any, env ...any) map[string]any {
		access["subdomain"], access["port"] = name, 8080
		access["auth"] = map[string]any{"mode": "oidc", "redirectPaths": []string{"/callback"}}
		return map[string]any{
			"title": "Token exchange test", "version": "3-alpine",
			"source": map[string]any{"image": map[string]any{
				"repository": "python", "command": []string{"python", "/app/exchange.py"},
				"files": []any{map[string]any{"path": "/app/exchange.py", "content": exchangeApp}},
				"env": append([]any{
					value("APP_URL", "{{ .access.url }}"), value("ISSUER", "{{ .auth.issuer }}"), value("AUTHORIZE_URL", "{{ .auth.authorizeUrl }}"),
					value("TOKEN_URL", "{{ .auth.tokenUrl }}"), value("CLIENT_ID", "{{ .auth.clientId }}"), value("GATEWAY_CLIENT", "{{ .auth.gatewayClientId }}"),
					map[string]any{"name": "CLIENT_SECRET", "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": "{{ .auth.secretName }}", "key": "clientSecret"}}},
				}, env...),
				"resources": map[string]any{"requests": map[string]any{"memory": "32Mi"}, "limits": map[string]any{"memory": "128Mi"}},
			}},
			"firstSignIn": map[string]any{"way": "cell"},
			"access":      access,
			"health":      map[string]any{"path": "/health"},
			"mcp":         map[string]any{"path": "/mcp"},
		}
	}
	// The second app first: the first uses its tools, for the viewers,
	// whom the person joined above.
	t.Cleanup(func() { admin.removed(t, other) })
	install := admin.propose(t, admin, http.MethodPost, "/v0/apps", map[string]any{"name": other, "manifest": manifest(other, map[string]any{})})
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")
	t.Cleanup(func() { admin.removed(t, app) })
	install = admin.propose(t, admin, http.MethodPost, "/v0/apps", map[string]any{"name": app, "manifest": manifest(app,
		map[string]any{"platformApi": []string{"listMyApps"}, "appTools": []any{map[string]any{"app": other, "groups": []string{"cell-viewers"}}}},
		value("PLATFORM_URL", "{{ .auth.platformApi.url }}"), value("PLATFORM_AUDIENCE", "{{ .auth.platformApi.audience }}"),
		value("PLATFORM_SCOPE", "{{ .auth.platformApi.scope }}"),
		value("APP_TOOLS_URL", "{{ .auth.appTools.url }}"), value("APP_TOOLS_SCOPE", "{{ .auth.appTools.scope }}"))})
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")

	users, err := tc.ident.ListUsers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var sub string
	for _, u := range users {
		if u.Username == person {
			sub = u.UID
		}
	}
	issuer := keycloak.Issuer("https://" + tc.cfg.Host("auth"))
	claims := func(what string, got any, aud, azp string) {
		t.Helper()
		if sub == "" || field(got, "iss") != issuer || field(got, "aud") != aud || field(got, "azp") != azp || field(got, "sub") != sub || field(got, "typ") != "Bearer" {
			t.Errorf("%s: claims %v, want aud %s, azp %s, sub %s", what, got, aud, azp, sub)
		}
		t.Logf("%s: aud %v, azp %v, typ %v, sub the person's", what, field(got, "aud"), field(got, "azp"), field(got, "typ"))
	}
	// acted checks what the app reached of the platform for the person.
	acted := func(what string, out any) {
		t.Helper()
		if code := field(out, "unexchanged", "status"); code != 401.0 {
			t.Errorf("%s: the platform answers the token itself with %v, want 401: %v", what, code, field(out, "unexchanged", "body"))
		}
		claims(what+", exchanged for the platform", field(out, "exchange", "claims"), keycloak.PlatformClient, app)
		apps, _ := field(out, "declared", "body").([]any)
		if field(out, "declared", "status") != 200.0 || !slices.ContainsFunc(apps, func(a any) bool { return field(a, "name") == app && field(a, "url") == "https://"+tc.cfg.Host(app) }) {
			t.Errorf("%s: listMyApps: %v", what, field(out, "declared"))
		}
		says, _ := field(out, "undeclared", "body", "error").(string)
		if field(out, "undeclared", "status") != 403.0 || !strings.Contains(says, "app "+app+" may not call listApps") {
			t.Errorf("%s: listApps, which the manifest does not name: %v", what, field(out, "undeclared"))
		}
		t.Logf("%s: listMyApps names %d apps; listApps answers %v: %s", what, len(apps), field(out, "undeclared", "status"), says)
	}

	// The person signs in to the app, and it calls the platform for them.
	b := tc.browser(t)
	resp, err := b.Get("https://" + tc.cfg.Host(app) + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp = who.signIn(t, b, resp)
	var out any
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &out) != nil {
		t.Fatalf("sign-in to %s ended at HTTP %d: %.300s", app, resp.StatusCode, body)
	}
	acted("a sign-in to the app", out)

	// The person's assistant calls the app's tool. The kubelet takes about
	// a minute to hand the gateway its configuration.
	const tool = app + "_act"
	token, at := who.gatewayTokenIn(t, b), time.Now()
	waitFor(t, 4*time.Minute, func() error {
		code, msg := tc.mcp(t, token, "tools/list", nil)
		if names := toolNames(msg); code != http.StatusOK || !slices.Contains(names, tool) {
			return fmt.Errorf("the assistant sees HTTP %d %v", code, names)
		}
		return nil
	})
	if time.Since(at) > 2*time.Minute {
		token = who.gatewayTokenIn(t, b)
	}
	code, msg := tc.mcp(t, token, "tools/call", map[string]any{"name": tool, "arguments": map[string]any{}})
	content, _ := field(msg, "result", "content").([]any)
	if code != http.StatusOK || len(content) != 1 {
		t.Fatalf("%s: HTTP %d %v", tool, code, msg)
	}
	text, _ := field(content[0], "text").(string)
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s: %v: %.300s", tool, err, text)
	}
	claims("a tool call through the gateway", field(out, "claims"), app, "cell-mcp")
	if iat, _ := field(out, "claims", "iat").(float64); field(out, "claims", "exp").(float64)-iat > 300 {
		t.Errorf("the app's token lasts longer than five minutes: %v", field(out, "claims"))
	}
	acted("a tool call through the gateway", out)

	// The app uses the second app's tools for the person, as the person:
	// only with the scope, and only while the person is in the grant's
	// groups (E-529). The second app checks that its token is the
	// gateway's, for itself.
	otherTool := other + "_act"
	if code := field(out, "appTools", "without"); code != 400.0 {
		t.Errorf("an exchange for the gateway without the scope: HTTP %v, want 400", code)
	}
	if tools, _ := field(out, "appTools", "tools").([]any); !slices.Contains(tools, any(otherTool)) || slices.Contains(tools, any(tool)) {
		t.Errorf("the app's tools through the gateway: %v, want %s alone", field(out, "appTools"), otherTool)
	}
	// Narrowed to a group the person is not in, the gateway refuses it.
	admin.waitChange(t, admin.propose(t, admin, http.MethodPut, "/v0/apps/"+app+"/app-tools",
		map[string]any{"appTools": []any{map[string]any{"app": other, "groups": []string{"cell-admins"}}}}), 5*time.Minute, "Succeeded")
	waitFor(t, 4*time.Minute, func() error {
		token := who.gatewayTokenIn(t, b)
		code, msg := tc.mcp(t, token, "tools/call", map[string]any{"name": tool, "arguments": map[string]any{}})
		content, _ := field(msg, "result", "content").([]any)
		if code != http.StatusOK || len(content) != 1 {
			return fmt.Errorf("%s: HTTP %d %v", tool, code, msg)
		}
		var now any
		text, _ := field(content[0], "text").(string)
		if err := json.Unmarshal([]byte(text), &now); err != nil {
			return err
		}
		if tools, _ := field(now, "appTools", "tools").([]any); len(tools) != 0 {
			return fmt.Errorf("the app still reaches %v for someone outside the group", tools)
		}
		return nil
	})

	// The API calls tools for agents without a token of the person: the app
	// refuses, and the answer says what the person can do instead.
	code, body := admin.call(t, http.MethodGet, "/v0/apps/"+app+"/tools", nil)
	if says, _ := field(body, "error").(string); code != http.StatusBadGateway || !strings.Contains(says, "checks a token of the person") {
		t.Errorf("the app's tools without a token of the person: HTTP %d %v", code, body)
	}
	// Nor can a caller name a person at the app's own address.
	req, _ := http.NewRequest(http.MethodPost, "https://"+tc.cfg.Host(app)+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("X-Auth-Request-Preferred-Username", person)
	if resp, err = tc.hc.Do(req); err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a claimed username at the app's address: HTTP %d %.300s", resp.StatusCode, body)
	}
}
