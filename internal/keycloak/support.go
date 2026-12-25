package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Human support (E-392): the accounts of the people who give the cell
// support stay locked. An admin lets one in for a while and at a level; a
// mark on the account says how far and until when, written in the same
// write as the unlock, so no account is open without one.

// supportAttr holds a support account's grant as JSON while it is let in.
const supportAttr = "cell-support"

// SupportGrant is how far and until when a support account is let in.
type SupportGrant struct {
	Level  string    `json:"level"`
	Since  time.Time `json:"since"`
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
	By     string    `json:"by"`
}

// support is the account's grant; nil while it is locked or has none.
func (u kuser) support() *SupportGrant {
	v := u.Attributes[supportAttr]
	if len(v) == 0 || !u.Enabled {
		return nil
	}
	var g SupportGrant
	if json.Unmarshal([]byte(v[0]), &g) != nil {
		return nil
	}
	return &g
}

// GrantSupport lets a support account in with g: it opens the account and
// marks it in one write. A grant replaces the one before.
func (c *Client) GrantSupport(ctx context.Context, username string, g SupportGrant) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	raw, err := json.Marshal(g)
	if err != nil {
		return User{}, err
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		attrs, _ := rep["attributes"].(map[string]any)
		if attrs == nil {
			attrs = map[string]any{}
		}
		attrs[supportAttr] = []string{string(raw)}
		rep["attributes"], rep["enabled"] = attrs, true
	}); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}

// EndSupport locks a support account, takes its mark and ends its
// sessions, so its tokens stop working.
func (c *Client) EndSupport(ctx context.Context, username string) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		if attrs, _ := rep["attributes"].(map[string]any); attrs != nil {
			delete(attrs, supportAttr)
		}
		rep["enabled"] = false
	}); err != nil {
		return User{}, err
	}
	if err := c.signOut(ctx, u.ID, true); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}

// Support is the grant a support account holds now; nil when it is locked
// or let in by none.
func (c *Client) Support(ctx context.Context, username string) (*SupportGrant, error) {
	u, err := c.findUser(ctx, username)
	if err != nil || u == nil {
		return nil, err
	}
	return u.support(), nil
}

// The gate (E-392): a support account signs in only to the clients that
// carry the client scope supportScope, the console and the API. The
// realm's browser flow denies it everywhere else, also with a session it
// holds already, so a grant opens no app's data and no outside service.
const (
	supportRole  = "cell-support"
	supportScope = "cell-support-gate"
	browserFlow  = "cell-browser"
	// supportDeny is what the page says then (login.messages_en.properties).
	supportDeny = "cellSupportNoAccess"
)

// EnsureSupportGate sets up the gate for the members of group; clients
// are the ones they may sign in to. It changes only what is missing.
func (c *Client) EnsureSupportGate(ctx context.Context, group string, clients []string) error {
	// The realm role the flow's condition asks for, given to the group.
	if err := c.groupHolds(ctx, group, supportRole, "Support from outside: signs in only to the console and the API (E-392)"); err != nil {
		return err
	}

	// The client scope that marks the clients support may use.
	scopeID := ""
	for range 2 {
		var scopes []role
		if err := c.do(ctx, http.MethodGet, "client-scopes", nil, &scopes); err != nil {
			return err
		}
		if i := slices.IndexFunc(scopes, func(s role) bool { return s.Name == supportScope }); i >= 0 {
			scopeID = scopes[i].ID
			break
		}
		if _, err := c.create(ctx, "client-scopes", map[string]any{"name": supportScope, "protocol": "openid-connect",
			"attributes": map[string]string{"include.in.token.scope": "false", "display.on.consent.screen": "false"}}); err != nil {
			return err
		}
	}
	if scopeID == "" {
		return fmt.Errorf("keycloak: client scope %q is missing after its creation", supportScope)
	}
	for _, slug := range clients {
		id, err := c.clientID(ctx, slug)
		if err != nil {
			return err
		}
		if id == "" {
			return fmt.Errorf("client %q: %w", slug, ErrNotFound)
		}
		if err := c.do(ctx, http.MethodPut, "clients/"+id+"/default-client-scopes/"+scopeID, nil, nil); err != nil {
			return err
		}
	}

	// The browser flow's last step: a support account at a client
	// without the scope is denied. Restricted apps have flows of their own
	// and get the same step from EnsureAccess.
	return c.gateFlow(ctx, browserFlow)
}

// groupHolds makes the realm role name and gives it to group.
func (c *Client) groupHolds(ctx context.Context, group, name, says string) error {
	r, err := c.realmRole(ctx, name, says)
	if err != nil {
		return err
	}
	all, err := c.groups(ctx)
	if err != nil {
		return err
	}
	g, ok := byName(all, group)
	if !ok {
		return fmt.Errorf("group %q: %w", group, ErrNotFound)
	}
	var have []role
	if err := c.do(ctx, http.MethodGet, "groups/"+g.ID+"/role-mappings/realm", nil, &have); err != nil {
		return err
	}
	if slices.ContainsFunc(have, func(h role) bool { return h.Name == name }) {
		return nil
	}
	return c.do(ctx, http.MethodPost, "groups/"+g.ID+"/role-mappings/realm", []role{r}, nil)
}

// gateFlow adds the support gate to a top-level sign-in flow as its last
// step: a support account at a client without supportScope is denied.
func (c *Client) gateFlow(ctx context.Context, flow string) error {
	return c.gate(ctx, flow, "support gate", "Support from outside signs in only to the console and the API (E-392)", []gateStep{
		{"conditional-user-role", "", map[string]string{"condUserRole": supportRole, "negate": "false"}},
		{"conditional-client-scope", "", map[string]string{"client_scope": supportScope, "negate": "true"}},
		{"deny-access-authenticator", "", map[string]string{"denyErrorMessage": supportDeny}},
	})
}

// gateStep is one step of a gate: conditions, then what happens to whom all
// of them fit. as tells two steps of one provider apart.
type gateStep struct {
	provider, as string
	config       map[string]string
}

// gate adds a conditional step called name to a top-level sign-in flow.
func (c *Client) gate(ctx context.Context, flow, name, says string, steps []gateStep) error {
	sub := flow + " " + name
	gate, err := c.flowStep(ctx, flow, sub)
	if err != nil {
		return err
	}
	if gate == nil {
		if err := c.do(ctx, http.MethodPost, "authentication/flows/"+esc(flow)+"/executions/flow", map[string]string{
			"alias": sub, "type": "basic-flow", "provider": "registration-page-form", "description": says}, nil); err != nil {
			return err
		}
		if gate, err = c.flowStep(ctx, flow, sub); err != nil {
			return err
		}
		if gate == nil {
			return fmt.Errorf("keycloak: step %q of %q is missing after its creation", sub, flow)
		}
	}
	// The steps first: a gate without all its conditions would turn away
	// people it is not for.
	for _, s := range steps {
		if err := c.ensureStep(ctx, sub, s.provider, s.as, s.config); err != nil {
			return err
		}
	}
	return c.require(ctx, flow, gate, "CONDITIONAL")
}

// flowStep is the step of flow at its top level named name; nil if none.
func (c *Client) flowStep(ctx context.Context, flow, name string) (map[string]any, error) {
	var es []map[string]any
	if err := c.do(ctx, http.MethodGet, "authentication/flows/"+esc(flow)+"/executions", nil, &es); err != nil {
		return nil, err
	}
	for _, e := range es {
		if e["displayName"] == name && e["level"] == float64(0) {
			return e, nil
		}
	}
	return nil, nil
}

// flowProvider is the step of flow with the authenticator provider whose
// config is called alias, or that has none yet; nil if none.
func (c *Client) flowProvider(ctx context.Context, flow, provider, alias string) (map[string]any, error) {
	var es []map[string]any
	if err := c.do(ctx, http.MethodGet, "authentication/flows/"+esc(flow)+"/executions", nil, &es); err != nil {
		return nil, err
	}
	var bare map[string]any
	for _, e := range es {
		if e["providerId"] != provider {
			continue
		}
		if e["alias"] == alias {
			return e, nil
		}
		if cfg, _ := e["authenticationConfig"].(string); cfg == "" && bare == nil {
			bare = e
		}
	}
	return bare, nil
}

// require sets a step's requirement, unless it has it.
func (c *Client) require(ctx context.Context, flow string, step map[string]any, requirement string) error {
	if step["requirement"] == requirement {
		return nil
	}
	step["requirement"] = requirement
	return c.do(ctx, http.MethodPut, "authentication/flows/"+esc(flow)+"/executions", step, nil)
}
