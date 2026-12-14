package controller

import (
	"context"
	"fmt"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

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
