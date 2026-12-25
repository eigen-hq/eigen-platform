package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// WarnedAnnotation marks a task whose warning went out, with the time, and
// on a change its task follows, what IT was warned of (E-109).
const WarnedAnnotation = "cell.internal/warned"

// warnFor is how long after an app needed attention its warning still goes
// out once that is over: an older one IT has seen in the console, or the mail
// server was set only later. While it lasts there is no limit (E-1054).
const warnFor = time.Hour

// WarningReconciler mails the cell's admins when an app or the cell needs
// attention (E-82, E-212): once per diagnose task the operator opens, and for a change a
// task proposed (E-109) once for each failure of it, through the cell's
// mail server. Without one set there is no mail; the console shows it all.
// The task of a warning (E-460) mails only once the agent's work leaves
// something for a person.
type WarningReconciler struct {
	client.Client
	// Reader reads Secrets uncached (E-70).
	Reader client.Reader
	// Recipients are the admins' mail addresses.
	Recipients func(context.Context) ([]string, error)
	// Everyone are all admins' addresses, also of those in their quiet
	// hours, for what cannot wait: the cell itself needs attention (E-554).
	// nil means Recipients.
	Everyone func(context.Context) ([]string, error)
	// Send is cell.Mail.Send; tests replace it.
	Send func(ctx context.Context, m cell.Mail, to []string, subject, body string) error
	Now  func() time.Time
}

func (r *WarningReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// New tasks only; a restart lists every task as new, so none is missed.
	created := predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return true },
		UpdateFunc:  func(event.UpdateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	}
	if err := ctrl.NewControllerManagedBy(mgr).Named("warnings").
		For(&cellv1.Task{}, builder.WithPredicates(created)).Complete(r); err != nil {
		return err
	}
	// A change a task proposed is read again whenever it changes, once it
	// ended.
	followed := predicate.NewPredicateFuncs(func(o client.Object) bool {
		cr, ok := o.(*cellv1.ChangeRequest)
		return ok && warnsItself(cr)
	})
	return ctrl.NewControllerManagedBy(mgr).Named("change-warnings").
		For(&cellv1.ChangeRequest{}, builder.WithPredicates(followed)).Complete(changeWarnings{r})
}

func (r *WarningReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *WarningReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var t cellv1.Task
	if err := r.Get(ctx, req.NamespacedName, &t); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	now := r.now()
	reported := t.Annotations[cellv1.AnnotationReported] != ""
	if (reported || t.Annotations[cellv1.AnnotationFinding] != "") && t.Annotations[WarnedAnnotation] == "" {
		return r.finding(ctx, &t, now)
	}
	if t.Spec.Kind != "diagnose" || t.Spec.Requester.Kind != "Operator" || t.Annotations[WarnedAnnotation] != "" {
		return ctrl.Result{}, nil
	}
	st, err := health.Load(ctx, r.Reader, now)
	if err != nil {
		return ctrl.Result{}, err
	}
	if now.Sub(t.CreationTimestamp.Time) > warnFor {
		if t.Spec.App == "" && st.Stale() {
			// The operator just started: the next check says.
			return ctrl.Result{RequeueAfter: time.Minute}, nil
		}
		if on, err := r.lasts(ctx, &t, st); err != nil || !on {
			return ctrl.Result{}, err
		}
	}
	if t.Spec.App != "" {
		// IT heard of the cell's incident in its own mail: the apps it
		// takes down mail nobody (E-212).
		if st.State == health.StateDegraded && !st.Stale() {
			return ctrl.Result{}, mark(ctx, r, &t, "with the cell's incident since "+st.Since.UTC().Format(time.RFC3339))
		}
		// Nor does an app on a machine whose planned work holds a
		// failure (E-421): the work takes it down.
		if st.State == health.StatePlanned && !st.Stale() {
			on, err := onPlanned(ctx, r.Reader, t.Spec.App, st)
			if err != nil {
				return ctrl.Result{}, err
			}
			if on {
				return ctrl.Result{}, mark(ctx, r, &t, "with the cell's planned work")
			}
		}
	}
	cause, _, _ := strings.Cut(strings.TrimPrefix(t.Spec.Input, "Cause: "), "\n")
	warned, err := r.mail(ctx, t.Spec.App, trouble(called(ctx, r, t.Spec.App), cause), "The Ops agent", now)
	if err != nil {
		return ctrl.Result{}, err
	}
	if warned == "" {
		// Nowhere to tell it yet: whoever sets a mail server or a channel
		// while it lasts hears of it.
		return ctrl.Result{RequeueAfter: 10 * time.Minute}, nil
	}
	return ctrl.Result{}, mark(ctx, r, &t, warned)
}

// lasts tells whether what the operator opened t for is still on: the app is
// still down since then, or the cell still degraded.
func (r *WarningReconciler) lasts(ctx context.Context, t *cellv1.Task, st health.Status) (bool, error) {
	if t.Spec.App == "" {
		return st.State == health.StateDegraded && ofIncident(t, st.Since), nil
	}
	var a cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: t.Spec.App}, &a); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	c := apimeta.FindStatusCondition(a.Status.Conditions, condReady)
	return c != nil && c.Status == metav1.ConditionFalse && ofOutage(t, c), nil
}

// stillOpen is how long after a warning opened its task the warning may
// stay open, with nothing left for a person, before IT hears of it anyway:
// an agent that took it for harmless may be wrong.
const stillOpen = 24 * time.Hour

// finding mails IT of a warning's task (E-460), or of a problem someone who
// works here told of (E-892), once something needs a person: the agent's work left a question, a decision or an app that went
// down meanwhile, it failed, no agent ended its work within the hour, or
// the warning is still open a day later. What the agent solved mails nobody.
func (r *WarningReconciler) finding(ctx context.Context, t *cellv1.Task, now time.Time) (ctrl.Result, error) {
	again := ctrl.Result{RequeueAfter: time.Minute}
	age := now.Sub(t.CreationTimestamp.Time)
	var changes cellv1.ChangeRequestList
	if err := r.List(ctx, &changes); err != nil {
		return ctrl.Result{}, err
	}
	mine := slices.DeleteFunc(changes.Items, func(cr cellv1.ChangeRequest) bool { return cr.Spec.Task != t.Name })
	// A change that failed mails IT itself (E-109): that is the one mail.
	for i := range mine {
		if mine[i].Annotations[WarnedAnnotation] != "" {
			return ctrl.Result{}, mark(ctx, r, t, "with change "+mine[i].Name)
		}
	}
	needs, down := needsPerson(t, mine), false
	patient, err := r.patience(ctx, t.Annotations[cellv1.AnnotationFinding], now)
	if err != nil {
		return ctrl.Result{}, err
	}
	switch phase := t.Status.Phase; {
	case needs != "":
	case phase == cellv1.RunFailed && t.Status.Stopped == nil:
		needs = "An agent looked into it and could not solve it, so it needs you."
	case phase != cellv1.RunSucceeded && phase != cellv1.RunFailed:
		if t.Spec.App != "" {
			var a cellv1.App
			if err := r.Get(ctx, client.ObjectKey{Name: t.Spec.App}, &a); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
			down = apimeta.IsStatusConditionFalse(a.Status.Conditions, condReady)
		}
		switch {
		case down:
			looks, err := looksInto(ctx, r.Reader, "An agent", now)
			if err != nil {
				return ctrl.Result{}, err
			}
			needs = "By now the app does not answer any more. " + looks
		case age > patient:
			needs = "No agent has solved it so far, so please have a look yourself."
		default:
			return again, nil
		}
	case t.Annotations[cellv1.AnnotationReported] != "":
		// No check of the cell shows whether it is over: who told of it hears
		// the answer and says so when it is not (E-892).
		return ctrl.Result{}, mark(ctx, r, t, solved)
	default:
		if over, err := r.over(ctx, t, now); err != nil {
			return ctrl.Result{}, err
		} else if over {
			return ctrl.Result{}, mark(ctx, r, t, solved)
		}
		if age < stillOpen {
			// News of a change may wake the task again meanwhile.
			return again, nil
		}
		needs = "An agent found nothing for you to do, but it is still there a day later. Please have a look whether you see it the same way."
	}
	cfg, err := cell.LoadConfig(ctx, r.Reader)
	if err != nil {
		return ctrl.Result{}, err
	}
	cause, _, _ := strings.Cut(strings.TrimPrefix(t.Spec.Input, "Cause: "), "\n")
	what, _, _ := strings.Cut(cause, ", found ")
	if rest, ok := strings.CutPrefix(what, t.Spec.App); ok && t.Spec.App != "" {
		what = called(ctx, r, t.Spec.App) + rest
	}
	id := t.Annotations[cellv1.AnnotationFinding]
	_, detail, _ := strings.Cut(t.Spec.Input, "\n\n")
	detail, _, _ = strings.Cut(detail, "\n")
	says := ""
	if a := t.Status.Answer; a != nil && a.Summary != "" && t.Status.Phase != cellv1.RunWaitingForInput {
		says = "What the agent found: " + oneLine(a.Summary, 400)
	}
	means := health.Matters(id)
	if why, raw, ok := strings.Cut(detail, cell.CauseDetails); ok {
		// The cause in plain words is what the reader acts on (E-907).
		_, plain, _ := strings.Cut(why, ": ")
		means, detail = strings.TrimSpace(cmp.Or(plain, why)+" "+means), raw
	}
	if down {
		means = ""
	}
	if t.Status.Phase == cellv1.RunFailed {
		// How the agent's work broke off is no finding.
		says, detail = "", strings.TrimSpace(detail+" "+strings.TrimPrefix(says, "What the agent found: "))
	}
	body := cell.Letter{Say: []string{strings.TrimSuffix(what, ".") + ".", means, needs, says},
		See: "See what the agent did and answer it there", Link: fmt.Sprintf("https://%s/agents/%s", cfg.Host("console"), t.Name),
		Raw: strings.TrimSpace(detail + foundOn(cause)), Domain: cfg.Domain}.Text()
	// Data at risk is an emergency: it reaches every admin at any hour (E-568).
	to, waits := r.Recipients, true
	if health.DataAtRisk(id) && r.Everyone != nil {
		to, waits = r.Everyone, false
	}
	warned, err := deliver(ctx, r.Client, r.Send, to, what, body, now, waits)
	if err == nil {
		warned, err = r.quietMark(ctx, warned)
	}
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("warning of task %s: %w", t.Name, err)
	}
	if warned == "" {
		// Nowhere to tell it yet, the console shows it: whoever sets a mail
		// server or a channel while it lasts hears of it.
		if age <= stillOpen {
			return again, nil
		}
		if t.Annotations[cellv1.AnnotationReported] != "" {
			return ctrl.Result{}, nil // no check shows whether it lasts
		}
		if over, err := r.over(ctx, t, now); err != nil {
			return ctrl.Result{}, err
		} else if over {
			return ctrl.Result{}, mark(ctx, r, t, solved)
		}
		return ctrl.Result{RequeueAfter: 10 * time.Minute}, nil
	}
	return ctrl.Result{}, mark(ctx, r, t, warned)
}

// over tells whether the warning t was opened for is no finding any more.
func (r *WarningReconciler) over(ctx context.Context, t *cellv1.Task, now time.Time) (bool, error) {
	st, err := health.Load(ctx, r.Reader, now)
	return err == nil && !st.Stale() && !slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Task == t.Name }), err
}

// looksInto says who looks into what is wrong: the agents, the assistant that
// comes by for them (E-893), or nobody.
func looksInto(ctx context.Context, c client.Reader, who string, now time.Time) (string, error) {
	thinks, duty, err := cell.WhoThinks(ctx, c)
	switch {
	case err != nil:
		return "", err
	case thinks:
		return who + " is already looking into it and repairs what it can undo. If it needs your yes, it asks you there.", nil
	case duty != nil && !duty.Missing(now):
		return fmt.Sprintf("The AI assistant of %s looks into it on its next visit and repairs what it can undo. If this cannot wait, tell it now: \"Look after our IT.\"", duty.Name), nil
	}
	return "Nobody looks into it by themselves, because the cell has no AI. The page shows what is known and what you can do.", nil
}

// patience is how long a warning waits for an agent before a person hears of
// it. Where the agents' work is done by an assistant that comes by (E-893),
// it waits for the next visit, unless data is at risk.
func (r *WarningReconciler) patience(ctx context.Context, id string, now time.Time) (time.Duration, error) {
	d, err := cell.OnDuty(ctx, r.Reader)
	if err != nil || d == nil || health.DataAtRisk(id) || d.Missing(now) {
		return warnFor, err
	}
	return min(d.Rhythm(), 24*time.Hour) + warnFor, nil
}

// solved is the mark of a warning's task whose warning ended with nothing
// left for a person.
const solved = "nobody: solved without you"

// needsPerson says what of task t and its changes waits for a person, ""
// for nothing.
func needsPerson(t *cellv1.Task, changes []cellv1.ChangeRequest) string {
	switch {
	case t.Status.Phase == cellv1.RunWaitingForInput:
		return "An agent is working on it and has a question for you: " + oneLine(t.Status.Result, 400)
	case t.Status.Proposed() != nil && t.Status.Phase != cellv1.RunRunning:
		return "An agent knows what helps: a setting it may not change without you. It waits for your yes."
	}
	for _, x := range t.Status.Rights {
		if x.State == cellv1.RightOpen {
			return "An agent could go on if you allow it this: " + strings.TrimSuffix(oneLine(x.What, 120), ".") + ". Say yes or no there."
		}
	}
	for _, d := range t.Status.Todos {
		if d.State == cellv1.TodoOpen {
			return "There is one thing only a person can do: " + strings.TrimSuffix(oneLine(d.Title, 120), ".") + " (" + oneLine(d.Who, 120) + "). The agent wrote down how."
		}
	}
	for _, cr := range changes {
		if cr.Status.Phase == cellv1.RunWaitingForApproval {
			return "An agent knows what helps: a change to " + cr.Spec.App + " that waits for your yes."
		}
	}
	return ""
}

// oneLine is text an agent wrote as one line of at most n characters, so it
// reads as a note and not as a mail of its own. A mail shows no bold: its marks go.
func oneLine(text string, n int) string {
	r := []rune(strings.Join(strings.Fields(strings.ReplaceAll(text, "**", "")), " "))
	if len(r) > n {
		return string(r[:n]) + "..."
	}
	return string(r)
}

// onPlanned tells whether a pod of app runs, or ran, on a machine whose
// planned work holds a failure in st.
func onPlanned(ctx context.Context, rd client.Reader, app string, st health.Status) (bool, error) {
	machines := map[string]bool{}
	for _, f := range st.Findings {
		if f.Planned != "" {
			machines[f.Planned] = true
		}
	}
	var pods corev1.PodList
	if err := rd.List(ctx, &pods, client.InNamespace("app-"+app)); err != nil {
		return false, err
	}
	return slices.ContainsFunc(pods.Items, func(p corev1.Pod) bool { return machines[p.Spec.NodeName] }), nil
}

// changeWarnings warns of what went wrong with a change a task proposed:
// its failed end and each check that failed or stayed inconclusive, each
// once and only within the hour of the failure. It is the one mail for
// them: the diagnose tasks a fallback opens for the change carry its mark
// and mail nobody. While the task follows the change, the mail goes out
// once the task heard the news (status.told), so it waits while the task's
// agent is at work; after a fallback, or while the agent itself has to wait
// (E-1055), at once. A failed mail is tried again.
type changeWarnings struct{ *WarningReconciler }

func (w changeWarnings) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var cr cellv1.ChangeRequest
	if err := w.Get(ctx, req.NamespacedName, &cr); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if cr.Labels[cellv1.LabelDeploy] != "" {
		// A deploy's change: its person hears it there (E-197).
		return ctrl.Result{}, nil
	}
	who, heard := "The Ops agent", true
	switch cr.Status.FollowedBy {
	case followTask:
		who, heard = "The agent that proposed the change", cr.Status.Told == cell.NewsID(news(&cr))
	case followDiagnose:
	default:
		return ctrl.Result{}, nil
	}
	now := w.now()
	recent := func(at *metav1.Time) bool { return at != nil && now.Sub(at.Time) <= warnFor }
	seen := strings.Split(cr.Annotations[WarnedAnnotation], ",")
	title := called(ctx, w, cr.Spec.App)
	keys, say, raw := seen, []string(nil), []string(nil)
	add := func(key, says, cause string) {
		if !slices.Contains(seen, key) {
			keys, say, raw = append(keys, key), append(say, says), append(raw, cause)
		}
	}
	if p := cr.Status.Phase; (p == cellv1.RunFailed || p == cellv1.RunRolledBack) && recent(cr.Status.FinishedAt) {
		says := "A change to " + title + " did not work out."
		if p == cellv1.RunRolledBack {
			says = "A change to " + title + " did not work out, so the cell put the app back as it was before."
		}
		add(warnEnd, says, fmt.Sprintf("change %s ended %s (%s)", cr.Name, p, cr.Status.Message))
	}
	for i, res := range cr.Status.Checks {
		at := res.At
		if at == nil {
			at = cr.Status.FinishedAt
		}
		if (res.State == checkFailed || res.State == checkInconclusive) && i < len(cr.Spec.Checks) && recent(at) {
			says := "Expected was: " + describe(cr.Spec.Checks[i]) + ". That did not hold."
			if res.State == checkInconclusive {
				says = "Expected was: " + describe(cr.Spec.Checks[i]) + ". The cell could not find out whether that holds."
			}
			add(warnCheck(i), says, fmt.Sprintf("check %s of change %s %s: %s", describe(cr.Spec.Checks[i]), cr.Name, strings.ToLower(res.State), res.Message))
		}
	}
	if len(say) == 0 {
		return ctrl.Result{}, nil
	}
	looks := ""
	if !heard {
		var t cellv1.Task
		if err := w.Get(ctx, client.ObjectKey{Name: cr.Spec.Task}, &t); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		if t.Status.Phase != cellv1.RunPending || t.Status.Waits == nil {
			return ctrl.Result{RequeueAfter: time.Minute}, nil
		}
		looks = who + " cannot look into it yet: it waits for " + cell.WaitsFor[t.Status.Waits.Reason] + ". It goes on by itself; the page shows what is known and what you can do."
	}
	if keys[len(seen)] != warnEnd {
		say = append([]string{"The cell watched " + title + " after its last change, and not all is well."}, say...)
	}
	warned, err := w.mail(ctx, cr.Spec.App, incident{say: strings.Join(say, " "), raw: strings.Join(raw, "\n"), looks: looks}, who, now)
	if err != nil || warned == "" {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, mark(ctx, w, &cr, strings.Trim(strings.Join(keys, ","), ","))
}

// The keys of a change's mark: its failed end and each check.
const warnEnd = "end"

func warnCheck(i int) string { return fmt.Sprintf("check-%d", i) }

// warnsItself is whether cr warns IT of its failures itself (E-109): a
// change a task proposed, once it ended with a follow-up. One that ended
// before the operator followed changes has none; its diagnose tasks warn.
func warnsItself(cr *cellv1.ChangeRequest) bool {
	return cr.Spec.Task != "" && cr.Status.FollowedBy != ""
}

// warnedFor is the mark of a diagnose task opened for a failure of cr when
// the change warns of it itself, so the task mails nobody; "" otherwise.
func warnedFor(cr *cellv1.ChangeRequest) string {
	if warnsItself(cr) {
		return "with change " + cr.Name
	}
	return ""
}

// incident is what a warning is about: what a person reads of it, what a
// technician does, and who looks into it where looksInto does not know.
type incident struct{ say, raw, looks string }

// called is app by the name people know, its title; its own name when it
// has none or cannot be read: a warning goes out either way.
func called(ctx context.Context, rd client.Reader, app string) string {
	var a cellv1.App
	if app == "" || rd.Get(ctx, client.ObjectKey{Name: app}, &a) != nil {
		return app
	}
	return cmp.Or(a.Spec.Title, app)
}

var since = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z\b`)

// stamped writes the times in text as people read them (cell.Stamp).
func stamped(text string) string {
	return since.ReplaceAllStringFunc(text, func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return s
		}
		return t.Format(cell.Stamp)
	})
}

// trouble is the incident behind the cause of a diagnose task. The cause is
// written for the agent and names the task, so it stays as it is and goes
// to the technicians.
func trouble(app, cause string) incident {
	out := incident{raw: stamped(cause)}
	from := ""
	if at := since.FindString(cause); at != "" {
		from = " since " + stamped(at)
	}
	switch {
	case app == "":
		out.say = "Something in your cell has not been working" + from + ". Apps may be slow or may not open."
	case strings.HasPrefix(cause, "health checks fail"):
		out.say = app + " has not been answering properly" + from + ". People may not be able to use it."
	case strings.HasPrefix(cause, "restore "):
		out.say = "Bringing back an earlier state of " + app + " did not work, so the app is stopped to protect its data. The backup is still there."
	case strings.HasPrefix(cause, "change ") && strings.Contains(cause, string(cellv1.RunRolledBack)):
		out.say = "A change to " + app + " did not work out, so the cell put the app back as it was before."
	case strings.HasPrefix(cause, "change "):
		out.say = "The last change to " + app + " did not turn out well."
	case strings.HasPrefix(cause, "the app spent "):
		out.say = app + " uses far more AI than usual, or is close to what it may use in a day. At the limit its AI features pause until tomorrow."
	default:
		out.say = app + " has a problem."
	}
	return out
}

// foundOn is when a warning's cause was found, for the technicians.
func foundOn(cause string) string {
	if _, at, ok := strings.Cut(cause, ", found "); ok {
		return " (found " + stamped(at) + ")"
	}
	return ""
}

// mail warns the admins of what is wrong with app, or with the cell without
// one, and says who looks into it. It returns what the mark records: when
// it went out, or that nobody has an address; "" when the cell has no mail
// server.
func (r *WarningReconciler) mail(ctx context.Context, app string, in incident, who string, now time.Time) (string, error) {
	cfg, err := cell.LoadConfig(ctx, r.Reader)
	if err != nil {
		return "", err
	}
	to, waits := r.Recipients, true
	subject := called(ctx, r, app) + " has a problem"
	looks := in.looks
	if looks == "" {
		if looks, err = looksInto(ctx, r.Reader, who, now); err != nil {
			return "", err
		}
	}
	l := cell.Letter{Say: []string{in.say, looks},
		See: "See how it is going", Link: fmt.Sprintf("https://%s/apps/%s", cfg.Host("console"), app), Raw: in.raw, Domain: cfg.Domain}
	if app == "" {
		app = "the cell"
		if r.Everyone != nil {
			to, waits = r.Everyone, false
		}
		subject, l.Link = "Your cell has a problem", "https://"+cfg.Host("console")+"/"
	}
	body := l.Text()
	// Sent before it is marked: a mark that fails sends it again, a mail
	// that fails is tried again.
	warned, err := deliver(ctx, r.Client, r.Send, to, subject, body, now, waits)
	if err != nil {
		return "", fmt.Errorf("warning about %s: %w", app, err)
	}
	return r.quietMark(ctx, warned)
}

// nobody is the mark of a warning that reached nobody.
const nobody = "nobody: no admin has a mail address"

// notYet is the mark of a warning no way took when it was due: the cell keeps
// it and tries again.
const notYet = "nobody at first: no way took it, and it goes out once one does"

// quietMark tells a warning that reached nobody because of the quiet hours
// from one that reached nobody at all.
func (r *WarningReconciler) quietMark(ctx context.Context, warned string) (string, error) {
	if warned != nobody || r.Everyone == nil {
		return warned, nil
	}
	all, err := r.Everyone(ctx)
	if err != nil || len(all) == 0 {
		return warned, err
	}
	return health.Asleep, nil
}

// tell warns the admins: by mail when the cell has a mail server and an
// admin an address, and on each of the cell's channels (E-267). It returns
// what the mark records: when it went out, or that it reached nobody; ""
// when the cell has neither a mail server nor a channel. A way that failed
// gets it later (notify.Later), so what is marked is never told twice.
func tell(ctx context.Context, c client.Client, send sendFunc, recipients func(context.Context) ([]string, error),
	subject, body string, now time.Time) (string, error) {
	return deliver(ctx, c, send, recipients, subject, body, now, false)
}

// deliver is tell. A warning that waits (E-568) goes to the channels only
// while some admin is awake: the channels are the cell's, not a person's,
// so at night nothing that can wait rings them; the console holds it.
func deliver(ctx context.Context, c client.Client, send sendFunc, recipients func(context.Context) ([]string, error),
	subject, body string, now time.Time, waits bool) (string, error) {
	m := notify.Message{Subject: subject, Body: body, Waits: waits}
	m.To, m.Unknown = recipients(ctx)
	told, err := notify.Tell(ctx, c, notify.Sender(send), m, now)
	if err != nil || told.Nowhere {
		return "", err
	}
	if told.Missed != nil {
		logf.FromContext(ctx).Error(told.Missed, "a warning goes to some of the cell's ways later", "subject", subject)
	}
	switch {
	case told.Admins+told.Channels > 0:
		return now.UTC().Format(time.RFC3339), nil
	case told.Missed != nil:
		return notYet, nil
	}
	return nobody, nil
}

// Later brings what a mail server or a channel missed to it once it takes
// messages again (E-1054), and asks who the admins are once an hour, so the
// cell knows whom to warn while the identity is away (notify.Admins).
type Later struct {
	Client client.Client
	// Recipients and Everyone are as in WarningReconciler.
	Recipients, Everyone func(context.Context) ([]string, error)
	// Send is cell.Mail.Send; tests replace it.
	Send  sendFunc
	asked time.Time
}

func (l *Later) Start(ctx context.Context) error {
	return again(ctx, time.Minute, "telling what did not get through", func(ctx context.Context) error { return l.Pass(ctx, time.Now()) })
}

// Pass makes one look at now.
func (l *Later) Pass(ctx context.Context, now time.Time) error {
	var err error
	if now.Sub(l.asked) >= time.Hour {
		if _, err = l.Everyone(ctx); err == nil {
			l.asked = now
		}
	}
	return errors.Join(err, notify.Later(ctx, l.Client, notify.Sender(l.Send), l.Recipients, l.Everyone, now))
}

type sendFunc func(ctx context.Context, m cell.Mail, to []string, subject, body string) error

// sender is send, or cell.Mail.Send when nil.
func sender(send sendFunc) sendFunc {
	if send != nil {
		return send
	}
	return func(ctx context.Context, m cell.Mail, to []string, subject, body string) error {
		return m.Send(ctx, to, subject, body)
	}
}

// mark records on obj what IT was warned of.
func mark(ctx context.Context, c client.Client, obj client.Object, warned string) error {
	return annotate(ctx, c, obj, WarnedAnnotation, warned)
}

func annotate(ctx context.Context, c client.Client, obj client.Object, key, value string) error {
	return annotateAll(ctx, c, obj, map[string]string{key: value})
}

func annotateAll(ctx context.Context, c client.Client, obj client.Object, annotations map[string]string) error {
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": annotations}})
	if err != nil {
		return err
	}
	return c.Patch(ctx, obj, client.RawPatch(types.MergePatchType, patch))
}
