package keycloak

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Login clients and who may use them. Every app, the console, the mesh,
// the API and the MCP gateway is a client of the realm, known by its
// clientId (the app's name). An app open to some accounts only has a
// client role "access" for them and its own copy of the sign-in flow
// "cell-app", which turns away everyone without that role (E-207).

const (
	// accessRole is the client role an app open to some accounts gives them.
	accessRole = "access"
	// appFlow is the sign-in of an app open to some accounts; each such app
	// gets a copy named "cell-app <app>".
	appFlow = "cell-app"
)

// clientID returns the id of the client clientID; "" when there is none.
func (c *Client) clientID(ctx context.Context, clientID string) (string, error) {
	var cs []struct {
		ID       string `json:"id"`
		ClientID string `json:"clientId"`
	}
	if err := c.do(ctx, http.MethodGet, "clients?clientId="+esc(clientID), nil, &cs); err != nil {
		return "", err
	}
	for _, k := range cs {
		if k.ClientID == clientID {
			return k.ID, nil
		}
	}
	return "", nil
}

const (
	// exchangeAttr switches on standard token exchange (RFC 8693) for a
	// confidential client: it may exchange a token that names it in aud,
	// or one it holds, for one of the audiences its scopes add (E-445).
	exchangeAttr = "standard.token.exchange.enabled"
	// PlatformScope is the optional client scope of an app that calls the
	// platform API for the person signed in to it (E-445): requested in a
	// token exchange, it adds PlatformClient to aud. Optional, so the
	// app's own sign-ins never carry it.
	PlatformScope = "cell-platform-api"
	// AppToolsScope is the optional client scope of an app that uses other
	// apps' tools for the person signed in to it (E-529): requested in a
	// token exchange without an audience, it adds the MCP gateway to aud
	// and the person's groups as paths (GroupPathsClaim), and the token
	// keeps the person's app roles, which the gateway checks.
	AppToolsScope = "cell-app-tools"
	// GroupPathsClaim lists the person's groups as paths (/sales/inside),
	// so a grant for a department takes its teams in.
	GroupPathsClaim = "cell_groups"
	// gatewayAudience starts the name of each mapper on the gateway's
	// client that adds an app's client to its exchanged tokens.
	gatewayAudience = "app "
)

// mapper puts a claim into a client's tokens.
func mapper(name, kind string, config map[string]string) map[string]any {
	return map[string]any{"name": name, "protocol": "openid-connect", "protocolMapper": kind, "config": config}
}

// groupsMapper puts the account's group names into the tokens. multivalued
// says that they are a list: without it Keycloak writes it into the mapper
// while it makes a token, and tokens made at the same moment had one group as
// text or none at all (E-1250).
var groupsMapper = mapper("groups", "oidc-group-membership-mapper", map[string]string{
	"claim.name": "groups", "full.path": "false", "multivalued": "true",
	"access.token.claim": "true", "id.token.claim": "true", "userinfo.token.claim": "true", "introspection.token.claim": "true",
})

// audienceMapper adds aud to the access tokens. The API checks a token by
// introspection as PlatformClient, which Keycloak answers only for tokens
// meant for it.
func audienceMapper(name, aud string) map[string]any {
	return mapper(name, "oidc-audience-mapper", map[string]string{
		"included.client.audience": aud, "access.token.claim": "true", "introspection.token.claim": "true",
	})
}

// ensureClient creates or updates a client: rep holds what the platform
// sets, the rest of an existing client stays (its binding to a sign-in
// flow among it). Attributes merge; mappers are created or replaced by name.
func (c *Client) ensureClient(ctx context.Context, rep map[string]any, mappers ...map[string]any) error {
	clientID := rep["clientId"].(string)
	rep["enabled"], rep["protocol"] = true, "openid-connect"
	id, err := c.clientID(ctx, clientID)
	if err != nil {
		return err
	}
	if id == "" {
		if id, err = c.create(ctx, "clients", rep); err != nil {
			return err
		}
	} else {
		var have map[string]any
		if err := c.do(ctx, http.MethodGet, "clients/"+id, nil, &have); err != nil {
			return err
		}
		attrs, _ := have["attributes"].(map[string]any)
		if attrs == nil {
			attrs = map[string]any{}
		}
		for k, v := range rep["attributes"].(map[string]string) {
			attrs[k] = v
		}
		for k, v := range rep {
			have[k] = v
		}
		have["attributes"] = attrs
		delete(have, "protocolMappers")
		if err := c.do(ctx, http.MethodPut, "clients/"+id, have, nil); err != nil {
			return err
		}
	}
	return c.ensureMappers(ctx, "clients/"+id, mappers...)
}

// ensureMappers creates or replaces by name the mappers of a client or a
// client scope (base, clients/<id> or client-scopes/<id>). One that is as it
// should be stays untouched: every write empties what the identity remembers
// of the client.
func (c *Client) ensureMappers(ctx context.Context, base string, mappers ...map[string]any) error {
	var existing []claimMapper
	if err := c.do(ctx, http.MethodGet, base+"/protocol-mappers/models", nil, &existing); err != nil {
		return err
	}
	for _, m := range mappers {
		i := slices.IndexFunc(existing, func(e claimMapper) bool { return e.Name == m["name"] })
		if i < 0 {
			if _, err := c.create(ctx, base+"/protocol-mappers/models", m); err != nil {
				return err
			}
			continue
		}
		if config, _ := m["config"].(map[string]string); existing[i].Kind == m["protocolMapper"] && maps.Equal(existing[i].Config, config) {
			continue
		}
		m = maps.Clone(m)
		m["id"] = existing[i].ID
		if err := c.do(ctx, http.MethodPut, base+"/protocol-mappers/models/"+existing[i].ID, m, nil); err != nil {
			return err
		}
	}
	return nil
}

// OIDC is the login client of an app, the console or the mesh: confidential
// with a secret, or public (code with PKCE, no secret) for one that runs on
// the person's device.
type OIDC struct {
	// Slug is the clientId and the name EnsureAccess, LastUse and Delete
	// know the client by.
	Slug, Title, LaunchURL string
	// Origins are the addresses the client is reached at (an app's cell
	// address and its own domain): a sign-out may return to each. Empty:
	// LaunchURL.
	Origins      []string
	ClientSecret string
	RedirectURIs []string
	Public       bool
	// API: the platform API takes the client's tokens (the console).
	API bool
	// Audience: the client's tokens are meant for this client too, an
	// app's own client on people's devices (E-331) for its app.
	Audience string
	// Mailboxes: the client's tokens reach the mailboxes of the people
	// who have one (E-446).
	Mailboxes bool
	// BackchannelLogoutURL is where the identity posts a logout token when
	// a session of the client ends (E-428); empty: none. SessionRequired:
	// the token carries the session's sid.
	BackchannelLogoutURL       string
	BackchannelSessionRequired bool
	// PlatformAPI: the app calls the platform API for the person signed
	// in to it (E-445). Its client may exchange the person's token for one
	// of the platform, through the optional scope PlatformScope.
	PlatformAPI bool
	// AppTools is the MCP gateway's client when the app uses other apps'
	// tools for the person signed in to it (E-529): its client may
	// exchange the person's token for one of the gateway, through the
	// optional scope AppToolsScope. Empty: it does not.
	AppTools string
}

// EnsureOIDC creates or updates the login client of an app. Its issuer is
// the realm's.
func (c *Client) EnsureOIDC(ctx context.Context, o OIDC) error {
	attrs := map[string]string{}
	if o.Public {
		attrs["pkce.code.challenge.method"] = "S256"
	}
	if len(o.Origins) == 0 && o.LaunchURL != "" {
		o.Origins = []string{o.LaunchURL}
	}
	if len(o.Origins) > 0 {
		var after []string
		for _, u := range o.Origins {
			after = append(after, strings.TrimSuffix(u, "/")+"/*")
		}
		// Keycloak keeps several in one attribute, joined by "##".
		attrs["post.logout.redirect.uris"] = strings.Join(after, "##")
	}
	// Written always, empty when unset: attributes merge, so a dropped one
	// would stay.
	attrs["backchannel.logout.url"] = o.BackchannelLogoutURL
	attrs["backchannel.logout.session.required"] = strconv.FormatBool(o.BackchannelSessionRequired)
	attrs[exchangeAttr] = strconv.FormatBool((o.PlatformAPI || o.AppTools != "") && !o.Public)
	rep := map[string]any{
		"clientId": o.Slug, "name": o.Title, "rootUrl": o.LaunchURL, "baseUrl": o.LaunchURL,
		"publicClient": o.Public, "standardFlowEnabled": true, "directAccessGrantsEnabled": false,
		"implicitFlowEnabled": false, "serviceAccountsEnabled": false,
		// "+": a browser may call the identity from each redirect's origin,
		// so web origins follow the app's domain with its redirects.
		"redirectUris": nonNil(o.RedirectURIs), "webOrigins": []string{"+"}, "attributes": attrs,
	}
	if !o.Public {
		rep["secret"] = o.ClientSecret
	}
	if o.BackchannelLogoutURL != "" {
		// Keycloak skips the back channel of a client with front-channel
		// logout.
		rep["frontchannelLogout"] = false
	}
	mappers := []map[string]any{groupsMapper}
	if o.API {
		mappers = append(mappers, audienceMapper("platform audience", PlatformClient))
	}
	if o.Audience != "" {
		mappers = append(mappers, audienceMapper("app audience", o.Audience))
		// Its tokens live on people's devices: they carry none of the
		// person's roles (an admin's in the identity among them), as an
		// assistant's do not (RegisterAssistant).
		rep["fullScopeAllowed"] = false
	}
	if err := c.ensureClient(ctx, rep, mappers...); err != nil {
		return err
	}
	id, err := c.clientID(ctx, o.Slug)
	if err != nil {
		return err
	}
	if err := c.mailboxScope(ctx, id, o.Mailboxes); err != nil {
		return err
	}
	if err := c.optionalScope(ctx, o.Slug, PlatformScope, o.PlatformAPI && !o.Public, audienceMapper("platform audience", PlatformClient)); err != nil {
		return err
	}
	return c.optionalScope(ctx, o.Slug, AppToolsScope, o.AppTools != "" && !o.Public, appToolsMappers(o.AppTools)...)
}

// appToolsMappers are the claims of AppToolsScope, whose tokens gateway takes.
func appToolsMappers(gateway string) []map[string]any {
	return []map[string]any{audienceMapper("gateway audience", gateway),
		mapper("group paths", "oidc-group-membership-mapper", map[string]string{
			"claim.name": GroupPathsClaim, "full.path": "true", "multivalued": "true", "access.token.claim": "true", "introspection.token.claim": "true",
		})}
}

// optionalScope adds the optional scope name, made with mappers, to a
// client, or takes it away.
func (c *Client) optionalScope(ctx context.Context, slug, name string, on bool, mappers ...map[string]any) error {
	sid, err := c.scopeID(ctx, name)
	if err != nil || sid == "" && !on {
		return err
	}
	if sid == "" {
		if sid, err = c.create(ctx, "client-scopes", map[string]any{"name": name, "protocol": "openid-connect",
			"attributes": map[string]string{"include.in.token.scope": "true", "display.on.consent.screen": "false"}}); err != nil {
			return err
		}
	}
	if on {
		if err := c.ensureMappers(ctx, "client-scopes/"+sid, mappers...); err != nil {
			return err
		}
	}
	id, err := c.clientID(ctx, slug)
	if err != nil {
		return err
	}
	if on {
		return c.do(ctx, http.MethodPut, "clients/"+id+"/optional-client-scopes/"+sid, nil, nil)
	}
	var has []role
	if err := c.do(ctx, http.MethodGet, "clients/"+id+"/optional-client-scopes", nil, &has); err != nil {
		return err
	}
	if !slices.ContainsFunc(has, func(r role) bool { return r.ID == sid }) {
		return nil
	}
	return c.deleteGone(ctx, "clients/"+id+"/optional-client-scopes/"+sid)
}

// EnsureAPIClient registers a public client whose tokens the platform
// takes: an account signs in with username and password (agents, cellctl).
// A validity above zero sets how long its access tokens last.
func (c *Client) EnsureAPIClient(ctx context.Context, slug, title string, validity time.Duration) error {
	attrs := map[string]string{}
	if validity > 0 {
		attrs["access.token.lifespan"] = strconv.Itoa(int(validity.Seconds()))
	}
	rep := map[string]any{
		"clientId": slug, "name": title, "publicClient": true,
		"standardFlowEnabled": false, "directAccessGrantsEnabled": true,
		"implicitFlowEnabled": false, "serviceAccountsEnabled": false,
		"redirectUris": []string{}, "webOrigins": []string{}, "attributes": attrs,
	}
	return c.ensureClient(ctx, rep, groupsMapper, audienceMapper("platform audience", PlatformClient))
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// flowID returns the id of the top-level sign-in flow alias; "" for none.
func (c *Client) flowID(ctx context.Context, alias string) (string, error) {
	var fs []struct {
		ID    string `json:"id"`
		Alias string `json:"alias"`
	}
	if err := c.do(ctx, http.MethodGet, "authentication/flows", nil, &fs); err != nil {
		return "", err
	}
	for _, f := range fs {
		if f.Alias == alias {
			return f.ID, nil
		}
	}
	return "", nil
}

// role is a role (or a mapper) as the admin API returns it.
type role struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// claimMapper is what of a mapper tells whether it is as it should be.
type claimMapper struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Kind   string            `json:"protocolMapper"`
	Config map[string]string `json:"config"`
}

// execution is a step of a sign-in flow.
type execution struct {
	Alias  string `json:"alias"`
	Config string `json:"authenticationConfig"`
}

// EnsureAccess limits an app to members of the given groups (and the
// groups below them), or to its owner alone when owner is set (a personal
// app, E-189). No groups and no owner opens it to every account. New
// grants come before old ones go and before the binding of an opened app
// goes, so a failure halfway leaves the app restricted, never open. app is the
// app whose guests may sign in there too (LetIn), "" for a client of the
// platform.
func (c *Client) EnsureAccess(ctx context.Context, slug string, groups []string, owner, app string) error {
	id, err := c.clientID(ctx, slug)
	if err != nil {
		return err
	}
	if id == "" {
		return fmt.Errorf("client %q: %w", slug, ErrNotFound)
	}
	var rep map[string]any
	if err := c.do(ctx, http.MethodGet, "clients/"+id, nil, &rep); err != nil {
		return err
	}
	overrides, _ := rep["authenticationFlowBindingOverrides"].(map[string]any)
	if overrides == nil {
		overrides = map[string]any{}
	}
	flow := appFlow + " " + slug
	guests, err := c.guestRoleOf(ctx, app)
	if err != nil {
		return err
	}
	bind := func(fid string) error {
		if overrides["browser"] == fid {
			return nil
		}
		overrides["browser"] = fid
		rep["authenticationFlowBindingOverrides"] = overrides
		return c.do(ctx, http.MethodPut, "clients/"+id, rep, nil)
	}
	if len(groups) == 0 && owner == "" && guests != nil {
		// Open to everyone who works here, and to those let in by name.
		fid, err := c.ensureAppFlow(ctx, flow)
		if err != nil {
			return err
		}
		if err := c.guestFlow(ctx, flow, app); err != nil {
			return err
		}
		if err := c.gateFlow(ctx, flow); err != nil {
			return err
		}
		if err := c.asksFor(ctx, flow, everyoneRole); err != nil {
			return err
		}
		if err := bind(fid); err != nil {
			return err
		}
		return c.deleteGone(ctx, "clients/"+id+"/roles/"+accessRole)
	}
	if len(groups) == 0 && owner == "" {
		if b, _ := overrides["browser"].(string); b != "" {
			// Keycloak keeps a binding left out of the update; an empty one removes it.
			overrides["browser"] = ""
			rep["authenticationFlowBindingOverrides"] = overrides
			if err := c.do(ctx, http.MethodPut, "clients/"+id, rep, nil); err != nil {
				return err
			}
		}
		return c.open(ctx, id, flow)
	}

	// The role and who holds it.
	var r role
	if err := c.do(ctx, http.MethodGet, "clients/"+id+"/roles/"+accessRole, nil, &r); notFound(err) {
		if _, err := c.create(ctx, "clients/"+id+"/roles", map[string]string{"name": accessRole}); err != nil {
			return err
		}
		err = c.do(ctx, http.MethodGet, "clients/"+id+"/roles/"+accessRole, nil, &r)
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	want := map[string]bool{} // "groups/<id>" or "users/<id>"
	if owner != "" {
		// An owner whose account was removed holds nothing: nobody gets in, and
		// a change under way goes on to its end, so the app can go as well.
		u, err := c.findUser(ctx, owner)
		if err != nil {
			return err
		}
		if u != nil {
			want["users/"+u.ID] = true
		}
	} else {
		all, err := c.groups(ctx)
		if err != nil {
			return err
		}
		for _, name := range groups {
			g, ok := byName(all, name)
			if !ok {
				return fmt.Errorf("group %q: %w", name, ErrNotFound)
			}
			want["groups/"+g.ID] = true
		}
	}
	have := map[string]bool{}
	for _, kind := range []string{"groups", "users"} {
		var hs []struct {
			ID string `json:"id"`
		}
		if err := c.do(ctx, http.MethodGet, "clients/"+id+"/roles/"+accessRole+"/"+kind+"?max=100000", nil, &hs); err != nil {
			return err
		}
		for _, h := range hs {
			have[kind+"/"+h.ID] = true
		}
	}
	for k := range want {
		if !have[k] {
			if err := c.do(ctx, http.MethodPost, k+"/role-mappings/clients/"+id, []role{r}, nil); err != nil {
				return err
			}
		}
	}

	// Who was let in by name holds the role through theirs.
	if guests != nil && owner == "" {
		if err := c.do(ctx, http.MethodPost, "roles-by-id/"+guests.ID+"/composites", []role{r}, nil); err != nil {
			return err
		}
	}

	// The app's own sign-in: a copy of cell-app that asks for the role.
	fid, err := c.ensureAppFlow(ctx, flow)
	if err != nil {
		return err
	}
	if err := c.asksFor(ctx, flow, slug+"."+accessRole); err != nil {
		return err
	}
	// The role says it all: a guest may hold it through a group.
	if g, err := c.flowStep(ctx, flow, flow+" guest gate"); err != nil {
		return err
	} else if g != nil {
		if err := c.require(ctx, flow, g, "DISABLED"); err != nil {
			return err
		}
	}
	// Support from outside signs in to no app, also with a group that
	// may (E-392).
	if err := c.gateFlow(ctx, flow); err != nil {
		return err
	}
	if err := bind(fid); err != nil {
		return err
	}

	for k := range have {
		if !want[k] {
			if err := c.do(ctx, http.MethodDelete, k+"/role-mappings/clients/"+id, []role{r}, nil); err != nil && !notFound(err) {
				return err
			}
		}
	}
	return nil
}

// everyoneRole is held by every account: an app's flow that asks for it turns
// nobody away.
const everyoneRole = "default-roles-cell"

// ensureAppFlow makes an app's own sign-in, a copy of cell-app, and returns
// its id.
func (c *Client) ensureAppFlow(ctx context.Context, flow string) (string, error) {
	fid, err := c.flowID(ctx, flow)
	if err != nil || fid != "" {
		return fid, err
	}
	if err := c.do(ctx, http.MethodPost, "authentication/flows/"+appFlow+"/copy", map[string]string{"newName": flow}, nil); err != nil {
		return "", err
	}
	if fid, err = c.flowID(ctx, flow); err == nil && fid == "" {
		err = fmt.Errorf("keycloak: the copy %q of %q is missing", flow, appFlow)
	}
	return fid, err
}

// asksFor has an app's own sign-in turn away who lacks the role name.
func (c *Client) asksFor(ctx context.Context, flow, name string) error {
	var execs []execution
	if err := c.do(ctx, http.MethodGet, "authentication/flows/"+esc(flow)+"/executions", nil, &execs); err != nil {
		return err
	}
	// The copy names its configs "<flow> <template's config>".
	check := flow + " " + appFlow + " no access"
	i := slices.IndexFunc(execs, func(e execution) bool { return e.Alias == check })
	if i < 0 {
		return fmt.Errorf("keycloak: flow %q lacks its access check %q", flow, check)
	}
	return c.do(ctx, http.MethodPut, "authentication/config/"+execs[i].Config, map[string]any{
		"id": execs[i].Config, "alias": check, "config": map[string]string{"condUserRole": name, "negate": "true"},
	}, nil)
}

// ScopeAccess lets every assistant's tokens carry the access role of the
// app slug (E-430), which they hold no other way (no full scope): the
// role is mapped to the access scope all assistants' clients share.
func (c *Client) ScopeAccess(ctx context.Context, slug string) error {
	sid, err := c.scopeID(ctx, accessScope)
	if err != nil {
		return err
	}
	id, err := c.clientID(ctx, slug)
	if err != nil {
		return err
	}
	if sid == "" || id == "" {
		return fmt.Errorf("client scope %q and client %q: %w", accessScope, slug, ErrNotFound)
	}
	var r role
	if err := c.do(ctx, http.MethodGet, "clients/"+id+"/roles/"+accessRole, nil, &r); err != nil {
		return err
	}
	path := "client-scopes/" + sid + "/scope-mappings/clients/" + id
	var have []role
	if err := c.do(ctx, http.MethodGet, path, nil, &have); err != nil {
		return err
	}
	if slices.ContainsFunc(have, func(h role) bool { return h.Name == accessRole }) {
		return nil
	}
	return c.do(ctx, http.MethodPost, path, []role{r}, nil)
}

// open removes what restricted an unbound app: its flow copy and its role.
func (c *Client) open(ctx context.Context, id, flow string) error {
	fid, err := c.flowID(ctx, flow)
	if err != nil {
		return err
	}
	if fid != "" {
		if err := c.deleteGone(ctx, "authentication/flows/"+fid); err != nil {
			return err
		}
	}
	return c.deleteGone(ctx, "clients/"+id+"/roles/"+accessRole)
}

// Delete removes an app's client, its role and its flow copy.
func (c *Client) Delete(ctx context.Context, slug string) error {
	id, err := c.clientID(ctx, slug)
	if err != nil {
		return err
	}
	if id != "" {
		if err := c.deleteGone(ctx, "clients/"+id); err != nil {
			return err
		}
	}
	// A later app of the name is not theirs to open.
	if err := c.deleteGone(ctx, "roles/"+esc(GuestOf+slug)); err != nil {
		return err
	}
	fid, err := c.flowID(ctx, appFlow+" "+slug)
	if err != nil || fid == "" {
		return err
	}
	return c.deleteGone(ctx, "authentication/flows/"+fid)
}

// LastUse is when username last signed in to the app slug (its newest
// LOGIN event for the client); zero when never, or when the account or the
// client does not exist.
func (c *Client) LastUse(ctx context.Context, slug, username string) (time.Time, error) {
	u, err := c.findUser(ctx, username)
	if err != nil || u == nil {
		return time.Time{}, err
	}
	id, err := c.clientID(ctx, slug)
	if err != nil || id == "" {
		return time.Time{}, err
	}
	t, err := c.lastLogin(ctx, u.ID, slug)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

// CheckAccess tells whether a person may sign in to the app slug, as its
// sign-in checks it (E-144): the account is active, and the app is open to
// everyone or the account holds its access role, directly or through a
// group. Everyone is who works here: a guest has to be let in (E-939).
func (c *Client) CheckAccess(ctx context.Context, slug, username string) (bool, error) {
	if hiddenUser(username) {
		return false, nil
	}
	u, err := c.findUser(ctx, username)
	if err != nil || u == nil || !u.Enabled {
		return false, err // removed or locked: passes nothing
	}
	id, err := c.clientID(ctx, slug)
	if err != nil {
		return false, err
	}
	if id == "" {
		return false, fmt.Errorf("client %q: %w", slug, ErrNotFound)
	}
	if err := c.do(ctx, http.MethodGet, "clients/"+id+"/roles/"+accessRole, nil, &role{}); notFound(err) {
		var rs []role
		if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/role-mappings/realm/composite", nil, &rs); err != nil {
			return false, err
		}
		holds := func(name string) bool { return slices.ContainsFunc(rs, func(r role) bool { return r.Name == name }) }
		return !holds(guestRole) || holds(GuestOf+strings.TrimPrefix(slug, cell.SetupClient(""))), nil
	} else if err != nil {
		return false, err
	}
	var rs []role
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/role-mappings/clients/"+id+"/composite", nil, &rs); err != nil {
		return false, err
	}
	return slices.ContainsFunc(rs, func(r role) bool { return r.Name == accessRole }), nil
}
