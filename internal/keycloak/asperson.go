package keycloak

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// The platform acts in an app as a person (E-535): it exchanges the
// person's token (RFC 8693) for one meant for that app alone (behalf.go is
// for when they are not here). Its own client is the requester; the person's
// token names it in aud, which the API requires of every token anyway.

const (
	// AppsScope is the optional client scope of the platform's client that
	// adds the MCP gateway's client to aud, whose tokens apps take.
	// Optional, so the platform's own tokens never carry it.
	AppsScope = "cell-apps"
	// appAudience starts the name of the mapper of AppsScope that adds a
	// client.
	appAudience = "app "
)

// personMappers are the claims an app reads to know the person.
var personMappers = []map[string]any{
	mapper("username", "oidc-usermodel-property-mapper", map[string]string{"user.attribute": "username", "claim.name": "preferred_username",
		"jsonType.label": "String", "access.token.claim": "true", "introspection.token.claim": "true"}),
	mapper("email", "oidc-usermodel-property-mapper", map[string]string{"user.attribute": "email", "claim.name": "email",
		"jsonType.label": "String", "access.token.claim": "true", "introspection.token.claim": "true"}),
	mapper("full name", "oidc-full-name-mapper", map[string]string{"access.token.claim": "true", "introspection.token.claim": "true"}),
	groupsMapper,
}

// waiting ends the name of the client that stands for one tool of an app: the
// one that lists what waits for a person there.
const waiting = "/waiting"

// WaitingOf is whom a token is for that opens nothing of app but its tool that
// lists what waits (E-1214). The app's own client is not in it, so the app
// gets nothing for it at the identity: whoever took over an app that is asked
// every morning for everyone would else have everyone.
func WaitingOf(app string) string { return app + waiting }

// ActInApps lets the platform act as a person in each of apps, the ones with
// their own sign-in, and in nothing else, and ask those in waits what waits
// for people who are not here. An app takes tokens of one client
// alone, the MCP gateway's (E-445), so that client trades for all of them: at
// the gateway itself for other apps, and in the API for people, their
// assistants and the cell's agents (E-1203), after the platform's client made
// a token that is not for it one that is. A
// standard token exchange only narrows the audiences the requester's scopes
// add, so the gateway's client carries one audience mapper per app; the
// exchange asks for one app's, and the token names that app alone.
func (c *Client) ActInApps(ctx context.Context, apps, waits []string) error {
	asked := make([]string, len(waits))
	for i, app := range waits {
		asked[i] = WaitingOf(app)
	}
	if err := c.waitingClients(ctx, asked); err != nil {
		return err
	}
	gateway, err := c.clientID(ctx, GatewayClient)
	if err != nil {
		return err
	}
	if gateway == "" {
		return fmt.Errorf("client %q: %w", GatewayClient, ErrNotFound)
	}
	if err := c.audiences(ctx, "clients/"+gateway, gatewayAudience, slices.Concat(apps, asked)); err != nil {
		return err
	}
	if err := c.ensureClient(ctx, map[string]any{"clientId": PlatformClient,
		"attributes": map[string]string{exchangeAttr: "true"}}); err != nil {
		return err
	}
	sid, err := c.ensureScope(ctx, AppsScope, map[string]string{"include.in.token.scope": "true", "display.on.consent.screen": "false"})
	if err != nil {
		return err
	}
	if err := c.audiences(ctx, "client-scopes/"+sid, appAudience, []string{GatewayClient}); err != nil {
		return err
	}
	id, err := c.clientID(ctx, PlatformClient)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, "clients/"+id+"/optional-client-scopes/"+sid, nil, nil)
}

// waitingClients makes the clients called of, for WaitingOf, and removes the
// others. Nobody signs in with one and it has no secret: it is a name a token
// can be for.
func (c *Client) waitingClients(ctx context.Context, of []string) error {
	var have []struct {
		ID       string `json:"id"`
		ClientID string `json:"clientId"`
	}
	if err := c.do(ctx, http.MethodGet, "clients?search=true&clientId="+esc(waiting), nil, &have); err != nil {
		return err
	}
	missing := slices.Clone(of)
	for _, k := range have {
		if i := slices.Index(missing, k.ClientID); i >= 0 {
			missing = slices.Delete(missing, i, i+1)
		} else if strings.HasSuffix(k.ClientID, waiting) {
			if err := c.deleteGone(ctx, "clients/"+k.ID); err != nil {
				return err
			}
		}
	}
	for _, name := range missing {
		if _, err := c.create(ctx, "clients", map[string]any{"clientId": name, "enabled": true, "protocol": "openid-connect",
			"bearerOnly": true, "publicClient": false, "standardFlowEnabled": false, "implicitFlowEnabled": false,
			"directAccessGrantsEnabled": false, "serviceAccountsEnabled": false,
			"description": "What waits for a person in " + strings.TrimSuffix(name, waiting) + ", and nothing else of it"}); err != nil {
			return err
		}
	}
	return nil
}

// audiences gives the client or scope at base one audience mapper per client
// in of, its name after prefix, and drops the others it has.
func (c *Client) audiences(ctx context.Context, base, prefix string, of []string) error {
	var ms []map[string]any
	for _, a := range of {
		ms = append(ms, audienceMapper(prefix+a, a))
	}
	if err := c.ensureMappers(ctx, base, ms...); err != nil {
		return err
	}
	var existing []role
	if err := c.do(ctx, http.MethodGet, base+"/protocol-mappers/models", nil, &existing); err != nil {
		return err
	}
	for _, e := range existing {
		if name, ok := strings.CutPrefix(e.Name, prefix); ok && !slices.Contains(of, name) {
			if err := c.deleteGone(ctx, base+"/protocol-mappers/models/"+e.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
