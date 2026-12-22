package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An installed app is taken from a repository from now on: a run of its own
// that updates the app, which an admin approves (E-641).
func TestSwitchSource(t *testing.T) {
	ctx := context.Background()
	g := gitRepos(t)
	g.refs["/acme/desk"] = map[string]string{"HEAD": commitOf("c"), "refs/heads/main": commitOf("c"), "refs/tags/v1.1.0": commitOf("1"), "refs/tags/v1.2.0": commitOf("2")}
	g.refs["/acme/plain"] = map[string]string{"HEAD": commitOf("c"), "refs/heads/main": commitOf("c")}
	with := func(name, owner string, change func(*cellv1.App)) *cellv1.App {
		a := appWithUID(name, "u-"+name, owner)
		a.Spec.Version, a.Spec.Source.Image = "1.1.0", &cellv1.ImageSource{Repository: "ghcr.io/acme/desk"}
		if change != nil {
			change(a)
		}
		return a
	}
	h := newHarness(t, with("desk", "", nil), with("hers", "ada", nil),
		with("chart", "", func(a *cellv1.App) { a.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{}} }),
		with("ahead", "", func(a *cellv1.App) { a.Spec.Version = "1.3.0" }),
		with("try", "", func(a *cellv1.App) { a.Spec.CopyOf = &cellv1.CopyOf{} }))
	put := func(token, app string, body map[string]any, want int) any {
		t.Helper()
		code, out := h.do("PUT", "/v0/apps/"+app+"/source", token, body)
		if code != want {
			t.Errorf("%s: %v: %d %v, want %d", app, body, code, out, want)
		}
		return out
	}
	desk := map[string]any{"url": g.URL + "/acme/desk"}
	put("viewer", "desk", desk, 403)
	put("admin", "hers", desk, 403)
	put("admin", "chart", desk, 409)
	put("admin", "try", desk, 409)
	put("admin", "ahead", desk, 409)
	put("admin", "gone", desk, 404)
	put("admin", "desk", map[string]any{"url": g.URL + "/acme/nothing"}, 409)
	put("admin", "desk", map[string]any{"url": g.URL + "/acme/plain"}, 400)
	put("admin", "desk", map[string]any{"url": g.URL + "/acme/desk", "follow": "commits", "ref": "v1.2.0"}, 400)
	put("admin", "desk", map[string]any{"url": g.URL + "/acme/desk", "ref": "v9"}, 400)
	put("admin", "desk", map[string]any{"url": g.URL + "/acme/desk", "follow": "all"}, 400)

	out := put("admin", "desk", desk, 201)
	name, _ := field(out, "name").(string)
	var d cellv1.Deploy
	if err := h.kube.Get(ctx, client.ObjectKey{Name: name}, &d); err != nil {
		t.Fatal(err)
	}
	if st := d.Spec.Start; d.Spec.Input.Ref != "v1.2.0" || d.Spec.Updates == nil || d.Spec.Updates.Follow != cellv1.FollowReleases || d.Spec.Updates.Since != "v1.2.0" ||
		st.Name != "desk" || st.AppUID != "u-desk" || st.Switch != cellv1.SwitchNow || st.Mode != "company" {
		t.Fatalf("the run: %+v %+v %+v", d.Spec.Input, d.Spec.Start, d.Spec.Updates)
	}
	// One at a time.
	put("admin", "desk", desk, 409)

	// Refused by an admin: a new release does not ask again by itself.
	g.refs["/acme/desk"]["refs/tags/v1.3.0"] = commitOf("3")
	stage := func(to string) int {
		t.Helper()
		d.Status.Stage, d.Status.Source, d.Status.AppUID = to, &cellv1.DeploySource{Commit: commitOf("2")}, "u-desk"
		if err := h.kube.Update(ctx, &d); err != nil {
			t.Fatal(err)
		}
		if err := h.server.watchCommits(ctx); err != nil {
			t.Fatal(err)
		}
		var list cellv1.DeployList
		if err := h.kube.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		for _, x := range list.Items {
			if x.Name != d.Name && (x.Spec.Start.Switch != cellv1.SwitchDone || x.Spec.Input.Ref != "v1.3.0") {
				t.Errorf("the release after: %+v %+v", x.Spec.Start, x.Spec.Input)
			}
		}
		return len(list.Items)
	}
	if n := stage(cellv1.DeployFailed); n != 1 {
		t.Errorf("a refused switch ran again: %d runs", n)
	}
	// Through: from here on it is an app of that repository.
	if n := stage(cellv1.DeployReady); n != 2 {
		t.Errorf("the release after the switch: %d runs", n)
	}
}

// The catalog says how far an app follows its releases and what is out, and
// the updates list offers it (E-640).
func TestFollowedReleases(t *testing.T) {
	now := time.Now()
	found, _ := json.Marshal(map[string]cell.Followed{"files": {LookedAt: now, Newest: "3.0.0", Releases: []cell.Release{
		{Version: "2.1.0", Digest: cellv1.Digest("sha256:" + strings.Repeat("a", 64)), SeenAt: now.Add(-80 * time.Hour)},
		{Version: "2.2.0", Digest: cellv1.Digest("sha256:" + strings.Repeat("b", 64)), SeenAt: now.Add(-time.Hour)}}}})
	app := appWithUID("files", "u1", "")
	app.Spec.AutoUpdate, app.Spec.Version, app.Spec.Source.Image = true, "2.0.0", &cellv1.ImageSource{Repository: "ghcr.io/o/files"}
	app.Status.Phase = cellv1.PhaseReady
	h := newHarness(t, app, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Releases}, Data: map[string]string{cell.ReleasesKey: string(found)}})
	h.server.Catalog = fstest.MapFS{"files/manifest.yaml": {Data: []byte(`
apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: files, annotations: {cell.internal/follows: minor, cell.internal/follows-after-days: "3"}}
spec:
  version: "2.0.0"
  digests: {"2.0.0": "sha256:` + strings.Repeat("c", 64) + `"}
  autoUpdate: true
  source: {image: {repository: ghcr.io/o/files}}
  access: {subdomain: files, port: 80, auth: {mode: none}}
`)}}
	code, body := h.do("GET", "/v0/catalog/files", "viewer", nil)
	if code != 200 || field(body, "version") != "2.0.0" || field(body, "follows", "rule") != "minor" || field(body, "follows", "afterDays") != float64(3) ||
		field(body, "follows", "version") != "2.1.0" || field(body, "follows", "waiting") != "2.2.0" || field(body, "follows", "newest") != "3.0.0" || field(body, "follows", "from") == nil {
		t.Errorf("the entry: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/apps/files", "viewer", nil); code != 200 || field(body, "catalog", "version") != "2.1.0" || field(body, "catalog", "newer") != true || field(body, "catalog", "follows", "waiting") != "2.2.0" {
		t.Errorf("the app: %d %v", code, body)
	}
	plans, err := h.server.pendingUpdates(context.Background(), now, "")
	if err != nil || len(plans) != 1 {
		t.Fatalf("updates: %v %v", plans, err)
	}
	if raw, _ := json.Marshal(plans[0]); !strings.Contains(string(raw), `"2.1.0"`) {
		t.Errorf("the update: %s", raw)
	}
}
