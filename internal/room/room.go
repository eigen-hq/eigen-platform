// Package room is the one rule on whether the cell's machines have room for
// what somebody wants to run (E-791): an app from anywhere, or a service of
// the cell. It says no only to what the scheduler could not place, and always
// why. The operator asks it before it installs, the API before it takes an
// install and for whoever plans one.
package room

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// Wish is one thing somebody wants to run: an app by its Spec, or one of the
// cell's own services by the memory it needs.
type Wish struct {
	Name, Title string
	Spec        *cellv1.AppSpec
	Service     int64
	// Runs: the service runs already, so it has its room.
	Runs bool
	// Mail: the cell's own mail server, which starts when first used (E-797).
	Mail bool
	// Step is the memory a step of an install takes for as long as it runs,
	// such as a build: on the first machine, and nothing makes way for it by
	// itself (E-912).
	Step int64
}

const (
	Yes = "yes"
	No  = "no"
	// Unknown: a chart's pods show only once they run, or the machine it may
	// run on is away.
	Unknown = "unknown"
)

// Why there is no room.
const (
	// Memory: the machines together have too little.
	Memory = "memory"
	// OneMachine: together they have enough, no single one does.
	OneMachine = "one-machine"
	Disk       = "disk"
	// FirstMachine: the cell's own mail server, or a step of an install, has
	// no room on the first machine, the only one it runs on; one more machine
	// does not help.
	FirstMachine = "first-machine"
	// Placement: it may run on none of the cell's machines.
	Placement = "placement"
	// Spare: a service of the cell leaves a fifth of the memory free.
	Spare = "spare"
)

// Fit is the answer to a Wish.
type Fit struct {
	Name  string `json:"name"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind"`
	// Memory and Disk are what it needs, in bytes; a chart's at least.
	Memory int64  `json:"memory"`
	Disk   int64  `json:"disk,omitempty"`
	Fits   string `json:"fits"`
	// Tight: it fits, and leaves less than a fifth of the memory free.
	Tight bool `json:"tight,omitempty"`
	// Stops are the extras that make way for it (E-700).
	Stops []string `json:"stops,omitempty"`
	Code  string   `json:"code,omitempty"`
	Why   string   `json:"why,omitempty" said:"platform"`
}

type machine struct {
	cell.MachineRoom
	node *corev1.Node
	said cell.Machine
	// passing is the memory of what makes way for an app without anyone's
	// doing: the copy that tries out a backup, which the scheduler stops for it
	// (E-601), and what still ends of an app that is gone.
	passing int64
}

func (m *machine) free() int64 { return max(0, m.Memory-m.Requested) }

// forApps is what an app or the mail server finds: a backup is tried out
// again another day.
func (m *machine) forApps() int64 { return max(0, m.Memory-m.Requested+m.passing) }

// freeFor is what x has left for spec. A copy is something to try or to look
// into, never worth an app: it takes no more than really lies idle, also
// where what runs uses more than it asked for (E-909).
func (m *machine) freeFor(spec *cellv1.AppSpec) int64 {
	switch {
	case spec == nil:
		return m.free()
	case spec.CopyOf == nil:
		return m.forApps()
	case m.Used == 0:
		return m.free()
	}
	return max(0, min(m.free(), m.node.Status.Capacity.Memory().Value()-m.Used))
}

// Machines are the cell's machines with the room each has left.
type Machines struct {
	list []machine
	// disks are what each disk takes; nil on a cell that does not measure it.
	disks []health.Disk
	// insist are the extras an admin wants to run in any case.
	insist map[string]bool
	// mail is the memory the cell's own mail server takes once it starts, 0
	// while it runs or the cell has none.
	mail int64
}

// Of are the machines as nodes, with what cell.Machine says of each and the
// room the pods leave.
func Of(nodes []corev1.Node, said map[string]cell.Machine, rooms []cell.MachineRoom, disks []health.Disk) *Machines {
	m := &Machines{disks: slices.Clone(disks)}
	for i := range nodes {
		n := &nodes[i]
		at := slices.IndexFunc(rooms, func(r cell.MachineRoom) bool { return r.Name == n.Name })
		r := cell.MachineRoom{Name: n.Name, Memory: n.Status.Allocatable.Memory().Value()}
		if at >= 0 {
			r = rooms[at]
			r.Extras = maps.Clone(r.Extras)
		}
		r.Open = cell.NodeReady(n) && !n.Spec.Unschedulable && said[n.Name].Leaving == ""
		m.list = append(m.list, machine{MachineRoom: r, node: n, said: said[n.Name]})
	}
	slices.SortFunc(m.list, func(a, b machine) int { return cmp.Compare(a.Name, b.Name) })
	return m
}

// Read reads the machines and holds the room of what is being installed and
// has no pods yet, so two installs at once do not count the same room. rooms
// is what the pods on each machine ask for; nil reads what the operator last
// wrote of it, as what they really use is always read.
func Read(ctx context.Context, rd client.Reader, rooms []cell.MachineRoom) (*Machines, error) {
	var nodes corev1.NodeList
	var apps cellv1.AppList
	var changes cellv1.ChangeRequestList
	for _, l := range []client.ObjectList{&nodes, &apps, &changes} {
		if err := rd.List(ctx, l); err != nil {
			return nil, err
		}
	}
	said, err := cell.ReadMachines(ctx, rd)
	if err != nil {
		return nil, err
	}
	var told []cell.MachineRoom
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsRoom}, &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	if raw := cm.Data[cell.ModelsRoomKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &told); err != nil {
			return nil, fmt.Errorf("ConfigMap %s: %w", cell.ModelsRoom, err)
		}
	}
	if rooms == nil {
		rooms = told
	}
	for i := range rooms {
		// What the machines really use only the operator's round measures.
		if at := slices.IndexFunc(told, func(r cell.MachineRoom) bool { return r.Name == rooms[i].Name }); at >= 0 {
			rooms[i].Used, rooms[i].Swapped = told[at].Used, told[at].Swapped
		}
	}
	disks, measured, err := health.Disks(ctx, rd)
	if err != nil {
		return nil, err
	}
	if measured && disks == nil {
		disks = []health.Disk{}
	}
	m := Of(nodes.Items, said, rooms, disks)
	var extras corev1.ConfigMap
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Extras}, &extras); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	m.insist = map[string]bool{}
	for name, mode := range extras.Data {
		m.insist[name] = mode == cell.ScanOn
	}
	var own corev1.ConfigMap
	if err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &own); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	if raw := own.Data[cell.OwnMailAsleep]; raw != "" {
		if m.mail, err = strconv.ParseInt(raw, 10, 64); err != nil {
			return nil, fmt.Errorf("ConfigMap %s: %s: %w", cell.OwnMail, cell.OwnMailAsleep, err)
		}
	}
	here := map[string]bool{}
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Hidden() {
			continue
		}
		here[a.Name] = true
		if a.DeletionTimestamp.IsZero() && (a.Status.Phase == "" || a.Status.Phase == cellv1.PhaseInstalling) {
			m.hold(a.Name, &a.Spec)
		}
	}
	for i := range m.list {
		for name, n := range m.list[i].Apps {
			if !here[name] {
				m.list[i].passing += n
			}
		}
	}
	for _, c := range changes.Items {
		var spec cellv1.AppSpec
		if c.Spec.Action == "install" && c.Status.Phase == cellv1.RunRunning && !here[c.Spec.App] &&
			c.Spec.Patch != nil && json.Unmarshal(c.Spec.Patch.Raw, &spec) == nil {
			m.hold(c.Spec.App, &spec)
		}
	}
	return m, nil
}

// Waiting are the installs somebody said yes to that wait for room, in the
// order they were asked for.
func Waiting(changes []cellv1.ChangeRequest) []Wish {
	changes = slices.SortedFunc(slices.Values(changes), func(a, b cellv1.ChangeRequest) int {
		return cmp.Or(a.CreationTimestamp.Compare(b.CreationTimestamp.Time), cmp.Compare(a.Name, b.Name))
	})
	var out []Wish
	for _, c := range changes {
		var spec cellv1.AppSpec
		if c.Spec.Action == "install" && c.Spec.Approval.Decision != "Rejected" && c.Status.Phase == cellv1.RunPending && c.Status.Code == cellv1.CodeNoRoom &&
			c.Spec.Patch != nil && json.Unmarshal(c.Spec.Patch.Raw, &spec) == nil {
			out = append(out, Wish{Name: c.Spec.App, Title: spec.Title, Spec: &spec})
		}
	}
	return out
}

// Free is the memory the open machines have left for spec, nil for an app in
// general.
func (m *Machines) Free(spec *cellv1.AppSpec) (n int64) {
	if spec == nil {
		spec = &cellv1.AppSpec{}
	}
	for i := range m.list {
		if m.list[i].Open {
			n += m.list[i].freeFor(spec)
		}
	}
	return n
}

// Size is the memory the open machines offer in all.
func (m *Machines) Size() (n int64) {
	for i := range m.list {
		if m.list[i].Open {
			n += m.list[i].Memory
		}
	}
	return n
}

// Takes is what all machines hold now, in memory and on their disks: what one
// machine that takes their place needs.
func (m *Machines) Takes() (memory, disk int64) {
	for _, x := range m.list {
		memory += max(x.Used, x.Requested)
	}
	for _, d := range m.disks {
		disk += max(d.Size-d.Free, 0)
	}
	return memory, disk
}

// Disk is the most one disk takes; ok is false when nobody measures it.
func (m *Machines) Disk() (int64, bool) {
	i := m.roomiest()
	if i < 0 {
		return 0, m.disks != nil
	}
	return m.disks[i].Room(), true
}

// roomiest is the disk that takes the largest volume, or -1.
func (m *Machines) roomiest() int {
	best := -1
	for i, d := range m.disks {
		if best < 0 || d.Room() > m.disks[best].Room() {
			best = i
		}
	}
	return best
}

// Uses is the memory each app holds on the open machines.
func (m *Machines) Uses() map[string]int64 {
	out := map[string]int64{}
	for _, x := range m.list {
		for app, n := range x.Apps {
			if x.Open {
				out[app] += n
			}
		}
	}
	return out
}

// Extras is the memory of each extra that runs.
func (m *Machines) Extras() map[string]int64 {
	out := map[string]int64{}
	for _, x := range m.list {
		for name, n := range x.Extras {
			out[name] += n
		}
	}
	return out
}

// Insists tells whether an admin wants extra name to run in any case.
func (m *Machines) Insists(name string) bool { return m.insist[name] }

// Without are the machines as they were if an app or extra ran no pod.
func (m *Machines) Without(name string) *Machines {
	c := m.Clone()
	for i := range c.list {
		gone := c.list[i].Apps[name] + c.list[i].Extras[name]
		c.list[i].Requested, c.list[i].Used = c.list[i].Requested-gone, max(0, c.list[i].Used-gone)
		delete(c.list[i].Extras, name)
	}
	return c
}

// Clone is a copy to try something on.
func (m *Machines) Clone() *Machines {
	c := &Machines{list: slices.Clone(m.list), disks: slices.Clone(m.disks), insist: m.insist, mail: m.mail}
	for i := range c.list {
		c.list[i].Extras = maps.Clone(c.list[i].Extras)
	}
	return c
}

// hold takes the memory an app being installed asks for beyond what its pods
// hold already. Its volumes are the disks' to count.
func (m *Machines) hold(name string, spec *cellv1.AppSpec) {
	var placed int64
	for _, x := range m.list {
		placed += x.Apps[name]
	}
	for _, p := range slices.Backward(slices.Sorted(slices.Values(spec.PodsMemory()))) {
		if placed >= p {
			placed -= p
			continue
		}
		if i := m.most(spec, false); i >= 0 {
			m.list[i].Requested += p - placed
		}
		placed = 0
	}
}

// most is the machine spec may run on with the most room, or -1; with makeWay
// what the extras on it hold counts as room.
func (m *Machines) most(spec *cellv1.AppSpec, makeWay bool) int {
	best, room := -1, int64(-1)
	for i := range m.list {
		x := &m.list[i]
		if !x.Open || spec != nil && !cell.Allows(spec, x.node, x.said) {
			continue
		}
		have := x.freeFor(spec)
		if makeWay {
			have += m.yields(x)
		}
		if have > room {
			best, room = i, have
		}
	}
	return best
}

// yields is the memory on x of the extras the scheduler stops for an app
// (their priority is below it), but for those an admin insists on.
func (m *Machines) yields(x *machine) (n int64) {
	for name, b := range x.Extras {
		if !m.insist[name] {
			n += b
		}
	}
	return n
}

// Judge answers wishes in their order, each with the room the ones before it
// leave. The machines keep what fits.
func (m *Machines) Judge(wishes ...Wish) []Fit {
	out := make([]Fit, 0, len(wishes))
	for _, w := range wishes {
		next := m.Clone()
		f := next.judge(w)
		if f.Fits == No && m.mail > 0 && w.Spec != nil && w.Spec.UsesMail() && !w.Spec.MustHaveMail() {
			// It runs without mail too, and the operator starts the mail
			// server for it once that has room (IdleReconciler).
			next = m.Clone()
			next.mail = 0
			if f = next.judge(w); f.Fits == Yes {
				f.Why = "It sends no mail until the cell's mail server has room."
			}
			next.mail = m.mail
		}
		if f.Fits != No {
			*m = *next
		}
		out = append(out, f)
	}
	return out
}

func (m *Machines) judge(w Wish) Fit {
	if w.Mail {
		f := Fit{Name: w.Name, Title: w.Title, Kind: "service", Memory: m.mail, Fits: Yes}
		if stops, why := m.startMail(); why != "" {
			f.Fits, f.Code, f.Why = No, FirstMachine, why
		} else {
			f.Stops = stops
		}
		return f
	}
	if w.Step > 0 {
		return m.step(w)
	}
	if w.Spec == nil {
		return m.service(w)
	}
	f := Fit{Name: w.Name, Title: w.Title, Kind: "app", Fits: Yes}
	pods, disks := w.Spec.PodsMemory(), w.Spec.Disks()
	for _, p := range pods {
		f.Memory += p
	}
	for _, d := range disks {
		f.Disk += d
	}
	no := func(code, why string, args ...any) Fit {
		f.Fits, f.Code, f.Why = No, code, fmt.Sprintf(why, args...)
		return f
	}
	var may, open int
	var free int64 // of the machines it may run on
	for i := range m.list {
		x := &m.list[i]
		if !cell.Allows(w.Spec, x.node, x.said) {
			continue
		}
		may++
		if x.Open {
			open++
			free += x.freeFor(w.Spec)
		}
	}
	switch {
	case len(m.list) == 0:
		f.Fits, pods = Unknown, nil // nobody told of any machine
	case may == 0:
		return no(Placement, "None of the cell's machines is one it may run on: it needs another processor type, place or level of trust.")
	case open == 0:
		f.Fits, f.Why = Unknown, "The machine it may run on does not answer right now, or is leaving."
		return f
	}
	slices.Sort(pods)
	stops := map[string]bool{}
	if w.Spec.UsesMail() {
		away, why := m.startMail()
		if why != "" {
			return no(FirstMachine, "It needs the cell's mail server. %s", why)
		}
		for _, name := range away {
			stops[name] = true
		}
	}
	for _, p := range slices.Backward(pods) {
		i := m.most(w.Spec, false)
		// The scheduler stops nothing for a copy: it has their priority (E-601).
		if m.list[i].freeFor(w.Spec) < p && w.Spec.CopyOf == nil {
			i = m.most(w.Spec, true)
		}
		x := &m.list[i]
		for _, name := range slices.Sorted(maps.Keys(x.Extras)) {
			if x.freeFor(w.Spec) >= p || w.Spec.CopyOf != nil {
				break
			}
			if !m.insist[name] {
				x.Requested -= x.Extras[name]
				delete(x.Extras, name)
				stops[name] = true
			}
		}
		if x.freeFor(w.Spec) < p {
			if free < f.Memory {
				return no(Memory, "It needs %s of memory, and %s is free.", health.Size(float64(f.Memory)), health.Left(float64(free)))
			}
			return no(OneMachine, "One part of it needs %s of memory on a single machine, and none has more than %s left for it.", health.Size(float64(p)), health.Left(float64(x.freeFor(w.Spec))))
		}
		x.Requested += p
		if x.Used > 0 {
			x.Used += p
		}
	}
	if m.disks != nil {
		slices.Sort(disks)
		most, _ := m.Disk()
		var placed int64
		for _, d := range slices.Backward(disks) {
			have, _ := m.Disk()
			if have < d {
				switch {
				case d <= most:
					// It would fit alone; the larger parts took the room.
					return no(Disk, "It needs %s of disk for its data, and there is room for %s of it.", health.Size(float64(f.Disk)), health.Left(float64(placed+max(have, 0))))
				case d < f.Disk:
					return no(Disk, "One part of its data alone needs %s of disk, and no disk has more than %s free for it.", health.Size(float64(d)), health.Left(float64(have)))
				}
				return no(Disk, "It needs %s of disk for its data, and no disk has more than %s free for it.", health.Size(float64(d)), health.Left(float64(have)))
			}
			// ponytail: its copies on other machines are not counted; Longhorn
			// runs a volume with fewer copies until there is room.
			if i := m.roomiest(); i >= 0 {
				m.disks[i].Promise -= d
			}
			placed += d
		}
	}
	f.Stops = slices.Sorted(maps.Keys(stops))
	f.Tight = !m.spare()
	if w.Spec.Source.Helm != nil {
		f.Fits, f.Why = Unknown, "It comes as a package whose parts show only once they run, so how much memory it needs is known only then."
	}
	return f
}

// first is the cell's first machine, or -1.
func (m *Machines) first() int {
	return slices.IndexFunc(m.list, func(x machine) bool {
		_, first := x.node.Labels["node-role.kubernetes.io/control-plane"]
		return first
	})
}

// First is the memory of the first machine and what it has left.
func (m *Machines) First() (size, free int64) {
	if i := m.first(); i >= 0 {
		return m.list[i].Memory, m.list[i].free()
	}
	return 0, 0
}

// StepAsks is the most a step of an install asks the scheduler for (E-1249).
// It takes more while it runs, of what nobody uses; where that is short, it
// is the first to go.
const StepAsks = 320 << 20

// forStep is what a step that asks for asks finds. Apps ask for more than they
// use, so on a small machine everything can be promised while much lies idle:
// what really does is enough for something that runs for minutes (E-1249). What
// was moved to the disk takes none of it (E-1250), nor does what the machine
// keeps free: below that it stops pods (E-1259).
func (m *machine) forStep(asks int64) int64 {
	if m.Used == 0 || m.free() < asks {
		return m.free()
	}
	size := m.node.Status.Capacity.Memory().Value()
	return max(0, size-m.Used+m.Swapped-cell.MemoryLine(size))
}

// ForStep is what a step of an install finds on the first machine, beside
// other steps that began and take others together; not ok when it takes
// nothing new right now.
func (m *Machines) ForStep(others int64) (free int64, ok bool) {
	i := m.first()
	if i < 0 || !m.list[i].Open {
		return 0, false
	}
	x := m.list[i]
	x.Requested += others
	if x.Used > 0 {
		x.Requested, x.Used = m.list[i].Requested, x.Used+others
	}
	return x.forStep(StepAsks), true
}

func (m *Machines) step(w Wish) Fit {
	f := Fit{Name: w.Name, Title: w.Title, Kind: "step", Memory: w.Step, Fits: Yes}
	i := m.first()
	switch {
	case i < 0 || !m.list[i].Open:
		f.Fits, f.Why = Unknown, "The first machine takes nothing new right now."
	case m.list[i].forStep(min(w.Step, StepAsks)) < w.Step:
		f.Fits, f.Code, f.Why = No, FirstMachine, fmt.Sprintf("Its next step needs %s of memory for a while on the first machine, which has %s free.", health.Size(float64(w.Step)), health.Left(float64(m.list[i].forStep(min(w.Step, StepAsks)))))
	default:
		m.list[i].Requested += min(w.Step, StepAsks)
		if m.list[i].Used > 0 {
			m.list[i].Used += w.Step
		}
	}
	return f
}

// startMail takes the room of the cell's own mail server, if it does not run
// yet: its ports are the first machine's, and extras make way for it. why
// says why it cannot start.
func (m *Machines) startMail() (stops []string, why string) {
	i := m.first()
	if m.mail == 0 || i < 0 {
		return nil, ""
	}
	x := &m.list[i]
	for _, name := range slices.Sorted(maps.Keys(x.Extras)) {
		if x.forApps() < m.mail && !m.insist[name] {
			x.Requested -= x.Extras[name]
			delete(x.Extras, name)
			stops = append(stops, name)
		}
	}
	if x.forApps() < m.mail {
		return nil, fmt.Sprintf("The mail server starts when somebody needs it and takes %s of memory on the first machine, which has %s free.", health.Size(float64(m.mail)), health.Left(float64(x.forApps())))
	}
	x.Requested, m.mail = x.Requested+m.mail, 0
	return stops, ""
}

// service judges a service the cell can do without: it runs only where a
// fifth of the memory stays free with it (E-700).
func (m *Machines) service(w Wish) Fit {
	f := Fit{Name: w.Name, Title: w.Title, Kind: "service", Memory: w.Service, Fits: Yes}
	if w.Runs {
		return f
	}
	i := m.most(nil, false)
	if i < 0 {
		f.Fits, f.Why = Unknown, "No machine takes anything new right now."
		return f
	}
	x := &m.list[i]
	if have := x.free(); have < w.Service {
		f.Fits, f.Code, f.Why = No, Memory, fmt.Sprintf("It needs %s of memory, and no machine has more than %s free.", health.Size(float64(w.Service)), health.Left(float64(have)))
		return f
	}
	x.Requested += w.Service
	if float64(x.Requested) > health.Busy*float64(x.Memory) || !m.spare() {
		f.Fits, f.Code, f.Why = No, Spare, "It would leave less than a fifth of the memory free, which the apps need when they get busy."
		return f
	}
	if x.Extras == nil {
		x.Extras = map[string]int64{}
	}
	x.Extras[w.Name] += w.Service
	return f
}

// spare is whether the open machines keep a fifth of their memory free.
func (m *Machines) spare() bool {
	var size, asked int64
	for i := range m.list {
		if m.list[i].Open {
			size, asked = size+m.list[i].Memory, asked+m.list[i].Requested-m.list[i].passing
		}
	}
	return float64(asked) <= health.Busy*float64(size)
}
