package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// No mail is lost on a move (E-630): from the final export on, this cell's
// mail server answers other servers "try again later". They keep the mail
// and bring it to the server the address points to by then. Nothing ends
// the pause but a person who stays after all, or the end of the cell.

// newCell is how long a cell whose mail server is new puts off mail to
// addresses it does not have, instead of sending it back for good: the
// people of a move come minutes after the server, their mail may be first.
const newCell = 7 * 24 * time.Hour

// later is which mail of other servers the own server puts off now.
func (o *ownMail) later(now time.Time) stalwart.Later {
	switch {
	case !o.paused.IsZero():
		return stalwart.LaterAll
	case now.Sub(o.created) < newCell:
		return stalwart.LaterUnknown
	}
	return stalwart.LaterNone
}

// pauseMail has the own mail server put mail of other servers off, and
// says whether this call began it. Without a proof that the server does,
// nothing is paused: mail would stay behind unseen.
func (s *Server) pauseMail(ctx context.Context) (bool, error) {
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return false, err
	}
	defer unlock()
	o, err := s.ownMail(ctx)
	if err != nil || o == nil || s.Mailboxes == nil || o.asleep > 0 {
		return false, err // none that takes mail
	}
	began := o.paused.IsZero()
	if began {
		if err := s.patchConfig(ctx, cell.OwnMail, map[string]any{cell.OwnMailPaused: s.now().UTC().Format(time.RFC3339)}); err != nil {
			return false, err
		}
	}
	err = s.mailPutsOff(ctx)
	if err == nil {
		return began, nil
	}
	no := upstream(http.StatusBadGateway, err, "The mail server does not put mail off, so the final export did not start")
	no.Detail = "Mail that arrived after the export would stay behind on this cell."
	if began {
		if err := s.endPause(ctx); err != nil {
			s.log().Error("mail pause", "error", err)
			no.Detail += " Mail may be put off all the same: the mail page says so, and takes mail again with one tap."
		}
	}
	return false, no
}

// mailPutsOff sets the mail server up and asks it, as another mail server
// does, whether it puts mail off.
func (s *Server) mailPutsOff(ctx context.Context) error {
	if err := s.setupMail(ctx); err != nil {
		return err
	}
	for try := 1; ; try++ {
		off, err := s.Mailboxes.PutsOff(ctx)
		if off {
			return nil
		}
		if try == 3 {
			if err == nil {
				err = errors.New("the mail server still takes mail on port 25")
			}
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// setupMail has the mail server take what the cell's settings say now. A
// certificate that is not there yet changes nothing about who it answers.
func (s *Server) setupMail(ctx context.Context) error {
	if err := s.SyncMailDomain(ctx); err != nil {
		return err
	}
	if err := s.Mailboxes.Setup(ctx); err != nil && !errors.Is(err, stalwart.ErrNoCertificate) {
		return err
	}
	return nil
}

func (s *Server) endPause(ctx context.Context) error {
	if err := s.patchConfig(ctx, cell.OwnMail, map[string]any{cell.OwnMailPaused: nil}); err != nil {
		return err
	}
	return s.setupMail(ctx)
}

// takeMailAgain ends the pause: the company stays after all.
func (s *Server) takeMailAgain(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	// A browser that leaves now must not leave the server between the two.
	ctx := context.WithoutCancel(r.Context())
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if o == nil || s.Mailboxes == nil {
		return &Error{Status: http.StatusConflict, Code: "mail-none", Msg: "The cell runs no mail server of its own",
			Detail: "Its mail provider takes the mail, and never paused."}
	}
	if err := s.patchConfig(ctx, cell.OwnMail, map[string]any{cell.OwnMailPaused: nil}); err != nil {
		return err
	}
	if err := s.setupMail(ctx); err != nil {
		return upstream(http.StatusBadGateway, err, "The mail server did not answer; it takes mail again on its next pass within 10 minutes")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// waitingMail is the pause itself, so nobody forgets it.
func (s *Server) waitingMail(ctx context.Context, add func(inboxItem)) error {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil || o.paused.IsZero() {
		return err
	}
	add(inboxItem{ID: "mail-pause", Kind: "pause", Title: "Mail from outside waits at its senders", Ours: true,
		Why: "Since the final export this cell answers other mail servers \"try again later\", so no mail stays behind here. " +
			"They deliver to the new server once " + o.domain + " points there. If you stay, take mail again: what waits then comes here. Senders give up after a few days.",
		By: inboxBy{Kind: "operator", Name: "Move"}, At: o.paused, Open: refp("getMail"),
		Actions: []inboxAction{act("release", "Take mail again", ref("takeMailAgain"), nil)}})
	return nil
}
