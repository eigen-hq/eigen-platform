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
// the platform knows (E-531): it makes no backup and has nothing to roll
// back.
func quietCommand(cr *cellv1.ChangeRequest) bool {
	return cr.Spec.Action == actionCommand && cr.Spec.Command.Harmless()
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

// runnableOf makes the change's command runnable: one by name from the
// app's manifest as it is now (an effect it marks otherwise does not run),
// one found out as given, a help with --help right after the program. A
// user runs it through runuser.
func runnableOf(cc *cellv1.ChangeCommand, app *cellv1.App) (runnable, string) {
	var x runnable
	switch {
	case cc.Name != "":
		c, ok := app.Spec.AdminCommand(cc.Name)
		switch {
		case !ok:
			return x, "the app's manifest no longer keeps it"
		case c.Effect != cc.Effect:
			return x, fmt.Sprintf("the app's manifest now marks it %s, not %s: propose it again", c.Effect, cc.Effect)
		}
		argv, err := c.Resolve(cc.Args)
		if err != nil {
			return x, err.Error()
		}
		return runnable{argv, c.ContainerName(), c.Timeout()}, ""
	case len(cc.Help) > 0:
		// Right after the program, so its parser reads it before any
		// subcommand or argument, also one that stops at the first word.
		x = runnable{append([]string{cc.Help[0], "--help"}, cc.Help[1:]...), cmp.Or(cc.Container, "app"), helpTimeout}
	case len(cc.Argv) > 0:
		x = runnable{slices.Clone(cc.Argv), cmp.Or(cc.Container, "app"), argvTimeout}
	default:
		return x, "the change names no command"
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
		return end(cellv1.RunFailed, "the change names no command")
	}
	what := "The command " + cc.Says() + " in " + app.Name
	if len(cc.Help) > 0 {
		what = "Reading " + cc.Says() + " in " + app.Name
	}
	notRun := func(why string) (ctrl.Result, error) {
		return end(cellv1.RunFailed, cell.Failure{What: what + " did not run", Why: why, State: "Nothing changed"}.String())
	}
	x, why := runnableOf(cc, app)
	if why != "" {
		return notRun(why)
	}
	if why := pinned(cr, app); why != "" {
		return end(cellv1.RunFailed, why)
	}
	if cr.Status.AppliedAt != nil {
		return end(cellv1.RunFailed, cell.Failure{What: what + " may have run", Why: "the operator restarted while it ran, so how it ended is not known",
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
		return notRun("no pod of the app runs its container " + x.container)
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
		return end(cellv1.RunFailed, f.String())
	}
	if quietCommand(cr) {
		return end(cellv1.RunSucceeded, "ran "+cc.Says())
	}
	// The spec stays: the health check and its rollback follow as for an
	// update, with this spec as the one before.
	prev, err := json.Marshal(app.Spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	cr.Status.PreviousSpec = &apiextensionsv1.JSON{Raw: prev}
	cr.Status.BaseGeneration, cr.Status.AppliedGeneration = app.Generation, app.Generation
	cr.Status.Message = "waiting for the health check"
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
