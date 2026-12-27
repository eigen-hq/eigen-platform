package keycloak

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Account help for a person. Every call goes through person(): hidden
// accounts count as missing, machine accounts and superusers are refused.

// ErrLocked is returned for an invite of a locked person: the link would
// not sign them in.
var ErrLocked = errors.New("the account is locked; unlock it first")

// LockUser stops a person signing in and ends what is signed in already:
// sessions, tokens, assistants' sign-ins and an open invite link (Keycloak
// refuses the link of a disabled account). It is safe to repeat. An
// unlocked person signs in with the same password and second factor again.
func (c *Client) LockUser(ctx context.Context, username string) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		// A mark on an account someone enabled in the identity itself is
		// stale: this lock is no removal (E-271).
		if attrs, _ := rep["attributes"].(map[string]any); attrs != nil && rep["enabled"] != false {
			delete(attrs, removedAttr)
			delete(attrs, dropMailboxAttr)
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

// RemoveLater locks a person as LockUser does and marks them removed at at,
// in one write, so no account is marked and active. A person removed
// already keeps the first time (E-271). dropMailbox marks their mailbox to
// go with them; a later removal can add the mark, not take it (E-272).
func (c *Client) RemoveLater(ctx context.Context, username string, at time.Time, dropMailbox bool) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		attrs, _ := rep["attributes"].(map[string]any)
		if attrs == nil {
			attrs = map[string]any{}
		}
		if _, marked := attrs[removedAttr]; !marked || rep["enabled"] != false {
			attrs[removedAttr] = []string{at.UTC().Format(time.RFC3339)}
			delete(attrs, dropMailboxAttr)
		}
		if dropMailbox {
			attrs[dropMailboxAttr] = []string{"true"}
		}
		rep["attributes"], rep["enabled"] = attrs, false
	}); err != nil {
		return User{}, err
	}
	if err := c.signOut(ctx, u.ID, true); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}

// UnlockUser lets a locked person sign in again; a removed person is
// restored, in the same write (E-271). An invite from before works as it
// would after an unlock; a new one replaces it.
func (c *Client) UnlockUser(ctx context.Context, username string) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	if len(u.Attributes[removedAttr]) > 0 {
		// A removal whose sign-out failed left sessions: they end before
		// the account opens again.
		if err := c.signOut(ctx, u.ID, true); err != nil {
			return User{}, err
		}
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		if attrs, _ := rep["attributes"].(map[string]any); attrs != nil {
			// Their leave ran, and a restore is its undo (E-627); one still
			// ahead stays.
			if len(u.Attributes[removedAttr]) > 0 {
				delete(attrs, leaveAttr)
			}
			delete(attrs, removedAttr)
			delete(attrs, dropMailboxAttr)
		}
		rep["enabled"] = true
	}); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}

// SetLeave keeps when a person's access closes by itself; nil takes it off
// (E-627).
func (c *Client) SetLeave(ctx context.Context, username string, l *Leave) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	var raw []byte
	if l != nil {
		if raw, err = json.Marshal(l); err != nil {
			return User{}, err
		}
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		attrs, _ := rep["attributes"].(map[string]any)
		if attrs == nil {
			attrs = map[string]any{}
			rep["attributes"] = attrs
		}
		delete(attrs, leaveAttr)
		if raw != nil {
			attrs[leaveAttr] = []string{string(raw)}
		}
	}); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}

type session struct {
	ID         string            `json:"id"`
	IPAddress  string            `json:"ipAddress"`
	Start      int64             `json:"start"`
	LastAccess int64             `json:"lastAccess"`
	RememberMe bool              `json:"rememberMe"`
	Clients    map[string]string `json:"clients"`
}

// Session is one sign-in of a person that is still open: where from, since
// when, when last used, and the login clients (apps, the console) it opened.
// The tokens of the sign-in name its ID as sid.
type Session struct {
	ID       string
	Address  string
	Started  time.Time
	LastSeen time.Time
	// Stays: they ticked to stay signed in on this device (E-1141).
	Stays   bool
	Clients []string
}

// Sessions are an account's open sign-ins with the identity, newest use
// first. It also takes a superuser's, who sees their own; a caller who looks
// at somebody else's asks CheckPerson first.
func (c *Client) Sessions(ctx context.Context, username string) ([]Session, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return nil, err
	}
	var ss []session
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/sessions", nil, &ss); err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(ss))
	for _, s := range ss {
		cs := slices.Sorted(maps.Values(s.Clients))
		out = append(out, Session{ID: s.ID, Address: s.IPAddress, Started: time.UnixMilli(s.Start).UTC(), LastSeen: time.UnixMilli(s.LastAccess).UTC(), Stays: s.RememberMe, Clients: cs})
	}
	slices.SortFunc(out, func(a, b Session) int { return b.LastSeen.Compare(a.LastSeen) })
	return out, nil
}

// signOut ends every session of an account and makes its tokens fail:
// logout also sets the account's not-before, so access tokens issued
// before stop passing introspection. With consents, the grants of
// assistants (offline tokens) go too.
func (c *Client) signOut(ctx context.Context, id string, consents bool) error {
	if consents {
		var cs []struct {
			ClientID string `json:"clientId"`
		}
		if err := c.do(ctx, http.MethodGet, "users/"+id+"/consents", nil, &cs); err != nil {
			return err
		}
		for _, k := range cs {
			if err := c.deleteGone(ctx, "users/"+id+"/consents/"+esc(k.ClientID)); err != nil {
				return err
			}
		}
	}
	return c.do(ctx, http.MethodPost, "users/"+id+"/logout", nil, nil)
}

// EndSessions signs a person out everywhere: their sessions with the
// identity and the tokens apps and the console got for them. Apps keep
// their own sessions until those expire. It returns how many sessions
// ended.
func (c *Client) EndSessions(ctx context.Context, username string) (int, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return 0, err
	}
	var ss []session
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/sessions", nil, &ss); err != nil {
		return 0, err
	}
	return len(ss), c.signOut(ctx, u.ID, false)
}

// EndSession ends one sign-in of a person, wherever it opened something
// (E-1143): ErrNotFound for one that is over or somebody else's. Their
// assistants stay.
func (c *Client) EndSession(ctx context.Context, username, id string) error {
	u, err := c.user(ctx, username)
	if err != nil {
		return err
	}
	var ss []session
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/sessions", nil, &ss); err != nil {
		return err
	}
	if !slices.ContainsFunc(ss, func(s session) bool { return s.ID == id }) {
		return fmt.Errorf("sign-in %q of %q: %w", id, username, ErrNotFound)
	}
	return c.deleteGone(ctx, "sessions/"+esc(id))
}

type credential struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Label is the name the person gave it, Created when, in milliseconds.
	Label   string `json:"userLabel"`
	Created int64  `json:"createdDate"`
}

// factors are an account's second factors: every credential but the
// password (authenticator apps, security keys, recovery codes).
func (c *Client) factors(ctx context.Context, id string) ([]credential, error) {
	var cs []credential
	if err := c.do(ctx, http.MethodGet, "users/"+id+"/credentials", nil, &cs); err != nil {
		return nil, err
	}
	out := cs[:0]
	for _, k := range cs {
		if k.Type != "password" {
			out = append(out, k)
		}
	}
	return out, nil
}

// ResetSecondFactor deletes every second factor of a person and returns
// how many it deleted. The sign-in skips the second factor of someone who
// has none, so the password goes first: it becomes a random one nobody
// knows. Whoever holds the lost device may be signed in, so the sessions
// end too. All of it happens while the factors are still there: a failed
// step leaves them, so a retry runs every step again. The way back in is
// an invite, which sets a new password; with a second factor required, the
// next sign-in sets up a new one. A person without a factor keeps their
// password; nothing got weaker.
func (c *Client) ResetSecondFactor(ctx context.Context, username string) (int, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return 0, err
	}
	fs, err := c.factors(ctx, u.ID)
	if err != nil || len(fs) == 0 {
		return 0, err
	}
	if err := c.setPassword(ctx, u.ID, rand.Text()+rand.Text(), false); err != nil {
		return 0, err
	}
	if err := c.signOut(ctx, u.ID, true); err != nil {
		return 0, err
	}
	for _, f := range fs {
		if err := c.deleteGone(ctx, "users/"+u.ID+"/credentials/"+f.ID); err != nil {
			return 0, err
		}
	}
	return len(fs), nil
}

// Credentials are what a person signs in with: when their password was set, zero for
// none, and the second factors they connected, the oldest first.
type Credentials struct {
	PasswordSet time.Time
	Factors     []Factor
}

type Factor struct {
	ID    string
	Name  string
	Added time.Time
}

// CredentialsOf tells what username signs in with.
func (c *Client) CredentialsOf(ctx context.Context, username string) (Credentials, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return Credentials{}, err
	}
	var cs []credential
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/credentials", nil, &cs); err != nil {
		return Credentials{}, err
	}
	var s Credentials
	for _, k := range cs {
		at := time.UnixMilli(k.Created).UTC()
		if k.Type == "password" {
			s.PasswordSet = at
			continue
		}
		s.Factors = append(s.Factors, Factor{ID: k.ID, Name: k.Label, Added: at})
	}
	slices.SortStableFunc(s.Factors, func(a, b Factor) int { return a.Added.Compare(b.Added) })
	return s, nil
}

// ErrLastFactor is a second factor that is the person's only one.
var ErrLastFactor = errors.New("it is the only second factor")

// RemoveFactor takes one second factor of username away. The last one
// stays: without any the sign-in would skip it (ResetSecondFactor).
func (c *Client) RemoveFactor(ctx context.Context, username, id string) error {
	u, err := c.user(ctx, username)
	if err != nil {
		return err
	}
	fs, err := c.factors(ctx, u.ID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(fs, func(f credential) bool { return f.ID == id }) {
		return fmt.Errorf("second factor %q of %q: %w", id, username, ErrNotFound)
	}
	if len(fs) == 1 {
		return ErrLastFactor
	}
	return c.deleteGone(ctx, "users/"+u.ID+"/credentials/"+id)
}

// ReplacePassword ends the password of a person someone else may know: it
// becomes a random one nobody knows, and every sign-in ends, assistants'
// too. Their second factor stays. The way back in is an invite.
func (c *Client) ReplacePassword(ctx context.Context, username string) error {
	u, err := c.person(ctx, username)
	if err != nil {
		return err
	}
	if !u.Enabled {
		return fmt.Errorf("a new password for %q: %w", username, ErrLocked)
	}
	if err := c.setPassword(ctx, u.ID, rand.Text()+rand.Text(), false); err != nil {
		return err
	}
	return c.signOut(ctx, u.ID, true)
}

// SecondFactors tells of each person, by username, whether they have a second
// factor. Service accounts and hidden accounts are left out: they sign in
// without one. The list of accounts says who has an authenticator app; only
// the others are asked for a security key or recovery codes.
func (c *Client) SecondFactors(ctx context.Context) (map[string]bool, error) {
	users, err := c.users(ctx)
	if err != nil {
		return nil, err
	}
	users = slices.DeleteFunc(users, kuser.machine)
	has, err := each(ctx, users, func(ctx context.Context, u kuser) (bool, error) {
		if u.TOTP {
			return true, nil
		}
		fs, err := c.factors(ctx, u.ID)
		return len(fs) > 0, err
	})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for i, u := range users {
		out[u.Username] = has[i]
	}
	return out, nil
}

// Invite is what an invite did: mailed a link, or returned a one-time
// password to hand over with the console's address.
type Invite struct {
	Mailed bool
	// Link is where the person signs in.
	Link string
	// Password is a one-time password; the first sign-in replaces it.
	Password string
	// Expires is when a mailed link stops working; zero for a password.
	Expires time.Time
}

// InviteUser lets a person set their password, and a second factor where
// one is required. With mail set and an address on file Keycloak mails a
// link of the platform's (invitation.go), valid for the given time and until
// the next invite; otherwise the person gets a one-time
// password to hand over, which the first sign-in replaces. A new invite
// replaces the person's last password. Superusers and machine accounts get
// none: the invite signs in as that account.
func (c *Client) InviteUser(ctx context.Context, username string, valid time.Duration, mail bool) (Invite, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return Invite{}, err
	}
	if !u.Enabled {
		return Invite{}, fmt.Errorf("invite for %q: %w", username, ErrLocked)
	}
	home, at, err := c.homeOf(ctx, u.ID)
	if err != nil {
		return Invite{}, err
	}
	m, err := c.GetMail(ctx)
	if err != nil {
		return Invite{}, err
	}
	if mail && m != nil && u.mailedAt() != "" {
		// Someone who was in already gets a new password, not a new cell.
		if len(u.Attributes[firstAttr]) > 0 {
			in, err := c.lastLogin(ctx, u.ID, "")
			if err != nil {
				return Invite{}, err
			}
			if in != nil {
				if err := c.update(ctx, u.ID, func(rep map[string]any) {
					if attrs, _ := rep["attributes"].(map[string]any); attrs != nil {
						delete(attrs, firstAttr)
					}
				}); err != nil {
					return Invite{}, err
				}
			}
		}
		expires := time.Now().Add(valid)
		link, takeBack, err := c.newLink(ctx, u, expires)
		if err != nil {
			return Invite{}, err
		}
		if err := c.signInvite(ctx, u.ID, at, link); err != nil {
			return Invite{}, errors.Join(err, takeBack())
		}
		q := url.Values{"lifespan": {fmt.Sprint(int(valid.Seconds()))}, "client_id": {home}, "redirect_uri": {at}}
		if err := c.do(ctx, http.MethodPut, "users/"+u.ID+"/execute-actions-email?"+q.Encode(), []string{"UPDATE_PASSWORD"}, nil); err != nil {
			return Invite{}, errors.Join(err, takeBack())
		}
		if err := c.forgetOneTime(ctx, u); err != nil {
			return Invite{}, err
		}
		inv := Invite{Mailed: true, Expires: expires}
		return inv, c.noteInvite(ctx, u.ID, inv)
	}
	password, err := c.oneTime(ctx, u.ID)
	if err != nil {
		return Invite{}, err
	}
	inv := Invite{Link: at, Password: password}
	return inv, c.noteInvite(ctx, u.ID, inv)
}

// homeOf is where a person begins: the start page (E-981), the console for
// those who look after the cell there or while it serves no start page.
func (c *Client) homeOf(ctx context.Context, id string) (client, address string, err error) {
	if c.StartURL == "" {
		return ConsoleClient, c.ConsoleURL, nil
	}
	in, err := c.groupsOf(ctx, id)
	if err != nil || !c.AtStart(in) {
		return ConsoleClient, c.ConsoleURL, err
	}
	return StartClient, c.StartURL, nil
}

type (
	inviterKey struct{}
	letInKey   struct{}
)

type (
	inviter struct{ username, company string }
	letIn   struct{ opens, until string }
)

// WithInviter names who sends the invites made with the context, and the
// company they send them for.
func WithInviter(ctx context.Context, username, company string) context.Context {
	return context.WithValue(ctx, inviterKey{}, inviter{username, company})
}

// WithLetIn has the invite of someone from outside say which apps they are
// let in to, one a line, and until which day, as 2027-01-31, "" for no end
// (E-939).
func WithLetIn(ctx context.Context, apps, until string) context.Context {
	return context.WithValue(ctx, letInKey{}, letIn{apps, until})
}

// signInvite tells the mail of an invite whom it comes from: nobody opens
// the link of a mail that only a domain signs. link is what it leads to.
func (c *Client) signInvite(ctx context.Context, id, home, link string) error {
	by, _ := ctx.Value(inviterKey{}).(inviter)
	in, _ := ctx.Value(letInKey{}).(letIn)
	name := ""
	// The built-in account, an agent and a script are nobody to the reader.
	if u, err := c.person(ctx, by.username); by.username != "" && err == nil {
		name = strings.TrimSpace(u.FirstName + " " + u.LastName)
	}
	return c.update(ctx, id, func(rep map[string]any) {
		attrs, _ := rep["attributes"].(map[string]any)
		if attrs == nil {
			attrs = map[string]any{}
			rep["attributes"] = attrs
		}
		for k, v := range map[string]string{inviterAttr: name, inviterCompanyAttr: by.company, inviterOpensAttr: in.opens, inviterUntilAttr: in.until,
			homeAttr: strings.TrimSuffix(home, "/"), inviteLinkAttr: link} {
			delete(attrs, k)
			if v != "" {
				attrs[k] = []string{v}
			}
		}
	})
}

// noteInvite keeps when the invite went out, until when it works and who
// sent it, for the people list (E-563). A one-time password ends the link
// mailed before.
func (c *Client) noteInvite(ctx context.Context, id string, inv Invite) error {
	by, _ := ctx.Value(inviterKey{}).(inviter)
	return c.update(ctx, id, func(rep map[string]any) {
		attrs, _ := rep["attributes"].(map[string]any)
		if attrs == nil {
			attrs = map[string]any{}
			rep["attributes"] = attrs
		}
		attrs[invitedAttr] = []string{time.Now().UTC().Format(time.RFC3339)}
		delete(attrs, inviteExpiresAttr)
		delete(attrs, invitedByAttr)
		delete(attrs, inviteLinkAttr)
		if !inv.Mailed {
			delete(attrs, inviteOpensAttr)
		}
		if !inv.Expires.IsZero() {
			attrs[inviteExpiresAttr] = []string{inv.Expires.UTC().Format(time.RFC3339)}
		}
		if by.username != "" {
			attrs[invitedByAttr] = []string{by.username}
		}
	})
}
