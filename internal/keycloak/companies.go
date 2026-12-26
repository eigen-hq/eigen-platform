package keycloak

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// companiesAttr holds the other companies a person switches to, as JSON
// (E-1420). Like their preferences only the API writes it.
const companiesAttr = "cell-companies"

func (u kuser) companies() []cell.OtherCompany {
	var l []cell.OtherCompany
	if json.Unmarshal([]byte(first(u.Attributes[companiesAttr])), &l) != nil {
		return nil
	}
	return l
}

// SetCompanies keeps the other companies on a person's account; none takes
// the attribute away.
func (c *Client) SetCompanies(ctx context.Context, username string, l []cell.OtherCompany) (User, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return User{}, err
	}
	if u.machine() {
		return User{}, fmt.Errorf("user %q: %w", username, ErrNotPerson)
	}
	raw := []byte{}
	if len(l) > 0 {
		if raw, err = json.Marshal(l); err != nil {
			return User{}, err
		}
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) { attributes(rep, map[string]string{companiesAttr: string(raw)}) }); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}
