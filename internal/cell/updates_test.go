package cell

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

func TestUpdateWindow(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 6, h, 30, 0, 0, time.UTC) }
	w := UpdateWindow{Start: 22, Hours: 4}
	for h, want := range map[int]bool{21: false, 22: true, 23: true, 0: true, 1: true, 2: false} {
		if w.Open(at(h)) != want {
			t.Errorf("%02d:30 in %+v: want %v", h, w, want)
		}
	}
	if !(UpdateWindow{Start: 5, Hours: 24}).Open(at(4)) || (UpdateWindow{Start: 0, Hours: 0}).Valid() == "" {
		t.Error("a whole day is always open; a window of no hours is not one")
	}
}

// The window is local where the company is, through daylight saving, and
// one night keeps its name across midnight UTC (E-416).
func TestUpdateWindowZone(t *testing.T) {
	utc := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		zone  string
		start int
		at    string // UTC
		open  bool
		night string
	}{
		{"America/New_York", 1, "2026-12-08 05:30", false, ""}, // 00:30 EST
		{"America/New_York", 1, "2026-12-08 06:30", true, "20261208"},
		{"America/New_York", 1, "2026-12-08 09:59", true, "20261208"},
		{"America/New_York", 1, "2026-12-08 10:00", false, ""},
		{"Australia/Sydney", 1, "2026-12-07 14:30", true, "20261208"}, // 01:30 AEDT the next day
		{"Australia/Sydney", 1, "2026-12-07 01:30", false, ""},        // noon there
		{"Europe/Berlin", 1, "2026-03-29 02:30", true, "20260329"},    // 04:30 CEST, the clocks went forward at 02:00
		{"Europe/Berlin", 1, "2026-03-29 03:00", false, ""},           // 05:00 CEST
		{"Europe/Berlin", 1, "2026-07-01 23:30", true, "20260702"},    // 01:30 CEST, still 1 July in UTC
		{"Europe/Berlin", 1, "2026-07-02 02:30", true, "20260702"},
		{"Europe/Berlin", 22, "2026-12-06 23:30", true, "20261206"}, // 00:30 CET: the window opened the day before
		{"", 1, "2026-12-08 01:30", true, "20261208"},               // nobody set it: UTC
	} {
		w := UpdateWindow{Start: c.start, Hours: 4, TimeZone: c.zone, SourceUpdates: SourceWait, Restarts: SourceApply}
		if w.Valid() != "" {
			t.Fatalf("%+v: %s", w, w.Valid())
		}
		at := utc(c.at)
		if w.Open(at) != c.open {
			t.Errorf("%s at %s UTC: open %v, want %v", c.zone, c.at, !c.open, c.open)
		}
		if c.open && w.Night(at) != c.night {
			t.Errorf("%s at %s UTC: night %s, want %s", c.zone, c.at, w.Night(at), c.night)
		}
	}
	for _, zone := range []string{"Mars/Olympus_Mons", "Local", "+02:00"} {
		if (UpdateWindow{Start: 1, Hours: 4, TimeZone: zone, SourceUpdates: SourceWait, Restarts: SourceApply}).Valid() == "" {
			t.Errorf("%q passed as a time zone", zone)
		}
	}
}

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"15.0.12", "15.0.9", true}, {"15.0.9", "15.0.12", false}, {"26.11.3", "26.11.1", true},
		{"v2.10", "v2.9", true}, {"2.8.0", "2.8", false}, {"2.8.1", "2.8", true},
		{"1.2", "1.2-rc1", false}, {"latest", "1.0", false}, {"1.0", "1.0", false},
	} {
		if got := NewerVersion(c.a, c.b); got != c.want {
			t.Errorf("NewerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// The next opening and the end of the windows an admin skips (E-562).
func TestSkipWindows(t *testing.T) {
	w := UpdateWindow{Start: 1, Hours: 4}
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }
	if got := w.NextOpen(at(6, 15, 20)); !got.Equal(at(7, 1, 0)) {
		t.Errorf("afternoon: next opening %v", got)
	}
	if got := w.NextOpen(at(7, 2, 10)); !got.Equal(at(7, 2, 10)) {
		t.Errorf("inside the window: %v", got)
	}
	if got := w.SkipWindows(at(7, 1, 0), 1); !got.Equal(at(7, 5, 0)) {
		t.Errorf("one window from its opening ends %v", got)
	}
	if got := w.SkipWindows(at(7, 1, 0), 3); !got.Equal(at(9, 5, 0)) {
		t.Errorf("three windows end %v", got)
	}
	if got := (UpdateWindow{Start: 0, Hours: 24}).SkipWindows(at(7, 1, 0), 2); !got.Equal(at(9, 1, 0)) {
		t.Errorf("a window that never closes counts days: %v", got)
	}
	// In the cell's zone the times still come back in UTC (E-426).
	berlin := UpdateWindow{Start: 1, Hours: 4, TimeZone: "Europe/Berlin"}
	if got := berlin.NextOpen(at(6, 15, 20)); got.Location() != time.UTC || !got.Equal(at(7, 0, 0)) {
		t.Errorf("Berlin: next opening %v", got)
	}
	if got := berlin.SkipWindows(at(6, 15, 20), 1); got.Location() != time.UTC || !got.Equal(at(7, 4, 0)) {
		t.Errorf("Berlin: one window ends %v", got)
	}
}

// Only an app from the catalog has its versions from there: one from a
// repository keeps to it, also when its image and name are the catalog's
// (E-636).
func TestCatalogOf(t *testing.T) {
	image := func(repo string) cellv1.Source { return cellv1.Source{Image: &cellv1.ImageSource{Repository: repo}} }
	entries := []cellv1.App{
		{ObjectMeta: metav1.ObjectMeta{Name: "office"}, Spec: cellv1.AppSpec{Version: "0.1.8", Digests: map[string]cellv1.Digest{"0.1.8": "sha256:new"}, Source: image("ghcr.io/o/office")}},
		{ObjectMeta: metav1.ObjectMeta{Name: "git"}, Spec: cellv1.AppSpec{Version: "15", Source: cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://c.example", Chart: "forgejo"}}}},
	}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office", UID: "u1"}, Spec: cellv1.AppSpec{Version: "0.1.6", AutoUpdate: true, Source: image("ghcr.io/o/office")}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	run := func(name, kind, follows, stage string) cellv1.Deploy {
		return cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: kind},
			Start: &cellv1.DeployStart{Name: "office", AppUID: "u1", Follows: follows}}, Status: cellv1.DeployStatus{Stage: stage}}
	}
	ready, failed := cellv1.DeployReady, cellv1.DeployFailed
	switched := func(stage string) cellv1.Deploy {
		d := run("s", "git", "", stage)
		d.Spec.Start.Switch = cellv1.SwitchNow
		return d
	}
	for why, c := range map[string]struct {
		deploys []cellv1.Deploy
		want    bool
	}{
		"no deploy":                       {nil, true},
		"from the catalog":                {[]cellv1.Deploy{run("a", "catalog", "", ready)}, true},
		"from a repository":               {[]cellv1.Deploy{run("a", "git", "", ready)}, false},
		"from an image":                   {[]cellv1.Deploy{run("a", "image", "", ready)}, false},
		"moved to a repository":           {[]cellv1.Deploy{run("a", "catalog", "", ready), run("b", "git", "a", ready)}, false},
		"the move to it failed":           {[]cellv1.Deploy{run("a", "catalog", "", ready), run("b", "git", "a", failed)}, true},
		"its repository's run failed":     {[]cellv1.Deploy{run("a", "git", "", ready), run("b", "git", "a", failed)}, false},
		"its first run, a switch, failed": {[]cellv1.Deploy{switched(failed)}, true},
		"switched":                        {[]cellv1.Deploy{switched(ready)}, false},
		"the first of its run is gone":    {[]cellv1.Deploy{run("b", "git", "a", failed)}, false},
	} {
		if got := CatalogOf(app, c.deploys, entries) != nil; got != c.want {
			t.Errorf("%s: from the catalog %v", why, got)
		}
		if got := CatalogUpdate(app, c.deploys, entries) != nil; got != c.want {
			t.Errorf("%s: takes the catalog's version %v", why, got)
		}
	}
	chart := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "code"}, Spec: cellv1.AppSpec{Source: cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://c.example", Chart: "forgejo"}}}}
	if e := CatalogOf(chart, nil, entries); e == nil || e.Name != "git" {
		t.Errorf("a chart under another name: %v", e)
	}
	app.Spec.Source.Image.Repository = "ghcr.io/o/other"
	if CatalogOf(app, nil, entries) != nil {
		t.Error("another image under the entry's name")
	}
}
