package api

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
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
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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
	// ForPerson is a token of the person of account id for app alone, on the
	// platform's own word that it acts for them (E-1211). errNotThem says
	// that the identity does not take it: not for a locked account, nor for
	// one it was never told of (Identity.KnowPerson).
	ForPerson(ctx context.Context, id, app string) (string, error)
}

const exchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange"

func (t *Tokens) tokenURL() string { return strings.TrimSuffix(t.Introspect, "/introspect") }

// grant asks the identity's token endpoint as the platform's client, unless
// form names another.
func (t *Tokens) grant(ctx context.Context, form url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	if form.Get("client_id") == "" {
		req.SetBasicAuth(keycloak.PlatformClient, t.Secret)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %w", keycloak.ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tok struct {
		Access string `json:"access_token"`
		Error  string `json:"error_description"`
	}
	if json.Unmarshal(body, &tok) != nil || resp.StatusCode != http.StatusOK || tok.Access == "" {
		why := keycloak.ErrAway
		if resp.StatusCode/100 == 4 {
			why = errNotThem
		}
		return "", fmt.Errorf("%w (HTTP %d): %s", why, resp.StatusCode, strings.TrimSpace(tok.Error+" "+string(body[:min(len(body), 200)])))
	}
	return tok.Access, nil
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
		if token, err = t.grant(ctx, form); err != nil {
			return "", err
		}
	}
	return t.narrow(ctx, token, app)
}

// narrow trades a token the gateway's client may trade for one app's.
func (t *Tokens) narrow(ctx context.Context, token, app string) (string, error) {
	form := exchangeForm(token)
	form.Del("scope")
	form.Set("client_id", keycloak.GatewayClient)
	form.Set("client_secret", t.Gateway)
	form.Set("audience", app)
	return t.grant(ctx, form)
}

func (t *Tokens) ForPerson(ctx context.Context, id, app string) (string, error) {
	word, err := t.word(ctx, id)
	if err != nil {
		return "", err
	}
	wide, err := t.grant(ctx, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {word},
		"client_id": {keycloak.GatewayClient}, "client_secret": {t.Gateway}})
	if err != nil {
		return "", err
	}
	// Theirs, and for the platform: a link at the identity that names somebody
	// else ends here.
	var of struct{ Sub, Azp string }
	if claimsOf(wide, &of); of.Sub != id || of.Azp != keycloak.GatewayClient {
		return "", fmt.Errorf("the identity answered for %q to %q, not for %q to %q", of.Sub, of.Azp, id, keycloak.GatewayClient)
	}
	return t.narrow(ctx, wide, app)
}

// wordHolds is how long what the platform signed may be used, once.
const wordHolds = 30 * time.Second

// word is the platform's word, signed, that it acts for the person of account
// id (RFC 7523).
func (t *Tokens) word(ctx context.Context, id string) (string, error) {
	kid, key, err := t.Key(ctx)
	if err != nil {
		return "", err
	}
	now := time.Now()
	claims, err := json.Marshal(map[string]any{"iss": keycloak.BehalfIssuer, "sub": id, "aud": t.Issuer,
		"iat": now.Unix(), "exp": now.Add(wordHolds).Unix(), "jti": rand.Text()})
	if err != nil {
		return "", err
	}
	said := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","typ":"JWT","kid":"`+kid+`"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(said))
	r, v, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	v.FillBytes(sig[32:])
	return said + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// audienceOf is whom a token of the identity's is for, as it says itself: it
// decides the way to the next one, and the identity checks it there.
func audienceOf(token string) []string {
	var claims struct {
		Aud audience `json:"aud"`
	}
	claimsOf(token, &claims)
	return claims.Aud
}

// claimsOf reads what a token of the identity's says into claims, which stays
// empty for one that is none.
func claimsOf(token string, claims any) {
	if parts := strings.Split(token, "."); len(parts) == 3 {
		if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			_ = json.Unmarshal(raw, claims)
		}
	}
}

// whom is the person a call into an app is for.
type whom struct {
	ID, Username string
	// Groups are theirs, where the call may end in an app that nobody can
	// say if they open (meantFor); without them they count as someone who
	// works here and is in none.
	Groups []string
	// Token is their own token when they call themselves; empty for a call
	// they are not here for (E-1211).
	Token string
	// Asks: they are not here, and the platform only asks an app what waits
	// for them there, to tell nobody but them (E-1214). It takes no word of
	// theirs, and what it reaches the app with opens nothing else.
	Asks bool
	// Outside: they or an assistant of their own call, who also reach the
	// tools they connected outside the cell (E-1602).
	Outside bool
}

// personOf is the caller, or the person an agent's task works for.
func (s *Server) personOf(ctx context.Context, c *Caller) (whom, error) {
	if c.Role != RoleAgent {
		return whom{ID: c.ID, Username: c.Username, Groups: c.Groups, Token: c.Token, Outside: ownTools(c)}, nil
	}
	task := taskOf(ctx)
	return s.personFor(ctx, task.Name, task.Requester)
}

// ownTools tells whether c reaches the tools their person connected outside
// the cell: the person and their assistants, no app acting for them.
func ownTools(c *Caller) bool {
	return c.ID != "" && c.Role != RoleAgent && c.Via != ViaApp && c.Support == ""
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
	return whom{ID: u.UID, Username: u.Username, Groups: u.Groups}, nil
}

// mayNotOpen refuses work in an app its person cannot open. It names the app
// as they did: what somebody's own app is called, only they know.
func mayNotOpen(app *cellv1.App, p whom) error {
	return errorf(http.StatusForbidden, "%s may not open %s | So nothing works in it for them either. | Do they need it? Ask for access in their name, and those who run the IT approve or decline (createMyRequest)", p.Username, app.Name)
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
	// Nobody works as somebody who is not here without a word of theirs that
	// still holds, whichever way the app knows them (E-1211). An app without
	// a sign-in knows nobody.
	word := ""
	if p.Token == "" && signedIn(app) {
		if p.Asks {
			_, err = s.worksHere(ctx, app, p)
			word = "a look at what waits for them"
		} else {
			word, err = s.mayActFor(ctx, app, p)
		}
		if err != nil {
			return "", err
		}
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
			return onWord(madeKeyHow, word), nil
		}
		return onWord(p.Username+"'s own key", word), nil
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
			return onWord(adminKeyHow, word), nil
		}
		// Its API takes only its own keys, whatever its sign-in (E-610).
		return "", noOwnKey(app, p.Username)
	}
	if mode != "oidc" {
		return onWord("the cell's sign-in", word), nil
	}
	token, err := s.personToken(ctx, app, p)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return cmp.Or(word, p.Username+"'s sign-in"), nil
}

// onWord is how a call went and, for somebody who is not here, on what word.
func onWord(how, word string) string {
	if word == "" {
		return how
	}
	return fmt.Sprintf("%s, on %s", how, word)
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
	name := workingIn(ctx)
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

// personToken is a token of p meant for app alone, traded for their own or,
// when they are not here, had on their word (asPerson).
func (s *Server) personToken(ctx context.Context, app *cellv1.App, p whom) (token string, err error) {
	if s.Exchange == nil {
		return "", notHere(app, p.Username, "this platform exchanges no tokens")
	}
	if p.Token == "" {
		of := app.Name
		if p.Asks {
			of = keycloak.WaitingOf(of)
		}
		return s.onBehalf(ctx, app, p, of)
	}
	if token, err = s.Exchange.ForApp(ctx, p.Token, app.Name); err != nil {
		return "", upstream(http.StatusBadGateway, err, "%s could not be signed in to %s", p.Username, app.Name)
	}
	return token, nil
}

// refusedSignIn is the failure of an app that refused the person's token
// from the identity: it takes only keys it makes itself.
func refusedSignIn(app *cellv1.App, username string, status int, how string) *Error {
	if strings.HasPrefix(how, adminKeyHow) {
		return &Error{Status: http.StatusBadGateway, Code: "app-refused-key",
			Msg:    fmt.Sprintf("%s refused the key the cell made for its admin (%d)", titleOf(app), status),
			Detail: titleOf(app) + " takes that key at its start; it was removed in the app since, or the app has not started with it yet.",
			Next:   []Step{{Text: "Restart the app: its start puts the key back.", Operation: "restartApp"}}}
	}
	if strings.HasPrefix(how, madeKeyHow) {
		return &Error{Status: http.StatusBadGateway, Code: "app-refused-key",
			Msg:    fmt.Sprintf("%s refused a key it had just made for %s (%d)", titleOf(app), username, status),
			Detail: "The cell has the app make a new one when it refuses the old; it refused that one too.",
			Next:   []Step{{Text: "Read in the app's logs why it refuses the key.", Operation: "appLogs"}}}
	}
	if strings.HasPrefix(how, username+"'s own key") {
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
			{Text: "Or an admin has it done with the app's own commands.", Operation: "runAppCommand"}}}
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

// forgetAppKeys deletes the keys the person of account id gave for apps with a
// sign-in of their own (E-535): an app takes such a key also when the account
// is gone.
func (s *Server) forgetAppKeys(ctx context.Context, id string) error {
	sec, err := s.appKeys(ctx)
	if apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	gone := map[string]any{}
	for k := range sec.Data {
		if strings.HasSuffix(k, "."+id) {
			gone[k] = nil
		}
	}
	if len(gone) == 0 {
		return nil
	}
	patch, err := json.Marshal(map[string]any{"data": gone})
	if err != nil {
		return err
	}
	if err := s.Kube.Patch(ctx, sec, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return fmt.Errorf("secret %s: %w", cell.AppKeys, err)
	}
	return nil
}
