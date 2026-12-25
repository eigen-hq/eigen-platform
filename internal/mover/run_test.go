package mover

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// platform is the platform API as the mover sees it: it hands out the work
// and stands before the person's app.
type platform struct {
	app http.Handler

	mu   sync.Mutex
	work *switchover.Work
	last switchover.Report
	as   map[string]bool // the errands whose app was asked
}

func (p *platform) give(w *switchover.Work) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.work = w
}

func (p *platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer mover-key" || r.Method != http.MethodPost {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/v0/switchover/work":
		p.mu.Lock()
		defer p.mu.Unlock()
		p.last = switchover.Report{}
		_ = json.NewDecoder(r.Body).Decode(&p.last)
		if p.work == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(p.work)
	case "/v0/switchover/app":
		p.mu.Lock()
		p.as[r.Header.Get(switchover.ErrandHeader)] = true
		p.mu.Unlock()
		in := r.Clone(r.Context())
		in.Method = r.Header.Get(switchover.MethodHeader)
		in.URL, _ = url.Parse(r.Header.Get(switchover.PathHeader))
		p.app.ServeHTTP(w, in)
	}
}

// until waits for a report that says what ok looks for.
func (p *platform) until(t *testing.T, what string, ok func(switchover.Report) bool) switchover.Report {
	t.Helper()
	var last switchover.Report
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		p.mu.Lock()
		last = p.last
		p.mu.Unlock()
		if ok(last) {
			return last
		}
	}
	raw, _ := json.Marshal(last)
	t.Fatalf("never: %s; the last word was %s", what, raw)
	return last
}

// program writes a shell script that stands in for one of the two tools.
func program(t *testing.T, script string) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(at, []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // a program has to run
		t.Fatal(err)
	}
	return at
}

// mailTool answers as Vandelay does; run is what it does when it copies.
func mailTool(run string) string {
	return `shift
case "$*" in
init*) mkdir -p "$3" && : > "$3/state.sqlite" ;;
*" report "*) mkdir -p "$2/reports"; cat > "$2/reports/1.json" <<'END'
{"accounts":[{"address":"anna@example.com","state":{"type":"synced"},"times":{"last_import_at":"2026-12-24T01:00:00Z"},
"import":{"types":[{"type":"email","archived":12}]},"export":{"types":[{"type":"email","created":12}]}},
{"address":"left@example.com","state":{"type":"synced"}}]}
END
;;
*) ` + run + ` ;;
esac
`
}

const untilStopped = `trap 'exit 0' TERM; while :; do sleep 0.05; done`

func testMover(t *testing.T, p *platform, mail http.Handler, vandelay, rclone string) *Mover {
	t.Helper()
	api, server := httptest.NewServer(p), httptest.NewServer(mail)
	t.Cleanup(api.Close)
	t.Cleanup(server.Close)
	at := func(s string) *url.URL { u, _ := url.Parse(s); return u }
	return &Mover{API: at(api.URL), Key: "mover-key", Mail: at(server.URL), MailPassword: "mail-secret", Front: "127.0.0.1:0",
		Dir: t.TempDir(), Secrets: t.TempDir(), Vandelay: program(t, vandelay), Rclone: program(t, rclone),
		HTTP: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, // as internal/program/mover's
		Log:  slog.New(slog.DiscardHandler), Hour: 30 * time.Second}
}

func start(t *testing.T, m *Mover) (stop func()) {
	t.Helper()
	ctx, end := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := m.Run(ctx); err != nil {
			t.Error(err)
		}
	}()
	return func() { end(); <-done }
}

// A whole move: mail, files and appointments of a person arrive, the platform
// hears of each, once more when it asks, and nothing runs on after its end.
func TestMoverMovesAPerson(t *testing.T) {
	const from = "/dav/cal/anna@cell.example/7/"
	mail := &dav{at: map[string]string{}, tags: map[string]string{}, made: map[string]bool{from: true}}
	mail.put(from+"one.ics", event("one"))
	mail.made["/dav/card/anna@cell.example/none/"] = true
	app := &dav{home: "/cal/anna/", at: map[string]string{}, tags: map[string]string{}, made: map[string]bool{}}
	p := &platform{app: app, as: map[string]bool{}}
	runs := filepath.Join(t.TempDir(), "runs")
	m := testMover(t, p, mail, mailTool(`echo "$TARGET_PASSWORD" >> `+runs+`; `+untilStopped),
		`case "$1" in obscure) cat ;; copy) cp "$5" `+runs+`.conf; echo '{"msg":"","stats":{"bytes":300,"checks":1,"transfers":2}}' >&2 ;; esac`)
	work := switchover.Work{ID: "one", Domain: "cell.example", Round: 1,
		Access:  switchover.Access{Provider: switchover.Microsoft, Tenant: "t", ClientID: "c", ClientSecret: "s"},
		Errands: []switchover.Errand{{Key: "anna@example.com", Mailbox: "anna", Files: "/files/anna/", Folder: "OneDrive", Vendor: "nextcloud", Drive: "d1", Dates: true}}}
	p.give(&work)
	stop := start(t, m)
	defer stop()

	all := func(round int) func(switchover.Report) bool {
		return func(r switchover.Report) bool {
			a := r.Progress["anna@example.com"]
			for _, x := range []*switchover.Part{a.Mail, a.Files, a.Dates} {
				if x == nil || x.State != switchover.Done || x.Round < round {
					return false
				}
			}
			return true
		}
	}
	r := p.until(t, "all of anna's is here", all(1))
	a := r.Progress["anna@example.com"]
	if r.ID != "one" || r.Trouble != "" || a.Mail.Here != 12 || a.Files.Here != 3 || a.Files.Bytes != 300 || a.Dates.Events != 1 {
		t.Errorf("%+v: mail %+v, files %+v, dates %+v", r, a.Mail, a.Files, a.Dates)
	}
	if len(r.Progress) != 1 {
		t.Error("it tells of a mailbox that does not come along:", r.Progress)
	}
	if !p.as["anna@example.com"] || app.at["/cal/anna/moved-7/one.ics"] == "" {
		t.Error("the appointment is not in her app:", app.at)
	}
	conf, _ := os.ReadFile(runs + ".conf")
	for _, want := range []string{"/files/anna\n", "vendor = nextcloud", "user = anna@example.com", "drive_id = d1", "drive_type = business"} {
		if !strings.Contains(string(conf), want) {
			t.Errorf("rclone's config has no %q:\n%s", want, conf)
		}
	}
	if ran, _ := os.ReadFile(runs); len(ran) == 0 || strings.Contains(string(ran), "mail-secret") {
		t.Errorf("the mail tool was handed %q", ran)
	}

	// The platform asks for everything once more.
	again := work
	again.Round = 2
	p.give(&again)
	p.until(t, "everything once more", all(2))

	// The move ends: what ran stops, and what it kept stays until another one.
	p.give(nil)
	time.Sleep(200 * time.Millisecond)
	stop()
	if _, err := os.Stat(filepath.Join(m.Dir, "mail", "state.sqlite")); err != nil {
		t.Error("the mail's state is gone with the restart:", err)
	}
	if err := m.begin("one"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "mail", "state.sqlite")); err != nil {
		t.Error("the same move starts anew:", err)
	}
	if err := m.begin("two"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "mail")); !os.IsNotExist(err) {
		t.Error("another move finds the mail of the one before:", err)
	}
}

// Why no mail comes at all reaches the platform in the tool's words, and a
// provider that hands over no files fails that person alone.
func TestMoverSaysWhatStandsStill(t *testing.T) {
	none := http.NotFoundHandler()
	p := &platform{app: none, as: map[string]bool{}}
	m := testMover(t, p, none, `case "$2" in init) mkdir -p "$4" && : > "$4/state.sqlite" ;; *) echo "task 3 failed: the access was refused"; `+untilStopped+` ;; esac`,
		`case "$1" in obscure) cat ;; *) echo '{"level":"error","msg":"no way in"}' >&2; exit 1 ;; esac`)
	p.give(&switchover.Work{ID: "one", Domain: "cell.example", Round: 1, Access: switchover.Access{Provider: switchover.Google, Key: "{}", Admin: "a@example.com"},
		Errands: []switchover.Errand{{Key: "anna@example.com", Mailbox: "anna", Files: "/files/anna", Reader: "anna@example.com"}}})
	stop := start(t, m)
	defer stop()
	r := p.until(t, "the trouble and the files that failed", func(r switchover.Report) bool {
		f := r.Progress["anna@example.com"].Files
		return r.Trouble != "" && f != nil && f.State == switchover.Failed
	})
	if !strings.Contains(r.Trouble, "the access was refused") || !strings.Contains(r.Progress["anna@example.com"].Files.Raw, "no way in") {
		t.Errorf("%q, %+v", r.Trouble, r.Progress["anna@example.com"].Files)
	}
	if _, err := (&Mover{}).copyFiles(t.Context(), "", "", "", nil); err == nil {
		t.Error("files without a tool")
	}
	if _, err := source(&switchover.Work{}, &switchover.Errand{}); err == nil {
		t.Error("files from nobody")
	}
	if _, _, err := (&Mover{}).plan(&switchover.Work{}, ""); err == nil {
		t.Error("mail from nobody")
	}
}

// The mail tool sees the server at the front's address and with a password of
// its own; settings it would change stay as they are.
func TestFrontOfTheMailServer(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pw, _ := r.BasicAuth()
		body, _ := io.ReadAll(r.Body)
		got = append(got, user+":"+pw+" "+r.URL.Path+" "+string(body))
		if r.URL.Path == "/jmap/session" {
			_, _ = io.WriteString(w, `{"apiUrl":"https://mail.cell.example/jmap/","uploadUrl":"https://mail.cell.example/jmap/upload/"}`)
		}
	}))
	defer server.Close()
	at, _ := url.Parse(server.URL)
	f := &front{server: at, password: "mail-secret", own: "tool"}
	if err := f.open("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer f.close()
	ask := func(method, path, pw, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, f.here+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth("admin", pw)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(bytes.TrimSpace(raw))
	}
	if status, _ := ask("GET", "/jmap/session", "mail-secret", ""); status != http.StatusUnauthorized || len(got) != 0 {
		t.Errorf("another password: %d, the server heard %v", status, got)
	}
	if status, said := ask("GET", "/jmap/session", "tool", ""); status != http.StatusOK || strings.Contains(said, "mail.cell.example") || strings.Count(said, f.here+"/jmap/") != 2 {
		t.Errorf("%d %s", status, said)
	}
	if _, said := ask("POST", "/jmap/", "tool", `{"methodCalls":[["x:Domain/set",{"create":{"a":{}}},"0"]]}`); !strings.Contains(said, `"created":{"a"`) || len(got) != 1 {
		t.Errorf("%s, the server heard %v", said, got)
	}
	if ask("POST", "/jmap/", "tool", `{"methodCalls":[["Email/set",{},"0"]]}`); len(got) != 2 || got[1] != `admin:mail-secret /jmap/ {"methodCalls":[["Email/set",{},"0"]]}` {
		t.Errorf("the server heard %v", got)
	}
}
