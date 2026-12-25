package keycloak

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// People from outside (E-939): a tax adviser, a freelancer, a customer. An
// account in the guests' group opens nothing by itself, not even what is open
// to everyone who works here: only the apps it was let in to by name, and
// those of a group it was put in. Two gates hold that at the sign-in. The
// realm's browser flow denies a guest at every client but the console's and
// the API's; an app that is open to everyone and has guests signs people in
// through a flow of its own, which asks a guest for the app's guest role. An
// app open to some groups asks everyone for its access role already, and its
// guest role holds that one.
const (
	guestRole = "cell-guest"
	// GuestOf starts the name of the realm role of an app's guests.
	GuestOf   = "guest-of-"
	guestDeny = "cellGuestNoAccess"
)

// EnsureGuestGate sets up the realm's gate for the members of group. It uses
// the client scope of EnsureSupportGate, which marks the clients that take
// people from outside, so it runs after it.
func (c *Client) EnsureGuestGate(ctx context.Context, group string) error {
	if err := c.groupHolds(ctx, group, guestRole, "From outside: opens only the apps they were let in to (E-939)"); err != nil {
		return err
	}
	return c.guestGate(ctx, browserFlow)
}

// guestGate has a sign-in flow turn a guest away at a client without
// supportScope.
func (c *Client) guestGate(ctx context.Context, flow string) error {
	return c.gate(ctx, flow, "guest gate", "People from outside open only the apps they were let in to (E-939)", []gateStep{
		{"conditional-user-role", "guest", map[string]string{"condUserRole": guestRole, "negate": "false"}},
		{"conditional-client-scope", "", map[string]string{"client_scope": supportScope, "negate": "true"}},
		{"deny-access-authenticator", "", map[string]string{"denyErrorMessage": guestDeny}},
	})
}

// guestFlow has the sign-in flow of an app that is open to everyone ask a
// guest for the app's guest role.
func (c *Client) guestFlow(ctx context.Context, flow, app string) error {
	return c.gate(ctx, flow, "guest gate", "People from outside need to be let in to this app (E-939)", []gateStep{
		{"conditional-user-role", "guest", map[string]string{"condUserRole": guestRole, "negate": "false"}},
		{"conditional-user-role", "not let in", map[string]string{"condUserRole": GuestOf + app, "negate": "true"}},
		{"deny-access-authenticator", "", map[string]string{"denyErrorMessage": guestDeny}},
	})
}

// guestRoleOf is the role of an app's guests; nil while it never had one.
func (c *Client) guestRoleOf(ctx context.Context, app string) (*role, error) {
	if app == "" {
		return nil, nil
	}
	var r role
	if err := c.do(ctx, http.MethodGet, "roles/"+esc(GuestOf+app), nil, &r); notFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &r, nil
}

// LetIn lets the guest username in to an app. clients are the clients people
// sign in to it with, none for an app that is still to come; groups are the
// ones it is open to. The way in comes last: a failure before it leaves the
// person outside.
func (c *Client) LetIn(ctx context.Context, app string, clients, groups []string, username string) error {
	u, err := c.person(ctx, username)
	if err != nil {
		return err
	}
	r, err := c.realmRole(ctx, GuestOf+app, "From outside and let in to "+app+" (E-939)")
	if err != nil {
		return err
	}
	some := false
	for _, id := range clients {
		if is, err := c.clientID(ctx, id); err != nil {
			return err
		} else if is == "" {
			continue // the app has no such client now
		}
		if err := c.EnsureAccess(ctx, id, groups, "", app); err != nil {
			return err
		}
		some = true
	}
	if !some && len(clients) > 0 {
		return fmt.Errorf("the sign-in of %q: %w", app, ErrNotFound)
	}
	return c.do(ctx, http.MethodPost, "users/"+u.ID+"/role-mappings/realm", []role{r}, nil)
}

// ShutOut takes an app from the guest username.
func (c *Client) ShutOut(ctx context.Context, app, username string) error {
	u, err := c.person(ctx, username)
	if err != nil {
		return err
	}
	r, err := c.guestRoleOf(ctx, app)
	if err != nil || r == nil {
		return err
	}
	if err := c.do(ctx, http.MethodDelete, "users/"+u.ID+"/role-mappings/realm", []role{*r}, nil); err != nil && !notFound(err) {
		return err
	}
	return nil
}

// GuestApps are the apps the guest username was let in to by name.
func (c *Client) GuestApps(ctx context.Context, username string) ([]string, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return nil, err
	}
	var rs []role
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/role-mappings/realm", nil, &rs); err != nil {
		return nil, err
	}
	out := []string{}
	for _, r := range rs {
		if app, ok := strings.CutPrefix(r.Name, GuestOf); ok {
			out = append(out, app)
		}
	}
	slices.Sort(out)
	return out, nil
}
