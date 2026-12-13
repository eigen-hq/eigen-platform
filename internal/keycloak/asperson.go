package keycloak

import (
	"context"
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
	// adds every app with its own sign-in to aud, and the claims apps read
	// to know the person. Requested in an exchange with the app as
	// audience, the token is meant for that app alone; optional, so the
	// platform's own tokens never carry it.
	AppsScope = "cell-apps"
	// refreshAttr lets a standard token exchange answer with a refresh
	// token bound to the person's session: it ends when they sign out.
	refreshAttr = "standard.token.exchange.enableRefreshRequestedTokenType"
	// appAudience starts the name of each mapper of AppsScope that adds an
	// app's client.
	appAudience = "app "
)

// personMappers are the claims an app reads to know the person: the
// platform's client asks for no profile of its own.
var personMappers = []map[string]any{
	mapper("username", "oidc-usermodel-property-mapper", map[string]string{"user.attribute": "username", "claim.name": "preferred_username",
		"jsonType.label": "String", "access.token.claim": "true", "introspection.token.claim": "true"}),
	mapper("email", "oidc-usermodel-property-mapper", map[string]string{"user.attribute": "email", "claim.name": "email",
		"jsonType.label": "String", "access.token.claim": "true", "introspection.token.claim": "true"}),
	mapper("full name", "oidc-full-name-mapper", map[string]string{"access.token.claim": "true", "introspection.token.claim": "true"}),
	groupsMapper,
}

// PlatformApps lets the platform's client exchange a person's token for
// one of each of apps (the apps with their own sign-in), and nothing else.
func (c *Client) PlatformApps(ctx context.Context, apps []string) error {
	if err := c.ensureClient(ctx, map[string]any{"clientId": PlatformClient,
		"attributes": map[string]string{exchangeAttr: "true", refreshAttr: "SAME_SESSION"}}); err != nil {
		return err
	}
	sid, err := c.ensureScope(ctx, AppsScope, map[string]string{"include.in.token.scope": "true", "display.on.consent.screen": "false"})
	if err != nil {
		return err
	}
	base := "client-scopes/" + sid
	ms := slices.Clone(personMappers)
	for _, a := range apps {
		ms = append(ms, audienceMapper(appAudience+a, a))
	}
	if err := c.ensureMappers(ctx, base, ms...); err != nil {
		return err
	}
	var existing []role
	if err := c.do(ctx, http.MethodGet, base+"/protocol-mappers/models", nil, &existing); err != nil {
		return err
	}
	for _, e := range existing {
		if app, ok := strings.CutPrefix(e.Name, appAudience); ok && !slices.Contains(apps, app) {
			if err := c.deleteGone(ctx, base+"/protocol-mappers/models/"+e.ID); err != nil {
				return err
			}
		}
	}
	id, err := c.clientID(ctx, PlatformClient)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, "clients/"+id+"/optional-client-scopes/"+sid, nil, nil)
}
