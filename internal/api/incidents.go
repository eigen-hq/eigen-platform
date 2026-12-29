package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Incidents (E-1038): what broke in the cell or put its data at risk, each
// once in the record, open while it lasts. Elsewhere it is gone soon after it
// is over: the checks know what is wrong now, an app whether it runs now, and
// the sensor's alerts stay 90 days.

// incidentKey begins an incident's key; what it is about and when it began follow.
const incidentKey = "incident/"

// What the platform noticed, as the record calls it.
const (
	noticeOutage  = "noticeOutage"  // nobody could use an app or a part of the cell
	noticeAttack  = "noticeAttack"  // an app did, or brought, what an attacker does
	noticeProblem = "noticeProblem" // it ran, but something was at risk
)

// incident is something that is wrong now, or an alert that is over.
type incident struct {
	store.Action
	// counts: it goes on record. One that does not only keeps open what is on
	// record already: an app that is being repaired does not run again yet.
	counts bool
}

// recordIncidents writes what is wrong into the record, and ends there what
// is over. done are the keys this start of the API need not write again.
func (s *Server) recordIncidents(ctx context.Context, done map[string]bool) error {
	now := s.now().UTC()
	here, err := s.incidents(ctx, now)
	if err != nil {
		return err
	}
	open, err := s.Actions.Actions(ctx, store.ActionFilter{KeyPrefix: incidentKey, EndedAfter: now, Limit: 1000})
	if err != nil {
		return err
	}
	back := slices.Clone(open)
	if err := s.runAgain(ctx, back); err != nil {
		return err
	}
	for i, was := range open {
		about := aboutOf(was.Key)
		is, lasts := here[about]
		delete(here, about)
		switch {
		case was.EndedAt != nil || lasts && !is.counts:
			continue
		case !lasts:
			is.Action, is.EndedAt, is.Outcome = was, cmp.Or(back[i].EndedAt, &now), store.Succeeded
		}
		is.Key, is.StartedAt, is.Task = was.Key, was.StartedAt, cmp.Or(is.Task, was.Task)
		if is.EndedAt == nil && is.Action.Action == was.Action && is.Task == was.Task && is.Detail == was.Detail {
			continue
		}
		if _, err := s.Actions.RecordAction(ctx, is.Action); err != nil {
			return err
		}
	}
	for about, is := range here {
		if !is.counts || done[is.Key] {
			continue
		}
		added, err := s.Actions.RecordAction(ctx, is.Action)
		if err == nil && !added && is.EndedAt == nil {
			// It was over and is here again, such as an alert judged anew.
			is.Key, is.StartedAt = keyOf(about, now), now
			_, err = s.Actions.RecordAction(ctx, is.Action)
		}
		if err != nil {
			return err
		}
		done[is.Key] = is.EndedAt != nil
	}
	return nil
}

// runAgain ends the outages of the apps and of the entrance that run again by
// now. The record follows up to half a minute later, and until then nobody
// should read that an app is down which the page beside it shows running
// (E-1332).
func (s *Server) runAgain(ctx context.Context, list []store.Action) error {
	for i := range list {
		a := &list[i]
		about := aboutOf(a.Key)
		name, ok := strings.CutPrefix(about, "app/")
		if !ok && about != entrance || a.EndedAt != nil || a.Action != noticeOutage {
			continue
		}
		if about == entrance {
			open, since, err := s.entranceOpen(ctx)
			if err != nil {
				return err
			}
			if open && since.After(a.StartedAt) {
				a.EndedAt = &since
			}
			continue
		}
		var app cellv1.App
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &app); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		if ready := apimeta.FindStatusCondition(app.Status.Conditions, "Ready"); ready != nil && ready.Status == metav1.ConditionTrue && ready.LastTransitionTime.After(a.StartedAt) {
			a.EndedAt = new(ready.LastTransitionTime.UTC())
		}
	}
	return nil
}

// entrance is what an incident of the cell's one way in is about: while it is
// away nobody opens anything, however well the apps run (E-1258).
const entrance = "entrance"

// ingressName is its Deployment, named like its Service.
var ingressName, _, _ = strings.Cut(cell.Ingress, ".")

// entranceOpen says whether the entrance takes people, and since when. One that
// is not there at all has never been set up.
func (s *Server) entranceOpen(ctx context.Context) (bool, time.Time, error) {
	var d appsv1.Deployment
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "kube-system", Name: ingressName}, &d); err != nil {
		return true, time.Time{}, client.IgnoreNotFound(err)
	}
	for _, c := range d.Status.Conditions {
		if c.Type == appsv1.DeploymentAvailable {
			return c.Status == corev1.ConditionTrue, c.LastTransitionTime.UTC(), nil
		}
	}
	return true, time.Time{}, nil
}

func keyOf(about string, since time.Time) string {
	return fmt.Sprintf("%s%s@%d", incidentKey, about, since.Unix())
}

func aboutOf(key string) string {
	return key[len(incidentKey):strings.LastIndexByte(key, '@')]
}

// incidents are what is wrong now, by what each is about, and the alerts that
// are over.
func (s *Server) incidents(ctx context.Context, now time.Time) (map[string]incident, error) {
	var apps cellv1.AppList
	var alerts cellv1.AlertList
	if err := errors.Join(s.Kube.List(ctx, &apps), s.Kube.List(ctx, &alerts)); err != nil {
		return nil, err
	}
	st, err := health.Load(ctx, s.Kube, now)
	if err != nil {
		return nil, err
	}
	out := map[string]incident{}
	note := func(about string, since time.Time, counts bool, a store.Action) {
		a.Key, a.StartedAt, a.ActorKind, a.Actor = keyOf(about, since), since.UTC(), store.ByOperator, operator
		out[about] = incident{Action: a, counts: counts}
	}
	planned := slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Planned != "" })
	byName := map[string]*cellv1.App{}
	for i := range apps.Items {
		a := &apps.Items[i]
		byName[a.Name] = a
		// Nobody misses what never ran, and a copy is a try.
		ready := apimeta.FindStatusCondition(a.Status.Conditions, "Ready")
		if a.Spec.Owner != "" || a.Spec.CopyOf != nil || a.Status.Version == "" || !a.DeletionTimestamp.IsZero() ||
			a.Status.Phase == cellv1.PhasePaused || ready == nil || ready.Status == metav1.ConditionTrue {
			continue
		}
		why, _ := cell.PlainCause(ready.Message)
		note("app/"+a.Name, ready.LastTransitionTime.Time, isDown(a) || !planned && silent(a, ready, now), store.Action{Action: noticeOutage, Targets: []string{"app/" + a.Name},
			Detail: fmt.Sprintf("%s is down: %s.", titleOf(a), strings.TrimSuffix(why, "."))})
	}
	isOpen, since, err := s.entranceOpen(ctx)
	if err != nil {
		return nil, err
	}
	if !isOpen {
		note(entrance, since, !planned && now.Sub(since) >= restartTakes, store.Action{Action: noticeOutage, Targets: []string{"part/" + entrance},
			Detail: "Nothing in the cell opens: its entrance does not run."})
	}
	for _, f := range st.Findings {
		if f.Since.IsZero() || f.Gone && f.ID == "workloads/kube-system/"+ingressName {
			continue // a new cell nobody has checked yet, and the entrance, which stands above
		}
		r, a := f.Result, store.Action{Action: noticeProblem, Targets: []string{"cell"}, Task: f.Task}
		switch {
		case r.Layer == health.App:
			a.Targets = []string{"app/" + r.Component}
			if app := byName[r.Component]; app != nil {
				r.Component = titleOf(app)
			}
			if strings.HasPrefix(r.ID, "malware/") {
				a.Action = noticeAttack
			}
		case r.Layer == health.Machine && r.Component != "":
			a.Targets = []string{"node/" + r.Component}
		case strings.Count(r.ID, "/") == 2 && strings.HasPrefix(r.ID, "workloads/"):
			a.Targets = []string{"part/" + r.ID[strings.LastIndexByte(r.ID, '/')+1:]}
		}
		a.Detail = health.Headline(r) + "."
		// What the platform took up: a failure that lasted, or a warning it
		// gave to an agent or told people of. While nothing of it runs that is
		// an outage of its own, no longer than that lasts: what was wrong before
		// goes on beside it.
		counts := r.Planned == "" && (f.Confirmed || f.Task != "" || f.Warned != "")
		note(f.ID, f.Since, counts && !f.Gone, a)
		if f.Gone {
			a.Action = noticeOutage
			note("gone/"+f.ID, f.GoneSince, counts, a)
		}
	}
	if len(alerts.Items) == 0 {
		return out, nil
	}
	allowed, err := cell.ReadAllowed(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	applied, err := s.appliedCuts(ctx)
	if err != nil {
		return nil, err
	}
	left, err := s.dataLeft(ctx, alerts.Items, byName)
	if err != nil {
		return nil, err
	}
	for i := range alerts.Items {
		al := &alerts.Items[i]
		v := viewAlert(al, byName[al.Spec.App], allowed, applied, left)
		became := alertBecame[v.State]
		if v.State == "cut" && !applied[v.Cut] {
			became = " The cell is disconnecting the app."
		}
		a := store.Action{Action: noticeAttack, Targets: []string{"app/" + v.App}, Task: v.Task, Detail: fmt.Sprintf("%s %s, as attackers do.", v.Title, v.Text.Short) + became}
		if !slices.Contains([]string{"sorting", "unsure", "cut", "left"}, v.State) {
			a.EndedAt, a.Outcome = &now, store.Succeeded
			if d := al.Status.Decided; d != nil {
				a.EndedAt = timeOf(&d.At)
			} else if v.State == "harmless" && v.SortedAt != nil {
				a.EndedAt = v.SortedAt
			}
		}
		note("alert/"+al.Name, cmp.Or(v.FirstAt, new(al.CreationTimestamp.UTC())).UTC(), true, a)
	}
	return out, nil
}

// restartTakes is how long an app may be away for a restart: that is no outage.
const restartTakes = 30 * time.Second

// silent says that nobody can use an app for longer than a restart takes,
// though the operator still waits for it to come back (E-1329): people miss it
// from now on, and Start says so. While something changes it, or only its
// certificate or the sign-in in front of it is on its way, it is as expected.
func silent(a *cellv1.App, ready *metav1.Condition, now time.Time) bool {
	return a.Status.Phase == cellv1.PhaseReady && ready.Reason == "Unhealthy" && now.Sub(ready.LastTransitionTime.Time) >= restartTakes
}

// alertBecame says what was done about an alert, by its state.
var alertBecame = map[string]string{
	"unsure":   " An agent could not tell whether this is an attack, so an admin decides.",
	"cut":      " The cell disconnected the app: it reaches nothing, and nobody reaches it.",
	"left":     " The app was removed; its data is still in the cell.",
	"harmless": " It belongs to the app's work.",
	"back":     " The cell disconnected the app, and an admin let it run again.",
	"allowed":  " An admin allowed the app to do this.",
	"removed":  " The app was removed.",
}

// evidenceIncident is an incident as an auditor reads it.
type evidenceIncident struct {
	// Kind: outage, attack (a sign of one) or warning (something was at risk).
	Kind string `json:"kind"`
	// Where is app/<name>, node/<name>, part/<name> of the platform or cell.
	Where string     `json:"where"`
	What  string     `json:"what" said:"mixed"`
	Began time.Time  `json:"began"`
	Ended *time.Time `json:"ended,omitempty"`
	// Task is the agent's work on it.
	Task string `json:"task,omitempty"`
	// about names it, as its key does.
	about string
}

var incidentKind = map[string]string{noticeOutage: "outage", noticeAttack: "attack", noticeProblem: "warning"}

// pastIncidents are those that lasted at some time from since to until, the
// oldest first.
func (s *Server) pastIncidents(ctx context.Context, since, until time.Time) ([]evidenceIncident, error) {
	var out []evidenceIncident
	f := store.ActionFilter{KeyPrefix: incidentKey, EndedAfter: since, Until: until, Limit: 1000}
	for {
		page, err := s.Actions.Actions(ctx, f)
		if err == nil {
			err = s.runAgain(ctx, page)
		}
		if err != nil {
			return nil, err
		}
		for _, a := range page {
			out = append(out, evidenceIncident{Kind: incidentKind[a.Action], Where: a.Targets[0], What: a.Detail, Began: a.StartedAt, Ended: a.EndedAt,
				Task: a.Task, about: aboutOf(a.Key)})
		}
		if len(page) < f.Limit {
			slices.Reverse(out)
			return out, nil
		}
		f.Before = page[len(page)-1].ID
	}
}

// lasted is how long i lasted within the period, until now for one that is not
// over.
func (e *evidencePack) lasted(i evidenceIncident) time.Duration {
	from, to := i.Began, e.Until
	if from.Before(e.Since) {
		from = e.Since
	}
	if i.Ended != nil && i.Ended.Before(to) {
		to = *i.Ended
	}
	return max(to.Sub(from), 0)
}

// incidentSection says what broke, for how long, and what is not over yet.
func (e *evidencePack) incidentSection() evidenceSection {
	kinds := map[string]int{}
	var down time.Duration
	var gaps []evidenceGap
	open := 0
	for _, i := range e.Incidents {
		kinds[i.Kind]++
		if i.Kind == "outage" && (strings.HasPrefix(i.Where, "app/") || i.about == entrance) {
			down += e.lasted(i)
		}
		if i.Ended != nil {
			continue
		}
		open++
		// The parts on backups and holes name theirs already.
		if kind, _, _ := strings.Cut(i.about, "/"); !slices.Contains([]string{"backup", "restore-test", "vulns"}, kind) {
			gaps = append(gaps, evidenceGap{"Not over yet: " + i.What, i.page()})
		}
	}
	says := "Nothing broke in the period, and nothing put data or people at risk."
	if n := len(e.Incidents); n > 0 {
		says = fmt.Sprintf("%s in the period, each with when it began, when it was over and what the platform did about it: %s, %s and %s.", count(n, "incident", "incidents"),
			count(kinds["outage"], "outage", "outages"), count(kinds["attack"], "sign of an attack", "signs of an attack"), count(kinds["warning"], "warning", "warnings"))
	}
	return section("incidents", "Incidents", "period", says,
		[]evidenceFact{{"incidents in all", len(e.Incidents)}, {"outages among them", kinds["outage"]}, {"minutes an app was down", int(down.Round(time.Minute).Minutes())},
			{"signs of an attack", kinds["attack"]}, {"warnings among them", kinds["warning"]}, {"not over yet", open}},
		gaps, "incidents.csv")
}

// page is where the console shows i.
func (i evidenceIncident) page() string {
	kind, name, _ := strings.Cut(i.Where, "/")
	switch {
	case i.Kind == "attack":
		return "/malware"
	case kind == "app":
		return "/apps/" + name
	case kind == "node":
		return "/machines"
	}
	return "/"
}

func (e *evidencePack) incidentsCSV() [][]string {
	rows := [][]string{{"began", "over", "minutes in the period", "kind", "where", "what happened", "task"}}
	for _, i := range e.Incidents {
		rows = append(rows, []string{stamp(&i.Began), stamp(i.Ended), fmt.Sprintf("%.0f", e.lasted(i).Minutes()), i.Kind, i.Where, i.What, i.Task})
	}
	return rows
}
