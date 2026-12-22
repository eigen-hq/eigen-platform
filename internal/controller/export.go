package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
		for {
			if err := ensureExportsKey(ctx, r.Client); err != nil {
				ctrl.Log.Error(err, "the API's key to the exports")
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(5 * time.Minute):
			}
		}
	})); err != nil {
		return err
	}
	byExport := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
		if name := o.GetLabels()[labelExport]; name != "" {
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
		}
		return nil
	})
	return ctrl.NewControllerManagedBy(mgr).For(&cellv1.Export{}).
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
	holder := "Export/" + ex.Name
	done := !ex.DeletionTimestamp.IsZero() || ex.Status.AppsDone || ex.Status.Phase == cellv1.RunFailed || ex.Status.Phase == cellv1.RunCompleted
	if done {
		return ctrl.Result{}, r.letGo(ctx, &ex, holder)
	}
	wait := ctrl.Result{RequeueAfter: 5 * time.Second}
	orig := ex.DeepCopy()
	save := func() error { return r.Status().Patch(ctx, &ex, client.MergeFrom(orig)) }

	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	var todo []cellv1.App
	for _, a := range apps.Items {
		if cell.Exported(&a) {
			todo = append(todo, a)
		}
	}
	slices.SortFunc(todo, func(a, b cellv1.App) int { return strings.Compare(a.Name, b.Name) })
	target, err := loadTarget(ctx, r)
	if err != nil {
		return ctrl.Result{}, err
	}
	if target == nil {
		for _, a := range todo {
			if exportedApp(&ex, a.Name) == nil {
				ex.Status.Apps = append(ex.Status.Apps, cellv1.ExportedApp{Name: a.Name, Title: a.Spec.Title, Phase: cellv1.RunFailed,
					Message: "There is no place for backups yet. An export is written there. Choose where backups go under Backups."})
			}
		}
		ex.Status.AppsDone = true
		return ctrl.Result{}, save()
	}
	if why, err := acquireGateway(ctx, r, apiReader(r.Reader, r), "export/"+ex.Name); err != nil || why != "" {
		return wait, err
	}
	// The app being exported, or the next one.
	var app *cellv1.App
	for i := range todo {
		e := exportedApp(&ex, todo[i].Name)
		if e == nil || e.Phase == cellv1.RunRunning || e.Phase == cellv1.RunPending {
			app = &todo[i]
			break
		}
	}
	if app == nil {
		ex.Status.AppsDone = true
		if err := save(); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.letGo(ctx, &ex, holder)
	}
	e := exportedApp(&ex, app.Name)
	if e == nil {
		ex.Status.Apps = append(ex.Status.Apps, cellv1.ExportedApp{Name: app.Name, Title: app.Spec.Title, Phase: cellv1.RunPending})
		e = &ex.Status.Apps[len(ex.Status.Apps)-1]
	}
	end := func(phase cellv1.RunPhase, msg string) (ctrl.Result, error) {
		if e.Phase == cellv1.RunRunning {
			// After hooks undo what the before hooks did, also on a failure.
			failed, _, err := runHooks(ctx, r, r.Exec, app, hookAfter, &e.Hooks, r.now(), false, save)
			if err != nil {
				return ctrl.Result{}, err
			}
			if failed != "" && phase == cellv1.RunCompleted {
				msg += "; after hook " + failed
			}
		}
		e.Phase, e.Message = phase, msg
		if err := save(); err != nil {
			return ctrl.Result{}, err
		}
		ns := Namespace(app.Name)
		if err := client.IgnoreNotFound(r.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: exportSecret}})); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: time.Second}, releaseApp(ctx, r, app.Name, holder)
	}
	// How the app runs, in plain Kubernetes (E-617), once, before its data.
	if e.Phase == cellv1.RunPending {
		plainYAML, err := plainKubernetes(ctx, r, app)
		if err != nil {
			return ctrl.Result{}, err
		}
		st := r.Store
		if st == nil {
			st = exportsStore(target)
		}
		// The API makes the folder too, but often only after this pass.
		if err := st.MakeBucket(ctx, ex.Spec.Folder); err != nil {
			return ctrl.Result{}, err
		}
		if err := st.PutBytes(ctx, ex.Spec.Folder, "apps/"+app.Name+"/kubernetes.yaml", plainYAML); err != nil {
			return end(cellv1.RunFailed, "writing kubernetes.yaml: "+err.Error())
		}
	}
	if !app.HasData() {
		return end(cellv1.RunCompleted, "no data of its own: its manifest and how it runs are all it needs")
	}
	if e.Phase == cellv1.RunPending {
		ok, current, err := acquireApp(ctx, r, app, holder)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !ok {
			if msg := "waiting for " + current; e.Message != msg {
				e.Message = msg
				return wait, save()
			}
			return wait, nil
		}
		e.Phase, e.Message = cellv1.RunRunning, "copying"
		if err := save(); err != nil {
			return ctrl.Result{}, err
		}
	}
	// The app's before hooks first: its own export, its maintenance mode.
	if failed, _, err := runHooks(ctx, r, r.Exec, app, hookBefore, &e.Hooks, r.now(), false, save); err != nil {
		return ctrl.Result{}, err
	} else if failed != "" {
		return end(cellv1.RunFailed, "before hook "+failed)
	}
	ns := Namespace(app.Name)
	id := app.Name + ".export." + ex.Spec.Folder
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: exportSecret, Labels: map[string]string{labelExport: ex.Name}},
		StringData: map[string]string{"id": id, "secret": target.appSecret(id)}}
	if err := r.Create(ctx, key); err != nil && !apierrors.IsAlreadyExists(err) {
		return ctrl.Result{}, err
	} else if apierrors.IsAlreadyExists(err) {
		var have corev1.Secret
		if err := r.Get(ctx, client.ObjectKeyFromObject(key), &have); err != nil {
			return ctrl.Result{}, err
		}
		if string(have.Data["id"]) != id {
			// Left by an export that ended without its cleanup.
			return wait, r.Delete(ctx, &have)
		}
	}
	claims, err := dataClaims(ctx, r, app)
	if err != nil {
		return ctrl.Result{}, err
	}
	node, err := claimNode(ctx, r, ns, claims)
	if err != nil {
		return ctrl.Result{}, err
	}
	job := exportJob(app, r.RcloneImage, jobName("export", ex.Name), claims)
	if app.Spec.Needs.Bucket {
		main := &job.Spec.Template.Spec.Containers[0]
		main.Env = append(main.Env, bucketRemote()...)
	}
	switch {
	case app.MySQL():
		withDump(job, app, false)
	case app.Postgres():
		withPostgresDump(job, app, false)
	}
	if err := withKeys(ctx, apiReader(r.Reader, r), job, app, exportMain); err != nil {
		return ctrl.Result{}, err
	}
	onNode(&job.Spec.Template.Spec, node)
	limited(job, copyLimit, true, false)
	job.Labels = runLabels(job.Labels, labelExport, ex.Name)
	if ok, err := ensureChild(ctx, r, job, string(ex.UID)); err != nil || !ok {
		return wait, err
	}
	// A part that reached its time limit (E-520): the export only reads
	// the app.
	stopped := func(why, evidence string) (ctrl.Result, error) {
		var after time.Duration
		if job.Status.StartTime != nil {
			after = r.now().Sub(job.Status.StartTime.Time)
		}
		f := cell.TimedOut("The export of "+cmp.Or(app.Spec.Title, app.Name), after, why,
			"The app runs as before; this export holds no complete copy of it", "Export again, or ask Ops")
		f.Raw = evidence
		return end(cellv1.RunFailed, f.String())
	}
	finished, out, jobErr := jobResult(ctx, r, job)
	if !finished {
		if jobErr != nil {
			return wait, jobErr
		}
		why, err := notStarted(ctx, apiReader(r.Reader, r), job, r.now())
		if err != nil || why == "" {
			return wait, err
		}
		if err := r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		return stopped(why, "")
	}
	if jobErr != nil {
		hit, err := timeLimit(ctx, apiReader(r.Reader, r), r.Tail, job)
		if err != nil {
			return ctrl.Result{}, err
		}
		if hit != nil {
			return stopped(hit.Why, hit.Evidence)
		}
		return end(cellv1.RunFailed, cmp.Or(strings.TrimSpace(out), jobErr.Error()))
	}
	var res exportResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return end(cellv1.RunFailed, "what the copy reported: "+err.Error())
	}
	e.Volumes, e.Files, e.Bytes = claims, 0, 0
	for _, v := range res.Volumes {
		e.Files += v.Count
		e.Bytes += v.Bytes
	}
	if res.Database != nil {
		e.Database, e.DatabaseBytes = app.Spec.Needs.Database.Engine, res.Database.Bytes
	}
	if res.Bucket != nil {
		e.Bucket, e.BucketObjects, e.BucketBytes = true, res.Bucket.Count, res.Bucket.Bytes
	}
	e.Keys = res.Keys
	return end(cellv1.RunCompleted, "copied and checked")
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
		if err := releaseApp(ctx, r, e.Name, holder); client.IgnoreNotFound(err) != nil {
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

// exportJob is an export's or a move's Job in the app's namespace: the
// app's volumes at /data/<claim> (read only for an export), rclone as the
// main container. Its pod is a backup client's, which reaches the gateway.
func exportJob(app *cellv1.App, image, name string, claims []string) *batchv1.Job {
	return copyJob(app, image, name, exportScript, claims, true)
}

func copyJob(app *cellv1.App, image, name, script string, claims []string, readOnly bool) *batchv1.Job {
	c := corev1.Container{
		Name:      exportMain,
		Image:     image,
		Command:   []string{"sh", "-c", script},
		Resources: ownWork,
		Env: append(gatewayRemote(exportSecret, "id", "secret"),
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
