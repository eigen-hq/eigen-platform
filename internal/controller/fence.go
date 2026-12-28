package controller

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Taking an app off the network, and putting it back.

// fence holds an app that is cut off (E-463), before anything else the
// reconcile does: the network rules, no open port, and no rule of a chart's
// own, which would add to what the pods may reach. helmWorkload leaves those
// out of the release while it is cut off, or Flux would put them back.
func (r *AppReconciler) fence(ctx context.Context, app *cellv1.App) error {
	if _, err := r.apply(ctx, append(network(app, cellv1.Network{}, nil), computerEgress(app, cellv1.Network{}, nil, false))...); err != nil {
		return err
	}
	// The relay to servers by name would still reach them (E-547).
	if err := r.dropRelay(ctx, app); err != nil {
		return err
	}
	if _, err := r.closePorts(ctx, app, nil); err != nil {
		return err
	}
	var rules networkingv1.NetworkPolicyList
	if err := r.List(ctx, &rules, client.InNamespace(Namespace(app.Name))); err != nil {
		return err
	}
	for i := range rules.Items {
		if rules.Items[i].Labels["app.kubernetes.io/managed-by"] != "cell-operator" {
			if err := r.Delete(ctx, &rules.Items[i]); client.IgnoreNotFound(err) != nil {
				return err
			}
		}
	}
	return nil
}

// isolate cuts the app off from the network and then takes a backup: the
// other way round, secrets would leave while the backup runs. It waits for
// no other operation to cut, only to back up. Its state is the App's
// annotation: there is nothing to roll back, and an admin's reconnect ends
// it (E-463).
func (r *ChangeReconciler) isolate(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	now := metav1.NewTime(r.now())
	if cr.Status.AppliedAt == nil {
		if err := annotate(ctx, r.Client, app, cellv1.AnnotationCutOff, cr.Name); err != nil {
			return ctrl.Result{}, err
		}
		cr.Status.StartedAt, cr.Status.AppliedAt, cr.Status.AppUID = &now, &now, string(app.UID)
		return set(ctx, cellv1.RunRunning, "disconnecting the app from the network", time.Second)
	}
	if cr.Status.RolledOutAt == nil {
		held, err := r.fenced(ctx, app)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !held {
			if now.Sub(cr.Status.AppliedAt.Time) > 10*time.Minute {
				return end(ctx, cellv1.RunFailed, "The app is not disconnected yet. The rules for it did not take hold. Try again in a minute.")
			}
			return set(ctx, cellv1.RunRunning, "disconnecting the app from the network", 2*time.Second)
		}
		// A connection that is open stays open under new rules: the pods
		// start again, and wait for the rules before the app's code runs.
		var pods corev1.PodList
		if err := apiReader(r.Reader, r).List(ctx, &pods, client.InNamespace(Namespace(app.Name))); err != nil {
			return ctrl.Result{}, err
		}
		for i := range pods.Items {
			p := &pods.Items[i]
			if cell.PlatformPod(p.Labels) {
				continue
			}
			if err := r.Delete(ctx, p); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
		}
		cr.Status.RolledOutAt = &now
		return set(ctx, cellv1.RunRunning, "disconnected from the network, backing up", time.Second)
	}
	const cut = "disconnected from the network"
	if !app.Backed() {
		return end(ctx, cellv1.RunSucceeded, cut+"; it has no backups, its data stays as it is")
	}
	if now.Sub(cr.Status.RolledOutAt.Time) > 2*time.Hour {
		return end(ctx, cellv1.RunSucceeded, cut+"; no backup came through within 2 hours")
	}
	why, err := acquireGateway(ctx, r, apiReader(r.Reader, r), "change/"+cr.Name)
	if err != nil {
		return ctrl.Result{}, err
	}
	if why == "" {
		ok, current, err := acquireApp(ctx, r, app, "ChangeRequest/"+cr.Name)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !ok {
			why = "waiting for " + current
		}
	}
	if why != "" {
		return set(ctx, cellv1.RunRunning, cut+"; the backup is "+why, 5*time.Second)
	}
	cr.Status.Backup = cr.Name + "-pre"
	b := &cellv1.Backup{
		ObjectMeta: metav1.ObjectMeta{Name: cr.Status.Backup, Labels: runLabels(map[string]string{cellv1.LabelApp: app.Name}, labelChange, cr.Name)},
		Spec:       cellv1.BackupSpec{App: app.Name, Reason: preChange},
	}
	if ok, err := ensureChild(ctx, r, b, string(cr.UID)); err != nil || !ok {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	}
	switch b.Status.Phase {
	case cellv1.RunCompleted:
		return end(ctx, cellv1.RunSucceeded, cut+"; backup "+b.Name+" holds its data as it was then")
	case cellv1.RunFailed:
		return end(ctx, cellv1.RunSucceeded, cut+"; the backup failed: "+b.Status.Message)
	}
	return set(ctx, cellv1.RunRunning, cut+", backing up its data", 5*time.Second)
}

// fenced is whether the app's network rules are those that cut it off.
func (r *ChangeReconciler) fenced(ctx context.Context, app *cellv1.App) (bool, error) {
	for _, name := range []string{appNetwork, appEgress} {
		var np networkingv1.NetworkPolicy
		if err := apiReader(r.Reader, r).Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: name}, &np); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		if np.Annotations[cellv1.AnnotationCutOff] == "" {
			return false, nil
		}
	}
	return true, nil
}

// reconnect puts an app back on the network, as an admin decided, once
// nothing malicious is left or with the finds they accept, or after a false
// alarm by rule.
func (r *ChangeReconciler) reconnect(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App, set setFunc, end endFunc) (ctrl.Result, error) {
	now := metav1.NewTime(r.now())
	if cr.Status.AppliedAt == nil {
		var deploys cellv1.DeployList
		if err := r.List(ctx, &deploys); err != nil {
			return ctrl.Result{}, err
		}
		accepted := append(cell.AcceptedFinds(app, nil), cr.Spec.Accepts...)
		if open := app.Status.Malware.Open(append(cell.AcceptedFinds(app, deploys.Items), cr.Spec.Accepts...)); len(open) > 0 {
			return end(ctx, cellv1.RunFailed, "The app stays disconnected. It brings "+findsText(open)+", and nobody accepted that. Look at what was found, then decide again.")
		}
		slices.Sort(accepted)
		raw, err := json.Marshal(slices.Compact(accepted))
		if err != nil {
			return ctrl.Result{}, err
		}
		base := app.DeepCopy()
		delete(app.Annotations, cellv1.AnnotationCutOff)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, cellv1.AnnotationMalwareAccepted, string(raw))
		if err := r.Patch(ctx, app, client.MergeFrom(base)); err != nil {
			return ctrl.Result{}, err
		}
		cr.Status.StartedAt, cr.Status.AppliedAt, cr.Status.AppUID = &now, &now, string(app.UID)
		return set(ctx, cellv1.RunRunning, "putting the app back on the network", time.Second)
	}
	held, err := r.fenced(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if held {
		if now.Sub(cr.Status.AppliedAt.Time) > 10*time.Minute {
			return end(ctx, cellv1.RunFailed, "The app is still disconnected. The rules for it did not change. Try again in a minute.")
		}
		return set(ctx, cellv1.RunRunning, "putting the app back on the network", 2*time.Second)
	}
	return end(ctx, cellv1.RunSucceeded, "back on the network")
}
