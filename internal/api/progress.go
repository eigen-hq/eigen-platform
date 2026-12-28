package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/watch"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// agEvent is one event of a task's live stream (E-248), in the
// vocabulary of AG-UI (https://docs.ag-ui.com/concepts/events): the run,
// its steps, and what the agent says and thinks in the turn in flight.
type agEvent struct {
	Type      string     `json:"type"`
	ThreadID  string     `json:"threadId,omitempty"`
	RunID     string     `json:"runId,omitempty"`
	MessageID string     `json:"messageId,omitempty"`
	Role      string     `json:"role,omitempty"`
	Delta     string     `json:"delta,omitempty"`
	StepName  string     `json:"stepName,omitempty"`
	Message   string     `json:"message,omitempty" said:"mixed"`
	Outcome   *agOutcome `json:"outcome,omitempty"`
}

// agOutcome says that a run stopped to wait for a person.
type agOutcome struct {
	Type       string        `json:"type"`
	Interrupts []agInterrupt `json:"interrupts"`
}

type agInterrupt struct {
	ID      string `json:"id"`
	Reason  string `json:"reason"`
	Message string `json:"message,omitempty" said:"mixed"`
}

// agRun is the event of task's phase; none for a task that waits to run.
func agRun(t *cellv1.Task) (agEvent, bool) {
	e := agEvent{ThreadID: t.Name, RunID: fmt.Sprintf("%s-%d", t.Name, t.Status.Run())}
	switch t.Status.Phase {
	case cellv1.RunRunning:
		e.Type = "RUN_STARTED"
	case cellv1.RunWaitingForInput:
		e.Type = "RUN_FINISHED"
		e.Outcome = &agOutcome{Type: "interrupt", Interrupts: []agInterrupt{{ID: e.RunID, Reason: "input", Message: t.Status.Result}}}
	case cellv1.RunFailed:
		e = agEvent{Type: "RUN_ERROR", Message: t.Status.Result}
	case cellv1.RunSucceeded, cellv1.RunCompleted, cellv1.RunRolledBack, cellv1.RunRejected:
		e.Type = "RUN_FINISHED"
	default:
		return e, false
	}
	return e, true
}

// maxLive bounds what a turn in flight keeps of its text and of its
// reasoning: past it, the rest shows once the turn goes in.
const maxLive = maxItemSize

// The turn a running task's agent is in (E-248, E-620): the text and
// reasoning of the turn in flight and the steps not yet answered, kept by
// task UID in the platform database, so every API pod streams it alike. It
// goes to the task's stream only, never into the transcript, the Task or
// /v0/events.

// say adds what the agent of task uid said and thought in turn id since
// its last post. A new id ends the turn before it: a turn the model
// started again (Model.post) shows from its start.
func (s *Server) say(ctx context.Context, uid, id, text, reasoning string) error {
	if err := s.shared().Say(ctx, uid, id, text, reasoning, maxLive); err != nil {
		return dbDown(err)
	}
	s.tellPods(ctx, toldTurn+" "+uid)
	return nil
}

// stepped tells that step n of task t (name, uid), call, runs, or for an
// empty call that it has its answer. It never fails the step: the stream
// shows steps, the transcript records them.
func (s *Server) stepped(ctx context.Context, name, uid string, n int, call string) {
	sh := s.shared()
	var err error
	if call != "" {
		err = sh.Step(ctx, uid, n, call)
	} else {
		err = sh.StepDone(ctx, uid, n)
	}
	if err != nil {
		s.log().Warn("a step is not shown live", "task", name, "step", n, "error", err)
	}
	s.tellPods(ctx, strings.TrimSpace(fmt.Sprintf("%s %s %s %d %s", toldStep, name, uid, n, call)))
}

// turnEvents are the events that take a stream from the turn it showed
// (was) to the turn now: what ended, the steps that got their answer or
// started, and what was said and thought since.
func turnEvents(was, now store.Turn) []agEvent {
	var out []agEvent
	if now.Message != was.Message {
		if was.Reasoning != "" {
			out = append(out, agEvent{Type: "REASONING_MESSAGE_END", MessageID: was.Message + "-reasoning"})
		}
		if was.Text != "" {
			out = append(out, agEvent{Type: "TEXT_MESSAGE_END", MessageID: was.Message})
		}
		was.Text, was.Reasoning = "", ""
	}
	for _, n := range slices.Sorted(maps.Keys(was.Steps)) {
		if _, ok := now.Steps[n]; !ok {
			out = append(out, agEvent{Type: "STEP_FINISHED", StepName: was.Steps[n]})
		}
	}
	for _, n := range slices.Sorted(maps.Keys(now.Steps)) {
		if _, ok := was.Steps[n]; !ok {
			out = append(out, agEvent{Type: "STEP_STARTED", StepName: now.Steps[n]})
		}
	}
	id := now.Message
	if more, ok := strings.CutPrefix(now.Reasoning, was.Reasoning); ok && more != "" {
		if was.Reasoning == "" {
			out = append(out, agEvent{Type: "REASONING_MESSAGE_START", MessageID: id + "-reasoning", Role: "reasoning"})
		}
		out = append(out, agEvent{Type: "REASONING_MESSAGE_CONTENT", MessageID: id + "-reasoning", Delta: more})
	}
	if more, ok := strings.CutPrefix(now.Text, was.Text); ok && more != "" {
		if was.Text == "" {
			out = append(out, agEvent{Type: "TEXT_MESSAGE_START", MessageID: id, Role: "assistant"})
		}
		out = append(out, agEvent{Type: "TEXT_MESSAGE_CONTENT", MessageID: id, Delta: more})
	}
	return out
}

type progressRequest struct {
	// Message names the turn; Text and Reasoning are what it said and
	// thought since the last post.
	Message   string `json:"message"`
	Text      string `json:"text"`
	Reasoning string `json:"reasoning"`
}

// postProgress takes what the agent of a running task said and thought in
// its turn since its last post, for the task's stream (E-248). It is no
// step and goes nowhere else: the turn goes into the transcript once it
// ends.
func (s *Server) postProgress(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req progressRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Message == "" || len(req.Message) > 64 {
		return errorf(http.StatusBadRequest, "message names the turn in 1 to 64 characters")
	}
	t, err := s.task(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if t.Status.Phase != cellv1.RunRunning || t.Status.Assignee != c.Username {
		return errorf(http.StatusConflict, "task %s is not running for you (phase %s, assignee %q)", t.Name, t.Status.Phase, t.Status.Assignee)
	}
	if err := superseded(r, t); err != nil {
		return err
	}
	uid, err := transcriptOf(t)
	if err != nil {
		return err
	}
	if err := s.say(r.Context(), uid, req.Message, req.Text, req.Reasoning); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// taskStream streams what the agent of a task does as it happens (E-248),
// as AG-UI events: the run as its phase changes, each step while it runs,
// and the text and reasoning of the model's turn as it comes. A reader
// that connects mid-turn gets the turn so far first. A turn ends when the
// transcript grows: read it there. For whoever may read the transcript.
func (s *Server) taskStream(w http.ResponseWriter, r *http.Request, c *Caller) error {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("streaming not supported")
	}
	// It ends as a followed log does, so the next call checks the login
	// again: a lock or removal stops it within that time.
	ctx, cancel := context.WithDeadline(r.Context(), followEnd(c))
	defer cancel()
	ctx, left := s.following(ctx, c)
	defer left()
	// Watched before it is read, so no change in between is lost.
	wi, err := s.Kube.Watch(ctx, &cellv1.TaskList{}, client.MatchingFields{"metadata.name": r.PathValue("name")})
	if err != nil {
		return err
	}
	defer wi.Stop()
	t, err := s.task(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	if agentOf(ctx) != nil && t.Status.Assignee != c.Username {
		return errorf(http.StatusForbidden, "an agent reads only the transcripts of its own tasks")
	}
	if err := mayListen(c, t); err != nil {
		return err
	}
	uid, err := transcriptOf(t)
	if err != nil {
		return err
	}
	// Followed before it is read, so no move in between is lost.
	heard, done := s.turns.follow(uid)
	defer done()
	sh := s.shared()
	now, err := sh.Turn(ctx, uid)
	if err != nil {
		return dbDown(err)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	lang := saidIn(w, saysIn(w))
	w.WriteHeader(http.StatusOK)
	bw := bufio.NewWriter(w)
	write := func(e agEvent) {
		data, _ := json.Marshal(say.Answer(lang, e))
		_, _ = fmt.Fprintf(bw, "data: %s\n\n", data)
	}
	// shown is the turn as the reader has it; reread: it starts quiet again
	// and is shown the turn anew.
	var shown store.Turn
	var reread bool
	var phase cellv1.RunPhase
	ran := func(t *cellv1.Task) {
		if t.Status.Phase != phase {
			phase = t.Status.Phase
			if e, ok := agRun(t); ok {
				// The reader starts the run quiet: what runs is shown again.
				write(e)
				shown, reread = store.Turn{Steps: map[int]string{}}, true
			}
		}
	}
	ran(t)
	if phase == cellv1.RunRunning {
		for _, e := range turnEvents(shown, now) {
			write(e)
		}
	}
	shown = now
	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	for {
		if reread {
			reread = false
			now, err := sh.Turn(ctx, uid)
			if err != nil {
				s.log().Warn("task stream: the turn is unread", "task", t.Name, "error", err)
				return nil // the client reconnects
			}
			if phase == cellv1.RunRunning {
				for _, e := range turnEvents(shown, now) {
					write(e)
				}
				shown = now
			}
		}
		if err := bw.Flush(); err != nil {
			return nil // client gone
		}
		flusher.Flush()
		select {
		case <-ctx.Done():
			return nil
		case <-keepalive.C:
			_, _ = bw.WriteString(": keepalive\n\n")
		case n, ok := <-heard:
			if !ok {
				return nil // behind, or words may be lost: the client reconnects
			}
			_, open := shown.Steps[n.step]
			switch {
			case n.step == 0:
				reread = true
			// Each step shows once, also when the turn was read between
			// its start and this word.
			case n.call != "" && !open && phase == cellv1.RunRunning:
				write(agEvent{Type: "STEP_STARTED", StepName: n.call})
				shown.Steps[n.step] = n.call
			case n.call == "" && open && phase == cellv1.RunRunning:
				write(agEvent{Type: "STEP_FINISHED", StepName: shown.Steps[n.step]})
				delete(shown.Steps, n.step)
			}
		case e, ok := <-wi.ResultChan():
			if !ok {
				return nil // the watch ended: the client reconnects
			}
			if o, isTask := e.Object.(*cellv1.Task); isTask && o.UID == t.UID {
				if e.Type == watch.Deleted {
					return nil
				}
				ran(o)
			}
		}
	}
}
