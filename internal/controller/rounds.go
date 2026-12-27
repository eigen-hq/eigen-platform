package controller

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/notify"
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
	Recipients recipientsFunc
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
}

// NeedLeaderElection: one operator makes them.
func (r *Rounds) NeedLeaderElection() bool { return true }

func (r *Rounds) Start(ctx context.Context) error {
	return again(ctx, 5*time.Minute, "rounds through the cell", func(ctx context.Context) error { return r.Look(ctx, time.Now()) })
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
	if st.Last != nil && cell.RoundUnderWay(st.Last) {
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
// for is read where they asked.
func (r *Rounds) post(ctx context.Context, t *cellv1.Task, now time.Time) error {
	if t == nil || t.Spec.Requester.Kind != "Operator" || t.Annotations[cellv1.AnnotationAskedBy] != "" || t.Annotations[LetterAnnotation] != "" || now.Sub(t.Status.Letter.At.Time) > letterFor {
		return nil
	}
	m, err := cell.LoadMail(ctx, r.Reader)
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
	if err := notify.Sender(r.Send).Mail(ctx, r.Client, *m, to, roundLetter(t, cfg)); err != nil {
		return fmt.Errorf("letter of round %s: %w", t.Name, err)
	}
	return annotate(ctx, r.Client, t, LetterAnnotation, now.UTC().Format(time.RFC3339))
}

// roundLetter is a round's letter as a mail: how things are, what is new, and
// what the agent recommends.
func roundLetter(t *cellv1.Task, cfg cell.Config) cell.Letter {
	a := t.Status.Letter.Answer
	list := func(head string, items []string) string {
		if len(items) == 0 {
			return ""
		}
		return head + "\n- " + strings.Join(items, "\n- ")
	}
	var found, advice []string
	for _, f := range a.Findings {
		if f.Status != "ruledOut" {
			found = append(found, agentWords(f.Claim))
		}
	}
	for _, o := range a.Options {
		s := agentWords(o.Title)
		if o.Why != "" {
			s = strings.TrimRight(s, ".") + ". " + agentWords(o.Why)
		}
		advice = append(advice, s)
	}
	subject, see, feels := "I looked after your IT: all is well", "Read it in the console", cell.Glad
	say, more := []string{agentWords(a.Summary)}, []string(nil)
	switch {
	case len(advice) > 0:
		subject, see, feels = "I looked after your IT and recommend something", "Approve it, or ask me about it", cell.Asks
		say, more = append(say, list("What I recommend:", advice)), []string{list("What I found:", found)}
		if len(advice) > 1 {
			subject = fmt.Sprintf("I looked after your IT and recommend %d things", len(advice))
		}
	case len(found) > 0:
		subject, feels = "I looked after your IT: here is what I found", ""
		say = append(say, list("What I found:", found))
	}
	return cell.Letter{Subject: subject, Feels: feels, Say: say, More: more,
		See: see, Link: "https://" + cfg.Host("console") + "/agents/" + t.Name, Domain: cfg.Domain}
}

var (
	stepRefs = regexp.MustCompile(`\s*\[steps? [\d, ]+\]`)
)

// agentWords is an agent's text for a mail: without the steps the console
// links.
func agentWords(s string) string {
	return strings.TrimSpace(stepRefs.ReplaceAllString(s, ""))
}
