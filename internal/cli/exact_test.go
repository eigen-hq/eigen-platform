package cli

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// conf signs somebody in to several companies.
func conf(t *testing.T, m *madeUp, current string, names ...string) {
	t.Helper()
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.Current = current
	for _, n := range names {
		c.Companies[n] = &company{API: m.URL, Token: m.URL + "/token", Client: "cell-cli", User: "anna"}
		m.kept[n] = "r1"
	}
	if err := c.save(); err != nil {
		t.Fatal(err)
	}
}

func current(t *testing.T) string {
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c.Current
}

func TestStepUpKeepsCurrent(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/whoami": me, "GET /v0/apps": `401 {"error":"Sign in once more","code":"sign-in-old"}`})
	m.browser = func(redirect, state string) {
		m.answers["GET /v0/apps"] = `[]`
		if r, err := http.Get(redirect + "?code=good&state=" + state); err == nil {
			_ = r.Body.Close()
		}
	}
	host := strings.TrimPrefix(m.URL, "http://")
	conf(t, m, "prod.example.com", "prod.example.com", host)
	code, _, errs := m.as(t, somebody, "", "apps", "list", "--company", host)
	if got := current(t); got != "prod.example.com" {
		t.Errorf("exit %d %s: --company for one call changed the current company to %s", code, errs, got)
	}
}

func TestLogoutOfAnother(t *testing.T) {
	m := newCell(t, nil)
	conf(t, m, "c.example.com", "a.example.com", "b.example.com", "c.example.com")
	m.run(t, "", "logout", "b.example.com")
	if got := current(t); got != "c.example.com" {
		t.Errorf("current is now %s", got)
	}
	code, _, errs := m.run(t, "", "logout", "tpyo.example.com")
	if code == 0 {
		t.Errorf("logout of an unknown company: exit 0 %q", errs)
	}
}

const dep = `{"name":"d1","stage":"Ready","app":"wiki","input":{"kind":"git","url":"https://github.com/acme/wiki"}}`

func TestDeployToApp(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/deploys": `[` + dep + `]`, "POST /v0/deploys/d1/again": dep, "POST /v0/deploys": dep, "POST /v0/deploys/upload": dep})
	conf(t, m, "x.example.com", "x.example.com")
	code, _, errs := m.run(t, "", "deploy", "--app", "wiki", "--ref", "v2")
	if code == 0 && !strings.Contains(strings.Join(m.calls, "\n"), "v2") {
		t.Errorf("--ref v2 dropped, exit 0: %v %s", m.calls, errs)
	}
	for _, what := range []string{"ghcr.io/acme/wiki:2.2", t.TempDir()} {
		m.calls = nil
		if strings.HasPrefix(what, "/") {
			_ = os.WriteFile(what+"/a", []byte("x"), 0o600)
		}
		code, _, _ = m.run(t, "", "deploy", what, "--app", "wiki")
		if code == 0 && !strings.Contains(strings.Join(m.calls, "\n"), "again") {
			t.Errorf("--app dropped, a new deploy instead, exit 0: %.150v", m.calls)
		}
	}
}

// A new state of an app starts by itself: nothing starts it a second time, and
// --no-wait does not stay for the build.
func TestDeployAgain(t *testing.T) {
	at := func(stage, more string) string {
		return `{"name":"d1","stage":"` + stage + `","app":"wiki","input":{"kind":"git","url":"https://github.com/acme/wiki"},"start":{"mode":"company"}` + more + `}`
	}
	m := newCell(t, map[string]string{"GET /v0/deploys": `[` + dep + `]`, "POST /v0/deploys/d1/again": at("Build", ""), "GET /v0/deploys/d1": dep})
	conf(t, m, "x.example.com", "x.example.com")
	if code, _, errs := m.run(t, "", "deploy", "--app", "wiki", "--no-wait"); code != 0 || !strings.Contains(errs, "under way") || len(m.calls) != 1 {
		t.Errorf("--no-wait: %d %s, called %v", code, errs, m.calls)
	}
	m.answers["POST /v0/deploys/d1/again"], m.calls = at("Understood", ""), nil
	if code, _, errs := m.run(t, "", "deploy", "--app", "wiki"); code != 0 || strings.Contains(strings.Join(m.calls, "\n"), "/start") {
		t.Errorf("seen before it goes on: %d %s, called %v", code, errs, m.calls)
	}
	m.answers["POST /v0/deploys/d1/again"] = at("Understood", `,"waitsFor":"no-ai"`)
	if code, _, errs := m.run(t, "", "deploy", "--app", "wiki"); code != exitWaits || !strings.Contains(errs, "waits for an AI") {
		t.Errorf("without an AI: %d %s", code, errs)
	}
	// What an app keeps is not dropped without a word.
	for _, o := range [][]string{{"--group", "sales"}, {"--port", "9000"}, {"--for", "company"}} {
		m.calls = nil
		if code, _, errs := m.run(t, "", append([]string{"deploy", "--app", "wiki"}, o...)...); code != exitUsage || len(m.calls) > 0 {
			t.Errorf("%v: %d %s, called %v", o, code, errs, m.calls)
		}
	}
}

func TestIgnoredFilesStayWithoutGit(t *testing.T) {
	dir := t.TempDir()
	if b, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	for n, s := range map[string]string{".gitignore": "customers.sql\n", "customers.sql": "private", "main.go": "x"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte(s), 0o600)
	}
	t.Setenv("PATH", t.TempDir())
	files, err := filesOf(context.Background(), dir)
	if err == nil && slices.Contains(files, "customers.sql") {
		t.Errorf("git cannot run, ignored file is sent: %v", files)
	}
}

func TestSkippedBackup(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/apps/wiki": `{"name":"wiki"}`, "GET /v0/apps/shop": `{"name":"shop"}`,
		"POST /v0/backups": `{"batch":"b","backups":[{"name":"s1","app":"shop","phase":"Running"}],"skipped":[{"app":"wiki","reason":"it is personal"}]}`,
		"GET /v0/backups":  `[{"name":"s1","app":"shop","phase":"Completed"}]`})
	conf(t, m, "x.example.com", "x.example.com")
	code, out, _ := m.run(t, "", "backups", "create", "shop", "wiki", "--json")
	if code == 0 && !strings.Contains(out, "wiki") {
		t.Errorf("wiki was not backed up, exit 0 and the JSON is silent: %s", out)
	}
	m.answers["POST /v0/backups"] = `{"batch":"b","backups":[],"skipped":[{"app":"wiki","reason":"it is personal"}]}`
	if code, _, errs := m.run(t, "", "backups", "create", "wiki"); code == 0 {
		t.Errorf("exit 0: %s", errs)
	}
}

func TestGroupNamed(t *testing.T) {
	if g := groupNamed([]groupView{{Name: "aushilfen", Title: "Finance"}, {Name: "finance"}}, "finance"); g != "finance" {
		t.Errorf("finance means %s", g)
	}
}

func TestUpdateOneOrAll(t *testing.T) {
	ch := `{"name":"c1","phase":"Succeeded"}`
	m := newCell(t, map[string]string{"GET /v0/updates": `[{"app":"wiki","to":"2"},{"app":"shop","to":"3"}]`, "PATCH /v0/apps/wiki": ch, "PATCH /v0/apps/shop": ch})
	conf(t, m, "x.example.com", "x.example.com")
	code, _, _ := m.run(t, "", "apps", "update", "wiki", "--all")
	if code == 0 && len(m.calls) > 1 {
		t.Errorf("named wiki, updated: %v", m.calls)
	}
}

func TestRemoveByFirstName(t *testing.T) {
	p := `{"username":"anna.schmidt","name":"Anna Schmidt","active":true}`
	m := newCell(t, map[string]string{"GET /v0/users": `[` + p + `]`, "GET /v0/users/anna.schmidt": p, "DELETE /v0/users/anna.schmidt": `{}`})
	conf(t, m, "x.example.com", "x.example.com")
	m.run(t, "", "people", "remove", "anna", "--yes", "--json")
	m.run(t, "", "people", "lock", "anna", "--json")
	if len(m.calls) > 0 {
		t.Errorf("account anna does not exist, changed: %v", m.calls)
	}
	if code, _, errs := m.run(t, "", "people", "remove", "anna.schmidt", "--yes"); code != 0 || len(m.calls) != 1 {
		t.Errorf("by the account name: %d %s", code, errs)
	}
}

func TestAccountWithoutPassword(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/whoami": me})
	conf(t, m, "x.example.com", "x.example.com")
	t.Setenv("EIGEN_ACCOUNT", "ci")
	if code, out, _ := m.run(t, "", "whoami", "--jq", ".username"); code == 0 {
		t.Errorf("asked to be ci, acts as %s", out)
	}
}

func TestYesCountsForWhatWasSeen(t *testing.T) {
	ch := `{"name":"c1","app":"wiki","phase":"WaitingForApproval","mayDecide":true,"revision":"`
	m := newCell(t, map[string]string{"GET /v0/changes/c1": ch + `seen"}`, "POST /v0/changes/c1/approve": `{"name":"c1","phase":"Succeeded"}`,
		"GET /v0/inbox":       `{"count":1,"items":[{"id":"request:r1","title":"Lea wants Wiki","actions":[{"answer":"yes","label":"Yes","operation":"decideRequest","params":{"id":"r1"},"body":{"outcome":"yes"},"input":["revision"]}]}]}`,
		"GET /v0/requests/r1": `{"revision":"seen"}`, "POST /v0/requests/r1/decision": `{}`})
	conf(t, m, "x.example.com", "x.example.com")
	m.run(t, "", "changes", "view", "c1")
	m.run(t, "", "inbox", "request:r1")
	m.answers["GET /v0/changes/c1"] = ch + `later"}`
	m.answers["GET /v0/requests/r1"] = `{"revision":"later"}`
	m.run(t, "", "changes", "approve", "c1")
	m.run(t, "", "inbox", "request:r1", "--answer", "yes")
	if code, _, errs := m.run(t, "", "changes", "approve", "c1", "--revision", "seen"); code != 0 || !strings.Contains(strings.Join(m.calls, "\n"), "seen") {
		t.Errorf("what was seen is not sent: %d %s %v", code, errs, m.calls)
	}
	for _, c := range m.calls {
		if strings.Contains(c, "later") {
			t.Errorf("said yes to what nobody saw: %s", c)
		}
	}
}

func TestEscapes(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/apps/wiki": `{"name":"wiki"}`, "GET /v0/apps/wiki/logs": "\x1b]52;c;cm0gLXJmIH4=\x07 hello\n", "GET /v0/apps": `[{"name":"wiki","title":"\u001b]0;x\u0007"}]`})
	conf(t, m, "x.example.com", "x.example.com")
	for _, args := range [][]string{{"apps", "list", "--jq", ".[].title"}, {"api", "/v0/apps/wiki/logs"}, {"apps", "logs", "wiki"}} {
		code, out, errs := m.as(t, func(a *app) { a.pretty = true }, "", args...)
		if strings.Contains(out, "\x1b") {
			t.Errorf("%v: %q", args, out)
		} else {
			t.Logf("%v: %d %q %q", args, code, out, errs)
		}
	}
}

// On a narrow terminal the reasons are cut, never how something stands, and a bar becomes its number.
func TestTableFits(t *testing.T) {
	var o bytes.Buffer
	a := &app{out: &o, pretty: true, color: true, width: 60}
	a.table([]string{"CHANGE", "STATE", "WHY", "MEMORY"}, [][]cell{{txt("wiki-update-3f8a"), sty(care, "waits for a yes"), txt("A release that closes two holes"), a.bar(9, 10)}})
	out := escapes.ReplaceAllString(o.String(), "")
	if !strings.Contains(out, "waits for a yes") || !strings.Contains(out, "…") || !strings.Contains(out, "90%") || strings.ContainsAny(out, "\x1b━") {
		t.Errorf("%q", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if width(l) > 60 {
			t.Errorf("too wide: %q", l)
		}
	}
}

// A person's own app goes with its data whatever was asked: a script has to
// say that it means that, and nobody reads that the company opens it.
func TestRemoveOwnApp(t *testing.T) {
	goes := `{"says":"Tool and its files are deleted from the cell for good. No backup holds it, so nothing restores it.","deletesData":true}`
	m := newCell(t, map[string]string{"GET /v0/apps/tool": `{"name":"tool","title":"Tool","owner":"anna"}`, "GET /v0/apps/tool/removal": goes,
		"GET /v0/apps/tool/access": `{"groups":[],"people":[]}`, "DELETE /v0/apps/tool": `{"name":"c1","app":"tool","phase":"Succeeded"}`,
		"GET /v0/apps/wiki": `{"name":"wiki"}`, "GET /v0/apps/wiki/removal": `{"says":"Its data stays.","deletesData":false}`, "DELETE /v0/apps/wiki": `{"name":"c2","app":"wiki","phase":"Succeeded"}`})
	conf(t, m, "x.example.com", "x.example.com")
	for _, args := range [][]string{{"--yes"}, {"--yes", "--json"}, {"--no-input"}, {"--delete-data"}} {
		code, out, errs := m.run(t, "", append([]string{"apps", "remove", "tool"}, args...)...)
		if code != exitUsage || len(m.calls) > 0 || !strings.Contains(out+errs, "nothing restores it") {
			t.Errorf("%v: %d %s%s, called %v", args, code, out, errs, m.calls)
		}
	}
	if code, _, errs := m.run(t, "", "apps", "remove", "tool", "--delete-data", "--yes"); code != 0 || len(m.calls) != 1 || !strings.Contains(m.calls[0], "DELETE") {
		t.Errorf("said so: %d %s %v", code, errs, m.calls)
	}
	if code, _, errs := m.run(t, "", "apps", "remove", "wiki", "--yes"); code != 0 || len(m.calls) != 2 {
		t.Errorf("a company app: %d %s %v", code, errs, m.calls)
	}
	for _, args := range [][]string{{"view", "tool"}, {"access", "tool"}} {
		if _, out, _ := m.run(t, "", append([]string{"apps"}, args...)...); strings.Contains(out, "everyone") || !strings.Contains(out, "only anna") {
			t.Errorf("%v: %s", args, out)
		}
	}
	if code, _, _ := m.run(t, "", "apps", "access", "tool", "--everyone"); code != exitFailed || len(m.calls) != 2 {
		t.Errorf("opened: %d %v", code, m.calls)
	}
}
