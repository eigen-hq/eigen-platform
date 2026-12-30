package controller

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// backupPass is one look at one backup: the backup, its app and target as
// the look found them, and how the backup's state is written down.
type backupPass struct {
	*BackupReconciler
	b      *cellv1.Backup
	holder string

	// What load found; app is nil once it is gone.
	app    *cellv1.App
	target *backupTarget
	ns     string
}

func (r *BackupReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var b cellv1.Backup
	if err := r.Get(ctx, req.NamespacedName, &b); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	r.remember()
	p := &backupPass{BackupReconciler: r, b: &b, holder: "Backup/" + b.Name}
	return steps(ctx, p.leave, p.ended, p.load, p.begin, p.before, p.copyDatabase, p.copyVolumes)
}

// release lets go of the app and the target.
func (p *backupPass) release(ctx context.Context) error {
	if err := releaseApp(ctx, p, p.app, p.b.Spec.App, p.holder); err != nil {
		return err
	}
	return releaseGateway(ctx, p, apiReader(p.Reader, p), "backup/"+p.b.Name)
}

// end writes down how the backup went and lets go of the app.
func (p *backupPass) end(ctx context.Context, phase cellv1.RunPhase, msg string) (ctrl.Result, error) {
	// A started backup ends with the app's after hooks, also one that
	// failed: they undo what the before hooks did (E-402).
	if p.b.Status.Phase == cellv1.RunRunning && p.app != nil {
		failed, err := p.hooks(ctx, p.b, p.app, hookAfter)
		if err != nil {
			return ctrl.Result{}, err
		}
		if failed != "" && !p.b.Status.AsItIs {
			phase, msg = cellv1.RunFailed, msg+"; after hook "+failed
		}
	}
	p.b.Status.Phase, p.b.Status.Message, p.b.Status.CompletedAt = phase, msg, ptr(metav1.NewTime(p.now()))
	if err := p.Status().Update(ctx, p.b); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, p.release(ctx)
}

func (p *backupPass) fail(ctx context.Context, msg string) (ctrl.Result, error) {
	return p.end(ctx, cellv1.RunFailed, msg)
}

// stopped ends a backup that reached a time limit (E-520): it only reads
// the app, so nothing in it changed.
func (p *backupPass) stopped(ctx context.Context, why, evidence string) (ctrl.Result, error) {
	f := cell.TimedOut("The backup of "+cmp.Or(p.app.Spec.Title, p.app.Name), p.running(), why, "Nothing in the app changed", "Try again, or ask Ops")
	f.Raw = evidence
	return p.fail(ctx, f.String())
}

// failed ends a backup that started, as people read it (E-519).
func (p *backupPass) failed(ctx context.Context, why, raw string) (ctrl.Result, error) {
	state, err := p.lastGood(ctx, p.app)
	if err != nil {
		return ctrl.Result{}, err
	}
	return p.fail(ctx, cell.Failure{What: "The backup of " + cmp.Or(p.app.Spec.Title, p.app.Name) + " did not finish", Why: why, State: state,
		Next: "Back it up again from the app's page; if it fails again, ask an agent", Raw: raw}.String())
}

// running is how long the backup has run.
func (p *backupPass) running() time.Duration {
	if p.b.Status.StartedAt == nil {
		return 0
	}
	return p.now().Sub(p.b.Status.StartedAt.Time)
}

// waits writes down what a backup that has not started waits for.
func (p *backupPass) waits(ctx context.Context, why string) (ctrl.Result, error) {
	again := ctrl.Result{RequeueAfter: 5 * time.Second}
	if p.b.Status.Phase == cellv1.RunPending && p.b.Status.Message == why {
		return again, nil
	}
	p.b.Status.Phase, p.b.Status.Message = cellv1.RunPending, why
	return again, p.Status().Update(ctx, p.b)
}

// leave lets a deleted backup go, and holds a new one until it ended.
func (p *backupPass) leave(ctx context.Context) (ctrl.Result, error) {
	// Deleting a running backup cancels it. It holds the app until its job
	// is stopped, so nothing keeps copying data a restore could replace.
	if !p.b.DeletionTimestamp.IsZero() {
		if p.b.Status.Phase == cellv1.RunRunning {
			if stopped, err := p.cancel(ctx, p.b); err != nil || !stopped {
				return ctrl.Result{RequeueAfter: 2 * time.Second}, err
			}
			// What the before hooks did is undone also when the backup is
			// cancelled (E-402).
			var app cellv1.App
			if err := p.Get(ctx, client.ObjectKey{Name: p.b.Spec.App}, &app); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			} else if err == nil {
				if _, err := p.hooks(ctx, p.b, &app, hookAfter); err != nil {
					return ctrl.Result{}, err
				}
			}
		}
		p.forget(p.b.UID)
		if err := p.release(ctx); err != nil {
			return ctrl.Result{}, err
		}
		if controllerutil.RemoveFinalizer(p.b, backupFinalizer) {
			return ctrl.Result{}, p.Update(ctx, p.b)
		}
		return ctrl.Result{}, nil
	}
	if p.b.DeletionTimestamp.IsZero() && controllerutil.AddFinalizer(p.b, backupFinalizer) {
		return ctrl.Result{RequeueAfter: time.Second}, p.Update(ctx, p.b)
	}
	if p.b.Labels[labelAdopted] != "" && p.b.Status.Phase == "" {
		// Its status, which says it is done, follows (adopt).
		return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
	}
	return ctrl.Result{}, errNext
}

// ended lets go of what an ended backup held, undoes what its before hooks did
// in an app that did not run as it ended, and keeps its record.
func (p *backupPass) ended(ctx context.Context) (ctrl.Result, error) {
	if p.b.Status.Phase != cellv1.RunCompleted && p.b.Status.Phase != cellv1.RunFailed {
		return ctrl.Result{}, errNext
	}
	p.forget(p.b.UID)
	if err := p.release(ctx); err != nil {
		return ctrl.Result{}, err
	}
	if err := p.tidy(ctx); err != nil {
		return ctrl.Result{}, err
	}
	owes, err := undoLater(ctx, p, p.Exec, p.b.Spec.App, &p.b.Status.Hooks, p.now(), func() error { return p.Status().Update(ctx, p.b) })
	if err != nil {
		return ctrl.Result{}, err
	}
	res, err := p.listChanges(ctx, p.b)
	if err == nil && res.IsZero() {
		res, err = p.keep(ctx, p.b)
	}
	if owes {
		res = lookAgain(res)
	}
	return res, err
}

// tidy removes the Job of a backup that is complete: all it said is in the
// backup's record, and its log in the log store. A few hundred of them, each
// with its pod, are read again with every look at the cell's pods (E-1782).
// A Job that failed stays for whoever looks into it.
func (p *backupPass) tidy(ctx context.Context) error {
	if p.b.Status.Phase != cellv1.RunCompleted {
		return nil
	}
	var job batchv1.Job
	err := p.Get(ctx, client.ObjectKey{Namespace: Namespace(p.b.Spec.App), Name: jobName("backup", p.b.Name)}, &job)
	if err != nil || job.Labels[labelRun] != string(p.b.UID) || job.Status.CompletionTime == nil || job.DeletionTimestamp != nil {
		return client.IgnoreNotFound(err)
	}
	return client.IgnoreNotFound(p.Delete(ctx, &job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// load finds the backup's app and target.
func (p *backupPass) load(ctx context.Context) (ctrl.Result, error) {
	var app cellv1.App
	err := p.Get(ctx, client.ObjectKey{Name: p.b.Spec.App}, &app)
	if client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	if err == nil {
		p.app, p.ns = &app, Namespace(app.Name)
	}
	p.target, err = loadTarget(ctx, p)
	if err != nil {
		return ctrl.Result{}, err
	}
	if p.target == nil {
		return p.fail(ctx, cell.Failure{What: "The backup of " + p.b.Spec.App + " did not run", Why: "the cell has no backup target yet", State: "Nothing was copied",
			Next: "Set one under Backups"}.String())
	}
	if p.app == nil {
		if p.b.Status.Phase == cellv1.RunPending {
			return p.drop(ctx)
		}
		return p.fail(ctx, "app "+p.b.Spec.App+" does not exist")
	}
	return ctrl.Result{}, errNext
}

// drop forgets a backup that still waits while its app goes or pauses: the
// change that does it made one already, and one that failed would only alarm.
func (p *backupPass) drop(ctx context.Context) (ctrl.Result, error) {
	return ctrl.Result{}, client.IgnoreNotFound(p.Delete(ctx, p.b))
}

// begin starts a backup that waits, once nothing else holds the app or
// changes the target.
func (p *backupPass) begin(ctx context.Context) (ctrl.Result, error) {
	if p.b.Status.Phase != "" && p.b.Status.Phase != cellv1.RunPending {
		return ctrl.Result{}, errNext
	}
	if !p.app.DeletionTimestamp.IsZero() {
		return p.drop(ctx)
	}
	if p.app.Spec.OwnTrial() {
		// Its database archives nothing, so a backup would wait forever.
		return p.fail(ctx, "app "+p.app.Name+" is personal: the platform keeps no backups of it")
	}
	if p.app.Spec.CopyOf != nil {
		// Its key only reads its original's backups.
		return p.fail(ctx, "app "+p.app.Name+" is a copy of "+p.app.Spec.CopyOf.App+": the platform keeps no backups of it")
	}
	if p.outdated() {
		return p.drop(ctx)
	}
	if why, err := p.turn(ctx); err != nil {
		return ctrl.Result{}, err
	} else if why != "" {
		return p.waits(ctx, why)
	}
	// A backup does not run alongside a restore or change of the app:
	// it would copy data being replaced. A change's own backup runs
	// under that change's hold.
	// Nor while the target changes: it would write to two targets.
	if why, err := acquireGateway(ctx, p, apiReader(p.Reader, p), "backup/"+p.b.Name); err != nil {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	} else if why != "" {
		return p.waits(ctx, why)
	}
	ok, current, err := p.hold(ctx, p.b, p.app, p.holder)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ok {
		return p.waits(ctx, "waiting for "+current)
	}
	step := stepVolumes
	if p.app.Postgres() {
		step = "database"
	}
	p.b.Status.Phase, p.b.Status.StartedAt, p.b.Status.Message = cellv1.RunRunning, ptr(metav1.NewTime(p.now())), step
	// Now, not at the end: its own maintenance mode may look as if it did not run.
	p.b.Status.AsItIs = p.b.Spec.Reason == preChange && !isReady(p.app)
	p.began[p.b.UID] = p.now()
	return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.b)
}

// before runs the app's before hooks: its export, its maintenance mode.
func (p *backupPass) before(ctx context.Context) (ctrl.Result, error) {
	if failed, err := p.hooks(ctx, p.b, p.app, hookBefore); err != nil {
		return ctrl.Result{}, err
	} else if failed != "" && !p.b.Status.AsItIs {
		return p.fail(ctx, "before hook "+failed)
	}
	return ctrl.Result{}, errNext
}

// soon is how long to wait before looking again at something that has run for
// so long and tells nobody when it ends: most copies take seconds, and people
// wait for them (E-1237).
func soon(ran time.Duration) time.Duration {
	if ran < 2*time.Minute {
		return time.Second
	}
	return 5 * time.Second
}

// patience is how long the database may take to begin. One of an app that does
// not run is often down itself, and somebody waits to set it right.
func (p *backupPass) patience() time.Duration {
	if p.b.Status.AsItIs {
		return brokenWithin
	}
	return startWithin
}

// copyDatabase asks CloudNativePG for a base backup of the database.
func (p *backupPass) copyDatabase(ctx context.Context) (ctrl.Result, error) {
	if !p.app.Postgres() || p.b.Status.Database != nil && p.b.Status.Database.BackupID != "" {
		return ctrl.Result{}, errNext
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	if err := p.Get(ctx, client.ObjectKey{Namespace: p.ns, Name: dbCluster}, cluster); err != nil {
		return ctrl.Result{}, err
	}
	// Neither waits here (E-1050): the change that gives a database its room
	// waits for this backup, and a paused archive for the target.
	what := "The backup of " + cmp.Or(p.app.Spec.Title, p.app.Name) + " did not run"
	if cell.RanFull(cluster) {
		return p.fail(ctx, cell.Failure{What: what, Why: "its database ran out of room and stopped",
			State: "It gets more room and starts again by itself", Next: "The next backup follows once it runs"}.String())
	}
	if paused := cell.PausedAt(cluster); !paused.IsZero() {
		state, err := p.lastGood(ctx, p.app)
		if err != nil {
			return ctrl.Result{}, err
		}
		return p.fail(ctx, cell.Failure{What: what,
			Why:   "the backup target took nothing, so on " + paused.UTC().Format(cell.Stamp) + " its database stopped collecting changes for it, to stay within its room",
			State: state, Next: "You need not do anything here: the backups go on by themselves once the target passes its check"}.String())
	}
	// The App reconciler is enabling archiving, or the database has yet
	// to restart with it.
	sn := serverName(cluster)
	missing, err := archiverMissing(ctx, p, p.ns, dbCluster)
	if err != nil {
		return ctrl.Result{}, err
	}
	if sn == "" || missing || cluster.GetAnnotations()[cell.VersionMoving] != "" {
		if p.running() > p.patience() {
			return p.stopped(ctx, "the database's archive was not switched on", "")
		}
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	// The backup is bound to the cluster and WAL archive it was asked
	// of; a restore may replace the cluster before CloudNativePG runs it.
	pg := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Backup",
		"metadata": map[string]any{"name": p.b.Name, "namespace": p.ns, "labels": toAny(labels(p.app)),
			"annotations": map[string]any{annotationCluster: string(cluster.GetUID()), annotationServer: sn}},
		"spec": map[string]any{
			"cluster": map[string]any{"name": dbCluster}, "method": "plugin",
			"pluginConfiguration": map[string]any{"name": barmanPlugin},
		},
	}}
	if ok, err := ensureChild(ctx, p, pg, string(p.b.UID)); err != nil || !ok {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	}
	return p.databaseCopied(ctx, pg)
}

// databaseCopied reads how far the database is with its backup.
func (p *backupPass) databaseCopied(ctx context.Context, pg *unstructured.Unstructured) (ctrl.Result, error) {
	phase, _, _ := unstructured.NestedString(pg.Object, "status", "phase")
	switch phase {
	case "completed":
		id, _, _ := unstructured.NestedString(pg.Object, "status", "backupId")
		from, _, _ := unstructured.NestedString(pg.Object, "status", "pluginMetadata", "clusterUID")
		a := pg.GetAnnotations()
		if from == "" || from != a[annotationCluster] || a[annotationServer] == "" {
			return p.fail(ctx, "database backup "+id+" is not of the database it was asked of (replaced during the backup?)")
		}
		// The database may have changed its archive since, for a move to a new
		// major version or back (E-1431): then nobody would find the copy.
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(gvkCluster)
		if err := p.Get(ctx, client.ObjectKey{Namespace: p.ns, Name: dbCluster}, cluster); err != nil {
			return ctrl.Result{}, err
		}
		if now := serverName(cluster); now != "" && now != a[annotationServer] {
			return ctrl.Result{RequeueAfter: time.Second}, client.IgnoreNotFound(p.Delete(ctx, pg))
		}
		p.b.Status.Database = &cellv1.DatabaseBackup{ServerName: a[annotationServer], BackupID: id}
		p.b.Status.Message = stepVolumes
		return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.b)
	case "failed":
		msg, _, _ := unstructured.NestedString(pg.Object, "status", "error")
		return p.failed(ctx, "the copy of its database failed", msg)
	default:
		// Once: a copy the question does not find goes on as it did.
		if !p.again[p.b.UID] && p.lostEnd(ctx, pg) {
			if err := p.Delete(ctx, pg); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
			p.again[p.b.UID] = true
			return ctrl.Result{RequeueAfter: time.Second}, nil
		}
		// The database starts its backup soon, and ends it within the
		// ceiling of a copy; past either it goes (E-520).
		why := ""
		switch {
		case (phase == "" || phase == "pending") && p.now().Sub(pg.GetCreationTimestamp().Time) > p.patience():
			why = "the database did not start its backup within " + cell.Took(p.patience())
		case p.running() > copyLimit:
			why = "the backup of the database ran longer than its limit of " + cell.Took(copyLimit)
		}
		if why == "" {
			// Nothing tells the operator when it ends (E-1237).
			if p.running() < askAfter {
				return ctrl.Result{RequeueAfter: soon(p.running())}, nil
			}
			return ctrl.Result{RequeueAfter: askEvery}, nil
		}
		if err := p.Delete(ctx, pg); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		msg, _, _ := unstructured.NestedString(pg.Object, "status", "error")
		return p.stopped(ctx, why, strings.TrimSpace(cmp.Or(msg, "phase "+cmp.Or(phase, "none"))))
	}
}

// volumesJob is the job that copies the volumes, the bucket and the dump,
// and the machine it runs on. restic forgets in it, before its copy, with
// the app's retention: the newest snapshot always stays (E-174, E-268).
func (p *backupPass) volumesJob(ctx context.Context) (*batchv1.Job, string, error) {
	claims, err := dataClaims(ctx, p, p.app)
	if err != nil {
		return nil, "", err
	}
	// The app keeps running and its volumes attached.
	node, err := claimNode(ctx, p, Namespace(p.app.Name), claims)
	if err != nil {
		return nil, "", err
	}
	var dbServer, dbBackup string
	if d := p.b.Status.Database; d != nil {
		dbServer, dbBackup = d.ServerName, d.BackupID
	}
	keeps, err := p.retained(ctx)
	if err != nil {
		return nil, "", err
	}
	job := resticJob(p.app, p.ResticImage, jobName("backup", p.b.Name), backupScript, claims, true, append([]corev1.EnvVar{
		{Name: "BACKUP", Value: p.b.Name},
		{Name: "DB_SERVER", Value: dbServer},
		{Name: "DB_BACKUP", Value: dbBackup},
		{Name: "CLAIMS", Value: strings.Join(claims, " ")},
	}, keeps...)...)
	// The app as any cell installs it, so a new cell that finds the backup
	// brings the app back as it was (E-522).
	if manifest, err := cell.AppManifest(p.app); err != nil {
		return nil, "", err
	} else if len(manifest) <= maxManifestEnv {
		job.Spec.Template.Spec.Containers[0].Env = append(job.Spec.Template.Spec.Containers[0].Env, corev1.EnvVar{Name: "MANIFEST", Value: literal(string(manifest))})
	}
	if p.app.Spec.Needs.Bucket && p.app.Spec.Owner == "" {
		withBucket(job, p.ResticImage, p.RcloneImage, false, 0)
	}
	if p.app.MySQL() {
		withDump(job, p.app, false)
	}
	if err := withKeys(ctx, apiReader(p.Reader, p), job, p.app, "restic"); err != nil {
		return nil, "", err
	}
	onNode(&job.Spec.Template.Spec, node)
	limited(job, copyLimit, true, false)
	job.Labels = runLabels(job.Labels, labelBackup, p.b.Name)
	return job, node, nil
}

// retained tells the job what it keeps: the days of the retention, the
// backups it keeps beyond them, those the cell knows as kept, and whether it
// prunes.
func (p *backupPass) retained(ctx context.Context) ([]corev1.EnvVar, error) {
	// forget keeps the snapshots and records of the app's newest completed
	// backups it keeps however old (E-268), the newest of which may be all
	// it has while newer ones fail after their snapshot, and of the backups
	// its unfinished restores bring back, also those waiting for approval:
	// they read them after this one. forget runs before the copy, so this list is seconds old by then.
	var keep []string
	var all cellv1.BackupList
	if err := p.List(ctx, &all); err != nil {
		return nil, err
	}
	days, copies, err := retention(ctx, p, p.app)
	if err != nil {
		return nil, err
	}
	for _, c := range keptCopies(all.Items, p.app.Name, copies) {
		keep = append(keep, c.Name)
	}
	sources, err := restoreSources(ctx, p, p.app.Name)
	if err != nil {
		return nil, err
	}
	// And those kept beyond the retention, by the wish: the list in the
	// target follows (E-403). The job keeps the listed ones too and
	// reports those the cell has no record of.
	keeps, known := keptNames(all.Items, p.app.Name)
	keep = append(append(keep, sources...), keeps...)
	// After a failed backup the copy prunes: one the watchdog stopped may
	// have left parts behind (E-520).
	prune := ""
	if last := lastEnded(all.Items, p.app.Name, p.b.Name); last != nil && last.Status.Phase == cellv1.RunFailed {
		prune = "1"
	}
	// A change waits for its backup: the mending is for the next one.
	mend := ""
	if p.b.Spec.Reason != preChange && damaged(p.app, all.Items, p.b.Name) {
		mend = "1"
	}
	return []corev1.EnvVar{
		{Name: "MEND", Value: mend},
		{Name: "READ", Value: "--read-data"},
		{Name: "KEEP_DAYS", Value: strconv.Itoa(days)},
		{Name: "KEEP_BACKUPS", Value: strings.Join(keep, " ")},
		{Name: "KNOWN", Value: strings.Join(known, " ")},
		{Name: "PRUNE", Value: prune},
	}, nil
}

// packsMissing is what a prune says that misses files at the target.
const packsMissing = "packs from index missing"

// preChange is the reason of the backup a change takes before it starts,
// onSchedule that of the usual one.
const (
	preChange  = "pre-change"
	onSchedule = "scheduled"
)

// damaged tells whether something at the backup target that the app's copies
// need is gone or not as written, and no copy looked after it since (E-1064):
// the restore test did not get the data back, or the cleanup of the backup
// before name missed files.
func damaged(app *cellv1.App, backups []cellv1.Backup, name string) bool {
	if last := lastEnded(backups, app.Name, name); last != nil && strings.Contains(last.Status.Message, packsMissing) {
		return true
	}
	return cell.FilesNotBack(app.Status.RestoreTest) && !slices.ContainsFunc(backups, func(b cellv1.Backup) bool {
		return b.Spec.App == app.Name && b.Name != name && b.Status.Phase == cellv1.RunCompleted && b.Spec.Reason != preChange &&
			b.CreationTimestamp.After(app.Status.RestoreTest.At.Time)
	})
}

// copyVolumes runs the job that copies the volumes.
func (p *backupPass) copyVolumes(ctx context.Context) (ctrl.Result, error) {
	job, node, err := p.volumesJob(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	if ok, err := ensureChild(ctx, p, job, string(p.b.UID)); err != nil || !ok {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	}
	if stale, err := p.staleJob(ctx, job, node); err != nil || stale {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	}
	done, out, jobErr := jobResult(ctx, p, job)
	if jobErr != nil && !done {
		return ctrl.Result{}, jobErr
	}
	if !done {
		// A pod that never started touched nothing: its Job goes, so it
		// cannot start later under a restore (E-520).
		why, raw, err := notStarted(ctx, apiReader(p.Reader, p), job, p.now())
		if err == nil && why == "" {
			err = p.sayWhy(ctx, job)
		}
		if err != nil || why == "" {
			return ctrl.Result{RequeueAfter: soon(p.running())}, err
		}
		if err := p.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		return p.stopped(ctx, why, raw)
	}
	return p.copied(ctx, job, out, jobErr)
}

// sayWhy tells on the backup why its copy has not started yet, and which step
// it is at once it has (E-1257).
func (p *backupPass) sayWhy(ctx context.Context, job *batchv1.Job) error {
	says := stepVolumes
	if job.Status.StartTime != nil && p.now().Sub(job.Status.StartTime.Time) >= sayWhyAfter {
		why, raw, err := unstarted(ctx, apiReader(p.Reader, p), job)
		if err != nil {
			return err
		}
		if why != "" {
			says = "It has not started yet: " + why
			if raw != "" {
				says += " Details: " + raw
			}
		}
	}
	if p.b.Status.Message == says {
		return nil
	}
	p.b.Status.Message = says
	return p.Status().Update(ctx, p.b)
}

// copied reads the job's report and ends the backup.
func (p *backupPass) copied(ctx context.Context, job *batchv1.Job, out string, jobErr error) (ctrl.Result, error) {
	// The watchdog's line goes before the snapshot is read: a copy that
	// stopped in its prune is complete.
	out, _, _ = cutStalled(out)
	hit, err := timeLimit(ctx, apiReader(p.Reader, p), p.Tail, job)
	if err != nil {
		return ctrl.Result{}, err
	}
	// The records of the snapshots the job's forgets removed go, also when
	// its copy failed after. The job reports its snapshot before it
	// prunes: a prune that failed or was stopped leaves the data safe and
	// the backup complete (E-174).
	if err := p.pruneRecords(ctx, p.b.Spec.App, job); err != nil {
		return ctrl.Result{}, err
	}
	_, rest := removedLine(out)
	if kept, _ := keptLines(rest); len(kept) > 0 {
		if err := p.adopt(ctx, p.app, kept); err != nil {
			return ctrl.Result{}, err
		}
	}
	snap, pruneErr, err := backupResult(out)
	if err != nil && hit != nil {
		return p.stopped(ctx, hit.Why, hit.Evidence)
	}
	if err != nil {
		if jobErr != nil {
			_, rest := removedLine(out)
			err = fmt.Errorf("job %s failed: %s", job.Name, strings.TrimSpace(rest))
		}
		return p.failed(ctx, "the copy of its files failed", err.Error())
	}
	// What the snapshot holds, not what the app has now.
	p.b.Status.VolumesSnapshot, p.b.Status.Claims = snap.ID, snap.tags("claim")
	p.b.Status.ClaimsRecorded = snap.tag("claims") == "recorded"
	p.b.Status.Bucket = snap.tag("bucket") != ""
	p.b.Status.Dump = snap.tag("dump")
	p.b.Status.Keys = snap.tag("keys") == "recorded"
	msg := cell.Count(len(p.b.Status.Claims), "volume")
	if p.b.Status.Dump != "" {
		msg += ", the database"
	}
	if p.b.Status.Bucket {
		msg += " and the bucket"
	}
	if snap.mended > 0 {
		msg += "; damage in " + cell.Count(snap.mended, "file") + " at the backup target mended with what the app still has"
	}
	left := pruneErr
	switch {
	case left != "":
	case hit != nil:
		left = hit.Why
	case jobErr != nil:
		left = "job " + job.Name + " failed"
	}
	if left != "" {
		msg += "; copies past their time were not all cleaned up, a later backup goes on with it" + cell.CauseDetails + left
	}
	return p.end(ctx, cellv1.RunCompleted, msg)
}
