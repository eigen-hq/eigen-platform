package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// filled answers as the metrics store does: each volume, "namespace/claim",
// with its size in GiB and its share in use.
func filled(vols map[string][2]float64) func(context.Context, string) ([]cell.Series, error) {
	return func(context.Context, string) ([]cell.Series, error) {
		var out []cell.Series
		for k, v := range vols {
			ns, claim, _ := strings.Cut(k, "/")
			for name, n := range map[string]float64{"capacity_bytes": v[0] * float64(giB), "available_bytes": v[0] * float64(giB) * (1 - v[1]), "inodes": 1000, "inodes_free": 900} {
				out = append(out, cell.Series{Metric: map[string]string{"__name__": "kubelet_volume_stats_" + name, "node": "m1", "namespace": ns, "persistentvolumeclaim": claim},
					Value: []any{float64(1), fmt.Sprint(n)}})
			}
		}
		return out, nil
	}
}

// What runs full gets more room before it stops: an app by a change of its
// own, the mailboxes and the platform's database in place (E-942).
func TestRoomKeeper(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 3, 10, 0, 0, time.UTC)
	gi := resource.MustParse
	app := func(name string, needs cellv1.Needs) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, UID: "uid-x"}, Spec: cellv1.AppSpec{Version: "1", Needs: needs}}
	}
	data := []cellv1.Volume{{Name: "data", Size: gi("10Gi")}, {Name: "cache", Size: gi("1Gi")}}
	wiki := app("wiki", cellv1.Needs{Volumes: data, Database: &cellv1.Database{Engine: "postgres", Size: gi("1Gi")}})
	wiki.Spec.Title = "Wiki"
	shop := app("shop", cellv1.Needs{Database: &cellv1.Database{Engine: "mariadb"}})
	trial, twin := app("trial", cellv1.Needs{Volumes: data}), app("wiki-copy", cellv1.Needs{Volumes: data})
	trial.Spec.Owner, twin.Spec.CopyOf = "ben", &cellv1.CopyOf{App: "wiki", Backup: "b"}
	db := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"storage": map[string]any{"size": "2Gi"}}}}
	db.SetGroupVersionKind(gvkCluster)
	db.SetNamespace(cell.SystemNamespace)
	db.SetName("cell-db")
	c := fakeClient(healthScheme(), longhornCell(), wiki, shop, trial, twin, db,
		sized(claim(cell.SystemNamespace, "mail-store", "pv-mail", nil), "10Gi"), sized(claim(cell.SystemNamespace, "cell-db-1", "pv-db", map[string]string{"cnpg.io/cluster": "cell-db"}), "2Gi"),
		sized(claim(cell.SystemNamespace, bucketBlock, "pv-s3", nil), "20Gi"), longhornNode("m1", 1000*giB, 900*giB, 20*giB))
	vols := map[string][2]float64{
		"app-wiki/data": {9.7, 0.87}, "app-wiki/cache": {0.95, 0.2}, "app-wiki/db-1": {0.95, 0.9}, "app-shop/" + mysqlName: {0.95, 0.99},
		"app-trial/data": {9.7, 0.99}, "app-wiki-copy/data": {9.7, 0.99}, "app-gone/data": {9.7, 0.99},
		"cell-system/mail-store": {9.7, 0.9}, "cell-system/cell-db-1": {1.95, 0.86}, "cell-system/" + bucketBlock: {19, 0.99},
	}
	k := &RoomKeeper{Client: c, Reader: c, Metrics: filled(vols)}
	pass := func(now time.Time) map[string]*cellv1.ChangeRequest {
		t.Helper()
		if err := k.Pass(ctx, now); err != nil {
			t.Fatal(err)
		}
		var l cellv1.ChangeRequestList
		if err := c.List(ctx, &l); err != nil {
			t.Fatal(err)
		}
		out := map[string]*cellv1.ChangeRequest{}
		for i := range l.Items {
			out[l.Items[i].Spec.App] = &l.Items[i]
		}
		return out
	}
	got := pass(now)
	if len(got) != 2 {
		t.Fatalf("changes for %d apps: %v", len(got), got)
	}
	cr := got["wiki"]
	next, ok, err := cr.Spec.Next(wiki)
	if err != nil || !ok || next.Needs.Volumes[0].Size.String() != "15Gi" || next.Needs.Volumes[1].Size.String() != "1Gi" || next.Needs.Database.Size.String() != "2Gi" {
		t.Errorf("wiki gets %+v, %v", next.Needs, err)
	}
	if want := "Wiki was running out of room, so it got more before it stopped: its files (data) filled 87 % of 10 GB and have 15 GB now, its database filled 90 % of 1 GB and has 2 GB now."; !strings.HasPrefix(cr.Spec.Reason, want) {
		t.Errorf("reason: %s", cr.Spec.Reason)
	}
	if why := byPolicy(cr, false, wiki, now); why != "" {
		t.Errorf("refused: %s", why)
	}
	// It does not wait for a backup: the app may be full before one is done.
	if !cr.Spec.AroundApp(wiki.Spec) {
		t.Error("a change that only gives room takes a backup first")
	}
	if next, _, err := got["shop"].Spec.Next(shop); err != nil || next.Needs.Database.Size.String() != "2Gi" || next.Needs.Database.Engine != "mariadb" {
		t.Errorf("shop gets %+v, %v", next.Needs.Database, err)
	}
	size := func(o client.Object, name string) string {
		t.Helper()
		if err := c.Get(ctx, system(name), o); err != nil {
			t.Fatal(err)
		}
		if p, ok := o.(*corev1.PersistentVolumeClaim); ok {
			return p.Spec.Resources.Requests.Storage().String()
		}
		s, _, _ := unstructured.NestedString(o.(*unstructured.Unstructured).Object, "spec", "storage", "size")
		return s
	}
	if mail, files := size(&corev1.PersistentVolumeClaim{}, "mail-store"), size(&corev1.PersistentVolumeClaim{}, bucketBlock); mail != "15Gi" || files != "20Gi" {
		t.Errorf("the mailboxes have %s, the files %s", mail, files)
	}
	if s := size(db, "cell-db"); s != "3Gi" {
		t.Errorf("the platform's database has %s", s)
	}

	// While the change runs, and until the volume has arrived at its new
	// size, nothing is added.
	pass(now.Add(5 * time.Minute))
	if s := size(&corev1.PersistentVolumeClaim{}, "mail-store"); s != "15Gi" {
		t.Errorf("the mailboxes grew twice: %s", s)
	}
	var l cellv1.ChangeRequestList
	if err := c.List(ctx, &l); err != nil || len(l.Items) != 2 {
		t.Errorf("%d changes after the second pass, %v", len(l.Items), err)
	}

	// One that fills again and again is someone's to look at.
	var many []cellv1.ChangeRequest
	for range roomADay {
		many = append(many, *cr)
		many[len(many)-1].Status.Phase, many[len(many)-1].CreationTimestamp = cellv1.RunSucceeded, metav1.NewTime(now)
	}
	full := []cell.Volume{{Namespace: "app-wiki", Claim: "data", Size: 9 * giB, Full: 0.95}}
	if more, err := k.growApp(ctx, wiki, full, many, 100*giB, now.Add(time.Hour)); err != nil || more != 0 {
		t.Errorf("a fifth time within a day: %d, %v", more, err)
	}
	if more, err := k.growApp(ctx, wiki, full, many, 100*giB, now.Add(25*time.Hour)); err != nil || more != 5*giB {
		t.Errorf("a day later: %d, %v", more, err)
	}
	if more, err := k.growApp(ctx, wiki, full, nil, giB/2, now.Add(50*time.Hour)); err != nil || more != 0 {
		t.Errorf("without room on the disks: %d, %v", more, err)
	}
}

func TestRoomPolicy(t *testing.T) {
	now := time.Now()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki", UID: "1"}, Spec: cellv1.AppSpec{Version: "1",
		Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}}}
	for patch, ok := range map[string]bool{
		`{"needs":{"volumes":[{"name":"data","size":"2Gi"}]}}`:                                   false, // it loses its path
		`{"needs":{"volumes":[{"name":"data","size":"2Gi","mountPath":"/x"}]}}`:                  false,
		`{"needs":{"volumes":[{"name":"data","size":"1Gi"}]}}`:                                   false,
		`{"needs":{"volumes":[{"name":"data","size":"2Gi"},{"name":"more","size":"1Gi"}]}}`:      false,
		`{"needs":{"volumes":[{"name":"data","size":"2Gi","mountPath":"/data"}]},"version":"2"}`: false,
		`{"needs":{"volumes":[{"name":"data","size":"2Gi","mountPath":"/data"}]}}`:               true,
	} {
		app.Spec.Needs.Volumes[0].MountPath = "/data"
		cr := &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "wiki", Action: actionUpdate, Patch: &apiextensionsv1.JSON{Raw: []byte(patch)},
			Requester: cellv1.Requester{Kind: "Operator"}, Approval: cellv1.Approval{Decision: "Approved", By: cellv1.PolicyRoom, AppUID: "1", At: ptr(metav1.NewTime(now))}}}
		if why := byPolicy(cr, false, app, now); (why == "") != ok {
			t.Errorf("%s: %q", patch, why)
		}
	}
}

func TestLarger(t *testing.T) {
	for _, c := range [][3]int64{{1, 100, 2}, {2, 100, 3}, {5, 100, 8}, {10, 100, 15}, {100, 20, 120}, {10, 0, 10}, {10, -5, 10}} {
		if got := larger(c[0]*giB, c[1]*giB) / giB; got != c[2] {
			t.Errorf("%d GiB with %d free become %d, want %d", c[0], c[1], got, c[2])
		}
	}
}
