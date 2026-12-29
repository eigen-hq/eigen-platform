package controller

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

func TestDetect(t *testing.T) {
	for _, c := range []struct {
		files      []string
		kind, file string
	}{
		{[]string{"cell.yaml", "compose.yaml", "Dockerfile"}, "manifest", "cell.yaml"},
		{[]string{"docker-compose.yml", "Dockerfile", "package.json"}, "compose", "docker-compose.yml"},
		{[]string{"Dockerfile", "package.json"}, "dockerfile", "Dockerfile"},
		{[]string{"README.md", "go.mod"}, "language", "go.mod"},
		{[]string{"README.md"}, "unknown", ""},
	} {
		files := map[string]string{}
		for _, f := range c.files {
			files[f] = ""
		}
		if kind, file := detect(files); kind != c.kind || file != c.file {
			t.Errorf("%v: %s %s", c.files, kind, file)
		}
	}
}

// A file detection reads in full or not at all: a Compose file past the
// limit fails instead of losing its last services.
func TestSourceFilesTooLarge(t *testing.T) {
	reg, artifact := sourceRegistry(t, "sources/big", map[string]string{
		"app/compose.yaml": strings.Repeat("#", maxDetectText+1), "app/README.md": strings.Repeat("#", maxDetectText+1)})
	_, err := sourceFiles(context.Background(), reg, artifact, "app", readsText)
	if !errors.Is(err, oci.ErrPermanent) || !strings.Contains(err.Error(), "app/compose.yaml is larger than 1 MiB") {
		t.Fatalf("read in part: %v", err)
	}
}

// A detection file that is a link reads as the file it leads to, through
// links of folders too; one that leads to no file, or in a loop, fails.
func TestSourceFilesLinks(t *testing.T) {
	ctx := context.Background()
	reg, artifact := sourceRegistry(t, "sources/links", map[string]string{
		"app/compose.yaml": "-> ../shared/c.yaml", "shared/c.yaml": "services: {}",
		"conf": "-> config", "app/cell.yaml": "-> ../conf/cell.yaml", "config/cell.yaml": "kind: App"})
	files, err := sourceFiles(ctx, reg, artifact, "app", readsText)
	if err != nil || files["compose.yaml"] != "services: {}" || files["cell.yaml"] != "kind: App" {
		t.Fatalf("links: %v %q", err, files)
	}
	// The app's folder is a link.
	reg, artifact = sourceRegistry(t, "sources/folder", map[string]string{
		"web": "-> packages/web", "packages/web/Dockerfile": "FROM nginx", "packages/web/index.html": "hi"})
	if files, err = sourceFiles(ctx, reg, artifact, "web", readsText); err != nil || files["Dockerfile"] != "FROM nginx" || len(files) != 2 {
		t.Fatalf("linked folder: %v %q", err, files)
	}
	for want, tree := range map[string]map[string]string{
		"app/Dockerfile leads to config, which is no file": {"app/Dockerfile": "-> ../config", "config/x": "x"},
		"too many links": {"app/compose.yaml": "-> compose.yml", "app/compose.yml": "-> compose.yaml"},
	} {
		reg, artifact := sourceRegistry(t, "sources/bad", tree)
		if _, err := sourceFiles(ctx, reg, artifact, "app", readsText); !errors.Is(err, oci.ErrPermanent) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// A fetched Compose file the packer's task cannot quote fails at detection.
func TestComposeTooLargeForPacker(t *testing.T) {
	ctx := context.Background()
	reg, artifact := sourceRegistry(t, "sources/deploy-c", map[string]string{
		"compose.yaml": "services:\n  web:\n    image: nginx\n" + strings.Repeat("#", maxPackerText)})
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-c"}, Spec: cellv1.DeploySpec{
		Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/stack.git"}}}
	c := fakeClient(d)
	r := &DeployReconciler{Client: withRoom{c}, Reader: c, Now: time.Now,
		Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform", Registry: reg}}
	if _, err := r.read(ctx, d); err != nil {
		t.Fatal(err)
	}
	finish(t, c, "deploy-c-fetch", `{"artifact":"`+artifact+`"}`)
	if _, err := r.read(ctx, d); err != nil || !strings.Contains(d.Status.Summary, "more than the packer reads") {
		t.Fatalf("read: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
}

// sourceRegistry serves one source artifact, as the fetch leaves it, and
// returns its reference. A text "-> target" is a link.
func sourceRegistry(t *testing.T, repo string, files map[string]string) (*oci.Registry, string) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, text := range files {
		if target, ok := strings.CutPrefix(text, "-> "); ok {
			_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: target})
			continue
		}
		_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(text))})
		_, _ = tw.Write([]byte(text))
	}
	_ = tw.Close()
	_ = gz.Close()
	blob := buf.Bytes()
	m, _ := json.Marshal(oci.Manifest{SchemaVersion: 2, MediaType: oci.MediaImage, ArtifactType: oci.SourceType,
		Layers: []oci.Descriptor{{MediaType: oci.MediaTarGz, Digest: oci.Digest(blob), Size: int64(len(blob))}}})
	serve := map[string][]byte{
		"/v2/" + repo + "/manifests/" + oci.Digest(m): m,
		"/v2/" + repo + "/blobs/" + oci.Digest(blob):  blob,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := serve[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return &oci.Registry{URL: srv.URL, Password: "password-of-16-chars"}, repo + "@" + oci.Digest(m)
}

// finish ends a Job as the cluster would: complete, with its main
// container's termination message.
func finish(t *testing.T, c client.Client, name, message string) {
	ctx := context.Background()
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: name}, &job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-pod", Namespace: buildNamespace,
			Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main", Image: "x"}}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "main",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Message: message}}}}},
	}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
}

// A repository's folder with a Dockerfile: the fetch Job brings it in,
// rules read it, the build Job builds it, and the install pins the built
// image by digest from the cell's registry.
func TestDeployBuildsFromGit(t *testing.T) {
	ctx := context.Background()
	reg, artifact := sourceRegistry(t, "sources/deploy-g", map[string]string{
		"README.md": "hi", "web/Dockerfile": "FROM node AS assets\nEXPOSE 9000\nFROM nginx\nEXPOSE 3000\n", "web/index.html": "hi"})
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-g"}, Spec: cellv1.DeploySpec{
		Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/site.git", Path: "web"}}}
	c := fakeClient(d)
	r := &DeployReconciler{Client: withRoom{c}, Reader: c, Now: time.Now,
		Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform", Registry: reg}}

	if _, err := r.read(ctx, d); err != nil || d.Status.Stage != cellv1.DeployReading || d.Status.Job != "deploy-g-fetch" {
		t.Fatalf("fetch: %v %s %s", err, d.Status.Stage, d.Status.Job)
	}
	commit := strings.Repeat("ab", 20)
	finish(t, c, "deploy-g-fetch", `{"commit":"`+commit+`","artifact":"`+artifact+`"}`)
	if _, err := r.read(ctx, d); err != nil || d.Status.Stage != cellv1.DeployUnderstood {
		t.Fatalf("read: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	if det := d.Status.Detected; det.Kind != "dockerfile" || det.Path != "web/Dockerfile" || det.Port != 3000 ||
		d.Status.Name != "web" || !strings.HasPrefix(d.Status.Summary, "Commit abababababab. ") {
		t.Fatalf("detected %+v %s %q", det, d.Status.Name, d.Status.Summary)
	}

	d.Spec.Start = &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "web", Mode: "personal", Owner: "ada"}
	if _, err := r.start(ctx, d); err != nil || d.Status.Stage != cellv1.DeployBuild {
		t.Fatalf("build: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: "deploy-g-build"}, &job); err != nil {
		t.Fatal(err)
	}
	spec := job.Spec.Template.Spec
	if len(spec.InitContainers) != 2 || spec.InitContainers[0].Command[2] != artifact ||
		!strings.Contains(strings.Join(spec.InitContainers[1].Args, " "), "context=/work/src/web") ||
		strings.Join(spec.Containers[0].Command, " ") != "/source push /work/out apps/web:deploy-g" ||
		*spec.AutomountServiceAccountToken {
		t.Fatalf("build job %+v", spec)
	}
	// The operator holds no update on deploys/finalizers.
	if o := job.OwnerReferences; len(o) != 1 || o[0].Name != "deploy-g" || o[0].BlockOwnerDeletion == nil || *o[0].BlockOwnerDeletion {
		t.Fatalf("owner %+v", o)
	}

	// Its BuildKit runs beside the Job, and goes when the Job is done
	// (E-500); a pass after that makes none again.
	daemon := client.ObjectKey{Namespace: buildNamespace, Name: "deploy-g-buildkitd"}
	if err := c.Get(ctx, daemon, &corev1.Pod{}); err != nil {
		t.Fatalf("the build's BuildKit: %v", err)
	}

	finish(t, c, "deploy-g-build", `{"digest":"`+testDigest+`","platforms":["linux/amd64","linux/arm64"],"ports":[80,3000]}`)
	if _, err := r.follow(ctx, d); err != nil || d.Status.Change != "deploy-g-r0" {
		t.Fatalf("install: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	if _, err := r.build(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, daemon, &corev1.Pod{}); !apierrors.IsNotFound(err) {
		t.Errorf("the build's BuildKit outlives its Job: %v", err)
	}
	// A cancelled deploy takes its BuildKit along.
	if err := c.Create(ctx, r.Builder.buildDaemon(d, buildLeast)); err != nil {
		t.Fatal(err)
	}
	if err := r.stopJobs(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, daemon, &corev1.Pod{}); !apierrors.IsNotFound(err) {
		t.Errorf("a cancelled build's BuildKit stays: %v", err)
	}
	var cr cellv1.ChangeRequest
	if err := c.Get(ctx, client.ObjectKey{Name: "deploy-g-r0"}, &cr); err != nil {
		t.Fatal(err)
	}
	var app cellv1.AppSpec
	if err := json.Unmarshal(cr.Spec.Patch.Raw, &app); err != nil {
		t.Fatal(err)
	}
	img := app.Source.Image
	if img.Repository != "apps.cell.internal/apps/web" || img.Tag != "deploy-g" || app.Version != "abababababab" ||
		app.Digests["abababababab"] != testDigest || app.Access.Port != 3000 {
		t.Fatalf("install %+v %+v", app, img)
	}
}

// A step no machine has the memory for says so, with how much, and goes on
// once there is room: its Job starts anew before its time is over, and a
// build waits for its BuildKit instead of giving up on it (E-912).
func TestDeployWaitsForMemory(t *testing.T) {
	ctx := context.Background()
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-w"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/site.git"}}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(d).WithStatusSubresource(d).Build()
	now := time.Now()
	r := &DeployReconciler{Client: c, Reader: c, Now: func() time.Time { return now }, Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform"}}
	pass := func() (ctrl.Result, *cellv1.Deploy) {
		t.Helper()
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(d)})
		var got cellv1.Deploy
		if err := errors.Join(err, c.Get(ctx, client.ObjectKeyFromObject(d), &got)); err != nil {
			t.Fatal(err)
		}
		return res, &got
	}
	if res, got := pass(); got.Status.Job != "deploy-w-fetch" || got.Status.NeedsMemory != 0 || res.RequeueAfter == 0 {
		t.Fatalf("the fetch: %+v %+v", res, got.Status)
	}
	key := client.ObjectKey{Namespace: buildNamespace, Name: "deploy-w-fetch"}
	var job batchv1.Job
	if err := c.Get(ctx, key, &job); err != nil {
		t.Fatal(err)
	}
	job.CreationTimestamp = metav1.NewTime(now)
	if err := c.Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	full := []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable, Message: "0/1 nodes are available: 1 Insufficient memory."}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: buildNamespace, Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Spec: job.Spec.Template.Spec, Status: corev1.PodStatus{Conditions: full}}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if res, got := pass(); got.Status.NeedsMemory != 256<<20 || !strings.HasPrefix(got.Status.Summary, "It waits for memory: this step needs 256 MB") || res.RequeueAfter == 0 {
		t.Fatalf("no memory: %+v %+v", res, got.Status)
	}
	now = now.Add(8 * time.Minute)
	pass()
	if err := c.Get(ctx, key, &job); !apierrors.IsNotFound(err) {
		t.Errorf("a Job that waited half its time stays: %v", err)
	}
	if _, got := pass(); got.Status.Stage == cellv1.DeployFailed || got.Status.NeedsMemory != 0 || c.Get(ctx, key, &job) != nil {
		t.Errorf("it starts anew: %+v", got.Status)
	}

	// A build holds nothing before the first machine has room for both its
	// parts, with what their sandboxes take (E-1240).
	const both = (512 + 128 + 2*32) << 20
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-1", Labels: map[string]string{serverLabel: "true"}}, Status: corev1.NodeStatus{
		Conditions:  []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
		Capacity:    corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("2Gi")},
		Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("2Gi")}}}
	other := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "crm", Namespace: "app-crm"}, Spec: corev1.PodSpec{NodeName: "node-1",
		Containers: []corev1.Container{{Name: "app", Resources: memory(2<<30-both+1, 4<<30)}}}}
	if err := errors.Join(c.Delete(ctx, pod), c.Create(ctx, node), c.Create(ctx, other)); err != nil {
		t.Fatal(err)
	}
	b := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-b"}, Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{Name: "web"}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild, Source: &cellv1.DeploySource{Artifact: "x"}, Detected: &cellv1.DeployDetected{Kind: "dockerfile", Path: "Dockerfile"}}}
	noJob := func() bool {
		return apierrors.IsNotFound(c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: "deploy-b-build"}, &job))
	}
	daemon := r.Builder.buildDaemon(b, buildLeast)
	noDaemon := func() bool {
		return apierrors.IsNotFound(c.Get(ctx, client.ObjectKeyFromObject(daemon), &corev1.Pod{}))
	}
	if _, err := r.build(ctx, b); err != nil || b.Status.NeedsMemory != both || b.Status.Stage != cellv1.DeployBuild || !noJob() || !noDaemon() {
		t.Errorf("a build without room for both its parts: %v %+v", err, b.Status)
	}
	other.Spec.Containers[0].Resources = memory(2<<30-both, 4<<30)
	if err := c.Update(ctx, other); err != nil {
		t.Fatal(err)
	}
	// The build's BuildKit has no machine: no Job starts to give up on it.
	b.Status.NeedsMemory = 0
	if res, err := r.build(ctx, b); err != nil || res.RequeueAfter == 0 || b.Status.NeedsMemory != 0 || !noJob() {
		t.Errorf("a build whose BuildKit was just made: %v %+v", err, res)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(daemon), daemon); err != nil {
		t.Fatal(err)
	}
	daemon.Status.Conditions = full
	if err := c.Status().Update(ctx, daemon); err != nil {
		t.Fatal(err)
	}
	if _, err := r.build(ctx, b); err != nil || b.Status.NeedsMemory != both || !noJob() || !noDaemon() {
		t.Errorf("a build whose BuildKit waits: %v %+v", err, b.Status)
	}
	// It gave its place in the line back, so another build waits for memory and
	// not for it, and comes again (E-1259).
	b.Status.NeedsMemory = 0
	if _, err := r.build(ctx, b); err != nil || !noJob() {
		t.Fatalf("a build that found no machine: %v %+v", err, b.Status)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(daemon), daemon); err != nil {
		t.Fatal(err)
	}
	daemon.Spec.NodeName = "node-1"
	if err := c.Update(ctx, daemon); err != nil {
		t.Fatal(err)
	}
	b.Status.NeedsMemory = 0
	if _, err := r.build(ctx, b); err != nil || noJob() {
		t.Errorf("a build whose BuildKit has a machine: %v", err)
	}
	// Something else took what its Job needs: it gives its own back too.
	b.Status.NeedsMemory = 0
	pod = &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: buildNamespace, Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Spec: job.Spec.Template.Spec, Status: corev1.PodStatus{Conditions: full}}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if _, err := r.build(ctx, b); err != nil || b.Status.NeedsMemory != both || !noJob() || !noDaemon() {
		t.Errorf("a build whose Job finds no room: %v %+v", err, b.Status)
	}
	// All promised but what it asks for, and enough of it idle: it finds its
	// room (E-1249), above what the machine keeps free (E-1259).
	asks := cell.PodMemory(r.Builder.buildDaemon(b, buildLeast)) + cell.PodMemory(&corev1.Pod{Spec: job.Spec.Template.Spec}) + 2*sandboxOverhead
	if asks != room.StepAsks {
		t.Errorf("a build asks for %d, the rule on room says %d", asks, int64(room.StepAsks))
	}
	other.Spec.Containers[0].Resources = memory(2<<30-asks, 4<<30)
	used := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsRoom}}
	if err := errors.Join(c.Delete(ctx, pod), c.Update(ctx, other), c.Create(ctx, used)); err != nil {
		t.Fatal(err)
	}
	free := func(idle int64) int64 {
		used.Data = map[string]string{cell.ModelsRoomKey: fmt.Sprintf(`[{"name":"node-1","used":%d}]`, 2<<30-idle)}
		if idle < 0 {
			used.Data = nil
		}
		if err := c.Update(ctx, used); err != nil {
			t.Fatal(err)
		}
		n, other, _, err := r.buildRoom(ctx, b, 192<<20)
		if err != nil || other != "" {
			t.Fatal(other, err)
		}
		return n
	}
	line := cell.MemoryLine(2 << 30)
	if a, b, n := free(1<<30), free(line-1), free(-1); a != 1<<30-line || b != 0 || n != asks {
		t.Errorf("room with 1 GB idle: %d, with too little: %d, measured by nobody: %d", a, b, n)
	}
	raw, err := os.ReadFile("../../deploy/base/sandbox.yaml")
	if err != nil || !strings.Contains(string(raw), "memory: 32Mi}") {
		t.Errorf("the sandbox takes other than sandboxOverhead: %v", err)
	}
}

// A build takes what lies idle when it begins and no more, another one waits
// where that is not there for both, a backup and a build wait for each other,
// and a build that ran out of memory begins again only where there is twice as
// much (E-1259).
func TestBuildsShareTheMemory(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 12, 29, 18, 37, 0, 0, time.UTC)
	const size, mib = 8 << 30, 1 << 20
	memoryOf := corev1.ResourceList{corev1.ResourceMemory: *resource.NewQuantity(size, resource.BinarySI)}
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-1", Labels: map[string]string{serverLabel: "true"}},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}, Capacity: memoryOf, Allocatable: memoryOf}}
	used := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsRoom}}
	backup := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "crm-1"}, Spec: cellv1.BackupSpec{App: "crm"}, Status: cellv1.BackupStatus{Phase: cellv1.RunRunning, StartedAt: ptr(metav1.NewTime(now))}}
	site := func(name string) *cellv1.Deploy {
		return &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-" + name}, Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{Name: name}},
			Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild, Source: &cellv1.DeploySource{Artifact: "x"}, Detected: &cellv1.DeployDetected{Kind: "dockerfile", Path: "Dockerfile"}}}
	}
	web, docs := site("web"), site("docs")
	c := fakeClient(node, used, backup, web, docs)
	r := &DeployReconciler{Client: withRoom{c}, Reader: c, Now: func() time.Time { return now }, Builder: &Builder{BuildKit: "buildkit", Source: "platform"}}
	idle := func(n int64) {
		t.Helper()
		// What the machine keeps free is no build's.
		used.Data = map[string]string{cell.ModelsRoomKey: fmt.Sprintf(`[{"name":"node-1","used":%d}]`, size-cell.MemoryLine(size)-n)}
		if err := c.Update(ctx, used); err != nil {
			t.Fatal(err)
		}
	}
	// builds has d go on, and is what its BuildKit may take, 0 while it waits.
	builds := func(d *cellv1.Deploy) int64 {
		t.Helper()
		d.Status.NeedsMemory = 0
		if _, err := r.build(ctx, d); err != nil || d.Status.Stage != cellv1.DeployBuild {
			t.Fatalf("%s: %v %s", d.Name, err, d.Status.Summary)
		}
		var p corev1.Pod
		if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: buildDaemonName(d)}, &p); err != nil {
			return 0
		}
		return buildMay(&p) / mib
	}
	idle(3000 * mib)
	if n := builds(web); n != 0 || !strings.HasPrefix(web.Status.Summary, "Waiting for a running backup") {
		t.Errorf("beside a backup: %d MB, %s", n, web.Status.Summary)
	}
	now = now.Add(turnFor) // one that takes hours holds nobody up
	if n := builds(web); n != 3000-192 {
		t.Errorf("it may take %d MB of 3000", n)
	}
	// The figures do not show yet what the first one takes.
	if n := builds(docs); n != 0 || docs.Status.NeedsMemory != 0 || !strings.HasPrefix(docs.Status.Summary, "Waiting for the build of web") {
		t.Errorf("a second one beside it: %d MB, %+v", n, docs.Status)
	}
	idle(9000 * mib)
	if n := builds(docs); n != buildMost/mib {
		t.Errorf("on a large machine the second one may take %d MB", n)
	}
	if err := r.stopJobs(ctx, docs); err != nil {
		t.Fatal(err)
	}

	// ends has d's BuildKit end like that, how is nil when only what ran in it
	// ended. Its Job then says said, or does not notice.
	ends := func(d *cellv1.Deploy, how func(*corev1.Pod), said string) {
		t.Helper()
		var job batchv1.Job
		var p corev1.Pod
		if err := errors.Join(c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: buildJobName(d)}, &job), c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: buildDaemonName(d)}, &p)); err != nil {
			t.Fatal(err)
		}
		if said != "" {
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}
		}
		if how != nil {
			p.Status.Phase = corev1.PodFailed
			how(&p)
		}
		if err := errors.Join(c.Status().Update(ctx, &job), c.Status().Update(ctx, &p)); err != nil {
			t.Fatal(err)
		}
		if said != "" {
			of := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: job.Name + "-pod", Labels: map[string]string{"job-name": job.Name, "batch.kubernetes.io/job-name": job.Name, "batch.kubernetes.io/controller-uid": string(job.UID)}},
				Status: corev1.PodStatus{Phase: corev1.PodFailed, ContainerStatuses: []corev1.ContainerStatus{{Name: "build", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Message: said}}}}}}
			if err := c.Create(ctx, of); err != nil {
				t.Fatal(err)
			}
		}
	}
	runsOut := func(d *cellv1.Deploy, said string) {
		t.Helper()
		ends(d, func(p *corev1.Pod) {
			p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "buildkit", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}}}}
		}, said)
	}
	// A little is idle: a website still gets what it needs.
	if err := r.stopJobs(ctx, web); err != nil {
		t.Fatal(err)
	}
	idle(800 * mib)
	if n := builds(web); n != buildLeast/mib {
		t.Errorf("with little idle it may take %d MB", n)
	}
	runsOut(web, "")
	builds(web) // it is noted,
	builds(web) // then its parts go
	idle(2200 * mib)
	if n := builds(web); n != 0 || web.Status.NeedsMemory != (2048+192)*mib || web.Status.CutOff != 0 {
		t.Errorf("it ran out of memory and began again with %d MB: %+v", n, web.Status)
	}
	idle(2240 * mib)
	if n := builds(web); n != 2048 {
		t.Errorf("with twice as much it may take %d MB", n)
	}
	runsOut(web, "ERROR: connection reset by peer")
	builds(web)
	builds(web)
	// The Jobs here have no UID, so the next one would say it too.
	if err := c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: buildJobName(web) + "-pod"}}); err != nil {
		t.Fatal(err)
	}
	idle(6000 * mib)
	if n := builds(web); n != buildMost/mib {
		t.Errorf("at last it may take %d MB", n)
	}
	runsOut(web, "")
	if _, err := r.build(ctx, web); err != nil || web.Status.Stage != cellv1.DeployFailed || !strings.Contains(web.Status.Summary, "ran out of memory: it may take 4 GB") {
		t.Errorf("with the most there is: %v %s", err, web.Status.Summary)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: buildJobName(web)}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Errorf("its Job goes on: %v", err)
	}
	// One that ended for no reason we know, with its Job left waiting.
	fell := site("fell")
	if err := c.Create(ctx, fell); err != nil {
		t.Fatal(err)
	}
	builds(fell)
	ends(fell, func(*corev1.Pod) {}, "")
	builds(fell)
	if n := builds(fell); n != buildMost/mib || fell.Status.CutOff != 1 {
		t.Errorf("a build whose BuildKit fell over: %d MB, %+v", n, fell.Status)
	}
	if err := r.stopJobs(ctx, fell); err != nil {
		t.Fatal(err)
	}

	// The kubelet stops one that takes more than was idle: next time all of
	// it has to be there.
	idle(800 * mib)
	if n := builds(docs); n != buildLeast/mib {
		t.Errorf("with little idle the next one may take %d MB", n)
	}
	ends(docs, func(p *corev1.Pod) {
		p.Status.Conditions = []corev1.PodCondition{{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue, Reason: "TerminationByKubelet"}}
	}, "")
	builds(docs)
	if n := builds(docs); n != 0 || docs.Status.NeedsMemory != (1024+192)*mib || docs.Status.CutOff != 1 {
		t.Errorf("it was stopped for room and began again with %d MB: %+v", n, docs.Status)
	}
	// Node gives up before its machine is full.
	idle(1300 * mib)
	if n := builds(docs); n != 1300-192 {
		t.Errorf("with all of it idle it may take %d MB", n)
	}
	ends(docs, nil, "FATAL ERROR: Reached heap limit Allocation failed - JavaScript heap out of memory")
	builds(docs)
	builds(docs)
	if n := builds(docs); n != 0 || docs.Status.NeedsMemory != 2*(1300-192)*mib+192*mib {
		t.Errorf("Node ran out of memory and began again with %d MB: %+v", n, docs.Status)
	}
	// It does not wait for what never comes.
	now = now.Add(buildPatience)
	builds(docs)
	now = now.Add(time.Minute)
	if _, err := r.build(ctx, docs); err != nil || docs.Status.Stage != cellv1.DeployFailed || !strings.Contains(docs.Status.Summary, "The build needs 2.4 GB of memory") {
		t.Errorf("after an hour: %v %s %s", err, docs.Status.Stage, docs.Status.Summary)
	}
	// The line of backups goes on all night, a build waits for ten minutes.
	late := site("late")
	if err := c.Create(ctx, late); err != nil {
		t.Fatal(err)
	}
	idle(3000 * mib)
	for n := range 2 {
		next := backup.DeepCopy()
		next.Name, next.ResourceVersion, next.Status.StartedAt = fmt.Sprint("erp-", n), "", ptr(metav1.NewTime(now))
		if err := c.Create(ctx, next); err != nil {
			t.Fatal(err)
		}
		if may := builds(late); (may > 0) != (n == 1) {
			t.Errorf("beside backup %d in a row it may take %d MB", n, may)
		}
		now = now.Add(turnFor)
	}
}

// withRoom is a cell whose machine takes each pod at once.
type withRoom struct{ client.Client }

func (c withRoom) Create(ctx context.Context, o client.Object, opts ...client.CreateOption) error {
	if p, ok := o.(*corev1.Pod); ok {
		p.Spec.NodeName = "node-1"
	}
	return c.Client.Create(ctx, o, opts...)
}

// An app without a Dockerfile builds with Railpack's plan and listens on
// the PORT the build sets.
func TestBuildJobLanguage(t *testing.T) {
	b := &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform"}
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-l"},
		Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{ByID: "uid-ada", Name: "notes"}},
		Status: cellv1.DeployStatus{Source: &cellv1.DeploySource{Artifact: "sources/deploy-l@" + testDigest},
			Detected: &cellv1.DeployDetected{Kind: "language"}}}
	spec := b.buildJob(d, nil).Spec.Template.Spec
	if spec.NodeSelector["node-role.kubernetes.io/control-plane"] != "true" {
		t.Errorf("build runs off the platform image's machine: %v", spec.NodeSelector)
	}
	if len(spec.InitContainers) != 3 || spec.InitContainers[1].Name != "plan" ||
		!strings.Contains(strings.Join(spec.InitContainers[2].Args, " "), "--frontend gateway.v0 --opt source=railpack") {
		t.Fatalf("language build %+v", spec.InitContainers)
	}
}

// With a model provider the packer writes the manifest of a built app
// from the build and the scan (E-316): the image is built once, the
// packer's manifest is recorded with the built image pinned, whatever
// the packer wrote of its tag and digest.
// TestPackerReadsTheNoteFirst: a person's note on a run again reaches the
// packer whatever calls it, its repair of a failed install too (E-411).
func TestPackerReadsTheNoteFirst(t *testing.T) {
	ctx := context.Background()
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-n"}, Spec: cellv1.DeploySpec{
		Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/x.git"},
		Start: &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "x", Mode: "personal", Owner: "ada", Follows: "deploy-m", Note: "Use the cell's mail server."}}}
	c := fakeClient(d)
	r := &DeployReconciler{Client: c, Reader: c, Now: time.Now}
	if err := r.openPacker(ctx, d, "Deploy deploy-n: the platform installed app x, and it does not run.", ""); err != nil {
		t.Fatal(err)
	}
	var task cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: d.Status.Task}, &task); err != nil ||
		!strings.HasPrefix(task.Spec.Input, "The person ran deploy deploy-m again") || !strings.Contains(task.Spec.Input, "Use the cell's mail server.") {
		t.Fatalf("packer task: %v %q", err, task.Spec.Input)
	}
}

func TestDeployBuildThenPacker(t *testing.T) {
	ctx := context.Background()
	reg, artifact := sourceRegistry(t, "sources/deploy-p", map[string]string{
		"Dockerfile": "FROM node\nEXPOSE 3000\n", ".env.example": "OFFICE_SECRET=\nPORT=3000\n",
		"deploy/docker-compose.yml": "services:\n  office:\n    build: ..\n  postgres:\n    image: postgres:17\n"})
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-p"}, Spec: cellv1.DeploySpec{
		Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/office.git"}}}
	c := fakeClient(d, modelsSet())
	r := &DeployReconciler{Client: withRoom{c}, Reader: c, Now: time.Now,
		Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform", Registry: reg}}
	if _, err := r.read(ctx, d); err != nil {
		t.Fatal(err)
	}
	finish(t, c, "deploy-p-fetch", `{"commit":"`+strings.Repeat("cd", 20)+`","artifact":"`+artifact+`"}`)
	if _, err := r.read(ctx, d); err != nil || d.Status.Detected.Kind != "dockerfile" || d.Status.Detected.Scan == nil ||
		len(d.Status.Detected.Scan.Services) != 2 {
		t.Fatalf("read: %v %s %+v", err, d.Status.Summary, d.Status.Detected)
	}
	d.Spec.Start = &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "office", Mode: "personal", Owner: "ada"}
	if _, err := r.start(ctx, d); err != nil || d.Status.Stage != cellv1.DeployBuild {
		t.Fatalf("build: %v %s", err, d.Status.Summary)
	}
	finish(t, c, "deploy-p-build", `{"digest":"`+testDigest+`","platforms":["linux/amd64","linux/arm64"],"ports":[3000]}`)
	if _, err := r.follow(ctx, d); err != nil || d.Status.Task != "deploy-p-package" || d.Status.Change != "" || d.Status.Stage != cellv1.DeployBuild {
		t.Fatalf("packer: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	var task cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: d.Status.Task}, &task); err != nil ||
		!strings.Contains(task.Spec.Input, "OFFICE_SECRET") || !strings.Contains(task.Spec.Input, "apps.cell.internal/apps/office:deploy-p@"+testDigest) {
		t.Fatalf("packer task: %v %q", err, task.Spec.Input)
	}
	// Built once: a Job gone after its hour builds nothing again.
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: "deploy-p-build"}, &job); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, &job); err != nil {
		t.Fatal(err)
	}
	if _, err := r.follow(ctx, d); err != nil || d.Status.Stage != cellv1.DeployBuild {
		t.Fatalf("waiting for the packer: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: "deploy-p-build"}, &job); err == nil {
		t.Fatal("built again")
	}

	task.Status.Assignee = cell.AgentAccount("packer", "uid-p")
	task.Status.Phase = cellv1.RunRunning
	if err := c.Status().Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	spec := cellv1.AppSpec{Version: "2.1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "apps.cell.internal/apps/office", Tag: "latest",
		Env: []corev1.EnvVar{{Name: "PORT", Value: "3000"}}}}, Access: cellv1.Access{Port: 3000},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}, Secrets: []string{"office"}}}
	raw, _ := json.Marshal(spec)
	d.Spec.Manifest, d.Spec.Revision = &apiextensionsv1.JSON{Raw: raw}, 1
	d.Spec.ManifestBy = &cellv1.Requester{Kind: "Agent", Name: "packer"}
	if _, err := r.follow(ctx, d); err != nil || d.Status.Change != "deploy-p-r1" {
		t.Fatalf("record: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	var cr cellv1.ChangeRequest
	if err := c.Get(ctx, client.ObjectKey{Name: "deploy-p-r1"}, &cr); err != nil {
		t.Fatal(err)
	}
	var app cellv1.AppSpec
	if err := json.Unmarshal(cr.Spec.Patch.Raw, &app); err != nil {
		t.Fatal(err)
	}
	if img := app.Source.Image; img.Tag != "deploy-p" || app.Version != "2.1" || app.Digests["2.1"] != testDigest ||
		app.Needs.Database == nil || len(app.Needs.Secrets) != 1 || cr.Spec.Requester.Kind != "Agent" {
		t.Fatalf("recorded %+v %+v", app, img)
	}
}

// Detection looks below the folder when it holds nothing it knows, and
// builds the folder's Dockerfile when its Compose file builds it (E-316).
func TestDetectDeep(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		files      map[string]string
		kind, path string
	}{
		{map[string]string{"README.md": "x", "ops/docker/stack/compose.yaml": "services:\n  web:\n    image: nginx\n", "ops/Dockerfile": "FROM x\n"}, "compose", "ops/docker/stack/compose.yaml"},
		{map[string]string{"README.md": "x", "server/Dockerfile": "FROM x\nEXPOSE 8080\n"}, "dockerfile", "server/Dockerfile"},
		{map[string]string{"compose.yaml": "services:\n  web:\n    build: .\n  db:\n    image: postgres\n", "Dockerfile": "FROM x\nEXPOSE 80\n"}, "dockerfile", "Dockerfile"},
		{map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx\n", "Dockerfile": "FROM x\n"}, "compose", "compose.yaml"},
		{map[string]string{"docker-compose.yml": "services:\n  mysql:\n    image: mysql:9\n  postgres:\n    image: postgres:17\n", "pom.xml": "<project/>"}, "language", "pom.xml"},
		{map[string]string{"CMakeLists.txt": "project(x)\n"}, "language", "CMakeLists.txt"},
		{map[string]string{"Api.csproj": "<Project/>", "README.md": "x"}, "language", "Api.csproj"},
		{map[string]string{"gradlew": "#!/bin/sh\n", "build.gradle": "x"}, "language", "gradlew"},
		{map[string]string{"README.md": "run it with docker run ghcr.io/x/y"}, "unknown", ""},
	} {
		reg, artifact := sourceRegistry(t, "sources/deploy-d", tc.files)
		d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-d"}, Spec: cellv1.DeploySpec{
			Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/x.git"}},
			Status: cellv1.DeployStatus{Source: &cellv1.DeploySource{Artifact: artifact}}}
		c := fakeClient(d)
		r := &DeployReconciler{Client: withRoom{c}, Reader: c, Now: time.Now,
			Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform", Registry: reg}}
		if _, err := r.read(ctx, d); err != nil || d.Status.Stage != cellv1.DeployUnderstood || d.Status.Detected == nil || d.Status.Detected.Kind != tc.kind || d.Status.Detected.Path != tc.path {
			t.Errorf("%v: %v %s %+v", tc.files, err, d.Status.Summary, d.Status.Detected)
			continue
		}
		if tc.kind == "dockerfile" {
			d.Spec.Start = &cellv1.DeployStart{Name: "x"}
			args := strings.Join(r.Builder.buildJob(d, nil).Spec.Template.Spec.InitContainers[1].Args, " ")
			if want := "context=" + path.Join("/work/src", path.Dir(tc.path)); !strings.Contains(args, want) {
				t.Errorf("build %s, want %s", args, want)
			}
		}
	}
}

// What rules cannot place, and a build that fails, go to the packer
// (E-316): it reads the source and its scan, a published image for one.
func TestDeployUnknownAndFailedBuildGoToPacker(t *testing.T) {
	ctx := context.Background()
	start := &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "x", Mode: "personal", Owner: "ada"}
	src := &cellv1.DeploySource{Artifact: "sources/d@" + testDigest}
	scan := &cellv1.DeployScan{Files: []cellv1.ScanFile{{Path: "README.md", Kind: "docs"}}}

	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-u"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/x.git"}, Start: start},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployUnderstood, Source: src, Detected: &cellv1.DeployDetected{Kind: "unknown", Scan: scan}}}
	c := fakeClient(d, modelsSet())
	r := &DeployReconciler{Client: c, Reader: c, Now: time.Now}
	if _, err := r.start(ctx, d); err != nil || d.Status.Task != "deploy-u-package" || d.Status.Stage != cellv1.DeployBuild {
		t.Fatalf("unknown: %v %s %s", err, d.Status.Stage, d.Status.Summary)
	}
	var task cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: d.Status.Task}, &task); err != nil || !strings.Contains(task.Spec.Input, "published image") || !strings.Contains(task.Spec.Input, "README.md") {
		t.Fatalf("task %v %q", err, task.Spec.Input)
	}

	b := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-f"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/x.git"}, Start: start},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild, Source: src, Detected: &cellv1.DeployDetected{Kind: "dockerfile", Path: "Dockerfile", Scan: scan}}}
	c = fakeClient(b, modelsSet())
	reg, _ := sourceRegistry(t, "sources/d", map[string]string{"Dockerfile": "FROM x\n"})
	r = &DeployReconciler{Client: withRoom{c}, Reader: c, Now: time.Now, Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform", Registry: reg}}
	if _, err := r.follow(ctx, b); err != nil {
		t.Fatal(err)
	}
	failBuild(t, c, "deploy-f-build", "step 3/9: npm ci: exit code 1")
	if _, err := r.follow(ctx, b); err != nil || b.Status.Task != "deploy-f-package" || b.Status.Stage != cellv1.DeployBuild {
		t.Fatalf("failed build: %v %s %s", err, b.Status.Stage, b.Status.Summary)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: b.Status.Task}, &task); err != nil || !strings.Contains(task.Spec.Input, "npm ci: exit code 1") {
		t.Fatalf("task %v %q", err, task.Spec.Input)
	}
	// Without a model provider a failed build fails the deploy.
	b2 := b.DeepCopy()
	b2.Name, b2.Status.Task, b2.Status.Stage = "deploy-g", "", cellv1.DeployBuild
	c = fakeClient(b2)
	r.Client, r.Reader = withRoom{c}, c
	if _, err := r.follow(ctx, b2); err != nil {
		t.Fatal(err)
	}
	failBuild(t, c, "deploy-g-build", "boom")
	if _, err := r.follow(ctx, b2); err != nil || b2.Status.Stage != cellv1.DeployFailed {
		t.Fatalf("no models: %v %s %s", err, b2.Status.Stage, b2.Status.Summary)
	}
}

// A build that made room for an app, or went with the machine's power, did
// not fail: it begins anew by itself once its BuildKit is gone, and after
// three times it says why (E-1245). What fails by itself still fails.
func TestBuildMakesRoom(t *testing.T) {
	ctx := context.Background()
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-m"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git"}, Start: &cellv1.DeployStart{ByID: "uid-ada", Name: "web"}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild, Source: &cellv1.DeploySource{Artifact: "x"}, Detected: &cellv1.DeployDetected{Kind: "dockerfile", Path: "Dockerfile"}}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(d).WithStatusSubresource(d).Build()
	r := &DeployReconciler{Client: withRoom{c}, Reader: c, Now: time.Now, Builder: &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform"}}
	pass := func() *cellv1.Deploy {
		t.Helper()
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(d)})
		var got cellv1.Deploy
		if err := errors.Join(err, c.Get(ctx, client.ObjectKeyFromObject(d), &got)); err != nil {
			t.Fatal(err)
		}
		return &got
	}
	daemon := client.ObjectKey{Namespace: buildNamespace, Name: "deploy-m-buildkitd"}
	job := client.ObjectKey{Namespace: buildNamespace, Name: "deploy-m-build"}
	begins := func() batchv1.Job {
		t.Helper()
		pass()
		pass()
		var j batchv1.Job
		if err := errors.Join(c.Get(ctx, daemon, &corev1.Pod{}), c.Get(ctx, job, &j)); err != nil {
			t.Fatalf("the build does not begin: %v", err)
		}
		return j
	}
	anew := func(times int32) {
		t.Helper()
		got := pass()
		if got.Status.Stage != cellv1.DeployBuild || got.Status.CutOff != times || got.Status.Task != "" || !strings.HasPrefix(got.Status.Summary, "The platform builds") {
			t.Errorf("a build that made room: %+v", got.Status)
		}
		if err := c.Get(ctx, job, &batchv1.Job{}); !apierrors.IsNotFound(err) {
			t.Errorf("its Job stays: %v", err)
		}
		_ = c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: "deploy-m-build-pod"}})
	}

	// The scheduler took the BuildKit's room: it is gone, and its Job says
	// that nothing answers. A Job of its own pod goes on by itself.
	if p := begins().Spec.PodFailurePolicy; p == nil || len(p.Rules) != 1 || p.Rules[0].Action != batchv1.PodFailurePolicyActionIgnore {
		t.Errorf("the Job fails when its pod makes room: %+v", p)
	}
	failBuild(t, c, "deploy-m-build", "connection refused")
	if err := c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: daemon.Namespace, Name: daemon.Name}}); err != nil {
		t.Fatal(err)
	}
	anew(1)

	// It is still ending: nothing starts on it, and it counts once.
	begins()
	var ending corev1.Pod
	if err := c.Get(ctx, daemon, &ending); err != nil {
		t.Fatal(err)
	}
	ending.Finalizers = []string{"test/ends"}
	if err := errors.Join(c.Update(ctx, &ending), c.Delete(ctx, &ending)); err != nil {
		t.Fatal(err)
	}
	anew(2)
	anew(2)
	if err := c.Get(ctx, daemon, &ending); err != nil {
		t.Fatal(err)
	}
	ending.Finalizers = nil
	if err := c.Update(ctx, &ending); err != nil {
		t.Fatal(err)
	}

	// The power went: containerd knows only that the containers are gone.
	lost := func() {
		t.Helper()
		begins()
		failBuild(t, c, "deploy-m-build", "")
		var pod corev1.Pod
		if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: "deploy-m-build-pod"}, &pod); err != nil {
			t.Fatal(err)
		}
		pod.Status.InitContainerStatuses[0].State.Terminated = &corev1.ContainerStateTerminated{ExitCode: 255, Reason: "Unknown"}
		if err := c.Status().Update(ctx, &pod); err != nil {
			t.Fatal(err)
		}
	}
	lost()
	anew(3)
	lost()
	if got := pass(); got.Status.Stage != cellv1.DeployFailed || !strings.HasPrefix(got.Status.Summary, "It was stopped three times") {
		t.Errorf("stopped too often: %+v", got.Status)
	}
	if err := c.Get(ctx, daemon, &corev1.Pod{}); !apierrors.IsNotFound(err) {
		t.Errorf("its BuildKit stays: %v", err)
	}

	// Its BuildKit never answered: that is no fault of the source either, and
	// a new one gets the next try (E-1450).
	if err := c.Get(ctx, client.ObjectKeyFromObject(d), d); err != nil {
		t.Fatal(err)
	}
	_ = c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: "deploy-m-build-pod"}})
	d.Status.Stage, d.Status.CutOff = cellv1.DeployBuild, 0
	if err := c.Status().Update(ctx, d); err != nil {
		t.Fatal(err)
	}
	for n := range int32(maxCutOff) {
		begins()
		failBuild(t, c, "deploy-m-build", noAnswer)
		anew(n + 1)
		if err := c.Get(ctx, daemon, &corev1.Pod{}); !apierrors.IsNotFound(err) {
			t.Errorf("the BuildKit that does not answer stays: %v", err)
		}
	}
	begins()
	failBuild(t, c, "deploy-m-build", noAnswer)
	if got := pass(); got.Status.Stage != cellv1.DeployFailed || !strings.HasPrefix(got.Status.Summary, "The part of the platform that builds apps did not start") {
		t.Errorf("no BuildKit ever answers: %+v", got.Status)
	}
}

// failBuild ends a Job as failed, its build container with message.
func failBuild(t *testing.T, c client.Client, name, message string) {
	ctx := context.Background()
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: name}, &job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-pod", Namespace: buildNamespace,
			Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main", Image: "x"}}},
		Status: corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{{Name: "build",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Message: message}}}}},
	}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
}

// A cell of an x86 server and an ARM machine builds a Dockerfile for both,
// falling back to the building machine alone (E-572); Railpack's plans and
// a cell of one kind build as before.
func TestBuildJobPlatforms(t *testing.T) {
	node := func(name, arch string) *corev1.Node {
		return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{NodeInfo: corev1.NodeSystemInfo{Architecture: arch}}}
	}
	c := fakeClient(node("server", "amd64"), node("arm-1", "arm64"), node("arm-2", "arm64"), node("odd", "riscv64"))
	platforms, err := cell.MachinePlatforms(context.Background(), c)
	if err != nil || strings.Join(platforms, ",") != "linux/amd64,linux/arm64" {
		t.Fatalf("platforms %v %v", platforms, err)
	}
	b := &Builder{BuildKit: "buildkit", Railpack: "railpack", Source: "platform"}
	env := func(kind string, platforms []string) string {
		d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-a"},
			Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{ByID: "uid-ada", Name: "site"}},
			Status: cellv1.DeployStatus{Source: &cellv1.DeploySource{Artifact: "sources/deploy-a@" + testDigest},
				Detected: &cellv1.DeployDetected{Kind: kind, Path: "Dockerfile"}}}
		init := b.buildJob(d, platforms).Spec.Template.Spec.InitContainers
		build := init[len(init)-1]
		if build.Name != "build" {
			t.Fatalf("last init container %q", build.Name)
		}
		for _, e := range build.Env {
			if e.Name == "PLATFORMS" {
				return e.Value
			}
		}
		return ""
	}
	if got := env("dockerfile", platforms); got != "linux/amd64,linux/arm64" {
		t.Errorf("dockerfile on a mixed cell: PLATFORMS %q", got)
	}
	if got := env("language", platforms); got != "" {
		t.Errorf("railpack on a mixed cell: PLATFORMS %q", got)
	}
	if got := env("dockerfile", []string{"linux/amd64"}); got != "" {
		t.Errorf("dockerfile on one kind: PLATFORMS %q", got)
	}
	if !strings.Contains(buildClient, `--opt platform="$PLATFORMS" && exit 0`) || !strings.HasSuffix(buildClient, `exec buildctl --addr "$addr" "$@"`) {
		t.Error("the build client does not fall back to the building machine")
	}
}
