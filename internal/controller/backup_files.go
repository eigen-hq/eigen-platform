package controller

import (
	"context"
	"path"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// One file or folder back from a night (E-570, E-1032). What changed in an
// app's files from a backup to a newer one is restic diff of their snapshots,
// in a Job the API asks for on the backup; the API reads its log, which has
// room where a termination message has not. One file comes back by a change
// restore with a path: restic restores it into a folder on its own volume,
// then it moves next to the original, under its own name when that is free.
// A folder comes back in place: only what is missing in it. Nothing is
// overwritten, so the change makes no backup before it.

const (
	// changesAsk: a request older than this starts no Job; the API asks
	// again.
	changesAsk = 10 * time.Minute
	// changesKept: how long a diff's pod and its log stay for the API.
	changesKept = time.Hour
)

// diffScript prints what can come back, one JSON line per file: removed
// (-), its content (M) or its type (T) changed; added ones did not exist
// that night. The snapshot's own folders (.cell, .bucket, .database)
// stay out. At most 2001 lines: the API shows 2000 and says there are more.
var diffScript = `restic diff --no-lock --json "$FROM" "$TO" > /tmp/diff.json
grep '"message_type":"change"' /tmp/diff.json | grep -E '"modifier":"[^"]*[-MT]' | grep -v '"path":"/data/\.' | head -n 2001 || :
echo "` + cellv1.ChangesEnd + `"`

// fileScript brings back $REL of volume $CLAIM from $SNAPSHOT: next to
// the original as "<name> ($STAMP)<ext>" when that is taken, else where it
// was; a folder that is gone comes back with it. It prints where the file
// lies in the volume.
const fileScript = `tmp="/data/$CLAIM/.cell-restore-$ID"
trap 'rm -rf "$tmp"' EXIT
rm -rf "$tmp"
restic restore --no-lock "$SNAPSHOT:/data/$CLAIM" --target "$tmp" --include "$INCLUDE" >&2
if [ ! -f "$tmp/$REL" ]; then echo "the backup holds no file $REL" >&2; exit 3; fi
dest="/data/$CLAIM/$REL"
top="$REL"
p=$(dirname "$REL")
while [ "$p" != . ] && [ ! -d "/data/$CLAIM/$p" ]; do top="$p"; p=$(dirname "$p"); done
if [ "$top" != "$REL" ]; then
  mv "$tmp/$top" "/data/$CLAIM/$top"
else
  if [ -e "$dest" ] || [ -L "$dest" ]; then
    dir=$(dirname "$dest"); base=$(basename "$dest"); stem="$base"; ext=""
    case "$base" in ?*.*) stem="${base%.*}"; ext=".${base##*.}" ;; esac
    dest="$dir/$stem ($STAMP)$ext"
    n=2
    while [ -e "$dest" ] || [ -L "$dest" ]; do dest="$dir/$stem ($STAMP $n)$ext"; n=$((n + 1)); done
  fi
  mv "$tmp/$REL" "$dest"
fi
printf '%s' "${dest#/data/$CLAIM/}" > /dev/termination-log`

// folderScript brings back what folder $REL of volume $CLAIM has lost since
// $SNAPSHOT, each file where it was; what is there now stays as it is.
const folderScript = `restic restore --no-lock "$SNAPSHOT:/data/$CLAIM" --target "/data/$CLAIM" --include "$INCLUDE" --overwrite never >&2
if [ ! -d "/data/$CLAIM/$REL" ]; then echo "the backup holds no folder $REL" >&2; exit 3; fi
printf '%s' "$REL" > /dev/termination-log`

// restoreInclude is rel as restic's --include takes it: from the volume's
// root, its pattern characters escaped, so a file named "Offer [final].pdf"
// is that file and no other.
func restoreInclude(rel string) string {
	var b strings.Builder
	b.WriteByte('/')
	for _, r := range rel {
		if strings.ContainsRune(`\*?[`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// listChanges starts the diff a backup was asked for, once per request.
func (r *BackupReconciler) listChanges(ctx context.Context, b *cellv1.Backup) (ctrl.Result, error) {
	to := b.Annotations[cellv1.AnnotationChangesTo]
	asked, err := time.Parse(time.RFC3339, b.Annotations[cellv1.AnnotationChangesAsked])
	if to == "" || err != nil || r.now().Sub(asked) > changesAsk || b.Status.VolumesSnapshot == "" {
		return ctrl.Result{}, nil
	}
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: b.Spec.App}, &app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	var job batchv1.Job
	key := client.ObjectKey{Namespace: Namespace(app.Name), Name: jobName("changes", b.Name)}
	switch err := r.Get(ctx, key, &job); {
	case err == nil && job.Spec.Template.Annotations[cellv1.AnnotationChangesTo] == to && !job.CreationTimestamp.Time.Before(asked):
		return ctrl.Result{}, nil
	case err == nil:
		// An earlier request's: the newer backup moved on, or it is asked again.
		return ctrl.Result{RequeueAfter: 2 * time.Second}, client.IgnoreNotFound(r.Delete(ctx, &job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
	case !apierrors.IsNotFound(err):
		return ctrl.Result{}, err
	}
	var newer cellv1.Backup
	if err := r.Get(ctx, client.ObjectKey{Name: to}, &newer); err != nil || newer.Status.VolumesSnapshot == "" {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	j := resticJob(&app, r.ResticImage, key.Name, diffScript, nil, true,
		corev1.EnvVar{Name: "FROM", Value: b.Status.VolumesSnapshot}, corev1.EnvVar{Name: "TO", Value: newer.Status.VolumesSnapshot})
	j.Spec.TTLSecondsAfterFinished = ptr(int32(changesKept / time.Second))
	j.Spec.BackoffLimit = ptr(int32(0))
	j.Spec.Template.Labels[cellv1.LabelChangesOf] = string(b.UID)
	j.Spec.Template.Annotations = map[string]string{cellv1.AnnotationChangesTo: to}
	return ctrl.Result{}, client.IgnoreAlreadyExists(r.Create(ctx, j))
}

// fileRestore is a change that brings back one file or folder: the app runs
// on and nothing is overwritten, so it needs no backup before it.
func fileRestore(cr *cellv1.ChangeRequest) bool {
	return cr.Spec.Action == actionRestore && cr.Spec.Path != ""
}

// restoreFile brings the change's file back, then waits for the app's
// health check: a file beside the others stops no app, but the change
// says so when it is not healthy.
func (r *ChangeReconciler) restoreFile(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	// A folder's path ends with a slash.
	claim, rel, _ := strings.Cut(cr.Spec.Path, "/")
	rel, folder := strings.CutSuffix(rel, "/")
	one, script, where := "file", fileScript, "next to the original"
	if folder {
		one, script, where = "folder", folderScript, "where it was"
	}
	what := "A " + one + " of backup " + cr.Spec.Backup
	if cr.Status.AppliedAt != nil {
		if appReadyAt(app, app.Generation) {
			return end(ctx, cellv1.RunSucceeded, "brought back from backup "+cr.Spec.Backup+", "+where)
		}
		if timeout := healthDeadline(app, app.Generation); r.now().Sub(cr.Status.AppliedAt.Time) > timeout {
			return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " is back, but the app is not healthy after " + cell.Took(timeout),
				Why: "the " + one + " overwrote nothing, which stops no app", State: "Nothing else changed",
				Next: "Ask an agent why the app does not start"}.String())
		}
		return set(ctx, cellv1.RunRunning, "the "+one+" is back, checking that everything works", 5*time.Second)
	}
	notRun := func(why string) (ctrl.Result, error) {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " did not come back", Why: why, State: "Nothing changed", Next: "Try again, or ask an agent"}.String())
	}
	if why := pinned(cr, app); why != "" {
		return end(ctx, cellv1.RunFailed, why)
	}
	var b cellv1.Backup
	if err := r.Get(ctx, client.ObjectKey{Name: cr.Spec.Backup}, &b); apierrors.IsNotFound(err) {
		return notRun("the backup is gone")
	} else if err != nil {
		return ctrl.Result{}, err
	}
	if b.Status.VolumesSnapshot == "" || rel == "" {
		return notRun("the backup holds no files of the app")
	}
	var job batchv1.Job
	key := client.ObjectKey{Namespace: Namespace(app.Name), Name: jobName("file", cr.Name)}
	if err := r.Get(ctx, key, &job); apierrors.IsNotFound(err) {
		stamp := b.CreationTimestamp.UTC().Format(time.DateOnly)
		if b.Status.CompletedAt != nil {
			stamp = b.Status.CompletedAt.UTC().Format(time.DateOnly)
		}
		j := resticJob(app, r.ResticImage, key.Name, script, []string{claim}, false,
			corev1.EnvVar{Name: "SNAPSHOT", Value: b.Status.VolumesSnapshot}, corev1.EnvVar{Name: "CLAIM", Value: claim},
			corev1.EnvVar{Name: "REL", Value: literal(rel)}, corev1.EnvVar{Name: "INCLUDE", Value: literal(restoreInclude(rel))},
			corev1.EnvVar{Name: "STAMP", Value: stamp}, corev1.EnvVar{Name: "ID", Value: cr.Name})
		j.Spec.BackoffLimit = ptr(int32(0))
		// On the machine that holds the volume (RWO), where the app runs.
		node, err := claimNode(ctx, r, key.Namespace, []string{claim})
		if err != nil {
			return ctrl.Result{}, err
		}
		onNode(&j.Spec.Template.Spec, node)
		if err := r.Create(ctx, j); err != nil && !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, err
		}
		return set(ctx, cellv1.RunRunning, "bringing back a "+one+" from backup "+cr.Spec.Backup, 3*time.Second)
	} else if err != nil {
		return ctrl.Result{}, err
	}
	done, msg, err := jobResult(ctx, r, &job)
	if err != nil {
		why, raw := cell.PlainCause(msg)
		f := cell.Failure{What: what + " did not come back", Why: why, State: "Nothing was overwritten", Next: "Try again, or ask an agent", Raw: raw}
		return end(ctx, cellv1.RunFailed, f.String())
	}
	if !done {
		return set(ctx, cellv1.RunRunning, "bringing back a "+one+" from backup "+cr.Spec.Backup, 3*time.Second)
	}
	cr.Status.Backup, cr.Status.AppliedAt = "none", ptr(metav1.NewTime(r.now()))
	cr.Status.Output = path.Join(claim, strings.TrimSpace(msg))
	cr.Status.Message = "the " + one + " is back, checking that everything works"
	return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, cr)
}
