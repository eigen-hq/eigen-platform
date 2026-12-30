package keycloak

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-platform/internal/say"
)

// A person's own assistants (E-430). Every assistant that registers gets a
// public client of its own (code with PKCE, consent asked, no full scope),
// so a person agrees to each one by name and signs each one out alone, and
// no assistant passes on another's consent. Their tokens are for the MCP
// gateway through the client scope they share.

const (
	// AssistantPrefix starts the clientId of every assistant's client. App
	// names never start with "cell-", so no app's client looks like one.
	AssistantPrefix = "cell-assistant-"
	// AssistantTokenValidity is how long an assistant's access token lasts.
	// The gateway checks tokens offline (signature and expiry, no
	// revocation), so this bounds how long a removed access still works
	// (E-74).
	AssistantTokenValidity = 5 * time.Minute
	// assistantScope is the client scope every assistant's client carries:
	// the audiences and the person's groups.
	assistantScope = "cell-assistant"
	// accessScope carries the access roles of restricted apps (ScopeAccess),
	// apart from assistantScope: Keycloak applies a scope with role
	// mappings only to a person who holds one of its roles, so on one scope
	// everyone else would lose the audience too.
	accessScope = "cell-assistant-access"
	// assistantFlow is how somebody signs in to connect an assistant: as
	// everywhere, but with the password each time, also where the browser is
	// signed in (E-1142). An assistant works on in their name for long, and
	// whoever finds their computer open could connect one of their own.
	assistantFlow = "cell-assistant"
	// registeredAttr is when an assistant's client registered, in Unix
	// seconds: an unused one goes a day later (PruneAssistants).
	registeredAttr = "cell.registered"
)

// ErrRedirect is a registration whose redirect addresses the cell refuses.
var ErrRedirect = errors.New("redirect address refused")

// assistantClient checks an assistant's registration and returns the name
// its consent page shows and the redirect addresses its client keeps. Any
// client that registers by the standard (RFC 7591) gets in, with no list of
// known assistants (E-433). Its sign-in comes back to an address kept
// exactly, https or an app's own scheme (RFC 8252 7.1): the code goes only
// there, so the page names the assistant by that host (an app's scheme
// with it, as a browser too may claim one), never by the name it claims.
// Or it comes back to loopback, kept as any port and path of its host,
// which Keycloak matches (7.3): the code stays on the person's computer,
// and the page shows the name it gave, marked so.
func assistantClient(clientName string, redirects []string) (string, []string, error) {
	keep, hosts, local, err := redirectsOf(redirects)
	if err != nil {
		return "", nil, err
	}
	if len(hosts) > 0 {
		name := strings.Join(hosts, " and ")
		if local {
			name = say.Ours(name + " and this computer")
		}
		if len(name) <= 120 {
			return name, keep, nil
		}
		// The page would cut a longer name, and with it a host.
		return "", nil, fmt.Errorf("%w: the redirect_uris name too many hosts", ErrRedirect)
	}
	name := assistantName(clientName)
	if name == "" {
		name = "An assistant"
	}
	return say.Ours(name + " on this computer"), keep, nil
}

// redirectsOf checks an assistant's redirect addresses (E-433) and returns
// the ones its client keeps, the hosts its code may go to, and whether it
// also comes back to loopback.
func redirectsOf(redirects []string) (keep, hosts []string, local bool, err error) {
	if len(redirects) == 0 {
		return nil, nil, false, fmt.Errorf("%w: it names no redirect_uris", ErrRedirect)
	}
	for _, r := range redirects {
		u, err := url.Parse(r)
		switch {
		case err != nil || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.Host == "",
			// Keycloak reads a trailing "*" as any address that starts
			// so: "https://claude.ai*" would let the code go to
			// claude.ai.attacker.example, while the page says claude.ai.
			strings.ContainsRune(r, '*'):
		case strings.ContainsFunc(u.Host, func(r rune) bool { return r > unicode.MaxASCII }):
			// A host in other letters can look like a known one (a
			// Cyrillic "a" in claude.ai); its punycode form shows what it is.
			return nil, nil, false, fmt.Errorf("%w: %q: give the host in its ASCII (punycode) form", ErrRedirect, r)
		case u.Scheme == "https":
			hosts = append(hosts, u.Hostname())
			keep = append(keep, r)
			continue
		case u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"):
			keep = append(keep, "http://"+u.Hostname()+"/*")
			local = true
			continue
		case !slices.Contains([]string{"http", "file", "javascript", "data", "vbscript", "about", "blob"}, u.Scheme):
			// url.Parse lowercases the scheme; the browser's own schemes
			// are no app's.
			hosts = append(hosts, u.Scheme+"://"+u.Hostname())
			keep = append(keep, r)
			continue
		}
		return nil, nil, false, fmt.Errorf("%w: %q is neither an https address, an app's own scheme nor this computer (http://localhost or http://127.0.0.1)", ErrRedirect, r)
	}
	slices.Sort(keep)
	slices.Sort(hosts)
	return slices.Compact(keep), slices.Compact(hosts), local, nil
}

// assistantName is a name an assistant gives, as the consent page shows it:
// "${" would make Keycloak read it as a message key, and a format character
// (a right-to-left override, a zero-width one) could reverse or hide the host
// the page shows next to it.
func assistantName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '$' || r == '{' || r == '}' {
			return -1
		}
		return r
	}, name))
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	return name
}

// IsAssistant tells whether a client is a person's own assistant: one that
// registered (AssistantPrefix) or one known by its document (an https
// client ID, E-438). No other client of the cell has either.
func IsAssistant(clientID string) bool {
	return strings.HasPrefix(clientID, AssistantPrefix) || strings.HasPrefix(clientID, "https://")
}

// EnsureAssistants sets up what every assistant's client shares: the client
// scope whose tokens are for the gateway (audience) and the platform, with
// the person's groups, and the scope of the access roles ScopeAccess maps.
// The gateway's own client is their audience, and no one signs in with it:
// it only exchanges a person's token for one of the app a tool belongs to
// (E-445), so it is confidential with secret, and its tokens last as long
// as an assistant's. They name the person and their groups, as a sign-in to
// the app itself does: an app reads there who may do what (E-1070).
func (c *Client) EnsureAssistants(ctx context.Context, secret string) error {
	if err := c.ensureClient(ctx, map[string]any{
		"clientId": GatewayClient, "name": "MCP gateway", "publicClient": false, "secret": secret, "consentRequired": false,
		"standardFlowEnabled": false, "directAccessGrantsEnabled": false, "implicitFlowEnabled": false, "serviceAccountsEnabled": false,
		"fullScopeAllowed": false, "redirectUris": []string{}, "webOrigins": []string{},
		"attributes": map[string]string{exchangeAttr: "true", "access.token.lifespan": strconv.Itoa(int(AssistantTokenValidity.Seconds()))},
	}, personMappers...); err != nil {
		return err
	}
	sid, err := c.ensureScope(ctx, assistantScope, map[string]string{"include.in.token.scope": "false",
		"display.on.consent.screen": "true", "consent.screen.text": "${assistantScopeConsentText}"})
	if err != nil {
		return err
	}
	// The roles show on no consent page: the person agrees to them with
	// the scope above.
	if _, err := c.ensureScope(ctx, accessScope, map[string]string{"include.in.token.scope": "false", "display.on.consent.screen": "false"}); err != nil {
		return err
	}
	return c.ensureMappers(ctx, "client-scopes/"+sid, groupsMapper,
		audienceMapper("platform audience", PlatformClient), audienceMapper("gateway audience", GatewayClient))
}

// EnsureAssistantSignIn makes the sign-in to connect an assistant, and has
// every assistant there is use it. Like an app open to everyone who works here
// it turns away support and guests.
func (c *Client) EnsureAssistantSignIn(ctx context.Context) error {
	flow, err := c.ensureAppFlow(ctx, assistantFlow)
	if err != nil {
		return err
	}
	const standing = "auth-cookie"
	step, err := c.flowProvider(ctx, assistantFlow, standing, "")
	if err != nil {
		return err
	}
	if step == nil {
		return fmt.Errorf("keycloak: flow %q lacks its step %q", assistantFlow, standing)
	}
	if err := c.require(ctx, assistantFlow, step, "DISABLED"); err != nil {
		return err
	}
	if err := c.asksFor(ctx, assistantFlow, everyoneRole); err != nil {
		return err
	}
	if err := c.gateFlow(ctx, assistantFlow); err != nil {
		return err
	}
	if err := c.guestGate(ctx, assistantFlow); err != nil {
		return err
	}
	all, err := c.assistantClients(ctx)
	if err != nil {
		return err
	}
	for _, k := range all {
		if k.Flows["browser"] == flow {
			continue
		}
		if err := c.do(ctx, http.MethodPut, "clients/"+k.ID, map[string]any{"authenticationFlowBindingOverrides": map[string]string{"browser": flow}}, nil); err != nil && !notFound(err) {
			return err
		}
	}
	return nil
}

// EnsureCommand makes the login client of the command in the terminal: public,
// code with PKCE (RFC 8252). The code goes back to the person's own computer,
// whichever port is free there, or to codePage, which shows it to who works
// on a computer without a browser. It asks for the password each time, as an
// assistant's does: a program on their computer could otherwise get a sign-in
// of theirs from an open browser without them noticing. So it comes after
// EnsureAssistantSignIn, and until then there is none.
func (c *Client) EnsureCommand(ctx context.Context, codePage, signOuts string) error {
	flow, err := c.flowID(ctx, assistantFlow)
	if err != nil {
		return err
	}
	if flow == "" {
		return fmt.Errorf("sign-in flow %q: %w", assistantFlow, ErrNotFound)
	}
	return c.ensureClient(ctx, map[string]any{
		"clientId": CommandClient, "name": "Terminal", "publicClient": true, "standardFlowEnabled": true, "directAccessGrantsEnabled": false,
		"implicitFlowEnabled": false, "serviceAccountsEnabled": false, "fullScopeAllowed": false, "frontchannelLogout": false,
		"redirectUris": []string{"http://127.0.0.1/", codePage}, "webOrigins": []string{},
		"attributes":                         map[string]string{"pkce.code.challenge.method": "S256", "backchannel.logout.url": signOuts, "backchannel.logout.session.required": "true"},
		"authenticationFlowBindingOverrides": map[string]string{"browser": flow},
	}, groupsMapper, audienceMapper("platform audience", PlatformClient))
}

// ensureScope returns the id of the client scope name, which has attrs. One
// that has them already stays untouched, as ensureMappers has it.
func (c *Client) ensureScope(ctx context.Context, name string, attrs map[string]string) (string, error) {
	var scopes []struct {
		role
		Attributes map[string]string `json:"attributes"`
	}
	if err := c.do(ctx, http.MethodGet, "client-scopes", nil, &scopes); err != nil {
		return "", err
	}
	for _, s := range scopes {
		if s.Name != name {
			continue
		}
		for k, v := range attrs {
			if s.Attributes[k] != v {
				return s.ID, c.do(ctx, http.MethodPut, "client-scopes/"+s.ID, map[string]any{"name": name, "protocol": "openid-connect", "attributes": attrs}, nil)
			}
		}
		return s.ID, nil
	}
	return c.create(ctx, "client-scopes", map[string]any{"name": name, "protocol": "openid-connect", "attributes": attrs})
}

// scopeID returns the id of the client scope name; "" when there is none.
func (c *Client) scopeID(ctx context.Context, name string) (string, error) {
	var scopes []role
	if err := c.do(ctx, http.MethodGet, "client-scopes", nil, &scopes); err != nil {
		return "", err
	}
	if i := slices.IndexFunc(scopes, func(s role) bool { return s.Name == name }); i >= 0 {
		return scopes[i].ID, nil
	}
	return "", nil
}

// RegisterAssistant creates the client of an assistant that registers
// (RFC 7591) and returns its clientId and the name a person sees for it.
// Only the redirect addresses and the name come from the assistant; the
// rest is fixed. ErrRedirect: an address the cell refuses.
func (c *Client) RegisterAssistant(ctx context.Context, clientName string, redirects []string) (string, string, error) {
	name, keep, err := assistantClient(clientName, redirects)
	if err != nil {
		return "", "", err
	}
	clientID := AssistantPrefix + strings.ToLower(rand.Text())
	if err := c.createAssistant(ctx, clientID, name, keep, nil); err != nil {
		return "", "", err
	}
	return clientID, name, nil
}

// createAssistant makes an assistant's client: public, code with PKCE,
// the password and the consent asked, no full scope, five-minute tokens, and
// the two scopes all assistants share.
func (c *Client) createAssistant(ctx context.Context, clientID, name string, redirects []string, attrs map[string]string) error {
	var sids []string
	for _, s := range []string{assistantScope, accessScope} {
		sid, err := c.scopeID(ctx, s)
		if err != nil {
			return err
		}
		if sid == "" {
			return fmt.Errorf("client scope %q: %w", s, ErrNotFound)
		}
		sids = append(sids, sid)
	}
	flow, err := c.flowID(ctx, assistantFlow)
	if err == nil && flow == "" { // the cell starts: without it the cookie alone would do
		err = fmt.Errorf("sign-in flow %q: %w", assistantFlow, ErrNotFound)
	}
	if err != nil {
		return err
	}
	a := map[string]string{
		"pkce.code.challenge.method": "S256",
		"access.token.lifespan":      strconv.Itoa(int(AssistantTokenValidity.Seconds())),
		registeredAttr:               strconv.FormatInt(time.Now().Unix(), 10),
	}
	maps.Copy(a, attrs)
	id, err := c.create(ctx, "clients", map[string]any{
		"clientId": clientID, "name": name, "enabled": true, "protocol": "openid-connect", "publicClient": true,
		"standardFlowEnabled": true, "consentRequired": true, "directAccessGrantsEnabled": false,
		"implicitFlowEnabled": false, "serviceAccountsEnabled": false, "fullScopeAllowed": false,
		"redirectUris": redirects, "webOrigins": []string{"+"}, "attributes": a,
		"authenticationFlowBindingOverrides": map[string]string{"browser": flow},
	})
	if err != nil {
		return err
	}
	for _, sid := range sids {
		if err := c.do(ctx, http.MethodPut, "clients/"+id+"/default-client-scopes/"+sid, nil, nil); err != nil {
			return errors.Join(err, c.deleteGone(ctx, "clients/"+id))
		}
	}
	return nil
}

// assistantRep is an assistant's client as the admin API lists it.
type assistantRep struct {
	ID         string            `json:"id"`
	ClientID   string            `json:"clientId"`
	Name       string            `json:"name"`
	Attributes map[string]string `json:"attributes"`
	Flows      map[string]string `json:"authenticationFlowBindingOverrides"`
}

// assistantClients are the clients of all assistants.
func (c *Client) assistantClients(ctx context.Context) ([]assistantRep, error) {
	var cs []assistantRep
	for _, start := range []string{AssistantPrefix, "https://"} {
		var some []assistantRep
		if err := c.do(ctx, http.MethodGet, "clients?search=true&max=1000&clientId="+esc(start), nil, &some); err != nil {
			return nil, err
		}
		cs = append(cs, some...)
	}
	return slices.DeleteFunc(cs, func(k assistantRep) bool { return !IsAssistant(k.ClientID) }), nil
}

// Assistant is one of a person's assistants: a client they agreed to.
type Assistant struct {
	ID       string     `json:"id"`
	Name     string     `json:"name" said:"mixed"`
	Since    time.Time  `json:"since"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
}

// Assistants are the assistants a person agreed to, the newest first, with
// when each last renewed its access (its refresh token's last use).
func (c *Client) Assistants(ctx context.Context, username string) ([]Assistant, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return nil, err
	}
	of, err := c.AssistantsOf(ctx, []string{u.ID})
	if err != nil {
		return nil, err
	}
	return of[0], nil
}

// AssistantsOf are the Assistants of each of these accounts, by id. An
// assistant several people use is asked for once.
// ponytail: still one call per person; the identity lists no consents of
// everyone.
func (c *Client) AssistantsOf(ctx context.Context, ids []string) ([][]Assistant, error) {
	type consent struct {
		ClientID string `json:"clientId"`
		Created  int64  `json:"createdDate"`
	}
	consents, err := each(ctx, ids, func(ctx context.Context, id string) (cs []consent, err error) {
		// An account removed a moment ago has none.
		if err = c.do(ctx, http.MethodGet, "users/"+id+"/consents", nil, &cs); notFound(err) {
			err = nil
		}
		return slices.DeleteFunc(cs, func(k consent) bool { return !IsAssistant(k.ClientID) }), err
	})
	if err != nil {
		return nil, err
	}
	var names []string
	for _, k := range slices.Concat(consents...) {
		names = append(names, k.ClientID)
	}
	slices.Sort(names)
	names = slices.Compact(names)
	found, err := each(ctx, names, func(ctx context.Context, name string) (*assistantRep, error) {
		var cs []assistantRep
		if err := c.do(ctx, http.MethodGet, "clients?clientId="+esc(name), nil, &cs); err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(cs, func(x assistantRep) bool { return x.ClientID == name }); i >= 0 {
			return &cs[i], nil
		}
		return nil, nil // removed since
	})
	if err != nil {
		return nil, err
	}
	type use struct {
		who int
		k   consent
		rep *assistantRep
	}
	var uses []use
	for i, ks := range consents {
		for _, k := range ks {
			if n, _ := slices.BinarySearch(names, k.ClientID); found[n] != nil {
				uses = append(uses, use{i, k, found[n]})
			}
		}
	}
	as, err := each(ctx, uses, func(ctx context.Context, u use) (Assistant, error) {
		a := Assistant{ID: u.k.ClientID, Name: u.rep.Name, Since: time.UnixMilli(u.k.Created).UTC()}
		var offline []struct {
			LastAccess int64 `json:"lastAccess"`
		}
		err := c.do(ctx, http.MethodGet, "users/"+ids[u.who]+"/offline-sessions/"+u.rep.ID, nil, &offline)
		if notFound(err) {
			err = nil
		}
		for _, s := range offline {
			if t := time.UnixMilli(s.LastAccess).UTC(); a.LastUsed == nil || t.After(*a.LastUsed) {
				a.LastUsed = &t
			}
		}
		return a, err
	})
	if err != nil {
		return nil, err
	}
	out := make([][]Assistant, len(ids))
	for i := range out {
		out[i] = []Assistant{}
	}
	for i, u := range uses {
		out[u.who] = append(out[u.who], as[i])
	}
	for _, l := range out {
		slices.SortFunc(l, func(a, b Assistant) int { return b.Since.Compare(a.Since) })
	}
	return out, nil
}

// SignOutAssistant ends a person's sign-in with one assistant: Keycloak
// drops the consent, the offline tokens and the client's sessions, so it
// must ask again. The gateway checks tokens offline, so one already given
// out works until it expires (minutes).
func (c *Client) SignOutAssistant(ctx context.Context, username, clientID string) error {
	if !IsAssistant(clientID) {
		return fmt.Errorf("assistant %q: %w", clientID, ErrNotFound)
	}
	u, err := c.user(ctx, username)
	if err != nil {
		return err
	}
	return c.deleteGone(ctx, "users/"+u.ID+"/consents/"+esc(clientID))
}

// SignOutAssistants signs a person out of every assistant and returns how
// many there were.
func (c *Client) SignOutAssistants(ctx context.Context, username string) (int, error) {
	as, err := c.Assistants(ctx, username)
	if err != nil {
		return 0, err
	}
	for _, a := range as {
		if err := c.SignOutAssistant(ctx, username, a.ID); err != nil {
			return 0, err
		}
	}
	return len(as), nil
}

// PruneAssistants deletes the clients of assistants that registered before
// a time and have no sign-in left, and returns how many went. Registration
// is open to anyone, so this bounds what it leaves behind. The clients in keep
// stay: those of assistants in the cell, which go with their app. Signed out,
// their person signs them in again.
func (c *Client) PruneAssistants(ctx context.Context, before time.Time, keep []string) (int, error) {
	cs, err := c.assistantClients(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, k := range cs {
		at, err := strconv.ParseInt(k.Attributes[registeredAttr], 10, 64)
		if err != nil || !time.Unix(at, 0).Before(before) || slices.Contains(keep, k.ClientID) {
			continue
		}
		used := false
		for _, kind := range []string{"session-count", "offline-session-count"} {
			var count struct {
				Count int `json:"count"`
			}
			if err := c.do(ctx, http.MethodGet, "clients/"+k.ID+"/"+kind, nil, &count); err != nil {
				return n, err
			}
			used = used || count.Count > 0
		}
		if used {
			continue
		}
		if err := c.deleteGone(ctx, "clients/"+k.ID); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
