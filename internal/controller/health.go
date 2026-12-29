package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/dnszone"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// HealthChecker checks the platform and Kubernetes layers of the cell every
// minute and keeps what it found in the cell-health ConfigMap (E-212); the
// API, the console and cellctl read it there. An incident it hands to the
// ops agent. It talks to the machines' watchdogs through their Nodes.
type HealthChecker struct {
	client.Client
	// Reader reads uncached: the checks list what the cache does not hold.
	Reader client.Reader
	// Recipients are the admins' mail addresses.
	Recipients recipientsFunc
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
	// Metrics asks the metrics store for the memory warning (E-260); nil
	// leaves it out.
	Metrics health.Query
	// Record keeps what the images take that nothing uses in that store, for
	// the disk's forecast (cell.DiskGrowth); nil leaves it out.
	Record func(ctx context.Context, nodes []corev1.Node, pods []corev1.Pod) error
	// pinged is how the last call of the ping address went, as the next check
	// notes it.
	pinged string
}

// The annotations on a Node the checker and the machine's watchdog
// (deploy/node.sh) talk through (E-212).
const (
	// HealAnnotation asks the watchdog to heal its machine: pods on it do
	// not stop. Its value is "<deleted> <checked>" (unix seconds): when the
	// first of those pods was deleted, and the last check. The watchdog
	// heals each failure once, and only while the checks renew the mark.
	HealAnnotation = "cell.internal/heal"
	// WatchdogAnnotation is what the watchdog did on its own:
	// "<unix seconds> reboot <problem>", or "... stop <problem>" when it
	// stopped at its limits, "... full <problem>" when it did not reboot
	// because the disk is full (E-1053); "... address <IPv4> <IPv6 or none>" comes from
	// deploy/address.sh on a cell with a domain of its own (E-453). Its reports wait on the machine, and it sets
	// the next one once WatchdogMailedAnnotation equals this one.
	WatchdogAnnotation = "cell.internal/watchdog"
	// WatchdogMailedAnnotation is the watchdog's report IT was mailed.
	WatchdogMailedAnnotation = "cell.internal/watchdog-mailed"
)

// Start runs the checks until ctx ends; the manager runs it on the leader.
func (h *HealthChecker) Start(ctx context.Context) error {
	// A check that keeps failing shows as a stale status (health.Load).
	return again(ctx, time.Minute, "checking the cell", func(ctx context.Context) error { return h.Check(ctx, time.Now()) })
}

// Check runs the checks once and stores the status as of now.
func (h *HealthChecker) Check(ctx context.Context, now time.Time) error {
	began := time.Now()
	cfg, err := cell.LoadConfig(ctx, h.Reader)
	if err != nil {
		return err
	}
	var cm corev1.ConfigMap
	err = h.Reader.Get(ctx, system(health.ConfigMap), &cm)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	exists := err == nil
	var prev health.Status
	if raw := cm.Data[health.Key]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &prev); err != nil {
			// It starts afresh: its findings lose their start.
			ctrl.Log.Error(err, "reading the last health status")
		}
	}
	if h.Record != nil {
		var nodes corev1.NodeList
		var pods corev1.PodList
		err := errors.Join(h.Reader.List(ctx, &nodes), h.Reader.List(ctx, &pods))
		if err == nil {
			err = h.Record(ctx, nodes.Items, pods.Items)
		}
		if err != nil {
			// The disk's forecast counts all images then.
			ctrl.Log.Error(err, "recording the images nothing uses")
		}
	}
	rd := &timed{Reader: h.Reader}
	st := health.Track(prev, health.Run(ctx, rd, cfg, now, h.Metrics), now)
	// Checked is when they were through: on a machine short of memory they take
	// minutes, and that alone is no pause (E-1258).
	checks := time.Since(began)
	st.Checked = now.Add(checks)
	defer func() { rd.tell(ctx, checks, time.Since(began)) }()
	if err := h.store(ctx, &cm, exists, st); err != nil {
		return err
	}
	err = errors.Join(h.machines(ctx, st, now), h.labelMachines(ctx, cfg, now), h.spreadByUse(ctx), h.restartMachines(ctx, now), h.removeMachines(ctx, cfg), h.endCell(ctx, now), h.moveOff(ctx, cfg), h.moveCopied(ctx, cfg, now), h.makeWay(ctx, cfg), h.sweepEvicted(ctx, now))
	if st.State == health.StateDegraded {
		err = errors.Join(err, h.askAgent(ctx, st))
	}
	marked, warnErr := h.handOver(ctx, &st, now)
	missed, dutyErr := h.mailDuty(ctx, &st, now)
	refused, modelsErr := h.mailModels(ctx, &st, now)
	again, againErr := h.remind(ctx, &st, now)
	err = errors.Join(err, warnErr, dutyErr, modelsErr, againErr)
	if marked || missed || refused || again {
		err = errors.Join(err, h.store(ctx, &cm, true, st))
	}
	return errors.Join(err, h.ping(ctx, now))
}

// ping calls the address an admin set, if any, at the end of each check: a
// service outside warns once these calls stop, for nothing in here can tell
// that all of it is gone (E-1054).
func (h *HealthChecker) ping(ctx context.Context, now time.Time) error {
	address, err := notify.PingAddress(ctx, h.Reader)
	if err != nil {
		return err
	}
	if h.pinged = ""; address == "" {
		return nil
	}
	went, err := notify.Ping(ctx, address, now)
	if err != nil {
		// The service warns of that itself, and the console shows it.
		ctrl.Log.Info("the ping address did not take the call", "host", went.Host, "error", err.Error())
	}
	raw, err := json.Marshal(went)
	h.pinged = string(raw)
	return err
}

// mailDuty tells the admins once that the assistant that did the agents'
// work stays away (E-893). No task: there is nobody to take it. It says
// whether it changed st.
func (h *HealthChecker) mailDuty(ctx context.Context, st *health.Status, now time.Time) (bool, error) {
	i := slices.IndexFunc(st.Findings, func(f health.Finding) bool { return f.ID == health.DutyID })
	if i < 0 || st.Findings[i].Warned != "" {
		return false, nil
	}
	f := &st.Findings[i]
	d, err := cell.ReadDuty(ctx, h.Reader)
	if err != nil || d == nil {
		return false, err
	}
	cfg, err := cell.LoadConfig(ctx, h.Reader)
	if err != nil {
		return false, err
	}
	warned, err := deliver(ctx, h.Client, h.Send, h.Recipients, cell.Letter{Subject: health.Headline(f.Result), Feels: cell.Asks, Say: []string{
		fmt.Sprintf("The AI assistant of %s was last here on %s and should have come again since.", d.Name, d.Last.UTC().Format(cell.Stamp)),
		health.Matters(f.ID),
		fmt.Sprintf("%s opens the assistant and looks whether its plan still runs and whether it is still connected to the cell. If nobody wants to keep that up, give the cell an AI of its own.", d.Name)},
		See: "See what waits", Link: "https://" + cfg.Host("console") + "/ai", Domain: cfg.Domain}, now, true)
	if err != nil {
		return false, fmt.Errorf("telling that nobody is on duty: %w", err)
	}
	f.Warned = warned
	return warned != "", nil
}

// mailModels tells the admins once of each AI provider that refuses the cell
// (E-1055). No task: only a person can end it, and the agents' own model may
// be the one. It says whether it changed st.
func (h *HealthChecker) mailModels(ctx context.Context, st *health.Status, now time.Time) (bool, error) {
	open := func(f health.Finding) bool { return strings.HasPrefix(f.ID, health.ModelsID) && f.Warned == "" }
	if !slices.ContainsFunc(st.Findings, open) {
		return false, nil
	}
	refused, err := cell.RefusedProviders(ctx, h.Reader, now)
	if err != nil {
		return false, err
	}
	cfg, err := cell.LoadConfig(ctx, h.Reader)
	if err != nil {
		return false, err
	}
	changed := false
	for i := range st.Findings {
		f := &st.Findings[i]
		at := slices.IndexFunc(refused, func(p cell.RefusedProvider) bool { return f.ID == health.ModelsID+p.Name })
		if at < 0 || !open(*f) {
			continue
		}
		p := refused[at]
		warned, err := deliver(ctx, h.Client, h.Send, h.Recipients, cell.Letter{Subject: health.Headline(f.Result), Feels: cell.Worried,
			Say: []string{health.Refuses(p), health.RefusedMeans(p), health.RefusedHelp(p)},
			See: "Open AI", Link: "https://" + cfg.Host("console") + "/ai", Domain: cfg.Domain}, now, true)
		if err != nil {
			return changed, fmt.Errorf("telling that %s refuses the cell: %w", p.Name, err)
		}
		f.Warned, changed = warned, changed || warned != ""
	}
	return changed, nil
}

// sweepEvicted removes the pods of the apps and the platform that the
// kubelet stopped for room once their warning cleared (E-611): their
// replacements run, and the app's page would show the stopped one as
// failed for days. A Job's pods are its record and stay; it ends them.
func (h *HealthChecker) sweepEvicted(ctx context.Context, now time.Time) error {
	var pods corev1.PodList
	if err := h.Reader.List(ctx, &pods); err != nil {
		return err
	}
	var errs []error
	for i := range pods.Items {
		p := &pods.Items[i]
		owner := metav1.GetControllerOf(p)
		ours := p.Namespace == cell.SystemNamespace || strings.HasPrefix(p.Namespace, "app-")
		if !ours || owner == nil || owner.Kind == "Job" || !health.EvictedSpent(p, now) {
			continue
		}
		errs = append(errs, client.IgnoreNotFound(h.Delete(ctx, p, client.Preconditions{UID: &p.UID})))
	}
	return errors.Join(errs...)
}

// store writes st into the status ConfigMap cm, which exists or not yet.
func (h *HealthChecker) store(ctx context.Context, cm *corev1.ConfigMap, exists bool, st health.Status) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	cm.Data = map[string]string{health.Key: string(raw)}
	if h.pinged != "" {
		cm.Data[notify.PingState] = h.pinged
	}
	if exists {
		return h.Update(ctx, cm)
	}
	cm.Namespace, cm.Name = cell.SystemNamespace, health.ConfigMap
	if err := h.Create(ctx, cm); !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// machines asks the watchdog of a ready machine whose pods do not stop to
// heal it, and mails IT what a watchdog did on its own. On a machine that
// is not ready its pods stop when it is back; its watchdog sees that
// itself. A mark it has stays while its pods do not stop: the restart of
// k3s it asked for can take the machine's Ready away for a while.
func (h *HealthChecker) machines(ctx context.Context, st health.Status, now time.Time) error {
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes); err != nil {
		return err
	}
	heal := map[string]string{}
	for _, f := range st.Findings {
		if f.Confirmed && !f.Heal.IsZero() {
			heal[f.Component] = strconv.FormatInt(f.Heal.Unix(), 10)
		}
	}
	var errs []error
	for i := range nodes.Items {
		n := &nodes.Items[i]
		set := map[string]any{}
		ready := cell.NodeReady(n)
		want := ""
		if began := heal[n.Name]; began != "" && (ready || strings.HasPrefix(n.Annotations[HealAnnotation], began+" ")) {
			want = fmt.Sprintf("%s %d", began, now.Unix())
		}
		if have := n.Annotations[HealAnnotation]; have != want {
			set[HealAnnotation] = want
			if want == "" {
				set[HealAnnotation] = nil
			}
		}
		if report := n.Annotations[WatchdogAnnotation]; report != "" && report != n.Annotations[WatchdogMailedAnnotation] {
			if sent, err := h.mailWatchdog(ctx, n, report); err != nil {
				errs = append(errs, err)
			} else if sent {
				set[WatchdogMailedAnnotation] = report
			}
		}
		if len(set) == 0 {
			continue
		}
		patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": set}})
		if err == nil {
			err = h.Patch(ctx, n, client.RawPatch(types.MergePatchType, patch))
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// mailWatchdog tells the admins what the watchdog of machine did on its
// own: "<unix seconds> reboot|stop|full|address <problem>". It says whether it sent
// the mail: without a mail server or an admin's address the report waits
// on the machine until there is one.
func (h *HealthChecker) mailWatchdog(ctx context.Context, n *corev1.Node, report string) (bool, error) {
	machine := n.Name
	cfg, err := cell.LoadConfig(ctx, h.Reader)
	if err != nil {
		return false, err
	}
	at, kind, problem := "", "", report
	if parts := strings.SplitN(report, " ", 3); len(parts) == 3 {
		if unix, err := strconv.ParseInt(parts[0], 10, 64); err == nil {
			at, kind, problem = time.Unix(unix, 0).UTC().Format(cell.Stamp), parts[1], parts[2]
		}
	}
	// Each machine writes its own report, and this one tells admins where to
	// point the domain: only the first machine's counts, and only addresses.
	ip4, ip6, _ := strings.Cut(problem, " ")
	if kind == "address" {
		_, first := n.Labels["node-role.kubernetes.io/control-plane"]
		a4, err4 := netip.ParseAddr(ip4)
		a6, err6 := netip.ParseAddr(ip6)
		if !first || err4 != nil || !a4.Is4() || ip6 != "none" && (err6 != nil || !a6.Is6() || a6.Zone() != "") {
			kind = ""
		}
	}
	l := cell.Letter{Subject: "The machine " + machine + " needs a look", Feels: cell.Asks, See: "See the machine", Link: fmt.Sprintf("https://%s/machines/%s", cfg.Host("console"), machine), Raw: problem, Domain: cfg.Domain}
	switch kind {
	case "reboot":
		l.Subject = "The machine " + machine + " restarted itself"
		l.Feels = ""
		l.Say = []string{"It did not work properly any more. Apps on it were away for a few minutes.",
			"If that did not help, it tries again, at most three times a day, and then tells you."}
		l.Facts = []cell.Fact{{Name: "When", Is: at}}
	case "stop":
		l.Subject = "The machine " + machine + " needs you"
		l.Say = []string{"It does not work properly. It restarted itself, and that did not help.",
			"Restart it yourself, for example on your hosting provider's page. If the problem is still there after that, ask your provider to check the machine."}
		l.Facts = []cell.Fact{{Name: "Since", Is: at}}
	case "full":
		l.Subject = "The disk of the machine " + machine + " is full"
		l.See, l.Link = "See what can go", "https://"+cfg.Host("console")+"/storage"
		l.Say = []string{"The machine does not work properly until there is room again.",
			"Open Storage and remove what nobody needs. If the console does not open, make the disk bigger on your hosting provider's page."}
		l.Facts = []cell.Fact{{Name: "Since", Is: at}}
	case "address":
		keep := "So this does not happen again, ask your internet or server provider for a fixed address."
		l.See, l.Link, l.Raw = "See the cell", "https://"+cfg.Host("console")+"/", ""
		// A zone the cell may update gets the new address from the cell itself (E-538).
		if zones, err := dnszone.LoadZones(ctx, h.Reader); err == nil && dnszone.Holds(zones, "*."+cfg.Domain) != "" {
			l.Subject, l.Feels = "Your cell has a new address", ""
			l.Say = []string{"Your internet or server provider changed it. The cell enters it at your domain by itself, within 10 minutes. Until then it may not be reachable.", keep}
			l.Facts = []cell.Fact{{Name: "When", Is: at}}
			break
		}
		l.Subject = "Your cell has a new address: please change it at your domain"
		l.Facts = []cell.Fact{{Name: "Name", Is: "*." + cfg.Domain}, {Name: "A", Is: ip4}}
		without := ""
		if ip6 == "none" {
			without = fmt.Sprintf("If there is an AAAA record for *.%s, remove it.", cfg.Domain)
		} else {
			l.Facts = append(l.Facts, cell.Fact{Name: "AAAA", Is: ip6})
		}
		l.Say = []string{"Your internet or server provider changed it, and your domain still points to the old one. People may not reach the cell.",
			"Sign in where you manage the domain, and enter this under DNS.", without}
		l.More = []string{keep}
	default:
		l.Say, l.Raw = []string{"It reported something the cell does not know."}, report
	}
	warned, err := tell(ctx, h.Client, h.Send, h.Recipients, l, time.Now())
	if err != nil {
		return false, fmt.Errorf("telling what the watchdog of %s did: %w", machine, err)
	}
	return warned != "" && warned != nobody, nil
}

// cellIncident starts the name of the task of an incident of the cell.
const cellIncident = "diagnose-cell-"

// askAgent hands an incident to the ops agent: one diagnose task about the
// cell, which mails IT (E-82), per incident, and none within the hour after
// the last one opened, so a failure that comes and goes is one incident.
func (h *HealthChecker) askAgent(ctx context.Context, st health.Status) error {
	var tasks cellv1.TaskList
	if err := h.List(ctx, &tasks); err != nil {
		return err
	}
	for _, t := range tasks.Items {
		// A warning's task (E-460) is about something else, and so is what
		// someone told of (E-892).
		if t.Spec.Kind == "diagnose" && t.Spec.App == "" && t.Spec.Requester.Kind == "Operator" && t.Annotations[cellv1.AnnotationFinding] == "" && t.Annotations[cellv1.AnnotationReported] == "" &&
			ofIncident(&t, st.Since) {
			return nil
		}
	}
	var causes, detail []string
	for _, f := range st.Findings {
		if f.Confirmed {
			causes = append(causes, f.Component+": "+f.Detail)
		}
		detail = append(detail, fmt.Sprintf("%s %s (%s, %s since %s): %s", f.Severity, f.ID, f.Layer, f.Component, f.Since.UTC().Format(cell.Stamp), f.Detail))
	}
	cause := fmt.Sprintf("the cell is degraded since %s: %s", st.Since.UTC().Format(cell.Stamp), strings.Join(causes, "; "))
	// Planned work that ended within the hour on a machine that failed is
	// likely why (E-421); the mail repeats the cause.
	said, err := cell.ReadMachines(ctx, h.Reader)
	if err != nil {
		return err
	}
	down := map[string]bool{}
	for _, f := range st.Findings {
		down[f.Component] = down[f.Component] || f.Confirmed && f.Layer == health.Machine
	}
	for _, name := range slices.Sorted(maps.Keys(said)) {
		if w := said[name].Planned; w != nil && down[name] && !w.Until.After(st.Checked) && st.Checked.Sub(w.Until) <= time.Hour {
			cause += fmt.Sprintf("; the planned work on %s that %s set ran out at %s", name, w.By, w.Until.UTC().Format(cell.Stamp))
		}
	}
	return createDiagnose(ctx, h.Client, cellIncident+strconv.FormatInt(st.Since.Unix(), 10), "", cause,
		"The findings of the cell's health checks then (cellHealth has them as they are now):\n"+strings.Join(detail, "\n"), "")
}

// ofIncident tells whether t was opened for the cell's incident since then.
func ofIncident(t *cellv1.Task, since time.Time) bool {
	return !t.CreationTimestamp.Time.Before(since.Add(-time.Hour))
}

// handOver hands each warning no rule solves to the ops agent once it
// lasted its grace (E-260, E-460): one diagnose task per cause, whose mail
// (WarningReconciler) is the only one. A warning of an app joins the app's
// current incident; one of the cell joins the task the same cause (causeOf)
// had within the day. While the cell is degraded the incident's task covers
// its layers: a warning of theirs that outlasts it is handed over then. A
// forecast that is back within a week of its diagnosis, no worse, gets another
// only once it lasts a day (E-1253). It says whether it changed st.
func (h *HealthChecker) handOver(ctx context.Context, st *health.Status, now time.Time) (bool, error) {
	var tasks *cellv1.TaskList
	var errs []error
	marked := false
	for i := range st.Findings {
		f := &st.Findings[i]
		if f.Task != "" && f.Warned != "" || f.Task == "" && (!f.Notify || now.Sub(f.Since) < f.Grace) {
			continue
		}
		if tasks == nil {
			tasks = &cellv1.TaskList{}
			if err := h.List(ctx, tasks); err != nil {
				return marked, errors.Join(append(errs, err)...)
			}
		}
		if f.Task != "" {
			// What became of its task's mail.
			for _, t := range tasks.Items {
				if t.Name == f.Task && t.Annotations[WarnedAnnotation] != "" {
					f.Warned, marked = t.Annotations[WarnedAnnotation], true
				}
			}
			continue
		}
		if f.Layer != health.App && st.State == health.StateDegraded {
			continue
		}
		if f.Ahead && now.Sub(f.Since) < stillOpen && lookedInto(tasks, *f, now) {
			continue
		}
		// A backup that fails while the target itself does is the target's
		// failure: it joins that task, once there is one.
		if slices.Contains([]string{"backup", platformBackups}, causeOf(f.ID)) {
			if j := slices.IndexFunc(st.Findings, func(g health.Finding) bool { return g.ID == "backup-target" && g.Notify }); j >= 0 {
				if t := st.Findings[j].Task; t != "" {
					f.Task, marked = t, true
				}
				continue
			}
		}
		task, err := h.taskOf(ctx, tasks, st, *f, now)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		f.Task, f.Told, marked = task, f.Level, true
	}
	return marked, errors.Join(errs...)
}

// remind tells the admins again of what lasts (E-1054): what got worse than
// they were told, and once a week what still puts data, or the way to the
// cell, at risk. All that is due goes in one letter, by day; only what got
// worse and puts data at risk goes at any hour, as its first warning did.
func (h *HealthChecker) remind(ctx context.Context, st *health.Status, now time.Time) (bool, error) {
	var worse, lasts []int
	for i, f := range st.Findings {
		if f.GotWorse(now) {
			worse = append(worse, i)
		} else if f.Remind(now) {
			lasts = append(lasts, i)
		}
	}
	if len(worse)+len(lasts) == 0 {
		return false, nil
	}
	loc, err := cell.Zone(ctx, h.Reader)
	if err != nil {
		return false, err
	}
	all := append(worse, lasts...)
	if hour := now.In(loc).Hour(); hour < 8 || hour >= 18 {
		all = slices.DeleteFunc(worse, func(i int) bool { return !health.DataAtRisk(st.Findings[i].ID) })
	}
	if len(all) == 0 {
		return false, nil
	}
	cfg, err := cell.LoadConfig(ctx, h.Reader)
	if err != nil {
		return false, err
	}
	var rows []cell.Row
	var raw []string
	subject := ""
	for _, i := range all {
		f := st.Findings[i]
		if f.Layer == health.App {
			f.Component = called(ctx, h.Client, f.Component)
		}
		what, means := health.Headline(f.Result), health.Matters(f.ID)
		if f.GotWorse(now) {
			means = health.Worse(f.Result)
		}
		subject = cmp.Or(subject, toldAgain(what, f.GotWorse(now), len(all)-1))
		rows = append(rows, cell.Row{Name: what, Beside: "since " + f.Since.UTC().Format(cell.Stamp), About: means})
		raw = append(raw, f.ID+": "+f.Detail)
	}
	l := cell.Letter{Subject: subject, Feels: cell.Worried, Rows: rows, About: "This mail comes again when it gets worse, and once a week until it is solved.", See: "See what helps", Link: "https://" + cfg.Host("console") + "/", Raw: strings.Join(raw, "\n"), Domain: cfg.Domain}
	if t := st.Findings[all[0]].Task; len(all) == 1 && t != "" {
		l.Link += "agents/" + t
	}
	told, err := deliver(ctx, h.Client, h.Send, h.Recipients, l, now, false)
	if err != nil {
		return false, fmt.Errorf("telling again what lasts: %w", err)
	}
	if told == "" {
		return false, nil
	}
	for _, i := range all {
		st.Findings[i].Told, st.Findings[i].Again = st.Findings[i].Level, now
	}
	return true, nil
}

// toldAgain is the subject of a letter about problems the admins know.
func toldAgain(what string, worse bool, more int) string {
	switch {
	case worse && more > 0:
		return fmt.Sprintf("It got worse: %s, and %d more", what, more)
	case worse:
		return "It got worse: " + what
	case more > 0:
		return fmt.Sprintf("Still there: %s, and %d more", what, more)
	}
	return "Still there: " + what
}

// taskOf is the diagnose task that takes warning f up: the one it joins, or
// a new one, which it adds to tasks.
func (h *HealthChecker) taskOf(ctx context.Context, tasks *cellv1.TaskList, st *health.Status, f health.Finding, now time.Time) (string, error) {
	var task, fresh *cellv1.Task
	if f.Layer == health.App {
		var cause string
		var outage bool
		var err error
		if task, cause, outage, err = h.incidentOf(ctx, tasks, f, now); err != nil {
			return "", err
		}
		fresh = diagnoseTask(f.Component, cause, health.Headline(f.Result)+": "+f.Detail, "")
		if !outage {
			fresh.Annotations[cellv1.AnnotationFinding] = f.ID
		}
	} else {
		// An ended task wakes nobody: a cause back after it opens a new one.
		cause := causeOf(f.ID)
		for i, t := range tasks.Items {
			if t.Spec.Requester.Kind == "Operator" && t.Spec.App == "" && causeOf(t.Annotations[cellv1.AnnotationFinding]) == cause && now.Sub(t.CreationTimestamp.Time) <= sameCause &&
				t.Status.Phase != cellv1.RunSucceeded && t.Status.Phase != cellv1.RunFailed {
				task = &tasks.Items[i]
			}
		}
		var detail []string
		for _, g := range st.Findings {
			if g.Notify && causeOf(g.ID) == cause {
				detail = append(detail, health.Headline(g.Result)+": "+g.Detail)
			}
		}
		fresh = newDiagnose(fmt.Sprintf("diagnose-%s-%d", cause, f.Since.Unix()), "", foundAt(f),
			strings.Join(detail, "\n")+"\n\ncellHealth has the finding as it is now.", "")
		fresh.Annotations[cellv1.AnnotationFinding] = f.ID
	}
	at := map[string]string{WarningAnnotation: f.ID, WarningAtAnnotation: now.UTC().Format(time.RFC3339), WarningLevelAnnotation: strconv.Itoa(f.Level)}
	if task != nil {
		return task.Name, annotateAll(ctx, h.Client, task, at)
	}
	maps.Copy(fresh.Annotations, at)
	if err := createTask(ctx, h.Client, fresh); err != nil {
		return "", err
	}
	// A second warning of the same cause in this check joins it.
	fresh.CreationTimestamp = metav1.NewTime(now)
	tasks.Items = append(tasks.Items, *fresh)
	return fresh.Name, nil
}

// sameCause is how long a cause of the cell's warnings keeps its task: one
// that comes back within the day opens no second one (E-460).
const sameCause = 24 * time.Hour

// causeOf is what warnings of the cell's layers share a task by, their
// kind: several DNS records gone, certificates not renewed or disks filling
// up at once have one cause more often than many. So do the backups of the
// platform's two databases.
func causeOf(id string) string {
	kind, _, _ := strings.Cut(id, "/")
	if kind == "identity-db-backup" {
		return platformBackups
	}
	return kind
}

const platformBackups = "platform-db-backup"

// The annotations of a diagnose task a warning opened or joined (E-260):
// the last such warning, when it joined and how bad it was then. The app's own
// health that fails after is the same outage.
const (
	WarningAnnotation      = "cell.internal/warning"
	WarningAtAnnotation    = "cell.internal/warning-at"
	WarningLevelAnnotation = "cell.internal/warning-level"
)

// lookedInto tells whether an agent ended its look at warning f within the
// week, when it was as bad as now: a forecast that comes and goes since then
// is what the agent already spoke of (E-1253).
func lookedInto(tasks *cellv1.TaskList, f health.Finding, now time.Time) bool {
	return slices.ContainsFunc(tasks.Items, func(t cellv1.Task) bool {
		level, err := strconv.Atoi(t.Annotations[WarningLevelAnnotation])
		return err == nil && level >= f.Level && t.Annotations[WarningAnnotation] == f.ID &&
			t.Status.Phase == cellv1.RunSucceeded && now.Sub(t.CreationTimestamp.Time) <= health.RemindAfter
	})
}

// incidentOf is the diagnose task of app's current incident, and the cause
// a new one gets. While the app's health fails, it is the task the app's
// own health opens for the outage (the same name, so the two never make
// two) or any other of the operator from that outage (or 2 minutes
// before it showed: the checks look in either order), never one of an
// earlier outage. Otherwise it is diagnoseOf, and the cause the warning's.
// outage tells the two apart.
func (h *HealthChecker) incidentOf(ctx context.Context, tasks *cellv1.TaskList, f health.Finding, now time.Time) (task *cellv1.Task, cause string, outage bool, err error) {
	var a cellv1.App
	if err := h.Get(ctx, client.ObjectKey{Name: f.Component}, &a); client.IgnoreNotFound(err) != nil {
		return nil, "", false, err
	}
	if c := apimeta.FindStatusCondition(a.Status.Conditions, condReady); c != nil && c.Status == metav1.ConditionFalse {
		for i, t := range tasks.Items {
			if t.Spec.Kind == "diagnose" && t.Spec.App == f.Component && t.Spec.Requester.Kind == "Operator" && ofOutage(&t, c) {
				return &tasks.Items[i], "", true, nil
			}
		}
		return nil, healthCause(c.LastTransitionTime.Time), true, nil
	}
	return diagnoseOf(tasks, f.Component, now), foundAt(f), false, nil
}

// ofOutage tells whether t was opened in the outage the app's condition c
// shows, or 2 minutes before it did.
func ofOutage(t *cellv1.Task, c *metav1.Condition) bool {
	return !t.CreationTimestamp.Time.Before(c.LastTransitionTime.Add(-2 * time.Minute))
}

// foundAt is the cause of a warning's task.
func foundAt(f health.Finding) string {
	return fmt.Sprintf("%s, found %s", health.Headline(f.Result), f.Since.UTC().Format(cell.Stamp))
}

// diagnoseOf is a diagnose task the operator opened for app within the
// last hour that the agent still works on: one it ended was about an
// incident before.
func diagnoseOf(tasks *cellv1.TaskList, app string, now time.Time) *cellv1.Task {
	for i, t := range tasks.Items {
		if t.Spec.Kind == "diagnose" && t.Spec.App == app && t.Spec.Requester.Kind == "Operator" && now.Sub(t.CreationTimestamp.Time) <= warnFor &&
			t.Status.Phase != cellv1.RunSucceeded && t.Status.Phase != cellv1.RunFailed {
			return &tasks.Items[i]
		}
	}
	return nil
}
