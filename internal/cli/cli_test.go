package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/eigen-hq/eigen-platform/api"
)

type memory map[string]string

func (m memory) get(d string) (string, error) {
	if s, ok := m[d]; ok {
		return s, nil
	}
	return "", errors.New("nothing kept")
}
func (m memory) set(d, s string) error { m[d] = s; return nil }
func (m memory) drop(d string) error   { delete(m, d); return nil }

// madeUp is a cell with its sign-in: it answers paths as given and notes the
// calls that change something.
type madeUp struct {
	*httptest.Server
	answers map[string]string // "GET /v0/apps" to its JSON; "401 {…}" for another status
	calls   []string
	refresh string
	logins  int
	maxAge  string
	browser func(redirect, state string) // what the browser does
	kept    memory
}

func newCell(t *testing.T, answers map[string]string) *madeUp {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	for _, n := range []string{"SSH_CONNECTION", "EIGEN_TOKEN", "EIGEN_COMPANY", "EIGEN_ACCOUNT", "EIGEN_PASSWORD"} {
		t.Setenv(n, "")
	}
	m := &madeUp{answers: answers, refresh: "r1", kept: memory{}}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0/login":
			client := "cell-console"
			if r.URL.Query().Get("client") == "cli" {
				client = "cell-cli"
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"authorizationEndpoint": m.URL + "/auth", "tokenEndpoint": m.URL + "/token", "clientId": client, "redirectUri": m.URL + "/v0/login/code", "scope": "openid", "company": "Example Ltd"})
			return
		case "/token":
			_ = r.ParseForm()
			switch {
			case r.Form.Get("grant_type") == "authorization_code" && r.Form.Get("code") == "good" && len(r.Form.Get("code_verifier")) >= 43,
				r.Form.Get("grant_type") == "refresh_token" && r.Form.Get("refresh_token") == m.refresh,
				r.Form.Get("grant_type") == "password" && r.Form.Get("username") == "ci" && r.Form.Get("password") == "app-password":
				m.logins++
				_, _ = io.WriteString(w, `{"access_token":"good","refresh_token":"`+m.refresh+`","expires_in":300}`)
			default:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			}
			return
		case "/openapi.json":
			b, _ := api.JSON()
			w.Header().Set("ETag", `"one"`)
			_, _ = w.Write(b)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v0/cli/") {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"Your sign-in has ended","code":"unauthorized"}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		call := r.Method + " " + r.URL.RequestURI()
		if r.Method != http.MethodGet {
			m.calls = append(m.calls, strings.TrimSpace(call+" "+string(body)))
		}
		said, ok := m.answers[call]
		if !ok {
			said, ok = m.answers[r.Method+" "+r.URL.Path]
		}
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			said = `{"error":"There is no ` + r.URL.Path + `","code":"not-found"}`
		} else if len(said) > 4 && said[3] == ' ' {
			if said[:3] == "401" {
				w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_user_authentication", max_age="3600"`)
			}
			w.WriteHeader(map[string]int{"401": 401, "409": 409, "202": 202}[said[:3]])
			said = said[4:]
		}
		_, _ = io.WriteString(w, said)
	}))
	t.Cleanup(m.Close)
	return m
}

// run is one call of the command by a script: nobody to ask, no screen.
func (m *madeUp) run(t *testing.T, input string, args ...string) (code int, out, errs string) {
	t.Helper()
	return m.as(t, func(*app) {}, input, args...)
}

func (m *madeUp) as(t *testing.T, how func(*app), input string, args ...string) (code int, out, errs string) {
	t.Helper()
	in, err := os.CreateTemp(t.TempDir(), "in")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	_, _ = in.WriteString(input)
	_, _ = in.Seek(0, io.SeekStart)
	var o, e bytes.Buffer
	a := &app{in: in, out: &o, err: &e, width: 100, now: time.Now, secrets: m.kept, open: func(page string) error {
		u, err := url.Parse(page)
		if err == nil && m.browser != nil {
			m.maxAge = u.Query().Get("max_age")
			go m.browser(u.Query().Get("redirect_uri"), u.Query().Get("state"))
		}
		return err
	}}
	how(a)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	code = a.run(ctx, args)
	return code, o.String(), e.String()
}

func somebody(a *app) { a.talks = true }

const me = `{"username":"anna","role":"admin","groups":["cell-admins"]}`

// The browser brings the code back to this computer, only with the state of
// this very sign-in; what renews it goes to the keychain and to no file.
func TestLoginInTheBrowser(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/whoami": me})
	guessed := 0
	m.browser = func(redirect, state string) {
		get := func(q string) int {
			r, err := http.Get(redirect + q)
			if err != nil {
				return 0
			}
			_ = r.Body.Close()
			return r.StatusCode
		}
		guessed = get("?code=good&state=guessed")
		get("?code=good&state=" + state)
	}
	if code, _, errs := m.as(t, somebody, "", "login", m.URL); code != 0 || !strings.Contains(errs, "Signed in to Example Ltd as anna") {
		t.Fatalf("login: %d %s", code, errs)
	}
	if guessed != http.StatusNotFound {
		t.Errorf("a page that guesses the state gets %d", guessed)
	}
	if len(m.kept) != 1 {
		t.Errorf("the keychain holds %v", m.kept)
	}
	_ = filepath.WalkDir(configDir(), func(p string, d os.DirEntry, _ error) error {
		if d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 || strings.Contains(string(b), `"r1"`) {
			t.Errorf("%s has mode %v and holds %s", p, st.Mode(), b)
		}
		return nil
	})
	// The next call needs no new one, and signing out leaves nothing.
	was := m.logins
	if code, out, _ := m.run(t, "", "whoami", "--jq", ".username"); code != 0 || out != "anna\n" || m.logins != was {
		t.Errorf("whoami: %d %q, %d more sign-ins", code, out, m.logins-was)
	}
	if code, _, errs := m.run(t, "", "logout"); code != 0 || len(m.kept) != 0 {
		t.Errorf("logout: %d %s, kept %v", code, errs, m.kept)
	}
	if code, _, _ := m.run(t, "", "whoami"); code != exitSignIn {
		t.Errorf("signed out, whoami ends with %d", code)
	}
}

// Where the API wants a fresh sign-in (RFC 9470), a person signs in and the
// command goes on; a script stops and says so.
func TestFreshSignIn(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/whoami": me, "GET /v0/apps": `401 {"error":"Sign in once more","code":"sign-in-old"}`})
	m.browser = func(redirect, state string) {
		if m.maxAge != "" {
			m.answers["GET /v0/apps"] = `[]`
		}
		if r, err := http.Get(redirect + "?code=good&state=" + state); err == nil {
			_ = r.Body.Close()
		}
	}
	if code, _, errs := m.as(t, somebody, "", "login", m.URL); code != 0 {
		t.Fatalf("login: %d %s", code, errs)
	}
	if code, _, _ := m.run(t, "", "apps", "list"); code != exitSignIn {
		t.Errorf("a script ends with %d", code)
	}
	if code, _, errs := m.as(t, somebody, "", "apps", "list", "--debug"); code != 0 || m.maxAge != "3600" {
		t.Errorf("a person: %d %s, max_age %q", code, errs, m.maxAge)
	}
}

// A program signs in with its app password from the input, and a wrong one
// leaves nothing behind.
func TestProgramSignsIn(t *testing.T) {
	m := newCell(t, map[string]string{"GET /v0/whoami": `{"username":"ci","role":"viewer"}`, "GET /v0/apps": `[]`})
	if code, _, _ := m.run(t, "wrong\n", "login", m.URL, "--account", "ci"); code != exitSignIn || len(m.kept) != 0 {
		t.Errorf("a wrong password: %d, kept %v", code, m.kept)
	}
	if code, _, errs := m.run(t, "", "login", m.URL, "--account", "ci"); code != exitUsage {
		t.Errorf("no password: %d %s", code, errs)
	}
	if code, _, errs := m.run(t, "app-password\n", "login", m.URL, "--account", "ci"); code != 0 {
		t.Errorf("%d %s", code, errs)
	}
	if code, _, _ := m.run(t, "", "login", m.URL); code != exitSignIn {
		t.Errorf("a script cannot use the browser: %d", code)
	}
}

// The sign-in never goes to a server outside the company.
func TestSignInStaysInTheCompany(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://auth.example.com/token": true, "https://api.example.com/token": true, "http://auth.example.com/token": false,
		"https://auth.example.com.evil.test/": false, "https://evilexample.com/": false, "https://evil.test/?.example.com": false,
	} {
		if got := sameCompany(endpoint, "https://api.example.com") == nil; got != want {
			t.Errorf("%s: %v", endpoint, got)
		}
	}
	for what, want := range map[string]string{"example.com": "https://api.example.com", "https://console.example.com/apps": "https://api.example.com", "http://example.com": "https://api.example.com"} {
		if base, _, err := apiOf(what); err != nil || base != want {
			t.Errorf("%s: %s %v", what, base, err)
		}
	}
	for _, what := range []string{"example", "a b.com", "example.com@evil.test", "-x.com"} {
		if base, _, err := apiOf(what); err == nil {
			t.Errorf("%s is taken as %s", what, base)
		}
	}
}

// signedIn is a cell a script reaches with a token.
func signedIn(t *testing.T, answers map[string]string) *madeUp {
	m := newCell(t, answers)
	t.Setenv("EIGEN_TOKEN", "good")
	t.Setenv("EIGEN_COMPANY", m.URL)
	return m
}

// A pipe gets lines of tabs without a head, colors or marks; --json gets the
// API's own answer.
func TestScripts(t *testing.T) {
	m := signedIn(t, map[string]string{
		"GET /v0/apps":      `[{"name":"wiki","title":"Wiki\u001b[31m","phase":"Ready","url":"https://wiki.example.com","new":1}]`,
		"GET /v0/apps/wiki": `{"name":"wiki","title":"Wiki","phase":"Ready"}`,
	})
	m.answers["GET /v0/apps/wiki/removal"] = `{"says":"Its data stays.","deletesData":false}`
	code, out, errs := m.run(t, "", "apps", "list")
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "wiki\t") || strings.Contains(out, "\x1b") || errs != "" {
		t.Errorf("apps list: %d %q %q", code, out, errs)
	}
	if code, out, _ := m.run(t, "", "apps", "list", "--jq", ".[].new"); code != 0 || out != "1\n" {
		t.Errorf("--jq: %d %q", code, out)
	}
	if code, out, _ := m.run(t, "", "apps", "list", "--fields", "name"); code != 0 || strings.Join(strings.Fields(out), "") != `[{"name":"wiki"}]` {
		t.Errorf("--fields: %d %q", code, out)
	}
	// What cannot be right ends with 2 and says what is missing; nothing is asked or done.
	for _, args := range [][]string{{"apps", "remove", "wiki"}, {"apps", "view"}, {"aps"}, {"apps", "list", "--nope"}, {"people", "invite"}} {
		if code, _, errs := m.run(t, "", args...); code != exitUsage || errs == "" {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
	if len(m.calls) > 0 {
		t.Errorf("called %v", m.calls)
	}
	// A failure is JSON too, and only then.
	if code, out, _ := m.run(t, "", "apps", "view", "wik", "--json"); code == 0 || !json.Valid([]byte(out)) {
		t.Errorf("a failure with --json: %d %q", code, out)
	}
	t.Setenv("EIGEN_TOKEN", "old")
	if code, _, _ := m.run(t, "", "apps", "list"); code != exitSignIn {
		t.Errorf("an old token ends with %d", code)
	}
}

// Taking the last group away would open an app to the whole company.
func TestLastGroupStays(t *testing.T) {
	m := signedIn(t, map[string]string{
		"GET /v0/apps":             `[{"name":"wiki","title":"Wiki","phase":"Ready"}]`,
		"GET /v0/apps/wiki":        `{"name":"wiki","title":"Wiki","phase":"Ready"}`,
		"GET /v0/apps/wiki/access": `{"groups":["sales"],"people":[]}`,
		"GET /v0/groups":           `[{"name":"sales","title":"Sales"}]`,
	})
	if code, _, errs := m.run(t, "", "apps", "access", "wiki", "--remove", "sales"); code != exitUsage || !strings.Contains(errs, "--everyone") || len(m.calls) > 0 {
		t.Errorf("%d %s, called %v", code, errs, m.calls)
	}
	// Somebody let in by name keeps it closed: the group may go in the same step.
	m.answers["PUT /v0/apps/wiki/access"] = `{"name":"c1","phase":"Succeeded"}`
	if code, _, errs := m.run(t, "", "apps", "access", "wiki", "--add", "anna", "--remove", "sales"); code != 0 || len(m.calls) != 1 || !strings.Contains(m.calls[0], `"groups":[]`) || !strings.Contains(m.calls[0], `"add":["anna"]`) {
		t.Errorf("one person instead of the group: %d %s, called %v", code, errs, m.calls)
	}
}

// The API names each answer as a call; the command makes exactly that one,
// and only for the item itself, never for its place in a list.
func TestInboxAnswer(t *testing.T) {
	m := signedIn(t, map[string]string{
		"GET /v0/inbox": `{"items":[{"id":"change:x","kind":"change","title":"Update","by":{"name":"Ops"},"at":"2026-12-30T10:00:00Z",
			"actions":[{"answer":"approve","label":"Approve","operation":"approveChange","params":{"name":"x"}}]}]}`,
		"POST /v0/changes/x/approve": `{}`,
	})
	if code, _, _ := m.run(t, "", "inbox", "1", "--answer", "approve"); code != exitUsage || len(m.calls) > 0 {
		t.Errorf("a number: %d, called %v", code, m.calls)
	}
	if code, _, errs := m.run(t, "", "inbox", "change:x", "--answer", "approve"); code != 0 || len(m.calls) != 1 || !strings.HasPrefix(m.calls[0], "POST /v0/changes/x/approve") {
		t.Errorf("%d %s, called %v", code, errs, m.calls)
	}
}

// Secrets stay on the person's computer, and nothing outside the folder goes along.
func TestPack(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"main.go", ".env", ".env.example", "node_modules/x.js", "certs/server.pem", ".aws/credentials", "sub/id_ed25519", "sub/app.js"} {
		p := filepath.Join(dir, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"out": "/etc/passwd", "up": "../secret", "in": "main.go"} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filesOf(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := pack(dir, files)
	if err != nil {
		t.Fatal(err)
	}
	z, err := gzip.NewReader(b)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if err != nil {
			break
		}
		if h.Uid != 0 || h.Uname != "" {
			t.Errorf("%s tells of %s", h.Name, h.Uname)
		}
		got = append(got, h.Name)
	}
	slices.Sort(got)
	if want := []string{".env.example", "in", "main.go", "sub/app.js"}; !slices.Equal(got, want) {
		t.Errorf("packed %v, want %v", got, want)
	}
}

// Each command calls what the contract has, and each step the API names leads
// to a command there is.
func TestCommandsFitTheContract(t *testing.T) {
	b, err := api.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, ms := range doc.Paths {
		for _, raw := range ms {
			var o struct {
				ID string `json:"operationId"`
			}
			if json.Unmarshal(raw, &o) == nil {
				have[o.ID] = true
			}
		}
	}
	root := (&app{out: io.Discard, err: io.Discard}).root()
	n := 0
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		for _, op := range strings.Fields(c.Annotations["ops"]) {
			if n++; !have[op] {
				t.Errorf("%s calls %s, which the API does not have", c.CommandPath(), op)
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	if n < 40 {
		t.Errorf("only %d operations found", n)
	}
	for op, command := range commandOf {
		if c, rest, err := root.Find(strings.Fields(command)); !have[op] || err != nil || len(rest) > 0 || c == root {
			t.Errorf("%s leads to %q: in the contract %v, %v", op, command, have[op], err)
		}
	}
}

// Every path in the code is one of the contract.
func TestPathsFitTheContract(t *testing.T) {
	b, err := api.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, _ := os.ReadFile(f)
		for _, s := range strings.Split(string(src), `"/v0/`)[1:] {
			s, _, _ = strings.Cut(s, `"`)
			if s == "" { // what every path begins with
				continue
			}
			s, _, _ = strings.Cut(s, "?")
			if n++; doc.Paths["/v0/"+s] == nil {
				t.Errorf("%s: the API has no /v0/%s", f, s)
			}
		}
	}
	if n < 40 {
		t.Errorf("only %d paths found", n)
	}
}
