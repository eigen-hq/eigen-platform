package s3

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Rule is a rule of a bucket that takes its objects away by itself (S3's
// lifecycle configuration).
type Rule struct {
	// Days after an object was written, or On a day, for all of them.
	Days int
	On   time.Time
	// Frozen: moved to an archive that has to be asked for an object first,
	// not deleted.
	Frozen bool
}

// Takes returns the rule that takes away objects of bucket under prefix, the
// soonest one; nil when there is none. Rules for objects with a tag are left
// out: what the cell writes has none. An error also comes from a store that
// knows no rules, or a key that may not read them.
func (c *Client) Takes(ctx context.Context, bucket, prefix string) (*Rule, error) {
	type filter struct {
		Prefix string     `xml:"Prefix"`
		Tags   []struct{} `xml:"Tag"`
	}
	type when struct {
		Days  int    `xml:"Days"`
		Date  string `xml:"Date"`
		Class string `xml:"StorageClass"`
	}
	var conf struct {
		Rules []struct {
			Status string `xml:"Status"`
			Prefix string `xml:"Prefix"`
			Filter struct {
				filter
				And filter `xml:"And"`
			} `xml:"Filter"`
			Expiration  when   `xml:"Expiration"`
			Transitions []when `xml:"Transition"`
		} `xml:"Rule"`
	}
	if err := c.call(ctx, http.MethodGet, bucket, "", url.Values{"lifecycle": {""}}, nil, nil, &conf); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var first *Rule
	add := func(w when, frozen bool) error {
		r := &Rule{Days: w.Days, Frozen: frozen}
		if w.Date != "" {
			at, err := time.Parse(time.RFC3339, w.Date)
			if err != nil {
				return fmt.Errorf("a rule's date: %w", err)
			}
			r.On = at.UTC()
		}
		// Neither: only what is left of objects deleted before.
		if r.Days == 0 && r.On.IsZero() && !frozen {
			return nil
		}
		if first == nil || first.Frozen && !frozen || first.Frozen == frozen && r.Days < first.Days {
			first = r
		}
		return nil
	}
	for _, r := range conf.Rules {
		under := r.Prefix + r.Filter.Prefix + r.Filter.And.Prefix
		if r.Status != "Enabled" || len(r.Filter.Tags)+len(r.Filter.And.Tags) > 0 ||
			!strings.HasPrefix(prefix, under) && !strings.HasPrefix(under, prefix) {
			continue
		}
		if err := add(r.Expiration, false); err != nil {
			return nil, err
		}
		for _, t := range r.Transitions {
			// Amazon's two archives that answer only hours after one asks. Every
			// other class answers at once.
			if t.Class == "GLACIER" || t.Class == "DEEP_ARCHIVE" {
				if err := add(t, true); err != nil {
					return nil, err
				}
			}
		}
	}
	return first, nil
}

// String says what the rule does, after "the bucket".
func (r *Rule) String() string {
	does := "deletes every file"
	if r.Frozen {
		does = "moves every file to a slow archive"
	}
	switch {
	case !r.On.IsZero():
		return does + " on " + r.On.Format("2006-01-02")
	case r.Days == 0:
		return does + " at once"
	case r.Days == 1:
		return does + " a day after it was written"
	}
	return fmt.Sprintf("%s %d days after it was written", does, r.Days)
}
