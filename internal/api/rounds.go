package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// roundsView is how often an agent makes its round through the cell
// (E-891), when the next one comes and what the last one said.
type roundsView struct {
	Every string `json:"every"`
	// Next is absent when none comes; Why says why.
	Next *time.Time `json:"next,omitempty"`
	Why  string     `json:"why,omitempty" said:"platform"`
	// Running is the task of a round under way.
	Running string      `json:"running,omitempty"`
	Letter  *letterView `json:"letter,omitempty"`
}

// letterView is what the last round had to say; its task holds the rest.
type letterView struct {
	Task    string    `json:"task"`
	At      time.Time `json:"at"`
	Summary string    `json:"summary"`
	// Recommends is how much of what it recommends nobody decided yet.
	Recommends int `json:"recommends"`
}

// getRounds answers when an agent looks after the cell by itself, and the
// last letter.
func (s *Server) getRounds(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.rounds(r.Context(), c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) rounds(ctx context.Context, c *Caller) (roundsView, error) {
	st, err := cell.ReadRoundState(ctx, s.Kube)
	if err != nil {
		return roundsView{}, err
	}
	v := roundsView{Every: st.Every, Why: st.Why}
	if !st.Next.IsZero() {
		next := st.Next.UTC()
		// Due already: the operator starts it within minutes.
		if now := s.now().UTC(); next.Before(now) {
			next = now
		}
		v.Next = &next
	}
	if t := st.Last; t != nil && cell.RoundUnderWay(t) {
		v.Running = t.Name
	}
	if t := st.Letter; t != nil {
		l := t.Status.Letter
		v.Letter = &letterView{Task: t.Name, At: l.At.UTC(), Summary: unmark(l.Answer.Summary)}
		if v.Letter.Recommends, err = s.undecided(ctx, l); err != nil {
			return roundsView{}, err
		}
	}
	return v, nil
}

// undecided counts what a letter recommends and nobody said yes or no to.
func (s *Server) undecided(ctx context.Context, l *cellv1.TaskLetter) (int, error) {
	n := 0
	for i, o := range l.Answer.Options {
		if slices.Contains(l.Taken, int32(i+1)) { //nolint:gosec // at most four options
			continue
		}
		if o.Change != "" {
			var cr cellv1.ChangeRequest
			if err := s.Kube.Get(ctx, client.ObjectKey{Name: o.Change}, &cr); apierrors.IsNotFound(err) {
				continue
			} else if err != nil {
				return 0, err
			}
			if cr.Spec.Approval.Decision != "" || cr.Status.FinishedAt != nil {
				continue
			}
		}
		n++
	}
	return n, nil
}

// takeUp notes in t's letter that a person said yes to one of what it
// recommends, with the words the button under it sends (E-1039). An answer
// that came later has options of its own: only the title tells whose it is.
func takeUp(t *cellv1.Task, text string) {
	l := t.Status.Letter
	if l == nil {
		return
	}
	for i, o := range l.Answer.Options {
		n := int32(i + 1) //nolint:gosec // at most four options
		if text == fmt.Sprintf("Go with option %d: %s", n, o.Title) && !slices.Contains(l.Taken, n) {
			l.Taken = append(l.Taken, n)
		}
	}
}

// taskLetterView is a round's letter in its task, once the conversation went
// on after it.
type taskLetterView struct {
	At     time.Time   `json:"at"`
	Answer *answerView `json:"answer"`
	Taken  []int32     `json:"taken"`
}

func viewLetter(t *cellv1.Task) *taskLetterView {
	if !t.Status.PastLetter() {
		return nil
	}
	l := t.Status.Letter
	return &taskLetterView{At: l.At.UTC(), Answer: viewAnswer(&l.Answer), Taken: append([]int32{}, l.Taken...)}
}

func underWay(t *cellv1.Task) bool {
	return t.Status.Phase == "" || t.Status.Phase == cellv1.RunPending || t.Status.Phase == cellv1.RunRunning
}

// setRounds sets how often one comes; the operator goes by it within five
// minutes.
func (s *Server) setRounds(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Every string `json:"every"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !slices.Contains(cell.RoundRhythms, req.Every) {
		return errorf(http.StatusBadRequest, "I do not know this rhythm | I can look after everything each morning, each Monday, on the first of a month, or only when you ask. | Pick one of these. | raw: every is %q, not one of day, week, month, off", req.Every)
	}
	if err := s.patchConfig(r.Context(), cell.Rounds, map[string]string{"every": req.Every}); err != nil {
		return err
	}
	v, err := s.rounds(r.Context(), c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}
