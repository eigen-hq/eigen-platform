package controller

import (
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
	Recipients func(context.Context) ([]string, error)
	// Send is cell.Mail.Send; tests replace it.
	Send sendFunc
	// Metrics asks the metrics store for the memory warning (E-260); nil
	// leaves it out.
	Metrics health.Query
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
	// stopped at its limits; "... address <IPv4> <IPv6 or none>" comes from
	// deploy/address.sh on a cell with a domain of its own (E-453). Its reports wait on the machine, and it sets
	// the next one once WatchdogMailedAnnotation equals this one.
	WatchdogAnnotation = "cell.internal/watchdog"
	// WatchdogMailedAnnotation is the watchdog's report IT was mailed.
	WatchdogMailedAnnotation = "cell.internal/watchdog-mailed"
)

// Start runs the checks until ctx ends; the manager runs it on the leader.
func (h *HealthChecker) Start(ctx context.Context) error {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := h.Check(ctx, time.Now()); err != nil {
			// A check that keeps failing shows as a stale status (health.Load).
			ctrl.Log.Error(err, "checking the cell")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Check runs the checks once and stores the status as of now.
func (h *HealthChecker) Check(ctx context.Context, now time.Time) error {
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
	st := health.Track(prev, health.Run(ctx, h.Reader, cfg, now, h.Metrics), now)
	if err := h.store(ctx, &cm, exists, st); err != nil {
		return err
	}
	err = errors.Join(h.machines(ctx, st, now), h.labelMachines(ctx, cfg, now), h.removeMachines(ctx, cfg), h.moveOff(ctx, cfg), h.moveCopied(ctx, cfg, now), h.sweepEvicted(ctx, now))
	if st.State == health.StateDegraded {
		err = errors.Join(err, h.askAgent(ctx, st))
	}
	marked, warnErr := h.handOver(ctx, &st, now)
	err = errors.Join(err, warnErr)
	if marked {
		err = errors.Join(err, h.store(ctx, &cm, true, st))
	}
	return err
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
// own: "<unix seconds> reboot|stop|address <problem>". It says whether it sent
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
	subject := "The machine " + machine + " needs a look"
	l := cell.Letter{See: "See the machine", Link: fmt.Sprintf("https://%s/machines/%s", cfg.Host("console"), machine), Raw: problem, Domain: cfg.Domain}
	switch kind {
	case "reboot":
		subject = "The machine " + machine + " restarted itself"
		l.Say = []string{fmt.Sprintf("The machine %s did not work properly any more, so it restarted itself on %s. Apps on it were away for a few minutes.", machine, at),
			"You do not have to do anything. If it does not help, the machine tries again, at most three times a day, and then tells you."}
	case "stop":
		subject = "The machine " + machine + " needs you"
		l.Say = []string{fmt.Sprintf("The machine %s has not been working properly since %s. It restarted itself, and that did not help.", machine, at),
			"To do no harm, it does not try again for now.",
			"What to do: restart the machine yourself, for example on your hosting provider's page. If the problem is still there after that, ask your provider to check the machine."}
	case "address":
		keep := "So this does not happen again, ask your internet or server provider for a fixed address."
		l.See, l.Link, l.Raw = "See the cell", "https://"+cfg.Host("console")+"/", ""
		// A zone the cell may update gets the new address from the cell itself (E-538).
		if zones, err := dnszone.LoadZones(ctx, h.Reader); err == nil && dnszone.Holds(zones, "*."+cfg.Domain) != "" {
			subject = "Your cell has a new address"
			l.Say = []string{fmt.Sprintf("Your internet or server provider gave the cell another address on %s.", at),
				"You do not have to do anything. The cell enters the new address at your domain by itself, within 10 minutes. Until then it may not be reachable. If something gets in the way, you hear from it.", keep}
			break
		}
		subject = "Your cell has a new address: please change it at your domain"
		records := fmt.Sprintf("*.%s A %s", cfg.Domain, ip4)
		if ip6 == "none" {
			records += fmt.Sprintf("\n\nIf there is an AAAA record for *.%s, remove it.", cfg.Domain)
		} else {
			records += fmt.Sprintf("\n*.%s AAAA %s", cfg.Domain, ip6)
		}
		l.Say = []string{fmt.Sprintf("Your internet or server provider gave the cell another address on %s. Your domain still points to the old one, so people may not reach the cell.", at),
			"What to do: sign in where you manage the domain, and under DNS set\n\n" + records, keep}
	default:
		l.Say, l.Raw = []string{"The machine " + machine + " reported something the cell does not know. Please have a look at it."}, report
	}
	body := l.Text()
	warned, err := tell(ctx, h.Reader, h.Send, h.Recipients, subject, body, time.Now())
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
		// A warning's task (E-460) is about something else.
		if t.Spec.Kind == "diagnose" && t.Spec.App == "" && t.Spec.Requester.Kind == "Operator" && t.Annotations[cellv1.AnnotationFinding] == "" &&
			!t.CreationTimestamp.Time.Before(st.Since.Add(-time.Hour)) {
			return nil
		}
	}
	var causes, detail []string
	for _, f := range st.Findings {
		if f.Confirmed {
			causes = append(causes, f.Component+": "+f.Detail)
		}
		detail = append(detail, fmt.Sprintf("%s %s (%s, %s since %s): %s", f.Severity, f.ID, f.Layer, f.Component, f.Since.UTC().Format(time.RFC3339), f.Detail))
	}
	cause := fmt.Sprintf("the cell is degraded since %s: %s", st.Since.UTC().Format(time.RFC3339), strings.Join(causes, "; "))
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

// handOver hands each warning no rule solves to the ops agent once it
// lasted its grace (E-260, E-460): one diagnose task per cause, whose mail
// (WarningReconciler) is the only one. A warning of an app joins the app's
// current incident; one of the cell joins the task the same cause (causeOf)
// had within the day. While the cell is degraded the incident's task covers
// its layers: a warning of theirs that outlasts it is handed over then. It
// says whether it changed st.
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
		// A backup that fails while the target itself does is the target's
		// failure: it joins that task, once there is one.
		if causeOf(f.ID) == "backup" {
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
		f.Task, marked = task, true
	}
	return marked, errors.Join(errs...)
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
		fresh = diagnoseTask(f.Component, cause, headline(f.Result)+": "+f.Detail, "")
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
				detail = append(detail, headline(g.Result)+": "+g.Detail)
			}
		}
		fresh = newDiagnose(fmt.Sprintf("diagnose-%s-%d", cause, f.Since.Unix()), "", foundAt(f),
			strings.Join(detail, "\n")+"\n\ncellHealth has the finding as it is now.", "")
		fresh.Annotations[cellv1.AnnotationFinding] = f.ID
	}
	at := map[string]string{WarningAnnotation: f.ID, WarningAtAnnotation: now.UTC().Format(time.RFC3339)}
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
// up at once have one cause more often than many.
func causeOf(id string) string {
	kind, _, _ := strings.Cut(id, "/")
	return kind
}

// The annotations of a diagnose task a warning opened or joined (E-260):
// the last such warning and when it joined. The app's own health that fails
// after is the same outage.
const (
	WarningAnnotation   = "cell.internal/warning"
	WarningAtAnnotation = "cell.internal/warning-at"
)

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
			if t.Spec.Kind == "diagnose" && t.Spec.App == f.Component && t.Spec.Requester.Kind == "Operator" &&
				!t.CreationTimestamp.Time.Before(c.LastTransitionTime.Add(-2*time.Minute)) {
				return &tasks.Items[i], "", true, nil
			}
		}
		return nil, healthCause(c.LastTransitionTime.Time), true, nil
	}
	return diagnoseOf(tasks, f.Component, now), foundAt(f), false, nil
}

// foundAt is the cause of a warning's task.
func foundAt(f health.Finding) string {
	return fmt.Sprintf("%s, found %s", headline(f.Result), f.Since.UTC().Format(time.RFC3339))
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

// headline says what a warning is about in a few words.
func headline(r health.Result) string {
	kind, rest, _ := strings.Cut(r.ID, "/")
	who := r.Component
	if r.Layer != health.App {
		who = "A part of the platform (" + who + ")"
	}
	switch r.ID {
	case "backup/mail":
		return "The mailboxes have no working backup"
	case "backup/names":
		return "The naming service's addresses have no working backup"
	case "names-address":
		return "The naming service does not take the cell's address"
	case "names/held":
		return "Another server holds the cell's name"
	case "mail/paused":
		return "Mail from outside waits at its senders"
	case "capacity":
		return "The cell is too full"
	case "malware-index":
		return "The list of malicious packages is out of date"
	case "malware-scanner":
		return "Files and mail are not checked for malware"
	case "malware-signatures":
		return "The malware scanner's signatures are out of date"
	case "vuln-db":
		return "The list of known vulnerabilities is out of date"
	}
	if p, ok := strings.CutPrefix(r.ID, "backup/place-"); ok {
		return "The copy of the backups to " + p + " is behind"
	}
	switch kind {
	case "oom":
		return who + " ran out of memory"
	case "restarts":
		return who + " restarts again and again"
	case "memory":
		return who + " is near its memory limit"
	case "evicted":
		return who + " was stopped: its machine ran short"
	case "pressure":
		return "Machine " + rest + " is short of memory"
	case "cert":
		_, name, _ := strings.Cut(rest, "/")
		return "Certificate " + name + " is not renewed"
	case "disk":
		return "The disk of machine " + rest + " fills up"
	case "backup":
		return who + " has no working backup"
	case "restore-test":
		return who + "'s backup did not come back as a working app"
	case "vulns":
		return who + " has known vulnerabilities, and an update waits"
	case "mail":
		return "The cell's mail is at risk"
	case "backup-target":
		return "The backup target failed its check"
	case "files":
		return "The room for the apps' files fills up"
	case "malware":
		return who + " brings a malicious package"
	case "dns-records":
		return "The cell could not set its addresses at your domain"
	}
	return "The cell found a problem"
}

// matters says what the warning id means for the people of the cell, "" when
// its headline says it all.
func matters(id string) string {
	kind, _, _ := strings.Cut(id, "/")
	switch id {
	case "malware-index", "malware-scanner", "malware-signatures", "vuln-db":
		return "Everything keeps running, but until this works again a new threat may go unnoticed."
	case "names-address", "names/held", "dns-records":
		return "People may not reach the cell or some of its apps."
	case "mail/paused":
		return "Nothing is lost: the senders' servers try again for a few days."
	case "capacity":
		return "Everything runs. If it gets tighter, apps get slow, and new ones have no room."
	}
	switch kind {
	case "oom":
		return "It wanted more memory than it may use, so a part of it was stopped and started again. People may have been thrown out for a moment."
	case "restarts":
		return "It stops shortly after each start, so people may not be able to use it."
	case "memory":
		return "It still runs. If it needs more, it is stopped and starts again, and people are thrown out for a moment."
	case "evicted":
		return "There was not enough room for everything on the machine, so this app had to make way for a moment."
	case "pressure":
		return "Everything runs. If it gets tighter, apps on this machine are stopped to make room."
	case "cert":
		return "It proves to browsers that the address is really yours. Once it runs out, they warn people away from it."
	case "disk", "files":
		return "Once it is full, apps cannot save anything new."
	case "backup", "backup-target":
		return "Nothing is lost now. But if something broke today, the newest data could not be brought back."
	case "restore-test":
		return "The cell tries out backups to be sure of them. This one is there, but do not rely on it yet."
	case "vulns":
		return "Someone could use a known hole to get in. The update closes it."
	case "mail":
		return "Mail from your company may end up in spam or not arrive."
	}
	return ""
}
