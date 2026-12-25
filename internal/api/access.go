package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Who opens an app (E-1137): the groups its manifest names, and people one by
// one. Those are in a group of the app's own, which the platform makes when
// the first of them comes and shows nobody as a group: nobody has to make one
// for a single person.

type accessView struct {
	Groups []string `json:"groups"`
	// People open it one by one: who is in the app's own group, for who may
	// read groups.
	People []string `json:"people,omitempty"`
	// Pending: only the cell's admins reach the app until an admin marks
	// its setup done; groups apply then (E-420).
	Pending bool `json:"pending,omitempty"`
}

// memberChange lets single people in and out; everyone else stays, so two
// admins at once cannot undo each other.
type memberChange struct {
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

func (m *memberChange) all() []string {
	if m == nil {
		return nil
	}
	return slices.Concat(m.Add, m.Remove)
}

func (s *Server) getAccess(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	v, err := s.accessOf(r.Context(), c, a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) accessOf(ctx context.Context, c *Caller, a *cellv1.App) (accessView, error) {
	v := accessView{Groups: orEmpty(a.Spec.Access.Groups), Pending: a.Spec.Guarded()}
	if forViewer(c) || len(v.Groups) == 0 {
		return v, nil
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return v, identityError(err)
	}
	if own := ownGroup(a.Name, v.Groups, groups); own != nil {
		v.People = slices.Sorted(slices.Values(own.Members))
	}
	return v, nil
}

// setAccess says which groups open an app, and lets single people in or out.
// Who joins the single people an app is open to already needs no change of
// the app: they are in at once.
func (s *Server) setAccess(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		Groups *[]string     `json:"groups"`
		People *memberChange `json:"people"`
		Reason string        `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	// Only an explicit [] lifts the restriction, never a forgotten field.
	if req.Groups == nil && req.People == nil {
		return errorf(http.StatusBadRequest, "Nobody is chosen yet | Who opens %s stays as it is. | Choose groups or people. No group at all opens it to everyone who works here. | raw: groups or people; groups [] is everyone", titleOf(app))
	}
	if req.Groups != nil {
		if err := s.accessFits(ctx, app, *req.Groups); err != nil {
			return err
		}
	}
	var open []string
	var let func() error
	if req.People != nil {
		if app.Spec.Access.Groups, err = s.opensSoon(ctx, app); err != nil {
			return err
		}
		if open, let, err = s.oneByOne(ctx, app, req.Groups, *req.People); err != nil {
			return err
		}
	} else {
		open = *req.Groups
	}
	patch, err := json.Marshal(map[string]any{"access": map[string]any{"groups": orEmpty(open)}})
	if err != nil {
		return err
	}
	if _, err := checkPatch(app, patch); err != nil {
		return err
	}
	if let != nil {
		if err := let(); err != nil {
			return err
		}
		if sameSet(open, app.Spec.Access.Groups) {
			v, err := s.accessOf(ctx, c, app)
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, v)
			return nil
		}
	}
	return s.record(ctx, c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Reason: cmp.Or(req.Reason, "set who may use the app"), Risk: "low",
		Patch: &apiextensionsv1.JSON{Raw: patch}})
}

// opensSoon are the groups that open app once what is on its way ran: whoever
// lets two people in within a second loses neither.
func (s *Server) opensSoon(ctx context.Context, app *cellv1.App) ([]string, error) {
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes); err != nil {
		return nil, err
	}
	open := app.Spec.Access.Groups
	var last *cellv1.ChangeRequest
	for i := range changes.Items {
		cr := &changes.Items[i]
		if cr.Spec.App != app.Name || cr.Spec.Patch == nil || cr.Spec.Approval.Decision != "Approved" || cr.Status.Phase.Ended() ||
			last != nil && cr.CreationTimestamp.Before(&last.CreationTimestamp) {
			continue
		}
		var patch struct {
			Access struct {
				Groups *[]string `json:"groups"`
			} `json:"access"`
		}
		if json.Unmarshal(cr.Spec.Patch.Raw, &patch) == nil && patch.Access.Groups != nil {
			last, open = cr, *patch.Access.Groups
		}
	}
	return open, nil
}

// oneByOne works out which groups open app once q is done, with groups as the
// new list of them (nil: they stay), and gives what lets the people in and
// out: nothing changes before every check passed.
func (s *Server) oneByOne(ctx context.Context, app *cellv1.App, groups *[]string, q memberChange) ([]string, func() error, error) {
	all, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, nil, identityError(err)
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, nil, identityError(err)
	}
	if err := mayLetIn(app, users, q, groups == nil); err != nil {
		return nil, nil, err
	}
	open := app.Spec.Access.Groups
	own, there := ownGroup(app.Name, open, all), true
	if groups != nil {
		open = *groups
	}
	if own == nil {
		if len(q.Add) == 0 {
			return open, func() error { return nil }, nil
		}
		own, there = freeGroup(app.Name, titleOf(app), all, q.Add)
	}
	in := func(u string) bool { return slices.Contains(own.Members, u) }
	add := slices.DeleteFunc(slices.Clone(q.Add), in)
	remove := slices.DeleteFunc(slices.Clone(q.Remove), func(u string) bool { return !in(u) })
	open = slices.DeleteFunc(slices.Clone(open), func(g string) bool { return g == own.Name })
	// The last one to go takes the group along. Only a list of groups somebody
	// sent opens the app to everyone, never a person who goes.
	if len(own.Members)+len(add) > len(remove) || groups == nil && len(open) == 0 {
		open = append(open, own.Name)
	}
	return open, func() error { return s.changeOwnGroup(ctx, own, there, add, remove) }, nil
}

// mayLetIn refuses single people who are not there, come from outside, or
// open the app already as everyone does. alone is a change that says nothing
// about the groups.
func mayLetIn(app *cellv1.App, users []keycloak.User, q memberChange, alone bool) error {
	if i := slices.IndexFunc(q.Add, func(u string) bool { return slices.Contains(q.Remove, u) }); i >= 0 {
		return errorf(http.StatusBadRequest, "%s is on both lists | They cannot come in and go at once. | Take them off one of the two.", q.Add[i])
	}
	var names []string
	for _, name := range q.Add {
		u, ok := userNamed(users, name)
		if !ok {
			return errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", name)
		}
		names = append(names, cmp.Or(u.Name, name))
		if isGuest(u.Groups) {
			return errorf(http.StatusConflict, "%s is from outside | Which single apps they open is chosen on their own page. | Add %s there (setGuestApps)", names[len(names)-1], titleOf(app))
		}
	}
	if alone && len(names) > 0 && len(app.Spec.Access.Groups) == 0 {
		return &Error{Status: http.StatusConflict, Code: "open-to-everyone", Msg: "Everyone who works here opens " + titleOf(app) + " already",
			Detail: "That includes " + people(names) + ", so nothing has to change.",
			Next:   []Step{{Text: "Is it meant only for them? Close it for everyone else.", Operation: "setAccess"}}, Raw: "groups [] with people opens it to them alone"}
	}
	return nil
}

// ownGroup is the group of the app's own among those that open it: the people
// who got in one by one (E-496). nil for none.
func ownGroup(app string, open []string, groups []keycloak.Group) *keycloak.Group {
	i := slices.IndexFunc(groups, func(g keycloak.Group) bool { return g.App == app && slices.Contains(open, g.Name) })
	if i < 0 {
		return nil
	}
	return &groups[i]
}

// singlesName is what freeGroup calls one, for where a name is all there is.
var singlesName = regexp.MustCompile(`^(.+)-users(?:-\d+)?$`)

// freeGroup is a group for app's single people, and whether it is there: one
// that holds somebody else, as from an earlier app of the name, is not its own.
func freeGroup(app, title string, groups []keycloak.Group, who []string) (*keycloak.Group, bool) {
	g := keycloak.Group{Name: app + "-users", Title: title + " users", App: app}
	for n := 2; ; n++ {
		i := slices.IndexFunc(groups, func(x keycloak.Group) bool {
			return x.Name == g.Name || strings.EqualFold(cmp.Or(x.Title, x.Name), g.Title)
		})
		if i < 0 {
			return &g, false
		}
		if x := &groups[i]; x.App == app && !slices.ContainsFunc(x.Members, func(m string) bool { return !slices.Contains(who, m) }) {
			return x, true
		}
		g.Name, g.Title = fmt.Sprintf("%s-users-%d", app, n), fmt.Sprintf("%s users %d", title, n)
	}
}

// changeOwnGroup puts people into an app's own group and takes them out, and
// makes it when it is not there yet.
func (s *Server) changeOwnGroup(ctx context.Context, g *keycloak.Group, there bool, add, remove []string) error {
	who := slices.Concat(add, remove)
	if len(who) == 0 { // they are in, or out, already
		return nil
	}
	if !there {
		if _, err := s.Identity.CreateGroup(ctx, *g); err != nil {
			return identityError(err)
		}
	}
	for _, u := range who {
		affects(ctx, "user/"+u)
	}
	if _, err := s.Identity.ChangeGroupMembers(ctx, g.Name, add, remove); err != nil {
		return identityError(err)
	}
	didMove(ctx, g.Name, add, remove)
	s.accessChanged(ctx, who...)
	return nil
}

func sameSet(a, b []string) bool {
	return slices.Equal(slices.Compact(slices.Sorted(slices.Values(a))), slices.Compact(slices.Sorted(slices.Values(b))))
}

// calledUsers are what people call the users of these names.
func calledUsers(names []string, users []keycloak.User) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		u, _ := userNamed(users, n)
		called := cmp.Or(u.Name, n)
		if u.Name != "" && slices.ContainsFunc(users, func(o keycloak.User) bool { return o.Name == u.Name && o.Username != u.Username }) {
			called += " (" + n + ")"
		}
		out = append(out, called)
	}
	return out
}
