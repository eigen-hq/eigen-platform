package health

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
)

// The default warnings (E-260): what IT hears of with no setup, each a
// warning that never degrades the cell. Each has a level that raises it
// and a lower one that clears it (Hold between the two), and the operator
// mails it once per incident.

// Query asks the cell's metrics store in PromQL for an instant answer; nil
// where the store cannot be reached (cellctl runs outside the cell).
type Query func(ctx context.Context, promql string) ([]cell.Series, error)

// StoreQuery asks the store at base (cell.MetricsURL if empty) and gives up
// after 20 seconds: a store that hangs does not stop the checks.
func StoreQuery(base string) Query {
	return func(ctx context.Context, q string) ([]cell.Series, error) {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return cell.QueryMetrics(ctx, base, "/api/v1/query", url.Values{"query": {q}})
	}
}

const (
	// storeTime is how long everything one look over the cell asks the store
	// may take together: past StaleAfter the whole cell reads as unwatched
	// (E-1054).
	storeTime = 30 * time.Second
	// storeGrace: a store that starts anew after an update answers sooner.
	storeGrace = 30 * time.Minute
)

// store shares storeTime among all that one look asks query, one question
// after the other: some checks ask two at once.
type store struct {
	query Query
	mu    sync.Mutex
	left  time.Duration
	// failed is why it did not answer, nil while it does.
	failed error
}

// errSlow: the store answers, but not all of one look's questions in storeTime.
var errSlow = fmt.Errorf("not all answers came within %s", cell.Took(storeTime))

func (s *store) ask(ctx context.Context, q string) ([]cell.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.left <= 0 {
		// No answer is no all-clear.
		s.failed = cmp.Or(s.failed, errSlow)
		return nil, s.failed
	}
	began := time.Now()
	ctx, cancel := context.WithTimeout(ctx, s.left)
	defer cancel()
	out, err := s.query(ctx, q)
	s.left -= time.Since(began)
	if err != nil {
		s.failed = err
	}
	return out, err
}

// result says that the store did not answer, for a while only to the
// console. What it alone shows stays as it is meanwhile.
func (s *store) result() []Result {
	if s.failed == nil {
		return nil
	}
	why, does := s.failed, "does not answer"
	if u := (*url.Error)(nil); errors.As(why, &u) {
		why = u.Err // without the question, which is long
	}
	if errors.Is(why, errSlow) {
		does = "answers too slowly"
	}
	return []Result{{ID: "metrics", Layer: Platform, Component: "metrics", Severity: Warn, Notify: true, Grace: storeGrace,
		Detail: "The store that keeps what the cell measures " + does + "." + cell.CauseDetails + why.Error(), Keep: []string{"memory/", "volume/", "pressure/"}}}
}

const (
	// oomRaise: a kill for lack of memory this recent raises the warning,
	// oomHold keeps it: it clears an hour after the last kill.
	oomRaise = 10 * time.Minute
	oomHold  = time.Hour
	// partSteady: a part of the platform killed after it ran this long
	// starts again and goes on; one killed sooner keeps running out (E-951).
	partSteady = 24 * time.Hour
	// loopRestarts: a container in back-off that restarted this often
	// raises the warning; it clears once its last crash is loopHold ago.
	loopRestarts = 3
	loopHold     = 15 * time.Minute
	// restartAfter: an update that waits this long for the machine's
	// restart warns. systemGrace: a new machine's setup may switch its
	// updates on a little later. clockGrace: a clock nothing sets drifts by a
	// second or so a day, and after some hours without the internet the machine
	// says so too (E-1063).
	restartAfter = 14 * 24 * time.Hour
	systemGrace  = time.Hour
	clockGrace   = 24 * time.Hour
	// memoryRaise and memoryHold are the share of its limit a container
	// used all through the last 5 minutes.
	memoryRaise = 0.9
	memoryHold  = 0.8
	// diskRaise and diskHold are the share of a machine's disk in use, and
	// diskDays and diskDaysHold in how many days it is full at its pace, from
	// which on somebody has to act (E-1472). The cell puts nothing new there
	// past diskLine (Disks). Past diskLast it is told again: the machine stops
	// apps at 95 %.
	diskRaise    = 0.85
	diskHold     = 0.80
	diskDays     = 14
	diskDaysHold = 21
	diskLine     = 0.75
	diskLast     = 0.90
	// diskGrace: an image pull overshoots the cleanup line for a few
	// minutes, the cleanup runs every 5.
	diskGrace = 15 * time.Minute
	// volumeRaise and volumeHold are the share of a volume in use (E-942): the
	// operator makes room from 85 %, so only what it cannot solve gets here,
	// and volumeGrace gives it the time to.
	volumeRaise = 0.90
	volumeHold  = 0.85
	volumeGrace = 30 * time.Minute
)

// layerOf is the layer of what runs in namespace ns, and its component:
// the app for an app's namespace.
func layerOf(ns string) (Layer, string) {
	if app, ok := strings.CutPrefix(ns, "app-"); ok {
		return App, app
	}
	if ns == "kube-system" {
		return Kubernetes, ns
	}
	return Platform, ns
}

// perNamespace turns what a check found in each namespace into one warning
// per namespace (kind/<namespace>): raised when any of its items reaches
// the raise level, held when its items only reach the clear level.
type perNamespace struct {
	kind            string
	raised, holding map[string][]string
}

func newPerNamespace(kind string) *perNamespace {
	return &perNamespace{kind: kind, raised: map[string][]string{}, holding: map[string][]string{}}
}

func (p *perNamespace) add(ns, item string, raise bool) {
	if raise {
		p.raised[ns] = append(p.raised[ns], item)
	} else {
		p.holding[ns] = append(p.holding[ns], item)
	}
}

func (p *perNamespace) results() []Result {
	names := map[string]bool{}
	for ns := range p.raised {
		names[ns] = true
	}
	for ns := range p.holding {
		names[ns] = true
	}
	var out []Result
	for _, ns := range slices.Sorted(maps.Keys(names)) {
		items := slices.Concat(p.raised[ns], p.holding[ns])
		slices.Sort(items)
		layer, component := layerOf(ns)
		out = append(out, Result{ID: p.kind + "/" + ns, Layer: layer, Component: component, Severity: Warn,
			Detail: summary(slices.Compact(items)), Hold: len(p.raised[ns]) == 0, Notify: true})
	}
	return out
}

// checkContainers finds kills for lack of memory and restart loops in the
// pods' container statuses. Only reasons, counts and times: a container's
// own message is the app's output. A part of the platform is nobody's to give
// more memory, so a single kill it came back from is no warning (E-951).
func checkContainers(pods []corev1.Pod, now time.Time) []Result {
	oom := newPerNamespace("oom")
	loop := newPerNamespace("restarts")
	for _, p := range pods {
		limits := map[string]string{}
		for _, c := range slices.Concat(p.Spec.InitContainers, p.Spec.Containers) {
			if l, ok := c.Resources.Limits[corev1.ResourceMemory]; ok {
				limits[c.Name] = " (limit " + Bytes(l.Value()) + ")"
			}
		}
		for _, cs := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses) {
			last := cs.LastTerminationState.Terminated
			if t := cs.State.Terminated; t != nil {
				last = t
			}
			who := p.Name + "/" + cs.Name
			switch {
			case last != nil && last.Reason == "OOMKilled":
				if layer, _ := layerOf(p.Namespace); layer != App && last.FinishedAt.Sub(last.StartedAt.Time) >= partSteady {
					continue
				}
				if ago := now.Sub(last.FinishedAt.Time); ago <= oomHold {
					oom.add(p.Namespace, fmt.Sprintf("%s killed at %s%s", who, last.FinishedAt.UTC().Format(cell.Stamp), limits[cs.Name]), ago <= oomRaise)
				}
			case cs.State.Waiting != nil && cs.State.Waiting.Reason == "CrashLoopBackOff" && cs.RestartCount >= loopRestarts:
				loop.add(p.Namespace, fmt.Sprintf("%s, %d restarts", who, cs.RestartCount), true)
			case last != nil && cs.RestartCount >= loopRestarts && now.Sub(last.FinishedAt.Time) <= loopHold:
				loop.add(p.Namespace, fmt.Sprintf("%s, %d restarts", who, cs.RestartCount), false)
			}
		}
	}
	return append(oom.results(), loop.results()...)
}

// memoryLow is the lowest working set of every container over the last 5
// minutes: a container near its limit all that time, not for a spike.
const memoryLow = `min_over_time(` + workingSet + `[5m])`

// memoryWhole are the containers measured all through those 5 minutes: a
// sample in each of their ten 30-second slices (one every 15 s, so a single
// missed scrape is no gap; a slice without one has no value at all). Only
// these raise the warning; a container with a gap in its window (a
// collector that restarted) keeps an open one and opens none.
const memoryWhole = `count_over_time(count_over_time(` + workingSet + `[30s])[5m:30s]) >= 10`

const workingSet = `container_memory_working_set_bytes{container!=""}`

// checkMemory finds containers of apps that use most of their memory limit (a
// part of the platform near its own is nothing anyone here can change, E-951),
// leaving out one that started within the 5 minutes or does not run: its window
// would hold an earlier instance. Such a container keeps an open warning
// and opens none: a kill for lack of memory is no end of the incident
// (E-260). While the store does not answer it keeps the memory warnings
// as they are: a restart of the store is no end of an incident.
func checkMemory(ctx context.Context, pods []corev1.Pod, query Query, now time.Time) []Result {
	limits := map[string]int64{}
	var restarted []string
	for _, p := range pods {
		// A finished pod (a job's) never runs again.
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		if layer, _ := layerOf(p.Namespace); layer != App {
			continue
		}
		running := map[string]bool{}
		for _, cs := range p.Status.ContainerStatuses {
			running[cs.Name] = cs.State.Running != nil && now.Sub(cs.State.Running.StartedAt.Time) >= 5*time.Minute
		}
		for _, c := range p.Spec.Containers {
			l, ok := c.Resources.Limits[corev1.ResourceMemory]
			switch k := p.Namespace + "/" + p.Name + "/" + c.Name; {
			case !ok || l.Value() <= 0:
			case running[c.Name]:
				limits[k] = l.Value()
			default:
				restarted = append(restarted, k)
			}
		}
	}
	near := newPerNamespace("memory")
	for _, k := range restarted {
		ns, rest, _ := strings.Cut(k, "/")
		near.add(ns, rest+" not running for 5 minutes yet", false)
	}
	if len(limits) == 0 {
		return near.results()
	}
	key := func(s cell.Series) string {
		return s.Metric["namespace"] + "/" + s.Metric["pod"] + "/" + s.Metric["container"]
	}
	low, err := query(ctx, memoryLow)
	var whole []cell.Series
	if err == nil {
		whole, err = query(ctx, memoryWhole)
	}
	if err != nil {
		return nil // the store's own warning keeps what is open
	}
	complete := map[string]bool{}
	for _, s := range whole {
		complete[key(s)] = true
	}
	measured := map[string]bool{}
	for _, s := range low {
		measured[key(s)] = true
		m, limit := s.Metric, limits[key(s)]
		_, used, ok := cell.Sample(s.Value)
		// A window with a gap neither raises nor clears: it keeps an
		// open warning, whatever its reading.
		if !ok || limit == 0 || complete[key(s)] && used < memoryHold*float64(limit) {
			continue
		}
		near.add(m["namespace"], fmt.Sprintf("%s/%s at %s of %s", m["pod"], m["container"], Bytes(int64(used)), Bytes(limit)),
			complete[key(s)] && used >= memoryRaise*float64(limit))
	}
	// A container the store has no sample of (its collector is away)
	// keeps an open warning of its namespace.
	for k := range limits {
		if !measured[k] {
			ns, rest, _ := strings.Cut(k, "/")
			near.add(ns, rest+" not measured right now", false)
		}
	}
	return near.results()
}

// CertLate says cert-manager did not renew a certificate valid from start
// to end in time: it renews one with a third of its lifetime left, and
// this is a fifth.
func CertLate(start, end, now time.Time) bool { return end.Sub(now) < end.Sub(start)/5 }

// checkCertificates finds certificates cert-manager did not renew in time.
// It renews one when a third of its lifetime is left; the warning rises
// with a sixth left (15 of 90 days) and clears above a fifth.
func checkCertificates(ctx context.Context, rd client.Reader, now time.Time) []Result {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "CertificateList"})
	if err := rd.List(ctx, list); err != nil {
		if meta.IsNoMatchError(err) {
			return nil
		}
		return []Result{{ID: "certificates", Layer: Platform, Component: "cert-manager", Severity: Warn, Detail: err.Error(), Keep: []string{"cert/"}}}
	}
	// What holds a renewal up shows only on its challenge (E-442).
	challenges := &unstructured.UnstructuredList{}
	challenges.SetGroupVersionKind(schema.GroupVersionKind{Group: "acme.cert-manager.io", Version: "v1", Kind: "ChallengeList"})
	if err := rd.List(ctx, challenges); err != nil && !meta.IsNoMatchError(err) {
		return []Result{{ID: "certificates", Layer: Platform, Component: "cert-manager", Severity: Warn, Detail: err.Error(), Keep: []string{"cert/"}}}
	}
	var out []Result
	for _, c := range list.Items {
		after, _, _ := unstructured.NestedString(c.Object, "status", "notAfter")
		before, _, _ := unstructured.NestedString(c.Object, "status", "notBefore")
		end, err1 := time.Parse(time.RFC3339, after)
		start, err2 := time.Parse(time.RFC3339, before)
		if err1 != nil || err2 != nil || !end.After(start) {
			continue
		}
		if !CertLate(start, end, now) {
			continue
		}
		life, left := end.Sub(start), end.Sub(now)
		layer, component := layerOf(c.GetNamespace())
		detail := fmt.Sprintf("expires %s, in %s; cert-manager has not renewed it", end.UTC().Format(cell.Stamp), days(left))
		if left <= 0 {
			detail = fmt.Sprintf("expired %s", end.UTC().Format(cell.Stamp))
		}
		if why := NotRenewed(c, challenges.Items); why != "" {
			detail += ": " + why
		}
		level := 0
		if left <= 0 {
			level = 1
		}
		out = append(out, Result{ID: "cert/" + c.GetNamespace() + "/" + c.GetName(), Layer: layer, Component: component,
			Severity: Warn, Detail: c.GetName() + " " + detail, Hold: left >= life/6, Notify: true, Level: level})
	}
	return out
}

// quoted is a quoted part of an error, also one cut off before its end.
var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*(?:"|$)`)

// NotRenewed is why cert-manager could not renew certificate c, in its own
// words: the challenge it waits on, or else how its last request ended.
func NotRenewed(c unstructured.Unstructured, challenges []unstructured.Unstructured) string {
	why := ""
	conds, _, _ := unstructured.NestedSlice(c.Object, "status", "conditions")
	for _, raw := range conds {
		if cond, _ := raw.(map[string]any); cond["type"] == "Issuing" {
			why, _ = cond["message"].(string)
		}
	}
	names, _, _ := unstructured.NestedStringSlice(c.Object, "spec", "dnsNames")
	for _, ch := range challenges {
		name, _, _ := unstructured.NestedString(ch.Object, "spec", "dnsName")
		reason, _, _ := unstructured.NestedString(ch.Object, "status", "reason")
		if reason != "" && ch.GetNamespace() == c.GetNamespace() && slices.ContainsFunc(names, func(n string) bool { return strings.TrimPrefix(n, "*.") == name }) {
			why = name + ": " + reason
		}
	}
	// What a web server the name points at answered is anyone's text: it
	// stays out of what an agent reads as the platform's (E-460).
	why, _, _ = strings.Cut(why, "but got:")
	why = quoted.ReplaceAllString(why, `"..."`)
	r := []rune(strings.Join(strings.Fields(why), " "))
	if len(r) > 400 {
		return string(r[:400]) + "..."
	}
	return string(r)
}

func days(d time.Duration) string {
	switch n := int(d.Hours() / 24); {
	case d < 24*time.Hour:
		return "less than a day"
	case n == 1:
		return "1 day"
	default:
		return fmt.Sprintf("%d days", n)
	}
}

// checkRoom finds volumes that run full though the operator gives them more
// room by itself (E-942): the disks have none, a chart made the volume, or it
// filled again and again within a day.
func checkRoom(ctx context.Context, query Query) []Result {
	vols, err := cell.Volumes(ctx, query)
	if err != nil {
		return nil // the store's own warning keeps what is open
	}
	full := newPerNamespace("volume")
	for _, v := range vols {
		// The files' room has its own rule and warning (checkFiles).
		if v.Full < volumeHold || v.Namespace == cell.SystemNamespace && v.Claim == "cell-s3" {
			continue
		}
		full.add(v.Namespace, fmt.Sprintf("volume %s: %d%% of %s used, %s left", v.Claim, int(v.Full*100), Bytes(v.Size), Bytes(v.Free)), v.Full >= volumeRaise)
	}
	out := full.results()
	for i := range out {
		out[i].Grace = volumeGrace
	}
	return out
}

// DiskShort is the one rule for a disk that somebody has to do something about
// (E-1472): the health check warns by it, and the API tells it of each machine,
// so no page and no agent draws a line of its own. images is what images take
// that nothing uses, growth the bytes a day. ends: also a warning that is open
// is over.
func DiskShort(size, used, images int64, growth float64) (short, ends bool) {
	if size <= 0 {
		return false, true
	}
	share, days := float64(used)/float64(size), math.Inf(1)
	if growth > 0 {
		days = float64(size-used+images) / growth
	}
	return share >= diskRaise || days < diskDays, share < diskHold && days >= diskDaysHold
}

// DiskFinding is the id of the warning of a machine's disk.
func DiskFinding(machine string) string { return "disk/" + machine }

// checkDisks reports a machine whose disk runs short (DiskShort, E-260), from
// Longhorn's own view of its disks, and says what takes the space. Images are the kubelet's packed
// sizes, so the rest holds their unpacked layers too. unused is what images
// take that nothing uses: the machine removes them before the line, so the
// forecast leaves them out (E-104). kept is what no program may use (E-1826).
func checkDisks(ctx context.Context, rd client.Reader, nodes []corev1.Node, growth map[string]float64, unused, kept map[string]int64) []Result {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "NodeList"})
	if err := rd.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		return []Result{{ID: "disks", Layer: Platform, Component: "longhorn", Severity: Warn, Detail: "reading Longhorn's disks: " + err.Error(), Keep: []string{"disk/"}}}
	}
	var out []Result
	for _, n := range list.Items {
		disks, _, _ := unstructured.NestedMap(n.Object, "status", "diskStatus")
		var size, free int64
		for _, d := range disks {
			m, _ := d.(map[string]any)
			size += number(m["storageMaximum"])
			free += number(m["storageAvailable"])
		}
		free = max(0, free-kept[n.GetName()])
		used := size - free
		if size <= 0 {
			continue
		}
		detail := fmt.Sprintf("%d%% of %s used; past 75%% it takes no new app and gives none more room", used*100/size, Bytes(size))
		images := min(unused[n.GetName()], used)
		if images >= 1<<30 {
			detail += "; about " + Bytes(images) + " of it are old images, which the machine removes by itself"
		}
		if g := growth[n.GetName()]; g > 0 {
			detail += "; grows " + Bytes(int64(g)) + " a day"
			if days := float64(free+images) / g; days < 60 {
				detail += ", full in about " + cell.Took(max(time.Duration(days*float64(24*time.Hour)), time.Hour).Round(time.Hour))
			}
		}
		short, ends := DiskShort(size, used, images, growth[n.GetName()])
		if ends {
			// It replaces the kubelet's report of the disk too.
			out = append(out, Result{ID: DiskFinding(n.GetName()), Layer: Machine, Component: n.GetName(), Severity: OK, Detail: detail})
			continue
		}
		if parts := diskParts(ctx, rd, n.GetName(), nodes, used); parts != "" {
			detail += "; " + parts
		}
		out = append(out, Result{ID: DiskFinding(n.GetName()), Layer: Machine, Component: n.GetName(), Severity: Warn, Level: diskLevel(float64(used) / float64(size)),
			Detail: detail, Hold: !short, Notify: true, Grace: diskGrace, Ahead: float64(used)/float64(size) < diskRaise})
	}
	return out
}

// diskLevel is how bad it is that share of a machine's disk is in use.
func diskLevel(share float64) int {
	switch {
	case share >= diskLast:
		return 2
	case share >= diskLine:
		return 1
	}
	return 0
}

// checkSystems warns of machines nobody keeps up to date (E-1053), as their
// watchdogs say (cell.SystemAnnotation): the platform updates itself and the
// apps, never the machine's own system.
func checkSystems(nodes []corev1.Node, now time.Time) []Result {
	var out []Result
	for _, n := range nodes {
		says := append(strings.Split(n.Annotations[cell.SystemAnnotation], " "), "", "")
		updates, clock := says[0], says[2]
		r := Result{Layer: Machine, Component: n.Name, Severity: Warn, Notify: true}
		if updates == "off" {
			r.ID, r.Grace = "system-updates/"+n.Name, systemGrace
			r.Detail = "Nobody installs the security updates of its system, so known holes stay open. To switch them on, run on the machine: " +
				"sudo apt-get install -y unattended-upgrades && sudo dpkg-reconfigure -plow unattended-upgrades"
			out = append(out, r)
		}
		since := cell.WaitsForRestart(&n)
		if waited := now.Sub(since); !since.IsZero() && waited > restartAfter {
			r.ID, r.Grace = "reboot/"+n.Name, 0
			r.Detail = fmt.Sprintf("An update of its system has waited %s for a restart. Until then the old version runs, with holes that are known by now. "+
				"Restart the machine at a quiet hour, with the restart button at its hosting provider or on the machine itself: its apps are away for a few minutes", days(waited))
			out = append(out, r)
		}
		if clock == "alone" {
			r.ID, r.Grace = "clock/"+n.Name, clockGrace
			r.Detail = "Nothing sets its clock, so it drifts away from the real time. Half a minute off, the codes from people's phones no longer fit at the sign-in; a quarter of an hour off, the backup storage turns the cell away. " +
				"To have it set, run on the machine: sudo apt-get install -y systemd-timesyncd && sudo timedatectl set-ntp true"
			out = append(out, r)
		}
	}
	return out
}

// checkFaults warns of a machine whose disks fail (E-1066), as its watchdog
// says (cell.DisksAnnotation): one warning for all of it, the worst first.
func checkFaults(nodes []corev1.Node) []Result {
	var out []Result
	for _, n := range nodes {
		found := map[string][]string{}
		for _, f := range strings.Fields(n.Annotations[cell.DisksAnnotation]) {
			if kind, what, ok := strings.Cut(f, ":"); ok {
				found[kind] = append(found[kind], what)
			}
		}
		var says []string
		if len(found["readonly"]) > 0 {
			says = append(says, "Its system stopped writing to the disk after errors, so nothing on this machine can be saved. Restart it, with the restart button at its hosting provider or on the machine itself: the check at the start repairs what can be repaired")
		}
		if d := found["failing"]; len(d) > 0 {
			says = append(says, "A disk ("+cell.AndList(d)+") says of itself that it is about to fail")
		}
		if len(found["errors"]) > 0 {
			var disks []string
			last := int64(0)
			for _, e := range found["errors"] {
				disk, at, _ := strings.Cut(e, ":")
				if s, err := strconv.ParseInt(at, 10, 64); err == nil {
					last = max(last, s)
				}
				disks = append(disks, disk)
			}
			if last > 0 {
				says = append(says, "Files on a disk ("+cell.AndList(disks)+") were damaged when they were read or written, the last time on "+time.Unix(last, 0).UTC().Format(cell.Stamp))
			} else {
				says = append(says, "Files on a disk ("+cell.AndList(disks)+") were damaged when they were read or written")
			}
		}
		if d := found["raid"]; len(d) > 0 {
			says = append(says, "One of the disks that hold the same data ("+cell.AndList(d)+") failed or is missing. Nothing is lost while the other one works")
		}
		if len(says) == 0 {
			continue
		}
		out = append(out, Result{ID: "disk-failing/" + n.Name, Layer: Machine, Component: n.Name, Severity: Warn, Notify: true,
			Detail: strings.Join(says, ". ") + ". Have the disk replaced soon, by your hosting provider or whoever looks after the machine. Until then the backups are what your data hangs on: look on Backups that the last ones worked"})
	}
	return out
}

// checkFiles warns before the files apps keep in the object storage have no
// room left (E-642): from 90 % of what they may take, cleared under 85 %.
// Past it apps still read and delete, but save nothing new.
func checkFiles(ctx context.Context, rd client.Reader) []Result {
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FilesConfig}, &cm)
	if apierrors.IsNotFound(err) {
		return nil
	}
	var f *cell.Files
	var own int64
	if err == nil {
		f, own, err = cell.ReadFiles(&cm)
	}
	if err != nil {
		return []Result{{ID: "files", Layer: Platform, Component: "files", Severity: Warn, Detail: "reading the room for files: " + err.Error(), Keep: []string{"files/"}}}
	}
	if f == nil || f.DiskSize == 0 {
		return nil
	}
	r := f.Room(own)
	most := r.Used + r.Free
	if r.Used == 0 || float64(r.Used) < 0.85*float64(most) {
		return nil
	}
	detail := fmt.Sprintf("the apps' files take %s and %s more fit", Bytes(r.Used), Bytes(r.Free))
	if r.Free == 0 {
		detail = fmt.Sprintf("the apps' files take %s and nothing more fits: apps cannot save new files", Bytes(r.Used))
	}
	switch {
	case r.Used+r.Free < r.Limit:
		detail += fmt.Sprintf("; their limit is %s, but the disk of %s is too full for it. Free some of it or give the machine a larger disk", Bytes(r.Limit), f.Machine)
	case r.Limit < r.Max:
		detail += fmt.Sprintf("; give them more room on Storage, up to %s", Bytes(r.Max))
	case f.Plan > 0 && r.Max == f.Plan:
		detail += "; that is all the plan includes. Delete files or book more"
	default:
		detail += "; the disk of " + f.Machine + " holds no more for them. Delete files or give the machine a larger disk"
	}
	level := 0
	if r.Free == 0 {
		level = 1
	}
	return []Result{{ID: "files/room", Layer: Platform, Component: "files", Severity: Warn, Detail: detail, Level: level,
		Hold: float64(r.Used) < 0.9*float64(most), Notify: true}}
}

// diskGrowth is how many bytes a day each machine's disk grows. Without
// the metrics store there is none: the metrics warning tells of a store
// that does not answer.
func diskGrowth(ctx context.Context, metrics Query) map[string]float64 {
	if metrics == nil {
		return nil
	}
	g, err := cell.DiskGrowth(ctx, metrics)
	if err != nil {
		return nil
	}
	return g
}

// diskImages is what images nothing uses take on each machine; none is known
// without the metrics store, as in diskGrowth.
func diskImages(ctx context.Context, metrics Query) map[string]int64 {
	if metrics == nil {
		return nil
	}
	m, err := cell.DiskImages(ctx, metrics)
	if err != nil {
		return nil
	}
	return m
}

// diskKept is what each machine's file system keeps for the system alone.
func diskKept(ctx context.Context, metrics Query) map[string]int64 {
	if metrics == nil {
		return nil
	}
	m, err := cell.DiskKept(ctx, metrics)
	if err != nil {
		return nil
	}
	return m
}

// diskParts says what takes a machine's space: the volumes' replicas on
// it, its images, and the rest.
func diskParts(ctx context.Context, rd client.Reader, machine string, nodes []corev1.Node, used int64) string {
	var images int64
	for _, n := range nodes {
		if n.Name == machine {
			for _, img := range n.Status.Images {
				images += img.SizeBytes
			}
		}
	}
	volumes := int64(-1)
	replicas := &unstructured.UnstructuredList{}
	replicas.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "ReplicaList"})
	vols := &unstructured.UnstructuredList{}
	vols.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "VolumeList"})
	if rd.List(ctx, replicas, client.InNamespace("longhorn-system")) == nil && rd.List(ctx, vols, client.InNamespace("longhorn-system")) == nil {
		actual := map[string]int64{}
		for _, v := range vols.Items {
			s, _, _ := unstructured.NestedFieldNoCopy(v.Object, "status", "actualSize")
			actual[v.GetName()] = number(s)
		}
		volumes = 0
		for _, r := range replicas.Items {
			node, _, _ := unstructured.NestedString(r.Object, "spec", "nodeID")
			volume, _, _ := unstructured.NestedString(r.Object, "spec", "volumeName")
			if node == machine {
				volumes += actual[volume]
			}
		}
	}
	var parts []string
	rest := used
	if volumes >= 0 {
		parts = append(parts, "volumes "+Bytes(volumes))
		rest -= volumes
	}
	if images > 0 {
		parts = append(parts, "images "+Bytes(images)+" packed")
		rest -= images
	}
	if len(parts) == 0 {
		return ""
	}
	if rest > 0 {
		parts = append(parts, "the rest "+Bytes(rest)+" (unpacked images, logs, the system, files outside the cell)")
	}
	return strings.Join(parts, "; ")
}

// Room is the most a new volume can take on one disk (Disks). ok is false on
// a cell without Longhorn, or before Longhorn reported a machine.
func Room(ctx context.Context, rd client.Reader) (room int64, ok bool, err error) {
	disks, ok, err := Disks(ctx, rd)
	for _, d := range disks {
		room = max(room, d.Room())
	}
	return room, ok, err
}

// StoppedFull says how it goes on with a database that stopped full
// (cell.RanFull), which the operator gives more room (E-1050).
func StoppedFull(ctx context.Context, rd client.Reader) string {
	if room, ok, err := Room(ctx, rd); err == nil && ok && room < 1<<30 {
		return cell.DatabaseFull + ", and the machines' disks have none left to give; once one has room again, or a machine joins, it starts by itself"
	}
	return cell.DatabaseFull + "; it gets more and starts again by itself"
}

// Disk is what one disk of Machine takes in new volumes: each has to fit into
// Free, and together they stay within Promise.
type Disk struct {
	Machine       string
	Free, Promise int64
	// Total is all the disk may promise, Size how large it is.
	Total, Size int64
	// Name and ID are Longhorn's for it.
	Name, ID string
}

// SpareAnnotation on Longhorn's Node says what the second copies take there
// that the platform made by itself and gives up for whatever needs the room
// (E-1675): a Yield for each disk by its name, as JSON.
const SpareAnnotation = "cell.internal/spare"

// Yield is what goes free of a disk's Free and Promise.
type Yield struct {
	Free    int64 `json:"free"`
	Promise int64 `json:"promise"`
}

// Room is the largest volume the disk takes.
func (d Disk) Room() int64 { return max(0, min(d.Free, d.Promise)) }

// Disks are what each disk takes in new volumes, from Longhorn's view of its
// disks and two limits: a quarter of the disk stays free for the system and
// for what the volumes there still write, which is the cell's own rule and
// nobody else's, as Longhorn places volumes down to 5 % (E-1053); and what
// volumes ask for together stays within twice the disk less its reserve, as
// Longhorn checks too (over-provisioning 200 %, E-487). Both are set in
// deploy/base/storage-longhorn.yaml. What a second copy takes that the
// platform made by itself counts as free: it makes way (Yield). ok as in Room.
func Disks(ctx context.Context, rd client.Reader) (room []Disk, ok bool, err error) {
	return disks(ctx, rd, true)
}

// DisksNow are the disks as they are right now, second copies and all.
func DisksNow(ctx context.Context, rd client.Reader) ([]Disk, error) {
	room, _, err := disks(ctx, rd, false)
	return room, err
}

func disks(ctx context.Context, rd client.Reader, gives bool) (room []Disk, ok bool, err error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "NodeList"})
	if err := rd.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		if meta.IsNoMatchError(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	for _, n := range list.Items {
		spare := map[string]Yield{}
		if raw := n.GetAnnotations()[SpareAnnotation]; gives && raw != "" {
			if err := json.Unmarshal([]byte(raw), &spare); err != nil {
				return nil, false, fmt.Errorf("%s of %s: %w", SpareAnnotation, n.GetName(), err)
			}
		}
		disks, _, _ := unstructured.NestedMap(n.Object, "status", "diskStatus")
		for _, name := range slices.Sorted(maps.Keys(disks)) {
			m, _ := disks[name].(map[string]any)
			size := number(m["storageMaximum"])
			reserved, _, _ := unstructured.NestedFieldNoCopy(n.Object, "spec", "disks", name, "storageReserved")
			total := 2 * (size - number(reserved))
			id, _ := m["diskUUID"].(string)
			room = append(room, Disk{Machine: n.GetName(), Name: name, ID: id, Size: size, Total: total,
				Free:    number(m["storageAvailable"]) - size/4 + spare[name].Free,
				Promise: total - number(m["storageScheduled"]) + spare[name].Promise})
		}
	}
	return room, len(list.Items) > 0, nil
}

func number(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}

// Bytes says n in binary units, "470 MB", "74.8 GB", a GB being a GiB as everywhere here.
func Bytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v, i := float64(n)/unit, 0
	for v >= unit && i < 4 {
		v /= unit
		i++
	}
	suffix := []string{"KB", "MB", "GB", "TB", "PB"}[i]
	if v >= 100 || v == float64(int64(v)) {
		return fmt.Sprintf("%.0f %s", v, suffix)
	}
	return fmt.Sprintf("%.1f %s", v, suffix)
}

// checkWays warns of what keeps the cell's warnings from people (E-1054): an
// admin's address the mail server refuses, and a channel or the whole mail
// server that has taken nothing for a day. Only a person can correct them.
func checkWays(ctx context.Context, rd client.Reader, now time.Time) []Result {
	r := Result{ID: "admin-mail", Layer: Platform, Component: "mail", Severity: Warn}
	var s corev1.Secret
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Warnings}, &s); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		r.Detail, r.Keep = "reading which admins the mail server refuses: "+err.Error(), []string{"mail-server", "channel/"}
		return []Result{r}
	}
	var who, answers []string
	// What waits for each way, the oldest first.
	waiting := map[string][]cell.Undelivered{}
	for _, key := range slices.Sorted(maps.Keys(s.Data)) {
		if a, ok := cell.ReadRefused(key, s.Data[key]); ok {
			who, answers = append(who, a.Address), append(answers, a.Answer)
		}
		var u cell.Undelivered
		if strings.HasPrefix(key, cell.UndeliveredKey) && json.Unmarshal(s.Data[key], &u) == nil {
			for _, way := range u.Left {
				if u.Said[way] != "" {
					waiting[way] = append(waiting[way], u)
				}
			}
		}
	}
	var out []Result
	if len(who) > 0 {
		r.Notify = true
		r.Detail = "the mail server takes no mail for " + cell.AndList(who) + ". Correct the address under Team, or take whoever left out of the admins. " +
			"If the address is right, whoever runs the mail server can say why it refuses it." + cell.CauseDetails + strings.Join(answers, "; ")
		out = append(out, r)
	}
	for _, way := range slices.Sorted(maps.Keys(waiting)) {
		missed := waiting[way]
		if now.Sub(missed[0].At) < cell.AwayAfter {
			continue
		}
		r := Result{Layer: Platform, Severity: Warn, Notify: true}
		help := ""
		if name, ok := strings.CutPrefix(way, cell.ToChannel); ok {
			r.ID, r.Component = "channel/"+name, name
			help = "Open Settings, press Channels and send it a test: once one arrives, the rest follows. If none does, remove the channel and add it again with a new address from the service."
		} else if way == cell.ByMail {
			r.ID, r.Component = "mail-server", "mail"
			help = "Open Mail and look at what your mail goes through. If its login or address changed, enter the new one: the cell tries it first, and the rest follows."
		} else {
			continue // one address the server puts off
		}
		r.Detail = fmt.Sprintf("Nothing got through since %s, with %s waiting. %s", missed[0].At.UTC().Format(cell.Stamp), cell.Count(len(missed), "warning"), help) +
			cell.CauseDetails + missed[len(missed)-1].Said[way]
		out = append(out, r)
	}
	return out
}

// checkMail reads the daily mail check (E-342) into warnings, each mailed
// once while it lasts: the server's address or domain on a blocklist, a
// DNS record that answered before and no longer does, and an MTA-STS
// policy that sends senders elsewhere while MX names the server. A list
// that did not answer keeps its warning as it is.
func checkMail(ctx context.Context, rd client.Reader) []Result {
	var own, cm corev1.ConfigMap
	if rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &own) == nil && own.Data[cell.OwnMailAsleep] != "" {
		return nil // stopped, since nobody uses it (E-797)
	}
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailcheck.ReportConfigMap}, &cm)
	if apierrors.IsNotFound(err) {
		return nil
	}
	var r mailcheck.Report
	if err == nil {
		err = json.Unmarshal([]byte(cm.Data[mailcheck.ReportKey]), &r)
	}
	if err != nil {
		return []Result{{ID: "mail/check", Layer: Platform, Component: "mail", Severity: Warn, Detail: "reading the mail check: " + err.Error(), Keep: []string{"mail/"}}}
	}
	warn := func(id, detail string) Result {
		return Result{ID: "mail/" + id, Layer: Platform, Component: "mail", Severity: Warn, Notify: true, Detail: detail}
	}
	var out []Result
	var unknown []string
	for _, l := range r.Blocklists {
		switch l.State {
		case mailcheck.Listed:
			ask := "ask " + l.List + " to remove it at its site."
			if l.Lookup != "" {
				ask = "ask " + l.List + " to remove it: " + l.Lookup
			}
			out = append(out, warn("blocklist/"+l.Zone, fmt.Sprintf("%s lists %s (%s), so many receivers refuse or bin the cell's mail. Find what sent spam from it, then %s",
				l.List, l.Of, l.Code, ask)))
		case mailcheck.Unknown:
			unknown = append(unknown, "mail/blocklist/"+l.Zone)
		}
	}
	if len(unknown) > 0 {
		out = append(out, Result{ID: "mail/blocklists", Layer: Platform, Component: "mail", Severity: OK, Keep: unknown})
	}
	for _, rec := range r.Gone() {
		out = append(out, warn("dns/"+rec.Type+"/"+rec.Name, fmt.Sprintf("DNS no longer answers with the %s record %s, which it did before: %s Set it again: %s",
			rec.Type, rec.Name, mailcheck.Why(rec, r.Domain), rec.Value)))
	}
	if r.Ports != nil {
		for _, p := range r.Ports.Ports {
			if p.Bad() {
				out = append(out, warn(fmt.Sprint("port/", p.Port), fmt.Sprintf("%s So %s cannot reach the cell. %s (Checked from outside at %s.)",
					p.Says, p.For, p.Next, r.Ports.Checked.UTC().Format(cell.Stamp))))
			}
		}
	}
	if r.Policy.State == mailcheck.Elsewhere && r.Receives {
		out = append(out, warn("mta-sts", fmt.Sprintf("the MTA-STS policy of %s names %s, not this server, while MX sends mail here: senders that follow it refuse mail to %s. Change its mx lines or remove the policy.",
			r.Domain, strings.Join(r.Policy.MX, ", "), r.Domain)))
	}
	return out
}
