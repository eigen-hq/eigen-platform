package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/passon"
)

// withFit serves what the fetch Job of deploy found beside the sources of reg.
func withFit(t *testing.T, reg *oci.Registry, deploy string, fit cellv1.DeployFit) *oci.Registry {
	blob, _ := json.Marshal(fit)
	m, _ := json.Marshal(oci.Manifest{SchemaVersion: 2, MediaType: oci.MediaImage, ArtifactType: cell.FitReportType,
		Layers: []oci.Descriptor{{MediaType: "application/json", Digest: oci.Digest(blob), Size: int64(len(blob))}}})
	to, err := url.Parse(reg.URL)
	if err != nil {
		t.Fatal(err)
	}
	rest := httputil.NewSingleHostReverseProxy(to)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch at := strings.TrimPrefix(r.URL.Path, "/v2/"+cell.FitReports); at {
		case "/manifests/" + deploy, "/manifests/" + oci.Digest(m):
			w.Header().Set("Docker-Content-Digest", oci.Digest(m))
			_, _ = w.Write(m)
		case "/blobs/" + oci.Digest(blob):
			_, _ = w.Write(blob)
		default:
			passon.Whole(rest, w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &oci.Registry{URL: srv.URL, Password: reg.Password}
}

// adaptedRun is a running app and the deploy that puts the company's changes
// on the project's new version, with the fetch Job's find.
type adaptedRun struct {
	t   *testing.T
	c   client.Client
	r   *DeployReconciler
	d   *cellv1.Deploy
	now time.Time
	art string
}

func newAdapted(t *testing.T, fit cellv1.DeployFit, objs ...client.Object) *adaptedRun {
	now := time.Now().UTC().Truncate(time.Second)
	reg, art := sourceRegistry(t, "sources/board-2", map[string]string{"Dockerfile": "FROM nginx\nEXPOSE 3000\nENV SECRET_MODE=on\n"})
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board", UID: types.UID("ub"), Generation: 3}, Spec: cellv1.AppSpec{Title: "Board", Version: "2.9.0",
		Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "docker.io/project/board", Env: []corev1.EnvVar{{Name: "THEME", Value: "ours"}}}},
		Digests: map[string]cellv1.Digest{"2.9.0": testDigest},
		Access:  cellv1.Access{Subdomain: "tasks", Port: 8080, Groups: []string{"sales"}, Auth: cellv1.Auth{Mode: "proxy"}},
		Needs:   cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	app.Status.Phase = cellv1.PhaseReady
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "board-2", UID: "ud"}, Spec: cellv1.DeploySpec{
		Input:     cellv1.DeployInput{Kind: "git", URL: "https://git.example.com/acme/board", Ref: "main", SignIn: true},
		Adapts:    &cellv1.DeployAdapts{Project: "ssh://git@host.example/project/board", Take: "v2.10.0", Through: []string{"v2.9.0"}},
		Start:     &cellv1.DeployStart{By: "ada", ByID: "uid-ada", Name: "board", Mode: "company", AppUID: "ub", ImageOnly: true},
		Requester: cellv1.Requester{Kind: "Operator", Name: "commit watch"}}}
	raw, _ := json.Marshal(health.Status{State: health.StateOK, Checked: now})
	const gib = int64(1) << 30
	disk := &unstructured.Unstructured{Object: map[string]any{
		"spec":   map[string]any{"disks": map[string]any{"default": map[string]any{"storageReserved": 10 * gib}}},
		"status": map[string]any{"diskStatus": map[string]any{"default": map[string]any{"storageMaximum": 100 * gib, "storageAvailable": 80 * gib, "storageScheduled": gib}}}}}
	disk.SetAPIVersion("longhorn.io/v1beta2")
	disk.SetKind("Node")
	disk.SetNamespace("longhorn-system")
	disk.SetName("m1")
	at := metav1.NewTime(now.Add(-time.Hour))
	c := fakeClient(append(objs, app, d, disk,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap}, Data: map[string]string{health.Key: string(raw)}},
		&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "board-nightly"}, Spec: cellv1.BackupSpec{App: "board"}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &at}})...)
	if err := c.Status().Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	a := &adaptedRun{t: t, c: c, d: d, now: now, art: art}
	a.r = &DeployReconciler{Client: withRoom{c}, Reader: c, Now: func() time.Time { return a.now },
		Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform", Registry: withFit(t, reg, "board-2", fit)}}
	return a
}

// steps reconciles until nothing moves any more.
func (a *adaptedRun) steps() {
	a.t.Helper()
	for range 8 {
		was := a.d.Status.Stage + a.d.Status.Summary + a.d.Status.Job
		if _, err := a.r.step(context.Background(), a.d); err != nil {
			a.t.Fatal(err)
		}
		if was == a.d.Status.Stage+a.d.Status.Summary+a.d.Status.Job {
			return
		}
	}
}

func (a *adaptedRun) get(o client.Object, name string) bool {
	a.t.Helper()
	err := a.c.Get(context.Background(), client.ObjectKey{Name: name}, o)
	if client.IgnoreNotFound(err) != nil {
		a.t.Fatal(err)
	}
	return err == nil
}

// tried brings the app's copy up with its data, or lets it stop with it.
func (a *adaptedRun) tried(phase cellv1.Phase, since time.Duration) {
	a.t.Helper()
	ctx := context.Background()
	var cp cellv1.App
	if !a.get(&cp, "board-rtest") {
		a.t.Fatalf("no copy: %s %s", a.d.Status.Stage, a.d.Status.Summary)
	}
	if cp.Spec.CopyOf == nil || cp.Spec.CopyOf.Backup != "board-nightly" || cp.Annotations[trialDeploy] != "board-2" || cp.Spec.Source.Image.Repository != cell.AppRegistry+"/apps/board" {
		a.t.Fatalf("the copy: %+v %+v", cp.Annotations, cp.Spec)
	}
	at := metav1.NewTime(a.now.Add(-since))
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "board-rtest-1", Labels: map[string]string{cellv1.LabelApp: "board-rtest"}}, Spec: cellv1.RestoreSpec{App: "board-rtest"}}
	if err := a.c.Create(ctx, rs); err != nil {
		a.t.Fatal(err)
	}
	rs.Status = cellv1.RestoreStatus{Phase: cellv1.RunCompleted, CompletedAt: &at}
	if err := a.c.Status().Update(ctx, rs); err != nil {
		a.t.Fatal(err)
	}
	cp.Status.Phase = phase
	if err := a.c.Status().Update(ctx, &cp); err != nil {
		a.t.Fatal(err)
	}
}

func (a *adaptedRun) fetched() {
	a.t.Helper()
	a.steps()
	finish(a.t, a.c, "board-2-fetch", `{"commit":"`+strings.Repeat("c", 40)+`","artifact":"`+a.art+`"}`)
	a.steps()
	// The fake client gives Jobs no UID, so the next one's pod is looked up alone.
	if err := a.c.Delete(context.Background(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: "board-2-fetch-pod"}}); err != nil {
		a.t.Fatal(err)
	}
}

func (a *adaptedRun) built() {
	a.t.Helper()
	a.fetched()
	finish(a.t, a.c, "board-2-build", `{"digest":"`+testDigest+`","platforms":["linux/amd64","linux/arm64"],"ports":[3000]}`)
	a.steps()
}

var fits = cellv1.DeployFit{Result: cellv1.FitFits, Version: "v2.10.0", Copy: strings.Repeat("c", 40), Project: strings.Repeat("2", 40), Tree: strings.Repeat("7", 40),
	Commits: []cellv1.FitCommit{{ID: "ccccccc", Subject: "Show the department"}}, CommitCount: 1, FileCount: 2, Security: []string{"CVE-2026-28811"}}

// Changes that fit are built, tried on a copy with the app's data and then
// an update of the image alone, for an admin to approve (E-497, E-498).
func TestAdaptedFits(t *testing.T) {
	a := newAdapted(t, fits)
	a.steps()
	var job batchv1.Job
	if err := a.c.Get(context.Background(), client.ObjectKey{Namespace: buildNamespace, Name: "board-2-fetch"}, &job); err != nil {
		t.Fatal(err)
	}
	// The fetch gets each repository's own access, and no other.
	env := map[string]corev1.EnvVar{}
	for _, e := range job.Spec.Template.Spec.InitContainers[0].Env {
		env[e.Name] = e
	}
	if env["TAKE"].Value != "v2.10.0" || env["THROUGH"].Value != "v2.9.0" || env["GIT_TOKEN"].ValueFrom.SecretKeyRef.Key != cell.GitRepo(a.d.Spec.Input.URL)+cell.GitToken ||
		env["PROJECT_KEY"].ValueFrom.SecretKeyRef.Key != cell.GitRepo(a.d.Spec.Adapts.Project)+cell.GitKey || !*env["PROJECT_KEY"].ValueFrom.SecretKeyRef.Optional {
		t.Fatalf("the fetch: %+v", env)
	}
	// A deploy nobody let use the cell's access gets none of it.
	a.d.Spec.Input.SignIn = false
	for _, e := range a.r.Builder.clone(a.d).Env {
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef.Name == cell.GitAccess {
			t.Errorf("without its access the fetch gets %s", e.Name)
		}
	}
	a.d.Spec.Input.SignIn = true
	a.built()
	// The fetch alone reaches the cell's ingress, for a repository in an app
	// of the cell; a build does not.
	if job.Spec.Template.Labels[fetchLabel] != "true" || a.r.Builder.buildJob(a.d, nil).Spec.Template.Labels[fetchLabel] != "" {
		t.Errorf("the fetch's labels: %v", job.Spec.Template.Labels)
	}
	if a.d.Status.Stage != cellv1.DeployTry || a.d.Status.Change != "" {
		t.Fatalf("after the build: %s %s %+v", a.d.Status.Stage, a.d.Status.Summary, a.d.Status.Fit.Trial)
	}
	// The weekly restore test leaves the copy alone.
	if err := (&RestoreTester{Client: a.c, Reader: a.c, Now: a.r.Now}).Test(context.Background()); err != nil {
		t.Fatal(err)
	}
	a.tried(cellv1.PhaseReady, time.Minute)
	a.steps()
	var cr cellv1.ChangeRequest
	if !a.get(&cr, "board-2-r0") || a.d.Status.Fit.Trial.State != cellv1.TrialPassed {
		t.Fatalf("after the try: %s %s %+v", a.d.Status.Stage, a.d.Status.Summary, a.d.Status.Fit)
	}
	if a.get(&cellv1.App{}, "board-rtest") {
		t.Error("the copy stays")
	}
	var app cellv1.App
	a.get(&app, "board")
	next, ok, err := cr.Spec.Next(&app)
	if err != nil || !ok {
		t.Fatal(err)
	}
	img := next.Source.Image
	if next.Version != "2.10.0-ccccccc" || img.Repository != cell.AppRegistry+"/apps/board" || next.Digests[next.Version] != testDigest || len(img.Env) != 1 ||
		next.Access.Port != 8080 || next.Access.Subdomain != "tasks" || next.Access.Groups[0] != "sales" || len(next.Needs.Volumes) != 1 {
		t.Errorf("more than the image changes: %+v %+v", next, img)
	}
	if cr.Spec.Approval.Decision != "" || !strings.Contains(cr.Spec.Reason, "Takes v2.10.0 of its project") || !strings.Contains(cr.Spec.Reason, "CVE-2026-28811") || !strings.Contains(cr.Spec.Reason, "board-nightly") {
		t.Errorf("the change: %+v", cr.Spec)
	}
}

// What does not fit ends the deploy, in words for a person, and the app
// stays as it is: by Git, by the build, and on the copy with its data.
func TestAdaptedMisfits(t *testing.T) {
	untouched := func(a *adaptedRun, want, result string) {
		t.Helper()
		if a.d.Status.Stage != cellv1.DeployFailed || !strings.Contains(a.d.Status.Summary, want) || a.d.Status.Fit.Result != result || a.d.Status.Task != "" {
			t.Errorf("%s: %s %q %+v", result, a.d.Status.Stage, a.d.Status.Summary, a.d.Status.Fit)
		}
		var list cellv1.ChangeRequestList
		if err := a.c.List(context.Background(), &list); err != nil || len(list.Items) != 0 {
			t.Errorf("%s: %d changes, %v", result, len(list.Items), err)
		}
		if a.get(&cellv1.App{}, "board-rtest") {
			t.Errorf("%s: the copy stays", result)
		}
	}
	bad := fits
	bad.Result, bad.CollisionCount, bad.Collisions = cellv1.FitCollides, 1, []cellv1.FitCollision{{Path: "pkg/tasks.go", Kind: "contents"}}
	a := newAdapted(t, bad)
	a.fetched()
	untouched(a, "Your changes do not fit v2.10.0: 1 file collides (pkg/tasks.go). The app stays on the version it runs.", cellv1.FitCollides)

	a = newAdapted(t, cellv1.DeployFit{Result: cellv1.FitUnrelated, Version: "v2.10.0", Copy: strings.Repeat("c", 40)})
	a.fetched()
	untouched(a, "shares no history with its project", cellv1.FitUnrelated)

	// No packer takes over: the source is the company's to change.
	a = newAdapted(t, fits, modelsSet())
	a.fetched()
	failBuild(t, a.c, "board-2-build", "tasks.go:127: t.Department undefined")
	a.steps()
	untouched(a, "v2.10.0 with your changes does not build.", cellv1.FitBuild)
	if !strings.Contains(a.d.Status.Fit.Evidence, "t.Department undefined") {
		t.Errorf("the log: %q", a.d.Status.Fit.Evidence)
	}

	a = newAdapted(t, fits, crashing("app-board-rtest"))
	a.r.Logs = func(context.Context, string, string, string, bool, int64) ([]byte, error) {
		return []byte("column department exists already\nDB_PASSWORD=hunter2secret\n"), nil
	}
	a.built()
	a.tried(cellv1.PhaseNeedsAttention, trialEarly+time.Minute)
	a.steps()
	untouched(a, "does not run with the app's data", cellv1.FitCopy)
	if e := a.d.Status.Fit.Evidence; !strings.Contains(e, "column department") || strings.Contains(e, "hunter2secret") {
		t.Errorf("the copy's last words: %q", e)
	}
}

// A copy that cannot be made is no verdict: the update goes on and says so.
// A deploy somebody stops takes its copy along.
func TestAdaptedTry(t *testing.T) {
	a := newAdapted(t, fits)
	if err := a.c.Delete(context.Background(), &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "board-nightly"}}); err != nil {
		t.Fatal(err)
	}
	a.built()
	var cr cellv1.ChangeRequest
	if !a.get(&cr, "board-2-r0") || a.d.Status.Fit.Trial.State != cellv1.TrialSkipped || !strings.Contains(cr.Spec.Reason, "Not tried on a copy: the app has no backup yet where backups go now") {
		t.Errorf("without a backup: %s %+v %q", a.d.Status.Stage, a.d.Status.Fit.Trial, cr.Spec.Reason)
	}

	// Another app that stays broken keeps the update waiting for an hour.
	a = newAdapted(t, fits)
	raw, _ := json.Marshal(health.Status{State: health.StateDegraded, Checked: a.now})
	if err := a.c.Update(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap}, Data: map[string]string{health.Key: string(raw)}}); err != nil {
		t.Fatal(err)
	}
	a.built()
	if a.d.Status.Stage != cellv1.DeployTry || a.get(&cr, "board-2-r0") {
		t.Fatalf("an unwell cell: %s %s", a.d.Status.Stage, a.d.Status.Summary)
	}
	a.now = a.now.Add(trialWell + time.Minute)
	a.steps()
	if !a.get(&cr, "board-2-r0") || !strings.Contains(cr.Spec.Reason, "Not tried on a copy: the cell was not well for an hour") {
		t.Errorf("still unwell: %s %s", a.d.Status.Stage, a.d.Status.Summary)
	}

	a = newAdapted(t, fits)
	a.built()
	if !a.get(&cellv1.App{}, "board-rtest") {
		t.Fatal("no copy")
	}
	a.d.Spec.Cancelled = true
	if err := a.c.Update(context.Background(), a.d); err != nil {
		t.Fatal(err)
	}
	_, _ = a.r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(a.d)}) // the fake client keeps no status apart
	a.steps()
	if a.d.Status.Stage != cellv1.DeployCancelled || a.get(&cellv1.App{}, "board-rtest") {
		t.Errorf("stopped: %s, its copy stays", a.d.Status.Stage)
	}
}

// A repository that asks who is there says what to do.
func TestFetchFailedPrivate(t *testing.T) {
	for msg, private := range map[string]bool{
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled": true,
		"git@host: Permission denied (publickey).":                                           true,
		"No ED25519 host key is known. Host key verification failed.":                        true,
		"fatal: unable to access 'https://x/': Could not resolve host: x":                    false,
	} {
		if got := strings.Contains(fetchFailed(msg), "may not read"); got != private {
			t.Errorf("%s: %v", msg, got)
		}
	}
}
