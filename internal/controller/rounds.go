package controller

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// LetterAnnotation marks a round whose letter went to IT, or did not have to
// (E-891).
const LetterAnnotation = "cell.internal/letter"

// letterFor is how long after a round its letter is still worth a mail.
const letterFor = 2 * 24 * time.Hour

// Rounds has an agent look after the cell without anyone asking (E-891): in
// the cell's rhythm it opens a task of kind round, and mails its letter to
// the cell's admins once it is written. A warning or a person's request does
// not wait for it.
type Rounds struct {
	Client client.Client
	// Reader reads from the API server: Secrets uncached (E-70), and tasks
	// before any controller asked the cache for them.
	Reader     client.Reader
	Recipients func(context.Context) ([]string, error)
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
}

// NeedLeaderElection: one operator makes them.
func (r *Rounds) NeedLeaderElection() bool { return true }

func (r *Rounds) Start(ctx context.Context) error {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		if err := r.Look(ctx, time.Now()); err != nil {
			ctrl.Log.Error(err, "rounds through the cell")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Look starts a round that is due at now, and mails a letter that is ready.
func (r *Rounds) Look(ctx context.Context, now time.Time) error {
	st, err := cell.ReadRoundState(ctx, r.Reader)
	if err != nil {
		return err
	}
	return errors.Join(r.start(ctx, st, now), r.post(ctx, st.Letter, now))
}

func (r *Rounds) start(ctx context.Context, st cell.RoundState, now time.Time) error {
	if st.Next.IsZero() || st.Next.After(now) {
		return nil
	}
	// One that still works or waits for its agent is this one.
	if l := st.Last; l != nil && (l.Status.Phase == "" || l.Status.Phase == cellv1.RunPending || l.Status.Phase == cellv1.RunRunning) {
		return nil
	}
	return createTask(ctx, r.Client, &cellv1.Task{
		// Named after its morning, so two passes make one.
		ObjectMeta: metav1.ObjectMeta{Name: "round-" + st.Next.Format("20060102"), Annotations: map[string]string{cellv1.AnnotationAssistant: "false"}},
		Spec: cellv1.TaskSpec{Kind: cellv1.TaskRound, Effort: "medium", Input: cell.RoundInput(st.Letter),
			Requester: cellv1.Requester{Kind: "Operator", Name: "cell-operator"}},
	})
}

// post mails the letter of a round the platform started. One a person asked
// for is read where they asked, and one that somebody answered and that read
// something of theirs since stays with them.
func (r *Rounds) post(ctx context.Context, t *cellv1.Task, now time.Time) error {
	if t == nil || t.Spec.Requester.Kind != "Operator" || t.Annotations[cellv1.AnnotationAskedBy] != "" || t.IsPrivate() || t.Annotations[LetterAnnotation] != "" || t.Status.FinishedAt == nil || now.Sub(t.Status.FinishedAt.Time) > letterFor {
		return nil
	}
	m, err := cellMail(ctx, r.Reader)
	if err != nil || m == nil {
		return err
	}
	to, err := r.Recipients(ctx)
	if err != nil || len(to) == 0 {
		return err
	}
	cfg, err := cell.LoadConfig(ctx, r.Reader)
	if err != nil {
		return err
	}
	loc, err := cell.Zone(ctx, r.Reader)
	if err != nil {
		return err
	}
	subject, body := roundLetter(t, cfg)
	if err := sender(r.Send)(ctx, *m, to, subject, cell.LocalTimes(body, loc)); err != nil {
		return fmt.Errorf("letter of round %s: %w", t.Name, err)
	}
	return annotate(ctx, r.Client, t, LetterAnnotation, now.UTC().Format(time.RFC3339))
}

// roundLetter is a round's answer as a mail: how things are, what is new,
// and what the agent recommends.
func roundLetter(t *cellv1.Task, cfg cell.Config) (subject, body string) {
	a := t.Status.Answer
	list := func(head string, items []string) string {
		if len(items) == 0 {
			return ""
		}
		return head + "\n- " + strings.Join(items, "\n- ")
	}
	var found, advice []string
	for _, f := range a.Findings {
		if f.Status != "ruledOut" {
			found = append(found, plainWords(f.Claim))
		}
	}
	for _, o := range a.Options {
		s := plainWords(o.Title)
		if o.Why != "" {
			s = strings.TrimRight(s, ".") + ". " + plainWords(o.Why)
		}
		advice = append(advice, s)
	}
	subject, see := "I looked after your IT: all is well", "Read it in the console"
	switch {
	case len(advice) > 0:
		subject, see = "I looked after your IT and recommend something", "Say yes, or ask me about it"
		if len(advice) > 1 {
			subject = fmt.Sprintf("I looked after your IT and recommend %d things", len(advice))
		}
	case len(found) > 0:
		subject = "I looked after your IT: here is what I found"
	}
	return subject, cell.Letter{Say: []string{plainWords(a.Summary), list("What I found:", found), list("What I recommend:", advice)},
		See: see, Link: "https://" + cfg.Host("console") + "/agents/" + t.Name, Domain: cfg.Domain}.Text()
}

var (
	stepRefs = regexp.MustCompile(`\s*\[steps? [\d, ]+\]`)
	markdown = regexp.MustCompile("\\*\\*|`")
)

// plainWords is an agent's text for a mail: without the marks and the steps
// the console links.
func plainWords(s string) string {
	return strings.TrimSpace(markdown.ReplaceAllString(stepRefs.ReplaceAllString(s, ""), ""))
}
