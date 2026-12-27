package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// A handoff is a call an AI prepared that needs the person's own hand
// (E-710): they enter a password or a key, or they alone read the answer.
// The AI gives them its link; the secret goes from the person to the
// platform, or back, and never through a model.
type handoff struct {
	ID string `json:"id"`
	// Account is the person's account; empty for any admin.
	Account string        `json:"account,omitempty"`
	Call    planOperation `json:"call"`
	Enter   []string      `json:"enter,omitempty"`
	By      string        `json:"by"`
	Task    string        `json:"task,omitempty"`
	At      time.Time     `json:"at"`
	Until   time.Time     `json:"until"`
	Done    *time.Time    `json:"done,omitempty"`
}

const (
	// handoffState names a handoff in the shared state.
	handoffState = "handoff/"
	// handoffFor is how long the link works, handoffKept how long it still
	// says how it went.
	handoffFor  = 24 * time.Hour
	handoffKept = 7 * 24 * time.Hour
)

type handoffView struct {
	ID        string         `json:"id"`
	Link      string         `json:"link"`
	Operation string         `json:"operation"`
	Says      string         `json:"says" said:"platform"`
	About     map[string]any `json:"about,omitempty"`
	Enter     []string       `json:"enter"`
	Reads     bool           `json:"reads,omitempty"`
	NeedsYes  string         `json:"needsYes,omitempty" said:"platform"`
	By        string         `json:"by"`
	Task      string         `json:"task,omitempty"`
	At        time.Time      `json:"at"`
	Until     time.Time      `json:"until"`
	Done      *time.Time     `json:"done,omitempty"`
	Next      string         `json:"next,omitempty"`
}

func (s *Server) viewHandoff(ctx context.Context, c *Caller, h handoff) (handoffView, error) {
	op, err := callableOf(h.Call.Operation)
	if err != nil {
		return handoffView{}, err
	}
	about := map[string]any{}
	for _, m := range []strs{h.Call.Path, h.Call.Query} {
		for k, v := range m {
			about[k] = v
		}
	}
	for k, v := range h.Call.Body {
		about[k] = v
	}
	enter := h.Enter
	if enter == nil {
		enter = []string{}
	}
	yes := op.NeedsYes
	if h.Done == nil {
		lifts, err := s.liftsBudget(ctx, op, h.Call.Body)
		if err != nil {
			return handoffView{}, err
		}
		yes = cmp.Or(yes, lifts)
	}
	v := handoffView{ID: h.ID, Link: "https://console." + s.Domain + "/finish/" + h.ID, Operation: op.ID, Says: s.wordsFor(ctx, c, op, h.Call).Says, About: about,
		Enter: enter, Reads: op.ForPerson, NeedsYes: yes, By: h.By, Task: h.Task, At: h.At, Until: h.Until, Done: h.Done}
	switch {
	case h.Done != nil:
		v.Next = "The person finished it."
	case len(enter) > 0:
		v.Next = "Nothing happened yet. Give the person the link: they enter " + strings.Join(enter, ", ") + " there, and it runs. Never ask them for it here."
	default:
		v.Next = "Nothing happened yet. Give the person the link: they start it there, and only they read what it answers."
	}
	return v, nil
}

// handOff keeps op's call for the person h names and answers its link.
func (s *Server) handOff(w http.ResponseWriter, r *http.Request, c *Caller, op *callable, p planOperation, enter []string, h handoff) error {
	h.ID, h.Call, h.Enter = randomToken(32), p, slices.Compact(slices.Sorted(slices.Values(enter)))
	h.At = s.now().UTC()
	h.Until = h.At.Add(handoffFor)
	if err := s.keepHandoff(r.Context(), h); err != nil {
		return err
	}
	v, err := s.viewHandoff(r.Context(), c, h)
	if err != nil {
		return err
	}
	s.log().Info("call handed to a person", "operation", op.ID, "by", h.By)
	writeJSON(w, http.StatusAccepted, v)
	return nil
}

func (s *Server) keepHandoff(ctx context.Context, h handoff) error {
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := s.shared().PutState(ctx, handoffState+h.ID, raw); err != nil {
		return dbDown(err)
	}
	return nil
}

// readHandoff is a handoff of c from its stored form; any other is not
// there for them.
func (s *Server) readHandoff(c *Caller, raw []byte) (handoff, error) {
	var h handoff
	gone := &Error{Status: http.StatusNotFound, Code: "link-ended", Msg: "This link does not work for you",
		Detail: "It ended, it was made for someone else, or it is not complete. A link works for one day and only for the person it was made for.",
		Next:   []Step{{Text: "Ask your assistant or the agent for a new one."}}}
	if len(raw) == 0 {
		return h, gone
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return h, err
	}
	if h.Account != "" && h.Account != c.ID || h.Account == "" && c.Role != RoleAdmin || h.Done == nil && !s.now().Before(h.Until) {
		return h, gone
	}
	return h, nil
}

func (s *Server) getMyHandoff(w http.ResponseWriter, r *http.Request, c *Caller) error {
	raw, err := s.shared().State(r.Context(), handoffState+r.PathValue("id"))
	if err != nil {
		return dbDown(err)
	}
	h, err := s.readHandoff(c, raw)
	if err != nil {
		return err
	}
	v, err := s.viewHandoff(r.Context(), c, h)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// finishMyHandoff makes the call with what the person enters, as them, and
// passes its answer to them alone.
func (s *Server) finishMyHandoff(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via != "" || c.Role == RoleAgent || c.Support != "" {
		return errorf(http.StatusForbidden, "only the person finishes this, in the console")
	}
	var req struct {
		Enter map[string]string `json:"enter"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx, name := r.Context(), handoffState+r.PathValue("id")
	raw, err := s.shared().State(ctx, name)
	if err != nil {
		return dbDown(err)
	}
	h, err := s.readHandoff(c, raw)
	if err != nil {
		return err
	}
	if h.Done != nil {
		return errorf(http.StatusConflict, "This is done already | Someone was faster. | Nothing to do here.")
	}
	op, err := callableOf(h.Call.Operation)
	if err != nil {
		return err
	}
	call, err := h.with(req.Enter)
	if err != nil {
		return err
	}
	rt, err := s.routeFor(op)
	if err != nil {
		return err
	}
	inner, err := op.request(ctx, call)
	if err != nil {
		return err
	}
	inner.Host, inner.RemoteAddr, inner.Header = r.Host, r.RemoteAddr, r.Header.Clone()
	// Taken while it runs, so a second click does not run it twice.
	if raw, err = s.shared().TakeState(ctx, name); err != nil {
		return dbDown(err)
	} else if len(raw) == 0 {
		return errorf(http.StatusConflict, "This is running already | It started a moment ago. | Wait until it is done; it shows here.")
	}
	defer func() {
		if err := s.keepHandoff(context.WithoutCancel(ctx), h); err != nil {
			s.log().Error("a finished link is not kept", "operation", op.ID, "err", err)
		}
	}()
	w.Header().Set("Cache-Control", "no-store")
	sw := &statusWriter{ResponseWriter: w}
	s.wrap(rt)(sw, inner)
	if sw.status >= http.StatusMultipleChoices {
		return nil // it can be tried again
	}
	now := s.now().UTC()
	h.Done = &now
	if h.Task != "" {
		if err := s.tellTask(context.WithoutCancel(ctx), c, h.Task, fmt.Sprintf("%s finished %s with your link; it succeeded.", c.Username, op.ID)); err != nil {
			s.log().Info("the agent does not hear of a finished link", "task", h.Task, "err", err)
		}
	}
	return nil
}

// tellTask tells the agent of a task what person c did, in the platform's
// words.
func (s *Server) tellTask(ctx context.Context, c *Caller, task, text string) error {
	release, err := s.claim(ctx, task)
	if err != nil {
		return err
	}
	defer release()
	_, err = s.replyClaimed(ctx, c, task, text, nil, nil, false)
	return err
}

// with is the call with what the person entered: at least one of the
// fields, as some stand for each other (a password or a key).
func (h handoff) with(entered map[string]string) (planOperation, error) {
	call, given := h.Call, 0
	call.Body = maps.Clone(h.Call.Body)
	if call.Body == nil {
		call.Body = map[string]json.RawMessage{}
	}
	groups := map[string]map[string]string{}
	for name, v := range entered {
		if !slices.Contains(h.Enter, name) {
			return call, errorf(http.StatusBadRequest, "enter: %s is not asked for (%s)", name, cmp.Or(strings.Join(h.Enter, ", "), "nothing is"))
		}
		if v == "" {
			continue
		}
		given++
		field, key, nested := strings.Cut(name, ".")
		if nested {
			if groups[field] == nil {
				groups[field] = map[string]string{}
			}
			groups[field][key] = v
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return call, err
		}
		call.Body[field] = raw
	}
	if len(h.Enter) > 0 && given == 0 {
		return call, errorf(http.StatusBadRequest, "One thing is missing | %s is still empty. | Enter it first.", strings.Join(h.Enter, ", "))
	}
	for field, values := range groups {
		raw, err := json.Marshal(values)
		if err != nil {
			return call, err
		}
		call.Body[field] = raw
	}
	return call, nil
}
