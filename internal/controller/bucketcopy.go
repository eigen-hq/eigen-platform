package controller

import (
	"strconv"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
)

// An app's bucket in a backup (E-642). Its objects never pass through the
// machine's disk: rclone copies them from the object storage straight to
// the backup target, through the gateway, which encrypts them with the
// app's database archive (<root>/apps/<app>/crypt/bucket). There
//
//	current/          the bucket as of the last run
//	changed/<at>/     what the run <at> replaced or deleted
//
// so a run sends only new and changed objects. The list of the bucket's
// objects and the run's time go into the restic snapshot (bucketStage) with
// the rest of the app. An object of that list lies in the first changed
// folder after the snapshot's run that has it, else in current. A changed
// folder goes once no snapshot is older than it.
//
// ponytail: rclone asks for each object's time with a request of its own
// (HEAD) at both ends; a bucket of millions of objects on an S3 target
// takes hours to compare. A listing kept from the last run would spare it.
const (
	// bucketStage holds the list and the time in a backup's or a restore's
	// job; a claim name never starts with a dot.
	bucketStage = resticDataRoot + "/.bucket"
	// bucketSample is how much of a bucket a restore test brings back: all
	// of a small one, objects picked at random of a large one. That the
	// target holds every other object is checked by its listing.
	bucketSample = 5 << 30

	// bucketOldestScript notes the oldest run a snapshot of the app still
	// needs. Without an answer nothing is cleaned up.
	bucketOldestScript = `set -eu
restic snapshots --no-lock --json --host "$APP" 2>/dev/null | grep -o '"bucket=[^"]*"' | cut -d= -f2 | tr -d '"' | sort | head -n 1 > "$STAGE/oldest" || :`

	// bucketBackupScript copies the bucket. A try that failed may have set
	// objects aside already, so each try has a folder of its own: a later
	// one must not replace what an earlier one kept.
	bucketBackupScript = `set -eu
oldest=$(cat "$STAGE/oldest" 2>/dev/null || :)
if [ -n "$oldest" ]; then
  { rclone lsf --dirs-only gw:bucket/changed 2>/dev/null || :; } | tr -d / | grep . | while read -r d; do
    [ "$(printf '%s\n%s\n' "$d" "$oldest" | sort | tail -n 1)" != "$oldest" ] || rclone purge "gw:bucket/changed/$d" < /dev/null
  done
fi
try=1
while :; do
  at=$(date -u +%Y%m%dt%H%M%Sz)
  if rclone sync --retries 1 --stats 0 "bucket:$BUCKET" gw:bucket/current --backup-dir "gw:bucket/changed/$at"; then break; fi
  [ "$try" -lt 3 ] || { echo "the bucket's objects were not all copied to the backup target"; exit 1; }
  try=$((try + 1))
  sleep 2
done
rc=0
rclone lsf -R --files-only --format sp --separator ' ' gw:bucket/current > "$STAGE/objects" || rc=$?
# An empty bucket leaves no folder: rclone says so with exit 3.
[ "$rc" = 0 ] || [ "$rc" = 3 ] || exit "$rc"
printf %s "$at" > "$STAGE/at"`

	// bucketRestoreScript makes the bucket hold exactly the snapshot's
	// objects. Before it touches the bucket it checks that the target has
	// every one of them, and after it that the bucket does.
	bucketRestoreScript = `set -eu
[ -s "$STAGE/at" ] || { echo "this backup holds no list of the bucket's objects: it cannot restore the bucket"; exit 1; }
list() {
  rc=0
  rclone lsf -R --files-only --format sp --separator ' ' "$1" > "$2" || rc=$?
  [ "$rc" = 0 ] || [ "$rc" = 3 ] || exit "$rc"
}
list gw:bucket/current "$STAGE/current"
list gw:bucket/changed "$STAGE/changed"
mkdir -p "$STAGE/from"
if [ -n "${SAMPLE:-}" ]; then shuf "$STAGE/objects" > "$STAGE/order"; else cp "$STAGE/objects" "$STAGE/order"; fi
: > "$STAGE/want"
: > "$STAGE/missing"
awk -v at="$(cat "$STAGE/at")" -v stage="$STAGE" -v sample="${SAMPLE:-0}" '
{ size = $1; path = substr($0, length($1) + 2) }
part == 1 { want[path] = size; order[++n] = path; next }
part == 2 {
  i = index(path, "/"); run = substr(path, 1, i - 1); path = substr(path, i + 1)
  if (run "" > at "" && (path in want) && (!(path in from) || run "" < from[path])) { from[path] = run; has[path] = size }
  next
}
(path in want) && !(path in from) { from[path] = "current"; has[path] = size }
END {
  for (i = 1; i <= n; i++) {
    path = order[i]
    if (!(path in from) || has[path] != want[path]) { print path > (stage "/missing"); continue }
    if (sample > 0 && i > 1 && sum + want[path] > sample) continue
    sum += want[path]
    print path > (stage "/from/" from[path])
    print want[path] " " path > (stage "/want")
  }
}' part=1 "$STAGE/order" part=2 "$STAGE/changed" part=3 "$STAGE/current"
if [ -s "$STAGE/missing" ]; then
  echo "the backup target lacks $(wc -l < "$STAGE/missing" | tr -d ' ') of the bucket's $(wc -l < "$STAGE/objects" | tr -d ' ') objects, the first: $(head -n 1 "$STAGE/missing" | cut -c1-200)"
  exit 1
fi
sort "$STAGE/want" > "$STAGE/wanted"
list "bucket:$BUCKET" "$STAGE/have"
awk '{ path = substr($0, length($1) + 2) } part == 1 { keep[path] = 1; next } !(path in keep) { print path }' part=1 "$STAGE/want" part=2 "$STAGE/have" > "$STAGE/extra"
[ ! -s "$STAGE/extra" ] || rclone delete --stats 0 --files-from-raw "$STAGE/extra" "bucket:$BUCKET"
for f in "$STAGE"/from/*; do
  [ -e "$f" ] || continue
  case ${f##*/} in current) dir=current ;; *) dir=changed/${f##*/} ;; esac
  rclone copy --stats 0 --files-from-raw "$f" "gw:bucket/$dir" "bucket:$BUCKET"
done
list "bucket:$BUCKET" "$STAGE/have"
sort "$STAGE/have" | cmp -s - "$STAGE/wanted" || { echo "the bucket does not hold what the backup has after the copy"; exit 1; }`
)

// bucketRemote is rclone's remote "bucket" with the app's own key, and the
// bucket's name as BUCKET, which also tells a script that there is one.
func bucketRemote() []corev1.EnvVar {
	from := func(key string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: bucketSecret}, Key: key}}
	}
	return []corev1.EnvVar{
		{Name: "BUCKET", ValueFrom: from("bucket")},
		{Name: "RCLONE_CONFIG_BUCKET_TYPE", Value: "s3"},
		{Name: "RCLONE_CONFIG_BUCKET_PROVIDER", Value: "Other"},
		{Name: "RCLONE_CONFIG_BUCKET_ENDPOINT", Value: bucketURL},
		{Name: "RCLONE_CONFIG_BUCKET_REGION", Value: gatewayRegion},
		{Name: "RCLONE_CONFIG_BUCKET_FORCE_PATH_STYLE", Value: "true"},
		{Name: "RCLONE_CONFIG_BUCKET_NO_CHECK_BUCKET", Value: "true"},
		{Name: "RCLONE_CONFIG_BUCKET_ACCESS_KEY_ID", ValueFrom: from("accessKeyId")},
		{Name: "RCLONE_CONFIG_BUCKET_SECRET_ACCESS_KEY", ValueFrom: from("secretAccessKey")},
	}
}

// withBucket adds the app's bucket to a backup or restore job of restic: a
// backup copies its objects to the target before restic takes their list,
// a restore brings them back after restic brought the list. sample, for a
// restore, is how many bytes of a large bucket it brings back; 0: all.
func withBucket(job *batchv1.Job, resticImage, rcloneImage string, restore bool, sample int64) {
	spec := &job.Spec.Template.Spec
	stage := corev1.EnvVar{Name: "STAGE", Value: bucketStage}
	c := corev1.Container{
		Name:    "bucket",
		Image:   rcloneImage,
		Command: []string{"sh", "-c", bucketBackupScript},
		Env:     append(append(bucketRemote(), gatewayRemote(backupSecret, "CRYPT_ACCESS_KEY_ID", "CRYPT_ACCESS_SECRET_KEY")...), stage),
	}
	if restore {
		c.Command[2] = bucketRestoreScript
		if sample > 0 {
			c.Env = append(c.Env, corev1.EnvVar{Name: "SAMPLE", Value: strconv.FormatInt(sample, 10)})
		}
	} else {
		oldest := corev1.Container{
			Name:                     "bucket-oldest",
			Image:                    resticImage,
			Command:                  []string{"sh", "-c", bucketOldestScript},
			Resources:                ownWork,
			Env:                      append(append([]corev1.EnvVar{}, spec.Containers[0].Env...), stage),
			VolumeMounts:             []corev1.VolumeMount{{Name: "bucket", MountPath: bucketStage}},
			TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
		}
		spec.InitContainers = append(spec.InitContainers, oldest)
	}
	stageIn(job, "bucket", bucketStage, bucketRemote()[0], c, restore)
}
