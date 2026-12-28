package controller

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// SummarizedAnnotation marks a change that applied itself once the daily
// summary to IT listed it (E-237).
const SummarizedAnnotation = "cell.internal/summarized"

// summaryEvery is how long the oldest change not yet listed waits for the
// next ones before the summary goes out.
const summaryEvery = 24 * time.Hour

// Summary mails the cell's admins once a day what agents changed without a
// person (E-95, E-237): once the oldest change that applied itself and is
// not yet listed ended a day ago, it lists them all. A quiet cell mails
// nothing, and a restart loses nothing. Without a mail server set, or an
// admin with an address, the console's change log is all.
type Summary struct {
	Client client.Client
	// Reader reads Secrets uncached (E-70).
	Reader     client.Reader
	Recipients recipientsFunc
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
}

func (s *Summary) Start(ctx context.Context) error {
	return again(ctx, time.Hour, "summarizing what applied itself", func(ctx context.Context) error { return s.Summarize(ctx, time.Now()) })
}

// Summarize sends the summary if one is due at now.
func (s *Summary) Summarize(ctx context.Context, now time.Time) error {
	// From the API server: the first pass runs as the operator starts,
	// before any controller has asked the cache for ChangeRequests, and the
	// cache refuses a kind it does not watch yet (E-70).
	var changes cellv1.ChangeRequestList
	if err := s.Reader.List(ctx, &changes); err != nil {
		return err
	}
	var due []cellv1.ChangeRequest
	for _, cr := range changes.Items {
		// A command that only read changed nothing to tell (E-531).
		read := cr.Spec.Command.Reads()
		if slices.Contains([]string{cellv1.PolicyAutonomy, cellv1.PolicyUpdates, cellv1.PolicySource, cellv1.PolicyRoom}, cr.Spec.Approval.By) && cr.Status.FinishedAt != nil && cr.Annotations[SummarizedAnnotation] == "" && !read {
			due = append(due, cr)
		}
	}
	slices.SortFunc(due, func(a, b cellv1.ChangeRequest) int { return a.Status.FinishedAt.Compare(b.Status.FinishedAt.Time) })
	if len(due) == 0 || now.Sub(due[0].Status.FinishedAt.Time) < summaryEvery {
		return nil
	}
	m, err := cell.LoadMail(ctx, s.Reader)
	if err != nil || m == nil {
		return err
	}
	to, err := s.Recipients(ctx)
	if err != nil || len(to) == 0 {
		return err
	}
	cfg, err := cell.LoadConfig(ctx, s.Reader)
	if err != nil {
		return err
	}
	var rows []cell.Row
	for _, cr := range due {
		by := "By the agent " + cr.Spec.Requester.Name + "."
		switch cr.Spec.Approval.By {
		case cellv1.PolicyUpdates:
			by = "In the update window."
		case cellv1.PolicySource:
			by = "From the repository the app follows."
		case cellv1.PolicyRoom:
			by = "Before the cell ran out of room."
		}
		about := []string{didTo(&cr), by}
		switch cr.Status.Phase {
		case cellv1.RunRolledBack:
			about = append(about, "That did not work out, so it is as it was before.")
		case cellv1.RunFailed:
			about = append(about, "That did not work.")
		}
		if reason := oneLine(cr.Spec.Reason, 200); reason != "" {
			about = append(about, reason)
		}
		rows = append(rows, cell.Row{Name: called(ctx, s.Reader, cr.Spec.App), Beside: cr.Status.FinishedAt.UTC().Format(cell.Stamp), About: strings.Join(about, " ")})
	}
	subject := "Your cell made one change for you"
	if len(due) > 1 {
		subject = fmt.Sprintf("Your cell made %d changes for you", len(due))
	}
	l := cell.Letter{Subject: subject, Feels: cell.Glad, Rows: rows,
		See: "See or undo them", Link: "https://" + cfg.Host("console") + "/changes", Domain: cfg.Domain}
	// Sent before it is marked: a mark that fails lists the change again.
	if err := notify.Sender(s.Send).Mail(ctx, s.Client, *m, to, l); err != nil {
		return fmt.Errorf("summary of what applied itself: %w", err)
	}
	at := now.UTC().Format(time.RFC3339)
	for i := range due {
		if err := annotate(ctx, s.Client, &due[i], SummarizedAnnotation, at); err != nil {
			return err
		}
	}
	return nil
}

// didTo is what cr did to its app, in a word or two.
func didTo(cr *cellv1.ChangeRequest) string {
	switch cr.Spec.Action {
	case "", actionUpdate:
		return "Changed."
	case actionInstall:
		return "Installed."
	case actionRemove:
		return "Removed."
	case actionRestore:
		return "Restored to an earlier state."
	case actionRestart:
		return "Restarted."
	case actionIsolate:
		return "Disconnected from the network."
	case actionReconnect:
		return "Put back on the network."
	}
	return "Worked on."
}
