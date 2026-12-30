package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/vulns"
)

// A scan that fails is tried again with half as many images, so one image
// no scan can finish holds back no other; alone it says why until the next
// database, and its app gets its status.
func TestVulnScanFailureNarrows(t *testing.T) {
	ctx := context.Background()
	// Midday: no nightly copy of the database starts in between.
	now := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	db := now.Add(-time.Hour)
	good, bad := strings.Repeat("a", 64), strings.Repeat("b", 64)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "big", UID: types.UID("big")}, Spec: cellv1.AppSpec{Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "app-big"}, Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{
		{Name: "web", Image: "x:1", ImageID: "docker.io/made/up@sha256:" + good},
		{Name: "db", Image: "y:1", ImageID: "docker.io/made/db@sha256:" + bad}}}}
	raw, _ := json.Marshal(cell.VulnState{Database: db, Tried: now})
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.VulnStatus}, Data: map[string]string{cell.VulnStatusKey: string(raw)}}
	c := fakeClient(app, pod, cm)
	stored := map[string]*vulns.Report{}
	v := &VulnChecker{Client: c, Reader: c, Catalog: fstest.MapFS{}, Now: func() time.Time { return now }, Builder: &Builder{Source: "platform", Trivy: "trivy"},
		Report: func(_ context.Context, tag string) (*vulns.Report, error) { return stored[tag], nil },
		SBOM:   func(context.Context, string) (bool, error) { return true, nil }}
	// scan runs a pass and gives the digests the scan Job takes, nil
	// without one.
	scan := func() (*batchv1.Job, []string) {
		t.Helper()
		if err := v.Run(ctx); err != nil {
			t.Fatal(err)
		}
		var job batchv1.Job
		if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: vulnJob}, &job); err != nil {
			return nil, nil
		}
		return &job, strings.Fields(job.Annotations[annotationImages])
	}
	end := func(job *batchv1.Job, ok bool) {
		t.Helper()
		cond := batchv1.JobFailed
		term := corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}
		if ok {
			cond, term = batchv1.JobComplete, corev1.ContainerStateTerminated{}
		}
		job.Status.Conditions = []batchv1.JobCondition{{Type: cond, Status: corev1.ConditionTrue}}
		if err := c.Status().Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		_ = c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: "scan"}})
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "scan", Namespace: buildNamespace, Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "store", State: corev1.ContainerState{Terminated: &term}}}}}
		if err := c.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}

	job, tags := scan()
	if len(tags) != 2 {
		t.Fatalf("first scan takes %v", tags)
	}
	end(job, false)
	if job, _ = scan(); job != nil {
		t.Fatal("scanned again at once after a failure")
	}
	now = now.Add(time.Hour)
	job, tags = scan()
	if len(tags) != 1 || tags[0] != good {
		t.Fatalf("after a failure of two, the scan takes %v", tags)
	}
	stored[good] = &vulns.Report{Database: db, Scanned: now, Found: []vulns.Find{{ID: "CVE-2026-1", Severity: "high", Package: "x", Installed: "1"}}}
	end(job, true)
	job, tags = scan()
	if len(tags) != 1 || tags[0] != bad {
		t.Fatalf("next the scan takes %v", tags)
	}
	end(job, false)
	now = now.Add(time.Hour)
	if job, tags = scan(); job != nil {
		t.Fatalf("an image that failed alone is scanned again: %v", tags)
	}
	var a cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "big"}, &a); err != nil || a.Status.Vulnerabilities == nil || len(a.Status.Vulnerabilities.Images) != 2 {
		t.Fatalf("the app's check: %v %+v", err, a.Status.Vulnerabilities)
	}
	// Between two passes it holds no holes and nothing of an image that is
	// gone; what is written again is as complete as the first time.
	for hex, r := range v.reports {
		if r.Found != nil {
			t.Errorf("after a pass it holds the holes of %s", hex)
		}
	}
	clear(v.checked)
	again := a
	if _, tags = scan(); tags != nil || c.Get(ctx, client.ObjectKey{Name: "big"}, &again) != nil || len(v.checked) != 1 || again.Status.Vulnerabilities.Counts.High != 1 || a.Status.Vulnerabilities.Counts.High != 1 {
		t.Errorf("written again: %+v, first %+v, scans %v", again.Status.Vulnerabilities, a.Status.Vulnerabilities, tags)
	}
	pod.Status.ContainerStatuses = pod.Status.ContainerStatuses[1:]
	if err := c.Status().Update(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if scan(); v.reports[good] != nil || v.reports[bad] == nil {
		t.Errorf("with one image gone it holds %v", v.reports)
	}
	for _, img := range a.Status.Vulnerabilities.Images {
		if failed := strings.Contains(img.Image, bad); failed != strings.Contains(img.Unread, "the scan of this image failed") {
			t.Errorf("%s says %q", img.Image, img.Unread)
		}
	}
}

// Without an app to scan the cell loads no database, and with the last one
// gone it forgets the one it had; the first app gets one at once.
func TestVulnDatabaseOnlyForApps(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	raw, _ := json.Marshal(cell.VulnState{Database: now.Add(-100 * time.Hour), Tried: now.Add(-90 * time.Hour)})
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.VulnStatus}, Data: map[string]string{cell.VulnStatusKey: string(raw)}}
	base := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "data"}}
	c := fakeClient(cm, base)
	v := &VulnChecker{Client: c, Reader: c, Catalog: fstest.MapFS{}, Now: func() time.Time { return now }, Builder: &Builder{Source: "platform", Trivy: "trivy"}}
	loads := func() bool {
		t.Helper()
		if err := v.Run(ctx); err != nil {
			t.Fatal(err)
		}
		return c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: vulnDBJob}, &batchv1.Job{}) == nil
	}
	if loads() {
		t.Error("a cell with nothing to scan loads the database")
	}
	if st, err := cell.ReadVulnState(ctx, c); err != nil || st != (cell.VulnState{}) {
		t.Errorf("it still names the old one: %+v %v", st, err)
	}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "first"}, Spec: cellv1.AppSpec{Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}}}
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if !loads() {
		t.Error("the first app gets no database")
	}
}
