package cell

import (
	"context"
	"regexp"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Stamp is the one form in which text the backend writes names a moment
// (E-424): UTC, to the minute. Where people read the text, LocalTimes and
// the console turn it into their time.
const Stamp = "2006-01-02 15:04 UTC"

// Zone is the cell's time zone, where the company is (E-416); UTC while
// nobody set one.
func Zone(ctx context.Context, c client.Reader) (*time.Location, error) {
	w, err := ReadUpdateWindow(ctx, c)
	if err != nil {
		return nil, err
	}
	return w.Location(), nil
}

var stamps = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC\b`)

// LocalTimes writes each Stamp in text in loc with UTC beside it, for the
// people who read it in a mail or a warning channel (E-424): "2026-12-08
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
