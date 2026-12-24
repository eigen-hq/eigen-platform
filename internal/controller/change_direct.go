package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Direct access to an app's files and database (E-536). It runs in a pod
// of its own beside the app, so it works when the app does not start: the
// one volume it reaches mounted (read-only for a read), or the database
// reached as the app's own role, never as its superuser, whose COPY ...
// PROGRAM would be a shell.

const (
	// directOutput bounds what a read keeps.
	directOutput = 32 << 10
	// directFile bounds a file an edit rewrites: it passes as one argument
	// of the write, which Linux holds to 128 KiB.
	directFile = 100 << 10
	// directStart bounds how long the access pod may take to start.
	directStart = 3 * time.Minute
	// directMount is where the access pod mounts the volume.
	directMount = "/v"
	// directTimeout bounds each step; SQL ends itself before.
	directTimeout = 2 * time.Minute
)

// directPG are psql's settings for a read and for a write: one transaction
// (-1), and a read's read-only from its start, so its one statement cannot
// write (the API lets a read have one only).
const (
	directPGRead  = "-c default_transaction_read_only=on -c statement_timeout=100s -c lock_timeout=10s"
	directPGWrite = "-c statement_timeout=100s -c lock_timeout=10s"
)

// quietDirect tells a direct access that only reads: it makes no backup
// and has nothing to roll back.
func quietDirect(cr *cellv1.ChangeRequest) bool {
	return cr.Spec.Action == actionDirect && cr.Spec.Direct.Reads()
}

// directJob is the pod the access runs in, by exec: busybox with the
// volume for files, the cell's Postgres image (psql) for the database. Not
// the app's own container: it may not run. Labelled as the backup's pods,
// so the platform's checks leave it out and the database lets it in. file
// is the file or folder as the pod sees it.
func directJob(cr *cellv1.ChangeRequest, app *cellv1.App) (job *batchv1.Job, file, why string) {
	d := cr.Spec.Direct
	c := corev1.Container{Name: "direct", Command: []string{"sleep", "600"}, Resources: ownWork}
	spec := corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Affinity: placement(app), TerminationGracePeriodSeconds: ptr(int64(1))}
	if d.Kind == cellv1.DirectQuery || d.Kind == cellv1.DirectSQL {
		if db := app.Spec.Needs.Database; db == nil || db.Engine != "postgres" || app.Spec.Needs.SharedDatabase != "" {
			return nil, "", "the app has no database of its own now"
		}
		from := func(k string) *corev1.EnvVarSource {
			return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: dbCredentials}, Key: k}}
		}
		opts := directPGWrite
		if d.Reads() {
			opts = directPGRead
		}
		c.Image = PostgresImage
		c.Env = []corev1.EnvVar{
			{Name: "PGHOST", Value: dbCluster + "-rw"}, {Name: "PGDATABASE", Value: dbName(app)},
			{Name: "PGUSER", ValueFrom: from("username")}, {Name: "PGPASSWORD", ValueFrom: from("password")},
			{Name: "PGOPTIONS", Value: opts}, {Name: "PGCONNECT_TIMEOUT", Value: "10"},
		}
	} else {
		vol, rel, ok := app.Spec.VolumeAt(d.Path)
		if !ok {
			return nil, "", d.Path + " is on none of the app's volumes now"
		}
		readOnly := d.Kind != cellv1.DirectEdit
		c.Image = GateImage
		c.VolumeMounts = []corev1.VolumeMount{{Name: "data", MountPath: directMount, ReadOnly: readOnly}}
		spec.Volumes = []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: vol, ReadOnly: readOnly}}}}
		file = path.Join(directMount, rel)
	}
	spec.Containers = []corev1.Container{c}
	return &batchv1.Job{
		ObjectMeta: meta(app, jobName("direct", cr.Name)),
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(0)),
			ActiveDeadlineSeconds:   ptr(int64(900)),
			TTLSecondsAfterFinished: ptr(int32(300)),
			Template:                corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: backupPodLabels(app)}, Spec: spec},
		},
	}, file, ""
}

// direct runs the change's direct access, once: the run is marked before
// it starts, so a restart of the operator never runs it twice. A read ends
// here; a write goes on to the health check, which restores the backup
// from before it when the app is not healthy.
func (r *ChangeReconciler) direct(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	d := cr.Spec.Direct
	if d == nil {
		return end(ctx, cellv1.RunFailed, "This does not say what should open. Ask for the change again.")
	}
	what := "Direct access to " + app.Name + " (" + directWhat(d) + ")"
	notRun := func(why string) (ctrl.Result, error) {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " did not run", Why: why, State: "Nothing changed"}.String())
	}
	if why := pinned(cr, app); why != "" {
		return end(ctx, cellv1.RunFailed, why)
	}
	if cr.Status.AppliedAt != nil {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " may have run", Why: "the operator restarted while it ran, so how it ended is not known",
			State: "It does not run again", Next: "Read the app's state, or ask an agent to"}.String())
	}
	mark := func() error {
		cr.Status.AppliedAt = ptr(metav1.NewTime(r.now()))
		cr.Status.Message = "running: " + directWhat(d)
		return r.Status().Update(ctx, cr)
	}
	run, cancel := context.WithTimeout(ctx, directTimeout)
	defer cancel()
	var out string
	var err error
	// A MariaDB or MySQL the operator reaches itself (E-603); files and
	// PostgreSQL from a pod beside the app.
	onServer := (d.Kind == cellv1.DirectQuery || d.Kind == cellv1.DirectSQL) && app.MySQL() && app.Spec.Needs.SharedDatabase == ""
	if onServer {
		cfg, why, lerr := r.mysqlLogin(ctx, app)
		if lerr != nil {
			return ctrl.Result{}, lerr
		}
		if why != "" {
			return notRun(why)
		}
		if err := mark(); err != nil {
			return ctrl.Result{}, err
		}
		sqlRun := r.SQL
		if sqlRun == nil {
			sqlRun = runSQL
		}
		if out, err = sqlRun(run, cfg, engineOf(app).limit, d.SQL, !d.Reads()); err != nil && out == "" {
			if !errors.As(err, new(*directStop)) {
				out = err.Error() // the server's answer
			}
		}
	} else {
		if r.Command == nil {
			return notRun("the operator cannot run commands in pods")
		}
		job, file, why := directJob(cr, app)
		if why != "" {
			return notRun(why)
		}
		if err := r.Get(ctx, client.ObjectKeyFromObject(job), job); apierrors.IsNotFound(err) {
			// On the machine that holds the volume (RWO), where the app's own
			// pod runs.
			if len(job.Spec.Template.Spec.Volumes) > 0 {
				node, err := claimNode(ctx, r, job.Namespace, []string{job.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ClaimName})
				if err != nil {
					return ctrl.Result{}, err
				}
				onNode(&job.Spec.Template.Spec, node)
			}
			if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
				return ctrl.Result{}, err
			}
		} else if err != nil {
			return ctrl.Result{}, err
		}
		pod, waiting, perr := r.directPod(ctx, job)
		if perr != nil {
			return ctrl.Result{}, perr
		}
		if pod == "" {
			// From the pod's start, not the change's: a write's backup comes
			// first.
			if made := job.CreationTimestamp; !made.IsZero() && r.now().Sub(made.Time) > directStart {
				if err := r.deleteDirect(ctx, job); err != nil {
					return ctrl.Result{}, err
				}
				return notRun("its pod did not start within " + cell.Took(directStart) + waiting)
			}
			return set(ctx, cellv1.RunRunning, "starting the direct access", 2*time.Second)
		}
		if err := mark(); err != nil {
			return ctrl.Result{}, err
		}
		out, err = r.directRun(run, job.Namespace, pod, file, d)
		if derr := r.deleteDirect(ctx, job); derr != nil {
			// It ends by itself after its deadline; the access ran.
			ctrl.LoggerFrom(ctx).Error(derr, "deleting the direct access pod", "job", job.Name)
		}
	}
	// What it read reaches agents and their model provider (E-103):
	// secrets stay back, as in logs.
	cr.Status.Output = directWithheld(strings.ToValidUTF8(out, "?"))
	if n := len(cr.Status.Output); n > directOutput {
		cr.Status.Output = strings.ToValidUTF8(cr.Status.Output[:directOutput], "") + "\n[cut at 32 KiB]"
	}
	if err != nil {
		f := cell.Failure{What: what + " failed", Raw: lastLine(cr.Status.Output)}
		var stop *directStop
		var refused *mysql.MySQLError
		restore := ""
		if cr.Status.Backup != "none" {
			restore = "Backup " + cr.Status.Backup + " holds it from right before: restore it"
		}
		switch {
		case errors.As(err, &stop):
			f.Why, f.State = stop.why, "Nothing changed"
		case errors.As(err, &refused) && refused.Number == 1792: // in a READ ONLY transaction
			f.Why, f.State, f.Next = "it would change the database, and a read only reads", "Nothing changed",
				"Send it as a write (runAppSql with write: true), which backs the app up first"
		default:
			f.Why = exitWhy(err, run, directTimeout)
			if errors.As(err, &refused) {
				f.Why = "the database refused it"
			}
			switch {
			case d.Reads(), d.Kind == cellv1.DirectSQL && !onServer:
				// PostgreSQL's one transaction: a statement that failed took
				// all back.
				f.State = "Nothing changed"
			case d.Kind == cellv1.DirectSQL:
				f.State, f.Next = "Its row changes were taken back; a table's structure it changed before stays, as MariaDB and MySQL keep that at once", restore
			default:
				f.State, f.Next = "The file may be half written", restore
			}
		}
		return end(ctx, cellv1.RunFailed, f.String())
	}
	if d.Reads() {
		return end(ctx, cellv1.RunSucceeded, "read: "+directWhat(d))
	}
	// A container that crashed waits up to 5 minutes before its next try:
	// the repaired app starts now, inside its health check's time.
	// Only sooner: the access ran, so a failure here never ends it.
	if err := r.restartCrashing(ctx, app); err != nil {
		ctrl.LoggerFrom(ctx).Error(err, "starting crashed containers again", "app", app.Name)
	}
	prev, err := json.Marshal(app.Spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	cr.Status.PreviousSpec = &apiextensionsv1.JSON{Raw: prev}
	cr.Status.BaseGeneration, cr.Status.AppliedGeneration = app.Generation, app.Generation
	cr.Status.Message = "checking that everything works"
	return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, cr)
}

// directWithheld is what an access read, secrets withheld: a JSON file by
// its keys, as WithholdText does, which writes it anew. One with no secret
// under its keys keeps its layout, with the line patterns' secrets
// withheld, so an edit can quote it.
func directWithheld(out string) string {
	w := cell.WithholdText(out)
	if w != out && json.Valid([]byte(out)) && !strings.Contains(w, "withheld") {
		w, _ = cell.WithholdSecrets(out)
	}
	return w
}

// directWhat is the access in a few words, SQL cut short.
func directWhat(d *cellv1.ChangeDirect) string {
	s := d.Says()
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "..."
	}
	return s
}

// directStop is an edit that stops before it writes.
type directStop struct{ why string }

func (e *directStop) Error() string { return e.why }

// directRun runs the access in the pod and returns what it printed.
func (r *ChangeReconciler) directRun(ctx context.Context, ns, pod, file string, d *cellv1.ChangeDirect) (string, error) {
	exec := func(argv []string, limit int64) (string, error) {
		out, err := r.Command(ctx, ns, pod, "direct", argv, limit)
		return string(out), err
	}
	switch d.Kind {
	case cellv1.DirectList:
		return exec([]string{"ls", "-lan", file}, directOutput+1)
	case cellv1.DirectRead:
		// A log of gigabytes reads only what is kept.
		return exec([]string{"head", "-c", fmt.Sprint(directOutput + 1), file}, directOutput+1)
	case cellv1.DirectQuery, cellv1.DirectSQL:
		return exec([]string{"psql", "-X", "-v", "ON_ERROR_STOP=1", "-1", "-c", d.SQL}, directOutput+1)
	}
	// An edit: read, replace in order, write back in place (owner and mode
	// stay).
	text, err := exec([]string{"head", "-c", fmt.Sprint(directFile + 1), file}, directFile+1)
	if err != nil {
		return text, &directStop{"it could not be read: " + lastLine(directWithheld(text))}
	}
	if len(text) > directFile {
		return "", &directStop{fmt.Sprintf("the file is larger than %d KiB, more than an edit rewrites", directFile>>10)}
	}
	for i, e := range d.Edits {
		if n := strings.Count(text, e.Old); n != 1 {
			return "", &directStop{fmt.Sprintf("the text of edit %d occurs %d times in the file, not once", i+1, n)}
		}
		text = strings.Replace(text, e.Old, e.New, 1)
	}
	out, err := exec([]string{"sh", "-c", `printf %s "$1" > "$0" && echo "wrote $(wc -c < "$0") bytes"`, file, text}, 4<<10)
	return out, err
}

// directPod is the access pod once its container runs, or why it waits.
func (r *ChangeReconciler) directPod(ctx context.Context, job *batchv1.Job) (string, string, error) {
	var pods corev1.PodList
	if err := apiReader(r.Reader, r).List(ctx, &pods, client.InNamespace(job.Namespace), client.MatchingLabels{"batch.kubernetes.io/job-name": job.Name}); err != nil {
		return "", "", err
	}
	waiting := ""
	for _, p := range pods.Items {
		for _, st := range p.Status.ContainerStatuses {
			if st.State.Running != nil && p.DeletionTimestamp == nil {
				return p.Name, "", nil
			}
			if w := st.State.Waiting; w != nil && w.Reason != "" {
				waiting = " (" + w.Reason + ")"
			}
		}
		for _, c := range p.Status.Conditions {
			if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Message != "" {
				waiting = ": " + c.Message
			}
		}
	}
	return "", waiting, nil
}

func (r *ChangeReconciler) deleteDirect(ctx context.Context, job *batchv1.Job) error {
	return client.IgnoreNotFound(r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// restartCrashing deletes the app's pods whose container waits after a
// crash: their workload starts them again at once.
func (r *ChangeReconciler) restartCrashing(ctx context.Context, app *cellv1.App) error {
	var pods corev1.PodList
	if err := apiReader(r.Reader, r).List(ctx, &pods, client.InNamespace(Namespace(app.Name))); err != nil {
		return err
	}
	for i, p := range pods.Items {
		if cell.PlatformPod(p.Labels) || p.DeletionTimestamp != nil {
			continue
		}
		for _, st := range append(p.Status.InitContainerStatuses, p.Status.ContainerStatuses...) {
			if w := st.State.Waiting; w != nil && w.Reason == "CrashLoopBackOff" {
				if err := r.Delete(ctx, &pods.Items[i]); client.IgnoreNotFound(err) != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}
