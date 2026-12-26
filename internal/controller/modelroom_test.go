package controller

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// Each machine's memory for pods and what the pods on it ask for, as the
// scheduler counts it (E-281).
func TestMachineRoom(t *testing.T) {
	mem := func(q string) corev1.ResourceRequirements {
		return corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(q)}}
	}
	node := func(name, alloc string, ready, cordoned bool) corev1.Node {
		st := corev1.ConditionFalse
		if ready {
			st = corev1.ConditionTrue
		}
		return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: corev1.NodeSpec{Unschedulable: cordoned},
			Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(alloc)},
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: st}}}}
	}
	pods := []corev1.Pod{
		// An init container that asks more than the containers counts.
		{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "wiki"}, Spec: corev1.PodSpec{NodeName: "a",
			Containers: []corev1.Container{{Resources: mem("1Gi")}, {Resources: mem("1Gi")}}, InitContainers: []corev1.Container{{Resources: mem("3Gi")}}}},
		{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-model-qwen-0", Labels: map[string]string{"app.kubernetes.io/name": "cell-model-qwen", "app.kubernetes.io/component": "model"}},
			Spec: corev1.PodSpec{NodeName: "a", Containers: []corev1.Container{{Resources: mem("4Gi")}}}},
		// Done, or not placed: counts nowhere.
		{ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "job"}, Spec: corev1.PodSpec{NodeName: "a", Containers: []corev1.Container{{Resources: mem("5Gi")}}},
			Status: corev1.PodStatus{Phase: corev1.PodSucceeded}},
		{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-model-qwen-1"}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Resources: mem("4Gi")}}}},
	}
	got := machineRoom([]corev1.Node{node("b", "8Gi", true, true), node("a", "16Gi", true, false)}, pods)
	gi := int64(1 << 30)
	if len(got) != 2 || got[0].Name != "a" || got[0].Memory != 16*gi || got[0].Requested != 7*gi || !got[0].Open || got[0].Models["cell-qwen"] != 4*gi {
		t.Errorf("a: %+v", got)
	}
	if b := got[1]; b.Name != "b" || b.Open || b.Requested != 0 {
		t.Errorf("b: %+v", b)
	}

	// What a machine really uses comes along, read by the operator's own rule
	// on room too, which counts the pods itself (E-909).
	a := node("a", "16Gi", true, false)
	a.Status.Capacity = a.Status.Allocatable
	c := fakeClient(healthScheme(), &a)
	r := &ModelRoom{Client: c, Reader: c, Metrics: func(_ context.Context, q string) ([]cell.Series, error) {
		value := "15032385536" // 14 GiB
		if q == machineSwaps {
			value = "2147483648"
		}
		return []cell.Series{{Metric: map[string]string{"node": "gone"}, Value: []any{1.0, "1"}}, {Metric: map[string]string{"node": "a"}, Value: []any{1.0, value}}}, nil
	}}
	if err := r.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	var told []cell.MachineRoom
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsRoom}, &cm); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(cm.Data[cell.ModelsRoomKey]), &told); err != nil || len(told) != 1 || told[0].Used != 16*gi || told[0].Swapped != 2*gi {
		t.Errorf("what the machine uses: %+v %v", told, err)
	}
	spec := cellv1.AppSpec{Source: cellv1.Source{Image: &cellv1.ImageSource{}}}
	if f, err := roomFor(t.Context(), c, "notes", &spec); err != nil || f.Fits != room.Yes {
		t.Errorf("an app: %+v %v", f, err)
	}
	spec.CopyOf = &cellv1.CopyOf{App: "notes"}
	if f, err := roomFor(t.Context(), c, "notes-copy", &spec); err != nil || f.Fits != room.No || f.Code != room.Memory {
		t.Errorf("a copy on a full machine: %+v %v", f, err)
	}
}

// Trying out a backup takes room from nobody (E-1043): the scheduler stops
// that copy for an app, so an app fits as if it were not there, and so does
// one where another app is just going. A copy has to wait.
func TestTriedBackupMakesWay(t *testing.T) {
	const gi = int64(1) << 30
	n := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "a", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("4Gi")},
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	pod := func(app, memory string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + app, Name: app}, Spec: corev1.PodSpec{NodeName: "a",
			Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory)}}}}}}
	}
	ready := cellv1.AppStatus{Phase: cellv1.PhaseReady}
	tried := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki-rtest", Labels: map[string]string{cellv1.LabelRestoreTest: "wiki"}},
		Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "wiki"}}, Status: cellv1.AppStatus{Phase: cellv1.PhaseInstalling}}
	c := fakeClient(healthScheme(), &n, tried, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Status: ready},
		pod("wiki", "1Gi"), pod("wiki-rtest", "1Gi"), pod("gone", "1Gi"),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{cell.OwnMailAsleep: strconv.FormatInt(2*gi, 10)}})
	wish := func(memory string, of *cellv1.CopyOf) room.Wish {
		return room.Wish{Name: "notes", Spec: &cellv1.AppSpec{CopyOf: of, Source: cellv1.Source{Image: &cellv1.ImageSource{Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory)}}}}}}
	}
	for _, x := range []struct {
		what  string
		wish  room.Wish
		fits  string
		left  int64
		words string
	}{
		{"an app", wish("3Gi", nil), room.Yes, 0, ""},
		{"a larger one", wish("3500Mi", nil), room.No, 3 * gi, "3 GB is free"},
		{"a copy somebody opens", wish("1500Mi", &cellv1.CopyOf{App: "wiki"}), room.No, 3 * gi, "1 GB is free"},
		{"a step of an install", room.Wish{Name: "crm", Step: 2 * gi}, room.No, 3 * gi, "1 GB free"},
		{"the mail server", room.Wish{Mail: true}, room.Yes, gi, ""},
	} {
		m, err := roomNow(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		if f := m.Judge(x.wish)[0]; f.Fits != x.fits || !strings.Contains(f.Why, x.words) || m.Free(nil) != x.left {
			t.Errorf("%s: %+v, and %d bytes are left", x.what, f, m.Free(nil))
		}
	}
}
