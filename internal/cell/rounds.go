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
	// that ended with a letter.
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
		if t.Status.Phase == cellv1.RunSucceeded && t.Status.Answer != nil && newest(t, out.Letter) {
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

// maxLetter bounds what a round reads of the last one's letter, in runes.
const maxLetter = 4000

// RoundInput is what a round starts from: the letter of the last one and
// what people wrote back, so it neither repeats itself nor forgets.
func RoundInput(letter *cellv1.Task) string {
	if letter == nil {
		return "This is the first round in this cell."
	}
	at := letter.CreationTimestamp.UTC().Format(Stamp)
	if letter.IsPrivate() {
		// This round's letter goes to every admin (E-943).
		return fmt.Sprintf("The last round with a letter was on %s. Somebody answered it, and what followed stays between them and the agent. listChanges and listTasks say what was done since.", at)
	}
	text := []rune(letter.Status.Result)
	if len(text) > maxLetter {
		text = append(text[:maxLetter], '…')
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The last round with a letter was on %s. It said, as things were then:\n\n%s\n", at, quoteLines(string(text)))
	if n := len(letter.Status.Said); n > 0 {
		b.WriteString("\nWhat people wrote back:\n\n")
		for _, s := range letter.Status.Said[max(0, n-5):] {
			said := []rune(s)
			if len(said) > 500 {
				said = append(said[:500], '…')
			}
			b.WriteString(quoteLines(string(said)) + "\n\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func quoteLines(s string) string {
	return "> " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n> ")
}
