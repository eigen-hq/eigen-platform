package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Removing a department, a team or a group (E-602). What the group was
// given is taken back first, app by app, as changes an admin approves with
// the removal; then the group goes, and its people keep their accounts. The
// answer before it says who loses which app.

// Effects on an app's access.
const (
	// removalNarrows: other groups still open the app.
	removalNarrows = "narrows"
	// removalAdmins: the group was the last that opened the app, and an app
	// without groups opens to everyone, so only the cell's admins open it
	// until somebody gives it to people again.
	removalAdmins = "admins"
)

type removalApp struct {
	App    string `json:"app"`
	Title  string `json:"title"`
	Effect string `json:"effect"`
	// Lose are the group's people who no longer open the app, with what
	// they get through other groups counted.
	Lose []string `json:"lose"`
}

// removalTool is a grant of one app to use another's tools for the group.
type removalTool struct {
	App       string `json:"app"`
	Title     string `json:"title"`
	Uses      string `json:"uses"`
	UsesTitle string `json:"usesTitle"`
	// Ends: the group was the grant's last, so the grant goes.
	Ends bool `json:"ends"`
}

// removalRule is a reach rule that names the group.
type removalRule struct {
	App   string `json:"app"`
	Title string `json:"title"`
	Rule  string `json:"rule"`
	// Ends: the rule held only for the group, so it goes.
	Ends bool `json:"ends"`
}

type groupRemoval struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Parent string `json:"parent,omitempty"`
	// Members stay in the cell with their accounts.
	Members []string `json:"members"`
	// Teams of a department go first: the removal waits for them.
	Teams []string      `json:"teams"`
	Apps  []removalApp  `json:"apps"`
	Tools []removalTool `json:"tools"`
	Rules []removalRule `json:"rules"`
	// Changes are the app changes a removal made, in the answer to it.
	Changes []string `json:"changes,omitempty"`
}

// removalEdit is an app's new spec once the group is out of it.
type removalEdit struct {
	app   *cellv1.App
	patch []byte
}

// removalOf works out what removing the group changes, and the edits of the
// apps that carry it out. The role groups are never removed.
func (s *Server) removalOf(ctx context.Context, name string) (*groupRemoval, []removalEdit, error) {
	if roleGroup(name) {
		return nil, nil, &Error{Status: http.StatusForbidden, Code: "role-group", Msg: fmt.Sprintf("%s is one of the platform's roles", name),
			Detail: "Who is an admin, manager, auditor or viewer of the cell is set under Team; the role groups stay.",
			Next:   []Step{{Text: "Take the person out of the role under Team instead."}}}
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, nil, identityError(err)
	}
	i := slices.IndexFunc(groups, func(g keycloak.Group) bool { return g.Name == name })
	if i < 0 {
		return nil, nil, &Error{Status: http.StatusNotFound, Code: "no-such-group", Msg: fmt.Sprintf("There is no group %s", name),
			Detail: "It may be gone already.", Next: []Step{{Text: "Look at the cell's departments, teams and groups.", Operation: "listGroups"}}}
	}
	g := groups[i]
	kind := cmp.Or(g.Kind, "group")
	rm := &groupRemoval{Name: name, Kind: kind, Parent: g.Parent, Members: orEmpty(slices.Sorted(slices.Values(g.Members))), Teams: []string{},
		Apps: []removalApp{}, Tools: []removalTool{}, Rules: []removalRule{}}
	for _, o := range groups {
		if o.Parent == name {
			rm.Teams = append(rm.Teams, o.Name)
		}
	}
	slices.Sort(rm.Teams)

	// What each person opens through is the groups they are in and the
	// departments of their teams.
	parent := map[string]string{}
	direct := map[string][]string{}
	for _, o := range groups {
		parent[o.Name] = o.Parent
		for _, m := range o.Members {
			direct[m] = append(direct[m], o.Name)
		}
	}
	reachOf := func(user string, without string) []string {
		var out []string
		for _, d := range direct[user] {
			if d != without {
				out = append(out, d, parent[d])
			}
		}
		return out
	}
	opens := func(user, without string, access []string) bool {
		return slices.ContainsFunc(reachOf(user, without), func(r string) bool { return slices.Contains(access, r) })
	}

	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, nil, err
	}
	var edits []removalEdit
	for k := range apps.Items {
		a := &apps.Items[k]
		// A person's own apps name groups in their grants and rules too
		// (E-609). Their assistant changes only on its own screen (E-503),
		// and nothing there names a group.
		if !a.DeletionTimestamp.IsZero() || a.Spec.IsAssistant() {
			continue
		}
		next := a.Spec.DeepCopy()
		title := titleOf(a)
		if slices.Contains(a.Spec.Access.Groups, name) {
			next.Access.Groups = slices.DeleteFunc(slices.Clone(a.Spec.Access.Groups), func(o string) bool { return o == name })
			ra := removalApp{App: a.Name, Title: title, Effect: removalNarrows, Lose: []string{}}
			if len(next.Access.Groups) == 0 {
				next.Access.Groups, ra.Effect = []string{GroupAdmins}, removalAdmins
			}
			for _, m := range rm.Members {
				if opens(m, "", a.Spec.Access.Groups) && !opens(m, name, next.Access.Groups) {
					ra.Lose = append(ra.Lose, m)
				}
			}
			rm.Apps = append(rm.Apps, ra)
		} else if len(a.Spec.Access.Groups) > 0 {
			// A team's people open its department's apps through the team,
			// so they lose those too, though the app stays as it is.
			ra := removalApp{App: a.Name, Title: title, Effect: removalNarrows, Lose: []string{}}
			for _, m := range rm.Members {
				if opens(m, "", a.Spec.Access.Groups) && !opens(m, name, a.Spec.Access.Groups) {
					ra.Lose = append(ra.Lose, m)
				}
			}
			if len(ra.Lose) > 0 {
				rm.Apps = append(rm.Apps, ra)
			}
		}
		next.Access.AppTools = nil
		for _, t := range a.Spec.Access.AppTools {
			if !slices.Contains(t.Groups, name) {
				next.Access.AppTools = append(next.Access.AppTools, t)
				continue
			}
			t.Groups = slices.DeleteFunc(slices.Clone(t.Groups), func(o string) bool { return o == name })
			// A grant without groups would be for everyone who may open both apps.
			if len(t.Groups) > 0 {
				next.Access.AppTools = append(next.Access.AppTools, t)
			}
			uses := t.App
			if j := slices.IndexFunc(apps.Items, func(o cellv1.App) bool { return o.Name == t.App }); j >= 0 {
				uses = titleOf(&apps.Items[j])
			}
			rm.Tools = append(rm.Tools, removalTool{App: a.Name, Title: title, Uses: t.App, UsesTitle: uses, Ends: len(t.Groups) == 0})
		}
		next.Rules = nil
		for _, r := range a.Spec.Rules {
			kept, ends, named := rulesWithout(r, name)
			if named {
				rm.Rules = append(rm.Rules, removalRule{App: a.Name, Title: title, Rule: r.Name, Ends: ends})
			}
			if !ends {
				next.Rules = append(next.Rules, kept)
			}
		}
		cur, err := json.Marshal(a.Spec)
		if err != nil {
			return nil, nil, err
		}
		want, err := json.Marshal(next)
		if err != nil {
			return nil, nil, err
		}
		patch, err := jsonpatch.CreateMergePatch(cur, want)
		if err != nil {
			return nil, nil, err
		}
		if string(patch) != "{}" {
			edits = append(edits, removalEdit{app: a, patch: patch})
		}
	}
	return rm, edits, nil
}

// rulesWithout is the rule as it stands once the group is out of it. Each
// entry of a rule's `when` and `except` holds only when all it names holds,
// so one that needs the group can no longer hold and goes; a rule whose
// `when` was all such entries holds for nobody, and goes whole (an empty
// `when` would hold for everyone). named says the rule named the group.
func rulesWithout(r cellv1.Rule, group string) (out cellv1.Rule, ends, named bool) {
	strip := func(ms []cellv1.Match) []cellv1.Match {
		var kept []cellv1.Match
		for _, m := range ms {
			if !slices.Contains(m.Groups, group) {
				kept = append(kept, m)
				continue
			}
			named = true
			m = *m.DeepCopy()
			m.Groups = slices.DeleteFunc(m.Groups, func(o string) bool { return o == group })
			if len(m.Groups) > 0 {
				kept = append(kept, m)
			}
		}
		return kept
	}
	out = *r.DeepCopy()
	out.When, out.Except = strip(r.When), strip(r.Except)
	return out, len(r.When) > 0 && len(out.When) == 0, named
}

func (s *Server) getGroupRemoval(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	rm, _, err := s.removalOf(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, rm)
	return nil
}

// deleteGroup takes the group out of every app that names it, as changes the
// caller approves, and then removes it. A failure leaves the group, and the
// apps cleaned so far stay so: the same call again goes on.
func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, name := r.Context(), r.PathValue("name")
	rm, edits, err := s.removalOf(ctx, name)
	if err != nil {
		return err
	}
	if len(rm.Teams) > 0 {
		return &Error{Status: http.StatusConflict, Code: "group-has-teams", Msg: fmt.Sprintf("%s still has teams: %s", name, strings.Join(rm.Teams, ", ")),
			Detail: "A department's teams get their apps through it, so they go first; their people stay in the cell.",
			Next:   []Step{{Text: "Remove the teams, then the department.", Operation: "deleteGroup"}}}
	}
	affects(ctx, "group/"+name)
	reason := "remove the group " + name
	for _, e := range edits {
		var ch struct{ Name string }
		update := func(w http.ResponseWriter, r *http.Request, c *Caller) error {
			return s.update(w, r, c, e.app, updateRequest{Patch: e.patch, Reason: reason, pinned: true})
		}
		err := s.as(ctx, c, update, nil, nil, &ch)
		if err == nil {
			err = s.approveAs(ctx, c, ch.Name)
		}
		if err != nil {
			return removalStopped(err, name, titleOf(e.app))
		}
		if err := removalSettle(s, ctx, ch.Name); err != nil {
			return removalStopped(err, name, titleOf(e.app))
		}
		rm.Changes = append(rm.Changes, ch.Name)
		affects(ctx, "app/"+e.app.Name)
	}
	if err := s.Identity.DeleteGroup(ctx, name); err != nil {
		return identityError(err)
	}
	s.accessChanged(ctx)
	actionDetail(ctx, fmt.Sprintf("removed; %d app changes", len(rm.Changes)))
	writeJSON(w, http.StatusOK, rm)
	return nil
}

// removalWait is how long a removal waits for an app's change to apply
// before it deletes the group: an app that still names a missing group
// fails its login reconcile.
var removalWait = time.Minute

// removalSettle is changeSettled; tests replace it, as no operator runs there.
var removalSettle = (*Server).changeSettled

// changeSettled waits until the change has run, and fails if it did not
// succeed, so the group never goes while an app still names it.
func (s *Server) changeSettled(ctx context.Context, name string) error {
	for end := time.Now().Add(removalWait); ; time.Sleep(time.Second) {
		cr, err := s.change(ctx, name)
		if err != nil {
			return err
		}
		switch {
		case cr.Status.Phase == cellv1.RunSucceeded:
			return nil
		case cr.Status.Phase.Ended(), !time.Now().Before(end):
			return &Error{Status: http.StatusConflict, Code: "change-not-applied", Msg: "its change did not go through (" + cmp.Or(string(cr.Status.Phase), "still waiting") + ")",
				Evidence: "/v0/changes/" + name, Next: []Step{{Text: "Look at the change.", Operation: "getChange"}}}
		}
	}
}

// removalStopped says where a removal stopped: the group is still there.
func removalStopped(err error, group, app string) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	out := *e
	out.Msg = fmt.Sprintf("Removing %s stopped at %s: %s", group, app, strings.TrimSuffix(e.Msg, "."))
	out.Detail = strings.TrimSpace(e.Detail + " The group is still there; the apps before this one are cleaned up. Fix this and remove it again.")
	return &out
}

// deed is the removal in the platform's words, for the person who decides.
func (rm *groupRemoval) deed(now peopleNow) deed {
	d := deed{Says: "Remove the " + rm.Kind + " " + now.called("group/"+rm.Name)}
	var out []string
	switch n := len(rm.Members); n {
	case 0:
	case 1:
		out = append(out, now.called("user/"+rm.Members[0])+" stays in the company")
	default:
		out = append(out, fmt.Sprintf("Its %d people stay in the company", n))
	}
	for _, a := range rm.Apps {
		switch {
		case a.Effect == removalAdmins:
			out = append(out, a.Title+" opens only to admins afterwards")
		case len(a.Lose) == 1:
			out = append(out, now.called("user/"+a.Lose[0])+" loses "+a.Title)
		case len(a.Lose) > 1:
			out = append(out, fmt.Sprintf("%d of them lose %s", len(a.Lose), a.Title))
		}
	}
	for _, t := range rm.Tools {
		if t.Ends {
			out = append(out, t.Title+" no longer works with "+t.UsesTitle+" for it")
		}
	}
	for _, r := range rm.Rules {
		if r.Ends {
			out = append(out, "The rule "+r.Rule+" of "+r.Title+" goes with it")
		}
	}
	d.Means = strings.Join(append(out, "A new one of this name starts empty"), ". ") + "."
	return d
}
