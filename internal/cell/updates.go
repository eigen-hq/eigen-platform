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
// (E-380): keys "start", the hour it opens (UTC, 0 to 23), and "hours", how
// long it stays open (1 to 24); "sourceUpdates", whether a company app's
// update from the commits or releases it follows applies itself (apply) or
// waits for an admin (wait, the default; E-385). It ships without data, so
// an update keeps what an admin set; the API writes it, the operator reads
// it.
const Updates = "cell-updates"

// UpdateWindow is when the operator updates apps from the catalog.
type UpdateWindow struct {
	Start         int    `json:"start"`
	Hours         int    `json:"hours"`
	SourceUpdates string `json:"sourceUpdates"`
}

// Whether updates from a followed source apply themselves (E-385).
const (
	SourceApply = "apply"
	SourceWait  = "wait"
)

// DefaultUpdateWindow is 01:00 to 05:00 UTC: night in Europe.
var DefaultUpdateWindow = UpdateWindow{Start: 1, Hours: 4, SourceUpdates: SourceWait}

// Valid says what is wrong with w, "" for nothing.
func (w UpdateWindow) Valid() string {
	if w.Start < 0 || w.Start > 23 || w.Hours < 1 || w.Hours > 24 {
		return "start is an hour from 0 to 23, hours from 1 to 24"
	}
	if w.SourceUpdates != SourceApply && w.SourceUpdates != SourceWait {
		return "sourceUpdates is apply or wait"
	}
	return ""
}

// Open says whether the window is open at t.
func (w UpdateWindow) Open(t time.Time) bool {
	return (t.UTC().Hour()-w.Start+24)%24 < w.Hours
}

// ReadUpdateWindow is the cell's update window, the default when none is set.
func ReadUpdateWindow(ctx context.Context, c client.Reader) (UpdateWindow, error) {
	var cm corev1.ConfigMap
	err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Updates}, &cm)
	if apierrors.IsNotFound(err) || err == nil && cm.Data["start"] == "" {
		w := DefaultUpdateWindow
		if err == nil {
			w.SourceUpdates = cmp.Or(cm.Data["sourceUpdates"], SourceWait)
		}
		return w, nil
	}
	if err != nil {
		return UpdateWindow{}, err
	}
	w := UpdateWindow{SourceUpdates: cmp.Or(cm.Data["sourceUpdates"], SourceWait)}
	w.Start, err = strconv.Atoi(cm.Data["start"])
	if err == nil {
		w.Hours, err = strconv.Atoi(cm.Data["hours"])
	}
	if err != nil || w.Valid() != "" {
		return UpdateWindow{}, fmt.Errorf("ConfigMap %s: start %q, hours %q, sourceUpdates %q: %s", Updates, cm.Data["start"], cm.Data["hours"], cm.Data["sourceUpdates"], w.Valid())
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
