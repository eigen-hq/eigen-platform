package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/exec"
	ctrl "sigs.k8s.io/controller-runtime"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// commandOutput bounds what a change keeps of what a command printed.
const commandOutput = 8 << 10

// quietCommand tells a command change that only reads or adds, as far as
// the platform knows (E-531): it makes no backup, has nothing to roll back,
// and its task read how it went in the answer it waited for.
func quietCommand(cr *cellv1.ChangeRequest) bool {
	return cr.Spec.Action == actionCommand && cr.Spec.Command.Quiet()
}

// Limits of a command an agent found out and of reading a CLI's help.
const (
	argvTimeout = 2 * time.Minute
	helpTimeout = 30 * time.Second
)

// runnable is a command as the operator runs it.
type runnable struct {
	argv      []string
	container string
	timeout   time.Duration
}

// runnableOf makes the change's command runnable: one found out as given,
// a help with --help right after the program. One that runs by an app's
// rule runs only while the app still has the rule, as approved. A user
// runs it through runuser.
func runnableOf(cc *cellv1.ChangeCommand, app *cellv1.App) (runnable, string) {
	var x runnable
	switch {
	case len(cc.Help) > 0:
		// Right after the program, so its parser reads it before any
		// subcommand or argument, also one that stops at the first word.
		x = runnable{append([]string{cc.Help[0], "--help"}, cc.Help[1:]...), cmp.Or(cc.Container, "app"), helpTimeout}
	case len(cc.Argv) > 0:
		if r, ok := app.Spec.CommandRule(cc); cc.Trusted && (!ok || r.Effect != cc.Effect) {
			return x, "the app no longer lets commands like it run by themselves: propose it again"
		}
		x = runnable{slices.Clone(cc.Argv), cmp.Or(cc.Container, "app"), argvTimeout}
	default:
		return x, "This does not say what should run. Ask for the change again."
	}
	if cc.User != "" {
		x.argv = append([]string{"runuser", "-u", cc.User, "--"}, x.argv...)
	}
	return x, ""
}

// command runs the command the change names, once: the run is marked
// before it starts, so a restart of the operator never runs it twice. A
// command that may change something goes on to the health check, which
// restores the backup from before it when the app is not healthy.
// ponytail: the command runs inside the reconcile, at most 300 s, as the
// backup hooks do; other changes wait meanwhile. A goroutine if that hurts.
func (r *ChangeReconciler) command(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	cc := cr.Spec.Command
	if cc == nil {
		return end(ctx, cellv1.RunFailed, "This does not say what should run. Ask for the change again.")
	}
	what := "The command " + cc.Says() + " in " + app.Name
	if len(cc.Help) > 0 {
		what = "Reading " + cc.Says() + " in " + app.Name
	}
	notRun := func(why string) (ctrl.Result, error) {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " did not run", Why: why, State: "Nothing changed"}.String())
	}
	x, why := runnableOf(cc, app)
	if why != "" {
		return notRun(why)
	}
	if why := pinned(cr, app); why != "" {
		return end(ctx, cellv1.RunFailed, why)
	}
	if cr.Status.AppliedAt != nil {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " may have run", Why: "the operator restarted while it ran, so how it ended is not known",
			State: "It does not run again", Next: "Read the app's state, or ask an agent to"}.String())
	}
	if r.Command == nil {
		return notRun("the operator cannot run commands in apps")
	}
	pod, err := hookPod(ctx, apiReader(r.Reader, r), Namespace(app.Name), x.container)
	if err != nil {
		return ctrl.Result{}, err
	}
	if pod == "" {
		return notRun("the part of the app that would run it is not up: " + x.container)
	}
	cr.Status.AppliedAt = ptr(metav1.NewTime(r.now()))
	cr.Status.Message = "running " + cc.Says()
	if err := r.Status().Update(ctx, cr); err != nil {
		return ctrl.Result{}, err
	}
	run, cancel := context.WithTimeout(ctx, x.timeout)
	defer cancel()
	out, err := r.Command(run, Namespace(app.Name), pod, x.container, x.argv, commandOutput)
	// What it printed reaches agents and their model provider (E-103):
	// secrets stay back, as in logs.
	cr.Status.Output = cell.WithholdText(strings.ToValidUTF8(string(out), "?"))
	if err != nil {
		f := cell.Failure{What: what + " failed", Why: exitWhy(err, run, x.timeout), Raw: lastLine(cr.Status.Output)}
		switch {
		case cc.Reads():
			f.State = "It changes nothing"
		case cr.Status.Backup != "" && cr.Status.Backup != "none":
			f.State = "The app keeps running as the command left it"
			f.Next = "Backup " + cr.Status.Backup + " holds the data from right before it: restore it if the command left something half done"
		default:
			f.State = "What it made before it failed stays"
		}
		return end(ctx, cellv1.RunFailed, f.String())
	}
	if quietCommand(cr) {
		return end(ctx, cellv1.RunSucceeded, "ran "+cc.Says())
	}
	// The spec stays: the health check and its rollback follow as for an
	// update, with this spec as the one before.
	prev, err := json.Marshal(app.Spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	cr.Status.PreviousSpec = &apiextensionsv1.JSON{Raw: prev}
	cr.Status.BaseGeneration, cr.Status.AppliedGeneration = app.Generation, app.Generation
	cr.Status.Message = "checking that everything works"
	return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, cr)
}

// exitWhy says how a command ended that did not succeed.
func exitWhy(err error, run context.Context, limit time.Duration) string {
	var code exec.CodeExitError
	switch {
	case errors.Is(run.Err(), context.DeadlineExceeded):
		return "it did not end within " + cell.Took(limit)
	case errors.As(err, &code):
		return fmt.Sprintf("it ended with exit code %d", code.Code)
	}
	return "it could not be run: " + err.Error()
}

// lastLine is the last line a command printed, where it says why it failed.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	l := strings.TrimSpace(lines[len(lines)-1])
	if r := []rune(l); len(r) > 300 {
		l = string(r[:300]) + "..."
	}
	return l
}

// callWait is how long a call change waits for the platform API to take
// the call once the backup is done, and then to write how it went: past
// its one minute to the app.
const callWait = 2 * time.Minute

// call is a call inside an app that a rule let run by itself (E-608),
// backed up like any change (E-618): the platform API sends it as the
// task's person, with their sign-in, which the operator never holds, and
// writes how it went on the change. The operator lets it go once the
// backup is done, ends it from what the API wrote, or, when nothing
// comes, as not sent or as one that may have run. A call that went
// through goes on to the health check, as a command does.
func (r *ChangeReconciler) call(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	what := "The call " + callSays(cr.Spec.Call) + " in " + app.Name
	notSent := func(why string) (ctrl.Result, error) {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " did not go", Why: why, State: "Nothing changed"}.String())
	}
	if cr.Spec.Call == nil {
		return notSent("the change names no call")
	}
	if cr.Status.AppliedAt == nil {
		switch _, ruled := app.Spec.CallRule(*cr.Spec.Call); {
		case cr.Status.Backup == "none" || cr.Status.Backup == "":
			return notSent(app.Name + " keeps no backups, and a call goes by a rule only with one from right before it")
		case !ruled:
			return notSent("the app no longer lets calls like it run by themselves: propose it again")
		}
		if why := pinned(cr, app); why != "" {
			return end(ctx, cellv1.RunFailed, why)
		}
		cr.Status.AppliedAt = ptr(metav1.NewTime(r.now()))
		cr.Status.Message = "sending the call"
		return ctrl.Result{RequeueAfter: 2 * time.Second}, r.Status().Update(ctx, cr)
	}
	backup := "Backup " + cr.Status.Backup + " holds the app's data from right before it"
	raw := cr.Annotations[cellv1.AnnotationCallOutcome]
	if raw == "" {
		sent, err := time.Parse(time.RFC3339, cr.Annotations[cellv1.AnnotationCallSent])
		switch {
		case err != nil && r.now().Sub(cr.Status.AppliedAt.Time) > callWait:
			return notSent("the platform API did not take it within " + cell.Took(callWait))
		case err == nil && r.now().Sub(sent) > callWait:
			return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " may have run", Why: "the platform API did not say within " + cell.Took(callWait) + " how it went",
				State: "It does not go again", Next: "Look in " + app.Name + " before it goes again. " + backup}.String())
		}
		return set(ctx, cellv1.RunRunning, "sending the call", 5*time.Second)
	}
	var o cellv1.CallOutcome
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " may have run", Why: "the platform API wrote how it went in a form the operator does not read",
			State: "It does not go again", Next: backup}.String())
	}
	switch {
	case o.NotSent:
		return notSent(o.Failure)
	case o.Failure != "":
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " failed", Why: o.Failure, State: "The app keeps what the call left",
			Next: backup + ": restore it if the call left something half done"}.String())
	}
	// The spec stays: the health check and its rollback follow as for an
	// update, with this spec as the one before.
	prev, err := json.Marshal(app.Spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	cr.Status.PreviousSpec = &apiextensionsv1.JSON{Raw: prev}
	cr.Status.BaseGeneration, cr.Status.AppliedGeneration = app.Generation, app.Generation
	cr.Status.Message = fmt.Sprintf("%s took it; checking that everything works", app.Name)
	return ctrl.Result{RequeueAfter: time.Second}, r.Status().Update(ctx, cr)
}

// callDone is how a call that went through ends, the app healthy.
func callDone(cr *cellv1.ChangeRequest) string {
	var o cellv1.CallOutcome
	_ = json.Unmarshal([]byte(cr.Annotations[cellv1.AnnotationCallOutcome]), &o)
	return fmt.Sprintf("%s answered %d and stayed healthy; backup %s holds it from right before the call", cr.Spec.App, o.Status, cr.Status.Backup)
}

// callSays is a call as the change log names it: its method and path, or
// its tool.
func callSays(c *cellv1.AppCall) string {
	if c == nil {
		return ""
	}
	if c.Tool != "" {
		return "of the tool " + c.Tool
	}
	path, _, _ := strings.Cut(c.Path, "?")
	return c.Method + " " + path
}
