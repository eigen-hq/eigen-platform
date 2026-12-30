package health

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
)

func limited(ns, name, container string, limit string, statuses ...corev1.ContainerStatus) corev1.Pod {
	p := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: container}}}, Status: corev1.PodStatus{ContainerStatuses: statuses}}
	if limit != "" {
		p.Spec.Containers[0].Resources.Limits = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(limit)}
	}
	return p
}

// Kills for lack of memory and restart loops rise at their level and are
// held, not raised, between it and the level that clears them (E-260).
func TestContainerWarnings(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	ended := func(reason string, ago time.Duration) *corev1.ContainerStateTerminated {
		return &corev1.ContainerStateTerminated{Reason: reason, Message: "secret app output", FinishedAt: metav1.NewTime(now.Add(-ago))}
	}
	backoff := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
	// ran is a container killed 2 minutes ago after so long, running again.
	ran := func(long time.Duration) corev1.ContainerStatus {
		end := ended("OOMKilled", 2*time.Minute)
		end.StartedAt = metav1.NewTime(end.FinishedAt.Add(-long))
		return corev1.ContainerStatus{Name: "collector", RestartCount: 1, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			LastTerminationState: corev1.ContainerState{Terminated: end}}
	}
	rs := checkContainers([]corev1.Pod{
		limited("app-a", "a-1", "app", "512Mi", corev1.ContainerStatus{Name: "app", RestartCount: 5, State: backoff,
			LastTerminationState: corev1.ContainerState{Terminated: ended("OOMKilled", 2*time.Minute)}}),
		limited("app-b", "b-1", "app", "", corev1.ContainerStatus{Name: "app", RestartCount: 1,
			LastTerminationState: corev1.ContainerState{Terminated: ended("OOMKilled", 30*time.Minute)}}),
		limited("app-c", "c-1", "app", "", corev1.ContainerStatus{Name: "app", RestartCount: 1,
			LastTerminationState: corev1.ContainerState{Terminated: ended("OOMKilled", 2*time.Hour)}}),
		limited("cell-system", "api-1", "api", "", corev1.ContainerStatus{Name: "api", RestartCount: 4, State: backoff,
			LastTerminationState: corev1.ContainerState{Terminated: ended("Error", time.Minute)}}),
		limited("app-d", "d-1", "app", "", corev1.ContainerStatus{Name: "app", RestartCount: 4,
			State:                corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			LastTerminationState: corev1.ContainerState{Terminated: ended("Error", 5*time.Minute)}}),
		limited("app-e", "e-1", "app", "", corev1.ContainerStatus{Name: "app", RestartCount: 2, State: backoff,
			LastTerminationState: corev1.ContainerState{Terminated: ended("Error", time.Minute)}}),
		limited("cell-system", "collector-1", "collector", "128Mi", ran(4*24*time.Hour)),
		limited("longhorn-system", "manager-1", "manager", "128Mi", ran(10*time.Hour)),
		limited("app-f", "f-1", "app", "128Mi", ran(4*24*time.Hour)),
	}, now)
	// A part of the platform that came back after days is no warning, one
	// that keeps running out is; an app's is always (E-951).
	if r := byID(rs, "oom/cell-system"); r.Severity != "missing" {
		t.Errorf("a part of the platform killed once: %+v", r)
	}
	for _, id := range []string{"oom/longhorn-system", "oom/app-f"} {
		if r := byID(rs, id); r.Hold || !r.Notify {
			t.Errorf("%s: %+v", id, r)
		}
	}
	a := byID(rs, "oom/app-a")
	if a.Hold || !a.Notify || a.Layer != App || a.Component != "a" || !strings.Contains(a.Detail, "a-1/app killed at 2026-12-05 11:58 UTC (limit 512 MB)") {
		t.Errorf("a recent kill: %+v", a)
	}
	if r := byID(rs, "restarts/app-a"); r.Severity != "missing" {
		t.Errorf("a loop of kills counts twice: %+v", r)
	}
	if b := byID(rs, "oom/app-b"); !b.Hold {
		t.Errorf("a kill half an hour ago raises: %+v", b)
	}
	if c := byID(rs, "oom/app-c"); c.Severity != "missing" {
		t.Errorf("a kill two hours ago: %+v", c)
	}
	if api := byID(rs, "restarts/cell-system"); api.Hold || api.Layer != Platform || !strings.Contains(api.Detail, "api-1/api, 4 restarts") {
		t.Errorf("a loop: %+v", api)
	}
	if d := byID(rs, "restarts/app-d"); !d.Hold {
		t.Errorf("a container that runs again since 5 minutes: %+v", d)
	}
	if e := byID(rs, "restarts/app-e"); e.Severity != "missing" {
		t.Errorf("two restarts are no loop: %+v", e)
	}
	for _, r := range rs {
		if strings.Contains(r.Detail, "secret") {
			t.Errorf("quotes the app: %+v", r)
		}
	}
}

func TestMemoryWarning(t *testing.T) {
	sample := func(pod string, v string) cell.Series {
		return cell.Series{Metric: map[string]string{"namespace": "app-n", "pod": pod, "container": "app"}, Value: []any{1.0, v}}
	}
	gap := false // n-1's collector restarted within the window
	query := func(_ context.Context, q string) ([]cell.Series, error) {
		switch q {
		case memoryLow:
			// 950 MB, 850 MB and 500 MB of 1 GB; one without a limit.
			return []cell.Series{sample("n-1", "996147200"), sample("n-2", "891289600"), sample("n-3", "524288000"), sample("x-1", "99999999999")}, nil
		case memoryWhole:
			if gap {
				return []cell.Series{sample("n-2", "1"), sample("n-3", "1")}, nil
			}
			return []cell.Series{sample("n-1", "1"), sample("n-2", "1"), sample("n-3", "1")}, nil
		}
		t.Fatalf("query %q", q)
		return nil, nil
	}
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	up := func(ago time.Duration) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(now.Add(-ago))}}}
	}
	pods := []corev1.Pod{limited("app-n", "n-1", "app", "1Gi", up(time.Hour)), limited("app-n", "n-2", "app", "1Gi", up(time.Hour)),
		limited("app-n", "n-3", "app", "1Gi", up(time.Hour)), limited("app-n", "x-1", "app", "", up(time.Hour))}
	r := byID(checkMemory(context.Background(), pods, query, now), "memory/app-n")
	if r.Hold || !strings.Contains(r.Detail, "n-1/app at 950 MB of 1 GB") || !strings.Contains(r.Detail, "n-2/app") || strings.Contains(r.Detail, "n-3") || strings.Contains(r.Detail, "x-1") {
		t.Errorf("near the limit: %+v", r)
	}
	if r := checkMemory(context.Background(), []corev1.Pod{limited("cell-system", "api-1", "api", "1Gi", up(time.Minute))}, query, now); len(r) != 0 {
		t.Errorf("a part of the platform: %+v", r)
	}
	held := byID(checkMemory(context.Background(), pods[1:], query, now), "memory/app-n")
	if !held.Hold {
		t.Errorf("between the levels: %+v", held)
	}
	down := checkMemory(context.Background(), pods, func(context.Context, string) ([]cell.Series, error) { return nil, errors.New("refused") }, now)
	if len(down) != 0 {
		t.Errorf("store away: %+v", down)
	}
	gap = true
	if r := byID(checkMemory(context.Background(), pods, query, now), "memory/app-n"); !r.Hold {
		t.Errorf("a gap in the window keeps the warning and opens none: %+v", r)
	}
	gap = false
	// No sample at all of a container while its collector is away.
	away := func(_ context.Context, q string) ([]cell.Series, error) { return nil, nil }
	if r := byID(checkMemory(context.Background(), pods, away, now), "memory/app-n"); !r.Hold || !strings.Contains(r.Detail, "n-1/app not measured right now") {
		t.Errorf("an unmeasured container keeps the warning and opens none: %+v", r)
	}
	// A container that started within the window: the window holds the
	// instance before it, whose limit may have been another. It keeps an
	// open warning (a kill for lack of memory restarted it) and opens none.
	fresh := []corev1.Pod{limited("app-n", "n-1", "app", "1Gi", up(4*time.Minute))}
	if r := checkMemory(context.Background(), fresh, query, now); len(r) != 1 || !r[0].Hold || !strings.Contains(r[0].Detail, "n-1/app not running for 5 minutes yet") {
		t.Errorf("a fresh container: %+v", r)
	}
	st := Track(Status{}, checkMemory(context.Background(), pods, query, now), now)
	for i := range st.Findings {
		st.Findings[i].Warned = "mailed"
	}
	later := now.Add(30 * time.Second)
	st = Track(st, checkMemory(context.Background(), fresh, query, later), later)
	if f := st.Findings; len(f) != 1 || f[0].ID != "memory/app-n" || f[0].Warned != "mailed" {
		t.Errorf("a restart ended the incident: %+v", f)
	}
	// A finished pod (a job's) never runs again: it holds nothing.
	done := limited("app-n", "job-1", "app", "1Gi", corev1.ContainerStatus{Name: "app",
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}}})
	done.Status.Phase = corev1.PodSucceeded
	if r := checkMemory(context.Background(), []corev1.Pod{done}, query, now); len(r) != 0 {
		t.Errorf("a finished pod: %+v", r)
	}
}

func TestCertificateWarning(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	cert := func(ns, name string, issued time.Time) client.Object {
		u := &unstructured.Unstructured{Object: map[string]any{
			"status": map[string]any{"notBefore": issued.Format(time.RFC3339), "notAfter": issued.Add(90 * 24 * time.Hour).Format(time.RFC3339)}}}
		u.SetAPIVersion("cert-manager.io/v1")
		u.SetKind("Certificate")
		u.SetNamespace(ns)
		u.SetName(name)
		return u
	}
	day := 24 * time.Hour
	rs := checkCertificates(context.Background(), fake.NewClientBuilder().WithObjects(
		cert("app-o", "fresh", now.Add(-60*day)),      // 30 days left: renewing now
		cert("app-o", "late", now.Add(-80*day)),       // 10 left
		cert("cell-system", "held", now.Add(-73*day)), // 17 left
		cert("app-o", "gone", now.Add(-91*day)),
	).Build(), now)
	if r := byID(rs, "cert/app-o/fresh"); r.Severity != "missing" {
		t.Errorf("a certificate in its renewal: %+v", r)
	}
	if r := byID(rs, "cert/app-o/late"); r.Hold || r.Component != "o" || !strings.Contains(r.Detail, "late expires 2026-12-15 12:00 UTC, in 10 days") {
		t.Errorf("a late one: %+v", r)
	}
	if r := byID(rs, "cert/cell-system/held"); !r.Hold || r.Layer != Platform || r.Level != 0 {
		t.Errorf("between the levels: %+v", r)
	}
	if r := byID(rs, "cert/app-o/gone"); r.Hold || !strings.HasPrefix(r.Detail, "gone expired") || r.Level != 1 {
		t.Errorf("an expired one: %+v", r)
	}
	// A list that fails keeps the open warnings with their mail marks.
	failing := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("timeout")
	}}).Build()
	st := Track(Status{}, rs, now)
	for i := range st.Findings {
		st.Findings[i].Warned = "mailed"
	}
	st = Track(st, checkCertificates(context.Background(), failing, now), now.Add(time.Minute))
	if f := st.Findings; len(f) != 3 || f[1].ID != "cert/app-o/late" || f[1].Warned != "mailed" || f[2].ID != "certificates" {
		t.Errorf("a failed list: %+v", f)
	}
}

// The disk of a machine warns well before the cell's line and says what
// takes its space.
func TestDiskWarning(t *testing.T) {
	const gib = int64(1) << 30
	obj := func(kind, name string, fields map[string]any) client.Object {
		u := &unstructured.Unstructured{Object: fields}
		u.SetAPIVersion("longhorn.io/v1beta2")
		u.SetKind(kind)
		u.SetNamespace("longhorn-system")
		u.SetName(name)
		return u
	}
	disk := func(name string, used int64) client.Object {
		return obj("Node", name, map[string]any{"status": map[string]any{"diskStatus": map[string]any{
			"default": map[string]any{"storageMaximum": 100 * gib, "storageAvailable": (100 - used) * gib}}}})
	}
	nodes := []corev1.Node{{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Images: []corev1.ContainerImage{{SizeBytes: 10 * gib}, {SizeBytes: 2 * gib}}}}}
	c := fake.NewClientBuilder().WithObjects(disk("m1", 86), disk("m2", 82), disk("m4", 76), disk("m5", 91), disk("m3", 50),
		obj("Volume", "pvc-1", map[string]any{"status": map[string]any{"actualSize": 20 * gib}}),
		obj("Volume", "pvc-2", map[string]any{"status": map[string]any{"actualSize": 5 * gib}}),
		obj("Replica", "pvc-1-r1", map[string]any{"spec": map[string]any{"nodeID": "m1", "volumeName": "pvc-1"}}),
		obj("Replica", "pvc-2-r1", map[string]any{"spec": map[string]any{"nodeID": "m2", "volumeName": "pvc-2"}}),
	).Build()
	rs := checkDisks(context.Background(), c, nodes, nil, nil, nil)
	m1 := byID(rs, "disk/m1")
	if m1.Hold || m1.Grace != diskGrace || m1.Detail != "86% of 100 GB used; past 75% it takes no new app and gives none more room; volumes 20 GB; images 12 GB packed; the rest 54 GB (unpacked images, logs, the system, files outside the cell)" {
		t.Errorf("m1: %+v", m1)
	}
	if a, b := byID(rs, "disk/m4"), byID(rs, "disk/m5").Level; m1.Level != 1 || a.Severity != OK || b != 2 {
		t.Errorf("levels: %d, %+v, %d", m1.Level, a, b)
	}
	if m2 := byID(rs, "disk/m2"); !m2.Hold {
		t.Errorf("m2 between the levels: %+v", m2)
	}
	// A disk below the levels is read all the same: it replaces the
	// kubelet's report of it.
	if m3 := byID(rs, "disk/m3"); m3.Severity != OK {
		t.Errorf("m3: %+v", m3)
	}

	// A disk that is full within two weeks at its rate warns now; a slow one
	// only says when (E-1472).
	rs = checkDisks(context.Background(), c, nodes, map[string]float64{"m3": float64(15 * gib), "m2": float64(gib) / 2, "m4": float64(gib) * 1.5}, nil, nil)
	if m3 := byID(rs, "disk/m3"); m3.Severity != Warn || m3.Hold || !strings.Contains(m3.Detail, "; grows 15 GB a day, full in about 3 days 8 hours") {
		t.Errorf("m3 fills soon: %+v", m3)
	}
	if m2 := byID(rs, "disk/m2"); !m2.Hold || !strings.Contains(m2.Detail, "grows 512 MB a day, full in about 36 days") {
		t.Errorf("m2 fills slowly: %+v", m2)
	}
	if m4 := byID(rs, "disk/m4"); m4.Severity != Warn || !m4.Hold {
		t.Errorf("m4, full in 16 days, keeps a warning and opens none: %+v", m4)
	}

	// What the file system keeps for the system is not free (E-1826).
	if m2 := byID(checkDisks(context.Background(), c, nodes, nil, nil, map[string]int64{"m2": 5 * gib}), "disk/m2"); m2.Hold || !strings.HasPrefix(m2.Detail, "87% of 100 GB used") {
		t.Errorf("m2 with a reserve: %+v", m2)
	}

	// Images nothing uses go before the disk is full: m3 has 70 GB left, not
	// 50, so 3 GB a day is no trouble yet. Data that grows faster is.
	old := map[string]int64{"m3": 20 * gib}
	if m3 := byID(checkDisks(context.Background(), c, nodes, map[string]float64{"m3": float64(3 * gib)}, old, nil), "disk/m3"); m3.Severity != OK || !strings.Contains(m3.Detail, "; about 20 GB of it are old images") {
		t.Errorf("m3 with old images: %+v", m3)
	}
	if m3 := byID(checkDisks(context.Background(), c, nodes, map[string]float64{"m3": float64(6 * gib)}, old, nil), "disk/m3"); m3.Severity != Warn || m3.Hold {
		t.Errorf("m3's data fills it: %+v", m3)
	}
}

// Longhorn's view replaces the kubelet's report of the same disk only. With a
// disk of their own for the volumes, a system disk that fills is a warning of
// its own (E-1053).
func TestMergeDisks(t *testing.T) {
	const line = ", past the line where unused images go, and none is left to remove"
	for _, tc := range []struct{ name, kubelet, longhorn, want string }{
		{"one disk, the kubelet counts root's share as used", "70% of 480.3 GB used", "66% of 480 GB used; past", "disk/m1 66%"},
		{"the volumes have a disk of their own", "81% of 74.8 GB used", "12% of 480 GB used; past", "system-disk/m1 81%, disk/m1 12%"},
		{"of the same size", "81% of 480.3 GB used", "12% of 480 GB used; past", "system-disk/m1 81%, disk/m1 12%"},
		{"Longhorn says nothing", "81% of 74.8 GB used", "", "disk/m1 81%"},
	} {
		in := []Result{{ID: "machine/m1", Severity: OK}, {ID: "disk/m1", Component: "m1", Severity: Warn, Detail: tc.kubelet + line}}
		var disks []Result
		if tc.longhorn != "" {
			disks = []Result{{ID: "disk/m1", Component: "m1", Severity: OK, Detail: tc.longhorn}}
		}
		var got []string
		for _, r := range mergeDisks(in, disks)[1:] {
			use, _, _ := strings.Cut(r.Detail, " ")
			got = append(got, r.ID+" "+use)
		}
		if s := strings.Join(got, ", "); s != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, s, tc.want)
		}
	}
}

// A machine whose disks fail warns once, with all that is wrong (E-1066); one
// whose disks are fine, or that says nothing yet, does not.
func TestDiskFaults(t *testing.T) {
	node := func(name, says string) corev1.Node {
		return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{cell.DisksAnnotation: says}}}
	}
	out := checkFaults([]corev1.Node{node("well", "none"), {ObjectMeta: metav1.ObjectMeta{Name: "old"}}, node("odd", "off; rm -rf x"),
		node("one", "raid:md0"), node("all", "raid:md0 raid:md1 errors:sda2:1766664000 readonly:/ failing:sda")})
	if len(out) != 2 || out[0].ID != "disk-failing/one" || out[1].ID != "disk-failing/all" {
		t.Fatalf("%+v", out)
	}
	for _, r := range out {
		if r.Severity != Warn || !r.Notify || r.Grace != 0 || !DataAtRisk(r.ID) || !strings.Contains(r.Detail, "Have the disk replaced soon") || Headline(r) != "A disk of machine "+r.Component+" is failing" || Matters(r.ID) == "" {
			t.Errorf("%+v: %q", r, Headline(r))
		}
	}
	d := out[1].Detail
	for _, part := range []string{"stopped writing", "(sda) says of itself", "(sda2) were damaged when they were read or written, the last time on 2025-12-25 12:00 UTC", "(md0 and md1) failed or is missing"} {
		i := strings.Index(d, part)
		if i < 0 {
			t.Fatalf("%q lacks %q, or has it too early", out[1].Detail, part)
		}
		d = d[i:]
	}
}

// A machine nobody keeps up to date warns, with the way out in its words;
// one that says nothing of itself does not (E-1053).
func TestSystemWarnings(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	node := func(name, says string) corev1.Node {
		return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{cell.SystemAnnotation: says}}}
	}
	waits := func(d time.Duration) string { return strconv.FormatInt(now.Add(-d).Unix(), 10) }
	out := checkSystems([]corev1.Node{
		node("well", "on 0"), node("young", "on "+waits(14*24*time.Hour)), node("other", "unknown 0"), node("odd", "off; rm -rf x"), {ObjectMeta: metav1.ObjectMeta{Name: "old"}},
		node("off", "off 0"), node("both", "off "+waits(15*24*time.Hour)), node("sure", "on 0 set"), node("late", "on 0 alone"),
	}, now)
	var ids []string
	for _, r := range out {
		ids = append(ids, r.ID)
		if r.Severity != Warn || r.Layer != Machine || !r.Notify {
			t.Errorf("%+v", r)
		}
	}
	if want := []string{"system-updates/off", "system-updates/both", "reboot/both", "clock/late"}; !slices.Equal(ids, want) {
		t.Fatalf("warnings %v, want %v", ids, want)
	}
	if r := byID(out, "reboot/both"); r.Grace != 0 || !strings.Contains(r.Detail, "waited 15 days for a restart") || !strings.Contains(r.Detail, "with the restart button") || strings.Contains(r.Detail, "sudo") {
		t.Errorf("a restart that waits: %+v", r)
	}
	if r := byID(out, "system-updates/off"); r.Grace != systemGrace || !strings.Contains(r.Detail, "sudo apt-get install -y unattended-upgrades") {
		t.Errorf("updates off: %+v", r)
	}
	if r := byID(out, "clock/late"); r.Grace != clockGrace || !strings.Contains(r.Detail, "sudo timedatectl set-ntp true") {
		t.Errorf("a clock nothing sets: %+v", r)
	}
}

// The growth is the lower of the last 6 and 24 hours, a day's worth; busy
// days do not count where the week says otherwise, unless the disk is nearly
// full as it goes now (E-1467, E-1253). TestLiveDiskGrowth asks the real store.
func TestDiskGrowth(t *testing.T) {
	for _, c := range []struct {
		name, usual, room string
		want              float64
	}{
		{"a new machine", "", "1e9", 864000},
		{"busy days", "2", "1e9", 172800},
		{"busy days on a disk that is nearly full", "2", "1.7e6", 864000},
		{"busy days, and nobody knows what is left", "2", "", 172800},
		{"quieter than usual", "50", "1e9", 864000},
	} {
		q := func(context.Context, string) ([]cell.Series, error) {
			var out []cell.Series
			for part, v := range map[string]string{"long": "100", "short": "10", "usual": c.usual, "room": c.room} {
				if v != "" {
					out = append(out, cell.Series{Metric: map[string]string{"node": "m1", "part": part}, Value: []any{1.0, v}})
				}
			}
			return out, nil
		}
		if g := diskGrowth(context.Background(), q); g["m1"] != c.want {
			t.Errorf("%s: %v, want %v", c.name, g, c.want)
		}
	}
	if g := diskGrowth(context.Background(), nil); g != nil {
		t.Errorf("without a store: %v", g)
	}
}

// A held warning keeps one that is open and opens none; IT's mark stays
// with it, also across a pause in the checks.
func TestTrackHolds(t *testing.T) {
	t0 := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	held := Result{ID: "memory/app-n", Severity: Warn, Hold: true}
	if st := Track(Status{}, []Result{held}, t0); len(st.Findings) != 0 {
		t.Fatalf("a held warning opens: %+v", st)
	}
	raised := held
	raised.Hold = false
	st := Track(Status{}, []Result{raised}, t0)
	st.Findings[0].Warned = "2026-12-05T12:00:00Z"
	st = Track(st, []Result{held}, t0.Add(time.Minute))
	if len(st.Findings) != 1 || !st.Findings[0].Since.Equal(t0) || st.Findings[0].Warned == "" {
		t.Fatalf("held: %+v", st)
	}
	st = Track(st, []Result{held}, t0.Add(time.Hour))
	if len(st.Findings) != 1 || st.Findings[0].Warned == "" || !st.Findings[0].Since.Equal(t0) {
		t.Fatalf("after a pause: %+v", st)
	}
	if st = Track(st, nil, t0.Add(61*time.Minute)); len(st.Findings) != 0 {
		t.Fatalf("cleared: %+v", st)
	}
	if st = Track(st, []Result{held}, t0.Add(62*time.Minute)); len(st.Findings) != 0 {
		t.Fatalf("a cleared warning comes back held: %+v", st)
	}
	// While the store does not answer, the memory warnings stay as they are.
	st = Track(Status{}, []Result{raised}, t0)
	st.Findings[0].Warned = "mailed"
	away := Result{ID: "metrics", Severity: Warn, Keep: []string{"memory/"}}
	st = Track(st, []Result{away}, t0.Add(time.Minute))
	if len(st.Findings) != 2 || st.Findings[0].ID != "memory/app-n" || st.Findings[0].Warned != "mailed" || !st.Findings[0].Since.Equal(t0) {
		t.Fatalf("kept: %+v", st)
	}
	if st = Track(st, []Result{held}, t0.Add(2*time.Minute)); len(st.Findings) != 1 || st.Findings[0].Warned != "mailed" {
		t.Fatalf("after the store is back: %+v", st)
	}
}

func TestBytes(t *testing.T) {
	for n, want := range map[int64]string{512: "512 B", 512 << 20: "512 MB", 80319665848: "74.8 GB", 1 << 30: "1 GB"} {
		if got := Bytes(n); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", n, got, want)
		}
	}
}

// The daily mail check warns of a listing, a record that went missing and
// an MTA-STS policy that sends senders elsewhere; a list that did not
// answer keeps its warning open as it was (E-342).
func TestMailWarnings(t *testing.T) {
	report := func(r mailcheck.Report) *corev1.ConfigMap {
		raw, _ := json.Marshal(r)
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: mailcheck.ReportConfigMap},
			Data: map[string]string{mailcheck.ReportKey: string(raw)}}
	}
	// What keeps warnings from people: an address the server refuses, and a way
	// that takes nothing for a day (E-1054).
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	missed := func(ago time.Duration, said string, left ...string) []byte {
		u := cell.Undelivered{At: now.Add(-ago), Left: left, Said: map[string]string{}}
		for _, way := range left {
			u.Said[way] = said
		}
		raw, _ := json.Marshal(u)
		return raw
	}
	ways := func(data map[string][]byte) []Result {
		return checkWays(context.Background(), fake.NewClientBuilder().WithObjects(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Warnings}, Data: data}).Build(), now)
	}
	if rs := ways(map[string][]byte{"admins": []byte("[]"), cell.RefusedKey("ben@example.org"): []byte(`{"address":"ben@example.org","answer":"550 unknown user"}`),
		// The server only took none of the addresses.
		"later-1": missed(48*time.Hour, "", cell.ByMail)}); len(rs) != 1 || !rs[0].Notify ||
		!strings.HasPrefix(rs[0].Detail, "the mail server takes no mail for ben@example.org. Correct the address under Team") || !strings.HasSuffix(rs[0].Detail, cell.CauseDetails+"550 unknown user") {
		t.Errorf("a refused admin: %+v", rs)
	}
	if rs := ways(map[string][]byte{"later-1": missed(25*time.Hour, "it answered 500", cell.ToChannel+"ops-chat"), "later-2": missed(23*time.Hour, "it answered 502", cell.ToChannel+"ops-chat", cell.ByMail)}); len(rs) != 1 ||
		!rs[0].Notify || Headline(rs[0]) != "The channel ops-chat takes no messages from the cell" || Matters(rs[0].ID) == "" ||
		!strings.HasPrefix(rs[0].Detail, "Nothing got through since 2026-12-04 11:00 UTC, with 2 warnings waiting. Open Settings") || !strings.HasSuffix(rs[0].Detail, cell.CauseDetails+"it answered 502") {
		t.Errorf("a dead channel: %+v", rs)
	}
	if rs := ways(map[string][]byte{"later-1": missed(25*time.Hour, "connection refused", cell.ByMail, cell.ByMail+" ann@example.org")}); len(rs) != 1 ||
		Headline(rs[0]) != "The mail server takes no mail from the cell" || Matters(rs[0].ID) == "" || !strings.Contains(rs[0].Detail, "with 1 warning waiting. Open Mail") {
		t.Errorf("a dead mail server: %+v", rs)
	}
	if rs := ways(nil); rs != nil {
		t.Errorf("nobody refused: %+v", rs)
	}
	if rs := checkMail(context.Background(), fake.NewClientBuilder().Build()); rs != nil {
		t.Errorf("no report: %v", rs)
	}
	r := mailcheck.Report{Domain: "example.com", Receives: true,
		Records:    []mailcheck.Record{{Type: "TXT", Name: "mail._domainkey.example.com", Value: "v=DKIM1; p=KEY"}, {Type: "TXT", Name: "_dmarc.example.com"}},
		Seen:       []string{"TXT mail._domainkey.example.com"},
		Blocklists: []mailcheck.Listing{{List: "Spamhaus ZEN", Zone: "zen.spamhaus.org", Of: "192.0.2.1", State: mailcheck.Listed, Code: "127.0.0.4", Lookup: "https://check.spamhaus.org/results/?query=192.0.2.1"}, {List: "SpamCop", Zone: "bl.spamcop.net", State: mailcheck.Unknown}},
		Policy:     mailcheck.Policy{State: mailcheck.Elsewhere, MX: []string{"aspmx.l.google.com"}}}
	rs := checkMail(context.Background(), fake.NewClientBuilder().WithObjects(report(r)).Build())
	ids := map[string]Result{}
	for _, x := range rs {
		ids[x.ID] = x
	}
	if x := ids["mail/blocklist/zen.spamhaus.org"]; !x.Notify || !strings.Contains(x.Detail, "check.spamhaus.org/results/?query=192.0.2.1") {
		t.Errorf("listing: %+v", x)
	}
	if x := ids["mail/dns/TXT/mail._domainkey.example.com"]; !x.Notify || !strings.Contains(x.Detail, "v=DKIM1; p=KEY") {
		t.Errorf("gone record: %+v", x)
	}
	if _, ok := ids["mail/dns/TXT/_dmarc.example.com"]; ok {
		t.Error("a record never set warns")
	}
	if x := ids["mail/mta-sts"]; !x.Notify || !strings.Contains(x.Detail, "aspmx.l.google.com") {
		t.Errorf("policy: %+v", x)
	}
	// SpamCop did not answer today: yesterday's listing stays open.
	prev := Status{Checked: now.Add(-time.Minute), Findings: []Finding{{Result: Result{ID: "mail/blocklist/bl.spamcop.net", Severity: Warn}, Since: now.Add(-24 * time.Hour), Warned: "mailed"}}}
	st := Track(prev, rs, now)
	if !slices.ContainsFunc(st.Findings, func(f Finding) bool { return f.ID == "mail/blocklist/bl.spamcop.net" && f.Warned == "mailed" }) {
		t.Errorf("unknown list dropped its warning: %+v", st.Findings)
	}
	// Policy ignored while MX names another server.
	r.Receives = false
	rs = checkMail(context.Background(), fake.NewClientBuilder().WithObjects(report(r)).Build())
	if slices.ContainsFunc(rs, func(x Result) bool { return x.ID == "mail/mta-sts" }) {
		t.Error("policy warns while MX names another server")
	}
}

// The files' room warns before it is full and clears lower (E-642).
func TestFilesWarning(t *testing.T) {
	const gb = int64(1) << 30
	for _, c := range []struct {
		used, volume int64
		sev          Severity
		text         string
		level        int
		none         bool
	}{
		{used: 300 * gb, volume: -1, none: true},
		{used: 430 * gb, volume: -1, sev: OK},
		{used: 460 * gb, volume: -1, sev: Warn, text: "give them more room on Storage"},
		{used: 500 * gb, volume: -1, sev: Warn, text: "nothing more fits", level: 1},
	} {
		status := fmt.Sprintf(`{"diskSize":%d,"diskFree":%d,"machine":"m1","volume":%d,"buckets":{"app-a-abc123":%d}}`, 1000*gb, 450*gb, c.volume, c.used)
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FilesConfig}, Data: map[string]string{cell.FilesStatusKey: status}}
		got := checkFiles(context.Background(), fake.NewClientBuilder().WithObjects(cm).Build())
		if c.none {
			if len(got) != 0 {
				t.Errorf("%d GB: %+v", c.used/gb, got)
			}
			continue
		}
		if len(got) != 1 || got[0].ID != "files/room" || (c.sev == Warn && (got[0].Severity != Warn || !strings.Contains(got[0].Detail, c.text) || got[0].Level != c.level)) {
			t.Errorf("%d GB: %+v", c.used/gb, got)
		}
	}
}

// A volume that runs full though the cell gives more room by itself is a
// warning after a while, held between the levels, with what is left (E-942).
func TestRoomWarning(t *testing.T) {
	vols := map[string][3]float64{"app-wiki/data": {10, 0.5, 0.04}, "app-shop/cell-mysql": {10, 1.2, 0.5}, "app-chat/data": {10, 5, 0.9}, "app-tiny/data": {10, 9, 0.05},
		"cell-system/mail-store": {10, 0.2, 0.9}, "cell-system/cell-s3": {10, 0.1, 0.9}}
	store := func(context.Context, string) ([]cell.Series, error) {
		var out []cell.Series
		for k, v := range vols {
			ns, claim, _ := strings.Cut(k, "/")
			for name, n := range map[string]float64{"capacity_bytes": v[0] * (1 << 30), "available_bytes": v[1] * (1 << 30), "inodes": 100, "inodes_free": v[2] * 100} {
				out = append(out, cell.Series{Metric: map[string]string{"__name__": "kubelet_volume_stats_" + name, "node": "m1", "namespace": ns, "persistentvolumeclaim": claim}, Value: []any{float64(1), fmt.Sprint(n)}})
			}
		}
		return out, nil
	}
	got := map[string]Result{}
	for _, r := range checkRoom(context.Background(), store) {
		got[r.ID] = r
	}
	if len(got) != 4 || got["volume/app-wiki"].Hold || !got["volume/app-shop"].Hold || got["volume/app-tiny"].Hold || got["volume/cell-system"].Hold {
		t.Errorf("warnings %+v", got)
	}
	if r := got["volume/app-wiki"]; r.Severity != Warn || !r.Notify || r.Grace != volumeGrace || r.Detail != "volume data: 96% of 10 GB used, 512 MB left" {
		t.Errorf("wiki: %+v", r)
	}
	if h := Headline(got["volume/cell-system"]); !strings.Contains(h, "mailboxes") {
		t.Errorf("headline %q", h)
	}
}

// A store that hangs takes the checks half a minute in all, not once for each
// question. It is a warning of its own, and what only it can show stays open
// as it was (E-1054).
func TestStoreHangs(t *testing.T) {
	scheme := runtime.NewScheme()
	_, _ = clientgoscheme.AddToScheme(scheme), cellv1.AddToScheme(scheme)
	disk := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "longhorn.io/v1beta2", "kind": "Node",
		"metadata": map[string]any{"namespace": "longhorn-system", "name": "m1"},
		"status":   map[string]any{"diskStatus": map[string]any{"d": map[string]any{"storageMaximum": int64(100 << 30), "storageAvailable": int64(50 << 30)}}}}}
	pod := limited("app-n", "n-1", "app", "1Gi", corev1.ContainerStatus{Name: "app"})
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(disk, &pod, &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}).Build()
	hangs := func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		<-ctx.Done()
		return &url.Error{Op: "Get", URL: "http://metrics/a-long-question", Err: ctx.Err()}
	}
	// It answers, but the time is up before the last question: no all-clear either.
	slow := func(context.Context) error { time.Sleep(10 * time.Second); return nil }
	for _, tc := range []struct {
		name   string
		does   func(context.Context) error
		asked  int
		detail string
	}{
		{"hangs", hangs, 2, "does not answer. Details: context deadline exceeded"},
		{"is slow", slow, 3, "answers too slowly. Details: not all answers came within 30 seconds"},
	} {
		synctest.Test(t, func(t *testing.T) {
			now := time.Now()
			asked := 0
			rs := Run(context.Background(), c, cell.Config{Domain: "example.com", Storage: "longhorn"}, now, func(ctx context.Context, _ string) ([]cell.Series, error) {
				asked++
				return nil, tc.does(ctx)
			})
			if took := time.Since(now); took > storeTime || asked != tc.asked {
				t.Errorf("%s: the checks waited %s for %d questions", tc.name, took, asked)
			}
			r := byID(rs, "metrics")
			if !r.Notify || r.Grace != storeGrace || r.Detail != "The store that keeps what the cell measures "+tc.detail {
				t.Errorf("%s: the store's own warning: %+v", tc.name, r)
			}
			open := Status{Checked: now}
			for _, id := range []string{"memory/app-n", "volume/app-n", "pressure/m1", "disk/m1", "vulns/n"} {
				open.Findings = append(open.Findings, Finding{Result: Result{ID: id, Severity: Warn}, Since: now.Add(-time.Hour), Warned: "mailed"})
			}
			var kept []string
			for _, f := range Track(open, rs, now.Add(time.Minute)).Findings {
				if f.Warned == "mailed" {
					kept = append(kept, f.ID)
				}
			}
			slices.Sort(kept)
			if got := strings.Join(kept, " "); got != "disk/m1 memory/app-n pressure/m1 volume/app-n" {
				t.Errorf("%s: kept: %s", tc.name, got)
			}
		})
	}
}
