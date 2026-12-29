package controller

import (
	"context"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// BackupReconciler runs a Backup: database base backup first, then a restic
// snapshot of the volumes tagged with the database backup's coordinates.
type BackupReconciler struct {
	client.Client
	// Reader reads the backup gateway's lock past the cache.
	Reader      client.Reader
	ResticImage string
	// RcloneImage copies an app's bucket into its backup (E-300).
	RcloneImage string
	// BarmanImage marks a kept backup's base backup (E-403).
	BarmanImage string
	// Exec runs the app's backup hooks in its pods (E-402).
	Exec Exec
	// Tail reads the last log lines of a Job stopped at a time limit
	// (E-520); nil: none.
	Tail TailLogs
	Now  func() time.Time

	// What the operator remembers of the backups under way, by their UIDs:
	// when it let one begin, since when its database says it copies and does
	// not, and whether it asked for that copy a second time. One worker, so no
	// lock.
	began, quiet map[types.UID]time.Time
	again        map[types.UID]bool
}

// remember makes room for what the operator remembers.
func (r *BackupReconciler) remember() {
	if r.began == nil {
		r.began, r.quiet, r.again = map[types.UID]time.Time{}, map[types.UID]time.Time{}, map[types.UID]bool{}
	}
}

// forget drops what the operator remembers of a backup that is over.
func (r *BackupReconciler) forget(uid types.UID) {
	delete(r.began, uid)
	delete(r.quiet, uid)
	delete(r.again, uid)
}

// hooks runs the app's hooks of when for the backup, each result kept on it.
func (r *BackupReconciler) hooks(ctx context.Context, b *cellv1.Backup, app *cellv1.App, when string) (string, error) {
	var later owed
	if when == hookAfter {
		later = undoes(app, b.Status.Hooks)
	}
	return runHooks(ctx, r, r.Exec, app, when, &b.Status.Hooks, r.now(), later, func() error { return r.Status().Update(ctx, b) })
}

func (r *BackupReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&cellv1.Backup{}).WithOptions(withHooks).
		Watches(&batchv1.Job{}, byRunLabel(labelBackup)).
		Watches(&batchv1.Job{}, byRunLabel(labelKeep)).
		Complete(r)
}

func (r *BackupReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// pruneRecords removes the app's backups whose snapshots the job's forgets
// removed, by the IDs its pods reported and nothing else: every pod's, as a
// retry forgets on and the first pod's IDs are only in its own message. A
// record whose snapshot went without that word stays listed; restoring it
// fails at the lookup, before the app stops (E-174).
func (r *BackupReconciler) pruneRecords(ctx context.Context, app string, job *batchv1.Job) error {
	pods, err := jobPods(ctx, r, job)
	if err != nil {
		return err
	}
	var removed []string
	for _, p := range pods {
		for _, st := range p.Status.ContainerStatuses {
			if t := st.State.Terminated; t != nil {
				ids, _ := removedLine(t.Message)
				removed = append(removed, ids...)
			}
		}
	}
	if len(removed) == 0 {
		return nil
	}
	var all cellv1.BackupList
	if err := r.List(ctx, &all); err != nil {
		return err
	}
	for i := range all.Items {
		o := &all.Items[i]
		if o.Spec.App != app || !slices.Contains(removed, o.Status.VolumesSnapshot) {
			continue
		}
		if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

// lastEnded is the app's backup other than name that ended last, if any.
func lastEnded(backups []cellv1.Backup, app, name string) *cellv1.Backup {
	var last *cellv1.Backup
	for i := range backups {
		b := &backups[i]
		if b.Spec.App == app && b.Name != name && b.Status.CompletedAt != nil &&
			(last == nil || b.Status.CompletedAt.After(last.Status.CompletedAt.Time)) {
			last = b
		}
	}
	return last
}

// backupFinalizer keeps a running backup until it ended.
var backupFinalizer = cellv1.GroupVersion.Group + "/backup"

// Annotations binding a CloudNativePG backup to its cluster and archive.
var (
	annotationCluster = cellv1.GroupVersion.Group + "/cluster-uid"
	annotationServer  = cellv1.GroupVersion.Group + "/server-name"
)

// hold makes the backup the app's running operation, or confirms that it
// is the backup of the change holding the app.
func (r *BackupReconciler) hold(ctx context.Context, b *cellv1.Backup, app *cellv1.App, holder string) (bool, string, error) {
	if kind, name, _ := strings.Cut(app.Annotations[lockKey], "/"); kind == "ChangeRequest" {
		var cr cellv1.ChangeRequest
		err := r.Get(ctx, client.ObjectKey{Name: name}, &cr)
		if client.IgnoreNotFound(err) != nil {
			return false, "", err
		}
		if err == nil && cr.Status.Phase == cellv1.RunRunning && cr.Spec.App == app.Name &&
			cr.Status.Backup == b.Name && b.Labels[labelRun] == string(cr.UID) {
			return true, app.Annotations[lockKey], nil
		}
	}
	return acquireApp(ctx, r, app, holder)
}

// cancel stops a running backup: its database backup is dropped and its
// job deleted. It reports true once no pod of the job runs anymore.
func (r *BackupReconciler) cancel(ctx context.Context, b *cellv1.Backup) (bool, error) {
	ns := Namespace(b.Spec.App)
	pg := &unstructured.Unstructured{}
	pg.SetGroupVersionKind(gvkCNPGBackup)
	pg.SetNamespace(ns)
	pg.SetName(b.Name)
	if err := r.Delete(ctx, pg); client.IgnoreNotFound(err) != nil && !apimeta.IsNoMatchError(err) {
		return false, err
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: jobName("backup", b.Name)}}
	err := r.Get(ctx, client.ObjectKeyFromObject(job), job)
	if err == nil {
		// Foreground: the job goes only after its pods are gone.
		if job.DeletionTimestamp == nil {
			err = r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground))
		}
		return false, client.IgnoreNotFound(err)
	}
	if !apierrors.IsNotFound(err) {
		return false, err
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(ns), client.MatchingLabels{"job-name": job.Name}); err != nil {
		return false, err
	}
	for _, p := range pods.Items {
		if p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed {
			return false, nil
		}
	}
	return true, nil
}

// lastGood says the state a failed backup of app leaves: the app runs on,
// and since when its newest backup holds its data.
func (r *BackupReconciler) lastGood(ctx context.Context, app *cellv1.App) (string, error) {
	var all cellv1.BackupList
	if err := r.List(ctx, &all); err != nil {
		return "", err
	}
	var newest time.Time
	for _, b := range all.Items {
		if b.Spec.App == app.Name && b.Status.Phase == cellv1.RunCompleted && b.Status.CompletedAt != nil && b.Status.CompletedAt.After(newest) {
			newest = b.Status.CompletedAt.Time
		}
	}
	if newest.IsZero() {
		return "The app runs as before, and it has no backup yet", nil
	}
	return "The app runs as before; its newest backup, from " + newest.UTC().Format(cell.Stamp) + ", holds its data", nil
}
