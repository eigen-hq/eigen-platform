package api

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Tokens checks bearer tokens with the identity by introspection (RFC
// 7662): it accepts only tokens it issued that are still valid, and answers
// with the account's current groups. The token must come from one of the
// platform's own clients (the API's and those of its first-party clients
// such as the console), so a token an app got for its users does not work
// here. A token of an assistant's own client (keycloak.IsAssistant, E-430,
// E-438) belongs to a person's own assistant (E-141): it works only for the
// operations the contract opens to assistants, never for an agent's account.
// Any other client with the platform among its audiences is an app's own
// that exchanged a person's token (E-445): the router lets it call only the
// operations the app's manifest names.
type Tokens struct {
	// Introspect is the identity's introspection endpoint; the platform's
	// client (keycloak.PlatformClient) asks it with Secret.
	Introspect string
	Secret     string
	// Gateway is the secret of the MCP gateway's client, whose tokens apps
	// take (E-1203).
	Gateway string
	// Issuer is how the identity names itself in its tokens, and Key what the
	// platform signs with that it acts for a person who is not here (E-1211).
	Issuer    string
	Key       func(context.Context) (id string, key *ecdsa.PrivateKey, err error)
	ClientIDs []string
	HTTP      *http.Client
	// Since is when session sid of the account with that id began, for a token
	// of client (keycloak.Client.SignedInSince), zero for one that is not open.
	Since func(ctx context.Context, id, client, sid string) (time.Time, error)
	// TTL of a checked token in the cache; what changes in the identity
	// itself takes this long, what the platform changes counts at once
	// (Server.caller).
	TTL time.Duration
	Now func() time.Time

	mu    sync.Mutex
	cache map[[32]byte]cachedCaller
	// ended is when the identity said that a sign-in ended, by session id.
	ended map[string]time.Time
	// words counts them: no call after one joins a check from before it.
	words int
	// forgot counts Forget: a check from before it is no longer kept.
	forgot int
	asking singleflight.Group
}

type cachedCaller struct {
	caller Caller
	// fresh is until when the check answers for the identity, stands until
	// when it does while the identity is away.
	fresh, stands time.Time
}

// standFor is how long the last check of a token stands while the identity
// is away (E-1056): long enough for its restart on a slow machine. A token
// never outlives its own end, five minutes for people and agents alike.
const standFor = 10 * time.Minute

// endsWithin is how long nothing is remembered of a sign-in after the word that
// it ended: the identity tells everyone first, which takes as long as the
// slowest app, and calls its tokens good until then. No token lives longer.
const endsWithin = 10 * time.Minute

// awayPatience is how long a call whose last check stands waits for an
// identity that hangs, and awayAgain when the next one asks it again.
const (
	awayPatience = 2 * time.Second
	awayAgain    = 10 * time.Second
)

// codeSignInAway: whoever calls could not be checked, so nothing of the call
// was done. The same call works in a moment; the console repeats it.
const codeSignInAway = "sign-in-away"

// signInAway answers a call the identity could not vouch for now. It is no
// 401: that would send someone who is signed in to the sign-in, away from
// what they write.
func signInAway(err error) *Error {
	e := errorf(http.StatusServiceUnavailable, "The sign-in does not answer right now | Mostly it restarts, which takes a minute or two. You stay signed in, and nothing is lost. | Try again in a minute. | raw: %v", err)
	e.Code, e.Retry = codeSignInAway, 5*time.Second
	return e
}

// anew marks a call that asks the identity about a token again, however
// short ago it answered.
type anew struct{}

func (t *Tokens) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// audience is a token's aud: one string or a list.
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*a = audience{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(a))
}

// errRefused: the identity takes the token no more.
var errRefused = errors.New("the identity does not accept it")

// endedToken is the error of such a token that was somebody's until now, so
// whoever holds it may read what became of that account (Server.signedOut).
type endedToken struct{ was Caller }

func (*endedToken) Error() string { return errRefused.Error() }

// Check returns the caller a token belongs to; an endedToken for one that was
// somebody's before. While the identity is away
// (keycloak.ErrAway) the last check of the token stands for a while, unless
// their access changed since (Server.caller) or the identity refused the token.
func (t *Tokens) Check(ctx context.Context, token string) (*Caller, error) {
	key := sha256.Sum256([]byte(token))
	now := t.now()
	t.mu.Lock()
	had, forgot, words, again := t.cache[key], t.forgot, t.words, ctx.Value(anew{}) != nil
	t.mu.Unlock()
	if again {
		had = cachedCaller{} // from before their access changed
	}
	if now.Before(had.fresh) {
		return &had.caller, nil
	}
	patient, enough := ctx, func() {}
	if now.Before(had.stands) {
		patient, enough = context.WithTimeout(ctx, awayPatience)
	}
	defer enough()
	caller, err := cell.Together(patient, &t.asking, fmt.Sprintf("%d %d %x %t", forgot, words, key, again), func(ctx context.Context) (Caller, error) { return t.ask(ctx, key, token, forgot) })
	if err == nil {
		return &caller, nil
	}
	if gone := patient.Err(); gone != nil && errors.Is(err, gone) {
		err = fmt.Errorf("%w: %w", keycloak.ErrAway, err)
	}
	if errors.Is(err, keycloak.ErrAway) {
		t.mu.Lock()
		defer t.mu.Unlock()
		if c := t.cache[key]; !again && now.Before(c.stands) {
			c.fresh = sooner(now.Add(awayAgain), c.stands)
			t.cache[key] = c
			return &c.caller, nil
		}
	}
	return nil, err
}

// Forget drops every check made so far: somebody's access may have changed
// unheard, so each token is checked anew before it counts again.
func (t *Tokens) Forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cache = nil
	t.forgot++
}

// Ended drops what is remembered of the sign-in with that session id, so the
// next call with a token of it asks the identity.
func (t *Tokens) Ended(sid string) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	maps.DeleteFunc(t.ended, func(_ string, at time.Time) bool { return now.Sub(at) > endsWithin })
	if t.ended == nil {
		t.ended = map[string]time.Time{}
	}
	t.ended[sid] = now
	t.words++
	for key, c := range t.cache {
		if c.caller.Session == sid {
			t.cache[key] = cachedCaller{caller: c.caller}
		}
	}
}

// ask has the identity check a token and keeps its answer, unless Forget came
// between.
func (t *Tokens) ask(ctx context.Context, key [32]byte, token string, forgot int) (Caller, error) {
	now := t.now()
	caller, exp, err := t.introspect(ctx, token)
	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		if had, seen := t.cache[key]; seen && !errors.Is(err, keycloak.ErrAway) {
			// It counts no more; whose it was stays known, however often they ask.
			if t.cache[key] = (cachedCaller{caller: had.caller}); errors.Is(err, errRefused) {
				err = &endedToken{was: had.caller}
			}
		}
		return Caller{}, err
	}
	caller.Checked = now
	if forgot != t.forgot {
		return caller, nil
	}
	if t.cache == nil || len(t.cache) > 10000 {
		t.cache = map[[32]byte]cachedCaller{} // ponytail: drop all instead of LRU; refill costs one introspection per token
	}
	if at, over := t.ended[caller.Session]; over && now.Sub(at) <= endsWithin {
		t.cache[key] = cachedCaller{caller: caller} // it counts this once: whose it was stays known
		return caller, nil
	}
	t.cache[key] = cachedCaller{caller: caller, fresh: sooner(now.Add(t.TTL), exp), stands: sooner(now.Add(standFor), exp)}
	return caller, nil
}

func sooner(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// introspect asks the identity whom a token belongs to and when it ends. Any
// answer that is none about the token is keycloak.ErrAway.
func (t *Tokens) introspect(ctx context.Context, token string) (Caller, time.Time, error) {
	refuse := func(format string, args ...any) (Caller, time.Time, error) {
		return Caller{}, time.Time{}, fmt.Errorf(format, args...)
	}
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Introspect, strings.NewReader(form.Encode()))
	if err != nil {
		return Caller{}, time.Time{}, err
	}
	req.SetBasicAuth(keycloak.PlatformClient, t.Secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return refuse("%w: %w", keycloak.ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return refuse("%w: introspection failed (HTTP %d)", keycloak.ErrAway, resp.StatusCode)
	}
	var info struct {
		Active   bool     `json:"active"`
		Type     string   `json:"typ"`
		Sub      string   `json:"sub"`
		Username string   `json:"preferred_username"`
		Groups   []string `json:"groups"`
		Client   string   `json:"azp"`
		Exp      int64    `json:"exp"`
		Aud      audience `json:"aud"`
		Scope    string   `json:"scope"`
		Locale   string   `json:"locale"`
		SignedIn int64    `json:"auth_time"`
		Issued   int64    `json:"iat"`
		Session  string   `json:"sid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return refuse("%w: introspection: %w", keycloak.ErrAway, err)
	}
	if !info.Active {
		return Caller{}, time.Time{}, errRefused
	}
	// Keycloak also calls ID and refresh tokens active; only an access token counts.
	if info.Type != "Bearer" {
		return refuse("a %q token is no access token", info.Type)
	}
	if info.Username == "" || info.Sub == "" {
		return refuse("token lacks preferred_username or sub")
	}
	// Keycloak introspects only tokens meant for the introspecting client;
	// checked here too, as an app's exchanged token rests on it (E-445).
	if !slices.Contains(info.Aud, keycloak.PlatformClient) {
		return refuse("token is not meant for %s", keycloak.PlatformClient)
	}
	var via, app, assistant string
	switch {
	case slices.Contains(t.ClientIDs, info.Client):
	case keycloak.IsAssistant(info.Client):
		via, assistant = ViaAssistant, info.Client
	case info.Client != "" && slices.Contains(strings.Fields(info.Scope), keycloak.PlatformScope):
		// An app's own client that exchanged a person's token with the
		// platform's scope; its own sign-ins never carry it.
		via, app = ViaApp, info.Client
	case info.Client != "":
		return refuse("token is from %q, which is neither the platform's client nor an assistant's, and was not exchanged with scope %s", info.Client, keycloak.PlatformScope)
	default:
		return refuse("token names no client (azp)")
	}
	if via != "" && slices.Contains(info.Groups, cell.AgentGroup) {
		return refuse("an agent's account calls the API with a token of its own, not through an assistant or an app")
	}
	caller := Caller{ID: info.Sub, Username: info.Username, Groups: info.Groups, Role: RoleOf(info.Groups), Via: via, App: app, Client: assistant, Language: cell.LanguageOf(info.Locale), Session: info.Session}
	if caller.Groups == nil {
		caller.Groups = []string{}
	}
	switch {
	case info.SignedIn > 0:
		caller.SignedIn = time.Unix(info.SignedIn, 0)
	case via == ViaAssistant || caller.Role == RoleAgent:
		// How long ago says nothing here (Caller.signedInFor).
	default:
		if caller.SignedIn, err = t.since(ctx, info.Sub, info.Client, info.Session, info.Issued); err != nil {
			return refuse("%w: when they signed in: %w", keycloak.ErrAway, err)
		}
	}
	return caller, time.Unix(info.Exp, 0), nil
}

// since is when somebody signed in whose token does not say it: one got with
// name and password, as cellctl does, has no auth_time, and neither has any
// it is renewed to (E-1495). Its session tells. A token without one cannot be
// renewed, so it is as old as the sign-in. It is never zero, which would mean
// that the time does not count.
func (t *Tokens) since(ctx context.Context, id, client, sid string, issued int64) (time.Time, error) {
	if sid == "" {
		return time.Unix(issued, 0), nil
	}
	at, err := t.Since(ctx, id, client, sid)
	if err != nil {
		return time.Time{}, err
	}
	if at.IsZero() {
		return time.Unix(0, 0), nil // nobody can tell: they sign in once more
	}
	return at, nil
}
