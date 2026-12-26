package say

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// grammar is what a language does with values the code makes: lists,
// durations and moments.
type grammar struct {
	and, or string
	// more says how many there are besides those named.
	more string
	// lasts says a duration after what stands before it, if it is one.
	lasts func(value, before string) (string, bool)
	// day says a date, if it is one.
	day func(value string) (string, bool)
	// switched is "on" and "off" behind what was switched.
	switched map[string]string
}

var german = grammar{and: "und", or: "oder", more: " und %s weitere", lasts: germanDuration, day: germanDay, switched: map[string]string{"on": "an", "off": "aus"}}

var (
	oneDuration = `(\d+) (second|minute|hour|day|week|month|year)s?`
	durations   = regexp.MustCompile(`^` + oneDuration + `(?: ` + oneDuration + `)?$`)
	// After these German has the dative: "in 3 Tagen".
	dative = regexp.MustCompile(`(?i)(^|[ (])(ab|aus|bei|binnen|in|mit|nach|seit|von|vor|zu)( (den|etwa|fast|gut|höchstens|knapp|mehr als|mindestens|rund|spätestens|über|ungefähr|weniger als))? $`)
)

var germanUnits = map[string][3]string{
	"second": {"Sekunde", "Sekunden", "Sekunden"},
	"minute": {"Minute", "Minuten", "Minuten"},
	"hour":   {"Stunde", "Stunden", "Stunden"},
	"day":    {"Tag", "Tage", "Tagen"},
	"week":   {"Woche", "Wochen", "Wochen"},
	"month":  {"Monat", "Monate", "Monaten"},
	"year":   {"Jahr", "Jahre", "Jahren"},
}

func germanDuration(value, before string) (string, bool) {
	after := dative.MatchString(before)
	if value == "less than a second" {
		if after {
			return "weniger als einer Sekunde", true
		}
		return "weniger als eine Sekunde", true
	}
	m := durations.FindStringSubmatch(value)
	if m == nil {
		return "", false
	}
	one := func(n, unit string) string {
		forms := germanUnits[unit]
		switch {
		case n == "1":
			return n + " " + forms[0]
		case after:
			return n + " " + forms[2]
		}
		return n + " " + forms[1]
	}
	out := one(m[1], m[2])
	if m[3] != "" {
		out += " und " + one(m[3], m[4])
	}
	return out, true
}

var germanDays = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}

// germanDay is "Montag, 2. Januar 2026" for "Monday, 2 January 2026", in the
// forms the code writes a date.
func germanDay(value string) (string, bool) {
	if len(value) > 32 || !strings.ContainsAny(value, "0123456789") {
		return "", false
	}
	for _, form := range []string{"Monday, 2 January 2006", "Monday, 2 January", "2 January 2006", "2 January", "January 2"} {
		d, err := time.Parse(form, value)
		if err != nil {
			continue
		}
		out := fmt.Sprintf("%d. %s", d.Day(), germanMonths[d.Month()-1])
		if strings.Contains(form, "2006") {
			out += fmt.Sprintf(" %d", d.Year())
		}
		if name, _, ok := strings.Cut(value, ", "); ok {
			for i, n := range germanDays {
				if time.Weekday(i).String() == name {
					out = n + ", " + out
				}
			}
		}
		return out, true
	}
	return "", false
}

var stamps = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC\b`)

// stamp is cell.Stamp, the form in which text names a moment (E-426).
const stamp = "2006-01-02 15:04 UTC"

var germanMonths = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// Times writes the moments a text names as people of a language do, in their
// zone: "8. Dezember 2026, 16:04 Uhr". English is for inwords.LocalTimes.
func Times(lang, text string, zone *time.Location) string {
	if lang != "de" {
		return text
	}
	return stamps.ReplaceAllStringFunc(text, func(s string) string {
		t, err := time.Parse(stamp, s)
		if err != nil {
			return s
		}
		t = t.In(zone)
		out := Day(lang, t) + ", " + t.Format("15:04") + " Uhr"
		if name, off := t.Zone(); off == 0 && name == "UTC" {
			out += " (UTC)"
		}
		return out
	})
}

// Day writes a date as people of a language do: "8. Dezember 2026".
func Day(lang string, t time.Time) string {
	if lang != "de" {
		return t.Format("2 January 2006")
	}
	return strings.TrimSpace(t.Format("2. ") + germanMonths[t.Month()-1] + t.Format(" 2006"))
}
