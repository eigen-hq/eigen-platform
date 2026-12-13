package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// quietCommand tells a command change that only reads or adds (E-531): it
// makes no backup and has nothing to roll back.
func quietCommand(cr *cellv1.ChangeRequest) bool {
	return cr.Spec.Action == actionCommand && cr.Spec.Command.Harmless()
}

// command runs the app's admin command the change names, once: the run is
// marked before it starts, so a restart of the operator never runs it
// twice. A command that changes or deletes goes on to the health check,
// which restores the backup from before it when the app is not healthy.
// ponytail: the command runs inside the reconcile, at most 300 s, as the
// backup hooks do; other changes wait meanwhile. A goroutine if that hurts.
func (r *ChangeReconciler) command(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	cc := cr.Spec.Command
	if cc == nil {
		return end(cellv1.RunFailed, "the change names no command")
	}
	what := "The command " + cc.Name + " of " + app.Name
	notRun := func(why string) (ctrl.Result, error) {
		return end(cellv1.RunFailed, cell.Failure{What: what + " did not run", Why: why, State: "Nothing changed"}.String())
	}
	c, ok := app.Spec.AdminCommand(cc.Name)
	switch {
	case !ok:
		return notRun("the app's manifest no longer declares it")
	case c.Effect != cc.Effect:
		return notRun(fmt.Sprintf("the app's manifest now marks it %s, not %s: propose it again", c.Effect, cc.Effect))
	}
	argv, err := c.Resolve(cc.Args)
	if err != nil {
		return notRun(err.Error())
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
	pod, err := hookPod(ctx, apiReader(r.Reader, r), Namespace(app.Name), c.ContainerName())
	if err != nil {
		return ctrl.Result{}, err
	}
	if pod == "" {
		return notRun("no pod of the app runs its container " + c.ContainerName())
	}
	cr.Status.AppliedAt = ptr(metav1.NewTime(r.now()))
	cr.Status.Message = "running " + cc.Name
	if err := r.Status().Update(ctx, cr); err != nil {
		return ctrl.Result{}, err
	}
	run, cancel := context.WithTimeout(ctx, c.Timeout())
	defer cancel()
	out, err := r.Command(run, Namespace(app.Name), pod, c.ContainerName(), argv, commandOutput)
	// What it printed reaches agents and their model provider (E-103):
	// secrets stay back, as in logs.
	cr.Status.Output = cell.WithholdText(strings.ToValidUTF8(string(out), "?"))
	if err != nil {
		f := cell.Failure{What: what + " failed", Why: exitWhy(err, run, c.Timeout()), Raw: lastLine(cr.Status.Output)}
		switch {
		case cc.Effect == cellv1.EffectRead:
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
		return end(cellv1.RunSucceeded, "ran "+cc.Name)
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
