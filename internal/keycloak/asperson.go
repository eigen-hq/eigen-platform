package keycloak

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// The platform acts in an app as a person (E-535): it exchanges the
// person's token (RFC 8693) for one meant for that app alone, and keeps a
// refresh token of their sign-in so an agent working for them later can do
// the same. Its own client is the requester; the person's token names it in
// aud, which the API requires of every token anyway.

const (
	// AppsScope is the optional client scope of the platform's client that
	// adds the MCP gateway's client to aud, whose tokens apps take.
	// Optional, so the platform's own tokens never carry it.
	AppsScope = "cell-apps"
	// refreshAttr lets a standard token exchange answer with a refresh
	// token bound to the person's session: it ends when they sign out.
	refreshAttr = "standard.token.exchange.enableRefreshRequestedTokenType"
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

// ActInApps lets the platform act as a person in each of apps, the ones with
// their own sign-in, and in nothing else. An app takes tokens of one client
// alone, the MCP gateway's (E-445), so that client trades for all of them: at
// the gateway itself for other apps, and in the API for people, their
// assistants and the cell's agents (E-1203), after the platform's client made
// a token that is not for it one that is. A
// standard token exchange only narrows the audiences the requester's scopes
// add, so the gateway's client carries one audience mapper per app; the
// exchange asks for one app's, and the token names that app alone.
func (c *Client) ActInApps(ctx context.Context, apps []string) error {
	gateway, err := c.clientID(ctx, GatewayClient)
	if err != nil {
		return err
	}
	if gateway == "" {
		return fmt.Errorf("client %q: %w", GatewayClient, ErrNotFound)
	}
	if err := c.audiences(ctx, "clients/"+gateway, gatewayAudience, apps); err != nil {
		return err
	}
	if err := c.ensureClient(ctx, map[string]any{"clientId": PlatformClient,
		"attributes": map[string]string{exchangeAttr: "true", refreshAttr: "SAME_SESSION"}}); err != nil {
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
