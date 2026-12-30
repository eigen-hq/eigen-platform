package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A cell that takes a lost one's place, or the old one's after a move, sends
// its mail as that one did (E-1861). A mail server of its own has to be tried
// first (E-84): many hosts keep new servers from sending, so the cell tries
// until it may, and says what to ask the host for meanwhile.

const (
	// mailAgain is how long the cell waits before it tries again.
	mailAgain = 2 * time.Minute
	// sendsKey of ConfigMap cell.AskedMoveConfig is how it goes: why it does
	// not send yet, or sendsDone.
	sendsKey  = "sends"
	sendsDone = "done"
)

// sendAsBefore has the cell send through its own mail server if the one it
// came from did, unless an admin chose another way meanwhile.
func (s *Server) sendAsBefore(ctx context.Context) error {
	move, err := s.systemConfig(ctx, cell.AskedMoveConfig)
	if err != nil || move == nil || move.Data[sendsKey] == sendsDone {
		return err
	}
	from, err := s.systemConfig(ctx, cell.SettingsBackup)
	if err != nil || from == nil || from.Data[cell.SettingsSends] != cell.SettingsOwnMail {
		return err
	}
	note := func(how string) error {
		if move.Data[sendsKey] == how {
			return nil
		}
		return s.patchConfig(ctx, cell.AskedMoveConfig, map[string]string{sendsKey: how})
	}
	err = s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &corev1.Secret{})
	if err == nil {
		return note(sendsDone)
	}
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	m, err := s.ownMailSends(ctx)
	var no *Error
	switch {
	case errors.As(err, &no) && no.Code == codeMailStarts:
		return nil
	case errors.As(err, &no):
		why := no.Msg + "."
		if no.Detail != "" {
			why += " " + no.Detail
		}
		return note(why)
	case err != nil:
		return err
	}
	if err := s.asOperator(ctx, "setMail", "mail", "as before the move", func() error { return s.keepMail(ctx, m) }); err != nil {
		return err
	}
	return note(sendsDone)
}

// mailComesBack is how the mailboxes of the cell this one took the place of
// come back (E-1861), nil where there were none.
func (s *Server) mailComesBack(ctx context.Context) (*moveStep, error) {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil {
		return nil, err
	}
	b, err := s.mailBackup(ctx)
	if err != nil {
		return nil, err
	}
	switch b.Back {
	case cell.MailBackNone:
		return nil, nil
	case "":
		if !b.Tried.IsZero() {
			return nil, nil // it saves its own already
		}
		return &moveStep{Name: "mail", Phase: string(cellv1.RunRunning), Message: "Every mailbox comes back from the backups"}, nil
	case cell.MailBackFailed:
		return &moveStep{Name: "mail", Phase: string(cellv1.RunFailed), Message: "The mailboxes did not come back. Their backups are kept: restore the newest one on the Mail page"}, nil
	}
	return &moveStep{Name: "mail", Phase: string(cellv1.RunCompleted), Message: "Every mailbox is here"}, nil
}

// waitingSends says that the cell does not send its mail itself yet.
func (s *Server) waitingSends(ctx context.Context, add func(inboxItem)) error {
	move, err := s.systemConfig(ctx, cell.AskedMoveConfig)
	if err != nil || move == nil || move.Data[sendsKey] == "" || move.Data[sendsKey] == sendsDone {
		return err
	}
	at, err := time.Parse(time.RFC3339, move.Data["asked"])
	if err != nil {
		at = move.CreationTimestamp.UTC()
	}
	add(inboxItem{ID: "mail-sends", Kind: "pause", Title: "The new server sends no mail yet", Ours: true,
		Why: move.Data[sendsKey] + " The cell tries again every few minutes and goes on by itself once it works.",
		By:  inboxBy{Kind: "operator", Name: "Move"}, At: at, Open: refp("getMail"), Actions: []inboxAction{}})
	return nil
}

// waitingArrivals says how much of what a new cell takes over is here, so
// nobody wonders where an app is (E-1862).
func (s *Server) waitingArrivals(ctx context.Context, add func(inboxItem)) error {
	cm, err := s.systemConfig(ctx, cell.AskedMoveConfig)
	if err != nil || cm == nil {
		return err
	}
	m, err := cell.ReadAskedMove(cm.Data)
	if err != nil || m.Done || m.Export != cell.MovedInBackups {
		return err
	}
	at, err := time.Parse(time.RFC3339, m.Asked)
	if err != nil {
		at = cm.CreationTimestamp.UTC()
	}
	why := "The cell looks for them in your backups."
	if m.Started == m.Asked {
		v, err := s.moveView(ctx)
		if err != nil {
			return err
		}
		all, here := 0, 0
		for _, a := range v.Apps {
			if a.What == "bring" {
				all++
				if a.Phase == string(cellv1.RunSucceeded) {
					here++
				}
			}
		}
		why = fmt.Sprintf("%d of %d are here. The admins get a mail once all are.", here, all)
	}
	add(inboxItem{ID: "move-arrives", Kind: "pause", Title: "The apps are coming back", Ours: true, Why: why,
		By: inboxBy{Kind: "operator", Name: "Move"}, At: at, Open: refp("getMoveIn"), Actions: []inboxAction{}})
	return nil
}
