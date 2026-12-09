package controller

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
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
	Recipients func(context.Context) ([]string, error)
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
}

func (s *Summary) Start(ctx context.Context) error {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Summarize(ctx, time.Now()); err != nil {
			ctrl.Log.Error(err, "summarizing what applied itself")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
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
		if slices.Contains([]string{cellv1.PolicyAutonomy, cellv1.PolicyUpdates, cellv1.PolicySource}, cr.Spec.Approval.By) && cr.Status.FinishedAt != nil && cr.Annotations[SummarizedAnnotation] == "" {
			due = append(due, cr)
		}
	}
	slices.SortFunc(due, func(a, b cellv1.ChangeRequest) int { return a.Status.FinishedAt.Compare(b.Status.FinishedAt.Time) })
	if len(due) == 0 || now.Sub(due[0].Status.FinishedAt.Time) < summaryEvery {
		return nil
	}
	m, err := cellMail(ctx, s.Reader)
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
	var b strings.Builder
	fmt.Fprintf(&b, "These %d changes ran in the cell %s without a person, as each can be undone (E-95, E-380):\n\n", len(due), cfg.Domain)
	for _, cr := range due {
		// The agent wrote the reason: one line, cut short, so it reads as a
		// note and not as a mail of its own.
		reason := strings.Join(strings.Fields(cr.Spec.Reason), " ")
		if r := []rune(reason); len(r) > 200 {
			reason = string(r[:200]) + "..."
		}
		by := fmt.Sprintf("agent %s (task %s)", cr.Spec.Requester.Name, cr.Spec.Task)
		switch cr.Spec.Approval.By {
		case cellv1.PolicyUpdates:
			by = "the operator, in the update window"
		case cellv1.PolicySource:
			by = "the operator, from the repository it follows"
		}
		fmt.Fprintf(&b, "- %s: %s of %s by %s, %s. %s\n  https://%s/apps/%s\n",
			cr.Status.FinishedAt.UTC().Format(cell.Stamp), cmp.Or(cr.Spec.Action, actionUpdate), cr.Spec.App,
			by, strings.ToLower(string(cr.Status.Phase)), reason, cfg.Host("console"), cr.Spec.App)
	}
	b.WriteString("\nAn update undoes itself in one click in the console; an install goes with a remove. Admins narrow what agents do on their own in Agents (Ask first), and stop an app's updates from the catalog or its repository on its page.\n")
	subject := fmt.Sprintf("What changed on its own (%s)", cfg.Domain)
	// IT reads the times in the cell's zone, UTC beside them (E-426).
	loc, err := cell.Zone(ctx, s.Reader)
	if err != nil {
		return err
	}
	// Sent before it is marked: a mark that fails lists the change again.
	if err := sender(s.Send)(ctx, *m, to, subject, cell.LocalTimes(b.String(), loc)); err != nil {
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
