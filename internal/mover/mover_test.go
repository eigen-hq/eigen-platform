package mover

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// dav is a small calendar server: enough of WebDAV for a copy to read from
// it and write to it.
type dav struct {
	home string // of this server, as a principal's home set
	// at is what stands at a path, tags its version, made the collections.
	at, tags map[string]string
	made     map[string]bool
	n        int
	puts     []string
	refuse   func(path string) int
	silent   bool // about the version it made of what was put
}

func (d *dav) put(p, body string) {
	d.n++
	d.at[p], d.tags[p] = body, fmt.Sprintf("%q", fmt.Sprint("v", d.n))
}

func (d *dav) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch r.Method {
	case "PROPFIND":
		say := func(href, prop string) string {
			return `<d:response><d:href>` + href + `</d:href><d:propstat><d:prop>` + prop + `</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
		}
		var out string
		switch {
		case strings.HasPrefix(p, "/.well-known/"):
			http.Redirect(w, r, "/dav/", http.StatusMovedPermanently)
			return
		case p == "/dav/":
			out = say(p, `<d:current-user-principal><d:href>/dav/principals/me/</d:href></d:current-user-principal>`)
		case p == "/dav/principals/me/":
			out = say(p, `<c:calendar-home-set><d:href>`+d.home+`</d:href></c:calendar-home-set><a:addressbook-home-set><d:href>/books/</d:href></a:addressbook-home-set>`)
		default:
			for c := range d.made {
				if c == p || path.Dir(strings.TrimSuffix(c, "/"))+"/" == p {
					out += say(c, `<d:displayname>Work &amp; more</d:displayname><d:resourcetype><d:collection/><c:calendar/></d:resourcetype>`)
				}
			}
			for f, tag := range d.tags {
				if path.Dir(f)+"/" == p || f == p {
					out += say(f, `<d:getetag>`+strings.ReplaceAll(tag, `"`, "&quot;")+`</d:getetag>`)
				}
			}
			if out == "" {
				http.NotFound(w, r)
				return
			}
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:a="urn:ietf:params:xml:ns:carddav">`+out+`</d:multistatus>`)
	case "MKCALENDAR":
		if d.made[p] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		d.made[p] = true
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		_, _ = io.WriteString(w, d.at[p])
	case http.MethodPut:
		if d.refuse != nil && d.refuse(p) != 0 {
			w.WriteHeader(d.refuse(p))
			return
		}
		tag, there := d.tags[p]
		if r.Header.Get("If-None-Match") == "*" && there || r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != tag {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		body, _ := io.ReadAll(r.Body)
		d.put(p, string(body))
		d.puts = append(d.puts, p)
		if !d.silent {
			w.Header().Set("Etag", d.tags[p])
		}
		w.WriteHeader(http.StatusCreated)
	}
}

func event(name string) string {
	return "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:" + name + "\r\nATTENDEE;CN=Ben:mailto:ben@example.com\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

// Appointments come once, follow a change at the source, and never overwrite
// or bring back what a person changed or removed here since.
func TestDatesComeOnceAndStayTheirs(t *testing.T) {
	const from = "/dav/cal/anna@example.com/7/"
	src := &dav{at: map[string]string{}, tags: map[string]string{}, made: map[string]bool{from: true, "/dav/cal/anna@example.com/empty/": true}}
	dst := &dav{home: "/cal/anna/", at: map[string]string{}, tags: map[string]string{}, made: map[string]bool{}}
	for _, n := range []string{"one", "two", "three", "odd"} {
		src.put(from+n+".ics", event(n))
	}
	dst.refuse = func(p string) int {
		if strings.HasSuffix(p, "odd.ics") {
			return http.StatusUnsupportedMediaType
		}
		return 0
	}
	a, b := httptest.NewServer(src), httptest.NewServer(dst)
	defer a.Close()
	defer b.Close()
	brought := map[string]string{}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }} // as internal/program/mover's
	run := func() switchover.Part {
		t.Helper()
		var p switchover.Part
		d := &davCopy{http: client, from: davPlace{base: a.URL}, to: davPlace{base: b.URL}, part: &p, brought: brought}
		if err := d.all(t.Context(), davKinds[0], "anna@example.com"); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := run()
	if p.Events != 3 || p.LeftOver != 1 || !slices.Equal(p.Left, []string{"odd"}) || len(dst.puts) != 3 {
		t.Fatalf("%+v, written %v", p, dst.puts)
	}
	to := "/cal/anna/moved-7/"
	if !dst.made[to] || len(dst.made) != 1 {
		t.Error("calendars here:", dst.made)
	}
	if !strings.Contains(dst.at[to+"one.ics"], "ATTENDEE;SCHEDULE-AGENT=NONE;CN=Ben:") {
		t.Error("the app would write to the guests:", dst.at[to+"one.ics"])
	}

	// Theirs by now: one is changed here, two is removed here. Three changes there.
	dst.puts = nil
	dst.put(to+"one.ics", "mine")
	delete(dst.at, to+"two.ics")
	delete(dst.tags, to+"two.ics")
	src.put(from+"one.ics", event("one, later"))
	src.put(from+"two.ics", event("two, later"))
	src.put(from+"three.ics", event("three, later"))
	if p = run(); p.Events != 3 || dst.at[to+"one.ics"] != "mine" || dst.at[to+"two.ics"] != "" || !strings.Contains(dst.at[to+"three.ics"], "three, later") {
		t.Errorf("%+v %v", p, dst.at)
	}
	dst.puts = nil
	if run(); len(dst.puts) != 0 {
		t.Error("nothing changed, and it writes again:", dst.puts)
	}
}

func TestWhatPeopleCallAnEntry(t *testing.T) {
	for raw, want := range map[string]string{
		"BEGIN:VEVENT\r\nSUMMARY;LANGUAGE=de:Jour fixe: Plan\r\n": "Jour fixe: Plan",
		"BEGIN:VCARD\nFN:Ben Koch\n":                              "Ben Koch",
		"BEGIN:VCARD\n":                                           "an entry without a name",
	} {
		if got := summary([]byte(raw)); got != want {
			t.Errorf("%q: %q", raw, got)
		}
	}
}

// Vandelay may fill mailboxes and nothing else: what it wants to change of
// the server's own settings is answered and never done.
func TestSettingsStayAsTheyAre(t *testing.T) {
	raw := settle([]byte(`{"using":[],"methodCalls":[["x:Settings/set",{"accountId":"a","create":{"k1":{}},"update":{"s1":{}},"destroy":["d1"]},"0"]]}`))
	var v struct {
		Calls [][3]json.RawMessage `json:"methodResponses"`
	}
	if err := json.Unmarshal(raw, &v); err != nil || len(v.Calls) != 1 {
		t.Fatal(err, string(raw))
	}
	if s := string(v.Calls[0][1]); string(v.Calls[0][0]) != `"x:Settings/set"` || !strings.Contains(s, `"k1":{"id":"settled-`) || !strings.Contains(s, `"updated":{"s1":null}`) || !strings.Contains(s, `"destroyed":["d1"]`) || string(v.Calls[0][2]) != `"0"` {
		t.Error(string(raw))
	}
	for _, through := range []string{`{"methodCalls":[["Email/import",{},"0"]]}`, `{"methodCalls":[["x:Settings/get",{},"0"]]}`, `not json "x:`} {
		if got := settle([]byte(through)); got != nil {
			t.Errorf("%s: %s", through, got)
		}
	}
}

func TestReportOfTheMailTool(t *testing.T) {
	got, err := readReport([]byte(`{"accounts":[
		{"address":"Anna@example.com","state":{"type":"synced"},"times":{"last_import_at":"2026-12-24T01:00:00Z","last_delta_at":"2026-12-24T02:00:00Z"},
		 "import":{"types":[{"type":"email","archived":12,"failed":1}]},"export":{"types":[{"type":"email","created":9,"skipped":2,"failed":1},{"type":"calendarevent","created":4},{"type":"contactcard","skipped":3}]}},
		{"address":"ben@example.com","state":{"type":"selected"}},
		{"address":"clara@example.com","state":{"type":"importing"},"failure":{"kind":"auth","text":"no"}}]}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	a := got["anna@example.com"]
	if a == nil || a.State != switchover.Done || a.Read != 12 || a.Here != 11 || a.Events != 4 || a.Contacts != 3 || a.LeftOver != 2 || a.Round != 3 || a.At == nil || a.At.Hour() != 2 {
		t.Errorf("anna: %+v", a)
	}
	if b, c := got["ben@example.com"], got["clara@example.com"]; b.State != switchover.Waiting || c.State != switchover.Failed || c.Raw != "auth: no" {
		t.Errorf("ben %+v, clara %+v", b, c)
	}
	if _, err := readReport([]byte("panic: "), 1); err == nil {
		t.Error("a broken report reads as nobody")
	}
}

// The plan names only the mailboxes of the errands and lets the tool make or
// switch nothing; no secret stands in it.
func TestPlanOfTheMailTool(t *testing.T) {
	m := &Mover{Dir: t.TempDir(), Secrets: t.TempDir(), Key: "key"}
	w := &switchover.Work{Domain: "cell.example", Errands: []switchover.Errand{{Key: "anna@example.com", Mailbox: "anna"}, {Key: "drive-1", Files: "/dav/anna", Team: true}},
		Access: switchover.Access{Provider: switchover.Microsoft, Tenant: "t", ClientID: "c", ClientSecret: "very-secret"}}
	text, env, err := m.plan(w, "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"address = \"anna@example.com\"\ntarget = \"anna@cell.example\"", "mode = \"none\"", "passwords = \"external\"", "aliases = false", "lists_and_groups = false", "files = false"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "very-secret") || strings.Contains(text, "drive-1") || !slices.Contains(env, "SOURCE_SECRET=very-secret") {
		t.Error(text, env)
	}
	if list, err := os.ReadFile(filepath.Join(m.Secrets, "accounts.csv")); err != nil || string(list) != "address\nanna@example.com\n" {
		t.Errorf("%q %v", list, err)
	}
}

// What rclone says becomes a count, and the names of what stays behind.
func TestFilesCountAndNameWhatStays(t *testing.T) {
	tool := filepath.Join(t.TempDir(), "rclone")
	script := `#!/bin/sh
cat >&2 <<'END'
{"level":"info","msg":"Copied (new)","object":"a.txt"}
{"level":"error","msg":"Failed to copy: 500","object":"late.txt"}
{"level":"info","msg":"No export formats found for \"application/vnd.google-apps.form\"","object":"Survey"}
{"level":"notice","msg":"","stats":{"bytes":300,"checks":4,"transfers":2}}
{"level":"info","msg":"Copied (new)","object":"late.txt"}
END
`
	if err := os.WriteFile(tool, []byte(script), 0o700); err != nil { //nolint:gosec // a program has to run
		t.Fatal(err)
	}
	var told []int64
	p, err := (&Mover{Rclone: tool}).copyFiles(t.Context(), "conf", t.TempDir(), "OneDrive", func(p switchover.Part) { told = append(told, p.Here) })
	if err != nil || p.Here != 6 || p.Bytes != 300 || !slices.Equal(p.Left, []string{"Survey"}) || p.LeftOver != 1 || !slices.Equal(told, []int64{6}) {
		t.Errorf("%+v %v %v", p, told, err)
	}
	if err := os.WriteFile(tool, []byte("#!/bin/sh\necho '{\"level\":\"critical\",\"msg\":\"no way in\"}' >&2\nexit 1\n"), 0o700); err != nil { //nolint:gosec // a program has to run
		t.Fatal(err)
	}
	if _, err := (&Mover{Rclone: tool}).copyFiles(t.Context(), "conf", t.TempDir(), "OneDrive", func(switchover.Part) {}); err == nil || !strings.Contains(err.Error(), "no way in") {
		t.Error(err)
	}
}

// An entry whose version here nobody knows is never written over: one that
// stood here before the first run, and one the app took without saying which
// version it made of it.
func TestDatesOfAnUnknownVersionStayTheirs(t *testing.T) {
	const from, to = "/dav/cal/anna@example.com/7/", "/cal/anna/moved-7/"
	src := &dav{at: map[string]string{}, tags: map[string]string{}, made: map[string]bool{from: true}}
	dst := &dav{home: "/cal/anna/", at: map[string]string{}, tags: map[string]string{}, made: map[string]bool{to: true}, silent: true}
	a, b := httptest.NewServer(src), httptest.NewServer(dst)
	defer a.Close()
	defer b.Close()
	brought := map[string]string{}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	run := func(version string) {
		t.Helper()
		for _, n := range []string{"here", "new"} {
			src.put(from+n+".ics", event(n+version))
		}
		var p switchover.Part
		d := &davCopy{http: client, from: davPlace{base: a.URL}, to: davPlace{base: b.URL}, part: &p, brought: brought}
		if err := d.all(t.Context(), davKinds[0], "anna@example.com"); err != nil || p.Events != 2 {
			t.Fatalf("%+v %v", p, err)
		}
	}
	dst.put(to+"here.ics", "mine")
	run(" 1")
	run(" 2")
	if dst.at[to+"here.ics"] != "mine" {
		t.Error("written over what stood here before:", dst.at[to+"here.ics"])
	}
	if !strings.Contains(dst.at[to+"new.ics"], "new 2") {
		t.Error("the change at the source did not come:", dst.at[to+"new.ics"])
	}
	dst.put(to+"new.ics", "mine")
	run(" 3")
	run(" 4")
	if dst.at[to+"new.ics"] != "mine" {
		t.Error("written over what a person changed here:", dst.at[to+"new.ics"])
	}
}
