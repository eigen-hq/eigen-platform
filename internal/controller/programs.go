package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	progsource "github.com/eigen-hq/eigen-platform/internal/program/source"
)

const (
	programsJob    = "app-programs"
	programsSecret = "app-programs"
	programsTick   = 15 * time.Second
	// programsAgain is when a copy that failed is tried again.
	programsAgain = 10 * time.Minute
	programsWait  = 2 * time.Hour
	// programsTarget is the key of cell.ProgramsMap that says which target the
	// copies lie in. No app's name starts with a dot.
	programsTarget = ".target"
	// annotationPrograms on the Job are the images it copies, space separated.
	annotationPrograms = "cell.internal/programs"
)

// ProgramsKeeper keeps a copy of the programs the cell built itself in the
// backup target, and brings those of a lost cell's apps back into this one's
// registry before anybody brings the app back (E-1863). They lie nowhere else:
// without them an app came back only once somebody built it again.
type ProgramsKeeper struct {
	client.Client
	Reader client.Reader
	// Registry reads which images the cell has.
	Registry *oci.Registry
	// ResticImage moves the copies, SourceImage reads and writes the registry.
	ResticImage, SourceImage string
	Now                      func() time.Time
}

func (k *ProgramsKeeper) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

func (k *ProgramsKeeper) Start(ctx context.Context) error {
	return again(ctx, programsTick, "keeping the programs of own apps", k.step)
}

// NeedLeaderElection: one operator keeps them.
func (k *ProgramsKeeper) NeedLeaderElection() bool { return true }

func (k *ProgramsKeeper) step(ctx context.Context) error {
	rd := apiReader(k.Reader, k)
	t, err := loadTarget(ctx, rd)
	if err != nil || t == nil {
		return err
	}
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.ProgramsMap), &cm); client.IgnoreNotFound(err) != nil {
		return err
	}
	var job batchv1.Job
	err = rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: programsJob}, &job)
	if err == nil {
		return k.collect(ctx, &job)
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	where, err := targetMark(ctx, rd)
	if err != nil {
		return err
	}
	apps, err := k.apps(ctx, rd)
	if err != nil {
		return err
	}
	if cm.Data[programsTarget] != where {
		// Another place for backups holds none of them yet.
		if len(apps) == 0 {
			return nil
		}
		set := map[string]any{programsTarget: where}
		for name := range cm.Data {
			if name != programsTarget {
				set[name] = nil
			}
		}
		return k.note(ctx, set)
	}
	gone := map[string]any{}
	for name := range cm.Data {
		if name != programsTarget && !slices.ContainsFunc(apps, func(a cellv1.App) bool { return a.Name == name }) {
			gone[name] = nil
		}
	}
	if len(gone) > 0 {
		return k.note(ctx, gone)
	}
	for i := range apps {
		a := &apps[i]
		p, same := cell.ReadProgram(cm.Data, a)
		if same && (p.Kept || k.now().Sub(p.At) < programsAgain) {
			continue
		}
		images := cell.Programs(a)
		here, err := k.here(ctx, images)
		if err != nil {
			return err
		}
		if err := ensureBackupSecret(ctx, k.Client, programsSecret, cell.ProgramsKey, t); err != nil {
			return err
		}
		return client.IgnoreAlreadyExists(k.Create(ctx, programsCopy(k.ResticImage, k.SourceImage, a.Name, images, here)))
	}
	return nil
}

// apps are those with programs of the cell's own: first the ones that run
// here, then a lost cell's.
func (k *ProgramsKeeper) apps(ctx context.Context, rd client.Reader) ([]cellv1.App, error) {
	var list cellv1.AppList
	if err := k.List(ctx, &list); err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(list.Items, func(a cellv1.App) bool {
		return !a.DeletionTimestamp.IsZero() || a.Spec.OwnTrial() || a.Spec.CopyOf != nil || a.Labels[cellv1.LabelRestoreTest] != ""
	})
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.FoundBackupsMap), &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	var found cell.FoundBackups
	if raw := cm.Data[cell.FoundKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &found); err != nil {
			return nil, fmt.Errorf("%s: %w", cell.FoundBackupsMap, err)
		}
	}
	for _, f := range found.Apps {
		// One that cannot be read is said where the app is brought back.
		app, err := format.App([]byte(f.Manifest))
		if f.Manifest == "" || err != nil || app.Name != f.Name || slices.ContainsFunc(out, func(a cellv1.App) bool { return a.Name == f.Name }) {
			continue
		}
		out = append(out, *app)
	}
	return slices.DeleteFunc(out, func(a cellv1.App) bool { return len(cell.Programs(&a)) == 0 }), nil
}

// here tells whether the registry holds all of images.
func (k *ProgramsKeeper) here(ctx context.Context, images []string) (bool, error) {
	for _, i := range images {
		repo, digest, _ := strings.Cut(i, "@")
		_, err := k.Registry.Manifest(ctx, repo, digest)
		if errors.Is(err, oci.ErrGone) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// collect notes how a Job that ended went and lets it go.
func (k *ProgramsKeeper) collect(ctx context.Context, job *batchv1.Job) error {
	done, msg, err := jobResult(ctx, k, job)
	if !done {
		return err
	}
	p := cell.Program{Images: strings.Fields(job.Annotations[annotationPrograms]), At: k.now().UTC().Truncate(time.Second)}
	switch {
	case err != nil:
		p.Error = err.Error()
	case strings.TrimSpace(msg) == progsource.NoneKept:
		p.Error = "the backup target does not hold it"
	default:
		p.Kept = true
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := k.note(ctx, map[string]any{job.Labels[cellv1.LabelApp]: string(raw)}); err != nil {
		return err
	}
	return client.IgnoreNotFound(k.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

func (k *ProgramsKeeper) note(ctx context.Context, set map[string]any) error {
	raw, err := json.Marshal(map[string]any{"data": set})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ProgramsMap}}
	err = k.Patch(ctx, cm.DeepCopy(), client.RawPatch(types.MergePatchType, raw))
	if !apierrors.IsNotFound(err) {
		return err
	}
	if err := k.Create(ctx, cm.DeepCopy()); err != nil {
		return err
	}
	return k.Patch(ctx, cm, client.RawPatch(types.MergePatchType, raw))
}

// targetMark tells one place for backups from another.
func targetMark(ctx context.Context, rd client.Reader) (string, error) {
	var s corev1.Secret
	if err := rd.Get(ctx, system(cell.BackupTargetSecret), &s); err != nil {
		return "", err
	}
	h := sha256.New()
	for _, key := range slices.Sorted(maps.Keys(s.Data)) {
		_, _ = fmt.Fprintf(h, "%s %d ", key, len(s.Data[key]))
		_, _ = h.Write(s.Data[key])
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// programsSaveScript uploads the images of one app. The last three it ran
// stay: older ones are for a change nobody goes back to on a new cell.
const programsSaveScript = `set -eu
` + resticOpen + `fail() { tail -c 1000 /tmp/err > /dev/termination-log; exit 1; }
cd /work
set --
for i in $FOLDERS; do set -- "$@" --tag "image=$i"; done
restic backup --host "$APP" --group-by host "$@" . > /dev/null 2> /tmp/err || fail
restic forget --host "$APP" --group-by host --keep-last 3 --prune > /dev/null 2> /tmp/err || :`

// programsFetchScript brings the images of one app from the target. One it
// does not hold is no failure: the app says so, and is built again.
const programsFetchScript = `set -eu
export RESTIC_CACHE_DIR=/tmp/cache HOME=/tmp
fail() { tail -c 1000 /tmp/err > /dev/termination-log; exit 1; }
for i in $FOLDERS; do
  if ! restic snapshots --no-lock --json --host "$APP" --tag "image=$i" --latest 1 > /tmp/snaps 2> /tmp/err; then
    grep -qE 'does not exist|Is there a repository' /tmp/err || fail
    exit 0
  fi
  id=$(grep -o '"id":"[0-9a-f]*"' /tmp/snaps | tail -n 1 | cut -d'"' -f4)
  [ -n "$id" ] || exit 0
  restic restore --no-lock "$id:/work/$i" --target "/work/$i" > /dev/null 2> /tmp/err || fail
done
touch /work/` + progsource.Whole

// programsCopy is the Job that copies the images of app: from the registry to
// the target when they are here, and back when they are not.
func programsCopy(restic, platform, app string, images []string, here bool) *batchv1.Job {
	var folders []string
	for _, i := range images {
		folders = append(folders, i[strings.LastIndex(i, ":")+1:])
	}
	secret := func(name, from, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: from}, Key: key}}}
	}
	step := func(name, image string, command []string, env ...corev1.EnvVar) corev1.Container {
		return corev1.Container{Name: name, Image: image, Command: command, Resources: ownWork, Env: env,
			VolumeMounts: []corev1.VolumeMount{{Name: "work", MountPath: "/work"}, {Name: "tmp", MountPath: "/tmp"}},
			SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
				Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
			TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError}
	}
	target := func(script string) corev1.Container {
		return step("restic", restic, []string{"sh", "-c", script},
			corev1.EnvVar{Name: "APP", Value: app}, corev1.EnvVar{Name: "FOLDERS", Value: strings.Join(folders, " ")},
			corev1.EnvVar{Name: "RESTIC_REPOSITORY", Value: resticRepository}, corev1.EnvVar{Name: "RESTIC_CACHE_DIR", Value: "/tmp/cache"}, corev1.EnvVar{Name: "HOME", Value: "/tmp"},
			secret("RESTIC_PASSWORD", programsSecret, "RESTIC_PASSWORD"), secret("AWS_ACCESS_KEY_ID", programsSecret, "AWS_ACCESS_KEY_ID"),
			secret("AWS_SECRET_ACCESS_KEY", programsSecret, "AWS_SECRET_ACCESS_KEY"), secret("AWS_DEFAULT_REGION", programsSecret, "AWS_DEFAULT_REGION"))
	}
	password := secret("REGISTRY_PASSWORD", registrySecret, "password")
	first, then := step("keep", platform, append([]string{"/source", "keep", "/work"}, images...), password), target(programsSaveScript)
	if !here {
		first, then = target(programsFetchScript), step("put", platform, append([]string{"/source", "put", "/work"}, images...), password)
	}
	labels := map[string]string{"app.kubernetes.io/name": programsJob, componentLabel: backupClient, cellv1.LabelApp: app}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: programsJob, Labels: labels, Annotations: map[string]string{annotationPrograms: strings.Join(images, " ")}},
		Spec: batchv1.JobSpec{
			BackoffLimit:          ptr(int32(1)),
			ActiveDeadlineSeconds: ptr(int64(programsWait / time.Second)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: ptr(false),
					SecurityContext: &corev1.PodSecurityContext{RunAsUser: ptr(int64(2000)), RunAsGroup: ptr(int64(2000)), RunAsNonRoot: ptr(true), FSGroup: ptr(int64(2000)),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					InitContainers: []corev1.Container{first},
					Containers:     []corev1.Container{then},
					Volumes: []corev1.Volume{
						{Name: "work", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
					},
				},
			},
		},
	}
}
