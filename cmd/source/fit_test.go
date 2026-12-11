package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// repo is a real Git repository of the test.
type repo struct {
	t   *testing.T
	dir string
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitEnv() []string {
	return append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=dev", "GIT_AUTHOR_EMAIL=dev@example.com", "GIT_COMMITTER_NAME=dev", "GIT_COMMITTER_EMAIL=dev@example.com")
}

func newRepo(t *testing.T, filter bool) repo {
	t.Helper()
	r := repo{t, t.TempDir()}
	r.git("init", "-q", "-b", "main")
	if filter {
		r.git("config", "uploadpack.allowFilter", "true")
		r.git("config", "uploadpack.allowAnySHA1InWant", "true")
	}
	return r
}

// put writes files (name, text, ...) and commits them.
func (r repo) put(subject string, files ...string) string {
	r.t.Helper()
	for i := 0; i < len(files); i += 2 {
		p := filepath.Join(r.dir, files[i])
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(files[i+1]), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", subject)
	return r.git("rev-parse", "HEAD")
}

// fork is a copy of r with its whole history.
func (r repo) fork(filter bool) repo {
	r.t.Helper()
	f := newRepo(r.t, filter)
	f.git("fetch", "-q", "--no-tags", r.dir, "HEAD")
	f.git("reset", "-q", "--hard", "FETCH_HEAD")
	return f
}

// adapt runs the job's own script as the fetch Job does, and reads what it
// found with the job's own reader.
func adapt(t *testing.T, copied, project repo, env ...string) (*cellv1.DeployFit, string) {
	t.Helper()
	work := t.TempDir()
	script := "WORK=" + work + "\n"
	for _, f := range []string{"git_signin.sh", "git_adapt.sh"} {
		b, err := os.ReadFile(filepath.Join("../../internal/controller", f))
		if err != nil {
			t.Fatal(err)
		}
		script += string(b)
	}
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(gitEnv(), append([]string{"SIGNIN=" + work, "URL=file://" + copied.dir, "REF=main", "PROJECT=file://" + project.dir, "BASE="}, env...)...)
	// Neither repository is asked for the other's files: each time would be
	// a failed request, without the other's sign-in.
	if out, err := cmd.CombinedOutput(); err != nil || strings.Contains(string(out), "not our ref") {
		t.Fatalf("the script: %v\n%s", err, out)
	}
	fit, err := readFit(filepath.Join(work, "fit"))
	if err != nil {
		t.Fatal(err)
	}
	return fit, filepath.Join(work, "src")
}

func text(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const form = "number\ndate\ncustomer\naddress\namount\ntax\ntotal\nnotes\n"

// The company added a field to the form; the project moves on over three
// versions, the second collides, the company solves it, the third fits.
func TestChangesOverVersions(t *testing.T) {
	for _, filter := range []bool{true, false} {
		project := newRepo(t, filter)
		project.put("Start", "form.txt", form, "CHANGELOG.md", "# 1.0.0\n", "app.txt", "one\n")
		project.git("tag", "v1.0.0")
		copied := project.fork(filter)
		field := copied.put("Add the cost centre to the invoice form", "form.txt", strings.Replace(form, "customer\n", "customer\ncost centre\n", 1))

		// As it is: the version it is on, and what it changed.
		fit, src := adapt(t, copied, project)
		if fit.Result != cellv1.FitFits || fit.Version != "v1.0.0" || fit.Copy != field || fit.CommitCount != 1 || fit.FileCount != 1 ||
			fit.Commits[0].Subject != "Add the cost centre to the invoice form" || !slices.Equal(fit.Files, []string{"form.txt"}) {
			t.Fatalf("the copy as it is: %+v", fit)
		}
		if !strings.Contains(text(t, src, "form.txt"), "cost centre") {
			t.Fatal("the source lacks the copy's change")
		}

		// The first new version fits, twice with the same result.
		v11 := project.put("Show the total first\n\nFixes CVE-2026-1182.", "form.txt", strings.Replace(form, "notes\n", "notes\nfooter\n", 1), "app.txt", "two\n",
			"CHANGELOG.md", "# 1.1.0\n- Security: GHSA-ab12-cd34-ef56\n# 1.0.0\n")
		project.git("tag", "-a", "v1.1.0", "-m", "1.1.0")
		project.git("tag", "v1.2.0-rc.1")
		fit, src = adapt(t, copied, project, "TAKE=v1.1.0")
		if fit.Result != cellv1.FitFits || fit.Project != v11 || fit.Version != "v1.1.0" || fit.BaseVersion != "v1.0.0" || fit.Copy != field ||
			!slices.Equal(fit.Security, []string{"CVE-2026-1182", "GHSA-ab12-cd34-ef56"}) {
			t.Fatalf("v1.1.0: %+v", fit)
		}
		got := text(t, src, "form.txt")
		if !strings.Contains(got, "customer\ncost centre\naddress") || !strings.Contains(got, "footer") || text(t, src, "app.txt") != "two\n" {
			t.Fatalf("v1.1.0 with the change:\n%s", got)
		}
		if again, _ := adapt(t, copied, project, "TAKE=v1.1.0"); again.Tree != fit.Tree || fit.Tree == "" {
			t.Fatalf("the same commits gave %s, then %s", fit.Tree, again.Tree)
		}

		// The second changes the same lines.
		project.put("Split the customer into company and contact", "form.txt", strings.Replace(form, "customer\naddress\n", "company\ncontact\nstreet\n", 1)+"footer\n")
		project.git("tag", "v1.2.0")
		fit, src = adapt(t, copied, project, "TAKE=v1.2.0", "THROUGH=v1.1.0")
		if fit.Result != cellv1.FitCollides || fit.CollisionCount != 1 || len(fit.Security) != 0 {
			t.Fatalf("v1.2.0: %+v", fit)
		}
		c := fit.Collisions[0]
		if c.Path != "form.txt" || c.Kind != "content" || len(c.Lines) != 1 || len(c.Ours) != 1 || c.Ours[0].Subject != "Add the cost centre to the invoice form" ||
			len(c.Theirs) == 0 || c.Theirs[0].Subject != "Split the customer into company and contact" {
			t.Fatalf("what collides: %+v", c)
		}
		if strings.Contains(text(t, src, "form.txt"), "<<<<<<<") {
			t.Fatal("the source holds conflict markers")
		}

		// The person solves it in their copy, as the task says.
		copied.git("fetch", "-q", project.dir, "tag", "v1.2.0")
		cmd := exec.Command("git", "merge", "-q", "v1.2.0")
		cmd.Dir, cmd.Env = copied.dir, gitEnv()
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("their merge did not collide: %s", out)
		}
		copied.put("Merge v1.2.0: the cost centre follows the contact", "form.txt", strings.Replace(form, "customer\naddress\n", "company\ncontact\ncost centre\nstreet\n", 1)+"footer\n")
		fit, src = adapt(t, copied, project, "TAKE=v1.2.0", "THROUGH=v1.1.0")
		if fit.Result != cellv1.FitFits || fit.Version != "v1.2.0" || !strings.Contains(text(t, src, "form.txt"), "contact\ncost centre\nstreet") {
			t.Fatalf("the solved v1.2.0: %+v", fit)
		}

		// The third goes on from there by itself.
		project.put("Notes get a title", "form.txt", strings.Replace(strings.Replace(form, "customer\naddress\n", "company\ncontact\nstreet\n", 1), "notes", "title\nnotes", 1)+"footer\n")
		project.git("tag", "v1.3.0")
		fit, src = adapt(t, copied, project, "TAKE=v1.3.0", "THROUGH=v1.1.0 v1.2.0")
		got = text(t, src, "form.txt")
		if fit.Result != cellv1.FitFits || fit.BaseVersion != "v1.2.0" || !strings.Contains(got, "contact\ncost centre\nstreet") || !strings.Contains(got, "title\nnotes") {
			t.Fatalf("v1.3.0: %+v\n%s", fit, got)
		}
	}
}

// A fix the company took over early, which the project then changed
// further: against where the copy started both changed the same line, so the
// merge goes through the version in between, where they agree.
func TestMergeGoesThroughEarlierVersions(t *testing.T) {
	project := newRepo(t, true)
	project.put("Start", "app.txt", "a\nb\nc\nd\ne\nf\ng\n")
	project.git("tag", "v1.0.0")
	copied := project.fork(true)
	copied.put("Take the fix for b", "app.txt", "a\nfixed\nc\nd\ne\nf\ng\n")
	copied.put("Our logo line", "ours.txt", "ours\n")
	project.put("Fix b", "app.txt", "a\nfixed\nc\nd\ne\nf\ng\n")
	project.git("tag", "v1.1.0")
	project.put("Fix b better", "app.txt", "a\nfixed better\nc\nd\ne\nf\ng\n")
	project.git("tag", "v1.2.0")
	if fit, _ := adapt(t, copied, project, "TAKE=v1.2.0"); fit.Result != cellv1.FitCollides {
		t.Fatalf("without the version in between: %+v", fit)
	}
	fit, src := adapt(t, copied, project, "TAKE=v1.2.0", "THROUGH=v1.1.0")
	if fit.Result != cellv1.FitFits || fit.Steps != 1 || text(t, src, "app.txt") != "a\nfixed better\nc\nd\ne\nf\ng\n" || text(t, src, "ours.txt") != "ours\n" {
		t.Fatalf("through v1.1.0: %+v", fit)
	}
}

// Releases tagged on branches of their own: each bumps the version beside
// the main line, which is no change of the company's.
func TestReleasesOnBranches(t *testing.T) {
	project := newRepo(t, true)
	project.put("Start", "VERSION", "dev\n", "app.txt", "one\n")
	project.git("checkout", "-q", "-b", "release-1")
	project.put("Release 1.0.0", "VERSION", "1.0.0\n")
	project.git("tag", "v1.0.0")
	copied := project.fork(true)
	copied.put("Our own page", "page.txt", "ours\n")
	project.git("checkout", "-q", "main")
	project.put("More", "app.txt", "two\n")
	project.git("checkout", "-q", "-b", "release-2")
	project.put("Release 2.0.0", "VERSION", "2.0.0\n")
	project.git("tag", "v2.0.0")
	fit, src := adapt(t, copied, project, "TAKE=v2.0.0")
	if fit.Result != cellv1.FitFits || fit.BaseVersion != "v1.0.0" || text(t, src, "VERSION") != "2.0.0\n" || text(t, src, "page.txt") != "ours\n" {
		t.Fatalf("a release beside the main line: %+v", fit)
	}
}

// A copy made from a download shares no history: the platform asks which
// version it started from, and then knows the changes.
func TestCopyWithoutHistory(t *testing.T) {
	project := newRepo(t, true)
	project.put("Start", "app.txt", "one\ntwo\nthree\nfour\n")
	project.git("tag", "v1.0.0")
	copied := newRepo(t, true)
	copied.put("Our version", "app.txt", "one\ntwo\nthree\nfour\nours\n")
	project.put("Next", "app.txt", "zero\none\ntwo\nthree\nfour\n")
	project.git("tag", "v1.1.0")
	if fit, _ := adapt(t, copied, project); fit.Result != cellv1.FitFits || fit.Version != "" || fit.Base != "" {
		t.Fatalf("as it is: %+v", fit)
	}
	if fit, _ := adapt(t, copied, project, "TAKE=v1.1.0"); fit.Result != cellv1.FitUnrelated {
		t.Fatalf("without a start: %+v", fit)
	}
	fit, src := adapt(t, copied, project, "TAKE=v1.1.0", "BASE=v1.0.0")
	if fit.Result != cellv1.FitFits || fit.BaseVersion != "v1.0.0" || text(t, src, "app.txt") != "zero\none\ntwo\nthree\nfour\nours\n" {
		t.Fatalf("from v1.0.0: %+v", fit)
	}
}

// A file the project removed and the company changed, and one with a space
// in its name.
func TestCollisionKinds(t *testing.T) {
	project := newRepo(t, true)
	project.put("Start", "old page.txt", "a\nb\nc\n", "keep.txt", "x\n")
	project.git("tag", "1.0")
	copied := project.fork(true)
	copied.put("Our \x1b[31mred\x1b[0m page", "old page.txt", "a\nours\nc\n")
	project.git("rm", "-q", "old page.txt")
	project.git("commit", "-q", "-m", "Drop the old page")
	project.git("tag", "1.1")
	fit, _ := adapt(t, copied, project, "TAKE=1.1")
	if fit.Result != cellv1.FitCollides || len(fit.Collisions) != 1 || fit.Collisions[0].Path != "old page.txt" || fit.Collisions[0].Kind != "modify/delete" ||
		fit.Collisions[0].Ours[0].Subject != "Our [31mred[0m page" {
		t.Fatalf("a removed file: %+v", fit)
	}
}
