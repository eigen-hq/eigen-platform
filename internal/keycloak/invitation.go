package keycloak

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The link an invite mails (E-1132). Keycloak's own links know nothing of
// each other: each one worked until it was used or ran out, so an invite
// from before, in a mailbox someone else reads, opened the account next to
// the new one. This link is the platform's: the account keeps what opens it,
// one at a time, so the next invite ends the one before. Behind it the person
// gets a one-time password, which the sign-in page takes at once and asks for
// one of their own.

// The ways a link opens nothing.
var (
	ErrNoInvite      = errors.New("no invite has this link")
	ErrInviteExpired = errors.New("the invite ran out")
	ErrInviteUsed    = errors.New("a password was chosen since the invite")
)

// Invitation is what a link that works is for.
type Invitation struct {
	Username, Name string
	// By and Company are who sent it and for which company, "" if unknown.
	By, Company string
	Expires     time.Time
	// Again: they were in before and only choose a new password.
	Again bool

	id string
}

// linkForm is an account's id and the secret of its invite.
var linkForm = regexp.MustCompile(`^([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\.([A-Z2-7]{26,52})$`)

// inviteSeal is what the account keeps of a link's secret. The address is
// part of it: a link that went to a wrong one ends when that is corrected.
func inviteSeal(secret string, u *kuser) string {
	sum := sha256.Sum256([]byte(secret + "\n" + strings.ToLower(u.mailedAt())))
	return hex.EncodeToString(sum[:])
}

// stamp is when a password was set, as the identity's own clock says it.
func stamp(at time.Time) string { return strconv.FormatInt(at.UnixMilli(), 10) }

// newLink makes the link that opens u's account until expires, in place of
// the one before; takeBack brings that one back, for a mail that did not go
// out.
func (c *Client) newLink(ctx context.Context, u *kuser, expires time.Time) (link string, takeBack func() error, err error) {
	in, err := c.CredentialsOf(ctx, u.Username)
	if err != nil {
		return "", nil, err
	}
	secret := rand.Text()
	keep := func(ctx context.Context, opens []string) error {
		return c.update(ctx, u.ID, func(rep map[string]any) {
			attrs, _ := rep["attributes"].(map[string]any)
			if attrs == nil {
				attrs = map[string]any{}
				rep["attributes"] = attrs
			}
			delete(attrs, inviteLinkAttr)
			delete(attrs, inviteOpensAttr)
			if len(opens) > 0 {
				attrs[inviteOpensAttr] = opens
			}
		})
	}
	before := u.Attributes[inviteOpensAttr]
	// The password they have now, so another one later tells that it is used.
	opens := strings.Join([]string{inviteSeal(secret, u), stamp(in.PasswordSet), expires.UTC().Format(time.RFC3339)}, " ")
	if err := keep(ctx, []string{opens}); err != nil {
		return "", nil, err
	}
	return strings.TrimSuffix(c.ConsoleURL, "/") + "/invite#" + u.ID + "." + secret, func() error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return keep(ctx, before)
	}, nil
}

// Invitation is what the link's part after its # is for. It works until the
// person chose a password, so a closed tab costs nothing.
func (c *Client) Invitation(ctx context.Context, shown string) (Invitation, error) {
	part := linkForm.FindStringSubmatch(shown)
	if part == nil {
		return Invitation{}, ErrNoInvite
	}
	var u kuser
	if err := c.do(ctx, http.MethodGet, "users/"+part[1], nil, &u); notFound(err) {
		return Invitation{}, ErrNoInvite
	} else if err != nil {
		return Invitation{}, err
	}
	kept := strings.Fields(first(u.Attributes[inviteOpensAttr]))
	if len(kept) != 3 || subtle.ConstantTimeCompare([]byte(kept[0]), []byte(inviteSeal(part[2], &u))) != 1 {
		return Invitation{}, ErrNoInvite
	}
	if _, err := c.person(ctx, u.Username); err != nil {
		return Invitation{}, err
	}
	if !u.Enabled {
		return Invitation{}, fmt.Errorf("invite for %q: %w", u.Username, ErrLocked)
	}
	expires, err := time.Parse(time.RFC3339, kept[2])
	if err != nil {
		return Invitation{}, fmt.Errorf("invite for %q: %w", u.Username, err)
	}
	if !time.Now().Before(expires) {
		return Invitation{}, ErrInviteExpired
	}
	// Until they chose their own, the one-time password still waits to be
	// replaced.
	if !slices.Contains(u.Required, "UPDATE_PASSWORD") {
		in, err := c.CredentialsOf(ctx, u.Username)
		if err != nil {
			return Invitation{}, err
		}
		if stamp(in.PasswordSet) != kept[1] {
			return Invitation{}, ErrInviteUsed
		}
	}
	last, err := c.lastLogin(ctx, u.ID, "")
	if err != nil {
		return Invitation{}, err
	}
	return Invitation{Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName), By: first(u.Attributes[inviterAttr]), Company: first(u.Attributes[inviterCompanyAttr]),
		Expires: expires, Again: last != nil, id: u.ID}, nil
}

// OpenInvitation gives whoever holds the link a one-time password, which the
// sign-in replaces with one of their own.
func (c *Client) OpenInvitation(ctx context.Context, shown string) (username, password string, err error) {
	inv, err := c.Invitation(ctx, shown)
	if err != nil {
		return "", "", err
	}
	password, err = c.oneTime(ctx, inv.id)
	return inv.Username, password, err
}

// oneTime gives an account a password that its first sign-in replaces, as
// long as the cell asks for.
func (c *Client) oneTime(ctx context.Context, id string) (string, error) {
	_, n, err := c.passwordPolicy(ctx)
	if err != nil {
		return "", err
	}
	password := rand.Text()
	for len(password) < n {
		password += rand.Text()
	}
	return password, c.setPassword(ctx, id, password, true)
}

// forgetOneTime ends a one-time password that still waits for its first
// sign-in: whoever opened a link before it ended holds it. A password of
// their own stays.
func (c *Client) forgetOneTime(ctx context.Context, u *kuser) error {
	if !slices.Contains(u.Required, "UPDATE_PASSWORD") {
		return nil
	}
	_, err := c.oneTime(ctx, u.ID)
	return err
}

// readdressed ends what an invite to u's address before gave out, once the
// address is another one.
func (c *Client) readdressed(ctx context.Context, u *kuser) error {
	if len(u.Attributes[inviteOpensAttr]) == 0 {
		return nil
	}
	var now kuser
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID, nil, &now); err != nil {
		return err
	}
	if strings.EqualFold(now.mailedAt(), u.mailedAt()) {
		return nil
	}
	return c.forgetOneTime(ctx, &now)
}
