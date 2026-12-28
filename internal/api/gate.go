package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The gate: who calls, in which role, and whether they may. Every call goes
// through wrap before its handler runs.

// Roles, from identity groups. An account in none of the groups logs in
// but has no role: the identity also holds everyone who only uses apps.
const (
	RoleAdmin   = "admin"
	RoleManager = "manager"
	RoleAuditor = "auditor"
	RoleAgent   = "agent"
	RoleViewer  = "viewer"
	RoleNone    = "none"

	GroupAdmins   = cell.AdminGroup
	GroupManagers = "cell-managers"
	GroupAuditors = "cell-auditors"
	GroupViewers  = "cell-viewers"
	GroupAgents   = cell.AgentGroup
)

// Managers and auditors read what viewers read, and more on the routes in
// granted: an auditor reads who may do what and what was done, a manager
// decides on changes to their departments' apps (decider says which).
// Neither changes anything else.
var rank = map[string]int{RoleNone: 0, RoleViewer: 1, RoleManager: 1, RoleAuditor: 1, RoleAgent: 2, RoleAdmin: 3}

var granted = map[string]map[string]bool{
	RoleAuditor: {"GET /v0/users": true, "GET /v0/users/{name}": true, "GET /v0/groups": true, "GET /v0/security": true, "GET /v0/login-policy": true, "GET /v0/actions": true, "GET /v0/sso-clients": true,
		"GET /v0/support": true, "GET /v0/malware": true, "GET /v0/devices": true, "GET /v0/vulnerabilities": true, "GET /v0/quarantine": true, "GET /v0/boundary": true, "GET /v0/processing": true, "GET /v0/breaches": true, "GET /v0/wiring": true, "GET /v0/sign-ins": true, "GET /v0/alerts": true, "GET /v0/alerts/{name}": true,
		"GET /v0/protection": true, "GET /v0/protection/bans": true, "GET /v0/mail/senders": true, "GET /v0/certificates": true,
		"GET /v0/apps/{name}/rules": true, "POST /v0/apps/{name}/rules/check": true, "GET /v0/places": true},
	RoleManager: {"POST /v0/changes/{name}/approve": true, "POST /v0/changes/{name}/reject": true},
}

// Caller is the authenticated user of a request.
type Caller struct {
	// ID is the account's id, which a later account of the same name does
	// not get.
	ID       string   `json:"-"`
	Username string   `json:"username"`
	Role     string   `json:"role"`
	Groups   []string `json:"groups"`
	// Via is ViaAssistant for a call of the person's own assistant, ViaApp
	// for one of an app for the person signed in to it.
	Via string `json:"via,omitempty"`
	// App is the app whose client the token is from, for ViaApp (E-445).
	App string `json:"app,omitempty"`
	// Language is the one of cell.Languages they read (E-1130); empty until
	// their browser or they themselves said one.
	Language string `json:"language,omitempty"`
	// At is when the call came in, before anybody looked whose it is; zero
	// for what the platform does itself.
	At time.Time `json:"-"`
	// Checked is when the identity last vouched for the login; zero when not known.
	Checked time.Time `json:"-"`
	// SignedIn is when they last typed their password (auth_time); a renewal
	// of the token keeps it (E-1141). Zero for an account that has none.
	SignedIn time.Time `json:"-"`
	// Session is the browser session they signed in to, which an app's token
	// for them names too; empty without one.
	Session string `json:"-"`
	// Token is the bearer token of the request, which the platform
	// exchanges for one of an app when it acts there as the caller (E-535).
	Token string `json:"-"`
	// Client is the assistant's own at the identity, for ViaAssistant.
	Client string `json:"-"`
	// For is the role of the person an agent's task works for, when that
	// person is no admin: the agent reads as they would (E-234).
	For string `json:"-"`
	// Support describes a support account's access for the record; empty
	// for everyone else (E-392).
	Support string `json:"-"`
	// Desk is whose assistant does an agent's work (E-893), for the record.
	Desk string `json:"-"`
}

// toModel tells whether what c reads goes on to a model or an app that is
// not the cell's to answer for: an agent's reads, and those of an assistant
// or app that acts for a person. No secret does (E-103).
func (c *Caller) toModel() bool { return c.Role == RoleAgent || c.Via != "" }

// ViaAssistant marks a call a person's assistant makes through the MCP
// gateway (E-141).
const ViaAssistant = "assistant"

// ViaApp marks a call an app makes for the person signed in to it, with a
// token its own client exchanged (E-445).
const ViaApp = "app"

// ViaA2A marks what an outside agent sends through A2A (E-99): its words,
// not the person's whose token it holds.
const ViaA2A = "a2a"

// RoleOf maps identity groups to an API role: admins may do everything,
// managers decide on their departments' changes, auditors read the record,
// agents read and propose changes, viewers read, everyone else nothing. A
// person in more than one group gets the role that may do most; one among
// the people's roles stays one also in cell-agents: agents are the
// platform's own accounts, and a person reads outside of tasks.
func RoleOf(groups []string) string {
	switch {
	case slices.Contains(groups, GroupAdmins):
		return RoleAdmin
	case slices.Contains(groups, GroupManagers):
		return RoleManager
	case slices.Contains(groups, GroupAuditors):
		return RoleAuditor
	case slices.Contains(groups, GroupViewers):
		return RoleViewer
	case slices.Contains(groups, GroupAgents):
		return RoleAgent
	}
	return RoleNone
}

func (s *Server) wrap(rt route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w = speaking(w, r)
		// A GET has no body. Go would wait for an announced one before any
		// answer, so it is refused at once: the read ends now, and the
		// connection closes after the answer.
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.ContentLength != 0 {
			if err := http.NewResponseController(w).SetReadDeadline(time.Now()); err != nil {
				writeError(w, unexpected(err))
				return
			}
			_ = r.Body.Close() // fails at once on a body not yet sent; the answer is the same
			writeError(w, errorf(http.StatusBadRequest, "a %s request has no body", r.Method))
			return
		}
		var c *Caller
		if rt.role != "" {
			var err error
			if c = insider(r.Context()); c == nil {
				c, err = s.byPass(w, r, rt)
			}
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if c == nil {
				token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
				if !ok || token == "" {
					writeError(w, errorf(http.StatusUnauthorized, "You are not signed in | The cell does not know who asks. | Sign in."))
					return
				}
				came := s.now()
				if c, err = s.caller(r.Context(), token); errors.Is(err, keycloak.ErrAway) {
					writeError(w, signInAway(err))
					return
				} else if err != nil {
					writeError(w, s.signedOut(r.Context(), err))
					return
				}
				c.Token, c.At = token, came
				// A support account's role comes from its grant, call by call.
				if c, err = s.asSupport(r.Context(), c); err != nil {
					s.fail(w, r, err)
					return
				}
				if err := s.tooLong(r.Context(), c); err != nil {
					s.fail(w, r, err)
					return
				}
			}
			forWhom(w, c)
			if err := s.callerMay(r, c, rt); err != nil {
				s.refuse(rt, w, r, c, err)
				return
			}
			// What changes something waits for the end of an update that is at
			// the cell's data (E-1580). Here nothing of it has begun, so the
			// same call works in a moment. An assistant's tools say it one by one.
			if rt.method != http.MethodGet && rt.path != toolsPath {
				if err := format.Held(r.Context(), s.Kube); errors.Is(err, format.ErrHeld) {
					writeError(w, updating(false))
					return
				} else if err != nil {
					s.fail(w, r, err)
					return
				}
			}
			if err := s.recentForRoute(r.Context(), c, rt); err != nil {
				s.fail(w, r, err)
				return
			}
			if c.Role == RoleAgent {
				ctx, err := s.withAgent(r.Context(), c)
				if err != nil {
					s.refuse(rt, w, r, c, err)
					return
				}
				r = r.WithContext(ctx)
			}
			if c.Role == RoleAgent && !freeOfTask(r, rt.method+" "+rt.path) {
				ctx, err := s.inTask(r, c)
				if err != nil {
					s.refuse(rt, w, r, c, err)
					return
				}
				r = r.WithContext(ctx)
				s.headTask(ctx, w)
				sw := &statusWriter{ResponseWriter: w, step: true}
				defer func() {
					// A call its handler aborted, such as a log stream that
					// broke, has no answer: its step shows nothing.
					if p := recover(); p != nil {
						panic(p)
					}
					s.answered(context.WithoutCancel(ctx), sw)
				}()
				w = sw
				// Checked on every call, after it is recorded: an agent whose
				// spec an admin narrows stops at its next call.
				if r, c, err = s.agentCall(r, c, rt); err != nil {
					s.refuse(rt, w, r, c, err)
					return
				}
			}
		}
		if err := s.limited(rt, r, c); err != nil {
			s.fail(w, r, err)
			return
		}
		r = r.WithContext(readIn(r, c))
		if rt.method == http.MethodGet {
			// From here on lists come from memory (kept); who may read was
			// decided on the cluster itself.
			r = r.WithContext(context.WithValue(r.Context(), answersGet{}, true))
		}
		run := rt
		if c != nil && c.Role == RoleAgent {
			run.handle = s.agentRun(rt)
		}
		// Support's reads are recorded too (E-392).
		if (rt.method != http.MethodGet || c != nil && c.Support != "") && s.Actions != nil && (!unrecorded[rt.method+" "+rt.path] || c != nil && c.Role == RoleAgent && (rt.path == callPath || rt.path == appToolPath)) {
			s.act(run, w, r, c)
			return
		}
		if err := run.handle(w, r, c); err != nil {
			s.fail(w, r, err)
		}
	}
}

// callerMay refuses c a call of rt that their role does not reach, or that
// they make through an assistant or an app that may not make it for them.
func (s *Server) callerMay(r *http.Request, c *Caller, rt route) error {
	if err := s.roleMay(r, c, rt); err != nil {
		return err
	}
	switch c.Via {
	case ViaAssistant:
		return directly(r.Context(), rt)
	case ViaApp:
		return s.appMay(r.Context(), c.App, rt)
	}
	return nil
}

// agentCall checks a call of rt an agent makes in its task, recorded
// already, and answers the request and the caller it goes on as. What one
// app's logs say must not end up in another's, so a task the platform opened
// about an app reads and changes that app only. A person's conversation
// reaches what they reach (E-880).
func (s *Server) agentCall(r *http.Request, c *Caller, rt route) (*http.Request, *Caller, error) {
	r, err := s.callAsSaid(r, c, rt)
	if err != nil {
		return r, c, err
	}
	a, task := agentOf(r.Context()), taskOf(r.Context())
	op, err := operationOf(rt)
	if err != nil {
		return r, c, err
	}
	call, get := rt.method+" "+rt.path, rt.method == http.MethodGet
	task.Op, task.Reads = op.ID, get
	ctx := context.WithValue(r.Context(), taskKey{}, task)
	r = r.WithContext(ctx)
	app := task.App
	if pathApp(call) {
		app = task.aboutApp(r.PathValue("name"))
	}
	if err := mayTake(a, task.Kind, task.App); err != nil {
		return r, c, err
	}
	if err := mayCall(a, rt.method, rt.path, task.holds(app)); err != nil {
		return r, c, askable(a, task, err)
	}
	if task.Kind == cellv1.TaskRequest && !slices.Contains(cellv1.RequestCalls, op.ID) {
		// What staff write steers this task, so no tool or right of the
		// agent's counts beyond these (E-496).
		return r, c, errorf(http.StatusForbidden, "a request's task only looks for what the request would be: %s", opList(cellv1.RequestCalls))
	}
	if task.Kind == cellv1.TaskAlert && !slices.Contains(cellv1.AlertCalls, op.ID) {
		// What the app called its programs steers this task, so it reads the
		// app and gives its verdict, nothing more (E-517).
		return r, c, errorf(http.StatusForbidden, "an alert's task only reads the app and sorts the alert: %s", opList(cellv1.AlertCalls))
	}
	if err := s.ancestorsMay(ctx, task, rt.method, rt.path); err != nil {
		return r, c, err
	}
	person, err := s.requesterOf(ctx, task.Requester)
	if err != nil {
		return r, c, err
	}
	if task.Asked, err = s.askedFor(ctx, task, person, r.Header.Get(AskedForHeader)); err != nil {
		return r, c, err
	}
	if task.theirHands() {
		if err := stillActive(person, task.Name, task.Requester, task.For); err != nil {
			return r, c, err
		}
		task.Person = person.Username
	}
	if name := r.PathValue("name"); pathApp(call) && !task.cellWide(call) && name != task.App && (!task.theirHands() || !get) {
		// Or its copy (E-319), which it reads and changes too, one an admin
		// gave it (E-462), one they named (E-690), or how a company app runs,
		// for a task about the whole cell (E-780).
		inside, err := s.readsInside(ctx, task, call, name)
		if err != nil {
			return r, c, err
		}
		if !inside {
			if _, err := s.changeTarget(ctx, cellv1.ChangeRequestSpec{App: name}, task); err != nil {
				return r, c, askable(a, task, err)
			}
		}
	}
	if strings.HasPrefix(rt.path, "/v0/deploys/{name}") {
		if err := s.deployOfTask(ctx, r.PathValue("name")); err != nil {
			return r, c, err
		}
	}
	// What it reads comes in the language of whoever reads its answer, so it
	// names each button as it stands on their screen (E-1620).
	language, err := s.readsIn(ctx, person)
	if err != nil {
		return r, c, err
	}
	ctx = context.WithValue(ctx, languageKey{}, language)
	narrow, err := forRequester(c, rt, task, person)
	if err != nil {
		return r, c, err
	}
	task.Out = carriesOut[call] && task.Asked.letsOut(op.ID, r)
	if task.Private && carriesOut[call] && !task.Out && !outWithYes[op.ID] {
		return r, c, staysHere(task.Requester.Name)
	}
	return r.WithContext(context.WithValue(ctx, taskKey{}, task)), narrow, nil
}

// agentRun is rt's handler as an agent's call reaches it: a setting waits
// for the person, or is made as they asked.
func (s *Server) agentRun(rt route) func(http.ResponseWriter, *http.Request, *Caller) error {
	call, handle := rt.method+" "+rt.path, rt.handle
	if sp, ok := proposable[call]; ok && sp.check != nil {
		handle = s.propose(sp)
	}
	handle = s.orAsked(rt, handle)
	if !carriesOut[call] || call == "POST /v0/mcp-servers/{name}/tools/{tool}" { // checks itself what goes without a yes
		return handle
	}
	// A call it made in parallel may have marked the task since (E-236):
	// checked again right before this one runs.
	return func(w http.ResponseWriter, r *http.Request, c *Caller) error {
		if err := s.stillOpen(r.Context()); err != nil {
			return err
		}
		return handle(w, r, c)
	}
}

// agentTool tells whether the contract gives agents call as a tool of their
// own (x-agent). That is all that opens it to them (E-960): a setting they
// only propose (E-202), a plan too (E-531), and forRequester keeps what the
// role of the task's person does not reach.
func agentTool(call string) bool {
	ops, err := operations()
	return err == nil && ops[call].Agent
}

// roleMay refuses a call c's role does not reach.
func (s *Server) roleMay(r *http.Request, c *Caller, rt route) error {
	call := rt.method + " " + rt.path
	if err := guestMay(c, call); err != nil {
		return err
	}
	// A support account without a running grant calls nothing but whoami
	// (E-405), not even what is open to everyone signed in; its assistant
	// finds that one tool.
	noGrant := c.Support != "" && c.Role == RoleNone && call != "GET /v0/whoami" && call != "POST "+toolsPath
	got, ok := rank[c.Role]
	if !noGrant && (ok && got >= rank[rt.role] || granted[c.Role][call] || c.Role == RoleAgent && agentTool(call) || supportMay(c.Role, rt) || s.memberMay(r, c, rt) || s.ownerMay(r, c, rt) || s.ownTaskMay(r, c, rt)) {
		return nil
	}
	if c.Support != "" {
		return errorf(http.StatusForbidden, "%s may not do this as support | The access an admin gave does not cover it. | Ask an admin for more, or ask them to do it. | raw: %s (%s)", c.Username, call, c.Support)
	}
	if why := s.memberWhy(r, c, rt); why != nil {
		return why
	}
	if name := r.PathValue("name"); ownTaskCalls[call] && name != "" && strings.HasPrefix(rt.path, "/v0/tasks/") && onlyTheirs(c) {
		if _, _, err := s.taskToRead(r.Context(), name); err != nil {
			return err
		}
		return notYours(name)
	}
	// Whoever reads this, a person or their AI, gets it done all the same:
	// those who can hear of it.
	need, yours := rt.role, "yours is "+string(c.Role)
	if need == RoleAgent {
		need = RoleAdmin // the next one a person can have
	}
	if c.Role == RoleNone {
		yours = "you have none"
	}
	admin, admins := s.team(r.Context()).anAdmin(c.Username)
	return &Error{Status: http.StatusForbidden, Code: "forbidden", Msg: "This is for those who run the IT here",
		Detail: fmt.Sprintf("It takes the role %s, and %s. Nothing was done.", need, yours),
		Next: []Step{{Text: "Hand it to them: say what you want to reach.", Operation: "createTask"},
			{Text: "Should you be able to do it yourself? Ask " + admin + " for the role.", People: admins}}}
}
