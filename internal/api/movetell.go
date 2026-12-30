package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Telling the people of a cell before it moves to a new server (E-1864): when
// the apps are away and for how long, each in their language. Whoever moves
// the cell names the time only; a new time and a move that is off reach the
// same people.

// tellAhead is how far ahead a move can be told.
const tellAhead = 60 * 24 * time.Hour

// moveTold is what the people know about the move.
type moveTold struct {
	At     time.Time `json:"at"`
	People int       `json:"people"`
}

// readMoveTold is nil when nobody was told, or that time is over.
func readMoveTold(d map[string]string, now time.Time) *moveTold {
	at := momentOf(d[cell.MoveTold])
	if at == nil || at.Before(now) {
		return nil
	}
	t := &moveTold{At: *at}
	t.People, _ = strconv.Atoi(d[cell.MoveToldTo])
	return t
}

// toTell are the people a move is told to: everyone who works here and has a
// mail address. Empty where the cell sends no mail.
func (s *Server) toTell(ctx context.Context) ([]cell.Reader, *cell.Mail, error) {
	var secret corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &secret); err != nil {
		return nil, nil, client.IgnoreNotFound(err)
	}
	m, err := cell.ReadMail(secret.Data)
	if err != nil {
		return nil, nil, err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, nil, identityError(err)
	}
	var to []cell.Reader
	for _, u := range users {
		if knowsOfMove(u) {
			to = append(to, reader(u))
		}
	}
	return to, &m, nil
}

func knowsOfMove(u keycloak.User) bool {
	return u.Active && u.Removed == nil && !u.Machine && u.Email != "" && !slices.Contains(u.Groups, GroupSupport)
}

// awayLetter tells when the apps are away; again says that an earlier letter
// named another time.
func awayLetter(at time.Time, minutes int, again bool) cell.Letter {
	l := cell.Letter{Subject: "Apps and sign-in are away on " + at.UTC().Format(cell.Stamp), Feels: cell.Asks, Say: []string{
		fmt.Sprintf("They move to a new server. It takes about %s.", cell.Took(time.Duration(minutes)*time.Minute)),
		"Save what you have open before. Afterwards you sign in as always."}}
	if again {
		l.Subject = "New time: apps and sign-in are away on " + at.UTC().Format(cell.Stamp)
	}
	return l
}

// stayLetter takes an awayLetter back.
func stayLetter(at time.Time) cell.Letter {
	return cell.Letter{Subject: "Apps and sign-in stay up on " + at.UTC().Format(cell.Stamp), Feels: cell.Glad,
		Say: []string{"The move to a new server does not happen then."}}
}

type announceRequest struct {
	At time.Time `json:"at"`
}

// announceMove mails everyone when the move begins.
func (s *Server) announceMove(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var in announceRequest
	if err := readJSON(r, &in); err != nil {
		return err
	}
	at, now := in.At.UTC().Truncate(time.Minute), s.now()
	switch {
	case !at.After(now):
		return errorf(http.StatusBadRequest, "That time is over | People need to know before the apps are away. | Pick a later one.")
	case at.After(now.Add(tellAhead)):
		return errorf(http.StatusBadRequest, "That is more than two months away | Until then everyone has forgotten it. | Tell them closer to the day.")
	}
	f, err := s.outFacts(ctx, "move")
	if err != nil {
		return err
	}
	switch p := outPlan(f); {
	case f.plan != nil:
		return errorf(http.StatusConflict, "%s runs this cell for you | They move it and know when. | Ask them for the time.", f.plan.Name)
	case f.run != nil && f.run.At != nil:
		return errorf(http.StatusConflict, "The cell is already moving | Whoever opens an app now reads that it is moving. | Watch how far it is (moveOutPlan)")
	case f.tell == 0:
		return errorf(http.StatusConflict, "Nobody gets a mail from this cell yet | It has no mail server set, or nobody here has a mail address. | Set up how it sends mail (setMail)")
	case f.told != nil && f.told.At.Equal(at):
		writeJSON(w, http.StatusOK, p)
		return nil
	default:
		if err := s.tellMove(ctx, awayLetter(at, p.Quiet, f.told != nil), &at); err != nil {
			return err
		}
	}
	return s.answerMove(ctx, w, http.StatusOK)
}

// withdrawMove tells the same people that the apps stay.
func (s *Server) withdrawMove(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	f, err := s.outFacts(ctx, "move")
	if err != nil {
		return err
	}
	if f.told == nil {
		return errorf(http.StatusConflict, "Nobody was told of a move | There is nothing to take back.")
	}
	if err := s.tellMove(ctx, stayLetter(f.told.At), nil); err != nil {
		return err
	}
	return s.answerMove(ctx, w, http.StatusOK)
}

// tellMove mails l to everyone and keeps what they know now: the time, or nil
// for no move.
func (s *Server) tellMove(ctx context.Context, l cell.Letter, at *time.Time) error {
	to, m, err := s.toTell(ctx)
	if err != nil {
		return err
	}
	if m == nil || len(to) == 0 {
		return errorf(http.StatusConflict, "Nobody gets a mail from this cell | Its mail server is gone. | Set up how it sends mail (setMail)")
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	l.Domain = cfg.Domain
	if err := s.post(ctx, *m, to, l); err != nil {
		e := upstream(http.StatusBadGateway, err, "The mail did not go out")
		e.Code, e.Detail = "mail-not-sent", "Nobody was told anything."
		e.Next = []Step{{Text: "See whether the cell's mail works, then try again.", Operation: "getMail"}}
		return e
	}
	set := map[string]any{cell.MoveTold: nil, cell.MoveToldTo: nil}
	if at != nil {
		set = map[string]any{cell.MoveTold: at.Format(time.RFC3339), cell.MoveToldTo: strconv.Itoa(len(to))}
	}
	return s.patchConfig(ctx, cell.MoveOut, set)
}
