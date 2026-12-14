package cell

import (
	"testing"
	"time"
)

// Quiet hours run over midnight or within a day, in the cell's zone; the
// same hour twice means none (E-554).
func TestQuiet(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := func(h int) time.Time { return time.Date(2026, 12, 14, h, 30, 0, 0, berlin).UTC() }
	for _, c := range []struct {
		from, until, hour int
		want              bool
	}{
		{18, 8, 17, false}, {18, 8, 18, true}, {18, 8, 23, true}, {18, 8, 0, true}, {18, 8, 7, true}, {18, 8, 8, false},
		{12, 14, 11, false}, {12, 14, 13, true}, {12, 14, 14, false},
		{9, 9, 9, false}, {9, 9, 3, false},
	} {
		p := Preferences{QuietFrom: c.from, QuietUntil: c.until}
		if got := p.Quiet(at(c.hour), berlin); got != c.want {
			t.Errorf("%d to %d at %d: %v", c.from, c.until, c.hour, got)
		}
	}
	if DefaultPreferences.Check() != nil {
		t.Error("the defaults do not pass")
	}
	for _, p := range []Preferences{{Length: "tiny", Words: "plain"}, {Length: "short", Words: "fancy"}, {Length: "long", Words: "technical", QuietFrom: 24}} {
		if p.Check() == nil {
			t.Errorf("%+v passed", p)
		}
	}
}
