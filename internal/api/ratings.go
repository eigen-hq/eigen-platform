package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// maxRatingComment bounds what a person says about an answer.
const maxRatingComment = 1000

// ratingView is what the caller thinks of one answer of a task (E-771).
type ratingView struct {
	At      int    `json:"at"`
	Rating  string `json:"rating"`
	Comment string `json:"comment"`
}

func thumb(up bool) string {
	if up {
		return "up"
	}
	return "down"
}

// ratedAnswer is the transcript key of the task and the position of the
// answer the request names. Only what the agent said to the person can be
// rated.
func (s *Server) ratedAnswer(r *http.Request, c *Caller) (Transcripts, string, int, error) {
	ts, err := s.transcripts()
	if err != nil {
		return nil, "", 0, err
	}
	if c.ID == "" || c.Role == RoleAgent {
		return nil, "", 0, errorf(http.StatusForbidden, "Only a person rates an answer | It says whether the answer helped them. | Sign in with an account of your own.")
	}
	t, _, err := s.taskToRead(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, "", 0, err
	}
	key, err := transcriptOf(t)
	if err != nil {
		return nil, "", 0, err
	}
	at, err := strconv.Atoi(r.PathValue("at"))
	if err != nil || at < 0 {
		return nil, "", 0, errorf(http.StatusBadRequest, "The answer is named by its position | That is a number from 0, as in the conversation's list. | Take seq from listTaskItems.")
	}
	return ts, key, at, nil
}

// spoke tells whether an item is something the agent said to the person.
func spoke(raw json.RawMessage) bool {
	var it item
	if json.Unmarshal(raw, &it) != nil {
		return false
	}
	return it.Type == "message" && it.Role == "assistant" || it.Type == "function_call" && (it.Name == "answer" || it.Name == "ask")
}

func (s *Server) rateAnswer(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ts, key, at, err := s.ratedAnswer(r, c)
	if err != nil {
		return err
	}
	var req struct {
		Rating  string `json:"rating"`
		Comment string `json:"comment"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Rating != "up" && req.Rating != "down" {
		return errorf(http.StatusBadRequest, "The rating is up or down | Nothing was kept. | Send one of the two.")
	}
	req.Comment = strings.TrimSpace(strings.ReplaceAll(req.Comment, "\x00", ""))
	if n := utf8.RuneCountInString(req.Comment); n > maxRatingComment {
		return errorf(http.StatusBadRequest, "Your comment is too long | It has %d characters, and %d fit. | Shorten it a little.", n, maxRatingComment)
	}
	items, err := ts.Items(r.Context(), key)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(items, func(i store.Item) bool { return i.Seq == at && spoke(i.Item) }) {
		return errorf(http.StatusNotFound, "There is no answer to rate here | The agent said nothing at this place of the conversation. | Open the conversation again and rate the answer there.")
	}
	if err := ts.Rate(r.Context(), store.Rating{Task: key, Seq: at, PersonID: c.ID, Person: c.Username, Up: req.Rating == "up", Comment: req.Comment}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) removeRating(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ts, key, at, err := s.ratedAnswer(r, c)
	if err != nil {
		return err
	}
	if err := ts.Unrate(r.Context(), key, at, c.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// myRatings are the caller's own ratings of t's answers: what others think
// is theirs and not shown here.
func (s *Server) myRatings(ctx context.Context, c *Caller, t *cellv1.Task) ([]ratingView, error) {
	if s.Transcripts == nil || c.ID == "" || c.Role == RoleAgent || t.UID == "" {
		return nil, nil
	}
	rs, err := s.Transcripts.Ratings(ctx, string(t.UID))
	if err != nil {
		return nil, err
	}
	var out []ratingView
	for _, r := range rs {
		if r.PersonID == c.ID {
			out = append(out, ratingView{At: r.Seq, Rating: thumb(r.Up), Comment: r.Comment})
		}
	}
	return out, nil
}
