package health

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A machine short of memory warns before the kubelet stops pods, and at
// once while it does, naming what uses the most there (E-601).
func TestPressureWarning(t *testing.T) {
	node := func(name string, pressed bool) corev1.Node {
		n := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{Capacity: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi")}}}
		if pressed {
			n.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionTrue}}
		}
		return n
	}
	used := func(node string, gib float64) cell.Series {
		return cell.Series{Metric: map[string]string{"node": node}, Value: []any{1.0, strconv.FormatFloat(gib*(1<<30), 'f', 0, 64)}}
	}
	user := func(node, ns string, mib int) cell.Series {
		return cell.Series{Metric: map[string]string{"node": node, "namespace": ns}, Value: []any{1.0, strconv.Itoa(mib << 20)}}
	}
	query := func(_ context.Context, q string) ([]cell.Series, error) {
		switch q {
		case machineLow:
			return []cell.Series{used("full", 7.2), used("between", 6.6), used("calm", 4), used("pressed", 5)}, nil
		case usersNow:
			return []cell.Series{user("full", "app-forgejo", 3000), user("full", "cell-system", 2100), user("full", "app-wiki", 300), user("full", "longhorn-system", 600)}, nil
		}
		t.Fatalf("query %q", q)
		return nil, nil
	}
	nodes := []corev1.Node{node("full", false), node("between", false), node("calm", false), node("pressed", true), node("unmeasured", true)}
	out := checkPressure(context.Background(), nodes, query)
	full := byID(out, "pressure/full")
	if full.Hold || full.Layer != Machine || !full.Notify || !strings.Contains(full.Detail, "7.2 GiB of 8 GiB in use for 10 minutes (90 %)") ||
		!strings.Contains(full.Detail, "the most: forgejo 2.9 GiB, the platform 2.1 GiB, storage 600 MiB") {
		t.Errorf("past 85 %%: %+v", full)
	}
	if r := byID(out, "pressure/between"); !r.Hold {
		t.Errorf("between the levels: %+v", r)
	}
	if r := byID(out, "pressure/pressed"); r.Hold || !strings.Contains(r.Detail, "it runs short now") {
		t.Errorf("the kubelet's pressure raises at once: %+v", r)
	}
	if r := byID(out, "pressure/unmeasured"); r.Hold || strings.Contains(r.Detail, "in use") {
		t.Errorf("without a reading the kubelet's report counts: %+v", r)
	}
	for _, r := range out {
		if r.ID == "pressure/calm" {
			t.Errorf("a calm machine warns: %+v", r)
		}
	}
	if got := checkPressure(context.Background(), nodes[:3], nil); len(got) != 0 {
		t.Errorf("without the store only the kubelet's report counts: %+v", got)
	}
}

// A pod the kubelet stopped for room warns its namespace, read from the
// kubelet's own message (E-601).
func TestEvictedWarning(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	evicted := func(ns, name, msg string, ago time.Duration) corev1.Pod {
		return corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}, Spec: corev1.PodSpec{NodeName: "m1"},
			Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: "Evicted", Message: msg,
				Conditions: []corev1.PodCondition{{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(now.Add(-ago))}}}}
	}
	memory := "The node was low on resource: memory. Threshold quantity: 655Mi, available: 512000Ki. Container runner was using 1887436Ki, request is 256Mi, has larger consumption of memory. "
	disk := "The node was low on resource: ephemeral-storage. Threshold quantity: 4Gi, available: 3Gi. "
	out := checkEvicted([]corev1.Pod{
		evicted("app-forgejo", "runner-1", memory, 3*time.Minute),
		evicted("app-wiki", "wiki-1", disk, 30*time.Minute),
		evicted("app-many", "many-1", "The node was low on resource: inodes. Threshold quantity: 98304, available: 90112. ", time.Minute),
		evicted("app-old", "old-1", memory, 2*time.Hour),
		evicted("app-odd", "odd-1", "Pod was rejected: anything an app could say", time.Minute),
		{ObjectMeta: metav1.ObjectMeta{Namespace: "app-ok", Name: "ok-1"}, Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: "Error"}},
	}, now)
	f := byID(out, "evicted/app-forgejo")
	if f.Hold || f.Layer != App || f.Component != "forgejo" || !f.Notify ||
		f.Detail != "runner-1 stopped on m1 at 2026-12-20 11:57 UTC: the machine ran short of memory; runner used 1.8 GiB and asked for 256 MiB" {
		t.Errorf("stopped for memory: %+v", f)
	}
	if w := byID(out, "evicted/app-wiki"); !w.Hold || !strings.HasSuffix(w.Detail, "the machine ran short of disk") {
		t.Errorf("stopped for disk half an hour ago: %+v", w)
	}
	if m := byID(out, "evicted/app-many"); !strings.HasSuffix(m.Detail, "the machine ran short of room for more files on its disk") {
		t.Errorf("stopped for too many files: %+v", m)
	}
	if o := byID(out, "evicted/app-odd"); strings.Contains(o.Detail, "anything") || !strings.HasSuffix(o.Detail, "ran short of memory or disk") {
		t.Errorf("only the kubelet's words count: %+v", o)
	}
	for _, r := range out {
		if r.ID == "evicted/app-old" || r.ID == "evicted/app-ok" {
			t.Errorf("not a recent eviction: %+v", r)
		}
	}
}
