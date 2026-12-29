package feasts

import (
	"strings"
	"testing"
	"time"
)

// The days are those people celebrated or will, whatever calendar they go by.
func TestDays(t *testing.T) {
	for day, want := range map[string]string{
		"2026-12-31": "", "2027-01-01": "new-year", "2027-01-07": "christmas-orthodox", "2027-02-06": "lunar-new-year carnival", "2026-02-17": "lunar-new-year carnival",
		"2026-03-04": "holi", "2027-03-22": "holi easter nowruz", "2027-03-28": "easter", "2026-04-05": "easter easter-orthodox", "2026-04-12": "easter-orthodox", "2027-05-02": "easter-orthodox", "2026-04-14": "songkran",
		"2026-03-20": "nowruz eid-al-fitr", "2027-05-16": "eid-al-adha", "2026-06-19": "midsummer", "2026-09-12": "rosh-hashanah", "2026-09-25": "mid-autumn", "2027-10-29": "diwali halloween",
		"2026-11-08": "diwali", "2026-11-26": "thanksgiving", "2026-11-02": "day-of-the-dead", "2026-12-12": "hanukkah christmas", "2028-01-01": "new-year hanukkah", "2026-12-24": "christmas", "2026-07-20": "",
	} {
		at, _ := time.Parse(time.DateOnly, day)
		var got []string
		for _, f := range All {
			if f.On(at) {
				got = append(got, f.Name)
			}
		}
		for _, w := range strings.Fields(want) {
			if f, ok := Named(w); !ok || !f.On(at) {
				t.Errorf("%s: %s is not on, only %v", day, w, got)
			}
		}
		if len(got) != len(strings.Fields(want)) {
			t.Errorf("%s: %v, want %q", day, got, want)
		}
	}
	// Whoever reads this in the last year of the list writes it on.
	for name, days := range moving {
		if last := days[len(days)-1]; last.Before(time.Now().AddDate(1, 0, 0)) {
			t.Errorf("dates.txt ends for %s on %s", name, last.Format(time.DateOnly))
		}
	}
}

// Each country begins with what is known there.
func TestWhere(t *testing.T) {
	for zone, want := range map[string]string{
		"Europe/Berlin": "new-year carnival easter halloween christmas", "UTC": "new-year carnival easter halloween christmas",
		"Asia/Calcutta": "new-year holi eid-al-fitr eid-al-adha diwali christmas", "Europe/Istanbul": "new-year eid-al-fitr eid-al-adha",
		"Asia/Jerusalem": "new-year rosh-hashanah hanukkah", "Asia/Shanghai": "new-year lunar-new-year mid-autumn", "Europe/Athens": "new-year easter-orthodox christmas",
		"America/New_York": "new-year easter halloween thanksgiving christmas", "Asia/Tehran": "new-year nowruz eid-al-fitr eid-al-adha", "Europe/Stockholm": "new-year easter midsummer christmas",
	} {
		var got []string
		for _, f := range All {
			if f.In(zone) {
				got = append(got, f.Name)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %q", zone, got, want)
		}
	}
}
