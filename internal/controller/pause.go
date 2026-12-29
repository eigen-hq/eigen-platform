package controller

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// pause keeps an app an admin paused stopped (E-569): every workload in
// its namespace at zero, its Helm release suspended, its own PostgreSQL
// hibernated, so it holds no memory. Its data, routes, settings and
// backups stay; nothing else of the app is reconciled until it starts. A
// shared database (E-372) is another app's and keeps running. The app is
// Ready, as Paused, once no pod of it runs: that is what the pause's
// change waits for. While an export copies the app its database runs, and
// nothing else of it (E-1482): each look goes by who holds the app, so the
// database sleeps again however the export ended.
func (r *AppReconciler) pause(ctx context.Context, app *cellv1.App, target *backupTarget, act activity, before *cellv1.AppStatus) (ctrl.Result, error) {
	ns := Namespace(app.Name)
	if app.Status.Stopped == nil {
		// What runs is recorded before anything stops: a pass that fails
		// after the stop must not record zeros for the start.
		rec, err := workloadReplicas(ctx, r, ns)
		if err != nil {
			return ctrl.Result{}, err
		}
		if len(rec) > 0 {
			app.Status.Stopped = rec
			return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, app)
		}
	}
	if _, err := suspendReleases(ctx, r, ns); err != nil {
		return ctrl.Result{}, err
	}
	exported := false
	if holder := app.Annotations[lockKey]; strings.HasPrefix(holder, exportHolder) {
		var err error
		if exported, err = operationActive(ctx, apiReader(r.Reader, r), holder); err != nil {
			return ctrl.Result{}, err
		}
	}
	if app.Postgres() {
		cluster := obj(gvkCluster, ns, dbCluster)
		sleep := `"on"`
		if exported {
			sleep = "null"
		}
		hibernate := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"`+hibernateKey+`":`+sleep+`}}}`))
		if err := r.Patch(ctx, cluster, hibernate); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
	}
	stopped := app.Status.Stopped
	if exported && app.MySQL() {
		server := "Deployment/" + mysqlName
		stopped = maps.Clone(stopped)
		delete(stopped, server)
		if err := scaleWorkloads(ctx, r, apiReader(r.Reader, r), ns, map[string]int32{server: 1}, false, nil); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := scaleWorkloads(ctx, r, apiReader(r.Reader, r), ns, stopped, true, nil); err != nil {
		return ctrl.Result{}, err
	}
	left, err := runningPods(ctx, r, ns)
	if err != nil {
		return ctrl.Result{}, err
	}
	if exported {
		left = 0 // its database, which runs for the export
	}
	// Nothing answers for its tools while it sleeps.
	app.Status.MCPEndpoint = ""
	app.Status.ObservedGeneration, app.Status.WorkloadGeneration = app.Generation, app.Generation
	app.Status.Phase = cmp.Or(act.phase, cellv1.PhasePaused)
	app.Status.WellGeneration = 0
	apimeta.RemoveStatusCondition(&app.Status.Conditions, condParts)
	if exported {
		r.condition(app, condReady, true, "Paused", "paused: only its database runs, until the export has its copy")
	} else if left > 0 {
		r.condition(app, condReady, false, "Pausing", fmt.Sprintf("pausing: %d of its parts still stopping", left))
	} else {
		r.condition(app, condReady, true, "Paused", "paused: nothing of it runs, its data stays")
	}
	// A start that failed rolled back to here: the change says so, and
	// mails it (E-109); the app is paused, not down, so no agent is asked.
	if act.failedChange != "" {
		r.condition(app, condChange, false, "ChangeFailed", act.failedChange)
	} else {
		apimeta.RemoveStatusCondition(&app.Status.Conditions, condChange)
	}
	// No new backup while it is paused: the one its pause took holds all
	// of its data. Old records still go by the clock.
	if err := r.scheduleBackup(ctx, app, target, false); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.updateStatus(ctx, app, before); err != nil {
		return ctrl.Result{}, err
	}
	if left > 0 {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	return ctrl.Result{RequeueAfter: time.Minute}, nil
}

// unpause sets back what the pause stopped (E-569), before the app is
// configured again: the chart's own replicas for a Helm app's workloads,
// the recorded ones for the rest. The release resumes and the database
// wakes as install applies them; the change that started it waits for the
// health check.
func (r *AppReconciler) unpause(ctx context.Context, app *cellv1.App) error {
	ns := Namespace(app.Name)
	chart, err := chartSettings(ctx, r, ns)
	if err != nil {
		return err
	}
	if err := scaleWorkloads(ctx, r, apiReader(r.Reader, r), ns, app.Status.Stopped, false, chart); err != nil {
		return err
	}
	app.Status.Stopped = nil
	return nil
}

// workloadReplicas is what runs in ns: the replicas of each Deployment and
// StatefulSet, and 1 for each CronJob that is not suspended (0 if it is).
func workloadReplicas(ctx context.Context, c client.Reader, ns string) (map[string]int32, error) {
	rec := map[string]int32{}
	var deploys appsv1.DeploymentList
	var sets appsv1.StatefulSetList
	var crons batchv1.CronJobList
	for _, l := range []client.ObjectList{&deploys, &sets, &crons} {
		if err := c.List(ctx, l, client.InNamespace(ns)); err != nil {
			return nil, err
		}
	}
	for _, d := range deploys.Items {
		rec["Deployment/"+d.Name] = replicas(d.Spec.Replicas)
	}
	for _, s := range sets.Items {
		rec["StatefulSet/"+s.Name] = replicas(s.Spec.Replicas)
	}
	for _, j := range crons.Items {
		rec["CronJob/"+j.Name] = 0
		if j.Spec.Suspend == nil || !*j.Spec.Suspend {
			rec["CronJob/"+j.Name] = 1
		}
	}
	return rec, nil
}

// beside tells whether pod p runs in an app's namespace without being stopped
// with the app, and never touches its data: the one that answers a check for
// its certificate, for as long as that takes, and those of a chart that runs
// one on each machine (E-1243).
func beside(p *corev1.Pod) bool {
	if p.Labels["acme.cert-manager.io/http01-solver"] != "" {
		return true
	}
	o := metav1.GetControllerOf(p)
	return o != nil && o.Kind == "DaemonSet" && !slices.ContainsFunc(p.Spec.Volumes, func(v corev1.Volume) bool { return v.PersistentVolumeClaim != nil })
}

// runningPods counts the pods in ns that have not ended, a job's aside:
// a job ends by itself, and a backup's job reads the volumes without the
// app.
func runningPods(ctx context.Context, c client.Reader, ns string) (int, error) {
	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return 0, err
	}
	n := 0
	for _, p := range pods.Items {
		if p.Labels["job-name"] == "" && !beside(&p) && p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed {
			n++
		}
	}
	return n, nil
}
