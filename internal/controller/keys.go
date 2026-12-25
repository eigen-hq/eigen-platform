package controller

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/exec"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// An app's keys (E-501): the Secrets of its namespace its data may need. A
// backup's restic job mounts them and copies them into the snapshot, under
// keysPath. A restore reads them back with an exec in a pod that only
// waits, so their values pass through the operator's memory and appear in
// no log, termination message, status or job.
const (
	// keysMount is where a backup's job finds them, one directory a Secret.
	keysMount = "/app-keys"
	keysPath  = resticDataRoot + "/.cell/keys"
	// keysMax is the most a backup's keys come to as a tar archive.
	keysMax = 16 << 20
	// keysScript keeps the pod there until the operator read the keys and
	// deletes the job; its deadline ends one nobody read.
	keysScript = `sleep 86400 & child=$!; wait "$child"`
	// keysFailed starts a restore's message while the step is tried again.
	keysFailed = "the app's keys, trying again: "
	// keysDump ends with what restic said last, in a line of its own, when it
	// could not.
	keysDump = `restic dump --no-lock "$SNAPSHOT:` + keysPath + `" / 2>/tmp/said || { ended=$?; echo; tail -n 1 /tmp/said; exit "$ended"; }`
	// keysAgain is how long restic may end without the keys before that is a
	// backup with a part missing: a target that does not answer is tried by
	// restic itself for longer than the operator waits for it.
	keysAgain = 3 * time.Minute
)

// holdsKeys tells whether a backup of app takes s along and a restore puts
// it back. Of the platform's own those an app may have written into its
// data or encrypted it with; what belongs to the cell (the login proxy, the
// database's root, certificates, the call relay, the backup's own keys)
// stays the cell's. A copy keeps its own sign-in, bucket and keys to the
// platform: its original uses the ones in the backup (E-318). The login of
// a database the app shares is that database's. A person's assistant holds
// their sign-in in its credentials, which no backup takes (E-504).
func holdsKeys(app *cellv1.App, s *corev1.Secret) bool {
	if s.Name == exportSecret {
		return false // the key to an export's part, while one runs
	}
	if s.Labels[cellv1.LabelApp] == "" {
		return chartSecret(s)
	}
	if s.Labels[sharedOfLabel] != "" {
		return false
	}
	switch s.Name {
	case dbCredentials, mysqlName, cacheName:
		return true
	case cell.AppCredentialsSecret:
		return !app.Spec.IsAssistant()
	case oidcSecret, bucketSecret, cell.AppModelsSecret, cell.AppContextSecret, cell.SignInSecret:
		return app.Spec.CopyOf == nil
	}
	return strings.HasPrefix(s.Name, "secret-")
}

// chartSecret tells whether the app or its chart made s: not the platform,
// not its database, and not Helm's own record of the release, which holds
// every value of the chart.
func chartSecret(s *corev1.Secret) bool {
	return s.Labels[cellv1.LabelApp] == "" && s.Labels["cnpg.io/cluster"] == "" && !strings.HasPrefix(s.Name, "sh.helm.release.") &&
		(s.Type == corev1.SecretTypeOpaque || s.Type == "")
}

// generatedKey tells whether a chart made up the value v of key: one word
// under a name of a secret. A chart's Secret may hold rendered settings too
// (Forgejo's app.ini), which follow the cell the app runs in.
// ponytail: words, not knowledge of each chart; the weekly restore test
// finds an app whose key is named otherwise.
func generatedKey(key string, v []byte) bool {
	return cell.SecretName(key) && len(v) > 0 && !bytes.ContainsAny(v, " \t\n") && !bytes.Contains(v, []byte("://"))
}

// withKeys mounts the app's keys into the container of a backup's or an
// export's job.
func withKeys(ctx context.Context, c client.Reader, job *batchv1.Job, app *cellv1.App, container string) error {
	var secrets corev1.SecretList
	if err := c.List(ctx, &secrets, client.InNamespace(Namespace(app.Name))); err != nil {
		return err
	}
	spec := &job.Spec.Template.Spec
	main := slices.IndexFunc(spec.Containers, func(c corev1.Container) bool { return c.Name == container })
	if main < 0 {
		return fmt.Errorf("job %s has no container %s for the app's keys", job.Name, container)
	}
	for i := range secrets.Items {
		s := &secrets.Items[i]
		if !holdsKeys(app, s) {
			continue
		}
		v := fmt.Sprintf("k%d", i)
		src := &corev1.SecretVolumeSource{SecretName: s.Name}
		if s.Name == bucketSecret {
			// Its name only: a restore makes the bucket a new key (sameBucket).
			src.Items = []corev1.KeyToPath{{Key: "bucket", Path: "bucket"}}
		}
		spec.Volumes = append(spec.Volumes, corev1.Volume{Name: v, VolumeSource: corev1.VolumeSource{Secret: src}})
		spec.Containers[main].VolumeMounts = append(spec.Containers[main].VolumeMounts, corev1.VolumeMount{Name: v, MountPath: keysMount + "/" + s.Name, ReadOnly: true})
	}
	return nil
}

// sameInstall tells whether the app made backup b as it is installed now,
// with the keys it has now. Another cell, an earlier installation, a copy's
// original, or the app before a restore replaced its keys, made any other.
func (r *RestoreReconciler) sameInstall(ctx context.Context, app *cellv1.App, b *cellv1.ResolvedBackup) (bool, error) {
	var rec cellv1.Backup
	if err := r.Get(ctx, client.ObjectKey{Name: b.Backup}, &rec); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	since := app.CreationTimestamp.Time
	if at := app.Annotations[cellv1.AnnotationKeysSince]; at != "" {
		var err error
		if since, err = time.Parse(time.RFC3339, at); err != nil {
			return false, err
		}
	}
	return rec.Spec.App == app.Name && rec.Labels[labelAdopted] == "" && rec.Status.VolumesSnapshot == b.VolumesSnapshot &&
		!rec.CreationTimestamp.Time.Before(since), nil
}

// restoreKeys puts the backup's keys back while the app is stopped, before
// its data comes: a pod that can read the repository waits, and the operator
// reads them out of it. The next step ends the pod (endKeys). why says what
// failed for good, with nothing changed.
func (r *RestoreReconciler) restoreKeys(ctx context.Context, rs *cellv1.Restore, app *cellv1.App, t *backupTarget) (done bool, why string, err error) {
	if rs.Spec.Export != "" {
		// An export holds them as plain files: the operator reads them
		// through the gateway, as it reads the export's index (E-521).
		if t == nil {
			return false, "the cell has no backup target, where the export is", nil
		}
		keys, why, err := readExportKeys(ctx, exportsStore(t), rs.Spec.Export, app.Name)
		if err != nil || why != "" {
			return false, why, err
		}
		return r.replaceKeys(ctx, app, keys, false)
	}
	ns := Namespace(app.Name)
	job := resticJob(app, r.ResticImage, jobName("keys", rs.Name), keysScript, nil, true,
		corev1.EnvVar{Name: "SNAPSHOT", Value: rs.Status.Resolved.VolumesSnapshot})
	job.Labels = runLabels(job.Labels, labelRestore, rs.Name)
	job.Spec.ActiveDeadlineSeconds = ptr(int64(restoreStartWait / time.Second))
	if ok, err := ensureChild(ctx, r, job, string(rs.UID)); err != nil || !ok {
		return false, "", err
	}
	if ended, _, err := jobResult(ctx, r, job); ended {
		rs.Status.Blocked = true
		why = "not back from the backup within " + cell.Took(restoreStartWait)
		if last, ok := strings.CutPrefix(rs.Status.Message, keysFailed); ok {
			why += ": " + last
		}
		return false, why, nil
	} else if err != nil {
		return false, "", err
	}
	pods, err := jobPods(ctx, r, job)
	if err != nil {
		return false, "", err
	}
	at := slices.IndexFunc(pods, func(p corev1.Pod) bool { return p.Status.Phase == corev1.PodRunning && p.DeletionTimestamp == nil })
	if at < 0 {
		return false, "", nil
	}
	rctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := r.Run(rctx, ns, pods[at].Name, "restic", []string{"sh", "-c", keysDump}, keysMax)
	var code exec.CodeExitError
	if errors.As(err, &code) {
		said := lastLine(string(out))
		// 1 is what restic ends with when it cannot read the data; a wrong
		// password or a repository that is not there has its own.
		if since := pods[at].Status.StartTime; code.Code == 1 && since != nil && r.now().Sub(since.Time) > keysAgain {
			return false, "a part of this backup is missing or damaged at the backup target" + cell.CauseDetails + said, nil
		}
		err = errors.New(cmp.Or(said, err.Error()))
	}
	if err != nil {
		return false, "", fmt.Errorf("read the app's keys from backup %s: %w", rs.Status.Resolved.Backup, err)
	}
	keys, err := readKeys(out)
	if err != nil {
		return false, "", fmt.Errorf("the app's keys in backup %s: %w", rs.Status.Resolved.Backup, err)
	}
	same, err := r.sameInstall(ctx, app, rs.Status.Resolved)
	if err != nil {
		return false, "", err
	}
	return r.replaceKeys(ctx, app, keys, same)
}

// replaceKeys puts keys into the app's Secrets. Keys of another
// installation mark since when the app has them first.
func (r *RestoreReconciler) replaceKeys(ctx context.Context, app *cellv1.App, keys map[string]map[string][]byte, same bool) (bool, string, error) {
	if !same {
		// Before the first key changes: the app's own backups from before,
		// such as the one that undoes this restore, bring all of theirs back.
		before := app.DeepCopy()
		if app.Annotations == nil {
			app.Annotations = map[string]string{}
		}
		app.Annotations[cellv1.AnnotationKeysSince] = r.now().UTC().Format(time.RFC3339)
		if err := r.Patch(ctx, app, client.MergeFrom(before)); err != nil {
			return false, "", err
		}
	}
	if err := r.putKeys(ctx, app, keys, same); err != nil {
		return false, "", err
	}
	return true, "", nil
}

// endKeys ends the pod restoreKeys read from, once the restore is past that
// step: earlier, a stale read of the restore would start another.
func (r *RestoreReconciler) endKeys(ctx context.Context, rs *cellv1.Restore) error {
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(rs.Spec.App), Name: jobName("keys", rs.Name)}}
	return client.IgnoreNotFound(r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// readExportKeys reads the app's keys in folder of the exports, as
// keys/<Secret>/<key> of its part; why says what is wrong for good.
func readExportKeys(ctx context.Context, st *s3.Client, folder, app string) (keys map[string]map[string][]byte, why string, err error) {
	prefix := "apps/" + app + "/keys/"
	objects, err := st.List(ctx, folder, prefix)
	if err != nil {
		return nil, "", fmt.Errorf("list the app's keys in export %s: %w", folder, err)
	}
	keys = map[string]map[string][]byte{}
	var total int64
	for _, o := range objects {
		name, key, _ := strings.Cut(strings.TrimPrefix(o.Key, prefix), "/")
		if key == "" || strings.Contains(key, "/") {
			continue
		}
		if total += o.Size; total > keysMax {
			return nil, fmt.Sprintf("its keys in export %s come to more than the platform reads (%d MiB)", folder, keysMax>>20), nil
		}
		v, err := st.ReadAll(ctx, folder, o.Key, keysMax)
		if err != nil {
			return nil, "", fmt.Errorf("read %s of export %s: %w", o.Key, folder, err)
		}
		if keys[name] == nil {
			keys[name] = map[string][]byte{}
		}
		keys[name][key] = v
	}
	return keys, "", nil
}

// readKeys reads the tar archive of a backup's keys: <Secret>/<key>. Deeper
// entries are the links Kubernetes keeps in a mounted Secret.
func readKeys(archive []byte) (map[string]map[string][]byte, error) {
	if len(archive) >= keysMax {
		return nil, errors.New("more than the platform reads")
	}
	keys := map[string]map[string][]byte{}
	for tr := tar.NewReader(bytes.NewReader(archive)); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return keys, nil
		}
		if err != nil {
			return nil, err
		}
		name, key, _ := strings.Cut(strings.Trim(h.Name, "/"), "/")
		if h.Typeflag != tar.TypeReg || key == "" || strings.Contains(key, "/") {
			continue
		}
		v, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		if keys[name] == nil {
			keys[name] = map[string][]byte{}
		}
		keys[name][key] = v
	}
}

// putKeys writes a backup's keys into the Secrets of the app as it is
// installed now, only where they differ. On the installation that made the
// backup (same) that is a key made anew since; what people entered and what
// the chart holds stands there, as a later value is the one that works. A
// Secret the app does not have now is left out: nothing reads it.
func (r *RestoreReconciler) putKeys(ctx context.Context, app *cellv1.App, keys map[string]map[string][]byte, same bool) error {
	ns, reader := Namespace(app.Name), apiReader(r.Reader, r)
	// First, as the one step that can fail for good: nothing changed then.
	if err := r.sameBucket(ctx, app, string(keys[bucketSecret]["bucket"])); err != nil {
		return err
	}
	for name, data := range keys {
		if name == bucketSecret {
			continue
		}
		if name == cell.AppCredentialsSecret {
			if same {
				continue
			}
			if err := r.putEntered(ctx, app, data); err != nil {
				return err
			}
			continue
		}
		var s corev1.Secret
		if err := reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		if !holdsKeys(app, &s) || same && chartSecret(&s) {
			continue
		}
		before := s.DeepCopy()
		if s.Data == nil {
			s.Data = map[string][]byte{}
		}
		for k, v := range data {
			if !chartSecret(&s) || generatedKey(k, v) {
				s.Data[k] = v
			}
		}
		if equality.Semantic.DeepEqual(before.Data, s.Data) {
			continue
		}
		if err := r.Patch(ctx, &s, client.MergeFrom(before)); err != nil {
			return err
		}
	}
	return nil
}

// putEntered puts what people entered for the app into its store, from
// where it reaches the app (ensureCredentials); an empty value is an
// optional one nobody had entered.
func (r *RestoreReconciler) putEntered(ctx context.Context, app *cellv1.App, data map[string][]byte) error {
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(app.Name, app.Spec.Owner)}}
	err := apiReader(r.Reader, r).Get(ctx, client.ObjectKeyFromObject(store), store)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	before := store.DeepCopy()
	if store.Data == nil {
		store.Data = map[string][]byte{}
	}
	for k, v := range data {
		if len(v) > 0 {
			store.Data[k] = v
		}
	}
	switch {
	case len(store.Data) == len(before.Data) && equality.Semantic.DeepEqual(before.Data, store.Data), len(store.Data) == 0:
		return nil
	case err != nil:
		return r.Create(ctx, store)
	}
	return r.Update(ctx, store)
}

// sameBucket gives the app the bucket its backup names before the objects
// come back: what an app's data says about its files, such as the links to
// a public bucket, names it. Its key is a new one, as the object storage
// never takes one again it once deleted (with a removed app's data). The
// bucket the new installation made stays empty and goes with the app's data.
func (r *RestoreReconciler) sameBucket(ctx context.Context, app *cellv1.App, name string) error {
	if name == "" || app.Spec.CopyOf != nil || !app.Spec.Needs.Bucket {
		return nil
	}
	reader := apiReader(r.Reader, r)
	var s, block corev1.Secret
	if err := reader.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: bucketSecret}, &s); err != nil {
		return err
	}
	if string(s.Data["bucket"]) == name {
		return nil
	}
	if !bucketOf(app, name) {
		return fmt.Errorf("the backup names bucket %q, not one of app %s", name, app.Name)
	}
	if err := reader.Get(ctx, system(bucketBlock), &block); err != nil {
		return err
	}
	before := s.DeepCopy()
	id, secret := bucketKey()
	s.Data["bucket"], s.Data["accessKeyId"], s.Data["secretAccessKey"] = []byte(name), []byte(id), []byte(secret)
	if err := orGarage(r.Buckets).EnsureBucket(ctx, string(block.Data["adminToken"]), name, id, secret, nil); err != nil {
		return err
	}
	return r.Patch(ctx, &s, client.MergeFrom(before))
}
