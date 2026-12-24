package cell

import (
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestNextRound(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time {
		if s == "" {
			return time.Time{}
		}
		v, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ name, every, last, first, want string }{
		{"off", RoundOff, "2026-12-21 06:00", "2026-12-01 09:00", ""},
		{"no app yet", RoundWeek, "", "", ""},
		// The first is the morning after the first app, whatever the rhythm.
		{"first app in the morning", RoundMonth, "", "2026-12-22 09:00", "2026-12-23 06:00"},
		{"first app at night", RoundWeek, "", "2026-12-22 23:00", "2026-12-24 06:00"},
		{"every morning", RoundDay, "2026-12-22 06:01", "2026-12-01 09:00", "2026-12-23 06:00"},
		{"every Monday", RoundWeek, "2026-12-21 06:03", "2026-12-01 09:00", "2026-12-28 06:00"},
		{"asked for on a Sunday evening", RoundWeek, "2026-12-27 20:00", "2026-12-01 09:00", "2027-01-04 06:00"},
		{"the first of the month", RoundMonth, "2026-12-01 06:02", "2026-11-01 09:00", "2027-01-01 06:00"},
		// Six o'clock stays six o'clock when the clocks change.
		{"over the change of the clocks", RoundWeek, "2027-03-22 06:00", "2026-12-01 09:00", "2027-03-29 06:00"},
	} {
		if got := NextRound(c.every, at(c.last), at(c.first), berlin); !got.Equal(at(c.want)) {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestRoundInput(t *testing.T) {
	if got := RoundInput(nil); !strings.Contains(got, "first round") {
		t.Errorf("without a letter: %q", got)
	}
	last := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(time.Date(2026, 12, 21, 5, 0, 0, 0, time.UTC))},
		Status: cellv1.TaskStatus{Result: "All is well.\n\nOptions:\n1. Pause the old wiki", Said: []string{"No, we still need it."}}}
	got := RoundInput(last)
	for _, want := range []string{"2026-12-21 05:00 UTC", "> All is well.\n> \n> Options:", "> No, we still need it."} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	last.Status.Private = true
	if got := RoundInput(last); strings.Contains(got, "wiki") || strings.Contains(got, "need it") || !strings.Contains(got, "2026-12-21") {
		t.Errorf("a letter that became private: %q", got)
	}
	last.Status.Private = false
	last.Status.Result = strings.Repeat("ä", 3*maxLetter)
	if n := len([]rune(RoundInput(last))); n > maxLetter+500 {
		t.Errorf("a long letter: %d characters", n)
	}
}
