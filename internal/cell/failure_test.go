package cell

import (
	"testing"
	"time"
)

func TestTook(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                                     "less than a second",
		time.Second:                           "1 second",
		5 * time.Minute:                       "5 minutes",
		90 * time.Second:                      "1 minute 30 seconds",
		90 * time.Minute:                      "1 hour 30 minutes",
		time.Hour + 5*time.Second:             "1 hour",
		168 * time.Hour:                       "7 days",
		26*time.Hour + 59*time.Minute:         "1 day 2 hours",
		10*time.Minute + 400*time.Millisecond: "10 minutes",
	} {
		if got := Took(d); got != want {
			t.Errorf("Took(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestFailure(t *testing.T) {
	got := TimedOut("The update of nextcloud", 5*time.Minute, "its certificate was not issued", "The app is back on 15.0.11", "Try again after 2026-12-07 15:25 UTC").String()
	want := "The update of nextcloud stopped after 5 minutes: its certificate was not issued. The app is back on 15.0.11. Try again after 2026-12-07 15:25 UTC."
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	got = Failure{What: "The backup before the change did not run", Why: "the database copy failed", State: "Nothing changed.", Raw: "exit status 1"}.String()
	want = "The backup before the change did not run: the database copy failed. Nothing changed. Details: exit status 1."
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
