package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Groups: departments, teams and who is in them.

type groupView struct {
	Name string `json:"name"`
	// Title is what people call it; Name stays when it changes (E-911).
	Title   string   `json:"title"`
	Members []string `json:"members"`
	Kind    string   `json:"kind"`
	Parent  string   `json:"parent,omitempty"`
	// Platform marks the platform's own, a role or its agents and devices;
	// App one that holds the people an app opens to one by one (E-1137).
	// Neither is a group of the company to pick.
	Platform bool   `json:"platform,omitempty"`
	App      string `json:"app,omitempty"`
}

func viewGroup(g keycloak.Group) groupView {
	members := g.Members
	if members == nil {
		members = []string{}
	}
	sort.Strings(members)
	kind := g.Kind
	if kind == "" {
		kind = "group"
	}
	return groupView{Name: g.Name, Title: groupCalled(g), Members: members, Kind: kind, Parent: g.Parent, Platform: roleGroup(g.Name), App: g.App}
}

// groupKind checks a kind and parent from a request: a team has its
// department as parent, nothing else has one. "group" is a plain group.
func groupKind(kind, parent string) (string, error) {
	switch {
	case kind == keycloak.KindTeam && parent == "":
		return "", errorf(http.StatusBadRequest, "Which department is this team part of? | A team belongs to a department. | Name its department, or make it a department or a group of its own.")
	case kind != keycloak.KindTeam && parent != "":
		return "", errorf(http.StatusBadRequest, "Only teams belong to a department | This is not a team. | Make it a team, or leave the department out.")
	}
	switch kind {
	case keycloak.KindDepartment, keycloak.KindTeam:
		return kind, nil
	case "", "group":
		return "", nil
	}
	return "", errorf(http.StatusBadRequest, "kind: department, team or group")
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	groups, err := s.Identity.ListGroups(r.Context())
	if err != nil {
		return identityError(err)
	}
	var users []keycloak.User
	if slices.ContainsFunc(groups, func(g keycloak.Group) bool { return g.App != "" }) {
		if users, err = s.Identity.ListUsers(r.Context()); err != nil {
			return identityError(err)
		}
	}
	out := []groupView{}
	for _, g := range groups {
		// Who is from outside stands with each person: this is no group to
		// pick for an app or a budget.
		if g.Name == GroupGuests {
			continue
		}
		v := viewGroup(g)
		if g.App != "" {
			v.Title = appGroupCalled(g, users)
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Name   string `json:"name"`
		Title  string `json:"title"`
		Kind   string `json:"kind"`
		Parent string `json:"parent"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.Name) == "" {
		return errorf(http.StatusBadRequest, "The name is missing | Every group needs one. | Type a name.")
	}
	kind, err := groupKind(req.Kind, req.Parent)
	if err != nil {
		return err
	}
	if err := groupTitle(req.Title); err != nil {
		return err
	}
	affects(r.Context(), "group/"+req.Name)
	if req.Parent != "" {
		affects(r.Context(), "group/"+req.Parent)
	}
	g, err := s.Identity.CreateGroup(r.Context(), keycloak.Group{Name: req.Name, Title: req.Title, Kind: kind, Parent: req.Parent})
	if err != nil {
		return identityError(err)
	}
	did(r.Context(), calling("deleteGroup", g.Name, nil), "createGroup", "group/"+g.Name)
	writeJSON(w, http.StatusCreated, viewGroup(g))
	return nil
}

// groupTitle refuses a title no list has the room for.
func groupTitle(title string) error {
	if utf8.RuneCountInString(title) > 60 {
		return errorf(http.StatusBadRequest, "This name is too long | Lists have room for 60 letters. | Take a shorter one.")
	}
	return nil
}

// setGroupStructure changes what people call a group (E-911), and makes it
// a department, a team or a plain group.
func (s *Server) setGroupStructure(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Title  *string `json:"title"`
		Kind   *string `json:"kind"`
		Parent string  `json:"parent"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Title == nil && req.Kind == nil {
		return errorf(http.StatusBadRequest, "Nothing is chosen yet | The group would stay as it is. | Give it a new name, or say what it is: a department, a team or a group.")
	}
	name := r.PathValue("name")
	was, err := s.groupNow(r.Context(), name)
	if err != nil {
		return err
	}
	if req.Kind != nil && req.Parent != was.Parent {
		if err := s.recent(r.Context(), c, underWithin(req.Parent)); err != nil {
			return err
		}
	}
	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			return errorf(http.StatusBadRequest, "The name is missing | Every group needs one. | Type a name.")
		}
		if err := groupTitle(*req.Title); err != nil {
			return err
		}
		g, err := s.Identity.RenameGroup(r.Context(), name, *req.Title)
		if err != nil {
			return identityError(err)
		}
		if title := cmp.Or(was.Title, was.Name); title != g.Title {
			did(r.Context(), calling("setGroupStructure", g.Name, map[string]any{"title": title}), "setGroupStructure", "group/"+g.Name)
		}
		actionDetail(r.Context(), "called "+g.Title)
		if req.Kind == nil {
			writeJSON(w, http.StatusOK, viewGroup(g))
			return nil
		}
	}
	kind, err := groupKind(*req.Kind, req.Parent)
	if err != nil {
		return err
	}
	if req.Parent != "" {
		affects(r.Context(), "group/"+req.Parent)
	}
	g, err := s.Identity.SetGroupStructure(r.Context(), name, kind, req.Parent)
	if err != nil {
		return identityError(err)
	}
	s.accessChanged(r.Context())
	if was.Kind != g.Kind || was.Parent != g.Parent {
		did(r.Context(), calling("setGroupStructure", g.Name, map[string]any{"kind": cmp.Or(was.Kind, "group"), "parent": was.Parent}), "setGroupStructure", "group/"+g.Name)
	}
	actionDetail(r.Context(), strings.TrimSpace(kind+" "+req.Parent))
	writeJSON(w, http.StatusOK, viewGroup(g))
	return nil
}

// groupNow is the group name before a change, for the way back. One that is
// not there is empty: the identity refuses the change.
func (s *Server) groupNow(ctx context.Context, name string) (keycloak.Group, error) {
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return keycloak.Group{}, identityError(err)
	}
	i := slices.IndexFunc(groups, func(g keycloak.Group) bool { return strings.EqualFold(g.Name, name) })
	if i < 0 {
		return keycloak.Group{}, nil
	}
	return groups[i], nil
}

// moved are those of asked who are in one list of people and not in the other.
func moved(asked, in, notIn []string) []string {
	return slices.DeleteFunc(slices.Clone(in), func(u string) bool {
		return slices.Contains(notIn, u) || !slices.ContainsFunc(asked, func(a string) bool { return strings.EqualFold(a, u) })
	})
}

// changeGroupMembers adds and removes single members. It never sends the
// whole list, so two admins editing one group cannot undo each other.
func (s *Server) changeGroupMembers(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if len(req.Add)+len(req.Remove) == 0 {
		return errorf(http.StatusBadRequest, "Nobody is chosen yet | Nothing would change. | Choose who comes in or goes.")
	}
	for _, u := range req.Add {
		if slices.Contains(req.Remove, u) {
			return errorf(http.StatusBadRequest, "%s is on both lists | They cannot come in and go at once. | Take them off one of the two.", u)
		}
	}
	if len(req.Add) > 0 {
		if err := s.recent(r.Context(), c, adminWithin(r.PathValue("name"))); err != nil {
			return err
		}
	}
	for _, u := range append(slices.Clone(req.Add), req.Remove...) {
		affects(r.Context(), "user/"+u)
	}
	if err := s.guestGroup(r.Context(), r.PathValue("name"), req.Add, req.Remove); err != nil {
		return err
	}
	was, err := s.groupNow(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	g, err := s.Identity.ChangeGroupMembers(r.Context(), r.PathValue("name"), req.Add, req.Remove)
	if err != nil {
		return identityError(err)
	}
	s.accessChanged(r.Context(), append(slices.Clone(req.Add), req.Remove...)...)
	if g.Name == GroupGuests {
		if err := s.nowOutside(r.Context(), req.Add); err != nil {
			return err
		}
	} else {
		didMove(r.Context(), g.Name, moved(req.Add, g.Members, was.Members), moved(req.Remove, was.Members, g.Members))
	}
	done := []string{}
	if len(req.Add) > 0 {
		done = append(done, "added "+strings.Join(req.Add, ", "))
	}
	if len(req.Remove) > 0 {
		done = append(done, "removed "+strings.Join(req.Remove, ", "))
	}
	actionDetail(r.Context(), strings.Join(done, "; "))
	writeJSON(w, http.StatusOK, viewGroup(g))
	return nil
}
