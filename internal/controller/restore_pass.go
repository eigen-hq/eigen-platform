package controller

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// restoreAgain looks again at once at what a restore waits for while the app
// stands still: a pod or a database that goes or comes tells nobody (E-1237).
// restoreLater is for what tells the restore itself, or may take long.
var (
	restoreAgain = ctrl.Result{RequeueAfter: time.Second}
	restoreLater = ctrl.Result{RequeueAfter: 5 * time.Second}
)

// restorePass is one look at one restore: the restore, its app and target
// as the look found them, and how the restore's state is written down.
type restorePass struct {
	*RestoreReconciler
	rs *cellv1.Restore
	// holder holds the app. A rollback runs under its change's hold on the
	// app; it is released by the change. Other restores hold the app themselves.
	holder string

	// What load found.
	app    *cellv1.App
	ns     string
	target *backupTarget
	// removing: the app is just being removed.
	removing bool
	// move: the app moves off a machine that is gone (E-229). noBackup: it
	// has none to bring back, so its lost volumes start empty.
	move, noBackup bool

	// found is the backup the lookup came to, claims the volumes to fill.
	found  *cellv1.ResolvedBackup
	claims []string
}

func (r *RestoreReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var rs cellv1.Restore
	if err := r.Get(ctx, req.NamespacedName, &rs); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	p := &restorePass{RestoreReconciler: r, rs: &rs, holder: "Restore/" + rs.Name}
	if rs.Spec.Change != "" {
		p.holder = "ChangeRequest/" + rs.Spec.Change
	}
	return steps(ctx, p.leave, p.ended, p.load, p.begin, p.sameApp, p.step)
}

// step runs the step the restore is at.
func (p *restorePass) step(ctx context.Context) (ctrl.Result, error) {
	switch p.rs.Status.Step {
	case stepLookup:
		return steps(ctx, p.findLost, p.findBackup, p.checkBackup)
	case stepCheck:
		return p.checkArchive(ctx)
	case stepStop:
		return p.stopApp(ctx)
	case stepKeys:
		return p.putKeys(ctx)
	case stepVolumes:
		return steps(ctx, p.findClaims, p.fillVolumes)
	case stepDatabase:
		return p.bringDatabase(ctx)
	case stepStart:
		return p.startApp(ctx)
	}
	return p.fail(ctx, "unknown step "+p.rs.Status.Step)
}

// release lets go of the target, and of the app unless a change holds it.
func (p *restorePass) release(ctx context.Context) error {
	if err := releaseGateway(ctx, p, apiReader(p.Reader, p), "restore/"+p.rs.Name); err != nil || p.rs.Spec.Change != "" {
		return err
	}
	return releaseApp(ctx, p, p.app, p.rs.Spec.App, p.holder)
}

// end writes down how the restore went and lets go of the app.
func (p *restorePass) end(ctx context.Context, phase cellv1.RunPhase, msg string) (ctrl.Result, error) {
	p.rs.Status.Phase, p.rs.Status.Message, p.rs.Status.CompletedAt = phase, msg, ptr(metav1.NewTime(p.now()))
	if err := p.Status().Update(ctx, p.rs); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, p.release(ctx)
}

func (p *restorePass) fail(ctx context.Context, msg string) (ctrl.Result, error) {
	return p.end(ctx, cellv1.RunFailed, msg)
}

func (p *restorePass) complete(ctx context.Context, msg string) (ctrl.Result, error) {
	return p.end(ctx, cellv1.RunCompleted, msg)
}

// next writes down the step that follows.
func (p *restorePass) next(ctx context.Context, step, msg string) (ctrl.Result, error) {
	p.rs.Status.Step, p.rs.Status.Message = step, msg
	return ctrl.Result{RequeueAfter: time.Second}, p.Status().Update(ctx, p.rs)
}

// waits writes down what a restore that has not started waits for.
func (p *restorePass) waits(ctx context.Context, why string) (ctrl.Result, error) {
	if p.rs.Status.Phase == cellv1.RunPending && p.rs.Status.Message == why {
		return restoreLater, nil
	}
	p.rs.Status.Phase, p.rs.Status.Message = cellv1.RunPending, why
	return restoreLater, p.Status().Update(ctx, p.rs)
}

// leave lets a deleted restore go, and holds a new one until it ended.
func (p *restorePass) leave(ctx context.Context) (ctrl.Result, error) {
	// A started restore is not given up halfway: deleting it waits until it
	// ended, the app stays paused meanwhile. Pending or ended restores go.
	if !p.rs.DeletionTimestamp.IsZero() && p.rs.Status.Phase != cellv1.RunRunning {
		if err := p.release(ctx); err != nil {
			return ctrl.Result{}, err
		}
		if controllerutil.RemoveFinalizer(p.rs, restoreFinalizer) {
			return ctrl.Result{}, p.Update(ctx, p.rs)
		}
		return ctrl.Result{}, nil
	}
	if p.rs.DeletionTimestamp.IsZero() && controllerutil.AddFinalizer(p.rs, restoreFinalizer) {
		return ctrl.Result{RequeueAfter: time.Second}, p.Update(ctx, p.rs)
	}
	return ctrl.Result{}, errNext
}

// ended lets go of the app once more: the restore may have ended without.
func (p *restorePass) ended(ctx context.Context) (ctrl.Result, error) {
	if p.rs.Status.Phase == cellv1.RunCompleted || p.rs.Status.Phase == cellv1.RunFailed {
		return ctrl.Result{}, p.release(ctx)
	}
	return ctrl.Result{}, errNext
}

// load finds the restore's target and app.
func (p *restorePass) load(ctx context.Context) (ctrl.Result, error) {
	var err error
	p.target, err = loadTarget(ctx, p)
	if err != nil {
		return ctrl.Result{}, err
	}
	p.move = p.rs.Spec.Machine != ""
	if p.target == nil && !p.move {
		return p.fail(ctx, "the cell has no backup target")
	}
	p.app = &cellv1.App{}
	if err := p.Get(ctx, client.ObjectKey{Name: p.rs.Spec.App}, p.app); err != nil {
		if apierrors.IsNotFound(err) {
			return p.fail(ctx, "app "+p.rs.Spec.App+" does not exist; install it first")
		}
		return ctrl.Result{}, err
	}
	p.removing = !p.app.DeletionTimestamp.IsZero()
	// A move brings back what a backup has. With no target, or for a
	// personal app (E-189), there is none: the lost volumes start empty.
	p.noBackup = p.move && (p.target == nil || !p.app.Backed())
	p.ns = Namespace(p.app.Name)
	return ctrl.Result{}, errNext
}

// begin starts a restore that waits: once the app is set up, nothing else
// holds it and the target stays.
func (p *restorePass) begin(ctx context.Context) (ctrl.Result, error) {
	if p.rs.Status.Phase != "" && p.rs.Status.Phase != cellv1.RunPending {
		return ctrl.Result{}, errNext
	}
	if p.removing {
		return p.fail(ctx, "app "+p.app.Name+" is being removed")
	}
	// Until the app reached its workload once, its namespace, backup
	// credentials and volumes may not exist yet, and a running restore
	// would keep the app from creating them.
	if apimeta.FindStatusCondition(p.app.Status.Conditions, condWorkload) == nil {
		return p.waits(ctx, "waiting for the app to be set up")
	}
	// One that moves in gets at least its keys and settings; its copy has no
	// backup to wait for.
	if !p.app.HasData() && (p.rs.Name != fillName(p.app) || p.app.Spec.CopyOf != nil) {
		return p.fail(ctx, "app "+p.app.Name+" has no data to restore")
	}
	// The app writes its backup credentials; a restore that paused it
	// before they match the target would wait for them forever.
	if !p.noBackup {
		if ok, err := backupReady(ctx, p, p.app, p.target); err != nil {
			return restoreAgain, err
		} else if !ok {
			return p.waits(ctx, "getting the key to the app's backups")
		}
	}
	if ok, err := p.ofChange(ctx); err != nil {
		return ctrl.Result{}, err
	} else if !ok {
		return p.fail(ctx, "not a rollback of change "+p.rs.Spec.Change+": that change is not running on "+p.app.Name+" or names another restore")
	}
	if p.move {
		if res, err := p.beginMove(ctx); !errors.Is(err, errNext) {
			return res, err
		}
	}
	// Not while the target changes: the restore would read from one and
	// the app's next backup write to the other.
	if why, err := acquireGateway(ctx, p, apiReader(p.Reader, p), "restore/"+p.rs.Name); err != nil {
		return restoreAgain, err
	} else if why != "" {
		return p.waits(ctx, why)
	}
	ok, current, err := acquireApp(ctx, p, p.app, p.holder)
	if err == nil && !ok && p.rs.Name == fillName(p.app) {
		ok, err = fillsUnder(ctx, p, p.app, current)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ok {
		return p.waits(ctx, "waiting for "+current)
	}
	// The cell's own try goes only over data no restore brought back since:
	// somebody may have been quicker (E-1051).
	if p.rs.Labels[labelAgain] != "" {
		var restores cellv1.RestoreList
		if err := apiReader(p.Reader, p).List(ctx, &restores); err != nil {
			return ctrl.Result{}, err
		}
		if len(brokenRestores(restores.Items, p.app)) == 0 {
			return p.complete(ctx, "nothing was restored: "+p.app.Called()+" has its data again already")
		}
	}
	p.rs.Status.Phase, p.rs.Status.StartedAt, p.rs.Status.AppUID = cellv1.RunRunning, ptr(metav1.NewTime(p.now())), string(p.app.UID)
	return p.next(ctx, stepLookup, "finding the backup")
}

// ofChange reports whether the change this restore rolls back, if any, runs
// and asked for it.
func (p *restorePass) ofChange(ctx context.Context) (bool, error) {
	if p.rs.Spec.Change == "" {
		return true, nil
	}
	var parent cellv1.ChangeRequest
	if err := p.Get(ctx, client.ObjectKey{Name: p.rs.Spec.Change}, &parent); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return parent.Spec.App == p.app.Name && parent.Status.Phase == cellv1.RunRunning &&
		parent.Status.Restore == p.rs.Name && p.rs.Labels[labelRun] == string(parent.UID), nil
}

// beginMove checks that a move still stands and has somewhere to go.
func (p *restorePass) beginMove(ctx context.Context) (ctrl.Result, error) {
	// A move whose declaration no longer stands (the machine came
	// back, or was declared gone again) touches nothing.
	gone, err := goneDown(ctx, apiReader(p.Reader, p))
	if err != nil {
		return ctrl.Result{}, err
	}
	if !moveDeclared(gone, p.rs) {
		return p.complete(ctx, "nothing was moved: the declaration of "+p.rs.Spec.Machine+" as gone that made this move no longer stands")
	}
	// A backup of the app would wait forever for its lost volume,
	// and a target switch waits for that backup: a move cancels it
	// first (deleting a running backup cancels it).
	if current := p.app.Annotations[lockKey]; strings.HasPrefix(current, "Backup/") {
		active, err := operationActive(ctx, p, current)
		if err == nil && active {
			err = client.IgnoreNotFound(p.Delete(ctx, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: strings.TrimPrefix(current, "Backup/")}}))
		}
		if err != nil {
			return ctrl.Result{}, err
		}
	}
	// The app's pods run only on machines it may run on (E-350).
	if at := p.app.Spec.Placement; len(p.app.Spec.Architectures) == 1 || at.Site != "" || at.Sensitive {
		n, err := cell.Machines(ctx, apiReader(p.Reader, p), &p.app.Spec)
		if err != nil {
			return restoreAgain, err
		}
		if n == 0 {
			return p.waits(ctx, "waiting for a ready machine the app may run on (its architecture, site and trust) to move to")
		}
	}
	return ctrl.Result{}, errNext
}

// sameApp ends a restore whose app was replaced or goes before its data is
// touched.
func (p *restorePass) sameApp(ctx context.Context) (ctrl.Result, error) {
	if p.rs.Status.AppUID != string(p.app.UID) {
		return p.fail(ctx, "app "+p.app.Name+" was removed and reinstalled while the restore ran")
	}
	// Removing the app waits for a restore that is replacing data; one that
	// has not touched data yet gives way. So does a copy's at any step: its
	// data goes with its namespace, and the job that fills it too (E-1250).
	if p.removing && (p.app.Spec.CopyOf != nil || p.rs.Status.Step == stepLookup || p.rs.Status.Step == stepCheck || p.rs.Status.Step == stepStop || p.rs.Status.Step == stepKeys) {
		return p.fail(ctx, "app "+p.app.Name+" is being removed")
	}
	return ctrl.Result{}, errNext
}

// findLost records what a move (E-229) lost with the machine; an app that
// lost nothing there keeps running as it is.
func (p *restorePass) findLost(ctx context.Context) (ctrl.Result, error) {
	if p.move && len(p.rs.Status.Lost) == 0 && !p.rs.Status.LostDatabase {
		lost, err := p.recordLost(ctx, p.rs, p.ns)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !lost {
			return p.complete(ctx, "nothing of the app was lost with "+p.rs.Spec.Machine)
		}
		return p.next(ctx, stepLookup, "finding the backup")
	}
	return ctrl.Result{}, errNext
}

// findBackup finds the backup the restore reads.
func (p *restorePass) findBackup(ctx context.Context) (ctrl.Result, error) {
	// A retried move keeps the backup of the move it retries.
	p.found = p.rs.Status.Resolved
	name, former := p.rs.Spec.Backup, false
	if p.move && p.found == nil {
		// A move takes the app's newest backup that completed: the
		// newest snapshot in the bucket can be one that failed halfway.
		name = ""
		if !p.noBackup {
			var backups cellv1.BackupList
			if err := p.List(ctx, &backups); err != nil {
				return ctrl.Result{}, err
			}
			// An earlier installation's backup is not this app's data.
			mine := slices.DeleteFunc(backups.Items, func(b cellv1.Backup) bool { return b.CreationTimestamp.Before(&p.app.CreationTimestamp) })
			if b := cellv1.NewestCompleted(mine, p.app.Name); b != nil {
				name = b.Name
			} else if b := cellv1.NewestFormer(mine, p.app.Name); b != nil {
				// The app has a backup, so its volumes never start empty
				// without a word. It may even be within reach: a new key for
				// the same target, or the same target set again, marks the
				// backups too.
				name, former = b.Name, true
			}
		}
		// What is gone without a backup is gone: the volumes start
		// empty. A database cannot start empty in place.
		if name == "" && (p.rs.Status.LostDatabase || lostMySQL(p.rs, p.app)) {
			return p.fail(ctx, "the database was lost with "+p.rs.Spec.Machine+" and no backup has it")
		}
		if name == "" {
			p.found = &cellv1.ResolvedBackup{ClaimsRecorded: true}
		}
	}
	if p.found == nil && p.rs.Spec.Export != "" {
		// A move brings the app back from its part of an export (E-508).
		found, done, err := p.fromExport(ctx, p.rs, p.app, p.target)
		if err != nil {
			if done {
				return p.fail(ctx, err.Error())
			}
			return ctrl.Result{}, err
		}
		p.found = found
	}
	if p.found == nil {
		found, done, err := p.lookup(ctx, p.rs, p.app, name)
		if err != nil {
			if done && former {
				return p.fail(ctx, cell.Failure{What: p.app.Called() + " did not move off " + p.rs.Spec.Machine,
					Why:   "its newest backup lies in the place for backups the cell used before, and nothing is read from there any more",
					State: "The app was not started without its data",
					Next:  "Set that place again under Backups, then declare " + p.rs.Spec.Machine + " gone again", Raw: err.Error()}.String())
			}
			if done {
				return p.fail(ctx, err.Error())
			}
			return ctrl.Result{}, err
		}
		if !done {
			return restoreAgain, nil
		}
		p.found = found
	}
	return ctrl.Result{}, errNext
}

// checkBackup makes sure, before the app is stopped, that the backup has
// what the app needs, so it fails without touching it.
func (p *restorePass) checkBackup(ctx context.Context) (ctrl.Result, error) {
	database := p.app.Postgres() && (!p.move || p.rs.Status.LostDatabase) && p.rs.Spec.Export == ""
	if database && (p.found.Database == nil || p.found.Database.BackupID == "") {
		return p.fail(ctx, "backup "+p.found.Backup+" has no database backup")
	}
	if database {
		if _, err := imageForArchive(PostgresImage, p.found.Database.ServerName); err != nil {
			return p.fail(ctx, err.Error())
		}
	}
	if p.rs.Spec.At != nil {
		// To a moment (E-534): the database alone, from the base backup
		// and the WAL after it. Volumes, bucket and keys stay as they are.
		if !database {
			return p.fail(ctx, "app "+p.app.Name+" has no PostgreSQL database to restore to a moment")
		}
		p.rs.Status.Resolved = &cellv1.ResolvedBackup{Backup: p.found.Backup, Database: p.found.Database, ClaimsRecorded: true}
		return p.next(ctx, stepCheck, "finding the base backup in its archive")
	}
	if engine := p.app.Spec.Needs.Database; p.app.MySQL() && (!p.move || lostMySQL(p.rs, p.app)) && p.found.Dump != engine.Engine {
		return p.fail(ctx, "backup "+p.found.Backup+" has no dump of a "+engine.Engine+" database")
	}
	// Checked before the app is stopped, so it fails without touching it.
	// A move restores only the lost volumes the backup has.
	present, err := dataClaims(ctx, p, p.app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if c := missingClaim(p.found, present); c != "" && !p.move {
		return p.fail(ctx, "volume "+c+" of the backup does not exist in the app")
	}
	// On another installation the data needs the keys it was written
	// with, and only the backup has them (E-501); an export always has
	// them (E-521).
	if !p.found.Keys && !p.move {
		if same, err := p.sameInstall(ctx, p.app, p.found); err != nil {
			return ctrl.Result{}, err
		} else if !same {
			return p.fail(ctx, "backup "+p.found.Backup+" holds no keys of the app, so this installation may not open its data: only the one that made the backup can restore it")
		}
	}
	p.rs.Status.Resolved = p.found
	if database {
		return p.next(ctx, stepCheck, "finding the base backup in its archive")
	}
	return p.next(ctx, stepStop, "stopping the app")
}

// checkArchive makes sure the base backup is in its archive.
func (p *restorePass) checkArchive(ctx context.Context) (ctrl.Result, error) {
	// The live archive decides, while the app is untouched: barman's
	// recovery window in the store's status may be behind (barman
	// deletes base backups before it publishes what is left) or stale
	// (another target's, a database that is down).
	d := p.rs.Status.Resolved.Database
	job := baseBackupJob(p.app, p.BarmanImage, jobName("check", p.rs.Name), d)
	job.Labels = runLabels(job.Labels, labelRestore, p.rs.Name)
	if ok, err := ensureChild(ctx, p, job, string(p.rs.UID)); err != nil || !ok {
		return restoreAgain, err
	}
	done, _, err := jobResult(ctx, p, job)
	if err != nil {
		if done {
			return p.fail(ctx, "base backup "+d.BackupID+" of archive "+d.ServerName+": "+err.Error())
		}
		return ctrl.Result{}, err
	}
	if !done {
		return restoreAgain, nil
	}
	p.sealArchive(ctx, p.app)
	return p.next(ctx, stepStop, "stopping the app")
}

// stopApp stops all that writes to the app's data.
func (p *restorePass) stopApp(ctx context.Context) (ctrl.Result, error) {
	stopped, err := p.stop(ctx, p.rs, p.ns)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !stopped {
		// A job or pod of the app that needs a volume lost with a
		// machine declared gone never ends: the restore gives way to
		// the app's move before it touched data (E-229).
		if !p.move {
			gone, machine, err := goneClaims(ctx, apiReader(p.Reader, p), p.ns, nil)
			if err != nil {
				return ctrl.Result{}, err
			}
			if len(gone) > 0 {
				return p.fail(ctx, "volumes: "+strings.Join(gone, ", ")+" were lost with "+machine+
					", which is declared gone; the app moves off it from its backup")
			}
		}
		return restoreAgain, p.Status().Update(ctx, p.rs)
	}
	if p.rs.Status.Resolved.Keys && !p.move {
		return p.next(ctx, stepKeys, "putting the app's keys back")
	}
	return p.next(ctx, stepVolumes, "restoring volumes")
}

// putKeys puts the keys back the data was written with (E-501).
func (p *restorePass) putKeys(ctx context.Context) (ctrl.Result, error) {
	done, why, err := p.restoreKeys(ctx, p.rs, p.app, p.target)
	if err != nil {
		// The cause stays on the restore for when its time is up.
		if msg := keysFailed + err.Error(); p.rs.Status.Message != msg {
			p.rs.Status.Message = msg
			return ctrl.Result{}, errors.Join(err, p.Status().Update(ctx, p.rs))
		}
		return ctrl.Result{}, err
	}
	if why != "" {
		return p.fail(ctx, cell.OfKeys+why)
	}
	if !done {
		return restoreAgain, nil
	}
	return p.next(ctx, stepVolumes, "restoring volumes")
}

// findClaims says which volumes the restore fills. A move makes the lost
// ones again first.
func (p *restorePass) findClaims(ctx context.Context) (ctrl.Result, error) {
	if p.rs.Status.Resolved.Keys && !p.move {
		if err := p.endKeys(ctx, p.rs); err != nil {
			return ctrl.Result{}, err
		}
	}
	present, err := dataClaims(ctx, p, p.app)
	if err != nil {
		return ctrl.Result{}, err
	}
	// Restore exactly the volumes in the backup. Volumes added later (by
	// a change being rolled back) stay as they are; older snapshots that
	// did not record their volumes cover all of them.
	p.claims = p.rs.Status.Resolved.Claims
	if !p.rs.Status.Resolved.ClaimsRecorded {
		p.claims = present
	}
	if p.move {
		// A move makes the lost volumes again, empty, on another
		// machine, and fills those the backup has.
		done, err := p.replaceLost(ctx, p.rs, p.ns)
		if err != nil || !done {
			if err == nil && p.rs.Status.Message != "making room for the lost data" {
				p.rs.Status.Message = "making room for the lost data"
				err = p.Status().Update(ctx, p.rs)
			}
			return restoreAgain, err
		}
		p.claims, _ = movedClaims(p.rs)
	} else if c := missingClaim(p.rs.Status.Resolved, present); c != "" {
		return p.fail(ctx, "volume "+c+" of the backup does not exist in the app")
	}
	return ctrl.Result{}, errNext
}

// fillJob is the job that fills the volumes, with the bucket and the dump
// where the backup has them; nil if there is nothing to fill.
func (p *restorePass) fillJob(ctx context.Context) (*batchv1.Job, error) {
	// The bucket comes back with the volumes, when the backup has it
	// and the app still uses one; a move leaves it, as the bucket is
	// not on the lost machine.
	bucket := p.rs.Status.Resolved.Bucket && p.app.Spec.Needs.Bucket && p.app.Spec.Owner == "" && !p.move
	// The dump is loaded into the running database (E-301); a move
	// loads it only when the database's volume was lost, made again
	// empty above.
	dump := p.app.MySQL() && p.rs.Status.Resolved.Dump == p.app.Spec.Needs.Database.Engine && (!p.move || lostMySQL(p.rs, p.app))
	// From an export the Postgres dump is loaded as MariaDB's is (E-508).
	pgDump := p.app.Postgres() && p.rs.Spec.Export != "" && p.rs.Status.Resolved.Dump == "postgres"
	if len(p.claims) == 0 && !bucket && !dump && !pgDump {
		return nil, nil
	}
	job := resticJob(p.app, p.ResticImage, jobName("restore", p.rs.Name), restoreScript, p.claims, false,
		corev1.EnvVar{Name: "SNAPSHOT", Value: p.rs.Status.Resolved.VolumesSnapshot},
		corev1.EnvVar{Name: "CLAIMS", Value: strings.Join(p.claims, " ")})
	if p.rs.Spec.Export != "" {
		if err := p.importKey(ctx, p.rs, p.app, p.target); err != nil {
			return nil, err
		}
		job = copyJob(p.app, p.RcloneImage, jobName("restore", p.rs.Name), importScript, p.claims, false)
	}
	if pgDump {
		withPostgresDump(job, p.app, true)
	}
	switch {
	case bucket && p.rs.Spec.Export != "":
		main := &job.Spec.Template.Spec.Containers[0]
		if i := len(job.Spec.Template.Spec.InitContainers); i > 0 {
			main = &job.Spec.Template.Spec.InitContainers[i-1]
		}
		main.Env = append(main.Env, bucketRemote()...)
	case bucket:
		sample := int64(0)
		if p.app.Labels[cellv1.LabelRestoreTest] != "" {
			sample = bucketSample
		}
		withBucket(job, p.ResticImage, p.RcloneImage, true, sample)
	}
	if dump {
		// The server the dump goes to runs: a rollback may bring the
		// database back while the app is held, and a move stopped it.
		if _, err := serverApply(ctx, p.Client, mysqlWorkload(p.app)...); err != nil {
			return nil, err
		}
		withDump(job, p.app, true)
	}
	limited(job, copyLimit, true, true)
	job.Labels = runLabels(job.Labels, labelRestore, p.rs.Name)
	return job, nil
}

// fillVolumes runs the job that fills the volumes.
func (p *restorePass) fillVolumes(ctx context.Context) (ctrl.Result, error) {
	job, err := p.fillJob(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	if job != nil {
		job.Labels = runLabels(job.Labels, labelRestore, p.rs.Name)
		if ok, err := ensureChild(ctx, p, job, string(p.rs.UID)); err != nil || !ok {
			return restoreAgain, err
		}
		done, _, err := jobResult(ctx, p, job)
		switch {
		case err != nil && done:
			return p.fillFailed(ctx, job, err)
		case err != nil:
			return ctrl.Result{}, err
		case !done:
			return p.filling(ctx, job)
		}
	}
	return p.next(ctx, stepDatabase, "restoring the database")
}

// fillFailed ends a restore whose job failed with cause.
func (p *restorePass) fillFailed(ctx context.Context, job *batchv1.Job, cause error) (ctrl.Result, error) {
	msg := cell.OfFiles + cause.Error()
	state := "The app stays stopped until a restore succeeds"
	if p.move {
		// The lost volumes were made again, empty.
		state = strings.Join(p.claims, ", ") + " stay empty and the app stopped until the move is retried: declare " +
			p.rs.Spec.Machine + " gone again"
		msg += "; " + state
	}
	hit, err := timeLimit(ctx, apiReader(p.Reader, p), p.Tail, job)
	if err != nil {
		return ctrl.Result{}, err
	}
	if hit != nil {
		var after time.Duration
		if job.Status.StartTime != nil {
			after = p.now().Sub(job.Status.StartTime.Time)
		}
		f := cell.TimedOut("The restore of "+p.app.Called(), after, hit.Why, state, "Try again, or ask Ops")
		f.Raw = hit.Evidence
		p.rs.Status.Blocked = true
		msg = f.String()
	}
	return p.fail(ctx, msg)
}

// filling waits for the job, unless what it waits for never comes.
func (p *restorePass) filling(ctx context.Context, job *batchv1.Job) (ctrl.Result, error) {
	// A volume lost with a machine declared gone never mounts:
	// the restore gives way to the app's move (E-229).
	if !p.move {
		gone, machine, err := goneClaims(ctx, apiReader(p.Reader, p), p.ns, p.claims)
		if err == nil && len(gone) > 0 {
			err = client.IgnoreNotFound(p.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
			if err == nil {
				return p.fail(ctx, "volumes: "+strings.Join(gone, ", ")+" were lost with "+machine+
					", which is declared gone; the app moves off it and stays stopped until a restore succeeds")
			}
		}
		if err != nil {
			return ctrl.Result{}, err
		}
	}
	// Room the machines lack, or a volume that does not attach,
	// may never come: a restore that got no pod running for a
	// while fails with what Kubernetes said, and its job goes so
	// it cannot start later under the running app (E-400).
	if job.Status.Failed == 0 && (job.Status.Ready == nil || *job.Status.Ready == 0) && job.Status.StartTime != nil &&
		p.now().Sub(job.Status.StartTime.Time) > restoreStartWait {
		why, err := podWarning(ctx, apiReader(p.Reader, p), p.ns, job.Name)
		if err != nil {
			return ctrl.Result{}, err
		}
		if err := p.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		msg := "volumes: the restore of " + cmp.Or(strings.Join(p.claims, ", "), "the app's data") + " did not start within " + cell.Took(restoreStartWait) +
			" (" + cmp.Or(why, "no room on the machines?") + ")"
		p.rs.Status.Blocked = true
		if p.move {
			return p.fail(ctx, msg+"; they stay empty and the app stopped until the move is retried: declare "+p.rs.Spec.Machine+" gone again")
		}
		return p.fail(ctx, msg+"; the app stays stopped until a restore succeeds")
	}
	return restoreLater, nil
}

// bringDatabase brings the database back from its archive.
func (p *restorePass) bringDatabase(ctx context.Context) (ctrl.Result, error) {
	if p.app.Postgres() && (!p.move || p.rs.Status.LostDatabase) && p.rs.Spec.Export == "" {
		ready, msg, err := p.recoverDatabase(ctx, p.rs, p.app)
		if errors.Is(err, errRecoveryFailed) {
			if p.move {
				msg += "; the app stays stopped until the move is retried: declare " + p.rs.Spec.Machine + " gone again"
			}
			return p.fail(ctx, "database: "+msg)
		}
		if err != nil {
			return ctrl.Result{}, err
		}
		if !ready {
			if msg != p.rs.Status.Message {
				p.rs.Status.Message = msg
				return restoreAgain, p.Status().Update(ctx, p.rs)
			}
			return restoreAgain, nil
		}
	}
	if p.Restored != nil {
		p.Restored(p.app.Name)
	}
	return p.next(ctx, stepStart, "waiting for the app to be configured for its spec")
}

// startApp hands the app back and ends the restore once it was started.
func (p *restorePass) startApp(ctx context.Context) (ctrl.Result, error) {
	// The App reconciler takes the app back and configures its workloads
	// for the app's current spec (for a rollback: the previous one), the
	// Helm release included, before anything runs again: nothing starts
	// with the configuration being rolled back on the restored data.
	// An app being removed is not started again; it keeps the data.
	p.rs.Status.Message = "restored from its backup"
	if at := p.rs.Spec.At; at != nil {
		p.rs.Status.Message = "data as it was on " + at.UTC().Format(cell.Stamp) + " from base backup " + p.rs.Status.Resolved.Backup
	}
	if p.rs.Spec.Export != "" {
		p.rs.Status.Message = "restored from the export"
		if err := client.IgnoreNotFound(p.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: p.ns, Name: exportSecret}})); err != nil {
			return ctrl.Result{}, err
		}
	}
	if p.move {
		p.rs.Status.Message = movedMessage(p.rs, p.app)
	}
	if p.removing {
		return p.complete(ctx, p.rs.Status.Message+"; the app was removed before it started again")
	}
	// A move repairs only what the machine took: a restore that failed
	// halfway before it still holds the app, which the App reconciler then
	// does not take back.
	held, err := p.stillHeld(ctx, p.rs, p.app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if held != "" {
		return p.complete(ctx, p.rs.Status.Message+"; the app stays stopped: restore "+held+" failed while replacing data")
	}
	if p.app.Status.PausedBy != "" || p.app.Status.WorkloadGeneration < p.app.Generation {
		return p.preparing(ctx)
	}
	if err := p.start(ctx, p.rs, p.ns); err != nil {
		return ctrl.Result{}, err
	}
	return p.afterHooks(ctx)
}

// preparing waits until the App reconciler configured the app for its spec,
// unless that cannot come any more.
func (p *restorePass) preparing(ctx context.Context) (ctrl.Result, error) {
	// The app may wait for a volume (its database) lost with
	// another machine declared gone: the move off that one
	// needs the app and goes on from here (E-229).
	if p.move {
		gone, machine, err := goneClaims(ctx, apiReader(p.Reader, p), p.ns, nil)
		if err != nil {
			return ctrl.Result{}, err
		}
		if len(gone) > 0 {
			return p.fail(ctx, p.rs.Status.Message+"; the app also lost "+strings.Join(gone, ", ")+" with "+machine+
				", which is declared gone: the move off it goes on from here")
		}
	}
	msg, err := releaseFailed(ctx, p, p.ns)
	if err != nil {
		return restoreAgain, err
	}
	if msg != "" {
		p.rs.Status.Blocked = true
		return p.fail(ctx, "Flux could not deploy the app's spec ("+msg+"); the app was not started")
	}
	// A step of the platform before the workload may fail
	// each time, such as the sign-in of an owner who is gone:
	// the restore waits as long as a change does (E-526).
	if p.rs.Status.PrepareFrom == nil {
		p.rs.Status.PrepareFrom = ptr(metav1.NewTime(p.now()))
		return restoreAgain, p.Status().Update(ctx, p.rs)
	}
	limit := fluxGrace + healthDeadline(p.app, p.app.Generation)
	after := p.now().Sub(p.rs.Status.PrepareFrom.Time)
	if after < limit {
		return restoreAgain, nil
	}
	why, raw := "the operator did not take the app back", ""
	if c := apimeta.FindStatusCondition(p.app.Status.Conditions, condReady); p.app.Status.PausedBy == "" && c != nil && c.Status == metav1.ConditionFalse {
		why, raw = cell.PlainCause(c.Message)
	}
	f := cell.TimedOut("The restore of "+p.app.Called(), after,
		"the platform could not prepare the app for its spec ("+why+"), so it was not started",
		"Its data is back from "+p.rs.Status.Resolved.Backup+"; the app starts once the platform can prepare it",
		"Fix the cause on the app's page, or ask an agent")
	f.Raw = raw
	p.rs.Status.Blocked = true
	return p.fail(ctx, f.String())
}

// afterHooks runs the app's after hooks and ends the restore.
func (p *restorePass) afterHooks(ctx context.Context) (ctrl.Result, error) {
	// The data came back as the before hooks left it (E-402): the
	// after hooks run once the app runs again, for a while.
	if !hasHooks(p.app, hookAfter) {
		return p.complete(ctx, p.rs.Status.Message)
	}
	if p.rs.Status.AppStartedAt == nil {
		p.rs.Status.AppStartedAt = ptr(metav1.NewTime(p.now()))
		return restoreAgain, p.Status().Update(ctx, p.rs)
	}
	inTime := p.now().Sub(p.rs.Status.AppStartedAt.Time) < hookWait
	failed, err := runHooks(ctx, p, p.Exec, p.app, hookAfter, &p.rs.Status.Hooks, p.now(),
		func(cellv1.BackupHook) (time.Time, bool) { return time.Time{}, inTime }, func() error { return p.Status().Update(ctx, p.rs) })
	if err != nil {
		return ctrl.Result{}, err
	}
	if stillOwed(p.app, p.rs.Status.Hooks) {
		return restoreAgain, nil
	}
	if failed != "" {
		p.rs.Status.Message += "; after hook " + failed
	}
	return p.complete(ctx, p.rs.Status.Message)
}
