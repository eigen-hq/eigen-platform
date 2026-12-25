package cell

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/say"
)

// Failure is a failure as people read it in a condition's or a change's
// message, a Job's end or a task (E-519): what failed, why, the state it
// left, what to do, and the upstream's own text last.
type Failure struct {
	// What failed, with its subject: "The update of nextcloud".
	What string
	// Why, in plain words: "its certificate was not issued".
	Why string
	// The state it left: "The app is back on 15.0.11", "Nothing changed".
	State string
	// What to do: "Try again after 2026-12-07 15:25 UTC".
	Next string
	// Raw is the upstream's own text (Helm, cert-manager, a Go error),
	// kept for whoever debugs it.
	Raw string
}

// String is the message: "What: why. State. Next. Details: raw".
func (f Failure) String() string {
	head := f.What
	if f.Why != "" {
		head += ": " + f.Why
	}
	parts := []string{head, f.State, f.Next}
	if f.Raw != "" {
		parts = append(parts, "Details: "+f.Raw)
	}
	var b strings.Builder
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(p)
		if !strings.HasSuffix(p, ".") && !strings.HasSuffix(p, "?") && !strings.HasSuffix(p, "!") {
			b.WriteByte('.')
		}
	}
	return b.String()
}

// TimedOut is the failure of a step that reached its time limit: which
// step, after how long, what it waited for, the state it left and what to
// do. Every part is an argument, so none is left out.
func TimedOut(step string, after time.Duration, waitedFor, state, next string) Failure {
	return Failure{
		What:  fmt.Sprintf("%s stopped after %s", step, Took(after)),
		Why:   waitedFor,
		State: state,
		Next:  next,
	}
}

// Took says a duration as people do, in its two largest units: "5
// minutes", "1 minute 30 seconds", "7 days", never "5m0s".
func Took(d time.Duration) string {
	if d < time.Second {
		return "less than a second"
	}
	units := []struct {
		size time.Duration
		name string
	}{{24 * time.Hour, "day"}, {time.Hour, "hour"}, {time.Minute, "minute"}, {time.Second, "second"}}
	d = d.Round(time.Second)
	for i, u := range units {
		n := d / u.size
		if n == 0 {
			continue
		}
		out := Count(int(n), u.name)
		if i+1 < len(units) {
			if m := (d - n*u.size) / units[i+1].size; m > 0 {
				out += " " + Count(int(m), units[i+1].name)
			}
		}
		return out
	}
	return "less than a second"
}

// Count is n of a thing in words: "1 day", "3 days".
func Count(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// AndList joins names as people do: "a, b and c". A mark nobody sees tells
// the "and" in between from one in a name (say.Joined).
func AndList(names []string) string {
	mark := ""
	if slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, " and ") }) {
		mark = say.Joined
	}
	if len(names) < 2 {
		return strings.Join(names, "") + mark
	}
	return strings.Join(names[:len(names)-1], ", ") + " and" + mark + " " + names[len(names)-1]
}
