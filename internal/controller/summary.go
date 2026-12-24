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
	for i, cr := range due {
		if i > 0 {
			b.WriteString("\n")
		}
		by := "the agent " + cr.Spec.Requester.Name
		switch cr.Spec.Approval.By {
		case cellv1.PolicyUpdates:
			by = "the cell, in the update window"
		case cellv1.PolicySource:
			by = "the cell, from the repository the app follows"
		case cellv1.PolicyRoom:
			by = "the cell, before it ran out of room"
		}
		fmt.Fprintf(&b, "- %s was %s by %s on %s.", cr.Spec.App, didTo(&cr), by, cr.Status.FinishedAt.UTC().Format(cell.Stamp))
		switch cr.Status.Phase {
		case cellv1.RunRolledBack:
			b.WriteString(" That did not work out, so it is as it was before.")
		case cellv1.RunFailed:
			b.WriteString(" That did not work.")
		}
		if reason := oneLine(cr.Spec.Reason, 200); reason != "" {
			b.WriteString(" Why: " + reason)
		}
	}
	subject, happened := "Your cell made one change for you", "One change ran by itself since the last mail."
	if len(due) > 1 {
		subject, happened = fmt.Sprintf("Your cell made %d changes for you", len(due)), fmt.Sprintf("%d changes ran by themselves since the last mail.", len(due))
	}
	body := cell.Letter{Say: []string{happened + " You do not have to do anything.", b.String(),
		"Not happy with one? Open it and undo it. You also decide there what agents may do alone and where they ask you first."},
		See: "See all changes", Link: "https://" + cfg.Host("console") + "/changes", Domain: cfg.Domain}.Text()
	// IT reads the times in the cell's zone, UTC beside them (E-426).
	loc, err := cell.Zone(ctx, s.Reader)
	if err != nil {
		return err
	}
	// Sent before it is marked: a mark that fails lists the change again.
	if err := sender(s.Send)(ctx, *m, to, subject, cell.LocalTimes(body, loc)); err != nil {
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
	did := map[string]string{actionUpdate: "changed", actionInstall: "installed", actionRemove: "removed", actionRestore: "brought back to an earlier state",
		actionRestart: "restarted", actionIsolate: "cut off from the network", actionReconnect: "put back on the network"}
	return cmp.Or(did[cmp.Or(cr.Spec.Action, actionUpdate)], "worked on")
}
