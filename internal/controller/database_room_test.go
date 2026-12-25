package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// postgresAt is the cluster of a database as CloudNativePG tells it, which
// archives to archive when that is not empty, with one instance <name>-1.
func postgresAt(ns, name, size, archive string) *unstructured.Unstructured {
	spec := map[string]any{"storage": map[string]any{"size": size}}
	if archive != "" {
		spec["plugins"] = []any{archiverPlugin(archive)}
	}
	u := &unstructured.Unstructured{Object: map[string]any{"spec": spec, "status": map[string]any{
		"phase": "Cluster in healthy state", "currentPrimary": name + "-1", "instanceNames": []any{name + "-1"}}}}
	u.SetGroupVersionKind(gvkCluster)
	u.SetNamespace(ns)
	u.SetName(name)
	return u
}

// stalled says that nothing of db reached the target since.
func stalled(db *unstructured.Unstructured, since time.Time) *unstructured.Unstructured {
	db.Object["status"].(map[string]any)["conditions"] = []any{map[string]any{"type": "ContinuousArchiving", "status": "False",
		"lastTransitionTime": since.UTC().Format(time.RFC3339)}}
	return db
}

// stoppedFull says that db stopped because its volume ran full.
func stoppedFull(db *unstructured.Unstructured) *unstructured.Unstructured {
	db.Object["status"].(map[string]any)["phase"] = "Not enough disk space"
	return db
}

func pausedDatabase(ns string, at time.Time) *unstructured.Unstructured {
	db := postgresAt(ns, dbCluster, "1Gi", "")
	db.SetAnnotations(map[string]string{cell.ArchivePaused: at.UTC().Format(time.RFC3339)})
	return db
}

// roomy is a volume of a database, mounted with the size it asks for.
func roomy(ns, name, cluster, size string) *corev1.PersistentVolumeClaim {
	p := sized(claim(ns, name, "pv-"+ns, map[string]string{"cnpg.io/cluster": cluster}), size)
	p.Status.Capacity = p.Spec.Resources.Requests
	return p
}

// A target that takes nothing fills every database with what it keeps for
// it. For an hour it gets more room; after that its archive pauses, and it
// lets go of what it kept (E-1050).
func TestDatabasePausesItsArchive(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	const archive = "crypt-20261201t030000"
	for name, c := range map[string]struct {
		since       time.Duration // the target took nothing for so long
		full        float64       // -1: the kubelet reports no volume
		stopped     bool
		pause, grow bool
	}{
		"the target restarts":           {since: 59 * time.Minute, full: 0.9, grow: true},
		"the target is away":            {since: 61 * time.Minute, full: 0.9, pause: true},
		"away, and there is room":       {since: 50 * time.Hour, full: 0.8},
		"the target takes everything":   {full: 0.9, grow: true},
		"stopped by its own data":       {full: -1, stopped: true, grow: true},
		"stopped by what it had kept":   {since: 50 * time.Hour, full: -1, stopped: true, pause: true, grow: true},
		"stopped, its archiver runs":    {since: 50 * time.Hour, full: 0.99, stopped: true, pause: true, grow: true},
		"stopped, its room has arrived": {full: 0.5, stopped: true},
	} {
		t.Run(name, func(t *testing.T) {
			app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres", Size: resource.MustParse("1Gi")}}}}
			objs := []client.Object{longhornCell(), app, longhornNode("m1", 1000*giB, 900*giB, 20*giB),
				roomy("app-wiki", "db-1", dbCluster, "1Gi"), roomy(cell.SystemNamespace, "cell-db-1", "cell-db", "2Gi")}
			dbs := []*unstructured.Unstructured{postgresAt("app-wiki", dbCluster, "1Gi", archive), postgresAt(cell.SystemNamespace, "cell-db", "2Gi", archive)}
			vols := map[string][2]float64{}
			for i, db := range dbs {
				if c.since > 0 {
					stalled(db, now.Add(-c.since))
				}
				if c.stopped {
					stoppedFull(db)
				}
				if c.full >= 0 {
					vols[db.GetNamespace()+"/"+db.GetName()+"-1"] = [2]float64{float64(i+1) * 0.95, c.full}
				}
				objs = append(objs, db)
			}
			cl := fakeClient(healthScheme(), objs...)
			k := &RoomKeeper{Client: cl, Reader: cl, Metrics: filled(vols)}
			look := func(now time.Time, pause, grow bool) {
				t.Helper()
				if err := k.Pass(ctx, now); err != nil {
					t.Fatal(err)
				}
				for _, db := range dbs {
					if err := cl.Get(ctx, client.ObjectKeyFromObject(db), db); err != nil {
						t.Fatal(err)
					}
					if (serverName(db) == "") != pause || cell.PausedAt(db).IsZero() == pause {
						t.Errorf("%s: archive %q, annotations %v", db.GetName(), serverName(db), db.GetAnnotations())
					}
				}
				var changes cellv1.ChangeRequestList
				if err := cl.List(ctx, &changes); err != nil {
					t.Fatal(err)
				}
				size, _, _ := unstructured.NestedString(dbs[1].Object, "spec", "storage", "size")
				if (len(changes.Items) == 1) != grow || (size == "3Gi") != grow {
					t.Errorf("%d changes, cell-db asks for %s", len(changes.Items), size)
				}
			}
			look(now, c.pause, c.grow)
			if c.pause && !c.grow {
				if at := cell.PausedAt(dbs[0]); !at.Equal(now) {
					t.Errorf("paused at %s", at)
				}
				// The figures are from before the pause for a while. What is
				// full after it is full of the app's own data.
				look(now.Add(10*time.Minute), true, false)
				look(now.Add(20*time.Minute), true, true)
			}
		})
	}
}

// A database that stopped full waits for room before CloudNativePG looks at
// the size it asks for, so the operator grows its volumes itself (E-1050).
func TestStoppedDatabaseGetsItsRoom(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres", Size: resource.MustParse("2Gi")}}}}
	db, own := postgresAt("app-wiki", dbCluster, "1Gi", ""), stoppedFull(postgresAt(cell.SystemNamespace, "cell-db", "3Gi", ""))
	own.Object["status"].(map[string]any)["instanceNames"] = []any{"cell-db-1", "cell-db-2", "cell-db-3"} // the last is not there yet
	c := platformDBFixture(t, []string{"m1"}, nil, false, longhornNode("m1", 1000*giB, 900*giB, 20*giB), db, own, roomy("app-wiki", "db-1", dbCluster, "1Gi"),
		roomy(cell.SystemNamespace, "cell-db-1", "cell-db", "2Gi"), roomy(cell.SystemNamespace, "cell-db-2", "cell-db", "2Gi"))
	r, p := &AppReconciler{Client: c}, &PlatformDB{Client: c}
	asks := func(ns, name, want string) {
		t.Helper()
		var claim corev1.PersistentVolumeClaim
		if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &claim); err != nil || claim.Spec.Resources.Requests.Storage().String() != want {
			t.Errorf("%s asks for %s, want %s (%v)", name, claim.Spec.Resources.Requests.Storage(), want, err)
		}
	}
	waits := func() string {
		t.Helper()
		ready, msg, err := r.ensureDatabase(ctx, app, nil)
		if err != nil || ready {
			t.Fatalf("ready %v, %v", ready, err)
		}
		return msg
	}
	// While it runs, CloudNativePG grows them.
	waits()
	asks("app-wiki", "db-1", "1Gi")
	if err := c.Get(ctx, client.ObjectKeyFromObject(db), db); err != nil {
		t.Fatal(err)
	}
	if err := c.Update(ctx, stoppedFull(db)); err != nil {
		t.Fatal(err)
	}
	if why, raw := cell.PlainCause("database: " + waits()); why != "its database is full: it ran out of room and stopped; it gets more and starts again by itself" || raw != "" {
		t.Errorf("it says %q, %q", why, raw)
	}
	asks("app-wiki", "db-1", "2Gi")
	// Without room on the disks it says that, and what helps.
	n := longhornNode("m1", 1000*giB, 250*giB, 20*giB)
	if err := c.Delete(ctx, n.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, n); err != nil {
		t.Fatal(err)
	}
	if msg := waits(); !strings.Contains(msg, "disks have none left") {
		t.Errorf("on full disks it says %q", msg)
	}
	app.Spec.CopyOf = &cellv1.CopyOf{App: "docs"}
	if msg := waits(); !strings.Contains(msg, "because it is a copy; give its database more room") {
		t.Errorf("a copy says %q", msg)
	}

	if err := p.step(ctx); err != nil {
		t.Fatal(err)
	}
	asks(cell.SystemNamespace, "cell-db-1", "3Gi")
	asks(cell.SystemNamespace, "cell-db-2", "3Gi")
}

// A database whose archive paused starts a new one once the target passed a
// check after that, and only then (E-1050).
func TestPausedArchiveResumes(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	paused := now.Add(-2 * time.Hour)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	own := pausedDatabase(cell.SystemNamespace, paused)
	own.SetName("cell-db")
	c := platformDBFixture(t, []string{"m1"}, nil, true, pausedDatabase("app-wiki", paused), own)
	clock := func() time.Time { return now }
	r := &AppReconciler{Client: c, Now: clock}
	p := &PlatformDB{Client: c, Now: clock, Archives: func(context.Context, *backupTarget, platformDatabase) ([]string, error) { return nil, nil }}
	target, err := loadTarget(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	status := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus}}
	if err := c.Create(ctx, status); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name    string
		check   *cell.BackupCheck
		resumes bool
	}{
		{"no check yet", nil, false},
		{"the target passed before it paused", &cell.BackupCheck{State: cell.CheckPassed, Target: "nas", At: paused.Add(-time.Minute)}, false},
		{"the target failed since", &cell.BackupCheck{State: cell.CheckFailed, Target: "nas", At: now}, false},
		{"another target passed since", &cell.BackupCheck{State: cell.CheckPassed, Target: "s3", At: now}, false},
		{"the target passed since", &cell.BackupCheck{State: cell.CheckPassed, Target: "nas", At: now}, true},
	} {
		raw, err := json.Marshal(cell.BackupTarget{Configured: true, Where: "nas", Recheck: step.check})
		if err != nil {
			t.Fatal(err)
		}
		status.Data = map[string]string{cell.BackupTargetStatusKey: string(raw)}
		if err := c.Update(ctx, status); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.ensureDatabase(ctx, app, target); err != nil {
			t.Fatal(err)
		}
		if err := p.step(ctx); err != nil {
			t.Fatal(err)
		}
		for ns, name := range map[string]string{"app-wiki": dbCluster, cell.SystemNamespace: "cell-db"} {
			db := &unstructured.Unstructured{}
			db.SetGroupVersionKind(gvkCluster)
			if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, db); err != nil {
				t.Fatal(err)
			}
			if got := serverName(db); (got == "crypt-20261225t090000") != step.resumes || (got == "") == step.resumes || cell.PausedAt(db).IsZero() != step.resumes {
				t.Errorf("%s: %s archives to %q, annotations %v", step.name, name, got, db.GetAnnotations())
			}
		}
	}
}
