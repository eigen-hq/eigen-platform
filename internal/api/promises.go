package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Promises keeps what agents promised to come back to (E-555), in the
// platform database.
type Promises interface {
	AddPromise(ctx context.Context, p store.Promise) (store.Promise, error)
	Promises(ctx context.Context, f store.PromiseFilter) ([]store.Promise, error)
	EndPromise(ctx context.Context, id int64, from, to, by, why string, check func(store.Promise) error) (store.Promise, error)
}

// promiseAhead is how far ahead an agent may promise: a time to come
// back, not a calendar.
const promiseAhead = 30 * 24 * time.Hour

// itIsTime starts the reply that wakes a task for its promise.
const itIsTime = "It is time: "

// orQuiet tells the agent how a promise that came to nothing ends (E-945):
// what it was about may be settled by then, by the person or by itself, and
// nobody wants to read that there is nothing to say.
const orQuiet = "\n\nSee how it stands. Is it settled, with nothing new for them and nothing you did about it, answer with the one word quiet: they see nothing of it then."

// quietly is that word as an answer, also with a reason a model adds.
var quietly = regexp.MustCompile(`(?i)^\W*quiet(\W*$|\W*[.:\n]\s)`)

// endsQuiet tells whether answer ends the run a promise woke with nothing to
// say.
func endsQuiet(t *cellv1.Task, answer string) bool {
	r := t.Status.Reply
	return r != nil && r.Via == ViaPlatform && r.ByID == "" && strings.HasPrefix(r.Text, itIsTime) && len(t.Status.Runs) > 0 && quietly.MatchString(answer)
}

func (s *Server) promises() (Promises, error) {
	if s.Promises == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	return s.Promises, nil
}

func promiseError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoPromise):
		return errorf(http.StatusNotFound, "This promise is not there any more | It was kept or taken back meanwhile. | Load the page again.")
	case errors.Is(err, store.ErrPromiseState):
		return errorf(http.StatusConflict, "This promise is settled already | Nothing is left to change. | Load the page again. | raw: %v", err)
	case errors.Is(err, store.ErrPromises):
		return errorf(http.StatusConflict, "%v: keep the ones that matter", err)
	}
	return err
}

// createPromise keeps an agent's promise to come back at a time, for the
// person its task works for (none in a task the platform opened: then it
// is the admins').
func (s *Server) createPromise(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if agentOf(r.Context()) == nil {
		return errorf(http.StatusForbidden, "only an agent promises, in its task")
	}
	ps, err := s.promises()
	if err != nil {
		return err
	}
	var req struct {
		Due  time.Time `json:"due"`
		What string    `json:"what"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	what := strings.Join(strings.Fields(req.What), " ")
	if n := utf8.RuneCountInString(what); n == 0 || n > 300 {
		return errorf(http.StatusBadRequest, "what has %d characters; say in 1 to 300 what you will do then", n)
	}
	now := s.now()
	if !req.Due.After(now) || req.Due.Sub(now) > promiseAhead {
		return errorf(http.StatusBadRequest, "due is %s; a promise is due after now (%s) and within 30 days", req.Due.UTC().Format(cell.Stamp), now.UTC().Format(cell.Stamp))
	}
	task := taskOf(r.Context())
	p := store.Promise{Task: task.Name, Agent: c.Username, What: what, Due: req.Due.UTC()}
	if task.Requester.Kind == "Human" {
		p.Person, p.PersonID = task.Requester.Name, task.Requester.ID
	}
	out, err := ps.AddPromise(r.Context(), p)
	if err != nil {
		return promiseError(err)
	}
	affects(r.Context(), "promise/"+strconv.FormatInt(out.ID, 10))
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// listPromises are everyone's open promises and those ended in the last
// week, for admins.
func (s *Server) listPromises(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ps, err := s.promises()
	if err != nil {
		return err
	}
	out, err := ps.Promises(r.Context(), store.PromiseFilter{})
	if err != nil {
		return err
	}
	if err := s.hidePrivate(r.Context(), c, out); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// hidePrivate leaves out what a promise says for anyone but its person
// when its task read what only that person reads (E-236), or is gone and
// cannot tell: others see that it exists and when, not what.
func (s *Server) hidePrivate(ctx context.Context, c *Caller, ps []store.Promise) error {
	var tl cellv1.TaskList
	if err := s.Kube.List(ctx, &tl); err != nil {
		return err
	}
	open := map[string]bool{}
	for i := range tl.Items {
		open[tl.Items[i].Name] = !tl.Items[i].IsPrivate()
	}
	for i := range ps {
		if p := &ps[i]; p.PersonID != "" && p.PersonID != c.ID && !open[p.Task] {
			p.What, p.Private = "", true
		}
	}
	return nil
}

// listMyPromises are the promises made to the caller, and for an admin
// those the platform's own tasks made, which are the admins'.
func (s *Server) listMyPromises(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ps, err := s.promises()
	if err != nil {
		return err
	}
	if c.ID == "" || c.Role == RoleAgent {
		return errorf(http.StatusForbidden, "promises are made to people")
	}
	out, err := ps.Promises(r.Context(), store.PromiseFilter{PersonID: c.ID, Unowned: c.Role == RoleAdmin})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// endPromise lets an agent off a promise (release), or holds it to it again
// (restore): the person it was made to, or an admin.
func (s *Server) endPromise(from, to string) func(http.ResponseWriter, *http.Request, *Caller) error {
	return func(w http.ResponseWriter, r *http.Request, c *Caller) error {
		ps, err := s.promises()
		if err != nil {
			return err
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			return errorf(http.StatusNotFound, "This promise is not open any more | It was kept or let go. | Nothing to do here. | raw: %q", r.PathValue("id"))
		}
		out, err := ps.EndPromise(r.Context(), id, from, to, c.Username, "", func(p store.Promise) error {
			if c.Role != RoleAdmin && (c.ID == "" || p.PersonID != c.ID) {
				return errorf(http.StatusNotFound, "There is no such promise to you | It may be kept already. | Load the page again. | raw: promise %d", id)
			}
			return nil
		})
		if err != nil {
			return promiseError(err)
		}
		one := []store.Promise{out}
		if err := s.hidePrivate(r.Context(), c, one); err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, one[0])
		return nil
	}
}

// KeepPromises wakes each promise's task at its time (E-555), as E-109's
// news does: a reply by the platform, "It is time: ...". A task that is
// busy, waits for a person or holds a proposal waits its turn; one that
// cannot take a reply any more misses it, with the reason. Problems people
// told an agent of come back the same way (E-892), and what a conversation
// answers then reaches a person who is not there by mail. So does how an
// install asked for in a conversation stands (E-895).
func (s *Server) KeepPromises(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := s.keepPromises(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("keeping promises", "error", err)
		}
		if err := s.tellReports(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("telling people what became of what they asked", "error", err)
		}
		if err := s.tellDeploys(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("telling conversations how their installs stand", "error", err)
		}
		if err := s.clearDesks(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("giving on work an assistant left halfway", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) keepPromises(ctx context.Context) error {
	if s.Promises == nil {
		return nil
	}
	due, err := s.Promises.Promises(ctx, store.PromiseFilter{DueBy: s.now()})
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range due {
		errs = append(errs, s.keepPromise(ctx, p))
	}
	return errors.Join(errs...)
}

func (s *Server) keepPromise(ctx context.Context, p store.Promise) error {
	end := func(state, why string) error {
		_, err := s.Promises.EndPromise(ctx, p.ID, store.PromiseOpen, state, operator, why, nil)
		return err
	}
	t, err := s.task(ctx, p.Task)
	var e *Error
	switch {
	case errors.As(err, &e) && e.Status < 500:
		return end(store.PromiseMissed, "task "+p.Task+" is gone")
	case err != nil:
		return err
	case t.Status.Stopped != nil:
		return end(store.PromiseMissed, "task "+p.Task+" was stopped")
	case t.Status.Phase != cellv1.RunSucceeded && t.Status.Phase != cellv1.RunFailed || t.Status.Proposed() != nil:
		// It works, waits for a person or holds a proposal: the person's
		// answer and the agent's work come first.
		return nil
	}
	text := fmt.Sprintf("%s%s (promise %d, made %s for %s).%s", itIsTime, p.What, p.ID, p.At.UTC().Format(cell.Stamp), p.Due.UTC().Format(cell.Stamp), orQuiet)
	release, err := s.claim(ctx, p.Task)
	if err != nil {
		return nil // being answered right now: the next round
	}
	defer release()
	if _, err := s.replyClaimed(ctx, &Caller{Username: operator, Role: RoleAdmin}, p.Task, text, nil, nil, false); err != nil {
		if errors.As(err, &e) && e.Status == http.StatusConflict {
			return end(store.PromiseMissed, e.Error())
		}
		return err
	}
	if err := s.markNews(ctx, p.Task); err != nil {
		s.log().Error("marking a kept promise as news", "task", p.Task, "error", err)
	}
	return end(store.PromiseKept, "")
}
