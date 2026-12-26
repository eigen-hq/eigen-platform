package inwords

import (
	"testing"
	"time"
)

// Stamps turn into the company's time where people read them, UTC beside
// them; UTC stays as it is (E-426).
func TestLocalTimes(t *testing.T) {
	zone := func(name string) *time.Location {
		l, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	text := "expires 2026-12-10 14:00 UTC, in 2 days; backed up 2026-12-08 01:30 UTC"
	for _, c := range []struct {
		loc  *time.Location
		want string
	}{
		{time.UTC, text},
		{zone("Etc/UTC"), text},
		{zone("America/New_York"), "expires 2026-12-10 09:00 EST (14:00 UTC), in 2 days; backed up 2026-12-07 20:30 EST (2026-12-08 01:30 UTC)"},
		{zone("Asia/Kolkata"), "expires 2026-12-10 19:30 IST (14:00 UTC), in 2 days; backed up 2026-12-08 07:00 IST (01:30 UTC)"},
	} {
		if got := LocalTimes(text, c.loc); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.loc, got, c.want)
		}
	}
	if got := LocalTimes("killed at 2026-12-08T15:04:00Z", zone("Europe/Berlin")); got != "killed at 2026-12-08T15:04:00Z" {
		t.Errorf("RFC 3339 is data, not a stamp: %s", got)
	}
}
