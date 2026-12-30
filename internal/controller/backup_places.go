package controller

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Places beyond the target (E-565). A place is added through the target's
// request, checked by the same Job, and kept in Secret cell.BackupPlaces.
// After the backups the operator mirrors the target's folder to each place
// with rclone: a copy of the same encrypted backups, not a second run, so
// the databases' archives go along with the volumes' restic repositories.
// What a run would delete or overwrite at the place is moved aside into
// <root>.removed/<day> there and purged after the cell's retention: a
// target that was wiped empties no place at once.
const (
	placeJobLabel = "backup-place"
	// placeRetry is how long a place waits after a run that failed.
	placeRetry = time.Hour
	// placeLimit bounds one run; the first copies everything.
	placeLimit = 24 * time.Hour
)

// placeJobName is the Job that mirrors the target to a place.
func placeJobName(place string) string { return "backup-place-" + place }

// placeKey is where Secret cell.BackupPlaces holds part of a place.
func placeKey(place, part string) string { return place + "." + part }

// readBackupPlaces reads the places of Secret cell.BackupPlaces, by name.
func readBackupPlaces(data map[string][]byte) []cell.BackupPlace {
	var out []cell.BackupPlace
	for k, raw := range data {
		name, ok := strings.CutSuffix(k, ".json")
		if !ok {
			continue
		}
		var meta cell.BackupPlace
		if json.Unmarshal(raw, &meta) != nil {
			continue
		}
		p := cell.DescribePlace(string(data[placeKey(name, "conf")]), meta.Root)
		p.Name, p.Title, p.Added, p.By = name, meta.Title, meta.Added, meta.By
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b cell.BackupPlace) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// savePlace keeps a place that passed its check.
func (r *BackupTargetReconciler) savePlace(ctx context.Context, p cell.BackupPlace, conf string) error {
	meta, err := json.Marshal(cell.BackupPlace{Title: p.Title, Root: p.Root, Added: p.Added, By: p.By})
	if err != nil {
		return err
	}
	var s corev1.Secret
	err = r.Reader.Get(ctx, system(cell.BackupPlaces), &s)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupPlaces}, Type: corev1.SecretTypeOpaque,
			Data: map[string][]byte{placeKey(p.Name, "conf"): []byte(conf), placeKey(p.Name, "json"): meta}})
	}
	if err != nil {
		return err
	}
	if s.Data == nil {
		s.Data = map[string][]byte{}
	}
	s.Data[placeKey(p.Name, "conf")], s.Data[placeKey(p.Name, "json")] = []byte(conf), meta
	return r.Update(ctx, &s)
}

// removePlace forgets a place and stops its run. The copy at the place
// stays: the cell deletes nothing outside it.
func (r *BackupTargetReconciler) removePlace(ctx context.Context, name string) error {
	if err := r.deleteJob(ctx, placeJobName(name)); err != nil {
		return err
	}
	var s corev1.Secret
	if err := r.Reader.Get(ctx, system(cell.BackupPlaces), &s); err != nil {
		return client.IgnoreNotFound(err)
	}
	if _, ok := s.Data[placeKey(name, "json")]; !ok {
		return nil
	}
	delete(s.Data, placeKey(name, "conf"))
	delete(s.Data, placeKey(name, "json"))
	return r.Update(ctx, &s)
}

// places tells each place's copies and starts a run where one is due:
// only while the target answers, no backup runs or waits and the target
// is not switching, so a run copies what the backups finished. before is
// what the status told last; after: when to look again.
func (r *BackupTargetReconciler) places(ctx context.Context, target *corev1.Secret, status cell.BackupTarget, before []cell.BackupPlace) ([]cell.BackupPlace, time.Duration, error) {
	var s corev1.Secret
	if err := r.Reader.Get(ctx, system(cell.BackupPlaces), &s); err != nil {
		return nil, 0, client.IgnoreNotFound(err)
	}
	places := readBackupPlaces(s.Data)
	if len(places) == 0 {
		return nil, 0, nil
	}
	newest, busy, err := r.newestBackup(ctx)
	if err != nil {
		return nil, 0, err
	}
	l, err := readLock(ctx, r.Reader)
	if err != nil {
		return nil, 0, err
	}
	re := status.Recheck
	can := status.Configured && !busy && l.switching == "" && !newest.IsZero() && (re == nil || re.State != cell.CheckFailed || re.Target != status.Where)
	now := r.now().UTC().Truncate(time.Second)
	after := time.Duration(0)
	soon := func(d time.Duration) {
		if after == 0 || d < after {
			after = max(d, time.Second)
		}
	}
	for i := range places {
		p := &places[i]
		if j := slices.IndexFunc(before, func(b cell.BackupPlace) bool { return b.Name == p.Name }); j >= 0 && before[j].Copy != nil {
			c := *before[j].Copy
			p.Copy = &c
		}
		var job batchv1.Job
		err := r.Reader.Get(ctx, system(placeJobName(p.Name)), &job)
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, 0, err
		}
		if err == nil {
			started := runStarted(&job)
			if !jobFinished(&job) {
				p.Copy = placeRunning(p.Copy, started)
				soon(time.Minute) // the Job's end brings a reconcile; this is the floor
				continue
			}
			if p.Copy == nil || !p.Copy.Started.Equal(started) || p.Copy.State == cell.CopyRunning {
				ended := r.placeResult(ctx, &job, target, s.Data[placeKey(p.Name, "conf")])
				p.Copy = recorded(p.Copy, started, ended)
				soon(time.Second) // written first: a new run starts after
				continue
			}
		}
		if !can {
			continue
		}
		if !placeDue(p.Copy, newest, now) {
			if p.Copy != nil && p.Copy.State == cell.CopyFailed && p.Copy.Ended != nil {
				soon(p.Copy.Ended.Add(placeRetry).Sub(now))
			}
			continue
		}
		days, err := cell.RetentionDays(ctx, r)
		if err != nil {
			return nil, 0, err
		}
		j := placeJob(p.Name, r.RcloneImage, string(target.Data["root"]), p.Root, folderMark(target), now, days)
		ok, err := ensureChild(ctx, r, j, strconv.FormatInt(now.UnixMilli(), 10))
		if err != nil {
			return nil, 0, err
		}
		if ok {
			p.Copy = placeRunning(p.Copy, now)
		}
		soon(2 * time.Second)
	}
	for i := range places {
		if c := places[i].Copy; c != nil {
			// Same second as the newest backup: the run started once it had ended.
			c.Current = c.Holds != nil && !c.Holds.Before(newest)
			// The first backup it lacks ended when the newest did, as seen
			// the first time it was not current.
			switch {
			case c.Current:
				c.Behind = nil
			case c.Behind == nil:
				c.Behind = ptr(newest.UTC())
			}
		}
	}
	return places, after, nil
}

// runStarted is when the operator started a place's run: its run label
// holds the time in milliseconds.
func runStarted(job *batchv1.Job) time.Time {
	if ms, err := strconv.ParseInt(job.Labels[labelRun], 10, 64); err == nil {
		return time.UnixMilli(ms).UTC()
	}
	return job.CreationTimestamp.UTC()
}

// newestBackup is when the newest backup in the target ended, and whether
// one runs or waits now.
func (r *BackupTargetReconciler) newestBackup(ctx context.Context) (time.Time, bool, error) {
	var list cellv1.BackupList
	if err := r.List(ctx, &list); err != nil {
		return time.Time{}, false, err
	}
	var newest time.Time
	busy := false
	for _, b := range list.Items {
		switch {
		case b.Status.Phase == "" || b.Status.Phase == cellv1.RunPending || b.Status.Phase == cellv1.RunRunning:
			busy = true
		case b.Status.Phase == cellv1.RunCompleted && b.Status.CompletedAt != nil && b.Labels[cellv1.LabelFormerTarget] != "true" && b.Status.CompletedAt.After(newest):
			newest = b.Status.CompletedAt.UTC()
		}
	}
	return newest, busy, nil
}

// placeDue tells whether a place needs a new run: it has none yet, a
// backup ended after its last run started, or its last run failed
// placeRetry ago.
func placeDue(c *cell.PlaceCopy, newest, now time.Time) bool {
	switch {
	case c == nil:
		return true
	case c.State == cell.CopyRunning:
		return false
	case c.State == cell.CopyFailed:
		return c.Ended == nil || !now.Before(c.Ended.Add(placeRetry))
	}
	return newest.After(c.Started)
}

// placeRunning is a run that started, with what the runs before left.
func placeRunning(c *cell.PlaceCopy, started time.Time) *cell.PlaceCopy {
	out := cell.PlaceCopy{}
	if c != nil {
		out = *c
	}
	out.State, out.Started, out.Ended, out.Message = cell.CopyRunning, started, nil, ""
	return &out
}

// placeEnd is how a run ended.
type placeEnd struct {
	at     time.Time
	failed string // why, or empty
	bytes  int64  // what the place holds; 0: not known
}

// recorded is the copy after a run ended.
func recorded(c *cell.PlaceCopy, started time.Time, e placeEnd) *cell.PlaceCopy {
	out := placeRunning(c, started)
	at := e.at
	out.Ended = &at
	if e.failed != "" {
		out.State, out.Message = cell.CopyFailed, e.failed
		return out
	}
	out.State, out.Copied, out.Holds = cell.CopyDone, &at, &started
	if e.bytes > 0 {
		out.Bytes = e.bytes
	}
	return out
}

// placeResult reads how a finished run went: its end, why it failed (the
// keys of target and place blanked out), what the place holds.
func (r *BackupTargetReconciler) placeResult(ctx context.Context, job *batchv1.Job, target *corev1.Secret, conf []byte) placeEnd {
	e := placeEnd{at: r.now().UTC().Truncate(time.Second)}
	late := false
	for _, c := range job.Status.Conditions {
		if c.Status == corev1.ConditionTrue && (c.Type == batchv1.JobComplete || c.Type == batchv1.JobFailed) && !c.LastTransitionTime.IsZero() {
			e.at, late = c.LastTransitionTime.UTC(), c.Reason == batchv1.JobReasonDeadlineExceeded
		}
	}
	_, out, err := jobResult(ctx, r, job)
	switch {
	case late:
		e.failed = "the copy ran longer than " + cell.Took(placeLimit) + " and was stopped; the next one goes on where it ended"
	case err != nil:
		e.failed = checkMessage(job, out, append(confSecrets(string(target.Data["rclone.conf"])), confSecrets(string(conf))...)...)
	default:
		var size struct {
			Bytes int64 `json:"bytes"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(out)), &size) == nil {
			e.bytes = size.Bytes
		}
	}
	return e
}

// placeScript mirrors the target's folder to the place. The place's
// rclone.conf names its remote "target", as a request's does; here it
// becomes "place". What the run would delete or overwrite at the place
// goes into $REMOVED/$DAY, and days before $CUT are purged. Last, what the
// place holds, as JSON in the termination message. A cell that came back from
// this copy goes on in it, and says so in the file a folder's holder has there
// (E-1785): then nothing is copied over it. ROOT, PLACE_ROOT, MARK, REMOVED,
// DAY and CUT are env values, never part of the script.
const placeScript = `set -eu
{ cat /target/rclone.conf; printf '\n'; sed 's/^\[target\]$/[place]/' /place/rclone.conf; } > /tmp/rclone.conf
export RCLONE_CONFIG=/tmp/rclone.conf
held=$(rclone cat "place:$PLACE_ROOT/apps/.holder") || case $? in 3 | 4) held="" ;; *) exit 1 ;; esac
case "$held" in "" | "$MARK "*) ;; *) echo "another cell goes on with the backups in this place" >&2; exit 1 ;; esac
rclone sync --exclude /apps/.holder "target:$ROOT" "place:$PLACE_ROOT" --backup-dir "place:$REMOVED/$DAY"
rclone lsf --dirs-only "place:$REMOVED" 2>/dev/null | sed 's:/$::' | awk -v cut="$CUT" '$0 != "" && $0 < cut' | while read -r d; do
  rclone purge "place:$REMOVED/$d"
done
rclone size --json "place:$PLACE_ROOT" > /dev/termination-log`

// placeJob mirrors the target's folder root to a place's placeRoot. It
// mounts the target as the check does and the place's conf alone.
func placeJob(place, image, root, placeRoot, mark string, now time.Time, keepDays int) *batchv1.Job {
	secret := func(volume, name string, optional bool, items ...corev1.KeyToPath) corev1.Volume {
		return corev1.Volume{Name: volume, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
			SecretName: name, DefaultMode: ptr(int32(0o400)), Optional: ptr(optional), Items: items}}}
	}
	l := map[string]string{"app.kubernetes.io/name": placeJobLabel, cellv1.GroupVersion.Group + "/backup-place": place}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: placeJobName(place), Namespace: cell.SystemNamespace, Labels: l},
		Spec: batchv1.JobSpec{
			BackoffLimit:          ptr(int32(0)),
			ActiveDeadlineSeconds: ptr(int64(placeLimit / time.Second)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: l},
				Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Volumes: []corev1.Volume{
					secret("target", cell.BackupTargetSecret, false, corev1.KeyToPath{Key: "rclone.conf", Path: "rclone.conf"}),
					// Only for an SFTP target; a key that is missing is left out.
					secret("ssh", cell.BackupTargetSecret, true, corev1.KeyToPath{Key: "knownHosts", Path: "known_hosts"}, corev1.KeyToPath{Key: "privateKey", Path: "key"}),
					secret("place", cell.BackupPlaces, false, corev1.KeyToPath{Key: placeKey(place, "conf"), Path: "rclone.conf"}),
				}, Containers: []corev1.Container{{
					Name:    "rclone",
					Image:   image,
					Command: []string{"sh", "-c", placeScript},
					Env: []corev1.EnvVar{
						{Name: "ROOT", Value: root},
						{Name: "PLACE_ROOT", Value: placeRoot},
						{Name: "MARK", Value: mark},
						{Name: "REMOVED", Value: placeRoot + ".removed"},
						{Name: "DAY", Value: now.UTC().Format(time.DateOnly)},
						{Name: "CUT", Value: now.UTC().AddDate(0, 0, -keepDays).Format(time.DateOnly)},
						// A key that may not create buckets must pass.
						{Name: "RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET", Value: "true"},
						{Name: "RCLONE_CONFIG_PLACE_NO_CHECK_BUCKET", Value: "true"},
						{Name: "RCLONE_CONTIMEOUT", Value: "30s"},
						{Name: "RCLONE_TIMEOUT", Value: "5m"},
					},
					TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
					VolumeMounts: []corev1.VolumeMount{{Name: "target", MountPath: "/target", ReadOnly: true}, {Name: "ssh", MountPath: "/ssh", ReadOnly: true},
						{Name: "place", MountPath: "/place", ReadOnly: true}},
				}}},
			},
		},
	}
}

// placeInvalid refuses a place that is no S3 bucket, whose name or title
// does not fit, or that lies in the target or holds it: a copy belongs
// somewhere else.
func placeInvalid(q cell.TargetRequest, name, title, where string, target *corev1.Secret) error {
	if q.Type != cell.TargetS3 {
		return cell.Unfit("This kind of storage cannot hold a second copy | Only cloud storage of the kind called S3 can. | Choose one of those. | raw: type s3")
	}
	if err := cell.CheckPlace(name, title); err != nil {
		return err
	}
	if t := cell.DescribeBackupTarget(target.Data); t.Configured && (strings.HasPrefix(where+"/", t.Where+"/") || strings.HasPrefix(t.Where+"/", where+"/")) {
		return cell.Unfit("Your backups are already there | A copy in the same place would go with them. | Choose another bucket or another folder. | raw: %s", where)
	}
	return nil
}
