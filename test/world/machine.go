package world

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	authv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// machineName is the cell's one machine.
const machineName = "server-1"

// machine plays the cell's one machine: what a kubelet does, as far as the
// cell can tell. A pod the platform itself is made of runs for real, as a
// container with the environment, files, rights and limits its manifest
// names. Every other pod is only said to be up, and the world answers at its
// address.
type machine struct {
	w    *World
	kube client.Client
	seen client.Reader
	// states is how its containers are.
	states states

	mu   sync.Mutex
	pods map[types.UID]*pod
	// last is the number of the last address given to a played pod.
	last int
}

// pod is one pod on the machine.
type pod struct {
	real bool
	// stop ends what runs of it for real, and done says that it has ended.
	// asked is when somebody took it away.
	stop  context.CancelFunc
	done  chan struct{}
	asked time.Time
	// since is when the machine first saw it.
	since time.Time
	// restarts counts how often a broken one has been started again.
	restarts int32
}

// workload is the name of what a pod belongs to: the platform's services
// name themselves, a database by its cluster, a Job by its own name.
func workload(p *corev1.Pod) string {
	return cmp.Or(p.Labels["cnpg.io/cluster"], p.Labels["batch.kubernetes.io/job-name"], p.Labels["app.kubernetes.io/name"], p.Labels["k8s-app"], p.Labels["app"])
}

// runsForReal are the workloads of each namespace that the world starts as
// real containers: the platform's own programs, the sign-in, the databases of
// both, the ingress and the cluster's name lookup.
var runsForReal = map[string][]string{
	"kube-system": {"coredns", "kube-dns", "traefik", "helm-install-traefik", "helm-install-traefik-crd", "helm-install-gateway-api-crd"},
	"cell-system": {"cell-operator", "cell-api", "cell-format", "keycloak", "identity-db", "cell-db", "mail", "cell-s3", "cell-metrics", "cell-logs", "cell-models", "cell-mcp", "cell-agent-ops", "cell-agent-packer",
		"backup-gateway", "cell-scan", "cell-mover"},
}

// realImages are the images that run as real containers wherever they are:
// what copies files for the backups, and the company's own products, which
// are small.
var realImages = []string{"rclone/rclone", "restic/restic", "ghcr.io/eigen-hq/eigen-crm", "ghcr.io/eigen-hq/eigen-erp", "ghcr.io/eigen-hq/eigen-hr", "ghcr.io/eigen-hq/eigen-service"}

func realImage(name string) bool {
	return slices.ContainsFunc(realImages, func(of string) bool { return strings.HasPrefix(name, of+":") || strings.HasPrefix(name, of+"@") })
}

// runsReal is whether a pod runs as real containers: also every one of an app
// a test asked for (Real), and the models the cell runs itself once it asked
// for those (cell.ModelPrefix), but for what only looks into the archive of a
// database, which is the world's (copies), and what only fetches an image.
func (w *World) runsReal(p *corev1.Pod) bool {
	return slices.Contains(runsForReal[p.Namespace], workload(p)) ||
		w.isReal(cell.ModelPrefix) && strings.HasPrefix(workload(p), cell.ModelPrefix) ||
		w.isReal(p.Namespace) && !slices.ContainsFunc(p.Spec.Containers, func(c corev1.Container) bool { return c.Name == "barman" || c.Name == "pull" }) ||
		!slices.ContainsFunc(slices.Concat(before(p), p.Spec.Containers), func(c corev1.Container) bool { return c.Name != gate && !realImage(c.Image) })
}

// gate is the container that lets an app's own ones start once the network's
// rules hold (E-387) and its database answers (E-1236).
const gate = "network-gate"

// before are the containers a pod starts with. Nothing enforces the network's
// rules here, so the gate asks for them where nobody answers.
func before(p *corev1.Pod) []corev1.Container {
	first := slices.Clone(p.Spec.InitContainers)
	for i, c := range first {
		if c.Name == gate {
			first[i].Command = slices.Clone(c.Command)
			first[i].Command[2] = strings.Replace(c.Command[2], "keycloak."+cell.SystemNamespace+".svc.cluster.local", "127.0.0.1", 1)
		}
	}
	return first
}

// join registers the machine, as k3s does when it starts one.
func (m *machine) join(ctx context.Context) error {
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: machineName, Labels: map[string]string{
		"node-role.kubernetes.io/control-plane": "true", "kubernetes.io/hostname": machineName,
		"kubernetes.io/os": "linux", "kubernetes.io/arch": m.w.arch, "cell.internal/sandbox": "true",
	}}}
	if err := m.kube.Create(ctx, node); err != nil {
		return err
	}
	return m.beat(ctx)
}

// beat says that the machine is there: without it for 40 seconds, Kubernetes
// takes the machine for gone and its pods with it.
func (m *machine) beat(ctx context.Context) error {
	var node corev1.Node
	if err := m.kube.Get(ctx, client.ObjectKey{Name: machineName}, &node); err != nil {
		return err
	}
	was := node.DeepCopy()
	memory, disk := m.w.size()
	room := func(memory, disk int64) corev1.ResourceList {
		return corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("8"), corev1.ResourceMemory: *resource.NewQuantity(memory, resource.BinarySI),
			corev1.ResourceEphemeralStorage: *resource.NewQuantity(disk, resource.BinarySI), corev1.ResourcePods: resource.MustParse("250")}
	}
	node.Status.Capacity, node.Status.Allocatable = room(memory, disk), room(memory-gib, disk*23/24)
	node.Status.Addresses = []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: Address}, {Type: corev1.NodeHostName, Address: machineName}}
	node.Status.DaemonEndpoints.KubeletEndpoint.Port = int32(m.w.door.Addr().(*net.TCPAddr).Port) //nolint:gosec // a port
	node.Status.NodeInfo = corev1.NodeSystemInfo{OSImage: "Ubuntu 26.04 LTS", KernelVersion: "6.17.0", KubeletVersion: m.w.version("K3S_VERSION"),
		ContainerRuntimeVersion: "containerd://2.1", OperatingSystem: "linux", Architecture: m.w.arch}
	ready := corev1.NodeCondition{Type: corev1.NodeReady, Status: corev1.ConditionTrue, Reason: "KubeletReady", LastHeartbeatTime: metav1.Now(), LastTransitionTime: metav1.Now()}
	for _, c := range was.Status.Conditions {
		if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
			ready.LastTransitionTime = c.LastTransitionTime
		}
	}
	node.Status.Conditions = []corev1.NodeCondition{ready}
	return m.kube.Status().Patch(ctx, &node, client.MergeFrom(was))
}

// run looks after the machine's pods until ctx ends.
func (m *machine) run(ctx context.Context) {
	go m.states.follow(ctx)
	beats := time.NewTicker(10 * time.Second)
	defer beats.Stop()
	looks := time.NewTicker(200 * time.Millisecond)
	defer looks.Stop()
	size := func() string { return fmt.Sprint(m.w.size()) }
	for said := size(); ; {
		select {
		case <-ctx.Done():
			return
		case <-beats.C:
			if err := m.beat(ctx); err != nil {
				warn(ctx, "the machine could not say that it is there", "error", err)
			}
		case <-looks.C:
			if now := size(); now != said && m.beat(ctx) == nil {
				said = now
			}
			m.look(ctx)
		}
	}
}

// look brings the pods to where they belong.
func (m *machine) look(ctx context.Context) {
	var all corev1.PodList
	if err := m.seen.List(ctx, &all); err != nil {
		warn(ctx, "list pods", "error", err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	there := map[types.UID]bool{}
	for i := range all.Items {
		p := &all.Items[i]
		if p.Spec.NodeName != machineName {
			continue
		}
		there[p.UID] = true
		have := m.pods[p.UID]
		if p.DeletionTimestamp != nil {
			if have != nil && have.real {
				if have.asked.IsZero() {
					have.asked = time.Now()
				}
				if time.Since(have.asked) < answersOn(p) {
					continue
				}
				have.stop()
				select {
				case <-have.done:
				default:
					continue // it is on its way down
				}
			}
			_ = client.IgnoreNotFound(m.kube.Delete(ctx, p, client.GracePeriodSeconds(0), client.Preconditions{UID: &p.UID}))
			continue
		}
		if have == nil {
			have = &pod{since: time.Now(), real: m.w.runsReal(p), done: make(chan struct{})}
			m.pods[p.UID] = have
			if have.real {
				var own context.Context
				own, have.stop = context.WithCancel(ctx)
				m.w.doing.Go(func() {
					defer close(have.done)
					m.start(own, p.DeepCopy())
				})
			}
		}
		if !have.real {
			m.play(ctx, p, have)
		}
	}
	for uid, p := range m.pods {
		if !there[uid] {
			if p.real {
				p.stop()
			}
			delete(m.pods, uid)
		}
	}
}

// answersOn is how long a pod that goes answers on before it stops, because
// it asks for that (preStop): the ingress hears a moment later that it goes,
// and who is sent there meanwhile would wait for nothing.
func answersOn(p *corev1.Pod) time.Duration {
	var seconds int64
	for _, c := range p.Spec.Containers {
		if l := c.Lifecycle; l != nil && l.PreStop != nil && l.PreStop.Sleep != nil {
			seconds = max(seconds, l.PreStop.Sleep.Seconds)
		}
	}
	if grace := p.DeletionGracePeriodSeconds; grace != nil {
		seconds = min(seconds, *grace)
	}
	return time.Duration(seconds) * time.Second
}

// goes is whether somebody took the pod away, and not the whole world.
func (m *machine) goes(uid types.UID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	have := m.pods[uid]
	return have != nil && !have.asked.IsZero()
}

// play says of a pod that it is up, or that it keeps falling over while a
// test has broken its app.
func (m *machine) play(ctx context.Context, p *corev1.Pod, have *pod) {
	if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
		return
	}
	broken := m.w.is("broken", p.Namespace, workload(p))
	if time.Since(have.since) < m.w.startTime(p.Namespace) || m.w.is("held", p.Namespace, workload(p)) {
		return
	}
	job := p.Spec.RestartPolicy != corev1.RestartPolicyAlways
	want := corev1.PodRunning
	switch {
	case job && broken:
		want = corev1.PodFailed
	case job:
		want = corev1.PodSucceeded
	}
	if p.Status.Phase == want && ready(p) == (!broken && !job) && p.Status.PodIP != "" {
		return
	}
	if want == corev1.PodRunning {
		if err := m.keep(p); err != nil {
			warn(ctx, "what an app keeps", "pod", p.Namespace+"/"+p.Name, "error", err)
		}
	}
	was := p.DeepCopy()
	if p.Status.PodIP == "" {
		m.last++
		p.Status.PodIP = fmt.Sprintf("10.42.%d.%d", m.last/250, m.last%250+2)
		p.Status.PodIPs = []corev1.PodIP{{IP: p.Status.PodIP}}
	}
	up := corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.Now()}}
	switch {
	case job:
		up = corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed", StartedAt: metav1.NewTime(have.since), FinishedAt: metav1.Now()}}
		if broken {
			up.Terminated.Reason, up.Terminated.ExitCode = "Error", 1
		}
	case broken:
		have.restarts++
		up = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff", Message: "back-off 40s restarting failed container"}}
	}
	setStatus(p, want, up, have.restarts, !broken && !job)
	if err := m.kube.Status().Patch(ctx, p, client.MergeFrom(was)); client.IgnoreNotFound(err) != nil {
		warn(ctx, "play pod", "pod", p.Namespace+"/"+p.Name, "error", err)
	}
}

// ready is whether the pod's Ready condition is true.
func ready(p *corev1.Pod) bool {
	return slices.ContainsFunc(p.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue
	})
}

// lastWords is what a container that ended left behind, as the kubelet reads
// it: its message, else the end of its log where the pod asks for that.
func (r *running) lastWords(ctx context.Context, code int) string {
	said, _ := os.ReadFile(r.last)
	if len(said) == 0 && code != 0 && r.c.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
		tail := logs(ctx, r.name, 80)
		return tail[max(0, len(tail)-2048):]
	}
	return string(said)
}

// setStatus fills a pod's status as a kubelet would, all its containers in
// the same state.
func setStatus(p *corev1.Pod, phase corev1.PodPhase, state corev1.ContainerState, restarts int32, isReady bool) {
	now := metav1.Now()
	p.Status.Phase, p.Status.HostIP = phase, Address
	if p.Status.StartTime == nil {
		p.Status.StartTime = &now
	}
	is := corev1.ConditionFalse
	if isReady {
		is = corev1.ConditionTrue
	}
	set := func(t corev1.PodConditionType, s corev1.ConditionStatus) {
		i := slices.IndexFunc(p.Status.Conditions, func(c corev1.PodCondition) bool { return c.Type == t })
		if i < 0 {
			p.Status.Conditions = append(p.Status.Conditions, corev1.PodCondition{Type: t, Status: s, LastTransitionTime: now})
		} else if p.Status.Conditions[i].Status != s {
			p.Status.Conditions[i].Status, p.Status.Conditions[i].LastTransitionTime = s, now
		}
	}
	set(corev1.PodInitialized, corev1.ConditionTrue)
	set(corev1.PodReady, is)
	set(corev1.ContainersReady, is)
	p.Status.InitContainerStatuses, p.Status.ContainerStatuses = nil, nil
	for _, c := range p.Spec.InitContainers {
		s := corev1.ContainerStatus{Name: c.Name, Image: c.Image, ImageID: c.Image, Ready: true, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed", FinishedAt: now}}}
		if c.RestartPolicy != nil && *c.RestartPolicy == corev1.ContainerRestartPolicyAlways { // a sidecar
			s.State, s.Started = state, &isReady
		}
		p.Status.InitContainerStatuses = append(p.Status.InitContainerStatuses, s)
	}
	for _, c := range p.Spec.Containers {
		s := corev1.ContainerStatus{Name: c.Name, Image: c.Image, ImageID: c.Image, State: state, Ready: isReady, Started: &isReady, RestartCount: restarts}
		if state.Waiting != nil && restarts > 0 {
			s.LastTerminationState.Terminated = &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error", FinishedAt: now}
		}
		p.Status.ContainerStatuses = append(p.Status.ContainerStatuses, s)
	}
}

// containerOf is the name in Docker of a pod's container. The first one's is
// the pod's own; an app's has the app's name in it, since every app has a
// database of the same name.
func containerOf(p *corev1.Pod, container string) string {
	name := label + "-" + p.Name
	if strings.HasPrefix(p.Namespace, "app-") {
		name = label + "-" + p.Namespace + "-" + p.Name
	}
	if container == "" || container == p.Spec.Containers[0].Name {
		return name
	}
	return name + "-" + container
}

// start runs a pod for real until it ends or ctx does, and takes its
// containers away then.
func (m *machine) start(ctx context.Context, p *corev1.Pod) {
	name := p.Namespace + "/" + p.Name
	container := containerOf(p, "")
	// The containers of a pod share its address: with more than one, it is
	// that of a container which only holds it.
	holder := container
	names := []string{container}
	for _, c := range p.Spec.Containers[1:] {
		holder = container + "-pod"
		names = append(names, containerOf(p, c.Name))
	}
	dir := filepath.Join(m.w.dir, "pods", string(p.UID))
	defer func() {
		if answersOn(p) > 0 && m.goes(p.UID) { // and it finishes what it has begun
			_, _ = docker(context.WithoutCancel(ctx), append([]string{"stop", "-t", "30"}, names...)...)
		}
		_, _ = docker(context.WithoutCancel(ctx), append([]string{"rm", "-fv", container + "-init", container + "-pod"}, names...)...)
		_ = m.w.remove("pods", string(p.UID)) // what stays goes with the next world
	}()
	var at, args []string
	// Until every Secret and ConfigMap it names is there, a pod waits.
	for tries := 1; ; tries++ {
		var err error
		if at, args, err = m.podArgs(ctx, p, dir); err == nil {
			break
		}
		if tries%100 == 0 {
			warn(ctx, "a pod waits", "pod", name, "for", err)
		}
		if !sleep(ctx, 300*time.Millisecond) {
			return
		}
	}
	go m.refresh(ctx, p, dir)
	for _, first := range before(p) {
		for {
			run, err := m.containerArgs(ctx, p, &first, dir)
			if err == nil {
				_, err = docker(ctx, slices.Concat([]string{"run", "--rm", "--name", container + "-init"}, at, args, run)...)
			}
			if err == nil {
				break
			}
			warn(ctx, "init container", "pod", name, "error", err)
			if !sleep(ctx, time.Second) {
				return
			}
		}
	}
	up := func(container string, args func() ([]string, error)) bool {
		for {
			run, err := args()
			if err == nil {
				_, err = docker(ctx, slices.Concat([]string{"run", "-d", "--name", container}, run)...)
			}
			if err == nil {
				return true
			}
			warn(ctx, "start container", "pod", name, "error", err)
			_, _ = docker(ctx, "rm", "-fv", container)
			if !sleep(ctx, time.Second) {
				return false
			}
		}
	}
	if holder != container {
		if !up(holder, func() ([]string, error) {
			return append(slices.Clone(at), "busybox:"+m.w.version("BUSYBOX_VERSION"), "sleep", "infinity"), nil
		}) {
			return
		}
		at = []string{"--label", label, "--network", "container:" + holder}
	}
	all := make([]*running, len(p.Spec.Containers))
	for i := range p.Spec.Containers {
		c := &p.Spec.Containers[i]
		if !up(names[i], func() ([]string, error) {
			run, err := m.containerArgs(ctx, p, c, dir)
			return slices.Concat(at, args, run), err
		}) {
			return
		}
		all[i] = &running{c: c, name: names[i], last: lastWords(dir, c)}
		all[i].again()
	}
	m.watch(ctx, p, holder, all)
}

// running is a container of a pod that runs for real, and how it is.
type running struct {
	c    *corev1.Container
	name string // in Docker
	last string // the file with its last words
	said string // those of its last end
	// restarts counts how often it had to be started again.
	restarts int32
	// A program that starts is asked often, one that is up as seldom as a
	// kubelet asks: the mail server counts the questions and refuses more.
	well  bool
	every time.Duration
	next  time.Time
	// How often the liveness probe failed, and when it is due.
	dead  int
	alive time.Time
	// state is what it is in, and ended whether it is through with its work.
	state corev1.ContainerState
	ended bool
}

// again is a container that begins.
func (r *running) again() {
	r.well, r.every, r.next, r.dead, r.alive = false, 250*time.Millisecond, time.Time{}, 0, time.Time{}
}

// watch keeps a real pod's status true: whether it is ready, how often it
// had to be started again and, of a Job's, how it ended.
func (m *machine) watch(ctx context.Context, p *corev1.Pod, holder string, all []*running) {
	was := ""
	for ; ; sleep(ctx, 250*time.Millisecond) {
		ip := ""
		if holder != all[0].name {
			held, err := m.states.of(ctx, holder)
			if err != nil && ctx.Err() == nil {
				warn(ctx, "inspect", "pod", p.Name, "error", err)
				continue
			}
			ip = held.ip
		}
		seen := true
		for _, r := range all {
			at, err := m.check(ctx, p, r, ip)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				warn(ctx, "inspect", "pod", p.Name, "error", err)
				seen = false
				break
			}
			ip = at
		}
		if !seen {
			continue
		}
		phase, isReady, now := corev1.PodRunning, true, ip
		if !slices.ContainsFunc(all, func(r *running) bool { return !r.ended }) {
			phase = corev1.PodSucceeded
		}
		for _, r := range all {
			if phase == corev1.PodSucceeded && r.state.Terminated.ExitCode != 0 {
				phase = corev1.PodFailed
			}
			isReady = isReady && r.well
			now += fmt.Sprint(" ", r.well, r.restarts, r.ended)
		}
		if now += string(phase); now == was {
			continue
		}
		var cur corev1.Pod
		if err := m.kube.Get(ctx, client.ObjectKeyFromObject(p), &cur); err != nil {
			continue
		}
		old := cur.DeepCopy()
		cur.Status.PodIP, cur.Status.PodIPs = ip, []corev1.PodIP{{IP: ip}}
		if ip == "" {
			cur.Status.PodIP, cur.Status.PodIPs = old.Status.PodIP, old.Status.PodIPs
		}
		setStatus(&cur, phase, all[0].state, all[0].restarts, isReady)
		for i, r := range all {
			one := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{*r.c}}}
			setStatus(&one, phase, r.state, r.restarts, r.well)
			if last := one.Status.ContainerStatuses[0].LastTerminationState.Terminated; last != nil {
				last.Message = r.said
			}
			cur.Status.ContainerStatuses[i] = one.Status.ContainerStatuses[0]
		}
		if err := m.kube.Status().Patch(ctx, &cur, client.MergeFrom(old)); err != nil {
			if client.IgnoreNotFound(err) != nil {
				warn(ctx, "say how a pod is", "pod", p.Name, "error", err)
			}
			continue
		}
		was = now
		if phase != corev1.PodRunning {
			for _, r := range all {
				m.w.keepLog(ctx, r.name, strings.TrimPrefix(r.name, label+"-"))
			}
			<-ctx.Done() // what it wrote can be read until its pod goes
			return
		}
	}
}

// check brings what is known of a container up to date and starts one that
// ended again, unless it was to end. ip is its pod's address where another
// container holds it; it returns the address it has.
func (m *machine) check(ctx context.Context, p *corev1.Pod, r *running, ip string) (string, error) {
	is, err := m.states.of(ctx, r.name)
	if err != nil {
		return "", err
	}
	up, code := is.up, is.code
	ip = cmp.Or(is.ip, ip)
	r.state, r.ended = corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.Now()}}, false
	switch {
	case m.w.is("broken", p.Namespace, workload(p)):
		if up {
			_, _ = docker(ctx, "kill", r.name)
			r.restarts++
		}
		r.again()
		r.state = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
	case up:
		if time.Now().After(r.next) {
			if r.well = m.answers(ctx, p, r.c, ip, r.name, r.c.StartupProbe, r.c.ReadinessProbe); r.well {
				r.every = 10 * time.Second
			} else {
				r.every = min(r.every*21/20, 10*time.Second)
			}
			r.next = time.Now().Add(r.every)
		}
		// A minute of a kubelet's patience is a few seconds here.
		if l := r.c.LivenessProbe; l != nil && r.well && r.alive.IsZero() {
			r.alive = time.Now().Add(time.Duration(l.InitialDelaySeconds) * time.Second / 4)
		} else if l != nil && !r.alive.IsZero() && time.Now().After(r.alive) {
			r.alive = time.Now().Add(time.Duration(cmp.Or(l.PeriodSeconds, 10)) * time.Second / 10)
			if r.dead++; m.answers(ctx, p, r.c, ip, r.name, l) {
				r.dead = 0
			}
			if r.dead >= int(cmp.Or(l.FailureThreshold, 3)) {
				_, _ = docker(ctx, "kill", r.name) // the next look starts it again
			}
		}
	case p.Spec.RestartPolicy != corev1.RestartPolicyAlways && (code == 0 || p.Spec.RestartPolicy == corev1.RestartPolicyNever):
		said := r.lastWords(ctx, code)
		r.well, r.ended = false, true
		r.state = corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: int32(code), Message: said, //nolint:gosec // an exit code
			Reason: map[bool]string{true: "Completed", false: "Error"}[code == 0], FinishedAt: metav1.Now()}}
	default:
		warn(ctx, "a container ended and starts again", "pod", p.Name, "container", r.c.Name, "code", code, "log", logs(ctx, r.name, 3))
		m.w.keepLog(ctx, r.name, strings.TrimPrefix(r.name, label+"-"))
		r.restarts++
		r.said = r.lastWords(ctx, code)
		r.again()
		r.state = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
		sleep(ctx, min(time.Duration(r.restarts-1)*200*time.Millisecond, 5*time.Second))
		_, _ = docker(ctx, "start", r.name)
	}
	return ip, nil
}

// answers asks a container's own probes, as the kubelet does, and says
// whether all of them pass.
func (m *machine) answers(ctx context.Context, p *corev1.Pod, c *corev1.Container, ip, container string, probes ...*corev1.Probe) bool {
	for _, probe := range probes {
		if probe == nil {
			continue
		}
		port := func(v intstr.IntOrString) string {
			for _, cp := range c.Ports {
				if v.Type == intstr.String && cp.Name == v.StrVal {
					return strconv.Itoa(int(cp.ContainerPort))
				}
			}
			return v.String()
		}
		switch h := probe.ProbeHandler; {
		case h.HTTPGet != nil:
			at := strings.ToLower(cmp.Or(string(h.HTTPGet.Scheme), "http")) + "://" + ip + ":" + port(h.HTTPGet.Port) + h.HTTPGet.Path
			if !m.w.answers(ctx, at) {
				return false
			}
		case h.TCPSocket != nil:
			if m.w.ask(ctx, http.MethodGet, "/open?at="+url.QueryEscape(ip+":"+port(h.TCPSocket.Port)), nil) != nil {
				return false
			}
		case h.Exec != nil:
			if _, err := docker(ctx, append([]string{"exec", container}, h.Exec.Command...)...); err != nil {
				return false
			}
		}
	}
	return ip != ""
}

// podArgs writes a pod's volumes to disk and returns what docker needs to
// give it its place in the network, and what to run any of its containers.
func (m *machine) podArgs(ctx context.Context, p *corev1.Pod, dir string) (at, args []string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	if err := m.volumes(ctx, p, dir); err != nil {
		return nil, nil, err
	}
	// The name server a pod asks: the cell's, as the kubelet sets it, and the
	// one of the outside world for what asks outside by itself.
	names := resolv(p.Namespace)
	at = []string{"--label", label, "--network", label, "--hostname", p.Name}
	if p.Spec.DNSPolicy == corev1.DNSDefault {
		names = "nameserver " + insideIP + "\n"
	}
	switch workload(p) {
	case "kube-dns":
		at = append(at, "--ip", dnsIP)
	case "cell-api", "cell-operator": // they look images up
		at = append(at, "--network", internet)
	}
	if strings.HasPrefix(workload(p), cell.ModelPrefix) { // its file comes from there
		at = append(at, "--network", internet)
	}
	if err := os.WriteFile(filepath.Join(dir, "resolv.conf"), []byte(names), 0o644); err != nil {
		return nil, nil, err
	}
	args = []string{"-v", filepath.Join(dir, "resolv.conf") + ":/etc/resolv.conf:ro", "-e", "KUBERNETES_SERVICE_HOST=10.43.0.1", "-e", "KUBERNETES_SERVICE_PORT=443"}
	if s := p.Spec.SecurityContext; s != nil && s.FSGroup != nil {
		args = append(args, "--group-add", strconv.FormatInt(*s.FSGroup, 10))
	}
	return at, args, nil
}

// resolv is the resolv.conf of a pod.
func resolv(ns string) string {
	return fmt.Sprintf("nameserver %s\nsearch %s.svc.cluster.local svc.cluster.local cluster.local\noptions ndots:5\n", dnsIP, ns)
}

// containerArgs are docker's arguments for one container: its environment,
// mounts, limits and rights, its image and its command.
func (m *machine) containerArgs(ctx context.Context, p *corev1.Pod, c *corev1.Container, dir string) ([]string, error) {
	var args []string
	env, err := m.environment(ctx, p, c)
	if err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(env)) {
		args = append(args, "-e", name+"="+env[name])
	}
	for _, v := range c.VolumeMounts {
		mount := filepath.Join(m.volume(p, dir, v.Name), v.SubPath) + ":" + v.MountPath
		if v.ReadOnly {
			mount += ":ro"
		}
		args = append(args, "-v", mount)
	}
	// Where a program leaves its last words, which its status carries.
	last := lastWords(dir, c)
	if err := os.WriteFile(last, nil, 0o666); err != nil { //nolint:gosec // the container writes it as another user
		return nil, err
	}
	if err := os.Chmod(last, 0o666); err != nil { //nolint:gosec // see above
		return nil, err
	}
	args = append(args, "-v", last+":"+cmp.Or(c.TerminationMessagePath, "/dev/termination-log"))
	if limit := c.Resources.Limits.Memory(); !limit.IsZero() && limit.Value() < 8<<30 {
		args = append(args, "--memory", strconv.FormatInt(limit.Value(), 10), "--memory-swap", strconv.FormatInt(limit.Value(), 10))
	}
	var user *int64
	if s := p.Spec.SecurityContext; s != nil {
		user = s.RunAsUser
	}
	if s := c.SecurityContext; s != nil {
		if s.RunAsUser != nil {
			user = s.RunAsUser
		}
		if s.ReadOnlyRootFilesystem != nil && *s.ReadOnlyRootFilesystem {
			args = append(args, "--read-only")
		}
		if s.AllowPrivilegeEscalation != nil && !*s.AllowPrivilegeEscalation {
			args = append(args, "--security-opt", "no-new-privileges")
		}
		if s.Capabilities != nil {
			for _, drop := range s.Capabilities.Drop {
				args = append(args, "--cap-drop", string(drop))
			}
			for _, add := range s.Capabilities.Add {
				args = append(args, "--cap-add", string(add))
			}
		}
	}
	if user != nil {
		as := strconv.FormatInt(*user, 10)
		if s := p.Spec.SecurityContext; s != nil && s.RunAsGroup != nil {
			as += ":" + strconv.FormatInt(*s.RunAsGroup, 10)
		}
		args = append(args, "--user", as)
	}
	if c.WorkingDir != "" {
		args = append(args, "--workdir", c.WorkingDir)
	}
	image, mounts := m.w.image(c.Image, slices.ContainsFunc(c.VolumeMounts, func(v corev1.VolumeMount) bool { return v.MountPath == roots }))
	// Node knows whom to trust by itself, but for the world's authority: here
	// it stands for the public ones.
	args = append(append(args, mounts...), "--env", "NODE_EXTRA_CA_CERTS="+roots)
	command := c.Command
	if len(command) == 0 && strings.HasPrefix(c.Image, ownImage) {
		command = []string{"/operator"} // the image's entrypoint
	}
	if len(command) > 0 {
		args = append(args, "--entrypoint", command[0])
	}
	args = append(args, image)
	if len(command) > 1 {
		command = command[1:]
	} else {
		command = nil
	}
	for _, a := range slices.Concat(command, c.Args) {
		args = append(args, expand(a, env))
	}
	return args, nil
}

// lastWords is the file of a container's termination message.
func lastWords(dir string, c *corev1.Container) string { return filepath.Join(dir, "last-"+c.Name) }

// expand replaces $(NAME) in an argument with the variable's value and $$
// with a plain $, as the kubelet does.
func expand(s string, env map[string]string) string {
	return references.ReplaceAllStringFunc(s, func(r string) string {
		if r == "$$" {
			return "$"
		}
		if v, ok := env[r[2:len(r)-1]]; ok {
			return v
		}
		return r
	})
}

var references = regexp.MustCompile(`\$\$|\$\([^()]*\)`)

// environment is a container's environment with every value it takes from a
// Secret, a ConfigMap or its pod.
func (m *machine) environment(ctx context.Context, p *corev1.Pod, c *corev1.Container) (map[string]string, error) {
	env := map[string]string{}
	for _, from := range c.EnvFrom {
		var data map[string][]byte
		var err error
		optional := false
		switch {
		case from.SecretRef != nil:
			optional = from.SecretRef.Optional != nil && *from.SecretRef.Optional
			data, err = m.secret(ctx, p.Namespace, from.SecretRef.Name)
		case from.ConfigMapRef != nil:
			optional = from.ConfigMapRef.Optional != nil && *from.ConfigMapRef.Optional
			data, err = m.configMap(ctx, p.Namespace, from.ConfigMapRef.Name)
		}
		if err != nil && !optional {
			return nil, err
		}
		for k, v := range data {
			env[from.Prefix+k] = string(v)
		}
	}
	for _, e := range c.Env {
		if e.ValueFrom == nil {
			env[e.Name] = expand(e.Value, env)
			continue
		}
		var data map[string][]byte
		var err error
		var key string
		optional := false
		switch f := e.ValueFrom; {
		case f.SecretKeyRef != nil:
			key, optional = f.SecretKeyRef.Key, f.SecretKeyRef.Optional != nil && *f.SecretKeyRef.Optional
			data, err = m.secret(ctx, p.Namespace, f.SecretKeyRef.Name)
		case f.ConfigMapKeyRef != nil:
			key, optional = f.ConfigMapKeyRef.Key, f.ConfigMapKeyRef.Optional != nil && *f.ConfigMapKeyRef.Optional
			data, err = m.configMap(ctx, p.Namespace, f.ConfigMapKeyRef.Name)
		case f.FieldRef != nil:
			env[e.Name] = field(p, f.FieldRef.FieldPath)
			continue
		default:
			continue
		}
		v, ok := data[key]
		if (err != nil || !ok) && !optional {
			return nil, fmt.Errorf("%s: key %s: %w", e.Name, key, cmp.Or(err, fmt.Errorf("not there")))
		}
		if ok {
			env[e.Name] = string(v)
		}
	}
	return env, nil
}

// field is what the downward API gives a pod of itself.
func field(p *corev1.Pod, path string) string {
	switch path {
	case "metadata.name":
		return p.Name
	case "metadata.namespace":
		return p.Namespace
	case "metadata.uid":
		return string(p.UID)
	case "spec.nodeName":
		return p.Spec.NodeName
	case "spec.serviceAccountName":
		return p.Spec.ServiceAccountName
	case "status.hostIP":
		return Address
	}
	return ""
}

func (m *machine) secret(ctx context.Context, ns, name string) (map[string][]byte, error) {
	var s corev1.Secret
	err := m.seen.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s)
	return s.Data, err
}

func (m *machine) configMap(ctx context.Context, ns, name string) (map[string][]byte, error) {
	var c corev1.ConfigMap
	if err := m.seen.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &c); err != nil {
		return nil, err
	}
	data := maps.Clone(c.BinaryData)
	if data == nil {
		data = map[string][]byte{}
	}
	for k, v := range c.Data {
		data[k] = []byte(v)
	}
	return data, nil
}

// refresh writes a pod's volumes again every few seconds: what a program
// reads anew from a ConfigMap reaches it while it runs, as in a cell.
func (m *machine) refresh(ctx context.Context, p *corev1.Pod, dir string) {
	for sleep(ctx, 5*time.Second) {
		if err := m.volumes(ctx, p, dir); err != nil && ctx.Err() == nil {
			slog.Debug("refresh volumes", "pod", p.Name, "error", err)
		}
	}
}

// claim is where a claim's volume is on disk.
func (w *World) claim(namespace, name string) string {
	return filepath.Join(w.dir, "claims", namespace, name)
}

// volume is where a pod's volume is on disk: a claim's outlives the pod.
func (m *machine) volume(p *corev1.Pod, dir, name string) string {
	for _, v := range p.Spec.Volumes {
		if v.Name == name && v.PersistentVolumeClaim != nil {
			return m.w.claim(p.Namespace, v.PersistentVolumeClaim.ClaimName)
		}
	}
	if name == archiveVolume {
		return m.w.archive()
	}
	return filepath.Join(dir, "volumes", name)
}

// volumes writes every volume of a pod to disk.
func (m *machine) volumes(ctx context.Context, p *corev1.Pod, dir string) error {
	for _, v := range p.Spec.Volumes {
		at := m.volume(p, dir, v.Name)
		if err := os.MkdirAll(at, 0o755); err != nil {
			return err
		}
		var err error
		switch {
		case v.Secret != nil:
			err = m.files(ctx, p.Namespace, at, v.Secret.DefaultMode, &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{Name: v.Secret.SecretName}, Items: v.Secret.Items, Optional: v.Secret.Optional}, nil)
		case v.ConfigMap != nil:
			err = m.files(ctx, p.Namespace, at, v.ConfigMap.DefaultMode, nil, &corev1.ConfigMapProjection{LocalObjectReference: v.ConfigMap.LocalObjectReference, Items: v.ConfigMap.Items, Optional: v.ConfigMap.Optional})
		case v.Projected != nil:
			for _, s := range v.Projected.Sources {
				switch {
				case s.Secret != nil || s.ConfigMap != nil:
					err = m.files(ctx, p.Namespace, at, v.Projected.DefaultMode, s.Secret, s.ConfigMap)
				case s.ServiceAccountToken != nil:
					err = m.token(ctx, p, filepath.Join(at, s.ServiceAccountToken.Path))
				case s.DownwardAPI != nil:
					for _, i := range s.DownwardAPI.Items {
						if i.FieldRef != nil && err == nil {
							err = write(filepath.Join(at, i.Path), []byte(field(p, i.FieldRef.FieldPath)))
						}
					}
				}
				if err != nil {
					break
				}
			}
		case v.Image != nil:
			err = m.contents(ctx, v.Image.Reference, at)
		default: // an emptyDir or a claim: a directory anyone may write to
			err = os.Chmod(at, 0o777) //nolint:gosec // throwaway data of a container with another user
			if errors.Is(err, fs.ErrPermission) {
				err = nil // an app made it its own, and says itself who may write
			}
		}
		if err != nil {
			return fmt.Errorf("volume %s: %w", v.Name, err)
		}
	}
	// A volume mounted below another needs something to stand on in there.
	for _, c := range slices.Concat(p.Spec.InitContainers, p.Spec.Containers) {
		for _, outer := range c.VolumeMounts {
			for _, inner := range c.VolumeMounts {
				below, ok := strings.CutPrefix(inner.MountPath, strings.TrimSuffix(outer.MountPath, "/")+"/")
				if !ok {
					continue
				}
				at := filepath.Join(m.volume(p, dir, outer.Name), outer.SubPath, below)
				is, err := os.Stat(filepath.Join(m.volume(p, dir, inner.Name), inner.SubPath))
				if _, there := os.Stat(at); err != nil || there == nil {
					continue
				}
				if is.IsDir() {
					err = os.MkdirAll(at, 0o755)
				} else {
					err = write(at, nil)
				}
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// contents copies what an image holds into dir, for a volume made of one.
func (m *machine) contents(ctx context.Context, image, dir string) error {
	if have, err := os.ReadDir(dir); err != nil || len(have) > 0 {
		return err
	}
	id, err := docker(ctx, "create", "--label", label, image, "none")
	if err != nil {
		return err
	}
	_, err = docker(ctx, "cp", id+":/.", dir)
	_, _ = docker(ctx, "rm", id)
	return err
}

// token writes the token a pod's service account signs in with, made once:
// it lasts longer than any world.
func (m *machine) token(ctx context.Context, p *corev1.Pod, file string) error {
	if _, err := os.Stat(file); err == nil {
		return nil
	}
	day := int64(24 * 60 * 60)
	req := &authv1.TokenRequest{Spec: authv1.TokenRequestSpec{ExpirationSeconds: &day}}
	account := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: p.Namespace, Name: cmp.Or(p.Spec.ServiceAccountName, "default")}}
	if err := m.kube.SubResource("token").Create(ctx, account, req); err != nil {
		return err
	}
	return write(file, []byte(req.Status.Token))
}

// files writes the keys of a Secret or a ConfigMap as files below dir.
func (m *machine) files(ctx context.Context, ns, dir string, mode *int32, s *corev1.SecretProjection, c *corev1.ConfigMapProjection) error {
	var data map[string][]byte
	var err error
	var items []corev1.KeyToPath
	var optional *bool
	if s != nil {
		items, optional = s.Items, s.Optional
		data, err = m.secret(ctx, ns, s.Name)
	} else {
		items, optional = c.Items, c.Optional
		data, err = m.configMap(ctx, ns, c.Name)
	}
	if err != nil {
		if optional != nil && *optional {
			return nil
		}
		return err
	}
	if len(items) == 0 {
		for k := range data {
			items = append(items, corev1.KeyToPath{Key: k, Path: k})
		}
	}
	for _, i := range items {
		v, ok := data[i.Key]
		if !ok && (optional == nil || !*optional) {
			return fmt.Errorf("key %s is not there", i.Key)
		}
		if m.w.onlyIPv4 { // what listens on every address then has to say so for IPv4
			v = bytes.ReplaceAll(v, []byte("[::]:"), []byte("0.0.0.0:"))
		}
		file := filepath.Join(dir, i.Path)
		if err := write(file, v); err != nil {
			return err
		}
		// Everybody may read it here; a script still runs only where it says so.
		if x := *cmp.Or(i.Mode, mode, new(int32)) & 0o111; x != 0 {
			if err := os.Chmod(file, 0o644|os.FileMode(x)); err != nil { //nolint:gosec // at most three bits
				return err
			}
		}
	}
	return nil
}

// write writes a file of a volume, unless it holds the same already.
func write(file string, data []byte) error {
	if have, err := os.ReadFile(file); err == nil && string(have) == string(data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	// Containers read them as users of their own.
	return os.WriteFile(file, data, 0o644) //nolint:gosec // throwaway secrets of a throwaway cell
}

// sleep waits, and says false once ctx has ended.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
