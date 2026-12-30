package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func (d *deviceTest) cases(who string) []breachView {
	d.t.Helper()
	raw, _ := json.Marshal(d.ok("GET", "/v0/breaches", who, nil))
	var l breachList
	if err := json.Unmarshal(raw, &l); err != nil {
		d.t.Fatal(err)
	}
	return l.Breaches
}

func newBreachTest(t *testing.T) *deviceTest {
	d := newDeviceTest(t)
	d.server.Breaches = d.server.Devices.(*store.Memory)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	return d
}

func (d *deviceTest) look() {
	d.t.Helper()
	if err := d.server.keepBreaches(d.t.Context()); err != nil {
		d.t.Fatal(err)
	}
}

// Somebody says what went wrong; the admins hear of it once and once more on
// the last day, answer what is asked, and each answer leads to the next step
// until the case is closed with its reason (E-1263).
func TestBreachTold(t *testing.T) {
	d := newBreachTest(t)
	d.refused(400, "POST", "/v0/breaches", "none", map[string]any{"what": " "})
	got := d.ok("POST", "/v0/breaches", "none", map[string]any{"what": "I sent the wage list to <the> wrong address"})
	if field(got, "dueAt") != "2026-12-25T09:00:00Z" {
		t.Errorf("the 72 hours: %v", got)
	}
	id := field(got, "id").(string)
	d.refused(403, "GET", "/v0/breaches", "none", nil)
	d.refused(403, "PATCH", "/v0/breaches/"+id, "none", map[string]any{"state": "notNeeded", "reason": "x"})
	d.look()
	d.look()
	if len(d.mails) != 1 || !strings.Contains(d.mails[0], "ada@x") || !strings.Contains(d.last, "none-user says: I sent the wage list") || !strings.Contains(d.last, "/privacy/cases/"+id) {
		t.Errorf("the mails: %q %s", d.mails, d.last)
	}
	patch := func(want string, body map[string]any) breachView {
		t.Helper()
		raw, _ := json.Marshal(d.ok("PATCH", "/v0/breaches/"+id, "admin", body))
		var v breachView
		_ = json.Unmarshal(raw, &v)
		if v.Advice.Do != want {
			t.Errorf("after %v: %+v, want %s", body, v.Advice, want)
		}
		return v
	}
	if v := patch("find", map[string]any{"people": "Staff"}); v.GotOut != "" || len(v.Open) != 6 {
		t.Errorf("still to answer: %+v", v)
	}
	waits := func() string {
		t.Helper()
		v, err := d.server.inbox(t.Context(), &Caller{ID: "uid-admin-user", Username: "admin-user", Groups: []string{GroupAdmins}, Role: RoleAdmin})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range v.Items {
			if it.Kind == "breach" {
				return it.ID
			}
		}
		return ""
	}
	if got := waits(); got != "breach:"+id {
		t.Errorf("waits: %q", got)
	}

	d.now = d.now.Add(49 * time.Hour)
	d.look()
	d.look()
	if len(d.mails) != 2 || !strings.Contains(d.mails[1], "Less than a day") || waits() != "breach:"+id+":last" {
		t.Errorf("on the last day: %q %s", d.mails, waits())
	}
	patch("report", map[string]any{"gotOut": "unknown"})
	patch("report", map[string]any{"gotOut": "yes", "sensitive": "yes", "count": 12})
	d.refused(409, "PATCH", "/v0/breaches/"+id, "admin", map[string]any{"state": "notNeeded"})
	d.refused(400, "PATCH", "/v0/breaches/"+id, "admin", map[string]any{"gotOut": "maybe"})
	d.refused(404, "PATCH", "/v0/breaches/99", "admin", map[string]any{"gotOut": "no"})
	patch("close", map[string]any{"gotOut": "no"})
	// The answer that closes it is one the contract knows: do checks that.
	if raw, _ := json.Marshal(d.ok("GET", "/v0/inbox", "admin", nil)); !strings.Contains(string(raw), `"answer":"close"`) {
		t.Errorf("nobody can close it from the inbox: %s", raw)
	}
	if v := patch("nothing", map[string]any{"state": "notNeeded"}); v.Reason == "" || v.DecidedBy != "admin-user" {
		t.Errorf("closed: %+v", v)
	}
	patch("report", map[string]any{"state": "open", "gotOut": "yes"})

	page := func(path string, want ...string) {
		t.Helper()
		req, _ := http.NewRequest("POST", d.srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer admin")
		req.Header.Set("Accept-Language", "de")
		resp, err := d.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		for _, w := range want {
			if !strings.Contains(string(body), w) {
				t.Errorf("%s lacks %q: %d %s", path, w, resp.StatusCode, body)
			}
		}
		if dir := os.Getenv("SHOW"); dir != "" {
			_ = os.WriteFile(dir+"/"+strings.ReplaceAll(strings.TrimPrefix(path, "/v0/"), "/", "-")+".html", body, 0o600)
		}
	}
	page("/v0/breaches/"+id+"/report", "I sent the wage list to &lt;the&gt; wrong address", "Wessen Daten", "Staff", "Etwa 12 Personen", "Ja.", "noch nicht bekannt, wird nachgereicht")
	patch("inform", map[string]any{"state": "reported"})
	if got := waits(); got != "breach:"+id+":inform" {
		t.Errorf("the people still have to hear it: %q", got)
	}
	patch("nothing", map[string]any{"informed": true})
	if got := waits(); got != "" {
		t.Errorf("still waits: %s", got)
	}
	page("/v0/breaches/register", "der Behörde gemeldet", "die Betroffenen wurden informiert")
}

// What the platform sees it opens by itself: a lost computer, closed at once
// when its disk is encrypted, and an app that was cut off, closed when it was
// no attack.
func TestBreachSeen(t *testing.T) {
	d := newBreachTest(t)
	lose := func(host string, encrypted bool) string {
		t.Helper()
		key := d.join("none", host)
		r := d.good()
		r.Encrypted, r.Name = &encrypted, host
		d.report(key, r)
		id := ""
		for _, x := range d.ok("GET", "/v0/devices", "admin", nil).(map[string]any)["devices"].([]any) {
			if field(x, "name") == host {
				id = field(x, "id").(string)
			}
		}
		d.ok("PUT", "/v0/me/devices/"+id+"/lost", "none", nil)
		return id
	}
	locked, bare := lose("locked", true), lose("bare", false)
	var notes cellv1.App
	if err := d.kube.Get(t.Context(), client.ObjectKey{Name: "notes"}, &notes); err != nil {
		t.Fatal(err)
	}
	second := &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "notes-2"}, Spec: cellv1.AlertSpec{App: "notes", AppUID: string(notes.UID), Rule: "shell", Program: "/bin/bash"}}
	if err := d.kube.Create(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	alert := &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "notes-1"}, Spec: cellv1.AlertSpec{App: "notes", AppUID: string(notes.UID), Rule: "shell", Program: "/bin/sh"}}
	if err := d.kube.Create(t.Context(), alert); err != nil {
		t.Fatal(err)
	}
	d.look()
	by := map[string]breachView{}
	for _, v := range d.cases("auditor") {
		by[v.Device+v.App] = v
	}
	if len(by) != 2 || by[locked].State != store.BreachNotNeeded || by[locked].Reason == "" || by[bare].State != store.BreachOpen || by[bare].Advice.Do != "find" {
		t.Errorf("lost computers, and an alert nobody has judged: %+v", by)
	}
	set := func(alert *cellv1.Alert, change func(*cellv1.Alert)) {
		t.Helper()
		if err := d.kube.Get(t.Context(), client.ObjectKeyFromObject(alert), alert); err != nil {
			t.Fatal(err)
		}
		change(alert)
		if err := d.kube.Status().Update(t.Context(), alert); err != nil {
			t.Fatal(err)
		}
		d.look()
	}
	of := func() breachView {
		t.Helper()
		for _, v := range d.cases("admin") {
			if v.App == "notes" {
				return v
			}
		}
		t.Fatal("no case for the attacked app")
		return breachView{}
	}
	attacked := func(a *cellv1.Alert) { a.Status.Cut = "notes-cut-off-1" }
	none := func(when string) {
		t.Helper()
		for _, v := range d.cases("admin") {
			if v.App == "notes" {
				t.Errorf("a case %s: %+v", when, v)
			}
		}
	}
	// Nobody is sure while the agent looks, nor once it finds it harmless.
	set(alert, func(a *cellv1.Alert) {
		attacked(a)
		at := metav1.NewTime(d.now)
		a.Status.FirstAt = &at
	})
	none("while the agent looks")
	set(alert, func(a *cellv1.Alert) { a.Status.Verdict = cellv1.VerdictHarmless })
	d.now = d.now.Add(time.Hour)
	d.look()
	none("the agent finds harmless")
	// No verdict in time: the case opens without.
	set(alert, func(a *cellv1.Alert) { a.Status.Verdict = "" })
	of()
	harmless := func(a *cellv1.Alert) {
		a.Status.Verdict, a.Status.Decided = cellv1.VerdictHarmless, &cellv1.AlertDecision{By: "admin-user", At: metav1.Now()}
	}
	set(alert, attacked)
	set(second, attacked)
	if v := of(); v.State != store.BreachOpen || !strings.HasPrefix(v.What, "Notes ") {
		t.Errorf("attacked: %+v", v)
	}
	// Somebody closes the case: the second alert of the same attack opens none.
	d.ok("PATCH", "/v0/breaches/"+of().ID, "admin", map[string]any{"state": store.BreachReported})
	d.look()
	if cs := d.cases("admin"); len(cs) != 3 || of().State != store.BreachReported {
		t.Errorf("one attack is one case: %+v", cs)
	}
	d.ok("PATCH", "/v0/breaches/"+of().ID, "admin", map[string]any{"state": store.BreachOpen})
	// It was none once a person found every alert of it harmless.
	set(alert, harmless)
	if v := of(); v.State != store.BreachOpen {
		t.Errorf("one of two is harmless: %+v", v)
	}
	set(second, harmless)
	if v := of(); v.State != store.BreachNotNeeded || v.DecidedBy != "" {
		t.Errorf("harmless: %+v", v)
	}
}

// An app that is removed or put back while the agent still looks has its case
// all the same, an old one gets none, and the case names what is no false
// alarm (E-1500).
func TestBreachAfterwards(t *testing.T) {
	for name, c := range map[string]struct {
		verdict string
		age     time.Duration
		change  func(d *deviceTest, app *cellv1.App) error
		want    int
	}{
		"removed":                    {"", 11 * time.Minute, func(d *deviceTest, app *cellv1.App) error { return d.kube.Delete(d.t.Context(), app) }, 1},
		"removed, found harmless":    {cellv1.VerdictHarmless, 11 * time.Minute, func(d *deviceTest, app *cellv1.App) error { return d.kube.Delete(d.t.Context(), app) }, 0},
		"removed long ago":           {"", 80 * time.Hour, func(d *deviceTest, app *cellv1.App) error { return d.kube.Delete(d.t.Context(), app) }, 0},
		"back, then found malicious": {cellv1.VerdictMalicious, 5 * time.Minute, func(*deviceTest, *cellv1.App) error { return nil }, 1},
		// Everybody's assistant may be called the same: the case says whose it is (E-1668).
		"somebody's assistant": {cellv1.VerdictMalicious, 5 * time.Minute, func(d *deviceTest, app *cellv1.App) error {
			app.Spec.Title, app.Spec.Owner, app.Spec.Assistant = "Mika", "anna", &cellv1.AssistantSettings{}
			return d.kube.Update(d.t.Context(), app)
		}, 1},
	} {
		d := newBreachTest(t)
		var notes cellv1.App
		if err := d.kube.Get(t.Context(), client.ObjectKey{Name: "notes"}, &notes); err != nil {
			t.Fatal(err)
		}
		at := metav1.NewTime(d.now.Add(-c.age))
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-cut"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "isolate"},
			Status: cellv1.ChangeRequestStatus{AppliedAt: &at}}
		quiet := &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "a-quiet"}, Spec: cellv1.AlertSpec{App: "notes", AppUID: string(notes.UID), Rule: "reverse-shell", Program: "/bin/httpd"}}
		real := &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "b-real"}, Spec: cellv1.AlertSpec{App: "notes", AppUID: string(notes.UID), Rule: "secrets", Program: "/bin/cat"}}
		for _, o := range []client.Object{cr, quiet, real} {
			if err := d.kube.Create(t.Context(), o); err != nil {
				t.Fatal(err)
			}
		}
		quiet.Status = cellv1.AlertStatus{Cut: "notes-cut", FirstAt: &at, Verdict: cellv1.VerdictHarmless}
		real.Status = cellv1.AlertStatus{Cut: "notes-cut", FirstAt: &at, Verdict: c.verdict}
		for _, o := range []client.Object{quiet, real} {
			if err := d.kube.Status().Update(t.Context(), o); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.change(d, &notes); err != nil {
			t.Fatal(err)
		}
		d.look()
		if cs := d.cases("admin"); len(cs) != c.want || c.want == 1 && !strings.Contains(cs[0].What, "password file") {
			t.Errorf("%s: %+v, want %d", name, cs, c.want)
		} else if name == "somebody's assistant" && !strings.HasPrefix(cs[0].What, "Mika (anna) ") {
			t.Errorf("whose assistant it is: %q", cs[0].What)
		}
	}
}

// The authorities follow the country the cell is in; the language only
// decides where the time zone names none.
func TestAuthoritiesByCountry(t *testing.T) {
	for _, c := range []struct{ country, lang, want string }{
		{"DE", "en", "Germany Europe"}, {"FR", "de", "Europe"}, {"", "de", "Germany Europe"}, {"", "en", "Europe Germany"},
	} {
		var got []string
		for _, a := range authorities(c.country, c.lang) {
			got = append(got, strings.TrimPrefix(a.Title, "Authorities in "))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%q read in %s: %v, want %s", c.country, c.lang, got, c.want)
		}
	}
}
