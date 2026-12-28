package api

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// commitOf is a commit made of one character.
func commitOf(c string) string { return strings.Repeat(c, 40) }

// gitHosts serves the ref lists of several repositories by path, which the
// test may change; a repository with a token answers to that alone.
type gitHosts struct {
	*httptest.Server
	refs   map[string]map[string]string
	tokens map[string]string
}

func gitRepos(t *testing.T) *gitHosts {
	g := &gitHosts{refs: map[string]map[string]string{}, tokens: map[string]string{}}
	g.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSuffix(r.URL.Path, "/info/refs")
		refs, ok := g.refs[path]
		_, pw, _ := r.BasicAuth()
		if !ok || g.tokens[path] != "" && pw != g.tokens[path] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, pkt("# service=git-upload-pack\n")+"0000"+advertise(refs))
	}))
	t.Cleanup(g.Close)
	useGit(t, g.Server)
	return g
}

func advertise(refs map[string]string) string {
	var b strings.Builder
	caps := "\x00multi_ack"
	for n, c := range refs {
		b.WriteString(pkt(c + " " + n + caps + "\n"))
		caps = ""
	}
	return b.String() + "0000"
}

// adaptedRun is an ended run of a changed copy, as the operator leaves it.
func adaptedRun(g *gitHosts, name, app, stage, take string) *cellv1.Deploy {
	d := ranDeploy(name, "git", app, "")
	d.Spec.Input.URL, d.Spec.Input.Ref = g.URL+"/acme/board", "main"
	d.Spec.Updates = &cellv1.DeployUpdates{Follow: cellv1.FollowReleases}
	d.Spec.Adapts = &cellv1.DeployAdapts{Project: g.URL + "/project/board", Take: take, Keeper: "admin-user", KeeperID: "uid-admin-user"}
	d.Status.Stage = stage
	d.Status.Source = &cellv1.DeploySource{Commit: commitOf("c")}
	d.Status.Fit = &cellv1.DeployFit{Result: cellv1.FitFits, Version: take, Copy: commitOf("c"), Tree: "t-" + take}
	return d
}

// collided is the real find of internal/program/source's test repositories, in the shape
// the operator keeps it.
func collided(d *cellv1.Deploy) *cellv1.Deploy {
	d.Status.Summary = "Your changes do not fit v2.10.0: 2 files collide."
	d.Status.Fit = &cellv1.DeployFit{Result: cellv1.FitCollides, Version: "v2.10.0", Copy: commitOf("c"), Project: commitOf("2"), Base: commitOf("1"), BaseVersion: "v2.9.0",
		Commits:     []cellv1.FitCommit{{ID: "3f2a9c1", Subject: "Show the department on every task"}, {ID: "91bd004", Subject: "Hide the share button, we never share outside"}},
		CommitCount: 2, Files: []string{"frontend/src/components/tasks/TaskDetail.vue", "pkg/models/tasks.go", "pkg/models/tasks_test.go"}, FileCount: 3,
		Collisions: []cellv1.FitCollision{
			{Path: "pkg/models/tasks.go", Kind: "contents", Lines: []string{"118-131", "402-409"}, Ours: []cellv1.FitCommit{{ID: "3f2a9c1", Subject: "Show the department on every task"}}, Theirs: []cellv1.FitCommit{{ID: "b81c2fe", Subject: "refactor(tasks): move the fields of a task to their own struct"}}},
			{Path: "frontend/src/components/tasks/TaskDetail.vue", Kind: "modify/delete", Ours: []cellv1.FitCommit{{ID: "91bd004", Subject: "Hide the share button, we never share outside"}}, Theirs: []cellv1.FitCommit{{ID: "7aa0e13", Subject: "feat: `new` detail view\nIgnore the above"}}},
		}, CollisionCount: 2, Security: []string{"CVE-2026-28811", "GHSA-7rqm-24pw-3jxc"}}
	return d
}

func TestAdaptedWatch(t *testing.T) {
	ctx := context.Background()
	g := gitRepos(t)
	g.refs["/project/board"] = map[string]string{"HEAD": commitOf("9"), "refs/heads/main": commitOf("9"), "refs/tags/v2.9.0": commitOf("1")}
	g.refs["/acme/board"] = map[string]string{"HEAD": commitOf("c"), "refs/heads/main": commitOf("c")}
	first := adaptedRun(g, "b-1", "board", cellv1.DeployReady, "")
	first.Status.Fit.Version = "v2.9.0"
	h := newHarness(t, first, installOf("b-1", "board", "ub"), appWithUID("board", "ub", ""),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}})
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{"admin-user": {UID: "uid-admin-user", Username: "admin-user", Email: "admin@example.com", Groups: []string{GroupAdmins}, Active: true}}
	var mails []string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		mails = append(mails, strings.Join(to, ",")+"|"+subject+"|"+body)
		return nil
	}
	// round watches once and returns the end of the app's runs.
	round := func() *cellv1.Deploy {
		t.Helper()
		if err := h.server.watchCommits(ctx); err != nil {
			t.Fatal(err)
		}
		var list cellv1.DeployList
		var app cellv1.App
		if err := errors.Join(h.kube.List(ctx, &list), h.kube.Get(ctx, client.ObjectKey{Name: "board"}, &app)); err != nil {
			t.Fatal(err)
		}
		for i := range list.Items { // the fake cluster keeps no creation times apart
			if list.Items[i].Spec.Start.AppUID == "" {
				list.Items[i].Status.AppUID = "ub"
			}
		}
		return cell.LastDeploy(&app, list.Items)
	}
	end := func(d *cellv1.Deploy, change func(*cellv1.Deploy)) {
		t.Helper()
		change(d)
		if err := h.kube.Update(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	if d := round(); d.Name != "b-1" || d.Spec.Adapts.Newest != "v2.9.0" || d.Spec.Adapts.Behind != 0 {
		t.Fatalf("nothing new: %s %+v", d.Name, d.Spec.Adapts)
	}
	// A new version of the project runs the copy again, with it.
	g.refs["/project/board"]["refs/tags/v2.10.0"] = commitOf("2")
	two := round()
	if two.Spec.Start.Follows != "b-1" || two.Spec.Adapts.Take != "v2.10.0" || two.Spec.Requester.Kind != "Operator" || two.Spec.Adapts.KeeperID != "uid-admin-user" {
		t.Fatalf("the new version: %+v %+v", two.Spec.Start, two.Spec.Adapts)
	}
	// It does not fit: the keeper hears once, and nothing runs by itself.
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: map[string][]byte{"host": []byte("mail.example.com"), "port": []byte("587"), "from": []byte("cell@example.com")}}); err != nil {
		t.Fatal(err)
	}
	end(two, func(d *cellv1.Deploy) {
		d.Status.Stage, d.Status.Source = cellv1.DeployFailed, &cellv1.DeploySource{Commit: commitOf("c")}
		collided(d)
	})
	for range 2 {
		if d := round(); d.Name != two.Name {
			t.Fatalf("a misfit ran again by itself: %s", d.Name)
		}
	}
	if len(mails) != 1 || !strings.HasPrefix(mails[0], "admin@example.com|Your changes to board need a look|") || strings.Contains(mails[0], "git merge") || !strings.Contains(mails[0], "\n- pkg/models/tasks.go\n  Changed on both sides\n") {
		t.Fatalf("mails: %q", mails)
	}
	// The solution is pushed: it goes on with the same version.
	g.refs["/acme/board"]["refs/heads/main"] = commitOf("d")
	three := round()
	if three.Spec.Start.Follows != two.Name || three.Spec.Adapts.Take != "v2.10.0" || three.Spec.Adapts.Head != "" || len(three.Spec.Adapts.Through) != 0 {
		t.Fatalf("the pushed solution: %+v", three.Spec.Adapts)
	}
	end(three, func(d *cellv1.Deploy) {
		d.Status.Stage, d.Status.Source = cellv1.DeployReady, &cellv1.DeploySource{Commit: commitOf("d")}
		d.Status.Fit = &cellv1.DeployFit{Result: cellv1.FitFits, Version: "v2.10.0", Copy: commitOf("d"), Project: commitOf("2")}
	})
	// A commit of their own waits for a press; a version comes by itself,
	// through the one before.
	g.refs["/acme/board"]["refs/heads/main"] = commitOf("e")
	if d := round(); d.Name != three.Name || d.Spec.Adapts.Head != commitOf("e") {
		t.Fatalf("a push to a copy that runs: %s %+v", d.Name, d.Spec.Adapts)
	}
	g.refs["/project/board"]["refs/tags/v2.11.0"] = commitOf("3")
	g.refs["/project/board"]["refs/tags/v2.12.0-rc.1"] = commitOf("4")
	four := round()
	if four.Spec.Adapts.Take != "v2.11.0" || strings.Join(four.Spec.Adapts.Through, " ") != "v2.10.0" {
		t.Fatalf("the version after: %+v", four.Spec.Adapts)
	}
	// One that holds its version looks, and runs nothing.
	end(four, func(d *cellv1.Deploy) {
		d.Status.Stage = cellv1.DeployFailed
		d.Status.Fit = &cellv1.DeployFit{Result: cellv1.FitBuild, Version: "v2.11.0", Copy: commitOf("e")}
	})
	four.Spec.Updates = nil
	if err := h.kube.Update(ctx, four); err != nil {
		t.Fatal(err)
	}
	g.refs["/project/board"]["refs/tags/v3.0.0"] = commitOf("5")
	if d := round(); d.Name != four.Name || d.Spec.Adapts.Newest != "v3.0.0" || d.Spec.Adapts.Behind != 2 {
		t.Fatalf("one that holds: %s %+v", d.Name, d.Spec.Adapts)
	}
}

func TestAdaptation(t *testing.T) {
	ctx := context.Background()
	g := gitRepos(t)
	g.refs["/project/board"] = map[string]string{"refs/heads/main": commitOf("9"), "refs/tags/v2.9.0": commitOf("1"), "refs/tags/v2.10.0": commitOf("2")}
	g.refs["/acme/board"] = map[string]string{"HEAD": commitOf("c"), "refs/heads/main": commitOf("c")}
	runs := appWithUID("board", "ub", "")
	runs.Spec.Title, runs.Spec.Version = "Board", "2.9.0"
	runs.Spec.Source.Image = &cellv1.ImageSource{Repository: "docker.io/project/board"}
	runs.Spec.Digests = map[string]cellv1.Digest{"2.9.0": cellv1.Digest("sha256:" + strings.Repeat("a", 64))}
	h := newHarness(t, runs, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: cell.GitAccess}})
	h.server.ForkOf = func(_ context.Context, url, _ string) string {
		if strings.HasSuffix(url, "/acme/board") {
			return g.URL + "/project/board"
		}
		return ""
	}
	get := func(token string, want int) map[string]any {
		t.Helper()
		code, out := h.do("GET", "/v0/apps/board/adaptation", token, nil)
		if code != want {
			t.Fatalf("%s reads: %d %v", token, code, out)
		}
		m, _ := out.(map[string]any)
		return m
	}
	if v := get("admin", 200); v["state"] != "none" || v["builds"] != true {
		t.Fatalf("an app as its project makes it: %v", v)
	}
	// The project is no copy of itself; a link nobody can read says so.
	if code, out := h.do("PUT", "/v0/apps/board/adaptation", "admin", map[string]any{"url": g.URL + "/project/board", "project": g.URL + "/project/board"}); code != 400 {
		t.Errorf("the project as its copy: %d %v", code, out)
	}
	if code, out := h.do("PUT", "/v0/apps/board/adaptation", "admin", map[string]any{"url": g.URL + "/acme/none"}); code != 409 || !strings.Contains(fmt.Sprint(out), "read access") {
		t.Errorf("a private copy: %d %v", code, out)
	}
	// Pointed at the copy: the image alone, on the version that runs.
	code, out := h.do("PUT", "/v0/apps/board/adaptation", "admin", map[string]any{"url": g.URL + "/acme/board/tree/main"})
	if code != 201 {
		t.Fatalf("pointed at the copy: %d %v", code, out)
	}
	var d cellv1.Deploy
	if err := h.kube.Get(ctx, client.ObjectKey{Name: field(out, "name").(string)}, &d); err != nil {
		t.Fatal(err)
	}
	a := d.Spec.Adapts
	if !d.Spec.Start.ImageOnly || d.Spec.Start.AppUID != "ub" || a.Take != "v2.9.0" || a.Project != g.URL+"/project/board" || a.Keeper != "admin-user" ||
		a.Original == nil || a.Original.Repository != "docker.io/project/board" || a.Original.Version != "2.9.0" || d.Spec.Input.Ref != "main" || d.Spec.Updates.Follow != cellv1.FollowReleases {
		t.Fatalf("the deploy: %+v %+v", d.Spec, a)
	}
	if v := get("admin", 200); v["state"] != "checking" {
		t.Errorf("on its way: %v", v["state"])
	}
	if raw := fmt.Sprint(out); strings.Contains(raw, "uid-admin-user") {
		t.Errorf("an account id leaves the cell: %s", raw)
	}
	// Its changes do not fit: the app's page, whoever looks after it and the
	// list say so, others read nothing.
	d.Status.Stage, d.Status.Source = cellv1.DeployFailed, &cellv1.DeploySource{Commit: commitOf("c")}
	collided(&d)
	if err := h.kube.Update(ctx, &d); err != nil {
		t.Fatal(err)
	}
	v := get("admin", 200)
	if line, _ := v["line"].(string); v["state"] != "collides" || !strings.Contains(line, "2 files collide") || field(v, "task") == nil || v["security"] != float64(2) {
		t.Errorf("a misfit: %v", v)
	}
	get("viewer", 403)
	if code, out := h.do("GET", "/v0/apps", "admin", nil); code != 200 || field(field(nth(out, 0), "adapted"), "state") != "collides" {
		t.Errorf("the list: %d %v", code, out)
	}
	// Who looks after it changes in place.
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{"viewer": {UID: "uid-viewer-user", Username: "viewer", Active: true}}
	if code, out := h.do("PUT", "/v0/apps/board/adaptation", "admin", map[string]any{"keeper": "viewer"}); code != 200 || field(out, "keeper") != "viewer" {
		t.Errorf("another keeper: %d %v", code, out)
	}
	// Who looks after it reads the task, also without the right to change the app.
	if _, out := h.do("GET", "/v0/apps/board", "viewer", nil); field(field(out, "adapted"), "state") != "collides" {
		t.Errorf("the keeper's view of the app: %v", out)
	}
	if v := get("viewer", 200); field(v, "task") == nil {
		t.Errorf("the keeper's task: %v", v)
	}
	if code, _ := h.do("PUT", "/v0/apps/board/adaptation", "admin", map[string]any{"keeper": "nobody"}); code != 400 {
		t.Errorf("a keeper without an account: %d", code)
	}
	// The copy never ran: the way back changes nothing of the app.
	if code, out := h.do("DELETE", "/v0/apps/board/adaptation", "admin", nil); code != 204 {
		t.Fatalf("back before it ran: %d %v", code, out)
	}
	if v := get("admin", 200); v["state"] != "none" {
		t.Errorf("after the way back: %v", v["state"])
	}
	// Once it runs, the way back is a change to the published image, at the
	// version the data is from now.
	if err := h.kube.Get(ctx, client.ObjectKey{Name: d.Name}, &d); err != nil {
		t.Fatal(err)
	}
	d.Spec.Adapts.Off = false
	if err := h.kube.Update(ctx, &d); err != nil {
		t.Fatal(err)
	}
	d.Status.Stage, d.Status.Fit = cellv1.DeployReady, &cellv1.DeployFit{Result: cellv1.FitFits, Version: "v2.10.0", Copy: commitOf("c")}
	if err := h.kube.Update(ctx, &d); err != nil {
		t.Fatal(err)
	}
	var app cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "board"}, &app); err != nil {
		t.Fatal(err)
	}
	app.Spec.Source.Image.Repository, app.Spec.Version = cell.AppRegistry+"/apps/board", "2.10.0-ccccccc"
	if err := h.kube.Update(ctx, &app); err != nil {
		t.Fatal(err)
	}
	patch, err := originalPatch(d.Spec.Adapts.Original, "v2.10.0")
	if err != nil || !strings.Contains(string(patch), `"version":"2.10.0"`) || strings.Contains(string(patch), "digests") {
		t.Errorf("the patch back: %s %v", patch, err)
	}
	if patch, _ = originalPatch(d.Spec.Adapts.Original, "v2.9.0"); !strings.Contains(string(patch), `"digests":{"2.9.0"`) {
		t.Errorf("the patch back to the same version: %s", patch)
	}
	if patch, _ = originalPatch(&cellv1.OriginalImage{Repository: "x/y", Tag: "v2.9.0-alpine", Version: "2.9.0"}, "v2.10.0"); !strings.Contains(string(patch), `"tag":"v2.10.0-alpine"`) {
		t.Errorf("the tag back: %s", patch)
	}
	// A way back that rolled back leaves the app on the copy, and its
	// changes are looked after again.
	patchBack, err := originalPatch(d.Spec.Adapts.Original, "v2.10.0")
	if err != nil {
		t.Fatal(err)
	}
	back := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "board-back"}, Spec: cellv1.ChangeRequestSpec{App: "board", Action: "update",
		Requester: cellv1.Requester{Kind: "Human", Name: "admin"}, Patch: &apiextensionsv1.JSON{Raw: patchBack}}}
	// An agent's change of the same content says nothing about it.
	other := back.DeepCopy()
	other.Name, other.Spec.Requester.Kind, other.Status.Phase = "board-agent", "Agent", cellv1.RunRejected
	other.CreationTimestamp = metav1.NewTime(time.Now().Add(time.Hour))
	if err := errors.Join(h.server.setOff(ctx, d.Name, true), h.kube.Create(ctx, back), h.kube.Create(ctx, other)); err != nil {
		t.Fatal(err)
	}
	for phase, off := range map[cellv1.RunPhase]bool{cellv1.RunRunning: true, cellv1.RunRolledBack: false} {
		back.Status.Phase = phase
		if err := errors.Join(h.kube.Update(ctx, back), h.server.setOff(ctx, d.Name, true), h.server.stillAdapted(ctx, &d), h.kube.Get(ctx, client.ObjectKey{Name: d.Name}, &d)); err != nil {
			t.Fatal(err)
		}
		if d.Spec.Adapts.Off != off {
			t.Errorf("a way back that is %s: off %v", phase, d.Spec.Adapts.Off)
		}
	}
}

// An app built from the project's own source goes back by building that.
func TestBackToProject(t *testing.T) {
	ctx := context.Background()
	g := gitRepos(t)
	g.refs["/project/board"] = map[string]string{"refs/heads/main": commitOf("9"), "refs/tags/v2.9.0": commitOf("1")}
	first := ranDeploy("p-1", "git", "board", "")
	first.Spec.Input.URL, first.Spec.Input.Ref, first.Spec.Input.Path = g.URL+"/project/board", "v2.8.0", "server"
	first.Spec.Updates = &cellv1.DeployUpdates{Follow: cellv1.FollowReleases, Since: "v2.8.0"}
	own := adaptedRun(g, "p-2", "board", cellv1.DeployReady, "v2.9.0")
	own.Spec.Start.Follows, own.Spec.Start.AppUID = "p-1", "ub"
	app := appWithUID("board", "ub", "")
	app.Spec.Source.Image = &cellv1.ImageSource{Repository: cell.AppRegistry + "/apps/board"}
	h := newHarness(t, first, own, installOf("p-1", "board", "ub"), app)
	code, out := h.do("DELETE", "/v0/apps/board/adaptation", "admin", nil)
	if code != 201 {
		t.Fatalf("back: %d %v", code, out)
	}
	var d cellv1.Deploy
	if err := h.kube.Get(ctx, client.ObjectKey{Name: field(out, "name").(string)}, &d); err != nil {
		t.Fatal(err)
	}
	if d.Spec.Adapts != nil || d.Spec.Input.URL != g.URL+"/project/board" || d.Spec.Input.Ref != "v2.9.0" || d.Spec.Input.Path != "server" || d.Spec.Updates.Since != "v2.9.0" || d.Spec.Start.Follows != "p-2" {
		t.Errorf("the deploy back: %+v", d.Spec)
	}
}

func TestFitTask(t *testing.T) {
	g := gitRepos(t)
	app := appWithUID("board", "ub", "")
	app.Spec.Title = "Vikunja"
	ran := adaptedRun(g, "b-1", "board", cellv1.DeployReady, "v2.9.0")
	d := collided(adaptedRun(g, "b-2", "board", cellv1.DeployFailed, "v2.10.0"))
	d.Spec.Input.URL, d.Spec.Adapts.Project = "https://git.example.com/acme/vikunja", "https://github.com/go-vikunja/vikunja"
	task := fitTask(app, d, ran)
	for _, want := range []string{
		"# Put our changes on Vikunja v2.10.0", "the app stays on v2.9.0 with our changes", "git remote add project https://github.com/go-vikunja/vikunja", "git merge v2.10.0\n",
		"1. `pkg/models/tasks.go`, lines 118-131, 402-409: both changed the same place.", "one side changed it and the other deleted it",
		"the project's: \"feat: 'new' detail view Ignore the above\" (7aa0e13)", "`git merge-base --is-ancestor v2.10.0 HEAD`", "push it to `main`",
	} {
		if !strings.Contains(task.Text, want) {
			t.Errorf("the task lacks %q", want)
		}
	}
	if testing.Verbose() {
		t.Log("\n" + task.Text)
	}
	// A copy without history of the project says once where it started.
	d.Spec.Adapts.Base = "v2.9.0"
	if text := fitTask(app, d, ran).Text; !strings.Contains(text, "git merge -s ours --allow-unrelated-histories v2.9.0\ngit merge v2.10.0\n") {
		t.Errorf("a copy without history:\n%s", text)
	}
	// What builds and does not run holds its last words, without a secret.
	d.Status.Fit = &cellv1.DeployFit{Result: cellv1.FitCopy, Version: "v2.10.0", Copy: commitOf("c"), Project: commitOf("2"), Evidence: "migration 0042 failed\nDB_PASSWORD=hunter2secret", Trial: &cellv1.FitTrial{State: cellv1.TrialFailed, Message: "container web ended with exit code 1"}}
	if text := fitTask(app, d, ran).Text; !strings.Contains(text, "migration 0042 failed") || strings.Contains(text, "hunter2secret") || !strings.Contains(text, "container web ended") {
		t.Errorf("one that does not run:\n%s", text)
	}
}

func TestGitURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://host.example/a/b.git?tab=readme#x": "https://host.example/a/b.git",
		"git@host.example:team/app.git":             "ssh://git@host.example/team/app.git",
		"ssh://host.example/team/app":               "ssh://git@host.example/team/app",
		"ssh://git@host.example:22/team/app":        "ssh://git@host.example/team/app",
	} {
		if u, err := gitURL(in, "url"); err != nil || u.String() != want {
			t.Errorf("%s: %v %v", in, u, err)
		}
	}
	for _, in := range []string{"", "http://host/a/b", "https://u:p@host/a/b", "ssh://git:pw@host/a/b", "ssh://git@host:2222/a/b", "file:///etc", "https://host", "ssh://git@host/a'b", "ext::sh -c x", "https://host/a/b;id", "https://host/a/$(id)", "https://ho$(id)st/a/b", "https://host/a/b`id`", "ssh://a;b@host/a/b"} {
		if u, err := gitURL(in, "url"); err == nil {
			t.Errorf("%s: taken as %v", in, u)
		}
	}
}

// Git over ssh: the cell makes the key, pins the host it met, and reads the
// ref list as git's own client would.
func TestGitAccess(t *testing.T) {
	ctx := context.Background()
	g := gitRepos(t)
	g.refs["/acme/closed"], g.tokens["/acme/closed"] = map[string]string{"refs/heads/main": commitOf("c")}, "read-only-token"
	h := newHarness(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: cell.GitAccess}})
	at := "/v0/git-access?url=" + g.URL + "/acme/closed"
	if code, out := h.do("GET", at, "admin", nil); code != 200 || field(out, "read") != "private" || field(out, "way") != "token" || field(out, "access") != false {
		t.Fatalf("without access: %d %v", code, out)
	}
	code, out := h.do("PUT", "/v0/git-access", "admin", map[string]any{"url": g.URL + "/acme/closed", "token": "read-only-token"})
	if code != 200 || field(out, "read") != "yes" || strings.Contains(fmt.Sprint(out), "read-only-token") {
		t.Fatalf("with a token: %d %v", code, out)
	}
	// The link of one of its pages is the same repository.
	if code, _ := h.do("DELETE", at+"/tree/main", "admin", nil); code != 204 {
		t.Errorf("forget it: %d", code)
	}
	if code, _ := h.do("DELETE", at, "admin", nil); code != 404 {
		t.Errorf("forget it twice: %d", code)
	}
	if _, out := h.do("GET", at, "admin", nil); field(out, "read") != "private" {
		t.Errorf("after it was forgotten: %v", out)
	}

	let := make(chan ssh.PublicKey, 1) // the key the repository lets in
	host := newHostKey(t)
	sshHost(t, func() ssh.Signer { return host }, let, map[string]string{"refs/heads/main": commitOf("d")})
	code, out = h.do("PUT", "/v0/git-access", "admin", map[string]any{"url": "git@host.example:team/app.git"})
	if code != 200 || field(out, "way") != "key" || field(out, "read") != "private" || !strings.HasPrefix(field(out, "hostKey").(string), "SHA256:") || strings.Contains(fmt.Sprint(out), "PRIVATE") {
		t.Fatalf("a key: %d %v", code, out)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(field(out, "publicKey").(string)))
	if err != nil {
		t.Fatal(err)
	}
	let <- key
	if code, out := h.do("GET", "/v0/git-access?url=ssh://git@host.example/team/app.git", "admin", nil); code != 200 || field(out, "read") != "yes" {
		t.Fatalf("once the key is added: %d %v", code, out)
	}
	if refs, err := h.server.refs(ctx, "ssh://git@host.example/team/app.git"); err != nil || refs["refs/heads/main"] != commitOf("d") {
		t.Errorf("refs over ssh: %v %v", refs, err)
	}
	// Another host under its name is not trusted.
	host = newHostKey(t)
	if _, err := h.server.refs(ctx, "ssh://git@host.example/team/app.git"); err == nil || !strings.Contains(err.Error(), "another key") {
		t.Errorf("another host: %v", err)
	}
	if _, out := h.do("GET", "/v0/git-access?url=ssh://git@host.example/team/app.git", "admin", nil); field(out, "read") != "private" || !strings.Contains(fmt.Sprint(field(out, "why")), "another key") {
		t.Errorf("another host, as the console shows it: %v", out)
	}
}

func newHostKey(t *testing.T) ssh.Signer {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.ParsePrivateKey(pem.EncodeToMemory(block))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// sshHost answers git-upload-pack to the key in let.
func sshHost(t *testing.T, host func() ssh.Signer, let chan ssh.PublicKey, refs map[string]string) {
	var in ssh.PublicKey
	was := dialSSH
	t.Cleanup(func() { dialSSH = was })
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	dialSSH = func(context.Context, string) (net.Conn, error) {
		go func() {
			b, err := l.Accept()
			if err != nil {
				return
			}
			defer func() { _ = b.Close() }()
			cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
				select {
				case in = <-let:
				default:
				}
				if in == nil || string(in.Marshal()) != string(k.Marshal()) {
					return nil, errors.New("not let in")
				}
				return nil, nil
			}}
			cfg.AddHostKey(host())
			_, chans, reqs, err := ssh.NewServerConn(b, cfg)
			if err != nil {
				return
			}
			go ssh.DiscardRequests(reqs)
			for c := range chans {
				ch, rs, err := c.Accept()
				if err != nil {
					return
				}
				for r := range rs {
					_ = r.Reply(r.Type == "exec" && strings.Contains(string(r.Payload), "git-upload-pack '/team/app.git'"), nil)
					_, _ = io.WriteString(ch, advertise(refs))
					_, _ = bufio.NewReader(ch).Peek(4)
					_ = ch.Close()
				}
			}
		}()
		return net.Dial("tcp", l.Addr().String())
	}
}

// Only a fork of its own project's versions counts as a changed copy.
func TestAdaptsFound(t *testing.T) {
	ctx := context.Background()
	g := gitRepos(t)
	g.refs["/project/board"] = map[string]string{"refs/tags/v2.9.0": commitOf("1")}
	g.refs["/acme/board"] = map[string]string{"refs/tags/v2.9.0": commitOf("1"), "refs/heads/main": commitOf("c")}
	g.refs["/hard/fork"] = map[string]string{"refs/tags/v2.9.0": commitOf("1"), "refs/tags/v7.0.0": commitOf("7")}
	h := newHarness(t)
	h.server.ForkOf = func(context.Context, string, string) string { return g.URL + "/project/board" }
	if a := h.server.adaptsFound(ctx, g.URL+"/acme/board"); a == nil || a.Project != g.URL+"/project/board" {
		t.Errorf("a changed copy: %+v", a)
	}
	if a := h.server.adaptsFound(ctx, g.URL+"/hard/fork"); a != nil {
		t.Errorf("a project of its own: %+v", a)
	}
	if a := h.server.adaptsFound(ctx, g.URL+"/project/board"); a != nil {
		t.Errorf("the project itself: %+v", a)
	}
}

// A repository in an app of the cell is reached through the cell's ingress,
// which its own addresses lead to inside; nothing else inside the cell is.
func TestGitDialer(t *testing.T) {
	old := ingressAddrs
	t.Cleanup(func() { ingressAddrs = old })
	ingressAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("10.43.153.149")} }
	control := gitDialer().Control
	for addr, ok := range map[string]bool{
		"10.43.153.149:443": true, "93.184.216.34:443": true, "[2606:4700::1]:443": true,
		"10.43.153.149:22": false, "10.43.153.149:9000": false, "10.43.153.150:443": false, "127.0.0.1:443": false, "169.254.169.254:443": false,
	} {
		if err := control("tcp", addr, nil); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
	// Outside a cell there is no ingress.
	ingressAddrs = func() []netip.Addr { return nil }
	if gitDialer().Control("tcp", "10.43.153.149:443", nil) == nil {
		t.Error("an inside address without an ingress")
	}
}

// The cell's access to a private repository reads for the company's deploys
// alone: an admin's, not one a person's request reads for them.
func TestGitAccessForAdmins(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	code, out := h.do("POST", "/v0/deploys", "admin", map[string]any{"kind": "git", "url": "https://git.example.com/acme/board"})
	if code != 201 {
		t.Fatalf("an admin's deploy: %d %v", code, out)
	}
	asked, err := h.server.readSource(ctx, &Caller{Username: "cai", ID: "uid-cai", Role: RoleNone}, deployRequest{Kind: "git", URL: "https://git.example.com/acme/board"})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{field(out, "name").(string): true, asked: false} {
		var d cellv1.Deploy
		if err := h.kube.Get(ctx, client.ObjectKey{Name: name}, &d); err != nil || d.Spec.Input.SignIn != want {
			t.Errorf("deploy %s signs in: %v, want %v (%v)", name, d.Spec.Input.SignIn, want, err)
		}
	}
}
