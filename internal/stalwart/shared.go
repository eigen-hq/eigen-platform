package stalwart

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
)

// Shared mailboxes (E-573): an address several people read and send from,
// each with their own login. An app reads and answers one the same way,
// with the account it sends mail with (E-985). On the server a shared mailbox is a group
// account on the mail domain with its own store; mail to its address lands
// there. The people who read it are the group's members: their own login
// shows its folders in the shared namespace (RFC 2342) as "Shared
// Folders/<address>/...", with full rights (RFC 4314), and lets them use
// its address as the envelope sender (mustMatchSender). Who of them may
// send as it is narrowed by fromScript.

// Shared is a shared mailbox and who reads it now.
type Shared struct {
	Name        string    `json:"name"`
	Address     string    `json:"address"`
	Description string    `json:"description"`
	Created     time.Time `json:"created"`
	Used        int64     `json:"used"`
	// Readers are the names of the people's mailboxes and the apps that
	// read it.
	Readers []string `json:"readers"`
}

// SharedAccess is who uses a shared mailbox, by the names of their own
// mailboxes, or of the app: both are names of accounts on one domain, so
// no app has a person's. Senders send as its address; a sender who does not read it
// does not send either: the server lets only readers use the address.
type SharedAccess struct {
	Readers, Senders []string
}

// SharedFolders is the prefix of the shared namespace the server shows
// people (RFC 2342); a shared mailbox's folders follow under its address.
const SharedFolders = "Shared Folders"

// groups are the group accounts on the mail domain, the shared mailboxes,
// and the accounts that can read one: people's mailboxes and apps, never an
// assistant, which hears its person alone (E-505).
func (c *Client) groups(ctx context.Context) (domain string, groups, readers []account, err error) {
	domain, err = c.domainID(ctx)
	if err != nil || domain == "" {
		return domain, nil, nil, err
	}
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return domain, nil, nil, err
	}
	for _, a := range all {
		switch {
		case a.DomainID != domain:
		case a.Type == "Group":
			groups = append(groups, a)
		case a.Type == "User" && !a.isAssistant():
			readers = append(readers, a)
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	return domain, groups, readers, nil
}

func (g account) shared(readers []account) Shared {
	s := Shared{Name: g.Name, Address: g.Address, Description: g.Description, Created: g.Created, Used: g.Used, Readers: []string{}}
	for _, p := range readers {
		if p.Members[g.ID] {
			s.Readers = append(s.Readers, p.Name)
		}
	}
	slices.Sort(s.Readers)
	return s
}

// ListShared returns the shared mailboxes by name.
func (c *Client) ListShared(ctx context.Context) ([]Shared, error) {
	_, groups, readers, err := c.groups(ctx)
	if errors.Is(err, ErrAsleep) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Shared, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.shared(readers))
	}
	return out, nil
}

// CreateShared makes the shared mailbox <name>@<domain>, read by nobody
// yet; description is what people call it, such as "Contact".
func (c *Client) CreateShared(ctx context.Context, name, description string) (Shared, error) {
	domain, err := c.domainID(ctx)
	if err != nil {
		return Shared{}, err
	}
	if domain == "" {
		return Shared{}, ErrNotReady
	}
	if _, err := c.create(ctx, "Account", map[string]any{"@type": "Group", "name": name, "domainId": domain, "description": description}); err != nil {
		return Shared{}, err
	}
	// The new address is refused to everyone until fromScript knows it.
	if err := c.applyShared(ctx); err != nil {
		return Shared{}, err
	}
	return c.sharedNamed(ctx, name)
}

func (c *Client) sharedNamed(ctx context.Context, name string) (Shared, error) {
	list, err := c.ListShared(ctx)
	if err != nil {
		return Shared{}, err
	}
	if i := slices.IndexFunc(list, func(s Shared) bool { return s.Name == name }); i >= 0 {
		return list[i], nil
	}
	return Shared{}, ErrNotFound
}

// RemoveShared deletes the shared mailbox and the mail in it; its readers
// lose it at once.
func (c *Client) RemoveShared(ctx context.Context, name string) error {
	_, groups, readers, err := c.groups(ctx)
	if errors.Is(err, ErrAsleep) {
		return ErrNotFound // it holds none
	}
	if err != nil {
		return err
	}
	i := slices.IndexFunc(groups, func(g account) bool { return g.Name == name })
	if i < 0 {
		return ErrNotFound
	}
	g := groups[i]
	for _, p := range readers {
		if p.Members[g.ID] {
			if err := c.setMembers(ctx, p, without(p.Members, g.ID)); err != nil {
				return err
			}
		}
	}
	if _, err := c.set(ctx, "Account", map[string]any{"destroy": []string{g.ID}}); err != nil {
		return err
	}
	return c.applyShared(ctx)
}

func without(m map[string]bool, id string) map[string]bool {
	out := maps.Clone(m)
	delete(out, id)
	return out
}

func (c *Client) setMembers(ctx context.Context, p account, ids map[string]bool) error {
	if ids == nil {
		ids = map[string]bool{}
	}
	_, err := c.set(ctx, "Account", map[string]any{"update": map[string]any{p.ID: map[string]any{"memberGroupIds": ids}}})
	if err != nil {
		return fmt.Errorf("who reads the shared mailboxes, for %s: %w", p.Name, err)
	}
	return nil
}

// ShareMailbox turns the person's mailbox name into a shared mailbox of
// the same address, with all its folders and mail; description names it.
// The person's own mailbox and its mail passwords go. Mail that arrives
// meanwhile lands in the shared mailbox.
func (c *Client) ShareMailbox(ctx context.Context, name, description string) (Shared, error) {
	a, err := c.account(ctx, name)
	if err != nil {
		return Shared{}, err
	}
	// The address moves to the new mailbox; the old one keeps the mail
	// under a name nobody can take: a dot ends no address (RFC 5322).
	away := name + ".moving"
	if _, err := c.set(ctx, "Account", map[string]any{"update": map[string]any{a.ID: map[string]any{"name": away}}}); err != nil {
		return Shared{}, fmt.Errorf("making room for the shared mailbox: %w", err)
	}
	back := func(cause error) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := c.RemoveShared(ctx, name); err != nil && !errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w; the mail stays in the person's mailbox, renamed to %s: %v", cause, away, err)
		}
		if _, err := c.set(ctx, "Account", map[string]any{"update": map[string]any{a.ID: map[string]any{"name": name}}}); err != nil {
			return fmt.Errorf("%w; the mail stays in the person's mailbox, renamed to %s: %v", cause, away, err)
		}
		return cause
	}
	s, err := c.CreateShared(ctx, name, description)
	if err != nil {
		return Shared{}, back(err)
	}
	g, err := c.groupID(ctx, name)
	if err != nil {
		return Shared{}, back(err)
	}
	folders, err := c.Folders(ctx, a.ID)
	if err != nil {
		return Shared{}, back(err)
	}
	for _, f := range folders {
		to, err := c.EnsureFolder(ctx, g, f.Path, f.Role)
		if err != nil {
			return Shared{}, back(err)
		}
		if err := c.EachMessage(ctx, a.ID, f.ID, func(m Message, raw []byte) error { return c.Import(ctx, g, to, m, raw) }); err != nil {
			return Shared{}, back(fmt.Errorf("copying %s: %w", f.Path, err))
		}
	}
	if _, err := c.set(ctx, "Account", map[string]any{"destroy": []string{a.ID}}); err != nil {
		return Shared{}, fmt.Errorf("the shared mailbox holds all mail, but the person's mailbox stays as %s: %w", away, err)
	}
	return c.sharedNamedOr(ctx, name, s)
}

func (c *Client) sharedNamedOr(ctx context.Context, name string, s Shared) (Shared, error) {
	if got, err := c.sharedNamed(ctx, name); err == nil {
		return got, nil
	}
	return s, nil
}

func (c *Client) groupID(ctx context.Context, name string) (string, error) {
	_, groups, _, err := c.groups(ctx)
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(groups, func(g account) bool { return g.Name == name }); i >= 0 {
		return groups[i].ID, nil
	}
	return "", ErrNotFound
}

// SetShared makes access, by shared mailbox name, who reads and sends as
// each: accounts that read none lose their membership, and the
// senders' rule follows. Until the first call the server refuses every
// shared address as a sender (fail closed); Setup keeps the last access.
func (c *Client) SetShared(ctx context.Context, access map[string]SharedAccess) error {
	access = maps.Clone(access)
	if access == nil {
		access = map[string]SharedAccess{}
	}
	c.mu.Lock()
	c.access = access
	c.mu.Unlock()
	return c.applyShared(ctx)
}

// applyShared brings memberships and the senders' rule to c.access, and
// reloads the settings when the rule changed (noReply).
func (c *Client) applyShared(ctx context.Context) error {
	_, groups, readers, err := c.groups(ctx)
	if errors.Is(err, ErrAsleep) {
		return nil // Setup applies it once the server runs
	}
	if err != nil {
		return err
	}
	c.mu.Lock()
	access := c.access
	known := access != nil
	c.mu.Unlock()
	if known {
		for _, p := range readers {
			want := map[string]bool{}
			for _, g := range groups {
				if slices.Contains(access[g.Name].Readers, p.Name) {
					want[g.ID] = true
				}
			}
			if !maps.Equal(want, p.Members) && (len(want) > 0 || len(p.Members) > 0) {
				if err := c.setMembers(ctx, p, want); err != nil {
					return err
				}
			}
		}
	}
	return c.noReply(ctx)
}

// sharedSenders is a shared address and the addresses that may send as
// it.
type sharedSenders struct {
	address string
	senders []string
}

// sendersOf is, per shared mailbox, the addresses of the people and apps
// that read it and may send as it.
func sendersOf(groups, readers []account, access map[string]SharedAccess) []sharedSenders {
	out := []sharedSenders{}
	for _, g := range groups {
		if g.Address == "" {
			continue
		}
		s := sharedSenders{address: strings.ToLower(g.Address), senders: []string{}}
		a := access[g.Name]
		for _, p := range readers {
			if p.Address != "" && slices.Contains(a.Senders, p.Name) && slices.Contains(a.Readers, p.Name) {
				s.senders = append(s.senders, strings.ToLower(p.Address))
			}
		}
		slices.Sort(s.senders)
		out = append(out, s)
	}
	return out
}
