package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/movefake"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// direct reaches h whatever host a request names.
type direct struct{ h http.Handler }

func (d direct) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	r.Host = r.URL.Host
	d.h.ServeHTTP(w, r)
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

// movingCell is a cell with its own mail server and an app that keeps files
// and calendars, and the old provider with a made-up company.
type movingCell struct {
	*harness
	old   *movefake.Provider
	ident *fakeIdentity
	boxes *fakeMailboxes
	dns   fakeDNS

	mu    sync.Mutex
	clock time.Time
	// calls are what reached the app: who as, what and with which body.
	calls []string
}

func movingOver(t *testing.T) *movingCell {
	t.Helper()
	app := installed("files", "oidc")
	app.Annotations = map[string]string{cellv1.AnnotationCapabilities: "files,calendar,contacts",
		cellv1.AnnotationDAV: `{"files":"/dav/{username}","vendor":"nextcloud","quiet":"X-Quiet: 1","share":{"path":"/share","headers":{"Content-Type":"application/json"},"body":"{\"path\":\"{path}\",\"with\":\"{username}\"}"}}`}
	m := &movingCell{old: movefake.New(movefake.Sample("nordlicht.example", 12)), boxes: &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}, dns: fakeDNS{},
		clock: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.calls = append(m.calls, strings.TrimSpace(fmt.Sprint(r.Header.Get("Authorization"), " ", r.Method, " ", r.URL.Path, " ", string(body))))
		m.mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	company := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Company}, Data: map[string]string{"name": "Nordlicht"}}
	m.harness = newHarness(t, app, ownMailConfig(), company)
	s := m.server
	m.ident = s.Identity.(*fakeIdentity)
	m.ident.setMail(keycloak.Mail{Host: "mail"})
	m.ident.access = map[[2]string]bool{}
	for _, n := range []string{"admin-user", "anna.berger", "ben.koch", "clara.vogt"} {
		m.ident.access[[2]string{n, "files"}] = true
	}
	s.Mailboxes, s.DNS, s.Exchange, s.Apps, s.APIHost = m.boxes, m.dns, fakeExchange{}, srv.URL, "api.example.org"
	s.Now = func() time.Time { m.mu.Lock(); defer m.mu.Unlock(); return m.clock }
	s.switching.provider = &switchover.Client{HTTP: &http.Client{Transport: direct{m.old}}, Pause: func(context.Context, time.Duration) error { return nil }}
	return m
}

// later lets time pass, then the platform do what it does by itself.
func (m *movingCell) later(d time.Duration) {
	m.t.Helper()
	m.mu.Lock()
	m.clock = m.clock.Add(d)
	m.mu.Unlock()
	if err := m.server.driveSwitch(m.t.Context()); err != nil {
		m.t.Fatal(err)
	}
}

// move is what an admin reads of it.
func (m *movingCell) move() map[string]any {
	m.t.Helper()
	code, v := m.do("GET", "/v0/switchover", "admin", nil)
	if code != 200 {
		m.t.Fatal(code, v)
	}
	out, _ := field(v, "move").(map[string]any)
	return out
}

func (m *movingCell) stage(want string) map[string]any {
	m.t.Helper()
	v := m.move()
	if v["stage"] != want {
		m.t.Fatalf("stage %v, not %s: %v %v", v["stage"], want, v["says"], v["trouble"])
	}
	return v
}

func (m *movingCell) ok(method, path string, body any) any {
	m.t.Helper()
	code, v := m.do(method, path, "admin", body)
	if code/100 != 2 {
		m.t.Fatalf("%s %s: %d %v", method, path, code, v)
	}
	return v
}

func (m *movingCell) secret() map[string][]byte {
	var sec corev1.Secret
	if err := m.kube.Get(m.t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Switchover}, &sec); err != nil {
		m.t.Fatal(err)
	}
	return sec.Data
}

// ask is the mover asking for work, with what it did so far: every errand
// ended in the round now.
func (m *movingCell) ask(state string) map[string]any {
	m.t.Helper()
	key := string(m.secret()["key"])
	code, v := m.do("POST", "/v0/switchover/work", key, switchover.Report{})
	if code != 200 {
		m.t.Fatal(code, v)
	}
	w := v.(map[string]any)
	if state == "" {
		return w
	}
	at := m.clock
	rep := switchover.Report{ID: w["id"].(string), Progress: map[string]switchover.Progress{}}
	for _, e := range w["errands"].([]any) {
		e := e.(map[string]any)
		part := func(here int64) *switchover.Part {
			return &switchover.Part{State: state, Read: here, Here: here, Bytes: here * 100, Round: int(w["round"].(float64)), At: &at}
		}
		p := switchover.Progress{}
		if e["mailbox"] != nil {
			p.Mail = part(12)
		}
		if e["files"] != nil {
			p.Files = part(3)
		}
		if e["dates"] != nil {
			p.Dates = part(0)
		}
		rep.Progress[e["key"].(string)] = p
	}
	if code, v := m.do("POST", "/v0/switchover/work", key, rep); code != 200 {
		m.t.Fatal(code, v)
	}
	return w
}

func errandOf(w map[string]any, key string) map[string]any {
	for _, e := range w["errands"].([]any) {
		if e := e.(map[string]any); e["key"] == key {
			return e
		}
	}
	return nil
}

func personIn(v map[string]any, address string) map[string]any {
	for _, p := range v["people"].([]any) {
		if p := p.(map[string]any); p["address"] == address {
			return p
		}
	}
	return nil
}

// A company at Microsoft moves over: the admin enters one code, everyone
// gets an account and a mailbox, work goes on in the old place until the
// yes, and at the end the cell has left Microsoft.
func TestMoveFromMicrosoft(t *testing.T) {
	m := movingOver(t)
	if v := m.ok("GET", "/v0/switchover", nil); field(v, "move") != nil || field(v, "mail") != true {
		t.Fatal(v)
	}
	if code, _ := m.do("GET", "/v0/switchover", "none", nil); code != 403 {
		t.Error("a colleague without rights reads it:", code)
	}
	v := m.ok("POST", "/v0/switchover", map[string]any{"provider": "microsoft"})
	if field(v, "move", "connect", "code") == "" || !strings.HasPrefix(field(v, "move", "connect", "url").(string), "https://") {
		t.Fatal(v)
	}
	if s := fmt.Sprint(field(v, "move", "steps")); !strings.Contains(s, field(v, "move", "connect", "code").(string)) || !strings.Contains(s, field(v, "page").(string)) {
		t.Error("the steps lack the code or the page:", s)
	}
	m.later(5 * time.Second)
	m.stage("connect")
	m.old.Approve()
	m.later(5 * time.Second)
	m.stage("look")
	if n := m.old.Apps(); !slices.Equal(n, []string{"Moving over (Nordlicht)"}) {
		t.Error("the registration there:", n)
	}
	m.later(time.Second)
	v2 := m.stage("choose")
	if v2["domain"] != "nordlicht.example" || field(v2["totals"], "people") != 3.0 || field(v2["totals"], "shared") != 2.0 || field(v2["totals"], "teams") != 1.0 {
		t.Errorf("%v %v", v2["domain"], v2["totals"])
	}
	if d := personIn(v2, "dirk.alt@nordlicht.example"); d["take"] != false || !strings.Contains(d["why"].(string), "left the company") {
		t.Error(d)
	}
	wrote := len(m.old.Writes())

	// Clara stays out at first, and comes later.
	m.ok("PUT", "/v0/switchover/people", map[string]any{"leave": []string{"clara.vogt@nordlicht.example"}})
	if code, _ := m.do("PUT", "/v0/switchover/people", "admin", map[string]any{"take": []string{"nobody@nordlicht.example"}}); code != 404 {
		t.Error("somebody who is not there:", code)
	}
	m.ok("POST", "/v0/switchover/copy", nil)
	if len(m.secret()["key"]) == 0 {
		t.Error("the mover has no way in")
	}
	m.later(time.Second)
	if _, ok := m.ident.users["clara.vogt"]; ok {
		t.Error("clara has an account")
	}
	if u := m.ident.users["anna.berger"]; u.Email != "anna.berger@nordlicht.example" || u.Name != "Anna Berger" {
		t.Errorf("%+v", u)
	}
	if m.boxes.boxes["anna.berger"] == nil || !slices.Contains(m.boxes.aliases["anna.berger"], "chefin") || m.boxes.shared["info"] == nil {
		t.Errorf("mailboxes %v, aliases %v, shared %v", m.boxes.boxes, m.boxes.aliases, m.boxes.shared)
	}
	if len(m.boxes.access["vertrieb"].Senders) != 2 {
		t.Errorf("nobody reads vertrieb: %+v", m.boxes.access)
	}

	// The mover: only with its key, and only as the people of its errands.
	if code, _ := m.do("POST", "/v0/switchover/work", "admin", switchover.Report{}); code != 401 {
		t.Error("an admin's token is the mover's key:", code)
	}
	w := m.ask("")
	if e := errandOf(w, "anna.berger@nordlicht.example"); e["mailbox"] != "anna.berger" || e["files"] != "/dav/anna.berger" || e["folder"] != "OneDrive" || e["dates"] != true {
		t.Error(e)
	}
	if e := errandOf(w, "info@nordlicht.example"); e["mailbox"] != "info" || e["files"] != nil {
		t.Error(e)
	}
	if e := errandOf(w, "s-vertrieb"); e["files"] != "/dav/anna.berger" || e["folder"] != "Vertrieb" {
		t.Error(e, w["errands"])
	}
	put := func(errand, method, path string) int {
		req, _ := http.NewRequest("POST", m.srv.URL+"/v0/switchover/app", strings.NewReader("text"))
		req.Header = http.Header{"Authorization": {"Bearer " + string(m.secret()["key"])}, switchover.MethodHeader: {method}, switchover.PathHeader: {path}, switchover.ErrandHeader: {errand}}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if code := put("anna.berger@nordlicht.example", "PUT", "/dav/anna.berger/OneDrive/a.txt"); code != 200 {
		t.Error(code)
	}
	m.mu.Lock()
	last := m.calls[len(m.calls)-1]
	m.mu.Unlock()
	if !strings.HasPrefix(last, "Bearer files-token-for:"+m.ident.users["anna.berger"].UID+" ") || !strings.HasSuffix(last, "PUT /dav/anna.berger/OneDrive/a.txt text") {
		t.Error(last)
	}
	// A token for somebody who is not here holds for half a minute, and the app refuses it after that.
	m.server.Exchange = fakeExchange{ends: func() time.Time { return m.server.now().Add(30 * time.Second) }}
	m.server.switching.unsign("anna.berger")
	var with []string
	for range 3 {
		if code := put("anna.berger@nordlicht.example", "PUT", "/dav/anna.berger/OneDrive/a.txt"); code != 200 {
			t.Error(code)
		}
		m.mu.Lock()
		with = append(with, strings.Fields(m.calls[len(m.calls)-1])[1])
		m.clock = m.clock.Add(15 * time.Second)
		m.mu.Unlock()
	}
	if with[0] != with[1] || with[1] == with[2] {
		t.Error("signed in with a token that has ended:", with)
	}
	m.server.Exchange = fakeExchange{}
	m.server.switching.unsign("anna.berger")
	if code := put("dirk.alt@nordlicht.example", "PUT", "/x"); code != 404 {
		t.Error("someone who does not move:", code)
	}
	if code := put("anna.berger@nordlicht.example", "POST", "/ocs/users"); code != 400 {
		t.Error("something that is no copying:", code)
	}

	m.ask(switchover.Running)
	if v := m.stage("copy"); v["here"] == nil && v["percent"] == 100.0 {
		t.Error(v["percent"])
	}
	m.ask(switchover.Done)
	m.later(time.Minute)
	v2 = m.stage("copy")
	if v2["here"] == nil || v2["percent"] != 100.0 || v2["proven"] != false {
		t.Errorf("here %v, %v %%, proven %v", v2["here"], v2["percent"], v2["proven"])
	}
	if !slices.ContainsFunc(m.calls, func(c string) bool {
		return strings.HasPrefix(c, "Bearer files-token-for:"+m.ident.users["anna.berger"].UID+" ") && strings.HasSuffix(c, `POST /share {"path":"/Vertrieb","with":"ben.koch"}`)
	}) {
		t.Error("the team's files are not shared:", m.calls)
	}

	// Clara after all: then not everything is here until her mail is.
	m.ok("PUT", "/v0/switchover/people", map[string]any{"take": []string{"clara.vogt@nordlicht.example"}})
	if code, _ := m.do("POST", "/v0/switchover/switch", "admin", nil); code != 409 {
		t.Error("switched without clara's mail:", code)
	}
	m.later(time.Minute)
	m.ask(switchover.Done)
	m.later(time.Minute)

	// Something that did not come is said, and until it is here nobody is asked for the entry.
	m.ask(switchover.Failed)
	if v := m.stage("copy"); v["missing"] != true || !strings.HasPrefix(v["what"].(string), "Still missing: the mail of ") || strings.Contains(fmt.Sprint(v["next"]), "entry") {
		t.Error(v["missing"], v["what"], v["next"])
	}
	m.ask(switchover.Done)
	if v := m.stage("copy"); v["missing"] != nil || !strings.Contains(fmt.Sprint(v["next"]), "entry") {
		t.Error(v["missing"], v["next"])
	}

	// A try that failed and runs again is still not here, and no number says otherwise.
	again := func(state string, files int64) map[string]any {
		t.Helper()
		w, at := m.ask(""), m.clock
		rep := switchover.Report{ID: w["id"].(string), Progress: map[string]switchover.Progress{}}
		for _, e := range w["errands"].([]any) {
			e := e.(map[string]any)
			p := switchover.Progress{}
			if e["files"] != nil {
				p.Files = &switchover.Part{State: state, Here: files, Round: 1, At: &at}
				if state == switchover.Running {
					p.Files.At = nil
				}
			}
			rep.Progress[e["key"].(string)] = p
		}
		if code, v := m.do("POST", "/v0/switchover/work", string(m.secret()["key"]), rep); code != 200 {
			t.Fatal(code, v)
		}
		return m.stage("copy")
	}
	for _, state := range []string{switchover.Failed, switchover.Running} {
		if v := again(state, 0); v["missing"] != true || v["percent"].(float64) >= 99 || v["percent"].(float64) == 0 || field(v["next"], "operation") == "switchOver" {
			t.Error(state, v["missing"], v["percent"], v["says"], v["next"])
		}
	}
	m.ask(switchover.Done)
	if v := m.stage("copy"); v["missing"] != nil || v["percent"] != 100.0 {
		t.Error(v["missing"], v["percent"])
	}

	// The entry that proves the domain comes first.
	code, no := m.do("POST", "/v0/switchover/switch", "admin", nil)
	if code != 409 || !strings.Contains(fmt.Sprint(field(no, "error")), "entry") {
		t.Fatal(code, no)
	}
	m.dns["mail._domainkey.nordlicht.example"] = []string{"v=DKIM1; k=rsa; p=KEY"}
	m.later(10 * time.Second) // whoever enters it sits there and waits for it to count
	if v := m.stage("copy"); v["proven"] != true || field(v["next"], "operation") != "switchOver" {
		t.Error(v["proven"], v["next"], v["says"])
	}
	m.ok("POST", "/v0/switchover/switch", nil)
	m.later(time.Second)
	m.stage("switch") // the last of it comes over first
	if m.boxes.domain == "nordlicht.example" {
		t.Error("the domain moved before the last mail came")
	}
	m.ask(switchover.Done)
	m.later(time.Minute)
	v2 = m.stage("trail")
	if m.boxes.domain != "nordlicht.example" {
		t.Error("mail domain:", m.boxes.domain)
	}
	if p := personIn(v2, "ben.koch@nordlicht.example"); p["invited"] == nil {
		t.Error("ben has no invite:", p)
	}

	// Late mail comes until the domain points here, and a week more.
	for _, e := range m.ask(switchover.Done)["errands"].([]any) {
		if e := e.(map[string]any); e["files"] != nil || e["dates"] != nil || e["mailbox"] == nil {
			t.Error("not only mail comes after the switch:", e)
		}
	}
	m.later(10 * 24 * time.Hour)
	m.stage("trail")
	m.dns["mx:nordlicht.example"] = []string{strings.TrimPrefix(mxOf(t, v2), "10 ")}
	m.later(2 * time.Minute)
	m.stage("trail")
	m.later(8 * 24 * time.Hour)
	v2 = m.stage("done")
	if v2["left"] != true || len(m.old.Apps()) != 0 {
		t.Error("the cell is still let in:", v2["left"], m.old.Apps())
	}
	if d := m.secret(); len(d["key"])+len(d["access"]) != 0 {
		t.Error("keys are left:", d)
	}
	if w := m.old.Writes()[wrote:]; !slices.Equal(w, []string{"DELETE graph.microsoft.com" + strings.TrimPrefix(w[0], "DELETE graph.microsoft.com")}) {
		t.Error("the move changed something there:", w)
	}
	if u := m.old.Unknown(); len(u) != 0 {
		t.Error("the fake does not know:", u)
	}
}

func mxOf(t *testing.T, v map[string]any) string {
	t.Helper()
	i := slices.IndexFunc(v["records"].([]any), func(r any) bool { return field(r, "type") == "MX" })
	if i < 0 {
		t.Fatal("no MX entry:", v["records"])
	}
	return field(v["records"].([]any)[i], "value").(string)
}

// "Bring us over from Google" in the console's chat: the agent starts it and
// reads all the person does, with the page; the command with its one-time
// code stays on the page (E-960).
func TestAgentLeadsTheMove(t *testing.T) {
	h := noFenceHarness(t, "")
	var talk cellv1.Task
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
		t.Fatal(err)
	}
	talk.Spec.Input = "Bring us over from Google."
	if err := h.kube.Update(t.Context(), &talk); err != nil {
		t.Fatal(err)
	}
	h.asked = talk.Spec.Input
	code, body := h.do("POST", "/v0/operations/startSwitchover", "agent", map[string]any{"body": map[string]any{"provider": "google"}})
	said, _ := json.Marshal(body)
	if page := "https://console." + h.server.Domain + "/move"; code != 200 || !strings.Contains(string(said), page) || !strings.Contains(string(said), "super administrator") {
		t.Fatalf("start: %d %s", code, said)
	}
	code, body = h.do("GET", "/v0/switchover", "agent", nil)
	if steps, _ := field(body, "move", "steps").([]any); code != 200 || len(steps) != 3 || field(body, "move", "connect", "script") != nil {
		t.Errorf("the agent reads it: %d %v", code, body)
	}
	if code, body = h.do("GET", "/v0/switchover", "admin", nil); code != 200 || field(body, "move", "connect", "script") == nil {
		t.Errorf("the page has the command: %d %v", code, body)
	}
}

// At Google a script makes the key and hands it in, once; the admin presses
// Authorize, and the rest is the same.
func TestMoveFromGoogle(t *testing.T) {
	m := movingOver(t)
	v := m.ok("POST", "/v0/switchover", map[string]any{"provider": "google"})
	script, _ := field(v, "move", "connect", "script").(string)
	if !strings.Contains(script, "https://api.example.org/v0/switchover/google") {
		t.Fatal(script)
	}
	run, err := m.server.lastSwitch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	hand := map[string]any{"admin": "anna.berger@nordlicht.example", "key": string(m.old.ServiceAccount())}
	if code, _ := m.do("PUT", "/v0/switchover/google", "wrong", hand); code != 401 {
		t.Error("anyone hands in a key:", code)
	}
	if code, v := m.do("PUT", "/v0/switchover/google", run.Pass, hand); code != 204 {
		t.Fatal(code, v)
	}
	if code, _ := m.do("PUT", "/v0/switchover/google", run.Pass, hand); code != 401 {
		t.Error("the command works twice:", code)
	}
	m.later(10 * time.Second)
	if v := m.stage("connect"); !strings.Contains(fmt.Sprint(field(v["connect"], "allow")), movefake.GoogleClientID) || v["trouble"] != nil {
		t.Error(v["connect"], v["trouble"])
	}
	m.old.Delegate(movefake.GoogleClientID, strings.Join(switchover.GoogleScopes, ","))
	m.later(10 * time.Second)
	m.stage("look")
	m.later(time.Second)
	m.stage("choose")
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	// Nothing is counted yet: it says what goes on, and not that nothing is here (E-1334, E-1337).
	reads := func(says, what, anna string) {
		t.Helper()
		v := m.stage("copy")
		if a := personIn(v, "anna.berger@nordlicht.example"); v["says"] != says || !strings.HasPrefix(v["what"].(string), what) || fmt.Sprint(a["says"]) != anna {
			t.Error(v["percent"], v["says"], v["what"], a["says"])
		}
	}
	reads("Getting ready to copy", "The accounts and mailboxes here are ready. Now the part that copies is starting. How long it takes shows as soon as", "Ready here, the copy comes next")
	m.later(21 * time.Minute)
	if v := m.stage("copy"); field(v["trouble"], "code") != "copy-not-started" {
		t.Error("a copy that never starts says nothing:", v["trouble"])
	}
	w := m.ask("")
	reads("Getting ready to copy", "The part that copies is looking through", "Ready here, the copy comes next")
	comes := func(here int64) {
		t.Helper()
		rep := switchover.Report{ID: w["id"].(string), Progress: map[string]switchover.Progress{"anna.berger@nordlicht.example": {Mail: &switchover.Part{State: switchover.Running, Read: here, Here: here}}}}
		if code, v := m.do("POST", "/v0/switchover/work", string(m.secret()["key"]), rep); code != 200 {
			t.Fatal(code, v)
		}
	}
	comes(0)
	reads("Copying has begun", "On the way right now: the mail of Anna Berger. How long", "<nil>")
	// What the start took says nothing about how fast the mail comes.
	m.later(4 * time.Minute)
	comes(1 << 40)
	if v := m.stage("copy"); !strings.HasPrefix(v["what"].(string), "About ") || strings.Contains(v["what"].(string), "hours") || !strings.HasSuffix(v["what"].(string), "On the way right now: the mail of Anna Berger.") {
		t.Error(v["percent"], v["what"])
	}
	if e := errandOf(w, "anna.berger@nordlicht.example"); e["folder"] != "Google Drive" || e["reader"] != "anna.berger@nordlicht.example" {
		t.Error(e)
	}

	// Stopped halfway: who is here stays, the key at Google is gone.
	m.ok("DELETE", "/v0/switchover", nil)
	if v := m.stage("done"); v["stopped"] != true || v["left"] != true {
		t.Error(v["stopped"], v["left"])
	}
	if _, ok := m.ident.users["anna.berger"]; !ok {
		t.Error("anna's account went with the move")
	}
	if code, _ := m.do("POST", "/v0/switchover/work", "x", switchover.Report{}); code != 401 {
		t.Error("the mover still gets work:", code)
	}
	m.ok("DELETE", "/v0/switchover", nil)
	if v := m.ok("GET", "/v0/switchover", nil); field(v, "move") != nil {
		t.Error("an ended move stays on the page:", v)
	}
	if w := m.old.Writes(); len(w) != 1 || !strings.HasPrefix(w[0], "DELETE iam.googleapis.com") {
		t.Error("the move changed something there:", w)
	}
}

// mute is an old provider that does not answer.
type mute struct{}

func (mute) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// A move ends also when nobody answers at the old provider: the page says
// that somebody removes the access there by hand.
func TestMoveEndsWithoutTheOldProvider(t *testing.T) {
	m := movingOver(t)
	m.starts()
	leaveFor = 50 * time.Millisecond
	t.Cleanup(func() { leaveFor = time.Minute })
	m.server.switching.provider = &switchover.Client{HTTP: &http.Client{Transport: mute{}}}
	// Kubernetes does nothing after the end of a request.
	m.server.Kube = interceptor.NewClient(m.server.Kube, interceptor.Funcs{Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return c.Patch(ctx, obj, patch, opts...)
	}})
	m.ok("DELETE", "/v0/switchover", nil)
	if v := m.stage("done"); v["stopped"] != true || v["left"] == true {
		t.Error(v["stopped"], v["left"])
	}
	if d := m.secret(); len(d["key"])+len(d["access"]) != 0 {
		t.Error("keys are left:", d)
	}
}

// starts begins a move from Microsoft and leaves it where people are chosen.
func (m *movingCell) starts() map[string]any {
	m.t.Helper()
	m.ok("POST", "/v0/switchover", map[string]any{"provider": "microsoft"})
	m.old.Approve()
	m.later(5 * time.Second)
	m.later(time.Second)
	return m.stage("choose")
}

// The app for the files is updated or stumbles while the files come: the move
// waits for it. It neither says that everything is here nor makes the app's
// volume larger once more.
func TestMoveWaitsForItsApp(t *testing.T) {
	m := movingOver(t)
	ctx := t.Context()
	change := func(f func(*cellv1.App)) {
		t.Helper()
		var app cellv1.App
		if err := m.kube.Get(ctx, client.ObjectKey{Name: "files"}, &app); err != nil {
			t.Fatal(err)
		}
		f(&app)
		if err := m.kube.Update(ctx, &app); err != nil {
			t.Fatal(err)
		}
	}
	size := resource.MustParse("1Gi")
	change(func(a *cellv1.App) {
		a.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", MountPath: "/data", Size: size}}
		a.Annotations[cellv1.AnnotationDAV] = `{"files":"/dav/{username}","volume":"data"}`
	})
	change(func(a *cellv1.App) { a.Status.Data = &cellv1.DataStatus{} })
	m.starts()
	if _, err := m.server.inSwitch(ctx, func(v *switchRun) error { v.person("anna.berger@nordlicht.example").FileBytes = 20 << 30; return nil }, switchChoose); err != nil {
		t.Fatal(err)
	}
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	grown := func() int {
		t.Helper()
		var crs cellv1.ChangeRequestList
		if err := m.kube.List(ctx, &crs); err != nil {
			t.Fatal(err)
		}
		return len(crs.Items)
	}
	if n := grown(); n != 1 {
		t.Fatalf("%d changes give the files room, want one", n)
	}
	change(func(a *cellv1.App) { a.Spec.Needs.Volumes[0].Size = resource.MustParse("40Gi") })
	m.later(time.Minute)

	change(func(a *cellv1.App) { a.Status.Phase = cellv1.PhaseUpdating })
	m.later(time.Minute)
	if e := errandOf(m.ask(switchover.Done), "anna.berger@nordlicht.example"); e["files"] != nil {
		t.Error("files go into an app that is being updated:", e)
	}
	m.later(time.Minute)
	if v := m.stage("copy"); v["here"] != nil || v["suggest"] != nil || field(v["app"], "name") != "files" {
		t.Error("while the app is updated:", v["says"], v["here"], v["app"], v["suggest"])
	}
	if code, _ := m.do("POST", "/v0/switchover/switch", "admin", nil); code != 409 {
		t.Error("switched without the files:", code)
	}

	change(func(a *cellv1.App) { a.Status.Phase = cellv1.PhaseReady })
	m.later(time.Minute)
	if e := errandOf(m.ask(switchover.Done), "anna.berger@nordlicht.example"); e["files"] == nil {
		t.Error("the files do not go on:", e)
	}
	m.later(time.Minute)
	if n := grown(); n != 1 {
		t.Errorf("%d changes give the files room, want the one", n)
	}
	if v := m.stage("copy"); v["here"] == nil {
		t.Error("everything came, and the page does not say so:", v["says"])
	}

	// Once it is removed, the move goes on without it.
	var app cellv1.App
	if err := m.kube.Get(ctx, client.ObjectKey{Name: "files"}, &app); err != nil {
		t.Fatal(err)
	}
	if err := m.kube.Delete(ctx, &app); err != nil {
		t.Fatal(err)
	}
	m.later(time.Minute)
	if v := m.stage("copy"); v["app"] != nil {
		t.Error("the app is gone:", v["app"])
	}
}

// No app here keeps files, so they stay where they are: at no stage does the
// move say that everything is here, or that the old contract can end. They come
// as soon as there is such an app, after the switch too, and until then the
// move does not end by itself (E-1457).
func TestMoveWithoutAnAppForFiles(t *testing.T) {
	m := movingOver(t)
	ctx := t.Context()
	var app cellv1.App
	if err := m.kube.Get(ctx, client.ObjectKey{Name: "files"}, &app); err != nil {
		t.Fatal(err)
	}
	gone := func() {
		t.Helper()
		if err := m.kube.Delete(ctx, app.DeepCopy()); err != nil {
			t.Fatal(err)
		}
	}
	comes := func(phase cellv1.Phase) {
		t.Helper()
		a := app.DeepCopy()
		a.ResourceVersion, a.Status.Phase = "", phase
		if err := m.kube.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	// reads checks what a person and their assistant read of the move.
	reads := func(stage, says, what, next string) map[string]any {
		t.Helper()
		v := m.stage(stage)
		op, _ := field(v["next"], "operation").(string)
		if v["filesThere"] != true || v["says"] != says || !strings.Contains(v["what"].(string), what) || op != next {
			t.Errorf("%s: %q, %q, next %v, files there: %v", stage, v["says"], v["what"], v["next"], v["filesThere"])
		}
		return v
	}
	const still = "The files are still at Microsoft 365"
	m.server.Catalog = appcatalog.FS
	gone()
	m.starts()
	reads("choose", "3 people and 2 shared mailboxes can come along", "The files come along once there is an app here that keeps them.", "copySwitchover")
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	m.ask(switchover.Done)
	m.later(time.Minute)
	v := reads("copy", "Everything but the files is here", still+", since no app here keeps files yet.", "installApp")
	if v["here"] == nil || v["percent"].(float64) >= 100 || field(v["suggest"], "name") != "nextcloud" {
		t.Error("here:", v["here"], v["percent"], "%, suggested:", v["suggest"])
	}
	if p := personIn(v, "anna.berger@nordlicht.example"); p["state"] != "waiting" || p["says"] != "The mail is here. The files wait for an app here." {
		t.Error(p["state"], p["says"])
	}

	// While one is being set up, nobody is asked for one more.
	comes(cellv1.PhaseInstalling)
	reads("copy", "Everything but the files is here", still+". They follow by themselves once Notes runs.", "")
	gone()

	// It runs, and not one file is in it yet: also between two looks of the
	// platform nobody reads that everything is here. The next look takes it.
	comes(cellv1.PhaseReady)
	v = reads("copy", "Everything but the files is here", still, "")
	if p := personIn(v, "anna.berger@nordlicht.example"); p["state"] != "waiting" || p["says"] != "The mail is here. The files wait for Notes." {
		t.Error(p["state"], p["says"])
	}
	m.later(5 * time.Second)
	if v := m.stage("copy"); v["here"] != nil || v["filesThere"] != nil || !strings.HasSuffix(v["says"].(string), "% is here") {
		t.Error("it waits a minute before it takes the app:", v["here"], v["filesThere"], v["says"])
	}
	if e := errandOf(m.ask(""), "anna.berger@nordlicht.example"); e["files"] != "/dav/anna.berger" {
		t.Error("her files do not come:", e)
	}
	gone()
	m.later(time.Minute)

	// They switch without the files. The entries for the mail come first, then the app.
	m.dns["mail._domainkey.nordlicht.example"] = []string{"v=DKIM1; k=rsa; p=KEY"}
	m.later(2 * time.Minute)
	m.ok("POST", "/v0/switchover/switch", nil)
	m.later(time.Second)
	m.ask(switchover.Done)
	m.later(time.Minute)
	v = reads("trail", "Now send your mail here", still, "")
	m.dns["mx:nordlicht.example"] = []string{strings.TrimPrefix(mxOf(t, v), "10 ")}
	m.later(2 * time.Minute)
	m.later(10 * 24 * time.Hour)
	reads("trail", "Your company works here now", still, "installApp")

	// Ended by hand it is still said, and what brings them now.
	kept, err := m.server.lastSwitch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ended := *kept
	now := m.server.now()
	ended.Ended, ended.Stage, ended.Left = &now, switchDone, true
	seen, err := m.server.viewSwitch(ctx, &ended, true)
	if err != nil {
		t.Fatal(err)
	}
	if !seen.FilesThere || seen.Percent >= 100 || seen.Says != "The move is done, but the files are still at Microsoft 365" || strings.Contains(seen.What, "You can end the contract") || seen.Next == nil || seen.Next.Operation != "installApp" {
		t.Errorf("%q, %q, %v", seen.Says, seen.What, seen.Next)
	}

	// The app comes, and the files with it.
	comes(cellv1.PhaseReady)
	m.later(time.Minute)
	if v := m.stage("trail"); v["filesThere"] != nil || !strings.Contains(v["what"].(string), "The files are on their way into Notes.") {
		t.Error(v["filesThere"], v["what"])
	}
	w := m.ask(switchover.Done)
	if e := errandOf(w, "anna.berger@nordlicht.example"); e["files"] != "/dav/anna.berger" {
		t.Error("her files do not come after the switch:", e)
	}
	if e := errandOf(w, "s-vertrieb"); e["files"] == nil {
		t.Error("nor do the team's:", e)
	}
	m.later(time.Minute)
	if v := m.stage("done"); v["filesThere"] != nil || v["percent"] != 100.0 || !strings.Contains(v["what"].(string), "You can end the contract") {
		t.Error(v["filesThere"], v["percent"], v["what"])
	}
}

// Ben may not open the app for files, so his files stay where they are, and
// the move says so to the end.
func TestMoveWithoutBensFiles(t *testing.T) {
	m := movingOver(t)
	delete(m.ident.access, [2]string{"ben.koch", "files"})
	m.starts()
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	m.later(time.Minute)
	m.ask(switchover.Done)
	m.later(time.Minute)
	if v := m.stage("copy"); v["says"] != "Almost everything is here" || !strings.Contains(v["what"].(string), "Still at Microsoft 365: the files of Ben Koch.") || field(v["next"], "operation") != "updateApp" {
		t.Error(v["says"], v["what"], v["next"])
	}
	m.dns["mail._domainkey.nordlicht.example"] = []string{"v=DKIM1; k=rsa; p=KEY"}
	m.later(2 * time.Minute)
	m.ok("POST", "/v0/switchover/switch", nil)
	m.later(time.Second)
	m.ask(switchover.Done)
	m.later(time.Minute)
	m.stage("trail")
	v := field(m.ok("POST", "/v0/switchover/finish", nil), "move")
	if field(v, "says") != "The move is done, but not all of it came over" || !strings.HasPrefix(field(v, "what").(string), "Still at Microsoft 365: the files of Ben Koch.") || field(v, "next", "operation") != "startSwitchover" {
		t.Error(field(v, "says"), field(v, "what"), field(v, "next"))
	}
}

// A cell without a mail server of its own: no entry has to prove a domain, so
// the switch is offered once everything is here, and the mail that stays where
// it is takes no room.
func TestMoveWithoutMail(t *testing.T) {
	m := movingOver(t)
	m.server.Mailboxes = nil
	m.starts()
	v, err := m.server.lastSwitch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if hasMail(v) || v.mailRoom() != 0 || v.fileRoom() == 0 {
		t.Errorf("mail comes along: %v, room for %d bytes of it, %d of files", hasMail(v), v.mailRoom(), v.fileRoom())
	}
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	m.ask(switchover.Done)
	m.later(time.Minute)
	if v := m.stage("copy"); v["here"] == nil || field(v["next"], "operation") != "switchOver" || v["proven"] != true {
		t.Errorf("here %v, next %v, proven %v", v["here"], v["next"], v["proven"])
	}
}

// Microsoft does not answer once while the admin types the code: the code
// still works there, so it stays.
func TestMoveKeepsItsCode(t *testing.T) {
	m := movingOver(t)
	code := field(m.ok("POST", "/v0/switchover", map[string]any{"provider": "microsoft"}), "move", "connect", "code")
	old := m.server.switching.provider
	for name, h := range map[string]http.HandlerFunc{
		"no answer":   func(http.ResponseWriter, *http.Request) { panic("no answer") },
		"overwhelmed": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
	} {
		srv := httptest.NewUnstartedServer(h)
		srv.Config.ErrorLog = log.New(io.Discard, "", 0)
		srv.Start()
		m.server.switching.provider = &switchover.Client{HTTP: &http.Client{Transport: toServer(srv.Listener.Addr().String())}}
		m.later(5 * time.Second)
		srv.Close()
		if v := m.stage("connect"); field(v["connect"], "code") != code || !strings.Contains(fmt.Sprint(v["trouble"]), "tries again by itself") {
			t.Errorf("%s: code %v, not %v; %v", name, field(v["connect"], "code"), code, v["trouble"])
		}
	}
	m.server.switching.provider = old
	m.later(5 * time.Second)
	if v := m.stage("connect"); v["trouble"] != nil {
		t.Error("it answers again:", v["trouble"])
	}
	m.old.Approve()
	m.later(5 * time.Second)
	m.stage("look")
}

// toServer reaches the server at this address whatever host a request names.
type toServer string

func (a toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = "http", string(a)
	return http.DefaultTransport.RoundTrip(r)
}

// Whoever has an account here already keeps it, and a name somebody else has
// goes to nobody new.
func TestMoveMeetsPeople(t *testing.T) {
	m := movingOver(t)
	m.ident.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben Koch", Email: "ben.koch@nordlicht.example", Active: true}
	m.ident.users["anna.berger"] = keycloak.User{UID: "uid-other", Username: "anna.berger", Name: "Anna Bergmann", Email: "anna@elsewhere.example", Active: true}
	m.ident.users["clara"] = keycloak.User{UID: "uid-clara", Username: "clara", Name: "Clara", Email: "clara.vogt@nordlicht.example"}
	m.ident.access[[2]string{"ben", "files"}] = true
	m.ok("POST", "/v0/switchover", map[string]any{"provider": "microsoft"})
	m.old.Approve()
	m.later(5 * time.Second)
	m.later(time.Second)
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	v := m.stage("copy")
	if p := personIn(v, "ben.koch@nordlicht.example"); p["username"] != "ben" || p["had"] != true {
		t.Error("ben:", p)
	}
	if !slices.Contains(m.boxes.aliases["ben"], "ben.koch") {
		t.Error("mail to ben's old address:", m.boxes.aliases)
	}
	if p := personIn(v, "anna.berger@nordlicht.example"); p["username"] == "anna.berger" || p["username"] == nil {
		t.Error("anna got somebody else's name:", p)
	}
	if p := personIn(v, "clara.vogt@nordlicht.example"); p["state"] != "trouble" || field(p["trouble"], "error") != "clara is locked here" {
		t.Error("clara:", p)
	}
	// Unlocked, the platform sees it by itself.
	u := m.ident.users["clara"]
	u.Active = true
	m.ident.users["clara"] = u
	m.later(2 * time.Minute)
	if p := personIn(m.stage("copy"), "clara.vogt@nordlicht.example"); p["trouble"] != nil || p["username"] != "clara" {
		t.Error("clara:", p)
	}
}

// Before any move the platform says where the company is today, by the mail
// servers of the admin's own address; a private mailbox is no company.
func TestMoveKnowsWhereTheCompanyIs(t *testing.T) {
	m := movingOver(t)
	m.dns["mx:nordlicht.example"] = []string{"nordlicht-example.mail.protection.outlook.com"}
	m.dns["mx:gmail.com"] = []string{"gmail-smtp-in.l.google.com"}
	m.dns["mx:acme.example"] = []string{"smtp.google.com"}
	m.dns["mx:elsewhere.example"] = []string{"mx00.ionos.de"}
	for address, want := range map[string]any{"anna@nordlicht.example": "microsoft", "anna@acme.example": "google", "anna@gmail.com": nil, "anna@elsewhere.example": nil, "": nil} {
		u := m.ident.users["admin-user"]
		u.Email = address
		m.ident.users["admin-user"] = u
		if v := m.ok("GET", "/v0/switchover", nil); field(v, "found") != want {
			t.Errorf("%s: %v, want %v", address, field(v, "found"), want)
		}
	}
	m.ok("POST", "/v0/switchover", map[string]any{"provider": "microsoft"})
	if v := m.ok("GET", "/v0/switchover", nil); field(v, "found") != nil {
		t.Error("it still looks for one while a move is under way:", v)
	}
}

// Not one file arrives in the app that keeps them: the move says how much is
// really here and what the files wait for, never "almost everything" (E-1339).
func TestMoveSaysWhatItWaitsFor(t *testing.T) {
	m := movingOver(t)
	m.starts()
	m.ok("POST", "/v0/switchover/copy", nil)
	m.later(time.Second)
	m.later(time.Minute)
	w, at := m.ask(""), m.clock
	rep := switchover.Report{ID: w["id"].(string), Progress: map[string]switchover.Progress{}}
	for _, e := range w["errands"].([]any) {
		e := e.(map[string]any)
		p := switchover.Progress{}
		if e["mailbox"] != nil {
			p.Mail = &switchover.Part{State: switchover.Done, Read: 40, Here: 40, Round: 1, At: &at}
		}
		if e["files"] != nil {
			p.Files = &switchover.Part{State: switchover.Failed, Raw: "405 Method Not Allowed", Round: 1, At: &at}
		}
		rep.Progress[e["key"].(string)] = p
	}
	if code, v := m.do("POST", "/v0/switchover/work", string(m.secret()["key"]), rep); code != 200 {
		t.Fatal(code, v)
	}
	m.later(time.Minute)
	v := m.stage("copy")
	n := v["percent"].(float64)
	if n < 20 || n > 80 || v["says"] != fmt.Sprintf("%d %% is here", int(n)) || !strings.HasPrefix(v["what"].(string), "All mail is here. No file has arrived in ") || v["waitsFor"] == nil {
		t.Error(n, v["says"], v["what"], v["waitsFor"])
	}
	if a := personIn(v, "anna.berger@nordlicht.example"); a["state"] != "waiting" || !strings.HasPrefix(fmt.Sprint(a["says"]), "The mail is here. The files wait for ") {
		t.Error(a["state"], a["says"])
	}
	if v["trouble"] != nil {
		t.Error("trouble after a minute:", v["trouble"])
	}

	// The app does not run: that is why.
	phase := func(p cellv1.Phase) {
		t.Helper()
		var app cellv1.App
		if err := m.kube.Get(t.Context(), client.ObjectKey{Name: "files"}, &app); err != nil {
			t.Fatal(err)
		}
		app.Status.Phase = p
		if err := m.kube.Update(t.Context(), &app); err != nil {
			t.Fatal(err)
		}
	}
	phase(cellv1.PhaseUpdating)
	if v := m.stage("copy"); !strings.Contains(v["what"].(string), "which does not run right now") {
		t.Error(v["what"])
	}
	phase(cellv1.PhaseReady)

	m.later(21 * time.Minute)
	m.ask("")
	if v := m.stage("copy"); field(v["trouble"], "code") != "files-stand" || field(v["trouble"], "raw") != "405 Method Not Allowed" {
		t.Error("files that never arrive say nothing:", v["trouble"])
	}
}

// What is left of a move is never no minutes at all.
func TestSpell(t *testing.T) {
	for d, want := range map[time.Duration]string{
		119 * time.Second: "a minute", 2 * time.Minute: "5 minutes", 149 * time.Second: "5 minutes", 8 * time.Minute: "10 minutes",
		89 * time.Minute: "90 minutes", 2 * time.Hour: "2 hours", 48 * time.Hour: "2 days",
	} {
		if got := spell(d); got != want {
			t.Errorf("%v is %q, want %q", d, got, want)
		}
	}
}
