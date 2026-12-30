package api

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// Join is what a new machine needs to join the cell (E-44).
type Join struct {
	// Server is the address machines reach the cell's server on.
	Server string
	// APIHost serves the join script (api.<domain>).
	APIHost string
	// CAHash is the SHA-256 of the cluster CA, in hex; the joining machine
	// checks the server against it.
	CAHash string
	// Script is versions.env and node.sh, run on the new machine.
	Script []byte
}

const (
	joinTTL = time.Hour
	// joinGroup is the group k3s gives machines that join with a token.
	joinGroup = "system:bootstrappers:k3s:default-node-token"
)

type nodeView struct {
	Name    string    `json:"name"`
	Role    string    `json:"role"` // server | agent
	Ready   bool      `json:"ready"`
	Since   time.Time `json:"since"` // ready (or not) since
	Address string    `json:"address"`
	// Address6 is its own IPv6 address, as its watchdog reports it
	// (E-432, E-435): the internet's first.
	Address6 string `json:"address6,omitempty"`
	CPU      int64  `json:"cpu"`    // cores
	Memory   int64  `json:"memory"` // bytes
	Disk     int64  `json:"disk"`   // bytes
	// In use; absent while no measurement is there.
	CPUUsed    *float64 `json:"cpuUsed,omitempty"`    // cores
	MemoryUsed *int64   `json:"memoryUsed,omitempty"` // bytes
	DiskUsed   *int64   `json:"diskUsed,omitempty"`   // bytes, of Disk
	// DiskGrowth is how many bytes a day the disk grows (E-266).
	DiskGrowth *int64 `json:"diskGrowth,omitempty"`
	// DiskImages is how much of DiskUsed images take that nothing uses.
	DiskImages int64 `json:"diskImages,omitempty"`
	// DiskShort: somebody has to make room on it (health.DiskShort).
	DiskShort bool `json:"diskShort,omitempty"`
	// Unmeasured: ready for a while, yet without the usage the other
	// machines report: the machine's collector sends nothing (E-87).
	Unmeasured bool `json:"unmeasured,omitempty"`
	// Apps with a pod on the machine; System: the cell's own services run there.
	Apps []string `json:"apps"`
	// Parts are those of Apps of which only a part runs here, such as the
	// database: the program itself runs on another machine.
	Parts []string `json:"parts"`
	// What people run for themselves here: their assistants and own apps.
	Assistants *ownOnMachine `json:"assistants,omitempty"`
	OwnApps    *ownOnMachine `json:"ownApps,omitempty"`
	// Calls are the apps whose call server runs on the machine (E-448).
	Calls   []string  `json:"calls"`
	System  bool      `json:"system"`
	OS      string    `json:"os"`
	Version string    `json:"version"`
	Joined  time.Time `json:"joined"`
	// Gone: an admin declared the machine gone; the operator moves its apps
	// off it (E-229).
	Gone bool `json:"gone,omitempty"`
	// What an admin says about it (E-350).
	Site    string `json:"site,omitempty"`
	Trusted bool   `json:"trusted,omitempty"`
	// Arch is the CPU architecture (amd64, arm64).
	Arch string `json:"arch"`
	// Leaving: an admin removes it (E-352).
	Leaving *leaving `json:"leaving,omitempty"`
	// Planned: planned work on it now (E-421).
	Planned *cell.Work `json:"planned,omitempty"`
}

// ownOnMachine is how much people run for themselves on a machine.
type ownOnMachine struct {
	Count int `json:"count"`
	// Memory is what they reserve, in bytes.
	Memory int64 `json:"memory"`
}

// leaving is how far the removal of a machine got: moving its apps and
// data off, then stopping k3s on it.
type leaving struct {
	Since time.Time `json:"since"`
	By    string    `json:"by"`
	Stage string    `json:"stage"` // moving | stopping
	// Data is what the copies of volumes still on it hold, in bytes.
	Data int64 `json:"data"`
}

func viewNode(n *corev1.Node) nodeView {
	v := nodeView{Name: n.Name, Role: "agent", Calls: []string{}, Parts: []string{}, CPU: n.Status.Capacity.Cpu().Value(), Memory: n.Status.Capacity.Memory().Value(),
		Disk: n.Status.Capacity.StorageEphemeral().Value(), Apps: []string{},
		OS: n.Status.NodeInfo.OSImage, Version: n.Status.NodeInfo.KubeletVersion, Joined: n.CreationTimestamp.UTC(),
		Arch: n.Labels[corev1.LabelArchStable]}
	if n.Labels["node-role.kubernetes.io/control-plane"] == "true" {
		v.Role = "server"
	}
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady {
			v.Ready = c.Status == corev1.ConditionTrue
			v.Since = c.LastTransitionTime.UTC()
		}
	}
	v.Address = n.Annotations["k3s.io/external-ip"]
	for _, kind := range []corev1.NodeAddressType{corev1.NodeExternalIP, corev1.NodeInternalIP} {
		for _, a := range n.Status.Addresses {
			if v.Address == "" && a.Type == kind {
				v.Address = a.Address
			}
		}
	}
	if a := cellv1.MachineAddresses6(*n); len(a) > 0 {
		v.Address6 = a[0].String()
	}
	return v
}

func (s *Server) listNodes(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var nodes corev1.NodeList
	var pods []corev1.Pod
	var apps cellv1.AppList
	var said map[string]cell.Machine
	var gone corev1.ConfigMap
	var use machineUse
	if err := sideBySide(r.Context(),
		func(ctx context.Context) error { return s.Kube.List(ctx, &nodes) },
		func(ctx context.Context) (err error) { pods, err = s.cellPods(ctx); return },
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) (err error) { said, err = cell.ReadMachines(ctx, s.Kube); return },
		func(ctx context.Context) error {
			return client.IgnoreNotFound(s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MachinesGone}, &gone))
		},
		func(ctx context.Context) error { use = s.machineUse(ctx); return nil },
	); err != nil {
		return err
	}
	on, calls := placed(pods)
	parts := onlyParts(pods)
	out := []nodeView{}
	byName := map[string]*nodeView{}
	now := time.Now()
	for i := range nodes.Items {
		out = append(out, viewNode(&nodes.Items[i]))
	}
	for i := range out {
		v := &out[i]
		byName[v.Name] = v
		v.Site, v.Trusted = said[v.Name].Site, said[v.Name].Trusted
		v.Planned = cell.PlannedWork(&nodes.Items[i], said[v.Name], now)
		v.Apps = append(v.Apps, on[v.Name]...)
		v.Calls = append(v.Calls, calls[v.Name]...)
		slices.Sort(v.Calls)
		v.Parts = append(v.Parts, parts[v.Name]...)
		slices.Sort(v.Parts)
		v.System = slices.Contains(on[v.Name], "")
		v.Apps = slices.DeleteFunc(v.Apps, func(a string) bool { return a == "" })
	}
	ownOnes(byName, pods, apps.Items)
	for name := range gone.Data {
		if v := byName[name]; v != nil {
			v.Gone = true
		}
	}
	for i := range nodes.Items {
		n := &nodes.Items[i]
		since, by, ok := strings.Cut(said[n.Name].Leaving, " ")
		if !ok {
			continue
		}
		unix, _ := strconv.ParseInt(since, 10, 64)
		l := &leaving{Since: time.Unix(unix, 0).UTC(), By: by, Stage: "moving", Data: use.disks[n.Name].Held}
		if n.Labels[cell.LabelLeave] != "" {
			l.Stage = "stopping"
		}
		byName[n.Name].Leaving = l
	}
	use.onto(byName)
	markUnmeasured(out, now)
	for i := range out {
		slices.Sort(out[i].Apps)
	}
	// The server first, then by name.
	slices.SortFunc(out, func(a, b nodeView) int {
		if a.Role != b.Role {
			return strings.Compare(b.Role, a.Role)
		}
		return strings.Compare(a.Name, b.Name)
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// sideBySide makes reads that do not need each other's answer side by side. The
// first that fails ends the others.
func sideBySide(ctx context.Context, reads ...func(context.Context) error) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, read := range reads {
		g.Go(func() error { return read(ctx) })
	}
	return g.Wait()
}

// cellPods are the pods of the apps and of the cell's own services that
// run or wait to; the API reads no other namespace (E-70). That is a read
// per app, which the parts of a page that ask at the same moment share;
// whoever decides something reads for themselves.
func (s *Server) cellPods(ctx context.Context) ([]corev1.Pod, error) {
	if ctx.Value(answersGet{}) == nil {
		return s.readPods(ctx)
	}
	return cell.Together(ctx, &s.asked, "pods", s.readPods)
}

func (s *Server) readPods(ctx context.Context) ([]corev1.Pod, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	lists := make([]corev1.PodList, len(apps.Items)+1)
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	g.Go(func() error { return s.Kube.List(ctx, &lists[0], client.InNamespace(cell.SystemNamespace)) })
	for i, a := range apps.Items {
		g.Go(func() error { return s.appList(ctx, &lists[i+1], "app-"+a.Name) })
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var pods []corev1.Pod
	for _, l := range lists {
		pods = append(pods, l.Items...)
	}
	return slices.DeleteFunc(pods, func(p corev1.Pod) bool {
		return p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed
	}), nil
}

// running maps each machine to the apps with a running pod on it, "" for
// the cell's own services.
func (s *Server) running(ctx context.Context) (map[string][]string, error) {
	pods, err := s.cellPods(ctx)
	if err != nil {
		return nil, err
	}
	on, _ := placed(pods)
	return on, nil
}

// placed maps each machine to the apps with a pod on it ("" for the
// cell's own services) and to the apps whose call server runs there
// (E-448).
func placed(pods []corev1.Pod) (on, calls map[string][]string) {
	on, calls = map[string][]string{}, map[string][]string{}
	for _, p := range pods {
		if p.Spec.NodeName == "" {
			continue
		}
		app, ok := strings.CutPrefix(p.Namespace, "app-")
		if !ok {
			app = ""
		}
		if !slices.Contains(on[p.Spec.NodeName], app) {
			on[p.Spec.NodeName] = append(on[p.Spec.NodeName], app)
		}
		if ok && p.Labels["app.kubernetes.io/name"] == "cell-sfu" && !slices.Contains(calls[p.Spec.NodeName], app) {
			calls[p.Spec.NodeName] = append(calls[p.Spec.NodeName], app)
		}
	}
	return on, calls
}

// onlyParts maps each machine to the apps of which only a part runs there,
// their database or sign-in for one, while the program runs on another.
func onlyParts(pods []corev1.Pod) map[string][]string {
	at, program := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, p := range pods {
		app, ok := strings.CutPrefix(p.Namespace, "app-")
		if !ok || p.Spec.NodeName == "" {
			continue
		}
		in := at
		if p.Labels[cellv1.LabelApp] == app && !cell.PlatformPod(p.Labels) && p.Labels["app.kubernetes.io/name"] != "cell-sfu" {
			in = program
		}
		if in[app] == nil {
			in[app] = map[string]bool{}
		}
		in[app][p.Spec.NodeName] = true
	}
	out := map[string][]string{}
	for app, machines := range at {
		for m := range machines {
			if program[app] != nil && !program[app][m] {
				out[m] = append(out[m], app)
			}
		}
	}
	return out
}

// ownOnes counts people's assistants and own apps on each machine, and the
// memory they reserve there.
func ownOnes(nodes map[string]*nodeView, pods []corev1.Pod, apps []cellv1.App) {
	kinds := map[string]bool{} // of the personal ones, whether it is an assistant
	for i := range apps {
		if apps[i].Spec.Owner != "" {
			kinds[apps[i].Name] = apps[i].Spec.IsAssistant()
		}
	}
	seen := map[[2]string]bool{}
	for _, p := range pods {
		app, _ := strings.CutPrefix(p.Namespace, "app-")
		assistant, ok := kinds[app]
		v := nodes[p.Spec.NodeName]
		if !ok || v == nil {
			continue
		}
		at := &v.OwnApps
		if assistant {
			at = &v.Assistants
		}
		if *at == nil {
			*at = &ownOnMachine{}
		}
		for _, c := range p.Spec.Containers {
			(*at).Memory += c.Resources.Requests.Memory().Value()
		}
		if k := [2]string{v.Name, app}; !seen[k] {
			seen[k] = true
			(*at).Count++
		}
	}
}

// describeMachine sets what an admin says about a machine (E-350): its
// site and whether it is trusted. The operator puts it on the machine,
// where the scheduler places apps by it. It moves nothing: a change that
// would leave an app on a machine it may no longer run on is refused, the
// app's placement changes first (through its approval).
func (s *Server) describeMachine(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	name := r.PathValue("name")
	var req struct {
		Site    *string `json:"site"`
		Trusted *bool   `json:"trusted"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var node corev1.Node
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &node); apierrors.IsNotFound(err) {
		return errorf(http.StatusNotFound, "There is no machine called %s | It was removed, or it has another name. | See what is there (listNodes)", name)
	} else if err != nil {
		return err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return err
	}
	m := said[name]
	if req.Site != nil {
		m.Site = strings.TrimSpace(*req.Site)
	}
	if req.Trusted != nil {
		m.Trusted = *req.Trusted
	}
	if errs := validation.IsValidLabelValue(m.Site); len(errs) > 0 {
		return errorf(http.StatusBadRequest, "%q does not work as a place | Letters, digits, dashes and dots, 63 at most, no spaces. | Try one like berlin.", m.Site)
	}
	on, err := s.running(ctx)
	if err != nil {
		return err
	}
	for _, name := range on[node.Name] {
		var app cellv1.App
		if name == "" {
			continue
		}
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &app); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		if !cell.Allows(&app.Spec, &node, m) {
			return errorf(http.StatusConflict, "%s cannot stay where it is | It runs on %s: %s. | Change where %s runs first.", name, node.Name, why(&app.Spec, m), name)
		}
	}
	if err := cell.PutMachine(ctx, s.Kube, name, m); err != nil {
		return err
	}
	v := viewNode(&node)
	v.Site, v.Trusted, v.Planned = m.Site, m.Trusted, cell.PlannedWork(&node, m, time.Now())
	writeJSON(w, http.StatusOK, v)
	return nil
}

// planMachine sets planned work on a machine (E-421): until a time at most
// a day ahead, by the admin who set it. The machine's watchdog and the
// cell's health checks leave the machine alone until then.
func (s *Server) planMachine(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Until time.Time `json:"until"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	now := time.Now()
	if !req.Until.After(now) || req.Until.Sub(now) > cell.MaxPlanned {
		return errorf(http.StatusBadRequest, "This is too long | For at most 24 hours, so nobody forgets that the cell repairs nothing meanwhile. | Pick an earlier end.")
	}
	until := req.Until.UTC().Truncate(time.Second)
	actionDetail(r.Context(), "until "+until.Format(cell.Stamp))
	return s.setPlanned(w, r, &cell.Window{Until: until, By: c.Username})
}

// endPlanned ends a machine's planned work now; its record stays, so an
// incident that follows says when it ended.
func (s *Server) endPlanned(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	return s.setPlanned(w, r, nil)
}

// setPlanned puts window on the machine of the request, nil to end the
// one it has now.
func (s *Server) setPlanned(w http.ResponseWriter, r *http.Request, window *cell.Window) error {
	ctx := r.Context()
	name := r.PathValue("name")
	var node corev1.Node
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &node); apierrors.IsNotFound(err) {
		return errorf(http.StatusNotFound, "There is no machine called %s | It was removed, or it has another name. | See what is there (listNodes)", name)
	} else if err != nil {
		return err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return err
	}
	m := said[name]
	now := time.Now()
	switch {
	case window != nil:
		m.Planned = window
	case m.Planned != nil && m.Planned.Until.After(now):
		m.Planned.Until = now.UTC().Truncate(time.Second)
	}
	if err := cell.PutMachine(ctx, s.Kube, name, m); err != nil {
		return err
	}
	v := viewNode(&node)
	v.Site, v.Trusted, v.Planned = m.Site, m.Trusted, cell.PlannedWork(&node, m, now)
	writeJSON(w, http.StatusOK, v)
	return nil
}

// why says in plain words why an app of spec may not run on a machine
// described as m (its architecture aside).
func why(spec *cellv1.AppSpec, m cell.Machine) string {
	p := spec.Placement
	switch {
	case p.Site != "" && p.Site != m.Site:
		return "it stays in site " + p.Site
	case p.Sensitive && !m.Trusted:
		return "it is sensitive and runs only on trusted machines"
	case spec.Owner != "" && m.Trusted:
		return "it is a personal app, and those never run on trusted machines"
	}
	return "its images do not run on this machine"
}

// machineUse is what the machines use now, by name, as far as the metrics
// store and Longhorn tell; without Longhorn there are no disks.
type machineUse struct {
	cpu, memory, growth map[string]float64
	images              map[string]int64
	disks               map[string]disk
	// warned are the findings that are open: a warning ends a little later than
	// it begins, and until then everyone says the same.
	warned map[string]bool
}

func (s *Server) machineUse(ctx context.Context) machineUse {
	var u machineUse
	var wg sync.WaitGroup
	wg.Go(func() {
		var err error
		if u.cpu, u.memory, err = s.nodesNow(ctx); err != nil {
			s.log().Warn("no machine usage from the metrics store", "error", err)
		}
	})
	wg.Go(func() { u.growth, u.images = s.diskGrowth(ctx) })
	wg.Go(func() { u.disks, _ = s.usableDisks(ctx) })
	wg.Go(func() {
		st, err := health.Load(ctx, s.Kube, time.Now())
		if err != nil {
			s.log().Warn("no health to say which disk runs short", "error", err)
		}
		u.warned = map[string]bool{}
		for _, f := range st.Findings {
			u.warned[f.ID] = true
		}
	})
	wg.Wait()
	return u
}

// instant asks the metrics store for what is now.
func (s *Server) instant(ctx context.Context, promql string) ([]cell.Series, error) {
	return s.query(ctx, "/api/v1/query", url.Values{"query": {promql}})
}

// diskGrowth is how many bytes a day each machine's disk grows (E-266), and
// how many the images take there that nothing uses.
func (s *Server) diskGrowth(ctx context.Context) (map[string]float64, map[string]int64) {
	growth, err := cell.DiskGrowth(ctx, s.instant)
	images, imagesErr := cell.DiskImages(ctx, s.instant)
	if err := errors.Join(err, imagesErr); err != nil {
		s.log().Warn("no disk growth from the metrics store", "error", err)
	}
	return growth, images
}

// onto puts the use on the machines; what was not told stays empty, and
// the disk the machine's capacity.
func (u machineUse) onto(nodes map[string]*nodeView) {
	for name, v := range nodes {
		c, okC := u.cpu[name]
		m, okM := u.memory[name]
		if okC && okM {
			b := int64(m)
			v.CPUUsed, v.MemoryUsed = &c, &b
		}
		if g, ok := u.growth[name]; ok {
			day := int64(g)
			v.DiskGrowth = &day
		}
		if d := u.disks[name]; d.Size > 0 {
			used := d.Size - d.Free
			v.Disk, v.DiskUsed, v.DiskImages = d.Size, &used, min(u.images[name], used)
			short, _ := health.DiskShort(d.Size, used, v.DiskImages, u.growth[name])
			v.DiskShort = short || u.warned[health.DiskFinding(name)]
		}
	}
}

// metricsGrace is how long a machine may be ready without a measurement:
// its collector starts with the machine, reads every 15 s and the processor
// needs two readings.
const metricsGrace = 2 * time.Minute

// markUnmeasured flags ready machines without a measurement while others
// have one; without any, the metrics store itself is away.
func markUnmeasured(nodes []nodeView, now time.Time) {
	if !slices.ContainsFunc(nodes, func(v nodeView) bool { return v.CPUUsed != nil }) {
		return
	}
	for i := range nodes {
		v := &nodes[i]
		v.Unmeasured = v.Ready && v.CPUUsed == nil && now.Sub(v.Since) > metricsGrace
	}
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

// goneAfter is how long a machine must be away before it may be declared
// gone: a reboot or a short outage is not a dead machine.
const goneAfter = 30 * time.Minute

// declareGone takes an admin's word that a machine is dead and will not come
// back (E-229). The operator then moves its apps to the other machines and
// restores from the last backup what was on it alone; what no backup holds
// starts empty. Declaring it again retries a move that failed.
func (s *Server) declareGone(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	name := r.PathValue("name")
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return err
	}
	var node *nodeView
	others := false
	for i := range nodes.Items {
		v := viewNode(&nodes.Items[i])
		if v.Name == name {
			node = &v
		} else if v.Ready {
			others = true
		}
	}
	switch {
	case node == nil:
		return errorf(http.StatusNotFound, "There is no machine called %s | It was removed, or it has another name. | See what is there (listNodes)", name)
	case node.Role == "server":
		return errorf(http.StatusConflict, "This machine cannot go | %s is the one the cell runs on. | To change servers, move the whole cell: Backups, Take it along.", name)
	case node.Ready:
		return errorf(http.StatusConflict, "%s is there and works | Only a machine that no longer answers can be given up. | To take it out, remove it: its apps move first.", name)
	case s.now().Sub(node.Since) < goneAfter:
		return errorf(http.StatusConflict, "Too early to give this machine up | %s is away only since %s and may come back. | Wait until it has been away for %s.", name,
			node.Since.UTC().Format(cell.Stamp), cell.Took(goneAfter))
	case !others:
		return errorf(http.StatusConflict, "The apps have nowhere to go | %s is the only machine that can run them right now. | Add a machine first (listNodes)", name)
	}
	if err := s.patchConfig(ctx, cell.MachinesGone, map[string]string{name: fmt.Sprintf("%d %s", s.now().Unix(), c.Username)}); err != nil {
		return err
	}
	node.Gone = true
	writeJSON(w, http.StatusAccepted, node)
	return nil
}

// createJoin makes a join key, valid for an hour (policy cell-api-join-keys
// allows no longer), and the command that joins a machine with it.
func (s *Server) createJoin(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if s.Join == nil {
		return errorf(http.StatusConflict, "This cell runs on one machine only | It was set up that way, so no second one can join. | To grow, move it to a new server: Backups, Take it along.")
	}
	key, expires, err := s.newJoinKey(r.Context(), "machine join, created by "+c.Username)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		// The key is pasted when the script asks for it: it stays out of
		// URLs (logs) and off the command line (shell history, ps), E-64.
		"command":   joinCommand(s.Join.APIHost),
		"key":       key,
		"expiresAt": expires,
	})
	return nil
}

// newJoinKey makes a join key that works for an hour.
func (s *Server) newJoinKey(ctx context.Context, why string) (string, time.Time, error) {
	id, secret := randomToken(6), randomToken(16)
	expires := s.now().Add(joinTTL).UTC().Truncate(time.Second)
	return id + "." + secret, expires, s.Kube.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "bootstrap-token-" + id, Namespace: metav1.NamespaceSystem},
		Type:       corev1.SecretTypeBootstrapToken,
		StringData: map[string]string{
			"token-id": id, "token-secret": secret, "expiration": expires.Format(time.RFC3339),
			"usage-bootstrap-authentication": "true", "usage-bootstrap-signing": "true",
			"auth-extra-groups": joinGroup, "description": why,
		},
	})
}

// joinScript is the script the join command runs on the new machine. It
// needs no login and holds nothing secret (the server's address and the CA's
// hash). It asks for the join key on the terminal (or takes CELL_JOIN_KEY,
// for a run without one), and k3s on the server checks the key when the
// machine joins. Once the machine is in, the operator deletes the key
// (E-64).
//
// Piped into bash as the user, it runs the join through sudo itself, with
// the terminal as its input: so sudo keeps it in the foreground (sudo-rs
// runs a piped "| sudo bash" in the background, where reading the terminal
// stops it for good) and it can ask for the password and the key.
func (s *Server) joinScript(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if s.Join == nil {
		return errorf(http.StatusConflict, "This cell runs on one machine only | It was set up that way, so no second one can join. | To grow, move it to a new server: Backups, Take it along.")
	}
	// A machine joins with IPv6 when the cell's pods have it (E-432,
	// E-435): all but a cell installed with CELL_IPV6=0.
	var nodes corev1.NodeList
	if err := s.Kube.List(r.Context(), &nodes); err != nil {
		return err
	}
	ipv6 := 0
	if cellv1.NetworkOf(nodes.Items).Dual {
		ipv6 = 1
	}
	cmd := joinCommand(s.Join.APIHost)
	w.Header().Set("Content-Type", "text/x-shellscript")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := fmt.Fprintf(w, `#!/usr/bin/env bash
# Joins this machine to the cell (E-44):
#
#   %s
#
# It asks for the join key from the console on the terminal: the key stays
# off the command line (E-64).
set -euo pipefail
# Read as a whole before running: a download cut short runs nothing.
{
f=$(mktemp)
trap 'rm -f "$f"' EXIT
cat >"$f" <<'CELL_JOIN_SCRIPT'
key=${CELL_JOIN_KEY:-}
if [ -z "$key" ]; then
  if ! [ -t 0 ]; then
    echo "error: no terminal to ask for the join key on: run this in a terminal (or set CELL_JOIN_KEY):" >&2
    echo '  %s' >&2
    exit 1
  fi
  printf 'Join key (from the console): ' >&2
  IFS= read -rs key || { echo "error: no join key" >&2; exit 1; }
  printf '\n' >&2
fi
key=${key//[[:space:]]/}
[[ $key =~ ^[a-z0-9]{6}\.[a-z0-9]{16}$ ]] || { echo "error: that is not a join key from the console" >&2; exit 1; }
CELL_JOIN_SERVER=%s
CELL_JOIN_TOKEN=K10%s::$key
CELL_IPV6=%d
unset CELL_JOIN_KEY key
`, cmd, cmd, s.Join.Server, s.Join.CAHash, ipv6); err != nil {
		return err
	}
	if _, err := w.Write(s.Join.Script); err != nil {
		return err
	}
	_, err := fmt.Fprint(w, "CELL_JOIN_SCRIPT\n"+asRoot("CELL_JOIN_KEY")+"\n}\n")
	return err
}

// asRoot is the end of a script people pipe into bash: it runs the file $f
// as root with the script's arguments and the environment variable env.
func asRoot(env string) string {
	return strings.ReplaceAll(`# The script gets the terminal as its input only as the terminal's foreground
# job: in the background, reading it would stop it for good.
fg=$(ps -o pgid=,tpgid= -p $$ 2>/dev/null | awk '{print ($1 == $2)}') || fg=0
run=(bash "$f" "$@")
[ "$(id -u)" -eq 0 ] || run=(sudo ${ENV:+--preserve-env=ENV} bash "$f" "$@")
if [ "$fg" = 1 ] && { true </dev/tty; } 2>/dev/null; then
  "${run[@]}" </dev/tty
else
  "${run[@]}" </dev/null
fi`, "ENV", env)
}

// joinCommand is the command the console shows.
func joinCommand(apiHost string) string {
	return fmt.Sprintf(`curl -fsSL https://%s/v0/nodes/join.sh | bash`, apiHost)
}

// randomToken returns n characters from [a-z0-9].
func randomToken(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		c, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars)))) // crypto/rand never fails
		b[i] = chars[c.Int64()]
	}
	return string(b)
}
