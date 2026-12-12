package controller

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// A lost cell's backups (E-522). A new cell set up with the lost one's
// backup target, folder and backup key finds the apps whose backups lie
// there and that do not run here, with every backup and the manifest the
// newest holds, so an admin brings them back by picking, not by name. The
// backups are encrypted, so a Job with restic reads them, with the
// gateway's key to the folder's apps that writes nothing, and prints what
// it found; the operator reads its log and writes ConfigMap
// cell.FoundBackupsMap, which the API serves.

const (
	findJob    = "find-backups"
	findSecret = "cell-found-backups"
	// findEvery is how often the cell looks by itself; an admin asks for
	// a look at once (FoundRequestedKey).
	findEvery = 6 * time.Hour
	findTick  = 30 * time.Second
	// findWait is the most a look may take.
	findWait = 30 * time.Minute
	// findShown is how many of an app's backups the cell lists.
	findShown = 30
	findLog   = 8 << 20
)

// foundName is an app's name, as the API takes one.
var foundName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// findScript prints, for each app, a line "app <name>", then "snapshots
// <json>" or "error <what restic said>", then "manifest <base64>" when the
// newest backup holds its app.yaml.
const findScript = `set -u
export RESTIC_CACHE_DIR=/tmp/cache HOME=/tmp
for a in $APPS; do
  echo "app $a"
  export RESTIC_REPOSITORY="s3:$GATEWAY/$a/volumes"
  if restic snapshots --no-lock --json --host "$a" > /tmp/snaps 2> /tmp/err; then
    printf 'snapshots %s\n' "$(tr -d '\n' < /tmp/snaps)"
    if restic dump --no-lock --host "$a" latest /data/.cell/app.yaml > /tmp/app.yaml 2> /dev/null; then
      printf 'manifest %s\n' "$(base64 < /tmp/app.yaml | tr -d '\n')"
    fi
  else
    printf 'error %s\n' "$(grep -v '^$' /tmp/err | head -n 1)"
  fi
done
echo end`

// BackupFinder looks for a lost cell's backups now and then, and when the
// API asks.
type BackupFinder struct {
	client.Client
	Reader      client.Reader
	ResticImage string
	Logs        Logs
	Now         func() time.Time
}

func (f *BackupFinder) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// Start looks every findTick whether a look is due or one ended.
func (f *BackupFinder) Start(ctx context.Context) error {
	for {
		if err := f.step(ctx); err != nil {
			ctrl.Log.Error(err, "looking for a lost cell's backups")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(findTick):
		}
	}
}

// NeedLeaderElection: one operator looks.
func (f *BackupFinder) NeedLeaderElection() bool { return true }

func (f *BackupFinder) step(ctx context.Context) error {
	rd := apiReader(f.Reader, f)
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap}, &cm)
	if apierrors.IsNotFound(err) {
		cm = corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap},
			Data: map[string]string{cell.FoundKey: `{"checked":"0001-01-01T00:00:00Z","apps":[]}`}}
		if err := f.Create(ctx, &cm); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	var found cell.FoundBackups
	if raw := cm.Data[cell.FoundKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &found); err != nil {
			return fmt.Errorf("%s: %w", cell.FoundBackupsMap, err)
		}
	}
	requested, _ := time.Parse(time.RFC3339Nano, cm.Data[cell.FoundRequestedKey])
	var job batchv1.Job
	err = rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: findJob}, &job)
	if err == nil {
		return f.collect(ctx, &cm, found, &job)
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	if !found.Checked.IsZero() && f.now().Sub(found.Checked) < findEvery && !requested.After(found.Checked) {
		return nil
	}
	return f.look(ctx, &cm, found)
}

// look lists the app folders of the cell's part of the target and starts
// the Job that reads those of apps not here.
func (f *BackupFinder) look(ctx context.Context, cm *corev1.ConfigMap, found cell.FoundBackups) error {
	t, err := loadTarget(ctx, apiReader(f.Reader, f))
	if err != nil {
		return err
	}
	if t == nil {
		return f.write(ctx, cm, cell.FoundBackups{Checked: f.now(), Apps: []cell.FoundApp{}, Error: "the cell has no backup target: set the one the lost cell used"})
	}
	st := &s3.Client{URL: gatewayURL, Region: gatewayRegion, KeyID: cell.FoundBackupsKeyID, Secret: t.appSecret(cell.FoundBackupsKeyID),
		HTTP: &http.Client{Timeout: time.Minute}}
	folders, err := st.Buckets(ctx)
	if err != nil {
		return f.write(ctx, cm, cell.FoundBackups{Checked: f.now(), Apps: found.Apps, Error: "the backup target could not be read: " + err.Error()})
	}
	var apps cellv1.AppList
	if err := f.List(ctx, &apps); err != nil {
		return err
	}
	var lost []string
	for _, name := range folders {
		// The platform's own (the mail server's copies) are cell-*.
		if !foundName.MatchString(name) || strings.HasPrefix(name, "cell-") ||
			slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Name == name }) {
			continue
		}
		lost = append(lost, name)
	}
	if len(lost) == 0 {
		return f.write(ctx, cm, cell.FoundBackups{Checked: f.now(), Apps: []cell.FoundApp{}})
	}
	if err := ensureBackupSecret(ctx, f.Client, findSecret, cell.FoundBackupsKeyID, t); err != nil {
		return err
	}
	if err := f.Create(ctx, findBackupsJob(f.ResticImage, lost)); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	found.Looking = true
	return f.write(ctx, cm, found)
}

// collect reads a Job that ended and lets it go; one that runs past
// findWait goes too, and the look says so.
func (f *BackupFinder) collect(ctx context.Context, cm *corev1.ConfigMap, found cell.FoundBackups, job *batchv1.Job) error {
	done, why := false, ""
	for _, c := range job.Status.Conditions {
		if c.Status == corev1.ConditionTrue && (c.Type == batchv1.JobComplete || c.Type == batchv1.JobFailed) {
			done, why = true, c.Message
		}
	}
	late := !job.CreationTimestamp.IsZero() && f.now().Sub(job.CreationTimestamp.Time) > findWait
	if !done && !late {
		return nil
	}
	end := func(next cell.FoundBackups) error {
		if err := f.write(ctx, cm, next); err != nil {
			return err
		}
		return client.IgnoreNotFound(f.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
	}
	next := cell.FoundBackups{Checked: f.now(), Apps: found.Apps}
	if !done {
		why, err := podWarning(ctx, apiReader(f.Reader, f), cell.SystemNamespace, job.Name)
		if err != nil {
			return err
		}
		next.Error = cell.TimedOut("The look into the backup target", findWait, cmp.Or(why, "restic did not finish reading the backups"),
			"The list shows what the look before found", "It looks again within 6 hours, or press Look again").String()
		return end(next)
	}
	var pods corev1.PodList
	if err := apiReader(f.Reader, f).List(ctx, &pods, client.InNamespace(cell.SystemNamespace),
		client.MatchingLabels{"batch.kubernetes.io/controller-uid": string(job.UID)}); err != nil {
		return err
	}
	var log []byte
	for _, p := range pods.Items {
		out, err := f.Logs(ctx, cell.SystemNamespace, p.Name, "find", false, findLog)
		if err == nil && bytes.Contains(out, []byte("\nend")) {
			log = out
		}
	}
	if log == nil {
		next.Error = cell.Failure{What: "The look into the backup target did not finish", Why: "its job ended without a list",
			Next: "Press Look again", Raw: cmp.Or(why, "no log")}.String()
		return end(next)
	}
	apps, err := readFound(log)
	if err != nil {
		next.Error = cell.Failure{What: "The look into the backup target did not finish", Why: "its list could not be read",
			Next: "Press Look again", Raw: err.Error()}.String()
		return end(next)
	}
	next.Apps = apps
	return end(next)
}

// write saves what the cell found, beside the API's request.
func (f *BackupFinder) write(ctx context.Context, cm *corev1.ConfigMap, found cell.FoundBackups) error {
	raw, err := json.Marshal(found)
	if err != nil {
		return err
	}
	before := cm.DeepCopy()
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data[cell.FoundKey] = string(raw)
	return f.Patch(ctx, cm, client.MergeFrom(before))
}

// findBackupsJob reads the backups of apps in cell-system: restic with the
// gateway's read-only key to the folder's apps.
func findBackupsJob(image string, apps []string) *batchv1.Job {
	secret := func(key string) corev1.EnvVar {
		return corev1.EnvVar{Name: key, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: findSecret}, Key: key}}}
	}
	labels := map[string]string{"app.kubernetes.io/name": findJob, componentLabel: backupClient}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: findJob, Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit:          ptr(int32(0)),
			ActiveDeadlineSeconds: ptr(int64(findWait / time.Second)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					SecurityContext: &corev1.PodSecurityContext{RunAsUser: ptr(int64(2000)), RunAsGroup: ptr(int64(2000)), RunAsNonRoot: ptr(true),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					Containers: []corev1.Container{{
						Name:    "find",
						Image:   image,
						Command: []string{"sh", "-c", findScript},
						Env: []corev1.EnvVar{
							{Name: "APPS", Value: strings.Join(apps, " ")}, {Name: "GATEWAY", Value: gatewayURL},
							secret("RESTIC_PASSWORD"), secret("AWS_ACCESS_KEY_ID"), secret("AWS_SECRET_ACCESS_KEY"), secret("AWS_DEFAULT_REGION"),
						},
						VolumeMounts: []corev1.VolumeMount{{Name: "tmp", MountPath: "/tmp"}},
						SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
							Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
					}},
					Volumes: []corev1.Volume{{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}},
				},
			},
		},
	}
}

// foundSnapshot is what restic prints of a snapshot, with its summary.
type foundSnapshot struct {
	snapshot
	Time    time.Time `json:"time"`
	Summary struct {
		Bytes int64 `json:"total_bytes_processed"`
	} `json:"summary"`
}

// readFound reads the Job's log: the apps with backups, by name.
func readFound(log []byte) ([]cell.FoundApp, error) {
	apps := []cell.FoundApp{}
	var a *cell.FoundApp
	sc := bufio.NewScanner(bytes.NewReader(log))
	sc.Buffer(make([]byte, 1<<20), findLog)
	for sc.Scan() {
		kind, rest, _ := strings.Cut(sc.Text(), " ")
		switch {
		case kind == "app":
			apps = append(apps, cell.FoundApp{Name: rest, Backups: []cell.FoundBackup{}})
			a = &apps[len(apps)-1]
		case a == nil:
		case kind == "snapshots":
			var snaps []foundSnapshot
			if err := json.Unmarshal([]byte(rest), &snaps); err != nil {
				return nil, fmt.Errorf("the backups of %s: %w", a.Name, err)
			}
			for _, s := range snaps {
				if name := s.tag("backup"); name != "" {
					a.Backups = append(a.Backups, cell.FoundBackup{Name: name, At: s.Time.UTC(), Bytes: s.Summary.Bytes,
						Keys: s.tag("keys") == "recorded", Database: s.tag("db-backup") != "" || s.tag("dump") != "", Bucket: s.tag("bucket") == "recorded"})
				}
			}
			slices.SortFunc(a.Backups, func(x, y cell.FoundBackup) int { return y.At.Compare(x.At) })
			a.Backups = a.Backups[:min(len(a.Backups), findShown)]
		case kind == "manifest":
			raw, err := base64.StdEncoding.DecodeString(rest)
			if err != nil {
				return nil, fmt.Errorf("the manifest of %s: %w", a.Name, err)
			}
			var app cellv1.App
			if yaml.Unmarshal(raw, &app) == nil {
				a.Manifest, a.Title = string(raw), app.Spec.Title
			}
		case kind == "error":
			a.Error = foundError(rest)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if !bytes.HasSuffix(bytes.TrimSpace(log), []byte("end")) {
		return nil, errors.New("the list stops before its end")
	}
	// A folder without a repository holds no backups: not an app of the
	// lost cell, as far as anyone can tell.
	return slices.DeleteFunc(apps, func(a cell.FoundApp) bool { return len(a.Backups) == 0 && a.Error == "" }), nil
}

// foundError says what restic's first line means for the admin.
func foundError(line string) string {
	switch {
	case strings.Contains(line, "wrong password") || strings.Contains(line, "no key found"):
		return "its backups are locked with another backup key: install this cell with the lost cell's backup key (CELL_BACKUP_PASSWORD) to read them"
	case strings.Contains(line, "does not exist") || strings.Contains(line, "Is there a repository"):
		return ""
	}
	return cell.Failure{What: "Its backups could not be read", Raw: line}.String()
}
