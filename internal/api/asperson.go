package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	gopath "path"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Agents and assistants act inside an app as the person they work for,
// with that person's rights there (E-535). The platform picks how the app
// knows the person, and no credential ever reaches a model:
//   - an app behind the cell's login proxy: the proxy's username header;
//   - an app with its own sign-in: the person's own key for it, if they gave
//     one, else a token of theirs from the identity meant for that app alone
//     (RFC 8693), which apps that check the identity's tokens take;
//   - an app with a login of its own that takes the key the platform made
//     for its admin (E-596): the person's own key, else that key for the
//     cell's admins; nothing for anyone else;
//   - an app without a login: nothing.

// Exchanger trades tokens at the identity as the platform's own client.
type Exchanger interface {
	// ForApp exchanges a person's access token for one meant for app alone.
	ForApp(ctx context.Context, token, app string) (string, error)
	// Keep exchanges a person's access token for a refresh token bound to
	// their session at the identity: it ends when they sign out.
	Keep(ctx context.Context, token string) (string, error)
	// Renew trades a refresh token for an access token and the next
	// refresh token.
	Renew(ctx context.Context, refresh string) (access, next string, err error)
	// Switch signs in as a person whose account a move made (E-960), with
	// the refresh token of the last time, or the password it gave them.
	Switch(ctx context.Context, secret, username, password, refresh string) (access, next string, err error)
}

const exchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange"

func (t *Tokens) tokenURL() string { return strings.TrimSuffix(t.Introspect, "/introspect") }

// grant asks the identity's token endpoint as the platform's client, unless
// form names another.
func (t *Tokens) grant(ctx context.Context, form url.Values) (access, refresh string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	if form.Get("client_id") == "" {
		req.SetBasicAuth(keycloak.PlatformClient, t.Secret)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", keycloak.ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tok struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Error   string `json:"error_description"`
	}
	if json.Unmarshal(body, &tok) != nil || resp.StatusCode != http.StatusOK || tok.Access == "" {
		why := keycloak.ErrAway
		if resp.StatusCode/100 == 4 {
			why = errNotThem
		}
		return "", "", fmt.Errorf("%w (HTTP %d): %s", why, resp.StatusCode, strings.TrimSpace(tok.Error+" "+string(body[:min(len(body), 200)])))
	}
	return tok.Access, tok.Refresh, nil
}

func exchangeForm(token string) url.Values {
	return url.Values{"grant_type": {exchangeGrant}, "subject_token": {token},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "scope": {keycloak.AppsScope}}
}

// ForApp has the MCP gateway's client trade the token: an app takes only
// tokens that client got for it (E-445), whoever acts in the app for the
// person (E-1203). It trades only a token meant for it, so one that is not is
// traded for such a one first.
func (t *Tokens) ForApp(ctx context.Context, token, app string) (string, error) {
	if !slices.Contains(audienceOf(token), keycloak.GatewayClient) {
		form := exchangeForm(token)
		form.Set("audience", keycloak.GatewayClient)
		var err error
		if token, _, err = t.grant(ctx, form); err != nil {
			return "", err
		}
	}
	form := exchangeForm(token)
	form.Del("scope")
	form.Set("client_id", keycloak.GatewayClient)
	form.Set("client_secret", t.Gateway)
	form.Set("audience", app)
	access, _, err := t.grant(ctx, form)
	return access, err
}

// audienceOf is whom a token of the identity's is for, as it says itself: it
// decides the way to the next one, and the identity checks it there.
func audienceOf(token string) []string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		Aud audience `json:"aud"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return nil
	}
	return claims.Aud
}

func (t *Tokens) Keep(ctx context.Context, token string) (string, error) {
	form := exchangeForm(token)
	form.Set("requested_token_type", "urn:ietf:params:oauth:token-type:refresh_token")
	_, refresh, err := t.grant(ctx, form)
	if err == nil && refresh == "" {
		err = errors.New("the identity gave no refresh token")
	}
	return refresh, err
}

func (t *Tokens) Renew(ctx context.Context, refresh string) (string, string, error) {
	return t.grant(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
}

func (t *Tokens) Switch(ctx context.Context, secret, username, password, refresh string) (string, string, error) {
	as := func(form url.Values) (string, string, error) {
		form.Set("client_id", keycloak.SwitchClient)
		form.Set("client_secret", secret)
		return t.grant(ctx, form)
	}
	if refresh != "" {
		if access, next, err := as(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); err == nil {
			return access, next, nil
		}
	}
	return as(url.Values{"grant_type": {"password"}, "username": {username}, "password": {password}, "scope": {"openid"}})
}

// SignIns is the Secret that keeps, per account id, a refresh token of
// the person's sign-in from the last time they gave the agents work, so an
// agent working for them acts in apps with their sign-in while it lasts
// (E-535). A Secret, like people's keys for apps (guardrail 8), which every
// API pod reads (E-620). The manifest ships it empty; the API fills it.
const SignIns = "cell-signins"

// signIn is the sign-in kept of account id, "" for none.
func (s *Server) signIn(ctx context.Context, id string) (string, error) {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: SignIns}, &sec); err != nil {
		return "", fmt.Errorf("the sign-ins kept for agents (secret %s): %w", SignIns, err)
	}
	return string(sec.Data[id]), nil
}

// setSignIn keeps refresh as account id's sign-in; "" drops it.
func (s *Server) setSignIn(ctx context.Context, id, refresh string) error {
	var v any
	if refresh != "" {
		v = base64.StdEncoding.EncodeToString([]byte(refresh))
	}
	patch, err := json.Marshal(map[string]any{"data": map[string]any{id: v}})
	if err != nil {
		return err
	}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: SignIns}}
	if err := s.Kube.Patch(ctx, sec, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return fmt.Errorf("the sign-ins kept for agents (secret %s): %w", SignIns, err)
	}
	return nil
}

// keepSignIn keeps the caller's sign-in for the agents that work for them:
// called where a person gives agents work (a task, a reply, an approval).
// It never fails the call: the agent hears of a missing sign-in when it
// needs one.
func (s *Server) keepSignIn(ctx context.Context, c *Caller) {
	if s.Exchange == nil || c == nil || c.Token == "" || c.ID == "" || c.Role == RoleAgent || c.Via == ViaApp {
		return
	}
	refresh, err := s.Exchange.Keep(ctx, c.Token)
	if err != nil {
		s.log().Warn("sign-in for agents not kept", "user", c.Username, "err", err)
		return
	}
	if err := s.setSignIn(ctx, c.ID, refresh); err != nil {
		s.log().Warn("sign-in for agents not kept", "user", c.Username, "err", err)
	}
}

// whom is the person a call into an app is for.
type whom struct {
	ID, Username string
	// Token is their own token when they call themselves; empty for an
	// agent's call, which uses their kept sign-in.
	Token string
}

// personOf is the caller, or the person an agent's task works for.
func (s *Server) personOf(ctx context.Context, c *Caller) (whom, error) {
	if c.Role != RoleAgent {
		return whom{ID: c.ID, Username: c.Username, Token: c.Token}, nil
	}
	task := taskOf(ctx)
	return s.personFor(ctx, task.Name, task.Requester)
}

// personFor is the person task works for, by its requester.
func (s *Server) personFor(ctx context.Context, task string, r cellv1.Requester) (whom, error) {
	if r.Kind != "Human" {
		return whom{}, errorf(http.StatusForbidden, "task %s was not opened by a person, so it works in no app for anyone", task)
	}
	// The account's name now: a renamed person keeps their login, and a
	// name given to someone else since is not theirs (E-234).
	u, err := s.requesterOf(ctx, r)
	if err != nil {
		return whom{}, err
	}
	if u == nil {
		return whom{}, errorf(http.StatusForbidden, "task %s works for %s, who has no active account", task, r.Name)
	}
	return whom{ID: u.UID, Username: u.Username}, nil
}

// mayNotOpen refuses work in an app its person cannot open. It names the app
// as they did: what somebody's own app is called, only they know.
func mayNotOpen(app *cellv1.App, p whom) error {
	return errorf(http.StatusForbidden, "%s may not open %s | So nothing works in it for them either. | Do they need it? Ask for access in their name, and those who run the IT say yes or no (createMyRequest).", p.Username, app.Name)
}

// asPerson sets on req what tells app the person p, for a call at path of
// the app. how says which way, for the record and the answer. A person
// must be able to open the app, and that path of it.
func (s *Server) asPerson(ctx context.Context, req *http.Request, app *cellv1.App, p whom, path string) (how string, err error) {
	ok, err := s.mayUse(ctx, p.Username, app)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", mayNotOpen(app, p)
	}
	if err := s.pathOpen(ctx, app, p, path); err != nil {
		return "", err
	}
	// An app with no login that only the company network reaches has
	// nobody to check who calls it but that network; the API, which anyone
	// signed in reaches from anywhere, must not stand in for it (E-528).
	// The same for an app its rules open by address alone (E-545).
	if app.Spec.ByWhere() {
		return "", &Error{Status: http.StatusForbidden, Code: "reach-network-only",
			Msg:      fmt.Sprintf("App %s opens only from certain places and has no sign-in, so nobody works in it through the platform", titleOf(app)),
			Detail:   "Without a sign-in the app cannot tell who calls it; where people are is its only gate, and a call through the platform would pass it from anywhere.",
			Evidence: "/v0/apps/" + app.Name + "/rules",
			Next: []Step{{Text: "Open the app from one of those places."}, {Text: "Or let people reach it only when signed in to the cell, so its groups apply.", Operation: "setReach"},
				{Text: "Or add a rule that lets them in after the cell's sign-in.", Operation: "setReachRules"}}}
	}
	// The login proxy's header: apps behind it trust it, others ignore it.
	req.Header.Set(cell.UserHeader, p.Username)
	mode := app.Spec.Access.Auth.Mode
	ownLogin := mode == "none" || mode == ""
	if ownLogin && app.Spec.Access.Auth.AdminKey == nil {
		return "no sign-in (the app has none)", nil
	}
	// Their own key wins: an app behind the proxy may ignore its header
	// and take only its own keys, as Memos does.
	key, err := s.appKey(ctx, app.Name, p.ID)
	if err != nil {
		return "", err
	}
	if key == nil || key.For != nil {
		if key, err = s.madeKey(ctx, app, p, key); err != nil {
			return "", err
		}
	}
	if key != nil {
		req.Header.Set("Authorization", appKeyHeader(key))
		if key.For != nil {
			return madeKeyHow, nil
		}
		return p.Username + "'s own key", nil
	}
	// Then the key the platform made for the app's admin, for those who
	// are its admins anyway (E-596).
	if app.Spec.Access.Auth.AdminKey != nil {
		header, err := s.adminKey(ctx, app, p)
		if err != nil {
			return "", err
		}
		if header != "" {
			req.Header.Set("Authorization", header)
			return adminKeyHow, nil
		}
		// Its API takes only its own keys, whatever its sign-in (E-610).
		return "", noOwnKey(app, p.Username)
	}
	if mode != "oidc" {
		return "the cell's sign-in", nil
	}
	token, err := s.personToken(ctx, app, p)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return p.Username + "'s sign-in", nil
}

// pathOpen refuses a call at path of app that the app's rules keep from p
// (E-545): the platform reaches the app past its ingress, which enforces
// them for everyone else.
func (s *Server) pathOpen(ctx context.Context, app *cellv1.App, p whom, path string) error {
	if len(app.Spec.Rules) == 0 {
		return nil
	}
	path = gopath.Clean("/" + path)
	groups, err := s.personGroups(ctx, p.Username)
	if err != nil {
		return err
	}
	d := app.Spec.ByWho(p.Username, groups, path)
	if d.Allow {
		return nil
	}
	return &Error{Status: http.StatusForbidden, Code: "reach-rule",
		Msg:      fmt.Sprintf("%s's rules keep %s from %s, so nobody works there for them", titleOf(app), p.Username, path),
		Detail:   "The platform keeps to the rules the app's address keeps: " + d.Why + ".",
		Evidence: "/v0/apps/" + app.Name + "/rules",
		Next: []Step{{Text: "Check who the rules let in there.", Operation: "checkReach"},
			{Text: "Or ask an admin to change the rules.", Operation: "setReachRules"}}}
}

// readsAs marks private the task an agent works in, or whose plan a person
// approves, before an app answers it as the person (E-236): what comes back
// is theirs to see, and from then on only they reply to it. An app without
// a sign-in answers everyone the same.
func (s *Server) readsAs(ctx context.Context, app *cellv1.App) error {
	name := taskOf(ctx).Name
	if name == "" {
		name, _ = ctx.Value(proposalTaskKey{}).(string)
	}
	if name == "" || !signedIn(app) {
		return nil
	}
	return s.taint(ctx, name)
}

// signedIn tells an app that checks who calls: one with a login of the
// cell's, or of its own that takes the keys the platform holds (E-596).
func signedIn(app *cellv1.App) bool {
	return app.Spec.Access.Auth.Mode == "oidc" || app.Spec.Access.Auth.Mode == "proxy" || app.Spec.Access.Auth.AdminKey != nil
}

// adminKeyHow is how a call went with the key of the app's admin.
const adminKeyHow = "the key of the app's admin"

// adminKey is the Authorization header with the key the platform made for
// app's admin (E-596), for p when p is the app's admin anyway: an admin of
// the cell, or the owner of a person's own app. "" for anyone else.
func (s *Server) adminKey(ctx context.Context, app *cellv1.App, p whom) (string, error) {
	if app.Spec.Owner != "" {
		if p.Username != app.Spec.Owner {
			return "", nil
		}
	} else {
		groups, err := s.personGroups(ctx, p.Username)
		if err != nil {
			return "", err
		}
		if !slices.Contains(groups, cell.AdminGroup) {
			return "", nil
		}
	}
	var sec corev1.Secret
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "app-" + app.Name, Name: cell.AppAdminKeySecret}, &sec)
	if apierrors.IsNotFound(err) || err == nil && len(sec.Data[cell.AppAdminKey]) == 0 {
		return "", &Error{Status: http.StatusConflict, Code: "no-admin-key",
			Msg:    fmt.Sprintf("%s's admin key is not made yet", titleOf(app)),
			Detail: "The cell makes it while it installs the app.",
			Next:   []Step{{Text: "Try again once the app is installed.", Operation: "getApp"}}}
	}
	if err != nil {
		return "", fmt.Errorf("key of %s's admin: %w", app.Name, err)
	}
	return app.Spec.Access.Auth.AdminKey.Scheme + " " + string(sec.Data[cell.AppAdminKey]), nil
}

// errNotThem: the identity takes this sign-in no more, or never did.
var errNotThem = errors.New("identity refused")

// codeNoSignIn: nothing of the person opens the app for the platform.
const codeNoSignIn = "no-sign-in"

// noOwnKey is the failure of a call into an app whose API takes only keys it
// makes itself for someone who is not its admin and gave no key of theirs.
func noOwnKey(app *cellv1.App, username string) *Error {
	return &Error{Status: http.StatusConflict, Code: codeNoSignIn,
		Msg:    fmt.Sprintf("No key of %s for %s", username, titleOf(app)),
		Detail: fmt.Sprintf("%s takes only keys it makes itself. The cell's key for it serves the cell's admins alone.", titleOf(app)),
		Next: []Step{{Text: username + " makes a key in " + titleOf(app) + "'s own settings and gives it to the platform once; agents then work there as them.", Operation: "setMyAppKey"},
			{Text: "Or an admin of the cell asks for it."}}}
}

// personToken is a token of p meant for app alone: from their own token,
// or from the sign-in kept for agents.
func (s *Server) personToken(ctx context.Context, app *cellv1.App, p whom) (string, error) {
	if s.Exchange == nil {
		return "", noSignIn(app, p.Username, "this platform exchanges no tokens")
	}
	subject := p.Token
	if subject == "" {
		refresh, err := s.signIn(ctx, p.ID)
		if err != nil {
			return "", err
		}
		if refresh == "" {
			return "", noSignIn(app, p.Username, "the platform holds none of "+p.Username+"'s now: it keeps one from their last word to a task while they stay signed in, and they gave none yet")
		}
		access, next, err := s.Exchange.Renew(ctx, refresh)
		if errors.Is(err, keycloak.ErrAway) {
			return "", err // it says nothing about the sign-in, which stays
		}
		if err != nil {
			if err := s.setSignIn(ctx, p.ID, ""); err != nil {
				s.log().Warn("an ended sign-in is not dropped", "user", p.Username, "err", err)
			}
			return "", noSignIn(app, p.Username, p.Username+"'s sign-in at the cell has ended (signed out, or 12 hours without use)")
		}
		if next != "" {
			if err := s.setSignIn(ctx, p.ID, next); err != nil {
				s.log().Warn("a renewed sign-in is not kept", "user", p.Username, "err", err)
			}
		}
		subject = access
	}
	token, err := s.Exchange.ForApp(ctx, subject, app.Name)
	if err != nil {
		return "", upstream(http.StatusBadGateway, err, "%s could not be signed in to %s", p.Username, app.Name)
	}
	return token, nil
}

// noSignIn is the failure of an agent that holds no sign-in of the person.
func noSignIn(app *cellv1.App, username, why string) *Error {
	return &Error{Status: http.StatusConflict, Code: codeNoSignIn,
		Msg:    fmt.Sprintf("No sign-in of %s to act with in %s", username, titleOf(app)),
		Detail: fmt.Sprintf("%s has its own sign-in, so it sees a person only through a token or key of theirs, and %s.", titleOf(app), why),
		Next: []Step{{Text: "Ask " + username + " to reply to this task: their reply brings their sign-in back for the agents."},
			{Text: username + " gives the platform a key of theirs for " + titleOf(app) + " once; agents then always work there as them.", Operation: "setMyAppKey"}}}
}

// refusedSignIn is the failure of an app that refused the person's token
// from the identity: it takes only keys it makes itself.
func refusedSignIn(app *cellv1.App, username string, status int, how string) *Error {
	if how == adminKeyHow {
		return &Error{Status: http.StatusBadGateway, Code: "app-refused-key",
			Msg:    fmt.Sprintf("%s refused the key the cell made for its admin (%d)", titleOf(app), status),
			Detail: titleOf(app) + " takes that key at its start; it was removed in the app since, or the app has not started with it yet.",
			Next:   []Step{{Text: "Restart the app: its start puts the key back.", Operation: "restartApp"}}}
	}
	if how == madeKeyHow {
		return &Error{Status: http.StatusBadGateway, Code: "app-refused-key",
			Msg:    fmt.Sprintf("%s refused a key it had just made for %s (%d)", titleOf(app), username, status),
			Detail: "The cell has the app make a new one when it refuses the old; it refused that one too.",
			Next:   []Step{{Text: "Read in the app's logs why it refuses the key.", Operation: "appLogs"}}}
	}
	if strings.HasSuffix(how, "own key") {
		return &Error{Status: http.StatusBadGateway, Code: "app-refused-key",
			Msg:    fmt.Sprintf("%s refused %s's key (%d)", titleOf(app), username, status),
			Detail: "The key " + username + " gave for it no longer works there, or lacks the right for this.",
			Next:   []Step{{Text: username + " makes a new key in " + titleOf(app) + " with the rights the job needs and gives it again.", Operation: "setMyAppKey"}}}
	}
	return &Error{Status: http.StatusBadGateway, Code: "app-refused-sign-in",
		Msg: fmt.Sprintf("%s does not take the cell's sign-in as %s (%d)", titleOf(app), username, status),
		Detail: titleOf(app) + " checks only keys it makes itself, not the cell's sign-in. Many apps make them in their settings: " +
			"API tokens, access tokens or app passwords.",
		Next: []Step{{Text: username + " makes a key in " + titleOf(app) + "'s own settings and gives it to the platform once; agents then work there as them.", Operation: "setMyAppKey"},
			{Text: "Or do the job with the app's CLI as an admin (readAppHelp, runAppCommand)."}}}
}

// appKeyHeader is the Authorization header with a person's key for an app.
func appKeyHeader(k *cell.AppKey) string {
	if k.Scheme == "Basic" {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(k.Key))
	}
	return k.Scheme + " " + k.Key
}

func (s *Server) appKeys(ctx context.Context) (*corev1.Secret, error) {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.AppKeys}, &sec); err != nil {
		return nil, fmt.Errorf("people's keys for apps (secret %s): %w", cell.AppKeys, err)
	}
	return &sec, nil
}

// appKey is p's key for app; nil when they gave none.
func (s *Server) appKey(ctx context.Context, app, id string) (*cell.AppKey, error) {
	if id == "" {
		return nil, nil
	}
	sec, err := s.appKeys(ctx)
	if apierrors.IsNotFound(err) {
		return nil, nil // a cell from before the keys keeps none
	}
	if err != nil {
		return nil, err
	}
	raw, ok := sec.Data[cell.AppKeyName(app, id)]
	if !ok {
		return nil, nil
	}
	var k cell.AppKey
	if err := json.Unmarshal(raw, &k); err != nil {
		return nil, fmt.Errorf("key of %s for %s: %w", id, app, err)
	}
	return &k, nil
}

// forgetSignIns deletes what lets anyone act as the person of account id in
// the cell's apps: the sign-in kept for agents (E-535) and the keys they gave
// for apps with a sign-in of their own. An app takes such a key also when the
// account is gone.
func (s *Server) forgetSignIns(ctx context.Context, id string) error {
	for name, theirs := range map[string]func(string) bool{
		SignIns:      func(k string) bool { return k == id },
		cell.AppKeys: func(k string) bool { return strings.HasSuffix(k, "."+id) },
	} {
		var sec corev1.Secret
		if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &sec); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return fmt.Errorf("secret %s: %w", name, err)
		}
		gone := map[string]any{}
		for k := range sec.Data {
			if theirs(k) {
				gone[k] = nil
			}
		}
		if len(gone) == 0 {
			continue
		}
		patch, err := json.Marshal(map[string]any{"data": gone})
		if err != nil {
			return err
		}
		if err := s.Kube.Patch(ctx, &sec, client.RawPatch(types.MergePatchType, patch)); err != nil {
			return fmt.Errorf("secret %s: %w", name, err)
		}
	}
	return nil
}
