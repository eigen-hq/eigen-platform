//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An admin registers an outside service for single sign-on (E-270): a
// member of the named group signs in there with the cell account, and the
// service gets their token with its secret; anyone else is turned away, and
// so is the member while locked.
func TestSingleSignOn(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	password := e2ePassword
	admin.account(t, "e2e-sso-member", password, "e2e-sso-group")
	admin.account(t, "e2e-sso-other", password)
	const saas, cb = "saas.e2e.invalid", "https://saas.e2e.invalid/callback"
	admin.call(t, http.MethodDelete, "/v0/sso-clients/e2e-saas", nil) // left by an earlier run
	reg := admin.do(t, http.MethodPost, "/v0/sso-clients", map[string]any{"name": "e2e-saas", "redirectUris": []string{cb}, "groups": []string{"e2e-sso-group"}}, http.StatusCreated)
	t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/sso-clients/e2e-saas", nil) })
	secret, _ := field(reg, "secret").(string)
	clientID, _ := field(reg, "clientId").(string)
	issuer, _ := field(reg, "issuer").(string)
	if secret == "" || clientID != "cell-sso-e2e-saas" || issuer == "" {
		t.Fatalf("registered as %v", reg)
	}
	for _, c := range admin.do(t, http.MethodGet, "/v0/sso-clients", nil, http.StatusOK).([]any) {
		if field(c, "name") == "e2e-saas" && field(c, "secret") != nil {
			t.Error("the list shows the secret")
		}
	}

	// signIn runs the service's sign-in in a browser up to the service's
	// callback and returns the code it would get, or why the identity
	// turned the person away.
	signIn := func(user string) (string, string) {
		b := tc.browser(t)
		b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
			if req.URL.Host == saas {
				return http.ErrUseLastResponse
			}
			return nil
		}
		start := issuer + "/protocol/openid-connect/auth?" + url.Values{"client_id": {clientID}, "redirect_uri": {cb},
			"response_type": {"code"}, "scope": {"openid profile email"}, "state": {"e2e"}}.Encode()
		resp, denied := tc.tryLogin(t, b, start, user, password)
		if denied != "" {
			return "", denied
		}
		readBody(t, resp)
		loc, err := url.Parse(resp.Header.Get("Location"))
		if err != nil || loc.Host != saas || loc.Query().Get("code") == "" {
			t.Fatalf("%s's sign-in ended at %v (HTTP %d), not the service's callback", user, resp.Header.Get("Location"), resp.StatusCode)
		}
		return loc.Query().Get("code"), ""
	}

	code, denied := signIn("e2e-sso-member")
	if denied != "" {
		t.Fatalf("the member was turned away: %s", denied)
	}
	resp, err := tc.hc.PostForm(issuer+"/protocol/openid-connect/token", url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {cb}, "client_id": {clientID}, "client_secret": {secret}})
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, resp)
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &tok) != nil {
		t.Fatalf("the service's code exchange: HTTP %d %.300s", resp.StatusCode, body)
	}
	parts := strings.Split(tok.IDToken, ".")
	var claims struct {
		Username string `json:"preferred_username"`
	}
	if len(parts) != 3 {
		t.Fatalf("id token %q", tok.IDToken)
	}
	if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil || json.Unmarshal(raw, &claims) != nil || claims.Username != "e2e-sso-member" {
		t.Errorf("the service's token names %q (%v)", claims.Username, err)
	}

	if _, denied := signIn("e2e-sso-other"); denied != "the identity denied access" {
		t.Errorf("someone outside the group: %q", denied)
	}
	admin.do(t, http.MethodPost, "/v0/users/e2e-sso-member/lock", nil, http.StatusOK)
	t.Cleanup(func() { admin.call(t, http.MethodPost, "/v0/users/e2e-sso-member/unlock", nil) })
	if _, denied := signIn("e2e-sso-member"); denied == "" {
		t.Error("a locked member signed in to the service")
	}
	admin.do(t, http.MethodPost, "/v0/users/e2e-sso-member/unlock", nil, http.StatusOK)

	admin.do(t, http.MethodDelete, "/v0/sso-clients/e2e-saas", nil, http.StatusNoContent)
	for _, c := range admin.do(t, http.MethodGet, "/v0/sso-clients", nil, http.StatusOK).([]any) {
		if field(c, "name") == "e2e-saas" {
			t.Error("e2e-saas is still listed after its removal")
		}
	}
}

// An admin removes a person (E-271): locked at once, listed with the day
// of deletion 20 days later, restored with one click until then, and
// deleted at once on request.
func TestRemoveAndRestore(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	password := e2ePassword
	admin.account(t, "e2e-leaver", password)
	t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/users/e2e-leaver?now=true", nil) })
	gets := func() bool {
		resp, err := tc.grant("cell-api", "e2e-leaver", password)
		if err != nil {
			t.Fatal(err)
		}
		readBody(t, resp)
		return resp.StatusCode == http.StatusOK
	}
	listed := func() any {
		for _, u := range admin.do(t, http.MethodGet, "/v0/users", nil, http.StatusOK).([]any) {
			if field(u, "username") == "e2e-leaver" {
				return u
			}
		}
		return nil
	}
	if !gets() {
		t.Fatal("the new person's password gets no token")
	}

	u := admin.do(t, http.MethodDelete, "/v0/users/e2e-leaver", nil, http.StatusOK)
	at, err := time.Parse(time.RFC3339, field(u, "deleteAt").(string))
	if err != nil || at.Before(time.Now().Add(19*24*time.Hour)) || at.After(time.Now().Add(21*24*time.Hour)) {
		t.Errorf("removed with deleteAt %v (%v), not 20 days from now", field(u, "deleteAt"), err)
	}
	if gets() {
		t.Error("a removed person's password still gets a token")
	}
	if l := listed(); l == nil || field(l, "active") != false || field(l, "deleteAt") == nil {
		t.Errorf("the list shows the removed person as %v", l)
	}
	if again := admin.do(t, http.MethodDelete, "/v0/users/e2e-leaver", nil, http.StatusOK); field(again, "deleteAt") != field(u, "deleteAt") {
		t.Errorf("a second removal moved the date from %v to %v", field(u, "deleteAt"), field(again, "deleteAt"))
	}
	admin.do(t, http.MethodPost, "/v0/users", map[string]any{"username": "e2e-leaver", "name": "Taken", "password": password}, http.StatusConflict)

	admin.do(t, http.MethodPost, "/v0/users/e2e-leaver/unlock", nil, http.StatusOK)
	if l := listed(); l == nil || field(l, "active") != true || field(l, "deleteAt") != nil {
		t.Errorf("after the restore the list shows %v", l)
	}
	if !gets() {
		t.Error("a restored person's password gets no token")
	}

	if code, body := admin.call(t, http.MethodDelete, "/v0/users/e2e-leaver?now=true", nil); code != http.StatusNoContent && code != http.StatusOK {
		t.Fatalf("delete at once: HTTP %d %v", code, body)
	}
	if listed() != nil {
		t.Error("e2e-leaver is still listed after the deletion")
	}
	if gets() {
		t.Error("a deleted person's password still gets a token")
	}
}

// An admin lets a support account in to look for a while (E-392): locked
// before, it reads apps and nothing about people, cannot restart, its
// reads are in the record, and it locks again at its time by itself.
func TestSupportAccess(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	password := e2ePassword
	support := admin.account(t, "e2e-support", password, "cell-support")
	t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/users/e2e-support?now=true", nil) })
	gets := func() bool {
		resp, err := tc.grant("cell-api", "e2e-support", password)
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Logf("e2e-support gets no token: HTTP %d %.200s", resp.StatusCode, body)
		}
		return resp.StatusCode == http.StatusOK
	}
	// The sweep locks a support account open without a grant.
	deadline := time.Now().Add(2 * time.Minute)
	for gets() {
		if time.Now().After(deadline) {
			t.Fatal("a support account without a grant stays open")
		}
		time.Sleep(5 * time.Second)
	}
	admin.do(t, http.MethodPost, "/v0/users/e2e-support/unlock", nil, http.StatusConflict)

	g := admin.do(t, http.MethodPost, "/v0/support", map[string]any{"account": "e2e-support", "reason": "e2e: look at whoami", "level": "look", "minutes": 2}, http.StatusOK)
	if field(g, "open") != true || field(g, "level") != "look" {
		t.Fatalf("let in: %v", g)
	}
	invited := "an invite went to e2e-support@example.org"
	if field(admin.do(t, http.MethodGet, "/v0/mail", nil, http.StatusOK), "configured") != true {
		invited = "no invite went out: the cell sends no mail"
	}
	if inv, _ := field(g, "invite").(string); !strings.HasPrefix(inv, invited) {
		t.Errorf("the grant's invite: %q, want %q", inv, invited)
	}
	support.do(t, http.MethodGet, "/v0/apps", nil, http.StatusOK)
	support.do(t, http.MethodGet, "/v0/users", nil, http.StatusForbidden)
	support.do(t, http.MethodGet, "/v0/actions", nil, http.StatusForbidden)
	// It signs in to the console, and to no app.
	console := "https://" + tc.cfg.Host("console") + "/"
	b := tc.browser(t)
	b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Host == tc.cfg.Host("console") {
			return http.ErrUseLastResponse
		}
		return nil
	}
	verifier := "e2e-support-verifier-e2e-support-verifier-e2e"
	sum := sha256.Sum256([]byte(verifier))
	start := keycloak.Issuer("https://"+tc.cfg.Host("auth")) + "/protocol/openid-connect/auth?" + url.Values{"client_id": {"cell-console"},
		"redirect_uri": {console}, "response_type": {"code"}, "scope": {"openid"}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}.Encode()
	if resp, denied := tc.tryLogin(t, b, start, "e2e-support", password); denied != "" {
		t.Errorf("support is turned away from the console: %s", denied)
	} else if loc := resp.Header.Get("Location"); !strings.Contains(loc, "code=") {
		t.Errorf("the console's sign-in ended at %q", loc)
	}
	admin.installed(t, "whoami", 5*time.Minute)
	whoami := "https://" + tc.cfg.Host("whoami") + "/"
	if _, denied := tc.tryLogin(t, tc.browser(t), whoami, "e2e-support", password); denied != "support signs in only to the console" {
		t.Errorf("support at an app: %q", denied)
	}
	// Also with the session the console's sign-in left.
	resp, err := b.Get(whoami)
	if err != nil {
		t.Fatal(err)
	}
	if refused(t, readBody(t, resp)) != "support signs in only to the console" {
		t.Errorf("support with a session at an app got HTTP %d at %s", resp.StatusCode, resp.Request.URL)
	}
	// Also at a service open to the support group itself, which signs in
	// through a flow of its own.
	const saas, cb = "saas.e2e.invalid", "https://saas.e2e.invalid/callback"
	admin.call(t, http.MethodDelete, "/v0/sso-clients/e2e-support", nil) // left by an earlier run
	reg := admin.do(t, http.MethodPost, "/v0/sso-clients", map[string]any{"name": "e2e-support", "redirectUris": []string{cb}, "groups": []string{"cell-support"}}, http.StatusCreated)
	t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/sso-clients/e2e-support", nil) })
	b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Host == saas {
			return http.ErrUseLastResponse
		}
		return nil
	}
	issuer, _ := field(reg, "issuer").(string)
	clientID, _ := field(reg, "clientId").(string)
	resp, err = b.Get(issuer + "/protocol/openid-connect/auth?" + url.Values{"client_id": {clientID}, "redirect_uri": {cb},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"e2e"}}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if refused(t, readBody(t, resp)) != "support signs in only to the console" {
		t.Errorf("support at a service open to its group got HTTP %d, sent to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	support.do(t, http.MethodPost, "/v0/apps/whoami/restart", map[string]any{}, http.StatusForbidden)
	recorded := false
	for _, a := range field(admin.do(t, http.MethodGet, "/v0/actions?limit=200", nil, http.StatusOK), "actions").([]any) {
		d, _ := field(a, "detail").(string)
		recorded = recorded || field(a, "actor") == "e2e-support" && field(a, "action") == "listApps" && strings.Contains(d, "support (look until")
	}
	if !recorded {
		t.Error("support's read of the apps is not in the record")
	}

	// At its time the account locks by itself. The denials above count
	// as failed sign-ins, so the identity may hold the password back for a
	// minute: the listing tells.
	deadline = time.Now().Add(4 * time.Minute)
	for open := true; open; {
		if time.Now().After(deadline) {
			t.Fatal("the support account is still open past its time")
		}
		time.Sleep(10 * time.Second)
		open = false
		for _, a := range admin.do(t, http.MethodGet, "/v0/support", nil, http.StatusOK).([]any) {
			open = open || field(a, "username") == "e2e-support" && field(a, "open") == true
		}
	}
	// The API refuses it from its time on; the sweep locks the account
	// within its round of 30 seconds.
	deadline = time.Now().Add(90 * time.Second)
	for gets() {
		if time.Now().After(deadline) {
			t.Fatal("the support account still signs in 90 seconds past its time")
		}
		time.Sleep(10 * time.Second)
	}
}
