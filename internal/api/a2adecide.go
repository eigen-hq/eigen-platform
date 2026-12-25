package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Decisions over A2A (E-710): what a run of an agent waits for goes to the
// caller as data, and the caller's answer runs as the person who signed it
// in, as a click in their inbox does.

// a2aWait is one decision a run waits for.
type a2aWait struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Means   string      `json:"means,omitempty"`
	Why     string      `json:"why,omitempty"`
	Does    []inboxStep `json:"does,omitempty"`
	Text    string      `json:"text,omitempty"`
	App     string      `json:"app,omitempty"`
	Answers []a2aAnswer `json:"answers"`
}

type a2aAnswer struct {
	Answer string `json:"answer"`
	Label  string `json:"label"`
	// Input are the fields the caller gives with this answer.
	Input []string `json:"input,omitempty"`
}

// a2aDecision answers an a2aWait.
type a2aDecision struct {
	ID     string                     `json:"id"`
	Answer string                     `json:"answer"`
	Input  map[string]json.RawMessage `json:"input"`
	// Confirmed says that the person agreed to what cannot be undone.
	Confirmed bool `json:"confirmed"`
}

// changesByTask are the changes that wait for an admin, by the task they
// came up in.
func (s *Server) changesByTask(ctx context.Context) (map[string][]inboxItem, error) {
	out := map[string][]inboxItem{}
	err := s.waitingChanges(ctx, &Caller{Role: RoleAdmin, Groups: []string{GroupAdmins}}, func(it inboxItem) {
		if it.Task != "" {
			out[it.Task] = append(out[it.Task], it)
		}
	})
	return out, err
}

// decisionsOf are what task t waits for but a plain question, which a
// message answers; changes are those that came up in it.
func (s *Server) decisionsOf(t *cellv1.Task, changes []inboxItem) []inboxItem {
	out := slices.Clone(changes)
	s.taskWaits(t, func(it inboxItem) {
		if it.Kind != "question" {
			out = append(out, it)
		}
	})
	return out
}

// a2aView is run n of task t for A2A caller c, with what it waits for. One
// that read what only its person reads is there for that person alone, also
// when it came to that while someone followed it (E-892).
func (s *Server) a2aView(ctx context.Context, c *Caller, t *cellv1.Task, n int32) (a2aTask, error) {
	if staysBetween(c, t) {
		return a2aTask{}, rpcErr(a2aTaskNotFound, "no task %s-%d", t.Name, n)
	}
	v, _ := runView(t, n)
	changes, err := s.changesByTask(ctx)
	if err != nil {
		return v, err
	}
	return s.withDecisions(v, t, n, changes[t.Name]), nil
}

// withDecisions adds to v, run n of t, what waits for a decision: a run
// that answered and left one open needs input.
func (s *Server) withDecisions(v a2aTask, t *cellv1.Task, n int32, changes []inboxItem) a2aTask {
	if n != t.Status.Run() || v.Status.State != "TASK_STATE_COMPLETED" && v.Status.State != "TASK_STATE_INPUT_REQUIRED" {
		return v
	}
	waits := []a2aWait{}
	for _, it := range s.decisionsOf(t, changes) {
		w := a2aWait{ID: it.ID, Title: it.Title, Means: it.Means, Why: it.Why, Does: it.Does, Text: it.Text, App: it.App}
		for _, a := range it.Actions {
			w.Answers = append(w.Answers, a2aAnswer{Answer: a.Answer, Label: a.Label, Input: a.Input})
		}
		waits = append(waits, w)
	}
	if len(waits) == 0 {
		return v
	}
	v.Status.State = "TASK_STATE_INPUT_REQUIRED"
	if v.Status.Message == nil {
		v.Status.Message = &a2aMessage{MessageID: v.ID + "-status", ContextID: v.ContextID, TaskID: v.ID, Role: "ROLE_AGENT"}
	}
	v.Status.Message.Parts = append(slices.Clone(v.Status.Message.Parts), a2aPart{Data: map[string]any{"decisions": waits}})
	return v
}

// a2aDecide makes the caller's decisions on task id of agent, passes on
// text as a message after them, and answers the run as it then is.
func (s *Server) a2aDecide(ctx context.Context, c *Caller, agent, id string, ds []a2aDecision, text string, atOnce bool) (any, error) {
	if agentsTask(ctx) != "" {
		// One of the cell's agents wrote this in the person's name.
		return nil, rpcErr(rpcInvalidParams, "a decision is the person's: tell them what waits and what you recommend")
	}
	name := id
	if n, _, ok := runOf(id); ok {
		if _, _, err := s.a2aRun(ctx, c, agent, id); err == nil {
			name = n
		}
	}
	t, err := s.task(ctx, name)
	if err != nil || id == "" || t.Spec.Agent != agent || t.Spec.Parent != "" || !readsTask(c, t) {
		return nil, rpcErr(a2aTaskNotFound, "no task %q: a decision names the task it answers", id)
	}
	var links []string
	for _, d := range ds {
		changes, err := s.changesByTask(ctx)
		if err != nil {
			return nil, err
		}
		link, err := s.a2aAnswerOne(ctx, c, s.decisionsOf(t, changes[t.Name]), d)
		if err != nil {
			return nil, err
		}
		if link != "" {
			links = append(links, link)
		}
		if t, err = s.task(ctx, name); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(text) != "" {
		if t, err = s.reply(ctx, c, name, text, nil, nil); err != nil {
			return nil, err
		}
	}
	n := t.Status.Run()
	if !atOnce && len(links) == 0 {
		if t, err = s.awaitRun(ctx, t, n); err != nil {
			return nil, err
		}
	}
	v, err := s.a2aView(ctx, c, t, n)
	if err != nil {
		return nil, err
	}
	if len(links) > 0 {
		v.Status.State = "TASK_STATE_AUTH_REQUIRED"
		v.Status.Message = &a2aMessage{MessageID: v.ID + "-link", ContextID: v.ContextID, TaskID: v.ID, Role: "ROLE_AGENT",
			Parts: []a2aPart{{Text: "Nothing happened yet: the person enters what only they know. Give them this link: " + strings.Join(links, " ")}}}
	}
	return map[string]any{"task": v}, nil
}

// a2aAnswerOne makes one decision of the open ones, as a click in the
// person's inbox does; it answers a link when they finish it themselves.
func (s *Server) a2aAnswerOne(ctx context.Context, c *Caller, open []inboxItem, d a2aDecision) (string, error) {
	i := slices.IndexFunc(open, func(it inboxItem) bool { return it.ID == d.ID })
	if i < 0 {
		return "", rpcErr(rpcInvalidParams, "no decision %q waits in this task", d.ID)
	}
	j := slices.IndexFunc(open[i].Actions, func(a inboxAction) bool { return a.Answer == d.Answer })
	if j < 0 {
		return "", rpcErr(rpcInvalidParams, "%q is no answer to %q", d.Answer, d.ID)
	}
	act := open[i].Actions[j]
	op, err := callableOf(act.Operation)
	if err != nil {
		return "", err
	}
	p := planOperation{Operation: op.ID, Path: act.Params, Body: map[string]json.RawMessage{}}
	for k, v := range act.Body {
		if p.Body[k], err = json.Marshal(v); err != nil {
			return "", err
		}
	}
	for k, v := range d.Input {
		if !slices.Contains(act.Input, k) || op.credentialField(k) {
			return "", rpcErr(rpcInvalidParams, "input: %q does not go with this answer", k)
		}
		p.Body[k] = v
	}
	if d.Confirmed {
		ctx = context.WithValue(ctx, confirmedKey{}, true)
	}
	out, err := s.perform(ctx, c, op, p)
	if err != nil {
		return "", err
	}
	var h handoffView
	if json.Unmarshal(out, &h) == nil && h.Link != "" && h.Operation != "" {
		return h.Link, nil
	}
	return "", nil
}
