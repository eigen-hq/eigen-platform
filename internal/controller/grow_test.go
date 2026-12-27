package controller

import (
	"context"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A volume and a Postgres database grow; the database never shrinks (the
// API refuses a smaller volume, Kubernetes a smaller claim); a rollback keeps
// what grew, and the owner of a personal app does not grow one alone
// (E-383).
func TestGrowVolume(t *testing.T) {
	ctx := context.Background()
	gi := resource.MustParse
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "grow-rule"}, Spec: cellv1.AppSpec{Version: "1",
		Access: cellv1.Access{Subdomain: "grow-rule", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}},
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/x"}},
		Needs:  cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: gi("1Gi")}}, Database: &cellv1.Database{Engine: "postgres", Size: gi("1Gi")}}}}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, app) })
	app.Spec.Needs.Volumes[0].Size, app.Spec.Needs.Database.Size = gi("2Gi"), gi("3Gi")
	if err := k8s.Update(ctx, app); err != nil {
		t.Fatalf("grow: %v", err)
	}
	app.Spec.Needs.Database.Size = gi("1Gi")
	if err := k8s.Update(ctx, app); err == nil || !strings.Contains(err.Error(), "grows only") {
		t.Errorf("shrink: %v", err)
	}

	// MariaDB and MySQL grow as PostgreSQL does (E-942).
	shop := app.DeepCopy()
	shop.ObjectMeta = metav1.ObjectMeta{Name: "grow-maria"}
	shop.Spec.Access.Subdomain, shop.Spec.Needs.Database = "grow-maria", &cellv1.Database{Engine: "mariadb", Size: gi("1Gi")}
	if err := k8s.Create(ctx, shop); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, shop) })
	shop.Spec.Needs.Database.Size = gi("2Gi")
	if err := k8s.Update(ctx, shop); err != nil {
		t.Fatalf("grow MariaDB: %v", err)
	}
	shop.Spec.Needs.Database.Size = gi("1Gi")
	if err := k8s.Update(ctx, shop); err == nil || !strings.Contains(err.Error(), "grows only") {
		t.Errorf("shrink MariaDB: %v", err)
	}

	prev := cellv1.AppSpec{Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: gi("1Gi")}, {Name: "new", Size: gi("1Gi")}},
		Database: &cellv1.Database{Engine: "postgres", Size: gi("1Gi")}}}
	cur := cellv1.AppSpec{Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: gi("2Gi")}}, Database: &cellv1.Database{Engine: "postgres", Size: gi("3Gi")}}}
	if g := cellv1.Grown(prev, cur); len(g) != 2 || g[0] != "volume data from 1 GB to 2 GB" {
		t.Errorf("grown %v", g)
	}
	prev.KeepSizes(cur)
	if prev.Needs.Volumes[0].Size.String() != "2Gi" || prev.Needs.Volumes[1].Size.String() != "1Gi" || prev.Needs.Database.Size.String() != "3Gi" {
		t.Errorf("rollback spec %+v", prev.Needs)
	}
}
