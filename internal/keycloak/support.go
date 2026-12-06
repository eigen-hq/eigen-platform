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

// SupportAccounts are the members of group with their grants; their
// Groups name only group.
func (c *Client) SupportAccounts(ctx context.Context, group string) ([]User, error) {
	all, err := c.groups(ctx)
	if err != nil {
		return nil, err
	}
	g, ok := byName(all, group)
	if !ok {
		return []User{}, nil
	}
	var ms []kuser
	if err := c.do(ctx, http.MethodGet, "groups/"+g.ID+"/members?briefRepresentation=false&max=100000", nil, &ms); err != nil {
		return nil, err
	}
	out := []User{}
	for _, m := range ms {
		if !hiddenUser(m.Username) {
			out = append(out, m.view([]string{group}, false, nil))
		}
	}
	return out, nil
}

// The gate (E-392): a support account signs in only to the clients that
// carry the client scope supportScope, the console and the API. The
// realm's browser flow denies it everywhere else, also with a session it
// holds already, so a grant opens no app's data and no outside service.
const (
	supportRole  = "cell-support"
	supportScope = "cell-support-gate"
	browserFlow  = "cell-browser"
)

// EnsureSupportGate sets up the gate for the members of group; clients
// are the ones they may sign in to. It changes only what is missing.
func (c *Client) EnsureSupportGate(ctx context.Context, group string, clients []string) error {
	// The realm role the flow's condition asks for, given to the group.
	var r role
	err := c.do(ctx, http.MethodGet, "roles/"+supportRole, nil, &r)
	if notFound(err) {
		if _, err = c.create(ctx, "roles", map[string]string{"name": supportRole, "description": "Support from outside: signs in only to the console and the API (E-392)"}); err == nil {
			err = c.do(ctx, http.MethodGet, "roles/"+supportRole, nil, &r)
		}
	}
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
	if !slices.ContainsFunc(have, func(h role) bool { return h.Name == supportRole }) {
		if err := c.do(ctx, http.MethodPost, "groups/"+g.ID+"/role-mappings/realm", []role{r}, nil); err != nil {
			return err
		}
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

// gateFlow adds the support gate to a top-level sign-in flow as its last
// step: a support account at a client without supportScope is denied.
func (c *Client) gateFlow(ctx context.Context, flow string) error {
	sub := flow + " support gate"
	gate, err := c.flowStep(ctx, flow, sub)
	if err != nil {
		return err
	}
	if gate == nil {
		if err := c.do(ctx, http.MethodPost, "authentication/flows/"+esc(flow)+"/executions/flow", map[string]string{
			"alias": sub, "type": "basic-flow", "provider": "registration-page-form",
			"description": "Support from outside signs in only to the console and the API (E-392)"}, nil); err != nil {
			return err
		}
		if gate, err = c.flowStep(ctx, flow, sub); err != nil {
			return err
		}
		if gate == nil {
			return fmt.Errorf("keycloak: step %q of %q is missing after its creation", sub, flow)
		}
	}
	if err := c.require(ctx, flow, gate, "CONDITIONAL"); err != nil {
		return err
	}
	for _, s := range []struct {
		provider string
		config   map[string]string
	}{
		{"conditional-user-role", map[string]string{"condUserRole": supportRole, "negate": "false"}},
		{"conditional-client-scope", map[string]string{"client_scope": supportScope, "negate": "true"}},
		{"deny-access-authenticator", map[string]string{"denyErrorMessage": "Support signs in only to the console."}},
	} {
		step, err := c.flowProvider(ctx, sub, s.provider)
		if err != nil {
			return err
		}
		if step == nil {
			if err := c.do(ctx, http.MethodPost, "authentication/flows/"+esc(sub)+"/executions/execution", map[string]string{"provider": s.provider}, nil); err != nil {
				return err
			}
			if step, err = c.flowProvider(ctx, sub, s.provider); err != nil {
				return err
			}
			if step == nil {
				return fmt.Errorf("keycloak: step %q of %q is missing after its creation", s.provider, sub)
			}
		}
		if err := c.require(ctx, sub, step, "REQUIRED"); err != nil {
			return err
		}
		if cfg, _ := step["authenticationConfig"].(string); cfg == "" {
			id, _ := step["id"].(string)
			if err := c.do(ctx, http.MethodPost, "authentication/executions/"+id+"/config",
				map[string]any{"alias": sub + " " + s.provider, "config": s.config}, nil); err != nil {
				return err
			}
		}
	}
	return nil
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

// flowProvider is the step of flow with the authenticator provider; nil
// if none.
func (c *Client) flowProvider(ctx context.Context, flow, provider string) (map[string]any, error) {
	var es []map[string]any
	if err := c.do(ctx, http.MethodGet, "authentication/flows/"+esc(flow)+"/executions", nil, &es); err != nil {
		return nil, err
	}
	for _, e := range es {
		if e["providerId"] == provider {
			return e, nil
		}
	}
	return nil, nil
}

// require sets a step's requirement, unless it has it.
func (c *Client) require(ctx context.Context, flow string, step map[string]any, requirement string) error {
	if step["requirement"] == requirement {
		return nil
	}
	step["requirement"] = requirement
	return c.do(ctx, http.MethodPut, "authentication/flows/"+esc(flow)+"/executions", step, nil)
}
