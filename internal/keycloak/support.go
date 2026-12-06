package keycloak

import (
	"context"
	"encoding/json"
	"net/http"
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
