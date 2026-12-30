package controller

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// A person's assistant goes along in an export, but only encrypted: its copy
// goes through encryption whose key follows from the backup key, none of its
// keys nor its person's sign-in go along, and in the new cell what the admin
// gave the move opens the same (E-1669).
func TestSealedExport(t *testing.T) {
	ctx := context.Background()
	const folder = "example.org-2026-12-12-1200"
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada"}, Spec: cellv1.AppSpec{Title: "Mika", Owner: "ada", Assistant: &cellv1.AssistantSettings{},
		Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	ns := Namespace(app.Name)
	signIn := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cell.AppCredentialsSecret, Labels: map[string]string{cellv1.LabelApp: app.Name}},
		Data: map[string][]byte{"token": []byte("adas-sign-in")}}
	ex := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "export-1", UID: "ex-1"}, Spec: cellv1.ExportSpec{Folder: folder}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), app, ex, signIn,
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "assistant-ada-data"}}).
		WithStatusSubresource(&cellv1.Export{}, &cellv1.App{}).Build()
	var wrote []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		wrote = append(wrote, r.URL.Path)
	}))
	defer srv.Close()
	r := &ExportReconciler{Client: c, Reader: c, RcloneImage: "rclone:test",
		Store: &s3.Client{URL: srv.URL, Region: "us-east-1", KeyID: "k", Secret: "s", HTTP: srv.Client()}}
	var job batchv1.Job
	for range 8 {
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(ex)}); err != nil {
			t.Fatal(err)
		}
		if c.Get(ctx, client.ObjectKey{Namespace: ns, Name: jobName("export", ex.Name)}, &job) == nil {
			break
		}
	}
	if job.Name == "" {
		t.Fatal("no copy of the assistant")
	}
	env := func(name string) (e corev1.EnvVar) {
		for _, x := range job.Spec.Template.Spec.Containers[0].Env {
			if x.Name == name {
				e = x
			}
		}
		return e
	}
	if env("RCLONE_CONFIG_GW_TYPE").Value != "crypt" || env("RCLONE_CONFIG_GW_REMOTE").Value != "raw:files" || env("RCLONE_CONFIG_RAW_TYPE").Value != "s3" {
		t.Errorf("it is not encrypted: %+v", job.Spec.Template.Spec.Containers[0].Env)
	}
	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.Secret != nil || v.Projected != nil {
			t.Errorf("keys go along: %s", v.Name)
		}
	}
	for _, p := range wrote {
		if strings.Contains(p, "kubernetes.yaml") {
			t.Errorf("wrote %s", p)
		}
	}
	var target corev1.Secret
	if err := c.Get(ctx, client.ObjectKeyFromObject(targetSecret()), &target); err != nil {
		t.Fatal(err)
	}
	seal, err := cell.NewSeal(string(target.Data["password"]), folder)
	if err != nil {
		t.Fatal(err)
	}
	password := func(c client.Client) string {
		t.Helper()
		var s corev1.Secret
		if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: exportSecret}, &s); err != nil {
			t.Fatal(err)
		}
		return s.StringData[sealPassword] + string(s.Data[sealPassword])
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ex), ex); err != nil {
		t.Fatal(err)
	}
	if e := exportedApp(ex, app.Name); e == nil || e.Seal != seal.Mark() || password(c) != cell.Obscure(seal.Password(app)) {
		t.Errorf("sealed as %+v", e)
	}

	// The new cell: the key of another export opens nothing.
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada-move-in"}, Spec: cellv1.RestoreSpec{App: app.Name, Export: folder}}
	for in, opens := range map[string]bool{folder: true, "example.org-2026-01-01-1200": false} {
		fresh := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.SealSecret},
			Data: map[string][]byte{cell.SealFolderKey: []byte(in), cell.SealKeyKey: seal}}).Build()
		rr := &RestoreReconciler{Client: fresh, Reader: fresh}
		got, err := rr.seal(ctx, folder)
		if err != nil || (got != nil) != opens {
			t.Fatalf("%s: %x %v", in, got, err)
		}
		if !opens {
			continue
		}
		if err := rr.importKey(ctx, rs, app, &backupTarget{Password: "the-new-cells-key"}); err != nil {
			t.Fatal(err)
		}
		if password(fresh) != password(c) {
			t.Error("the new cell opens it with something else")
		}
	}
}

// Through rclone itself: nothing of an assistant can be read in the export,
// not even a file's name, it comes back with its modes and links, and another
// key opens nothing.
func TestSealedScripts(t *testing.T) {
	if _, err := exec.LookPath("rclone"); err != nil {
		t.Skip("no rclone here: make test-go brings it")
	}
	const said, name = "what-ada-said", "a-long-name-of-a-talk"
	dir := t.TempDir()
	data, tmp, raw := filepath.Join(dir, "d"), filepath.Join(dir, "t"), filepath.Join(dir, "raw")
	file := filepath.Join(data, "own-data", "chats", strings.Repeat(name, 8)+".md")
	for _, d := range []string{filepath.Dir(file), tmp, raw} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, []byte(said), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("chats", filepath.Join(data, "own-data", "latest")); err != nil {
		t.Fatal(err)
	}
	run := func(script, password string) error {
		script = strings.NewReplacer(`"/data/`, `"`+data+"/", "cd /data", "cd "+data, "/tmp/", tmp+"/", "/dev/termination-log", filepath.Join(dir, "log")).Replace(script)
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append(os.Environ(), "CLAIMS=own-data", "APP=own", "STAGE="+tmp, "RCLONE_CONFIG_RAW_TYPE=alias", "RCLONE_CONFIG_RAW_REMOTE="+raw)
		for _, e := range sealed(nil) {
			v := e.Value
			if e.ValueFrom != nil {
				v = cell.Obscure(password)
			}
			cmd.Env = append(cmd.Env, e.Name+"="+v)
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			log, _ := os.ReadFile(filepath.Join(dir, "log"))
			t.Logf("%s %s", out, log)
		}
		return err
	}
	if err := run(exportScript, "right"); err != nil {
		t.Fatal(err)
	}
	files := 0
	if err := filepath.WalkDir(raw, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		b, err := os.ReadFile(path)
		if strings.Contains(path, name) || strings.Contains(path, "chats") || strings.Contains(string(b), said) {
			t.Errorf("%s can be read", path)
		}
		return err
	}); err != nil || files != 3 {
		t.Fatalf("%d files, want the talk, the link and the owners: %v", files, err)
	}
	if err := os.WriteFile(file, []byte("forgot"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(importScript, "right"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(file)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("it came back as %v %v", fi, err)
	}
	if b, _ := os.ReadFile(file); string(b) != said {
		t.Errorf("it came back with %q", b)
	}
	if to, _ := os.Readlink(filepath.Join(data, "own-data", "latest")); to != "chats" {
		t.Errorf("the link came back to %q", to)
	}
	if run(importScript, "wrong") == nil {
		t.Error("a wrong key passes for the right one")
	}
}
