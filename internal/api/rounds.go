package api

import (
	"context"
	"net/http"
	"slices"
	"time"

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
	Task       string    `json:"task"`
	At         time.Time `json:"at"`
	Summary    string    `json:"summary" said:"platform"`
	Recommends int       `json:"recommends"`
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
	if t := st.Last; t != nil && underWay(t) {
		v.Running = t.Name
	}
	if t := st.Letter; t != nil {
		v.Letter = &letterView{Task: t.Name, At: t.Status.FinishedAt.UTC(), Summary: unmark(t.Status.Answer.Summary), Recommends: len(t.Status.Answer.Options)}
		// What followed an answer to it may hold what one person alone reads.
		if t.IsPrivate() && (c.Role == RoleAgent || staysBetween(c, t)) {
			v.Letter.Summary, v.Letter.Recommends = t.Person().Name+" answered this letter, and what followed stays between them and me.", 0
		}
	}
	return v, nil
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
