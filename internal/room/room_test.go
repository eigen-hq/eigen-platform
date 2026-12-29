package room

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

const gib = int64(1) << 30

func node(name, memory string) corev1.Node {
	return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{corev1.LabelArchStable: "amd64"}},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory)}, Capacity: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory)},
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
}

// app has one pod per memory, as its app and extra containers' stores do.
func app(memory ...string) *cellv1.AppSpec {
	s := &cellv1.AppSpec{Source: cellv1.Source{Image: &cellv1.ImageSource{Resources: corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory[0])}}}}}
	if len(memory) > 1 {
		s.Needs.Cache = &cellv1.Cache{Memory: resource.MustParse(memory[1])}
	}
	return s
}

func TestJudge(t *testing.T) {
	small := []cell.MachineRoom{{Name: "a", Memory: 4 * gib, Requested: 3 * gib}}
	speech := []cell.MachineRoom{{Name: "a", Memory: 4 * gib, Requested: 3 * gib, Extras: map[string]int64{"voice-input": gib}}}
	two := []cell.MachineRoom{{Name: "a", Memory: 4 * gib, Requested: 2 * gib}, {Name: "b", Memory: 4 * gib, Requested: 2 * gib}}
	big := app("256Mi")
	big.Needs.Volumes = []cellv1.Volume{{Name: "files", Size: resource.MustParse("30Gi")}}
	files := app("256Mi")
	files.Needs.Volumes = []cellv1.Volume{{Name: "a", Size: resource.MustParse("15Gi")}, {Name: "b", Size: resource.MustParse("15Gi")}}
	wide := app("256Mi")
	wide.Needs.Volumes = append(slices.Clone(big.Needs.Volumes), cellv1.Volume{Name: "small", Size: resource.MustParse("1Gi")})
	// Five parts leave 5 GB of what the first disk may promise.
	many := app("256Mi")
	many.Needs.Volumes = []cellv1.Volume{{Name: "last", Size: resource.MustParse("6Gi")}}
	for i := range 5 {
		many.Needs.Volumes = append(many.Needs.Volumes, cellv1.Volume{Name: fmt.Sprint("v", i), Size: resource.MustParse("19Gi")})
	}
	uneven := []cell.MachineRoom{{Name: "a", Memory: 4 * gib, Requested: 2 * gib}, {Name: "b", Memory: 4 * gib, Requested: 3 * gib}}
	arm := app("256Mi")
	arm.Architectures = []cellv1.Architecture{"arm64"}
	chart := func(values string) *cellv1.AppSpec {
		return &cellv1.AppSpec{Source: cellv1.Source{Helm: &cellv1.HelmSource{Values: &apiextensionsv1.JSON{Raw: []byte(values)}}}}
	}
	trial := app("1536Mi")
	trial.CopyOf = &cellv1.CopyOf{}
	look := app("128Mi")
	look.CopyOf, look.Needs.Database = &cellv1.CopyOf{}, &cellv1.Database{}
	// By what the pods ask for half of each is free; in truth one is full.
	busy := func(b int64) []cell.MachineRoom {
		return []cell.MachineRoom{{Name: "a", Memory: 4 * gib, Requested: 2 * gib, Used: 4*gib + gib/4}, {Name: "b", Memory: 4 * gib, Requested: 2 * gib, Used: b}}
	}
	for _, c := range []struct {
		name  string
		rooms []cell.MachineRoom
		wish  Wish
		fits  string
		code  string
		why   string
		stops []string
		tight bool
	}{
		{"fits", two, Wish{Spec: app("512Mi")}, Yes, "", "", nil, false},
		{"fits and gets tight", small, Wish{Spec: app("512Mi")}, Yes, "", "", nil, true},
		{"too little in all", small, Wish{Spec: app("2Gi")}, No, Memory, "It needs 2 GB of memory, and 1 GB is free.", nil, false},
		{"two pods on two machines", two, Wish{Spec: app("1800Mi", "1800Mi")}, Yes, "", "", nil, true},
		{"no single machine", two, Wish{Spec: app("3Gi")}, No, OneMachine, "One part of it needs 3 GB of memory on a single machine, and none has more than 2 GB left for it.", nil, false},
		{"an extra makes way", speech, Wish{Spec: app("1536Mi")}, Yes, "", "", []string{"voice-input"}, true},
		{"but not for a copy", speech, Wish{Spec: trial}, No, Memory, "", nil, false},
		{"a copy takes what really lies idle", busy(3 * gib), Wish{Spec: look}, Yes, "", "", nil, false},
		{"and nothing from what runs", busy(4*gib - gib/4), Wish{Spec: look}, No, Memory, "It needs 384 MB of memory, and 256 MB is free.", nil, false},
		{"an app goes by what is asked for", busy(4 * gib), Wish{Spec: app("256Mi")}, Yes, "", "", nil, false},
		{"disk", two, Wish{Spec: big}, No, Disk, "It needs 30 GB of disk for its data, and no disk has more than 20 GB free for it.", nil, false},
		{"one volume of several is too large", two, Wish{Spec: wide}, No, Disk, "One part of its data alone needs 30 GB of disk, and no disk has more than 20 GB free for it.", nil, false},
		{"what it needs in all, not the small one left over", two, Wish{Spec: many}, No, Disk, "It needs 101 GB of disk for its data, and there is room for 100 GB of it.", nil, false},
		{"two volumes on one disk's free space", two, Wish{Spec: files}, Yes, "", "", nil, false},
		{"the second pod finds the first one's room taken", uneven, Wish{Spec: app("1536Mi", "1536Mi")}, No, OneMachine, "none has more than 1 GB left for it", nil, false},
		{"a chart's part that is off", two, Wish{Spec: chart(`{"db":{"enabled":false,"resources":{"requests":{"memory":"3Gi"}}}}`)}, Unknown, "", "", nil, false},
		{"a service that runs", small, Wish{Name: "malware-scan", Service: 2 * gib, Runs: true}, Yes, "", "", nil, false},
		{"another processor", two, Wish{Spec: arm}, No, Placement, "None of the cell's machines", nil, false},
		{"a chart", two, Wish{Spec: chart(`{"web":{"resources":{"requests":{"memory":"256Mi"}}}}`)}, Unknown, "", "known only then", nil, false},
		{"a chart that says too much", two, Wish{Spec: chart(`{"db":{"resources":{"requests":{"memory":"3Gi"}}},"n":[1]}`)}, No, OneMachine, "", nil, false},
		{"a service", two, Wish{Name: "voice-input", Service: gib}, Yes, "", "", nil, false},
		{"a service leaves a fifth", small, Wish{Name: "voice-input", Service: gib / 2}, No, Spare, "less than a fifth", nil, false},
	} {
		var nodes []corev1.Node
		for _, r := range c.rooms {
			nodes = append(nodes, node(r.Name, "4Gi"))
		}
		m := Of(nodes, nil, c.rooms, []health.Disk{{Free: 20 * gib, Promise: 100 * gib}, {Free: 5 * gib, Promise: 100 * gib}})
		before := m.Free(c.wish.Spec)
		f := m.Judge(c.wish)[0]
		if f.Fits != c.fits || f.Code != c.code || !strings.Contains(f.Why, c.why) || !slices.Equal(f.Stops, c.stops) || f.Tight != c.tight {
			t.Errorf("%s: %+v", c.name, f)
		}
		if f.Fits == No && m.Free(c.wish.Spec) != before {
			t.Errorf("%s: what does not fit took %d bytes", c.name, before-m.Free(c.wish.Spec))
		}
	}
}

// Each wish has the room the ones before it leave, and an admin's own setting
// for an extra stays.
func TestJudgeInOrder(t *testing.T) {
	rooms := []cell.MachineRoom{{Name: "a", Memory: 16 * gib, Requested: 6 * gib}}
	m := Of([]corev1.Node{node("a", "16Gi")}, nil, rooms, nil)
	var got []string
	for _, f := range m.Judge(Wish{Spec: app("4Gi")}, Wish{Spec: app("8Gi")}, Wish{Name: "voice-input", Service: gib}, Wish{Spec: app("5632Mi")}) {
		got = append(got, f.Fits+strings.Join(f.Stops, ","))
	}
	if want := []string{Yes, No, Yes, Yes + "voice-input"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	m = Of([]corev1.Node{node("a", "16Gi")}, nil, []cell.MachineRoom{{Name: "a", Memory: 16 * gib, Requested: 15 * gib, Extras: map[string]int64{"voice-input": gib}}}, nil)
	m.insist = map[string]bool{"voice-input": true}
	if f := m.Judge(Wish{Spec: app("1536Mi")})[0]; f.Fits != No {
		t.Errorf("an app took the room of what an admin insists on: %+v", f)
	}
}

// The first use of the cell's own mail server starts it (E-797): on the
// first machine, before the extras, and an app that sends mail brings its
// memory along.
func TestJudgeMailServer(t *testing.T) {
	first := node("a", "4Gi")
	first.Labels["node-role.kubernetes.io/control-plane"] = "true"
	mails := app("512Mi")
	mails.Needs.Mail = true
	may := app("512Mi")
	may.Needs.Mail, may.Needs.Optional = true, []string{"mail"}
	large := app("3584Mi")
	large.Needs = may.Needs
	for _, c := range []struct {
		name   string
		used   int64
		extras map[string]int64
		asleep int64
		wish   Wish
		fits   string
		why    string
		stops  []string
	}{
		{"it has room", 2 * gib, nil, gib, Wish{Name: "mail", Mail: true}, Yes, "", nil},
		{"it runs already", 4 * gib, nil, 0, Wish{Name: "mail", Mail: true}, Yes, "", nil},
		{"voice input makes way", 4 * gib, map[string]int64{"voice-input": gib}, gib, Wish{Name: "mail", Mail: true}, Yes, "", []string{"voice-input"}},
		{"no room, though the other machine has some", 3*gib + gib/2, nil, gib, Wish{Name: "mail", Mail: true}, No, "takes 1 GB of memory on the first machine, which has 512 MB free", nil},
		{"an app without mail", 3*gib + gib/2, nil, gib, Wish{Spec: app("512Mi")}, Yes, "", nil},
		{"an app that sends mail", 3*gib + gib/2, nil, gib, Wish{Spec: mails}, No, "It needs the cell's mail server.", nil},
		{"an app that runs without mail too", 3*gib + gib/2, map[string]int64{"voice-input": gib / 4}, gib, Wish{Spec: may}, Yes, "It sends no mail until", nil},
		{"one that has no room itself", 4 * gib, nil, gib, Wish{Spec: large}, No, "It needs 3.5 GB of memory", nil},
	} {
		m := Of([]corev1.Node{first, node("b", "4Gi")}, nil, []cell.MachineRoom{{Name: "a", Memory: 4 * gib, Requested: c.used, Extras: c.extras}, {Name: "b", Memory: 4 * gib, Requested: gib}}, nil)
		m.mail = c.asleep
		if f := m.Judge(c.wish)[0]; f.Fits != c.fits || !strings.Contains(f.Why, c.why) || (f.Code == FirstMachine) != (c.fits == No && c.wish.Spec != large) || !slices.Equal(f.Stops, c.stops) {
			t.Errorf("%s: %+v", c.name, f)
		}
	}
}

// A step of an install runs on the first machine alone: room elsewhere does
// not help it, and no extra makes way for it (E-912).
func TestJudgeStep(t *testing.T) {
	const gi = int64(1) << 30
	node := func(name string, first bool) corev1.Node {
		n := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{}}}
		if first {
			n.Labels["node-role.kubernetes.io/control-plane"] = "true"
		}
		n.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}
		return n
	}
	m := Of([]corev1.Node{node("a", false), node("m1", true)}, nil, []cell.MachineRoom{
		{Name: "a", Memory: 8 * gi}, {Name: "m1", Memory: 4 * gi, Requested: 4*gi - gi/4, Extras: map[string]int64{cell.VoiceInput: gi}, Apps: map[string]int64{"wiki": gi}}}, nil)
	step := Wish{Name: "crm", Step: gi / 2}
	if f := m.Clone().Judge(step)[0]; f.Fits != No || f.Code != FirstMachine || !strings.Contains(f.Why, "512 MB") || len(f.Stops) > 0 {
		t.Errorf("a full first machine: %+v", f)
	}
	for _, name := range []string{"wiki", cell.VoiceInput} {
		if f := m.Without(name).Judge(step)[0]; f.Fits != Yes {
			t.Errorf("without %s: %+v", name, f)
		}
	}
	if size, free := m.First(); size != 4*gi || free != gi/4 {
		t.Errorf("the first machine: %d of %d", free, size)
	}
}

// A short step finds what the apps were promised and do not use (E-1249), and
// what was moved to the disk takes none of it (E-1250).
func TestStepBesidePromises(t *testing.T) {
	first := node("a", "8Gi")
	first.Labels = map[string]string{"node-role.kubernetes.io/control-plane": "true"}
	first.Status.Capacity = first.Status.Allocatable
	for name, x := range map[string]struct {
		used, swapped int64
		fits          string
	}{
		"nobody measures":      {0, 0, No},
		"much lies idle":       {5 * gib, 0, Yes},
		"all in use":           {8*gib - gib/8, 0, No},
		"part of it on a disk": {8*gib - gib/8, 2 * gib, Yes},
		"the machine's own":    {7*gib - gib/8, 0, No}, // below 0.6 GB it stops pods (E-1259)
	} {
		of := func() *Machines {
			return Of([]corev1.Node{first}, nil, []cell.MachineRoom{{Name: "a", Memory: 8 * gib, Requested: 7*gib + gib/2, Used: x.used, Swapped: x.swapped}}, nil)
		}
		if f := of().Judge(Wish{Name: "crm", Step: gib})[0]; f.Fits != x.fits {
			t.Errorf("%s: %+v", name, f)
		}
		// What another build may take is gone either way (E-1259).
		one, _ := of().ForStep(0)
		if two, ok := of().ForStep(gib / 2); !ok || two != max(0, one-gib/2) {
			t.Errorf("%s: %d is free, and %d beside half a gigabyte", name, one, two)
		}
	}
}

func TestLeftIsNeverRoundedUp(t *testing.T) {
	m := Of([]corev1.Node{node("a", "4Gi")}, nil, []cell.MachineRoom{{Name: "a", Memory: 3 * gib, Requested: 20 << 20}}, nil)
	if f := m.Judge(Wish{Spec: app("3Gi")})[0]; f.Why != "It needs 3 GB of memory, and 2.9 GB is free." {
		t.Errorf("%+v", f)
	}
}
