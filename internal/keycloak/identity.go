package keycloak

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sync/errgroup"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ErrNotFound is returned for a user, group or app the identity lacks.
var ErrNotFound = errors.New("not found")

// ErrSuperuser is returned for a change to an account or group with
// realm-admin: its rights are managed in the identity itself.
var ErrSuperuser = errors.New("superuser rights are managed in the identity itself")

// ErrReserved is returned for a name the platform keeps for itself.
var ErrReserved = errors.New("the name is reserved for the platform")

// ErrServiceAccount is returned for removing a machine account.
var ErrServiceAccount = errors.New("an agent's account belongs to its agent and stays")

// ErrInvalidName is returned for a name with control characters.
var ErrInvalidName = errors.New("the name holds control characters")

// ErrNotPerson is returned for an invite or account change of a machine
// account.
var ErrNotPerson = errors.New("only people's accounts, not service accounts")

// ErrPerson is returned for an app password of a person's account.
var ErrPerson = errors.New("a person signs in with their own password and second factor, not with an app password")

type User struct {
	// Email is where the platform mails the person: the address they were
	// given, else their mailbox on the cell (E-785), "" for neither.
	// Address is the one apps see: Email, else the person's address on the
	// cell (E-540).
	Username, Name, Email, Address string
	// AtMailbox: Email follows their mailbox on the cell.
	AtMailbox bool
	// NewAddress is an address the person wants and has not confirmed yet,
	// or the one they may go back to; nil for none (E-785).
	NewAddress *NewAddress
	// UID is the account's fixed id, the sub of its tokens; a later
	// account of the same username gets another.
	UID    string
	Groups []string
	// Active is false for a locked account.
	Active bool
	// LastLogin is when the person last signed in; nil for never (or
	// before the identity's event log, which keeps 120 days).
	LastLogin *time.Time
	// SignedOut is when the person was last signed out everywhere, by
	// themselves or by an admin; long ago for never.
	SignedOut time.Time
	// Joined is when the account was made.
	Joined time.Time
	// Superuser accounts hold realm-admin and can change everything in the
	// identity.
	Superuser bool
	// Machine is a service account: agents log in with it.
	Machine bool
	// First, on a new account, is the cell's first person: their invite says
	// that the cell is ready (E-474).
	First bool
	// Removed is when a locked person was removed (E-271); nil for anyone
	// else. DropMailbox: their mailbox goes when they are deleted (E-272).
	Removed     *time.Time
	DropMailbox bool
	// Support is a support account's grant while it is let in (E-392).
	Support *SupportGrant
	// Preferences are how the person wants to be spoken to and when
	// (E-554): their own, else cell.DefaultPreferences.
	Preferences cell.Preferences
	// Companies are where else they have an account and switch to (E-1420).
	Companies []cell.OtherCompany
	// Invite is the last invite the platform sent; nil for none (E-563).
	Invite *InviteNote
	// Leave is when the person's access closes by itself; nil for no date
	// (E-627).
	Leave *Leave
}

// Leave is a removal on a set date (E-627). It stays on the account until
// the last step is done, so an API that ends in between goes on with it.
type Leave struct {
	At time.Time `json:"at"`
	// Mailbox is what happens to the mail: MailboxStays, MailboxGoes, or
	// MailboxShared with Reader, who reads it on.
	Mailbox string `json:"mailbox"`
	Reader  string `json:"reader,omitempty"`
	// By is the admin who decided it.
	By string `json:"by"`
	// ReaderID and ByID are their accounts: until the date comes, someone
	// else may get the name of one who left.
	ReaderID string `json:"readerID,omitempty"`
	ByID     string `json:"byID,omitempty"`
	// Closed: the access is closed, only the mailbox is left to do.
	Closed bool `json:"closed,omitempty"`
	// Failed is what did not work at the last try (cell.Failure's text).
	Failed string `json:"failed,omitempty" said:"platform"`
}

// What a Leave does with the mailbox.
const (
	MailboxStays  = "stays"
	MailboxGoes   = "goes"
	MailboxShared = "shared"
)

// leaveAttr keeps a Leave as JSON.
const leaveAttr = "cell-leave"

func (u kuser) leave() *Leave {
	var l Leave
	if json.Unmarshal([]byte(first(u.Attributes[leaveAttr])), &l) != nil || l.At.IsZero() {
		return nil
	}
	return &l
}

// InviteNote is when the last invite went out, until when a mailed link
// works (zero for a one-time password) and who sent it ("" if unknown).
type InviteNote struct {
	At, Expires time.Time
	By          string
}

// Attributes that keep the last invite (E-563).
const (
	invitedAttr       = "cell-invited"
	inviteExpiresAttr = "cell-invite-expires"
	invitedByAttr     = "cell-invited-by"
	// What its mail says of who sent it (email.executeActions.html.ftl).
	inviterAttr        = "cell-inviter"
	inviterCompanyAttr = "cell-inviter-company"
	// What someone from outside is let in to, and until when (E-939).
	inviterOpensAttr = "cell-inviter-opens"
	inviterUntilAttr = "cell-inviter-until"
	// Where they sign in and begin (homeOf).
	homeAttr = "cell-home"
	// What opens the link of the last invite, and the link itself while its
	// mail is made (E-1132, invitation.go).
	inviteOpensAttr = "cell-invite-opens"
	inviteLinkAttr  = "cell-invite-link"
)

func (u kuser) invite() *InviteNote {
	at, err := time.Parse(time.RFC3339, first(u.Attributes[invitedAttr]))
	if err != nil {
		return nil
	}
	n := &InviteNote{At: at, By: first(u.Attributes[invitedByAttr])}
	n.Expires, _ = time.Parse(time.RFC3339, first(u.Attributes[inviteExpiresAttr]))
	return n
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// machineAttr marks a machine account; a person has none.
const machineAttr = "cell-machine"

// addressAttr marks an address the platform gave a person who has none
// (E-540): apps see it. With atMailbox it is their mailbox on the cell, and
// the platform mails them there (E-785); with "true" it mails nobody.
const (
	addressAttr = "cell-address"
	atMailbox   = "mailbox"
)

// given tells whether the platform gave the address.
func (u kuser) given() bool { return len(u.Attributes[addressAttr]) > 0 }

func (u kuser) atMailbox() bool { return first(u.Attributes[addressAttr]) == atMailbox }

// mailedAt is where the platform mails the person, "" when the platform
// gave the address they have and nobody reads it.
func (u kuser) mailedAt() string {
	if u.given() && !u.atMailbox() {
		return ""
	}
	return u.Email
}

// firstAttr marks the cell's first person for the invite's text (E-474).
const firstAttr = "cell-first"

// hiddenUser hides Keycloak's own accounts: every client with a service
// account (the platform's among them) has one of this name.
func hiddenUser(username string) bool { return strings.HasPrefix(username, "service-account-") }

// kuser is a user as the admin API returns it.
type kuser struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	// Verified: the platform vouches for the address (vouch).
	Verified bool  `json:"emailVerified"`
	Enabled  bool  `json:"enabled"`
	Created  int64 `json:"createdTimestamp"`
	// TOTP: the account has an authenticator app.
	TOTP bool `json:"totp"`
	// NotBefore is when they were last signed out everywhere, in seconds.
	NotBefore  int64               `json:"notBefore"`
	Attributes map[string][]string `json:"attributes"`
	// Required is what the next sign-in asks for first; one account's own
	// read has it.
	Required []string `json:"requiredActions"`
}

func (u kuser) machine() bool {
	return len(u.Attributes[machineAttr]) > 0 && u.Attributes[machineAttr][0] == "true"
}

func (u kuser) view(groups []string, superuser bool, last *time.Time) User {
	return User{Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName), Email: u.mailedAt(), Address: u.Email, AtMailbox: u.atMailbox(), NewAddress: u.newAddress(), UID: u.ID,
		Groups: groups, Active: u.Enabled, LastLogin: last, Joined: time.UnixMilli(u.Created).UTC(), Superuser: superuser, Machine: u.machine(), Removed: u.removed(), SignedOut: time.Unix(u.NotBefore, 0).UTC(),
		DropMailbox: u.removed() != nil && len(u.Attributes[dropMailboxAttr]) > 0, Support: u.support(), Preferences: u.preferences(), Companies: u.companies(), Invite: u.invite(), Leave: u.leave()}
}

// removedAttr marks a removed person with the time of the removal; an
// account carries it only while it is locked (E-271).
const removedAttr = "cell-removed"

// dropMailboxAttr marks a removed person whose mailbox goes with them.
const dropMailboxAttr = "cell-removed-mailbox"

func (u kuser) removed() *time.Time {
	if v := u.Attributes[removedAttr]; len(v) > 0 && !u.Enabled {
		if t, err := time.Parse(time.RFC3339, v[0]); err == nil {
			return &t
		}
	}
	return nil
}

// users reads every account of the realm, hidden ones left out.
func (c *Client) users(ctx context.Context) ([]kuser, error) {
	all, err := cell.Together(ctx, &c.asked, c.now("accounts"), func(ctx context.Context) (all []kuser, err error) {
		return all, c.do(ctx, http.MethodGet, "users?briefRepresentation=false&max=100000", nil, &all)
	})
	if err != nil {
		return nil, err
	}
	var out []kuser
	for _, u := range all {
		if !hiddenUser(u.Username) {
			out = append(out, u)
		}
	}
	return out, nil
}

// now names an answer several may share: one asked after this process
// changed something in the identity is another one.
func (c *Client) now(what string) string { return what + strconv.FormatInt(c.writes.Load(), 10) }

// findUser finds an account by its exact name; nil if there is none.
// Hidden accounts count as missing, so no change reaches them.
func (c *Client) findUser(ctx context.Context, username string) (*kuser, error) {
	if hiddenUser(username) || username == "" {
		return nil, nil
	}
	var found []kuser
	q := url.Values{"username": {username}, "exact": {"true"}, "briefRepresentation": {"false"}}
	if err := c.do(ctx, http.MethodGet, "users?"+q.Encode(), nil, &found); err != nil {
		return nil, err
	}
	for _, u := range found {
		// Keycloak keeps names in lower case and compares them so.
		if strings.EqualFold(u.Username, username) {
			return &u, nil
		}
	}
	return nil, nil
}

func (c *Client) user(ctx context.Context, username string) (*kuser, error) {
	u, err := c.findUser(ctx, username)
	if err == nil && u == nil {
		err = fmt.Errorf("user %q: %w", username, ErrNotFound)
	}
	return u, err
}

// realmManagement is the id of Keycloak's client whose roles grant admin
// rights in the realm.
func (c *Client) realmManagement(ctx context.Context) (string, error) {
	id, err := c.clientID(ctx, "realm-management")
	if err == nil && id == "" {
		err = errors.New("keycloak: the realm has no realm-management client")
	}
	return id, err
}

// superusers are the ids of the accounts and groups that hold realm-admin
// directly. Members of such a group, and of the groups below it, hold it too.
func (c *Client) superusers(ctx context.Context) (users, groups map[string]bool, err error) {
	rm, err := c.realmManagement(ctx)
	if err != nil {
		return nil, nil, err
	}
	var us, gs []struct {
		ID string `json:"id"`
	}
	eg, gctx := errgroup.WithContext(ctx)
	eg.Go(func() error {
		return c.do(gctx, http.MethodGet, "clients/"+rm+"/roles/realm-admin/users?max=100000", nil, &us)
	})
	eg.Go(func() error {
		return c.do(gctx, http.MethodGet, "clients/"+rm+"/roles/realm-admin/groups?max=100000", nil, &gs)
	})
	if err := eg.Wait(); err != nil {
		return nil, nil, err
	}
	users, groups = map[string]bool{}, map[string]bool{}
	for _, u := range us {
		users[u.ID] = true
	}
	for _, g := range gs {
		groups[g.ID] = true
	}
	return users, groups, nil
}

// superuser reports whether one account holds realm-admin, directly or
// through a group.
func (c *Client) superuser(ctx context.Context, u *kuser) (bool, error) {
	users, groups, err := c.superusers(ctx)
	if err != nil || users[u.ID] {
		return users[u.ID], err
	}
	var mine []kgroup
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/groups?max=100000", nil, &mine); err != nil {
		return false, err
	}
	all, err := c.groups(ctx)
	if err != nil {
		return false, err
	}
	for _, g := range all {
		if slices.ContainsFunc(mine, func(m kgroup) bool { return m.ID == g.ID }) && grantsSuperuser(all, g, groups) {
			return true, nil
		}
	}
	return false, nil
}

// ListUsers reads the people, agents and support accounts of the cell.
// Several parts of one page ask for them in the same moment and share one
// answer, unless this process changed something in the identity since it
// was asked.
func (c *Client) ListUsers(ctx context.Context) ([]User, error) {
	all, err := cell.Together(ctx, &c.asked, c.now("people"), c.listUsers)
	return slices.Clone(all), err
}

func (c *Client) listUsers(ctx context.Context) ([]User, error) {
	var all []kuser
	var groups []kgroup
	var suUsers, suGroups map[string]bool
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { all, err = c.users(gctx); return })
	g.Go(func() (err error) { groups, err = c.groups(gctx); return })
	g.Go(func() (err error) { suUsers, suGroups, err = c.superusers(gctx); return })
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var members [][]kuser
	var last map[string]time.Time
	g, gctx = errgroup.WithContext(ctx)
	g.Go(func() (err error) { members, err = c.membersOf(gctx, groups); return })
	g.Go(func() (err error) { last, err = c.lastLogins(gctx, all); return })
	if err := g.Wait(); err != nil {
		return nil, err
	}
	of := map[string][]string{}
	for i, g := range groups {
		su := grantsSuperuser(groups, g, suGroups)
		for _, m := range members[i] {
			of[m.ID] = append(of[m.ID], g.Name)
			suUsers[m.ID] = suUsers[m.ID] || su
		}
	}
	users := make([]User, 0, len(all))
	for _, u := range all {
		var l *time.Time
		if t, ok := last[u.ID]; ok {
			l = &t
		}
		users = append(users, u.view(of[u.ID], suUsers[u.ID], l))
	}
	return users, nil
}

// one reads one account as ListUsers shows it, for a person (no superuser).
func (c *Client) one(ctx context.Context, id string) (User, error) {
	var u kuser
	if err := c.do(ctx, http.MethodGet, "users/"+id, nil, &u); err != nil {
		return User{}, err
	}
	names, err := c.groupsOf(ctx, id)
	if err != nil {
		return User{}, err
	}
	last, err := c.lastLogin(ctx, id, "")
	if err != nil {
		return User{}, err
	}
	return u.view(names, false, last), nil
}

// Account reads one account by its id, as it is now: nil for one that does
// not exist or is hidden. It takes two reads however many people there are,
// so what only all groups and events tell stays empty: Superuser and
// LastLogin.
func (c *Client) Account(ctx context.Context, id string) (*User, error) {
	if id == "" {
		return nil, nil
	}
	var u kuser
	var names []string
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return c.do(gctx, http.MethodGet, "users/"+esc(id), nil, &u) })
	g.Go(func() (err error) { names, err = c.groupsOf(gctx, esc(id)); return })
	// Any other 404, such as a realm that is not there yet, says nothing about
	// the person.
	if err := g.Wait(); notFound(err) && strings.Contains(err.Error(), "User not found") {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if hiddenUser(u.Username) {
		return nil, nil
	}
	v := u.view(names, false, nil)
	return &v, nil
}

// person finds a person's account for a change made on their behalf.
// Hidden accounts count as missing. Machine accounts and superusers are
// refused: a new address, a reset password or a removed second factor
// would hand them over.
func (c *Client) person(ctx context.Context, username string) (*kuser, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return nil, err
	}
	if u.machine() {
		return nil, fmt.Errorf("user %q: %w", username, ErrNotPerson)
	}
	su, err := c.superuser(ctx, u)
	if err != nil {
		return nil, err
	}
	if su {
		return nil, fmt.Errorf("user %q: %w", username, ErrSuperuser)
	}
	return u, nil
}

// CheckPerson changes nothing. It refuses an account as LockUser,
// ResetSecondFactor and RemoveUser do, so a caller can stop before it does
// anything else for that person.
func (c *Client) CheckPerson(ctx context.Context, username string) error {
	_, err := c.person(ctx, username)
	return err
}

// update writes changed fields of an account: Keycloak takes the whole
// account, so it is read first.
func (c *Client) update(ctx context.Context, id string, change func(map[string]any)) error {
	var rep map[string]any
	if err := c.do(ctx, http.MethodGet, "users/"+id, nil, &rep); err != nil {
		return err
	}
	change(rep)
	return c.do(ctx, http.MethodPut, "users/"+id, rep, nil)
}

func cleanName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" || strings.ContainsFunc(n, unicode.IsControl) {
		return "", fmt.Errorf("name %q: %w", name, ErrInvalidName)
	}
	return n, nil
}

// UpdateUser changes a person's name or mail address; a nil field stays.
// An empty address takes it away, so invites hand a password over instead,
// and GiveAddresses gives them their address on the cell.
func (c *Client) UpdateUser(ctx context.Context, username string, name, email *string) (User, error) {
	u, err := c.person(ctx, username)
	if err != nil {
		return User{}, err
	}
	var n string
	if name != nil {
		if n, err = cleanName(*name); err != nil {
			return User{}, err
		}
	}
	if err := c.update(ctx, u.ID, func(rep map[string]any) {
		if name != nil {
			rep["firstName"], rep["lastName"] = n, ""
		}
		if email != nil {
			vouch(rep, strings.TrimSpace(*email))
			attributes(rep, map[string]string{addressAttr: "", newAddressAttr: ""})
		}
	}); err != nil {
		return User{}, err
	}
	if err := c.readdressed(ctx, u); err != nil {
		return User{}, err
	}
	return c.one(ctx, u.ID)
}

// setPassword sets a password; a temporary one must be changed at the next
// sign-in.
func (c *Client) setPassword(ctx context.Context, id, password string, temporary bool) error {
	return c.do(ctx, http.MethodPut, "users/"+id+"/reset-password", map[string]any{"type": "password", "value": password, "temporary": temporary}, nil)
}

// checkPassword applies the length rule before a password is set, so a
// short one fails with ErrWeakPassword. Keycloak counts code points.
func (c *Client) checkPassword(ctx context.Context, password string) error {
	_, n, err := c.passwordPolicy(ctx)
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(password) < n {
		return fmt.Errorf("%w: use at least %d characters", ErrWeakPassword, n)
	}
	return nil
}

// CreateUser creates a person (active, in the given groups) and sets an
// initial password if one is given; the password rules apply to it. With
// u.Machine it creates a machine account instead, e.g. for a script: it
// signs in with an app password and no second factor. With u.UID the
// account gets that id.
func (c *Client) CreateUser(ctx context.Context, u User, password string) (User, error) {
	if hiddenUser(u.Username) {
		return User{}, fmt.Errorf("user %q: %w", u.Username, ErrReserved)
	}
	if password != "" {
		if err := c.checkPassword(ctx, password); err != nil {
			return User{}, err
		}
	}
	paths := []string{}
	for _, name := range u.Groups {
		g, err := c.memberGroup(ctx, name)
		if err != nil {
			return User{}, err
		}
		paths = append(paths, g.Path)
	}
	rep := map[string]any{
		"username": u.Username, "firstName": strings.TrimSpace(u.Name), "enabled": true, "groups": paths,
	}
	vouch(rep, strings.TrimSpace(u.Email))
	if u.Machine {
		rep["attributes"] = map[string][]string{machineAttr: {"true"}}
	} else if u.First {
		rep["attributes"] = map[string][]string{firstAttr: {"true"}}
	}
	id, err := u.UID, error(nil)
	if id != "" {
		// A person brought in from another cell keeps their account's id,
		// the sub apps know them by (E-508); only an import sets an id.
		rep["id"] = id
		if err := c.do(ctx, http.MethodPost, "partialImport", map[string]any{"ifResourceExists": "FAIL", "users": []any{rep}}, nil); err != nil {
			return User{}, err
		}
	} else if id, err = c.create(ctx, "users", rep); err != nil {
		return User{}, err
	}
	if password != "" {
		if err := c.setPassword(ctx, id, password, false); err != nil {
			return User{}, err
		}
	}
	return c.one(ctx, id)
}

// GiveAddresses gives every person without an address one on the cell
// (E-540), as mail systems' address policies do: firstname.lastname@domain
// from their name, umlauts written out, a number added when it is taken
// (peter.otto2@). A person with a mailbox in mailboxes gets its address,
// <username>@domain, and is mailed there (E-785). A given address keeps its
// local part and moves when the mail domain changes. Machine and support
// accounts get none; an address the person entered stays. taken holds
// addresses that are not a person's (an app's sender, postmaster@).
func (c *Client) GiveAddresses(ctx context.Context, domain string, taken, mailboxes []string) error {
	all, err := c.users(ctx)
	if err != nil {
		return err
	}
	kept, used := map[string]bool{}, map[string]bool{}
	for _, a := range taken {
		kept[strings.ToLower(a)] = true
	}
	for _, u := range all {
		used[strings.ToLower(u.Email)] = true
		// A username is that person's mailbox name on the cell.
		used[strings.ToLower(u.Username+"@"+domain)] = true
	}
	var errs []error
	for _, u := range all {
		if u.stale(time.Now()) {
			if err := c.update(ctx, u.ID, func(rep map[string]any) { attributes(rep, map[string]string{newAddressAttr: ""}) }); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", u.Username, err))
			}
		}
		if u.machine() || len(u.Attributes[supportAttr]) > 0 || u.Email != "" && !u.given() {
			continue
		}
		own := strings.ToLower(u.Username + "@" + domain)
		local, d, _ := strings.Cut(u.Email, "@")
		// A given address that became one of taken (a shared mailbox's,
		// E-573) is the person's no longer: others read its mail.
		if kept[strings.ToLower(u.Email)] {
			local = ""
		}
		want, mark := "", "true"
		switch {
		case slices.Contains(mailboxes, u.Username):
			want, mark = own, atMailbox
		case local != "" && strings.EqualFold(d, domain):
			want = u.Email
		case local != "":
			want = strings.ToLower(local + "@" + domain)
		default:
			base := LocalPart(u.FirstName+" "+u.LastName, u.Username)
			want = base + "@" + domain
			// Its own mailbox name is the person's, never taken by them.
			for n := 2; kept[want] || (used[want] && want != own); n++ {
				want = base + strconv.Itoa(n) + "@" + domain
			}
		}
		if strings.EqualFold(u.Email, want) && first(u.Attributes[addressAttr]) == mark {
			// One given before the platform vouched for it (E-1000) is
			// vouched for now, when it is still the one the rule gives.
			rest, ruled := strings.CutPrefix(local, LocalPart(u.FirstName+" "+u.LastName, u.Username))
			if u.Verified || mark != atMailbox && (!ruled || strings.Trim(rest, "0123456789") != "") {
				continue
			}
		}
		if err := c.update(ctx, u.ID, func(rep map[string]any) {
			vouch(rep, want)
			attributes(rep, map[string]string{addressAttr: mark})
		}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", want, err))
			continue
		}
		used[want] = true
	}
	return errors.Join(errs...)
}

// spelled writes out letters that a mail address cannot hold the way
// German, Nordic and similar names expect; other accents lose their mark.
var spelled = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "ø", "oe", "å", "aa", "œ", "oe", "ł", "l", "đ", "d", "ð", "d", "þ", "th")

// LocalPart is the local part of a person's address from their name:
// lowercase ASCII words joined by dots ("Peter Otto" peter.otto, "Jürgen
// Weiß" juergen.weiss); username when the name has no such letters.
func LocalPart(name, username string) string {
	s := spelled.Replace(strings.ToLower(name))
	s, _, _ = transform.String(transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.Mn))), s)
	words := strings.FieldsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	l := strings.Join(words, ".")
	if len(l) > 60 {
		l = strings.TrimRight(l[:60], ".")
	}
	if l == "" {
		return username
	}
	return l
}

// RemoveUser deletes a person or a script's machine account, and with the
// account its sessions and tokens. Superusers, agents' accounts (their
// Agent owns them) and hidden accounts are refused.
func (c *Client) RemoveUser(ctx context.Context, username string) error {
	u, err := c.user(ctx, username)
	if err != nil {
		return err
	}
	if u.machine() {
		agent, err := c.inGroup(ctx, u.ID, cell.AgentGroup)
		if err != nil {
			return err
		}
		if agent {
			return fmt.Errorf("user %q: %w", username, ErrServiceAccount)
		}
	}
	if su, err := c.superuser(ctx, u); err != nil {
		return err
	} else if su {
		return fmt.Errorf("removing %q: %w", username, ErrSuperuser)
	}
	return c.do(ctx, http.MethodDelete, "users/"+u.ID, nil, nil)
}

func (c *Client) inGroup(ctx context.Context, id, group string) (bool, error) {
	in, err := c.groupsOf(ctx, id)
	return slices.Contains(in, group), err
}

// groupsOf names the groups an account is in.
func (c *Client) groupsOf(ctx context.Context, id string) ([]string, error) {
	var gs []struct{ Name string }
	if err := c.do(ctx, http.MethodGet, "users/"+id+"/groups?max=100000", nil, &gs); err != nil {
		return nil, err
	}
	var names []string
	for _, g := range gs {
		names = append(names, g.Name)
	}
	return names, nil
}

// RemoveServiceAccount deletes a machine account and with it its password
// and tokens; one that does not exist is gone already. It never deletes a
// person's account.
func (c *Client) RemoveServiceAccount(ctx context.Context, username string) error {
	u, err := c.findUser(ctx, username)
	if err != nil || u == nil {
		return err
	}
	if !u.machine() {
		return fmt.Errorf("user %q is no service account: not removed", username)
	}
	return c.deleteGone(ctx, "users/"+u.ID)
}

// EnsureServiceAccount creates a machine account if it is missing (it
// signs in with a password the platform keeps, CreateAppPassword) and adds
// it to groups.
func (c *Client) EnsureServiceAccount(ctx context.Context, username string, groups ...string) error {
	u, err := c.findUser(ctx, username)
	if err != nil {
		return err
	}
	if u == nil {
		if _, err := c.create(ctx, "users", map[string]any{
			"username": username, "firstName": username, "enabled": true, "attributes": map[string][]string{machineAttr: {"true"}},
		}); err != nil {
			return err
		}
	} else if !u.machine() {
		return fmt.Errorf("user %q is a person, no service account", username)
	}
	for _, g := range groups {
		if err := c.EnsureGroup(ctx, g, username); err != nil {
			return err
		}
	}
	return nil
}

// RevokeAppPasswords makes the machine account's password one nobody
// knows, so none handed out before still signs in; an account that does
// not exist has none.
func (c *Client) RevokeAppPasswords(ctx context.Context, username string) error {
	u, err := c.findUser(ctx, username)
	if err != nil || u == nil {
		return err
	}
	if !u.machine() {
		return fmt.Errorf("user %q is a person, no service account", username)
	}
	if err := c.setPassword(ctx, u.ID, rand.Text()+rand.Text(), false); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, "users/"+u.ID+"/logout", nil, nil)
}

// CreateAppPassword sets a new random password of a machine account and
// returns it; the account signs in with it (password grant of the API's
// client). A person gets none: people sign in with their own password and
// second factor.
func (c *Client) CreateAppPassword(ctx context.Context, username string) (string, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return "", err
	}
	if !u.machine() {
		return "", fmt.Errorf("user %q: %w", username, ErrPerson)
	}
	password := rand.Text() + rand.Text()
	return password, c.setPassword(ctx, u.ID, password, false)
}
