package api

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/sensor"
)

// The sensor for apps that run (E-515 to E-518): it posts what its rules
// saw, the operator acts on it, the agent sorts it, and an admin decides
// what it may do for good.

// labelAlertKey on an Alert names what it is about within its app: the
// rule and the program, hashed.
var labelAlertKey = cellv1.GroupVersion.Group + "/alert-key"

// maxAlerts is the most alerts one app keeps: the names of its programs are
// the app's to choose, and each new one would be work for the agent.
const maxAlerts = 50

// takeSensorHits records what the sensor saw apps do. The sensor's key,
// not a caller, says who asks.
func (s *Server) takeSensorHits(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Sensor}, &sec); client.IgnoreNotFound(err) != nil {
		return err
	}
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if want := sec.Data["key"]; len(want) == 0 || subtle.ConstantTimeCompare(want, []byte(key)) != 1 {
		return errorf(http.StatusUnauthorized, "not the sensor's key")
	}
	var hits []sensor.Hit
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&hits); err != nil || len(hits) > 500 {
		return errorf(http.StatusBadRequest, "hits do not read: %v", err)
	}
	// The sensor sends the whole batch again after an error, counting the
	// others twice: worth it only for a rule that cuts the app off.
	var lost error
	// Once for the batch: the API reads past any cache.
	allowed, allowedErr := cell.ReadAllowed(ctx, s.Kube)
	for _, h := range hits {
		if err := s.recordHit(ctx, h, allowed, allowedErr); err != nil {
			s.log().Error("sensor: a hit was not recorded", "rule", h.Rule, "pod", h.Pod, "error", err)
			if cellv1.Acts(h.Rule) {
				lost = err
			}
		}
	}
	if lost != nil {
		return lost
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// recordHit counts h on its app's alert, or makes a new one, unless
// allowed allows it (read with allowedErr).
func (s *Server) recordHit(ctx context.Context, h sensor.Hit, allowed cell.Allowed, allowedErr error) error {
	if !slices.Contains(sensor.Rules, h.Rule) {
		return nil
	}
	// The sensor reports from FanOutReport servers a minute; the cell's
	// own rule says from how many an app is cut off (E-541).
	if h.Rule == sensor.RuleFanOut {
		p, _, err := s.protection(ctx)
		if err != nil {
			return err
		}
		if p.FanOut == 0 || h.Count < p.FanOut {
			return nil
		}
		h.Count = 1
	}
	pod, err := s.hitPod(ctx, h)
	if err != nil || pod == nil {
		return err
	}
	name, ok := strings.CutPrefix(pod.Namespace, "app-")
	if !ok || cell.PlatformPod(pod.Labels) || h.Rule == "shell" && cell.ForPrograms(pod.Labels) || h.Rule == sensor.RuleReverseShell && h.Answers && visits(pod, h.Connection) {
		return nil
	}
	app, err := s.app(ctx, name)
	if err != nil {
		return client.IgnoreNotFound(err)
	}
	if allowedErr != nil || allowed.Allows(app, h.Rule) {
		return allowedErr
	}
	// One alert per program and file; for a rule that cuts the app off,
	// one per app: a reverse shell shows as a dup by one program and the
	// start of a shell by another.
	sum := fnv.New32a()
	if cellv1.Acts(h.Rule) {
		_, _ = fmt.Fprint(sum, h.Rule)
	} else {
		_, _ = fmt.Fprint(sum, h.Rule, "\x00", h.Program, "\x00", h.File)
	}
	key := fmt.Sprintf("%08x", sum.Sum32())
	var alerts cellv1.AlertList
	if err := s.Kube.List(ctx, &alerts, client.MatchingLabels{cellv1.LabelApp: app.Name}); err != nil {
		return err
	}
	var open, same, judged *cellv1.Alert
	kept := 0 // of this install of the app
	newer := func(have, a *cellv1.Alert) bool {
		return have == nil || have.CreationTimestamp.Before(&a.CreationTimestamp)
	}
	for i := range alerts.Items {
		a := &alerts.Items[i]
		if a.Spec.AppUID == string(app.UID) {
			kept++
		}
		if a.Labels[labelAlertKey] == key && a.Spec.AppUID == string(app.UID) && !s.closed(ctx, a, app) {
			switch {
			case a.Spec.Program == cut(h.Program, 1024) && a.Spec.Connection == cut(h.Connection, 256):
				if newer(same, a) {
					same = a
				}
			case a.Status.Verdict == cellv1.VerdictHarmless && a.Status.Decided == nil:
				if newer(judged, a) {
					judged = a
				}
			case newer(open, a):
				open = a
			}
		}
	}
	// What the agent found harmless covers what it looked at: another program
	// or another end of the connection is looked at anew (E-1500).
	if same != nil {
		open = same
	}
	if open == nil && kept >= maxAlerts {
		open = judged
	}
	at := metav1.NewTime(cmp.Or(h.At, s.now()).UTC())
	if open != nil {
		base := open.DeepCopy()
		open.Status.Count += int32(max(h.Count, 1))
		if open.Status.LastAt == nil || open.Status.LastAt.Before(&at) {
			open.Status.LastAt = &at
		}
		return s.Kube.Status().Patch(ctx, open, client.MergeFrom(base))
	}
	// A rule that cuts the app off is kept whatever came before.
	if kept >= maxAlerts && !cellv1.Acts(h.Rule) {
		s.log().Warn("sensor: too many alerts, this one is not kept", "app", app.Name, "rule", h.Rule)
		return nil
	}
	a := &cellv1.Alert{
		ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-%s-%s-%d", app.Name, h.Rule, key, at.Unix()),
			Labels: map[string]string{cellv1.LabelApp: app.Name, labelAlertKey: key}},
		Spec: cellv1.AlertSpec{App: app.Name, AppUID: string(app.UID), Rule: h.Rule, Program: cut(h.Program, 1024),
			Command: cut(h.Command, 1024), Parent: cut(h.Parent, 256), File: cut(h.File, 1024), Connection: cut(h.Connection, 256),
			Pod: pod.Name, Sandboxed: h.Sandboxed},
	}
	if err := s.Kube.Create(ctx, a); err != nil {
		return client.IgnoreAlreadyExists(err)
	}
	a.Status = cellv1.AlertStatus{Count: int32(max(h.Count, 1)), FirstAt: &at, LastAt: &at}
	if err := s.Kube.Status().Update(ctx, a); err != nil {
		return err
	}
	s.log().Warn("sensor alert", "alert", a.Name, "app", app.Name, "rule", h.Rule)
	return nil
}

// visits says whether a connection to addr is a visitor of pod: it ends at
// the pod's own address, on a port the app is set up to answer on. A
// connection the app opened ends somewhere else.
func visits(pod *corev1.Pod, addr string) bool {
	// Falco writes IPv6 without brackets.
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return false
	}
	ip, err := netip.ParseAddr(addr[:i])
	if err != nil {
		return false
	}
	// A check from inside the container asks the loopback.
	own := ip.Unmap().IsLoopback() || slices.ContainsFunc(pod.Status.PodIPs, func(p corev1.PodIP) bool { return p.IP == ip.Unmap().String() })
	return own && slices.ContainsFunc(pod.Spec.Containers, func(c corev1.Container) bool {
		return slices.ContainsFunc(c.Ports, func(p corev1.ContainerPort) bool { return fmt.Sprint(p.ContainerPort) == addr[i+1:] })
	})
}

// closed says whether a is over: the platform cut the app off for it, and
// an admin put the app back. What it sees again is a new alert, and cuts
// the app off again.
func (s *Server) closed(ctx context.Context, a *cellv1.Alert, app *cellv1.App) bool {
	if a.Status.Cut == "" || app.Annotations[cellv1.AnnotationCutOff] == a.Status.Cut {
		return false
	}
	cr, err := s.change(ctx, a.Status.Cut)
	return err != nil || cr.Status.AppliedAt != nil
}

// hitPod is the pod h was seen in: by its name, or by its container for
// one seen in the sandbox; nil when it is gone.
func (s *Server) hitPod(ctx context.Context, h sensor.Hit) (*corev1.Pod, error) {
	if h.Namespace != "" && !strings.HasPrefix(h.Namespace, "app-") {
		return nil, nil // the API reads pods in the apps' namespaces only
	}
	if h.Namespace != "" && h.Pod != "" {
		var p corev1.Pod
		err := s.Kube.Get(ctx, client.ObjectKey{Namespace: h.Namespace, Name: h.Pod}, &p)
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return &p, err
	}
	if h.Container == "" {
		return nil, nil
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	for _, a := range apps.Items {
		var pods corev1.PodList
		if err := s.Kube.List(ctx, &pods, client.InNamespace("app-"+a.Name)); err != nil {
			return nil, err
		}
		for i := range pods.Items {
			p := &pods.Items[i]
			for _, c := range slices.Concat(p.Status.ContainerStatuses, p.Status.InitContainerStatuses) {
				if strings.HasSuffix(c.ContainerID, "://"+h.Container) {
					return p, nil
				}
			}
		}
	}
	return nil, nil
}

// alertView is an alert as people and agents read it.
type alertView struct {
	Name  string `json:"name"`
	App   string `json:"app"`
	Title string `json:"title"`
	Rule  string `json:"rule"`
	// Text says what the rule saw and why it matters.
	Text       cell.SensorRule `json:"text"`
	Program    string          `json:"program"`
	Command    string          `json:"command,omitempty"`
	Parent     string          `json:"parent,omitempty"`
	File       string          `json:"file,omitempty"`
	Connection string          `json:"connection,omitempty" said:"platform"`
	Pod        string          `json:"pod,omitempty"`
	Sandboxed  bool            `json:"sandboxed"`
	Count      int32           `json:"count"`
	FirstAt    *time.Time      `json:"firstAt,omitempty"`
	LastAt     *time.Time      `json:"lastAt,omitempty"`
	// State is sorting (the agent looks), cut (the app is cut off for it),
	// unsure (an admin decides), harmless (sorted out), back (an admin put
	// the app back), allowed (the app may do it for good), left (the app was
	// removed and its data is still in the cell: an admin decides) or removed
	// (nothing of it is left, or an admin judged it before).
	State    string     `json:"state"`
	Verdict  string     `json:"verdict,omitempty"`
	Reason   string     `json:"reason,omitempty" said:"mixed"`
	SortedAt *time.Time `json:"sortedAt,omitempty"`
	Task     string     `json:"task,omitempty"`
	// Cut is the change that cut the app off for it.
	Cut    string     `json:"cut,omitempty"`
	ToldAt *time.Time `json:"toldAt,omitempty"`
	// DecidedBy is the admin who set the verdict.
	DecidedBy string `json:"decidedBy,omitempty"`
}

// appliedCuts are the isolate changes that took effect: an alert is back
// only once its cut did and the app no longer runs under it.
func (s *Server) appliedCuts(ctx context.Context) (map[string]bool, error) {
	var l cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &l); err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, cr := range l.Items {
		if cr.Spec.Action == "isolate" && cr.Status.AppliedAt != nil {
			m[cr.Name] = true
		}
	}
	return m, nil
}

// dataLeft are the apps of alerts that were removed and left their data in
// the cell: what someone who got in put there comes back with a reinstall.
func (s *Server) dataLeft(ctx context.Context, alerts []cellv1.Alert, apps map[string]*cellv1.App) (map[string]bool, error) {
	left := map[string]bool{}
	for i := range alerts {
		app := alerts[i].Spec.App
		if _, known := left[app]; known || apps[app] != nil {
			continue
		}
		var err error
		if left[app], err = s.leftBehind(ctx, app); err != nil {
			return nil, err
		}
	}
	return left, nil
}

// alertsAround is what the state of an alert follows from beside the alert
// itself: the apps by name, what each may do, the cuts that took effect and
// the removed apps that left their data.
type alertsAround struct {
	apps          map[string]*cellv1.App
	allowed       cell.Allowed
	applied, left map[string]bool
}

func (s *Server) aroundAlerts(ctx context.Context, alerts []cellv1.Alert, apps map[string]*cellv1.App) (alertsAround, error) {
	allowed, err := cell.ReadAllowed(ctx, s.Kube)
	if err != nil {
		return alertsAround{}, err
	}
	applied, err := s.appliedCuts(ctx)
	if err != nil {
		return alertsAround{}, err
	}
	left, err := s.dataLeft(ctx, alerts, apps)
	return alertsAround{apps: apps, allowed: allowed, applied: applied, left: left}, err
}

func (x alertsAround) view(a *cellv1.Alert) alertView {
	app := x.apps[a.Spec.App]
	v := alertView{Name: a.Name, App: a.Spec.App, Title: a.Spec.App, Rule: a.Spec.Rule, Text: cell.RuleText(a.Spec.Rule),
		Program: a.Spec.Program, Command: a.Spec.Command, Parent: a.Spec.Parent, File: a.Spec.File, Connection: a.Spec.Connection,
		Pod: a.Spec.Pod, Sandboxed: a.Spec.Sandboxed, Count: a.Status.Count, Verdict: a.Status.Verdict, Reason: a.Status.Reason,
		Task: a.Status.Task, Cut: a.Status.Cut,
		FirstAt: timeOf(a.Status.FirstAt), LastAt: timeOf(a.Status.LastAt), SortedAt: timeOf(a.Status.SortedAt), ToldAt: timeOf(a.Status.ToldAt)}
	if a.Status.Decided != nil {
		v.DecidedBy = a.Status.Decided.By
	}
	cutOff, gone := false, app == nil || string(app.UID) != a.Spec.AppUID
	if !gone {
		v.Title = cmp.Or(app.Spec.Title, app.Name)
		cutOff = a.Status.Cut != "" && app.Annotations[cellv1.AnnotationCutOff] == a.Status.Cut
		if x.allowed.Allows(app, a.Spec.Rule) {
			v.State = "allowed"
			return v
		}
	}
	switch {
	case gone && a.Status.Verdict == cellv1.VerdictHarmless:
		v.State = "harmless"
	case gone && app == nil && x.left[a.Spec.App] && a.Status.Decided == nil:
		v.State = "left"
	case gone:
		// One installed again has the sensor's eye on it anew.
		v.State = "removed"
	case cutOff:
		v.State = "cut"
	case a.Status.Cut != "" && x.applied[a.Status.Cut]:
		v.State = "back"
	case a.Status.Cut != "":
		v.State = "cut"
	case a.Status.Verdict == cellv1.VerdictHarmless:
		v.State = "harmless"
	case a.Status.Verdict == cellv1.VerdictUnsure:
		v.State = "unsure"
	default:
		v.State = "sorting"
	}
	return v
}

func timeOf(t *metav1.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// sensorView is the sensor and what it saw.
type sensorView struct {
	// Machines is how many machines the cell has, Watched on how many the
	// sensor runs.
	Machines int `json:"machines"`
	Watched  int `json:"watched"`
	// Alerts are the newest first.
	Alerts []alertView `json:"alerts"`
	// Allowed are the apps an admin let do something for good.
	Allowed []allowedView `json:"allowed"`
}

type allowedView struct {
	App   string   `json:"app"`
	Title string   `json:"title"`
	Rules []string `json:"rules"`
}

// listAlerts is the sensor's state and its alerts, of one app with ?app=.
func (s *Server) listAlerts(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var alerts cellv1.AlertList
	var opts []client.ListOption
	only := r.URL.Query().Get("app")
	if err := agentApp(ctx, &only); err != nil {
		return err
	}
	if only != "" {
		opts = append(opts, client.MatchingLabels{cellv1.LabelApp: only})
	}
	var apps cellv1.AppList
	var allowed cell.Allowed
	var applied map[string]bool
	var nodes corev1.NodeList
	var ds appsv1.DaemonSet
	if err := sideBySide(ctx,
		func(ctx context.Context) error { return s.Kube.List(ctx, &alerts, opts...) },
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) (err error) { allowed, err = cell.ReadAllowed(ctx, s.Kube); return },
		func(ctx context.Context) (err error) { applied, err = s.appliedCuts(ctx); return },
		func(ctx context.Context) error { return s.Kube.List(ctx, &nodes) },
		func(ctx context.Context) error {
			return client.IgnoreNotFound(s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Sensor}, &ds))
		},
	); err != nil {
		return err
	}
	byName := map[string]*cellv1.App{}
	out := sensorView{Alerts: []alertView{}, Allowed: []allowedView{}}
	for i := range apps.Items {
		a := &apps.Items[i]
		byName[a.Name] = a
		if rules := allowed.Rules(a); len(rules) > 0 && (only == "" || only == a.Name) {
			out.Allowed = append(out.Allowed, allowedView{App: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Rules: rules})
		}
	}
	left, err := s.dataLeft(ctx, alerts.Items, byName)
	if err != nil {
		return err
	}
	around := alertsAround{apps: byName, allowed: allowed, applied: applied, left: left}
	for i := range alerts.Items {
		out.Alerts = append(out.Alerts, around.view(&alerts.Items[i]))
	}
	slices.SortFunc(out.Alerts, func(a, b alertView) int { return cmpTime(b.LastAt, a.LastAt) })
	out.Machines = len(nodes.Items)
	out.Watched = int(ds.Status.NumberReady)
	writeJSON(w, http.StatusOK, out)
	return nil
}

func cmpTime(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	return a.Compare(*b)
}

// alertDetail is one alert with the app's others, for the agent that sorts
// it: what they were and how they were judged.
type alertDetail struct {
	Alert  alertView   `json:"alert"`
	Others []alertView `json:"others"`
}

func (s *Server) getAlert(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	a, err := s.alert(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	var app *cellv1.App
	if got, err := s.app(ctx, a.Spec.App); err == nil {
		app = got
	}
	if t := taskOf(ctx); t.Name != "" && !t.everyApp() && t.App != a.Spec.App {
		return errorf(http.StatusForbidden, "task %s is about app %s, not %s", t.Name, t.App, a.Spec.App)
	}
	around, err := s.aroundAlerts(ctx, []cellv1.Alert{*a}, map[string]*cellv1.App{a.Spec.App: app})
	if err != nil {
		return err
	}
	out := alertDetail{Alert: around.view(a), Others: []alertView{}}
	var others cellv1.AlertList
	if err := s.Kube.List(ctx, &others, client.MatchingLabels{cellv1.LabelApp: a.Spec.App}); err != nil {
		return err
	}
	for i := range others.Items {
		if others.Items[i].Name != a.Name {
			out.Others = append(out.Others, around.view(&others.Items[i]))
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) alert(ctx context.Context, name string) (*cellv1.Alert, error) {
	var a cellv1.Alert
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, s.noAlert(ctx, name)
		}
		return nil, err
	}
	return &a, nil
}

// noAlert says that no alert is called name, and to the agent of an alert's
// task which one is its own: it may have named the app instead (E-795).
func (s *Server) noAlert(ctx context.Context, name string) error {
	t := taskOf(ctx)
	if t.Kind == cellv1.TaskAlert {
		var all cellv1.AlertList
		if err := s.Kube.List(ctx, &all, client.MatchingLabels{cellv1.LabelApp: t.App}); err != nil {
			return err
		}
		for _, a := range all.Items {
			if a.Status.Task == t.Name {
				return &Error{Status: http.StatusNotFound, Code: "no-alert", Msg: fmt.Sprintf("No warning is called %q", name),
					Detail: fmt.Sprintf("The one this task sorts is called %q. It is still open.", a.Name),
					Next:   []Step{{Text: fmt.Sprintf("Make the same call with the name %s.", a.Name), Operation: "sortAlert"}}}
			}
		}
	}
	return &Error{Status: http.StatusNotFound, Code: "no-alert", Msg: "There is no warning with this name",
		Detail: "The name may be another one, or the warning is an old one that was cleared away.",
		Next:   []Step{{Text: "See the warnings there are.", Operation: "listAlerts"}}, Raw: fmt.Sprintf("%q", name)}
}

type sortRequest struct {
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
}

// sortAlert is the agent's verdict, in the task that sorts the alert and no
// other (E-517): malicious cuts the app off, unsure asks an admin, harmless
// keeps it with the reason. A verdict never puts an app back: what the app
// chose to call its programs may have steered it.
func (s *Server) sortAlert(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req sortRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if !slices.Contains([]string{cellv1.VerdictHarmless, cellv1.VerdictMalicious, cellv1.VerdictUnsure}, req.Verdict) || req.Reason == "" || len(req.Reason) > 2000 {
		return errorf(http.StatusBadRequest, "a verdict is harmless, malicious or unsure, with a reason of at most 2000 characters")
	}
	t := taskOf(ctx)
	var a *cellv1.Alert
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		got, err := s.alert(ctx, r.PathValue("name"))
		if err != nil {
			return err
		}
		if t.Name == "" || t.Name != got.Status.Task {
			return errorf(http.StatusForbidden, "only the agent of the alert's own task sorts it")
		}
		if got.Status.Decided != nil {
			return errorf(http.StatusConflict, "This was decided already | An admin said: %s. | Nothing to do here.", got.Status.Verdict)
		}
		got.Status.Verdict, got.Status.Reason, got.Status.SortedAt = req.Verdict, req.Reason, ptrTime(s.now())
		a = got
		return s.Kube.Status().Update(ctx, got)
	})
	if err != nil {
		return err
	}
	affects(ctx, "app/"+a.Spec.App)
	actionDetail(ctx, "sorted "+a.Name+": "+req.Verdict)
	app, _ := s.app(ctx, a.Spec.App)
	around, err := s.aroundAlerts(ctx, []cellv1.Alert{*a}, map[string]*cellv1.App{a.Spec.App: app})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, around.view(a))
	return nil
}

func ptrTime(t time.Time) *metav1.Time {
	m := metav1.NewTime(t)
	return &m
}

type sensorAllowRequest struct {
	Allowed []string `json:"allowed"`
}

// setSensorAllowed is what an admin lets the app do for good (E-518): the
// sensor learns it for that app only.
func (s *Server) setSensorAllowed(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req sensorAllowRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := byPerson(c); err != nil {
		return err
	}
	for _, rule := range req.Allowed {
		if !slices.Contains(sensor.Rules, rule) {
			return errorf(http.StatusBadRequest, "no rule %q: the rules are %s", rule, strings.Join(sensor.Rules, ", "))
		}
	}
	slices.Sort(req.Allowed)
	req.Allowed = slices.Compact(req.Allowed)
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	var value any // null takes the key away
	if len(req.Allowed) > 0 {
		raw, err := json.Marshal(cell.Allowance{UID: string(app.UID), Rules: req.Allowed})
		if err != nil {
			return err
		}
		value = string(raw)
	}
	if err := s.patchConfig(ctx, cell.Sensor, map[string]any{app.Name: value}); err != nil {
		return err
	}
	affects(ctx, "app/"+app.Name)
	actionDetail(ctx, "sensor allows: "+cmp.Or(strings.Join(req.Allowed, ", "), "nothing"))
	writeJSON(w, http.StatusOK, allowedView{App: app.Name, Title: cmp.Or(app.Spec.Title, app.Name), Rules: req.Allowed})
	return nil
}

type decideRequest struct {
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
}

// decideAlert is an admin's verdict on an alert (E-517): malicious cuts the
// app off now, harmless keeps the alert with the reason.
func (s *Server) decideAlert(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req decideRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := byPerson(c); err != nil {
		return err
	}
	if req.Verdict != cellv1.VerdictHarmless && req.Verdict != cellv1.VerdictMalicious {
		return errorf(http.StatusBadRequest, "an admin's verdict is harmless or malicious")
	}
	a, err := s.alert(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	app, err := s.app(ctx, a.Spec.App)
	var e *Error
	switch {
	case errors.As(err, &e) && e.Status == http.StatusNotFound:
		// Harmless also settles what an app that was removed did.
		if app = nil; req.Verdict == cellv1.VerdictMalicious {
			return errorf(http.StatusConflict, "%s was removed | Nothing of it runs any more, only its data is still here. | Delete that data under Machines and storage if nobody needs it.", a.Spec.App)
		}
	case err != nil:
		return err
	case string(app.UID) != a.Spec.AppUID && req.Verdict == cellv1.VerdictMalicious:
		return errorf(http.StatusConflict, "This warning is about an earlier installation | %s was installed again since. | Nothing to do here: the new one is watched as well.", app.Name)
	}
	why := cut(strings.TrimSpace(req.Reason), 900)
	reason := "An admin judged it harmless"
	cutName := a.Status.Cut
	if req.Verdict == cellv1.VerdictMalicious {
		reason = "An admin judged it malicious"
		if app.CutOff() {
			if a.Status.Cut == "" || app.Annotations[cellv1.AnnotationCutOff] != a.Status.Cut {
				return errorf(http.StatusConflict, "%s is disconnected already | Nobody opens it, and it reaches nothing. | Look at it on its page, then put it back or remove it.", app.Name)
			}
		} else if cutName, err = s.isolate(ctx, c, app, reason+": "+cmp.Or(why, cell.RuleText(a.Spec.Rule).Short)); err != nil {
			return err
		}
	}
	if why != "" {
		reason += ": " + why
	}
	now := ptrTime(s.now())
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		got, err := s.alert(ctx, a.Name)
		if err != nil {
			return err
		}
		got.Status.Verdict, got.Status.Reason, got.Status.SortedAt = req.Verdict, reason, now
		got.Status.Decided = &cellv1.AlertDecision{By: c.Username, ByID: c.ID, At: *now}
		if cutName != "" {
			// The admin knows: nobody gets a message about it.
			got.Status.Cut = cutName
			got.Status.ToldAt = cmp.Or(got.Status.ToldAt, now)
		}
		a = got
		return s.Kube.Status().Update(ctx, got)
	})
	if err != nil {
		return err
	}
	affects(ctx, "app/"+a.Spec.App)
	actionDetail(ctx, "decided "+a.Name+": "+req.Verdict)
	around, err := s.aroundAlerts(ctx, []cellv1.Alert{*a}, map[string]*cellv1.App{a.Spec.App: app})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, around.view(a))
	return nil
}

// isolate records a person's change that cuts app off from the network and
// decides it in a call of its own, as admission asks of every person's
// decision.
func (s *Server) isolate(ctx context.Context, c *Caller, app *cellv1.App, reason string) (string, error) {
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{GenerateName: app.Name + "-isolate-"}, Spec: cellv1.ChangeRequestSpec{
		App: app.Name, Action: "isolate", Reason: reason, Risk: "high",
		Requester: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}, Approval: cellv1.Approval{Required: true}}}
	if err := s.Kube.Create(ctx, cr); err != nil {
		return "", err
	}
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		got, err := s.change(ctx, cr.Name)
		if err != nil {
			return err
		}
		got.Spec.Approval.Decision, got.Spec.Approval.By, got.Spec.Approval.ByID, got.Spec.Approval.At = "Approved", c.Username, c.ID, &metav1.Time{Time: s.now()}
		got.Spec.Approval.AppUID = string(app.UID)
		return s.Kube.Update(ctx, got)
	})
	if err != nil {
		return "", err
	}
	affects(ctx, "change/"+cr.Name)
	return cr.Name, nil
}
