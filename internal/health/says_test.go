package health

import (
	"strings"
	"testing"
	"time"
)

// Whether everything runs is one answer with at most one thing to look
// after, however many warnings are open (E-842).
func TestSays(t *testing.T) {
	now := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	warn := func(id string, layer Layer, component, task, warned string) Finding {
		return Finding{Result: Result{ID: id, Layer: layer, Component: component, Severity: Warn}, Since: now, Task: task, Warned: warned}
	}
	mailed := now.Format(time.RFC3339)
	fine := []AppState{{Title: "Memos"}, {Title: "Nextcloud"}, {Title: "Forgejo"}}
	fail := Finding{Result: Result{ID: "machine/m3", Layer: Machine, Component: "m3", Severity: Fail}, Since: now, Confirmed: true}
	young, held := fail, fail
	young.Confirmed = false
	held.Confirmed, held.Planned = false, "m3"
	noPlace := warn("backup-target", Platform, "backups", "", "")
	noPlace.Detail = noTarget + " (console: Backups)"
	for _, tc := range []struct {
		name     string
		apps     []AppState
		findings []Finding
		want     string
	}{
		{"all is well", fine, nil, "Yes, everything runs: all 3 apps and the cell itself. Nothing needs a person."},
		{"an empty cell", nil, nil, "Yes, the cell runs. It has no app yet. Nothing needs a person."},
		{"what agents have in hand or found harmless stays out", fine, []Finding{
			warn("disk/m1", Machine, "m1", "diagnose-disk-1", "nobody: solved without you"), warn("pressure/m1", Machine, "m1", "diagnose-pressure-1", ""), young},
			"Yes, everything runs: all 3 apps and the cell itself. Nothing needs a person."},
		{"the one for a person, by the app's title", fine, []Finding{
			warn("memory/app-memos", App, "memos", "a", ""), warn("backup/app-memos", App, "memos", "b", mailed)},
			"Yes, everything runs: all 3 apps and the cell itself. One thing needs a look: Memos has no working backup."},
		{"data before comfort", fine, []Finding{
			warn("vulns/memos", App, "memos", "a", "nobody at first: no way took it, and it goes out once one does"), warn("memory/app-memos", App, "memos", "b", "nobody: no admin has a mail address"), warn("backup/app-memos", App, "memos", "c", mailed)},
			"Yes, everything runs: all 3 apps and the cell itself. 3 things need a look, this one first: Memos has no working backup."},
		{"no backups at all", fine, []Finding{noPlace}, "Yes, everything runs: all 3 apps and the cell itself. One thing needs a look: There is no place for backups outside the cell yet."},
		{"an app is down", []AppState{{Title: "Memos", Down: true}, {Title: "Nextcloud"}, {Title: "Forgejo", Busy: true}}, nil,
			"No: Memos does not run as it should. The other 2 apps run. Forgejo is in the middle of a change."},
		{"two are", []AppState{{Title: "Memos", Down: true}, {Title: "Nextcloud", Down: true}}, nil, "No: Memos and Nextcloud do not run as they should."},
		{"the cell has a failure", fine, []Finding{warn("backup/app-memos", App, "memos", "c", mailed), fail},
			"Not quite: the apps run, but the cell itself has a problem. 2 things need a look, this one first: Machine m3 does not answer as it should."},
		{"planned work", fine, []Finding{held}, "Yes, everything runs: all 3 apps and the cell itself. Planned work on machine m3 is under way. Nothing needs a person."},
		{"nobody checks", fine, []Finding{{Result: Result{ID: StaleID, Severity: Fail}, Confirmed: true}}, "Nobody can say right now: the cell has stopped checking itself. That needs a look first."},
	} {
		got := Status{Findings: tc.findings}.Says(tc.apps, func(app string) string { return strings.ToUpper(app[:1]) + app[1:] })
		if got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

// What lasts is told again once it got worse, and once a week while it puts
// data or the way to the cell at risk, never more often (E-1054).
func TestToldAgain(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	days := func(n int) time.Time { return now.Add(-time.Duration(n) * 24 * time.Hour) }
	mailed := func(n int) string { return days(n).Format(time.RFC3339) }
	for _, tc := range []struct {
		name          string
		id            string
		level, told   int
		since         time.Duration // it is worse
		warned        string
		again         time.Time
		quiet         bool
		worse, remind bool
	}{
		{name: "a week after the mail", id: "cert/app-a/a-tls", warned: mailed(7), remind: true},
		{name: "within the week", id: "cert/app-a/a-tls", warned: mailed(6)},
		{name: "a week after the last time", id: "backup-target", warned: mailed(30), again: days(7), remind: true},
		{name: "told again this week", id: "backup-target", warned: mailed(30), again: days(6)},
		{name: "its mail was never decided", id: "platform-db-backup", remind: true},
		{name: "everyone slept", id: "cert/app-a/a-tls", warned: Asleep, remind: true},
		{name: "everyone slept, told since", id: "cert/app-a/a-tls", warned: Asleep, again: days(1)},
		{name: "nobody was to hear of it", id: "backup-target", warned: mailed(30), quiet: true},
		{name: "nothing is lost by waiting", id: "memory/app-a", warned: mailed(30)},
		{name: "a disk that only fills up", id: "disk/m1", warned: mailed(30)},
		{name: "a disk past its line", id: "disk/m1", level: 1, told: 1, warned: mailed(30), remind: true},
		{name: "worse", id: "disk/m1", level: 2, told: 1, since: diskGrace, warned: mailed(1), worse: true},
		{name: "worse for a moment, as an update brings its images", id: "disk/m1", level: 2, told: 1, since: diskGrace - time.Minute, warned: mailed(1)},
		{name: "worse before the first mail", id: "disk/m1", level: 1, since: diskGrace, warned: ""},
		{name: "better again", id: "disk/m1", level: 1, told: 2, warned: mailed(1)},
	} {
		f := Finding{Result: Result{ID: tc.id, Severity: Warn, Level: tc.level, Notify: !tc.quiet, Grace: diskGrace}, Worse: now.Add(-tc.since), Since: days(40), Told: tc.told, Warned: tc.warned, Again: tc.again}
		if tc.name == "worse before the first mail" {
			f.Since = days(0)
		}
		if f.GotWorse(now) != tc.worse || f.Remind(now) != tc.remind {
			t.Errorf("%s: worse %v, remind %v", tc.name, f.GotWorse(now), f.Remind(now))
		}
	}
	// What people were told of outlives a check and a restart.
	r := Result{ID: "disk/m1", Severity: Warn, Notify: true, Level: 1}
	st := Track(Status{Checked: now, Findings: []Finding{{Result: r, Since: days(9), Told: 1, Again: days(2)}}}, []Result{r}, now.Add(time.Minute))
	if f := st.Findings[0]; f.Told != 1 || !f.Again.Equal(days(2)) || !f.Since.Equal(days(9)) {
		t.Errorf("after a check: %+v", f)
	}
	// How long it is worse counts from the check that found it so, and anew
	// once it was better or nobody could look.
	r.Grace, r.Level = diskGrace, 2
	st.Findings[0].Warned = mailed(9)
	away := Result{ID: "disks", Severity: Warn, Keep: []string{"disk/"}}
	better := r
	better.Level = 1
	for i, step := range []struct {
		seen  Result
		worse bool
	}{{r, false}, {r, true}, {better, false}, {r, false}, {away, false}, {r, false}, {r, true}} {
		at := now.Add(time.Duration(i+1) * diskGrace)
		st = Track(st, []Result{step.seen}, at)
		if f := st.Findings[0]; f.ID != r.ID || f.GotWorse(at) != step.worse {
			t.Errorf("step %d: %+v", i, f)
		}
	}
}

// What has no finding is said to be fine, so nobody repeats an old problem
// (E-843); nothing is while nobody checks.
func TestFine(t *testing.T) {
	now := time.Now()
	st := Status{Checked: now}
	all := st.Fine()
	if len(all) != len(areas)+1 || !strings.HasPrefix(all[0], "backups") {
		t.Errorf("a healthy cell: %v", all)
	}
	for id, word := range map[string]string{"backup/app-memos": "backups", "restore-test/app-memos": "backups", "disk/m1": "machines", "cert/app-a/tls": "certificates", "workloads/cell-system": "services", "some-new-check": "services"} {
		st.Findings = []Finding{{Result: Result{ID: id, Severity: Warn}}}
		if got := st.Fine(); len(got) != len(all)-1 || strings.Contains(strings.Join(got, "|"), word) {
			t.Errorf("%s: %v", id, got)
		}
	}
	st.Findings = []Finding{{Result: Result{ID: StaleID, Severity: Fail}}}
	if got := append(st.Fine(), Status{}.Fine()...); len(got) != 0 {
		t.Errorf("unchecked: %v", got)
	}
}
