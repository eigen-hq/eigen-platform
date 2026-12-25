package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// A release at the registry of a catalog app's image reaches the app in the
// update window, without a new platform (E-640).
func TestFollowReleaseIntoWindow(t *testing.T) {
	ctx := context.Background()
	var catalogFS fs.FS = fstest.MapFS{"files/manifest.yaml": {Data: []byte(`
apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: files, annotations: {cell.internal/follows: minor, cell.internal/follows-after-days: "3"}}
spec:
  version: "1.4.0"
  digests: {"1.4.0": "sha256:own"}
  autoUpdate: true
  source: {image: {repository: ghcr.io/o/files}}
  access: {subdomain: files, port: 80, auth: {mode: none}}
`)}}
	// An app with data waits for a place for its backup (E-910).
	kept := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "books", UID: "u2"}, Spec: cellv1.AppSpec{AutoUpdate: true, Version: "1.4.0",
		Needs:  cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}},
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/o/files"}}}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	// Installed from the same entry, it has all of its form already (E-1170).
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "docs", UID: "u1"}, Spec: cellv1.AppSpec{AutoUpdate: true, Version: "1.4.0", Access: cellv1.Access{Subdomain: "docs", Port: 80, Auth: cellv1.Auth{Mode: "none"}},
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/o/files"}}}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	c := fakeClient(k8s.Scheme(), app, kept)
	tags, platforms, failing := []string{"1.4.0", "1.4", "1.5.0", "2.0.0"}, []string{"linux/amd64"}, error(nil)
	asked := 0
	u := &Updater{Client: c, Reader: c, Catalog: catalogFS,
		Tags: func(context.Context, string) ([]string, error) { asked++; return tags, failing },
		Resolve: func(_ context.Context, ref string) (*oci.Image, error) {
			return &oci.Image{Digest: "sha256:" + ref[strings.LastIndex(ref, ":")+1:], Platforms: platforms}, nil
		}}
	now := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	pass := func(at time.Time) (cell.Followed, []cellv1.ChangeRequest) {
		t.Helper()
		if err := errors.Join(u.look(ctx, at), u.Update(ctx, at)); err != nil {
			t.Fatal(err)
		}
		found, err := cell.ReadReleases(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		var list cellv1.ChangeRequestList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		return found["files"], list.Items
	}
	// Built for one kind of machine so far: not there yet.
	if f, crs := pass(now); len(f.Releases) != 0 || f.Newest != "2.0.0" || len(crs) != 0 {
		t.Fatalf("half a release: %+v %d", f, len(crs))
	}
	platforms = []string{"linux/amd64", "linux/arm64"}
	pass(now.Add(30 * time.Minute))
	if asked != 1 {
		t.Errorf("asked %d times within the hour", asked)
	}
	seen := now.Add(time.Hour)
	if f, crs := pass(seen); len(f.Releases) != 1 || f.Releases[0].Version != "1.5.0" || !f.Releases[0].SeenAt.Equal(seen) || len(crs) != 0 {
		t.Fatalf("seen: %+v %d", f, len(crs))
	}
	// A registry that does not answer keeps what was found, without the
	// address asked, which may be signed.
	failing = &url.Error{Op: "Get", URL: "https://blobs.example/x?sig=secret", Err: errors.New("timeout")}
	if f, _ := pass(seen.Add(2 * time.Hour)); len(f.Releases) != 1 || f.Error == "" || strings.Contains(f.Error, "sig=") {
		t.Errorf("unanswered: %+v", f)
	}
	failing = nil
	// Three days on it runs in the window, as every catalog update does.
	_, crs := pass(seen.Add(72 * time.Hour))
	if len(crs) != 1 || crs[0].Spec.App != "docs" || crs[0].Spec.Approval.By != cellv1.PolicyUpdates || string(crs[0].Spec.Patch.Raw) != `{"digests":{"1.5.0":"sha256:1.5.0"},"version":"1.5.0"}` {
		t.Fatalf("the update: %+v", crs)
	}
	if err := c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3\n"), "root": []byte("b/x"), "password": []byte("p"), "gatewayKey": []byte("k")}}); err != nil {
		t.Fatal(err)
	}
	if _, crs := pass(seen.Add(73 * time.Hour)); !slices.ContainsFunc(crs, func(cr cellv1.ChangeRequest) bool { return cr.Spec.App == "books" }) {
		t.Errorf("with a place for backups the app with data takes it: %+v", crs)
	}
	// A release its project took back is none any more.
	tags = []string{"1.4.0"}
	if f, _ := pass(seen.Add(74 * time.Hour)); len(f.Releases) != 0 {
		t.Errorf("taken back: %+v", f)
	}
}

// An installed app changes its source in one update and keeps its data,
// settings, address and rights (E-641); an update from source never shrinks
// its data.
func TestSwitchSource(t *testing.T) {
	ctx := context.Background()
	secret := func(name string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "{{ .secrets." + name + " }}"}, Key: "password"}}
	}
	gi := resource.MustParse
	// What the old source gave.
	old := cellv1.AppSpec{Title: "Desk", Version: "1.0.0", AutoUpdate: true, Digests: map[string]cellv1.Digest{"1.0.0": testDigest},
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/o/desk", Env: []corev1.EnvVar{
			{Name: "MODE", Value: "catalog"}, {Name: "LANG", Value: "en"}, {Name: "GONE", Value: "1"}, {Name: "KEY", ValueFrom: secret("key")}}}},
		Access: cellv1.Access{Subdomain: "desk", Port: 8080, Auth: cellv1.Auth{Mode: "proxy"}},
		Needs: cellv1.Needs{Secrets: []string{"key"}, Volumes: []cellv1.Volume{{Name: "data", Size: gi("20Gi"), MountPath: "/data"}},
			Database: &cellv1.Database{Engine: "postgres", Size: gi("5Gi")}}}
	// What people made of it.
	live := *old.DeepCopy()
	live.Access.Subdomain, live.Access.Groups, live.Access.Domain = "office", []string{"team"}, "desk.example.com"
	live.Source.Image.Env[1].Value = "de"
	live.Version, live.Digests = "1.1.0", map[string]cellv1.Digest{"1.1.0": testDigest}
	// What the new one brings.
	next := cellv1.AppSpec{Title: "Desk from source", Version: "1.2.0", Digests: map[string]cellv1.Digest{"1.2.0": testDigest},
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/o/desk-next", Env: []corev1.EnvVar{
			{Name: "MODE", Value: "source"}, {Name: "LANG", Value: "fr"}, {Name: "NEW", Value: "1"}, {Name: "KEY", ValueFrom: secret("other")}, {Name: "DIR", Value: "{{ .volumes.files.claim }}"}}}},
		Access: cellv1.Access{Subdomain: "x", Port: 9090, Auth: cellv1.Auth{Mode: "none"}},
		Needs: cellv1.Needs{Secrets: []string{"other"}, Volumes: []cellv1.Volume{{Name: "files", Size: gi("5Gi"), MountPath: "/data"}, {Name: "cache", Size: gi("1Gi"), MountPath: "/cache"}},
			Database: &cellv1.Database{Engine: "postgres", Size: gi("2Gi")}}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "desk", UID: "u1", Generation: 1}, Spec: live}
	installed := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "install-desk"},
		Spec:   cellv1.ChangeRequestSpec{App: "desk", Action: actionInstall, Patch: rawJSON(t, old)},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppUID: "u1"}}
	run := func(t *testing.T, app *cellv1.App, next cellv1.AppSpec, detected, switched string, objs ...client.Object) (*cellv1.Deploy, cellv1.ChangeRequest, cellv1.AppSpec) {
		t.Helper()
		d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "dep-switch"}, Spec: cellv1.DeploySpec{
			Input: cellv1.DeployInput{Kind: "git", URL: "https://git.example/o/desk", Ref: "v1.2.0"}, Updates: &cellv1.DeployUpdates{Follow: cellv1.FollowReleases, Since: "v1.2.0"},
			Start: &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "desk", Mode: "company", AppUID: "u1", Switch: switched}},
			Status: cellv1.DeployStatus{Detected: &cellv1.DeployDetected{Kind: detected}, Malware: &cellv1.MalwareCheck{}}}
		if switched == cellv1.SwitchDone {
			d.Status.From = &cellv1.DeployBase{Change: "before"}
		}
		c := fakeClient(k8s.Scheme(), append(objs, app.DeepCopy(), d)...)
		r := &DeployReconciler{Client: c, Reader: c, Now: time.Now, Answer: func(context.Context, string, string) error { return nil }}
		if _, err := r.record(ctx, d, 0, rawJSON(t, next).Raw); err != nil {
			t.Fatal(err)
		}
		var cr cellv1.ChangeRequest
		if d.Status.Change == "" {
			return d, cr, cellv1.AppSpec{}
		}
		if err := c.Get(ctx, client.ObjectKey{Name: d.Status.Change}, &cr); err != nil {
			t.Fatal(err)
		}
		got, ok, err := cr.Spec.Next(app)
		if !ok || err != nil {
			t.Fatalf("%v %v", ok, err)
		}
		return d, cr, got
	}

	d, cr, got := run(t, app, next, "manifest", cellv1.SwitchNow, installed.DeepCopy())
	if d.Status.Change == "" {
		t.Fatalf("no change: %s %s", d.Status.Stage, d.Status.Summary)
	}
	env := map[string]corev1.EnvVar{}
	for _, e := range got.Source.Image.Env {
		env[e.Name] = e
	}
	raw, _ := json.Marshal(got)
	switch vols := got.Needs.Volumes; {
	case cr.Spec.Action != actionUpdate || cr.Spec.Approval.Decision != "" || !strings.Contains(cr.Spec.Reason, "follows each new release"):
		t.Errorf("the change: %+v", cr.Spec)
	case got.Version != "1.2.0" || got.Source.Image.Repository != "ghcr.io/o/desk-next" || got.Access.Port != 9090:
		t.Errorf("not from the new source: %s", raw)
	case got.Title != "Desk" || got.Access.Subdomain != "office" || got.Access.Domain != "desk.example.com" || len(got.Access.Groups) != 1 || got.Access.Auth.Mode != "proxy":
		t.Errorf("who it is changed: %s", raw)
	case env["MODE"].Value != "source" || env["LANG"].Value != "de" || env["NEW"].Value != "1" || env["GONE"].Name != "" || env["KEY"].ValueFrom.SecretKeyRef.Name != "{{ .secrets.key }}" || env["DIR"].Value != "{{ .volumes.data.claim }}":
		t.Errorf("settings: %s", raw)
	case len(vols) != 2 || got.Needs.Database.Size.String() != "5Gi" || !strings.Contains(cr.Spec.Reason, "the database at 5Gi"):
		t.Errorf("data: %s: %s", raw, cr.Spec.Reason)
	}
	for _, v := range got.Needs.Volumes {
		if v.MountPath == "/data" && (v.Name != "data" || v.Size.String() != "20Gi") {
			t.Errorf("the data's volume: %+v", v)
		}
	}

	// A repository without an app manifest brings its image alone.
	_, cr, got = run(t, app, next, "dockerfile", cellv1.SwitchNow, installed.DeepCopy())
	if got.Source.Image.Repository != "ghcr.io/o/desk-next" || len(got.Source.Image.Env) != 4 || got.Access.Port != 8080 || !strings.Contains(cr.Spec.Reason, "only the image changes") {
		t.Errorf("the image alone: %+v", got)
	}

	// Another engine cannot take the data.
	other := *next.DeepCopy()
	other.Needs.Database.Engine = "mariadb"
	if d, _, _ := run(t, app, other, "manifest", cellv1.SwitchNow, installed.DeepCopy()); d.Status.Stage != cellv1.DeployFailed || !strings.Contains(d.Status.Summary, "postgres") {
		t.Errorf("another engine: %s %s", d.Status.Stage, d.Status.Summary)
	}

	// The next release asks for less still and changes only its version: a
	// new build, which may apply itself (E-385).
	before := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "before"}, Spec: cellv1.ChangeRequestSpec{App: "desk", Action: actionUpdate, Manifest: rawJSON(t, settled(next))}}
	after := settled(next)
	after.Version, after.Digests = "1.3.0", map[string]cellv1.Digest{"1.3.0": testDigest}
	moved := app.DeepCopy()
	_, _, moved.Spec = run(t, app, next, "manifest", cellv1.SwitchNow, installed.DeepCopy())
	_, cr, got = run(t, moved, after, "manifest", cellv1.SwitchDone, before)
	if got.Version != "1.3.0" || cr.Spec.BuildOnly(moved) != "" {
		t.Errorf("the next release: %s: %s", cr.Spec.BuildOnly(moved), cr.Spec.Patch.Raw)
	}
}

// settled is s as a company deploy of desk settles it.
func settled(s cellv1.AppSpec) cellv1.AppSpec {
	out := *s.DeepCopy()
	(&cellv1.DeployStart{Name: "desk"}).Settle(&out)
	return out
}
