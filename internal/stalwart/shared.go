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
		case a.Type == "Group" && strings.HasPrefix(a.Description, sharingMarker):
			// Not one yet (ShareMailbox).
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
	ids := []string{g.ID}
	// The person's mailbox it was made of, if it is not gone yet: its mail
	// would come back as a mailbox of theirs.
	for _, p := range readers {
		if b := p.before(); b.aside && b.Name == name {
			ids = append(ids, p.ID)
		}
	}
	if _, err := c.set(ctx, "Account", map[string]any{"destroy": ids}); err != nil {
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

// ErrSharing: the address leads to the shared mailbox, but not all mail of
// the person's mailbox is there yet. All of it is kept, and ShareMailbox
// goes on with it.
var ErrSharing = errors.New("the mailbox is shared, but not all its mail is over yet")

const (
	// sharingMarker starts the description of both accounts a mailbox on
	// its way to a shared one has: the group while it has no address yet, and
	// the person's once it lost its addresses. What they are called follows.
	sharingMarker = "cell-sharing:"
	// The names they have for that time.
	sharingSuffix = ".sharing"
	asideSuffix   = ".moving"
)

// before is the account as it was before setAside took its addresses.
func (a account) before() account {
	description, ok := strings.CutPrefix(a.Description, sharingMarker)
	if !ok || a.Type != "User" {
		return a
	}
	name := strings.TrimSuffix(a.Name, asideSuffix)
	a.Address = name + strings.TrimPrefix(a.Address, a.Name)
	a.Name, a.Description, a.aside = name, description, true
	a.Aliases = maps.Clone(a.Aliases)
	for k, x := range a.Aliases {
		x.Name = strings.TrimSuffix(x.Name, asideSuffix)
		a.Aliases[k] = x
	}
	return a
}

// setAside takes all addresses away from the account, in one change, and
// keeps in it what they were. Its mail stays.
func (c *Client) setAside(ctx context.Context, a account) error {
	as := map[string]alias{}
	for k, x := range a.Aliases {
		x.Name += asideSuffix
		as[k] = x
	}
	return c.rename(ctx, a.ID, a.Name+asideSuffix, sharingMarker+a.Description, as)
}

// rename gives an account its name, description and aliases in one change:
// mail goes either to all of them or to none.
func (c *Client) rename(ctx context.Context, id, name, description string, aliases map[string]alias) error {
	change := map[string]any{"name": name, "description": description}
	if description == "" {
		change["description"] = nil // it takes no empty one
	}
	if len(aliases) > 0 {
		change["aliases"] = aliases
	}
	_, err := c.set(ctx, "Account", map[string]any{"update": map[string]any{id: change}})
	return err
}

// sharingGroup is the group the mailbox name becomes: the shared mailbox if
// it has the address already, else the one mail is copied to before; nil
// without one.
func (c *Client) sharingGroup(ctx context.Context, name string) (*account, error) {
	domain, err := c.domainID(ctx)
	if err != nil {
		return nil, err
	}
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return nil, err
	}
	for _, n := range []string{name, name + sharingSuffix} {
		if i := slices.IndexFunc(all, func(a account) bool {
			return a.Type == "Group" && a.DomainID == domain && a.Name == n && (n == name || strings.HasPrefix(a.Description, sharingMarker))
		}); i >= 0 {
			return &all[i], nil
		}
	}
	return nil, nil
}

// ShareMailbox turns the person's mailbox name into a shared mailbox with
// the same addresses and all its folders and mail; description names it. The
// person's own mailbox and its mail passwords go.
//
// The mail is copied first, to a group nothing is delivered to, while the
// mailbox stays in use (E-1483). Only then the addresses change hands, what
// arrived meanwhile follows, and the person's mailbox goes last. So an error
// before leaves the mailbox as it was; one after is ErrSharing. Either way,
// also when this process ends, the next call goes on where this one stopped.
func (c *Client) ShareMailbox(ctx context.Context, name, description string) (Shared, error) {
	a, err := c.account(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return c.sharedNamed(ctx, name) // all done but the answer
	}
	if err != nil {
		return Shared{}, err
	}
	g, err := c.sharingGroup(ctx, name)
	if err != nil {
		return Shared{}, err
	}
	if g == nil {
		g = &account{Name: name + sharingSuffix, Description: sharingMarker + description}
		if g.ID, err = c.create(ctx, "Account", map[string]any{"@type": "Group", "name": g.Name, "domainId": a.DomainID, "description": g.Description}); err != nil {
			return Shared{}, err
		}
	}
	if a.aside && g.Name != name {
		// The last try ended between the two changes; it knew what to call it.
		description = strings.TrimPrefix(g.Description, sharingMarker)
	}
	back := func() error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		return c.rename(ctx, a.ID, a.Name, a.Description, a.Aliases)
	}
	if !a.aside {
		if _, err := c.copyMail(ctx, a.ID, g.ID); err != nil {
			return Shared{}, err
		}
		// As it is now: it may have got another address meanwhile.
		if a, err = c.account(ctx, name); err != nil {
			return Shared{}, err
		}
		if err := c.setAside(ctx, a); err != nil {
			_ = back() // it may have been done all the same
			return Shared{}, fmt.Errorf("taking the address from the person's mailbox: %w", err)
		}
	}
	if g.Name != name {
		if err := c.rename(ctx, g.ID, name, description, a.Aliases); err != nil {
			err = fmt.Errorf("giving the shared mailbox the address: %w", err)
			if berr := back(); berr != nil {
				return Shared{}, fmt.Errorf("%w: %w; the person's mailbox did not get it back: %w", ErrSharing, err, berr)
			}
			return Shared{}, err
		}
	}
	// Nothing more arrives in the person's mailbox, but a delivery may have
	// been under way: it goes once a look finds nothing new.
	for looks := 1; ; looks++ {
		n, err := c.copyMail(ctx, a.ID, g.ID)
		if err == nil && n > 0 && looks == 10 {
			err = errors.New("mail keeps coming into the person's mailbox")
		}
		if err != nil {
			return Shared{}, fmt.Errorf("%w: %w", ErrSharing, err)
		}
		if n == 0 {
			break
		}
	}
	if _, err := c.set(ctx, "Account", map[string]any{"destroy": []string{a.ID}}); err != nil {
		return Shared{}, fmt.Errorf("%w: removing the person's mailbox: %w", ErrSharing, err)
	}
	// The address is refused as a sender to everyone until fromScript knows
	// it; the platform's next pass applies it if this fails.
	if err := c.applyShared(ctx); err != nil && c.Log != nil {
		c.Log.Error("who sends as a mailbox that became shared", "name", name, "error", err)
	}
	return c.sharedNamed(ctx, name)
}

// copyMail copies what the account to lacks of the mail of from, folder by
// folder, and says how many messages those were. What is there is told by
// MessageKey and not read again.
func (c *Client) copyMail(ctx context.Context, from, to string) (int, error) {
	download, _, err := c.blobPaths(ctx)
	if err != nil {
		return 0, err
	}
	folders, err := c.Folders(ctx, from)
	if err != nil {
		return 0, err
	}
	n := 0
	// By the folder it goes to: two may end in the same one.
	have := map[string]map[MessageKey]int{}
	for _, f := range folders {
		id, err := c.EnsureFolder(ctx, to, f.Path, f.Role)
		if err != nil {
			return n, err
		}
		if have[id] == nil {
			if have[id], err = c.Held(ctx, to, id); err != nil {
				return n, err
			}
		}
		if err := c.eachStored(ctx, from, f.ID, func(e stored) error {
			if k := (MessageKey{Received: e.Received.Unix(), Size: e.Size}); have[id][k] > 0 {
				have[id][k]--
				return nil
			}
			raw, err := c.blob(ctx, download, from, e.BlobID)
			if err != nil {
				return err
			}
			n++
			return c.Import(ctx, to, id, e.message(), raw)
		}); err != nil {
			return n, fmt.Errorf("copying %s: %w", f.Path, err)
		}
	}
	return n, nil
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
