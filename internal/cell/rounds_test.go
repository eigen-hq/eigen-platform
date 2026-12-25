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
	// Somebody said yes to one thing and turned down the other: the letter is
	// what the next round starts from, not what the agent said to that (E-1039).
	letter := cellv1.TaskAnswer{Summary: "All runs.", Findings: []cellv1.TaskFinding{{Claim: "The disk fills.", Status: "confirmed"}},
		Options: []cellv1.TaskOption{{Title: "Lock Ben's account", Why: "He left."}, {Title: "Pause the old wiki"}, {Title: "Restart the CRM", Change: "crm-1"}}}
	at := metav1.NewTime(time.Date(2026, 12, 21, 5, 0, 0, 0, time.UTC))
	last := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: at},
		Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, FinishedAt: &at, Letter: &cellv1.TaskLetter{Run: 1, At: at, Answer: letter, Taken: []int32{1}},
			Runs: []cellv1.TaskRun{{Number: 1}}, Answer: &cellv1.TaskAnswer{Summary: "Ben's account is locked."}, Said: []string{"Keep the wiki, we still need it."}}}
	got := RoundInput(last)
	for _, want := range []string{"2026-12-21 05:00 UTC", "> All runs.\n> \n> Recommended:\n> 1. Lock Ben's account: He left. (somebody said yes to this)\n> 2. Pause the old wiki\n> 3. Restart the CRM (change crm-1)\n> \n> Found:\n> - [confirmed] The disk fills.",
		"> Keep the wiki, we still need it.", "> Ben's account is locked."} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	last.Status.Private = true
	if got := RoundInput(last); !strings.Contains(got, "Pause the old wiki") || strings.Contains(got, "need it") || strings.Contains(got, "is locked") {
		t.Errorf("answered in private: %q", got)
	}
	last.Status.Letter.Answer.Findings[0].Claim = strings.Repeat("ä", 3*maxLetter)
	if got := RoundInput(last); len([]rune(got)) > maxLetter+500 || !strings.Contains(got, "Restart the CRM") {
		t.Errorf("a long letter: %d characters", len([]rune(got)))
	}
	if RoundUnderWay(last) || !RoundUnderWay(&cellv1.Task{Status: cellv1.TaskStatus{Phase: cellv1.RunRunning}}) {
		t.Error("a round with its letter still looks after things")
	}
}
