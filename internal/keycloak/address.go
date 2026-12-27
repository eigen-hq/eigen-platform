package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// A person's own mail address (E-785).

// NewAddress is an address a person asked for: with Code (a hash) it waits
// for the code mailed to it, without one they may take it as it is, since it
// was theirs until just now. Neither outlives Until.
type NewAddress struct {
	Address string    `json:"address"`
	Code    string    `json:"code,omitempty"`
	Sent    time.Time `json:"sent"`
	Until   time.Time `json:"until"`
	// Tries counts the wrong codes.
	Tries int `json:"tries,omitempty"`
}

// newAddressAttr keeps a NewAddress as JSON.
const newAddressAttr = "cell-address-new"

func (u kuser) newAddress() *NewAddress {
	var n NewAddress
	if v := first(u.Attributes[newAddressAttr]); v == "" || json.Unmarshal([]byte(v), &n) != nil {
		return nil
	}
	return &n
}

// stale tells of a new address nobody can take any more: it goes, so an
// address a person took away is not kept.
func (u kuser) stale(now time.Time) bool {
	n := u.newAddress()
	return len(u.Attributes[newAddressAttr]) > 0 && (n == nil || !now.Before(n.Until))
}

// attributes sets an account's attributes; "" takes one off.
func attributes(rep map[string]any, set map[string]string) {
	attrs, _ := rep["attributes"].(map[string]any)
	if attrs == nil {
		attrs = map[string]any{}
	}
	for k, v := range set {
		if v == "" {
			delete(attrs, k)
			continue
		}
		attrs[k] = []string{v}
	}
	rep["attributes"] = attrs
}

// vouch sets an account's address and says that it is theirs (the claim
// email_verified, E-1000): a code mailed there proved it, an admin entered it
// or the cell gave it. Many apps let nobody in without that word. An address
// changed anywhere else loses it.
func vouch(rep map[string]any, address string) {
	rep["email"], rep["emailVerified"] = address, address != ""
}

// SetAddress sets where the platform mails a person and what apps know them
// by, in one write with next, what they may still take (nil for nothing).
// mailbox says that address is their mailbox on the cell and follows it
// (GiveAddresses); an empty address takes theirs away.
func (c *Client) SetAddress(ctx context.Context, username, address string, mailbox bool, next *NewAddress) (User, error) {
	mark := ""
	if mailbox {
		mark = atMailbox
	}
	return c.address(ctx, username, next, func(rep map[string]any) {
		vouch(rep, strings.TrimSpace(address))
		attributes(rep, map[string]string{addressAttr: mark})
	})
}

// SetNewAddress keeps what address a person may take next; nil for none.
func (c *Client) SetNewAddress(ctx context.Context, username string, next *NewAddress) (User, error) {
	return c.address(ctx, username, next, func(map[string]any) {})
}

// address also takes a superuser's account: they change their own, and no
// invite goes out for one. A caller who changes somebody else's asks
// CheckPerson first.
func (c *Client) address(ctx context.Context, username string, next *NewAddress, change func(map[string]any)) (User, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return User{}, err
	}
	if u.machine() {
		return User{}, fmt.Errorf("user %q: %w", username, ErrNotPerson)
	}
	raw := ""
	if next != nil {
		b, err := json.Marshal(next)
		if err != nil {
			return User{}, err
		}
		raw = string(b)
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		change(rep)
		attributes(rep, map[string]string{newAddressAttr: raw})
	}); err != nil {
		return User{}, err
	}
	if err := c.readdressed(ctx, u); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}
