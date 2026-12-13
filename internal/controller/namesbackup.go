package controller

import (
	"context"
	"slices"
	"strconv"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const (
	// namesBackupSecret holds the upload's restic password and gateway key;
	// the naming service's copies live at <root>/apps/cell-names (E-443).
	namesBackupSecret = "names-backup"
	// namesBackupAt is when the copy runs each day in the cell's time zone.
	namesBackupAt = 4 * time.Hour
)

// NamesBackup copies the naming service's zone into the cell's backup
// target each day, by a signed zone transfer from its DNS server (so any
// server that speaks the standard works), and keeps what the cell's
// retention says (E-443). A cell that leaves the zone leaves its marker there
// (E-453), so a cell the newest copy holds and the zone does not was lost (a
// new volume, a new cell): the same Job then loads the lost cells' addresses
// from that copy instead, if it is at most 7 days old (an older one may name
// addresses others hold by now). Cells that told their address since (E-449)
// keep it. It runs once the DNS server restarted too, so a lost zone comes
// back within minutes. The Jobs are the state: the health check reads them.
type NamesBackup struct {
	Client                 client.Client
	ResticImage, KnotImage string
	Now                    func() time.Time
}

func (n *NamesBackup) Start(ctx context.Context) error {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		if err := n.Run(ctx); err != nil {
			ctrl.Log.Error(err, "names backup")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Run starts a copy when one is due: each day, an hour after one that
// failed, and once the DNS server started after the last copy.
func (n *NamesBackup) Run(ctx context.Context) error {
	now := time.Now()
	if n.Now != nil {
		now = n.Now()
	}
	target, err := loadTarget(ctx, n.Client)
	if target == nil || err != nil {
		return err
	}
	var server appsv1.Deployment
	if err := n.Client.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.NamesDNS}, &server); err != nil {
		return client.IgnoreNotFound(err)
	}
	var jobs batchv1.JobList
	if err := n.Client.List(ctx, &jobs, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": cell.NamesBackupJob}); err != nil {
		return err
	}
	var last *batchv1.Job
	for i := range jobs.Items {
		if j := &jobs.Items[i]; last == nil || j.CreationTimestamp.After(last.CreationTimestamp.Time) {
			last = j
		}
	}
	if last != nil {
		// The counters miss a retry that runs after a failed first pod.
		if !jobFinished(last) {
			return nil // still running
		}
		started, err := n.serverStarted(ctx)
		if err != nil {
			return err
		}
		loc, err := cell.Zone(ctx, n.Client)
		if err != nil {
			return err
		}
		day := lastAt(now, loc, namesBackupAt)
		at := last.CreationTimestamp.Time
		failed := !slices.ContainsFunc(last.Status.Conditions, func(c batchv1.JobCondition) bool {
			return c.Type == batchv1.JobComplete && c.Status == corev1.ConditionTrue
		})
		if !at.Before(day) && !started.After(at) && (!failed || now.Sub(at) < time.Hour) {
			return nil
		}
	}
	if err := ensureBackupSecret(ctx, n.Client, namesBackupSecret, cell.NamesBackupKey, target); err != nil {
		return err
	}
	days, err := cell.RetentionDays(ctx, n.Client)
	if err != nil {
		return err
	}
	copies, err := cell.KeepCopies(ctx, n.Client)
	if err != nil {
		return err
	}
	return client.IgnoreAlreadyExists(n.Client.Create(ctx, namesBackupJob(n.KnotImage, n.ResticImage, now, days, copies)))
}

// serverStarted is when the DNS server's running pod started; zero while
// none runs.
func (n *NamesBackup) serverStarted(ctx context.Context) (time.Time, error) {
	var pods corev1.PodList
	if err := n.Client.List(ctx, &pods, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": cell.NamesDNS}); err != nil {
		return time.Time{}, err
	}
	var started time.Time
	for _, p := range pods.Items {
		if p.Status.Phase == corev1.PodRunning && p.Status.StartTime != nil && p.Status.StartTime.After(started) {
			started = p.Status.StartTime.Time
		}
	}
	return started, nil
}

// ensureBackupSecret writes what an upload of the cell's own data needs: the
// target's restic password and the key at the gateway for that data.
func ensureBackupSecret(ctx context.Context, c client.Client, name, key string, t *backupTarget) error {
	return ensureSystemSecret(ctx, c, name, map[string][]byte{"RESTIC_PASSWORD": []byte(t.Password), "AWS_ACCESS_KEY_ID": []byte(key),
		"AWS_SECRET_ACCESS_KEY": []byte(t.appSecret(key)), "AWS_DEFAULT_REGION": []byte(gatewayRegion)})
}

// ensureSystemSecret keeps Secret name in the platform's namespace at want.
func ensureSystemSecret(ctx context.Context, c client.Client, name string, want map[string][]byte) error {
	var s corev1.Secret
	err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &s)
	if apierrors.IsNotFound(err) {
		return c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name},
			Type: corev1.SecretTypeOpaque, Data: want})
	}
	if err != nil {
		return err
	}
	for k, v := range want {
		if string(s.Data[k]) != string(v) {
			s.Data = want
			return c.Update(ctx, &s)
		}
	}
	return nil
}

// namesCells prints the cells' records of a zone transfer (zone.txt in
// kdig's form): A and AAAA records whose name ends in a cell's label, and
// the marker that says when the cell last told its address. A label with
// its marker alone is a cell that is gone or blocked, not a lost one (E-453).
const namesCells = `cells() { awk -v z="$ZONE." '($4 == "A" || $4 == "AAAA" || $4 == "TXT" && $1 ~ /^_cell[.]/) && length($1) > length(z) + 1 && substr($1, length($1) - length(z) + 1) == z && substr($1, 1, length($1) - length(z) - 1) ~ /(^|[.])[a-z0-9-]*-[a-z0-9][a-z0-9][a-z0-9][a-z0-9][a-z0-9][a-z0-9]$/' "$1"; }
`

// The three steps of a copy. The zone, by a transfer signed with the
// naming service's key.
const namesZoneScript = `set -eu
kdig -y "hmac-sha256:names:$KEY" @cell-names-dns.cell-system.svc.cluster.local -p 53 AXFR "$ZONE" +nocomments > /work/axfr 2> /work/err ||
  { tail -c 1000 /work/err > /dev/termination-log; exit 1; }
awk '!/^;/ && $4 != "TSIG"' /work/axfr > /work/zone.txt
awk '$4 == "SOA" { found = 1 } END { exit !found }' /work/zone.txt ||
  { echo "the zone transfer of $ZONE returned no zone" > /dev/termination-log; exit 1; }`

// The upload, or, for a zone that lost cells, their records from the newest
// copy to load.
// ponytail: a cell that tells its address between the transfer and the load
// answers with both addresses until it tells it again the next day.
const namesUploadScript = `set -eu
cd /work
` + namesCells + `restic cat config >/dev/null 2>&1 || restic init >/dev/null
fail() { tail -c 1000 err > /dev/termination-log; exit 1; }
cells zone.txt > have.txt
n=$(wc -l < have.txt)
restic snapshots --host cell-names --latest 1 --json > snaps 2>err || fail
if grep -q '"id"' snaps; then
  restic dump --host cell-names latest /zone.txt > copy.txt 2>err || fail
  cells copy.txt | awk -v z="$ZONE." '
    { c = substr($1, 1, length($1) - length(z) - 1); sub(/.*[.]/, "", c) }
    FILENAME == "have.txt" { have[c]; next }
    !(c in have)' have.txt - > add.txt
  taken=$(grep -o '"time":"[^"]*' snaps | head -n 1 | cut -c9-27 | tr T ' ')
  # An older copy may name addresses others hold by now: not loaded.
  if [ -s add.txt ] && [ $(( $(date -u +%s) - $(date -u -d "$taken" +%s) )) -gt $((7 * 86400)) ]; then
    if [ "$n" -eq 0 ]; then
      echo "the zone holds no cell, and its newest copy ($taken UTC) is older than 7 days: not loaded" > /dev/termination-log
      exit 1
    fi
    : > add.txt
  fi
  [ ! -s add.txt ] || exit 0
fi
if [ "$n" -gt 0 ]; then
  restic backup --host cell-names --tag names --stdin --stdin-filename zone.txt < zone.txt >/dev/null 2>err || fail
  restic forget --host cell-names --keep-within "${KEEP_DAYS}d" --keep-last "$KEEP_COPIES" --prune >/dev/null 2>err || fail
  echo "copied the addresses of the zone's cells ($n records)" > result
else
  echo "nothing to copy: the zone holds no cell yet" > result
fi`

// The load of the records into the zone that lost their cells, in updates signed
// with the naming service's key, as it writes them.
const namesLoadScript = `set -eu
cd /work
if [ -s result ]; then cat result > /dev/termination-log; exit 0; fi
n=$(wc -l < add.txt)
{ echo "server cell-names-dns.cell-system.svc.cluster.local 53"; echo "zone $ZONE"
  awk '{ print "update add " $0 } NR % 100 == 0 { print "send" } END { if (NR % 100) print "send" }' add.txt; } |
  knsupdate -y "hmac-sha256:names:$KEY" > err 2>&1 || { tail -c 1000 err > /dev/termination-log; exit 1; }
echo "the zone had lost cells: loaded their addresses from the newest copy ($n records)" > /dev/termination-log`

func namesBackupJobName(run time.Time) string {
	return cell.NamesBackupJob + "-" + strconv.FormatInt(run.Unix(), 10)
}

// namesBackupJob runs the three steps in one pod: transfer and load with
// Knot's tools, the upload with restic.
func namesBackupJob(knot, restic string, run time.Time, days, copies int) *batchv1.Job {
	names := func(key string) corev1.EnvVar {
		return corev1.EnvVar{Name: key, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: "names"}, Key: key}}}
	}
	upload := func(key string) corev1.EnvVar {
		return corev1.EnvVar{Name: key, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: namesBackupSecret}, Key: key}}}
	}
	zone := []corev1.EnvVar{{Name: "ZONE", ValueFrom: names("NAMES_ZONE").ValueFrom}, {Name: "KEY", ValueFrom: names("NAMES_DNS_SECRET").ValueFrom}}
	step := func(name, image, script string, env []corev1.EnvVar) corev1.Container {
		return corev1.Container{
			Name:                     name,
			Image:                    image,
			Command:                  []string{"sh", "-c", script},
			Env:                      env,
			VolumeMounts:             []corev1.VolumeMount{{Name: "work", MountPath: "/work"}, {Name: "tmp", MountPath: "/tmp"}},
			SecurityContext:          &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
			TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
		}
	}
	uploadEnv := slices.Concat(zone[:1], []corev1.EnvVar{
		{Name: "RESTIC_REPOSITORY", Value: resticRepository},
		{Name: "RESTIC_CACHE_DIR", Value: "/tmp/cache"},
		{Name: "HOME", Value: "/tmp"},
		{Name: "KEEP_DAYS", Value: strconv.Itoa(days)},
		{Name: "KEEP_COPIES", Value: strconv.Itoa(copies)},
		upload("RESTIC_PASSWORD"), upload("AWS_ACCESS_KEY_ID"), upload("AWS_SECRET_ACCESS_KEY"), upload("AWS_DEFAULT_REGION"),
	})
	labels := map[string]string{"app.kubernetes.io/name": cell.NamesBackupJob}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: namesBackupJobName(run), Namespace: cell.SystemNamespace, Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(1)),
			TTLSecondsAfterFinished: ptr(int32(3 * 24 * 3600)),
			ActiveDeadlineSeconds:   ptr(int64(3600)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					// The update key stays on the primary's machine (E-443).
					NodeSelector: map[string]string{"node-role.kubernetes.io/control-plane": "true"},
					SecurityContext: &corev1.PodSecurityContext{RunAsUser: ptr(int64(53)), RunAsGroup: ptr(int64(53)),
						RunAsNonRoot: ptr(true), FSGroup: ptr(int64(53)), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					InitContainers: []corev1.Container{
						step("zone", knot, namesZoneScript, zone),
						step("upload", restic, namesUploadScript, uploadEnv),
					},
					Containers: []corev1.Container{step("load", knot, namesLoadScript, zone)},
					Volumes: []corev1.Volume{
						{Name: "work", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
					},
				},
			},
		},
	}
}
