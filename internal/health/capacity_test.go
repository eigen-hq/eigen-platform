package health

import (
	"context"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The cell grows when it needs more than 80 % of its memory or processor
// at its peak, when its disks pass 75 % or reach 75 % within 30 days, or
// when a joined machine's apps would not fit on the others (E-357).
func TestJudgeCapacity(t *testing.T) {
	const g = 1 << 30
	f := func(v float64) *float64 { return &v }
	machines := func(appsOnM2 float64) []MachineLoad {
		return []MachineLoad{
			{Name: "m1", Server: true, Memory: 16 * g, CPU: 8, MemReq: 6 * g, CPUReq: 1, AppMem: map[string]float64{}},
			{Name: "m2", Memory: 16 * g, CPU: 8, MemReq: appsOnM2, CPUReq: 1, AppMem: map[string]float64{"wiki": appsOnM2}},
		}
	}
	v := Judge(machines(4*g), f(12*g), f(3), &DiskRoom{Size: 100 * g, Used: 40 * g, Growth: g / 10})
	if !v.Enough || v.Add != nil || v.Spare != nil || !strings.HasPrefix(v.Summary, "Room enough: memory at 38% at its peak, processor at 19%, disks 40% full") {
		t.Errorf("room: %+v", v)
	}
	// Peak memory 28 GiB of 32: grow by 28/0.8 - 32 = 3 GiB.
	v = Judge(machines(4*g), f(28*g), f(3), nil)
	if v.Enough || v.Add == nil || v.Add.Memory != 3*g || v.Add.CPU != 0 || !strings.HasPrefix(v.Summary, "Add a machine with at least 3 GB of memory.") {
		t.Errorf("memory: %+v %+v", v, v.Add)
	}
	// Processor: 14 cores of 16 at the peak.
	if v = Judge(machines(4*g), nil, f(14), nil); v.Add == nil || v.Add.CPU != 2 {
		t.Errorf("processor: %+v", v.Add)
	}
	// Disks: 60 of 100 used, 1 GiB a day: past 75 % in 15 days.
	if v = Judge(machines(4*g), nil, nil, &DiskRoom{Size: 100 * g, Used: 60 * g, Growth: g}); v.Add == nil || v.Add.Disk != 39*g ||
		!strings.Contains(v.Reasons[0], "60 GB of 100 GB on the disks are taken. 1 GB more come each day. In 15 days no new app fits there any more.") {
		t.Errorf("disk: %+v %v", v.Add, v.Reasons)
	}
	// Past the images' line and not growing: a new app fits, so nothing to buy.
	if v = Judge(machines(4*g), nil, nil, &DiskRoom{Size: 100 * g, Used: 70 * g}); !v.Enough {
		t.Errorf("70 %% and not growing: %+v %v", v.Add, v.Reasons)
	}
	if v = Judge(machines(4*g), nil, nil, &DiskRoom{Size: 100 * g, Used: 76 * g}); v.Add == nil || v.Add.Disk != 17*g {
		t.Errorf("no new app fits: %+v %v", v.Add, v.Reasons)
	}
	// 20 of the 60 are images nothing uses: they go by themselves (E-104).
	if v = Judge(machines(4*g), nil, nil, &DiskRoom{Size: 100 * g, Used: 60 * g, Images: 20 * g, Growth: g}); !v.Enough {
		t.Errorf("old images: %+v %v", v.Add, v.Reasons)
	}
	for left, want := range map[float64]string{1.5: "From tomorrow on no new app fits", 0.5: "From today on no new app fits", -1: "each day. No new app fits"} {
		if v = Judge(machines(4*g), nil, nil, &DiskRoom{Size: 100 * g, Used: int64((75 - left) * float64(g)), Growth: g}); !strings.Contains(v.Reasons[0], want) {
			t.Errorf("%v days left: %v", left, v.Reasons)
		}
	}
	// m2's 12 GiB of apps do not fit in the 10 GiB m1 has left.
	if v = Judge(machines(12*g), nil, nil, nil); v.Spare == nil || v.Spare.Machine != "m2" || v.Spare.Short != 2*g || v.Add.Memory != 2*g {
		t.Errorf("spare: %+v %+v", v.Spare, v.Add)
	}
}

// A cell too full for its week's peak warns; while one of its machines is
// away the machine's failure is the cause, and the cell opens no second
// warning for the room that went with it (E-460).
func TestCapacityWarning(t *testing.T) {
	peaks := func(_ context.Context, q string) ([]cell.Series, error) {
		if q == MemoryPeak {
			return []cell.Series{{Value: []any{1.0, "15032385536"}}}, nil // 14 GiB
		}
		return []cell.Series{{Value: []any{1.0, "1"}}}, nil
	}
	check := func(memory string, second corev1.ConditionStatus) Result {
		a, b := node("m1", corev1.ConditionTrue), node("m2", second)
		for _, n := range []*corev1.Node{a, b} {
			n.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory), corev1.ResourceCPU: resource.MustParse("4")}
		}
		rs := checkCapacity(context.Background(), fake.NewClientBuilder().WithObjects(a, b).Build(), nil, peaks)
		if len(rs) != 1 {
			t.Fatalf("results: %+v", rs)
		}
		return rs[0]
	}
	if r := check("16Gi", corev1.ConditionTrue); r.ID != "capacity" || r.Severity != OK {
		t.Errorf("room enough: %+v", r)
	}
	if r := check("8Gi", corev1.ConditionTrue); r.ID != "capacity" || r.Severity != Warn || !r.Notify || r.Grace != roomGrace {
		t.Errorf("too full: %+v", r)
	}
	if r := check("16Gi", corev1.ConditionFalse); r.Severity != OK || !slices.Contains(r.Keep, "capacity") {
		t.Errorf("a machine is away: %+v", r)
	}
}
