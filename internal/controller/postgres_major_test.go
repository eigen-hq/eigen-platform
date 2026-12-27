package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const (
	app18, app20           = "r.example/postgresql:18.7-standard-trixie@sha256:a18", "r.example/postgresql:20.1-standard-trixie@sha256:a20"
	platform18, platform20 = "r.example/postgresql:18.7-minimal-trixie@sha256:b18", "r.example/postgresql:20.1-minimal-trixie@sha256:b20"
	vector18, vector20     = "r.example/pgvector:1.0.0-18-trixie@sha256:c18", "r.example/pgvector:1.0.2-20-trixie@sha256:c20"
)

// release20 is a release two major versions after today's.
func release20(t *testing.T) {
	t.Helper()
	PostgresImage, PlatformPostgresImage, VectorImage = app20, platform20, vector20
	PostgresBefore = []string{app18, platform18, vector18, "r.example/postgresql:19.4-standard-trixie", "r.example/postgresql:19.4-minimal-trixie", "r.example/pgvector:1.0.1-19-trixie"}
	t.Cleanup(func() { PostgresImage, PlatformPostgresImage, VectorImage, PostgresBefore = "", "", "", nil })
}

func TestMajorOfImages(t *testing.T) {
	release20(t)
	for image, want := range map[string]int{app18: 18, vector20: 20, "registry.example/pg:18@sha256:abc": 18, "ghcr.io:5000/x/postgresql:19.0-minimal-trixie": 19, "x/y@sha256:abc": 0, "": 0} {
		if got := majorOf(image); got != want {
			t.Errorf("%s: %d", image, got)
		}
	}
	for _, c := range []struct {
		image string
		major int
		want  string
	}{{app20, 18, app18}, {platform20, 18, platform18}, {vector20, 18, vector18}, {app20, 20, app20}, {app20, 17, ""}, {app20, 21, ""}} {
		if got := imageOfMajor(c.image, c.major); got != c.want {
			t.Errorf("%s at %d: %q", c.image, c.major, got)
		}
	}
	at := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	for image, want := range map[string]string{app18: "crypt-20270102t030405", app20: "crypt-20270102t030405-pg20", "": "crypt-20270102t030405"} {
		name := newServerName(at, image)
		if name != want || !archiveName.MatchString(name) || baseBackupInfo.FindStringSubmatch(name + "/base/20270102T030405/backup.info")[1] != name {
			t.Errorf("%s: archive %s", image, name)
		}
	}
	for archive, says := range map[string]string{"crypt-20270102t030405-pg17": "knows no version older than 18", "crypt-20270102t030405-pg21": "Update the cell to the newest release"} {
		if _, err := imageForArchive(app20, archive); err == nil || !strings.Contains(err.Error(), says) || !strings.Contains(err.Error(), "Nothing was changed") {
			t.Errorf("%s: %v", archive, err)
		}
	}
}

// pgCluster is a database that runs on image, its files of major version
// files.
func pgCluster(ns, name, image string, files int64, archive string) (*unstructured.Unstructured, *corev1.Pod) {
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
		"metadata": map[string]any{"name": name, "namespace": ns},
		"spec": map[string]any{"instances": int64(1), "imageName": image, "storage": map[string]any{"size": "2Gi"},
			"plugins": []any{storePlugin("s", archive)}},
		"status": map[string]any{"readyInstances": int64(1), "currentPrimary": name + "-1",
			"pgDataImageInfo": map[string]any{"image": image, "majorVersion": files},
			"conditions":      []any{map[string]any{"type": "Ready", "status": "True"}, map[string]any{"type": "ContinuousArchiving", "status": "True"}}},
	}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-1", Labels: map[string]string{"cnpg.io/cluster": name, "cnpg.io/podRole": "instance"}},
		Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}}}
	return u, pod
}

// A database of an earlier major version, kept or brought back, moves on over
// two of them once it runs, and every way that does not work leaves it as it
// is (E-1431).
func TestMoveMajor(t *testing.T) {
	release20(t)
	now := time.Date(2027, 6, 1, 10, 0, 0, 0, time.UTC)
	const archive = "crypt-20261201t000000"
	backup := func(phase string, age time.Duration) *unstructured.Unstructured {
		b := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"cluster": map[string]any{"name": "db"}}, "status": map[string]any{"phase": phase}}}
		b.SetGroupVersionKind(gvkCNPGBackup)
		b.SetNamespace("app-x")
		b.SetName("b")
		b.SetCreationTimestamp(metav1.NewTime(now.Add(-age)))
		return b
	}
	job := func(st batchv1.JobStatus) *batchv1.Job {
		return &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: "app-x", Name: "db-1-major-upgrade", Labels: map[string]string{"cnpg.io/cluster": "db", "cnpg.io/jobRole": majorUpgradeRole}}, Status: st}
	}
	failed := batchv1.JobStatus{Failed: 1, Conditions: []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}}
	condition := func(typ, status string) func(*unstructured.Unstructured) {
		return func(u *unstructured.Unstructured) {
			for _, c := range u.Object["status"].(map[string]any)["conditions"].([]any) {
				if c := c.(map[string]any); c["type"] == typ {
					c["status"] = status
				}
			}
		}
	}
	note := func(k, v string) func(*unstructured.Unstructured) {
		return func(u *unstructured.Unstructured) { u.SetAnnotations(map[string]string{k: v}) }
	}
	// The move began: CloudNativePG has the new image, the files are of 18.
	under := func(since time.Duration) func(*unstructured.Unstructured) {
		return func(u *unstructured.Unstructured) {
			note(cell.VersionMoving, now.Add(-since).Format(time.RFC3339))(u)
			_ = unstructured.SetNestedField(u.Object, app20, "spec", "imageName")
		}
	}
	for name, c := range map[string]struct {
		image   string
		files   int64
		with    []func(*unstructured.Unstructured)
		objs    []client.Object
		noPod   bool
		up      time.Duration // since when its pod runs, 0: long
		want    string
		fresh   bool
		arrived bool
		held    string // the reason, "-" when dropped
	}{
		"it runs":                              {image: app18, files: 18, want: app20, fresh: true, held: "-"},
		"it does not run yet":                  {image: app18, files: 18, with: []func(*unstructured.Unstructured){condition("Ready", "False")}, noPod: true, want: app18},
		"its copy is on a machine that is off": {image: app18, files: 18, with: []func(*unstructured.Unstructured){condition("Ready", "False")}, want: app18, held: cell.HeldStandby},
		"it went back and is not up yet":       {image: app18, files: 18, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion(app20, now.Add(-time.Minute), cell.HeldBack)), condition("Ready", "False")}, noPod: true, want: app18},
		"it went back and runs":                {image: app18, files: 18, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion(app20, now.Add(-time.Minute), cell.HeldBack))}, want: app18, arrived: true, held: cell.HeldFailed},
		"it went back and does not come up":    {image: app18, files: 18, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion(app20, now.Add(-time.Hour), cell.HeldBack)), condition("Ready", "False")}, noPod: true, want: app20, fresh: true, held: "-"},
		"its pod is gone since":                {image: app18, files: 18, noPod: true, want: app18},
		"nobody knows its files":               {image: app18, want: app18},
		"a backup runs":                        {image: app18, files: 18, objs: []client.Object{backup("running", time.Minute)}, want: app18},
		"a backup ended":                       {image: app18, files: 18, objs: []client.Object{backup("completed", time.Minute)}, want: app20, fresh: true, held: "-"},
		"the target takes nothing":             {image: app18, files: 18, with: []func(*unstructured.Unstructured){condition("ContinuousArchiving", "False")}, want: app18, held: cell.HeldArchive},
		// Held back, the installer took it for as good as it gets, and the cell it called ready lost its sign-in.
		"it has just come back":              {image: app18, files: 18, with: []func(*unstructured.Unstructured){condition("ContinuousArchiving", "False")}, up: time.Minute, want: app18},
		"it is about to come back":           {image: app18, files: 18, with: []func(*unstructured.Unstructured){condition("ContinuousArchiving", "False")}, noPod: true, want: app18},
		"the target took nothing since then": {image: app18, files: 18, with: []func(*unstructured.Unstructured){condition("ContinuousArchiving", "False")}, up: 15 * time.Minute, want: app18, held: cell.HeldArchive},
		"it is ahead of the release":         {image: "r.example/postgresql:21.0-standard-trixie", files: 21, want: "r.example/postgresql:21.0-standard-trixie", held: cell.HeldNewer},
		"a minor version":                    {image: "r.example/postgresql:20.0-standard-trixie", files: 20, want: app20},
		"the move runs":                      {image: app18, files: 18, with: []func(*unstructured.Unstructured){under(3 * time.Hour)}, objs: []client.Object{job(batchv1.JobStatus{Active: 1, Ready: ptr(int32(1))})}, want: app20},
		"the move starts":                    {image: app18, files: 18, with: []func(*unstructured.Unstructured){under(time.Minute)}, want: app20},
		"the move does not start":            {image: app18, files: 18, with: []func(*unstructured.Unstructured){under(time.Hour)}, objs: []client.Object{job(batchv1.JobStatus{Active: 1})}, want: app18, fresh: true, held: cell.HeldBack},
		"the move failed":                    {image: app18, files: 18, with: []func(*unstructured.Unstructured){under(time.Minute)}, objs: []client.Object{job(failed)}, want: app18, fresh: true, held: cell.HeldBack},
		"it failed yesterday":                {image: app18, files: 18, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion(app20, now.Add(-24*time.Hour), cell.HeldFailed))}, want: app18},
		"it failed long ago":                 {image: app18, files: 18, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion(app20, now.Add(-8*24*time.Hour), cell.HeldFailed))}, want: app20, fresh: true, held: "-"},
		"it failed in the release before":    {image: app18, files: 18, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion("other", now, cell.HeldFailed))}, want: app20, fresh: true, held: "-"},
		"the move is done":                   {image: app20, files: 20, with: []func(*unstructured.Unstructured){note(cell.VersionMoving, "2027-06-01T09:58:00Z")}, want: app20, arrived: true},
		"the move is done, not yet up":       {image: app20, files: 20, with: []func(*unstructured.Unstructured){note(cell.VersionMoving, "2027-06-01T09:58:00Z"), condition("Ready", "False")}, want: app20},
		"held back once, now on the image":   {image: app20, files: 20, with: []func(*unstructured.Unstructured){note(cell.VersionHeld, cell.HoldVersion(app20, now, cell.HeldArchive))}, want: app20, held: "-"},
	} {
		u, pod := pgCluster("app-x", "db", c.image, c.files, archive)
		if c.files == 0 {
			unstructured.RemoveNestedField(u.Object, "status", "pgDataImageInfo")
		}
		for _, w := range c.with {
			w(u)
		}
		if c.up > 0 {
			pod.Status.StartTime = &metav1.Time{Time: now.Add(-c.up)}
		}
		objs := c.objs
		if !c.noPod {
			objs = append(objs, pod)
		}
		m, err := moveMajor(context.Background(), fakeClient(objs...), u, app20, now)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if m.image != c.want || m.fresh != c.fresh || m.arrived != c.arrived {
			t.Errorf("%s: %+v", name, m)
		}
		v, noted := m.notes[cell.VersionHeld]
		held := ""
		if s, _ := v.(string); s != "" {
			held = s[strings.LastIndex(s, " ")+1:]
		} else if noted {
			held = "-"
		}
		if held != c.held {
			t.Errorf("%s: held %q, want %q", name, held, c.held)
		}
	}
}

// The platform's database with its vectors: from an archive two major
// versions back, over the move, to one that failed and went back.
func TestPlatformDBMajor(t *testing.T) {
	ctx := context.Background()
	const from = "crypt-20261201t000000"
	c := platformDBFixture(t, []string{"server"}, nil, true)
	release20(t)
	now := time.Date(2027, 6, 1, 10, 0, 0, 0, time.UTC)
	newest := from
	p := &PlatformDB{Client: c, Now: func() time.Time { return now }, Archives: func(_ context.Context, _ *backupTarget, db platformDatabase) ([]string, error) {
		if db.name != platformDB.name {
			return nil, nil
		}
		return []string{newest}, nil
	}}
	newest = "crypt-20270501t000000-pg21"
	if err := p.step(ctx); err == nil || !strings.Contains(err.Error(), "Update the cell to the newest release") {
		t.Fatalf("an archive nobody here reads: %v", err)
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkCluster)
	if err := c.Get(ctx, system(platformDB.name), u); err == nil {
		t.Fatal("it began empty over data it cannot read")
	}
	newest = from
	is := func(when, image, vector, archive string) {
		t.Helper()
		if err := p.step(ctx); err != nil {
			t.Fatal(err)
		}
		u = platformCell(t, c)
		got, _, _ := unstructured.NestedString(u.Object, "spec", "imageName")
		ext, _, _ := unstructured.NestedSlice(u.Object, "spec", "postgresql", "extensions")
		if got != image || len(ext) != 1 || !hasAll(ext[0], map[string]any{"image": map[string]any{"reference": vector}}) || serverName(u) != archive {
			t.Errorf("%s: %s, %v, archive %s", when, got, ext, serverName(u))
		}
	}
	is("recovered", platform18, vector18, "crypt-20270601t100000")
	is("before it runs", platform18, vector18, "crypt-20270601t100000")
	like, pod := pgCluster(cell.SystemNamespace, platformDB.name, platform18, 18, "")
	u.Object["status"] = like.Object["status"]
	if err := c.Update(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	is("it runs", platform20, vector20, "crypt-20270601t110000-pg20")
	is("while it moves", platform20, vector20, "crypt-20270601t110000-pg20")
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "j", Labels: map[string]string{"cnpg.io/cluster": platformDB.name, "cnpg.io/jobRole": majorUpgradeRole}},
		Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}}}
	if err := c.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	is("the move failed", platform18, vector18, "crypt-20270601t120000")
	is("and stays there", platform18, vector18, "crypt-20270601t120000")
}

// An app's database moves the same way, and gets a backup of its new archive.
func TestAppDatabaseMajor(t *testing.T) {
	ctx := context.Background()
	release20(t)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	from := cellv1.DatabaseBackup{ServerName: "crypt-20261201t000000", BackupID: "b"}
	u := recoveryDatabase(app, from, "crypt-20270601t100000", "uid", nil)
	if image, _, _ := unstructured.NestedString(u.Object, "spec", "imageName"); image != app18 {
		t.Fatalf("recovered with %s", image)
	}
	like, pod := pgCluster("app-x", dbCluster, app18, 18, "")
	u.Object["status"] = like.Object["status"]
	c := fakeClient(u, pod)
	r := &AppReconciler{Client: c, Now: func() time.Time { return time.Date(2027, 6, 1, 11, 0, 0, 0, time.UTC) }}
	target := &backupTarget{}
	reconcile := func() {
		t.Helper()
		if _, _, err := r.ensureDatabase(ctx, app, target); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(u), u); err != nil {
			t.Fatal(err)
		}
	}
	reconcile()
	if image, _, _ := unstructured.NestedString(u.Object, "spec", "imageName"); image != app20 || serverName(u) != "crypt-20270601t110000-pg20" || u.GetAnnotations()[cell.VersionMoving] == "" {
		t.Fatalf("not moving: %s, %s, %v", image, serverName(u), u.GetAnnotations())
	}
	_ = unstructured.SetNestedField(u.Object, int64(20), "status", "pgDataImageInfo", "majorVersion")
	if err := c.Update(ctx, u); err != nil {
		t.Fatal(err)
	}
	reconcile()
	var b cellv1.Backup
	if err := c.Get(ctx, client.ObjectKey{Name: "x-20270601t110000-pg20"}, &b); err != nil || b.Spec.App != "x" {
		t.Errorf("no backup after the move: %v", err)
	}
	if u.GetAnnotations()[cell.VersionMoving] != "" {
		t.Error("the move does not end")
	}
}

// While a database moves nobody asks it for a backup, and one that was asked
// before its archive changed is never recorded under the wrong one.
func TestBackupWhileItMoves(t *testing.T) {
	ctx := context.Background()
	release20(t)
	now := time.Date(2027, 6, 1, 11, 0, 0, 0, time.UTC)
	u, pod := pgCluster("app-x", dbCluster, app20, 18, "crypt-20270601t110000-pg20")
	u.SetUID("u")
	u.SetAnnotations(map[string]string{cell.VersionMoving: now.Format(time.RFC3339)})
	pod.Spec.InitContainers = []corev1.Container{{Name: archiverSidecar}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b", UID: "b"}, Spec: cellv1.BackupSpec{App: "x"}, Status: cellv1.BackupStatus{Phase: cellv1.RunRunning, StartedAt: ptr(metav1.NewTime(now))}}
	c := fakeClient(u, pod, app, b)
	p := &backupPass{BackupReconciler: &BackupReconciler{Client: c, Now: func() time.Time { return now }}, b: b, app: app, ns: "app-x"}
	pg := &unstructured.Unstructured{}
	pg.SetGroupVersionKind(gvkCNPGBackup)
	key := client.ObjectKey{Namespace: "app-x", Name: "b"}
	if res, err := p.copyDatabase(ctx); err != nil || res.RequeueAfter == 0 || c.Get(ctx, key, pg) == nil {
		t.Errorf("asked for a backup while it moves: %v %v", res, err)
	}
	pg.SetNamespace("app-x")
	pg.SetName("b")
	pg.SetAnnotations(map[string]string{annotationCluster: "u", annotationServer: "crypt-20270501t000000"})
	pg.Object["status"] = map[string]any{"phase": "completed", "backupId": "i", "pluginMetadata": map[string]any{"clusterUID": "u"}}
	if err := c.Create(ctx, pg); err != nil {
		t.Fatal(err)
	}
	if _, err := p.databaseCopied(ctx, pg); err != nil || b.Status.Database != nil || c.Get(ctx, key, pg) == nil {
		t.Errorf("recorded %+v, %v", b.Status.Database, err)
	}

	// A cell back on its earlier release: the dump comes from the database's
	// own version, else pg_dump refuses it.
	PostgresImage = app18
	job := &batchv1.Job{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{InitContainers: []corev1.Container{{Image: app18}, {Image: "other"}}}}}}
	if err := dumpWithItsOwn(ctx, c, job, app); err != nil {
		t.Fatal(err)
	}
	if cs := job.Spec.Template.Spec.InitContainers; cs[0].Image != app20 || cs[1].Image != "other" {
		t.Errorf("dumps with %v", cs)
	}
}
