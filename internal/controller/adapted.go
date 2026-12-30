package controller

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// A changed copy of a project (E-497). The fetch Job puts the copy's changes
// onto the project's version with Git alone, the deploy builds the result
// and tries it on a copy of the app with its data, and then it is an update
// like any other. What does not fit ends the deploy: the app keeps running
// as it is, and status.fit holds what the person who looks after the changes
// needs to know.

var (
	//go:embed git_signin.sh
	signInScript string
	//go:embed git_clone.sh
	cloneScript string
	//go:embed git_adapt.sh
	adaptScript string
)

// trialDeploy on a restore test's copy names the deploy that tries its
// update on it: that deploy follows it, not the RestoreTester.
const trialDeploy = "cell.internal/trial"

// trialEarly is how long a copy may stop again and again with its data back
// before the new version counts as one that does not run.
const trialEarly = 10 * time.Minute

// trialWell is how long a trial waits for the cell to be well.
const trialWell = time.Hour

// clone fetches the deploy's repository: its commit, or for a changed copy
// the copy's changes on the project's version.
func (b *Builder) clone(d *cellv1.Deploy) corev1.Container {
	in, script := d.Spec.Input, cloneScript
	env := append([]corev1.EnvVar{
		{Name: "URL", Value: in.URL}, {Name: "REF", Value: in.Ref},
		{Name: "GIT_ALLOW_PROTOCOL", Value: "https:ssh"}, {Name: "GIT_TERMINAL_PROMPT", Value: "0"},
		{Name: "HOME", Value: "/work"}, {Name: "WORK", Value: "/work"},
	}, signIn(in, in.URL, "GIT")...)
	if a := d.Spec.Adapts; a != nil {
		script = adaptScript
		env = append(env, corev1.EnvVar{Name: "PROJECT", Value: a.Project}, corev1.EnvVar{Name: "TAKE", Value: a.Take},
			corev1.EnvVar{Name: "BRANCH", Value: a.Branch}, corev1.EnvVar{Name: "BASE", Value: a.Base},
			corev1.EnvVar{Name: "THROUGH", Value: strings.Join(a.Through, " ")})
		env = append(env, signIn(in, a.Project, "PROJECT")...)
	}
	return corev1.Container{Name: "clone", Image: b.BuildKit, Command: []string{"sh", "-c", signInScript + script}, Env: env}
}

// signIn is how a fetch Job signs in at the repository at url, as variables
// of prefix (git_signin.sh): the keys of that repository alone, each unset
// when the cell has none; none for a deploy that may not use them.
func signIn(in cellv1.DeployInput, url, prefix string) []corev1.EnvVar {
	if !in.SignIn {
		return nil
	}
	id := cell.GitRepo(url)
	var env []corev1.EnvVar
	for _, k := range []struct{ name, key string }{{"_USER", cell.GitUser}, {"_TOKEN", cell.GitToken}, {"_KEY", cell.GitKey}, {"_HOSTS", cell.GitHosts}} {
		env = append(env, corev1.EnvVar{Name: prefix + k.name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: cell.GitAccess}, Key: id + k.key, Optional: ptr(true)}}})
	}
	return env
}

// gitPrivate is what Git says when a repository asks who is there, or does
// not say whether it exists.
var gitPrivate = regexp.MustCompile(`(?i)could not read Username|Host key verification failed|Authentication failed|Permission denied|Repository not found|access rights|HTTP 40[134]|error: 40[134]`)

// fetchFailed says why a repository did not fetch, and what to do about it.
func fetchFailed(msg string) string {
	if gitPrivate.MatchString(msg) {
		return "The cell may not read the repository: it is private, or the link is wrong. Give the cell read access on this page, then try again."
	}
	return "The repository does not fetch: " + lastLines(msg, 6)
}

// readFit takes what the fetch Job found into the deploy's status.
func (r *DeployReconciler) readFit(ctx context.Context, d *cellv1.Deploy) error {
	f, err := r.Builder.Registry.File(ctx, cell.FitReports, d.Name, cell.FitReportType)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var fit cellv1.DeployFit
	if err := json.NewDecoder(f).Decode(&fit); err != nil {
		return err
	}
	if _, err = io.Copy(io.Discard, f); err != nil { // to its end, where its digest is checked
		return err
	}
	d.Status.Fit = &fit
	return nil
}

// misfit says why the copy's changes do not go onto the project's version,
// "" when they do.
func misfit(d *cellv1.Deploy) string {
	fit := d.Status.Fit
	switch fit.Result {
	case cellv1.FitUnrelated:
		return "The copy shares no history with its project, so nobody can tell what was changed in it. Say on the app's page which version the copy started from."
	case cellv1.FitCollides:
		var names []string
		for _, c := range fit.Collisions[:min(3, len(fit.Collisions))] {
			names = append(names, c.Path)
		}
		what := "1 file collides"
		if fit.CollisionCount != 1 {
			what = fmt.Sprintf("%d files collide", fit.CollisionCount)
		}
		if int(fit.CollisionCount) > len(names) {
			names = append(names, "...")
		}
		return fmt.Sprintf("Your changes do not fit %s: %s (%s). The app stays on the version it runs.", fit.Version, what, strings.Join(names, ", "))
	}
	return ""
}

// buildMisfit ends a changed copy whose source does not build.
func (r *DeployReconciler) buildMisfit(d *cellv1.Deploy, msg string) (ctrl.Result, error) {
	d.Status.Fit.Result, d.Status.Fit.Evidence = cellv1.FitBuild, lastLines(msg, 40)
	return r.fail(d, withChanges(d)+" does not build. "+stays(d))
}

// withChanges names what the deploy tried, for a person.
func withChanges(d *cellv1.Deploy) string {
	if f := d.Status.Fit; f.Project != "" {
		return f.Version + " with your changes"
	}
	return "Your changed copy"
}

func stays(d *cellv1.Deploy) string {
	if d.Spec.Start.AppUID == "" {
		return "Nothing was installed."
	}
	return "The app stays on the version it runs."
}

// adaptedVersion names the build of a changed copy: the project's version
// and the copy's commit, such as 2.9.0-3f2a9c1; "" for any other source.
func adaptedVersion(d *cellv1.Deploy) string {
	fit := d.Status.Fit
	if fit == nil || fit.Version == "" {
		return ""
	}
	v, _, _ := strings.Cut(strings.TrimPrefix(fit.Version, "v"), "+")
	return v[:min(40, len(v))] + "-" + fit.Copy[:min(7, len(fit.Copy))]
}

// sameFit says whether two deploys of one commit of the copy made the same
// source: neither took another version of the project, or both the same.
func sameFit(a, b *cellv1.Deploy) bool {
	tree := func(d *cellv1.Deploy) string {
		if d.Status.Fit == nil || d.Status.Fit.Project == "" {
			return ""
		}
		return d.Status.Fit.Tree
	}
	return tree(a) == tree(b)
}

// imageOnly is app with the image of built and nothing else changed (E-498).
func imageOnly(app, built cellv1.AppSpec) cellv1.AppSpec {
	next := *app.DeepCopy()
	if next.Source.Image == nil || built.Source.Image == nil {
		return next
	}
	next.Version, next.Digests, next.Architectures = built.Version, built.Digests, built.Architectures
	next.Source.Image.Repository, next.Source.Image.Tag = built.Source.Image.Repository, built.Source.Image.Tag
	return next
}

// try tries update cr of d's app on a copy of the app with the data of its
// newest backup (E-318), as a restore test does: hidden, without a way out,
// one at a time in the cell. wait says the deploy waits for it or ended.
// What keeps the copy from being made or from running at all, such as no
// room, is no verdict on the changes: the update goes on, and says so.
func (r *DeployReconciler) try(ctx context.Context, d *cellv1.Deploy, app *cellv1.App, cr *cellv1.ChangeRequest, desired []byte) (res ctrl.Result, wait bool, err error) {
	fit := d.Status.Fit
	if fit == nil || fit.Trial != nil && fit.Trial.State != cellv1.TrialRunning {
		return res, false, nil
	}
	t := &RestoreTester{Client: r.Client, Reader: r.Reader, Now: r.Now, Early: trialEarly}
	if fit.Trial == nil {
		skip, wait, err := r.startTrial(ctx, d, app, cr)
		switch {
		case err != nil:
			return res, true, err
		case wait != "":
			r.atTry(d, desired, wait)
			return ctrl.Result{RequeueAfter: time.Minute}, true, nil
		case skip != "":
			fit.Trial = &cellv1.FitTrial{State: cellv1.TrialSkipped, Message: skip, At: metav1.NewTime(r.now())}
			return res, false, nil
		}
		r.atTry(d, desired, withChanges(d)+" runs on a copy of the app with the data of its last backup.")
		return ctrl.Result{RequeueAfter: packerWait}, true, nil
	}
	var cp cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: app.Name + restoreTestSuffix}, &cp); err != nil {
		if !apierrors.IsNotFound(err) {
			return res, true, err
		}
		fit.Trial.State, fit.Trial.Message = cellv1.TrialSkipped, "the copy was removed before it was done"
		return res, false, nil
	}
	v, err := t.verdict(ctx, &cp)
	if err != nil || !v.done {
		return ctrl.Result{RequeueAfter: packerWait}, true, err
	}
	fit.Trial.At = metav1.NewTime(r.now())
	if v.restore {
		v.held, v.result = v.result, "" // says nothing about the new version
	}
	if v.held == "" && !v.passed {
		// What the copy wrote last, before it goes.
		if fit.Evidence, err = r.lastWords(ctx, &cp); err != nil {
			return res, true, err
		}
	}
	if err := client.IgnoreNotFound(r.Delete(ctx, &cp, client.PropagationPolicy(metav1.DeletePropagationBackground))); err != nil {
		return res, true, err
	}
	switch {
	case v.held != "":
		fit.Trial.State, fit.Trial.Message = cellv1.TrialSkipped, v.held
	case v.passed:
		fit.Trial.State, fit.Trial.Message = cellv1.TrialPassed, v.result
	default:
		fit.Result, fit.Trial.State, fit.Trial.Message = cellv1.FitCopy, cellv1.TrialFailed, v.result
		why, detail, _ := strings.Cut(v.result, " Details: ")
		if detail != "" {
			detail = " Details: " + detail
		}
		res, err = r.fail(d, withChanges(d)+" does not run with the app's data: "+why+". "+stays(d)+detail)
		return res, true, err
	}
	return res, false, nil
}

// atTry keeps the deploy at its try, with the manifest to go on with.
func (r *DeployReconciler) atTry(d *cellv1.Deploy, desired []byte, why string) {
	d.Status.Manifest = &apiextensionsv1.JSON{Raw: desired}
	r.to(d, cellv1.DeployTry, why)
}

// startTrial makes the copy; skip says why there is none, wait why not yet.
func (r *DeployReconciler) startTrial(ctx context.Context, d *cellv1.Deploy, app *cellv1.App, cr *cellv1.ChangeRequest) (skip, wait string, err error) {
	switch {
	case !app.HasData():
		return "the app keeps no data", "", nil
	case !app.Backed():
		return "the cell keeps no backups of this app", "", nil
	case app.Spec.Needs.SharedDatabase != "":
		return "its database is shared with other apps, and a copy would change it", "", nil
	case !copyName.MatchString(app.Name + restoreTestSuffix):
		return "the app's name is too long for a copy", "", nil
	}
	var backups cellv1.BackupList
	if err := r.List(ctx, &backups); err != nil {
		return "", "", err
	}
	last := cellv1.NewestCompleted(backups.Items, app.Name)
	if last == nil {
		return "the app has no backup yet where backups go now", "", nil
	}
	next, ok, err := cr.Spec.Next(app)
	if err != nil || !ok {
		return "", "", fmt.Errorf("change of app %s does not read: %w", app.Name, err)
	}
	cp := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name + restoreTestSuffix, Labels: map[string]string{cellv1.LabelRestoreTest: app.Name},
			Annotations: map[string]string{restoreTestStarted: r.now().UTC().Format(time.RFC3339), trialDeploy: d.Name}},
		Spec: (&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: app.Name}, Spec: next}).CopySpec(last.Name, restoreTestSuffix, "trial"),
	}
	have := &cellv1.App{}
	switch err := r.Get(ctx, client.ObjectKeyFromObject(cp), have); {
	case err == nil && have.Annotations[trialDeploy] == d.Name && have.DeletionTimestamp.IsZero():
		// Made before a status write that failed.
		d.Status.Fit.Trial = &cellv1.FitTrial{State: cellv1.TrialRunning, Backup: last.Name, At: metav1.NewTime(r.now())}
		return "", "", nil
	case client.IgnoreNotFound(err) != nil:
		return "", "", err
	}
	var copies cellv1.AppList
	if err := r.List(ctx, &copies, client.HasLabels{cellv1.LabelRestoreTest}); err != nil {
		return "", "", err
	}
	if len(copies.Items) > 0 {
		return "", "Waits for a restore test of " + copies.Items[0].Labels[cellv1.LabelRestoreTest] + " to end: the cell runs one copy at a time.", nil
	}
	st, err := health.Load(ctx, r.Reader, r.now())
	if err != nil {
		return "", "", err
	}
	if st.State != health.StateOK {
		// Something else that stays broken must not keep the update away.
		at := slices.IndexFunc(d.Status.History, func(e cellv1.DeployEvent) bool { return e.Stage == cellv1.DeployTry })
		if at >= 0 && r.now().Sub(d.Status.History[at].At.Time) > trialWell {
			return "the cell was not well for an hour", "", nil
		}
		return "", "Waits until the cell is well again before it tries the new version on a copy.", nil
	}
	room, longhorn, err := health.Room(ctx, r.Reader)
	if err != nil {
		return "", "", err
	}
	if size := copySize(app); longhorn && size > room {
		return fmt.Sprintf("a copy needs %s of disk on one machine, and the most any has free is %s", health.Bytes(size), health.Bytes(max(room, 0))), "", nil
	}
	if why, err := r.room(ctx, cp.Name, &cp.Spec); err != nil {
		return "", "", err
	} else if why != "" {
		return "no machine has the memory free for a copy", "", nil
	}
	// The copy goes with the deploy, should that be deleted first.
	cp.OwnerReferences = []metav1.OwnerReference{{APIVersion: cellv1.GroupVersion.String(), Kind: "Deploy", Name: d.Name, UID: d.UID}}
	err = r.Create(ctx, cp)
	if apierrors.IsInvalid(err) || apierrors.IsForbidden(err) {
		return "the cell cannot make a copy of it: " + firstLine(err.Error()), "", nil
	}
	if err != nil {
		return "", "", err
	}
	d.Status.Fit.Trial = &cellv1.FitTrial{State: cellv1.TrialRunning, Backup: last.Name, At: metav1.NewTime(r.now())}
	return "", "", nil
}

// endTrial removes the copy of a deploy that ended while it ran.
func (r *DeployReconciler) endTrial(ctx context.Context, d *cellv1.Deploy) error {
	f := d.Status.Fit
	if f == nil || f.Trial == nil || f.Trial.State != cellv1.TrialRunning || d.Spec.Start == nil {
		return nil
	}
	var cp cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: d.Spec.Start.Name + restoreTestSuffix}, &cp); err != nil {
		return client.IgnoreNotFound(err)
	}
	if cp.Annotations[trialDeploy] != d.Name {
		return nil
	}
	f.Trial.State, f.Trial.Message = cellv1.TrialSkipped, "the deploy ended first"
	return client.IgnoreNotFound(r.Delete(ctx, &cp, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// maxWords is the most of a container's log read for its last lines.
const maxWords = 1 << 20

// lastWords is the end of the log of the copy's container that fails, with
// what looks like a secret left out: it goes into the task a person hands to
// their coding tool.
func (r *DeployReconciler) lastWords(ctx context.Context, cp *cellv1.App) (string, error) {
	if r.Logs == nil {
		return "", nil
	}
	var pods corev1.PodList
	if err := r.Reader.List(ctx, &pods, client.InNamespace(Namespace(cp.Name))); err != nil {
		return "", err
	}
	for _, p := range pods.Items {
		for _, c := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses) {
			end := cmp.Or(c.State.Terminated, c.LastTerminationState.Terminated)
			if c.Ready || end == nil || end.ExitCode == 0 {
				continue
			}
			b, err := r.Logs(ctx, p.Namespace, p.Name, c.Name, c.State.Terminated == nil, maxWords)
			if err != nil {
				return "", err
			}
			if text := strings.TrimSpace(string(b)); text != "" {
				return cell.WithholdText(lastLines(text, 40)), nil
			}
		}
	}
	return "", nil
}

// adaptedReason says what a changed copy's update brings, for who decides.
func adaptedReason(d *cellv1.Deploy) string {
	f := d.Status.Fit
	var b strings.Builder
	switch {
	case d.Spec.Start.ImageOnly && d.Status.Fit.Project == "":
		fmt.Fprintf(&b, "Runs the changed copy %s in place of the original; its data and settings stay.", d.Spec.Input.URL)
	case f.Project != "":
		fmt.Fprintf(&b, "Takes %s of its project and keeps your changes (%s, %s).", f.Version, cell.Count(int(f.CommitCount), "commit"), cell.Count(int(f.FileCount), "file"))
	default:
		fmt.Fprintf(&b, "Takes what is new in your changed copy (commit %s).", f.Copy[:min(7, len(f.Copy))])
	}
	if len(f.Security) > 0 {
		fmt.Fprintf(&b, " The project names security holes it closes: %s.", strings.Join(f.Security[:min(5, len(f.Security))], ", "))
	}
	if t := f.Trial; t != nil && t.State == cellv1.TrialPassed {
		fmt.Fprintf(&b, " It ran healthy on a copy of the app with the data of backup %s.", t.Backup)
	} else if t != nil {
		fmt.Fprintf(&b, " Not tried on a copy: %s.", t.Message)
	}
	return b.String()
}

// measuring check, taken back in the next commit
