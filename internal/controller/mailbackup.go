package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

const (
	// mailBackupKey is the mail server's key at the backup gateway: its
	// copies live at <root>/apps/cell-mail of the target (E-276).
	mailBackupKey = cell.MailBackupKey
	// mailBackupSecret holds what the upload needs: the restic password
	// and the gateway key.
	mailBackupSecret = "mail-backup"
	// mailBackupAt is when the upload starts each day in the cell's time
	// zone: an hour after the server writes its copy at 02:30 there
	// (internal/stalwart, E-426).
	mailBackupAt = 3*time.Hour + 30*time.Minute
)

// MailBackup puts the copy the cell's mail server writes of its store each
// night (Stalwart's own backup, consistent while the server runs) into the
// cell's backup target with restic, an hour later, and keeps there what the
// cell's retention says (E-276). The result is in ConfigMap
// cell.MailBackupStatus, which the health check reads.
type MailBackup struct {
	Client      client.Client
	ResticImage string
	Now         func() time.Time
	// Folders lists what the target holds backups of; nil: through the
	// gateway. Tests set it.
	Folders func(ctx context.Context, t *backupTarget) ([]string, error)
}

func (m *MailBackup) Start(ctx context.Context) error {
	return again(ctx, time.Minute, "mail backup", m.Run)
}

// Run records the result of the upload that ran and starts the next once
// it is due: each day after the server wrote its copy, and an hour after
// one that failed.
func (m *MailBackup) Run(ctx context.Context) error {
	now := time.Now()
	if m.Now != nil {
		now = m.Now()
	}
	target, err := loadTarget(ctx, m.Client)
	if target == nil || err != nil {
		return err
	}
	var server appsv1.Deployment
	if err := m.Client.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}, &server); err != nil {
		return client.IgnoreNotFound(err)
	}
	var status corev1.ConfigMap
	err = m.Client.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailBackupStatus}, &status)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	st := cell.ReadMailBackup(status.Data)
	if !st.Tried.IsZero() && st.Done.Before(st.Tried) {
		return m.follow(ctx, &status, st)
	}
	if st.Tried.IsZero() && st.Back == "" {
		if st.Back, err = m.bringBack(ctx, target); err != nil || st.Back == "" {
			return err
		}
		return m.saveStatus(ctx, &status, st)
	}
	if server.Spec.Replicas != nil && *server.Spec.Replicas == 0 {
		return nil // it holds nothing (E-797), or a restore stopped it
	}
	loc, err := cell.Zone(ctx, m.Client)
	if err != nil {
		return err
	}
	day := lastAt(now, loc, mailBackupAt)
	if !st.Tried.Before(day) && (st.Error == "" || now.Sub(st.Tried) < time.Hour) {
		return nil
	}
	return m.upload(ctx, target, &status, st, now, "")
}

// upload starts one; with store it is of the stopped server's store, as the
// copy of that name.
func (m *MailBackup) upload(ctx context.Context, target *backupTarget, status *corev1.ConfigMap, st cell.MailBackup, now time.Time, store string) error {
	if err := m.ensureSecret(ctx, target); err != nil {
		return err
	}
	days, copies, err := cell.Retention(ctx, m.Client)
	if err != nil {
		return err
	}
	// Once a week a part of what the target holds is read back, and every
	// night the one that was damaged, until it is as written again.
	part := ""
	if store == "" && !st.At.IsZero() && (st.Damage != "" || now.Sub(st.Read) >= 7*24*time.Hour) {
		part = fmt.Sprintf("%d/%d", st.Part+1, mailParts)
	}
	// Noted first: a Job made twice has the same name.
	st.Tried = now
	if err := m.saveStatus(ctx, status, st); err != nil {
		return err
	}
	return client.IgnoreAlreadyExists(m.Client.Create(ctx, mailBackupJob(m.ResticImage, now, days, copies, part, st.Damage != "" || strings.Contains(st.Error, packsMissing), store)))
}

// follow records the result of the upload that started last, once it
// ended. An upload that found no copy yet is no error: the server writes
// its first in the night after it started.
func (m *MailBackup) follow(ctx context.Context, status *corev1.ConfigMap, st cell.MailBackup) error {
	var job batchv1.Job
	err := m.Client.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailBackupJobName(st.Tried)}, &job)
	done, msg := false, ""
	switch {
	case apierrors.IsNotFound(err):
		err = errors.New("the upload's Job is gone")
	case err != nil:
		return err
	default:
		if done, msg, err = jobResult(ctx, m.Client, &job); !done && err == nil {
			return nil
		}
	}
	st.Done, st.Error = st.Tried, ""
	// The copy it took, then the copies the target holds.
	msg, read, checked := strings.Cut(msg, "\nread back: ")
	if checked {
		st.Read, st.Damage = st.Tried, strings.TrimSpace(read)
		if st.Damage == "ok" {
			st.Part, st.Damage = (st.Part+1)%mailParts, ""
		}
	}
	msg, cleanup, _ := strings.Cut(msg, "\ncleanup failed: ")
	lines := strings.Fields(msg)
	lines = append(lines, "")
	copied, parsed := cell.MailCopyTime(lines[0])
	switch {
	case err != nil:
		st.Error = err.Error()
	case !parsed:
	case st.Tried.Sub(copied) > 26*time.Hour:
		st.Error = "the mail server wrote no copy of its store since " + copied.UTC().Format(cell.Stamp)
	default:
		st.At, st.Copy = st.Tried, lines[0]
		if held := lines[1 : len(lines)-1]; len(held) > 0 {
			st.Copies = held
		}
		// The next try, within the hour, clears them.
		if cleanup != "" {
			st.Error = "The copy is safe, but older ones past their time could not be cleared from the backup target yet. The cell tries again within the hour." + cell.CauseDetails + strings.TrimSpace(cleanup)
		}
	}
	return m.saveStatus(ctx, status, st)
}

// mailBack is the change that brings a lost cell's mailboxes back.
// A try that failed is made again: storage that is away for a moment must not
// cost anybody their mail.
const (
	mailBack      = "mail-comes-back"
	mailBackTries = 6
	mailBackAgain = 5 * time.Minute
)

// bringBack restores the newest copy a lost cell's mail server left (E-1861)
// before this one writes its first, which would be the newest then. It tells
// how that went once it did, for MailBackup.Back; empty until then.
func (m *MailBackup) bringBack(ctx context.Context, t *backupTarget) (string, error) {
	now := time.Now()
	if m.Now != nil {
		now = m.Now()
	}
	name := mailBack
	for try := 1; ; try++ {
		if try > 1 {
			name = mailBack + "-" + strconv.Itoa(try)
		}
		var cr cellv1.ChangeRequest
		err := m.Client.Get(ctx, client.ObjectKey{Name: name}, &cr)
		if apierrors.IsNotFound(err) {
			break
		}
		switch {
		case err != nil:
			return "", err
		case !finished(cr.Status.Phase):
			return "", nil
		case cr.Status.Phase == cellv1.RunSucceeded:
			return name, nil
		case try == mailBackTries:
			// The nights go on then: the old copies stay as long as any do.
			return cell.MailBackFailed, nil
		case cr.Status.FinishedAt != nil && now.Sub(cr.Status.FinishedAt.Time) < mailBackAgain:
			return "", nil
		}
	}
	// The settings are decided right after the accounts: whether there was a
	// lost cell shows there.
	var settings corev1.ConfigMap
	if err := m.Client.Get(ctx, system(cell.SettingsBackup), &settings); client.IgnoreNotFound(err) != nil {
		return "", err
	}
	switch settings.Data[cell.SettingsFrom] {
	case "":
		return "", nil
	case cell.SettingsNone:
		return cell.MailBackNone, nil
	}
	list := m.Folders
	if list == nil {
		list = targetFolders
	}
	folders, err := list(ctx, t)
	if err != nil {
		return "", fmt.Errorf("whether the lost cell had mailboxes: %w", err)
	}
	if !slices.Contains(folders, cell.MailBackupKey) {
		return cell.MailBackNone, nil
	}
	if err := m.ensureSecret(ctx, t); err != nil {
		return "", err
	}
	return "", client.IgnoreAlreadyExists(m.Client.Create(ctx, &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: cellv1.ChangeRequestSpec{App: cell.MailBackupKey, Action: actionRestore, Risk: "low", Backup: cell.NewestMailCopy,
			Reason:    "bring the mailboxes of the lost cell back",
			Requester: cellv1.Requester{Kind: "Operator", Name: "mail"},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyReturn, At: ptr(metav1.NewTime(now))}},
	}))
}

// targetFolders are what the cell's part of the target holds backups of.
func targetFolders(ctx context.Context, t *backupTarget) ([]string, error) {
	st := &s3.Client{URL: gatewayURL, Region: gatewayRegion, KeyID: cell.FoundBackupsKeyID, Secret: t.appSecret(cell.FoundBackupsKeyID),
		HTTP: &http.Client{Timeout: time.Minute}}
	return st.Buckets(ctx)
}

func (m *MailBackup) saveStatus(ctx context.Context, cm *corev1.ConfigMap, st cell.MailBackup) error {
	data := st.Data()
	if cm.ResourceVersion == "" {
		cm.ObjectMeta = metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailBackupStatus}
		cm.Data = data
		return m.Client.Create(ctx, cm)
	}
	cm.Data = data
	return m.Client.Update(ctx, cm)
}

// ensureSecret writes the upload's credentials: the target's restic
// password and the mail server's key at the gateway.
func (m *MailBackup) ensureSecret(ctx context.Context, t *backupTarget) error {
	return ensureBackupSecret(ctx, m.Client, mailBackupSecret, mailBackupKey, t)
}

func mailBackupJobName(run time.Time) string {
	return "mail-backup-" + strconv.FormatInt(run.Unix(), 10)
}

// mailBackupScript uploads the newest copy the server wrote, keeps only
// that copy on the server's volume, and forgets what the retention lets go:
// last, as a target that lets nothing go must not fill the mail server's
// volume (E-1051). Its message is the copy's name, none while the server
// wrote none, then the copies the target holds, newest first, for a restore
// to pick from (at most 100: 2.5 KB of the message's 4096 bytes), then why
// the forget failed, then how reading PART back went: damage is what restic
// itself calls so, twice, not a target that went away meanwhile. A run after
// a failed forget adds no second snapshot of the copy. One after damage
// mends it first (E-1064).
//
// With STORE it is the last copy before a move (E-1862), of that name: the
// server has stopped, so its store is taken as it lies. The files RocksDB never
// changes again are linked, the others copied; STORE marks it for the restore.
const mailBackupScript = `set -eu
if [ -n "${STORE:-}" ]; then
  to=/data/backup/$STORE
  mkdir -p /data/backup
  rm -rf "$to" "$to.part"
  mkdir "$to.part"
  for f in /data/db/*; do
    case $f in *.sst | *.blob) ln "$f" "$to.part/" ;; *) cp -a "$f" "$to.part/" ;; esac
  done
  touch "$to.part/` + mailStoreMark + `"
  mv "$to.part" "$to"
fi
[ -d /data/backup ] || exit 0
cd /data/backup
newest=$(ls -d backup-* 2>/dev/null | sort | tail -n 1)
[ -n "$newest" ] || exit 0
# Listed before the upload: a copy the server starts meanwhile stays.
older=$(ls -d backup-* | grep -vx "$newest" || true)
` + resticOpen + resticMend + `# Each copy has its own folder name: grouped by host, not paths.
restic backup $force --host cell-mail --tag mail --group-by host --skip-if-unchanged "$newest" >/dev/null 2> /tmp/backup.err ||
  { tail -c 1000 /tmp/backup.err > /dev/termination-log; exit 1; }
for d in $older; do rm -rf "$d"; done
clean=0
restic forget --host cell-mail --group-by host --keep-within "${KEEP_DAYS}d" --keep-last "$KEEP_COPIES" --prune >/dev/null 2> /tmp/forget.err || clean=$?
{ echo "$newest"; restic snapshots --no-lock --host cell-mail --json | grep -oE 'backup-[0-9]{8}T[0-9]{6}Z' | sort -ru | head -n 100; } > /dev/termination-log
[ "$clean" -eq 0 ] || printf 'cleanup failed: exit %s: %s\n' "$clean" "$(tail -c 500 /tmp/forget.err)" >> /dev/termination-log
[ -n "$PART" ] || exit 0
readback() { timeout 7200 restic check --no-lock --read-data-subset="$PART" > /dev/null 2> /tmp/check.err; }
if readback || readback; then
  echo 'read back: ok' >> /dev/termination-log
elif grep -q 'repository contains errors' /tmp/check.err; then
  printf 'read back: %s\n' "$(head -c 500 /tmp/check.err)" >> /dev/termination-log
fi`

// mailStoreMark names the file that tells a store taken as it lay from a copy
// the server wrote.
const mailStoreMark = "taken-as-it-lay"

// mailParts is in how many parts the copies are read back, one a week: all
// of them take five months, each a night's traffic of a twentieth.
const mailParts = 20

// mailBackupJob runs the upload next to the mail server, on its volume.
func mailBackupJob(image string, run time.Time, days, copies int, part string, damaged bool, store string) *batchv1.Job {
	mend := ""
	if damaged {
		mend = "1"
	}
	secret := func(key string) corev1.EnvVar {
		return corev1.EnvVar{Name: key, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: mailBackupSecret}, Key: key}}}
	}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: mailBackupJobName(run), Namespace: cell.SystemNamespace,
			Labels: map[string]string{"app.kubernetes.io/name": "mail-backup"}},
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(1)),
			TTLSecondsAfterFinished: ptr(int32(3 * 24 * 3600)),
			ActiveDeadlineSeconds:   ptr(int64(6 * 3600)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app.kubernetes.io/name": "mail-backup"}},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					// The server's volume is attached where the server runs.
					Affinity: &corev1.Affinity{PodAffinity: &corev1.PodAffinity{RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{{
						LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}},
						TopologyKey:   "kubernetes.io/hostname",
					}}}},
					SecurityContext: &corev1.PodSecurityContext{RunAsUser: ptr(int64(2000)), RunAsGroup: ptr(int64(2000)),
						RunAsNonRoot: ptr(true), FSGroup: ptr(int64(2000)),
						// The store's files are the server's already: no walk through them each night.
						FSGroupChangePolicy: ptr(corev1.FSGroupChangeOnRootMismatch)},
					Containers: []corev1.Container{{
						Name:    "upload",
						Image:   image,
						Command: []string{"sh", "-c", mailBackupScript},
						Env: []corev1.EnvVar{
							{Name: "RESTIC_REPOSITORY", Value: resticRepository},
							{Name: "RESTIC_CACHE_DIR", Value: "/tmp/cache"},
							{Name: "HOME", Value: "/tmp"},
							{Name: "KEEP_DAYS", Value: strconv.Itoa(days)},
							{Name: "KEEP_COPIES", Value: strconv.Itoa(copies)},
							{Name: "PART", Value: part},
							{Name: "STORE", Value: store},
							{Name: "MEND", Value: mend},
							{Name: "READ", Value: "--read-data-subset=" + part},
							secret("RESTIC_PASSWORD"), secret("AWS_ACCESS_KEY_ID"), secret("AWS_SECRET_ACCESS_KEY"), secret("AWS_DEFAULT_REGION"),
						},
						VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/data"}, {Name: "tmp", MountPath: "/tmp"}},
						SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false),
							Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
						TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
					}},
					Volumes: []corev1.Volume{
						{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "mail-store"}}},
						{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
					},
				},
			},
		},
	}
	if store != "" {
		// Nothing runs that it could be beside.
		job.Spec.Template.Spec.Affinity, job.Spec.Template.Spec.NodeSelector = nil, map[string]string{"node-role.kubernetes.io/control-plane": "true"}
	}
	return job
}

// lastAt is the last time at or before now that loc's wall clock read at
// past midnight, also on a day the clocks change: when a daily run was due.
func lastAt(now time.Time, loc *time.Location, at time.Duration) time.Time {
	l := now.In(loc)
	day := time.Date(l.Year(), l.Month(), l.Day(), 0, int(at.Minutes()), 0, 0, loc)
	if day.After(now) {
		day = day.AddDate(0, 0, -1)
	}
	return day
}
