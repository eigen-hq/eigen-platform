package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Everyone who works here asks the agents (E-892), not only the admins: a
// conversation is its person's, who opens it, reads it, answers in it, stops
// it and deletes it. Its agent works with their rights (forRequester), so it gives
// nobody more than they have.

// ownTaskCalls are the calls of a conversation its person makes whatever
// their role is.
var ownTaskCalls = map[string]bool{
	"GET /v0/tasks": true, "POST /v0/tasks": true, "GET /v0/tasks/{name}": true, "DELETE /v0/tasks/{name}": true,
	"GET /v0/tasks/{name}/items": true, "GET /v0/tasks/{name}/attachments/{id}": true, "GET /v0/tasks/{name}/stream": true,
	"POST /v0/tasks/{name}/reply": true, "POST /v0/tasks/{name}/stop": true, "POST /v0/tasks/{name}/proposal/approve": true,
	// A human instead of the agent (E-556).
	"POST /v0/tasks/{name}/handover":    true,
	"PUT /v0/tasks/{name}/ratings/{at}": true, "DELETE /v0/tasks/{name}/ratings/{at}": true,
	// What goes into one: a file, and words spoken instead of typed.
	"POST /v0/attachments": true, "POST /v0/transcriptions": true, "POST /v0/speech": true,
	// The same from an outside agent they signed in (E-145).
	"POST /v0/agents/{name}/a2a": true,
}

// ownTaskMay lets a person make the calls of their own conversations.
func (s *Server) ownTaskMay(r *http.Request, c *Caller, rt route) bool {
	if !ownTaskCalls[rt.method+" "+rt.path] || !onlyTheirs(c) || c.ID == "" {
		return false
	}
	name := r.PathValue("name")
	if name == "" || rt.path == "/v0/agents/{name}/a2a" {
		return true
	}
	t, _, err := s.taskToRead(r.Context(), name)
	return err == nil && seesTask(c, t)
}

// onlyTheirs tells whether c sees no conversation but their own: everyone
// but the admins, the agents and support an admin let in.
func onlyTheirs(c *Caller) bool {
	return c.Role != RoleAdmin && c.Role != RoleAgent && c.Support == ""
}

// seesTask tells whether c may read t and answer in it, as a person.
func seesTask(c *Caller, t *cellv1.Task) bool {
	return !onlyTheirs(c) || c.ID != "" && t.Person().Kind == "Human" && t.Person().ID == c.ID
}

// maxTheirs is how many conversations of someone who is no admin an agent
// works on at once: enough for a person, too few to keep the agents from
// everyone else.
const maxTheirs = 3

// mayAsk refuses what only an admin starts, and one conversation more than
// the agents take from one person at once.
func (s *Server) mayAsk(ctx context.Context, c *Caller, req createTaskRequest) error {
	if !onlyTheirs(c) || req.parent != nil {
		return nil
	}
	if req.Kind != "ask" {
		return errorf(http.StatusForbidden, "Tell me in your own words instead | This kind of work an admin starts. | Write what you need or what does not work (createTask) | raw: kind %s", req.Kind)
	}
	if req.App != "" {
		app, err := s.app(ctx, req.App)
		if err != nil {
			return err
		}
		if ok, err := s.mayUse(ctx, c.Username, app); err != nil || !ok {
			if err != nil {
				return err
			}
			return errorf(http.StatusForbidden, "%s is not open to you yet | So there is nothing about it I could show you. | Ask for access, or just tell me what you need it for (createMyRequest) | raw: %s", calledTo(c.Username, app), app.Name)
		}
	}
	var all cellv1.TaskList
	if err := s.Kube.List(ctx, &all); err != nil {
		return err
	}
	busy := 0
	for _, t := range all.Items {
		if t.Spec.Parent == "" && t.Person().ID == c.ID && (underWay(&t)) {
			busy++
		}
	}
	if busy >= maxTheirs {
		return errorf(http.StatusTooManyRequests, "I am still on what you asked before | I work on %d things for you already, which is the most at once. | Wait until one is done, or write to me there. | raw: %d tasks", busy, busy)
	}
	return nil
}

// mayApprove refuses a proposal its person cannot carry out themselves: an
// admin decides on the cell's settings, and everyone on what they could do
// with their own hands, which is checked again as each step runs.
func mayApprove(c *Caller, p *cellv1.TaskProposal) error {
	if !onlyTheirs(c) {
		return nil
	}
	no := errorf(http.StatusForbidden, "An admin decides this one | It changes more than what is yours. | Ask an admin. | raw: %s", p.Operation)
	switch p.Operation {
	case "setMyAppKey":
		return nil
	case "runPlan":
		var pl plan
		if err := json.Unmarshal([]byte(p.Values), &pl); err != nil {
			return fmt.Errorf("the plan of step %d: %w", p.Step, err)
		}
		if slices.ContainsFunc(pl.Steps, func(st planStep) bool { return st.Operation == nil }) {
			return no
		}
		return nil
	}
	return no
}

// toolsFor are the tools of an agent that reach something in a task for
// someone of role: the rest would only be refused (E-234), so its model does
// not see them.
func (s *Server) toolsFor(role string) ([]string, error) {
	ops, err := callables()
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, rt := range s.routes() {
		call := rt.method + " " + rt.path
		op, err := operationOf(rt)
		if err != nil {
			return nil, err
		}
		if o := ops[op.ID]; o != nil && o.Agent && mayFor(role, rt.role, call) {
			out = append(out, op.ID)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// mayFor tells whether an agent makes call, which needs role need, in a task
// for someone of role.
func mayFor(role, need, call string) bool {
	return rank[role] >= rank[need] || granted[role][call] || asRequester[call]
}

// roleAs is the role c reads with: an agent's is the one of the person its
// task works for.
func roleAs(c *Caller) string {
	return cmp.Or(c.For, c.Role)
}

// notYours refuses a conversation of someone else.
func notYours(name string) error {
	return errorf(http.StatusForbidden, "This conversation is not yours | You see and answer your own. | Start one of your own, and tell me what you need (createTask) | raw: task %s", name)
}
