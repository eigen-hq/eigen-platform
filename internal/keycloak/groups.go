package keycloak

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode"
)

type Group struct {
	// Name is how the platform and the apps know the group. It never
	// changes: access, budgets and rules name it.
	Name string
	// Title is what people call it, such as "Büro" (E-911); a group
	// without one is called by its name.
	Title   string
	Members []string
	// Kind is KindDepartment, KindTeam or empty for a plain group.
	Kind string
	// Parent is the group whose apps this one may use: a team's department.
	Parent string
	// App is the app that opens to the group's people one by one (E-1137):
	// the platform keeps such a group itself, it is none of the company's.
	App string
}

// Departments and teams. Keycloak nests groups and passes role mappings
// down, so a team may use its department's apps. The platform keeps it to
// two levels: a department has no parent, a team has exactly one, a
// department. Groups are known by name, so a name is unique at every level.

const (
	KindDepartment = "department"
	KindTeam       = "team"
	// kindAttr is the group attribute that holds the kind; none is a plain group.
	kindAttr = "cell-kind"
	// titleAttr is the group attribute that holds what people call it.
	titleAttr = "cell-title"
	// appAttr is the group attribute that holds whose single people it has.
	appAttr = "cell-app"
)

// ErrStructure is returned for a department or team that breaks the two
// levels.
var ErrStructure = errors.New("a team belongs to one department, a department to none, and a department with teams stays one")

// kgroup is a group as the admin API returns it.
type kgroup struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Path       string              `json:"path"`
	ParentID   string              `json:"parentId"`
	Attributes map[string][]string `json:"attributes"`
	// Below counts the groups below it; nil when the answer leaves it out.
	Below *int `json:"subGroupCount"`
}

func (g kgroup) kind() string {
	if k := g.Attributes[kindAttr]; len(k) > 0 && (k[0] == KindDepartment || k[0] == KindTeam) {
		return k[0]
	}
	return ""
}

func (g kgroup) app() string {
	if a := g.Attributes[appAttr]; len(a) > 0 {
		return a[0]
	}
	return ""
}

func (g kgroup) title() string {
	if t := g.Attributes[titleAttr]; len(t) > 0 && t[0] != "" {
		return t[0]
	}
	return g.Name
}

// titleFree reports whether no other group goes by the title: two of the
// same name are one too many for a person who picks from a list.
func titleFree(all []kgroup, name, title string) error {
	if strings.ContainsFunc(title, unicode.IsControl) {
		return fmt.Errorf("title %q: %w", title, ErrInvalidName)
	}
	if slices.ContainsFunc(all, func(g kgroup) bool { return g.Name != name && strings.EqualFold(g.title(), title) }) {
		return fmt.Errorf("a group called %q exists: %w", title, ErrExists)
	}
	return nil
}

// groups reads every group of the realm, those below others included.
func (c *Client) groups(ctx context.Context) ([]kgroup, error) {
	var top []kgroup
	if err := c.do(ctx, http.MethodGet, "groups?briefRepresentation=false&max=100000", nil, &top); err != nil {
		return nil, err
	}
	var all []kgroup
	var walk func([]kgroup) error
	walk = func(gs []kgroup) error {
		for _, g := range gs {
			all = append(all, g)
			if g.Below != nil && *g.Below == 0 {
				continue
			}
			var children []kgroup
			if err := c.do(ctx, http.MethodGet, "groups/"+g.ID+"/children?briefRepresentation=false&max=100000", nil, &children); err != nil {
				return err
			}
			if err := walk(children); err != nil {
				return err
			}
		}
		return nil
	}
	return all, walk(top)
}

// GroupParents maps each group's name to its parent's (a team's
// department), empty for a group at the top: who counts as a department's
// member without its members (E-545).
func (c *Client) GroupParents(ctx context.Context) (map[string]string, error) {
	all, err := c.groups(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, g := range all {
		names[g.ID] = g.Name
	}
	out := map[string]string{}
	for _, g := range all {
		out[g.Name] = names[g.ParentID]
	}
	return out, nil
}

// members are a group's direct members, hidden accounts left out.
func (c *Client) members(ctx context.Context, groupID string) ([]kuser, error) {
	var us []kuser
	if err := c.do(ctx, http.MethodGet, "groups/"+groupID+"/members?briefRepresentation=true&max=100000", nil, &us); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(us, func(u kuser) bool { return hiddenUser(u.Username) }), nil
}

// membersOf are the direct members of each group, in the groups' order.
func (c *Client) membersOf(ctx context.Context, groups []kgroup) ([][]kuser, error) {
	return each(ctx, groups, func(ctx context.Context, g kgroup) ([]kuser, error) { return c.members(ctx, g.ID) })
}

// grantsSuperuser reports whether the group or one of its ancestors holds
// realm-admin (supers): Keycloak passes role mappings down to every
// descendant group. A parent missing from the list counts as granting it.
func grantsSuperuser(all []kgroup, g kgroup, supers map[string]bool) bool {
	for range len(all) + 1 {
		if supers[g.ID] {
			return true
		}
		if g.ParentID == "" {
			return false
		}
		i := slices.IndexFunc(all, func(p kgroup) bool { return p.ID == g.ParentID })
		if i < 0 {
			return true
		}
		g = all[i]
	}
	return true
}

func byName(all []kgroup, name string) (kgroup, bool) {
	i := slices.IndexFunc(all, func(g kgroup) bool { return g.Name == name })
	if i < 0 {
		return kgroup{}, false
	}
	return all[i], true
}

// memberGroup finds a group whose members the API may change: none that
// makes its members superusers, itself or through a parent group.
func (c *Client) memberGroup(ctx context.Context, name string) (kgroup, error) {
	all, err := c.groups(ctx)
	if err != nil {
		return kgroup{}, err
	}
	g, ok := byName(all, name)
	if !ok {
		return kgroup{}, fmt.Errorf("group %q: %w", name, ErrNotFound)
	}
	_, supers, err := c.superusers(ctx)
	if err != nil {
		return kgroup{}, err
	}
	if grantsSuperuser(all, g, supers) {
		return kgroup{}, fmt.Errorf("group %q: %w", name, ErrSuperuser)
	}
	return g, nil
}

func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	all, err := c.groups(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, g := range all {
		names[g.ID] = g.Name
	}
	members, err := c.membersOf(ctx, all)
	if err != nil {
		return nil, err
	}
	groups := make([]Group, 0, len(all))
	for i, g := range all {
		out := Group{Name: g.Name, Title: g.title(), Kind: g.kind(), Parent: names[g.ParentID], App: g.app(), Members: []string{}}
		for _, u := range members[i] {
			out.Members = append(out.Members, u.Username)
		}
		groups = append(groups, out)
	}
	return groups, nil
}

// group reads one group as ListGroups shows it.
func (c *Client) group(ctx context.Context, name string) (Group, error) {
	groups, err := c.ListGroups(ctx)
	if err != nil {
		return Group{}, err
	}
	for _, g := range groups {
		if g.Name == name {
			return g, nil
		}
	}
	return Group{}, fmt.Errorf("group %q: %w", name, ErrNotFound)
}

// structure checks a group's new kind and parent and returns the parent
// (zero for none) and the attributes to write. g is nil for a new group.
// The caller holds LockStructure.
func (c *Client) structure(ctx context.Context, all []kgroup, name string, g *kgroup, kind, parent string) (kgroup, map[string][]string, error) {
	if kind != "" && kind != KindDepartment && kind != KindTeam || (kind == KindTeam) != (parent != "") || parent == name {
		return kgroup{}, nil, fmt.Errorf("group %q: %w", name, ErrStructure)
	}
	// The role groups open the console and the mesh: nothing nests in or
	// under them, or their access would pass down.
	if strings.HasPrefix(name, "cell-") || strings.HasPrefix(parent, "cell-") {
		return kgroup{}, nil, fmt.Errorf("group %q: %w", name, ErrReserved)
	}
	attrs := map[string][]string{}
	if g != nil {
		for k, v := range g.Attributes {
			attrs[k] = v
		}
		if kind != KindDepartment && slices.ContainsFunc(all, func(o kgroup) bool { return o.ParentID == g.ID }) {
			return kgroup{}, nil, fmt.Errorf("group %q has teams: %w", name, ErrStructure)
		}
	}
	var p kgroup
	if parent != "" {
		var err error
		if p, err = c.memberGroup(ctx, parent); err != nil {
			return kgroup{}, nil, err
		}
		if p.kind() != KindDepartment {
			return kgroup{}, nil, fmt.Errorf("%q is no department: %w", parent, ErrStructure)
		}
	}
	if kind == "" {
		delete(attrs, kindAttr)
	} else {
		attrs[kindAttr] = []string{kind}
	}
	return p, attrs, nil
}

// CreateGroup creates a group; a kind and parent make it a department or
// team in the same call.
func (c *Client) CreateGroup(ctx context.Context, g Group) (Group, error) {
	if strings.ContainsFunc(g.Name, unicode.IsControl) {
		return Group{}, fmt.Errorf("group %q: %w", g.Name, ErrInvalidName)
	}
	name := strings.TrimSpace(g.Name)
	// LockStructure keeps two changes from building three levels, a cycle
	// or two groups of one name.
	unlock, err := c.lock(ctx, LockStructure)
	if err != nil {
		return Group{}, err
	}
	defer unlock()
	all, err := c.groups(ctx)
	if err != nil {
		return Group{}, err
	}
	if _, ok := byName(all, name); ok {
		return Group{}, fmt.Errorf("a group named %q exists: %w", name, ErrExists)
	}
	title := cmp.Or(strings.TrimSpace(g.Title), name)
	if err := titleFree(all, name, title); err != nil {
		return Group{}, err
	}
	attrs := map[string][]string{}
	obj := map[string]any{"name": name, "attributes": attrs}
	path := "groups"
	if g.Kind != "" || g.Parent != "" {
		p, kind, err := c.structure(ctx, all, name, nil, g.Kind, g.Parent)
		if err != nil {
			return Group{}, err
		}
		maps.Copy(attrs, kind)
		if p.ID != "" {
			path = "groups/" + p.ID + "/children"
		}
	}
	if title != name {
		attrs[titleAttr] = []string{title}
	}
	if g.App != "" {
		attrs[appAttr] = []string{g.App}
	}
	if _, err := c.create(ctx, path, obj); err != nil {
		return Group{}, err
	}
	return Group{Name: name, Title: title, Kind: g.Kind, Parent: g.Parent, App: g.App, Members: []string{}}, nil
}

// RenameGroup changes what people call a group. Its name stays, so access,
// members and rules stay with it.
func (c *Client) RenameGroup(ctx context.Context, name, title string) (Group, error) {
	if strings.HasPrefix(name, "cell-") {
		return Group{}, fmt.Errorf("group %q: %w", name, ErrReserved)
	}
	unlock, err := c.lock(ctx, LockStructure)
	if err != nil {
		return Group{}, err
	}
	defer unlock()
	g, err := c.memberGroup(ctx, name)
	if err != nil {
		return Group{}, err
	}
	all, err := c.groups(ctx)
	if err != nil {
		return Group{}, err
	}
	title = cmp.Or(strings.TrimSpace(title), name)
	if err := titleFree(all, name, title); err != nil {
		return Group{}, err
	}
	attrs := maps.Clone(g.Attributes)
	if attrs == nil {
		attrs = map[string][]string{}
	}
	attrs[titleAttr] = []string{title}
	if err := c.do(ctx, http.MethodPut, "groups/"+g.ID, map[string]any{"name": g.Name, "attributes": attrs}, nil); err != nil {
		return Group{}, err
	}
	return c.group(ctx, name)
}

// SetGroupStructure makes a group a department, a team of a department, or
// a plain group again.
func (c *Client) SetGroupStructure(ctx context.Context, name, kind, parent string) (Group, error) {
	unlock, err := c.lock(ctx, LockStructure)
	if err != nil {
		return Group{}, err
	}
	defer unlock()
	g, err := c.memberGroup(ctx, name)
	if err != nil {
		return Group{}, err
	}
	all, err := c.groups(ctx)
	if err != nil {
		return Group{}, err
	}
	p, attrs, err := c.structure(ctx, all, name, &g, kind, parent)
	if err != nil {
		return Group{}, err
	}
	if p.ID != g.ParentID {
		// Moving keeps the id, so members and role mappings stay.
		to := "groups"
		if p.ID != "" {
			to = "groups/" + p.ID + "/children"
		}
		if err := c.do(ctx, http.MethodPost, to, map[string]any{"id": g.ID, "name": g.Name}, nil); err != nil {
			return Group{}, err
		}
		// Its members may have lost a service of the department they left (E-270).
		if g.ParentID != "" {
			if err := c.endSSOTokens(ctx, g.ParentID); err != nil {
				return Group{}, err
			}
		}
	}
	if err := c.do(ctx, http.MethodPut, "groups/"+g.ID, map[string]any{"name": g.Name, "attributes": attrs}, nil); err != nil {
		return Group{}, err
	}
	return c.group(ctx, name)
}

// DeleteGroup removes a group; its members keep their accounts. The role
// groups and one that makes its members superusers stay, and so does a
// department with teams: Keycloak would take its teams along. Whatever
// outside services let its members in through it stops at their next
// refresh (E-270).
func (c *Client) DeleteGroup(ctx context.Context, name string) error {
	unlock, err := c.lock(ctx, LockStructure)
	if err != nil {
		return err
	}
	defer unlock()
	if strings.HasPrefix(name, "cell-") {
		return fmt.Errorf("group %q: %w", name, ErrReserved)
	}
	g, err := c.memberGroup(ctx, name)
	if err != nil {
		return err
	}
	all, err := c.groups(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(o kgroup) bool { return o.ParentID == g.ID }) {
		return fmt.Errorf("group %q has teams: %w", name, ErrStructure)
	}
	// The tokens end first: they follow the role mappings the delete takes.
	if err := c.endSSOTokens(ctx, g.ID); err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, "groups/"+g.ID, nil, nil)
}

// setMember adds (in) or removes a person from a group.
func (c *Client) setMember(ctx context.Context, g kgroup, username string, in bool) error {
	u, err := c.user(ctx, username)
	if err != nil {
		return err
	}
	method := http.MethodDelete
	if in {
		method = http.MethodPut
	}
	return c.do(ctx, method, "users/"+u.ID+"/groups/"+g.ID, nil, nil)
}

// ChangeGroupMembers adds and removes single users and returns the group as
// it is afterwards. A removal ends the tokens outside services hold.
func (c *Client) ChangeGroupMembers(ctx context.Context, group string, add, remove []string) (Group, error) {
	g, err := c.memberGroup(ctx, group)
	if err != nil {
		return Group{}, err
	}
	for _, u := range add {
		if err := c.setMember(ctx, g, u, true); err != nil {
			return Group{}, err
		}
	}
	// Someone who left a group may have left an outside service's groups
	// with it: its tokens from before stop refreshing (E-270), also when a
	// later removal fails.
	for i, u := range remove {
		if err := c.setMember(ctx, g, u, false); err != nil {
			if i > 0 {
				err = errors.Join(err, c.endSSOTokens(ctx, g.ID))
			}
			return Group{}, err
		}
	}
	if len(remove) > 0 {
		if err := c.endSSOTokens(ctx, g.ID); err != nil {
			return Group{}, err
		}
	}
	return c.group(ctx, group)
}

// EnsureGroup creates a group if missing and adds the given users to it.
func (c *Client) EnsureGroup(ctx context.Context, name string, members ...string) error {
	g, err := c.memberGroup(ctx, name)
	if errors.Is(err, ErrNotFound) {
		if _, err := c.CreateGroup(ctx, Group{Name: name}); err != nil {
			return err
		}
		g, err = c.memberGroup(ctx, name)
	}
	if err != nil {
		return err
	}
	for _, m := range members {
		if err := c.setMember(ctx, g, m, true); err != nil {
			return err
		}
	}
	return nil
}
