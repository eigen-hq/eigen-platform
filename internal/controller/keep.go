package controller

import (
	"cmp"
	"context"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Keeping a backup beyond the retention (E-403). The cell keeps a backup
// whose spec asks for it at once: the clock leaves its record, every
// forget its snapshot. The target learns it too, so that a cell after this
// one on the same target keeps it, lists it and can release it: the app's
// kept backups are listed in a small snapshot of their own (host
// "<app>.keeps") beside the app's, and barman marks the base backup kept.
var (
	// labelKeep marks the jobs that mark a backup's keep in the target.
	labelKeep = cellv1.GroupVersion.Group + "/keep"
	// labelAdopted marks a record the cell made of a kept backup it found
	// on the app's list in the target.
	labelAdopted = cellv1.GroupVersion.Group + "/adopted"
)

// keepRetry is how long a mark that failed waits to be tried again; its
// job stays until then.
const keepRetry = 30 * time.Minute

// keepScript writes the app's list of kept backups: those the cell keeps
// (KEEPS) and those an earlier cell kept that this one has no record of
// (listed, not in KNOWN). It writes only a list that changed, and only it
// writes the list; the backup job forgets the lists before the newest. It
// reports whether the backup's snapshot is there to be kept. The list
// starts with an empty line: restic saves no file from an empty stdin.
const keepScript = resticOpen + `restic snapshots --retry-lock 10m --json --host "$APP.keeps" > /tmp/keeps.json
: > /tmp/old
if grep -q '"id"' /tmp/keeps.json; then restic dump --retry-lock 10m --host "$APP.keeps" latest /keeps > /tmp/old; fi
{
  echo
  for k in $(cat /tmp/old); do case " $KNOWN " in *" $k "*) ;; *) echo "$k" ;; esac; done
  for k in $KEEPS; do echo "$k"; done
} | sort -u > /tmp/new
sort -u /tmp/old | cmp -s - /tmp/new || restic backup --retry-lock 10m --host "$APP.keeps" --stdin-from-command --stdin-filename keeps -- cat /tmp/new > /dev/null
if [ -z "$KEEP" ]; then echo released > /dev/termination-log; exit 0; fi
restic snapshots --retry-lock 10m --json --host "$APP" --tag "backup=$BACKUP" > /tmp/own.json
if grep -q '"id"' /tmp/own.json; then echo kept; else echo missing; fi > /dev/termination-log`

// keep marks the backup's keep in the target, or takes it back: on the
// app's list of kept backups and barman's mark of the base backup. An
// app's marks run one at a time. A job that failed stays until it is
// tried again; one that ended well goes once its result is saved.
func (r *BackupReconciler) keep(ctx context.Context, b *cellv1.Backup) (ctrl.Result, error) {
	if b.Status.Phase != cellv1.RunCompleted {
		return ctrl.Result{}, nil
	}
	want := "release"
	if b.Spec.Keep {
		want = "keep"
	}
	volumes, database := jobName(want, b.Name), jobName(want+"-db", b.Name)
	todo := map[string]bool{
		volumes:  b.Spec.Keep != b.Status.KeptVolumes,
		database: b.Status.Database != nil && b.Spec.Keep != b.Status.KeptDatabase,
	}
	former := b.Labels[cellv1.LabelFormerTarget] == "true"
	ns := Namespace(b.Spec.App)
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(ns), client.HasLabels{labelKeep}); err != nil {
		return ctrl.Result{}, err
	}
	busy := false
	for i := range jobs.Items {
		j := &jobs.Items[i]
		if j.Labels[labelKeep] != b.Name {
			busy = busy || !jobFinished(j)
			continue
		}
		// What the backup no longer asks for stops, all of it once the
		// target it is on is the former one.
		if !todo[j.Name] || former {
			if err := r.Delete(ctx, j, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
		}
	}
	if !todo[volumes] && !todo[database] {
		return ctrl.Result{}, nil
	}
	if former {
		// A release there only clears the wish, so the clock can take the
		// record; the former target keeps its marks.
		if !b.Spec.Keep && (b.Status.KeptVolumes || b.Status.KeptDatabase) {
			b.Status.KeptVolumes, b.Status.KeptDatabase = false, false
			b.Status.KeepMessage = ""
			if err := r.Status().Update(ctx, b); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, r.keepMessage(ctx, b, "it is on the cell's former backup target, which the cell no longer writes to")
	}
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: b.Spec.App}, &app); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, r.keepMessage(ctx, b, "app "+b.Spec.App+" is removed")
		}
		return ctrl.Result{}, err
	}
	if target, err := loadTarget(ctx, r); err != nil || target == nil {
		if err == nil {
			err = r.keepMessage(ctx, b, "the cell has no backup target")
		}
		return ctrl.Result{}, err
	}
	if busy {
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	var all cellv1.BackupList
	if err := r.List(ctx, &all); err != nil {
		return ctrl.Result{}, err
	}
	keeps, known := keptNames(all.Items, b.Spec.App)
	keep := ""
	if b.Spec.Keep {
		keep = "true"
	}
	now := r.now()
	status := b.Status.DeepCopy()
	var problems []string
	var ended []*batchv1.Job
	var requeue time.Duration
	after := func(d time.Duration) {
		if requeue == 0 || d < requeue {
			requeue = d
		}
	}
	// run runs one job; result reads what it reported and says what went
	// wrong, if anything.
	run := func(job *batchv1.Job, result func(out string) string) error {
		job.Labels = runLabels(job.Labels, labelKeep, b.Name)
		ok, err := ensureChild(ctx, r, job, string(b.UID))
		if err != nil {
			return err
		}
		if !ok || job.DeletionTimestamp != nil {
			after(5 * time.Second)
			return nil
		}
		done, out, jobErr := jobResult(ctx, r, job)
		if !done {
			after(5 * time.Second)
			return jobErr
		}
		problem := strings.TrimSpace(out)
		if jobErr == nil {
			if problem = result(problem); problem == "" {
				ended = append(ended, job)
				return nil
			}
		}
		problems = append(problems, want+" failed: "+problem)
		if age := now.Sub(job.CreationTimestamp.Time); age < keepRetry {
			after(keepRetry - age)
			return nil
		}
		after(5 * time.Second)
		return client.IgnoreNotFound(r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
	}
	if todo[volumes] {
		job := resticJob(&app, r.ResticImage, volumes, keepScript, nil, true,
			corev1.EnvVar{Name: "BACKUP", Value: b.Name},
			corev1.EnvVar{Name: "KEEP", Value: keep},
			corev1.EnvVar{Name: "KEEPS", Value: strings.Join(keeps, " ")},
			corev1.EnvVar{Name: "KNOWN", Value: strings.Join(known, " ")})
		if err := run(job, func(out string) string {
			switch out {
			case "kept", "released":
				status.KeptVolumes = b.Spec.Keep
				return ""
			case "missing":
				return "its snapshot is not in the backup target"
			}
			return "unexpected result " + out
		}); err != nil {
			return ctrl.Result{}, err
		}
	}
	if todo[database] {
		args := []string{"--release"}
		if b.Spec.Keep {
			// The base backup and the WAL that makes it consistent.
			args = []string{"--target", "standalone"}
		}
		job := barmanJob(&app, r.BarmanImage, database, "/venv/bin/barman-cloud-backup-keep", append(args, barmanStore(b.Status.Database)...))
		if err := run(job, func(string) string {
			status.KeptDatabase = b.Spec.Keep
			return ""
		}); err != nil {
			return ctrl.Result{}, err
		}
	}
	status.KeepMessage = strings.Join(problems, "; ")
	if status.KeepMessage != b.Status.KeepMessage || status.KeptVolumes != b.Status.KeptVolumes || status.KeptDatabase != b.Status.KeptDatabase {
		b.Status = *status
		if err := r.Status().Update(ctx, b); err != nil {
			return ctrl.Result{}, err
		}
	}
	for _, j := range ended {
		if err := r.Delete(ctx, j, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{RequeueAfter: requeue}, nil
}

// keepMessage saves why the backup's keep is not marked in the target.
func (r *BackupReconciler) keepMessage(ctx context.Context, b *cellv1.Backup, msg string) error {
	if b.Status.KeepMessage == msg {
		return nil
	}
	b.Status.KeepMessage = msg
	return r.Status().Update(ctx, b)
}

// keptNames are the app's backups the cell keeps, by their spec, and
// every backup of the app the cell has a record of, both on its current
// target. A backup on the former target is neither: if the target only
// got a new key, its name stays on the list there.
func keptNames(backups []cellv1.Backup, app string) (keeps, known []string) {
	for _, b := range backups {
		if b.Spec.App != app || b.Status.Phase == "" || b.Labels[cellv1.LabelFormerTarget] == "true" {
			continue
		}
		known = append(known, b.Name)
		if b.Spec.Keep && b.Status.Phase == cellv1.RunCompleted {
			keeps = append(keeps, b.Name)
		}
	}
	return keeps, known
}

// keptBackup is a backup on the app's list of kept backups in the target
// that the cell has no record of, as the backup job reported it.
type keptBackup struct {
	name, snapshot, server, backupID string
	at                               time.Time
	keys                             bool
}

// keptLines splits off the kept backups a backup job reported after its
// removed line ("kept <name> id:<snapshot> time:<time> db-server=<server>
// db-backup=<id> keys=recorded").
func keptLines(message string) ([]keptBackup, string) {
	var kept []keptBackup
	for {
		line, rest, _ := strings.Cut(message, "\n")
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "kept" {
			return kept, message
		}
		k := keptBackup{name: f[1]}
		for _, v := range f[2:] {
			if s, ok := strings.CutPrefix(v, "id:"); ok {
				k.snapshot = s
			} else if s, ok := strings.CutPrefix(v, "time:"); ok {
				k.at, _ = time.Parse(time.RFC3339Nano, s)
			} else if s, ok := strings.CutPrefix(v, "db-server="); ok {
				k.server = s
			} else if s, ok := strings.CutPrefix(v, "db-backup="); ok {
				k.backupID = s
			} else if v == "keys=recorded" {
				k.keys = true
			}
		}
		kept = append(kept, k)
		message = rest
	}
}

// adopt records the kept backups the backup job found on the app's list
// that the cell has no record of: kept by a cell before it on the same
// target. The cell lists them and can release them; barman's mark of the
// base backup is made again, as the earlier cell may not have finished it.
func (r *BackupReconciler) adopt(ctx context.Context, app *cellv1.App, kept []keptBackup) error {
	for _, k := range kept {
		if k.snapshot == "" {
			continue
		}
		b := &cellv1.Backup{
			ObjectMeta: metav1.ObjectMeta{Name: k.name, Labels: map[string]string{cellv1.LabelApp: app.Name, labelAdopted: "true"}},
			Spec:       cellv1.BackupSpec{App: app.Name, Reason: "kept, found in the backup target", Keep: true},
		}
		err := r.Create(ctx, b)
		switch {
		case apierrors.IsAlreadyExists(err):
			// A record made before its status was saved.
			if err := r.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
				return err
			}
			if b.Spec.App != app.Name || b.Status.Phase != "" {
				continue
			}
		case apierrors.IsInvalid(err):
			continue // not a name of a backup
		case err != nil:
			return err
		}
		at := metav1.NewTime(cmp.Or(k.at, r.now()))
		b.Status = cellv1.BackupStatus{Phase: cellv1.RunCompleted, Message: "kept, found in the backup target",
			StartedAt: &at, CompletedAt: &at, VolumesSnapshot: k.snapshot, KeptVolumes: true, Keys: k.keys}
		if k.server != "" {
			b.Status.Database = &cellv1.DatabaseBackup{ServerName: k.server, BackupID: k.backupID}
		}
		if err := r.Status().Update(ctx, b); err != nil {
			return err
		}
	}
	return nil
}
