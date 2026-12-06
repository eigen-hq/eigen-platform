package cell

import (
	"testing"
	"time"
)

func TestUpdateWindow(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 6, h, 30, 0, 0, time.UTC) }
	w := UpdateWindow{Start: 22, Hours: 4}
	for h, want := range map[int]bool{21: false, 22: true, 23: true, 0: true, 1: true, 2: false} {
		if w.Open(at(h)) != want {
			t.Errorf("%02d:30 in %+v: want %v", h, w, want)
		}
	}
	if !(UpdateWindow{Start: 5, Hours: 24}).Open(at(4)) || (UpdateWindow{Start: 0, Hours: 0}).Valid() == "" {
		t.Error("a whole day is always open; a window of no hours is not one")
	}
}

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"15.0.12", "15.0.9", true}, {"15.0.9", "15.0.12", false}, {"26.11.3", "26.11.1", true},
		{"v2.10", "v2.9", true}, {"2.8.0", "2.8", false}, {"2.8.1", "2.8", true},
		{"1.2", "1.2-rc1", false}, {"latest", "1.0", false}, {"1.0", "1.0", false},
	} {
		if got := NewerVersion(c.a, c.b); got != c.want {
			t.Errorf("NewerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
