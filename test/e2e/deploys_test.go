//go:build e2e

package e2e

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The deploy pipeline on a cell (E-186 to E-199, E-316, E-355): a published
// image, a Compose file and a Git repository each become a personal app its
// owner alone opens; a personal app shared becomes a company app once an
// admin approves; a deploy runs again from its source; credentials only the
// person knows reach the app and nobody reads them back.

// deployPrefix starts the names of the test's apps and people:
// E2E_APP_PREFIX keeps runs on a shared cell apart.
func deployPrefix() string { return cmp.Or(os.Getenv("E2E_APP_PREFIX"), "e2e-") }

type deployRun struct {
	tc           *testCell
	admin, owner *apiClient
}

// newDeployRun signs in an admin and a person of cell-admins who owns the
// personal apps (gate 1 of E-191: personal apps are for admins).
func newDeployRun(t *testing.T) *deployRun {
	t.Helper()
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	return &deployRun{tc: tc, admin: admin, owner: person(t, admin, "owner", "cell-admins")}
}

// needsModel skips a test whose app an agent packs, on a cell where none works:
// what the packer makes of its sources is in test/evals.
func needsModel(t *testing.T, admin *apiClient) {
	t.Helper()
	if field(admin.do(t, http.MethodGet, "/v0/models", nil, http.StatusOK), "configured") != true {
		t.Skip("the cell has no model provider: its agents take no task")
	}
}

// person makes a person for the test, deleted when it ends. The name is
// the same in every run (account removes one a stopped run left), so a
// person's own app keeps its address and the cell's kept certificate for
// it (E-477): a new name per run asked Let's Encrypt for a new one each time.
func person(t *testing.T, admin *apiClient, role string, groups ...string) *apiClient {
	t.Helper()
	return admin.account(t, deployPrefix()+role, e2ePassword, groups...)
}

// deploy drops req in the box and returns the deploy's name; it starts
// Queued (E-186).
func (a *apiClient) deploy(t *testing.T, req map[string]any) string {
	t.Helper()
	d := a.do(t, http.MethodPost, "/v0/deploys", req, http.StatusCreated)
	if st := field(d, "stage"); st != "Queued" {
		t.Fatalf("a new deploy is %v, want Queued: %v", st, d)
	}
	return field(d, "name").(string)
}

// waitDeploy polls deploy name until it reaches stage want; it fails when
// the deploy ends in another stage.
func (a *apiClient) waitDeploy(t *testing.T, name, want string, timeout time.Duration) map[string]any {
	t.Helper()
	var d map[string]any
	waitFor(t, timeout, func() error {
		d = a.do(t, http.MethodGet, "/v0/deploys/"+name, nil, http.StatusOK).(map[string]any)
		switch st := d["stage"]; st {
		case want:
			return nil
		case "Ready", "Failed", "Cancelled":
			t.Fatalf("deploy %s ended %v, want %s: %v (path %v)", name, st, want, d["summary"], stages(d))
		}
		return fmt.Errorf("deploy %s is %v: %v", name, d["stage"], d["summary"])
	})
	t.Logf("deploy %s is %s: %v (path %v)", name, want, d["summary"], stages(d))
	return d
}

// stages is the path a deploy took, from its history.
func stages(d map[string]any) []string {
	var out []string
	for _, e := range d["history"].([]any) {
		out = append(out, field(e, "stage").(string))
	}
	return out
}

// wentThrough fails unless deploy d passed the stages want in this order.
func wentThrough(t *testing.T, d map[string]any, want ...string) {
	t.Helper()
	path, i := stages(d), 0
	for _, s := range path {
		if i < len(want) && s == want[i] {
			i++
		}
	}
	if i < len(want) {
		t.Fatalf("deploy %v went %v, want %v in order", d["name"], path, want)
	}
}

// opens signs username in to the app at url and returns the page it serves.
func (r *deployRun) opens(t *testing.T, url, username string) string {
	t.Helper()
	// The ingress serves a new certificate a few seconds after it is issued.
	waitFor(t, time.Minute, func() error {
		resp, err := r.tc.hc.Get(url + "/")
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	})
	resp := r.tc.login(t, r.tc.browser(t), url+"/", username, e2ePassword)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s opens %s: HTTP %d %.300s", username, url, resp.StatusCode, body)
	}
	return body
}

// refused fails unless the cell's login turns username away from url.
func (r *deployRun) refused(t *testing.T, url, username string) {
	t.Helper()
	if _, denied := r.tc.tryLogin(t, r.tc.browser(t), url+"/", username, e2ePassword); denied == "" {
		t.Fatalf("%s opened %s", username, url)
	}
}

// start starts deploy name as app; when the test ends the deploy is
// cancelled if it still runs, and the app removed.
func (r *deployRun) start(t *testing.T, a *apiClient, name, app, mode string) {
	t.Helper()
	run := map[string]any{"name": app, "mode": mode}
	forReal(t, run)
	a.do(t, http.MethodPost, "/v0/deploys/"+name+"/start", run, http.StatusAccepted)
	r.started(t, a, name, app, mode)
}

// started cancels deploy name when the test ends, if it still runs, and
// removes its app.
func (r *deployRun) started(t *testing.T, a *apiClient, name, app, mode string) {
	t.Helper()
	t.Cleanup(func() {
		remover := r.owner
		if mode == "company" {
			remover = r.admin
		}
		r.removeApp(t, remover, app)
	})
	t.Cleanup(func() {
		if code, out := a.call(t, http.MethodPost, "/v0/deploys/"+name+"/cancel", nil); code != http.StatusAccepted && code != http.StatusConflict {
			t.Errorf("cancel deploy %s: HTTP %d %v", name, code, out)
		}
	})
}

// removeApp removes app with its data through a change: the owner's own
// personal app by policy, anything else once admin approves.
func (r *deployRun) removeApp(t *testing.T, a *apiClient, app string) {
	t.Helper()
	code, cr := a.call(t, http.MethodDelete, "/v0/apps/"+app+"?deleteData=true&reason=e2e", nil)
	switch {
	case code == http.StatusNotFound:
		return
	case code != http.StatusAccepted:
		t.Errorf("remove %s: HTTP %d %v", app, code, cr)
		return
	}
	name := field(cr, "name").(string)
	if field(cr, "approval", "decision") == nil {
		r.admin.approve(t, name)
	}
	a.waitChange(t, name, 10*time.Minute, "Succeeded")
	waitFor(t, 5*time.Minute, func() error {
		if code, _ := a.call(t, http.MethodGet, "/v0/apps/"+app, nil); code != http.StatusNotFound {
			return fmt.Errorf("app %s is still there", app)
		}
		return nil
	})
}

// TestDeployImage: a published image becomes a personal app its owner
// alone opens, with an expiry the login's sign-ins move (E-189, E-192);
// shared, it becomes a company app everyone opens once an admin approves
// (E-193).
func TestDeployImage(t *testing.T) {
	r := newDeployRun(t)
	other := person(t, r.admin, "other")
	app := deployPrefix() + "img"

	name := r.owner.deploy(t, map[string]any{"kind": "image", "url": "traefik/whoami:v1.11.0"})
	d := r.owner.waitDeploy(t, name, "Understood", 3*time.Minute)
	if p := fmt.Sprint(field(d, "detected", "platforms")); !strings.Contains(p, "linux/amd64") || !strings.Contains(p, "linux/arm64") {
		t.Fatalf("whoami's platforms read as %s", p)
	}
	r.start(t, r.owner, name, app, "personal")
	d = r.owner.waitDeploy(t, name, "Ready", 10*time.Minute)
	wentThrough(t, d, "Understood", "Start", "Check", "Ready")
	url := d["url"].(string)
	// A multi-arch image runs on every machine (E-360).
	if a := kubectl(t, "get", "apps.cell.internal", app, "-o", "jsonpath={.spec.architectures}"); a != "" {
		t.Fatalf("app %s runs only on %s", app, a)
	}

	// Only the owner reaches it (E-189).
	if body := r.opens(t, url, r.owner.username); !strings.Contains(body, r.owner.username) {
		t.Fatalf("whoami does not name %s: %.500s", r.owner.username, body)
	}
	r.refused(t, url, other.username)

	// Expiry (E-192) by its state: 14 days from the start, and the owner's
	// sign-in is on the login's record (A-27), which moves it.
	got := r.owner.do(t, http.MethodGet, "/v0/apps/"+app, nil, http.StatusOK)
	expires, err := time.Parse(time.RFC3339, fmt.Sprint(field(got, "expiresAt")))
	if err != nil || expires.Before(time.Now().Add(13*24*time.Hour)) || expires.After(time.Now().Add(14*24*time.Hour+time.Minute)) {
		t.Fatalf("app %s expires %v (%v), want in 14 days", app, field(got, "expiresAt"), err)
	}
	used, err := r.tc.ident.LastUse(context.Background(), app, r.owner.username)
	if err != nil || time.Since(used) > 10*time.Minute {
		t.Fatalf("the login's last sign-in of %s to %s: %v %v", r.owner.username, app, used, err)
	}

	t.Run("share", func(t *testing.T) {
		team := app + "-team"
		share := r.owner.deploy(t, map[string]any{"kind": "app", "app": app})
		r.owner.waitDeploy(t, share, "Understood", 2*time.Minute)
		r.start(t, r.owner, share, team, "company")
		d := r.owner.waitDeploy(t, share, "WaitingForApproval", 5*time.Minute)
		r.admin.approve(t, d["change"].(string))
		d = r.owner.waitDeploy(t, share, "Ready", 10*time.Minute)
		// Only admins reach a new company app until its setup is done (E-420).
		cr := r.admin.do(t, http.MethodPost, "/v0/apps/"+team+"/first-sign-in/done", nil, http.StatusAccepted)
		r.admin.waitChange(t, field(cr, "name").(string), 5*time.Minute, "Succeeded")
		// The tested image, by its digest.
		img, _ := field(d, "image").(string)
		if !strings.Contains(img, "@sha256:") {
			t.Fatalf("the company app runs %q, not the tested digest", img)
		}
		if body := r.opens(t, d["url"].(string), other.username); !strings.Contains(body, other.username) {
			t.Fatalf("the company app does not name %s: %.500s", other.username, body)
		}
	})

	// The owner changes the running app with the switches of its start
	// (E-361): a cache and a setting, decided by policy for a personal app.
	t.Run("setup", func(t *testing.T) {
		cr := r.owner.do(t, http.MethodPut, "/v0/apps/"+app+"/setup", map[string]any{"setup": map[string]any{
			"cache": map[string]any{"use": true}, "settings": []any{map[string]any{"name": "E2E_SETTING", "value": "on"}},
		}}, http.StatusAccepted)
		if by := field(cr, "approval", "by"); by != "policy:personal" {
			t.Fatalf("the setup change was decided by %v", by)
		}
		r.owner.waitChange(t, field(cr, "name").(string), 10*time.Minute, "Succeeded")
		env := kubectl(t, "-n", "app-"+app, "get", "deployments", "-o", "jsonpath={.items[*].spec.template.spec.containers[*].env[*].name}")
		for _, want := range []string{"E2E_SETTING", "REDIS_URL"} {
			if !slices.Contains(strings.Fields(env), want) {
				t.Fatalf("app %s's containers read %s, want %s", app, env, want)
			}
		}
		if body := r.opens(t, url, r.owner.username); !strings.Contains(body, r.owner.username) {
			t.Fatalf("after the setup change whoami does not name %s: %.500s", r.owner.username, body)
		}
	})
}

// TestDeployCompose: the packer turns a Compose file into a personal app
// (E-187, E-316).
func TestDeployCompose(t *testing.T) {
	r := newDeployRun(t)
	needsModel(t, r.admin)
	app := deployPrefix() + "compose"
	name := r.owner.deploy(t, map[string]any{"kind": "compose", "text": "services:\n  web:\n    image: traefik/whoami:v1.11.0\n    ports:\n      - \"8080:80\"\n"})
	d := r.owner.waitDeploy(t, name, "Understood", 2*time.Minute)
	if s := fmt.Sprint(field(d, "detected", "services")); s != "[web]" {
		t.Fatalf("services read as %s", s)
	}
	r.start(t, r.owner, name, app, "personal")
	d = r.owner.waitDeploy(t, name, "Ready", 15*time.Minute)
	wentThrough(t, d, "Understood", "Build", "Start", "Check", "Ready")
	if body := r.opens(t, d["url"].(string), r.owner.username); !strings.Contains(body, r.owner.username) {
		t.Fatalf("whoami does not name %s: %.500s", r.owner.username, body)
	}
}

// TestDeployGit: a folder of a public repository is fetched, built in the
// cell and packed into a personal app (E-187, E-188, E-316); run again, it
// reads the branch anew and keeps the app running (E-195).
func TestDeployGit(t *testing.T) {
	r := newDeployRun(t)
	app := deployPrefix() + "git"
	name := r.owner.deploy(t, gitFolder("test/deploy/hello"))
	d := r.owner.waitDeploy(t, name, "Understood", 10*time.Minute)
	if k := field(d, "detected", "kind"); k != "dockerfile" || d["commit"] == nil {
		t.Fatalf("the folder reads as %v, commit %v", k, d["commit"])
	}
	r.start(t, r.owner, name, app, "personal")
	d = r.owner.waitDeploy(t, name, "Ready", 20*time.Minute)
	wentThrough(t, d, "Reading", "Understood", "Build", "Start", "Check", "Ready")
	url, first := d["url"].(string), d
	if body := r.opens(t, url, r.owner.username); !strings.Contains(body, "hello from a deploy") {
		t.Fatalf("the built app serves %.300s", body)
	}

	// Update from source: a new commit rebuilds and updates the app, the
	// same one leaves it as it runs.
	again := field(r.owner.do(t, http.MethodPost, "/v0/deploys/"+name+"/again", nil, http.StatusCreated), "name").(string)
	d = r.owner.waitDeploy(t, again, "Ready", 20*time.Minute)
	if field(d, "start", "follows") != name {
		t.Fatalf("deploy %s follows %v, want %s", again, field(d, "start", "follows"), name)
	}
	if d["commit"] == first["commit"] && slices.Contains(stages(d), "Build") {
		t.Fatalf("deploy %s built commit %v again: %v", again, d["commit"], stages(d))
	}
	if body := r.opens(t, url, r.owner.username); !strings.Contains(body, "hello from a deploy") {
		t.Fatalf("run again, the app serves %.300s", body)
	}

	// E2E_FOLLOW=1: switch on every new commit (E-363), then wait for a
	// new commit on the branch, which the cell finds within 5 minutes and
	// runs the deploy again by itself; push one meanwhile.
	if os.Getenv("E2E_FOLLOW") == "" {
		return
	}
	if u := r.owner.do(t, http.MethodPut, "/v0/deploys/"+again+"/updates", map[string]any{"follow": "commits"}, http.StatusOK); field(u, "updates", "follow") != "commits" {
		t.Fatalf("deploy %s follows %v", again, field(u, "updates"))
	}
	next := r.followedBy(t, again)
	d = r.owner.waitDeploy(t, next["name"].(string), "Ready", 20*time.Minute)
	if d["commit"] == field(r.owner.do(t, http.MethodGet, "/v0/deploys/"+again, nil, http.StatusOK), "commit") {
		t.Fatalf("deploy %s read the commit it follows", d["name"])
	}
	if body := r.opens(t, url, r.owner.username); !strings.Contains(body, "hello from a deploy") {
		t.Fatalf("after the new commit, the app serves %.300s", body)
	}
}

// TestDeployGitReleases (E2E_FOLLOW=1): a pasted release page deploys its
// tag; switched to each new release, the cell moves the app to the newest
// one by itself within 5 minutes (E-363).
func TestDeployGitReleases(t *testing.T) {
	if os.Getenv("E2E_FOLLOW") == "" {
		t.Skip("E2E_FOLLOW is not set")
	}
	r := newDeployRun(t)
	app := deployPrefix() + "release"
	name := r.owner.deploy(t, map[string]any{"kind": "git", "url": "https://github.com/traefik/whoami/releases/tag/v1.11.0"})
	d := r.owner.waitDeploy(t, name, "Understood", 10*time.Minute)
	if field(d, "input", "url") != "https://github.com/traefik/whoami" || field(d, "input", "ref") != "v1.11.0" {
		t.Fatalf("the release page reads as %v", d["input"])
	}
	r.start(t, r.owner, name, app, "personal")
	url := r.owner.waitDeploy(t, name, "Ready", 20*time.Minute)["url"].(string)

	if u := r.owner.do(t, http.MethodPut, "/v0/deploys/"+name+"/updates", map[string]any{"follow": "releases"}, http.StatusOK); field(u, "updates", "since") != "v1.11.0" {
		t.Fatalf("deploy %s follows %v", name, field(u, "updates"))
	}
	next := r.followedBy(t, name)
	if ref := field(next, "input", "ref"); ref == "v1.11.0" || field(next, "updates", "since") != ref {
		t.Fatalf("deploy %v runs %v and follows %v", next["name"], ref, next["updates"])
	}
	r.owner.waitDeploy(t, next["name"].(string), "Ready", 20*time.Minute)
	if body := r.opens(t, url, r.owner.username); !strings.Contains(body, r.owner.username) {
		t.Fatalf("after the new release whoami does not name %s: %.500s", r.owner.username, body)
	}
}

// followedBy waits until the commit watch runs deploy name again (E-363)
// and returns the deploy it started.
func (r *deployRun) followedBy(t *testing.T, name string) map[string]any {
	t.Helper()
	var next map[string]any
	waitFor(t, 20*time.Minute, func() error {
		for _, e := range r.owner.do(t, http.MethodGet, "/v0/deploys", nil, http.StatusOK).([]any) {
			if field(e, "start", "follows") == name {
				next = e.(map[string]any)
				return nil
			}
		}
		return fmt.Errorf("no deploy follows %s yet", name)
	})
	if field(next, "requester", "kind") != "Operator" {
		t.Fatalf("deploy %v was started by %v, not the commit watch", next["name"], next["requester"])
	}
	return next
}

// gitFolder is a deploy of a folder of this repository: E2E_GIT_REF names
// the branch (default main).
func gitFolder(path string) map[string]any {
	return map[string]any{"kind": "git", "url": "https://github.com/eigen-hq/eigen-platform", "ref": cmp.Or(os.Getenv("E2E_GIT_REF"), "main"), "path": path}
}

// TestDeployRailpack: a folder without a Dockerfile, a static site here,
// is built by Railpack in the cell (E-188, A-26).
func TestDeployRailpack(t *testing.T) {
	r := newDeployRun(t)
	app := deployPrefix() + "site"
	name := r.owner.deploy(t, gitFolder("test/deploy/site"))
	d := r.owner.waitDeploy(t, name, "Understood", 10*time.Minute)
	if k := field(d, "detected", "kind"); k != "language" {
		t.Fatalf("the folder reads as %v", k)
	}
	r.start(t, r.owner, name, app, "personal")
	d = r.owner.waitDeploy(t, name, "Ready", 20*time.Minute)
	if body := r.opens(t, d["url"].(string), r.owner.username); !strings.Contains(body, "hello from Railpack") {
		t.Fatalf("the built site serves %.300s", body)
	}
}

// TestDeployCredentials: a deploy waits for what only the person knows,
// takes it write-only and gives it to the app (E-199).
func TestDeployCredentials(t *testing.T) {
	r := newDeployRun(t)
	app := deployPrefix() + "cred"
	const value = "e2e-credential-value-7"
	manifest := `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: whoami
spec:
  title: Whoami
  version: "1.11.0"
  source:
    image:
      repository: traefik/whoami
      tag: "v{{ .app.version }}"
  access:
    port: 80
    auth:
      mode: proxy
  needs:
    credentials:
      - name: E2E_TOKEN
        description: Any value
`
	name := r.owner.deploy(t, map[string]any{"kind": "manifest", "text": manifest})
	r.owner.waitDeploy(t, name, "Understood", 3*time.Minute)
	r.start(t, r.owner, name, app, "personal")
	d := r.owner.waitDeploy(t, name, "WaitingForYou", 5*time.Minute)
	if c := fmt.Sprint(d["credentials"]); !strings.Contains(c, "E2E_TOKEN") || strings.Contains(c, "set:true") {
		t.Fatalf("the deploy asks for %s", c)
	}
	r.owner.do(t, http.MethodPut, "/v0/deploys/"+name+"/credentials", map[string]any{"values": map[string]string{"E2E_TOKEN": value}}, http.StatusNoContent)
	d = r.owner.waitDeploy(t, name, "Ready", 10*time.Minute)
	if raw, _ := json.Marshal(d); strings.Contains(string(raw), value) || !strings.Contains(fmt.Sprint(d["credentials"]), "set:true") {
		t.Fatalf("the deploy shows %s", raw)
	}
	// The app's containers get it from the store, which holds the value.
	store := kubectl(t, "-n", cell.CredentialsNamespace, "get", "secret", cell.CredentialStore(app, r.owner.username), "-o", "jsonpath={.data.E2E_TOKEN}")
	if got, err := base64.StdEncoding.DecodeString(store); err != nil || string(got) != value {
		t.Fatalf("the credential store of %s holds %q for E2E_TOKEN (%v)", app, got, err)
	}
	env := kubectl(t, "-n", "app-"+app, "get", "deployments", "-o", "jsonpath={.items[*].spec.template.spec.containers[*].env[*].name}")
	if !slices.Contains(strings.Fields(env), "E2E_TOKEN") {
		t.Fatalf("app %s's containers read %s", app, env)
	}
}

// TestDeployPlacement: an app runs where its images run, found from the
// images of the manifest it installs (E-360): an image for one
// architecture, and a Compose file through the packer. One the cell has no
// room for fails before it installs, and so does an image that runs on none of
// the cell's machines.
func TestDeployPlacement(t *testing.T) {
	r := newDeployRun(t)
	machines := strings.Fields(kubectl(t, "get", "nodes", "-o", `jsonpath={.items[*].metadata.labels.kubernetes\.io/arch}`))
	runsOn := func(t *testing.T, app string) string {
		t.Helper()
		var nodes string
		waitFor(t, 2*time.Minute, func() error {
			if nodes = kubectl(t, "-n", "app-"+app, "get", "pods", "-l", "app.kubernetes.io/name="+app, "-o", "jsonpath={.items[*].spec.nodeName}"); nodes == "" {
				return fmt.Errorf("app %s has no pod on a machine", app)
			}
			return nil
		})
		var archs []string
		for _, n := range strings.Fields(nodes) {
			archs = append(archs, kubectl(t, "get", "node", n, "-o", `jsonpath={.metadata.labels.kubernetes\.io/arch}`))
		}
		return strings.Join(slices.Compact(archs), " ")
	}
	for _, c := range []struct{ name, arch string }{{"amd64/nginx:1.29-alpine", "amd64"}, {"arm64v8/nginx:1.29-alpine", "arm64"}} {
		t.Run(c.arch, func(t *testing.T) {
			app := deployPrefix() + "place-" + c.arch
			name := r.owner.deploy(t, map[string]any{"kind": "image", "url": c.name})
			if !slices.Contains(machines, c.arch) {
				d := r.owner.waitDeploy(t, name, "Failed", 3*time.Minute)
				if s := fmt.Sprint(d["summary"]); !strings.HasPrefix(s, "The image runs on linux/"+c.arch+"; the cell's machines are ") {
					t.Fatalf("the deploy says %s", s)
				}
				return
			}
			r.owner.waitDeploy(t, name, "Understood", 3*time.Minute)
			r.start(t, r.owner, name, app, "personal")
			r.owner.waitDeploy(t, name, "Ready", 10*time.Minute)
			if got := kubectl(t, "get", "apps.cell.internal", app, "-o", "jsonpath={.spec.architectures}"); got != `["`+c.arch+`"]` {
				t.Fatalf("app %s runs on %s", app, got)
			}
			if got := runsOn(t, app); got != c.arch {
				t.Fatalf("app %s's pods run on %s machines", app, got)
			}
		})
	}
	t.Run("manifest", func(t *testing.T) {
		app := deployPrefix() + "place-manifest"
		manifest := `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: nginx
spec:
  title: Nginx for x86
  version: "1.29"
  source:
    image:
      repository: amd64/nginx
      tag: "{{ .app.version }}-alpine"
  access:
    port: 80
    auth:
      mode: proxy
`
		name := r.owner.deploy(t, map[string]any{"kind": "manifest", "text": manifest})
		d := r.owner.waitDeploy(t, name, "Understood", 3*time.Minute)
		if a := fmt.Sprint(field(d, "manifest", "architectures")); a != "[amd64]" {
			t.Fatalf("the manifest read runs on %s", a)
		}
		r.start(t, r.owner, name, app, "personal")
		r.owner.waitDeploy(t, name, "Ready", 10*time.Minute)
		if got := runsOn(t, app); got != "amd64" {
			t.Fatalf("app %s's pods run on %s machines", app, got)
		}
	})
	t.Run("compose", func(t *testing.T) {
		needsModel(t, r.admin)
		app := deployPrefix() + "place-compose"
		name := r.owner.deploy(t, map[string]any{"kind": "compose", "text": "services:\n  web:\n    image: amd64/nginx:1.29-alpine\n    ports:\n      - \"8080:80\"\n"})
		r.owner.waitDeploy(t, name, "Understood", 2*time.Minute)
		r.start(t, r.owner, name, app, "personal")
		r.owner.waitDeploy(t, name, "Ready", 15*time.Minute)
		if got := runsOn(t, app); got != "amd64" {
			t.Fatalf("app %s's pods run on %s machines", app, got)
		}
	})
	t.Run("room", func(t *testing.T) {
		app := deployPrefix() + "place-big"
		manifest := `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: big
spec:
  title: Too big
  version: "1.11.0"
  source:
    image:
      repository: traefik/whoami
      tag: "v{{ .app.version }}"
      resources:
        requests:
          memory: 512Gi
  access:
    port: 80
    auth:
      mode: proxy
`
		name := r.owner.deploy(t, map[string]any{"kind": "manifest", "text": manifest})
		r.owner.waitDeploy(t, name, "Understood", 3*time.Minute)
		r.start(t, r.owner, name, app, "personal")
		d := r.owner.waitDeploy(t, name, "Failed", 3*time.Minute)
		if s := fmt.Sprint(d["summary"]); !strings.Contains(s, "needs 512 GB of memory") || !strings.Contains(s, "Add a machine") {
			t.Fatalf("the deploy says %s", s)
		}
		if code, _ := r.owner.call(t, http.MethodGet, "/v0/apps/"+app, nil); code != http.StatusNotFound {
			t.Fatalf("app %s: HTTP %d, want no app", app, code)
		}
	})
}

// TestDeployAssistant: a person's own assistant, such as Claude Code,
// installs a personal app end to end through the cell's MCP endpoint with
// the person's rights (E-362): it creates the deploy, waits until it is
// understood and starts it. Credentials and approvals are not its tools.
func TestDeployAssistant(t *testing.T) {
	r := newDeployRun(t)
	r.tc.passwordOnly(t)
	app := deployPrefix() + "assist"
	// call has the assistant do an operation of the API with a fresh token
	// (they last five minutes) and returns the API's answer, which the gateway
	// hands back as text.
	call := func(tool, operation string, args map[string]any) map[string]any {
		t.Helper()
		args["operation"] = operation
		ok, says := r.tc.tool(t, r.owner.gatewayToken(t), tool, args)
		if !ok {
			t.Fatalf("%s: %s", operation, says)
		}
		// How long its lists are stands before it.
		var out map[string]any
		if err := json.Unmarshal([]byte(says[max(strings.Index(says, "{"), 0):]), &out); err != nil {
			t.Fatalf("%s answered %s: %v", operation, says, err)
		}
		return out
	}

	name, _ := call("callOperation", "createDeploy", map[string]any{"body": map[string]any{"kind": "image", "url": "traefik/whoami:v1.11.0"}})["name"].(string)
	if name == "" {
		t.Fatal("createDeploy named no deploy")
	}
	// What only the person enters stays with them (E-710).
	if ok, says := r.tc.tool(t, r.owner.gatewayToken(t), "callOperation", map[string]any{"operation": "setDeployCredentials", "path": map[string]any{"name": name}, "body": map[string]any{"values": map[string]any{"password": "e2e"}}}); ok || !strings.Contains(says, "enter") {
		t.Errorf("the assistant enters a password of its own: %s", says)
	}
	r.owner.waitDeploy(t, name, "Understood", 3*time.Minute)
	if got := call("readOperation", "getDeploy", map[string]any{"path": map[string]any{"name": name}}); got["stage"] != "Understood" {
		t.Fatalf("getDeploy: %v", got)
	}
	run := map[string]any{"name": app, "mode": "personal"}
	forReal(t, run)
	call("callOperation", "startDeploy", map[string]any{"path": map[string]any{"name": name}, "body": run})
	r.started(t, r.owner, name, app, "personal")
	d := r.owner.waitDeploy(t, name, "Ready", 10*time.Minute)
	if owner := kubectl(t, "get", "apps.cell.internal", app, "-o", "jsonpath={.spec.owner}"); owner != r.owner.username {
		t.Fatalf("app %s belongs to %q, want %s", app, owner, r.owner.username)
	}
	if body := r.opens(t, d["url"].(string), r.owner.username); !strings.Contains(body, r.owner.username) {
		t.Fatalf("whoami does not name %s: %.500s", r.owner.username, body)
	}
}
