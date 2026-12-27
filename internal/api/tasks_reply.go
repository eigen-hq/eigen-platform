package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What a person says to a task: an answer, or stop.

type replyRequest struct {
	Text string `json:"text"`
	// Proposal is the step of the proposal the reply rejects (E-202).
	Proposal *int32 `json:"proposal"`
	// Attachments are the IDs of files the person uploaded (E-209).
	Attachments []string `json:"attachments"`
}

// replyTask hands a person's reply to the agent that holds the task's
// conversation: the answer to its question, or a follow-up to its answer
// (E-99). The task is pending again, for that agent only; it reads the
// conversation back from the transcript and goes on.
func (s *Server) replyTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req replyRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var check func(*cellv1.Task) error
	if req.Proposal != nil {
		// Another person may have answered it, and the agent proposed anew.
		check = func(t *cellv1.Task) error {
			if p := t.Status.Proposed(); p == nil || p.Step != *req.Proposal {
				return errorf(http.StatusConflict, "This proposal is gone | The agent changed its plan meanwhile. | Look at it again. | raw: task %s, step %d", t.Name, *req.Proposal)
			} else if p.Sent != nil {
				return ranAlready(p)
			}
			return nil
		}
	}
	t, err := s.reply(r.Context(), c, r.PathValue("name"), req.Text, req.Attachments, check)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// claim holds task name until release, or refuses while another holds it,
// in any API process: an approval of a proposal and a reply never both go
// through (E-202).
func (s *Server) claim(ctx context.Context, name string) (release func(), err error) {
	release, ok, err := s.tryLock(ctx, "task/"+name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorf(http.StatusConflict, "Someone else is answering this right now | Two answers would get in each other's way. | Look at it again in a moment. | raw: task %s", name)
	}
	return release, nil
}

// reply hands c's reply, with the files of ids, to task name; check, if
// set, may refuse the task first. A reply to an answered task ends its run
// (E-145). A plain yes carries out what waits there first (E-880).
func (s *Server) reply(ctx context.Context, c *Caller, name, text string, ids []string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	if len(ids) == 0 {
		if t, err := s.sayYes(ctx, c, name, text, check); err != nil || t != nil {
			return t, err
		}
	}
	return s.replyDirect(ctx, c, name, text, ids, check)
}

// replyDirect is reply for words that are no yes to something that waits.
func (s *Server) replyDirect(ctx context.Context, c *Caller, name, text string, ids []string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	release, err := s.claim(ctx, name)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.replyClaimed(ctx, c, name, text, ids, check, true)
}

// replyClaimed is reply for a caller that holds the claim of task name.
// The text is c's own words when words is set: a private task hears them
// only from its requester (E-236); an approval's reply is the platform's.
func (s *Server) replyClaimed(ctx context.Context, c *Caller, name, text string, ids []string, check func(*cellv1.Task) error, words bool) (*cellv1.Task, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errorf(http.StatusBadRequest, "Nothing is written yet | I need a few words. | Write your answer first.")
	}
	if n := utf8.RuneCountInString(text); n > maxAsk {
		return nil, errorf(http.StatusBadRequest, "This is too long | It has %d characters, and %d is the most. | Shorten it, or attach it as a file.", n, maxAsk)
	}
	ts, err := s.transcripts()
	if err != nil {
		return nil, err
	}
	var t *cellv1.Task
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(ctx, name); err != nil {
			return err
		}
		if check != nil {
			if err := check(t); err != nil {
				return err
			}
		}
		if words {
			if !seesTask(c, t) {
				return notYours(t.Name)
			}
			if err := onlyRequester(ctx, c, t); err != nil {
				return err
			}
		}
		// What the agent of a private task writes carries what it read into
		// the task that gets it: a child it answers, or one it writes to in
		// the person's name (E-236).
		if from := agentsTask(ctx); words && from != "" && from != t.Name {
			if private, err := s.readPrivately(ctx, from); err != nil {
				return err
			} else if private {
				t.Status.Private = true
			}
		}
		// A person's message while the agent works waits for its next model
		// call (E-218); a proposal is decided once the agent does not work on
		// the task, and an agent answers only once it has asked.
		queue := false
		switch t.Status.Phase {
		case cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunWaitingForInput:
		case cellv1.RunRunning, cellv1.RunPending, "":
			if check != nil && c.Role != RoleAgent && t.Status.Proposal != nil && t.Status.Rests() && len(t.Status.Queued) < cellv1.MaxQueued-1 {
				break
			}
			if c.Role == RoleAgent || check != nil {
				return errorf(http.StatusConflict, "The agent is still at work | It cannot take a message right now. | Wait until it has answered or asks you. | raw: task %s is %s", t.Name, viewTask(t).Phase)
			}
			if len(t.Status.Queued) >= cellv1.MaxQueued {
				return errorf(http.StatusConflict, "The agent has a lot to read already | %d messages wait for it. | Try again in a minute. | raw: %s", cellv1.MaxQueued, t.Name)
			}
			queue = true
		default:
			return errorf(http.StatusConflict, "The agent is still at work | It cannot take a message right now. | Wait until it has answered or asks you. | raw: task %s is %s", t.Name, viewTask(t).Phase)
		}
		if why, err := cell.CannotGoOn(ctx, s.Kube, t); !queue && (err != nil || why != "") {
			if err != nil {
				return err
			}
			return errorf(http.StatusConflict, "This conversation cannot go on | %s. | Start a new one.", why)
		}
		key, err := transcriptOf(t)
		if err != nil {
			return err
		}
		items, err := ts.Items(ctx, key)
		if err != nil {
			return err
		}
		// Without a transcript, such as after a cell came back from a backup,
		// the agent starts over from the question (E-99). What a sent call
		// came back with has no place then.
		approves := ctx.Value(begunKey{}) != nil
		if p := t.Status.Proposal; !approves && len(items) == 0 && !queue && p != nil && p.Sent != nil {
			return errorf(http.StatusConflict, "I cannot pick this up where it stopped | Nothing was kept of how far it got. | Ask again in a new conversation. | raw: task %s", t.Name)
		}
		files, err := s.files(ctx, c, key, ids)
		if err != nil {
			return err
		}
		// A sent call whose answer the agent did not hear of gets it now,
		// ahead of the reply that ends its proposal (E-203). One without an
		// answer was cut off (E-1242); an approval that ends brings its own.
		if p := t.Status.Proposal; !approves && !queue && p != nil && p.Sent != nil && c.Role != RoleAgent {
			if err := s.callResult(ctx, t, fmt.Sprintf("approved-%d", p.Step), p, cmp.Or(p.Outcome, cutOff)); err != nil {
				return err
			}
		}
		if c.Via == ViaApp && t.Annotations[assistantAnnotation] != "true" {
			// On the task as checked: a change in between retries the reply.
			base := t.DeepCopy()
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, assistantAnnotation, "true")
			if err := s.Kube.Patch(ctx, t, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{})); err != nil {
				return err
			}
		}
		if len(files) > 0 {
			if n, err := s.Attachments.BindAttachments(ctx, key, c.Username, ids); err != nil {
				return err
			} else if n != len(ids) {
				return errorf(http.StatusConflict, "One file belongs to another conversation | It cannot be used in two. | Attach it again here.")
			}
		}
		via := c.Via
		if !words {
			via = ViaPlatform
		}
		r := cellv1.TaskReply{By: c.Username, ByID: c.ID, Via: via, At: metav1.NewTime(s.now()), Text: text, Attachments: files}
		if words && keepSaid(ctx, t, c, text, s.now()) {
			takeUp(t, text)
		}
		if queue {
			t.Status.Queued = append(t.Status.Queued, r)
			tryNow(t, r.At)
			return s.Kube.Status().Update(ctx, t)
		}
		// What kept a right past the answer may have ended since, a to-do
		// the cell's checks closed, say (E-462).
		if over, err := s.over(ctx, t); err != nil {
			return err
		} else if over {
			t.Status.EndRights(cellv1.RightTask)
		}
		t.Status.GoOn(&r)
		// A person's reply answers a proposal: it is approved, or it is not
		// (E-202). A parent agent's answer leaves it to a person.
		if c.Role != RoleAgent {
			t.Status.Proposal = nil
		}
		return s.Kube.Status().Update(ctx, t)
	})
	return t, err
}

// stopTask stops a task that waits or runs (E-101). The task fails at
// once: the API refuses every later call of its agent in it, so no tool of
// the agent's next turn runs, and the agent ends its run. A call the API
// already serves finishes, and a model call in flight is not cut off. The
// conversation stays: a reply goes on from it.
func (s *Server) stopTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, err := s.stop(r.Context(), c, r.PathValue("name"), nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// stop stops task name for c, and the tasks it asked for down to the last
// (E-170); check, if set, may refuse the task first.
func (s *Server) stop(ctx context.Context, c *Caller, name string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	// A dropped connection must not leave the children running: a second
	// stop finds the parent stopped and refuses.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	t, err := s.stopOne(ctx, c, name, check)
	if err != nil {
		return nil, err
	}
	// Under asking, so a child an agent asks for now is made before the
	// list or refused after it: its parent no longer runs.
	unlock, err := s.lock(ctx, lockAsking)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var all cellv1.TaskList
	if err := s.Kube.List(ctx, &all); err != nil {
		return nil, fmt.Errorf("task %s stopped, the tasks it asked for not: %w", name, err)
	}
	below := map[string]bool{name: true}
	for grew := true; grew; {
		grew = false
		for _, x := range all.Items {
			if below[x.Spec.Parent] && !below[x.Name] {
				below[x.Name], grew = true, true
			}
		}
	}
	var errs []error
	for _, x := range all.Items {
		if x.Name == name || !below[x.Name] || !stoppable(x.Status.Phase) {
			continue
		}
		if _, err := s.stopOne(ctx, c, x.Name, nil); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Status == http.StatusConflict {
				continue // it ended meanwhile
			}
			errs = append(errs, fmt.Errorf("task %s, which it asked for: %w", x.Name, err))
			continue
		}
		affects(ctx, "task/"+x.Name)
	}
	return t, errors.Join(errs...)
}

func stoppable(p cellv1.RunPhase) bool {
	switch p {
	case "", cellv1.RunPending, cellv1.RunRunning, cellv1.RunWaitingForInput:
		return true
	}
	return false
}

// stopOne stops task name alone.
func (s *Server) stopOne(ctx context.Context, c *Caller, name string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	var t *cellv1.Task
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(ctx, name); err != nil {
			return err
		}
		if check != nil {
			if err := check(t); err != nil {
				return err
			}
		}
		if !stoppable(t.Status.Phase) {
			return errorf(http.StatusConflict, "This is over already | There is nothing left to stop. | Nothing to do here. | raw: task %s is %s", t.Name, t.Status.Phase)
		}
		now := metav1.NewTime(s.now())
		t.Status.Phase, t.Status.FinishedAt, t.Status.Answer = cellv1.RunFailed, &now, nil
		t.Status.Result = "Stopped by " + cell.Who(c.Username) + "."
		t.Status.Stopped = &cellv1.TaskStop{By: c.Username, At: now}
		// What people sent while it ran is stopped with it (E-218).
		t.Status.Queued = nil
		t.Status.CloseTodos("the task was stopped", c.Username, now.Time)
		t.Status.EndRights(cellv1.RightTask, cellv1.RightOpen)
		return s.Kube.Status().Update(ctx, t)
	})
	return t, err
}
