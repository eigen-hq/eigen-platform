//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// forge is a project and a company's private changed copy of it, both in the
// cell's Forgejo.
type forge struct {
	t           *testing.T
	base, token string
	dir         string
}

const forgeUser = "e2e-git"

// quiet is what Git runs with: it fails where it would ask for a password.
var quiet = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

// newForge makes a user of its own with a token and the project's repository.
func newForge(t *testing.T, r *deployRun) *forge {
	if len(r.tc.ca) > 0 {
		t.Skip("this cell signs its own certificates, and the platform reads a Git host only by one the public trusts (docs/backlog.md)")
	}
	r.admin.installed(t, "forgejo", 15*time.Minute)
	f := &forge{t: t, dir: t.TempDir(), base: field(r.admin.do(t, http.MethodGet, "/v0/apps/forgejo", nil, http.StatusOK), "url").(string)}
	f.cli("user", "delete", "--username", forgeUser, "--purge")
	out := f.cli("user", "create", "--username", forgeUser, "--random-password", "--email", "e2e-git@example.com", "--must-change-password=false")
	if !strings.Contains(out, "created") {
		t.Fatalf("no Forgejo user: %s", out)
	}
	t.Cleanup(func() { f.cli("user", "delete", "--username", forgeUser, "--purge") })
	f.token = strings.TrimSpace(f.cli("user", "generate-access-token", "--username", forgeUser, "--token-name", "e2e", "--scopes", "all", "--raw"))
	return f
}

// cli runs Forgejo's own administration; a user that is not there to delete
// is no failure.
func (f *forge) cli(args ...string) string {
	f.t.Helper()
	cmd := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), append([]string{"-n", "app-forgejo", "exec", "deploy/forgejo", "--", "forgejo", "admin"}, args...)...)
	out, err := cmd.Output()
	if err != nil && args[1] != "delete" {
		f.t.Fatalf("forgejo admin %s: %v %s", args[1], err, out)
	}
	return string(out)
}

func (f *forge) api(r *deployRun, method, path, body string) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.base+"/api/v1"+path, strings.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "token "+f.token)
	res, err := r.tc.hc.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	if text := readBody(f.t, res); res.StatusCode >= 300 {
		f.t.Fatalf("%s %s: HTTP %d %.300s", method, path, res.StatusCode, text)
	}
}

// git runs Git in a working copy, signed in as the test's user.
func (f *forge) git(in string, args ...string) {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", filepath.Join(f.dir, in), "-c", "user.name=e2e", "-c", "user.email=e2e@example.com",
		"-c", "http.extraHeader=Authorization: token " + f.token}, args...)...)
	cmd.Env = quiet
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("git %s: %v\n%s", args[0], err, out)
	}
}

// page writes the app's one page, commits and pushes it.
func (f *forge) page(in, message string, lines ...string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, in, "www", "index.html"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
	f.git(in, "add", "-A")
	f.git(in, "commit", "-q", "-m", message)
	f.git(in, "push", "-q", "origin", "HEAD:main")
}

func (f *forge) release(version string) {
	f.t.Helper()
	f.git("project", "tag", version)
	f.git("project", "push", "-q", "origin", version)
}

// TestAdaptedApp: a company runs its changed, private copy of a project
// (E-497 to E-499). A version its changes fit is merged, built, tried on a
// copy with the app's data and taken; one they do not fit leaves the app as
// it is and becomes a task; the pushed solution goes on by itself; and the
// way back runs the project's own source. The cell looks every five minutes,
// so it takes about an hour.
func TestAdaptedApp(t *testing.T) {
	r := newDeployRun(t)
	f := newForge(t, r)
	middle := []string{"<p>one</p>", "<p>two</p>", "<p>three</p>", "<p>four</p>"}
	page := func(title, last string) []string {
		return append(append([]string{"<h1>" + title + "</h1>"}, middle...), last)
	}

	f.api(r, http.MethodPost, "/user/repos", `{"name":"e2e-board","private":true,"default_branch":"main"}`)
	f.api(r, http.MethodPost, "/orgs", `{"username":"e2e-acme","visibility":"private"}`)
	t.Cleanup(func() {
		f.api(r, http.MethodDelete, "/repos/e2e-acme/e2e-board", "")
		f.api(r, http.MethodDelete, "/orgs/e2e-acme", "")
	})
	for _, dir := range []string{"project/www", "copy"} {
		if err := os.MkdirAll(filepath.Join(f.dir, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	recipe := "FROM busybox:1.37.0\nCOPY www /www\nUSER 1000\nEXPOSE 8080\nCMD [\"httpd\", \"-f\", \"-p\", \"8080\", \"-h\", \"/www\"]\n"
	if err := os.WriteFile(filepath.Join(f.dir, "project", "Dockerfile"), []byte(recipe), 0o644); err != nil {
		t.Fatal(err)
	}
	project, changed := f.base+"/"+forgeUser+"/e2e-board", f.base+"/e2e-acme/e2e-board"
	f.git("project", "init", "-q", "-b", "main")
	f.git("project", "remote", "add", "origin", project+".git")
	f.page("project", "Board 1.0", page("Board 1.0", "<p>end</p>")...)
	f.release("v1.0.0")
	f.api(r, http.MethodPost, "/repos/"+forgeUser+"/e2e-board/forks", `{"organization":"e2e-acme"}`)
	f.git("copy", "init", "-q", "-b", "main")
	f.git("copy", "remote", "add", "origin", changed+".git")
	waitFor(t, 2*time.Minute, func() error { // Forgejo copies in the background
		cmd := exec.Command("git", "-c", "http.extraHeader=Authorization: token "+f.token, "ls-remote", changed+".git", "refs/heads/main")
		cmd.Env = quiet
		if out, err := cmd.Output(); err != nil || len(out) == 0 {
			return fmt.Errorf("the copy is not there yet: %v", err)
		}
		return nil
	})
	f.git("copy", "pull", "-q", "origin", "main")
	f.page("copy", "Show the department", page("Board 1.0", "<p>Department: Sales</p>")...)

	// Private: refused until the cell is let in, then it knows the project.
	at := "/v0/git-access?url=" + url.QueryEscape(changed)
	// A cell whose names no public DNS knows takes up to a minute and a half to know a new app's (E-1125).
	waitFor(t, 3*time.Minute, func() error {
		got := r.admin.do(t, http.MethodGet, at, nil, http.StatusOK)
		return check(field(got, "read") == "private", "a private copy reads %v", got)
	})
	for _, u := range []string{project, changed} {
		got := r.admin.do(t, http.MethodPut, "/v0/git-access", map[string]any{"url": u, "token": f.token}, http.StatusOK)
		if field(got, "read") != "yes" {
			t.Fatalf("with a token: %v", got)
		}
		t.Cleanup(func() {
			r.admin.do(t, http.MethodDelete, "/v0/git-access?url="+url.QueryEscape(u), nil, http.StatusNoContent)
		})
	}

	app := deployPrefix() + "adapted"
	name := r.admin.deploy(t, map[string]any{"kind": "git", "url": changed})
	d := r.admin.waitDeploy(t, name, "Understood", 10*time.Minute)
	if p := fmt.Sprint(field(d, "adapts", "project")); strings.TrimSuffix(p, ".git") != project {
		t.Fatalf("the copy's project is %s, want %s", p, project)
	}
	r.admin.do(t, http.MethodPost, "/v0/deploys/"+name+"/start", map[string]any{"name": app, "mode": "company",
		"setup": map[string]any{"storage": []any{map[string]any{"path": "/data", "size": "1Gi"}}}}, http.StatusAccepted)
	r.started(t, r.admin, name, app, "company")
	take := func(name string) map[string]any {
		t.Helper()
		d := r.admin.waitDeploy(t, name, "WaitingForApproval", 30*time.Minute)
		r.admin.approve(t, d["change"].(string))
		return r.admin.waitDeploy(t, name, "Ready", 15*time.Minute)
	}
	shows := func(link string, want ...string) {
		t.Helper()
		body := r.opens(t, link, r.owner.username)
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Fatalf("the app does not show %q: %.500s", w, body)
			}
		}
	}
	link := take(name)["url"].(string)
	shows(link, "Board 1.0", "Department: Sales")
	r.admin.backup(t, app)
	// Whatever the cell's own rule says, this test approves each one.
	r.admin.do(t, http.MethodPut, "/v0/deploys/"+name+"/updates", map[string]any{"follow": "releases", "apply": "wait"}, http.StatusOK)

	// A version the changes fit, found by the cell.
	f.page("project", "Board 1.1", page("Board 1.1", "<p>end</p>")...)
	f.release("v1.1.0")
	second := r.followedBy(t, name)["name"].(string)
	d = take(second)
	if field(d, "fit", "result") != "Fits" || field(d, "fit", "trial", "state") != "Passed" {
		t.Fatalf("v1.1.0 went %v", d["fit"])
	}
	wentThrough(t, d, "Reading", "Build", "Try", "WaitingForApproval", "Ready")
	shows(link, "Board 1.1", "Department: Sales")

	// One that changes the same line: nothing happens to the app, and there
	// is a task for whoever looks after the changes.
	f.page("project", "Teams instead of departments", page("Board 1.2", "<p>Teams: none</p>")...)
	f.release("v1.2.0")
	third := r.followedBy(t, second)["name"].(string)
	waitFor(t, 15*time.Minute, func() error {
		if st := field(r.admin.do(t, http.MethodGet, "/v0/deploys/"+third, nil, http.StatusOK), "stage"); st != "Failed" {
			return fmt.Errorf("deploy %s is %v", third, st)
		}
		return nil
	})
	a := r.admin.do(t, http.MethodGet, "/v0/apps/"+app+"/adaptation", nil, http.StatusOK)
	task, _ := field(a, "task", "text").(string)
	if field(a, "state") != "collides" || !strings.Contains(task, "`www/index.html`") || !strings.Contains(task, "Show the department") || !strings.Contains(task, "git merge v1.2.0") {
		t.Fatalf("what does not fit: %v %v\n%s", field(a, "state"), field(a, "line"), task)
	}
	t.Logf("the task:\n%s", task)
	shows(link, "Board 1.1", "Department: Sales")

	// What the task says to do, pushed; the cell goes on.
	f.git("copy", "fetch", "-q", "--tags", project+".git")
	f.git("copy", "merge", "-q", "-s", "ours", "--no-commit", "v1.2.0")
	f.page("copy", "Merge v1.2.0: departments stay beside teams", page("Board 1.2", "<p>Teams: none</p>\n<p>Department: Sales</p>")...)
	fourth := r.followedBy(t, third)["name"].(string)
	take(fourth)
	shows(link, "Board 1.2", "Department: Sales", "Teams: none")

	// Back to the project's own.
	back := r.admin.do(t, http.MethodDelete, "/v0/apps/"+app+"/adaptation", nil, http.StatusCreated)
	// The admin's click is the yes (E-690): nothing waits for a second one.
	r.admin.waitDeploy(t, field(back, "name").(string), "Ready", 45*time.Minute)
	if body := r.opens(t, link, r.owner.username); !strings.Contains(body, "Board 1.2") || strings.Contains(body, "Department") {
		t.Fatalf("back on the project's own: %.500s", body)
	}
	if st := field(r.admin.do(t, http.MethodGet, "/v0/apps/"+app+"/adaptation", nil, http.StatusOK), "state"); st != "none" {
		t.Fatalf("after the way back it is %v", st)
	}
}
