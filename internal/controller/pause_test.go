package controller

import (
	"context"
	"fmt"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The database of a paused app runs while an export copies the app, and
// nothing else of it does: the dump needs the server. It sleeps again once the
// export is over, whether the app was given free or, when the operator was away
// at the end, not yet (E-1482).
func TestExportWakesPausedDatabase(t *testing.T) {
	ctx := context.Background()
	mariadb := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "poll"}, Spec: cellv1.AppSpec{Version: "1",
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/poll"}},
		Needs:  cellv1.Needs{Database: &cellv1.Database{Engine: "mariadb", Size: resource.MustParse("1Gi")}},
		Access: cellv1.Access{Subdomain: "poll", Port: 80, Auth: cellv1.Auth{Mode: "none"}}, Backup: cellv1.BackupPolicy{Schedule: "none"}}}
	if err := k8s.Create(ctx, mariadb); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, mariadb)
	kubelet(t, "app-poll", mysqlName)
	kubelet(t, "app-poll", "poll")
	postgres := readyDataApp(t, "quiz")
	defer removeApp(t, postgres)

	replicas := func(ns, name string) string {
		var d appsv1.Deployment
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &d); err != nil {
			return err.Error()
		}
		return fmt.Sprint(*d.Spec.Replicas)
	}
	for _, c := range []struct {
		app   string
		awake func() string
	}{
		{"poll", func() string { return replicas("app-poll", mysqlName) }},
		{"quiz", func() string {
			cluster, err := get(ctx, gvkCluster, "app-quiz", dbCluster)
			if err != nil {
				return err.Error()
			}
			return map[string]string{"": "1", "on": "0"}[cluster.GetAnnotations()[hibernateKey]]
		}},
	} {
		change := func(patch string) {
			t.Helper()
			if err := k8s.Patch(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: c.app}}, client.RawPatch(types.MergePatchType, []byte(patch))); err != nil {
				t.Fatal(err)
			}
		}
		runs := func(when, want string) {
			t.Helper()
			eventually(t, func() error {
				if db, app := c.awake(), replicas("app-"+c.app, c.app); db != want || app != "0" {
					return fmt.Errorf("%s %s: its database runs %s, want %s, and the app %s", c.app, when, db, want, app)
				}
				return nil
			})
		}
		holds := func(holder string) { change(fmt.Sprintf(`{"metadata":{"annotations":{%q:%s}}}`, lockKey, holder)) }
		change(`{"spec":{"paused":true}}`)
		phase(t, c.app, cellv1.PhasePaused)
		runs("paused", "0")

		ex := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "export-" + c.app}, Spec: cellv1.ExportSpec{Folder: "f"}}
		if err := k8s.Create(ctx, ex); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = k8s.Delete(ctx, ex) }()
		holds(`"Export/` + ex.Name + `"`)
		runs("while it is exported", "1")
		if a := phase(t, c.app, cellv1.PhasePaused); !apimeta.IsStatusConditionTrue(a.Status.Conditions, condReady) {
			t.Errorf("%s while it is exported: %+v", c.app, a.Status.Conditions)
		}
		holds("null")
		runs("after its export", "0")

		// The export failed, and nobody gave the app free.
		holds(`"Export/` + ex.Name + `"`)
		runs("while it is exported again", "1")
		ex.Status.Phase = cellv1.RunFailed
		if err := k8s.Status().Update(ctx, ex); err != nil {
			t.Fatal(err)
		}
		change(`{"metadata":{"annotations":{"example.com/look":"again"}}}`) // instead of the minute until its next look
		runs("after its export failed", "0")
		holds("null")
	}
}

// A pause (E-569) backs the app up first, then stops every workload and
// lets its database sleep: Paused and Ready, no backup is due. Its start
// takes no backup, sets the replicas back, wakes the database and passes
// the health check like an update.
func TestPausedApp(t *testing.T) {
	ctx := context.Background()
	app := readyDataApp(t, "survey")
	defer removeApp(t, app)
	ns := "app-survey"

	approvedChange(t, "survey-pause", cellv1.ChangeRequestSpec{App: "survey", Action: "update", Patch: rawJSON(t, map[string]any{"paused": true})})
	completeBackup(t, ns, "survey-pause-pre", "pause-1", "snap-pause")
	changePhase(t, "survey-pause", cellv1.RunSucceeded)
	paused := phase(t, "survey", cellv1.PhasePaused)
	if c := apimeta.FindStatusCondition(paused.Status.Conditions, condReady); c == nil || c.Status != "True" || c.Reason != "Paused" {
		t.Errorf("ready condition of a paused app: %+v", c)
	}
	if paused.Status.Stopped["Deployment/survey"] != 1 || paused.Status.MCPEndpoint != "" {
		t.Errorf("status of a paused app: %+v", paused.Status)
	}
	var d appsv1.Deployment
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "survey"}, &d); err != nil || d.Spec.Replicas == nil || *d.Spec.Replicas != 0 {
		t.Errorf("workload of a paused app: %v %v", err, d.Spec.Replicas)
	}
	cluster, err := get(ctx, gvkCluster, ns, dbCluster)
	if err != nil || cluster.GetAnnotations()[hibernateKey] != "on" {
		t.Errorf("database of a paused app not asleep: %v", err)
	}
	if h := cellv1.BackupHealthOf(paused, nil, time.Now().Add(30*24*time.Hour)); h.State == cellv1.BackupLate || h.State == cellv1.BackupNone {
		t.Errorf("a paused app's backups count as %s", h.State)
	}

	approvedChange(t, "survey-start", cellv1.ChangeRequestSpec{App: "survey", Action: "update", Patch: rawJSON(t, map[string]any{"paused": false})})
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "survey"}, &d); err != nil {
			return err
		}
		if d.Spec.Replicas == nil || *d.Spec.Replicas != 1 {
			return fmt.Errorf("replicas %v after the start", d.Spec.Replicas)
		}
		if cluster, err = get(ctx, gvkCluster, ns, dbCluster); err != nil || cluster.GetAnnotations()[hibernateKey] != "" {
			return fmt.Errorf("database still asleep: %v", err)
		}
		return nil
	})
	time.Sleep(500 * time.Millisecond)
	kubelet(t, ns, "survey")
	started := changePhase(t, "survey-start", cellv1.RunSucceeded)
	if started.Status.Backup != "none" {
		t.Errorf("the start of a paused app backed it up: %s", started.Status.Backup)
	}
	if a := phase(t, "survey", cellv1.PhaseReady); a.Status.Stopped != nil {
		t.Errorf("record of the pause left: %v", a.Status.Stopped)
	}
}
