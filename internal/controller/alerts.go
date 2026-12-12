package controller

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// AlertReconciler acts on what the sensor saw an app do (E-516): it cuts
// the app off at once where no app has a good reason, has an agent sort
// each alert, and tells the admins once a case needs them.
type AlertReconciler struct {
	Client     client.Client
	Reader     client.Reader
	Recipients func(context.Context) ([]string, error)
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
	Now  func() time.Time
}

const (
	// alertWait is how long the admins' message waits for the agent's
	// verdict on an app the platform cut off: then it goes without.
	alertWait = 10 * time.Minute
	// alertKeep is how long an alert stays after it was last seen.
	alertKeep = 90 * 24 * time.Hour
)

func (r *AlertReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *AlertReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).Named("alerts").For(&cellv1.Alert{}).Complete(r)
}

func (r *AlertReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var a cellv1.Alert
	if err := r.Client.Get(ctx, req.NamespacedName, &a); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	now := r.now()
	last := a.CreationTimestamp.Time
	if a.Status.LastAt != nil {
		last = a.Status.LastAt.Time
	}
	if now.Sub(last) > alertKeep {
		return ctrl.Result{}, client.IgnoreNotFound(r.Client.Delete(ctx, &a))
	}
	keep := ctrl.Result{RequeueAfter: alertKeep - now.Sub(last) + time.Minute}
	var app cellv1.App
	if err := r.Client.Get(ctx, client.ObjectKey{Name: a.Spec.App}, &app); err != nil || string(app.UID) != a.Spec.AppUID {
		// Removed or installed again: the record stays, nothing is left to do.
		return keep, client.IgnoreNotFound(err)
	}
	allowed, err := cell.ReadAllowed(ctx, r.Reader)
	if err != nil {
		return ctrl.Result{}, err
	}
	if allowed.Allows(&app, a.Spec.Rule) {
		return keep, nil
	}
	base := a.DeepCopy()
	cut := cellv1.Acts(a.Spec.Rule) || a.Status.Verdict == cellv1.VerdictMalicious
	if cut && a.Status.Cut == "" {
		name, err := r.cutOff(ctx, &app, &a)
		if err != nil {
			return ctrl.Result{}, err
		}
		a.Status.Cut = name
	}
	if a.Status.Task == "" {
		t := alertTask(&a, &app)
		if err := createTask(ctx, r.Client, t); err != nil {
			return ctrl.Result{}, err
		}
		a.Status.Task = t.Name
	}
	wait := time.Duration(0)
	if a.Status.ToldAt == nil && (a.Status.Cut != "" || a.Status.Verdict == cellv1.VerdictUnsure) {
		first := a.CreationTimestamp.Time
		if a.Status.FirstAt != nil {
			first = a.Status.FirstAt.Time
		}
		if a.Status.Verdict == "" && now.Sub(first) < alertWait {
			wait = alertWait - now.Sub(first)
		} else {
			at, err := r.tell(ctx, &app, &a)
			if err != nil {
				return ctrl.Result{}, err
			}
			if at {
				a.Status.ToldAt = ptr(metav1.NewTime(now))
			}
		}
	}
	if !equalStatus(base, &a) {
		if err := r.Client.Status().Patch(ctx, &a, client.MergeFrom(base)); err != nil {
			return ctrl.Result{}, err
		}
	}
	if wait > 0 {
		return ctrl.Result{RequeueAfter: wait}, nil
	}
	return keep, nil
}

func equalStatus(a, b *cellv1.Alert) bool {
	return fmt.Sprint(a.Status) == fmt.Sprint(b.Status)
}

// cutOff records the change that cuts app off for a, unless it is cut off
// or one is on its way: then that one is a's.
func (r *AlertReconciler) cutOff(ctx context.Context, app *cellv1.App, a *cellv1.Alert) (string, error) {
	if app.CutOff() {
		return app.Annotations[cellv1.AnnotationCutOff], nil
	}
	var changes cellv1.ChangeRequestList
	if err := r.Reader.List(ctx, &changes); err != nil {
		return "", err
	}
	for _, cr := range changes.Items {
		if cr.Spec.App == app.Name && cr.Spec.Action == actionIsolate && !finished(cr.Status.Phase) {
			return cr.Name, nil
		}
	}
	now := r.now()
	rule := cell.RuleText(a.Spec.Rule)
	cr := &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-sensor-%d", app.Name, now.Unix())},
		Spec: cellv1.ChangeRequestSpec{App: app.Name, Action: actionIsolate, Risk: "high",
			Reason:    "The app " + rule.Short + ": " + strings.TrimSuffix(rule.Why, "."),
			Requester: cellv1.Requester{Kind: "Operator", Name: "sensor"},
			Approval: cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicySensor, At: ptr(metav1.NewTime(now)),
				AppUID: string(app.UID)}},
	}
	if err := r.Client.Create(ctx, cr); err != nil && !apierrors.IsAlreadyExists(err) {
		return "", err
	}
	return cr.Name, nil
}

// alertTask is the agent's task that sorts a (E-517).
func alertTask(a *cellv1.Alert, app *cellv1.App) *cellv1.Task {
	rule := cell.RuleText(a.Spec.Rule)
	did := "The platform did nothing yet: your verdict decides. Malicious cuts the app off from the network, unsure asks an admin, harmless keeps the alert with your reason."
	if cellv1.Acts(a.Spec.Rule) {
		did = "The platform cut the app off from the network at once, as no app does this for its work. Your verdict and reason go to the admins, who decide whether it comes back."
	}
	task := &cellv1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: a.Name},
		Spec: cellv1.TaskSpec{Kind: cellv1.TaskAlert, App: app.Name, Effort: "medium",
			Input: fmt.Sprintf("Alert %s, rule %s: %s\nWhy it matters: %s\n\nWhat the sensor saw (the app's own words, quoted):\n%s\n%s",
				a.Name, a.Spec.Rule, rule.Did, rule.Why, cell.AlertSeen(a), did),
			Requester: cellv1.Requester{Kind: "Operator", Name: "sensor"}},
	}
	metav1.SetMetaDataAnnotation(&task.ObjectMeta, cellv1.AnnotationAssistant, "false")
	return task
}

// tell sends the admins one message about a: what the app did, why it
// matters, what the platform did and what the agent found, and what to do.
func (r *AlertReconciler) tell(ctx context.Context, app *cellv1.App, a *cellv1.Alert) (bool, error) {
	cfg, err := cell.LoadConfig(ctx, r.Reader)
	if err != nil {
		return false, err
	}
	var cr *cellv1.ChangeRequest
	if a.Status.Cut != "" {
		cr = &cellv1.ChangeRequest{}
		if err := r.Client.Get(ctx, client.ObjectKey{Name: a.Status.Cut}, cr); err != nil {
			if !apierrors.IsNotFound(err) {
				return false, err
			}
			cr = nil
		}
	}
	subject, body := alertMail(app, a, cr, cfg)
	at, err := tell(ctx, r.Reader, r.Send, r.Recipients, subject, body, r.now())
	return at != "", err
}

func alertMail(app *cellv1.App, a *cellv1.Alert, cr *cellv1.ChangeRequest, cfg cell.Config) (subject, body string) {
	title := cmp.Or(app.Spec.Title, app.Name)
	rule := cell.RuleText(a.Spec.Rule)
	var b strings.Builder
	fmt.Fprintf(&b, "What %s did:\n%s\n\n%s", title, rule.Did, cell.AlertSeen(a))
	if a.Status.Count > 1 {
		fmt.Fprintf(&b, "Seen %d times since %s.\n", a.Status.Count, a.Status.FirstAt.UTC().Format(cell.Stamp))
	}
	fmt.Fprintf(&b, "\nWhy that matters:\n%s\n\nWhat the platform did:\n", rule.Why)
	link := fmt.Sprintf("https://%s/malware/%s", cfg.Host("console"), a.Name)
	switch {
	case a.Status.Cut != "" && cr != nil && cr.Status.RolledOutAt == nil && finished(cr.Status.Phase):
		subject = title + " " + rule.Short + " and could not be cut off"
		fmt.Fprintf(&b, "It tried to cut the app off from the network and could not: %s. Remove the app or look at it now.\n", cr.Status.Message)
	case a.Status.Cut != "":
		subject = title + " is cut off: it " + rule.Short
		b.WriteString("It cut the app off from the network, so it sends nothing out and nobody opens it.")
		switch {
		case cr != nil && cr.Status.Backup != "" && cr.Status.Phase == cellv1.RunSucceeded:
			b.WriteString(" " + strings.TrimPrefix(cr.Status.Message, "cut off from the network; ") + ".")
		case !app.Backed():
			b.WriteString(" The app has no backups; its data stays as it is.")
		default:
			b.WriteString(" It takes a backup of the app's data as it is now.")
		}
		b.WriteString("\n")
	default:
		subject = title + " " + rule.Short + ": is that its work?"
		b.WriteString("Nothing yet: the app runs as before, and an admin decides.\n")
	}
	switch a.Status.Verdict {
	case "":
		b.WriteString("\nThe agent has not looked at it yet; its view will be on the app's page.\n")
	case cellv1.VerdictHarmless:
		fmt.Fprintf(&b, "\nThe agent thinks it is the app's work, not an attack:\n%s\n", a.Status.Reason)
	case cellv1.VerdictMalicious:
		fmt.Fprintf(&b, "\nThe agent thinks it is an attack:\n%s\n", a.Status.Reason)
	default:
		fmt.Fprintf(&b, "\nThe agent could not tell:\n%s\n", a.Status.Reason)
	}
	b.WriteString("\nWhat to do next:\n")
	if a.Status.Cut != "" {
		b.WriteString("- If the app does this for its work: open the alert and press Let it run again, or Allow it for good so the sensor does not stop it for this again.\n")
		exposed := cell.ExposedBy(app)
		then := ""
		if len(exposed) > 0 {
			then = " Then change what it could read:"
		}
		if app.Backed() {
			fmt.Fprintf(&b, "- If not: restore a backup from before it started, update the app, or remove it.%s\n", then)
		} else {
			fmt.Fprintf(&b, "- If not: update the app or remove it.%s\n", then)
		}
		for _, e := range exposed {
			fmt.Fprintf(&b, "  - %s. %s\n", strings.TrimSuffix(e.What, "."), e.Do)
		}
	} else {
		b.WriteString("- If the app does this for its work: open the alert and press It is harmless, or Allow it for good.\n")
		b.WriteString("- If not: press Cut it off there, then decide how it comes back.\n")
	}
	fmt.Fprintf(&b, "- The alert: %s\n", link)
	return subject, b.String()
}
