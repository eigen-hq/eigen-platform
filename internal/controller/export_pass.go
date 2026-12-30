package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// exportWait is when an export looks again at what it waits for.
var exportWait = ctrl.Result{RequeueAfter: 5 * time.Second}

// exportPass is one look at one export, which takes the apps one by one.
type exportPass struct {
	*ExportReconciler
	ex, orig *cellv1.Export
	// holder holds the app being exported.
	holder string

	// What next found: where backups go, the app whose turn it is, and what
	// the export says of it.
	target *backupTarget
	app    *cellv1.App
	e      *cellv1.ExportedApp

	// The Job that copies the app's data, and the volumes it reads.
	job    *batchv1.Job
	claims []string
}

// save writes down how far the export is. The answer brings a list of apps of
// its own: the app at hand is found in it again, else what the pass writes
// after its first save is lost.
func (p *exportPass) save(ctx context.Context) error {
	err := p.Status().Patch(ctx, p.ex, client.MergeFrom(p.orig))
	if p.app != nil {
		p.e = exportedApp(p.ex, p.app.Name)
	}
	return err
}

// hooks runs the app's hooks of when around its copy, each result kept on it.
func (p *exportPass) hooks(ctx context.Context, when string) (string, error) {
	done, later := p.e.Hooks, owed(nil)
	if when == hookAfter {
		later = undoes(p.app, done)
	}
	return runHooks(ctx, p, p.Exec, p.app, when, &done, p.now(), later, func() error {
		p.e.Hooks = done
		return p.save(ctx)
	})
}

// undo runs the after hooks of the apps already copied that did not run as
// their copy ended, and tells whether some still wait (E-1444).
func (p *exportPass) undo(ctx context.Context) (owes bool, err error) {
	for i := range p.ex.Status.Apps {
		done := p.ex.Status.Apps[i].Hooks
		waits, err := undoLater(ctx, p, p.Exec, p.ex.Status.Apps[i].Name, &done, p.now(), func() error {
			p.ex.Status.Apps[i].Hooks = done
			return p.save(ctx)
		})
		if err != nil {
			return false, err
		}
		owes = owes || waits
	}
	return owes, nil
}

// next finds the app being exported, or the next one; without one, the
// apps' part is done.
func (p *exportPass) next(ctx context.Context) (ctrl.Result, error) {
	var apps cellv1.AppList
	if err := p.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	var todo []cellv1.App
	for _, a := range apps.Items {
		if cell.Exported(&a) {
			todo = append(todo, a)
		}
	}
	slices.SortFunc(todo, func(a, b cellv1.App) int { return strings.Compare(a.Name, b.Name) })
	var err error
	if p.target, err = loadTarget(ctx, p); err != nil {
		return ctrl.Result{}, err
	}
	if p.target == nil {
		for _, a := range todo {
			if exportedApp(p.ex, a.Name) == nil {
				p.ex.Status.Apps = append(p.ex.Status.Apps, cellv1.ExportedApp{Name: a.Name, Title: a.Spec.Title, Phase: cellv1.RunFailed,
					Message: "There is no place for backups yet. An export is written there. Choose where backups go under Backups."})
			}
		}
		p.ex.Status.AppsDone = true
		return ctrl.Result{}, p.save(ctx)
	}
	if why, err := acquireGateway(ctx, p, apiReader(p.Reader, p), "export/"+p.ex.Name); err != nil || why != "" {
		return exportWait, err
	}
	// The app being exported, or the next one.
	for i := range todo {
		e := exportedApp(p.ex, todo[i].Name)
		if e == nil || e.Phase == cellv1.RunRunning || e.Phase == cellv1.RunPending {
			p.app = &todo[i]
			break
		}
	}
	if p.app == nil {
		p.ex.Status.AppsDone = true
		if err := p.save(ctx); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, p.letGo(ctx, p.ex, p.holder)
	}
	if p.e = exportedApp(p.ex, p.app.Name); p.e == nil {
		p.ex.Status.Apps = append(p.ex.Status.Apps, cellv1.ExportedApp{Name: p.app.Name, Title: p.app.Spec.Title, Phase: cellv1.RunPending})
		p.e = &p.ex.Status.Apps[len(p.ex.Status.Apps)-1]
	}
	return ctrl.Result{}, errNext
}

// end closes the app's part and gives the app free.
func (p *exportPass) end(ctx context.Context, phase cellv1.RunPhase, msg string) (ctrl.Result, error) {
	if p.e.Phase == cellv1.RunRunning {
		// After hooks undo what the before hooks did, also on a failure.
		failed, err := p.hooks(ctx, hookAfter)
		if err != nil {
			return ctrl.Result{}, err
		}
		if failed != "" && phase == cellv1.RunCompleted {
			msg += "; after hook " + failed
		}
	}
	p.e.Phase, p.e.Message = phase, msg
	if err := p.save(ctx); err != nil {
		return ctrl.Result{}, err
	}
	ns := Namespace(p.app.Name)
	if err := client.IgnoreNotFound(p.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: exportSecret}})); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: time.Second}, releaseApp(ctx, p, p.app, p.app.Name, p.holder)
}

// plain writes how the app runs, in plain Kubernetes (E-617), once, before
// its data. An app without data is done with it.
func (p *exportPass) plain(ctx context.Context) (ctrl.Result, error) {
	// Nothing runs an assistant without the platform, and its data is sealed.
	if p.e.Phase == cellv1.RunPending && !p.app.Spec.IsAssistant() {
		plainYAML, err := plainKubernetes(ctx, p, p.app)
		if err != nil {
			return ctrl.Result{}, err
		}
		st := p.Store
		if st == nil {
			st = exportsStore(p.target)
		}
		// The API makes the folder too, but often only after this pass.
		if err := st.MakeBucket(ctx, p.ex.Spec.Folder); err != nil {
			return ctrl.Result{}, err
		}
		if err := st.PutBytes(ctx, p.ex.Spec.Folder, "apps/"+p.app.Name+"/kubernetes.yaml", plainYAML); err != nil {
			return p.end(ctx, cellv1.RunFailed, "writing kubernetes.yaml: "+err.Error())
		}
	}
	if !p.app.HasData() {
		return p.end(ctx, cellv1.RunCompleted, "no data of its own: how it is set up is all it needs")
	}
	return ctrl.Result{}, errNext
}

// hold holds the app: nothing else changes it while it is copied.
func (p *exportPass) hold(ctx context.Context) (ctrl.Result, error) {
	if p.e.Phase != cellv1.RunPending {
		return ctrl.Result{}, errNext
	}
	ok, current, err := acquireApp(ctx, p, p.app, p.holder)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ok {
		if msg := "waiting for " + current; p.e.Message != msg {
			p.e.Message = msg
			return exportWait, p.save(ctx)
		}
		return exportWait, nil
	}
	p.e.Phase, p.e.Message = cellv1.RunRunning, "copying"
	if err := p.save(ctx); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, errNext
}

// before runs the app's before hooks: its own export, its maintenance mode.
func (p *exportPass) before(ctx context.Context) (ctrl.Result, error) {
	if failed, err := p.hooks(ctx, hookBefore); err != nil {
		return ctrl.Result{}, err
	} else if failed != "" {
		return p.end(ctx, cellv1.RunFailed, "before hook "+failed)
	}
	return ctrl.Result{}, errNext
}

// key gives the app's namespace the key that writes this app's part only.
func (p *exportPass) key(ctx context.Context) (ctrl.Result, error) {
	ns := Namespace(p.app.Name)
	id := p.app.Name + ".export." + p.ex.Spec.Folder
	var have corev1.Secret
	if err := p.Get(ctx, client.ObjectKey{Namespace: ns, Name: exportSecret}, &have); err == nil {
		if string(have.Data["id"]) != id {
			// Left by an export that ended without its cleanup.
			return exportWait, p.Delete(ctx, &have)
		}
		return ctrl.Result{}, errNext
	} else if !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: exportSecret, Labels: map[string]string{labelExport: p.ex.Name}},
		StringData: map[string]string{"id": id, "secret": p.target.appSecret(id)}}
	if p.app.Spec.IsAssistant() {
		seal, err := cell.NewSeal(p.target.Password, p.ex.Spec.Folder)
		if err != nil {
			return ctrl.Result{}, err
		}
		p.e.Seal, key.StringData[sealPassword] = seal.Mark(), cell.Obscure(seal.Password(p.app))
		// Written down before the copy: what is sealed always says so.
		if err := p.save(ctx); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := p.Create(ctx, key); apierrors.IsAlreadyExists(err) {
		return exportWait, nil // read it at the next look
	} else if err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, errNext
}

// copy runs the Job that copies the app's data.
func (p *exportPass) copy(ctx context.Context) (ctrl.Result, error) {
	var err error
	if p.claims, err = dataClaims(ctx, p, p.app); err != nil {
		return ctrl.Result{}, err
	}
	node, err := claimNode(ctx, p, Namespace(p.app.Name), p.claims)
	if err != nil {
		return ctrl.Result{}, err
	}
	job := exportJob(p.app, p.RcloneImage, jobName("export", p.ex.Name), p.claims)
	if p.app.Spec.Needs.Bucket {
		main := &job.Spec.Template.Spec.Containers[0]
		main.Env = append(main.Env, bucketRemote()...)
	}
	switch {
	case p.app.MySQL():
		withDump(job, p.app, false)
	case p.app.Postgres():
		withPostgresDump(job, p.app, false)
		if err := dumpWithItsOwn(ctx, p, job, p.app); err != nil {
			return ctrl.Result{}, err
		}
	}
	// An assistant's keys open only what the platform keeps for it, and a new
	// cell makes them anew. Its person's sign-in never leaves the cell (E-504).
	if !p.app.Spec.IsAssistant() {
		if err := withKeys(ctx, apiReader(p.Reader, p), job, p.app, exportMain); err != nil {
			return ctrl.Result{}, err
		}
	}
	onNode(&job.Spec.Template.Spec, node)
	limited(job, copyLimit, true, false)
	p.job = job
	job.Labels = runLabels(job.Labels, labelExport, p.ex.Name)
	if ok, err := ensureChild(ctx, p, job, string(p.ex.UID)); err != nil || !ok {
		return exportWait, err
	}
	return ctrl.Result{}, errNext
}

// stopped is a part that reached its time limit (E-520): the export only
// reads the app.
func (p *exportPass) stopped(ctx context.Context, why, evidence string) (ctrl.Result, error) {
	var after time.Duration
	if p.job.Status.StartTime != nil {
		after = p.now().Sub(p.job.Status.StartTime.Time)
	}
	f := cell.TimedOut("The export of "+cmp.Or(p.app.Spec.Title, p.app.Name), after, why,
		"Nothing in the app changed; this export holds no complete copy of it", "Export again, or ask Ops")
	f.Raw = evidence
	return p.end(ctx, cellv1.RunFailed, f.String())
}

// result reads what the Job reported once it ended.
func (p *exportPass) result(ctx context.Context) (ctrl.Result, error) {
	finished, out, jobErr := jobResult(ctx, p, p.job)
	if !finished {
		if jobErr != nil {
			return exportWait, jobErr
		}
		why, raw, err := notStarted(ctx, apiReader(p.Reader, p), p.job, p.now())
		if err != nil || why == "" {
			return exportWait, err
		}
		if err := p.Delete(ctx, p.job, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		return p.stopped(ctx, why, raw)
	}
	if jobErr != nil {
		hit, err := timeLimit(ctx, apiReader(p.Reader, p), p.Tail, p.job)
		if err != nil {
			return ctrl.Result{}, err
		}
		if hit != nil {
			return p.stopped(ctx, hit.Why, hit.Evidence)
		}
		return p.end(ctx, cellv1.RunFailed, cmp.Or(strings.TrimSpace(out), jobErr.Error()))
	}
	var res exportResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return p.end(ctx, cellv1.RunFailed, "what the copy reported: "+err.Error())
	}
	p.e.Volumes, p.e.Files, p.e.Bytes = p.claims, 0, 0
	for _, v := range res.Volumes {
		p.e.Files += v.Count
		p.e.Bytes += v.Bytes
	}
	if res.Database != nil {
		p.e.Database, p.e.DatabaseBytes = p.app.Spec.Needs.Database.Engine, res.Database.Bytes
	}
	if res.Bucket != nil {
		p.e.Bucket, p.e.BucketObjects, p.e.BucketBytes = true, res.Bucket.Count, res.Bucket.Bytes
	}
	p.e.Keys = res.Keys
	return p.end(ctx, cellv1.RunCompleted, "copied and checked")
}
