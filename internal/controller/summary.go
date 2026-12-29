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
	rows := s.rows(ctx, due)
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

// namedApps is how many apps a row of the summary names.
const namedApps = 4

// rows are what due did, in the order it began: the same thing done to many
// apps, or again and again, is one row with the time of the last (E-1641).
func (s *Summary) rows(ctx context.Context, due []cellv1.ChangeRequest) []cell.Row {
	type same struct {
		about string
		apps  []string
		n     int
		last  time.Time
	}
	var all []*same
	for i := range due {
		cr := &due[i]
		about, app := aboutChange(cr), called(ctx, s.Reader, cr.Spec.App)
		at := slices.IndexFunc(all, func(x *same) bool { return x.about == about })
		if at < 0 {
			at, all = len(all), append(all, &same{about: about})
		}
		x := all[at]
		x.n, x.last = x.n+1, cr.Status.FinishedAt.Time
		if !slices.Contains(x.apps, app) {
			x.apps = append(x.apps, app)
		}
	}
	rows := make([]cell.Row, len(all))
	for i, x := range all {
		name := strings.Join(x.apps, ", ")
		if more := len(x.apps) - namedApps; more > 0 {
			name = fmt.Sprintf("%s and %d more", strings.Join(x.apps[:namedApps], ", "), more)
		}
		if x.n > len(x.apps) {
			x.about += fmt.Sprintf(" %d times.", x.n)
		}
		rows[i] = cell.Row{Name: name, Beside: x.last.UTC().Format(cell.Stamp), About: x.about}
	}
	return rows
}

// aboutChange is what cr did, who wanted it and why. An update says its
// version and no more: every one comes the same way, for the same reason.
func aboutChange(cr *cellv1.ChangeRequest) string {
	about := []string{didTo(cr)}
	switch cr.Spec.Approval.By {
	case cellv1.PolicyUpdates:
		about = []string{"Updated in the update window."}
		if v := cr.Labels[cell.LabelUpdateTo]; v != "" {
			about = []string{"Updated to version " + v + "."}
		}
	case cellv1.PolicySource:
		about = append(about, "From the repository the app follows.")
	case cellv1.PolicyRoom:
		about = append(about, "Before the cell ran out of room.")
	default:
		about = append(about, "By the agent "+cr.Spec.Requester.Name+".")
	}
	switch cr.Status.Phase {
	case cellv1.RunRolledBack:
		about = append(about, "That did not work out, so it is as it was before.")
	case cellv1.RunFailed:
		about = append(about, "That did not work.")
	}
	if reason := oneLine(cr.Spec.Reason, 200); reason != "" && cr.Spec.Approval.By != cellv1.PolicyUpdates {
		about = append(about, reason)
	}
	return strings.Join(about, " ")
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
