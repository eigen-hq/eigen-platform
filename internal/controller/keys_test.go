package controller

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/exec"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// appSecret is a Secret in quill's namespace; chart: one its chart made.
func appSecret(name string, chart bool, data map[string]string) *corev1.Secret {
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: name}, Type: corev1.SecretTypeOpaque, Data: map[string][]byte{}}
	if !chart {
		s.Labels = map[string]string{cellv1.LabelApp: "quill"}
	}
	for k, v := range data {
		s.Data[k] = []byte(v)
	}
	return s
}

// A backup's job mounts what the app's data may need and nothing that
// belongs to the cell (E-501).
func TestBackupTakesKeys(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}}
	shared := appSecret("secret-shared", false, nil)
	shared.Labels[sharedOfLabel] = "ledger"
	release := appSecret("sh.helm.release.v1.quill.v1", true, nil)
	release.Type = "helm.sh/release.v1"
	tls := appSecret("quill-tls", true, nil)
	tls.Type = corev1.SecretTypeTLS
	postgres := appSecret("db-ca", true, nil)
	postgres.Labels = map[string]string{"cnpg.io/cluster": "db"}
	c := fakeClient(k8s.Scheme(), shared, release, tls, postgres,
		appSecret("secret-key", false, nil), appSecret(dbCredentials, false, nil), appSecret(mysqlName, false, nil), appSecret(cacheName, false, nil),
		appSecret(cell.AppCredentialsSecret, false, nil), appSecret(oidcSecret, false, nil), appSecret(bucketSecret, false, nil), appSecret("quill-chart", true, nil),
		appSecret(backupSecret, false, nil), appSecret("cell-mysql-root", false, nil), appSecret("login-proxy", false, nil))
	for _, tc := range []struct {
		copy, assistant bool
		want            []string
	}{
		{false, false, []string{bucketSecret, cacheName, cell.AppCredentialsSecret, mysqlName, dbCredentials, oidcSecret, "quill-chart", "secret-key"}},
		// A copy signs in and stores objects with its own.
		{true, false, []string{cacheName, cell.AppCredentialsSecret, mysqlName, dbCredentials, "quill-chart", "secret-key"}},
		// A person's assistant keeps their sign-in off every backup (E-504).
		{false, true, []string{bucketSecret, cacheName, mysqlName, dbCredentials, oidcSecret, "quill-chart", "secret-key"}},
	} {
		app.Spec.CopyOf, app.Spec.Owner, app.Spec.Assistant = nil, "", nil
		if tc.copy {
			app.Spec.CopyOf = &cellv1.CopyOf{App: "ink"}
		}
		if tc.assistant {
			app.Spec.Owner, app.Spec.Assistant = "ada", &cellv1.AssistantSettings{}
		}
		job := resticJob(app, "restic:test", "backup-quill", backupScript, nil, false)
		if err := withKeys(context.Background(), c, job, app, "restic"); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range job.Spec.Template.Spec.Containers[0].VolumeMounts {
			if name, ok := strings.CutPrefix(m.MountPath, keysMount+"/"); ok {
				if !m.ReadOnly {
					t.Errorf("%s is writable", name)
				}
				got = append(got, name)
			}
		}
		if slices.Sort(got); !slices.Equal(got, slices.Sorted(slices.Values(tc.want))) {
			t.Errorf("copy %v, assistant %v: mounts %v, want %v", tc.copy, tc.assistant, got, tc.want)
		}
		// Of the bucket only its name: a restore makes it a new key.
		for _, v := range job.Spec.Template.Spec.Volumes {
			if s := v.Secret; s != nil && s.SecretName == bucketSecret && (len(s.Items) != 1 || s.Items[0].Key != "bucket") {
				t.Errorf("the bucket's Secret is mounted with %v", s.Items)
			}
		}
	}
}

// archive is what restic dumps of a backup's keys, with the links
// Kubernetes keeps in a mounted Secret.
func archive(t *testing.T, keys map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	write := func(h tar.Header, v string) {
		h.Size, h.Mode = int64(len(v)), 0o400
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(keys)) {
		dir, key, _ := strings.Cut(name, "/")
		write(tar.Header{Name: dir, Typeflag: tar.TypeDir}, "")
		write(tar.Header{Name: name, Typeflag: tar.TypeReg}, keys[name])
		write(tar.Header{Name: dir + "/..2026_12_11/" + key, Typeflag: tar.TypeReg}, "stale")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A restore puts the app's keys back before its data (E-501): on another
// cell all of them, so it opens what it encrypted there; on the
// installation that made the backup only a generated one made anew since,
// and all of them again once a restore brought another cell's.
// They reach the Secrets and nothing else: no status, no job.
func TestRestorePutsKeysBack(t *testing.T) {
	ctx := context.Background()
	created := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	hex := strings.Repeat("ab", 32)
	backedUp := map[string]string{
		"secret-key/password": "old-key", "secret-gone/password": "old-gone", dbCredentials + "/password": "old-db",
		cell.AppCredentialsSecret + "/OUTSIDE_KEY": "old-entered", cell.AppCredentialsSecret + "/OPTIONAL": "",
		bucketSecret + "/bucket": "app-quill-aaaaaa", bucketSecret + "/accessKeyId": "GKold", bucketSecret + "/secretAccessKey": hex,
		"quill-chart/jwtSecret": "old-chart", "quill-chart/config": "host = old.example.com", "quill-chart/databaseUrlSecret": "postgres://old",
		// What is the cell's stays, whatever the snapshot says.
		backupSecret + "/RESTIC_PASSWORD": "old-restic",
	}
	store := client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("quill", "")}
	for _, tc := range []struct {
		name string
		// record is when this cell's record of the backup was made.
		record time.Time
		adopt  bool
		copy   bool
		want   map[string]string
		// since is when a restore brought another installation's keys.
		since  time.Time
		bucket bool
	}{
		{name: "another cell", want: map[string]string{"secret-key/password": "old-key", dbCredentials + "/password": "old-db", bucketSecret + "/bucket": "app-quill-aaaaaa",
			"quill-chart/jwtSecret": "old-chart", "quill-chart/config": "host = new.example.com", "quill-chart/databaseUrlSecret": "postgres://new", "store/OUTSIDE_KEY": "old-entered"}, bucket: true},
		{name: "a kept backup of another cell", record: created.Add(time.Hour), adopt: true, want: map[string]string{"secret-key/password": "old-key", "store/OUTSIDE_KEY": "old-entered"}, bucket: true},
		{name: "an earlier installation", record: created.Add(-time.Hour), want: map[string]string{"secret-key/password": "old-key", "store/OUTSIDE_KEY": "old-entered"}, bucket: true},
		{name: "the same installation", record: created.Add(time.Hour), want: map[string]string{"secret-key/password": "old-key", "quill-chart/jwtSecret": "new-chart",
			bucketSecret + "/bucket": "app-quill-aaaaaa", "store/OUTSIDE_KEY": "new-entered"}, bucket: true},
		{name: "undoing a restore from another cell", record: created.Add(time.Hour), since: created.Add(2 * time.Hour),
			want: map[string]string{"secret-key/password": "old-key", "quill-chart/jwtSecret": "old-chart", "store/OUTSIDE_KEY": "old-entered"}, bucket: true},
		{name: "after a restore from another cell", record: created.Add(3 * time.Hour), since: created.Add(2 * time.Hour),
			want: map[string]string{"quill-chart/jwtSecret": "new-chart", "store/OUTSIDE_KEY": "new-entered"}, bucket: true},
		{name: "a copy", copy: true, want: map[string]string{"secret-key/password": "old-key", dbCredentials + "/password": "old-db", "quill-chart/jwtSecret": "old-chart",
			bucketSecret + "/bucket": "app-quill-bbbbbb", "store/OUTSIDE_KEY": "old-entered"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill-uid", CreationTimestamp: metav1.NewTime(created)}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Bucket: true}}}
			if tc.copy {
				app.Spec.CopyOf = &cellv1.CopyOf{App: "ink", Backup: "ink-1"}
			}
			if !tc.since.IsZero() {
				app.Annotations = map[string]string{cellv1.AnnotationKeysSince: tc.since.Format(time.RFC3339)}
			}
			rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "restore-quill", UID: "rs-uid", Finalizers: []string{restoreFinalizer}},
				Spec: cellv1.RestoreSpec{App: "quill"},
				Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: stepKeys, AppUID: "quill-uid",
					Resolved: &cellv1.ResolvedBackup{Backup: "quill-1", VolumesSnapshot: "s1", ClaimsRecorded: true, Keys: true}}}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "keys-0", Labels: map[string]string{"batch.kubernetes.io/controller-uid": ""}}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}
			c := fakeClient(k8s.Scheme(), app, rs, pod, longhornCell(),
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: bucketBlock}, Data: map[string][]byte{"adminToken": []byte("t")}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: store.Namespace, Name: store.Name}, Data: map[string][]byte{"OUTSIDE_KEY": []byte("new-entered")}},
				appSecret("secret-key", false, map[string]string{"password": "new-key"}), appSecret(dbCredentials, false, map[string]string{"username": "quill", "password": "new-db"}),
				appSecret(bucketSecret, false, map[string]string{"bucket": "app-quill-bbbbbb", "accessKeyId": "GKnew", "secretAccessKey": hex, "endpoint": "new"}),
				appSecret("quill-chart", true, map[string]string{"jwtSecret": "new-chart", "config": "host = new.example.com", "databaseUrlSecret": "postgres://new"}))
			withTarget(t, c, app)
			if !tc.record.IsZero() {
				b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", CreationTimestamp: metav1.NewTime(tc.record)}, Spec: cellv1.BackupSpec{App: "quill"},
					Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, VolumesSnapshot: "s1", Keys: true}}
				if tc.adopt {
					b.Labels = map[string]string{labelAdopted: "true"}
				}
				if err := c.Create(ctx, b); err != nil {
					t.Fatal(err)
				}
			}
			buckets := &fakeBuckets{buckets: map[string]string{}}
			// What the operator asked to make on the way: the job, as applied.
			var jobs []batchv1.Job
			r := &RestoreReconciler{Client: c, Buckets: buckets, Run: func(_ context.Context, ns, pod, container string, command []string, limit int64) ([]byte, error) {
				if ns != "app-quill" || pod != "keys-0" || container != "restic" || !strings.Contains(command[2], "$SNAPSHOT:/data/.cell/keys") || limit != keysMax {
					t.Errorf("ran %s/%s/%s %v %d", ns, pod, container, command, limit)
				}
				var list batchv1.JobList
				if err := c.List(ctx, &list); err != nil {
					t.Fatal(err)
				}
				jobs = append(jobs, list.Items...)
				return archive(t, backedUp), nil
			}}
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(rs)}); err != nil {
				t.Fatal(err)
			}
			if err := c.Get(ctx, client.ObjectKeyFromObject(rs), rs); err != nil || rs.Status.Step != stepVolumes {
				t.Fatalf("restore at %q: %q %v", rs.Status.Step, rs.Status.Message, err)
			}
			for name, want := range tc.want {
				dir, key, _ := strings.Cut(name, "/")
				at := client.ObjectKey{Namespace: "app-quill", Name: dir}
				if dir == "store" {
					at = store
				}
				var s corev1.Secret
				if err := c.Get(ctx, at, &s); err != nil || string(s.Data[key]) != want {
					t.Errorf("%s: %q, want %q (%v)", name, s.Data[key], want, err)
				}
				if _, ok := s.Data["OPTIONAL"]; ok {
					t.Error("an optional credential nobody entered is in the store")
				}
			}
			// The old bucket with a new key: the storage refuses one it once
			// deleted.
			var s corev1.Secret
			if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: bucketSecret}, &s); err != nil {
				t.Fatal(err)
			}
			if id := buckets.buckets["app-quill-aaaaaa"]; (id != "") != tc.bucket || id == "GKold" || tc.bucket && string(s.Data["accessKeyId"]) != id {
				t.Errorf("buckets %v, the app's key %s", buckets.buckets, s.Data["accessKeyId"])
			}
			if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: "secret-gone"}, &s); err == nil {
				t.Error("a key the app no longer has came back")
			}
			if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: backupSecret}, &s); err != nil || string(s.Data["RESTIC_PASSWORD"]) == "old-restic" {
				t.Errorf("the cell's own key: %v", err)
			}
			// The next step ends the pod, and nothing but the Secrets has a
			// value.
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(rs)}); err != nil {
				t.Fatal(err)
			}
			var left batchv1.JobList
			if err := c.List(ctx, &left); err != nil || len(jobs) != 1 || slices.ContainsFunc(left.Items, func(j batchv1.Job) bool { return j.Name == jobs[0].Name }) {
				t.Errorf("%d jobs left of %d, %v", len(left.Items), len(jobs), err)
			}
			seen, err := json.Marshal([]any{rs, jobs})
			if err != nil {
				t.Fatal(err)
			}
			for name, v := range backedUp {
				if v != "" && bytes.Contains(seen, []byte(v)) {
					t.Errorf("the value of %s is in the restore or its job", name)
				}
			}
		})
	}
}

// A backup made without the app's keys restores only where they still are:
// elsewhere the app would start and not open its data, so the restore says
// so before it touches the app (E-501).
func TestRestoreWithoutKeys(t *testing.T) {
	ctx := context.Background()
	for same, want := range map[bool]string{true: stepStop, false: stepLookup} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill-uid", CreationTimestamp: metav1.NewTime(time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))}}
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", CreationTimestamp: metav1.NewTime(app.CreationTimestamp.Add(time.Hour))}, Spec: cellv1.BackupSpec{App: "quill"},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, VolumesSnapshot: "s1", ClaimsRecorded: true}}
		if !same {
			b.CreationTimestamp = metav1.NewTime(app.CreationTimestamp.Add(-time.Hour))
		}
		rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "restore-quill", Finalizers: []string{restoreFinalizer}}, Spec: cellv1.RestoreSpec{App: "quill", Backup: "quill-1"},
			Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: stepLookup, AppUID: "quill-uid",
				Resolved: &cellv1.ResolvedBackup{Backup: "quill-1", VolumesSnapshot: "s1", ClaimsRecorded: true}}}
		c := fakeClient(k8s.Scheme(), app, b, rs, longhornCell())
		withTarget(t, c, app)
		r := &RestoreReconciler{Client: c}
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(rs)}); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(rs), rs); err != nil {
			t.Fatal(err)
		}
		if rs.Status.Step != want || !same && (rs.Status.Phase != cellv1.RunFailed || !strings.Contains(rs.Status.Message, "holds no keys of the app")) {
			t.Errorf("same installation %v: %s at %q, %q", same, rs.Status.Phase, rs.Status.Step, rs.Status.Message)
		}
	}
}

// More than the platform reads is an error, not half the keys.
func TestReadKeysLimit(t *testing.T) {
	if keys, err := readKeys(make([]byte, keysMax)); err == nil {
		t.Errorf("read %d Secrets of an archive cut off", len(keys))
	}
}

// A move reads the app's keys from its part of the export as files,
// keys/<Secret>/<key>, and only those (E-521).
func TestReadExportKeys(t *testing.T) {
	files := map[string]string{
		"apps/quill/keys/cell-db/password":      "old-password",
		"apps/quill/keys/secret-seal/password":  "",
		"apps/quill/keys/stray":                 "not a key of a Secret",
		"apps/quill/files/quill-data/notes.txt": "data",
		"apps/quillx/keys/cell-db/password":     "another app's",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if bucket != "ex-1" {
			http.NotFound(w, r)
			return
		}
		if key != "" {
			v, ok := files[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = io.WriteString(w, v)
			return
		}
		var b strings.Builder
		for _, k := range slices.Sorted(maps.Keys(files)) {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				fmt.Fprintf(&b, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", k, len(files[k]))
			}
		}
		_, _ = fmt.Fprintf(w, "<ListBucketResult>%s</ListBucketResult>", b.String())
	}))
	defer srv.Close()
	st := &s3.Client{URL: srv.URL, Region: "us-east-1", KeyID: "k", Secret: "s", HTTP: srv.Client()}
	keys, why, err := readExportKeys(context.Background(), st, "ex-1", "quill")
	if err != nil || why != "" {
		t.Fatal(why, err)
	}
	want := map[string]map[string][]byte{"cell-db": {"password": []byte("old-password")}, "secret-seal": {"password": {}}}
	if len(keys) != 2 || string(keys["cell-db"]["password"]) != "old-password" || keys["secret-seal"] == nil || len(keys["secret-seal"]["password"]) != 0 {
		t.Errorf("keys %q, want %q", keys, want)
	}
}

// Object storage that refuses the bucket fails the restore with the cause
// in time, and before the app's other keys changed (E-501).
func TestRestoreKeysFail(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill-uid"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Bucket: true}}}
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "restore-quill", UID: "rs-uid", Finalizers: []string{restoreFinalizer}}, Spec: cellv1.RestoreSpec{App: "quill"},
		Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: stepKeys, AppUID: "quill-uid",
			Resolved: &cellv1.ResolvedBackup{Backup: "quill-1", VolumesSnapshot: "s1", ClaimsRecorded: true, Keys: true}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "keys-0", Labels: map[string]string{"batch.kubernetes.io/controller-uid": ""}}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	// Without its admin token the fake storage refuses every call.
	c := fakeClient(k8s.Scheme(), app, rs, pod, longhornCell(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: bucketBlock}},
		appSecret("secret-key", false, map[string]string{"password": "new-key"}), appSecret(bucketSecret, false, map[string]string{"bucket": "app-quill-bbbbbb"}))
	withTarget(t, c, app)
	r := &RestoreReconciler{Client: c, Buckets: &fakeBuckets{buckets: map[string]string{}}, Run: func(context.Context, string, string, string, []string, int64) ([]byte, error) {
		return archive(t, map[string]string{"secret-key/password": "old-key", bucketSecret + "/bucket": "app-quill-aaaaaa"}), nil
	}}
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(rs)}
	if _, err := r.Reconcile(ctx, req); err == nil {
		t.Fatal("the refused bucket is no error")
	}
	var list batchv1.JobList
	if err := c.List(ctx, &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("%d jobs, %v", len(list.Items), err)
	}
	job := &list.Items[0]
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Message: "deadline"}}
	if err := c.Status().Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: "secret-key"}, &s); err != nil || string(s.Data["password"]) != "new-key" {
		t.Errorf("the app's key changed: %q %v", s.Data["password"], err)
	}
	if err := c.Get(ctx, req.NamespacedName, rs); err != nil || rs.Status.Phase != cellv1.RunFailed || !strings.Contains(rs.Status.Message, "bad call") {
		t.Errorf("restore %s: %q %v", rs.Status.Phase, rs.Status.Message, err)
	}
}

// Keys that are missing at the backup target end the restore within
// minutes, so that the restore test says it and the next backup mends them
// (E-1064). What may pass is tried again.
func TestRestoreKeysDamaged(t *testing.T) {
	now := time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC)
	gone := "Fatal: cannot dump file: ReadFull(<data/3f2a>): open 3f2a: no such file or directory"
	// restic says why on its other output, which the archive must not hold.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "restic"), []byte("#!/bin/sh\nprintf 'half an archive\\0'; echo 'a warning' >&2; echo '"+gone+"' >&2; exit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := osexec.Command("sh", "-c", strings.ReplaceAll(keysDump, "/tmp/", dir+"/"))
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "SNAPSHOT=s1"}
	said, err := cmd.Output()
	if code := cmd.ProcessState.ExitCode(); err == nil || code != 1 || !strings.HasPrefix(string(said), "half an archive") {
		t.Fatalf("the dump ended with %d: %q %v", code, said, err)
	}
	for name, c := range map[string]struct {
		code  int
		after time.Duration
		ends  bool
	}{
		"just began":       {1, time.Minute, false},
		"still after that": {1, 5 * time.Minute, true},
		"another key":      {12, 5 * time.Minute, false},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill-uid"}}
		rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "restore-quill", UID: "rs-uid", Finalizers: []string{restoreFinalizer}}, Spec: cellv1.RestoreSpec{App: "quill"},
			Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: stepKeys, AppUID: "quill-uid",
				Resolved: &cellv1.ResolvedBackup{Backup: "quill-1", VolumesSnapshot: "s1", ClaimsRecorded: true, Keys: true}}}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-quill", Name: "keys-0", Labels: map[string]string{"batch.kubernetes.io/controller-uid": ""}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, StartTime: ptr(metav1.NewTime(now.Add(-c.after)))}}
		cl := fakeClient(k8s.Scheme(), app, rs, pod, longhornCell())
		withTarget(t, cl, app)
		r := &RestoreReconciler{Client: cl, Now: func() time.Time { return now }, Run: func(context.Context, string, string, string, []string, int64) ([]byte, error) {
			return said, exec.CodeExitError{Err: errors.New("command terminated with exit code"), Code: c.code}
		}}
		_, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(rs)})
		if (err == nil) != c.ends {
			t.Errorf("%s: %v", name, err)
		}
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(rs), rs); err != nil {
			t.Fatal(err)
		}
		if ended := rs.Status.Phase == cellv1.RunFailed; ended != c.ends || rs.Status.Blocked || !strings.HasSuffix(rs.Status.Message, gone) {
			t.Errorf("%s: %s, blocked %v: %q", name, rs.Status.Phase, rs.Status.Blocked, rs.Status.Message)
		}
		if mends := cell.FilesNotBack(&cellv1.RestoreTest{Message: cell.DataNotBack + rs.Status.Message}); mends != c.ends {
			t.Errorf("%s: the next backup mends: %v", name, mends)
		}
	}
}
