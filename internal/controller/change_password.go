package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// newPassword gives the app's own admin a new password (E-635): made here,
// handed to the manifest's command on its input, and kept for the Sign-in
// sheet only once the command ended well. It never reaches the change, which
// agents read. Like a command it runs once; unlike one it needs no backup:
// the app's data stays, and one that went wrong is made again.
func (r *ChangeReconciler) newPassword(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, end endFunc) (ctrl.Result, error) {
	what := "The new admin password for " + app.Name
	notRun := func(why, next string) (ctrl.Result, error) {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " was not made", Why: why, State: "The old one still counts", Next: next}.String())
	}
	done := func() (ctrl.Result, error) {
		return end(ctx, cellv1.RunSucceeded, "the new password is on the app's page, under Sign-in")
	}
	const again = "Make a new password again if the one under Sign-in no longer works"
	f := app.Spec.FirstSignIn
	if f == nil || len(f.Reset) == 0 {
		return notRun("the app's manifest names no command for it", "Ask an agent to find the app's own way")
	}
	if why := pinned(cr, app); why != "" {
		return end(ctx, cellv1.RunFailed, why)
	}
	if cr.Status.AppliedAt != nil {
		st, _, err := r.signIn(ctx, app)
		if err != nil {
			return ctrl.Result{}, err
		}
		if len(st.Values) == 1 && st.Values[0].Source == signInReset && st.Values[0].Where == cr.Name {
			return done()
		}
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " may not have been set", Why: "the operator restarted while it was set, so how it ended is not known", Next: again}.String())
	}
	if r.CommandInput == nil {
		return notRun("the operator cannot run commands in apps", "")
	}
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil {
		return ctrl.Result{}, err
	}
	login, err := cell.Render(f.Login, map[string]any{"firstSignIn": signInData(app, cfg.Domain)})
	if err != nil {
		return notRun("the manifest's firstSignIn.login cannot be read: "+err.Error(), "Ask an agent to correct the manifest")
	}
	container := cmp.Or(f.Container, "app")
	pod, err := hookPod(ctx, apiReader(r.Reader, r), Namespace(app.Name), container)
	if err != nil {
		return ctrl.Result{}, err
	}
	if pod == "" {
		return notRun("the app is not running", "Try again once it runs")
	}
	cr.Status.Backup, cr.Status.AppliedAt = "none", ptr(metav1.NewTime(r.now()))
	cr.Status.Message = "making a new admin password"
	if err := r.Status().Update(ctx, cr); err != nil {
		return ctrl.Result{}, err
	}
	password := token()
	run, cancel := context.WithTimeout(ctx, argvTimeout)
	defer cancel()
	out, err := r.CommandInput(run, Namespace(app.Name), pod, container, f.Reset, password+"\n", commandOutput)
	if err != nil {
		said := strings.ReplaceAll(strings.ToValidUTF8(string(out), "?"), password, "[withheld]")
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " was not set", Why: "the app's command for it failed: " + exitWhy(err, run, argvTimeout),
			State: "The one under Sign-in stays", Next: again, Raw: lastLine(cell.WithholdText(said))}.String())
	}
	// The change ends only once the sheet serves the new password. The app's
	// own controller writes there too, so a conflict reads and writes again.
	err = retry.OnError(retry.DefaultBackoff, func(error) bool { return true }, func() error {
		st, have, err := r.signIn(ctx, app)
		if err != nil {
			return err
		}
		st.Problem = ""
		st.Values = []cell.SignInValue{{PrintedValue: cell.PrintedValue{Label: "Password", Value: password}, Login: login, Source: signInReset, Where: cr.Name}}
		raw, err := json.Marshal(st)
		if err != nil {
			return err
		}
		have.Data = map[string][]byte{cell.SignInKey: raw}
		if have.ResourceVersion == "" {
			have.ObjectMeta, have.Type = meta(app, cell.SignInSecret), corev1.SecretTypeOpaque
			return r.Create(ctx, have)
		}
		return r.Update(ctx, have)
	})
	if err != nil {
		return end(ctx, cellv1.RunFailed, cell.Failure{What: what + " was set, but the platform could not keep it", Why: "the cell did not store it: " + err.Error(),
			State: "The password under Sign-in is the old one and no longer works", Next: "Make a new password again"}.String())
	}
	return done()
}

// signIn is what the operator holds of the app's first sign-in, past the
// cache, and the Secret it is in; both empty when there is none yet.
func (r *ChangeReconciler) signIn(ctx context.Context, app *cellv1.App) (cell.SignIn, *corev1.Secret, error) {
	var st cell.SignIn
	have := &corev1.Secret{}
	err := apiReader(r.Reader, r).Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: cell.SignInSecret}, have)
	if apierrors.IsNotFound(err) {
		return st, have, nil
	}
	if err != nil {
		return st, have, err
	}
	if raw := have.Data[cell.SignInKey]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &st); err != nil {
			return st, have, fmt.Errorf("secret %s: %w", cell.SignInSecret, err)
		}
	}
	return st, have, nil
}
