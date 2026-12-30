// Package health checks the layers under the apps (E-212): the machines,
// Kubernetes and the platform's own services. The operator runs it every
// minute and keeps the findings; cellctl status runs it directly, so it
// answers while the operator is down.
package health

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/dnszone"
)

type Severity string

const (
	OK   Severity = "ok"
	Warn Severity = "warn" // worth knowing, the cell is not degraded by it
	Fail Severity = "fail"
)

// DataAtRisk says whether the warning with this finding ID puts the
// company's data at risk (E-568): a backup or its target failing, the
// platform's own data not archived, storage or volumes failing, a disk
// that fills or fails. It is an emergency: it reaches the admins in their quiet hours.
func DataAtRisk(id string) bool {
	kind, _, _ := strings.Cut(id, "/")
	switch kind {
	case "backup", "backups", "backup-target", "platform-db-backup", "identity-db-backup", "storage", "volumes", "disk", "disk-failing":
		return true
	}
	return false
}

type Layer string

const (
	Machine    Layer = "machine"
	Kubernetes Layer = "kubernetes"
	Platform   Layer = "platform"
	// App: what an app runs, for the default warnings (E-260).
	App Layer = "app"
)

// Result is one check. ID names what was checked and never its detail, so
// a finding keeps its start while its numbers change.
type Result struct {
	ID        string   `json:"id"`
	Layer     Layer    `json:"layer"`
	Component string   `json:"component"`
	Severity  Severity `json:"severity"`
	Detail    string   `json:"detail" said:"platform"`
	// Gone: nothing of it runs, so nobody can use it. Any other failure puts
	// something at risk while the rest goes on (E-1258). A finding says it once
	// that lasted its grace.
	Gone bool `json:"gone,omitempty"`
	// Level rises as the same finding gets worse (Worse says what it
	// means): a higher one than people were told of is told again (E-1054).
	Level int `json:"level,omitempty"`
	// Grace is how long a failure may last before it counts: a rollout,
	// a reboot or a volume rebuild fails the checks for a while.
	Grace time.Duration `json:"-"`
	// Seen is when the machine last reported a failure that only its
	// reports show: it counts once a report came a grace after it began,
	// not while an old report is still recent.
	Seen time.Time `json:"-"`
	// Heal, set, says the machine's watchdog heals the failure by
	// restarting k3s, then by a reboot: pods that do not stop (E-212). A
	// kill that failed leaves its pod so; a full disk a reboot does not
	// heal. It is when the first of those pods was deleted, which names
	// the failure: the watchdog heals each once.
	Heal time.Time `json:"-"`
	// Hold: the check is between its clear and its raise level. It keeps
	// a warning that is open and opens none (Track, E-260).
	Hold bool `json:"-"`
	// Ahead: nothing is wrong yet, the warning says what comes at today's
	// pace. Paces swing, so one that is back soon after its diagnosis is no
	// news until it lasts (E-1253).
	Ahead bool `json:"-"`
	// Notify: no rule solves the warning. Once it lasted its Grace, the
	// operator hands it to the ops agent, once per cause (E-260, E-460).
	Notify bool `json:"-"`
	// Keep: while this result lasts, the open findings whose ID starts
	// with one of these stay as they are: their check could not look
	// (E-260).
	Keep []string `json:"-"`
	// Planned names the machine whose planned work explains a failure
	// (E-421): its own, or the cell's while it is away. A failure it holds
	// never counts: no incident, no mail.
	Planned string `json:"planned,omitempty"`
	// Away: a machine's own failure while an admin's window of planned
	// work runs on it; the cell's failures wait for it too (hold).
	Away bool `json:"-"`
}

const (
	// stuckAfter: a pod still terminating this long past its deadline
	// waits on its machine. It already took its time: it counts at once.
	stuckAfter = 10 * time.Minute
	// placeAfter: a pod no machine takes for this long waits on the cell.
	placeAfter = 10 * time.Minute
	// eventsFor: a report the kubelet has not repeated for this long is
	// over. It repeats one at least every 5 minutes while it lasts.
	eventsFor = 6 * time.Minute
	// runtimeGrace: the kubelet's reports count once they came again and
	// again for this long, so a run of them shorter than runtimeGrace minus
	// eventsFor (a retry that worked) never does.
	runtimeGrace = 10 * time.Minute
)

// runtimeReasons are the kubelet's reports that its container runtime did
// not do what it asked.
var runtimeReasons = []string{"FailedKillPod", "FailedCreatePodSandBox", "FailedPodSandBoxStatus", "ContainerGCFailed", "ImageGCFailed"}

// diskFull is the kubelet's ImageGCFailed when the disk is past the image
// cleanup line (E-104) and no unused image is left: the runtime works, the
// disk is filling (E-251). The groups are its use, "66% of 74.8 GiB used",
// and only numbers in that shape: any pod may write an event's message.
// The kubelet merges an event it repeats often into one whose message
// starts "(combined from similar events): " (client-go).
var diskFull = regexp.MustCompile(`^(?:\(combined from similar events\): )?Insufficient free disk space on the node's image filesystem \((\d{1,3})% of ([0-9.]+ [KMGTP])i?B used\)`)

// Run checks the cell from inside: everything but what only a person's
// way in shows (the login through the public address). metrics, nil
// outside the cell, asks the metrics store for the memory warning.
func Run(ctx context.Context, rd client.Reader, cfg cell.Config, now time.Time, metrics Query) []Result {
	asked := &store{query: metrics, left: storeTime}
	if metrics != nil {
		metrics = asked.ask
	}
	out := checkMachines(ctx, rd, now)
	// ponytail: checkMachines lists the pods too; pass them down once two
	// lists a minute weigh on a busy cell.
	var pods corev1.PodList
	var tests cellv1.AppList
	if err := errors.Join(rd.List(ctx, &pods), rd.List(ctx, &tests, client.HasLabels{cellv1.LabelRestoreTest})); err != nil {
		out = append(out, Result{ID: "pods", Layer: Kubernetes, Severity: Warn, Detail: "what runs cannot be read right now: " + err.Error(),
			Keep: []string{"oom/", "restarts/", "memory/", "evicted/", "capacity"}})
	} else {
		// A restore test's copy that fails is the test's result, one
		// warning of its own (E-275), not its containers'.
		own := slices.DeleteFunc(pods.Items, func(p corev1.Pod) bool {
			return slices.ContainsFunc(tests.Items, func(a cellv1.App) bool { return p.Namespace == "app-"+a.Name })
		})
		out = append(out, checkContainers(own, now)...)
		out = append(out, checkEvicted(own, now)...)
		if metrics != nil {
			out = append(out, checkMemory(ctx, own, metrics, now)...)
		}
		out = append(out, checkCapacity(ctx, rd, pods.Items, metrics)...)
	}
	out = append(out, checkCertificates(ctx, rd, now)...)
	out = append(out, checkMail(ctx, rd)...)
	out = append(out, checkWays(ctx, rd, now)...)
	out = append(out, checkMailPause(ctx, rd, now)...)
	out = append(out, checkDNSRecords(ctx, rd)...)
	out = append(out, checkFiles(ctx, rd)...)
	var nodes corev1.NodeList
	if err := rd.List(ctx, &nodes); err == nil {
		out = append(out, checkPressure(ctx, nodes.Items, metrics)...)
		out = append(out, checkSystems(nodes.Items, now)...)
		out = append(out, checkFaults(nodes.Items)...)
		if cfg.Storage == "longhorn" {
			growth := diskGrowth(ctx, metrics)
			disks := checkDisks(ctx, rd, nodes.Items, growth, diskImages(ctx, metrics), diskKept(ctx, metrics))
			for i := range disks {
				// How fast it fills nobody can say now: a warning of that stays.
				if d := &disks[i]; d.Severity == OK && growth == nil && metrics != nil {
					d.Severity, d.Hold = Warn, true
				}
			}
			out = mergeDisks(out, disks)
		}
	}
	namespaces := []string{"kube-system", "cert-manager", "cnpg-system", "flux-system", cell.SystemNamespace, "cell-build"}
	if cfg.Storage == "longhorn" {
		namespaces = append(namespaces, "longhorn-system")
	}
	for _, ns := range namespaces {
		out = append(out, CheckWorkloads(ctx, rd, ns)...)
	}
	out = append(out,
		checkReady(ctx, rd, "tls-issuer", schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "ClusterIssuer"}, "", cell.Issuer),
		checkReady(ctx, rd, "identity-db", schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"}, cell.SystemNamespace, "identity-db"),
		checkReady(ctx, rd, certCheck(cfg), schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}, cell.SystemNamespace, cfg.ServiceCert("auth")),
		CheckStorage(ctx, rd, cfg),
	)
	if cfg.Storage == "longhorn" {
		out = append(out, checkVolumes(ctx, rd))
		if metrics != nil {
			out = append(out, checkRoom(ctx, metrics)...)
		}
	}
	out = append(out, asked.result()...)
	if cfg.TLS == "names" {
		out = append(out, checkNamesAddress(ctx, rd, now)...)
	}
	out = append(out, checkPlatformDB(ctx, rd)...)
	out = append(out, checkAccountsBackup(ctx, rd)...)
	out = append(out, checkVersions(ctx, rd)...)
	out = append(out, checkPlatformUpdate(ctx, rd)...)
	out = append(out, CheckBackupTarget(ctx, rd))
	out = append(out, checkRuns(ctx, rd, now)...)
	out = append(out, checkExports(ctx, rd)...)
	out = append(out, checkBackups(ctx, rd, now)...)
	out = checkMalware(ctx, rd, now, out)
	out = append(out, checkVulns(ctx, rd, now)...)
	out = append(out, checkScanner(ctx, rd, now)...)
	out = append(out, checkDuty(ctx, rd, now)...)
	out = append(out, checkModels(ctx, rd, now)...)
	hold(out)
	return out
}

// mergeDisks adds Longhorn's view of the machines' disks to out. It replaces
// the kubelet's report of the same disk; where the volumes have a disk of
// their own, the kubelet's is the system's, which stays (E-1053).
func mergeDisks(out, longhorn []Result) []Result {
	for _, d := range longhorn {
		if i := slices.IndexFunc(out, func(r Result) bool { return r.ID == d.ID }); i >= 0 && sameDisk(out[i].Detail, d.Detail) {
			out = slices.Delete(out, i, i+1)
		} else if i >= 0 {
			out[i].ID = "system-" + d.ID
		}
		out = append(out, d)
	}
	return out
}

// diskUse is how the kubelet and checkDisks both begin: "66% of 74.8 GB used".
var diskUse = regexp.MustCompile(`^(\d{1,3})% of ([0-9.]+) ([KMGTP])B used`)

// sameDisk tells whether two results speak of one disk: as large, and about
// as full. The kubelet counts what is reserved for root (5 %) as used,
// Longhorn does not.
func sameDisk(a, b string) bool {
	read := func(s string) (use, size float64) {
		if m := diskUse.FindStringSubmatch(s); m != nil {
			q, _ := resource.ParseQuantity(m[2] + m[3] + "i")
			use, _ = strconv.ParseFloat(m[1], 64)
			size = q.AsApproximateFloat64()
		}
		return use, size
	}
	useA, sizeA := read(a)
	useB, sizeB := read(b)
	return math.Abs(sizeA-sizeB) <= sizeB/100 && math.Abs(useA-useB) <= 10
}

// certCheck names the check of the certificate the sign-in serves: the
// login's own, or the wildcard, which serves every address of the cell then
// (E-604).
func certCheck(cfg cell.Config) string {
	if cfg.Wildcard {
		return "cell-cert"
	}
	return "login-cert"
}

// hold marks the failures of the cell's own layers as planned work while
// a machine is away for an admin's window (Away): its services, volumes
// and pods wait for it. What a machine says of itself holds only its own
// failures, which checkMachines marked.
func hold(out []Result) {
	away := ""
	for _, r := range out {
		if r.Away && away == "" {
			away = r.Planned
		}
	}
	for i, r := range out {
		if away != "" && r.Severity == Fail && r.Planned == "" && (r.Layer == Kubernetes || r.Layer == Platform) {
			out[i].Planned = away
		}
	}
}

func failed(id string, l Layer, component string, err error) Result {
	return Result{ID: id, Layer: l, Component: component, Severity: Fail, Detail: err.Error()}
}

// checkMachines reports each machine twice: what its kubelet says of it
// (machine/<name>), and what shows that its container runtime does not
// follow (runtime/<name>): pods that do not stop, and the kubelet's own
// reports of failed runtime calls. A pod that does not start or a probe
// that errs says nothing of the runtime: a long migration, a missing
// volume or a probe command that does not exist is the app's. A hung
// runtime nobody acts on shows only to the machine's watchdog.
// A machine with planned work (E-421) holds its own failures.
func checkMachines(ctx context.Context, rd client.Reader, now time.Time) []Result {
	var nodes corev1.NodeList
	if err := rd.List(ctx, &nodes); err != nil {
		return []Result{failed("machines", Machine, "", err)}
	}
	if len(nodes.Items) == 0 {
		return []Result{{ID: "machines", Layer: Machine, Severity: Fail, Detail: "no machines"}}
	}
	var out []Result
	said, err := cell.ReadMachines(ctx, rd)
	if err != nil {
		// Without the windows the machines' failures count as they are.
		out = append(out, Result{ID: "planned", Layer: Machine, Severity: Warn, Detail: "reading planned work: " + err.Error()})
	}
	var pods corev1.PodList
	podsErr := rd.List(ctx, &pods)
	// ponytail: lists every event each minute; a field selector on type
	// once a busy cell makes this slow.
	var events corev1.EventList
	eventsErr := rd.List(ctx, &events)

	stuck, reported, disk := map[string][]string{}, map[string][]string{}, map[string][]string{}
	seen, heal := map[string]time.Time{}, map[string]time.Time{}
	// An app's sandbox that does not start can be the app's own (a runtime
	// class the machine lacks); any other report speaks for the machine.
	machineWide := map[string]bool{}
	var unplaced []string
	// An app's pod nobody takes (a missing volume, a selector no machine
	// matches) is the app's own; it only warns.
	placing := Warn
	for _, p := range pods.Items {
		switch {
		// A finished pod a finalizer keeps (a Job's) has nothing left to stop.
		case p.DeletionTimestamp != nil && now.Sub(p.DeletionTimestamp.Time) > stuckAfter && p.Spec.NodeName != "" &&
			p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed:
			stuck[p.Spec.NodeName] = append(stuck[p.Spec.NodeName], p.Namespace+"/"+p.Name+" does not stop")
			if h := heal[p.Spec.NodeName]; h.IsZero() || p.DeletionTimestamp.Time.Before(h) {
				heal[p.Spec.NodeName] = p.DeletionTimestamp.Time
			}
		// A build, a copy or the speech model waits for room by design
		// (E-611): what waits on it says so.
		case p.DeletionTimestamp == nil && p.Status.Phase == corev1.PodPending && p.Spec.NodeName == "" && now.Sub(p.CreationTimestamp.Time) >= placeAfter &&
			p.Spec.PriorityClassName != cell.PriorityBackground:
			unplaced = append(unplaced, p.Namespace+"/"+p.Name)
			if !strings.HasPrefix(p.Namespace, "app-") {
				placing = Fail
			}
		}
	}
	for _, e := range events.Items {
		host := e.Source.Host
		if host == "" {
			host = e.ReportingInstance
		}
		last := lastSeen(e)
		if e.Type != corev1.EventTypeWarning || host == "" || now.Sub(last) > eventsFor {
			continue
		}
		if m := diskFull.FindStringSubmatch(e.Message); e.Reason == "ImageGCFailed" && m != nil {
			disk[host] = m
			continue
		}
		// Only the report's reason: its message can quote the app.
		if slices.Contains(runtimeReasons, e.Reason) {
			reported[host] = append(reported[host], fmt.Sprintf("%s on %s/%s", e.Reason, e.InvolvedObject.Namespace, e.InvolvedObject.Name))
			if e.Reason != "FailedCreatePodSandBox" || !strings.HasPrefix(e.InvolvedObject.Namespace, "app-") {
				machineWide[host] = true
				if last.After(seen[host]) {
					seen[host] = last
				}
			}
		}
	}

	for _, n := range nodes.Items {
		planned := ""
		w := cell.PlannedWork(&n, said[n.Name], now)
		if w != nil {
			planned = n.Name
		}
		m := holdFor(checkNode(n, now), planned)
		m.Away = m.Planned != "" && w.Kind == "window"
		out = append(out, m)
		r := Result{ID: "runtime/" + n.Name, Layer: Machine, Component: n.Name, Severity: OK, Detail: "it starts and stops apps as it should"}
		switch {
		case podsErr != nil:
			r = failed(r.ID, Machine, n.Name, podsErr)
		case eventsErr != nil:
			r = failed(r.ID, Machine, n.Name, eventsErr)
		case len(stuck[n.Name])+len(reported[n.Name]) > 0:
			all := slices.Concat(stuck[n.Name], reported[n.Name])
			slices.Sort(all)
			r.Severity, r.Detail = Fail, summary(slices.Compact(all))
			r.Heal = heal[n.Name]
			switch {
			case len(stuck[n.Name]) > 0:
			case machineWide[n.Name]:
				r.Grace, r.Seen = runtimeGrace, seen[n.Name]
			default:
				r.Severity = Warn
			}
		}
		out = append(out, holdFor(r, planned))
		// It only warns: a disk that is really full fails the machine
		// through the kubelet's DiskPressure.
		if use, ok := disk[n.Name]; ok {
			percent, _ := strconv.Atoi(use[1])
			out = append(out, Result{ID: "disk/" + n.Name, Layer: Machine, Component: n.Name, Severity: Warn, Level: diskLevel(float64(percent) / 100),
				Detail: fmt.Sprintf("%d%% of %s used, past the line where unused images go, and none is left to remove", percent, use[2]+"B"), Notify: true, Grace: diskGrace})
		}
	}
	if len(unplaced) > 0 {
		out = append(out, Result{ID: "scheduling", Layer: Kubernetes, Severity: placing,
			Detail: fmt.Sprintf("no machine takes %s", summary(unplaced))})
	}
	return out
}

// holdFor marks r as held by the planned work of machine, when it fails.
func holdFor(r Result, machine string) Result {
	if r.Severity == Fail {
		r.Planned = machine
	}
	return r
}

func checkNode(n corev1.Node, now time.Time) Result {
	r := Result{ID: "machine/" + n.Name, Layer: Machine, Component: n.Name, Severity: OK, Detail: "ready, " + n.Status.NodeInfo.KubeletVersion}
	var bad []string
	ready := false
	for _, c := range n.Status.Conditions {
		switch {
		case c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue:
			ready = true
		case c.Type == corev1.NodeReady:
			bad = append(bad, fmt.Sprintf("not ready for %s: %s", cell.Took(now.Sub(c.LastTransitionTime.Time)), c.Message))
		case c.Type == corev1.NodeMemoryPressure:
			// The kubelet stops apps to keep the machine working: a
			// warning of its own (pressure/<name>, E-601), not a failure.
		case c.Status == corev1.ConditionTrue:
			bad = append(bad, string(c.Type)+": "+c.Message)
		}
	}
	switch {
	case len(bad) > 0:
		r.Severity, r.Detail, r.Grace = Fail, strings.Join(bad, "; "), 2*time.Minute
	case !ready:
		r.Severity, r.Detail, r.Grace = Fail, "no ready report yet", 2*time.Minute
	case n.Spec.Unschedulable:
		r.Severity, r.Detail = Warn, "takes nothing new: somebody set it aside"
	}
	r.Gone = !ready
	return r
}

func lastSeen(e corev1.Event) time.Time {
	t := e.LastTimestamp.Time
	if e.EventTime.After(t) {
		t = e.EventTime.Time
	}
	if e.Series != nil && e.Series.LastObservedTime.After(t) {
		t = e.Series.LastObservedTime.Time
	}
	return t
}

// summary names the first three of what it lists and counts the rest.
func summary(items []string) string {
	if len(items) <= 3 {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(items[:3], ", "), len(items)-3)
}

// required are Deployments a namespace cannot do without, so a deleted
// one counts: Flux's sources work without Helm, the apps do not.
var required = map[string][]string{"flux-system": {"source-controller", "helm-controller"}}

// CheckWorkloads requires every Deployment and DaemonSet in ns to run its
// desired number of up-to-date pods. Each one that does not is a finding
// of its own (workloads/<ns>/<name>), so overlapping rollouts each get
// their grace; a namespace without one is a single line.
func CheckWorkloads(ctx context.Context, rd client.Reader, ns string) []Result {
	layer := Platform
	if ns == "kube-system" {
		layer = Kubernetes
	}
	id := "workloads/" + ns
	var deploys appsv1.DeploymentList
	if err := rd.List(ctx, &deploys, client.InNamespace(ns)); err != nil {
		return []Result{failed(id, layer, ns, err)}
	}
	var daemons appsv1.DaemonSetList
	if err := rd.List(ctx, &daemons, client.InNamespace(ns)); err != nil {
		return []Result{failed(id, layer, ns, err)}
	}
	if len(deploys.Items)+len(daemons.Items) == 0 {
		return []Result{{ID: id, Layer: layer, Component: ns, Severity: Fail, Detail: "none found"}}
	}
	var bad []Result
	add := func(name, problem string, gone bool) {
		if problem != "" {
			bad = append(bad, Result{ID: id + "/" + name, Layer: layer, Component: ns, Severity: Fail, Detail: name + " " + problem, Gone: gone, Grace: 10 * time.Minute})
		}
	}
	for _, d := range deploys.Items {
		problem := DeploymentProblem(d)
		// An optional service no machine takes waits by design (E-611): that
		// is no failure of the cell, only worth knowing. One that has its
		// machine and does not run is broken like any other (E-700).
		if d.Spec.Template.Spec.PriorityClassName == cell.PriorityBackground && problem != "" {
			var pods corev1.PodList
			if err := rd.List(ctx, &pods, client.InNamespace(ns), client.MatchingLabels{"app.kubernetes.io/name": d.Name}); err != nil {
				return []Result{failed(id, layer, ns, err)}
			}
			if slices.ContainsFunc(pods.Items, func(p corev1.Pod) bool {
				return p.Spec.NodeName != "" && p.Status.Phase != corev1.PodFailed && p.DeletionTimestamp == nil
			}) {
				add(d.Name, problem, d.Status.AvailableReplicas == 0)
				continue
			}
			bad = append(bad, Result{ID: id + "/" + d.Name, Layer: layer, Component: ns, Severity: Warn, Detail: d.Name + " waits for a machine with room; it starts by itself once one has it"})
			continue
		}
		add(d.Name, problem, d.Status.AvailableReplicas == 0)
	}
	for _, name := range required[ns] {
		if !slices.ContainsFunc(deploys.Items, func(d appsv1.Deployment) bool { return d.Name == name }) {
			add(name, "missing", true)
		}
	}
	for _, d := range daemons.Items {
		add(d.Name, DaemonSetProblem(d), false)
	}
	if len(bad) > 0 {
		return bad
	}
	return []Result{{ID: id, Layer: layer, Component: ns, Severity: OK,
		Detail: fmt.Sprintf("%d deployments, %d daemonsets ready", len(deploys.Items), len(daemons.Items))}}
}

func DeploymentProblem(d appsv1.Deployment) string {
	want := int32(1)
	if d.Spec.Replicas != nil {
		want = *d.Spec.Replicas
	}
	s := d.Status
	switch {
	case s.ObservedGeneration < d.Generation:
		return "its last change has not begun yet"
	case s.UpdatedReplicas < want || s.AvailableReplicas < want:
		return fmt.Sprintf("%d of %d run, %d of them new", s.AvailableReplicas, want, s.UpdatedReplicas)
	case s.Replicas > s.UpdatedReplicas:
		// An old pod serves while the new one does not get ready.
		return fmt.Sprintf("%d of the old version still run beside the new one", s.Replicas-s.UpdatedReplicas)
	}
	return ""
}

func DaemonSetProblem(d appsv1.DaemonSet) string {
	s := d.Status
	switch {
	case s.ObservedGeneration < d.Generation:
		return "its last change has not begun yet"
	case s.NumberAvailable < s.DesiredNumberScheduled || s.UpdatedNumberScheduled < s.DesiredNumberScheduled:
		return fmt.Sprintf("%d of %d run, %d of them new", s.NumberAvailable, s.DesiredNumberScheduled, s.UpdatedNumberScheduled)
	}
	return ""
}

// checkReady reports the Ready condition of any resource that has one.
func checkReady(ctx context.Context, rd client.Reader, id string, gvk schema.GroupVersionKind, ns, name string) Result {
	r := Result{ID: id, Layer: Platform, Component: name, Grace: 10 * time.Minute}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	if err := rd.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, u); err != nil {
		r.Severity, r.Detail = Fail, err.Error()
		return r
	}
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, raw := range conds {
		cond, _ := raw.(map[string]any)
		if cond["type"] == "Ready" {
			if cond["status"] == "True" {
				r.Severity, r.Detail = OK, gvk.Kind+" "+name
				return r
			}
			r.Severity, r.Detail = Fail, fmt.Sprintf("%s %s: %v", gvk.Kind, name, cond["message"])
			if cell.RanFull(u) {
				r.Detail = gvk.Kind + " " + name + ": " + StoppedFull(ctx, rd)
			}
			return r
		}
	}
	r.Severity, r.Detail = Fail, gvk.Kind+" "+name+": no Ready condition yet"
	return r
}

// checkPlatformDB checks the platform database (E-537): down when no
// instance serves, worth knowing when its standby is missing or its backup
// fails.
func checkPlatformDB(ctx context.Context, rd client.Reader) []Result {
	r := Result{ID: "platform-db", Layer: Platform, Component: "cell-db", Grace: 10 * time.Minute}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"})
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: "cell-db"}, u); err != nil {
		r.Severity, r.Detail = Fail, "the platform database is not there: "+err.Error()
		return []Result{r}
	}
	want, _, _ := unstructured.NestedInt64(u.Object, "spec", "instances")
	ready, _, _ := unstructured.NestedInt64(u.Object, "status", "readyInstances")
	_, why := condition(u, "Ready")
	if cell.RanFull(u) {
		why = StoppedFull(ctx, rd)
	}
	switch {
	case ready < 1:
		r.Severity, r.Detail = Fail, "no instance of the platform database serves: "+why
	case ready < want:
		r.Severity, r.Detail = Warn, fmt.Sprintf("%d of %d instances of the platform database run: without its standby, a lost primary stops changes until it is back (%s)", ready, want, why)
	default:
		r.Severity, r.Detail = OK, fmt.Sprintf("platform database, %d instances", ready)
	}
	return append([]Result{r}, checkArchive(ctx, rd, u, "platform-db-backup", "the platform's records")...)
}

// checkAccountsBackup checks that everyone's account, password and second
// factor reaches the backup target (E-871). Whether the database serves is
// check identity-db.
func checkAccountsBackup(ctx context.Context, rd client.Reader) []Result {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"})
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: "identity-db"}, u); err != nil {
		return nil // check identity-db says so
	}
	return checkArchive(ctx, rd, u, "identity-db-backup", "the accounts and passwords")
}

// checkArchive checks the archive of a database of the platform; what names
// what it holds. Without a base backup it restores nothing, however well
// the changes since reach it.
func checkArchive(ctx context.Context, rd client.Reader, u *unstructured.Unstructured, id, what string) []Result {
	plugins, _, _ := unstructured.NestedSlice(u.Object, "spec", "plugins")
	r := Result{ID: id, Layer: Platform, Component: u.GetName(), Severity: OK, Detail: what + " are archived", Grace: time.Hour}
	if len(plugins) == 0 {
		paused := cell.PausedAt(u)
		if paused.IsZero() {
			return nil // no backup target yet: CheckBackupTarget says so
		}
		r.Severity, r.Notify = Warn, true
		r.Detail = what + " are not saved outside the cell since " + paused.UTC().Format(cell.Stamp) + ": the backup target took nothing, and what waited for it filled the database's room. It goes on by itself once the target passes its check"
		return []Result{r}
	}
	archiver, _ := plugins[0].(map[string]any)
	archive, _, _ := unstructured.NestedString(archiver, "parameters", "serverName")
	store := &unstructured.Unstructured{}
	store.SetGroupVersionKind(schema.GroupVersionKind{Group: "barmancloud.cnpg.io", Version: "v1", Kind: "ObjectStore"})
	err := rd.Get(ctx, client.ObjectKey{Namespace: u.GetNamespace(), Name: u.GetName() + "-backup"}, store)
	archives, why := condition(u, "ContinuousArchiving")
	last, failed := condition(u, "LastBackupSucceeded")
	switch {
	case archives == "False":
		r.Severity, r.Detail = Warn, what+" do not reach the backup target: "+why
	case client.IgnoreNotFound(err) != nil:
		r.Severity, r.Detail = Warn, "the backup of "+what+" cannot be read: "+err.Error()
	case !cell.ArchiveHoldsBase(store, archive):
		r.Severity, r.Detail = Warn, "the backup target holds no full copy of "+what+" yet, so they could not be restored"
		if last == "False" {
			r.Detail += ": " + failed
		}
	case last == "False":
		r.Severity, r.Detail = Warn, "the last base backup of "+what+" failed: "+failed
	}
	r.Notify = r.Severity == Warn
	return []Result{r}
}

// condition is a condition's status and message; both are empty without it.
func condition(u *unstructured.Unstructured, t string) (status, message string) {
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, raw := range conds {
		if c, _ := raw.(map[string]any); c["type"] == t {
			return fmt.Sprint(c["status"]), fmt.Sprint(c["message"])
		}
	}
	return "", ""
}

func CheckStorage(ctx context.Context, rd client.Reader, cfg cell.Config) Result {
	r := Result{ID: "storage", Layer: Platform, Component: "storage"}
	var classes storagev1.StorageClassList
	if err := rd.List(ctx, &classes); err != nil {
		r.Severity, r.Detail = Fail, err.Error()
		return r
	}
	def := ""
	for _, sc := range classes.Items {
		if sc.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" {
			def = sc.Name
		}
	}
	if def == "" {
		r.Severity, r.Detail = Fail, "no default StorageClass"
		return r
	}
	snap := &unstructured.UnstructuredList{}
	snap.SetGroupVersionKind(schema.GroupVersionKind{Group: "snapshot.storage.k8s.io", Version: "v1", Kind: "VolumeSnapshotClassList"})
	err := rd.List(ctx, snap)
	if err != nil && !meta.IsNoMatchError(err) {
		r.Severity, r.Detail = Fail, "list VolumeSnapshotClasses: "+err.Error()
		return r
	}
	switch {
	case len(snap.Items) > 0:
		r.Severity, r.Detail = OK, def+", snapshots via "+snap.Items[0].GetName()
	case cfg.Storage == "local-path":
		r.Severity, r.Detail = Warn, def+", no snapshots (local cell)"
	default:
		r.Severity, r.Detail = Fail, def+", no VolumeSnapshotClass"
	}
	return r
}

// checkVolumes reports Longhorn volumes that lost a replica (degraded) or all
// of them (faulted). It rebuilds the one and brings the other back by itself
// within the grace, such as after its own restart.
func checkVolumes(ctx context.Context, rd client.Reader) Result {
	r := Result{ID: "volumes", Layer: Platform, Component: "longhorn", Severity: OK}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "VolumeList"})
	if err := rd.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		r.Severity, r.Detail = Fail, err.Error()
		return r
	}
	var faulted, degraded []string
	for _, v := range list.Items {
		switch robustness, _, _ := unstructured.NestedString(v.Object, "status", "robustness"); robustness {
		case "faulted":
			faulted = append(faulted, v.GetName())
		case "degraded":
			degraded = append(degraded, v.GetName())
		}
	}
	switch {
	case len(faulted) > 0:
		r.Severity, r.Detail, r.Grace = Fail, "faulted: "+summary(faulted), 3*time.Minute
		if len(degraded) > 0 {
			r.Detail += "; degraded: " + summary(degraded)
		}
	case len(degraded) > 0:
		r.Severity, r.Detail, r.Grace = Fail, "degraded: "+summary(degraded), 15*time.Minute
	default:
		r.Detail = cell.Count(len(list.Items), "volume") + " healthy"
	}
	return r
}

// noTarget starts the detail of a cell without a place for its backups.
const noTarget = "not configured"

func CheckBackupTarget(ctx context.Context, rd client.Reader) Result {
	r := Result{ID: "backup-target", Layer: Platform, Component: "backups"}
	var s corev1.Secret
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, &s); client.IgnoreNotFound(err) != nil {
		r.Severity, r.Detail = Fail, err.Error()
		return r
	}
	// The secret exists from the install on; a target only once it has one.
	t := cell.DescribeBackupTarget(s.Data)
	if !t.Configured {
		r.Severity, r.Detail = Warn, noTarget+" (console: Backups, or CELL_BACKUP_S3_*)"
		return r
	}
	r.Severity, r.Detail = OK, t.Where
	// The operator checks the target in use every hour (E-262). A failed
	// check is checked again within minutes: one failure alone mails nobody.
	st, err := cell.ReadBackupTarget(ctx, rd)
	if err != nil {
		r.Severity, r.Detail = Fail, err.Error()
		return r
	}
	if c := st.Recheck; c != nil && c.State == cell.CheckFailed && c.Target == t.Where {
		why, raw, _ := strings.Cut(c.Message, cell.CauseDetails)
		r.Severity, r.Notify, r.Grace = Warn, true, 15*time.Minute
		means, paused := withoutTarget(ctx, rd)
		r.Detail = "the hourly check failed: " + strings.TrimSuffix(why, ".") + ". " + means
		if paused {
			r.Level = 1
		}
		if raw != "" {
			r.Detail += cell.CauseDetails + raw
		}
	} else if c != nil && c.Deletes != "" && c.Target == t.Where {
		r.ID, r.Severity, r.Notify = "backup-target/rule", Warn, true
		r.Detail = "The bucket " + c.Deletes + ", by a rule of its own. Every backup needs files older than that, so soon none can be restored. " +
			"Remove the rule at the provider, who may call it lifecycle or expiration, then make a new backup of every app. The cell removes old backups by itself"
	}
	return r
}

// withoutTarget says what a backup target that fails means for the cell now:
// since when nothing new is saved, and whose database paused its archive to
// keep running (E-1050), if any. What cannot be read stays out.
func withoutTarget(ctx context.Context, rd client.Reader) (means string, stopped bool) {
	var backups cellv1.BackupList
	var apps cellv1.AppList
	_, _ = rd.List(ctx, &backups), rd.List(ctx, &apps)
	var newest time.Time
	for _, b := range backups.Items {
		if at := b.Status.CompletedAt; b.Status.Phase == cellv1.RunCompleted && at != nil && at.After(newest) {
			newest = at.Time
		}
	}
	says := "No new backup is made until it works again"
	if !newest.IsZero() {
		says += "; the newest is from " + newest.UTC().Format(cell.Stamp)
	}
	var paused []string
	for _, db := range databases(ctx, rd) {
		if !cell.PausedAt(&db).IsZero() {
			paused = append(paused, databaseOf(&db, apps.Items))
		}
	}
	if len(paused) == 0 {
		return says + ".", false
	}
	names := cell.AndList(paused)
	if len(paused) > 3 {
		names = summary(paused)
	}
	return says + ". To keep running, the cell no longer collects each change in " + names +
		" for it: until it works again they go back to the newest backup only, not to a minute after it. That comes back by itself.", true
}

// databases are the clusters of the cell's PostgreSQL databases, none while
// they cannot be read.
func databases(ctx context.Context, rd client.Reader) []unstructured.Unstructured {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "ClusterList"})
	_ = rd.List(ctx, list)
	return list.Items
}

// databaseOf names a database by what it is of.
func databaseOf(db *unstructured.Unstructured, apps []cellv1.App) string {
	name, ok := strings.CutPrefix(db.GetNamespace(), "app-")
	if !ok {
		if db.GetName() == "identity-db" {
			return "the accounts"
		}
		return "the platform itself"
	}
	for _, a := range apps {
		if a.Name == name {
			return cmp.Or(a.Spec.Title, name)
		}
	}
	return name
}

// checkVersions warns of the databases that did not get to their new major
// version (E-1431). They run on the one before, with all they hold.
func checkVersions(ctx context.Context, rd client.Reader) []Result {
	var apps cellv1.AppList
	var of []string
	for _, db := range databases(ctx, rd) {
		if _, _, why := cell.HeldVersion(&db); why != cell.HeldFailed {
			continue
		}
		if len(of) == 0 {
			_ = rd.List(ctx, &apps)
		}
		of = append(of, databaseOf(&db, apps.Items))
	}
	if len(of) == 0 {
		return nil
	}
	return []Result{{ID: "database-version", Layer: Platform, Component: "databases", Severity: Warn, Notify: true,
		Detail: "The new version of the database did not take the data of " + summary(of) + ". They run on the version before, and nothing is lost. The cell tries again with its next update, or after a week."}}
}

// checkLogs warns when what people change in apps does not reach the backup
// target though that answers (E-1050): one warning for all of them, as they
// share the way there. While the target fails, its own warning says so.
func checkLogs(ctx context.Context, rd client.Reader, apps []cellv1.App, st cell.BackupTarget, now time.Time) []Result {
	var of []string
	var first time.Time
	raw := ""
	for _, db := range databases(ctx, rd) {
		since := cell.StalledSince(&db)
		if since.IsZero() || !strings.HasPrefix(db.GetNamespace(), "app-") || now.Sub(since) < cell.StalledAfter || !st.Answered(since) {
			continue
		}
		of = append(of, databaseOf(&db, apps))
		if first.IsZero() || since.Before(first) {
			first = since
			_, raw = condition(&db, "ContinuousArchiving")
		}
	}
	if len(of) == 0 {
		return nil
	}
	return []Result{{ID: "backup/log", Layer: Platform, Component: "backups", Severity: Warn, Notify: true,
		Detail: "the backup target answers, but not everything arrives: What people changed in " + summary(of) + " since " + first.UTC().Format(cell.Stamp) + " is not saved outside the cell." + cell.CauseDetails + raw}}
}

// checkBackups warns of each app whose scheduled backup did not come in
// time or whose last backup failed (E-262). Without a target the
// backup-target check warns; personal apps have no backups (E-189).
func checkBackups(ctx context.Context, rd client.Reader, now time.Time) []Result {
	var s corev1.Secret
	var apps cellv1.AppList
	var backups cellv1.BackupList
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, &s)
	if apierrors.IsNotFound(err) || err == nil && !cell.DescribeBackupTarget(s.Data).Configured {
		return nil
	}
	// While a target is checked and switched, the apps' first backups on
	// it are still to come (they start before the check ends): what is
	// open stays, nothing opens.
	var st cell.BackupTarget
	if err == nil {
		st, err = cell.ReadBackupTarget(ctx, rd)
	}
	if err == nil && st.Check != nil && st.Check.State == cell.CheckRunning {
		return []Result{{ID: "backups", Layer: Platform, Component: "backups", Severity: OK, Detail: "the backup target changes", Keep: []string{"backup/"}}}
	}
	if err == nil {
		err = errors.Join(rd.List(ctx, &apps), rd.List(ctx, &backups))
	}
	if err != nil {
		return []Result{{ID: "backups", Layer: Platform, Component: "backups", Severity: Warn, Detail: "reading the backups: " + err.Error(),
			Keep: []string{"backup/"}}}
	}
	out := append(checkPlaces(st, now), checkLogs(ctx, rd, apps.Items, st, now)...)
	for i := range apps.Items {
		a := &apps.Items[i]
		interval := cellv1.BackupInterval(a.Spec.Backup.Schedule)
		if interval == 0 || !a.Backed() || !a.DeletionTimestamp.IsZero() {
			continue
		}
		h := cellv1.BackupHealthOf(a, backups.Items, now)
		var detail string
		switch h.State {
		case cellv1.BackupFailed:
			detail = "the last backup failed: " + cmp.Or(h.Ended.Status.Message, "no reason given")
			if h.Ended.Spec.Reason == cellv1.BackupRetry {
				detail = "the last backup failed, also when tried again: " + cmp.Or(h.Ended.Status.Message, "no reason given")
			}
		case cellv1.BackupNone:
			detail = "no backup yet, installed " + a.CreationTimestamp.UTC().Format(cell.Stamp)
		case cellv1.BackupLate:
			detail = fmt.Sprintf("the last backup is from %s; the schedule is %s", h.Last.Status.CompletedAt.UTC().Format(cell.Stamp), cmp.Or(a.Spec.Backup.Schedule, "daily"))
		default:
			continue
		}
		// A backup that runs or waits may still come, unless it takes
		// longer than the schedule allows.
		hold := h.Running != nil && now.Sub(h.Running.CreationTimestamp.Time) < interval+cellv1.BackupSlack
		// A failed backup the operator tries again first (E-265).
		hold = hold || h.State == cellv1.BackupFailed && h.Ended.Spec.Reason != cellv1.BackupRetry &&
			now.Sub(h.Ended.Status.CompletedAt.Time) < cellv1.BackupRetryAfter+5*time.Minute
		out = append(out, Result{ID: "backup/app-" + a.Name, Layer: App, Component: a.Name, Severity: Warn, Detail: detail, Hold: hold, Notify: true})
	}
	// A backup that did not come back as a working app (E-275); the next
	// test that passes clears it.
	for i := range apps.Items {
		if a := &apps.Items[i]; a.Status.RestoreTest != nil && !a.Status.RestoreTest.Passed && a.Backed() && a.DeletionTimestamp.IsZero() {
			detail := "the restore test of backup " + a.Status.RestoreTest.Backup + " failed: " + a.Status.RestoreTest.Message
			// The next copy mends what is damaged there (E-1064).
			if cell.FilesNotBack(a.Status.RestoreTest) {
				detail = strings.Replace(detail, cell.CauseDetails, ". The app and its data are fine. The cell makes a new backup now, repairs with it what is damaged at the backup target, and tries it out again within a day"+cell.CauseDetails, 1)
			}
			out = append(out, Result{ID: "restore-test/app-" + a.Name, Layer: App, Component: a.Name, Severity: Warn, Notify: true, Detail: detail})
		}
	}
	// One nobody could try out for weeks is no backup to rely on (E-1051).
	for i := range apps.Items {
		a := &apps.Items[i]
		since, held := a.CreationTimestamp, a.Status.RestoreTestHeld
		if t := a.Status.RestoreTest; t != nil {
			since = t.At
		}
		if held == nil || !a.Backed() || !a.DeletionTimestamp.IsZero() || now.Sub(since.Time) < untestedFor || a.Status.RestoreTest != nil && !a.Status.RestoreTest.Passed {
			continue
		}
		out = append(out, Result{ID: "restore-test/held-" + a.Name, Layer: App, Component: a.Name, Severity: Warn, Notify: true,
			Detail: "No backup of it could be tried out since " + since.UTC().Format(cell.Stamp) + ": " + strings.TrimSuffix(held.Message, ".") + ". The cell tries again every day. If room is what is missing, one more machine gives it"})
	}
	out = append(out, checkMailBackup(ctx, rd, now)...)
	return append(out, checkNamesBackup(ctx, rd, now)...)
}

// checkPlaces warns of each place that has lacked a backup for more than
// a day (E-570): the cell holds fewer copies than the admin set. While
// the target fails its check, its own warning says why none is copied.
func checkPlaces(st cell.BackupTarget, now time.Time) []Result {
	if st.Fails() {
		return nil
	}
	var out []Result
	for _, p := range st.Places {
		since := p.LateSince(now)
		if since.IsZero() {
			continue
		}
		title := cmp.Or(p.Title, p.Name)
		detail := "the copy to " + title + " lacks the backups since " + since.UTC().Format(cell.Stamp)
		if c := p.Copy; c != nil && c.State == cell.CopyFailed {
			detail += "; its last copy failed: " + cmp.Or(c.Message, "no reason given")
		} else if c == nil || c.Copied == nil {
			detail = "the copy to " + title + " holds no backup yet, added " + p.Added.UTC().Format(cell.Stamp)
		}
		// A copy that runs may still bring it up to date.
		hold := p.Copy != nil && p.Copy.State == cell.CopyRunning
		out = append(out, Result{ID: "backup/place-" + p.Name, Layer: Platform, Component: "backups", Severity: Warn, Detail: detail, Hold: hold, Notify: true})
	}
	return out
}

// checkNamesBackup warns when the naming service's zone went into no backup
// for more than a day (E-443). Its Jobs are the state: none while the cell
// runs no naming service or has no backup target.
func checkNamesBackup(ctx context.Context, rd client.Reader, now time.Time) []Result {
	var jobs batchv1.JobList
	if err := rd.List(ctx, &jobs, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": cell.NamesBackupJob}); err != nil {
		return []Result{{ID: "backup/names", Layer: Platform, Component: "names", Severity: Warn, Detail: "reading the naming service's backups: " + err.Error()}}
	}
	// Since the first copy, the copy that worked last.
	var since, first time.Time
	failed := ""
	for _, j := range jobs.Items {
		if first.IsZero() || j.CreationTimestamp.Time.Before(first) {
			first = j.CreationTimestamp.Time
		}
		if j.Status.Succeeded > 0 && j.Status.CompletionTime != nil && j.Status.CompletionTime.After(since) {
			since = j.Status.CompletionTime.Time
		} else if j.Status.Failed > 0 {
			failed = j.Name
		}
	}
	if since.IsZero() {
		since = first
	}
	if len(jobs.Items) == 0 || now.Sub(since) < 26*time.Hour {
		return nil
	}
	detail := "the naming service's zone went into no backup since " + since.UTC().Format(cell.Stamp)
	if failed != "" {
		detail += "; Job " + failed + " in cell-system says why"
	}
	return []Result{{ID: "backup/names", Layer: Platform, Component: "names", Severity: Warn, Detail: detail, Notify: true}}
}

// checkNamesAddress warns when the naming service has not taken the cell's
// address for more than a day (E-449): once its zone is lost or the cell
// moves, the cell's names lead nowhere or to another's machine.
func checkNamesAddress(ctx context.Context, rd client.Reader, now time.Time) []Result {
	r := Result{ID: "names-address", Layer: Platform, Component: "names", Severity: Warn}
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.NamesAddressStatus}, &cm)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		r.Detail = "reading what the naming service took: " + err.Error()
		return []Result{r}
	}
	if held, err := time.Parse(time.RFC3339, cm.Data[cell.NamesHeld]); err == nil {
		r.ID, r.Notify = "names/held", true
		r.Detail = "the cell moved: another server holds its name since " + held.UTC().Format(cell.Stamp) +
			". End this one: sudo cell-remove --purge on its first machine. To stay here instead, run on its first machine " +
			"sudo k3s kubectl -n " + cell.SystemNamespace + " delete configmap " + cell.NamesAddressStatus +
			" and it takes its name back within ten minutes"
		return []Result{r}
	}
	// Since the first try, the address it took last.
	since, err := time.Parse(time.RFC3339, cm.Data["at"])
	if err != nil {
		since = cm.CreationTimestamp.Time
	}
	if now.Sub(since) < 26*time.Hour {
		return nil
	}
	r.Notify = true
	r.Detail = "the naming service did not take the cell's address since " + since.UTC().Format(cell.Stamp) + "; it takes the cell's name away after 30 days"
	if e := cm.Data["error"]; e != "" {
		r.Detail += "; " + e
	}
	return []Result{r}
}

// platformNotLoaded is how many times in a row an update of the platform may
// not even begin before a person hears of it: each try is a night.
const platformNotLoaded = 3

// checkPlatformUpdate warns when an update of the platform failed and going
// back failed too (E-750): the machine keeps trying, and a person should
// know before the apps' next night. It warns too when the updates do not even
// begin any more (E-1052): the cell runs, but no fix reaches it.
func checkPlatformUpdate(ctx context.Context, rd client.Reader) []Result {
	r := Result{ID: "platform-update", Layer: Platform, Component: "updates", Severity: Warn}
	u, err := cell.ReadPlatformUpdate(ctx, rd)
	if err != nil {
		r.Detail = "reading how the platform's update went: " + err.Error()
		return []Result{r}
	}
	r.Notify = true
	if u.Result == nil || u.Result.State != cell.PlatformStuck {
		n := slices.IndexFunc(u.State.History, func(h cell.PlatformUpdateResult) bool { return h.State != cell.PlatformNotLoaded })
		if n < 0 {
			n = len(u.State.History)
		}
		if n < platformNotLoaded || u.Wish.Hold {
			return nil
		}
		last := u.State.History[0]
		if last.Error == cell.PlatformHangs {
			r.Detail = fmt.Sprintf("the platform's update did not finish, %d times in a row. The last one, to %s: %s. It is stopped after 6 hours and goes on by itself from where it was. "+
				"sudo tail /var/log/cell-install.log on the first machine shows what it waits for", n, last.Version, last.Error)
			return []Result{r}
		}
		next := "The first machine has to reach github.com and ghcr.io: sudo journalctl -u cell-update on it says more"
		switch {
		case strings.Contains(last.Error, "free on its disk"):
			next = "Free room on the first machine or give it a larger disk: Machines shows what fills it"
		case strings.Contains(last.Error, cell.PlatformNoTimer):
			next = "Switch it on, on the first machine: sudo systemctl enable --now cell-update.timer"
		}
		r.Detail = fmt.Sprintf("the platform's update did not even begin, %d times in a row. The last one, to %s: %s. Everything runs on %s as before, and it tries again every night. %s",
			n, last.Version, strings.TrimSuffix(last.Error, "."), last.From, next)
		return []Result{r}
	}
	r.Detail = "the platform's update to " + u.Result.Version + " failed, and so did going back to " + u.Result.From + ": " + u.Result.Error +
		". The first machine tries again every hour; sudo journalctl -u cell-update on it says more"
	return []Result{r}
}

// runsWithin is how long a backup, a restore, an export or a change may run:
// each copy in one has 12 hours, and a change that goes back makes two.
const runsWithin = 36 * time.Hour

// checkRuns warns of what began and does not end (E-1243): the platform's
// updates and the tests of the backups wait for it, unseen.
func checkRuns(ctx context.Context, rd client.Reader, now time.Time) []Result {
	r := Result{ID: "runs", Layer: Platform, Component: "operator", Severity: Warn}
	var changes cellv1.ChangeRequestList
	var backups cellv1.BackupList
	var restores cellv1.RestoreList
	var exports cellv1.ExportList
	if err := errors.Join(rd.List(ctx, &changes), rd.List(ctx, &backups), rd.List(ctx, &restores), rd.List(ctx, &exports)); err != nil {
		r.Detail = "reading what runs: " + err.Error()
		return []Result{r}
	}
	var long []string
	add := func(phase cellv1.RunPhase, since *metav1.Time, what, message string) {
		if phase == cellv1.RunRunning && since != nil && now.Sub(since.Time) > runsWithin {
			long = append(long, what+" since "+since.UTC().Format(cell.Stamp)+" ("+cmp.Or(message, "no news")+")")
		}
	}
	for _, c := range changes.Items {
		add(c.Status.Phase, c.Status.StartedAt, "change "+c.Name+" of "+c.Spec.App, c.Status.Message)
	}
	for _, b := range backups.Items {
		add(b.Status.Phase, b.Status.StartedAt, "backup "+b.Name+" of "+b.Spec.App, b.Status.Message)
	}
	for _, x := range restores.Items {
		add(x.Status.Phase, x.Status.StartedAt, "restore "+x.Name+" of "+x.Spec.App, x.Status.Message)
	}
	for _, e := range exports.Items {
		add(e.Status.Phase, e.Status.StartedAt, "export "+e.Name, e.Status.Message)
	}
	if len(long) == 0 {
		return nil
	}
	r.Notify = true
	r.Detail = "still running: " + strings.Join(long, "; ") + ". The platform's updates and the tests of the backups wait for it"
	return []Result{r}
}

// ScheduledExport is the reason of an export the schedule made (E-507).
const ScheduledExport = "scheduled"

// ExportTries is how often a scheduled export is tried, a day apart, before it
// waits for the next period and the admins hear of it.
const ExportTries = 3

// ScheduledExports are the complete exports of the schedule, and those that
// failed since the last of them, the newest first.
func ScheduledExports(all []cellv1.Export) (failed, complete []cellv1.Export) {
	made := slices.DeleteFunc(slices.Clone(all), func(e cellv1.Export) bool { return e.Spec.Reason != ScheduledExport })
	slices.SortStableFunc(made, func(a, b cellv1.Export) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	for _, e := range made {
		switch {
		case e.Status.Phase == cellv1.RunCompleted:
			complete = append(complete, e)
		case e.Status.Phase == cellv1.RunFailed && len(complete) == 0:
			failed = append(failed, e)
		}
	}
	return failed, complete
}

// checkExports warns once the scheduled exports fail one after the other: the
// company counts on them as its way out of the cell, and nobody looks at them.
func checkExports(ctx context.Context, rd client.Reader) []Result {
	r := Result{ID: "exports", Layer: Platform, Component: "backups", Severity: Warn}
	var all cellv1.ExportList
	if err := rd.List(ctx, &all); err != nil {
		r.Detail = "reading the exports: " + err.Error()
		return []Result{r}
	}
	failed, complete := ScheduledExports(all.Items)
	if len(failed) < ExportTries {
		return nil
	}
	var lack []string
	for _, a := range failed[0].Status.Apps {
		if a.Phase != cellv1.RunCompleted {
			lack = append(lack, cmp.Or(a.Title, a.Name)+" ("+cmp.Or(a.Message, "no news")+")")
		}
	}
	for _, p := range failed[0].Status.Parts {
		if p.Phase != cellv1.RunCompleted {
			lack = append(lack, p.Name+" ("+cmp.Or(p.Message, "no news")+")")
		}
	}
	last := "There is no complete one yet"
	if len(complete) > 0 {
		last = "The last complete one is of " + complete[0].CreationTimestamp.UTC().Format(cell.Stamp) + " and stays"
	}
	r.Notify = true
	r.Detail = "the last exports by the schedule came out incomplete. The newest one lacks: " + cmp.Or(strings.Join(lack, "; "), failed[0].Status.Message) + ". " + last
	return []Result{r}
}

// checkMailPause warns once the own mail server has put other servers'
// mail off for a day (E-630): a move is done by then, or forgotten, and
// some senders give up after a day.
func checkMailPause(ctx context.Context, rd client.Reader, now time.Time) []Result {
	r := Result{ID: "mail/paused", Layer: Platform, Component: "mail", Severity: Warn}
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &cm); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		r.Detail = "reading whether mail is paused: " + err.Error()
		return []Result{r}
	}
	since, err := time.Parse(time.RFC3339, cm.Data[cell.OwnMailPaused])
	if err != nil || now.Sub(since) < 24*time.Hour {
		return nil
	}
	r.Notify = true
	r.Detail = "mail from outside waits at its senders since the final export of " + since.UTC().Format(cell.Stamp) +
		", and senders give up after a few days, some after one: finish the move, or take mail again on the mail page"
	return []Result{r}
}

// checkDNSRecords warns when the cell could not read or set its records
// at a connected zone in its last run (E-538), and tells of changes that
// wait for a person.
func checkDNSRecords(ctx context.Context, rd client.Reader) []Result {
	_, run, err := dnszone.LoadStatus(ctx, rd)
	if err != nil {
		return []Result{{ID: "dns-records", Layer: Platform, Component: "dns", Severity: Warn, Detail: "reading the DNS records' status: " + err.Error()}}
	}
	if run == nil {
		return nil
	}
	var out []Result
	if n := len(run.Failed); n > 0 {
		f := run.Failed[0]
		out = append(out, Result{ID: "dns-records", Layer: Platform, Component: "dns", Severity: Warn, Notify: true,
			Detail: fmt.Sprintf("the cell could not set %d of its records at its DNS, first %s %s in %s: %s", n, f.Type, f.Name, f.Zone, f.Error)})
	}
	if run.Waiting > 0 {
		out = append(out, Result{ID: "dns-records/waiting", Layer: Platform, Component: "dns", Severity: Warn,
			Detail: fmt.Sprintf("%d DNS records wait for an admin: they replace what someone else set, or add a new app's domain", run.Waiting)})
	}
	return out
}

// untestedFor is how long an app's backups may go without a restore test
// that could run: four of them, one a week.
const untestedFor = 28 * 24 * time.Hour

// checkMailBackup warns when the mailboxes went into no backup for more
// than a day (E-276): the upload failed or the server wrote no copy. And
// when the target gave a part of the copies back damaged (E-1051).
func checkMailBackup(ctx context.Context, rd client.Reader, now time.Time) []Result {
	var server appsv1.Deployment
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}, &server)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err == nil {
		err = rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailBackupStatus}, &cm)
	}
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return []Result{{ID: "backup/mail", Layer: Platform, Component: "mail", Severity: Warn, Detail: "reading the mail backup: " + err.Error()}}
	}
	st := cell.ReadMailBackup(cm.Data)
	// Since the first upload, the upload that worked last.
	since := st.At
	if since.IsZero() {
		since = cm.CreationTimestamp.Time
	}
	// Stopped, it holds nothing to back up (E-797).
	if server.Spec.Replicas != nil && *server.Spec.Replicas == 0 {
		return nil
	}
	if at, err := time.Parse(time.RFC3339, server.Annotations[cell.MailAwake]); err == nil && at.After(since) {
		since = at
	}
	var out []Result
	if st.Damage != "" {
		out = append(out, Result{ID: "backup/mail-damaged", Layer: Platform, Component: "mail", Severity: Warn, Notify: true,
			Detail: "The cell read back a part of the mail copies, twice, and the backup target gave back something else than it was given. " +
				"The mailboxes themselves are fine. The cell repairs the damage with its copy of the next night; what only older copies held stays damaged until they expire. " +
				"If it comes back, the storage there is failing: set another place for the backups, and the cell writes a whole new copy there." +
				cell.CauseDetails + st.Damage})
	}
	if now.Sub(since) < 26*time.Hour {
		return out
	}
	detail := "the mailboxes went into no backup since " + since.UTC().Format(cell.Stamp)
	if st.Error != "" {
		detail += ": " + st.Error
	}
	return append(out, Result{ID: "backup/mail", Layer: Platform, Component: "mail", Severity: Warn, Detail: detail, Notify: true})
}

// Status is what the operator keeps of its last check.
type Status struct {
	// State is ok; degraded once a failure outlasted its grace; planned
	// while planned work holds a failure and none counts (E-421).
	State   string    `json:"state"`
	Checked time.Time `json:"checked"`
	// Since is, while the cell is degraded, when it became so: the start
	// of the incident, however its findings change.
	Since    time.Time `json:"since,omitzero"`
	Findings []Finding `json:"findings"`
}

// Finding is a check that did not pass, since when, and whether it
// outlasted its grace (Confirmed): only then it degrades the cell.
type Finding struct {
	Result
	Since     time.Time `json:"since"`
	Confirmed bool      `json:"confirmed"`
	// Task is the diagnose task the operator opened for the warning, or
	// the one it joined (E-460). It stays with the finding while it lasts.
	Task string `json:"task,omitempty"`
	// Warned is what became of that task's mail, once it is decided: when
	// it went out, or why none did (E-82).
	Warned string `json:"warned,omitempty"`
	// Told is the level people were told of, and Again when they were last
	// told that it lasts (E-1054). Worse is since when its level is higher.
	Told  int       `json:"told,omitempty"`
	Again time.Time `json:"again,omitzero"`
	Worse time.Time `json:"worse,omitzero"`
	// GoneSince is since when nothing of it runs, which may be later than Since:
	// a rollout that is stuck has the old version run for as long as it can.
	GoneSince time.Time `json:"goneSince,omitzero"`
}

// GotWorse: people were told of it when it was not as bad yet, and that
// lasted its grace, as its first warning had to.
func (f Finding) GotWorse(now time.Time) bool {
	return f.Level > f.Told && !f.Worse.IsZero() && now.Sub(f.Worse) >= f.Grace && f.Warned != "" && f.Planned == ""
}

// RemindAfter is how long people are left alone with what lasts.
const RemindAfter = 7 * 24 * time.Hour

// Remind: it puts data, or the way to the cell, at risk, and nobody has been
// told so for a week. A warning that found every admin in their quiet hours
// told nobody.
func (f Finding) Remind(now time.Time) bool {
	kind, _, _ := strings.Cut(f.ID, "/")
	switch {
	case f.Planned != "" || !f.Notify && !f.Confirmed:
		return false
	case kind == "disk" || kind == "system-disk":
		// Before its line it only fills up: nothing is refused yet.
		if f.Level == 0 && !f.Confirmed {
			return false
		}
	case !DataAtRisk(f.ID) && kind != "cert" && kind != "names-address":
		return false
	}
	told := f.Since
	if at, err := time.Parse(time.RFC3339, f.Warned); err == nil {
		told = at
	}
	if f.Again.After(told) {
		told = f.Again
	}
	return now.Sub(told) >= RemindAfter || f.Again.IsZero() && f.Warned == Asleep
}

// Asleep is the mark of a warning that could wait and found every admin with
// an address in their quiet hours (E-554): the console holds it.
const Asleep = "nobody: every admin is in their quiet hours"

const (
	StateOK       = "ok"
	StateDegraded = "degraded"
	StatePlanned  = "planned"
)

// Track turns a check's results into the status, keeping each finding's
// start from the status before while its severity stays: a cordoned
// machine that goes down for its reboot gets its grace. A failure planned
// work held starts afresh once the work ends: a machine back from it gets
// its grace too (E-421).
func Track(prev Status, results []Result, now time.Time) Status {
	since := map[string]time.Time{}
	// What was open before, and the task it has: a pause in the checks (an
	// operator update) does not make it a new incident.
	open := map[string]Finding{}
	// After a pause in the checks nobody knows how long a failure lasted.
	fresh := now.Sub(prev.Checked) <= StaleAfter
	for _, f := range prev.Findings {
		open[f.ID] = f
		// A warning degrades nothing: it keeps its start (E-260).
		if fresh || f.Severity == Warn {
			since[sinceKey(f.Result)] = f.Since
		}
	}
	st := Status{State: StateOK, Checked: now, Findings: []Finding{}}
	checked := map[string]bool{}
	for _, r := range results {
		checked[r.ID] = true
	}
	for _, f := range prev.Findings {
		if !checked[f.ID] && slices.ContainsFunc(results, func(r Result) bool {
			return slices.ContainsFunc(r.Keep, func(p string) bool { return strings.HasPrefix(f.ID, p) })
		}) {
			f.Worse = time.Time{} // nobody looked, so whether it lasts counts anew
			st.Findings = append(st.Findings, f)
		}
	}
	for _, r := range results {
		was, wasOpen := open[r.ID]
		if r.Severity == OK || r.Hold && !wasOpen {
			continue
		}
		f := Finding{Result: r, Since: now, Task: was.Task, Warned: was.Warned, Told: was.Told, Again: was.Again}
		// A failure only reports show began with its report, not with
		// the check that read it.
		if !r.Seen.IsZero() {
			f.Since = r.Seen
		}
		if t, ok := since[sinceKey(r)]; ok {
			f.Since = t
		}
		if f.Level > f.Told {
			if f.Worse = was.Worse; f.Worse.IsZero() {
				f.Worse = now
			}
		}
		if r.Gone {
			if f.GoneSince = was.GoneSince; f.GoneSince.IsZero() || !fresh || was.Planned != r.Planned {
				f.GoneSince = now
			}
			f.Gone = now.Sub(f.GoneSince) >= r.Grace
		}
		f.Confirmed = r.Severity == Fail && r.Planned == "" && now.Sub(f.Since) >= r.Grace && (r.Seen.IsZero() || r.Seen.Sub(f.Since) >= r.Grace)
		switch {
		case f.Confirmed:
			st.State = StateDegraded
		case r.Severity == Fail && r.Planned != "" && st.State == StateOK:
			st.State = StatePlanned
		}
		st.Findings = append(st.Findings, f)
	}
	if st.State == StateDegraded {
		st.Since = now
		if fresh && prev.State == StateDegraded && !prev.Since.IsZero() {
			st.Since = prev.Since
		}
	}
	return st
}

// sinceKey is what keeps a finding's start: the same check with the same
// severity, held by planned work or not.
func sinceKey(r Result) string {
	k := r.ID + "/" + string(r.Severity)
	if r.Planned != "" {
		k += "/planned"
	}
	return k
}

// ConfigMap in the system namespace holds the operator's last Status.
const (
	ConfigMap = "cell-health"
	Key       = "status.json"
	// StaleAfter: a check older than this means the operator stopped
	// checking, and with it stopped healing.
	StaleAfter = 3 * time.Minute
)

// StaleID is the finding Load adds when the operator stopped checking.
const StaleID = "health-checks"

// Stale is whether the operator stopped checking the cell.
func (st Status) Stale() bool {
	return slices.ContainsFunc(st.Findings, func(f Finding) bool { return f.ID == StaleID })
}

// Load reads the operator's last Status as of now: a check that is stale
// or missing is a finding of its own, so a stopped operator never reads
// as a healthy cell.
func Load(ctx context.Context, rd client.Reader, now time.Time) (Status, error) {
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: ConfigMap}, &cm)
	if client.IgnoreNotFound(err) != nil {
		return Status{}, err
	}
	var st Status
	if raw := cm.Data[Key]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return Status{}, fmt.Errorf("read %s: %w", ConfigMap, err)
		}
	}
	if st.Findings == nil {
		st.Findings = []Finding{}
	}
	if age := now.Sub(st.Checked); age > StaleAfter {
		detail := "the operator has not checked the cell yet"
		if !st.Checked.IsZero() {
			detail = fmt.Sprintf("the operator last checked the cell %s ago", cell.Took(age.Round(time.Minute)))
		}
		st.State = StateDegraded
		st.Findings = append(st.Findings, Finding{Result: Result{ID: StaleID, Layer: Platform, Component: "operator",
			Severity: Fail, Detail: detail}, Since: st.Checked, Confirmed: true})
	}
	return st, nil
}
