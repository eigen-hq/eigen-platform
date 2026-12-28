package inwords

import (
	"strings"
	"testing"
	"time"
)

func TestDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 23, 30, 0, 0, time.UTC) // Tuesday already in Berlin
	const week = "2026-12-29 Tuesday, today; 2026-12-30 Wednesday, tomorrow; 2026-12-31 Thursday; 2027-01-01 Friday; 2027-01-02 Saturday; 2027-01-03 Sunday; 2027-01-04 Monday; 2027-01-05 Tuesday"
	for text, want := range map[string]string{
		`{"start":"2026-12-29","end":"2026-12-30T10:00"}`:    "[Days: " + week + ".]",
		"Bitte bis 28.12. liefern, Termin am 14.1.2027 oder": "[Days: 2026-12-28 Monday, yesterday; " + week + "; 2027-01-14 Thursday.]",
		// By the clock of the person, over midnight and over the new year.
		"at 2026-12-28T23:16:00Z":          "[Days: " + week + ". Times in UTC are not the clock here: 2026-12-28 23:16 UTC is 2026-12-29 00:16.]",
		"at 2026-12-31T23:30:00.123+00:00": "[Days: " + week + ". Times in UTC are not the clock here: 2026-12-31 23:30 UTC is 2027-01-01 00:30.]",
		"at 2026-12-31T15:00+01:00":        "[Days: " + week + ".]",
		// No dates, or none that somebody plans with.
		"10.12.0.1, version 1.12.3, 2026-02-31, 31.2., 2019-05-01, 12345-12-29": "",
		"nothing": "",
	} {
		if got := Days(text, now, berlin); got != want {
			t.Errorf("%s:\n%s, want\n%s", text, got, want)
		}
	}
	// Whatever day it is asked on, over a year with both changes of the clock.
	for i := range 365 {
		at := now.AddDate(0, 0, i)
		here := at.In(berlin)
		for n, name := range []string{", today", ", tomorrow", "", "", "", ""} {
			d := time.Date(here.Year(), here.Month(), here.Day()+n, 12, 0, 0, 0, berlin)
			if got := Days(d.Format("2.1."), at, berlin); !strings.Contains(got, d.Format("2006-01-02 Monday")+name) {
				t.Fatalf("on %s, %s: %s", here, d, got)
			}
		}
	}
	// Many stay short: the next ones.
	all := ""
	for i := range 90 {
		all += now.AddDate(0, 0, i).Format("2006-01-02 ")
	}
	if got := Days(all, now, berlin); strings.Count(got, "day")-2 != maxDays || !strings.Contains(got, "today") {
		t.Errorf("many: %s", got)
	}
	if got := Days("2026-12-29T10:00Z", now, time.UTC); strings.Contains(got, "clock") {
		t.Errorf("in UTC: %s", got)
	}
}
