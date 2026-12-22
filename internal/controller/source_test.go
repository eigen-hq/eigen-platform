package controller

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A company app's new build from the commits it follows applies itself
// unless the app or the cell says wait, and a person's own run is their yes;
// more than a build is left to an admin (E-385, E-690).
func TestSourceUpdates(t *testing.T) {
	ctx := context.Background()
	manifest := func(version string, groups ...string) cellv1.AppSpec {
		return cellv1.AppSpec{Version: version,
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "registry.cell-system/apps/fu"}},
			Access: cellv1.Access{Subdomain: "fu", Port: 8080, Auth: cellv1.Auth{Mode: "proxy"}, Groups: groups}}
	}
	prev := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "dep-prev"},
		Spec:   cellv1.DeploySpec{Start: &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "fu", Mode: "company"}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployReady, Change: "dep-prev-r0"}}
	ran := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "dep-prev-r0", Labels: map[string]string{cellv1.LabelDeploy: "dep-prev"}},
		Spec:   cellv1.ChangeRequestSpec{Action: actionInstall, Patch: rawJSON(t, manifest("1.0"))},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppUID: "u1"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "fu", UID: "u1", Generation: 1}, Spec: manifest("1.0")}
	settings := func(v string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}, Data: map[string]string{"sourceUpdates": v}}
	}
	for _, c := range []struct {
		name  string
		by    string
		apply string
		cell  *corev1.ConfigMap
		next  cellv1.AppSpec
		want  bool
	}{
		{"the app applies", "Operator", cell.SourceApply, nil, manifest("2.0"), true},
		{"the cell applies", "Operator", "", settings(cell.SourceApply), manifest("2.0"), true},
		{"nobody said otherwise", "Operator", "", nil, manifest("2.0"), true},
		{"the cell waits", "Operator", "", settings(cell.SourceWait), manifest("2.0"), false},
		{"the app waits", "Operator", cell.SourceWait, settings(cell.SourceApply), manifest("2.0"), false},
		{"a person ran it again", "Human", cell.SourceWait, nil, manifest("2.0"), true},
		{"more than a build", "Operator", cell.SourceApply, nil, manifest("2.0", "everyone"), false},
	} {
		d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "dep-again"}, Spec: cellv1.DeploySpec{
			Requester: cellv1.Requester{Kind: c.by, Name: "commit watch"},
			Updates:   &cellv1.DeployUpdates{Follow: cellv1.FollowCommits, Apply: c.apply},
			Start:     &cellv1.DeployStart{ByID: "uid-ada", By: "ada", Name: "fu", Mode: "company", Follows: "dep-prev", AppUID: "u1"}}}
		objs := []client.Object{prev.DeepCopy(), ran.DeepCopy(), app.DeepCopy(), d}
		if c.cell != nil {
			objs = append(objs, c.cell)
		}
		cl := fakeClient(k8s.Scheme(), objs...)
		r := &DeployReconciler{Client: cl, Reader: cl, Now: time.Now}
		if _, err := r.record(ctx, d, 0, rawJSON(t, c.next).Raw); err != nil {
			t.Fatal(err)
		}
		var cr cellv1.ChangeRequest
		if err := cl.Get(ctx, client.ObjectKey{Name: d.Status.Change}, &cr); err != nil {
			t.Fatalf("%s: %v: %s", c.name, err, d.Status.Summary)
		}
		if got := cr.Spec.Approval.By == cellv1.PolicySource; got != c.want {
			t.Errorf("%s: applies itself %v, want %v (%+v)", c.name, got, c.want, cr.Spec.Approval)
		}
		if c.want {
			if why := sourcePolicy(&cr, false, app, time.Now()); why != "" {
				t.Errorf("%s: the operator stops it: %s", c.name, why)
			}
			if why := sourcePolicy(&cr, false, app, time.Now().Add(2*time.Hour)); why == "" {
				t.Errorf("%s: a stale decision runs", c.name)
			}
			personal := app.DeepCopy()
			personal.Spec.Owner = "ada"
			if why := sourcePolicy(&cr, false, personal, time.Now()); why == "" {
				t.Errorf("%s: runs on a personal app", c.name)
			}
		}
	}
}
