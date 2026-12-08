package cell

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Updates is the ConfigMap in SystemNamespace with the cell's update window
// (E-380): keys "start", the hour it opens (0 to 23), and "hours", how long
// it stays open (1 to 24), both in the cell's time zone; "timeZone", where
// the company is (an IANA name, E-416; empty until an admin's console sets
// it, and UTC until then); "sourceUpdates", whether a company app's update
// from the commits or releases it follows applies itself (apply) or waits
// for an admin (wait, the default; E-385). It ships without data, so an
// update keeps what an admin set; the API writes it, the operator reads it.
const Updates = "cell-updates"

// UpdateWindow is when the operator updates apps from the catalog.
type UpdateWindow struct {
	Start         int    `json:"start"`
	Hours         int    `json:"hours"`
	TimeZone      string `json:"timeZone"`
	SourceUpdates string `json:"sourceUpdates"`
}

// Whether updates from a followed source apply themselves (E-385).
const (
	SourceApply = "apply"
	SourceWait  = "wait"
)

// DefaultUpdateWindow is 01:00 to 05:00 in the cell's time zone.
var DefaultUpdateWindow = UpdateWindow{Start: 1, Hours: 4, SourceUpdates: SourceWait}

// Valid says what is wrong with w, "" for nothing.
func (w UpdateWindow) Valid() string {
	if w.Start < 0 || w.Start > 23 || w.Hours < 1 || w.Hours > 24 {
		return "start is an hour from 0 to 23, hours from 1 to 24"
	}
	if _, err := time.LoadLocation(w.TimeZone); err != nil || w.TimeZone == "Local" {
		return fmt.Sprintf("timeZone %q is no time zone; name one like Europe/Berlin or America/New_York", w.TimeZone)
	}
	if w.SourceUpdates != SourceApply && w.SourceUpdates != SourceWait {
		return "sourceUpdates is apply or wait"
	}
	return ""
}

// Location is the cell's time zone, UTC while nobody set it.
func (w UpdateWindow) Location() *time.Location {
	l, err := time.LoadLocation(w.TimeZone)
	if err != nil {
		return time.UTC // ReadUpdateWindow refuses a name it does not know
	}
	return l
}

// Open says whether the window is open at t.
func (w UpdateWindow) Open(t time.Time) bool {
	return (t.In(w.Location()).Hour()-w.Start+24)%24 < w.Hours
}

// Night is the day the window open at t opened on, in the cell's time zone
// (20061231): one try per app a night, also when the window spans midnight.
func (w UpdateWindow) Night(t time.Time) string {
	l := t.In(w.Location())
	if l.Hour() < w.Start {
		l = l.AddDate(0, 0, -1)
	}
	return l.Format("20060102")
}

// ReadUpdateWindow is the cell's update window, the default for what is not
// set.
func ReadUpdateWindow(ctx context.Context, c client.Reader) (UpdateWindow, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Updates}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return UpdateWindow{}, err
	}
	d := cm.Data
	w := DefaultUpdateWindow
	w.TimeZone, w.SourceUpdates = d["timeZone"], cmp.Or(d["sourceUpdates"], SourceWait)
	var err error
	if d["start"] != "" {
		w.Start, err = strconv.Atoi(d["start"])
		if err == nil {
			w.Hours, err = strconv.Atoi(d["hours"])
		}
	}
	if err != nil || w.Valid() != "" {
		return UpdateWindow{}, fmt.Errorf("ConfigMap %s: start %q, hours %q, timeZone %q, sourceUpdates %q: %s", Updates, d["start"], d["hours"], d["timeZone"], d["sourceUpdates"], w.Valid())
	}
	return w, nil
}

// NewerVersion says whether version a is newer than b, comparing their
// numbers in order ("15.0.12" > "15.0.9", "v2.10" > "v2.9"); versions whose
// letters differ ("1.2-rc1", "latest") are not compared: false.
func NewerVersion(a, b string) bool {
	na, la := versionParts(a)
	nb, lb := versionParts(b)
	if la != lb || len(na) == 0 || len(nb) == 0 {
		return false
	}
	for i := range max(len(na), len(nb)) {
		x, y := at(na, i), at(nb, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func versionParts(v string) (nums []int, letters string) {
	isDigit := func(r rune) bool { return unicode.IsDigit(r) }
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return !isDigit(r) }) {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, ""
		}
		nums = append(nums, n)
	}
	return nums, strings.Map(func(r rune) rune {
		if isDigit(r) || r == '.' {
			return -1
		}
		return r
	}, v)
}

func at(s []int, i int) int {
	if i < len(s) {
		return s[i]
	}
	return 0
}
