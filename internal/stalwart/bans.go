package stalwart

import (
	"context"
	"net/netip"
	"slices"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// allowedReason marks the addresses Setup lets in, so it takes back its own.
const allowedReason = "The cell and the office (E-952)"

// BanEvents are what the server writes to its output when it keeps an
// address out: the address and why, for whoever looks for the cause.
var BanEvents = []string{"security.authentication-ban", "security.abuse-ban", "security.loiter-ban", "security.scan-ban"}

// SetOffice has the next Setup let the company's own addresses in always
// (E-541), like the ingress does.
func (c *Client) SetOffice(nets []netip.Prefix) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.office = slices.Clone(nets)
}

// ensureBans keeps the server from ever refusing the cell's own addresses
// and the office's (E-952). A pod's address goes to another pod once it ends,
// and a ban would go with it: the API then cannot reach the server either.
// No app gets to guess a password through it: every login is a long random
// secret the server or the installer made, none a person chose (E-250). It also lifts
// what holds such an address and every ban without an end, made before the
// rules gave each one.
func (c *Client) ensureBans(ctx context.Context) error {
	c.mu.Lock()
	never := slices.Concat(cellv1.CellRanges, c.office)
	c.mu.Unlock()

	var allowed []struct{ ID, Address, Reason string }
	if err := c.list(ctx, "AllowedIp", nil, &allowed); err != nil {
		return err
	}
	missing := map[string]any{}
	for _, n := range never {
		if !slices.ContainsFunc(allowed, func(a struct{ ID, Address, Reason string }) bool { return sameNet(a.Address, n) }) {
			missing[n.String()] = map[string]any{"address": address(n), "reason": allowedReason}
		}
	}
	var gone []string
	for _, a := range allowed {
		if a.Reason == allowedReason && !slices.ContainsFunc(never, func(n netip.Prefix) bool { return sameNet(a.Address, n) }) {
			gone = append(gone, a.ID)
		}
	}
	if len(missing) > 0 {
		if _, err := c.set(ctx, "AllowedIp", map[string]any{"create": missing}); err != nil {
			return err
		}
		c.settled = false
	}
	if len(gone) > 0 {
		if _, err := c.set(ctx, "AllowedIp", map[string]any{"destroy": gone}); err != nil {
			return err
		}
		c.settled = false
	}

	var bans []struct {
		ID, Address, Reason, CreatedAt string
		ExpiresAt                      *string
	}
	if err := c.list(ctx, "BlockedIp", nil, &bans); err != nil {
		return err
	}
	var lift []string
	for _, b := range bans {
		n, ok := netOf(b.Address)
		own := ok && slices.ContainsFunc(never, n.Overlaps)
		if !own && b.ExpiresAt != nil {
			continue
		}
		lift = append(lift, b.ID)
		if own && c.Log != nil {
			c.Log.Info("the mail server kept out an address of the cell or the office, let in again", "address", b.Address, "reason", b.Reason, "since", b.CreatedAt)
		}
	}
	if len(lift) > 0 {
		if _, err := c.set(ctx, "BlockedIp", map[string]any{"destroy": lift}); err != nil {
			return err
		}
		c.settled = false
	}
	return nil
}

// netOf reads an address or a network as the server writes it.
func netOf(s string) (netip.Prefix, bool) {
	if a, err := netip.ParseAddr(s); err == nil {
		return netip.PrefixFrom(a, a.BitLen()), true
	}
	n, err := netip.ParsePrefix(s)
	return n, err == nil
}

func sameNet(s string, n netip.Prefix) bool {
	got, ok := netOf(s)
	return ok && got.Masked() == n.Masked()
}

// address is n as the server takes it: a single address without its length.
func address(n netip.Prefix) string {
	if n.IsSingleIP() {
		return n.Addr().String()
	}
	return n.Masked().String()
}
