package health

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Capacity (E-357): whether the cell has room, and if not, the least a
// machine added should bring. All by rule, from what the pods request and
// what the machines used at their peak over a week (E-87) and how fast
// the disks fill (E-266).
const (
	// Busy is the share of memory or processor the cell may need at its
	// peak before it should grow: the rest absorbs a spike and a move.
	Busy = 0.8
	// roomFull is the cell's line (Disks): disks that are past it, or will be
	// within roomDays days, should grow, until roomBusy of them is in use then.
	roomFull, roomBusy, roomDays = 0.75, 0.65, 30.0
)

// ResourceRoom is memory (bytes) or processor (cores) on the ready machines.
type ResourceRoom struct {
	Size float64 `json:"size"`
	// Reserved is what the pods of the apps and the platform request.
	Reserved float64 `json:"reserved"`
	// Peak is the most in use at once over the last 7 days; absent without
	// the metrics store.
	Peak *float64 `json:"peak,omitempty"`
}

// Need is what the cell needs of it: the reservations, or the peak.
func (r ResourceRoom) Need() float64 { return max(r.Reserved, ptrOr(r.Peak)) }

func ptrOr(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

type DiskRoom struct {
	Size int64 `json:"size"`
	Used int64 `json:"used"`
	// Images is how much of Used images take that nothing uses: the machines
	// remove them by themselves (E-104), so they count neither as full nor as
	// growth.
	Images int64 `json:"images"`
	// Growth is how many bytes a day the disks grow together (E-266).
	Growth int64 `json:"growth"`
}

type Capacity struct {
	Enough  bool         `json:"enough"`
	Summary string       `json:"summary" said:"platform"`
	Memory  ResourceRoom `json:"memory"`
	CPU     ResourceRoom `json:"cpu"`
	Disk    *DiskRoom    `json:"disk,omitempty"`
	// Add is the least a machine added should bring; absent with ResourceRoom.
	Add *Addition `json:"add,omitempty"`
	// Spare names the machine whose loss the others could not absorb.
	Spare *Spare `json:"spare,omitempty"`
	// Short is Add without what only a machine's failure would take: what the
	// cell needs with every machine running. Nil when it runs short of nothing.
	Short   *Addition `json:"-"`
	Reasons []string  `json:"reasons" said:"platform"`
}

type Addition struct {
	Memory int64 `json:"memory,omitempty"`
	CPU    int   `json:"cpu,omitempty"`
	Disk   int64 `json:"disk,omitempty"`
}

// Spare: if Machine failed, Apps (their memory requests) would not fit on
// the others by Short bytes.
type Spare struct {
	Machine string   `json:"machine"`
	Apps    []string `json:"apps"`
	Short   int64    `json:"short"`
}

// MachineLoad is what a ready machine has and what its pods request.
type MachineLoad struct {
	Name           string
	Server         bool
	Memory, CPU    float64 // allocatable
	MemReq, CPUReq float64
	// AppMem is what the apps' pods on it request, by app.
	AppMem map[string]float64
}

// Judge applies the rule to the machines, the week's peaks and the disks.
func Judge(machines []MachineLoad, memPeak, cpuPeak *float64, disk *DiskRoom) Capacity {
	v := Capacity{Memory: ResourceRoom{Peak: memPeak}, CPU: ResourceRoom{Peak: cpuPeak}, Disk: disk, Reasons: []string{}}
	for _, m := range machines {
		v.Memory.Size += m.Memory
		v.Memory.Reserved += m.MemReq
		v.CPU.Size += m.CPU
		v.CPU.Reserved += m.CPUReq
	}
	add := Addition{}
	if need := v.Memory.Need(); need > Busy*v.Memory.Size {
		add.Memory = upGiB(need/Busy - v.Memory.Size)
		v.Reasons = append(v.Reasons, memoryNeed(v.Memory))
	}
	if need := v.CPU.Need(); need > Busy*v.CPU.Size {
		add.CPU = int(math.Ceil(need/Busy - v.CPU.Size))
		v.Reasons = append(v.Reasons, cpuNeed(v.CPU))
	}
	if d := disk; d != nil && d.Size > 0 {
		kept := float64(d.Used - d.Images)
		soon := kept + roomDays*float64(max(0, d.Growth))
		days := math.Inf(1)
		if d.Growth > 0 {
			days = (roomFull*float64(d.Size) - kept) / float64(d.Growth)
		}
		if kept > roomFull*float64(d.Size) || days < roomDays {
			add.Disk = upGiB(soon/roomBusy - float64(d.Size))
			why := fmt.Sprintf("%s of %s on the disks are taken.", Size(kept), Size(float64(d.Size)))
			if d.Growth > 0 {
				why += fmt.Sprintf(" %s more come each day.", Size(float64(d.Growth))) + fits(days)
			}
			v.Reasons = append(v.Reasons, why)
		}
	}
	// If a joined machine failed, could the others take its apps? The
	// server's loss stops the cell anyway.
	for _, m := range machines {
		if m.Server || len(machines) < 2 {
			continue
		}
		var need, free float64
		for _, mem := range m.AppMem {
			need += mem
		}
		for _, o := range machines {
			if o.Name != m.Name {
				free += max(0, o.Memory-o.MemReq)
			}
		}
		if short := upGiB(need - free); short > 0 && (v.Spare == nil || short > v.Spare.Short) {
			v.Spare = &Spare{Machine: m.Name, Apps: slices.Sorted(maps.Keys(m.AppMem)), Short: short}
		}
	}
	if short := add; short != (Addition{}) {
		v.Short = &short
	}
	if v.Spare != nil {
		add.Memory = max(add.Memory, v.Spare.Short)
		v.Reasons = append(v.Reasons, fmt.Sprintf("If %s failed, %s would not fit on the other machines: %s of memory short.",
			v.Spare.Machine, cell.AndList(v.Spare.Apps), Size(float64(v.Spare.Short))))
	}
	v.Enough = add == Addition{}
	if v.Enough {
		v.Summary = fmt.Sprintf("Room enough: memory at %d%% at its peak, processor at %d%%", pct(v.Memory.Need(), v.Memory.Size), pct(v.CPU.Need(), v.CPU.Size))
		if d := disk; d != nil && d.Size > 0 {
			v.Summary += fmt.Sprintf(", disks %d%% full", pct(float64(d.Used), float64(d.Size)))
		}
		v.Summary += "."
		return v
	}
	v.Add = &add
	var what []string
	if add.Memory > 0 {
		what = append(what, Size(float64(add.Memory))+" of memory")
	}
	if add.CPU > 0 {
		what = append(what, cell.Count(int(add.CPU), "core"))
	}
	if add.Disk > 0 {
		what = append(what, Size(float64(add.Disk))+" of disk")
	}
	v.Summary = "Add a machine with at least " + strings.Join(what, ", ") + ". " + v.Reasons[0]
	return v
}

func memoryNeed(r ResourceRoom) string {
	return fmt.Sprintf("At its peak the cell needs %s of memory, %d%% of %s.", Size(r.Need()), pct(r.Need(), r.Size), Size(r.Size))
}

func cpuNeed(r ResourceRoom) string {
	return fmt.Sprintf("At its peak the cell needs %.1f processor cores, %d%% of %.0f.", r.Need(), pct(r.Need(), r.Size), r.Size)
}

// upGiB rounds bytes up to whole GiB; nothing below zero.
func upGiB(b float64) int64 { return int64(math.Ceil(max(0, b)/(1<<30))) << 30 }

func pct(part, whole float64) int {
	if whole <= 0 {
		return 0
	}
	return int(math.Round(100 * part / whole))
}

// Size says bytes for people, in GB as the console does (GiB).
func Size(b float64) string {
	if b < 1<<30 {
		return fmt.Sprintf("%.0f MB", b/(1<<20))
	}
	if g := b / (1 << 30); g < 10 {
		return strconv.FormatFloat(math.Round(g*10)/10, 'f', -1, 64) + " GB"
	}
	return fmt.Sprintf("%.0f GB", b/(1<<30))
}

// Left says bytes that are free, never rounded up: "it needs 3 GB" beside
// "3 GB free" would say that it fits.
func Left(b float64) string {
	g := b / (1 << 30)
	switch {
	case g >= 10:
		b = math.Floor(g) * (1 << 30)
	case g >= 1:
		b = math.Floor(g*10) / 10 * (1 << 30)
	}
	return Size(b)
}

// Loads are the ready machines that are not leaving (E-266), by name, with
// what the given pods on them request.
func Loads(nodes []corev1.Node, said map[string]cell.Machine, pods []corev1.Pod) []MachineLoad {
	var out []MachineLoad
	for _, n := range nodes {
		if !cell.NodeReady(&n) || said[n.Name].Leaving != "" {
			continue
		}
		_, server := n.Labels["node-role.kubernetes.io/control-plane"]
		out = append(out, MachineLoad{Name: n.Name, Server: server,
			Memory: float64(n.Status.Allocatable.Memory().Value()), CPU: n.Status.Allocatable.Cpu().AsApproximateFloat64(), AppMem: map[string]float64{}})
	}
	slices.SortFunc(out, func(a, b MachineLoad) int { return strings.Compare(a.Name, b.Name) })
	for _, p := range pods {
		i := slices.IndexFunc(out, func(m MachineLoad) bool { return m.Name == p.Spec.NodeName })
		if i < 0 {
			continue
		}
		asks := cell.PodAsks(&p)
		mem := float64(asks.Memory().Value())
		out[i].MemReq += mem
		out[i].CPUReq += asks.Cpu().AsApproximateFloat64()
		if app, ok := strings.CutPrefix(p.Namespace, "app-"); ok {
			out[i].AppMem[app] += mem
		}
	}
	return out
}

// The most memory (bytes) and processor (cores) the machines used at once
// over the last 7 days.
const (
	MemoryPeak = `max_over_time(sum(node_memory_working_set_bytes)[7d:15m])`
	CPUPeak    = `max_over_time(sum(rate(node_cpu_usage_seconds_total[5m]))[7d:15m])`
)

const (
	// roomHold: a cell that is too full is so until it needs less than this
	// share (Hold); roomGrace lets a rollout, which runs an app twice, pass.
	roomHold  = 0.75
	roomGrace = 30 * time.Minute
)

// checkCapacity warns of a cell whose memory or processor is too full by
// the rule of Judge (E-460). Its disks warn per machine (checkDisks), and
// apps that would not fit if a machine failed are no trouble yet: the
// Machines page shows both. The pods counted are those of the apps and the
// cell's own services, as on that page. metrics, nil outside the cell,
// answers the peaks; while it does not, an open warning stays. So it does
// while a machine is away: its own failure tells of that, and the week's
// peak against the machines left is no second cause.
func checkCapacity(ctx context.Context, rd client.Reader, all []corev1.Pod, metrics Query) []Result {
	r := Result{ID: "capacity", Layer: Platform, Component: "machines", Severity: OK}
	var nodes corev1.NodeList
	err := rd.List(ctx, &nodes)
	var said map[string]cell.Machine
	if err == nil {
		said, err = cell.ReadMachines(ctx, rd)
	}
	if err != nil {
		r.ID, r.Severity, r.Detail, r.Keep = "capacity-check", Warn, "reading the machines' room: "+err.Error(), []string{"capacity"}
		return []Result{r}
	}
	// silent leaves an open warning as it is and opens none.
	silent := []Result{{ID: "capacity-check", Layer: Platform, Component: "machines", Severity: OK, Keep: []string{"capacity"}}}
	if slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool { return !cell.NodeReady(&n) && said[n.Name].Leaving == "" }) {
		return silent
	}
	var pods []corev1.Pod
	for _, p := range all {
		if (p.Namespace == cell.SystemNamespace || strings.HasPrefix(p.Namespace, "app-")) && p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed {
			pods = append(pods, p)
		}
	}
	peaks := make([]*float64, 2)
	for i, q := range []string{MemoryPeak, CPUPeak} {
		if metrics == nil {
			break
		}
		list, err := metrics(ctx, q)
		if err != nil {
			// The metrics warning tells of the store.
			return silent
		}
		for _, s := range list {
			if _, v, ok := cell.Sample(s.Value); ok {
				peaks[i] = &v
			}
		}
	}
	v := Judge(Loads(nodes.Items, said, pods), peaks[0], peaks[1], nil)
	var full []string
	for _, u := range []struct {
		room ResourceRoom
		say  func(ResourceRoom) string
	}{{v.Memory, memoryNeed}, {v.CPU, cpuNeed}} {
		if need := u.room.Need(); need > roomHold*u.room.Size {
			full = append(full, u.say(u.room))
			r.Severity, r.Hold = Warn, r.Hold || r.Severity == OK
			if need > Busy*u.room.Size {
				r.Hold = false
			}
		}
	}
	if r.Severity == Warn && !r.Hold {
		r.Notify, r.Grace = true, roomGrace
	}
	r.Detail = strings.Join(full, " ")
	return []Result{r}
}

// fits says from when on the disks take no new app, as people say it.
func fits(days float64) string {
	switch n := int(days); {
	case days <= 0:
		return " No new app fits there any more."
	case n == 0:
		return " From today on no new app fits there any more."
	case n == 1:
		return " From tomorrow on no new app fits there any more."
	default:
		return fmt.Sprintf(" In %d days no new app fits there any more.", n)
	}
}
