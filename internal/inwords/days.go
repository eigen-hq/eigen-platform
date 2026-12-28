package inwords

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// written are the dates in a text: 2026-12-29, alone or with a time and a
// zone behind it, and 29.12.2026 or 29.12.
var written = regexp.MustCompile(`\b(\d{4})-(\d\d)-(\d\d)(?:[T ](\d\d:\d\d)(?::\d\d(?:\.\d+)?)?(Z|[+-]\d\d:?\d\d)?)?|\b(\d\d?)\.(\d\d?)\.(\d{4})?`)

const (
	// daysBack and daysOn are how far around today a date's day is said,
	// maxDays how many of them, those next to today first. The week from
	// today is always among them: an empty calendar names no day, and the
	// answer to "are we free on Thursday?" does.
	daysBack, daysOn, maxDays, week = 7, 60, 16, 8
)

// Days says for a model which day of the week the dates in text are, seen
// from now in loc, and how far the clock there is from the times in UTC. A
// model works out neither: it took a Tuesday for a Wednesday and promised the
// wrong day (E-1612). What was asked for counts as text too: it names the day
// where the answer is empty. "" where text names no day near now.
func Days(text string, now time.Time, loc *time.Location) string {
	now = now.In(loc)
	today := day(now)
	found := map[time.Time]bool{}
	apart := map[int]time.Time{}
	for _, at := range written.FindAllStringSubmatchIndex(text, -1) {
		part := func(i int) string {
			if at[2*i] < 0 {
				return ""
			}
			return text[at[2*i]:at[2*i+1]]
		}
		// Longer numbers, versions and addresses are no dates.
		if next := text[at[1]:]; next != "" && next[0] >= '0' && next[0] <= '9' || at[0] > 0 && text[at[0]-1] == '.' {
			continue
		}
		var d time.Time
		switch {
		case part(1) == "":
			d = near(number(part(8)), number(part(7)), number(part(6)), today)
		case part(5) != "":
			t, err := time.Parse("2006-01-02T15:04Z07:00", fmt.Sprintf("%s-%s-%sT%s%s", part(1), part(2), part(3), part(4), zoned(part(5))))
			if err != nil {
				continue
			}
			l := t.In(loc)
			d = day(l)
			if _, off := l.Zone(); off != 0 && (part(5) == "Z" || strings.Trim(part(5), "+-0:") == "") && t.Sub(now).Abs() < 60*24*time.Hour {
				if was, ok := apart[off]; !ok || t.Sub(now).Abs() < was.Sub(now).Abs() {
					apart[off] = t
				}
			}
		default:
			d = date(number(part(1)), number(part(2)), number(part(3)))
		}
		if n := away(d, today); !d.IsZero() && n >= -daysBack && n <= daysOn {
			found[d] = true
		}
	}
	if len(found) == 0 && len(apart) == 0 {
		return ""
	}
	for i := range week {
		found[today.AddDate(0, 0, i)] = true
	}
	days := slices.SortedFunc(maps.Keys(found), func(a, b time.Time) int {
		return cmp.Or(cmp.Compare(abs(away(a, today)), abs(away(b, today))), a.Compare(b))
	})
	days = days[:min(len(days), maxDays)]
	slices.SortFunc(days, time.Time.Compare)
	out := []string{}
	for _, d := range days {
		s := d.Format("2006-01-02 Monday")
		if name := map[int]string{-1: "yesterday", 0: "today", 1: "tomorrow"}[away(d, today)]; name != "" {
			s += ", " + name
		}
		out = append(out, s)
	}
	says := "[Days: " + strings.Join(out, "; ") + "."
	for _, off := range slices.Sorted(maps.Keys(apart)) {
		t := apart[off]
		says += fmt.Sprintf(" Times in UTC are not the clock here: %s UTC is %s.", t.UTC().Format("2006-01-02 15:04"), t.In(loc).Format("2006-01-02 15:04"))
	}
	return says + "]"
}

// day is the day t is on by its own clock, as midnight in UTC.
func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// date is that day, or zero where the calendar has none.
func date(y, m, d int) time.Time {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d || int(t.Month()) != m {
		return time.Time{}
	}
	return t
}

// near is day d of month m in year y, or without one in the year that brings
// it closest to today.
func near(y, m, d int, today time.Time) time.Time {
	if y != 0 {
		return date(y, m, d)
	}
	best := time.Time{}
	for y := today.Year() - 1; y <= today.Year()+1; y++ {
		if t := date(y, m, d); !t.IsZero() && (best.IsZero() || abs(away(t, today)) < abs(away(best, today))) {
			best = t
		}
	}
	return best
}

func away(d, today time.Time) int { return int(math.Round(d.Sub(today).Hours() / 24)) }

func abs(n int) int { return max(n, -n) }

func number(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// zoned is an offset with its colon.
func zoned(s string) string {
	if len(s) == 5 {
		return s[:3] + ":" + s[3:]
	}
	return s
}
