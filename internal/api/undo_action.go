package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What was done in one go is taken back in one go (E-1033). The handler of a
// call with a clean way back notes what it did and the call that takes it
// back (did), and the action record keeps both. So a plan of ten steps, which
// an agent carried out because a person asked for it (E-690), has one undo.
// An agent takes one call for all of it or ten, as it likes: what it did in
// one run of a task is one go (E-1040).

// Who came into a group and who left it are no operations of their own.
const (
	partJoins  = "joinGroup"
	partLeaves = "leaveGroup"
)

// withParts are the calls whose record keeps what they did, thing by thing.
// Of any other, what a handler notes is a piece of something larger: an
// approved request stays approved. true: the call's own name does not say
// what it did.
var withParts = map[string]bool{"runPlan": true, "callOperation": true, "approveProposal": true,
	"createGroup": false, "setGroupStructure": false, "changeGroupMembers": false,
	"createUser": false, "setGuestApps": false, "setLeave": false, "cancelLeave": false}

// did notes one thing the running call did, called as an action of its own,
// and the call that takes it back, nil where nothing does. The first target
// is the thing itself.
func did(ctx context.Context, back *planOperation, action string, targets ...string) {
	n, ok := ctx.Value(actionKey{}).(*actionNote)
	if !ok {
		return
	}
	p := store.Part{Action: action, Targets: targets}
	if back != nil {
		p.Back, _ = json.Marshal(back) // names, lists of them and times
	}
	n.parts = append(n.parts, p)
}

// inRun says in which run of task t the running call is, for one a person
// makes: an agent's says so itself.
func inRun(ctx context.Context, t *cellv1.Task) {
	if n, ok := ctx.Value(actionKey{}).(*actionNote); ok {
		n.run = t.Status.Run()
	}
}

// didMove notes who came into a group and who left it.
func didMove(ctx context.Context, group string, came, left []string) {
	if len(came) > 0 {
		did(ctx, calling("changeGroupMembers", group, map[string]any{"remove": came}), partJoins, inGroup(group, came)...)
	}
	if len(left) > 0 {
		did(ctx, calling("changeGroupMembers", group, map[string]any{"add": left}), partLeaves, inGroup(group, left)...)
	}
}

// inGroup are the targets of who came into a group or left it.
func inGroup(name string, people []string) []string {
	out := []string{"group/" + name}
	for _, u := range people {
		out = append(out, "user/"+u)
	}
	return out
}

// calling is a call of operation id on name, for did.
func calling(id, name string, body map[string]any) *planOperation {
	p := &planOperation{Operation: id, Path: strs{"name": name}, Body: map[string]json.RawMessage{}}
	for k, v := range body {
		p.Body[k], _ = json.Marshal(v)
	}
	return p
}

// The two states of an action's undo; one nothing takes back has none.
const (
	undoOpen = "open"
	undoDone = "done"
)

// forReaders completes actions for who reads the record. called is what an
// account goes by there.
func forReaders(list []store.Action, called func(string) string) {
	goes := map[goKey]oneGo{}
	for _, a := range list {
		if a.Run != 0 {
			goes[goKeyOf(a)] = append(goes[goKeyOf(a)], a)
		}
	}
	for i := range list {
		a, whole := &list[i], oneGo{list[i]}
		if a.Run != 0 {
			whole = goes[goKeyOf(*a)]
		}
		a.Security, a.Undo = securityEventOf(*a, called), whole.undo()
		if !withParts[a.Action] {
			a.Parts = nil
		}
		a.Parts = slices.Clone(a.Parts)
		all := whole.parts()
		for i := range a.Parts {
			a.Parts[i].Stays = stays(all, a.Parts[i])
		}
	}
}

// stays tells whether an undo of parts leaves p of them as it is, such as a
// command that ran in an app. The link in an invite opens nothing once the
// account it was for is gone.
func stays(parts []store.Part, p store.Part) bool {
	return len(p.Back) == 0 && (p.Action != "inviteUser" || !slices.ContainsFunc(parts, func(q store.Part) bool {
		return q.Action == "createUser" && len(q.Back) > 0 && q.Targets[0] == p.Targets[0]
	}))
}

// oneGo is what was done in one go: an action, or all an agent did in one run
// of a task, the first first.
type oneGo []store.Action

// goKey is what the actions of one go have in common. What is taken back
// already is apart from what is not.
type goKey struct {
	task string
	run  int32
	by   int64
}

func goKeyOf(a store.Action) goKey { return goKey{a.Task, a.Run, a.UndoneBy} }

func (g oneGo) parts() (out []store.Part) {
	for _, a := range g {
		out = append(out, a.Parts...)
	}
	return out
}

func (g oneGo) ids() (out []int64) {
	for _, a := range g {
		out = append(out, a.ID)
	}
	return out
}

// undo is the state of its undo.
func (g oneGo) undo() string {
	switch {
	case len(g) > 0 && g[0].UndoneBy != 0:
		return undoDone
	case slices.ContainsFunc(g.parts(), func(p store.Part) bool { return len(p.Back) > 0 }):
		return undoOpen
	}
	return ""
}

// goOf is the go that action a is of, without what is taken back already.
func (s *Server) goOf(ctx context.Context, a *store.Action) (oneGo, error) {
	if a.Run == 0 || a.UndoneBy != 0 {
		return oneGo{*a}, nil
	}
	all, err := s.Actions.Actions(ctx, store.ActionFilter{Task: a.Task, Run: a.Run, Limit: 1000})
	if err != nil {
		return nil, upstream(http.StatusServiceUnavailable, err, "The record of what happened cannot be read right now")
	}
	all = slices.DeleteFunc(all, func(x store.Action) bool { return x.UndoneBy != 0 })
	slices.SortFunc(all, func(x, y store.Action) int { return cmp.Compare(x.ID, y.ID) })
	return all, nil
}

// actionNamed is the action of the number a path gives.
func (s *Server) actionNamed(ctx context.Context, number string) (*store.Action, error) {
	if s.Actions == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	id, err := strconv.ParseInt(number, 10, 64)
	if err != nil || id < 1 {
		return nil, errorf(http.StatusBadRequest, "There is no such entry | An entry of the record has a number. | Look for it in the audit log (listActions). | raw: %q is no action id", number)
	}
	found, err := s.Actions.Actions(ctx, store.ActionFilter{ID: id, Limit: 1})
	if err != nil {
		return nil, upstream(http.StatusServiceUnavailable, err, "The record of what happened cannot be read right now")
	}
	if len(found) == 0 {
		return nil, errorf(http.StatusNotFound, "There is no such entry | The record knows nothing under number %d. | Look for it in the audit log (listActions).", id)
	}
	return &found[0], nil
}

type undoView struct {
	TookBack []store.Part `json:"tookBack"`
	// Stays is what nothing takes back, such as a command that ran in an app.
	Stays []store.Part `json:"stays"`
}

// undoTakes bounds an undo: an app's change among it runs to its end first.
const undoTakes = 3 * time.Minute

// undoAction takes back what was done in one go with an action, newest first,
// as the admin who asks. It looks at everything before it changes anything:
// what somebody has built on since stays, and the answer says what that is.
func (s *Server) undoAction(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.actionNamed(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	whole, err := s.goOf(r.Context(), a)
	if err != nil {
		return err
	}
	switch whole.undo() {
	case undoDone:
		return &Error{Status: http.StatusConflict, Code: "undone", Msg: "This is taken back already", Detail: "Nothing of it is left to undo.",
			Next: []Step{{Text: "Look in the audit log who did it.", Operation: "listActions"}}}
	case undoOpen:
	default:
		return &Error{Status: http.StatusConflict, Code: "no-undo", Msg: "This has no undo in one step",
			Detail: "The platform takes back by itself what it did with people, groups and who opens an app. A change of an app has its own undo.",
			Next:   []Step{{Text: "Undo the change of the app.", Operation: "undoChange"}, {Text: "Tell an agent what should be as before.", Operation: "createTask"}}}
	}
	note, ok := r.Context().Value(actionKey{}).(*actionNote)
	if !ok {
		return errorf(http.StatusServiceUnavailable, "Nothing was taken back | An undo has to stand in the record of what happens, and that cannot be written right now. | Try again in a minute.")
	}
	now, err := s.peopleNow(r.Context())
	if err != nil {
		return err
	}
	if err := s.builtOn(r.Context(), whole, now); err != nil {
		return err
	}
	// Who leaves in the middle leaves nothing half taken back.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), undoTakes)
	defer cancel()
	if first, err := s.Actions.TakeBack(ctx, whole.ids(), note.id); err != nil {
		return upstream(http.StatusServiceUnavailable, err, "Nothing was taken back, because the record of what happens cannot be written right now")
	} else if !first {
		return errorf(http.StatusConflict, "Somebody is taking this back right now | It takes a moment. | Look again shortly (listActions)")
	}
	for _, a := range whole {
		affects(ctx, a.Targets...)
	}
	parts := whole.parts()
	actionDetail(ctx, "took back "+now.says(parts))
	v := undoView{TookBack: []store.Part{}, Stays: []store.Part{}}
	// The apps before the rest: the undo of an app's change may still be
	// refused, and a group goes only once no app names it.
	var apps, rest []store.Part
	for _, p := range slices.Backward(parts) {
		if p.Action == "setAccess" {
			apps = append(apps, p)
		} else {
			rest = append(rest, p)
		}
	}
	for _, p := range append(apps, rest...) {
		if stays(parts, p) {
			v.Stays = append(v.Stays, p)
		}
		if len(p.Back) == 0 {
			continue
		}
		if err := s.takeBack(ctx, c, p, now); err != nil {
			if _, e := s.Actions.TakeBack(ctx, whole.ids(), 0); e != nil {
				s.log().Error("an undo that did not get through counts as done", "action", a.ID, "error", e)
			}
			return err
		}
		v.TookBack = append(v.TookBack, p)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// undoSays is an undo for the person who decides on it: a number tells them
// nothing.
func (s *Server) undoSays(ctx context.Context, number string) (string, error) {
	a, err := s.actionNamed(ctx, number)
	if err != nil {
		return "", err
	}
	whole, err := s.goOf(ctx, a)
	if err != nil {
		return "", err
	}
	now, err := s.peopleNow(ctx)
	if err != nil {
		return "", err
	}
	return "Take back what was done on " + whole[0].StartedAt.UTC().Format(cell.Stamp) + ": " + now.says(whole.parts()), nil
}

// undoAsked tells whether request q asks for the undo of an action. "Undo
// that" is enough for what was done in the same task: they asked for it
// there, and see it there. Of anything else they name who and what it is
// about.
func (s *Server) undoAsked(ctx context.Context, q request, number string) (bool, error) {
	a, err := s.actionNamed(ctx, number)
	if err != nil || !q.means("undoAction") {
		return false, err
	}
	if a.Task != "" && a.Task == taskOf(ctx).Name {
		return true, nil
	}
	whole, err := s.goOf(ctx, a)
	if err != nil {
		return false, err
	}
	known, err := s.known(ctx)
	if err != nil {
		return false, err
	}
	for _, p := range whole.parts() {
		for _, t := range p.Targets {
			kind, name, _ := strings.Cut(t, "/")
			ways, _ := known.of(name)
			if len(p.Back) > 0 && kind != "change" && !q.names(append(ways, name)...) {
				return false, nil
			}
		}
	}
	return true, nil
}

// peopleNow is who is in the cell and in which groups.
type peopleNow struct {
	users  []keycloak.User
	groups []keycloak.Group
}

func (s *Server) peopleNow(ctx context.Context) (n peopleNow, err error) {
	if n.users, err = s.Identity.ListUsers(ctx); err != nil {
		return n, identityError(err)
	}
	if n.groups, err = s.Identity.ListGroups(ctx); err != nil {
		return n, identityError(err)
	}
	return n, nil
}

// user is who has an account of that name and was not removed.
func (n peopleNow) user(name string) (keycloak.User, bool) {
	u, ok := userNamed(n.users, name)
	return u, ok && u.Removed == nil
}

func (n peopleNow) group(name string) (keycloak.Group, bool) {
	i := slices.IndexFunc(n.groups, func(g keycloak.Group) bool { return g.Name == name })
	if i < 0 {
		return keycloak.Group{}, false
	}
	return n.groups[i], true
}

// called is what people call a target.
func (n peopleNow) called(target string) string {
	kind, name, _ := strings.Cut(target, "/")
	switch kind {
	case "user":
		return calledUsers([]string{name}, n.users)[0]
	case "group":
		g, _ := n.group(name)
		return cmp.Or(g.Title, name)
	}
	return name
}

// says are the parts an undo takes back, in words.
func (n peopleNow) says(parts []store.Part) string {
	var out []string
	for _, p := range parts {
		if len(p.Back) == 0 || len(p.Targets) == 0 {
			continue
		}
		name := n.called(p.Targets[0])
		var others []string
		for _, t := range p.Targets[1:] {
			others = append(others, n.called(t))
		}
		names := strings.Join(others, ", ")
		switch p.Action {
		case "createUser":
			out = append(out, "the new account of "+name)
		case "createGroup":
			out = append(out, "the new group "+name)
		case "setGroupStructure":
			out = append(out, "the change of "+name)
		case partJoins:
			out = append(out, names+" in "+name)
		case partLeaves:
			out = append(out, names+" out of "+name)
		case "setGuestApps":
			out = append(out, "the change of what "+name+" opens")
		case "setLeave", "cancelLeave":
			out = append(out, "the change of when "+name+" leaves")
		default:
			out = append(out, "the change of who opens "+name)
		}
	}
	return strings.Join(out, "; ")
}

// builtOn refuses an undo that would take along what came later: an account
// somebody uses, a group others are in, a name somebody changed again.
func (s *Server) builtOn(ctx context.Context, whole oneGo, now peopleNow) error {
	// What it made itself hangs on none but itself.
	own := map[string]bool{}
	for _, p := range whole.parts() {
		for _, t := range p.Targets {
			if p.Action == "createUser" || p.Action == "createGroup" || p.Action == "setAccess" {
				own[t] = true
			}
			if p.Action == partJoins {
				own[p.Targets[0]+" "+t] = true
			}
		}
	}
	for i := range whole {
		for _, p := range whole[i].Parts {
			if len(p.Back) == 0 {
				continue
			}
			var err error
			switch p.Action {
			case "createUser":
				err = s.accountInUse(ctx, now, strings.TrimPrefix(p.Targets[0], "user/"))
			case "createGroup":
				err = s.groupInUse(ctx, now, strings.TrimPrefix(p.Targets[0], "group/"), own)
			case "setGroupStructure", "setGuestApps", "setLeave", "cancelLeave":
				err = s.setAgain(ctx, now, whole, &whole[i], p)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// accountInUse refuses to take back an account somebody has used.
func (s *Server) accountInUse(ctx context.Context, now peopleNow, name string) error {
	u, ok := now.user(name)
	if !ok {
		return nil // gone already
	}
	box, err := s.mailboxOf(ctx, name)
	if err != nil {
		return err
	}
	person, since := cmp.Or(u.Name, name), ""
	switch {
	case u.LastLogin != nil:
		since = person + " has signed in since"
	case box != "":
		since = person + " has a mailbox since"
	default:
		return nil
	}
	return &Error{Status: http.StatusConflict, Code: "in-use", Msg: since,
		Detail: "The account may hold something by now, so an undo leaves it alone.",
		Next:   []Step{{Text: "Remove " + person + " under Team: it says what goes along, and they can come back for 20 days.", Operation: "removeUser"}}}
}

// groupInUse refuses to take back a group that others are in or that opens
// something this action did not give it. own is what the action made.
func (s *Server) groupInUse(ctx context.Context, now peopleNow, name string, own map[string]bool) error {
	g, ok := now.group(name)
	if !ok {
		return nil
	}
	rm, _, err := s.removalOf(ctx, name)
	if err != nil {
		return err
	}
	var by []string
	for _, m := range rm.Members {
		if !own["group/"+name+" user/"+m] && !own["user/"+m] {
			by = append(by, now.called("user/"+m))
		}
	}
	for _, t := range rm.Teams {
		if !own["group/"+t] {
			by = append(by, now.called("group/"+t))
		}
	}
	for _, app := range rm.Apps {
		if !own["app/"+app.App] {
			by = append(by, app.Title)
		}
	}
	for _, t := range rm.Tools {
		by = append(by, t.Title)
	}
	for _, r := range rm.Rules {
		by = append(by, r.Title)
	}
	if by = slices.Compact(by); len(by) == 0 {
		return nil
	}
	title := cmp.Or(g.Title, name)
	return &Error{Status: http.StatusConflict, Code: "in-use", Msg: title + " is in use since",
		Detail: "It has to do with " + strings.Join(by, ", ") + " by now, so an undo leaves it alone.",
		Next:   []Step{{Text: "Remove " + title + " under Team: it says who would no longer open what.", Operation: "deleteGroup"}}}
}

// setAgain refuses to take back what somebody has set anew since part p of
// action a, outside the go it was in: their choice would be lost.
func (s *Server) setAgain(ctx context.Context, now peopleNow, whole oneGo, a *store.Action, p store.Part) error {
	about := func(q store.Part) string {
		return cmp.Or(map[string]string{"cancelLeave": "setLeave"}[q.Action], q.Action) + " " + q.Targets[0]
	}
	ids := whole.ids()
	later, err := s.Actions.Actions(ctx, store.ActionFilter{Since: a.StartedAt, Target: p.Targets[0], Limit: 200})
	if err != nil {
		return upstream(http.StatusServiceUnavailable, err, "The record of what happened cannot be read right now")
	}
	i := slices.IndexFunc(later, func(l store.Action) bool {
		return l.ID > a.ID && !slices.Contains(ids, l.ID) && l.UndoneBy == 0 && slices.ContainsFunc(l.Parts, func(q store.Part) bool { return about(q) == about(p) })
	})
	if i < 0 {
		return nil
	}
	name := now.called(p.Targets[0])
	return &Error{Status: http.StatusConflict, Code: "changed-since", Msg: name + " was changed again since",
		Detail:   "An undo now would lose what was set after it.",
		Next:     []Step{{Text: "Take back the newer change first, or change it under Team.", Operation: "undoAction"}},
		Evidence: fmt.Sprintf("/v0/actions?before=%d&limit=1", later[i].ID+1)}
}

// takeBack takes back one part, as far as it is still there.
func (s *Server) takeBack(ctx context.Context, c *Caller, p store.Part, now peopleNow) error {
	var call planOperation
	if err := json.Unmarshal(p.Back, &call); err != nil {
		return fmt.Errorf("the way back of %s: %w", p.Action, err)
	}
	if !now.fits(&call) {
		return nil
	}
	op, err := callableOf(call.Operation)
	if err != nil {
		return err
	}
	if op.ID == "undoChange" {
		// It may run still, and one that did not get through left nothing.
		settled := removalSettle(s, ctx, call.Path["name"])
		cr, err := s.change(ctx, call.Path["name"])
		if err != nil {
			return err
		}
		if cr.Status.Phase.Ended() && cr.Status.Phase != cellv1.RunSucceeded {
			return nil
		}
		if settled != nil {
			return settled
		}
	}
	body, err := s.perform(ctx, c, op, call)
	if err != nil || !op.changes {
		return err
	}
	// What comes next may need it done: a group goes once no app names it.
	var ch struct{ Name string }
	if err := json.Unmarshal(body, &ch); err != nil {
		return err
	}
	return removalSettle(s, ctx, ch.Name)
}

// fits keeps in a call only who and what is still here; false when nothing
// is left to do.
func (n peopleNow) fits(p *planOperation) bool {
	switch p.Operation {
	case "removeUser", "setGuestApps", "setLeave", "cancelLeave":
		_, ok := n.user(p.Path["name"])
		return ok
	case "deleteGroup", "setGroupStructure":
		_, ok := n.group(p.Path["name"])
		return ok
	case "changeGroupMembers":
		_, ok := n.group(p.Path["name"])
		left := 0
		for k, raw := range p.Body {
			var who []string
			if json.Unmarshal(raw, &who) != nil {
				return false
			}
			who = slices.DeleteFunc(who, func(u string) bool { _, here := n.user(u); return !here })
			p.Body[k], _ = json.Marshal(who)
			left += len(who)
		}
		return ok && left > 0
	}
	return true
}
