package controller

import (
	"context"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// An export (E-507) is everything of the cell in open formats, in the
// folder exports/<folder> beside the cell's own in the backup target. The
// operator writes each app's part with a Job shaped like a backup's: the
// app's volumes mounted read only, its bucket and its database dumped
// into stages, and rclone instead of restic writing it all as plain files
// through the backup gateway, with the key "<app>.export.<folder>". The API
// writes the cell's own parts and, last, export.json.

const (
	// exportSecret holds the app's key to its part of the export at the
	// gateway, only while its Job runs.
	exportSecret = "cell-export"
	// exportMain is the export and import Jobs' main container.
	exportMain = "copy"
	// exportHolder begins what an app an export copies is held by.
	exportHolder = "Export/"
)

// labelExport binds an export's Jobs to it.
var labelExport = cellv1.GroupVersion.Group + "/export"

// ExportReconciler writes the apps' parts of an Export, one app at a time,
// each under the app's lock and the gateway's (a target switch waits).
type ExportReconciler struct {
	client.Client
	Reader      client.Reader
	RcloneImage string
	// Exec runs the app's backup hooks around its part (E-402).
	Exec Exec
	// Tail reads the last log lines of a Job stopped at a time limit
	// (E-520); nil: none.
	Tail TailLogs
	Now  func() time.Time
	// Store is where it writes beside the Jobs (kubernetes.yaml, E-617);
	// nil: the exports folder through the gateway.
	Store *s3.Client
}

func (r *ExportReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *ExportReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// The API's key to the exports folder, there whenever the cell has a
	// target: a new cell lists the exports it may bring in before it made
	// one (E-508).
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		return again(ctx, 5*time.Minute, "the API's key to the exports", func(ctx context.Context) error { return ensureExportsKey(ctx, r.Client) })
	})); err != nil {
		return err
	}
	byExport := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
		if name := o.GetLabels()[labelExport]; name != "" {
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
		}
		return nil
	})
	return ctrl.NewControllerManagedBy(mgr).For(&cellv1.Export{}).WithOptions(withHooks).
		Named("export").
		Watches(&batchv1.Job{}, byExport).
		Complete(r)
}

// ensureExportsKey writes the API's key to the exports folder at the
// gateway (Secret cell.ExportsKeySecret), or takes it away without target.
func ensureExportsKey(ctx context.Context, c client.Client) error {
	t, err := loadTarget(ctx, c)
	if err != nil {
		return err
	}
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExportsKeySecret}}
	if t == nil {
		return client.IgnoreNotFound(c.Delete(ctx, s))
	}
	want := map[string][]byte{"accessKeyId": []byte(cell.ExportsKeyID), "secretAccessKey": []byte(t.appSecret(cell.ExportsKeyID))}
	err = c.Get(ctx, client.ObjectKeyFromObject(s), s)
	if apierrors.IsNotFound(err) {
		s.Data = want
		return c.Create(ctx, s)
	}
	if err != nil || string(s.Data["secretAccessKey"]) == string(want["secretAccessKey"]) {
		return err
	}
	s.Data = want
	return c.Update(ctx, s)
}

func (r *ExportReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var ex cellv1.Export
	if err := r.Get(ctx, req.NamespacedName, &ex); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	p := &exportPass{ExportReconciler: r, ex: &ex, orig: ex.DeepCopy(), holder: exportHolder + ex.Name}
	owes, err := p.undo(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	var res ctrl.Result
	if !ex.DeletionTimestamp.IsZero() || ex.Status.AppsDone || ex.Status.Phase == cellv1.RunFailed || ex.Status.Phase == cellv1.RunCompleted {
		err = r.letGo(ctx, &ex, p.holder)
	} else {
		res, err = steps(ctx, p.next, p.plain, p.hold, p.before, p.key, p.copy, p.result)
	}
	if owes {
		res = lookAgain(res)
	}
	return res, err
}

// letGo releases what the export holds: the gateway, an app it held, and
// its Jobs and keys in the apps' namespaces.
func (r *ExportReconciler) letGo(ctx context.Context, ex *cellv1.Export, holder string) error {
	if err := releaseGateway(ctx, r, apiReader(r.Reader, r), "export/"+ex.Name); err != nil {
		return err
	}
	for _, e := range ex.Status.Apps {
		// An app removed since took its namespace, and the operator's
		// rights there, along: nothing of the export is left in it.
		if err := r.Get(ctx, client.ObjectKey{Name: e.Name}, &cellv1.App{}); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		if err := releaseApp(ctx, r, nil, e.Name, holder); client.IgnoreNotFound(err) != nil {
			return err
		}
		ns := Namespace(e.Name)
		s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: exportSecret}}
		if err := r.Get(ctx, client.ObjectKeyFromObject(s), s); err == nil && s.Labels[labelExport] == ex.Name {
			if err := client.IgnoreNotFound(r.Delete(ctx, s)); err != nil {
				return err
			}
		} else if client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

func exportedApp(ex *cellv1.Export, name string) *cellv1.ExportedApp {
	for i := range ex.Status.Apps {
		if ex.Status.Apps[i].Name == name {
			return &ex.Status.Apps[i]
		}
	}
	return nil
}

// size is what `rclone size --json` prints.
type size struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}

// exportResult is what the export Job reports.
type exportResult struct {
	Volumes  map[string]size `json:"volumes"`
	Database *size           `json:"database"`
	Bucket   *size           `json:"bucket"`
	Keys     int64           `json:"keys"`
}

// exportScript writes the app's part through the gateway (remote gw, whose
// four buckets are its folders) and reports it as JSON. rclone checks each
// file's size and hash as it copies; a file that changes while it is read
// is copied as read, as a backup would. Links stay links (.rclonelink), and
// owners and modes go beside each volume: object storage keeps neither.
// The app's keys, mounted as a backup's are, go to keys/<Secret>/<key>
// (E-521): the files of a mounted Secret are links into its ..data folder,
// which stays out.
const exportScript = `set -eu
fail() { printf '%s: %s\n' "$1" "$(tail -c 600 /tmp/err)" > /dev/termination-log; exit 1; }
copy() { rclone copy --links --local-no-check-updated --stats 0 "$@" 2>/tmp/err; }
size() { rclone size --json --links "$1" 2>/dev/null || echo '{"count":0,"bytes":0}'; }
out='{"volumes":{'
sep=
for c in $CLAIMS; do
  copy "/data/$c" "gw:files/$c" || fail "volume $c"
  (cd "/data/$c" && find . -exec stat -c '%u %g %a %n' {} +) > /tmp/owners 2>/tmp/err || fail "owners of volume $c"
  rclone copyto --stats 0 /tmp/owners "gw:files/$c.owners" 2>/tmp/err || fail "owners of volume $c"
  out="$out$sep\"$c\":$(size "gw:files/$c")"
  sep=,
done
out="$out}"
if [ -n "${DUMP:-}" ]; then
  rclone copyto --stats 0 "$STAGE/dump.sql" "gw:database/$APP.sql" 2>/tmp/err || fail database
  out="$out,\"database\":$(size gw:database)"
fi
if [ -n "${BUCKET:-}" ]; then
  copy "bucket:$BUCKET" gw:bucket || fail bucket
  out="$out,\"bucket\":$(size gw:bucket)"
fi
if [ -d ` + keysMount + ` ]; then
  rclone copy --copy-links --exclude '/*/..*/**' --stats 0 ` + keysMount + ` gw:keys 2>/tmp/err || fail keys
  out="$out,\"keys\":$(find ` + keysMount + ` -mindepth 2 -maxdepth 2 ! -name '..*' | wc -l | tr -d ' ')"
fi
printf '%s}' "$out" > /dev/termination-log`

// gatewayRemote is rclone's remote "gw": the backup gateway with the key in
// Secret name, its id and secret under the keys idKey and secretKey.
func gatewayRemote(name, idKey, secretKey string) []corev1.EnvVar {
	key := func(k string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: name}, Key: k}}
	}
	return []corev1.EnvVar{
		{Name: "RCLONE_CONFIG_GW_TYPE", Value: "s3"},
		{Name: "RCLONE_CONFIG_GW_PROVIDER", Value: "Other"},
		{Name: "RCLONE_CONFIG_GW_ENDPOINT", Value: gatewayURL},
		{Name: "RCLONE_CONFIG_GW_REGION", Value: gatewayRegion},
		{Name: "RCLONE_CONFIG_GW_FORCE_PATH_STYLE", Value: "true"},
		{Name: "RCLONE_CONFIG_GW_ACCESS_KEY_ID", ValueFrom: key(idKey)},
		{Name: "RCLONE_CONFIG_GW_SECRET_ACCESS_KEY", ValueFrom: key(secretKey)},
	}
}

// sealPassword is the key of exportSecret with what seals an assistant's part.
const sealPassword = "seal"

// sealed puts encryption before the gateway gw (E-1669): what the scripts
// write to and read from remote "gw" lies encrypted in the part's files/, with
// the names of its files and folders. base64 keeps long names within what
// object storage takes.
func sealed(gw []corev1.EnvVar) []corev1.EnvVar {
	for i := range gw {
		gw[i].Name = strings.Replace(gw[i].Name, "_GW_", "_RAW_", 1)
	}
	return append(gw, []corev1.EnvVar{
		{Name: "RCLONE_CONFIG_GW_TYPE", Value: "crypt"},
		{Name: "RCLONE_CONFIG_GW_REMOTE", Value: "raw:files"},
		{Name: "RCLONE_CONFIG_GW_FILENAME_ENCODING", Value: "base64"},
		{Name: "RCLONE_CONFIG_GW_PASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: exportSecret}, Key: sealPassword}}},
	}...)
}

// exportJob is an export's or a move's Job in the app's namespace: the
// app's volumes at /data/<claim> (read only for an export), rclone as the
// main container. Its pod is a backup client's, which reaches the gateway.
func exportJob(app *cellv1.App, image, name string, claims []string) *batchv1.Job {
	return copyJob(app, image, name, exportScript, claims, true)
}

func copyJob(app *cellv1.App, image, name, script string, claims []string, readOnly bool) *batchv1.Job {
	gw := gatewayRemote(exportSecret, "id", "secret")
	if app.Spec.IsAssistant() {
		gw = sealed(gw)
	}
	c := corev1.Container{
		Name:      exportMain,
		Image:     image,
		Command:   []string{"sh", "-c", script},
		Resources: ownWork,
		Env: append(gw,
			corev1.EnvVar{Name: "APP", Value: app.Name},
			corev1.EnvVar{Name: "CLAIMS", Value: strings.Join(claims, " ")},
			corev1.EnvVar{Name: "STAGE", Value: dumpStage}),
		TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
	}
	var volumes []corev1.Volume
	for i, cl := range claims {
		v := fmt.Sprintf("v%d", i)
		volumes = append(volumes, corev1.Volume{Name: v, VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cl, ReadOnly: readOnly}}})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: v, MountPath: resticDataRoot + "/" + cl, ReadOnly: readOnly})
	}
	return &batchv1.Job{
		ObjectMeta: meta(app, name),
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(1)),
			TTLSecondsAfterFinished: ptr(int32(24 * 3600)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: backupPodLabels(app)},
				Spec:       corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Affinity: placement(app), Containers: []corev1.Container{c}, Volumes: volumes},
			},
		},
	}
}

// The Postgres dump and its load (E-507, E-508) reach the app's database as
// its owner: plain SQL that makes every object again (--clean), with no
// owner or rights of the old cell's roles in it. The load runs as one
// transaction: a dump that does not load leaves the database as it was.
// A failure reports the start of what Postgres said, where the cause is;
// the log's end may be only the query it ran (a long list of tables).
const (
	pgWait = `i=0
until pg_isready -q -t 5; do
  i=$((i + 1)); [ "$i" -lt 120 ] || { echo "the database does not answer"; exit 1; }
  sleep 5
done
fail() { head -c 400 "$STAGE/err" > /dev/termination-log; exit 1; }
`
	pgDumpScript = pgWait + `pg_dump --no-owner --no-privileges --clean --if-exists -f "$STAGE/dump.sql.part" 2>"$STAGE/err" || fail
mv "$STAGE/dump.sql.part" "$STAGE/dump.sql"`
	// The owner's password may have just come with the old cell's keys
	// (E-521); the database takes it up within seconds.
	pgLoadScript = pgWait + `i=0
until psql -q -c 'select 1' >/dev/null 2>"$STAGE/err"; do
  i=$((i + 1)); [ "$i" -lt 60 ] || fail
  sleep 5
done
psql -v ON_ERROR_STOP=1 --single-transaction -q -f "$STAGE/dump.sql" 2>"$STAGE/err" || fail`
)

// dumpWithItsOwn has the dump made by the version the database runs when that
// is ahead of the release (E-1431): pg_dump refuses a server newer than itself.
func dumpWithItsOwn(ctx context.Context, rd client.Reader, job *batchv1.Job, app *cellv1.App) error {
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	if err := rd.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: dbCluster}, cluster); err != nil {
		return client.IgnoreNotFound(err)
	}
	image, _, _ := unstructured.NestedString(cluster.Object, "spec", "imageName")
	if majorOf(PostgresImage) == 0 || majorOf(image) <= majorOf(PostgresImage) {
		return nil
	}
	pod := &job.Spec.Template.Spec
	for _, cs := range [][]corev1.Container{pod.InitContainers, pod.Containers} {
		for i := range cs {
			if cs[i].Image == PostgresImage {
				cs[i].Image = image
			}
		}
	}
	return nil
}

// withPostgresDump stages the app's Postgres database as plain SQL in an
// export's Job, or loads it in a move's.
func withPostgresDump(job *batchv1.Job, app *cellv1.App, restore bool) {
	from := func(k string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: dbCredentials}, Key: k}}
	}
	script := pgDumpScript
	if restore {
		script = pgLoadScript
	}
	stageIn(job, "dump", dumpStage, corev1.EnvVar{Name: "DUMP", Value: "postgres"}, corev1.Container{
		Name:    "database",
		Image:   PostgresImage,
		Command: []string{"sh", "-c", "set -eu\n" + script},
		Env: []corev1.EnvVar{
			{Name: "PGHOST", Value: dbCluster + "-rw"}, {Name: "PGDATABASE", Value: dbName(app)},
			{Name: "PGUSER", ValueFrom: from("username")}, {Name: "PGPASSWORD", ValueFrom: from("password")},
			{Name: "STAGE", Value: dumpStage},
		},
	}, restore)
}
