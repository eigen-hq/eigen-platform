package keycloak

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// preferencesAttr holds a person's preferences as JSON (E-554). The
// realm lets only admins edit attributes it does not declare, so only the
// API writes it.
const preferencesAttr = "cell-preferences"

// preferences are the account's, the defaults for what it holds none of. The
// language is an attribute of its own, which the identity reads too (E-1130).
func (u kuser) preferences() cell.Preferences {
	p := cell.DefaultPreferences
	if v := u.Attributes[preferencesAttr]; len(v) > 0 {
		var got cell.Preferences
		if json.Unmarshal([]byte(v[0]), &got) == nil && got.Check() == nil {
			p = got
		}
	}
	p.Language = u.language()
	return p
}

// SetPreferences keeps p on a person's account; a superuser's too, since
// preferences hand nothing over. What p leaves out stays: the language, the
// word in the morning.
func (c *Client) SetPreferences(ctx context.Context, username string, p cell.Preferences) (User, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return User{}, err
	}
	if u.machine() {
		return User{}, fmt.Errorf("user %q: %w", username, ErrNotPerson)
	}
	set := map[string]string{}
	if p.Language != "" {
		set[localeAttr], p.Language = p.Language, ""
	}
	p.Morning = cmp.Or(p.Morning, u.preferences().Morning)
	raw, err := json.Marshal(p)
	if err != nil {
		return User{}, err
	}
	set[preferencesAttr] = string(raw)
	if err := c.update(ctx, u.ID, func(rep map[string]any) { attributes(rep, set) }); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}
