package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Rights an agent asks for (E-462). A refused call becomes a request: the
// API works out from the refusal which tool about which app is missing, an
// admin gives it for the task, for good, or not at all, and every later
// call is checked against what was given. Every other check stays: what the
// person who gave the task may do (E-234), and whether a change applies
// itself (E-205).

// callRights are what the caller's agent holds past its spec in this call:
// what it was given for good and for the task. In a task another agent
// asked for, nothing: it may do no more than every agent above it (E-165),
// and they were not given it.
func callRights(a *cellv1.Agent, t *cellv1.Task) []cellv1.Right {
	if t.Spec.Parent != "" {
		return nil
	}
	var out []cellv1.Right
	for _, r := range a.Spec.Rights {
		out = append(out, r.Right)
	}
	for _, r := range t.Status.Rights {
		if r.State == cellv1.RightTask {
			out = append(out, r.Right)
		}
	}
	return out
}

// aboutApp is the app a call of the task on app name is about: the copy of
// the task's app counts as that app (E-319).
func (t taskRef) aboutApp(name string) string {
	if t.App != "" && name == copyName(t.App) {
		return t.App
	}
	return name
}

// pathApp tells whether an operation, METHOD /path, is about the app its
// path names.
// Who may open an app is no content of it: a task about the cell reads it
// to plan a job (E-531).
func pathApp(call string) bool {
	return strings.Contains(call, " /v0/apps/{name}") && call != "GET /v0/apps/{name}/access"
}

// cellWide tells whether a task about the whole cell makes call, which is
// about one app: an app's declared commands, each run a change of its own
// (E-531), and work inside an app as the person the task is for, who sees
// there only what they may (E-535), and the app's own page: its setup and
// state, which the list of apps shows a task about the cell for every app
// (E-602). How it runs has a rule of its own (readsInside); its files and
// the rest stay with a task about it.
func (t taskRef) cellWide(call string) bool {
	return t.App == "" && slices.Contains([]string{"GET /v0/apps/{name}", "POST /v0/apps/{name}/commands", "POST /v0/apps/{name}/help",
		"GET /v0/apps/{name}/tools", "POST /v0/apps/{name}/tools/{tool}", "GET /v0/apps/{name}/api", "POST /v0/apps/{name}/api"}, call)
}

// insideReads are the reads of how one app runs that a person's task about
// the whole cell makes too (E-780): "why is it slow today" names no app.
var insideReads = map[string]bool{"GET /v0/apps/{name}/pods": true, "GET /v0/apps/{name}/logs": true,
	"GET /v0/apps/{name}/events": true, "GET /v0/apps/{name}/usage": true, "GET /v0/apps/{name}/backups": true}

// readsInside tells whether task, about the whole cell, reads how app runs
// with call: only the company's apps, never a person's own, and only for a
// person, whose role forRequester checks next. The operator's tasks stay
// with what they are about (E-780).
func (s *Server) readsInside(ctx context.Context, task taskRef, call, app string) (bool, error) {
	if task.App != "" || task.Requester.Kind != "Human" || !insideReads[call] {
		return false, nil
	}
	var a cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: app}, &a); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return a.Spec.Owner == "", nil
}

// holds tells whether the agent was given this call's tool about app.
func (t taskRef) holds(app string) bool {
	return slices.Contains(t.Rights, cellv1.Right{Tool: t.Op, App: app})
}

// reaches tells whether the agent was given app for this call: with this
// tool, or with any other while this one only reads.
func (t taskRef) reaches(app string) bool {
	return app != "" && slices.ContainsFunc(t.Rights, func(r cellv1.Right) bool { return r.App == app && (t.Reads || r.Tool == t.Op) })
}

type rightView struct {
	Task    string     `json:"task"`
	ID      int32      `json:"id"`
	Agent   string     `json:"agent"`
	Tool    string     `json:"tool"`
	App     string     `json:"app"`
	TaskApp string     `json:"taskApp"`
	What    string     `json:"what"`
	Why     string     `json:"why"`
	State   string     `json:"state"`
	AskedAt time.Time  `json:"askedAt"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at,omitempty"`
}

func viewRight(t *cellv1.Task, r cellv1.TaskRight) rightView {
	agent, _, _ := cell.AgentOf(t.Status.Assignee)
	return rightView{Task: t.Name, ID: r.ID, Agent: agent, Tool: r.Tool, App: r.App, TaskApp: t.Spec.App, What: r.What, Why: r.Why, State: r.State,
		AskedAt: r.AskedAt.Time, By: r.By, At: timePtr(r.At)}
}

func viewRights(t *cellv1.Task) []rightView {
	out := make([]rightView, len(t.Status.Rights))
	for i, r := range t.Status.Rights {
		out[i] = viewRight(t, r)
	}
	return out
}

// opOfCall finds the operation of a recorded call, METHOD /path?query, with
// the values of its path.
func opOfCall(call string) (key string, op operation, values map[string]string, err error) {
	ops, err := operations()
	if err != nil {
		return "", operation{}, nil, err
	}
	method, uri, _ := strings.Cut(call, " ")
	u, err := url.ParseRequestURI(uri)
	if err != nil {
		return "", operation{}, nil, errorf(http.StatusBadRequest, "the call %q has no path of the API", call)
	}
	got := strings.Split(u.EscapedPath(), "/")
	for k, o := range ops {
		m, path, _ := strings.Cut(k, " ")
		want := strings.Split(path, "/")
		if m != method || len(want) != len(got) {
			continue
		}
		v, fits := map[string]string{}, true
		for i, w := range want {
			if strings.HasPrefix(w, "{") {
				v[strings.Trim(w, "{}")], err = url.PathUnescape(got[i])
				fits = fits && err == nil
			} else {
				fits = fits && w == got[i]
			}
		}
		// The path with the fewest variables is the one the API serves.
		if fits && (key == "" || len(v) < len(values)) {
			key, op, values = k, o, v
		}
	}
	if key == "" {
		return "", operation{}, nil, errorf(http.StatusBadRequest, "the call %q is none of the API's", call)
	}
	return key, op, values, nil
}

type rightRequest struct {
	Step int32  `json:"step"`
	Tool string `json:"tool"`
	What string `json:"what"`
	Why  string `json:"why"`
}

// maxOpenRights keeps one task from filling an admin's Home.
const maxOpenRights = 2

// requestRight asks an admin for a right the agent lacks, in its own task:
// for a call of this run the API refused (step), or a tool the agent does
// not have (tool). Nothing of what is asked for comes from the model: the
// API runs its own checks of that call again.
func (s *Server) requestRight(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Role != RoleAgent {
		return errorf(http.StatusForbidden, "an agent asks for a right in its task")
	}
	var req rightRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if (req.Step > 0) == (req.Tool != "") {
		return errorf(http.StatusBadRequest, "give step, the number of the refused call, or tool, the name of one you do not have")
	}
	if strings.ContainsAny(req.What, "\r\n") {
		return errorf(http.StatusBadRequest, "what is one line")
	}
	ctx, task := r.Context(), taskOf(r.Context())
	if task.Parent != "" {
		return errorf(http.StatusConflict, "agent %s asked for this task: end with what you found and which right is missing, it goes on from there", task.Ancestors[len(task.Ancestors)-1])
	}
	var key string
	var op operation
	app := task.App
	if req.Step > 0 {
		t, err := s.task(ctx, task.Name)
		if err != nil {
			return err
		}
		steps, err := s.steps(ctx, t, false)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(steps, func(x store.Step) bool { return x.N == int(req.Step) && x.Run == t.Status.Run() })
		if i < 0 {
			return errorf(http.StatusNotFound, "this run has no step %d", req.Step)
		}
		if steps[i].Code != http.StatusForbidden {
			return errorf(http.StatusConflict, "step %d was not refused for a missing right (HTTP %d)", req.Step, steps[i].Code)
		}
		var values map[string]string
		if key, op, values, err = opOfCall(steps[i].Call); err != nil {
			return err
		}
		if pathApp(key) {
			app = task.aboutApp(values["name"])
		}
	} else {
		ops, err := operations()
		if err != nil {
			return err
		}
		for k, o := range ops {
			if o.ID == req.Tool {
				key, op = k, o
			}
		}
		if key == "" {
			return errorf(http.StatusNotFound, "%s is no tool of the API", req.Tool)
		}
	}
	if err := s.mayAskFor(ctx, key, op, app); err != nil {
		return err
	}
	want := cellv1.Right{Tool: op.ID, App: app}
	var got cellv1.TaskRight
	t, err := s.changeTask(ctx, task.Name, func(t *cellv1.Task) error {
		open := 0
		for _, x := range t.Status.Rights {
			if x.State == cellv1.RightOpen {
				open++
			}
			if x.Right != want {
				continue
			}
			switch x.State {
			case cellv1.RightOpen:
				return errorf(http.StatusConflict, "you asked for that already (request %d): go on with what you can do, the platform wakes you with the answer", x.ID)
			case cellv1.RightRefused, cellv1.RightTaken:
				return errorf(http.StatusConflict, "%s said no to that in this task: go on without it, and say in your answer what that means", x.By)
			}
		}
		if open >= maxOpenRights {
			return errorf(http.StatusConflict, "%d requests of this task wait for an admin already: go on with what you can do", open)
		}
		if len(t.Status.Rights) >= cellv1.MaxRights {
			return errorf(http.StatusConflict, "this task asked for %d rights, the most there can be: go on without", cellv1.MaxRights)
		}
		got = cellv1.TaskRight{ID: int32(len(t.Status.Rights)) + 1, Right: want, What: req.What, Why: req.Why, State: cellv1.RightOpen, AskedAt: metav1.NewTime(s.now())}
		t.Status.Rights = append(t.Status.Rights, got)
		return nil
	})
	if err != nil {
		return err
	}
	affects(ctx, "agent/"+agentOf(ctx).Name)
	actionDetail(ctx, "asks to "+rightWords(want))
	writeJSON(w, http.StatusCreated, viewRight(t, got))
	return nil
}

func rightWords(r cellv1.Right) string {
	if r.App == "" {
		return "call " + r.Tool + " in a task about the whole cell"
	}
	return "call " + r.Tool + " about app " + r.App
}

// mayAskFor refuses a request for what no right opens and for what the
// agent may do already. Only a task of an admin or of the operator gets
// here: requestRight needs the role agent, which forRequester finds past
// every other person's, so no right gives more than they may do (E-234).
func (s *Server) mayAskFor(ctx context.Context, key string, op operation, app string) error {
	task := taskOf(ctx)
	if !op.Agent {
		return errorf(http.StatusConflict, "%s needs no right: call it with callOperation, as the person you work for", op.ID)
	}
	if app != task.App && !task.everyApp() {
		if _, err := s.app(ctx, app); err != nil {
			return err
		}
		if op.ID == "copyApp" {
			return errorf(http.StatusConflict, "a copy of app %s is out of this task's reach: say in your answer that a task about %s can try it", app, app)
		}
	}
	if app == "" && pathApp(key) {
		return errorf(http.StatusConflict, "%s is about one app, and this task is about the whole cell: call it for the app you mean, and ask with the step that was refused", op.ID)
	}
	if task.Private && carriesOut[key] {
		return errorf(http.StatusForbidden, "task %s read what only %s reads: no right lets that out, only their own words do (askedFor)", task.Name, task.Requester.Name)
	}
	if op.ID == "webSearch" || op.ID == "readWebPage" {
		if on, err := s.webOn(ctx); err != nil {
			return err
		} else if !on {
			return errWebOff
		}
	}
	asked := task
	asked.Op, asked.Reads = op.ID, strings.HasPrefix(key, "GET ")
	if (asked.holds(app) || agentOf(ctx).Spec.MayCall(op.ID)) && (app == task.App || asked.reaches(app) || task.everyApp()) {
		return errorf(http.StatusConflict, "you may call %s about %s already: call it, or read why it was refused", op.ID, cellOr(app))
	}
	return nil
}

func cellOr(app string) string {
	if app == "" {
		return "the whole cell"
	}
	return "app " + app
}

// answerRight is an admin's answer to a request, in the console: the right
// for this task, for good, or no. The task goes on after any of them.
func (s *Server) answerRight(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := inPerson(c); err != nil {
		return err
	}
	var req struct {
		Answer string `json:"answer"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	state, ok := map[string]string{"task": cellv1.RightTask, "always": cellv1.RightAlways, "no": cellv1.RightRefused}[req.Answer]
	if !ok {
		return errorf(http.StatusBadRequest, "answer is task, always or no")
	}
	name := r.PathValue("name")
	release, err := s.claim(r.Context(), name)
	if err != nil {
		return err
	}
	defer release()
	return s.oneRight(w, r, name, func(t *cellv1.Task, x *cellv1.TaskRight) error {
		if x.State != cellv1.RightOpen {
			return errorf(http.StatusConflict, "This was decided already | Nothing waits here. | Look at it again. | raw: request %d, %s", x.ID, x.State)
		}
		if err := onlyRequester(r.Context(), c, t); err != nil {
			return err
		}
		now := metav1.NewTime(s.now())
		text := fmt.Sprintf("%s gave you the right to %s, in this task only. Make the call again and go on with the task.", c.Username, rightWords(x.Right))
		switch state {
		case cellv1.RightAlways:
			text = fmt.Sprintf("%s gave you the right to %s, in every task from now on. Make the call again and go on with the task.", c.Username, rightWords(x.Right))
		case cellv1.RightRefused:
			text = fmt.Sprintf("%s said no to your request to %s. Do not ask for it again: go on without it, and say in your answer what that means.", c.Username, rightWords(x.Right))
		}
		// Before the right is in: a failed run that goes on starts without
		// the ones it had.
		if _, err := s.tell(r.Context(), t, c, text, ""); err != nil {
			return err
		}
		if state == cellv1.RightAlways {
			if err := s.giveForGood(r.Context(), t, cellv1.AgentRight{Right: x.Right, By: c.Username, At: now}); err != nil {
				return err
			}
		}
		x.State, x.By, x.At = state, c.Username, &now
		actionDetail(r.Context(), map[string]string{cellv1.RightTask: "for this task: ", cellv1.RightAlways: "for good: ", cellv1.RightRefused: "no: "}[state]+rightWords(x.Right))
		return nil
	})
}

// inPerson lets only an admin give a right, themselves or through their
// assistant (E-710), not an app acting for them.
func inPerson(c *Caller) error {
	if c.Role != RoleAdmin || c.Via == ViaApp {
		return errorf(http.StatusForbidden, "an admin gives an agent a right, not an app")
	}
	return nil
}

// agentOfTask is the agent that works on t, if it is still the one that did.
func (s *Server) agentOfTask(ctx context.Context, t *cellv1.Task) (*cellv1.Agent, error) {
	name, uid, _ := cell.AgentOf(t.Status.Assignee)
	var a cellv1.Agent
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &a); client.IgnoreNotFound(err) != nil {
		return nil, err
	} else if err != nil || string(a.UID) != uid || !a.DeletionTimestamp.IsZero() {
		return nil, errorf(http.StatusConflict, "This agent does not exist any more | It was removed, so nobody goes on with this. | Ask again; another agent takes it. | raw: task %s", t.Name)
	}
	return &a, nil
}

func (s *Server) giveForGood(ctx context.Context, t *cellv1.Task, g cellv1.AgentRight) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		a, err := s.agentOfTask(ctx, t)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(a.Spec.Rights, func(x cellv1.AgentRight) bool { return x.Right == g.Right }) {
			return nil
		}
		return s.setRights(ctx, a, append(slices.Clone(a.Spec.Rights), g))
	})
}

// setRights writes the rights of a as it was read, and nothing else of it.
func (s *Server) setRights(ctx context.Context, a *cellv1.Agent, rights []cellv1.AgentRight) error {
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"resourceVersion": a.ResourceVersion}, "spec": map[string]any{"rights": rights}})
	if err != nil {
		return err
	}
	err = s.Kube.Patch(ctx, a, client.RawPatch(types.MergePatchType, patch))
	if apierrors.IsInvalid(err) {
		return notTaken(err)
	}
	if err != nil {
		return err
	}
	affects(ctx, "agent/"+a.Name)
	return nil
}

// takeRight takes back a right given for a task: the agent's next call is
// refused again.
func (s *Server) takeRight(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.oneRight(w, r, r.PathValue("name"), func(_ *cellv1.Task, x *cellv1.TaskRight) error {
		if x.State == cellv1.RightAlways {
			return errorf(http.StatusConflict, "This right belongs to the agent itself | It counts everywhere, not only here. | Revoke it on the agent's page under AI.")
		}
		if x.State != cellv1.RightTask {
			return errorf(http.StatusConflict, "This right does not count any more | It was revoked or ran out. | Ask again if it is still needed. | raw: request %d, %s", x.ID, x.State)
		}
		now := metav1.NewTime(s.now())
		x.State, x.By, x.At = cellv1.RightTaken, c.Username, &now
		actionDetail(r.Context(), rightWords(x.Right))
		return nil
	})
}

// takeAgentRight takes back a right an agent was given for good.
func (s *Server) takeAgentRight(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	right := cellv1.Right{Tool: r.PathValue("tool"), App: r.URL.Query().Get("app")}
	var a cellv1.Agent
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: r.PathValue("name")}, &a); apierrors.IsNotFound(err) {
			return errorf(http.StatusNotFound, "There is no agent called %s | It was removed, or it has another name. | See who is there under AI (listAgents)", r.PathValue("name"))
		} else if err != nil {
			return err
		}
		rest := slices.DeleteFunc(slices.Clone(a.Spec.Rights), func(x cellv1.AgentRight) bool { return x.Right == right })
		if len(rest) == len(a.Spec.Rights) {
			return errorf(http.StatusNotFound, "The agent does not have this right any more | Someone took it back meanwhile. | Load the page again. | raw: %s, %s", a.Name, rightWords(right))
		}
		return s.setRights(r.Context(), &a, rest)
	})
	if err != nil {
		return err
	}
	actionDetail(r.Context(), rightWords(right))
	writeJSON(w, http.StatusOK, s.rosterView(&a))
	return nil
}

// oneRight changes the request the path names in task name, and answers
// with it.
func (s *Server) oneRight(w http.ResponseWriter, r *http.Request, name string, change func(*cellv1.Task, *cellv1.TaskRight) error) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil {
		return errorf(http.StatusBadRequest, "a request is named by its number")
	}
	var x *cellv1.TaskRight
	t, err := s.changeTask(r.Context(), name, func(t *cellv1.Task) error {
		i := slices.IndexFunc(t.Status.Rights, func(x cellv1.TaskRight) bool { return int64(x.ID) == id })
		if i < 0 {
			return errorf(http.StatusNotFound, "This question is not open any more | The task it came from went on. | Load the page again. | raw: task %s, request %d", name, id)
		}
		x = &t.Status.Rights[i]
		return change(t, x)
	})
	if err != nil {
		return err
	}
	if agent, _, ok := cell.AgentOf(t.Status.Assignee); ok {
		affects(r.Context(), "agent/"+agent)
	}
	affects(r.Context(), "task/"+name)
	writeJSON(w, http.StatusOK, viewRight(t, *x))
	return nil
}

// over tells whether the rights given for task t end now, as nothing brings
// it back by itself: it failed, or
// it has its answer and no change, to-do or request of it waits. A person
// who replies to it later starts anew, without the rights it had.
func (s *Server) over(ctx context.Context, t *cellv1.Task) (bool, error) {
	if !slices.ContainsFunc(t.Status.Rights, func(x cellv1.TaskRight) bool { return x.State == cellv1.RightTask }) {
		return false, nil
	}
	switch t.Status.Phase {
	case cellv1.RunFailed:
		return true, nil
	case cellv1.RunSucceeded:
	default:
		return false, nil
	}
	if slices.ContainsFunc(t.Status.Todos, func(d cellv1.TaskTodo) bool { return d.Waits() }) ||
		slices.ContainsFunc(t.Status.Rights, func(x cellv1.TaskRight) bool { return x.State == cellv1.RightOpen }) {
		return false, nil
	}
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes); err != nil {
		return false, err
	}
	return !slices.ContainsFunc(changes.Items, func(cr cellv1.ChangeRequest) bool {
		// Until it ended and the task heard of it (E-109).
		return cr.Spec.Task == t.Name && (cr.Status.FinishedAt == nil || cr.Status.FollowedBy == cellv1.FollowTask && cr.Status.Told == "")
	}), nil
}

// askable adds to a refusal a right would open how the agent asks for it.
func askable(a *cellv1.Agent, task taskRef, err error) error {
	var e *Error
	if !errors.As(err, &e) || e.Status != http.StatusForbidden || task.Parent != "" || !a.Spec.MayCall("requestRight") {
		return err
	}
	out := *e
	out.Next = append([]Step{{Text: fmt.Sprintf("If the task needs it, ask for the right: requestRight with step %d.", task.Step), Operation: "requestRight"}}, e.Next...)
	return &out
}
