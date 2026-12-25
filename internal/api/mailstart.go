package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/room"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// The cell's own mail server runs only while something uses it (E-797). The
// operator starts and stops it; the API says that somebody needs it, once
// there is room, and answers mail-starts until it is there. What only reads
// never starts it: a server that sleeps holds nothing.

// mailStartsFor is how long a start may take: the first one sets the server
// up and starts it a second time.
const mailStartsFor = 10 * time.Minute

// codeMailStarts: the same call works in a moment; the console repeats it.
const codeMailStarts = "mail-starts"

func mailStarts(err error) *Error {
	e := &Error{Status: http.StatusServiceUnavailable, Code: codeMailStarts, Msg: "The mail server is starting",
		Detail: "It runs only once somebody needs it. The first start takes up to two minutes, later ones less than one.",
		Next:   []Step{{Text: "Try again in a minute."}}, Retry: 10 * time.Second}
	if err != nil {
		e.Raw = err.Error()
	}
	return e
}

// MailAsleep tells whether the own mail server is stopped because nothing
// uses it. One with a pod is not, whatever the note of it says: a restore
// starts it before anything uses it.
func (s *Server) MailAsleep(ctx context.Context) bool {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil || o.asleep == 0 {
		return false
	}
	pod, err := s.mailPod(ctx)
	return err == nil && pod == nil
}

// MailStarting tells whether an own mail server that takes no connection may
// still be starting, rather than be broken.
func (s *Server) MailStarting(ctx context.Context) bool {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil {
		return false
	}
	pod, err := s.mailPod(ctx)
	return err == nil && (o.asleep > 0 || pod == nil || s.now().Sub(pod.CreationTimestamp.Time) < mailStartsFor)
}

// mailRoom refuses what would start a sleeping mail server where it has no
// room (E-791).
func (s *Server) mailRoom(ctx context.Context, o *ownMail) error {
	if o.asleep == 0 {
		return nil
	}
	m, err := s.roomNow(ctx)
	if err != nil {
		return err
	}
	before, wishes := m.Clone(), []room.Wish{mailWish}
	fits := m.Judge(wishes...)
	if fits[0].Fits != room.No {
		return nil
	}
	ways, err := s.ways(ctx, before, wishes, fits)
	if err != nil {
		return err
	}
	return noRoom("There is no room for the mail server yet", fits[0].Why+" Nothing was changed.", ways)
}

// startMail says that somebody needs the mail server, so that the operator
// starts it, or does not stop it just now. Its error tells the caller of a
// sleeping one to come back.
func (s *Server) startMail(ctx context.Context, o *ownMail) error {
	if err := s.mailRoom(ctx, o); err != nil {
		return err
	}
	if err := s.patchConfig(ctx, cell.OwnMail, map[string]string{cell.OwnMailWanted: s.now().UTC().Format(time.RFC3339)}); err != nil {
		return err
	}
	if o.asleep == 0 {
		return nil
	}
	return mailStarts(nil)
}

// MailSetUp says that the mail server is set up. A server opens a new port
// only when it starts, so after its first setup it needs one more start: the
// operator gives it that at once (E-1124).
func (s *Server) MailSetUp(ctx context.Context) error {
	a, ok := s.Mailboxes.(interface {
		AppsPortOpen(ctx context.Context) bool
	})
	if !ok {
		return nil
	}
	// One that has just started may still be about to open them.
	for range 5 {
		if a.AppsPortOpen(ctx) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	// While mail passwords wait to be revoked, its ports stay closed (E-215).
	var sec corev1.Secret
	if closed, err := cell.MailClosed(&sec, s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailRevoke}, &sec)); closed || err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.OwnMail, map[string]string{cell.OwnMailSetUp: s.now().UTC().Format(time.RFC3339)})
}

// mailRuns starts the mail server if it sleeps, and waits until it is set up
// and past the restart that ends its first setup.
func (s *Server) mailRuns(ctx context.Context) error {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil {
		return err
	}
	var starts *Error
	if err := s.startMail(ctx, o); err != nil && (!errors.As(err, &starts) || starts.Code != codeMailStarts) {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, mailStartsFor)
	defer cancel()
	for {
		err := s.setupMail(ctx)
		if err != nil && !errors.Is(err, stalwart.ErrAsleep) && !errors.Is(err, stalwart.ErrDown) {
			return mailboxError(err)
		}
		if a, ok := s.Mailboxes.(MailArchive); err == nil && (!ok || a.AppsPortOpen(ctx)) {
			return nil
		}
		select {
		case <-ctx.Done():
			return mailStarts(err)
		case <-time.After(5 * time.Second):
		}
	}
}
