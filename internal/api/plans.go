package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A plan is the operations work of one job, carried out as one (E-531):
// departments, teams, people, who may open which app, and the apps' own
// commands. Each step says what should be true, so a step already true
// does nothing. An admin runs a plan at once, and so does an agent when an
// admin asked for all of it (E-690); else an agent's plan is its task's
// proposal, which an admin approves once (E-202).
type plan struct {
	Summary string     `json:"summary,omitempty"`
	Steps   []planStep `json:"steps"`
}

type planStep struct {
	Why     string       `json:"why,omitempty"`
	Group   *planGroup   `json:"group,omitempty"`
	Members *planMembers `json:"members,omitempty"`
	Person  *planPerson  `json:"person,omitempty"`
	Access  *planAccess  `json:"access,omitempty"`
	Command *planCommand `json:"command,omitempty"`
	// Tool and Call act inside an app as the person who approves the plan
	// (E-535): one of its MCP tools, or one call of its own API.
	Tool *planTool `json:"tool,omitempty"`
	Call *planCall `json:"call,omitempty"`
	// Operation is one call of the platform's own API as the person who
	// approves the plan, for what is no tool of the agent's (E-710).
	Operation *planOperation `json:"operation,omitempty"`
	// Says is the step in the platform's words, for the person who decides,
	// and Means what follows from it that nothing takes back (E-1035).
	Says  string `json:"says,omitempty" said:"platform"`
	Means string `json:"means,omitempty" said:"platform"`
	// With are the values Says does not name: of an operation, and whom outside
	// the cell a call or a command goes to.
	With []callValue `json:"with,omitempty"`
	// Offer is the rule an admin's yes on a call or tool step of an agent's
	// plan may make (E-608): the places that may differ, or why calls like
	// it are never learned. The platform writes it, as it writes Says.
	Offer *callOffer `json:"offer,omitempty"`
}

type planGroup struct {
	Name string `json:"name"`
	// Title is what people call it, "" to leave it (E-911).
	Title  string `json:"title,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Parent string `json:"parent,omitempty"`
	// Remove says the group should not exist (E-602): what it was given is
	// taken back and its people stay in the cell.
	Remove bool `json:"remove,omitempty"`
}

type planMembers struct {
	Group  string   `json:"group"`
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

type planPerson struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email,omitempty"`
	Invite   bool   `json:"invite,omitempty"`
	// Someone from outside, the apps they open and until when (E-939).
	Guest bool       `json:"guest,omitempty"`
	Apps  []string   `json:"apps,omitempty"`
	Until *time.Time `json:"until,omitempty"`
}

// planAccess says which groups open an app, or with People and no Groups who
// comes in or goes one by one (E-1137).
type planAccess struct {
	App    string        `json:"app"`
	Groups []string      `json:"groups,omitzero"`
	People *memberChange `json:"people,omitempty"`
}

// widens is what the step opens beyond the single people it names. [] beside
// people who come in keeps everyone else out: it opens nothing.
func (a *planAccess) widens(app *cellv1.App) (named, kinds []string) {
	next := app.Spec
	if a.People == nil || a.Groups != nil && (len(a.Groups) > 0 || len(a.People.Add) == 0) {
		next.Access.Groups = a.Groups
	}
	return cellv1.Widens(app.Name, app.Spec, next)
}

type planCommand struct {
	App string `json:"app"`
	commandRequest
}

type planTool struct {
	App       string                     `json:"app"`
	Tool      string                     `json:"tool"`
	Arguments map[string]json.RawMessage `json:"arguments,omitempty"`
	// Asks is what the app asks before it does this, which the yes to the
	// step answers (E-1205). The platform asks the app for it.
	Asks string `json:"asks,omitempty"`
}

type planCall struct {
	App string `json:"app"`
	apiCall
	// Plain is what it does for the person, in the agent's words (E-1289).
	Plain string `json:"says,omitempty"`
}

// Outcomes of a step.
const (
	stepDone      = "done"
	stepUnchanged = "unchanged"
	stepStarted   = "started"
	stepFailed    = "failed"
	stepSkipped   = "skipped"
)

type stepResult struct {
	Says    string `json:"says" said:"platform"`
	Outcome string `json:"outcome"`
	// Detail says why a step failed, or what it left to read.
	Detail string `json:"detail,omitempty" said:"platform"`
	// Change is the change a step started, which runs on after the plan.
	Change string `json:"change,omitempty"`
	// Output is what a command that ran at once printed, or an app answered.
	Output string `json:"output,omitempty"`
}

type planResult struct {
	Steps []stepResult `json:"steps"`
	// Undo is the action undoAction takes back, all of the plan in one go
	// (E-1033); "" when nothing of it has a way back.
	Undo string `json:"undo,omitempty"`
}

// maxPlanSteps bounds a plan: a job, not a migration.
const maxPlanSteps = 50

// runPlan checks a plan and carries it out as the admin, or keeps an
// agent's plan as its task's proposal.
func (s *Server) runPlan(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var p plan
	if err := readJSON(r, &p); err != nil {
		return err
	}
	if err := s.checkPlan(r.Context(), c, &p); err != nil {
		return err
	}
	return s.planFor(w, r, c, p)
}

// planFor carries out a checked plan, or keeps an agent's as its task's
// proposal.
func (s *Server) planFor(w http.ResponseWriter, r *http.Request, c *Caller, p plan) error {
	ctx := r.Context()
	if c.Role == RoleAgent {
		ok, err := s.planAsked(ctx, &p)
		if err != nil {
			return err
		}
		if q := taskOf(ctx).Asked; ok {
			actionDetail(ctx, q.says())
			writeJSON(w, http.StatusOK, s.runSteps(s.asAsked(ctx), q.person(), p))
			return nil
		}
		if i := slices.IndexFunc(p.Steps, func(st planStep) bool { return st.Operation != nil && decides[st.Operation.Operation] }); i >= 0 {
			if op := p.Steps[i].Operation; op.Operation == "approveChange" {
				if e, err := s.askHere(ctx, op.Path["name"]); err != nil {
					return err
				} else if e != nil {
					return e
				}
			}
			return &Error{Status: http.StatusConflict, Code: "theirs-to-decide", Msg: "This decision is the person's, and it waits for them",
				Detail: "You make it for them only when they ask for it in this task, and only as it waits: with nothing but its revision. For what deletes something for good, their words must say that too.",
				Next:   []Step{{Text: "Say what waits, what it does and what you recommend, and ask them in one friendly sentence whether you should do it, by what it does and never by its number. Then call this with their yes in askedFor."}}}
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return s.keepProposal(w, r, "runPlan", raw, nil)
	}
	within, err := s.planWithin(ctx, &p)
	if err != nil {
		return err
	}
	if err := s.recent(ctx, c, within); err != nil {
		return err
	}
	if within > 0 {
		// It counts for all of its steps, however long the ones before take.
		as := *c
		as.SignedIn, c = time.Time{}, &as
	}
	if begins, ok := ctx.Value(begunKey{}).(func() error); ok {
		if err := begins(); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, s.runSteps(ctx, c, p))
	return nil
}

// roleGroup tells a group of the platform's own roles (cell-admins and the
// rest): making someone an admin of the cell is an admin's own act.
func roleGroup(name string) bool { return strings.HasPrefix(strings.ToLower(name), "cell-") }

// checkPlan checks each step as far as it goes before the steps ahead of
// it ran, and writes what it says. A step is checked again when it runs.
func (s *Server) checkPlan(ctx context.Context, c *Caller, p *plan) error {
	if n := len(p.Steps); n == 0 || n > maxPlanSteps {
		return errorf(http.StatusBadRequest, "a plan has 1 to %d steps, this one %d", maxPlanSteps, n)
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return identityError(err)
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	k := &planKnows{groups: groups, users: users, acts: map[string]bool{}}
	for i := range p.Steps {
		st := &p.Steps[i]
		st.Offer = nil
		does, err := s.checkStep(ctx, c, st, k)
		if err != nil {
			return stepError(i, err)
		}
		st.Says, st.Means, st.With = does.Says, does.Means, does.With
		k.makes(st)
	}
	groupOffers(p.Steps)
	return nil
}

// stepError names the step a failure is about.
func stepError(i int, err error) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	out := *e
	out.Msg = fmt.Sprintf("Step %d of the plan: %s", i+1, e.Msg)
	return &out
}

// planKnows is what a plan's step may name: the cell's groups and people, and
// what the steps before it make.
type planKnows struct {
	groups []keycloak.Group
	users  []keycloak.User
	// acts are the apps a step before this one does something in.
	acts map[string]bool
}

func (k *planKnows) hasGroup(name string) bool {
	return slices.ContainsFunc(k.groups, func(g keycloak.Group) bool { return g.Name == name })
}

func (k *planKnows) hasUser(name string) bool {
	return slices.ContainsFunc(k.users, func(u keycloak.User) bool { return u.Username == name && u.Removed == nil })
}

// ofApp makes an operation step that calls an app's tool a tool step, which
// says what the app does.
func (st *planStep) ofApp() {
	if st.Operation == nil || st.Tool != nil {
		return
	}
	if st.Operation.ofApp(); st.Operation.Operation != callTool {
		return
	}
	t := planTool{App: st.Operation.Path["name"], Tool: st.Operation.Path["tool"]}
	if raw := st.Operation.Body["arguments"]; raw == nil || json.Unmarshal(raw, &t.Arguments) == nil {
		st.Tool, st.Operation = &t, nil
	}
}

// makes adds what a step makes, for the steps after it.
func (k *planKnows) makes(st *planStep) {
	if app, _, ok := st.appCall(); ok {
		k.acts[app] = true
	}
	if st.Group != nil && st.Group.Remove {
		k.groups = slices.DeleteFunc(k.groups, func(g keycloak.Group) bool { return g.Name == st.Group.Name })
	} else if st.Group != nil && !k.hasGroup(st.Group.Name) {
		k.groups = append(k.groups, keycloak.Group{Name: st.Group.Name, Title: st.Group.Title, Kind: st.Group.Kind, Parent: st.Group.Parent})
	}
	if st.Person != nil && !k.hasUser(st.Person.Username) {
		k.users = append(k.users, keycloak.User{Username: st.Person.Username, Name: st.Person.Name, Email: st.Person.Email})
	}
}

// checkStep checks a step and gives what it says.
func (s *Server) checkStep(ctx context.Context, c *Caller, st *planStep, k *planKnows) (callWords, error) {
	st.ofApp()
	kinds := 0
	for _, set := range []bool{st.Group != nil, st.Members != nil, st.Person != nil, st.Access != nil, st.Command != nil, st.Tool != nil, st.Call != nil, st.Operation != nil} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		return callWords{}, errorf(http.StatusBadRequest, "a step is exactly one of group, members, person, access, command, tool, call or operation")
	}
	says := func(line string, err error) (callWords, error) { return callWords{deed: deed{Says: line}}, err }
	switch {
	case st.Group != nil:
		d, err := s.checkGroupStep(ctx, st.Group, k)
		return callWords{deed: d}, err
	case st.Members != nil:
		return says(checkMembersStep(st.Members, k))
	case st.Person != nil:
		return says(s.checkPersonStep(ctx, st.Person, k))
	case st.Access != nil:
		return says(s.checkAccessStep(ctx, c, st.Access, k))
	case st.Tool != nil:
		return says(s.checkToolStep(ctx, c, st, k.acts[st.Tool.App]))
	case st.Call != nil:
		does, err := says(s.checkCallStep(ctx, c, st))
		if err == nil {
			does.With = st.Call.to()
		}
		return does, err
	case st.Operation != nil:
		return s.checkOperation(ctx, c, st.Operation)
	}
	return s.checkCommandStep(ctx, c, st.Command)
}

// mayMake tells whether a step may make, change or remove a group so named.
func mayMake(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errorf(http.StatusBadRequest, "The group has no name yet | People find it by its name. | Give it one, such as Sales.")
	case roleGroup(name):
		return &Error{Status: http.StatusForbidden, Code: "role-group", Msg: fmt.Sprintf("%s is one of the platform's roles", name),
			Detail: "The platform's role groups stay as they are: nobody makes, changes or removes one. Who is in them can change.",
			Next:   []Step{{Text: "To give or take a role, use a step with members."}}}
	}
	return nil
}

func (s *Server) checkGroupStep(ctx context.Context, g *planGroup, k *planKnows) (deed, error) {
	if err := mayMake(g.Name); err != nil {
		return deed{}, err
	}
	if g.Remove {
		if g.Title != "" || g.Kind != "" || g.Parent != "" {
			return deed{}, errorf(http.StatusBadRequest, "a step that removes a group names only the group")
		}
		if !k.hasGroup(g.Name) {
			return deed{Says: g.Name + " is not there, so there is nothing to remove"}, nil
		}
		rm, _, err := s.removalOf(ctx, g.Name)
		if err != nil {
			return deed{}, err
		}
		return rm.deed(peopleNow{users: k.users, groups: k.groups}), nil
	}
	kind, err := groupKind(g.Kind, g.Parent)
	if err != nil {
		return deed{}, err
	}
	g.Kind = kind
	if g.Parent != "" && !k.hasGroup(g.Parent) {
		return deed{}, errorf(http.StatusBadRequest, "department %s does not exist, nor does a step before this one make it", g.Parent)
	}
	return deed{Says: groupSays(g, k.groups)}, nil
}

func checkMembersStep(m *planMembers, k *planKnows) (string, error) {
	if !roleGroup(m.Group) {
		if err := mayMake(m.Group); err != nil {
			return "", err
		}
	}
	if !k.hasGroup(m.Group) {
		return "", errorf(http.StatusBadRequest, "group %s does not exist, nor does a step before this one make it", m.Group)
	}
	if len(m.Add)+len(m.Remove) == 0 {
		return "", errorf(http.StatusBadRequest, "members: add or remove someone")
	}
	for _, u := range m.Add {
		if slices.Contains(m.Remove, u) {
			return "", errorf(http.StatusBadRequest, "%s is both added and removed", u)
		}
		if !k.hasUser(u) {
			return "", errorf(http.StatusBadRequest, "nobody is called %s, nor does a step before this one make them: a person step makes the account", u)
		}
	}
	return membersSays(m, k), nil
}

func (s *Server) checkPersonStep(ctx context.Context, p *planPerson, k *planKnows) (string, error) {
	if !userName.MatchString(p.Username) {
		return "", errorf(http.StatusBadRequest, "%q does not work as a username | Small letters, digits, dots, dashes and underscores, 2 to 63 of them. | Try one like anna.weber.", p.Username)
	}
	if strings.TrimSpace(p.Name) == "" {
		return "", errorf(http.StatusBadRequest, "The name is missing | Colleagues see it everywhere. | Enter it as they are called.")
	}
	i := slices.IndexFunc(k.users, func(u keycloak.User) bool { return strings.EqualFold(u.Username, p.Username) })
	if i >= 0 && k.users[i].Removed != nil {
		return "", errorf(http.StatusConflict, "%s was removed | They need their account back first. | An admin restores them under Team (listUsers)", p.Username)
	}
	if i >= 0 && k.users[i].Machine {
		return "", errorf(http.StatusForbidden, "This account belongs to a program | %s is not a person. | An admin looks after it under Team.", p.Username)
	}
	if p.Invite {
		if err := s.mailsInvites(ctx, p.Username, p.Email); err != nil {
			return "", err
		}
	}
	if i >= 0 {
		if err := accountDiffers(p, &k.users[i]); err != nil {
			return "", err
		}
		p.Invite = false // only a new account is invited by a plan
		return personSays(p, &k.users[i], nil), nil
	}
	apps, err := s.guestFits(ctx, &userRequest{Username: p.Username, Name: p.Name, Email: p.Email, Guest: p.Guest, Apps: p.Apps})
	if err != nil {
		return "", err
	}
	if p.Until != nil {
		if err := s.leaveTime(*p.Until); err != nil {
			return "", err
		}
	}
	return personSays(p, nil, apps), nil
}

func (s *Server) checkAccessStep(ctx context.Context, c *Caller, a *planAccess, k *planKnows) (string, error) {
	app, err := s.planApp(ctx, c, a.App)
	if err != nil {
		return "", err
	}
	if a.People != nil {
		if err := mayLetIn(app, k.users, *a.People, a.Groups == nil); err != nil {
			return "", err
		}
		if len(a.People.Add)+len(a.People.Remove) == 0 {
			return "", errorf(http.StatusBadRequest, "people: say who comes in (add) or goes (remove)")
		}
	}
	if a.Groups != nil || a.People == nil {
		a.Groups = orEmpty(slices.Compact(slices.Sorted(slices.Values(a.Groups))))
	}
	for _, g := range a.Groups {
		if !k.hasGroup(g) && !roleGroup(g) {
			return "", errorf(http.StatusBadRequest, "group %s does not exist, nor does a step before this one make it", g)
		}
	}
	return accessSays(a, app, k), nil
}

// checkToolStep checks a step with an app's tool. after says that a step
// before it does something in the same app, so what the app says to it now need
// not hold then.
func (s *Server) checkToolStep(ctx context.Context, c *Caller, st *planStep, after bool) (string, error) {
	t := st.Tool
	if c.Role == RoleAgent {
		t.Asks = "" // only the app says what it asks
	}
	app, err := s.planApp(ctx, c, t.App)
	if err != nil {
		return "", err
	}
	if !toolName.MatchString(t.Tool) {
		return "", errorf(http.StatusBadRequest, "tool %q: the tool's name, as listAppTools gives it", t.Tool)
	}
	args, err := json.Marshal(t.Arguments)
	if err != nil {
		return "", err
	}
	if len(args) > 8<<10 {
		return "", errorf(http.StatusBadRequest, "the tool's arguments have %d bytes, at most 8192", len(args))
	}
	if err := oneKeyEach(t.Arguments); err != nil {
		return "", err
	}
	call := toolCall(t.Tool, t.Arguments)
	if p, err := s.personOf(ctx, c); err == nil {
		// A name or an argument the app does not have fails now, not after
		// somebody's yes. While the app does not say what it has, nobody
		// knows: then there is no rule to offer either.
		tool, err := s.toolOf(ctx, app, p, t.Tool)
		var e *Error
		switch {
		case err == nil:
			t.Tool = tool.name
			if t.Arguments, err = tool.fits(app, t.Arguments); err != nil {
				return "", err
			}
			call = toolCall(tool.name, t.Arguments)
			if c.Role == RoleAgent {
				st.Offer = s.offer(ctx, c, app, call, tool.mark)
			}
			if c.Role == RoleAgent && tool.mark.Asks {
				if t.Asks, err = s.wouldAsk(ctx, app, p, tool, argsOf(t.Arguments)); err != nil && !after {
					return "", err
				}
			}
			return toolSays(app, tool, call, t.Asks), nil
		case errors.As(err, &e) && e.Code == "no-tool":
			return "", err
		}
	}
	return callSays(app, call), nil
}

func (s *Server) checkCallStep(ctx context.Context, c *Caller, st *planStep) (string, error) {
	app, err := s.planApp(ctx, c, st.Call.App)
	if err != nil {
		return "", err
	}
	if err := st.Call.check(); err != nil {
		return "", err
	}
	if c.Role == RoleAgent && !reads(st.Call.Method) {
		st.Offer = s.offer(ctx, c, app, st.Call.appCall(), toolMark{})
	}
	if st.Call.Plain, err = st.Call.callWords(); err != nil {
		return "", err
	}
	return st.Call.says(app), nil
}

func (s *Server) checkCommandStep(ctx context.Context, c *Caller, cmd *planCommand) (callWords, error) {
	app, err := s.planApp(ctx, c, cmd.App)
	if err != nil {
		return callWords{}, err
	}
	cc, err := planCommandOf(app, cmd.commandRequest)
	if err != nil {
		return callWords{}, err
	}
	return callWords{deed: deed{Says: commandTitle(titleOf(app), cc)}, With: goesTo(cc.Reaches())}, nil
}

// planApp is an app a step names. An agent whose task stays with one app
// (only) plans for that app, its copy or one an admin gave it, as for a
// change; any other plans for every app.
func (s *Server) planApp(ctx context.Context, c *Caller, name string) (*cellv1.App, error) {
	app, err := s.app(ctx, name)
	if err != nil {
		return nil, err
	}
	if c.Role == RoleAgent {
		if task := taskOf(ctx); task.only() != "" && name != task.App && name != copyName(task.App) && !task.reaches(name) {
			return nil, errorf(http.StatusForbidden, "task %s is about %s, not %s: a plan for %s belongs into a task about the cell or about %s", task.Name, task.App, name, name, name)
		}
	}
	return app, nil
}

// noInviteMail is why an invite cannot go by mail; "" when it can.
func (s *Server) noInviteMail(ctx context.Context, username, email string) (string, error) {
	m, err := s.Identity.GetMail(ctx)
	if err != nil {
		return "", identityError(err)
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return "", err
	}
	kept, err := s.keepsMail(ctx, o, email)
	switch {
	case err != nil:
		return "", err
	// What stays true when the cell sends mail comes first.
	case kept:
		return email + " is a mailbox in the cell, which opens only once " + username + " can sign in; a private address would get it", nil
	case email == "":
		return "there is no mail address for " + username, nil
	case m == nil:
		return "the cell sends no mail yet", nil
	}
	return "", nil
}

// mailsInvites refuses an invite a plan cannot send: one that does not go by
// mail is a one-time password, which must not pass through a task. The headline
// is the reason: an agent that read "without mail" told people that the cell
// sends none.
func (s *Server) mailsInvites(ctx context.Context, username, email string) error {
	why, err := s.noInviteMail(ctx, username, email)
	if err != nil || why == "" {
		return err
	}
	return &Error{Status: http.StatusConflict, Code: "invite-without-mail", Msg: "No invitation can go out: " + why,
		Detail: "This is the reason, and there is no other. The account itself works without it.",
		Next:   []Step{{Text: "Leave invite out and tell them this reason. An admin then invites " + username + " under Team, which shows a password once to hand over."}}}
}

func groupSays(g *planGroup, groups []keycloak.Group) string {
	what := "a plain group"
	switch g.Kind {
	case keycloak.KindDepartment:
		what = "a department"
	case keycloak.KindTeam:
		what = "a team of " + calledAll([]string{g.Parent}, groups)[0]
	}
	i := slices.IndexFunc(groups, func(x keycloak.Group) bool { return x.Name == g.Name })
	switch {
	case i < 0:
		return "Create " + cmp.Or(g.Title, g.Name) + " as " + what
	case g.Title != "" && g.Title != groups[i].Title:
		return "Call " + cmp.Or(groups[i].Title, g.Name) + " " + g.Title + " from now on, as " + what
	case groups[i].Kind == g.Kind && groups[i].Parent == g.Parent:
		return cmp.Or(groups[i].Title, g.Name) + " stays " + what + " (it is so already)"
	}
	return "Make " + cmp.Or(groups[i].Title, g.Name) + " " + what
}

// roleSays is what a member of a role group is, in words.
var roleSays = map[string]string{"cell-admins": "an admin", "cell-managers": "a manager", "cell-auditors": "an auditor", "cell-viewers": "a viewer"}

// calledAll are the names people know the groups by (E-911).
func calledAll(names []string, groups []keycloak.Group) []string {
	out := slices.Clone(names)
	for i, n := range out {
		if at := slices.IndexFunc(groups, func(g keycloak.Group) bool { return g.Name == n }); at >= 0 {
			out[i] = groupCalled(groups[at])
		}
	}
	return out
}

func membersSays(m *planMembers, k *planKnows) string {
	called := calledAll([]string{m.Group}, k.groups)[0]
	come, leave := cell.AndList(calledUsers(m.Add, k.users)), cell.AndList(calledUsers(m.Remove, k.users))
	role := roleSays[strings.ToLower(m.Group)]
	as := func(who []string) string {
		if len(who) == 1 {
			return role
		}
		_, one, _ := strings.Cut(role, " ")
		return one + "s"
	}
	var parts []string
	say := func(who []string, line string) {
		if len(who) > 0 {
			parts = append(parts, line)
		}
	}
	switch {
	case m.Group == GroupGuests:
		say(m.Add, "count "+come+" as from outside: they open only the apps they are let in to")
		say(m.Remove, "count "+leave+" as working here from now on")
	case role != "":
		say(m.Add, "make "+come+" "+as(m.Add)+" of the cell")
		if len(m.Remove) == 1 {
			say(m.Remove, leave+" is no longer "+role+" of the cell")
		} else {
			say(m.Remove, leave+" are no longer "+as(m.Remove)+" of the cell")
		}
	default:
		say(m.Add, "add "+come+" to "+called)
		say(m.Remove, "take "+leave+" out of "+called)
	}
	s := strings.Join(parts, "; ")
	return strings.ToUpper(s[:1]) + s[1:]
}

func personSays(p *planPerson, now *keycloak.User, apps []*cellv1.App) string {
	if now != nil {
		return p.Username + " has an account as planned (nothing to change)"
	}
	who := p.Username
	if p.Email != "" {
		who += ", " + p.Email
	}
	s := fmt.Sprintf("Create an account for %s (%s)", p.Name, who)
	if p.Invite {
		s = fmt.Sprintf("Create an account for %s (%s) and mail an invite", p.Name, who)
	}
	switch {
	case p.Guest:
		return s + "; " + guestSays(apps, p.Until)
	case p.Until != nil:
		return s + "; their access ends on " + p.Until.UTC().Format(cell.Stamp)
	}
	return s
}

// accountDiffers refuses a person step for an account that is already there
// with another name or address: a plan only creates accounts, since the
// address is where a reset password goes (E-531).
func accountDiffers(p *planPerson, u *keycloak.User) error {
	if len(p.Apps) > 0 || p.Until != nil || p.Guest != isGuest(u.Groups) {
		return &Error{Status: http.StatusConflict, Code: "account-exists", Msg: fmt.Sprintf("%s already has an account", cmp.Or(u.Name, u.Username)),
			Detail: "This step only makes new accounts. It would change nothing about the apps they open or when their access ends.",
			Next: []Step{{Text: "Say which apps they open in a step of its own.", Operation: "setGuestApps"}, {Text: "Set when their access ends in a step of its own.", Operation: "setLeave"},
				{Text: "Someone who works here becomes a person from outside, or the other way round, through the group " + GroupGuests + ".", Operation: "changeGroupMembers"}}}
	}
	if u.Name == p.Name && (p.Email == "" || strings.EqualFold(u.Email, p.Email)) {
		return nil
	}
	now := u.Name
	if u.Email != "" {
		now += ", " + u.Email
	}
	return &Error{Status: http.StatusConflict, Code: "account-exists", Msg: fmt.Sprintf("%s already has an account (%s)", u.Username, now),
		Detail: "A plan only creates accounts. It never changes the name or mail address of one that is there: the address is where a new password goes.",
		Next:   []Step{{Text: "Leave this step out if the account is the right one."}, {Text: "Ask an admin to change the name or address under Team."}}}
}

// accessSays is who opens app once the step ran, beside who does now.
func accessSays(a *planAccess, app *cellv1.App, k *planKnows) string {
	now := "everyone"
	if open := calledOpen(app, app.Spec.Access.Groups, k); len(open) > 0 {
		now = strings.Join(open, ", ")
	}
	title, to := titleOf(app), calledOpen(app, a.Groups, k)
	if p := a.People; p != nil {
		come, left := cell.AndList(calledUsers(p.Add, k.users)), cell.AndList(calledUsers(p.Remove, k.users))
		switch {
		case a.Groups == nil && len(p.Add) == 0:
			return "Close " + title + " for " + left + " (now: " + now + ")"
		case a.Groups == nil && len(p.Remove) == 0:
			return "Let " + come + " open " + title + " (now: " + now + ")"
		case a.Groups == nil:
			return "Let " + come + " open " + title + ", and no longer " + left + " (now: " + now + ")"
		case len(p.Add) > 0:
			to = append(to, come)
		}
	}
	if len(to) == 0 {
		return "Open " + title + " to everyone who signs in to the cell (now: " + now + ")"
	}
	return "Open " + title + " to " + strings.Join(to, ", ") + " (now: " + now + ")"
}

// calledOpen are the groups that open app as people call them, and its single
// people by their names instead of the group that holds them.
func calledOpen(app *cellv1.App, names []string, k *planKnows) []string {
	out := calledAll(names, k.groups)
	if own := ownGroup(app.Name, names, k.groups); own != nil {
		out[slices.Index(names, own.Name)] = people(calledUsers(own.Members, k.users))
	}
	return out
}

// runSteps runs the steps in order as the admin c and stops at the first
// that fails: the steps before it stay done, the rest do not run.
func (s *Server) runSteps(ctx context.Context, c *Caller, p plan) planResult {
	res := planResult{Steps: make([]stepResult, len(p.Steps))}
	note, _ := ctx.Value(actionKey{}).(*actionNote)
	if note == nil {
		note = &actionNote{}
	}
	failed := false
	for i, st := range p.Steps {
		r := &res.Steps[i]
		r.Says = st.Says
		if failed {
			r.Outcome = stepSkipped
			continue
		}
		parts, targets := len(note.parts), len(note.targets)
		if err := s.runStep(ctx, c, st, r); err != nil {
			failed = true
			r.Outcome, r.Detail = stepFailed, failureText(err)
			if e := (*Error)(nil); errors.As(err, &e) && e.Code == "app-said-no" {
				r.Output = e.Raw // what the agent finds the cause in
			}
		} else if r.Outcome != stepUnchanged && len(note.parts) == parts {
			// Nothing takes it back by itself: it stands in the record.
			did(ctx, nil, st.action(), st.on(note.targets[targets:])...)
		}
	}
	if slices.ContainsFunc(note.parts, func(p store.Part) bool { return len(p.Back) > 0 }) {
		res.Undo = strconv.FormatInt(note.id, 10)
	}
	return res
}

// action is what a step did, as the record calls it.
func (st *planStep) action() string {
	switch {
	case st.Operation != nil:
		return st.Operation.Operation
	case st.Command != nil:
		return "command"
	case st.Group != nil:
		return "deleteGroup"
	case st.Members != nil:
		return "changeGroupMembers"
	}
	return "call"
}

// on is what a step acted on: the app it names, else what it noted.
func (st *planStep) on(noted []string) []string {
	app := ""
	switch {
	case st.Command != nil:
		app = st.Command.App
	case st.Tool != nil:
		app = st.Tool.App
	case st.Call != nil:
		app = st.Call.App
	}
	if app != "" {
		return []string{"app/" + app}
	}
	if len(noted) == 0 {
		return []string{"cell"}
	}
	return slices.Clone(noted)
}

// failureText is an error as one line: its headline, its cause and what to do.
func failureText(err error) string {
	out := []string{causeText(err)}
	var e *Error
	if !errors.As(err, &e) {
		return out[0]
	}
	if len(e.Next) > 0 {
		out = append(out, "Next: "+e.Next[0].Text)
		if link := e.Next[0].Link; link != "" {
			out = append(out, "It is done at "+link)
		}
	}
	return inSentences(out...)
}

// causeText is failureText for who says themselves what comes next.
func causeText(err error) string {
	var e *Error
	if !errors.As(err, &e) {
		return err.Error()
	}
	return inSentences(e.Msg, e.Detail)
}

// inSentences joins what each part says into running text.
func inSentences(parts ...string) string {
	var b strings.Builder
	for _, p := range parts {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(p)
		if !strings.ContainsAny(p[len(p)-1:], ".!?:") {
			b.WriteByte('.')
		}
	}
	return b.String()
}

func (s *Server) runStep(ctx context.Context, c *Caller, st planStep, r *stepResult) error {
	r.Outcome = stepDone
	switch {
	case st.Group != nil:
		g := st.Group
		groups, err := s.Identity.ListGroups(ctx)
		if err != nil {
			return identityError(err)
		}
		i := slices.IndexFunc(groups, func(x keycloak.Group) bool { return x.Name == g.Name })
		if g.Remove {
			if i < 0 {
				r.Outcome = stepUnchanged
				return nil
			}
			return s.as(ctx, c, s.deleteGroup, map[string]string{"name": g.Name}, nil, nil)
		}
		if i < 0 {
			return s.as(ctx, c, s.createGroup, nil, map[string]string{"name": g.Name, "title": g.Title, "kind": g.Kind, "parent": g.Parent}, nil)
		}
		same, title := groups[i].Kind == g.Kind && groups[i].Parent == g.Parent, g.Title != "" && g.Title != groups[i].Title
		if same && !title {
			r.Outcome = stepUnchanged
			return nil
		}
		body := map[string]string{}
		if title {
			body["title"] = g.Title
		}
		if !same {
			body["kind"], body["parent"] = cmp.Or(g.Kind, "group"), g.Parent
		}
		return s.as(ctx, c, s.setGroupStructure, map[string]string{"name": g.Name}, body, nil)
	case st.Members != nil:
		m := st.Members
		groups, err := s.Identity.ListGroups(ctx)
		if err != nil {
			return identityError(err)
		}
		i := slices.IndexFunc(groups, func(x keycloak.Group) bool { return x.Name == m.Group })
		if i < 0 {
			return errorf(http.StatusNotFound, "There is no such group | None here is called %s. It has another name, or was removed. | Pick one from Team (listGroups)", m.Group)
		}
		has := groups[i].Members
		add := slices.DeleteFunc(slices.Clone(m.Add), func(u string) bool { return slices.Contains(has, u) })
		remove := slices.DeleteFunc(slices.Clone(m.Remove), func(u string) bool { return !slices.Contains(has, u) })
		if len(add)+len(remove) == 0 {
			r.Outcome = stepUnchanged
			return nil
		}
		return s.as(ctx, c, s.changeGroupMembers, map[string]string{"name": m.Group}, map[string][]string{"add": add, "remove": remove}, nil)
	case st.Person != nil:
		return s.runPerson(ctx, c, st.Person, r)
	case st.Operation != nil:
		return s.runOperation(ctx, c, st.Operation, r)
	case st.Access != nil:
		a := st.Access
		app, err := s.app(ctx, a.App)
		if err != nil {
			return err
		}
		if a.People == nil && sameSet(a.Groups, app.Spec.Access.Groups) {
			r.Outcome = stepUnchanged
			return nil
		}
		body := map[string]any{"reason": cmp.Or(st.Why, st.Says)}
		if a.Groups != nil || a.People == nil {
			body["groups"] = orEmpty(a.Groups)
		}
		if a.People != nil {
			body["people"] = a.People
		}
		var ch struct{ Name string }
		if err := s.as(ctx, c, s.setAccess, map[string]string{"name": app.Name}, body, &ch); err != nil || ch.Name == "" {
			return err // without a change of the app they are in already
		}
		r.Outcome, r.Change = stepStarted, ch.Name
		did(ctx, calling("undoChange", ch.Name, nil), "setAccess", "app/"+app.Name, "change/"+ch.Name)
		return s.approveAs(ctx, c, ch.Name)
	}
	if st.Tool != nil || st.Call != nil {
		return s.runAppStep(ctx, c, st, r)
	}
	return s.runCommandStep(ctx, c, st, r)
}

// toolName is the name of an app's MCP tool.
var toolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// runAppStep acts inside an app as the person who runs the plan (E-535),
// with their own sign-in or key: what the app lets them do, it does.
func (s *Server) runAppStep(ctx context.Context, c *Caller, st planStep, r *stepResult) error {
	p := whom{ID: c.ID, Username: c.Username, Token: c.Token}
	if st.Tool != nil {
		app, err := s.app(ctx, st.Tool.App)
		if err != nil {
			return err
		}
		res, err := s.useAsked(ctx, app, p, st.Tool)
		if err != nil {
			return err
		}
		if toolFailed(res) {
			return saidNo(app, modeltext.Tool(res))
		}
		r.Output = excerpt(modeltext.Tool(res), 2000)
		return nil
	}
	app, err := s.app(ctx, st.Call.App)
	if err != nil {
		return err
	}
	ans, err := s.callApp(ctx, app, p, st.Call.apiCall)
	if err != nil {
		return err
	}
	if ans.Status >= 400 {
		return saidNo(app, ans.Body)
	}
	r.Output = fmt.Sprintf("%d %s", ans.Status, excerpt(ans.Body, 2000))
	return nil
}

// excerpt is at most n bytes of an app's answer, for a person or a model.
func excerpt(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return strings.ToValidUTF8(string(b[:n]), "") + " ..."
}

func (s *Server) runPerson(ctx context.Context, c *Caller, p *planPerson, r *stepResult) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	if i := slices.IndexFunc(users, func(u keycloak.User) bool { return strings.EqualFold(u.Username, p.Username) }); i >= 0 {
		u := users[i]
		if u.Removed != nil || u.Machine {
			return errorf(http.StatusConflict, "This account cannot be used for that | %s was removed, or belongs to a program. | An admin decides on it under Team (listUsers)", u.Username)
		}
		if err := accountDiffers(p, &u); err != nil {
			return err
		}
		r.Outcome = stepUnchanged
		return nil
	}
	if p.Invite {
		// Checked again: mail may have gone since the plan was proposed.
		if err := s.mailsInvites(ctx, p.Username, p.Email); err != nil {
			return err
		}
	}
	var made struct {
		Invite *inviteState `json:"invite"`
	}
	if err := s.as(ctx, c, s.createUser, nil, userRequest{Username: p.Username, Name: p.Name, Email: p.Email, Guest: p.Guest, Apps: p.Apps, Until: p.Until, Invite: p.Invite}, &made); err != nil {
		return err
	}
	if p.Invite && made.Invite == nil {
		return errorf(http.StatusConflict, "The account is there, only the invite is not | The mail to %s did not go out. | Invite %s again under Team (listUsers)", p.Username, p.Username)
	}
	return nil
}

// planDone tells the agent how its approved plan went, step by step.
func planDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var res planResult
	if err := json.Unmarshal(answer, &res); err != nil {
		return "", fmt.Errorf("reading the plan's answer: %w", err)
	}
	return planText(res), nil
}

func planText(res planResult) string {
	lines := []string{"the plan ran as follows:"}
	for i, r := range res.Steps {
		line := fmt.Sprintf("%d. %s: %s", i+1, r.Says, r.Outcome)
		switch {
		case r.Change != "":
			line += " as change " + r.Change + ", which runs on: you hear how it ends"
		case r.Detail != "":
			line += ": " + r.Detail
		}
		if r.Output != "" {
			line += "\n   output: " + r.Output
		}
		lines = append(lines, line)
	}
	if res.Undo != "" {
		lines = append(lines, "undoAction with id "+res.Undo+" undoes all of it in one go, if they want that")
	}
	if slices.ContainsFunc(res.Steps, func(r stepResult) bool { return r.Outcome == stepFailed }) {
		lines = append(lines, "The steps before the failed one stay done and the rest did not run: propose a plan for what is left once you know why it failed")
	}
	return strings.Join(lines, "\n")
}
