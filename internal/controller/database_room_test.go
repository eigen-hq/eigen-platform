package controller

import (
	"context"
	"strings"
	"testing"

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

// stoppedFull says that db stopped because its volume ran full.
func stoppedFull(db *unstructured.Unstructured) *unstructured.Unstructured {
	db.Object["status"].(map[string]any)["phase"] = "Not enough disk space"
	return db
}

// roomy is a volume of a database, mounted with the size it asks for.
func roomy(ns, name, cluster, size string) *corev1.PersistentVolumeClaim {
	p := sized(claim(ns, name, "pv-"+ns, map[string]string{"cnpg.io/cluster": cluster}), size)
	p.Status.Capacity = p.Spec.Resources.Requests
	return p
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
	if why, raw := cell.PlainCause("database: " + waits()); why != "its database ran out of room and stopped; it gets more and starts again by itself" || raw != "" {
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
