package keycloak

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"golang.org/x/sync/errgroup"
)

// TestLive runs the adapter against a Keycloak with the cell's realm
// (deploy/base/identity.yaml), e.g. a local container:
//
//	KEYCLOAK_TEST_URL=http://localhost:8080 KEYCLOAK_TEST_SECRET=<cell-platform secret> go test ./internal/keycloak -run Live
func TestLive(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient, ConsoleURL: "https://console.example.test/"}
	s := strings.ToLower(rand.Text()[:6])
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dept, team, app := "dept-"+s, "team-"+s, "app-"+s
	p, q, m := "p-"+s, "q-"+s, "m-"+s
	t.Cleanup(func() {
		_ = c.Delete(ctx, app)
		_ = c.RemoveUser(ctx, p)
		_ = c.RemoveUser(ctx, q)
		_ = c.RemoveServiceAccount(ctx, m)
		if all, err := c.groups(ctx); err == nil {
			if g, ok := byName(all, dept); ok {
				_ = c.deleteGone(ctx, "groups/"+g.ID)
			}
		}
	})

	// Departments and teams.
	_, err := c.CreateGroup(ctx, Group{Name: dept, Kind: KindDepartment})
	must(err)
	_, err = c.CreateGroup(ctx, Group{Name: team, Kind: KindTeam, Parent: dept})
	must(err)
	if _, err := c.CreateGroup(ctx, Group{Name: "x" + s, Kind: KindTeam, Parent: team}); !errors.Is(err, ErrStructure) {
		t.Fatalf("a team under a team: %v", err)
	}
	if _, err := c.CreateGroup(ctx, Group{Name: dept}); err == nil {
		t.Fatal("a second group of one name")
	}

	// What people call a group changes, its name does not (E-911).
	called := "Büro " + s
	g, err := c.RenameGroup(ctx, team, called)
	must(err)
	if g.Name != team || g.Title != called || g.Kind != KindTeam || g.Parent != dept {
		t.Fatalf("renamed: %+v", g)
	}
	if _, err := c.RenameGroup(ctx, dept, strings.ToUpper(called)); !errors.Is(err, ErrExists) {
		t.Fatalf("two groups of one title: %v", err)
	}
	if g, err = c.SetGroupStructure(ctx, team, KindTeam, dept); err != nil || g.Title != called {
		t.Fatalf("the title after a move: %+v, %v", g, err)
	}

	// People.
	if _, err := c.CreateUser(ctx, User{Username: p}, "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("short password: %v", err)
	}
	_, err = c.CreateUser(ctx, User{Username: p, Name: "Pat", Groups: []string{team}}, "a long enough password")
	must(err)
	_, err = c.CreateUser(ctx, User{Username: q}, "")
	must(err)
	if err := c.RemoveUser(ctx, "admin"); !errors.Is(err, ErrSuperuser) {
		t.Fatalf("removing the admin: %v", err)
	}
	users, err := c.ListUsers(ctx)
	must(err)
	i := slices.IndexFunc(users, func(u User) bool { return u.Username == p })
	if i < 0 || !slices.Equal(users[i].Groups, []string{team}) || users[i].Name != "Pat" || users[i].Machine {
		t.Fatalf("listed %+v", users)
	}
	if slices.ContainsFunc(users, func(u User) bool { return hiddenUser(u.Username) }) {
		t.Fatal("hidden accounts listed")
	}

	// Machine accounts sign in with their app password.
	must(c.EnsureServiceAccount(ctx, m, "cell-agents"))
	pw, err := c.CreateAppPassword(ctx, m)
	must(err)
	if _, err := c.CreateAppPassword(ctx, p); err == nil {
		t.Fatal("app password for a person")
	}
	users, err = c.ListUsers(ctx)
	must(err)
	if i := slices.IndexFunc(users, func(u User) bool { return u.Username == m }); i < 0 || !users[i].Machine {
		t.Fatalf("machine account %q not marked: %+v", m, users)
	}
	must(c.EnsureAPIClient(ctx, "cell-api", "Platform API", 0))
	if code := grant(t, base, m, pw); code != http.StatusOK {
		t.Fatalf("agent sign-in: HTTP %d", code)
	}
	// A script's machine account, made like a person.
	script := "s-" + s
	t.Cleanup(func() { _ = c.RemoveServiceAccount(ctx, script) })
	_, err = c.CreateUser(ctx, User{Username: script, Groups: []string{team}, Machine: true}, "")
	must(err)
	if pw, err = c.CreateAppPassword(ctx, script); err != nil {
		t.Fatal(err)
	}
	if code := grant(t, base, script, pw); code != http.StatusOK {
		t.Fatalf("script sign-in: HTTP %d", code)
	}

	// Who may use an app.
	must(c.EnsureOIDC(ctx, OIDC{Slug: app, Title: "App", LaunchURL: "https://" + app + ".example.test",
		ClientSecret: "secret", RedirectURIs: []string{"https://" + app + ".example.test/oauth2/callback"},
		BackchannelLogoutURL: "http://" + app + ".example.svc.cluster.local/logout", BackchannelSessionRequired: true}))
	backchannel := func(url, required string, front bool) {
		t.Helper()
		id, err := c.clientID(ctx, app)
		must(err)
		var rep struct {
			Frontchannel bool              `json:"frontchannelLogout"`
			Attributes   map[string]string `json:"attributes"`
		}
		must(c.do(ctx, http.MethodGet, "clients/"+id, nil, &rep))
		if rep.Attributes["backchannel.logout.url"] != url || rep.Attributes["backchannel.logout.session.required"] != required || rep.Frontchannel != front {
			t.Fatalf("back-channel logout: %v, front channel %v", rep.Attributes, rep.Frontchannel)
		}
	}
	backchannel("http://"+app+".example.svc.cluster.local/logout", "true", false)
	must(c.EnsureOIDC(ctx, OIDC{Slug: app, Title: "App 2", LaunchURL: "https://" + app + ".example.test", ClientSecret: "secret"}))
	backchannel("", "false", false)
	access := func(want map[string]bool) {
		t.Helper()
		for u, w := range want {
			ok, err := c.CheckAccess(ctx, app, u)
			must(err)
			if ok != w {
				t.Fatalf("access of %s: %v, want %v", u, ok, w)
			}
		}
	}
	access(map[string]bool{p: true, q: true})
	must(c.EnsureAccess(ctx, app, []string{dept}, "", app))
	must(c.EnsureAccess(ctx, app, []string{dept}, "", app))
	access(map[string]bool{p: true, q: false}) // p through the team in the department
	must(c.EnsureAccess(ctx, app, nil, q, app))
	access(map[string]bool{p: false, q: true})
	must(c.EnsureAccess(ctx, app, nil, "gone-"+q, app)) // its owner's account was removed
	access(map[string]bool{p: false, q: false})
	must(c.EnsureAccess(ctx, app, nil, "", app))
	access(map[string]bool{p: true, q: true})
	if id, err := c.flowID(ctx, appFlow+" "+app); err != nil || id != "" {
		t.Fatalf("flow copy of an open app: %q, %v", id, err)
	}

	// Single sign-on for an outside service: only its groups, the secret
	// stays across an edit, and no other client is touched.
	svc := "svc-" + s
	t.Cleanup(func() { _ = c.RemoveSSO(ctx, svc) })
	if _, err := c.CreateSSO(ctx, SSOClient{Name: svc, Title: "Svc", RedirectURIs: []string{"https://svc.example.test/cb"}}); err == nil {
		t.Fatal("a service without groups or everyone")
	}
	if id, err := c.clientID(ctx, SSOClientID(svc)); err != nil || id != "" {
		t.Fatalf("a failed registration left its client: %q, %v", id, err)
	}
	secret, err := c.CreateSSO(ctx, SSOClient{Name: svc, Title: "Svc", RedirectURIs: []string{"https://svc.example.test/cb"}, Groups: []string{team}})
	must(err)
	if _, err := c.CreateSSO(ctx, SSOClient{Name: svc, Groups: []string{team}}); !errors.Is(err, ErrExists) {
		t.Fatalf("a second registration: %v", err)
	}
	sso := func(want map[string]bool) {
		t.Helper()
		for u, w := range want {
			ok, err := c.CheckAccess(ctx, SSOClientID(svc), u)
			must(err)
			if ok != w {
				t.Fatalf("sign-in of %s to %s: %v, want %v", u, svc, ok, w)
			}
		}
	}
	sso(map[string]bool{p: true, q: false})
	if err := c.UpdateSSO(ctx, SSOClient{Name: svc, Title: "Typo", RedirectURIs: []string{"https://svc.example.test/cb"}, Groups: []string{"nope-" + s}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown group: %v", err)
	}
	list, err := c.ListSSO(ctx)
	must(err)
	if i := slices.IndexFunc(list, func(x SSOClient) bool { return x.Name == svc }); i < 0 || !slices.Equal(list[i].Groups, []string{team}) || list[i].Everyone || list[i].Title != "Svc" {
		t.Fatalf("listed %+v", list)
	}
	if slices.ContainsFunc(list, func(x SSOClient) bool { return x.Name == app || strings.HasPrefix(x.Name, "cell-") }) {
		t.Fatalf("an app or platform client listed: %+v", list)
	}
	// A refresh token from before an edit is refused after it. The script's
	// machine account (in team) signs in by password, which the test alone
	// turns on.
	id, err := c.clientID(ctx, SSOClientID(svc))
	must(err)
	byPassword := func() {
		t.Helper()
		var rep map[string]any
		must(c.do(ctx, http.MethodGet, "clients/"+id, nil, &rep))
		rep["directAccessGrantsEnabled"] = true
		must(c.do(ctx, http.MethodPut, "clients/"+id, rep, nil))
	}
	byPassword()
	tok := func(form url.Values) (int, string) {
		t.Helper()
		form.Set("client_id", SSOClientID(svc))
		form.Set("client_secret", secret)
		resp, err := http.PostForm(Issuer(base)+"/protocol/openid-connect/token", form)
		must(err)
		defer func() { _ = resp.Body.Close() }()
		var out struct {
			Refresh string `json:"refresh_token"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out.Refresh
	}
	code, refresh := tok(url.Values{"grant_type": {"password"}, "username": {script}, "password": {pw}, "scope": {"openid"}})
	if code != http.StatusOK || refresh == "" {
		t.Fatalf("the script's sign-in to %s: HTTP %d", svc, code)
	}
	if code, _ := tok(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); code != http.StatusOK {
		t.Fatalf("refresh before the edit: HTTP %d", code)
	}
	// Leaving a group ends it too.
	time.Sleep(1100 * time.Millisecond) // notBefore counts whole seconds
	_, err = c.ChangeGroupMembers(ctx, team, nil, []string{script})
	must(err)
	if code, _ := tok(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); code == http.StatusOK {
		t.Fatal("a refresh token from before leaving the group still works")
	}
	_, err = c.ChangeGroupMembers(ctx, team, []string{script}, nil)
	must(err)
	signIn := func() {
		t.Helper()
		time.Sleep(1100 * time.Millisecond)
		if code, refresh = tok(url.Values{"grant_type": {"password"}, "username": {script}, "password": {pw}, "scope": {"openid"}}); code != http.StatusOK {
			t.Fatalf("the script's sign-in again: HTTP %d", code)
		}
	}
	// So does moving its team out of a department the service lets in.
	must(c.UpdateSSO(ctx, SSOClient{Name: svc, Title: "Svc", RedirectURIs: []string{"https://svc.example.test/cb"}, Groups: []string{dept}}))
	byPassword()
	signIn()
	time.Sleep(1100 * time.Millisecond)
	_, err = c.SetGroupStructure(ctx, team, "", "")
	must(err)
	if code, _ := tok(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); code == http.StatusOK {
		t.Fatal("a refresh token from before its team left the department still works")
	}
	_, err = c.SetGroupStructure(ctx, team, KindTeam, dept)
	must(err)
	signIn()
	// Leaving a group the service does not let in ends nothing there.
	loose := "loose-" + s
	_, err = c.CreateGroup(ctx, Group{Name: loose})
	must(err)
	t.Cleanup(func() {
		if all, err := c.groups(ctx); err == nil {
			if g, ok := byName(all, loose); ok {
				_ = c.deleteGone(ctx, "groups/"+g.ID)
			}
		}
	})
	_, err = c.ChangeGroupMembers(ctx, loose, []string{script}, nil)
	must(err)
	time.Sleep(1100 * time.Millisecond)
	_, err = c.ChangeGroupMembers(ctx, loose, nil, []string{script})
	must(err)
	if code, _ := tok(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); code != http.StatusOK {
		t.Fatalf("leaving a group the service does not let in ended its token: HTTP %d", code)
	}
	// A group goes with its people kept; a department with teams and a role group stay.
	if err := c.DeleteGroup(ctx, dept); !errors.Is(err, ErrStructure) {
		t.Fatalf("removing a department with teams: %v", err)
	}
	if err := c.DeleteGroup(ctx, "cell-admins"); !errors.Is(err, ErrReserved) {
		t.Fatalf("removing a role group: %v", err)
	}
	_, err = c.ChangeGroupMembers(ctx, loose, []string{script}, nil)
	must(err)
	must(c.DeleteGroup(ctx, loose))
	if _, err := c.group(ctx, loose); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the removed group is still there: %v", err)
	}
	if _, err := c.user(ctx, script); err != nil {
		t.Fatalf("a person of the removed group is gone: %v", err)
	}
	// An edit that shuts the script out ends its token.
	other := "other-" + s
	_, err = c.CreateGroup(ctx, Group{Name: other, Kind: KindTeam, Parent: dept})
	must(err)
	_, err = c.ChangeGroupMembers(ctx, other, []string{q}, nil)
	must(err)
	time.Sleep(1100 * time.Millisecond)
	must(c.UpdateSSO(ctx, SSOClient{Name: svc, Title: "Svc 2", RedirectURIs: []string{"https://svc.example.test/cb2"}, Groups: []string{other}}))
	if code, _ := tok(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); code == http.StatusOK {
		t.Fatal("a refresh token from before the edit still works")
	}
	sso(map[string]bool{p: false, q: true})
	must(c.UpdateSSO(ctx, SSOClient{Name: svc, Title: "Svc 2", RedirectURIs: []string{"https://svc.example.test/cb2"}, Everyone: true}))
	sso(map[string]bool{p: true, q: true})
	var kept struct {
		Value string `json:"value"`
	}
	must(c.do(ctx, http.MethodGet, "clients/"+id+"/client-secret", nil, &kept))
	if kept.Value != secret {
		t.Fatal("an edit changed the secret")
	}
	var on struct {
		Enabled bool `json:"enabled"`
	}
	if must(c.do(ctx, http.MethodGet, "clients/"+id, nil, &on)); !on.Enabled {
		t.Fatal("a registered service is disabled")
	}
	// An edit that fails halfway leaves the service shut, not open to
	// everyone (E-270): here the copy of the sign-in flow fails.
	bad := &Client{BaseURL: base, ClientSecret: c.ClientSecret, HTTP: &http.Client{Transport: failOn("/copy")}}
	if err := bad.UpdateSSO(ctx, SSOClient{Name: svc, Title: "Svc 2", RedirectURIs: []string{"https://svc.example.test/cb2"}, Groups: []string{team}}); err == nil {
		t.Fatal("the edit did not fail")
	}
	if must(c.do(ctx, http.MethodGet, "clients/"+id, nil, &on)); on.Enabled {
		t.Fatal("an edit that failed halfway left the service open")
	}
	must(c.UpdateSSO(ctx, SSOClient{Name: svc, Title: "Svc 2", RedirectURIs: []string{"https://svc.example.test/cb2"}, Groups: []string{team}}))
	if must(c.do(ctx, http.MethodGet, "clients/"+id, nil, &on)); !on.Enabled {
		t.Fatal("the edit again did not open the service")
	}
	sso(map[string]bool{p: true, q: false})
	must(c.RemoveSSO(ctx, svc))
	if err := c.RemoveSSO(ctx, svc); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removing twice: %v", err)
	}
	if id, err := c.clientID(ctx, app); err != nil || id == "" {
		t.Fatalf("the app's client went with the service: %q, %v", id, err)
	}

	// Login policy.
	before, err := c.LoginPolicy(ctx)
	must(err)
	flip := LoginPolicy{SecondFactorRequired: !before.SecondFactorRequired, PasswordMinLength: 14}
	_, err = c.SetLoginPolicy(ctx, flip)
	must(err)
	got, err := c.LoginPolicy(ctx)
	must(err)
	if got != flip {
		t.Fatalf("policy %+v, want %+v", got, flip)
	}
	_, err = c.SetLoginPolicy(ctx, before)
	must(err)

	// The last sign-in to a client counts. A person's password grant
	// passes only while no second factor is required.
	_, err = c.SetLoginPolicy(ctx, LoginPolicy{SecondFactorRequired: true, PasswordMinLength: before.PasswordMinLength})
	must(err)
	if code := grant(t, base, p, "a long enough password"); code == http.StatusOK {
		t.Fatal("a person signed in by password alone while a second factor is required")
	}
	_, err = c.SetLoginPolicy(ctx, LoginPolicy{PasswordMinLength: before.PasswordMinLength})
	must(err)
	// Read once, the sign-ins are carried on by the log (E-593).
	seen := func() (last *time.Time, in bool) {
		t.Helper()
		users, err := c.ListUsers(ctx)
		must(err)
		i := slices.IndexFunc(users, func(u User) bool { return u.Username == p })
		by, err := c.SignedIn(ctx, []string{"cell-api"}, time.Now().Add(-24*time.Hour))
		must(err)
		return users[i].LastLogin, slices.Contains(by["cell-api"], users[i].UID)
	}
	if last, in := seen(); last != nil || in {
		t.Fatalf("%s signed in before they did: %v %t", p, last, in)
	}
	code = grant(t, base, p, "a long enough password")
	if last, in := seen(); last == nil || time.Since(*last) > time.Minute || !in {
		t.Fatalf("%s signed in, and it does not show: %v %t", p, last, in)
	}
	// A password someone else may know opens nothing any more (E-930).
	must(c.ReplacePassword(ctx, p))
	if code := grant(t, base, p, "a long enough password"); code == http.StatusOK {
		t.Fatal("a replaced password still signs in")
	}
	replaced, err := c.user(ctx, p)
	must(err)
	must(c.setPassword(ctx, replaced.ID, "a long enough password", false))
	if code := grant(t, base, p, "a long enough password"); code != http.StatusOK {
		t.Fatalf("a new password after a replaced one: %d", code)
	}
	// Someone's own assistants: none, one they agreed to, none after they
	// signed it out; an account that is gone has none.
	must(c.EnsureAssistants(ctx, "not a secret"))
	// What the scope says is set right in a cell that has it from before.
	sid, err := c.ensureScope(ctx, assistantScope, map[string]string{"consent.screen.text": "Work with the cell"})
	must(err)
	must(c.EnsureAssistants(ctx, "not a secret"))
	var scope struct{ Attributes map[string]string }
	must(c.do(ctx, http.MethodGet, "client-scopes/"+sid, nil, &scope))
	if a := scope.Attributes; a["consent.screen.text"] != "${assistantScopeConsentText}" || a["display.on.consent.screen"] != "true" || a["include.in.token.scope"] != "false" {
		t.Errorf("the scope of an assistant's rights: %v", a)
	}
	must(c.EnsureAssistantSignIn(ctx))
	assistant, name, err := c.RegisterAssistant(ctx, "Claude", []string{"https://assistant.example.test/cb"})
	must(err)
	t.Cleanup(func() {
		for _, id := range []string{assistant, GatewayClient} {
			if id, err := c.clientID(ctx, id); err == nil && id != "" {
				_ = c.deleteGone(ctx, "clients/"+id)
			}
		}
	})
	pu, err := c.user(ctx, p)
	must(err)
	qu, err := c.user(ctx, q)
	must(err)
	theirs := func() []Assistant {
		t.Helper()
		of, err := c.AssistantsOf(ctx, []string{qu.ID, pu.ID, "00000000-0000-0000-0000-000000000000"})
		must(err)
		if len(of) != 3 || len(of[0]) > 0 || len(of[2]) > 0 {
			t.Fatalf("assistants %+v", of)
		}
		return of[1]
	}
	if as := theirs(); len(as) > 0 {
		t.Fatalf("assistants before one was agreed to: %+v", as)
	}
	token := agree(t, base, assistant, p, "a long enough password")
	if as := theirs(); len(as) != 1 || as[0].ID != assistant || as[0].Name != name || time.Since(as[0].Since) > time.Minute || as[0].LastUsed == nil || time.Since(*as[0].LastUsed) > time.Minute {
		t.Fatalf("the assistant %s (%s) agreed to: %+v", assistant, name, as)
	}
	// The gateway turns their token into one of the app a tool belongs to:
	// for that app alone, with the person's groups, by which an app knows
	// what they may do there (E-1070).
	must(c.ActInApps(ctx, []string{app}, []string{app}))
	of := exchange(t, base, GatewayClient, "not a secret", token, app)
	if aud, _ := of["aud"].(string); aud != app || of["azp"] != GatewayClient || of["sub"] != pu.ID {
		t.Fatalf("the token for %s: %v", app, of)
	}
	if got, _ := of["groups"].([]any); !slices.Contains(got, any(team)) {
		t.Fatalf("the token for %s names no group of %s: %v", app, p, of["groups"])
	}
	// One for what waits in it names the app nowhere (E-1214).
	if of := exchange(t, base, GatewayClient, "not a secret", token, WaitingOf(app)); of["aud"] != WaitingOf(app) || of["sub"] != pu.ID {
		t.Fatalf("the token for what waits in %s: %v", app, of)
	}
	must(c.ActInApps(ctx, []string{app}, nil))
	if id, err := c.clientID(ctx, WaitingOf(app)); err != nil || id != "" {
		t.Fatalf("an app that no longer says what waits still has %q: %v", id, err)
	}
	must(c.SignOutAssistant(ctx, p, assistant))
	if as := theirs(); len(as) > 0 {
		t.Fatalf("assistants after the sign-out: %+v", as)
	}
	liveAssistantsStay(t, c, base, p, pu.ID)
	_, err = c.SetLoginPolicy(ctx, before)
	must(err)
	if code != http.StatusOK {
		t.Fatalf("person sign-in: HTTP %d", code)
	}
	last, err := c.LastUse(ctx, "cell-api", p)
	must(err)
	if time.Since(last) > time.Minute {
		t.Fatalf("last use %v", last)
	}

	// Who has a second factor, whichever it is.
	for kind, data := range map[string]string{"none": "", "otp": `{"subType":"totp","digits":6,"counter":0,"period":30,"algorithm":"HmacSHA1"}`,
		"webauthn": `{"aaguid":"00000000-0000-0000-0000-000000000000","credentialId":"abcd","counter":0,"attestationStatementFormat":"none","credentialPublicKey":"abcd"}`} {
		t.Cleanup(func() { _ = c.RemoveUser(ctx, kind+"-"+s) })
		u := map[string]any{"username": kind + "-" + s, "enabled": true}
		if data != "" {
			secret := map[string]string{"otp": `{"value":"not a secret"}`, "webauthn": "{}"}[kind]
			u["credentials"] = []map[string]string{{"type": kind, "secretData": secret, "credentialData": data}}
		}
		must(c.do(ctx, http.MethodPost, "users", u, nil))
	}
	factors, err := c.SecondFactors(ctx)
	must(err)
	if has, known := factors["none-"+s]; !factors["otp-"+s] || !factors["webauthn-"+s] || has || !known {
		t.Fatalf("second factors: %v", factors)
	}

	// Lock, invite, unlock.
	_, err = c.LockUser(ctx, p)
	must(err)
	if _, err := c.InviteUser(ctx, p, time.Hour, true); !errors.Is(err, ErrLocked) {
		t.Fatalf("invite of a locked person: %v", err)
	}
	_, err = c.UnlockUser(ctx, p)
	must(err)
	inv, err := c.InviteUser(ctx, p, time.Hour, true)
	must(err)
	if inv.Mailed || inv.Password == "" || inv.Link != c.ConsoleURL {
		t.Fatalf("invite %+v", inv)
	}

	// Remove later, keep the first time, restore by unlocking (E-271).
	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	removed := func(want *time.Time, active bool) {
		t.Helper()
		users, err := c.ListUsers(ctx)
		must(err)
		i := slices.IndexFunc(users, func(u User) bool { return u.Username == p })
		if i < 0 || users[i].Active != active || (want == nil) != (users[i].Removed == nil) || (want != nil && !users[i].Removed.Equal(*want)) {
			t.Fatalf("after removal: %+v, want removed %v, active %v", users, want, active)
		}
	}
	_, err = c.RemoveLater(ctx, p, t0, true)
	must(err)
	removed(&t0, false)
	_, err = c.RemoveLater(ctx, p, t0.Add(time.Hour), false)
	must(err)
	removed(&t0, false)
	// The mailbox mark of the first removal stays (E-272).
	if users, err := c.ListUsers(ctx); err != nil || !users[slices.IndexFunc(users, func(u User) bool { return u.Username == p })].DropMailbox {
		t.Fatalf("the mailbox mark went: %v", err)
	}
	_, err = c.UnlockUser(ctx, p)
	must(err)
	removed(nil, true)
	u, err := c.user(ctx, p)
	must(err)
	if _, ok := u.Attributes[removedAttr]; ok || len(u.Attributes[dropMailboxAttr]) > 0 {
		t.Fatalf("a restored person keeps the mark: %v", u.Attributes)
	}
	// Enabled in the identity itself, a later lock is no removal.
	_, err = c.RemoveLater(ctx, p, t0, false)
	must(err)
	must(c.update(ctx, u.ID, func(rep map[string]any) { rep["enabled"] = true }))
	_, err = c.LockUser(ctx, p)
	must(err)
	removed(nil, false)
	_, err = c.UnlockUser(ctx, p)
	must(err)

	// The date someone leaves is a note on the account: read back as set,
	// kept by a lock, gone with a restore (E-627).
	leave := Leave{At: t0, Mailbox: MailboxShared, Reader: "jonas", ReaderID: "id-1", By: "anna", ByID: "id-2", Failed: strings.Repeat("why ", 150)}
	noted := func(want *Leave) {
		t.Helper()
		users, err := c.ListUsers(ctx)
		must(err)
		if got := users[slices.IndexFunc(users, func(u User) bool { return u.Username == p })].Leave; !reflect.DeepEqual(got, want) {
			t.Fatalf("leave %+v, want %+v", got, want)
		}
	}
	_, err = c.SetLeave(ctx, p, &leave)
	must(err)
	noted(&leave)
	_, err = c.LockUser(ctx, p)
	must(err)
	_, err = c.UnlockUser(ctx, p)
	must(err)
	noted(&leave)
	_, err = c.RemoveLater(ctx, p, t0, false)
	must(err)
	noted(&leave)
	_, err = c.UnlockUser(ctx, p)
	must(err)
	noted(nil)
}

func grant(t *testing.T, base, username, password string) int {
	t.Helper()
	resp, err := http.PostForm(Issuer(base)+"/protocol/openid-connect/token", url.Values{
		"grant_type": {"password"}, "client_id": {"cell-api"}, "username": {username}, "password": {password}, "scope": {"openid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// cookies are a browser's on one host, also the Secure ones, which Go's own
// jar keeps from a test server without TLS.
type cookies map[string]*http.Cookie

func (c cookies) SetCookies(_ *url.URL, set []*http.Cookie) {
	for _, k := range set {
		c[k.Name] = k
	}
}

func (c cookies) Cookies(*url.URL) []*http.Cookie { return slices.Collect(maps.Values(c)) }

// agree signs a person in to an assistant as a browser does: the sign-in,
// the consent, and the assistant's first tokens, with access that lasts.
func agree(t *testing.T, base, assistant, username, password string) string {
	t.Helper()
	const back = "https://assistant.example.test/cb"
	verifier := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	browser := &http.Client{Jar: cookies{}, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), back) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	form := regexp.MustCompile(`<form[^>]*action="([^"]+)"`)
	resp, err := browser.Get(Issuer(base) + "/protocol/openid-connect/auth?" + url.Values{"client_id": {assistant}, "redirect_uri": {back}, "response_type": {"code"},
		"scope": {"openid offline_access"}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}.Encode())
	for _, fill := range []url.Values{{"username": {username}, "password": {password}}, {"accept": {"Yes"}}} {
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(resp.Header.Get("Location"), back) {
			break // they agreed before
		}
		page, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		to := form.FindSubmatch(page)
		if to == nil {
			t.Fatalf("no form to fill in (HTTP %d): %s", resp.StatusCode, page)
		}
		for _, hidden := range regexp.MustCompile(`type="hidden" name="(\w+)" value="([^"]*)"`).FindAllSubmatch(page, -1) {
			fill.Set(string(hidden[1]), html.UnescapeString(string(hidden[2])))
		}
		at, perr := resp.Request.URL.Parse(html.UnescapeString(string(to[1])))
		if perr != nil {
			t.Fatal(perr)
		}
		resp, err = browser.PostForm(at.String(), fill)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	to, err := resp.Location()
	if err != nil || to.Query().Get("code") == "" {
		t.Fatalf("no code for the assistant: HTTP %d, %v", resp.StatusCode, err)
	}
	return token(t, base, url.Values{"grant_type": {"authorization_code"}, "client_id": {assistant},
		"code": {to.Query().Get("code")}, "redirect_uri": {back}, "code_verifier": {verifier}})
}

// liveAssistantsStay: who signs out their other devices keeps the assistant
// that runs in the cell and loses those outside it (E-1600); signed out
// everywhere, the one in the cell is out too, and its client stays.
func liveAssistantsStay(t *testing.T, c *Client, base, name, id string) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const back = "https://assistant.example.test/cb"
	inside := AssistantPrefix + "assistant-" + name
	must(c.OwnAssistant(ctx, inside, "Ada", back))
	t.Cleanup(func() { _ = c.RemoveOwnAssistant(ctx, inside) })
	outside, _, err := c.RegisterAssistant(ctx, "Claude", []string{back})
	must(err)
	t.Cleanup(func() { _ = c.RemoveOwnAssistant(ctx, outside) })
	in := func(client string, since time.Time) bool {
		t.Helper()
		ok, err := c.SignedInAssistant(ctx, id, client, since)
		must(err)
		return ok
	}
	if in(inside, time.Time{}) {
		t.Error("signed in before anybody was")
	}
	start := time.Now()
	for _, client := range []string{inside, outside} {
		agree(t, base, client, name, "a long enough password")
		if !in(client, time.Time{}) || in(client, time.Now().Add(time.Minute)) {
			t.Fatalf("%s is not signed in", client)
		}
	}
	// Somebody who knows the password signs in at the client in the cell too.
	held := heldSession(t, c, id, inside)
	must(c.KeepAssistant(ctx, inside, "x."+base64.RawURLEncoding.EncodeToString([]byte(`{"sid":"`+held+`"}`))+".x"))
	agree(t, base, inside, name, "a long enough password")
	if n, err := c.EndOutsideAssistants(ctx, start); err != nil || n != 0 {
		t.Fatalf("%d ended without a new password, %v", n, err)
	}
	// The page of a new password, which signs out the other devices.
	must(c.do(ctx, http.MethodPut, "users/"+id, map[string]any{"requiredActions": []string{"UPDATE_PASSWORD"}}, nil))
	newPassword(t, base, outside, name, "a long enough password", "another long password")
	if !in(inside, time.Time{}) {
		t.Error("a new password signed out the assistant in the cell")
	}
	// Connected after that, it stays, though its consent is the old one.
	time.Sleep(1100 * time.Millisecond)
	agree(t, base, outside, name, "another long password")
	if n, err := c.EndOutsideAssistants(ctx, start); err != nil || n != 2 || !in(outside, time.Time{}) || !in(inside, time.Time{}) || heldSession(t, c, id, inside) != held {
		t.Errorf("after a new password %d ended (%v): outside %v, inside %v", n, err, in(outside, time.Time{}), in(inside, time.Time{}))
	}
	heldSession(t, c, id, outside)
	if n, err := c.EndOutsideAssistants(ctx, start); err != nil || n != 0 || !in(outside, time.Time{}) {
		t.Errorf("again: %d ended, %v", n, err)
	}
	time.Sleep(1100 * time.Millisecond)
	_, err = c.EndSessions(ctx, name)
	must(err)
	u, err := c.user(ctx, name)
	must(err)
	if in(inside, time.Unix(u.NotBefore, 0)) {
		t.Error("signed out everywhere, it still counts as signed in")
	}
	must(c.SignOutAssistant(ctx, name, inside))
	if _, err := c.PruneAssistants(ctx, time.Now().Add(time.Hour), []string{inside}); err != nil {
		t.Fatal(err)
	}
	if id, err := c.clientUUID(ctx, inside); err != nil || id == "" {
		t.Errorf("the client of the assistant in the cell went with its sign-in: %v", err)
	}
	must(c.setPassword(ctx, id, "a long enough password", false))
}

// heldSession is the one lasting sign-in of the account id at client.
func heldSession(t *testing.T, c *Client, id, client string) string {
	t.Helper()
	uuid, err := c.clientUUID(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	ss, err := c.lasting(context.Background(), id, uuid)
	if err != nil || len(ss) != 1 {
		t.Fatalf("sign-ins at %s: %+v, %v", client, ss, err)
	}
	return ss[0].ID
}

// newPassword signs name in at client and fills in the page that asks for a
// new password.
func newPassword(t *testing.T, base, client, name, old, password string) {
	t.Helper()
	browser := &http.Client{Jar: cookies{}, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if !strings.HasPrefix(r.URL.String(), base) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := browser.Get(Issuer(base) + "/protocol/openid-connect/auth?" + url.Values{"client_id": {client}, "redirect_uri": {"https://assistant.example.test/cb"}, "response_type": {"code"},
		"scope": {"openid"}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(make([]byte, 32))}}.Encode())
	for _, fill := range []url.Values{{"username": {name}, "password": {old}}, {"password-new": {password}, "password-confirm": {password}, "logout-sessions": {"on"}}} {
		if err != nil {
			t.Fatal(err)
		}
		page, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		to := regexp.MustCompile(`<form[^>]*action="([^"]+)"`).FindSubmatch(page)
		if to == nil {
			t.Fatalf("no form at %s (HTTP %d): %.2000s", resp.Request.URL, resp.StatusCode, page)
		}
		at, perr := resp.Request.URL.Parse(html.UnescapeString(string(to[1])))
		if perr != nil {
			t.Fatal(perr)
		}
		resp, err = browser.PostForm(at.String(), fill)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

// exchange is what the MCP gateway does with a person's token: the claims
// of the one it gets for an app.
func exchange(t *testing.T, base, gateway, secret, of, app string) map[string]any {
	t.Helper()
	parts := strings.Split(token(t, base, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "client_id": {gateway}, "client_secret": {secret},
		"subject_token": {of}, "subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "audience": {app}}), ".")
	var claims map[string]any
	if raw, err := base64.RawURLEncoding.DecodeString(parts[min(1, len(parts)-1)]); err != nil || json.Unmarshal(raw, &claims) != nil {
		t.Fatalf("no token to read: %v", err)
	}
	return claims
}

// token asks for an access token.
func token(t *testing.T, base string, form url.Values) string {
	t.Helper()
	resp, err := http.PostForm(Issuer(base)+"/protocol/openid-connect/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var got struct {
		Token string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &got); err != nil || resp.StatusCode != http.StatusOK || got.Token == "" {
		t.Fatalf("no token: HTTP %d %s", resp.StatusCode, body)
	}
	return got.Token
}

// failOn fails every request whose path holds the text.
type failOn string

func (f failOn) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.Contains(r.URL.Path, string(f)) {
		return nil, errors.New("keycloak went away")
	}
	return http.DefaultTransport.RoundTrip(r)
}

// TestLiveForgotten: the way back in for who forgot their password is there
// while the cell sends mail, setting it up twice changes nothing, and a
// person's last phone stays (E-933). It runs as TestLive does.
func TestLiveForgotten(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient, ConsoleURL: "https://console.example.test/"}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	realm := func() (r resetRealm) {
		t.Helper()
		must(c.do(ctx, http.MethodGet, "", nil, &r))
		return r
	}
	steps := func() (out []string) {
		t.Helper()
		var es []struct {
			Provider    string `json:"providerId"`
			Requirement string `json:"requirement"`
		}
		must(c.do(ctx, http.MethodGet, "authentication/flows/"+resetFlow+"/executions", nil, &es))
		for _, e := range es {
			out = append(out, e.Provider+" "+e.Requirement)
		}
		return out
	}
	before := realm().SMTP
	t.Cleanup(func() { _ = c.do(ctx, http.MethodPut, "", map[string]any{"smtpServer": before}, nil) })

	must(c.do(ctx, http.MethodPut, "", map[string]any{"smtpServer": map[string]string{}}, nil))
	must(c.EnsureForgotten(ctx))
	if r := realm(); r.Allowed || r.Flow != resetFlow || !r.ByMail {
		t.Errorf("without mail: %+v", r)
	}
	must(c.SetMail(ctx, Mail{Host: "mail.example.test", Port: 587, From: "cell@example.test"}))
	if r := realm(); !r.Allowed || r.Valid != 3600 || r.SignIn != 3600 || r.Action != 3600 {
		t.Errorf("with mail: %+v", r)
	}
	must(c.EnsureForgotten(ctx))
	if got, want := steps(), []string{"reset-credentials-choose-user REQUIRED", "reset-credential-email REQUIRED", "reset-password REQUIRED"}; !slices.Equal(got, want) {
		t.Errorf("the steps %v, want %v", got, want)
	}

	name := "f-" + strings.ToLower(rand.Text()[:6])
	t.Cleanup(func() { _ = c.RemoveUser(ctx, name) })
	totp := func(label string) map[string]any {
		return map[string]any{"type": "otp", "userLabel": label, "createdDate": time.Now().UnixMilli(),
			"credentialData": `{"subType":"totp","digits":6,"counter":0,"period":30,"algorithm":"HmacSHA1"}`, "secretData": `{"value":"not a secret"}`}
	}
	must(c.do(ctx, http.MethodPost, "users", map[string]any{"username": name, "enabled": true, "credentials": []any{map[string]any{"type": "password", "value": "a long enough password"}, totp("Old"), totp("New")}}, nil))
	got, err := c.CredentialsOf(ctx, name)
	must(err)
	if len(got.Factors) != 2 || time.Since(got.PasswordSet) > time.Minute {
		t.Fatalf("signs in with %+v", got)
	}
	must(c.RemoveFactor(ctx, name, got.Factors[0].ID))
	if err := c.RemoveFactor(ctx, name, got.Factors[1].ID); !errors.Is(err, ErrLastFactor) {
		t.Errorf("the last phone: %v", err)
	}
	if err := c.RemoveFactor(ctx, name, got.Factors[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a phone that is gone: %v", err)
	}
}

// Someone from outside opens the apps they were let in to and nothing else,
// whoever else may (E-939): signed in through the pages people see. It runs as
// TestLive does.
func TestLiveGuests(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient, ConsoleURL: "https://console.example.test/"}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s := strings.ToLower(rand.Text()[:6])
	guests, team, console := "guests-"+s, "team-"+s, "console-"+s
	open, closed, other := "open-"+s, "closed-"+s, "other-"+s
	guest, second, staff := "g-"+s, "h-"+s, "w-"+s
	t.Cleanup(func() {
		for _, a := range []string{open, closed, other, console} {
			_ = c.Delete(ctx, a)
		}
		for _, u := range []string{guest, second, staff} {
			_ = c.RemoveUser(ctx, u)
		}
		if all, err := c.groups(ctx); err == nil {
			for _, n := range []string{guests, team} {
				if g, ok := byName(all, n); ok {
					_ = c.deleteGone(ctx, "groups/"+g.ID)
				}
			}
		}
	})
	policy, err := c.LoginPolicy(ctx)
	must(err)
	t.Cleanup(func() { _, _ = c.SetLoginPolicy(ctx, policy) })
	_, err = c.SetLoginPolicy(ctx, LoginPolicy{})
	must(err)
	must(c.EnsureGroup(ctx, guests))
	must(c.EnsureGroup(ctx, team))
	for _, a := range []string{open, closed, other, console} {
		must(c.EnsureOIDC(ctx, OIDC{Slug: a, Title: a, LaunchURL: "https://" + a + ".example.test", ClientSecret: "a secret of " + a, RedirectURIs: []string{"https://" + a + ".example.test/cb"}}))
	}
	const pw = "a long enough password"
	for u, g := range map[string]string{guest: guests, second: guests, staff: team} {
		_, err := c.CreateUser(ctx, User{Username: u, Name: "Someone Else", Email: u + "@example.test", Groups: []string{g}}, "")
		must(err)
		k, err := c.user(ctx, u)
		must(err)
		must(c.setPassword(ctx, k.ID, pw, false))
	}
	must(c.EnsureGroup(ctx, "cell-support"))
	must(c.EnsureSupportGate(ctx, "cell-support", []string{console}))
	must(c.EnsureAssistants(ctx, "not a secret"))
	for range 2 {
		must(c.EnsureGuestGate(ctx, guests))
		must(c.EnsureAssistantSignIn(ctx))
		must(c.EnsureAccess(ctx, open, nil, "", open))
		must(c.EnsureAccess(ctx, other, nil, "", other))
		must(c.EnsureAccess(ctx, closed, []string{team}, "", closed))
	}

	helper, _, err := c.RegisterAssistant(ctx, "Claude", []string{"https://helper.example.test/cb"})
	must(err)
	t.Cleanup(func() { _ = c.RemoveOwnAssistant(ctx, helper) })

	form := regexp.MustCompile(`action="([^"]+)"`)
	// opens signs a person in to an app as their browser does, in a session
	// they may hold already. An assistant is in once it asks for their consent.
	type browser map[string]*http.Client
	browsers := browser{}
	opens := func(u, app string) bool {
		t.Helper()
		b := browsers[u]
		if b == nil {
			jar, _ := cookiejar.New(nil)
			b = &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
				if strings.HasSuffix(r.URL.Host, ".example.test") {
					return http.ErrUseLastResponse
				}
				return nil
			}}
			browsers[u] = b
		}
		back := "https://" + map[bool]string{true: "helper", false: app}[app == helper] + ".example.test/cb"
		read := func(resp *http.Response, err error) (bool, string) {
			t.Helper()
			must(err)
			defer func() { _ = resp.Body.Close() }()
			raw, _ := io.ReadAll(resp.Body)
			at := resp.Header.Get("Location")
			return strings.HasPrefix(at, back) && strings.Contains(at, "code=") || strings.Contains(string(raw), `name="accept"`), string(raw)
		}
		in, page := read(b.Get(Issuer(base) + "/protocol/openid-connect/auth?" + url.Values{"client_id": {app}, "response_type": {"code"}, "scope": {"openid"}, "redirect_uri": {back},
			"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(make([]byte, 32))}}.Encode()))
		if m := form.FindStringSubmatch(page); !in && m != nil && strings.Contains(page, `name="password"`) {
			in, page = read(b.PostForm(html.UnescapeString(m[1]), url.Values{"username": {u}, "password": {pw}}))
		}
		if !in && !strings.Contains(page, `id="kc-error-message"`) {
			t.Fatalf("%s at %s reads %.3000s", u, app, page)
		}
		if app == helper {
			return in
		}
		if may, err := c.CheckAccess(ctx, app, u); err != nil || app != console && may != in {
			t.Fatalf("%s at %s: signed in %v, the check says %v, %v", u, app, in, may, err)
		}
		return in
	}
	want := func(when string, w map[string][]string) {
		t.Helper()
		for u, apps := range w {
			for _, a := range []string{console, open, closed, other} {
				if got := opens(u, a); got != slices.Contains(apps, a) {
					t.Errorf("%s: %s opens %s: %v", when, u, a, got)
				}
			}
		}
	}
	// Nobody from outside connects an assistant, with their password neither.
	for u, may := range map[string]bool{guest: false, staff: true} {
		if got := opens(u, console) && opens(u, helper); got != may {
			t.Errorf("%s connects an assistant: %v", u, got)
		}
	}
	all := []string{console, open, closed, other}
	want("before", map[string][]string{guest: {console}, second: {console}, staff: all})

	must(c.LetIn(ctx, open, []string{open, open + "_phone"}, nil, guest))
	must(c.LetIn(ctx, open, []string{open}, nil, guest))
	want("let in to an app open to everyone", map[string][]string{guest: {console, open}, second: {console}, staff: all})
	must(c.LetIn(ctx, closed, []string{closed}, []string{team}, second))
	want("let in to an app of a team", map[string][]string{guest: {console, open}, second: {console, closed}, staff: all})
	if got, err := c.GuestApps(ctx, guest); err != nil || !slices.Equal(got, []string{open}) {
		t.Errorf("the apps of %s: %v, %v", guest, got, err)
	}

	// The operator's next pass, and an app that opens or closes, change
	// nothing for them.
	must(c.EnsureAccess(ctx, open, nil, "", open))
	must(c.EnsureAccess(ctx, closed, nil, "", closed))
	want("the app of a team opens to everyone", map[string][]string{guest: {console, open}, second: {console, closed}, staff: all})
	must(c.EnsureAccess(ctx, open, []string{team}, "", open))
	must(c.EnsureAccess(ctx, closed, []string{team}, "", closed))
	want("both close to the team", map[string][]string{guest: {console, open}, second: {console, closed}, staff: all})

	must(c.ShutOut(ctx, open, guest))
	must(c.ShutOut(ctx, open, guest))
	want("shut out", map[string][]string{guest: {console}, second: {console, closed}})
	// A group names them as well as a name does.
	_, err = c.ChangeGroupMembers(ctx, team, []string{guest}, nil)
	must(err)
	want("in the team's group", map[string][]string{guest: {console, open, closed}})

	// A later app of the same name is not theirs.
	must(c.Delete(ctx, closed))
	if got, err := c.GuestApps(ctx, second); err != nil || len(got) != 0 {
		t.Errorf("after the app is gone: %v, %v", got, err)
	}
	if err := c.LetIn(ctx, closed, []string{closed}, nil, second); !errors.Is(err, ErrNotFound) {
		t.Errorf("into an app without a sign-in: %v", err)
	}
}

// TestLiveRecordEnds: the identity's record of who changed what in it ends
// after a time on a cell set up before too, and nothing else of the realm
// changes with it; a time somebody set there stays (E-1078). It runs as
// TestLive does.
func TestLiveRecordEnds(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient}
	realm := func() (r map[string]any, kept any) {
		t.Helper()
		if err := c.do(ctx, http.MethodGet, "", nil, &r); err != nil {
			t.Fatal(err)
		}
		attributes, _ := r["attributes"].(map[string]any)
		kept = attributes[adminEventsKept]
		delete(attributes, adminEventsKept)
		return r, kept
	}
	set := func(to string) map[string]any {
		t.Helper()
		r, _ := realm()
		attributes := r["attributes"].(map[string]any)
		if to != "" {
			attributes[adminEventsKept] = to
		}
		if err := c.do(ctx, http.MethodPut, "", map[string]any{"attributes": attributes}, nil); err != nil {
			t.Fatal(err)
		}
		r, _ = realm()
		return r
	}
	for from, want := range map[string]string{"": adminEventsKeptIs, "0": adminEventsKeptIs, "31536000": "31536000"} {
		before := set(from)
		if _, err := c.adminEventsOn(ctx); err != nil {
			t.Fatal(err)
		}
		after, kept := realm()
		if kept != want {
			t.Errorf("from %q: kept for %v, want %s", from, kept, want)
		}
		if !reflect.DeepEqual(before, after) {
			t.Errorf("from %q: more of the realm changed:\n%v\n%v", from, before, after)
		}
	}
	set(adminEventsKeptIs)
}

// TestLiveStaying: who ticks to stay signed in is not asked again after the
// browser was closed, and is after all that ends a sign-in: signed out
// everywhere, a lock, a new password, one they chose after forgetting theirs,
// the week of who has a role. A renewal says when they last typed their
// password, not when it was renewed (E-1141). It runs as TestLive does.
func TestLiveStaying(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient, ConsoleURL: "https://console.example.test/"}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	realm := func() (r map[string]any) {
		t.Helper()
		must(c.do(ctx, http.MethodGet, "", nil, &r))
		return r
	}
	// A cell from before gets it, and nothing else of the realm changes.
	must(c.do(ctx, http.MethodPut, "", stayRealm{}, nil))
	before := realm()
	for range 2 {
		must(c.EnsureStaying(ctx))
	}
	after := realm()
	if after["rememberMe"] != true || after["ssoSessionIdleTimeoutRememberMe"] != StaysUnused.Seconds() || after["ssoSessionMaxLifespanRememberMe"] != LongestStay.Seconds() {
		t.Fatalf("the realm offers %v for %v and %v", after["rememberMe"], after["ssoSessionIdleTimeoutRememberMe"], after["ssoSessionMaxLifespanRememberMe"])
	}
	for _, k := range []string{"rememberMe", "ssoSessionIdleTimeoutRememberMe", "ssoSessionMaxLifespanRememberMe"} {
		delete(before, k)
		delete(after, k)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("more of the realm changed:\n%v\n%v", before, after)
	}

	policy, err := c.LoginPolicy(ctx)
	must(err)
	t.Cleanup(func() { _, _ = c.SetLoginPolicy(ctx, policy) })
	_, err = c.SetLoginPolicy(ctx, LoginPolicy{PasswordMinLength: policy.PasswordMinLength})
	must(err)

	s := strings.ToLower(rand.Text()[:6])
	app, name := "stay-"+s, "s-"+s
	const secret, back, password = "a secret of the app", "https://stay.example.test/cb", "a long enough password"
	t.Cleanup(func() { _, _ = c.Delete(ctx, app), c.RemoveUser(ctx, name) })
	must(c.EnsureOIDC(ctx, OIDC{Slug: app, Title: app, LaunchURL: "https://stay.example.test", ClientSecret: secret, RedirectURIs: []string{back}, API: true}))
	_, err = c.CreateUser(ctx, User{Username: name, Name: "Some One", Email: name + "@example.test"}, "")
	must(err)
	u, err := c.user(ctx, name)
	must(err)
	must(c.setPassword(ctx, u.ID, password, false))

	type tokens struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Lasts   int    `json:"refresh_expires_in"`
	}
	ask := func(path string, form url.Values, into any) int {
		t.Helper()
		if form.Set("client_id", app); path == "token/introspect" { // as the API does
			form.Set("client_id", PlatformClient)
		}
		form.Set("client_secret", map[bool]string{true: secret, false: c.ClientSecret}[form.Get("client_id") == app])
		resp, err := http.PostForm(Issuer(base)+"/protocol/openid-connect/"+path, form)
		must(err)
		defer func() { _ = resp.Body.Close() }()
		_ = json.NewDecoder(resp.Body).Decode(into)
		return resp.StatusCode
	}
	action := regexp.MustCompile(`action="([^"]+)"`)
	browser := func(jar http.CookieJar) *http.Client {
		return &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
			if strings.HasSuffix(r.URL.Host, ".example.test") {
				return http.ErrUseLastResponse
			}
			return nil
		}}
	}
	read := func(resp *http.Response, err error) (code, page string) {
		t.Helper()
		must(err)
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		if at, err := resp.Location(); err == nil {
			code = at.Query().Get("code")
		}
		return code, string(raw)
	}
	// goes is a browser with these cookies on its way to the app: it has a code
	// right away, or meets the page.
	goes := func(jar http.CookieJar, more url.Values) (code, page string) {
		t.Helper()
		q := url.Values{"client_id": {app}, "response_type": {"code"}, "scope": {"openid"}, "redirect_uri": {back}}
		maps.Copy(q, more)
		return read(browser(jar).Get(Issuer(base) + "/protocol/openid-connect/auth?" + q.Encode()))
	}
	// opens types the password where it is asked, and says whether it was.
	opens := func(jar http.CookieJar, stay bool, more url.Values) (got tokens, asked bool) {
		t.Helper()
		b := browser(jar)
		code, page := goes(jar, more)
		if code == "" {
			asked = true
			m := action.FindStringSubmatch(page)
			if m == nil {
				t.Fatalf("no form on %.2000s", page)
			}
			if more == nil && !strings.Contains(page, `name="rememberMe"`) {
				t.Fatalf("the page does not offer to stay signed in: %.4000s", page)
			}
			form := url.Values{"username": {name}, "password": {password}}
			if stay {
				form.Set("rememberMe", "on")
			}
			code, page = read(b.PostForm(html.UnescapeString(m[1]), form))
			// The page after an invite or a forgotten password: a new one of their own.
			if m := action.FindStringSubmatch(page); code == "" && m != nil && strings.Contains(page, `name="password-new"`) {
				form := url.Values{"password-new": {password}, "password-confirm": {password}}
				if strings.Contains(page, `type="hidden" id="logout-sessions" name="logout-sessions" value="on"`) {
					form.Set("logout-sessions", "on")
				}
				code, page = read(b.PostForm(html.UnescapeString(m[1]), form))
			}
			if code == "" {
				t.Fatalf("not let in: %.3000s", page)
			}
		}
		if at := ask("token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {back}}, &got); at != http.StatusOK {
			t.Fatalf("no token for the code: %d", at)
		}
		return got, asked
	}
	signedIn := func(token string) float64 {
		t.Helper()
		at, _ := claimsOf(t, token)["auth_time"].(float64)
		return at
	}
	works := func(k tokens) (access, renews bool) {
		t.Helper()
		var is struct {
			Active   bool
			Session  string  `json:"sid"`
			SignedIn float64 `json:"auth_time"`
		}
		if at := ask("token/introspect", url.Values{"token": {k.Access}}, &is); at != http.StatusOK {
			t.Fatalf("introspection: %d", at)
		}
		// What the API tells a browser and an old sign-in by (E-1142).
		if is.Active && (is.Session != claimsOf(t, k.Access)["sid"] || is.Session == "" || is.SignedIn != signedIn(k.Access)) {
			t.Errorf("the introspection says %+v", is)
		}
		var next tokens
		at := ask("token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {k.Refresh}}, &next)
		if at == http.StatusOK && signedIn(next.Access) != signedIn(k.Access) {
			t.Errorf("renewed, they signed in at %v, not at %v", signedIn(next.Access), signedIn(k.Access))
		}
		return is.Active, at == http.StatusOK
	}
	// closed is the browser after it was closed: what is for this session only is gone.
	closed := func() (http.CookieJar, func() http.CookieJar) {
		jar := &lasting{kept: map[string]*http.Cookie{}, all: map[string]*http.Cookie{}}
		return jar, func() http.CookieJar { jar.all = maps.Clone(jar.kept); return jar }
	}

	jar, close := closed()
	if k, asked := opens(jar, false, nil); !asked || k.Lasts > int((13*time.Hour).Seconds()) {
		t.Errorf("without the tick: asked %v, for %d s", asked, k.Lasts)
	}
	if _, asked := opens(close(), false, nil); !asked {
		t.Error("without the tick the browser is let in after it was closed")
	}

	// Before what does lasting harm they sign in once more (E-1142): in the same
	// session, which lasts as long as before and tells the new time.
	jar, close = closed()
	first, _ := opens(jar, true, nil)
	// Keycloak counts the seconds a token lasts as it answers: a slow answer has one less.
	const slow = 5
	time.Sleep(2 * time.Second)
	if _, asked := opens(close(), false, url.Values{"max_age": {"3300"}}); asked {
		t.Error("asked again after two seconds, where an hour is fine")
	}
	once, asked := opens(close(), false, url.Values{"max_age": {"1"}})
	if less := first.Lasts - once.Lasts; !asked || signedIn(once.Access) <= signedIn(first.Access) || claimsOf(t, once.Access)["sid"] != claimsOf(t, first.Access)["sid"] || max(less, -less) > slow {
		t.Errorf("asked once more %v: %v for %d s, %v for %d s", asked, claimsOf(t, first.Access), first.Lasts, claimsOf(t, once.Access), once.Lasts)
	}
	// Another program of the same browser hears of it with its next token.
	if later, asked := opens(close(), false, nil); asked || signedIn(later.Access) != signedIn(once.Access) {
		t.Errorf("after that, asked %v, signed in at %v", asked, signedIn(later.Access))
	}
	// An assistant is connected with the password even then: whoever finds the
	// browser open has none. One from before that was so asks for it too.
	must(c.EnsureAssistants(ctx, "not a secret"))
	must(c.EnsureAssistantSignIn(ctx))
	assistant, _, err := c.RegisterAssistant(ctx, "Claude", []string{back})
	must(err)
	t.Cleanup(func() {
		for _, id := range []string{assistant, GatewayClient} {
			if id, err := c.clientID(ctx, id); err == nil && id != "" {
				_ = c.deleteGone(ctx, "clients/"+id)
			}
		}
	})
	connects := url.Values{"client_id": {assistant}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(make([]byte, 32))}}
	id, err := c.clientID(ctx, assistant)
	must(err)
	must(c.do(ctx, http.MethodPut, "clients/"+id, map[string]any{"authenticationFlowBindingOverrides": map[string]string{"browser": ""}}, nil))
	if _, page := goes(close(), connects); strings.Contains(page, `name="password"`) || !strings.Contains(page, `name="accept"`) {
		t.Errorf("without its sign-in the assistant meets %.3000s", page)
	}
	must(c.EnsureAssistantSignIn(ctx))
	code, page := goes(close(), connects)
	m := action.FindStringSubmatch(page)
	if code != "" || m == nil || !strings.Contains(page, `name="password"`) {
		t.Fatalf("somebody signed in connects an assistant with %q, on %.3000s", code, page)
	}
	if _, page = read(browser(jar).PostForm(html.UnescapeString(m[1]), url.Values{"username": {name}, "password": {password}})); !strings.Contains(page, `name="accept"`) {
		t.Errorf("after the password: %.3000s", page)
	}
	if later, asked := opens(close(), false, nil); asked || claimsOf(t, later.Access)["sid"] != claimsOf(t, first.Access)["sid"] {
		t.Errorf("after that, asked %v, in %v", asked, claimsOf(t, later.Access))
	}
	// So is the command in a terminal (E-1891): the code goes to whichever port
	// is free on the person's own computer, or to the page that shows it, and
	// to nobody else.
	const codePage = "https://api.example.test/v0/login/code"
	for range 2 {
		must(c.EnsureCommand(ctx, codePage, "https://api.example.test/signed-out"))
	}
	t.Cleanup(func() {
		if id, err := c.clientID(ctx, CommandClient); err == nil && id != "" {
			_ = c.deleteGone(ctx, "clients/"+id)
		}
	})
	verifier := strings.Repeat("terminal-", 6)
	sum := sha256.Sum256([]byte(verifier))
	terminal := func(redirect string) url.Values {
		return url.Values{"client_id": {CommandClient}, "redirect_uri": {redirect}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}
	}
	for _, redirect := range []string{"http://127.0.0.1:1/other", "http://127.0.0.1.evil.example.test/", "http://localhost:4711/", "https://evil.example.test/", codePage + "/x"} {
		if code, page := goes(close(), terminal(redirect)); code != "" || strings.Contains(page, `name="password"`) {
			t.Errorf("the code of a terminal may go to %s", redirect)
		}
	}
	without := terminal(codePage)
	without.Del("code_challenge")
	without.Del("code_challenge_method")
	if code, page := goes(close(), without); code != "" || strings.Contains(page, `name="password"`) {
		t.Error("a terminal signs in without PKCE")
	}
	for _, redirect := range []string{"http://127.0.0.1:1/", codePage} {
		code, page := goes(close(), terminal(redirect))
		m := action.FindStringSubmatch(page)
		if code != "" || m == nil || !strings.Contains(page, `name="password"`) {
			t.Fatalf("somebody signed in signs a terminal in with %q, on %.3000s", code, page)
		}
		b := browser(jar)
		b.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
			if strings.HasPrefix(r.URL.String(), redirect) {
				return http.ErrUseLastResponse
			}
			return nil
		}
		code, page = read(b.PostForm(html.UnescapeString(m[1]), url.Values{"username": {name}, "password": {password}}))
		if code == "" {
			t.Fatalf("no code at %s: %.3000s", redirect, page)
		}
		swap := func(verifier string) (got tokens, status int) {
			resp, err := http.PostForm(Issuer(base)+"/protocol/openid-connect/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {CommandClient}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier}})
			must(err)
			defer func() { _ = resp.Body.Close() }()
			_ = json.NewDecoder(resp.Body).Decode(&got)
			return got, resp.StatusCode
		}
		if redirect == codePage { // whoever took the code alone has nothing
			if got, status := swap(strings.Repeat("somebody-", 6)); got.Access != "" {
				t.Errorf("the code alone gives a token: %d", status)
			}
			continue
		}
		got, status := swap(verifier)
		var is struct {
			Active   bool
			Client   string  `json:"client_id"`
			Username string  `json:"username"`
			SignedIn float64 `json:"auth_time"`
		}
		if ask("token/introspect", url.Values{"token": {got.Access}}, &is); !is.Active || is.Client != CommandClient || is.Username != name || is.SignedIn == 0 || got.Refresh == "" {
			t.Errorf("the terminal's token: %d %+v", status, is)
		}
	}
	_, err = c.EndSessions(ctx, name)
	must(err)

	week := func() error {
		if n, err := c.EndStays(ctx, name, time.Now().Add(-LongestSession)); err != nil || n != 0 {
			t.Errorf("of the last week %d ended, %v", n, err)
		}
		n, err := c.EndStays(ctx, name, time.Now().Add(time.Minute))
		if n != 1 {
			t.Errorf("%d ended", n)
		}
		return err
	}
	put := func(change map[string]any) { t.Helper(); must(c.do(ctx, http.MethodPut, "users/"+u.ID, change, nil)) }
	known := func() error { return c.setPassword(ctx, u.ID, password, false) }
	for _, end := range []struct {
		what  string
		do    func() error
		after func() error
	}{
		{"signed out everywhere", func() error { _, err := c.EndSessions(ctx, name); return err }, nil},
		{"locked", func() error { _, err := c.LockUser(ctx, name); return err }, func() error { _, err := c.UnlockUser(ctx, name); return err }},
		{"a password someone knew", func() error { return c.ReplacePassword(ctx, name) }, known},
		{"a lost phone", func() error {
			put(map[string]any{"credentials": []any{map[string]any{"type": "otp", "userLabel": "Phone", "createdDate": time.Now().UnixMilli(),
				"credentialData": `{"subType":"totp","digits":6,"counter":0,"period":30,"algorithm":"HmacSHA1"}`, "secretData": `{"value":"not a secret"}`}}})
			n, err := c.ResetSecondFactor(ctx, name)
			if n != 1 {
				t.Errorf("%d second factors removed", n)
			}
			return err
		}, known},
		{"a new password after a forgotten one", func() error {
			put(map[string]any{"requiredActions": []string{"UPDATE_PASSWORD"}})
			other, _ := closed()
			opens(other, false, nil)
			return nil
		}, nil},
		{"the week of who has a role", week, nil},
	} {
		jar, close := closed()
		k, asked := opens(jar, true, nil)
		if less := int(StaysUnused.Seconds()) - k.Lasts; !asked || less < 0 || less > slow {
			t.Fatalf("%s: asked %v, for %d s", end.what, asked, k.Lasts)
		}
		again, asked := opens(close(), false, nil)
		if asked || signedIn(again.Access) != signedIn(k.Access) {
			t.Fatalf("%s: before, the closed browser is asked %v", end.what, asked)
		}
		if a, r := works(again); !a || !r {
			t.Fatalf("%s: before, the token works %v and renews %v", end.what, a, r)
		}
		if open, err := c.Sessions(ctx, name); err != nil || !slices.ContainsFunc(open, func(s Session) bool { return s.Stays }) {
			t.Errorf("%s: open are %+v, %v", end.what, open, err)
		}
		must(end.do())
		if a, r := works(again); a || r {
			t.Errorf("%s: the token still works %v and renews %v", end.what, a, r)
		}
		if code, _ := goes(jar, nil); code != "" {
			t.Errorf("%s: the browser is let in without a password", end.what)
		}
		if end.after != nil {
			must(end.after())
		}
	}

	// Whoever is asked once more, for something delicate, signed in now, in
	// the same sign-in, which lasts as before (max_age).
	jar, _ = closed()
	k, _ := opens(jar, true, nil)
	time.Sleep(2 * time.Second)
	if later, asked := opens(jar, false, url.Values{"max_age": {"3600"}}); asked || signedIn(later.Access) != signedIn(k.Access) {
		t.Errorf("within the hour they are asked %v", asked)
	}
	later, asked := opens(jar, false, url.Values{"max_age": {"1"}})
	if !asked || signedIn(later.Access) <= signedIn(k.Access) || later.Lasts < int((StaysUnused-time.Hour).Seconds()) || claimsOf(t, later.Access)["sid"] != claimsOf(t, k.Access)["sid"] {
		t.Errorf("asked again %v, signed in %v after %v, for %d s", asked, signedIn(later.Access), signedIn(k.Access), later.Lasts)
	}
}

// Somebody who signs in with name and password past the browser, as cellctl
// does, has a token that never says when (E-1495): the session tells it, and
// goes on telling the same after the token was renewed.
func TestLiveSignedInSince(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s := strings.ToLower(rand.Text()[:6])
	slug, name := "since-"+s, "s-"+s
	const password = "a long enough password"
	t.Cleanup(func() { _, _ = c.Delete(ctx, slug), c.RemoveUser(ctx, name) })
	policy, err := c.LoginPolicy(ctx)
	must(err)
	t.Cleanup(func() { _, _ = c.SetLoginPolicy(ctx, policy) })
	_, err = c.SetLoginPolicy(ctx, LoginPolicy{PasswordMinLength: policy.PasswordMinLength})
	must(err)
	must(c.EnsureAPIClient(ctx, slug, slug, 0))
	_, err = c.CreateUser(ctx, User{Username: name, Name: "Some One", Email: name + "@example.test"}, "")
	must(err)
	u, err := c.user(ctx, name)
	must(err)
	must(c.setPassword(ctx, u.ID, password, false))

	ask := func(form url.Values) (access, refresh string) {
		t.Helper()
		form.Set("client_id", slug)
		resp, err := http.PostForm(Issuer(base)+"/protocol/openid-connect/token", form)
		must(err)
		defer func() { _ = resp.Body.Close() }()
		var k struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
		}
		raw, _ := io.ReadAll(resp.Body)
		if _ = json.Unmarshal(raw, &k); k.Access == "" {
			t.Fatalf("no token: %s", raw)
		}
		return k.Access, k.Refresh
	}
	since := func(token string) time.Time {
		t.Helper()
		is := claimsOf(t, token)
		if is["auth_time"] != nil {
			t.Errorf("the token says it itself now, so nobody has to look: %v", is)
		}
		sid, _ := is["sid"].(string)
		at, err := c.SignedInSince(ctx, u.ID, slug, sid)
		must(err)
		return at
	}
	before := time.Now()
	first, refresh := ask(url.Values{"grant_type": {"password"}, "username": {name}, "password": {password}, "scope": {"openid profile"}})
	at := since(first)
	if d := at.Sub(before); d < -5*time.Second || d > 30*time.Second {
		t.Fatalf("signed in at %v, %v from now", at, d)
	}
	time.Sleep(2 * time.Second)
	renewed, _ := ask(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	if again := since(renewed); !again.Equal(at) || claimsOf(t, renewed)["iat"] == claimsOf(t, first)["iat"] {
		t.Errorf("renewed, they signed in at %v, not at %v", again, at)
	}
	anew, _ := ask(url.Values{"grant_type": {"password"}, "username": {name}, "password": {password}, "scope": {"openid profile"}})
	if !since(anew).After(at) {
		t.Errorf("with the password once more it is %v still", since(anew))
	}
	// A script that stays signed in for good has its session beside the others.
	first, refresh = ask(url.Values{"grant_type": {"password"}, "username": {name}, "password": {password}, "scope": {"openid offline_access"}})
	if at = since(first); at.Before(before.Add(-5 * time.Second)) {
		t.Fatalf("with offline access they signed in at %v", at)
	}
	time.Sleep(2 * time.Second)
	if renewed, _ = ask(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); !since(renewed).Equal(at) {
		t.Errorf("renewed with offline access, they signed in at %v, not at %v", since(renewed), at)
	}
	if gone, err := c.SignedInSince(ctx, u.ID, slug, "no-such-session"); err != nil || !gone.IsZero() {
		t.Errorf("a session nobody has began at %v, %v", gone, err)
	}
}

// TestLiveDatabaseStartsAgain: who comes after the database of the sign-in
// started again gets in, the first ones too (E-1455).
// KEYCLOAK_TEST_RESTART_DATABASE is the command that starts it again, and
// waits until it answers.
func TestLiveDatabaseStartsAgain(t *testing.T) {
	base, restart := os.Getenv("KEYCLOAK_TEST_URL"), os.Getenv("KEYCLOAK_TEST_RESTART_DATABASE")
	if base == "" || restart == "" {
		t.Skip("KEYCLOAK_TEST_RESTART_DATABASE is not set (make live-test sets it)")
	}
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient}
	// A morning: many at once, each over a connection of its own.
	g, ctx := errgroup.WithContext(context.Background())
	for range 40 {
		g.Go(func() error { _, err := c.users(ctx); return err })
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("sh", "-c", restart).CombinedOutput(); err != nil {
		t.Fatalf("the database does not start again: %v %s", err, out)
	}
	failed := map[string]int{}
	for range 40 {
		if _, err := c.users(context.Background()); err != nil {
			failed[err.Error()]++
		}
	}
	if len(failed) > 0 {
		t.Errorf("of 40 after the database started again, this many failed: %v", failed)
	}
}

// lasting is a browser's cookies: kept outlive its window, all do not.
type lasting struct{ kept, all map[string]*http.Cookie }

func (l *lasting) SetCookies(_ *url.URL, set []*http.Cookie) {
	for _, k := range set {
		delete(l.kept, k.Name)
		if delete(l.all, k.Name); k.MaxAge < 0 || k.Value == "" {
			continue
		}
		if l.all[k.Name] = k; k.MaxAge > 0 || !k.Expires.IsZero() {
			l.kept[k.Name] = k
		}
	}
}

func (l *lasting) Cookies(*url.URL) []*http.Cookie { return slices.Collect(maps.Values(l.all)) }

// claimsOf reads a token without checking it.
func claimsOf(t *testing.T, token string) (out map[string]any) {
	t.Helper()
	_, rest, _ := strings.Cut(token, ".")
	body, _, _ := strings.Cut(rest, ".")
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		t.Fatalf("no token: %v", err)
	}
	return out
}

// TestLivePastThePlatform: when the sign-in rules and an admin came about, and
// whether the platform's own key did it (E-1783). It runs as TestLive does.
func TestLivePastThePlatform(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := c.adminEventsOn(ctx)
	must(err)
	first, err := c.LoginPolicy(ctx)
	must(err)
	t.Cleanup(func() { _, _ = c.SetLoginPolicy(ctx, first) })
	// Keycloak keeps times in milliseconds, and the clocks are the same.
	changed := func(what string, before, now LoginPolicy, since time.Time) time.Time {
		t.Helper()
		got, err := c.LoginPolicy(ctx)
		must(err)
		if got != now {
			t.Fatalf("%s: the policy is %+v, want %+v", what, got, now)
		}
		ch, err := c.PolicyChanged(ctx, before, now, since)
		must(err)
		if ch == nil || !ch.Key || ch.At.Before(since.Truncate(time.Millisecond)) || ch.At.After(time.Now()) {
			t.Fatalf("%s: %+v, not since %v with the platform's key", what, ch, since)
		}
		return ch.At
	}
	on, off := LoginPolicy{SecondFactorRequired: true, PasswordMinLength: 12}, LoginPolicy{PasswordMinLength: 12}
	set := func(p LoginPolicy) time.Time {
		t.Helper()
		at := time.Now()
		_, err := c.SetLoginPolicy(ctx, p)
		must(err)
		return at
	}
	start := set(on)
	if ch, err := c.PolicyChanged(ctx, off, on, time.Now().Add(time.Second)); err != nil || ch != nil {
		t.Fatalf("a change after the last one: %+v, %v", ch, err)
	}
	set(off)
	set(on)
	again := set(off)
	if at := changed("off, on and off again", on, off, start); at.Before(again.Truncate(time.Millisecond)) {
		t.Fatalf("since %v, before it was turned off for the last time at %v", at, again)
	}
	set(on)
	short := set(LoginPolicy{SecondFactorRequired: true, PasswordMinLength: 8})
	changed("shorter passwords", on, LoginPolicy{SecondFactorRequired: true, PasswordMinLength: 8}, short)
	set(on)
	// One way in that asks for no second factor is enough.
	step := func(provider, requirement string) time.Time {
		t.Helper()
		steps, err := c.flowSteps(ctx, appFlow)
		must(err)
		i := slices.IndexFunc(steps, func(e map[string]any) bool { return e["providerId"] == provider })
		if provider == "" { // the flow around the code
			i = around(steps, slices.IndexFunc(steps, func(e map[string]any) bool { return e["providerId"] == "auth-otp-form" }))[0]
		}
		at := time.Now()
		steps[i]["requirement"] = requirement
		must(c.do(ctx, http.MethodPut, "authentication/flows/"+esc(appFlow)+"/executions", steps[i], nil))
		return at
	}
	changed("one way in", on, off, step(hasFactor, "REQUIRED"))
	set(on)
	changed("the code switched off", on, off, step("auth-otp-form", "DISABLED"))
	set(on)
	step("", "DISABLED")
	if got, err := c.LoginPolicy(ctx); err != nil || got != off {
		t.Fatalf("all of the second factor switched off: %+v, %v", got, err)
	}
	set(on)
	if got, err := c.LoginPolicy(ctx); err != nil || got != on {
		t.Fatalf("switched on again: %+v, %v", got, err)
	}
	// No rule for passwords at all, and back.
	gone := time.Now()
	must(c.do(ctx, http.MethodPut, "", map[string]string{"passwordPolicy": ""}, nil))
	changed("no rule for passwords", on, LoginPolicy{SecondFactorRequired: true}, gone)
	set(on)
	if got, err := c.LoginPolicy(ctx); err != nil || got != on {
		t.Fatalf("the rule is back: %+v, %v", got, err)
	}

	// An admin, joined and made as one.
	name := "past-" + strings.ToLower(rand.Text()[:6])
	made := name + "-new"
	t.Cleanup(func() { _ = c.RemoveUser(ctx, name); _ = c.RemoveUser(ctx, made) })
	u, err := c.CreateUser(ctx, User{Username: name, Name: "Past"}, "")
	must(err)
	if ch, err := c.AdminMade(ctx, u.UID); err != nil || ch != nil {
		t.Fatalf("no admin: %+v, %v", ch, err)
	}
	_, err = c.ChangeGroupMembers(ctx, cell.AdminGroup, []string{name}, nil)
	must(err)
	n, err := c.CreateUser(ctx, User{Username: made, Name: "Past New", Groups: []string{cell.AdminGroup}}, "")
	must(err)
	admins, err := c.Admins(ctx)
	must(err)
	for _, want := range []struct{ id, name, kind string }{{u.UID, name, AdminJoined}, {n.UID, made, AdminCreated}} {
		ch, err := c.AdminMade(ctx, want.id)
		must(err)
		if admins[want.name] != want.id || ch == nil || !ch.Key || ch.Kind != want.kind || ch.User != want.name || time.Since(ch.At) > time.Minute {
			t.Errorf("%s: %q, %+v", want.name, admins[want.name], ch)
		}
	}
	// What the platform does itself is still no news.
	news, err := c.AdminChanges(ctx, start)
	must(err)
	for _, ch := range news {
		if ch.User == name || ch.User == made {
			t.Errorf("the platform's own: %+v", ch)
		}
	}
	// Rights over the identity itself are, whoever gave them; and whoever
	// holds them changes the rules under their own name.
	rm, err := c.realmManagement(ctx)
	must(err)
	var rights []map[string]any
	for _, r := range []string{"manage-users", "manage-realm"} {
		var role map[string]any
		must(c.do(ctx, http.MethodGet, "clients/"+rm+"/roles/"+r, nil, &role))
		rights = append(rights, role)
	}
	must(c.do(ctx, http.MethodPost, "users/"+u.UID+"/role-mappings/clients/"+rm, rights, nil))
	news, err = c.AdminChanges(ctx, start)
	must(err)
	if !slices.ContainsFunc(news, func(ch AdminChange) bool { return ch.Key && ch.Kind == RightsGranted && ch.User == name }) {
		t.Errorf("rights given with the platform's key are no news: %+v", news)
	}
	set(off)
	must(c.setPassword(ctx, u.UID, "a long enough password", false))
	since := time.Now()
	r, err := http.NewRequestWithContext(ctx, http.MethodPut, base+"/admin/realms/"+Realm, strings.NewReader(`{"passwordPolicy":"length(9)"}`))
	must(err)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token(t, base, url.Values{"grant_type": {"password"}, "client_id": {"admin-cli"}, "username": {name}, "password": {"a long enough password"}}))
	resp, err := http.DefaultClient.Do(r)
	must(err)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("a person changes the rules: %s", resp.Status)
	}
	ch, err := c.PolicyChanged(ctx, off, LoginPolicy{PasswordMinLength: 9}, since)
	must(err)
	if ch == nil || ch.Key || ch.By != name {
		t.Fatalf("changed by a person: %+v", ch)
	}
}

// TestLiveUnstick: a client deleted in the moment its role is given to a group
// leaves the identity unable to read any group (Keycloak 26.8); the next read
// of ours mends it (E-1903). It runs as TestLive does.
func TestLiveUnstick(t *testing.T) {
	base := os.Getenv("KEYCLOAK_TEST_URL")
	if base == "" {
		t.Skip("KEYCLOAK_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{BaseURL: base, ClientSecret: os.Getenv("KEYCLOAK_TEST_SECRET"), HTTP: http.DefaultClient}
	group := "unstick-" + strings.ToLower(rand.Text()[:6])
	gid, err := c.create(ctx, "groups", map[string]any{"name": group})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.do(ctx, http.MethodDelete, "groups/"+gid, nil, nil) })
	const list = "groups?briefRepresentation=false&max=100000"
	stuck := func() bool {
		for range 5 {
			if _, err := c.send(ctx, http.MethodGet, list, nil, nil); err == nil {
				return false
			}
			time.Sleep(200 * time.Millisecond)
		}
		return true
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					_, _ = c.send(ctx, http.MethodGet, list, nil, nil)
				}
			}
		})
	}
	found := false
	for i := range 300 {
		slug := fmt.Sprintf("%s-%d", group, i)
		id, err := c.create(ctx, "clients", map[string]any{"clientId": slug, "enabled": true})
		if err != nil {
			t.Fatal(err)
		}
		var giving sync.WaitGroup
		giving.Go(func() {
			_, _ = c.send(ctx, http.MethodPost, "clients/"+id+"/roles", role{Name: "access"}, nil)
			var r role
			if _, err := c.send(ctx, http.MethodGet, "clients/"+id+"/roles/access", nil, &r); err == nil {
				_, _ = c.send(ctx, http.MethodPost, "groups/"+gid+"/role-mappings/clients/"+id, []role{r}, nil)
			}
		})
		time.Sleep(time.Duration(i*7%60) * time.Millisecond)
		_ = c.deleteGone(ctx, "clients/"+id)
		giving.Wait()
		if found = stuck(); found {
			t.Logf("no group can be read after %d clients", i+1)
			break
		}
	}
	close(done)
	wg.Wait()
	if !found {
		t.Skip("the identity did not get stuck: once it never does, unstick can go")
	}
	if _, err := c.groups(ctx); err != nil {
		t.Errorf("the groups after it: %v", err)
	}
	if stuck() {
		t.Error("the identity is still stuck")
	}
}
