package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mailbox is one person's mailbox on the cell's domain.
type Mailbox struct {
	Name        string     `json:"name"`
	Address     string     `json:"address"`
	Description string     `json:"description"`
	Created     time.Time  `json:"created"`
	Used        int64      `json:"used"`
	Passwords   []Password `json:"passwords"`
	// Sharing: it is on its way to a shared mailbox (ShareMailbox), whose
	// address no longer leads here. Its last mail is not over there yet.
	Sharing bool `json:"-"`
}

// Password is an app password a mail client logs in with. Its secret is
// shown only when it is made.
type Password struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	Created     time.Time `json:"created"`
}

type account struct {
	ID          string    `json:"id"`
	Type        string    `json:"@type"`
	Name        string    `json:"name"`
	DomainID    string    `json:"domainId"`
	Description string    `json:"description"`
	Created     time.Time `json:"createdAt"`
	Used        int64     `json:"usedDiskQuota"`
	Address     string    `json:"emailAddress"`
	// Members are the shared mailboxes (group accounts) a person reads
	// (E-573).
	Members map[string]bool `json:"memberGroupIds"`
	// Aliases are further addresses it gets mail to (AddAliases).
	Aliases     map[string]alias `json:"aliases"`
	Credentials map[string]struct {
		ID          string    `json:"credentialId"`
		Type        string    `json:"@type"`
		Description string    `json:"description"`
		Created     time.Time `json:"createdAt"`
	} `json:"credentials"`
	// aside: ShareMailbox took its addresses away (setAside); the fields
	// say what it had before.
	aside bool
}

type alias struct {
	Name     string `json:"name"`
	DomainID string `json:"domainId"`
	Enable   bool   `json:"enable"`
}

func (a account) mailbox() Mailbox {
	m := Mailbox{Name: a.Name, Address: a.Address, Description: a.Description, Created: a.Created, Used: a.Used, Passwords: []Password{}, Sharing: a.aside}
	for _, c := range a.Credentials {
		if c.Type == "AppPassword" {
			m.Passwords = append(m.Passwords, Password{ID: c.ID, Description: c.Description, Created: c.Created})
		}
	}
	sort.Slice(m.Passwords, func(i, j int) bool { return m.Passwords[i].Created.Before(m.Passwords[j].Created) })
	return m
}

// accounts are the people's accounts on the cell's domain, apps' aside
// (E-341).
func (c *Client) accounts(ctx context.Context) ([]account, error) {
	domain, err := c.domainID(ctx)
	if err != nil || domain == "" {
		return nil, err
	}
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return nil, err
	}
	var out []account
	for _, a := range all {
		if a.Type == "User" && a.DomainID == domain && !a.isApp() {
			out = append(out, a)
		}
	}
	for i, a := range out {
		// One another account took the name of meanwhile keeps the name it
		// has now: whoever removes that one must not hit this one's mail.
		if b := a.before(); b.aside && !slices.ContainsFunc(out, func(o account) bool { return o.Name == b.Name }) {
			out[i] = b
		}
	}
	return out, nil
}

func (c *Client) account(ctx context.Context, name string) (account, error) {
	as, err := c.accounts(ctx)
	if errors.Is(err, ErrAsleep) {
		return account{}, ErrNotFound // it holds none
	}
	if err != nil {
		return account{}, err
	}
	for _, a := range as {
		if a.Name == name {
			return a, nil
		}
	}
	return account{}, ErrNotFound
}

// List returns the mailboxes by name.
func (c *Client) List(ctx context.Context) ([]Mailbox, error) {
	as, err := c.accounts(ctx)
	if errors.Is(err, ErrAsleep) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Mailbox, 0, len(as))
	for _, a := range as {
		out = append(out, a.mailbox())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Create makes the mailbox <name>@<domain>; description is the person's
// name. It has no password until AddPassword.
func (c *Client) Create(ctx context.Context, name, description string) (Mailbox, error) {
	domain, err := c.domainID(ctx)
	if err != nil {
		return Mailbox{}, err
	}
	if domain == "" {
		return Mailbox{}, ErrNotReady
	}
	if strings.HasPrefix(description, appMarker) || strings.HasPrefix(description, assistantMarker) || strings.HasPrefix(description, sharingMarker) {
		return Mailbox{}, fmt.Errorf("a person's name may not start with %q: it marks a mail account of the cell's own", description[:strings.Index(description, ":")+1])
	}
	id, err := c.create(ctx, "Account", map[string]any{"@type": "User", "name": name, "domainId": domain, "description": description})
	if err != nil {
		return Mailbox{}, err
	}
	a, err := c.account(ctx, name)
	if err != nil {
		// The caller cannot note a mailbox it never saw: take it back.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if _, rerr := c.set(ctx, "Account", map[string]any{"destroy": []string{id}}); rerr != nil {
			err = fmt.Errorf("%w; the new mailbox stays: %v", err, rerr)
		}
		return Mailbox{}, err
	}
	return a.mailbox(), nil
}

// AddAliases lets mail to further names of the mail domain reach the
// mailbox name, a person's or a shared one. What it has already stays.
func (c *Client) AddAliases(ctx context.Context, name string, aliases []string) error {
	domain, err := c.domainID(ctx)
	if err != nil {
		return err
	}
	if domain == "" {
		return ErrNotReady
	}
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(a account) bool { return a.Name == name && a.DomainID == domain && !a.isApp() })
	if i < 0 {
		return ErrNotFound
	}
	set := map[string]any{}
	for _, a := range all[i].Aliases {
		set[strconv.Itoa(len(set))] = a
		aliases = slices.DeleteFunc(slices.Clone(aliases), func(n string) bool { return n == a.Name && a.DomainID == domain })
	}
	if len(aliases) == 0 {
		return nil
	}
	for _, n := range aliases {
		set[strconv.Itoa(len(set))] = alias{Name: n, DomainID: domain, Enable: true}
	}
	_, err = c.set(ctx, "Account", map[string]any{"update": map[string]any{all[i].ID: map[string]any{"aliases": set}}})
	return err
}

// Remove deletes the mailbox and the mail in it, also what was copied of it
// for a shared one that never came to be. One whose address the shared
// mailbox has already is ErrSharing: ShareMailbox removes it once all its mail
// is over there.
func (c *Client) Remove(ctx context.Context, name string) error {
	a, err := c.account(ctx, name)
	if err != nil {
		return err
	}
	g, err := c.sharingGroup(ctx, name)
	if err != nil {
		return err
	}
	if a.aside && g != nil && g.Name == name {
		return fmt.Errorf("%w: it goes once it is", ErrSharing)
	}
	ids := []string{a.ID}
	if g != nil && g.Name != name {
		ids = append(ids, g.ID)
	}
	_, err = c.set(ctx, "Account", map[string]any{"destroy": ids})
	return err
}

// AddPassword makes an app password for the mailbox and returns its secret,
// which the server shows only this once. ErrFull when the mailbox holds as
// many as the server allows.
func (c *Client) AddPassword(ctx context.Context, name, description string) (Password, string, error) {
	a, err := c.account(ctx, name)
	if err != nil {
		return Password{}, "", err
	}
	r, err := c.set(ctx, "AppPassword", map[string]any{"accountId": a.ID, "create": map[string]any{"p": map[string]any{"description": description}}})
	if err != nil {
		return Password{}, "", err
	}
	var made struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(r.Created["p"], &made); err != nil || made.ID == "" || made.Secret == "" {
		return Password{}, "", errors.New("mail server: AppPassword: created without an id or secret")
	}
	return Password{ID: made.ID, Description: description, Created: time.Now().UTC().Truncate(time.Second)}, made.Secret, nil
}

// RemovePassword takes one app password away.
func (c *Client) RemovePassword(ctx context.Context, name, id string) error {
	a, err := c.account(ctx, name)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(a.mailbox().Passwords, func(p Password) bool { return p.ID == id }) {
		return ErrNotFound
	}
	_, err = c.set(ctx, "AppPassword", map[string]any{"accountId": a.ID, "destroy": []string{id}})
	return err
}

// RevokePasswords takes all app passwords of the mailboxes names away, so
// no mail client gets in; the mail stays. A name without a mailbox has
// nothing to revoke. It reads the accounts once for all names and revokes
// at most revokeAtOnce mailboxes at a time, so a mailbox that does not
// answer holds up only its own slot. It returns the names it could not
// revoke, each with its error.
func (c *Client) RevokePasswords(ctx context.Context, names ...string) map[string]error {
	failed := map[string]error{}
	as, err := c.accounts(ctx)
	if errors.Is(err, ErrAsleep) {
		return failed
	}
	if err != nil {
		for _, name := range names {
			failed[name] = err
		}
		return failed
	}
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		slot = make(chan struct{}, revokeAtOnce)
	)
	// A new order each call: mailboxes that do not answer cannot keep the
	// same others from a slot call after call.
	names = slices.Clone(names)
	rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	for _, name := range names {
		i := slices.IndexFunc(as, func(a account) bool { return a.Name == name })
		if i < 0 {
			continue
		}
		ids := []string{}
		for _, p := range as[i].mailbox().Passwords {
			ids = append(ids, p.ID)
		}
		if len(ids) == 0 {
			continue
		}
		slot <- struct{}{}
		wg.Go(func() {
			defer func() { <-slot }()
			if _, err := c.set(ctx, "AppPassword", map[string]any{"accountId": as[i].ID, "destroy": ids}); err != nil {
				mu.Lock()
				defer mu.Unlock()
				failed[name] = fmt.Errorf("revoking the mail passwords of %s: %w", name, err)
			}
		})
	}
	wg.Wait()
	return failed
}

// revokeAtOnce is how many mailboxes RevokePasswords revokes at a time.
const revokeAtOnce = 4

// Postmaster and Abuse are the mailing lists that reach the admins
// (E-273): what other mail servers send about the cell.
const (
	Postmaster = "postmaster"
	Abuse      = "abuse"
)

type mailingList struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	DomainID   string          `json:"domainId"`
	Recipients map[string]bool `json:"recipients"`
	Aliases    map[string]any  `json:"aliases"`
}

// mailingList is the list of the name on the cell's domain, nil without one.
func (c *Client) mailingList(ctx context.Context, domain, name string) (*mailingList, error) {
	var ls []mailingList
	if err := c.list(ctx, "MailingList", map[string]any{"properties": []string{"name", "domainId", "recipients", "aliases"}}, &ls); err != nil {
		return nil, err
	}
	for _, l := range ls {
		if l.Name == name && l.DomainID == domain {
			return &l, nil
		}
	}
	return nil, nil
}

// AdminMail is who gets the mail to the list of the name (Postmaster or
// Abuse), sorted; none while the list is not there.
func (c *Client) AdminMail(ctx context.Context, name string) ([]string, error) {
	domain, err := c.domainID(ctx)
	if errors.Is(err, ErrAsleep) {
		err = nil
	}
	if err != nil || domain == "" {
		return []string{}, err
	}
	l, err := c.mailingList(ctx, domain, name)
	out := []string{}
	if l != nil {
		for a, on := range l.Recipients {
			if on {
				out = append(out, a)
			}
		}
	}
	slices.Sort(out)
	return out, err
}

// SetAdminMail sends the mail to the list of the name to these addresses,
// changing the list only where it differs; a list has no other address.
// With none it removes the list: the server then refuses that mail
// instead of keeping it for nobody.
func (c *Client) SetAdminMail(ctx context.Context, name string, to []string) error {
	domain, err := c.domainID(ctx)
	if errors.Is(err, ErrAsleep) && len(to) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	if domain == "" {
		return ErrNotReady
	}
	l, err := c.mailingList(ctx, domain, name)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, a := range to {
		want[a] = true
	}
	switch {
	case l == nil && len(want) == 0:
		return nil
	case l == nil:
		_, err = c.create(ctx, "MailingList", map[string]any{"name": name, "domainId": domain,
			"description": "The cell's admins", "recipients": want, "aliases": map[string]any{}})
	case len(want) == 0:
		_, err = c.set(ctx, "MailingList", map[string]any{"destroy": []string{l.ID}})
	case !maps.Equal(l.Recipients, want) || len(l.Aliases) > 0:
		_, err = c.set(ctx, "MailingList", map[string]any{"update": map[string]any{l.ID: map[string]any{"recipients": want, "aliases": map[string]any{}}}})
	}
	return err
}

// Nobodys are those of names no mail reaches on the cell's domain: neither
// somebody's mailbox nor a shared one, an app's or a list has it, and none has
// it as a further name. What follows a + is the reader's own.
func (c *Client) Nobodys(ctx context.Context, names []string) ([]string, error) {
	domain, err := c.domainID(ctx)
	if err != nil || domain == "" {
		return nil, err
	}
	var as []account
	if err := c.list(ctx, "Account", nil, &as); err != nil {
		return nil, err
	}
	var ls []struct {
		Name     string           `json:"name"`
		DomainID string           `json:"domainId"`
		Aliases  map[string]alias `json:"aliases"`
	}
	if err := c.list(ctx, "MailingList", map[string]any{"properties": []string{"name", "domainId", "aliases"}}, &ls); err != nil {
		return nil, err
	}
	has := map[string]bool{}
	note := func(name, at string, more map[string]alias) {
		if at == domain {
			has[strings.ToLower(name)] = true
		}
		for _, a := range more {
			if a.DomainID == domain {
				has[strings.ToLower(a.Name)] = true
			}
		}
	}
	for _, a := range as {
		note(a.Name, a.DomainID, a.Aliases)
	}
	for _, l := range ls {
		note(l.Name, l.DomainID, l.Aliases)
	}
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		n, _, _ = strings.Cut(strings.ToLower(n), "+")
		return has[n]
	}), nil
}
