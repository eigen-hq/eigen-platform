package cell

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Rounds is the ConfigMap in SystemNamespace that says how often an agent
// makes its round through the cell (E-891): key "every", one of RoundRhythms.
// It ships without data, so an update keeps what an admin set.
const Rounds = "cell-rounds"

// How often a round comes: every morning, every Monday, or on the first of
// a month, at RoundHour in the cell's time zone.
const (
	RoundDay   = "day"
	RoundWeek  = "week"
	RoundMonth = "month"
	RoundOff   = "off"

	// RoundHour is before people start, so they find the letter.
	RoundHour = 6
)

// RoundRhythms are the values of key "every"; none set is every week.
var RoundRhythms = []string{RoundDay, RoundWeek, RoundMonth, RoundOff}

// ReadRounds is how often a round comes.
func ReadRounds(ctx context.Context, c client.Reader) (string, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Rounds}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return "", err
	}
	every := cmp.Or(cm.Data["every"], RoundWeek)
	if !slices.Contains(RoundRhythms, every) {
		return "", fmt.Errorf("ConfigMap %s: every is %q", Rounds, every)
	}
	return every, nil
}

// RoundPause is how long after a round, or after the first app came, the
// next one starts at the earliest: there must be something new to see.
const RoundPause = 12 * time.Hour

// NextRound is when the next round starts, given the last one: a time that
// has passed is due now. Without a last one it is the first morning after
// the first app came. Zero when none comes.
func NextRound(every string, last, firstApp time.Time, loc *time.Location) time.Time {
	after := last.Add(RoundPause)
	switch {
	case every == RoundOff:
		return time.Time{}
	case last.IsZero() && firstApp.IsZero():
		return time.Time{}
	case last.IsZero():
		after, every = firstApp.Add(RoundPause), RoundDay
	}
	l := after.In(loc)
	for d := 0; ; d++ {
		t := time.Date(l.Year(), l.Month(), l.Day()+d, RoundHour, 0, 0, 0, loc)
		if t.Before(after) || every == RoundWeek && t.Weekday() != time.Monday || every == RoundMonth && t.Day() != 1 {
			continue
		}
		return t
	}
}

// RoundState is what the operator and the API know of the rounds.
type RoundState struct {
	Every string
	// Last is the newest round, nil before the first; Letter the newest one
	// with a letter (status.letter).
	Last, Letter *cellv1.Task
	// Next is when the next one starts, zero when none comes; Why says why.
	Next time.Time
	Why  string
}

// ReadRoundState reads when the next round comes and what the last one said.
func ReadRoundState(ctx context.Context, c client.Reader) (RoundState, error) {
	var out RoundState
	every, err := ReadRounds(ctx, c)
	if err != nil {
		return out, err
	}
	out.Every = every
	var tasks cellv1.TaskList
	if err := c.List(ctx, &tasks); err != nil {
		return out, err
	}
	newest := func(t, than *cellv1.Task) bool {
		return than == nil || t.CreationTimestamp.After(than.CreationTimestamp.Time)
	}
	for i := range tasks.Items {
		t := &tasks.Items[i]
		if t.Spec.Kind != cellv1.TaskRound {
			continue
		}
		if newest(t, out.Last) {
			out.Last = t
		}
		if t.Status.Letter != nil && newest(t, out.Letter) {
			out.Letter = t
		}
	}
	var apps cellv1.AppList
	if err := c.List(ctx, &apps); err != nil {
		return out, err
	}
	var first, last time.Time
	for _, a := range apps.Items {
		if at := a.CreationTimestamp.Time; first.IsZero() || at.Before(first) {
			first = at
		}
	}
	if out.Last != nil {
		last = out.Last.CreationTimestamp.Time
	}
	loc, err := Zone(ctx, c)
	if err != nil {
		return out, err
	}
	switch who, err := makesRounds(ctx, c); {
	case err != nil:
		return out, err
	case every == RoundOff:
		out.Why = "The rounds are off."
	case last.IsZero() && first.IsZero():
		out.Why = "The first round comes the morning after the first app."
	case who != "":
		out.Why = who
	default:
		out.Next = NextRound(every, last, first, loc)
	}
	return out, nil
}

// makesRounds is why nobody makes a round now, or "".
func makesRounds(ctx context.Context, c client.Reader) (string, error) {
	// Somebody's own assistant may do the agents' work (E-893).
	if model, duty, err := WhoThinks(ctx, c); err != nil {
		return "", err
	} else if !model && duty == nil {
		return "No AI is connected yet, so nobody can make a round.", nil
	}
	var agents cellv1.AgentList
	if err := c.List(ctx, &agents); err != nil {
		return "", err
	}
	if !slices.ContainsFunc(agents.Items, func(a cellv1.Agent) bool { return !a.Spec.Paused && a.Spec.Takes(cellv1.TaskRound, "") }) {
		return "No agent makes rounds: Ops is paused, or rounds were taken from it.", nil
	}
	return "", nil
}

// RoundUnderWay tells whether a round still looks after things. One with its
// letter is done, also while the agent answers what somebody wrote back.
func RoundUnderWay(t *cellv1.Task) bool {
	return t.Status.Letter == nil && (t.Status.Phase == "" || t.Status.Phase == cellv1.RunPending || t.Status.Phase == cellv1.RunRunning)
}

// maxLetter bounds what a round reads of the last one's letter, in runes.
const maxLetter = 4000

// RoundInput is what a round starts from: the letter of the last one, what
// became of what it recommended and what people wrote back, so it neither
// repeats itself nor forgets.
func RoundInput(last *cellv1.Task) string {
	if last == nil || last.Status.Letter == nil {
		return "This is the first round in this cell."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The last round with a letter was on %s. It said, as things were then:\n\n%s\n",
		last.CreationTimestamp.UTC().Format(Stamp), quoteLines(startOf(letterText(last.Status.Letter), maxLetter)))
	switch said := last.Status.Said; {
	case last.IsPrivate():
		// This round's letter goes to every admin (E-943).
		b.WriteString("\nSomebody answered it, and what followed stays between them and the agent. listChanges and listTasks say what was done since.")
	case len(said) > 0:
		b.WriteString("\nWhat people wrote back:\n\n")
		for _, s := range said[max(0, len(said)-5):] {
			b.WriteString(quoteLines(startOf(s, 500)) + "\n\n")
		}
		if a := last.Status.Answer; a != nil && last.Status.FinishedAt != nil && last.Status.PastLetter() {
			b.WriteString("What the agent answered last:\n\n" + quoteLines(startOf(a.Summary, 500)))
		}
	}
	return strings.TrimSpace(b.String())
}

// letterText is a letter as the next round reads it. What it recommended
// comes before what it found: the end of a long one is cut off.
func letterText(l *cellv1.TaskLetter) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(l.Answer.Summary))
	for i, o := range l.Answer.Options {
		if i == 0 {
			b.WriteString("\n\nRecommended:")
		}
		fmt.Fprintf(&b, "\n%d. %s", i+1, o.Title)
		if o.Why != "" {
			b.WriteString(": " + o.Why)
		}
		if o.Change != "" {
			b.WriteString(" (change " + o.Change + ")")
		}
		if slices.Contains(l.Taken, int32(i+1)) { //nolint:gosec // at most four options
			b.WriteString(" (somebody said yes to this)")
		}
	}
	for i, f := range l.Answer.Findings {
		if i == 0 {
			b.WriteString("\n\nFound:")
		}
		fmt.Fprintf(&b, "\n- [%s] %s", f.Status, f.Claim)
	}
	return b.String()
}

// startOf is s, or how it begins when it has more than n runes.
func startOf(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func quoteLines(s string) string {
	return "> " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n> ")
}
