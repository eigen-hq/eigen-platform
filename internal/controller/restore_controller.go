package controller

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Restore steps, in order.
const (
	stepLookup   = "lookup"
	stepCheck    = "check"
	stepStop     = "stop"
	stepKeys     = "keys"
	stepVolumes  = "volumes"
	stepDatabase = "database"
	stepStart    = "start"
)

// restoreFinalizer keeps a running restore until it ended.
var restoreFinalizer = cellv1.GroupVersion.Group + "/restore"

// restoreAnnotation marks the database cluster a restore created (by the
// restore's UID: names repeat).
var restoreAnnotation = cellv1.GroupVersion.Group + "/restore"

// cnpgUnrecoverable is the phase CloudNativePG (1.30) gives a cluster it
// stopped working on, for example once its recovery job gave up.
const cnpgUnrecoverable = "Cluster is unrecoverable and needs manual intervention"

// recoveryDeadline is the backstop for a database recovery that never
// ends and that CloudNativePG does not report as failed (E-185).
const recoveryDeadline = 6 * time.Hour

// stopWithin is how long a restore waits, from its start, for a running
// step of the app's own to finish.
const stopWithin = 15 * time.Minute

// errRecoveryFailed reports a database recovery that will not finish.
var errRecoveryFailed = errors.New("database recovery failed")

// RestoreReconciler brings an app back to a backup. Until the data is back,
// the App reconciler leaves the app alone.
type RestoreReconciler struct {
	client.Client
	// Reader reads past the cache: the backup gateway's lock.
	Reader      client.Reader
	ResticImage string
	// BarmanImage lists a database archive (the barman-cloud plugin's
	// sidecar image).
	BarmanImage string
	// RcloneImage puts an app's bucket back (E-300).
	RcloneImage string
	Now         func() time.Time
	// Restored is called when an app's data was replaced (its login client
	// must be written again, its credentials may come from another cell).
	Restored func(app string)
	// Exec runs the app's after-backup hooks once it runs again (E-402).
	Exec Exec
	// Run reads the app's keys out of a backup (E-501).
	Run Run
	// Buckets makes the bucket a backup names; Garage's admin API if nil.
	Buckets Buckets
	// Tail reads the last log lines of a Job stopped at a time limit
	// (E-520); nil: none.
	Tail TailLogs
}

func (r *RestoreReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&cellv1.Restore{}).WithOptions(withHooks).
		Watches(&batchv1.Job{}, byRunLabel(labelRestore)).
		Complete(r)
}

func (r *RestoreReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// lookup resolves the backup: a completed Backup of this cell, or the
// newest matching restic snapshot in the bucket (also from other cells).
// A record's snapshot is looked up in the bucket too: before the app is
// stopped, a backup listed but gone fails without touching it.
func (r *RestoreReconciler) lookup(ctx context.Context, rs *cellv1.Restore, app *cellv1.App, name string) (*cellv1.ResolvedBackup, bool, error) {
	if name == "" {
		name = "latest"
	}
	var record *cellv1.Backup
	if name != "latest" {
		var b cellv1.Backup
		err := r.Get(ctx, client.ObjectKey{Name: name}, &b)
		if err == nil && b.Spec.App == app.BackupApp() && b.Status.Phase == cellv1.RunCompleted {
			record = &b
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, false, err
		}
	}
	env := []corev1.EnvVar{{Name: "BACKUP", Value: name}}
	if record != nil {
		// By ID: a backup name can repeat (a name used again, a second
		// cell on the same bucket), so the newest under it may be another.
		env = append(env, corev1.EnvVar{Name: "SNAPSHOT", Value: record.Status.VolumesSnapshot})
	}
	job := resticJob(app, r.ResticImage, jobName("lookup", rs.Name), lookupScript, nil, true, env...)
	job.Labels = runLabels(job.Labels, labelRestore, rs.Name)
	if ok, err := ensureChild(ctx, r, job, string(rs.UID)); err != nil || !ok {
		return nil, false, err
	}
	done, out, err := jobResult(ctx, r, job)
	if err != nil || !done {
		return nil, done, err
	}
	snap, err := parseSnapshot(out)
	if err != nil {
		return nil, true, fmt.Errorf("volume snapshot of backup %q of %s: %w", name, app.Name, err)
	}
	resolved := &cellv1.ResolvedBackup{Backup: snap.tag("backup"), VolumesSnapshot: snap.ID,
		Claims: snap.tags("claim"), ClaimsRecorded: snap.tag("claims") == "recorded", Bucket: snap.tag("bucket") != "",
		Dump: snap.tag("dump"), Keys: snap.tag("keys") == "recorded"}
	if sn := snap.tag("db-server"); sn != "" {
		resolved.Database = &cellv1.DatabaseBackup{ServerName: sn, BackupID: snap.tag("db-backup")}
	}
	// A kept backup the cell found in the target has a record of its
	// snapshot and base backup only: the rest is what the snapshot's tags
	// say (E-403).
	if record != nil && record.Labels[labelAdopted] == "" {
		resolved = &cellv1.ResolvedBackup{Backup: record.Name, VolumesSnapshot: record.Status.VolumesSnapshot, Database: record.Status.Database,
			Claims: record.Status.Claims, ClaimsRecorded: record.Status.ClaimsRecorded, Bucket: record.Status.Bucket, Dump: record.Status.Dump, Keys: record.Status.Keys}
	}
	return resolved, true, nil
}

// stop scales every workload of the app to zero (remembering the replica
// counts) and suspends its Helm release, then waits for the pods to go.
func (r *RestoreReconciler) stop(ctx context.Context, rs *cellv1.Restore, ns string) (bool, error) {
	// The App reconciler confirms it stopped managing the app for this
	// restore; no reconcile from before can re-apply the workload after.
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: rs.Spec.App}, &app); err != nil {
		return false, err
	}
	if app.Status.PausedBy != rs.Name {
		rs.Status.Message = "pausing the app"
		return false, nil
	}
	paused, err := suspendReleases(ctx, r, ns)
	if err != nil {
		return false, err
	}
	if !paused {
		rs.Status.Message = "pausing the app's updates"
		return false, nil
	}
	if rs.Status.Replicas == nil {
		rs.Status.Replicas = map[string]int32{}
		var deploys appsv1.DeploymentList
		if err := r.List(ctx, &deploys, client.InNamespace(ns)); err != nil {
			return false, err
		}
		for _, d := range deploys.Items {
			// The app's MariaDB or MySQL keeps running: the restore loads
			// its dump into it (E-301). A move that lost its volume stops
			// it, makes the volume again and starts it before the load.
			if _, dumped := d.Labels[labelDatabase]; !dumped || lostMySQL(rs, &app) {
				rs.Status.Replicas["Deployment/"+d.Name] = replicas(d.Spec.Replicas)
			}
		}
		var sets appsv1.StatefulSetList
		if err := r.List(ctx, &sets, client.InNamespace(ns)); err != nil {
			return false, err
		}
		for _, s := range sets.Items {
			rs.Status.Replicas["StatefulSet/"+s.Name] = replicas(s.Spec.Replicas)
		}
		// CronJobs: 1 if it was active and must be resumed afterwards.
		var crons batchv1.CronJobList
		if err := r.List(ctx, &crons, client.InNamespace(ns)); err != nil {
			return false, err
		}
		for _, c := range crons.Items {
			rs.Status.Replicas["CronJob/"+c.Name] = 0
			if c.Spec.Suspend == nil || !*c.Spec.Suspend {
				rs.Status.Replicas["CronJob/"+c.Name] = 1
			}
		}
		// A rollback of a change's failed restore (E-185) finds the app
		// stopped by that restore: it sets back what that one recorded.
		if run := rs.Labels[labelRun]; rs.Spec.Change != "" && run != "" {
			var restores cellv1.RestoreList
			if err := r.List(ctx, &restores, client.MatchingLabels{labelRun: run}); err != nil {
				return false, err
			}
			for _, o := range restores.Items {
				if o.Name != rs.Name && o.Status.Phase == cellv1.RunFailed {
					maps.Copy(rs.Status.Replicas, o.Status.Replicas)
				}
			}
		}
		if err := r.Status().Update(ctx, rs); err != nil {
			return false, err
		}
	}
	if err := scaleWorkloads(ctx, r, apiReader(r.Reader, r), ns, rs.Status.Replicas, true, nil); err != nil {
		return false, err
	}
	// The app's own Jobs (from its chart or CronJobs) may write to the
	// volumes too; they finish first. One whose pods never ran, such as a
	// migration whose image does not come, or that outlasts stopWithin goes:
	// the app is stopped meanwhile, and its data is replaced anyway
	// (E-1051). The operator's Jobs carry a run label; the database's
	// (CloudNativePG, e.g. a recovery that never ends) go with its cluster
	// in the database step.
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(ns)); err != nil {
		return false, err
	}
	lost := rs.Status.Lost
	if rs.Spec.Machine != "" {
		// Also a volume lost with a machine declared gone after the move
		// recorded: the move off that machine takes over at the start.
		names, _, err := goneClaims(ctx, apiReader(r.Reader, r), ns, nil)
		if err != nil {
			return false, err
		}
		lost = slices.Clone(lost)
		for _, n := range names {
			lost = append(lost, cellv1.LostClaim{Name: n})
		}
	}
	ours, running := map[string]bool{}, false
	for _, j := range jobs.Items {
		_, isDB := j.Labels["cnpg.io/cluster"]
		own := j.Labels[labelRun] != "" || isDB
		stuck := false
		if !own && !jobFinished(&j) {
			mine, err := jobPods(ctx, apiReader(r.Reader, r), &j)
			if err != nil {
				return false, err
			}
			stuck = !ran(mine) || rs.Status.StartedAt != nil && r.now().Sub(rs.Status.StartedAt.Time) > stopWithin
		}
		// A move deletes every Job that mounts a lost volume, finished or
		// not, ours too: a running one would wait for it forever, the pods
		// of a finished one keep its claim from going. With the database
		// lost, the app's unfinished Jobs go too: one may wait for it.
		if stuck || mountsLost(&j.Spec.Template.Spec, lost) || (rs.Status.LostDatabase || lostMySQL(rs, &app)) && !own && !jobFinished(&j) {
			if j.DeletionTimestamp.IsZero() {
				if err := r.Delete(ctx, &j, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
					return false, err
				}
			}
			continue
		}
		if own {
			ours[j.Name] = true
			continue
		}
		running = running || !jobFinished(&j)
	}
	if running {
		rs.Status.Message = "waiting for a running step of the app to finish"
		return false, nil
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return false, err
	}
	for _, p := range pods.Items {
		_, isDB := p.Labels["cnpg.io/cluster"]
		if _, dumped := p.Labels[labelDatabase]; dumped && !lostMySQL(rs, &app) {
			isDB = true
		}
		done := p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed
		if !isDB && !done && !ours[p.Labels["job-name"]] && !beside(&p) {
			rs.Status.Message = "waiting for the app to stop"
			return false, nil
		}
	}
	return true, nil
}

func jobFinished(j *batchv1.Job) bool {
	for _, c := range j.Status.Conditions {
		if c.Status == corev1.ConditionTrue && (c.Type == batchv1.JobComplete || c.Type == batchv1.JobFailed) {
			return true
		}
	}
	return false
}

// start sets back what the restore stopped. Helm releases themselves are
// resumed by the App reconciler, together with the spec they are to deploy.
func (r *RestoreReconciler) start(ctx context.Context, rs *cellv1.Restore, ns string) error {
	chart, err := chartSettings(ctx, r, ns)
	if err != nil {
		return err
	}
	return scaleWorkloads(ctx, r, apiReader(r.Reader, r), ns, rs.Status.Replicas, false, chart)
}

// restoreStartWait is how long a restore may get no pod running.
const restoreStartWait = 30 * time.Minute

// podWarning is the newest warning about a pod of the job, or of the app
// of the name, such as a volume that does not attach.
func podWarning(ctx context.Context, rd client.Reader, ns, job string) (string, error) {
	ws, err := podWarnings(ctx, rd, ns, job, 1)
	if len(ws) == 0 {
		return "", err
	}
	return ws[0], err
}

// restoreFieldManager owns the fields a restore sets to stop the app.
const restoreFieldManager = "cell-restore"

// annWhenScaled keeps a StatefulSet's claim policy on scale-down while a
// restore holds it at zero.
var annWhenScaled = cellv1.GroupVersion.Group + "/when-scaled"

// scaleWorkloads stops workloads (zero replicas, CronJobs suspended) or
// sets them back, for a restore and for a pause (E-569). For a rollback,
// what was recorded comes from the version rolled back: a workload of the
// deployed chart gets what the chart sets, any other gets the recorded
// value unless someone else (the App reconciler) set the field since the
// stop. rd reads past the cache, which does not hold who set a field.
func scaleWorkloads(ctx context.Context, r client.Client, rd client.Reader, ns string, recorded map[string]int32, stop bool, chart map[string]string) error {
	for key, n := range recorded {
		kind, name := splitKey(key)
		var obj client.Object
		field, value := "replicas", fmt.Sprint(n)
		switch kind {
		case "CronJob":
			obj, field, value = &batchv1.CronJob{}, "suspend", fmt.Sprint(n == 0)
		case "Deployment":
			obj = &appsv1.Deployment{}
		case "StatefulSet":
			obj = &appsv1.StatefulSet{}
		default:
			return fmt.Errorf("unknown workload %s", key)
		}
		if stop {
			value = "0"
			if kind == "CronJob" {
				value = "true"
			}
		}
		if err := rd.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, obj); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return err
		}
		// A StatefulSet that deletes its claims when scaled down keeps them
		// while the restore holds it at zero; the start sets its policy back,
		// unless someone set another since.
		if set, ok := obj.(*appsv1.StatefulSet); ok {
			policy := set.Spec.PersistentVolumeClaimRetentionPolicy
			was := set.Annotations[annWhenScaled]
			var keep string
			switch {
			case stop && policy != nil && policy.WhenScaled == appsv1.DeletePersistentVolumeClaimRetentionPolicyType:
				keep = fmt.Sprintf(`{"metadata":{"annotations":{%q:%q}},"spec":{"persistentVolumeClaimRetentionPolicy":{"whenScaled":"Retain"}}}`,
					annWhenScaled, policy.WhenScaled)
			case !stop && was != "" && policy != nil && policy.WhenScaled == appsv1.RetainPersistentVolumeClaimRetentionPolicyType:
				keep = fmt.Sprintf(`{"metadata":{"annotations":{%q:null}},"spec":{"persistentVolumeClaimRetentionPolicy":{"whenScaled":%q}}}`, annWhenScaled, was)
			case !stop && was != "":
				keep = fmt.Sprintf(`{"metadata":{"annotations":{%q:null}}}`, annWhenScaled)
			}
			if keep != "" {
				if err := r.Patch(ctx, obj, client.RawPatch(types.MergePatchType, []byte(keep))); client.IgnoreNotFound(err) != nil {
					return err
				}
			}
		}
		if v, ok := chart[key]; ok && !stop {
			value = v
		} else if !stop && !ownsField(obj, restoreFieldManager, "f:spec", "f:"+field) {
			continue
		}
		patch := client.RawPatch(types.MergePatchType, []byte(fmt.Sprintf(`{"spec":{%q:%s}}`, field, value)))
		if err := r.Patch(ctx, obj, patch, client.FieldOwner(restoreFieldManager)); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

// ownsField reports whether manager owns the field at path.
func ownsField(obj client.Object, manager string, path ...string) bool {
	for _, mf := range obj.GetManagedFields() {
		if mf.Manager != manager || mf.FieldsV1 == nil {
			continue
		}
		var fields map[string]any
		if json.Unmarshal(mf.FieldsV1.GetRawBytes(), &fields) != nil {
			continue
		}
		for i, p := range path {
			next, ok := fields[p].(map[string]any)
			if !ok {
				break
			}
			if i == len(path)-1 {
				return true
			}
			fields = next
		}
	}
	return false
}

// releaseFailed returns why Flux could not deploy a Helm release of the
// app's current spec, or "": its last install or upgrade failed (Flux tries
// again later, E-243) or it stalled.
func releaseFailed(ctx context.Context, c client.Reader, ns string) (string, error) {
	var list unstructured.UnstructuredList
	list.SetGroupVersionKind(gvkHelmRelease.GroupVersion().WithKind("HelmReleaseList"))
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return "", err
	}
	for _, hr := range list.Items {
		suspended, _, _ := unstructured.NestedBool(hr.Object, "spec", "suspend")
		observed, _, _ := unstructured.NestedInt64(hr.Object, "status", "observedGeneration")
		if suspended || observed < hr.GetGeneration() {
			continue
		}
		conds, _, _ := unstructured.NestedSlice(hr.Object, "status", "conditions")
		for _, raw := range conds {
			cond, _ := raw.(map[string]any)
			if cond["type"] == "Released" && cond["status"] == "False" || cond["type"] == "Stalled" && cond["status"] == "True" {
				return fmt.Sprint(cond["message"]), nil
			}
		}
	}
	return "", nil
}

// suspendReleases suspends the app's Helm releases and reports whether Flux
// has seen it. Suspending does not stop a reconciliation that
// is already running (it may still upgrade the chart and bring workloads
// back); Flux records the generation it handled when that reconciliation
// ended, also for suspended releases, so a release whose observed
// generation reached the suspended spec has no reconciliation in flight.
func suspendReleases(ctx context.Context, r client.Client, ns string) (bool, error) {
	var list unstructured.UnstructuredList
	list.SetGroupVersionKind(gvkHelmRelease.GroupVersion().WithKind("HelmReleaseList"))
	if err := r.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return false, err
	}
	observed := true
	for i := range list.Items {
		hr := &list.Items[i]
		if err := r.Patch(ctx, hr, client.RawPatch(types.MergePatchType, []byte(`{"spec":{"suspend":true}}`))); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return false, err
		}
		if gen, _, _ := unstructured.NestedInt64(hr.Object, "status", "observedGeneration"); gen < hr.GetGeneration() {
			observed = false
		}
	}
	return observed, nil
}

// recoverDatabase replaces the app's database cluster with one recovered
// from the backup, archiving into a new WAL archive.
func (r *RestoreReconciler) recoverDatabase(ctx context.Context, rs *cellv1.Restore, app *cellv1.App) (bool, string, error) {
	ns := Namespace(app.Name)
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: dbCluster}, cluster)
	switch {
	case err == nil && cluster.GetAnnotations()[restoreAnnotation] == string(rs.UID):
		ready, msg, err := readyCondition(cluster)
		if ready || err != nil {
			return ready, msg, err
		}
		why := recoveryFailed(cluster, r.now())
		if why == "" && rs.Spec.At != nil {
			var failed error
			if why, failed = r.momentFailed(ctx, cluster, *rs.Spec.At); failed != nil {
				return false, "", failed
			}
		}
		if why != "" {
			return false, why, errRecoveryFailed
		}
		return false, msg, nil
	case err == nil:
		if cluster.GetDeletionTimestamp() == nil {
			if err := r.Delete(ctx, cluster); client.IgnoreNotFound(err) != nil {
				return false, "", err
			}
		}
		return false, "removing the current database", nil
	case !apierrors.IsNotFound(err):
		return false, "", err
	}
	// The old cluster's volumes must be gone before the new one claims them.
	var pvcs corev1.PersistentVolumeClaimList
	if err := r.List(ctx, &pvcs, client.InNamespace(ns), client.MatchingLabels{"cnpg.io/cluster": dbCluster}); err != nil {
		return false, "", err
	}
	if len(pvcs.Items) > 0 {
		return false, "waiting for the old database volumes to go", nil
	}
	// A copy's database archives nowhere (E-318): it has no backups, and
	// its key reads only.
	from := *rs.Status.Resolved.Database
	image, err := imageForArchive(PostgresImage, from.ServerName)
	if err != nil {
		return false, err.Error(), errRecoveryFailed
	}
	archive := ""
	if app.Backed() {
		archive = newServerName(r.now(), image)
	}
	if err := r.Create(ctx, recoveryDatabase(app, from, archive, string(rs.UID), rs.Spec.At)); err != nil && !apierrors.IsAlreadyExists(err) {
		return false, "", err
	}
	return false, "recovering the database", nil
}

// recoveryFailed says why a recovering database cluster will not become
// ready: CloudNativePG gave up on it, or it ran past recoveryDeadline.
func recoveryFailed(cluster *unstructured.Unstructured, now time.Time) string {
	if phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase"); phase == cnpgUnrecoverable {
		reason, _, _ := unstructured.NestedString(cluster.Object, "status", "phaseReason")
		return "CloudNativePG cannot recover the database: " + reason
	}
	if age := now.Sub(cluster.GetCreationTimestamp().Time); age > recoveryDeadline {
		return "the database was not recovered within " + cell.Took(recoveryDeadline)
	}
	return ""
}

// momentAttempts is how often a recovery to a moment may fail (E-609):
// CloudNativePG tries it again and again while the app stays stopped.
const momentAttempts = 3

// momentFailed says why the recovery to at will not finish once enough of
// its attempts failed.
func (r *RestoreReconciler) momentFailed(ctx context.Context, cluster *unstructured.Unstructured, at metav1.Time) (string, error) {
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{"cnpg.io/cluster": dbCluster, "cnpg.io/jobRole": "full-recovery"}); err != nil {
		return "", err
	}
	for i := range jobs.Items {
		// A job of the cluster before may not be collected yet.
		if j := &jobs.Items[i]; metav1.IsControlledBy(j, cluster) && j.Status.Failed >= momentAttempts {
			return cell.Failure{
				What: fmt.Sprintf("The recovery to %s failed %d times", at.UTC().Format(cell.Stamp), j.Status.Failed),
				Why:  "the database's archive has nothing from after that minute, or a part of it is damaged",
				Next: "Choose an earlier minute, or bring back a whole backup",
			}.String(), nil
		}
	}
	return "", nil
}

// sealScript commits once and waits until the archive has that commit.
const sealScript = `set -e
q() { psql -qAt -v ON_ERROR_STOP=1 -d postgres -c "$1"; }
q 'SELECT txid_current()' >/dev/null
f=$(q 'SELECT pg_walfile_name(pg_switch_wal())')
i=0
until [ "$(q "SELECT last_archived_wal >= '$f' FROM pg_stat_archiver")" = t ]; do
  i=$((i+1)); [ $i -le 30 ]; sleep 2
done`

// sealArchive closes the archive of the running database with a commit,
// before a restore replaces it (E-609). PostgreSQL ends a recovery to a
// minute at the first commit after it and fails when there is none, as
// after a minute in which the database wrote nothing more. A database that
// does not answer is restored all the same.
func (r *RestoreReconciler) sealArchive(ctx context.Context, app *cellv1.App) {
	ns := Namespace(app.Name)
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: dbCluster}, cluster)
	if err == nil && r.Run != nil {
		primary, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
		limited, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		_, err = r.Run(limited, ns, primary, "postgres", []string{"sh", "-c", sealScript}, 0)
	}
	if client.IgnoreNotFound(err) != nil {
		log.FromContext(ctx).Info("the database's archive was not closed with a commit: a restore to its last minutes may fail", "app", app.Name, "error", err)
	}
}

// missingClaim names a volume of the backup that the app does not have.
func missingClaim(b *cellv1.ResolvedBackup, present []string) string {
	if !b.ClaimsRecorded {
		return ""
	}
	for _, c := range b.Claims {
		if !slices.Contains(present, c) {
			return c
		}
	}
	return ""
}

func replicas(n *int32) int32 {
	if n == nil {
		return 1
	}
	return *n
}

func splitKey(key string) (kind, name string) {
	kind, name, _ = strings.Cut(key, "/")
	return kind, name
}

// backupReady reports whether the app's backup credentials and, with a
// database, its object store are in place and match the backup target.
func backupReady(ctx context.Context, c client.Reader, app *cellv1.App, t *backupTarget) (bool, error) {
	for _, want := range backupResources(app, t) {
		live := want.DeepCopyObject().(client.Object)
		if err := c.Get(ctx, client.ObjectKeyFromObject(want), live); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		switch w := want.(type) {
		case *corev1.Secret:
			for k, v := range w.StringData {
				if string(live.(*corev1.Secret).Data[k]) != v {
					return false, nil
				}
			}
		case *unstructured.Unstructured:
			for _, f := range []string{"destinationPath", "endpointURL"} {
				a, _, _ := unstructured.NestedString(w.Object, "spec", "configuration", f)
				b, _, _ := unstructured.NestedString(live.(*unstructured.Unstructured).Object, "spec", "configuration", f)
				if a != b {
					return false, nil
				}
			}
		}
	}
	return true, nil
}

// chartSettings reads what the Helm releases Flux last deployed in ns set
// for replicas and CronJob suspension, with Kubernetes' defaults where the
// chart sets nothing ("Deployment/web" -> "1", "CronJob/nightly" -> "false").
func chartSettings(ctx context.Context, c client.Reader, ns string) (map[string]string, error) {
	var list unstructured.UnstructuredList
	list.SetGroupVersionKind(gvkHelmRelease.GroupVersion().WithKind("HelmReleaseList"))
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	settings := map[string]string{}
	for _, hr := range list.Items {
		history, _, _ := unstructured.NestedSlice(hr.Object, "status", "history")
		if len(history) == 0 {
			continue
		}
		latest, _ := history[0].(map[string]any)
		storage, _, _ := unstructured.NestedString(hr.Object, "status", "storageNamespace")
		if storage == "" {
			storage = ns
		}
		var secret corev1.Secret
		key := client.ObjectKey{Namespace: storage, Name: fmt.Sprintf("sh.helm.release.v1.%v.v%v", latest["name"], latest["version"])}
		if err := c.Get(ctx, key, &secret); err != nil {
			return nil, fmt.Errorf("helm release of %s: %w", hr.GetName(), err)
		}
		manifest, err := releaseManifest(secret.Data["release"])
		if err != nil {
			return nil, fmt.Errorf("helm release %s: %w", key.Name, err)
		}
		dec := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(manifest), 4096)
		for {
			var obj map[string]any
			if err := dec.Decode(&obj); err == io.EOF {
				break
			} else if err != nil {
				return nil, fmt.Errorf("helm release %s: %w", key.Name, err)
			}
			u := unstructured.Unstructured{Object: obj}
			if obj == nil || (u.GetNamespace() != "" && u.GetNamespace() != ns) {
				continue
			}
			switch u.GetKind() {
			case "Deployment", "StatefulSet":
				n := int64(1)
				switch v, _, _ := unstructured.NestedFieldNoCopy(obj, "spec", "replicas"); v := v.(type) {
				case float64: // numbers decoded from JSON
					n = int64(v)
				case int64:
					n = v
				}
				settings[u.GetKind()+"/"+u.GetName()] = fmt.Sprint(n)
			case "CronJob":
				suspend, _, _ := unstructured.NestedBool(obj, "spec", "suspend")
				settings["CronJob/"+u.GetName()] = fmt.Sprint(suspend)
			}
		}
	}
	return settings, nil
}

// releaseManifest decodes a Helm release record (base64 of gzipped JSON).
func releaseManifest(data []byte) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return "", err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	var release struct {
		Manifest string `json:"manifest"`
	}
	if err := json.NewDecoder(zr).Decode(&release); err != nil {
		return "", err
	}
	return release.Manifest, nil
}
