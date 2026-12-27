package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What breaks or puts data at risk is one entry of the record from when it
// began until it is over, at its worst, also when the API starts again; what
// the platform did not take up is none, and the proof holds them (E-1038).
func TestIncidents(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) metav1.Time { return metav1.NewTime(now.Add(-d)) }
	down := func(name string) *cellv1.App {
		a := installed(name, "proxy")
		a.Spec.Title, a.UID = strings.ToUpper(name[:1])+name[1:], types.UID("uid-"+name)
		a.Status.Phase = cellv1.PhaseNeedsAttention
		a.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionFalse, Reason: "Unhealthy", Message: "health check: dial tcp 10.0.0.7:80: refused", LastTransitionTime: ago(20 * time.Minute)}}
		return a
	}
	wiki, never, mine := down("wiki"), down("never"), down("mine")
	never.Status.Version, mine.Spec.Owner = "", "lea"
	shop := installed("shop", "proxy")
	shop.Spec.Title, shop.UID = "Shop", "uid-shop"
	alert := &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "shop-1"}, Spec: cellv1.AlertSpec{App: "shop", AppUID: "uid-shop", Rule: "shell", Program: "/bin/sh"},
		Status: cellv1.AlertStatus{Count: 1, FirstAt: new(ago(10 * time.Minute)), Task: "shop-1"}}
	found := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap}}
	h := newHarness(t, wiki, never, mine, shop, alert, found)
	mem := &store.Memory{}
	h.server.Actions, h.server.Now = mem, func() time.Time { return now }

	finding := func(id string, l health.Layer, component string, s health.Severity, since time.Duration) health.Finding {
		return health.Finding{Result: health.Result{ID: id, Layer: l, Component: component, Severity: s, Detail: "for technicians"}, Since: ago(since).UTC(), Confirmed: s == health.Fail}
	}
	disk, mail := finding("disk/n1", health.Machine, "n1", health.Warn, time.Hour), finding("mail-server", health.Platform, "mail", health.Warn, time.Hour)
	disk.Task = "disk-1"
	look := func(done map[string]bool, findings ...health.Finding) map[string]store.Action {
		t.Helper()
		raw, err := json.Marshal(health.Status{Checked: now, Findings: findings})
		if err != nil {
			t.Fatal(err)
		}
		found.Data = map[string]string{health.Key: string(raw)}
		if err := h.kube.Update(t.Context(), found); err != nil {
			t.Fatal(err)
		}
		if err := h.server.recordIncidents(t.Context(), done); err != nil {
			t.Fatal(err)
		}
		all, _ := mem.Actions(t.Context(), store.ActionFilter{Limit: 100})
		out := map[string]store.Action{}
		for _, a := range all {
			about := aboutOf(a.Key)
			if _, twice := out[about]; twice {
				t.Errorf("%s is on record twice", about)
			}
			out[about] = a
		}
		return out
	}
	is := func(when string, a store.Action, action, target, detail string, began time.Time, over *time.Time) {
		t.Helper()
		if a.Action != action || strings.Join(a.Targets, " ") != target || a.Detail != detail || !a.StartedAt.Equal(began) || a.ActorKind != store.ByOperator ||
			(over == nil) != (a.EndedAt == nil) || over != nil && (!a.EndedAt.Equal(*over) || a.Outcome != store.Succeeded) {
			t.Errorf("%s: %+v", when, a)
		}
	}

	began := now
	var got map[string]store.Action
	for range 2 { // a new API process forgets what it wrote
		got = look(map[string]bool{}, disk, mail)
	}
	if len(got) != 3 {
		t.Fatalf("on record: %+v", got)
	}
	is("the app", got["app/wiki"], noticeOutage, "app/wiki", "Wiki is down: its program does not answer.", began.Add(-20*time.Minute), nil)
	is("the warning", got["disk/n1"], noticeProblem, "node/n1", "The disk of machine n1 fills up.", began.Add(-time.Hour), nil)
	is("the alert", got["alert/shop-1"], noticeAttack, "app/shop", "Shop started a command line, as attackers do.", began.Add(-10*time.Minute), nil)

	// The app is being repaired and does not run yet, the disk is full by now,
	// and an agent found the alert harmless.
	now = now.Add(5 * time.Minute)
	wiki.Status.Phase = cellv1.PhaseRestoring
	alert.Status.Verdict, alert.Status.SortedAt = cellv1.VerdictHarmless, new(ago(time.Minute))
	save := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	save(h.kube.Update(t.Context(), wiki))
	save(h.kube.Status().Update(t.Context(), alert))
	full := finding("disk/n1", health.Machine, "n1", health.Fail, time.Minute)
	got = look(map[string]bool{}, full)
	is("the app in repair", got["app/wiki"], noticeOutage, "app/wiki", "Wiki is down: its program does not answer.", began.Add(-20*time.Minute), nil)
	is("the full disk", got["disk/n1"], noticeOutage, "node/n1", "The disk of machine n1 fills up.", began.Add(-time.Hour), nil)
	is("the harmless alert", got["alert/shop-1"], noticeAttack, "app/shop", "Shop started a command line, as attackers do. It belongs to the app's work.", began.Add(-10*time.Minute), new(now.Add(-time.Minute)))
	if got["disk/n1"].Task != "disk-1" {
		t.Errorf("the task of the disk is lost: %+v", got["disk/n1"])
	}

	// All is well again, and stays on record.
	now = now.Add(5 * time.Minute)
	wiki.Status.Phase, wiki.Status.Conditions = cellv1.PhaseReady, []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Healthy", LastTransitionTime: ago(0)}}
	save(h.kube.Update(t.Context(), wiki))
	over := now
	// Whoever looks before the record follows reads that the app runs again; the disk is still full (E-1332).
	if _, body := h.do("GET", "/v0/actions?broke=true&since="+began.Format(time.RFC3339), "admin", nil); true {
		for _, x := range field(body, "actions").([]any) {
			a := x.(map[string]any)
			if about := fmt.Sprint(a["targets"]); about == "[app/wiki]" && a["endedAt"] != over.Format(time.RFC3339) || about == "[node/n1]" && a["endedAt"] != nil {
				t.Errorf("before the record follows: %v", a)
			}
		}
	}
	// So does an auditor whose proof is made just then.
	proof, err := h.server.pastIncidents(t.Context(), began, now)
	save(err)
	for _, x := range proof {
		if x.about == "app/wiki" && (x.Ended == nil || !x.Ended.Equal(over)) || x.about == "disk/n1" && x.Ended != nil {
			t.Errorf("in the proof before the record follows: %+v", x)
		}
	}
	for range 2 {
		got = look(map[string]bool{})
		now = now.Add(time.Minute)
	}
	is("the app that is back", got["app/wiki"], noticeOutage, "app/wiki", "Wiki is down: its program does not answer.", began.Add(-20*time.Minute), &over)
	is("the disk with room", got["disk/n1"], noticeOutage, "node/n1", "The disk of machine n1 fills up.", began.Add(-time.Hour), &over)

	// Start asks for what broke since somebody was here, also where it began before (E-1321).
	for since, want := range map[time.Time]int{began: 3, over: 0} {
		if code, body := h.do("GET", "/v0/actions?broke=true&since="+since.Format(time.RFC3339), "admin", nil); code != 200 || len(field(body, "actions").([]any)) != want {
			t.Errorf("what broke since %s: %d %v", since, code, body)
		}
	}

	// An admin sees it otherwise: the alert is here again, as an incident of its own.
	alert.Status.Verdict, alert.Status.Cut, alert.Status.Decided = cellv1.VerdictMalicious, "shop-isolate-1", &cellv1.AlertDecision{By: "admin-user", At: ago(0)}
	save(h.kube.Status().Update(t.Context(), alert))
	if err := h.server.recordIncidents(t.Context(), map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	last, _ := mem.Actions(t.Context(), store.ActionFilter{Limit: 100, KeyPrefix: incidentKey + "alert/"})
	if len(last) != 2 {
		t.Fatalf("the alert judged anew: %+v", last)
	}
	is("the alert judged anew", last[0], noticeAttack, "app/shop", "Shop started a command line, as attackers do. The cell is disconnecting the app.", now, nil)

	// An app that is away for minutes is an outage, though the operator still
	// waits for it (E-1329); a restart, a sign-in that starts anew and planned
	// work on a machine are none.
	planned := finding("node/n1", health.Machine, "n1", health.Fail, time.Minute)
	planned.Planned = "n1"
	for _, c := range []struct {
		reason string
		away   time.Duration
		found  []health.Finding
		want   bool
	}{{"Unhealthy", 10 * time.Second, nil, false}, {"LoginProxyPending", time.Minute, nil, false}, {"Unhealthy", time.Minute, []health.Finding{planned}, false}, {"Unhealthy", time.Minute, nil, true}} {
		wiki.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionFalse, Reason: c.reason, Message: "health check: dial tcp 10.0.0.7:80: refused", LastTransitionTime: metav1.NewTime(over.Add(-c.away))}}
		save(h.kube.Update(t.Context(), wiki))
		raw, _ := json.Marshal(health.Status{Checked: over, Findings: c.found})
		found.Data = map[string]string{health.Key: string(raw)}
		save(h.kube.Update(t.Context(), found))
		here, err := h.server.incidents(t.Context(), over)
		if is, on := here["app/wiki"]; err != nil || !on || is.counts != c.want {
			t.Errorf("away for %s (%s): %+v %v", c.away, c.reason, is, err)
		}
	}

	// The proof of the last ten minutes holds what lasted into them, and counts
	// only those minutes.
	e := &evidencePack{Since: over.Add(-10 * time.Minute), Until: now}
	e.Incidents, err = h.server.pastIncidents(t.Context(), e.Since, e.Until.Add(time.Second))
	save(err)
	s := e.incidentSection()
	facts := map[string]int{}
	for _, f := range s.Facts {
		facts[f.Label] = f.N
	}
	if facts["incidents in all"] != 4 || facts["outages among them"] != 2 || facts["signs of an attack"] != 2 || facts["minutes an app was down"] != 10 || facts["not over yet"] != 1 ||
		len(s.Gaps) != 1 || s.Gaps[0].Text != "Not over yet: Shop started a command line, as attackers do. The cell is disconnecting the app." || s.Gaps[0].Page != "/malware" {
		t.Errorf("section: %+v", s)
	}
	table, err := csvOf(e.incidentsCSV())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(table))).ReadAll()
	if err != nil || len(rows) != 5 || strings.Join(rows[2], "|") != "2026-11-19T11:40:00Z|2026-11-19T12:10:00Z|10|outage|app/wiki|Wiki is down: its program does not answer.|" {
		t.Errorf("incidents.csv: %q %v", rows, err)
	}
	if none := (&evidencePack{}).incidentSection(); none.State != "covered" || !strings.HasPrefix(none.Says, "Nothing broke") {
		t.Errorf("no incidents: %+v", none)
	}
}
