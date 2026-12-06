//go:build e2e

package e2e

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// An admin registers an outside service for single sign-on (E-270): a
// member of the named group signs in there with the cell account, and the
// service gets their token with its secret; anyone else is turned away, and
// so is the member while locked.
func TestSingleSignOn(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const password = "e2e-Passw0rd-not-secret"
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
	const password = "e2e-Passw0rd-not-secret"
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
