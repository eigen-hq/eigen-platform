package controller

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// fakeRclone is rclone's commands the scripts use, on local folders: gw:
// is a folder in place of the backup gateway.
const fakeRclone = `#!/bin/sh
map() { case "$1" in gw:*) echo "$GW/${1#gw:}" ;; bucket:*) echo "$STORE/${1#bucket:}" ;; *) echo "$1" ;; esac; }
cmd=$1; shift; a=; b=
[ -z "${GW_DOWN:-}" ] || { echo "connection refused" >&2; exit 1; }
while [ $# -gt 0 ]; do
  case "$1" in
    --stats|--max-depth|--exclude) shift 2 ;;
    --*) shift ;;
    *) if [ -z "$a" ]; then a=$(map "$1"); else b=$(map "$1"); fi; shift ;;
  esac
done
case $cmd in
  copy|sync) [ -d "$a" ] || exit 3; mkdir -p "$b"; [ "$cmd" = copy ] || find "$b" -mindepth 1 -delete; cp -R "$a/." "$b/" ;;
  copyto) mkdir -p "$(dirname "$b")"; cp "$a" "$b" ;;
  size) echo "{\"count\":$(find "$a" -type f | wc -l | tr -d ' '),\"bytes\":1}" ;;
  delete) rm -rf "$a" ;;
  lsf) [ -d "$a" ] ;;
  *) exit 2 ;;
esac
`

// GNU stat's -c, where the system's stat is BSD's.
const fakeStat = `#!/bin/sh
[ "$1" = -c ] || exit 2
shift 2
exec /usr/bin/stat -f '%u %g %Lp %N' "$@"
`

// An export copies each volume with its owners and modes beside it, and
// the import makes the volume the export's again: what the app wrote at
// its first start goes, and the modes come back.
func TestExportImportScripts(t *testing.T) {
	dir := t.TempDir()
	bin, gw, data, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "gw"), filepath.Join(dir, "data"), filepath.Join(dir, "tmp")
	for _, d := range []string{bin, gw, tmp, filepath.Join(data, "notes-data", "sub")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "rclone"), fakeRclone, 0o755)
	if exec.Command("stat", "-c", "%u", ".").Run() != nil {
		write(filepath.Join(bin, "stat"), fakeStat, 0o755)
	}
	vol := filepath.Join(data, "notes-data")
	write(filepath.Join(vol, "secret.key"), "k", 0o600)
	write(filepath.Join(vol, "sub", "page.md"), "# hi", 0o644)
	if err := os.Chmod(filepath.Join(vol, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(tmp, "dump.sql"), "CREATE TABLE notes();", 0o644)
	// The app's keys as Kubernetes mounts a Secret: links into ..data.
	keys := filepath.Join(dir, "app-keys", "cell-db")
	if err := os.MkdirAll(filepath.Join(keys, "..2026_12_12"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(keys, "..2026_12_12", "password"), "old-password", 0o644)
	for link, to := range map[string]string{"..data": "..2026_12_12", "password": "..data/password"} {
		if err := os.Symlink(to, filepath.Join(keys, link)); err != nil {
			t.Fatal(err)
		}
	}
	local := func(script string) string {
		return strings.NewReplacer("/data", data, "/tmp/", tmp+"/", "/dev/termination-log", filepath.Join(dir, "log"), keysMount, filepath.Join(dir, "app-keys")).Replace(script)
	}
	run := func(script string) string {
		t.Helper()
		cmd := exec.Command("sh", "-c", local(script))
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GW="+gw, "STORE="+filepath.Join(dir, "store"), "CLAIMS=notes-data", "APP=notes", "DUMP=postgres", "STAGE="+tmp)
		if out, err := cmd.CombinedOutput(); err != nil {
			log, _ := os.ReadFile(filepath.Join(dir, "log"))
			t.Fatalf("%v: %s %s", err, out, log)
		}
		log, _ := os.ReadFile(filepath.Join(dir, "log"))
		return string(log)
	}

	var res exportResult
	if err := json.Unmarshal([]byte(run(exportScript)), &res); err != nil || res.Volumes["notes-data"].Count != 2 || res.Database == nil || res.Keys != 1 {
		t.Fatalf("export reports %+v: %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(gw, "keys", "cell-db", "password")); string(b) != "old-password" {
		t.Errorf("the app's key in the export: %q", b)
	}
	owners, _ := os.ReadFile(filepath.Join(gw, "files", "notes-data.owners"))
	if lines := strings.Split(string(owners), "\n"); !strings.HasSuffix(lines[0], " .") || !strings.Contains(string(owners), " 600 ./secret.key") {
		t.Errorf("owners %q", owners)
	}
	if b, _ := os.ReadFile(filepath.Join(gw, "database", "notes.sql")); string(b) != "CREATE TABLE notes();" {
		t.Errorf("dump %q", b)
	}

	// A fresh install wrote its own files; the import replaces them.
	if err := os.RemoveAll(vol); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vol, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(vol, "first-start.db"), "new", 0o644)
	_ = os.Remove(filepath.Join(tmp, "dump.sql"))
	if log := run(importScript); log != "[]\n" {
		t.Errorf("import says %q", log)
	}
	if _, err := os.Stat(filepath.Join(vol, "first-start.db")); !os.IsNotExist(err) {
		t.Error("the fresh install's file stayed")
	}
	for path, want := range map[string]os.FileMode{"secret.key": 0o600, "sub": 0o700, "sub/page.md": 0o644} {
		if fi, err := os.Stat(filepath.Join(vol, path)); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v %v, want %v", path, fi.Mode().Perm(), err, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(tmp, "dump.sql")); string(b) != "CREATE TABLE notes();" {
		t.Errorf("staged dump %q", b)
	}

	// A bucket that was empty left no folder in the export:
	// the app comes back with an empty one.
	t.Setenv("BUCKET", "notes")
	if log := run(importScript); log != "[]\n" {
		t.Errorf("import of an empty bucket says %q", log)
	}

	// A gateway that does not answer says nothing about the volume: the import
	// fails and what the app has stays (E-1116). A volume that was empty has
	// no folder in the export and comes back empty.
	down := exec.Command("sh", "-c", local(importScript))
	down.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GW="+gw, "CLAIMS=notes-data", "APP=notes", "STAGE="+tmp, "GW_DOWN=1")
	if out, err := down.CombinedOutput(); err == nil {
		t.Errorf("an import without its gateway says it worked: %s", out)
	}
	if _, err := os.Stat(filepath.Join(vol, "secret.key")); err != nil {
		t.Errorf("an import that reached nothing emptied the volume: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(gw, "files", "notes-data")); err != nil {
		t.Fatal(err)
	}
	run(importScript)
	if left, err := os.ReadDir(vol); err != nil || len(left) != 0 {
		t.Errorf("an empty volume came back with %v: %v", left, err)
	}

	// A dump that fails says why, not which tables it was locking.
	write(filepath.Join(bin, "pg_isready"), "#!/bin/sh\n", 0o755)
	write(filepath.Join(bin, "pg_dump"), `#!/bin/sh
echo "pg_dump: error: query failed: ERROR:  permission denied for table cell_marker" >&2
printf 'pg_dump: detail: Query was: LOCK TABLE %s IN ACCESS SHARE MODE\n' "$(seq -s ', ' 1 2000)" >&2
exit 1
`, 0o755)
	cmd := exec.Command("sh", "-c", "set -eu\n"+local(pgDumpScript))
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "STAGE="+tmp)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("a failed dump passed: %s", out)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.HasPrefix(string(log), "pg_dump: error: query failed: ERROR:  permission denied for table cell_marker") {
		t.Errorf("a failed dump says %q", log)
	}
}

// The operator exports one app at a time under its lock: an app without
// data gives its manifest alone, an app with data gets a Job that reads
// its volumes and writes through the gateway with that app's export key,
// and the export ends with every app's part, its locks let go.
func TestExportReconciler(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	quill := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}, Spec: cellv1.AppSpec{Title: "Quill", Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	quill.Spec.Backup.Hooks = []cellv1.BackupHook{{Name: "quiet", When: "before", Container: "app", Command: []string{"quiet"}},
		{Name: "wake", When: "after", Container: "app", Command: []string{"wake"}}}
	_, pod := hooked("quill")
	ran := &calls{}
	plain := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "atlas"}, Spec: cellv1.AppSpec{Title: "Atlas"}}
	mine := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "mine"}, Spec: cellv1.AppSpec{Owner: "ada", Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill-data"}}
	sealKey := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "secret-seal", Labels: map[string]string{cellv1.LabelApp: "quill"}},
		Data: map[string][]byte{"password": []byte("made-by-the-cell")}}
	ex := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "export-1", UID: "ex-1"}, Spec: cellv1.ExportSpec{Folder: "example.org-2026-12-12-1200"}}
	// How quill runs, as the operator made it, and its database's Service,
	// which CloudNativePG owns (E-617).
	runs := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill", UID: "d1", Annotations: map[string]string{"cell.internal/spec": "x"}},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{RuntimeClassName: ptr("cell-sandbox"), PriorityClassName: "cell-apps",
			NodeSelector: map[string]string{"kubernetes.io/hostname": "m1"}, ServiceAccountName: "quill",
			Containers: []corev1.Container{{Name: "app", Image: "ghcr.io/quill/quill:2.1@sha256:abc", Env: []corev1.EnvVar{{Name: "PORT", Value: "8080"}}}}}}}}
	dbService := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill-db-rw",
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "postgresql.cnpg.io/v1", Kind: "Cluster", Name: "quill-db", UID: "c1"}}}}
	web := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "quill"}, Spec: corev1.ServiceSpec{ClusterIP: "10.43.1.2", Ports: []corev1.ServicePort{{Port: 80}}}}
	c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(targetSecret(), quill, plain, mine, pvc, sealKey, ex, runs, dbService, web, pod.DeepCopy()).
		WithStatusSubresource(&cellv1.Export{}, &cellv1.App{}).Build()
	stored := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		// As the gateway answers: nothing goes into a folder nobody made.
		if parts := strings.Split(r.URL.Path, "/"); len(parts) > 2 {
			if _, ok := stored["/"+parts[1]]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		}
		stored[r.URL.Path] = string(b)
	}))
	defer srv.Close()
	r := &ExportReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Exec: ran.exec, Now: func() time.Time { return now },
		Store: &s3.Client{URL: srv.URL, Region: "us-east-1", KeyID: "k", Secret: "s", HTTP: srv.Client()}}
	var res ctrl.Result
	reconcile := func() {
		t.Helper()
		var err error
		if res, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(ex)}); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(ex), ex); err != nil {
			t.Fatal(err)
		}
	}
	var job batchv1.Job
	for range 6 {
		reconcile()
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: jobName("export", ex.Name)}, &job); err == nil {
			break
		}
	}
	if a := exportedApp(ex, "atlas"); a == nil || a.Phase != cellv1.RunCompleted {
		t.Errorf("atlas: %+v", ex.Status.Apps)
	}
	if exportedApp(ex, "mine") != nil {
		t.Error("a personal app is exported")
	}
	if job.Name == "" {
		t.Fatalf("no job; status %+v", ex.Status)
	}
	var key corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: exportSecret}, &key); err != nil || key.StringData["id"] != "quill.export."+ex.Spec.Folder {
		t.Errorf("key %v %v", key.StringData, err)
	}
	main := job.Spec.Template.Spec.Containers[0]
	if len(job.Spec.Template.Spec.Volumes) == 0 || main.Name != exportMain || main.Command[len(main.Command)-1] != exportScript {
		t.Errorf("job %+v", job.Spec.Template.Spec)
	}
	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.PersistentVolumeClaim != nil && !v.PersistentVolumeClaim.ReadOnly {
			t.Errorf("volume %s is mounted writable", v.Name)
		}
	}
	// The app's keys go along (E-521), the export's own key does not.
	var mounts []string
	for _, m := range main.VolumeMounts {
		if strings.HasPrefix(m.MountPath, keysMount+"/") {
			mounts = append(mounts, strings.TrimPrefix(m.MountPath, keysMount+"/"))
		}
	}
	if strings.Join(mounts, " ") != "secret-seal" {
		t.Errorf("keys mounted: %v", mounts)
	}
	// The app stops as its copy ends: the export goes on, and what the before
	// hook did is undone once the app runs again (E-1444).
	if err := c.Delete(ctx, pod.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	endJob(t, c, job.Name, true, `{"volumes":{"quill-data":{"count":12,"bytes":3000}},"keys":1}`)
	// endJob ends Jobs in app-quill: the export's is there.
	for range 3 {
		reconcile()
	}
	q := exportedApp(ex, "quill")
	if q == nil || q.Phase != cellv1.RunCompleted || q.Files != 12 || q.Bytes != 3000 || q.Keys != 1 || !ex.Status.AppsDone {
		t.Fatalf("quill: %+v, done %v", q, ex.Status.AppsDone)
	}
	if len(q.Hooks) != 2 || q.Hooks[1].Phase != "Waiting" || res.RequeueAfter != hookAgain {
		t.Errorf("while quill does not run: hooks %+v, next look after %s", q.Hooks, res.RequeueAfter)
	}
	if err := c.Create(ctx, pod.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	reconcile()
	if want := []string{"quill-0/app: quiet", "quill-0/app: wake"}; !slices.Equal(ran.ran, want) {
		t.Errorf("ran %q, want %q", ran.ran, want)
	}
	if q = exportedApp(ex, "quill"); len(q.Hooks) != 2 || q.Hooks[0].Phase != "Succeeded" || q.Hooks[1].Phase != "Succeeded" || res.RequeueAfter != 0 {
		t.Errorf("once quill runs: hooks %+v, next look after %s", q.Hooks, res.RequeueAfter)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: exportSecret}, &key); !apierrors.IsNotFound(err) {
		t.Errorf("the export key stayed: %v", err)
	}
	// Each app says how it runs, in plain Kubernetes, without this cluster.
	got := stored["/"+ex.Spec.Folder+"/apps/quill/kubernetes.yaml"]
	for _, want := range []string{"kind: Deployment", "image: ghcr.io/quill/quill:2.1@sha256:abc", "value: \"8080\"", "kind: Service", "name: quill\n", "kind: PersistentVolumeClaim", "name: quill-data"} {
		if !strings.Contains(got, want) {
			t.Errorf("kubernetes.yaml lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"cell-sandbox", "cell-apps", "nodeSelector", "serviceAccountName", "10.43.1.2", "quill-db-rw", "cell.internal/spec", "uid:", "status:"} {
		if strings.Contains(got, not) {
			t.Errorf("kubernetes.yaml holds %q of this cluster:\n%s", not, got)
		}
	}
	if _, ok := stored["/"+ex.Spec.Folder+"/apps/atlas/kubernetes.yaml"]; !ok {
		t.Error("an app without data says how it runs too")
	}
}

// A finished export whose app was removed since lets go without reading
// in the app's namespace: the operator holds no rights there any more, and
// the API server answers forbidden, not not found (seen on the test cell).
func TestExportLetGoOfRemovedApp(t *testing.T) {
	ctx := context.Background()
	done := metav1.NewTime(time.Date(2026, 12, 12, 22, 0, 0, 0, time.UTC))
	ex := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "export-1"}, Spec: cellv1.ExportSpec{Folder: "f"},
		Status: cellv1.ExportStatus{Phase: cellv1.RunCompleted, CompletedAt: &done, Apps: []cellv1.ExportedApp{{Name: "bookstack", Phase: cellv1.RunCompleted}}}}
	base := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(ex).WithStatusSubresource(&cellv1.Export{}).Build()
	c := interceptor.NewClient(base, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if key.Namespace == "app-bookstack" {
			return apierrors.NewForbidden(corev1.Resource("secrets"), key.Name, nil)
		}
		return c.Get(ctx, key, o, opts...)
	}})
	r := &ExportReconciler{Client: c, Reader: c}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: "export-1"}}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
}
