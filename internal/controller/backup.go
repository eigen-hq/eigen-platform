package controller

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Backups leave the cell: databases through the CloudNativePG barman-cloud
// plugin (base backups plus continuous WAL), volumes through restic. Both
// go through the backup gateway (deploy/base/backup-gateway.yaml), which
// alone holds the target: an app's key reaches only <root>/apps/<app>/ of
// it, where the "buckets" postgres and volumes are directories. The restic
// snapshot of a backup carries the database backup's coordinates as tags,
// so a fresh cell finds everything from the target alone.
//
// restic encrypts the volumes itself. The database archive is encrypted by
// the gateway (E-67): an app's second key, "<app>.db", reaches an rclone
// crypt remote at <root>/apps/<app>/crypt, keyed by the backup password
// alone. The archives, named "crypt-...", live there (ObjectStore
// backup-crypt).

const (
	gatewayRegion = cell.GatewayRegion
	backupSecret  = "backup-s3"
	cryptStore    = "backup-crypt"
	cryptArchive  = "crypt-"
	barmanPlugin  = "barman-cloud.cloudnative-pg.io"
	// archiverSidecar is the container the plugin puts beside a database.
	archiverSidecar = "plugin-barman-cloud"
	resticDataRoot  = "/data"
)

var (
	gvkObjectStore = schema.GroupVersionKind{Group: "barmancloud.cnpg.io", Version: "v1", Kind: "ObjectStore"}
	gvkCNPGBackup  = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Backup"}
)

// gatewayURL is the backup gateway's S3 endpoint.
const gatewayURL = cell.GatewayURL

// backupTarget is what apps need of the cell-system/backup-target secret
// written by bootstrap; the target itself stays with the gateway.
type backupTarget struct {
	Password, GatewayKey string
	// KeepDays is the retention in days (E-174): the cell's here, the
	// app's for barman (appTarget).
	KeepDays int
}

// loadTarget returns nil when the cell has no backup target: no secret, or
// one without a target yet (bootstrap always writes the secret, an admin
// may set the target later).
func loadTarget(ctx context.Context, c client.Reader) (*backupTarget, error) {
	var s corev1.Secret
	err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, &s)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := func(k string) string { return string(s.Data[k]) }
	if strings.TrimSpace(d("rclone.conf")) == "" {
		return nil, nil
	}
	t := &backupTarget{Password: d("password"), GatewayKey: d("gatewayKey")}
	if t.Password == "" || t.GatewayKey == "" {
		return nil, fmt.Errorf("backup target is incomplete (password and gatewayKey are required)")
	}
	t.KeepDays, err = cell.RetentionDays(ctx, c)
	return t, err
}

// appTarget is the target with the app's retention for barman and the
// records with a database part (E-174, E-268): the app's days, and longer
// while the oldest of the copies it keeps however old is older, so barman
// keeps the base backups they need, also while later backups fail at the
// volumes but not at the database. Likewise while a restore of the app is
// not done: the backup it takes before is newer, but the restore still
// reads its source. Their whole days, rounded up, and one more: the app
// renews its stores far more often than daily. restic needs none: it
// forgets only in the app's backup job, counted from the newest snapshot,
// and keeps those copies by name.
func appTarget(ctx context.Context, c client.Reader, app *cellv1.App, now time.Time) (*backupTarget, error) {
	t, err := loadTarget(ctx, c)
	if t == nil || err != nil {
		return t, err
	}
	days, copies, err := retention(ctx, c, app)
	if err != nil {
		return nil, err
	}
	t.KeepDays = days
	var list cellv1.BackupList
	if err := c.List(ctx, &list, client.UnsafeDisableDeepCopy); err != nil {
		return nil, err
	}
	sources, err := restoreSources(ctx, c, app.Name)
	if err != nil {
		return nil, err
	}
	keep := func(b *cellv1.Backup) {
		t.KeepDays = max(t.KeepDays, int(math.Ceil(now.Sub(b.CreationTimestamp.Time).Hours()/24))+1)
	}
	for _, b := range keptCopies(list.Items, app.Name, copies) {
		keep(b)
	}
	for i := range list.Items {
		if b := &list.Items[i]; b.Spec.App == app.Name && slices.Contains(sources, b.Name) {
			keep(b)
		}
	}
	return t, nil
}

// retention is how many days the app's backups stay and how many of its
// newest completed ones stay however old (E-174, E-268): the cell's, or
// the app's own where it keeps more. Only an admin sets the cell's; an app
// whose changes a manager approves may not shorten it.
func retention(ctx context.Context, c client.Reader, app *cellv1.App) (days, copies int, err error) {
	if days, copies, err = cell.Retention(ctx, c); err != nil {
		return 0, 0, err
	}
	return max(int(app.Spec.Backup.KeepDays), days), max(int(app.Spec.Backup.KeepCopies), copies), nil
}

// keptCopies are the app's newest completed backups, at most n, newest
// first: they stay however old.
func keptCopies(backups []cellv1.Backup, app string, n int) []*cellv1.Backup {
	var done []*cellv1.Backup
	for i := range backups {
		if b := &backups[i]; b.Spec.App == app && b.Status.Phase == cellv1.RunCompleted && b.Status.CompletedAt != nil {
			done = append(done, b)
		}
	}
	slices.SortFunc(done, func(a, b *cellv1.Backup) int { return b.Status.CompletedAt.Compare(a.Status.CompletedAt.Time) })
	return done[:min(n, len(done))]
}

// restoreSources are the backups that the app's unfinished restore
// changes bring back, also those still waiting for approval: retention
// keeps them until the restore read them (E-174).
func restoreSources(ctx context.Context, c client.Reader, app string) ([]string, error) {
	var changes cellv1.ChangeRequestList
	if err := c.List(ctx, &changes, client.UnsafeDisableDeepCopy); err != nil {
		return nil, err
	}
	var sources []string
	for _, cr := range changes.Items {
		if cr.Spec.App == app && cr.Spec.Action == actionRestore && cr.Spec.Backup != "" && !finished(cr.Status.Phase) {
			sources = append(sources, cr.Spec.Backup)
		}
	}
	return sources, nil
}

// appSecret is an app's key at the gateway; the gateway's auth proxy
// derives the same.
func (t *backupTarget) appSecret(app string) string {
	h := sha256.Sum256([]byte(t.GatewayKey + ":" + app))
	return hex.EncodeToString(h[:])
}

// minKeyID is the shortest key id the gateway's S3 server takes; it refuses
// a shorter one before it asks the auth proxy (rclone's gofakes3,
// accessKeyMinLen).
const minKeyID = 3

// volumesKey is the key id for an app's volumes: its name, and
// "<app>.volumes" where that is too short, such as "hr" (E-1022). Both open
// the same folder.
func volumesKey(app string) string {
	if len(app) < minKeyID {
		return app + ".volumes"
	}
	return app
}

const resticRepository = "s3:" + gatewayURL + "/volumes"

// backupResources are the per-app credentials and, for apps with a
// database, the barman object store. A copy gets its original's keys for
// reading (E-318): the gateway serves a key id ending in ".read" read-only.
func backupResources(app *cellv1.App, t *backupTarget) []client.Object {
	volumes, db := volumesKey(app.BackupApp()), app.BackupApp()+".db"
	if app.Spec.CopyOf != nil {
		volumes, db = app.BackupApp()+".read", db+".read"
	}
	objs := []client.Object{
		&corev1.Secret{
			ObjectMeta: meta(app, backupSecret),
			StringData: map[string]string{
				// barman-cloud and restic name the same things differently
				"REGION":            gatewayRegion,
				"AWS_ACCESS_KEY_ID": volumes, "AWS_SECRET_ACCESS_KEY": t.appSecret(volumes), "AWS_DEFAULT_REGION": gatewayRegion,
				"RESTIC_PASSWORD":     t.Password,
				"CRYPT_ACCESS_KEY_ID": db, "CRYPT_ACCESS_SECRET_KEY": t.appSecret(db),
			},
		},
	}
	if !app.Postgres() {
		return objs
	}
	return append(objs, objectStore(cryptStore, Namespace(app.Name), backupSecret, t.KeepDays, labels(app)))
}

// objectStore is a barman object store at the gateway, keyed by the crypt
// keys of Secret secret, that keeps base backups for keepDays.
func objectStore(name, ns, secret string, keepDays int, l map[string]string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "barmancloud.cnpg.io/v1", "kind": "ObjectStore",
		"metadata": map[string]any{"name": name, "namespace": ns, "labels": toAny(l)},
		"spec": map[string]any{
			"retentionPolicy": fmt.Sprintf("%dd", keepDays),
			"configuration": map[string]any{
				"destinationPath": "s3://postgres",
				"endpointURL":     gatewayURL,
				"s3Credentials": map[string]any{
					"accessKeyId":     map[string]any{"name": secret, "key": "CRYPT_ACCESS_KEY_ID"},
					"secretAccessKey": map[string]any{"name": secret, "key": "CRYPT_ACCESS_SECRET_KEY"},
					"region":          map[string]any{"name": secret, "key": "REGION"},
				},
				// Four files at once, so a database that writes a lot gets rid
				// of its log as fast as with larger ones (E-1127).
				"wal": map[string]any{"compression": "gzip", "maxParallel": int64(4)},
				// A base backup begins with a checkpoint. PostgreSQL spreads one
				// over minutes, a tenth of a second for each page, unless it is
				// told that somebody waits (E-1237).
				"data": map[string]any{"compression": "gzip", "immediateCheckpoint": true},
			},
		},
	}}
}

// newServerName names a fresh WAL archive, always an encrypted one. Every
// database cluster gets its own: the archive of a restored cluster must not
// mix with its origin's. It tells the major version of the database, as only
// that one reads it (E-1431); image is what the database runs.
func newServerName(now time.Time, image string) string {
	name := cryptArchive + now.UTC().Format("20060102t150405")
	if major := majorOf(image); major > firstMajor {
		name += "-pg" + strconv.Itoa(major)
	}
	return name
}

func archiverPlugin(serverName string) map[string]any { return storePlugin(cryptStore, serverName) }

// storePlugin archives a database's WAL to serverName in object store store.
func storePlugin(store, serverName string) map[string]any {
	return map[string]any{
		"name": barmanPlugin, "isWALArchiver": true,
		"parameters": map[string]any{"barmanObjectName": store, "serverName": serverName},
	}
}

// serverName reads the WAL archive name of a database cluster ("" if none).
func serverName(cluster *unstructured.Unstructured) string {
	plugins, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "plugins")
	for _, p := range plugins {
		m, _ := p.(map[string]any)
		if m["name"] == barmanPlugin {
			if sn, _, _ := unstructured.NestedString(m, "parameters", "serverName"); sn != "" {
				return sn
			}
		}
	}
	return ""
}

// jobName keeps generated Job names within the 63 character limit.
func jobName(prefix, name string) string {
	n := prefix + "-" + name
	if len(n) <= 63 {
		return n
	}
	h := sha256.Sum256([]byte(n))
	return strings.TrimRight(n[:54], "-.") + "-" + hex.EncodeToString(h[:])[:8]
}

// resticPrelude runs every restic of a script in the background, so that a
// stop request (SIGTERM to the shell, which as PID 1 would not pass it on)
// reaches restic: it then removes its repository lock instead of being
// killed with it held. Each restic names its step for the watchdog
// (E-520). The shell knows $! as soon as restic runs; a name of our own for it
// came a moment later, and a stop in between left restic running.
const resticPrelude = `set -eu
trap '[ -z "${!:-}" ] || { kill -TERM "$!" 2>/dev/null || :; wait "$!" || :; }; exit 143' TERM
restic() {
  case $1 in
    backup) printf %s "the copy to the backup target" ;;
    forget|prune) printf %s "the cleanup of old copies in the backup target" ;;
    restore) printf %s "the copy back from the backup target" ;;
    *) printf %s "reaching the backup target" ;;
  esac > /tmp/step
  command restic "$@" & wait "$!"
}
`

// resticOpen starts the script of every job that writes to a repository
// (E-1051): it makes one that is not there yet (exit 10) and takes away the
// lock a killed restic left, or a lost target: one not refreshed for half an
// hour, which nobody holds any more. Anything else ends the script with
// restic's own words, such as a wrong password. The jobs that only read use
// --no-lock: they neither wait for such a lock nor leave one, and a copy's
// key could not write one (E-318). Nothing prunes beside them, or, for the
// list of what changed, they fail and are asked again.
const resticOpen = `restic unlock > /dev/null || { rc=$?; [ "$rc" -eq 10 ] || exit "$rc"; restic init > /dev/null; }
`

// resticMend follows resticOpen in a copy that knows of damage in the target
// (MEND, E-1064). restic takes what its index names for there: once the
// target lost or changed a file, every later copy says it worked, writes
// nothing of what is missing, and none of them comes back. So what is gone or
// cut short leaves the index, a file that was changed leaves the repository
// with its whole parts written anew, and the copy after it reads everything
// again ($force) and writes what the app still has. What only older copies
// held stays lost with them. It reads the data back (READ says how much) only
// while no file is missing, and nothing in it keeps the copy from being made.
// $mended is how many files it found.
// ponytail: four hours of reading back, some hundred GB; past that only what
// is missing is found.
const resticMend = `force="" mended=0
if [ -n "${MEND:-}" ]; then
  force=--force
  restic repair index --retry-lock 5m > /tmp/mend 2>&1 || :
  mended=$(grep -cE 'not found pack file|^reindexing pack file .* unexpected size' /tmp/mend || :)
  if [ "$mended" -eq 0 ]; then
    timeout 14400 restic check --no-lock "$READ" > /tmp/mend 2>&1 || :
    cd /tmp/
    for p in $(sed -n 's/.*restic repair packs \([0-9a-f ]*\).*/\1/p' /tmp/mend); do
      mended=$((mended + 1))
      restic repair packs --retry-lock 5m "$p" > /dev/null 2>&1 || :
      rm -f "/tmp/pack-$p"
    done
    cd "$OLDPWD"
  fi
fi
`

// resticJob runs a restic script in the app namespace with the given
// volumes mounted at /data/<claim>. Its result is the container's
// termination message (stdout redirected there by the script).
func resticJob(app *cellv1.App, image, name, script string, claims []string, readOnly bool, env ...corev1.EnvVar) *batchv1.Job {
	secret := func(key string) corev1.EnvVar {
		return corev1.EnvVar{Name: key, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: backupSecret}, Key: key}}}
	}
	container := corev1.Container{
		Name:      "restic",
		Image:     image,
		Command:   []string{"sh", "-c", resticPrelude + script},
		Resources: ownWork,
		Env: append([]corev1.EnvVar{
			{Name: "RESTIC_REPOSITORY", Value: resticRepository},
			{Name: "RESTIC_CACHE_DIR", Value: "/tmp/restic-cache"},
			{Name: "APP", Value: app.BackupApp()},
			secret("AWS_ACCESS_KEY_ID"), secret("AWS_SECRET_ACCESS_KEY"), secret("AWS_DEFAULT_REGION"), secret("RESTIC_PASSWORD"),
		}, env...),
		VolumeMounts: []corev1.VolumeMount{{Name: "cell", MountPath: resticDataRoot + "/.cell"}},
		// restic's error is on stderr: a failed job reports its log tail.
		TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
	}
	// In memory: a backup stages the app's keys there (E-501).
	volumes := []corev1.Volume{{Name: "cell", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory}}}}
	for i, c := range claims {
		v := fmt.Sprintf("v%d", i)
		volumes = append(volumes, corev1.Volume{Name: v, VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: c, ReadOnly: readOnly}}})
		container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{Name: v, MountPath: resticDataRoot + "/" + c, ReadOnly: readOnly})
	}
	job := &batchv1.Job{
		ObjectMeta: meta(app, name),
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(1)),
			TTLSecondsAfterFinished: ptr(int32(7 * 24 * 3600)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: backupPodLabels(app)},
				// Where the app may run (E-350): it reads and writes the app's
				// data. onNode replaces it with the node holding the volumes,
				// where the app's own pod ran.
				Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Affinity: placement(app), Containers: []corev1.Container{container}, Volumes: volumes},
			},
		},
	}
	// A lookup or a mark; a backup's or a restore's copy sets its own.
	limited(job, shortLimit, false, false)
	return job
}

// baseBackupJob fails unless base backup d is in its live archive
// (barman-cloud-backup-show exits 1 for a backup the archive does not
// hold, its log says so).
func baseBackupJob(app *cellv1.App, image, name string, d *cellv1.DatabaseBackup) *batchv1.Job {
	return barmanJob(app, image, name, "/venv/bin/barman-cloud-backup-show", barmanStore(d))
}

// barmanStore are the arguments that name base backup d in its archive.
func barmanStore(d *cellv1.DatabaseBackup) []string {
	return []string{"--cloud-provider", "aws-s3", "--endpoint-url", gatewayURL, "s3://postgres", d.ServerName, d.BackupID}
}

// ownWork is what the platform's own short jobs beside an app ask for:
// nothing, so a machine full of apps never holds up a backup, a restore or
// an update (E-797). The scheduler does not look at what a pod asks none of,
// while the least it asks is too much for a machine whose memory is all
// given away (E-1257). Left out it would be the namespace's default, and
// what they may take stays that.
var ownWork = corev1.ResourceRequirements{Requests: corev1.ResourceList{
	corev1.ResourceCPU: resource.MustParse("0"), corev1.ResourceMemory: resource.MustParse("0")}}

// barmanJob runs a barman command on the app's archives. It reaches them
// like the plugin: through the gateway, with the credentials of the
// archive's store.
func barmanJob(app *cellv1.App, image, name, command string, args []string) *batchv1.Job {
	secret := func(env, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: env, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: backupSecret}, Key: key}}}
	}
	return &batchv1.Job{
		ObjectMeta: meta(app, name),
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(1)),
			TTLSecondsAfterFinished: ptr(int32(7 * 24 * 3600)),
			// It reads or marks one base backup's entry (E-520).
			ActiveDeadlineSeconds: ptr(int64(shortLimit / time.Second)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: backupPodLabels(app)},
				Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Containers: []corev1.Container{{
					Name:      "barman",
					Image:     image,
					Command:   []string{command},
					Args:      args,
					Resources: ownWork,
					Env: []corev1.EnvVar{secret("AWS_ACCESS_KEY_ID", "CRYPT_ACCESS_KEY_ID"),
						secret("AWS_SECRET_ACCESS_KEY", "CRYPT_ACCESS_SECRET_KEY"), secret("AWS_DEFAULT_REGION", "REGION")},
					TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
				}}},
			},
		},
	}
}

// Scripts. They print their result as JSON into the termination message.
// The backup forgets before its copy, so its keep list is seconds old, at
// most 23 snapshots a run (1.5 KB of the message's 4096 bytes; later runs
// forget the rest). Its message starts with their IDs, written right after
// the forget, then holds the snapshot or the copy's error, then the
// prune's. It prunes when forget removed a snapshot, after every failed
// copy, and when the app's last backup failed ($PRUNE), which may have
// left the parts of a copy the watchdog stopped (E-520): on a full bucket
// no new snapshot moves the window on, so a prune that failed is tried
// again and frees what forget let go. A pod
// killed, or a forget that fails partway, before that line loses the IDs.
// Next come up to 3 kept backups on the app's list that the cell has no
// record of (E-403). A list it cannot read skips the forget. Its forgets
// and prune wait for the short lock of a keep job.
//
// What a run before left behind never keeps the copy from being made
// (E-1051). The lock of a killed copy blocks only forget and prune: they
// wait for the next backup, and the message says so. The lock of a killed
// prune blocks the copy too, until it is half an hour old and unlock takes
// it away: the copy waits that long, so neither the backup nor the change
// behind it fails. Only a backup job prunes, and an app has one at a time.
const (
	backupScript = resticOpen + resticMend + `printf '{"app":"%s","backup":"%s"}' "$APP" "$BACKUP" > /data/.cell/backup.json
[ -z "${MANIFEST:-}" ] || printf '%s' "$MANIFEST" > /data/.cell/app.yaml
mkdir -p /data/.cell/keys
[ ! -d ` + keysMount + ` ] || cp -RL ` + keysMount + `/. /data/.cell/keys/
keep=""
for k in $KEEP_BACKUPS; do keep="$keep --keep-tag backup=$k"; done
listed=""
: > /tmp/keeps
if restic snapshots --no-lock --json --host "$APP.keeps" > /tmp/keeps.json 2> /dev/null; then
  listed=1
  if grep -q '"id"' /tmp/keeps.json; then restic dump --no-lock --host "$APP.keeps" latest /keeps > /tmp/keeps || { listed=""; : > /tmp/keeps; }; fi
fi
for k in $(cat /tmp/keeps); do keep="$keep --keep-tag backup=$k"; done
set --
clean=0
if [ -n "$listed" ]; then
  restic forget --dry-run --no-lock --json --host "$APP" --keep-within "${KEEP_DAYS}d" $keep > /tmp/forget.json
  set -- $(awk '{ n = split($0, g, /"remove":/); for (i = 2; i <= n; i++) { sub(/"reasons":.*/, "", g[i]); print g[i] } }' /tmp/forget.json | grep -o '"id":"[0-9a-f]*"' | cut -d'"' -f4 | head -n 23)
  [ $# -eq 0 ] || restic forget --retry-lock 5m "$@" 2> /tmp/clean.err || { clean=$?; set --; }
  [ "$clean" -ne 0 ] || [ "$(grep -o '"id"' /tmp/keeps.json | wc -l)" -le 1 ] || restic forget --retry-lock 5m --host "$APP.keeps" --keep-last 1 > /dev/null 2> /tmp/clean.err || clean=$?
fi
printf 'removed %s: %s\n' $# "$*" > /dev/termination-log
n=0
for k in $(cat /tmp/keeps); do
  case " $KNOWN " in *" $k "*) continue ;; esac
  [ "$n" -lt 3 ] || break
  restic snapshots --no-lock --json --host "$APP" --tag "backup=$k" --latest 1 > /tmp/kept.json 2> /dev/null || continue
  grep -q '"id"' /tmp/kept.json || continue
  n=$((n + 1))
  printf 'kept %s %s\n' "$k" "$(grep -oE '"(id|time)":"[^"]*"|"db-(server|backup)=[^"]*"|"keys=recorded"' /tmp/kept.json | tr -d '"' | tr '\n' ' ')" >> /dev/termination-log
done
claims=""
for c in $CLAIMS; do claims="$claims --tag claim=$c"; done
[ -z "${BUCKET:-}" ] || claims="$claims --tag bucket=$(cat /data/.bucket/at)"
[ -z "${DUMP:-}" ] || claims="$claims --tag dump=$DUMP"
for try in 1 2 3 4 5 6 7 8 9; do
  copy=0
  restic backup --retry-lock 4m $force --host "$APP" --tag "backup=$BACKUP" --tag "db-server=$DB_SERVER" --tag "db-backup=$DB_BACKUP" --tag claims=recorded --tag keys=recorded $claims /data 2> /tmp/backup.err || copy=$?
  [ "$copy" -eq 11 ] || break
  restic unlock > /dev/null || :
done
if [ "$copy" -ne 0 ]; then
  printf 'backup failed: exit %s: %s\n' "$copy" "$(tail -c 500 /tmp/backup.err)" >> /dev/termination-log
else
  restic snapshots --no-lock --json --host "$APP" --tag "backup=$BACKUP" --latest 1 >> /dev/termination-log
  [ "$mended" -eq 0 ] || printf '\nmended: %s\n' "$mended" >> /dev/termination-log
fi
if [ "$clean" -eq 0 ] && { [ $# -gt 0 ] || [ "$copy" -ne 0 ] || [ -n "${PRUNE:-}" ]; }; then
  restic prune --retry-lock 5m 2> /tmp/clean.err || clean=$?
fi
[ "$clean" -eq 0 ] || printf '\nprune failed: exit %s: %s\n' "$clean" "$(tail -c 500 /tmp/clean.err)" >> /dev/termination-log
exit "$copy"`
	lookupScript = `if [ -n "${SNAPSHOT:-}" ]; then
  restic snapshots --no-lock --json "$SNAPSHOT" > /dev/termination-log
elif [ "$BACKUP" = latest ]; then
  restic snapshots --no-lock --json --host "$APP" --latest 1 > /dev/termination-log
else
  restic snapshots --no-lock --json --host "$APP" --tag "backup=$BACKUP" --latest 1 > /dev/termination-log
fi`
	restoreScript = `for claim in $CLAIMS; do
  restic restore --no-lock "$SNAPSHOT:/data/$claim" --target "/data/$claim" --delete
done
[ -z "${BUCKET:-}" ] || restic restore --no-lock "$SNAPSHOT:/data/.bucket" --target /data/.bucket
[ -z "${DUMP:-}" ] || restic restore --no-lock "$SNAPSHOT:/data/.database" --target /data/.database
echo '[]' > /dev/termination-log`
)

// maxManifestEnv is the largest manifest a backup's job takes along: an
// environment variable of Linux holds at most 128 KiB.
// ponytail: a larger one (files inlined) stays out; the catalog's entry of
// the name or an export brings such an app back.
const maxManifestEnv = 64 << 10

// snapshot is what restic prints for a snapshot (the fields we use).
type snapshot struct {
	ID   string   `json:"id"`
	Tags []string `json:"tags"`
	// mended is how many damaged files the copy's job found in the target.
	mended int
}

// tags returns every value of a repeated tag.
func (s snapshot) tags(key string) []string {
	var out []string
	for _, t := range s.Tags {
		if k, v, ok := strings.Cut(t, "="); ok && k == key {
			out = append(out, v)
		}
	}
	return out
}

func (s snapshot) tag(key string) string {
	for _, t := range s.Tags {
		if k, v, ok := strings.Cut(t, "="); ok && k == key {
			return v
		}
	}
	return ""
}

// jobResult reports the outcome of a Job as ensureChild read it: done, its
// termination message, and an error when it failed (with the message too).
func jobResult(ctx context.Context, c client.Client, job *batchv1.Job) (done bool, message string, err error) {
	finished, why := "", ""
	for _, cond := range job.Status.Conditions {
		if cond.Status == corev1.ConditionTrue && (cond.Type == batchv1.JobComplete || cond.Type == batchv1.JobFailed) {
			finished, why = string(cond.Type), cond.Message
			if cond.Reason == batchv1.JobReasonDeadlineExceeded && job.Spec.ActiveDeadlineSeconds != nil {
				why = "it ran longer than its limit of " + cell.Took(time.Duration(*job.Spec.ActiveDeadlineSeconds)*time.Second)
			}
		}
	}
	// By the Job's UID: pods of an earlier Job with the same name may linger.
	pods, err := jobPods(ctx, c, job)
	if err != nil {
		return false, "", err
	}
	if finished == "" {
		// Kubernetes takes two or three seconds to write under a Job what its
		// pod has said already, and somebody waits for most of them (E-1237).
		if !slices.ContainsFunc(pods, func(p corev1.Pod) bool { return p.Status.Phase == corev1.PodSucceeded }) {
			return false, "", nil
		}
		finished = string(batchv1.JobComplete)
	}
	oom := false
	for _, p := range pods {
		// An init container that failed ran last: its message says why.
		for _, st := range p.Status.InitContainerStatuses {
			if t := st.State.Terminated; t != nil && t.ExitCode != 0 {
				message, oom = st.Name+": "+t.Message, t.Reason == "OOMKilled"
				if oom {
					message = st.Name + ": " + errOutOfMemory.Error()
				}
			}
		}
		for _, st := range p.Status.ContainerStatuses {
			if t := st.State.Terminated; t != nil {
				if finished == string(batchv1.JobComplete) && t.ExitCode == 0 {
					return true, t.Message, nil
				}
				message, oom = t.Message, t.Reason == "OOMKilled"
				if oom {
					message = st.Name + ": " + errOutOfMemory.Error()
				}
			}
		}
	}
	if finished == string(batchv1.JobComplete) {
		return false, "", fmt.Errorf("job %s completed but its pod is gone", job.Name)
	}
	if oom {
		return true, message, fmt.Errorf("job %s failed: %s: %w", job.Name, message, errOutOfMemory)
	}
	// A Job stopped from outside (its deadline) has no container's word.
	message = cmp.Or(strings.TrimSpace(message), why)
	return true, message, fmt.Errorf("job %s failed: %s", job.Name, message)
}

// errOutOfMemory marks a Job whose container ran out of memory at its limit.
var errOutOfMemory = errors.New("it ran out of memory")

// removedLine splits what a backup job reported into the IDs of the
// snapshots its forget removed, its first line ("removed <count>: <ids>"),
// and the rest: the snapshot or the copy's error. A line that is missing
// (a job from before) or malformed gives no IDs.
func removedLine(message string) ([]string, string) {
	line, rest, _ := strings.Cut(message, "\n")
	line, ok := strings.CutPrefix(line, "removed ")
	if !ok {
		return nil, message
	}
	count, list, _ := strings.Cut(line, ":")
	ids := strings.Fields(list)
	malformed := func(id string) bool { b, err := hex.DecodeString(id); return err != nil || len(b) != 32 }
	if n, err := strconv.Atoi(count); err != nil || n != len(ids) || slices.ContainsFunc(ids, malformed) {
		return nil, rest
	}
	return ids, rest
}

// backupResult reads what a backup job reported after its removed line and
// the kept backups it found: its snapshot, with the damaged files it found,
// then the error of a prune that failed after it.
func backupResult(message string) (snapshot, string, error) {
	_, message = removedLine(message)
	_, message = keptLines(message)
	snap, pruneErr, _ := strings.Cut(message, "\nprune failed: ")
	snap, mended, _ := strings.Cut(snap, "\nmended: ")
	s, err := parseSnapshot(snap)
	s.mended, _ = strconv.Atoi(strings.TrimSpace(mended))
	return s, strings.TrimSpace(pruneErr), err
}

// parseSnapshot reads the single snapshot a script printed.
func parseSnapshot(message string) (snapshot, error) {
	var snaps []snapshot
	if err := json.Unmarshal([]byte(message), &snaps); err != nil {
		return snapshot{}, fmt.Errorf("restic output: %w", err)
	}
	if len(snaps) != 1 {
		return snapshot{}, fmt.Errorf("found %d matching snapshots", len(snaps))
	}
	return snaps[0], nil
}

// dataClaims lists the volumes of an app that restic covers (databases are
// backed up by barman, or as a dump, E-301).
func dataClaims(ctx context.Context, c client.Client, app *cellv1.App) ([]string, error) {
	var pvcs corev1.PersistentVolumeClaimList
	if err := c.List(ctx, &pvcs, client.InNamespace(Namespace(app.Name))); err != nil {
		return nil, err
	}
	var claims []string
	for _, p := range pvcs.Items {
		if p.Name == computerName {
			continue // work under way and a browser's sign-ins (E-1616)
		}
		_, isDB := p.Labels["cnpg.io/cluster"]
		if _, dumped := p.Labels[labelDatabase]; !isDB && !dumped {
			claims = append(claims, p.Name)
		}
	}
	return claims, nil
}

// claimNode is the node of a running pod with one of claims mounted, or ""
// when none runs. A pod that mounts such a claim too must run there: a
// ReadWriteOnce volume is attached to one node at a time. Only a running pod
// has its volumes attached; one waiting for them (a backup on the wrong
// node) does not count. The app's own come before its connector, which goes
// where they are (E-920).
// ponytail: one node for all claims; an app whose volumes are attached on
// different nodes needs a Job per node.
func claimNode(ctx context.Context, c client.Client, ns string, claims []string) (string, error) {
	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return "", err
	}
	node := ""
	for _, p := range pods.Items {
		if p.Spec.NodeName == "" || p.Status.Phase != corev1.PodRunning {
			continue
		}
		for _, v := range p.Spec.Volumes {
			if v.PersistentVolumeClaim != nil && slices.Contains(claims, v.PersistentVolumeClaim.ClaimName) {
				if node = p.Spec.NodeName; p.Labels[componentLabel] != cell.Connector {
					return node, nil
				}
			}
		}
	}
	return node, nil
}

// onNode keeps a pod on the named node, if any.
func onNode(spec *corev1.PodSpec, node string) {
	if node == "" {
		return
	}
	spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{
			MatchFields: []corev1.NodeSelectorRequirement{{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{node}}},
		}}},
	}}
}

// pinnedNode is the node onNode keeps a pod on, or "".
func pinnedNode(spec *corev1.PodSpec) string {
	if a := spec.Affinity; a != nil && a.NodeAffinity != nil && a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
		for _, t := range a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms {
			for _, f := range t.MatchFields {
				if f.Key == "metadata.name" && f.Operator == corev1.NodeSelectorOpIn && len(f.Values) == 1 {
					return f.Values[0]
				}
			}
		}
	}
	return ""
}

// staleJob deletes a Job that is not kept on node, where its volumes are
// attached now (the app moved, or the Job is from before it was kept
// there), while none of its pods has started: it would wait for the
// volumes for good and hold its locks. A pod that has not started has not
// touched the backup. It reports whether the Job is deleted or still being
// deleted; the caller creates it again once it is gone. In the foreground:
// the Job is gone only after its pods, so a pod that started after the check
// never runs next to the new one.
func (r *BackupReconciler) staleJob(ctx context.Context, job *batchv1.Job, node string) (bool, error) {
	if job.DeletionTimestamp != nil {
		return true, nil
	}
	if node == "" || pinnedNode(&job.Spec.Template.Spec) == node {
		return false, nil
	}
	// Past the cache: a pod that has just started must not look pending.
	pods, err := jobPods(ctx, apiReader(r.Reader, r), job)
	if err != nil {
		return false, err
	}
	for _, p := range pods {
		if p.Status.Phase != corev1.PodPending {
			return false, nil
		}
	}
	uid := job.UID
	err = r.Delete(ctx, job, client.Preconditions{UID: &uid}, client.PropagationPolicy(metav1.DeletePropagationForeground))
	return true, client.IgnoreNotFound(err)
}

// createOnce creates an object unless it exists.
func createOnce(ctx context.Context, c client.Client, o client.Object) error {
	if err := c.Create(ctx, o); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// labelRun binds a Job or database backup to the run (Backup or Restore)
// that created it, by UID: names repeat when a run is deleted and created
// again, results of the earlier run must not count for the new one.
var labelRun = cellv1.GroupVersion.Group + "/run-uid"

// ensureChild creates o for the run with the given UID and fills o with the
// child as it is now. It reports true only for a child of this run, so the
// caller never reads the status of an earlier run's child of the same name
// (also not from a cache that has not seen the replacement yet). A leftover
// of an earlier run is deleted; ensureChild then reports false and the
// caller tries again later.
func ensureChild(ctx context.Context, c client.Client, o client.Object, uid string) (bool, error) {
	l := o.GetLabels()
	if l == nil {
		l = map[string]string{}
	}
	l[labelRun] = uid
	o.SetLabels(l)
	if err := c.Create(ctx, o); err == nil || !apierrors.IsAlreadyExists(err) {
		return err == nil, err
	}
	existing := o.DeepCopyObject().(client.Object)
	existing.SetLabels(nil)
	if err := c.Get(ctx, client.ObjectKeyFromObject(o), existing); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if existing.GetLabels()[labelRun] == uid {
		reflect.ValueOf(o).Elem().Set(reflect.ValueOf(existing).Elem())
		return true, nil
	}
	if existing.GetDeletionTimestamp() == nil {
		// Only the object that was read: a stale read must not delete the
		// replacement.
		rv := existing.GetResourceVersion()
		err := c.Delete(ctx, existing, client.PropagationPolicy(metav1.DeletePropagationBackground),
			client.Preconditions{ResourceVersion: &rv})
		if client.IgnoreNotFound(err) != nil && !apierrors.IsConflict(err) {
			return false, err
		}
	}
	return false, nil
}
