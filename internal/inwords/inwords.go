// Package inwords says values as people say them: times by their clock, sizes in
// GB. It needs nothing else of the platform, so every part can use it.
package inwords

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Stamp is a moment in a text of the backend (cell.Stamp).
const Stamp = "2006-01-02 15:04 UTC"

var stamps = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC\b`)

// LocalTimes writes each Stamp in text in loc with UTC beside it, for the
// people who read it in a mail or a warning channel (E-426): "2026-12-08
// 10:04 EST (15:04 UTC)", with the UTC date when it is another day. In UTC
// the text stays as it is.
func LocalTimes(text string, loc *time.Location) string {
	return stamps.ReplaceAllStringFunc(text, func(s string) string {
		t, err := time.Parse(Stamp, s)
		if err != nil {
			return s
		}
		l := t.In(loc)
		if name, off := l.Zone(); off == 0 && name == "UTC" {
			return s
		}
		utc := t.Format("15:04")
		if l.Format(time.DateOnly) != t.Format(time.DateOnly) {
			utc = t.Format("2006-01-02 15:04")
		}
		return l.Format("2006-01-02 15:04 MST") + " (" + utc + " UTC)"
	})
}

// Size is a number of bytes as people say it and cell.ParseSize reads it: "240
// GB", "1.4 GB", "512 MB".
func Size(b int64) string {
	n, sign := b, ""
	if n < 0 {
		n, sign = -n, "-"
	}
	switch {
	case n >= 1<<30:
		return sign + strings.TrimSuffix(strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64), ".0") + " GB"
	case n >= 1<<20:
		return fmt.Sprintf("%s%.0f MB", sign, float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%s%.0f KB", sign, float64(n)/(1<<10))
	}
	return fmt.Sprintf("%s%d bytes", sign, n)
}
