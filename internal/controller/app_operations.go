package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Labels linking objects to the run that created them: Backups and
// Restores of a ChangeRequest, Jobs of a Backup or Restore.
var (
	labelChange  = cellv1.GroupVersion.Group + "/change"
	labelBackup  = cellv1.GroupVersion.Group + "/backup"
	labelRestore = cellv1.GroupVersion.Group + "/restore"
)

// Operations (changes, restores and backups) on one app run one at a time. The app
// carries the running operation in an annotation, written with optimistic
// locking, so taking it is atomic across controllers and restarts.
var lockKey = cellv1.GroupVersion.Group + "/operation"

// acquireApp makes holder ("ChangeRequest/<name>", "Restore/<name>" or
// "Backup/<name>") the app's running operation. If another operation holds
// the app, it returns false and names it. A holder that finished or no longer exists is taken
// over. A conflict (someone else wrote first) also returns false.
func acquireApp(ctx context.Context, c client.Client, app *cellv1.App, holder string) (bool, string, error) {
	current := app.Annotations[lockKey]
	if current == holder {
		return true, holder, nil
	}
	if current != "" {
		active, err := operationActive(ctx, c, current)
		if err != nil || active {
			return false, current, err
		}
	}
	return setLock(ctx, c, app, holder)
}

// releaseApp gives the app free if holder holds it. known is the app as the
// pass that lets go of it has it, nil where it has none: what the pass took a
// moment ago is not in the cache yet, and the app would stay held by what is over.
func releaseApp(ctx context.Context, c client.Client, known *cellv1.App, appName, holder string) error {
	app := &cellv1.App{}
	if err := c.Get(ctx, client.ObjectKey{Name: appName}, app); err != nil {
		return client.IgnoreNotFound(err)
	}
	if app.Annotations[lockKey] != holder {
		if known == nil || known.UID != app.UID || known.Annotations[lockKey] != holder {
			return nil
		}
		app = known
	}
	ok, _, err := setLock(ctx, c, app, "")
	if err == nil && !ok {
		return fmt.Errorf("app %s changed while releasing it, retrying", appName)
	}
	return err
}

func setLock(ctx context.Context, c client.Client, app *cellv1.App, holder string) (bool, string, error) {
	base := app.DeepCopy()
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	if holder == "" {
		delete(app.Annotations, lockKey)
	} else {
		app.Annotations[lockKey] = holder
	}
	err := c.Patch(ctx, app, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
	if apierrors.IsConflict(err) {
		return false, "a concurrent write", nil
	}
	return err == nil, holder, err
}

func operationActive(ctx context.Context, rd client.Reader, holder string) (bool, error) {
	kind, name, _ := strings.Cut(holder, "/")
	var o client.Object
	var phase func() cellv1.RunPhase
	switch kind {
	case "ChangeRequest":
		cr := &cellv1.ChangeRequest{}
		o, phase = cr, func() cellv1.RunPhase { return cr.Status.Phase }
	case "Restore":
		rs := &cellv1.Restore{}
		o, phase = rs, func() cellv1.RunPhase { return rs.Status.Phase }
	case "Backup":
		b := &cellv1.Backup{}
		o, phase = b, func() cellv1.RunPhase { return b.Status.Phase }
	case "Export":
		ex := &cellv1.Export{}
		o, phase = ex, func() cellv1.RunPhase {
			if ex.Status.AppsDone {
				return cellv1.RunCompleted
			}
			return ex.Status.Phase
		}
	default:
		return false, nil
	}
	if err := rd.Get(ctx, client.ObjectKey{Name: name}, o); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return !finished(phase()), nil
}

// runLabels returns labels with key set to the run's name. Names longer
// than a label value allows are left out; those runs rely on requeues.
func runLabels(labels map[string]string, key, run string) map[string]string {
	out := map[string]string{}
	for k, v := range labels {
		out[k] = v
	}
	if len(run) <= 63 {
		out[key] = run
	}
	return out
}

// byRunLabel maps an object to the cluster-scoped run named in a label.
func byRunLabel(label string) handler.EventHandler {
	return handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
		if name := o.GetLabels()[label]; name != "" {
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
		}
		return nil
	})
}

// activity is what Restores and ChangeRequests currently do to an app.
type activity struct {
	phase     cellv1.Phase // set while a change or restore runs
	runsOn    bool         // the app answers, though a part of it waits (installPass.runsOn)
	paused    bool         // a restore owns the app's workloads and data
	pausedBy  string       // the running restore, if any
	restoring bool         // a restore waits for the app to be configured again
	reason    string       // why the app is paused
	again     string       // follows reason: how often the cell tried the restore again itself, and whether it will
	// The change whose restore broke the app's data: its task follows it,
	// or it has not ended yet (E-109); else the change warns IT itself.
	brokenFollowed bool
	brokenWarned   string
	failedChange   string // set if the newest finished change failed
	followed       bool   // the task that proposed that change follows it (E-109)
	failedWarned   string // the change warns IT of that failure itself
	// The generation a failed install left while it never saw the app
	// healthy: once the app is healthy there, nothing is left to fix.
	failedInstall int64
	restarted     string // UID of the running restart whose new pods rolled out
	// The newest change that ran, if it failed and warns IT itself (E-109),
	// also a restart: health that failed already when it ended is its.
	failedTask *cellv1.ChangeRequest
}

// priority puts an app somebody waits for, as a change or restore of it
// runs, before the routine looks at the others: on a busy cell its turn
// came more than a minute late (E-908).
func (a activity) priority() *int {
	if a.phase != "" {
		return ptr(10)
	}
	return ptr(0)
}

func finished(p cellv1.RunPhase) bool {
	switch p {
	case cellv1.RunCompleted, cellv1.RunFailed, cellv1.RunSucceeded, cellv1.RunRolledBack, cellv1.RunRejected:
		return true
	}
	return false
}

func (r *AppReconciler) activity(ctx context.Context, app *cellv1.App) (activity, error) {
	var a activity
	var changes cellv1.ChangeRequestList
	if err := r.List(ctx, &changes, client.UnsafeDisableDeepCopy); err != nil {
		return a, err
	}
	var restores cellv1.RestoreList
	if err := r.List(ctx, &restores); err != nil {
		return a, err
	}
	a.running(app, restores.Items, changes.Items, r.now())
	a.broken(app, restores.Items, changes.Items)
	err := a.changed(app, changes.Items)
	return a, err
}

// running reads the restores that replace the app's data right now.
func (a *activity) running(app *cellv1.App, restores []cellv1.Restore, changes []cellv1.ChangeRequest, now time.Time) {
	// Restores asked for by a change are rollbacks, unless the change's
	// action is to restore.
	restoreChange := map[string]bool{}
	for i := range changes {
		restoreChange[changes[i].Name] = changes[i].Spec.Action == "restore"
	}
	for i := range restores {
		rs := &restores[i]
		// Only a started restore holds the app; a new or waiting one does not.
		if rs.Spec.App != app.Name || rs.CreationTimestamp.Before(&app.CreationTimestamp) || rs.Status.Phase != cellv1.RunRunning {
			continue
		}
		a.phase = cellv1.PhaseRestoring
		if rs.Spec.Change != "" && !restoreChange[rs.Spec.Change] {
			a.phase = cellv1.PhaseRollingBack
		}
		// Once the data is back, the app is configured for its current spec
		// again before the restore lets its workloads run.
		// A move that leaves a failed restore's hold hands nothing back:
		// that hold keeps the app stopped.
		if rs.Status.Step == stepStart {
			a.restoring = rs.Spec.Machine == "" || heldAfter(restores, rs, app, now) == nil
			continue
		}
		a.paused, a.reason, a.pausedBy = true, "restore "+rs.Name+" is replacing the app's data", rs.Name
	}
}

// broken reads the restores that failed halfway: they keep the app stopped
// while no other restore is at work.
func (a *activity) broken(app *cellv1.App, restores []cellv1.Restore, changes []cellv1.ChangeRequest) {
	var holding []string
	var by *cellv1.Restore
	for _, rs := range brokenRestores(restores, app) {
		// The cell's own tries are about the failure before them: the reason
		// stays, and with it the one task that looks into it.
		if rs.Labels[labelAgain] != "" && by != nil {
			a.again += ". " + rs.Name + " failed the same way and has to go too"
			continue
		}
		holding, by = append(holding, rs.Name), rs
	}
	if by == nil || a.paused || a.restoring {
		return
	}
	a.paused, a.phase = true, cellv1.PhaseNeedsAttention
	deleted := cell.AndList(holding) + " is"
	if len(holding) > 1 {
		deleted = cell.AndList(holding) + " are"
	}
	a.reason = fmt.Sprintf("restore %s failed while replacing data (%s); the app stays stopped until a restore succeeds or %s deleted",
		by.Name, by.Status.Message, deleted)
	if next, _ := wayBack(restores, app); next != nil && app.Spec.CopyOf == nil {
		a.again += ". The cell tries again by itself within an hour, once the backup target answers"
	}
	for i := range changes {
		cr := &changes[i]
		if by.Spec.Change == "" || cr.Name != by.Spec.Change {
			continue
		}
		// A change that has not ended still handles its restore: it
		// rolls back (E-185) or ends, and is asked about then.
		a.brokenFollowed = cr.Status.FinishedAt == nil
		if cr.Spec.Task != "" {
			a.brokenFollowed = a.brokenFollowed || followed(cr)
			a.brokenWarned = warnedFor(cr)
		}
	}
}

// changed reads the app's changes: the one that runs, unless a restore says
// already what goes on, and how the last ones ended.
func (a *activity) changed(app *cellv1.App, changes []cellv1.ChangeRequest) error {
	var latest, newest *cellv1.ChangeRequest
	later := func(cr, than *cellv1.ChangeRequest) bool {
		return than == nil || cr.Status.FinishedAt.After(than.Status.FinishedAt.Time)
	}
	for i := range changes {
		cr := &changes[i]
		// Changes to an earlier installation of the same name are history.
		// A change that started on this one is its own, also the install
		// that created it.
		mine := cr.Status.AppUID == string(app.UID) || (cr.Status.AppUID == "" && !cr.CreationTimestamp.Before(&app.CreationTimestamp))
		if cr.Spec.App != app.Name || !mine {
			continue
		}
		ended := finished(cr.Status.Phase) && cr.Status.FinishedAt != nil
		if ended && cr.Status.Phase != cellv1.RunRejected && later(cr, newest) {
			newest = cr
		}
		switch {
		case cr.Status.Phase == cellv1.RunRunning && a.phase == "":
			if cr.Spec.Action == "restart" && cr.Status.RolledOutAt != nil {
				a.restarted = string(cr.UID)
			}
			var err error
			if a.phase, err = phaseUnder(cr, app); err != nil {
				return err
			}
		// Changes that touched the app: applied a spec or restored data.
		case ended && (cr.Status.AppliedGeneration > 0 || cr.Status.Restore != "") && later(cr, latest):
			latest = cr
		}
	}
	if latest != nil && latest.Status.Phase != cellv1.RunSucceeded {
		a.failedChange = fmt.Sprintf("change %s: %s (%s)", latest.Name, latest.Status.Phase, latest.Status.Message)
		a.followed = followed(latest)
		a.failedWarned = warnedFor(latest)
		if latest.Spec.Action == actionInstall && latest.Status.CheckedFrom == nil {
			a.failedInstall = latest.Status.AppliedGeneration
		}
	}
	if newest != nil && newest.Status.Phase != cellv1.RunSucceeded && (warnsItself(newest) || followed(newest)) {
		a.failedTask = newest
	}
	return nil
}

// phaseUnder is the app's phase while a change to it runs, "" when the change
// leaves it as it is.
func phaseUnder(cr *cellv1.ChangeRequest, app *cellv1.App) (cellv1.Phase, error) {
	switch {
	case fileRestore(cr):
		// One file comes back beside the others: the app runs on.
		return "", nil
	case cr.Spec.Action == "restore":
		return cellv1.PhaseRestoring, nil
	case cr.Spec.Action == actionInstall:
		return cellv1.PhaseInstalling, nil
	case cr.Status.Restore != "":
		return cellv1.PhaseRollingBack, nil
	case app.CutOff():
		// Only other images open a cut off app's names again
		// (network): not the cut itself, a restart or a setting.
		if ok, err := renewed(cr, app); err != nil || !ok {
			return "", err
		}
	}
	return cellv1.PhaseUpdating, nil
}

// ForgetLogin makes the next reconcile write the app's login client again,
// e.g. after a restore brought credentials from a backup.
func (r *AppReconciler) ForgetLogin(app string) { r.loginSynced.Delete(app) }

// scheduleBackup records the newest completed backup, removes backups past
// the app's retention (E-174, E-268), and starts a backup when the app is
// healthy and the schedule says one is due (the first one right after
// installation).
func (r *AppReconciler) scheduleBackup(ctx context.Context, app *cellv1.App, target *backupTarget, healthy bool) error {
	days, copies, err := retention(ctx, r, app)
	if err != nil {
		return err
	}
	// Records with a database part follow barman, which keeps the app's
	// retention (appTarget).
	if target != nil {
		days = target.KeepDays
	}
	var backups cellv1.BackupList
	if err := r.List(ctx, &backups); err != nil {
		return err
	}
	// An unfinished restore still reads its source.
	sources, err := restoreSources(ctx, r, app.Name)
	if err != nil {
		return err
	}
	now := r.now()
	retention := time.Duration(days) * 24 * time.Hour
	var newest *cellv1.Backup
	lastDone := cellv1.NewestCompleted(backups.Items, app.Name)
	kept := keptCopies(backups.Items, app.Name, copies)
	// barman keeps the base backups of its window and the newest one
	// before it, which starts the window, also one whose volumes failed
	// after it; so does its record. The gap
	// that remains is intended: a shortened retention means the older
	// copies go, their base backups with barman's next retention pass,
	// their snapshots with the app's next backup.
	var anchor *cellv1.Backup
	for i := range backups.Items {
		b := &backups.Items[i]
		// By its start, which comes before barman's end of the base backup:
		// the anchor is never older than barman's.
		if b.Spec.App == app.Name && b.Status.Database != nil && b.Status.Database.BackupID != "" &&
			now.Sub(b.CreationTimestamp.Time) > retention && (anchor == nil || b.CreationTimestamp.After(anchor.CreationTimestamp.Time)) {
			anchor = b
		}
	}
	for i := range backups.Items {
		b := &backups.Items[i]
		if b.Spec.App != app.Name {
			continue
		}
		// By the clock go failed ones and those with a database part, like
		// their base backups; completed volume backups go with their
		// snapshots (pruneRecords). The newest completed ones the app keeps
		// however old stay: the newest may be all the app has while newer
		// ones fail; and so do the sources of unfinished restores and the
		// backups kept beyond the retention (E-403), also once released
		// until the target dropped its marks: a record gone before would
		// come back from the list as kept.
		if b.Status.CompletedAt != nil && (b.Status.Phase != cellv1.RunCompleted || b.Status.Database != nil) &&
			now.Sub(b.Status.CompletedAt.Time) > retention && !slices.Contains(kept, b) && b != anchor && !slices.Contains(sources, b.Name) &&
			!b.Spec.Keep && !b.Status.KeptVolumes && !b.Status.KeptDatabase {
			if err := r.Delete(ctx, b); client.IgnoreNotFound(err) != nil {
				return err
			}
			continue
		}
		if newest == nil || b.CreationTimestamp.After(newest.CreationTimestamp.Time) {
			newest = b
		}
	}
	if lastDone != nil {
		app.Status.LastBackup = &cellv1.LastBackup{Name: lastDone.Name, At: *lastDone.Status.CompletedAt}
	}
	if err := r.pruneArchives(ctx, app, target, backups.Items); err != nil {
		return err
	}
	interval := cellv1.BackupInterval(app.Spec.Backup.Schedule)
	if !healthy || target == nil || !app.Backed() || interval == 0 {
		return nil
	}
	reason := onSchedule
	if newest != nil {
		due := newest.CreationTimestamp.Add(interval)
		if newest.Status.Phase == cellv1.RunFailed && newest.Status.CompletedAt != nil {
			wait := cellv1.BackupRetryAfter
			if newest.Spec.Reason == cellv1.BackupRetry {
				wait = cellv1.BackupRetryEvery
			}
			if again := newest.Status.CompletedAt.Add(wait); !again.After(now) {
				reason, due = cellv1.BackupRetry, now // until one works (E-265, E-633)
			} else if again.Before(due) {
				due = again
			}
		}
		// An archive that starts after a pause restores nothing until it
		// holds a base backup: that one does not wait for the night (E-1050).
		if a := app.Status.Archives; len(a) > 1 && a[len(a)-2].Paused != nil && newest.CreationTimestamp.Before(&a[len(a)-1].Since) {
			reason, due = "first backup after its history was paused", now
		}
		// Damage at the target is mended by the next copy (E-1064): at once,
		// so the restore test a day later passes.
		if t := app.Status.RestoreTest; cell.FilesNotBack(t) && newest.CreationTimestamp.Before(&t.At) {
			reason, due = "its last copy did not come back whole", now
		}
		if due.After(now) {
			r.calm.by(app.Name, due)
			return nil
		}
	}
	if restarts, err := machineRestarts(ctx, apiReader(r.Reader, r), now); err != nil {
		return err
	} else if restarts {
		r.calm.by(app.Name, now.Add(time.Minute))
		return nil
	}
	return createOnce(ctx, r, &cellv1.Backup{
		ObjectMeta: metav1.ObjectMeta{
			Name:   app.Name + "-" + now.UTC().Format("20060102-150405"),
			Labels: map[string]string{cellv1.LabelApp: app.Name},
		},
		Spec: cellv1.BackupSpec{App: app.Name, Reason: reason},
	})
}

// brokenRestores are the app's restores that failed while replacing data
// and that no restore repaired since, oldest first. They leave volumes and
// database in between: the app stays stopped until a restore succeeds or
// someone deletes every failed one since the last that succeeded. A move
// repairs only what its machine took (E-229): it ends the hold of a move
// off that machine, not of a restore that failed halfway.
func brokenRestores(restores []cellv1.Restore, app *cellv1.App) []*cellv1.Restore {
	var broken []*cellv1.Restore
	var lastGood *cellv1.Restore
	moved := map[string]*cellv1.Restore{}
	later := func(a, b *cellv1.Restore) *cellv1.Restore {
		if a == nil || b.Status.CompletedAt.After(a.Status.CompletedAt.Time) {
			return b
		}
		return a
	}
	for i := range restores {
		rs := &restores[i]
		if rs.Spec.App != app.Name || rs.CreationTimestamp.Before(&app.CreationTimestamp) || rs.Status.CompletedAt == nil {
			continue
		}
		// Order by when restores ended, not when they were asked for.
		destructive := rs.Status.Step == stepVolumes || rs.Status.Step == stepDatabase
		switch {
		case rs.Status.Phase == cellv1.RunFailed && destructive:
			broken = append(broken, rs)
		case rs.Status.Phase != cellv1.RunCompleted:
		case rs.Spec.Machine == "":
			lastGood = later(lastGood, rs)
		case len(rs.Status.Lost) > 0 || rs.Status.LostDatabase:
			moved[rs.Spec.Machine] = later(moved[rs.Spec.Machine], rs)
		}
	}
	// Completion times have whole seconds: the name breaks a tie.
	slices.SortFunc(broken, func(x, y *cellv1.Restore) int {
		return cmp.Or(x.Status.CompletedAt.Compare(y.Status.CompletedAt.Time), strings.Compare(x.Name, y.Name))
	})
	var holding []*cellv1.Restore
	for _, rs := range broken {
		good := lastGood
		if m := moved[rs.Spec.Machine]; rs.Spec.Machine != "" && m != nil {
			good = later(good, m)
		}
		if good == nil || !good.Status.CompletedAt.After(rs.Status.CompletedAt.Time) {
			holding = append(holding, rs)
		}
	}
	return holding
}

// labelAgain marks a restore the cell tries again by itself, and how often it
// did by then.
var labelAgain = cellv1.GroupVersion.Group + "/again"

// againMost is how often it does: a backup that does not come back while the
// target answers needs somebody to look.
const againMost = 3

// wayBack is the restore to try again for an app that failed ones left
// stopped (E-1051), and how often it was tried again before: the last one, or
// its change's rollback, which found no backup and touched nothing when the
// target was away for it too. None while the app is not held,
// another restore is on its way, or after againMost; a move goes on when its
// machine is declared gone again, a move-in from its export.
func wayBack(restores []cellv1.Restore, app *cellv1.App) (*cellv1.Restore, int) {
	held := brokenRestores(restores, app)
	if len(held) == 0 {
		return nil, 0
	}
	last := held[len(held)-1]
	for i := range restores {
		rs := &restores[i]
		if rs.Spec.App != app.Name || rs.CreationTimestamp.Before(&app.CreationTimestamp) {
			continue
		}
		if !finished(rs.Status.Phase) {
			return nil, 0
		}
		follows := rs.Labels[labelAgain] != "" || rs.Spec.Change != "" && rs.Spec.Change == last.Spec.Change
		if follows && rs.Status.CompletedAt != nil && rs.Status.CompletedAt.After(last.Status.CompletedAt.Time) {
			last = rs
		}
	}
	tries, _ := strconv.Atoi(last.Labels[labelAgain])
	if last.Spec.Machine != "" || last.Spec.Export != "" || tries >= againMost {
		return nil, 0
	}
	return last, tries
}

// renewed is whether running change cr gave a cut off app other images than
// the ones its finds are from: not only other settings, and nothing has
// been found since.
func renewed(cr *cellv1.ChangeRequest, app *cellv1.App) (bool, error) {
	if at := cr.Status.AppliedAt; cr.Status.PreviousSpec == nil || at == nil || app.Status.Malware != nil && !app.Status.Malware.At.Before(at) {
		return false, nil
	}
	var before cellv1.AppSpec
	if err := json.Unmarshal(cr.Status.PreviousSpec.Raw, &before); err != nil {
		return false, fmt.Errorf("change %s: its previous spec: %w", cr.Name, err)
	}
	was, is := before.Source.Helm, app.Spec.Source.Helm
	if was != nil && is != nil {
		return was.Repo != is.Repo || was.Chart != is.Chart || was.Version != is.Version, nil
	}
	return !slices.Equal(images(app.Name, &before), images(app.Name, &app.Spec)), nil
}
