package controller

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// Each app's newest backup comes back as a copy once a week, one at a
// time and only while the copy fits below Longhorn's line, also with a
// disk warning open; the result goes to the app and the copy goes (E-275).
func TestRestoreTester(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	sized := func(name string, tested time.Duration, size string) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.AppSpec{Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse(size)}}}}}
		a.Status.Phase = cellv1.PhaseReady
		if tested > 0 {
			a.Status.RestoreTest = &cellv1.RestoreTest{At: metav1.NewTime(now.Add(-tested)), Passed: true}
		}
		return a
	}
	app := func(name string, tested time.Duration) *cellv1.App { return sized(name, tested, "1Gi") }
	done := func(name, app string) *cellv1.Backup {
		at := metav1.NewTime(now.Add(-time.Hour))
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.BackupSpec{App: app},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &at}}
	}
	status := func(findings ...health.Finding) *corev1.ConfigMap {
		raw, _ := json.Marshal(health.Status{State: health.StateOK, Checked: now, Findings: findings})
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap}, Data: map[string]string{health.Key: string(raw)}}
	}
	disk := health.Finding{Result: health.Result{ID: "disk/m1", Severity: health.Warn}}
	cm := status(disk)
	// 5 GiB below the 75 % line, 2 GiB left for what volumes ask for
	// (Longhorn refuses a volume past either).
	const gib = int64(1) << 30
	node := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"disks": map[string]any{"default": map[string]any{"storageReserved": 10 * gib}}},
		"status": map[string]any{"diskStatus": map[string]any{
			"default": map[string]any{"storageMaximum": 100 * gib, "storageAvailable": 30 * gib, "storageScheduled": 88 * gib}}}}}
	node.SetAPIVersion("longhorn.io/v1beta2")
	node.SetKind("Node")
	node.SetNamespace("longhorn-system")
	node.SetName("m1")
	// A chart's volumes are not declared: its claims count.
	chart := sized("chart", 0, "1Gi")
	chart.Spec.Needs.Volumes, chart.Spec.Source.Helm = nil, &cellv1.HelmSource{Chart: "chart"}
	chart.Status.Data = &cellv1.DataStatus{Size: resource.MustParse("3Gi")}
	// An app on a shared database has no copy (E-372): the tester skips it
	// and tests the next.
	shared := app("ashop", 0)
	shared.Spec.Needs.SharedDatabase = "shop"
	c := fakeClient(k8s.Scheme(), shared, done("ashop-1", "ashop"), sized("big", 0, "10Gi"), chart, done("chart-1", "chart"), app("crm", 0), app("wiki", 2*24*time.Hour), app("notes", 10*24*time.Hour),
		done("big-1", "big"), done("crm-1", "crm"), done("wiki-1", "wiki"), done("notes-1", "notes"), cm, node)
	tester := &RestoreTester{Client: c, Reader: c, Now: func() time.Time { return now }}
	copies := func() []cellv1.App {
		t.Helper()
		var list cellv1.AppList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		var out []cellv1.App
		for _, a := range list.Items {
			if a.Labels[cellv1.LabelRestoreTest] != "" {
				out = append(out, a)
			}
		}
		return out
	}
	test := func() {
		t.Helper()
		if err := tester.Test(ctx); err != nil {
			t.Fatal(err)
		}
	}
	test()
	test()
	cs := copies()
	if len(cs) != 1 || cs[0].Name != "crm-rtest" || cs[0].Spec.CopyOf == nil || cs[0].Spec.CopyOf.Backup != "crm-1" ||
		cs[0].Spec.Access.Subdomain != "crm-rtest" || cs[0].Labels[cellv1.LabelRestoreTest] != "crm" {
		t.Fatalf("the never tested app that fits first, once: %+v", cs)
	}

	// The copy comes up: the app has passed, the copy goes.
	cs[0].Status.Phase = cellv1.PhaseReady
	if err := c.Status().Update(ctx, &cs[0]); err != nil {
		t.Fatal(err)
	}
	test()
	var crm cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "crm"}, &crm); err != nil || crm.Status.RestoreTest == nil || !crm.Status.RestoreTest.Passed ||
		crm.Status.RestoreTest.Backup != "crm-1" || len(copies()) != 0 {
		t.Fatalf("passed: %v %+v %d", err, crm.Status.RestoreTest, len(copies()))
	}

	// The next is the one tested longest ago; it does not come up in an hour.
	test()
	if cs = copies(); len(cs) != 1 || cs[0].Name != "notes-rtest" {
		t.Fatalf("next: %+v", cs)
	}
	tester.Now = func() time.Time { return now.Add(2 * time.Hour) }
	test()
	var notes cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "notes"}, &notes); err != nil || notes.Status.RestoreTest == nil || notes.Status.RestoreTest.Passed ||
		len(copies()) != 0 {
		t.Fatalf("failed: %v %+v", err, notes.Status.RestoreTest)
	}

	// A removed copy's data goes; a namespace that is not a copy's, or of
	// a copy still installed, stays.
	space := func(name string, l map[string]string) *corev1.Namespace {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: l}}
		if err := c.Create(ctx, ns); err != nil {
			t.Fatal(err)
		}
		return ns
	}
	space("app-crm-rtest", map[string]string{cellv1.LabelRestoreTest: "crm", cellv1.LabelRetained: "true"})
	space("app-wiki-rtest", map[string]string{cellv1.LabelRestoreTest: "wiki"})
	space("app-notes-rtest", map[string]string{cellv1.LabelRetained: "true"})
	// An app removed while its copy ran: its backups stay, so does the
	// copy's data, until the tester drops it.
	space("app-gone-rtest", map[string]string{cellv1.LabelRestoreTest: "gone", cellv1.LabelRetained: "true"})
	if err := c.Create(ctx, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "gone-1"}, Spec: cellv1.BackupSpec{App: "gone"}}); err != nil {
		t.Fatal(err)
	}
	test()
	for name, kept := range map[string]bool{"app-crm-rtest": false, "app-wiki-rtest": true, "app-notes-rtest": true, "app-gone-rtest": false} {
		if err := c.Get(ctx, client.ObjectKey{Name: name}, &corev1.Namespace{}); (err == nil) != kept {
			t.Errorf("%s kept %v: %v", name, kept, err)
		}
	}
}
