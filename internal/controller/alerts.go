package controller

import (
	"cmp"
	"context"
	"fmt"
	"slices"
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
	Recipients recipientsFunc
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
	Now  func() time.Time
}

const (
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
		if a.Status.Verdict == "" && now.Sub(first) < cell.AlertWait {
			wait = cell.AlertWait - now.Sub(first)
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
	did := "The platform did nothing yet: your verdict decides. Malicious disconnects the app from the network, unsure asks an admin, harmless keeps the alert with your reason."
	if cellv1.Acts(a.Spec.Rule) {
		did = "The platform disconnected the app from the network at once, as no app does this for its work. Your verdict and reason go to the admins, who decide whether it comes back."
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
	mistaken, err := r.allHarmless(ctx, a)
	if err != nil {
		return false, err
	}
	at, err := tell(ctx, r.Client, r.Send, r.Recipients, alertMail(app, a, cr, cfg, mistaken), r.now())
	return at != "", err
}

// allHarmless says whether the agent found all harmless that a's cut stands for.
func (r *AlertReconciler) allHarmless(ctx context.Context, a *cellv1.Alert) (bool, error) {
	if a.Status.Cut == "" || a.Status.Verdict != cellv1.VerdictHarmless {
		return false, nil
	}
	var l cellv1.AlertList
	if err := r.Reader.List(ctx, &l); err != nil {
		return false, err
	}
	return !slices.ContainsFunc(l.Items, func(o cellv1.Alert) bool {
		return o.Name != a.Name && o.Status.Cut == a.Status.Cut && o.Status.Verdict != cellv1.VerdictHarmless
	}), nil
}

// alertMail is the message; mistaken says that nothing the app was cut off
// for is an attack.
func alertMail(app *cellv1.App, a *cellv1.Alert, cr *cellv1.ChangeRequest, cfg cell.Config, mistaken bool) cell.Letter {
	title := cmp.Or(app.Spec.Title, app.Name)
	rule := cell.RuleText(a.Spec.Rule)
	l := cell.Letter{Feels: cell.Worried, See: "Look at it and decide", Link: fmt.Sprintf("https://%s/malware/%s", cfg.Host("console"), a.Name), Raw: cell.AlertSeen(a), Domain: cfg.Domain}
	did := "The cell has done nothing yet: the app runs as before, and you decide."
	switch {
	case a.Status.Cut != "" && cr != nil && cr.Status.RolledOutAt == nil && finished(cr.Status.Phase):
		l.Subject = title + " " + rule.Short + " and still runs: please act now"
		l.Feels = cell.Alarmed
		did = "The cell tried to disconnect the app and could not, so it still runs. Please remove it now, or let someone who knows it look at it right away."
		l.Raw += "Why it could not be disconnected: " + cr.Status.Message
	case mistaken:
		return falseAlarm(l, title, a)
	case a.Status.Cut != "":
		l.Subject = title + " is disconnected: it " + rule.Short
		did = "The cell disconnected the app at once: it sends nothing out, and nobody can open it. "
		switch {
		case !app.Backed():
			did += "Its data stays as it is; the app has no backups."
		case cr != nil && cr.Status.Backup != "" && cr.Status.Phase == cellv1.RunSucceeded:
			did += "Its data is kept, and there is a backup of how it is now."
		default:
			did += "Its data is kept, and a backup of how it is now is made."
		}
	default:
		l.Subject = title + " " + rule.Short + ": is that its work?"
		l.Feels = cell.Asks
	}
	often := ""
	if a.Status.Count > 1 {
		often = fmt.Sprintf(" The cell saw it %d times since %s.", a.Status.Count, a.Status.FirstAt.UTC().Format(cell.Stamp))
	}
	agent := "The agent could not tell whether this is an attack: " + a.Status.Reason
	switch a.Status.Verdict {
	case "":
		agent = "The agent has not looked at it yet. What it thinks will be on the page below."
	case cellv1.VerdictHarmless:
		agent = "The agent thinks this is the app's normal work, not an attack: " + a.Status.Reason
	case cellv1.VerdictMalicious:
		agent = "The agent thinks this is an attack: " + a.Status.Reason
	}
	todo := "What to do:\n\n"
	if a.Status.Cut != "" {
		todo += "- The app does this for its work? Open the alert and press Let it run again, or Allow it for good, so it is not stopped for this again.\n"
		no := "- It does not, or you are not sure? "
		if app.Backed() {
			no += "Restore a backup from before it started, update the app, or remove it."
		} else {
			no += "Update the app or remove it."
		}
		exposed := cell.ExposedBy(app)
		if len(exposed) > 0 {
			no += " Then change what it could read:"
		}
		todo += no
		for _, e := range exposed {
			todo += fmt.Sprintf("\n  - %s: %s", strings.TrimSuffix(e.What, "."), e.Do)
		}
	} else {
		todo += "- The app does this for its work? Open the alert and press It is harmless, or Allow it for good.\n" +
			"- It does not, or you are not sure? Press Disconnect it there. Nothing is lost by that, and you can put it back any time."
	}
	l.Say, l.More = []string{title + " did something apps rarely do. " + rule.Did + often, did, agent}, []string{rule.Why, todo}
	return l
}

// falseAlarm is the message about an app the platform cut off and the agent
// found harmless: it leads with that, and with the one step that is left.
func falseAlarm(l cell.Letter, title string, a *cellv1.Alert) cell.Letter {
	l.Subject = title + " is stopped, most likely for no reason"
	l.See, l.Feels = "Let it run again", cell.Sorry
	l.Say = []string{
		title + " did something that attackers do too, so the cell disconnected it at once. The agent then looked at it and thinks it is the app's normal work: " + a.Status.Reason,
		"Until you decide, nobody can open the app, and it sends nothing out. Its data stays as it is.",
		"I recommend that you open the alert and press Let it run again. If it stops for this again, press Allow it for good."}
	l.More = []string{
		"You do not trust it? Leave it disconnected. Nothing gets worse by waiting, and you can ask the agent there.",
	}
	return l
}
