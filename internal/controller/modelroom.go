package controller

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// ModelRoom tells, every 30 seconds, what memory each machine has for new
// copies of a model (E-281) and for new apps (E-791): what it offers pods and
// what the pods on it ask for, the numbers the scheduler places a pod by.
type ModelRoom struct {
	Client client.Client
	// Reader lists uncached: the operator may list pods across the cell,
	// not watch them.
	Reader client.Reader
	// Metrics tells what each machine really uses; nil: nobody does.
	Metrics health.Query
}

// machineUses and machineSwaps are the memory all that runs on each machine
// needs: in use and swapped out. The kubelet moves no pod to swap, but k3s and
// the rest of the machine go there when it runs short, and in use alone then
// stops growing.
const (
	machineUses  = `last_over_time(node_memory_working_set_bytes[2m])`
	machineSwaps = `last_over_time(node_swap_usage_bytes[2m])`
)

func (m *ModelRoom) Start(ctx context.Context) error {
	return again(ctx, 30*time.Second, "writing the machines' room for models", m.Sync)
}

// Sync writes the room once.
func (m *ModelRoom) Sync(ctx context.Context) error {
	var nodes corev1.NodeList
	var pods corev1.PodList
	for _, l := range []client.ObjectList{&nodes, &pods} {
		if err := m.Reader.List(ctx, l); err != nil {
			return err
		}
	}
	rooms := machineRoom(nodes.Items, pods.Items)
	if m.Metrics != nil {
		uses, err := m.Metrics(ctx, machineUses)
		swaps, err2 := m.Metrics(ctx, machineSwaps)
		if err := errors.Join(err, err2); err != nil {
			// A store that does not answer is no reason to tell nothing.
			ctrl.Log.Error(err, "reading what the machines use")
			uses, swaps = nil, nil
		}
		of := func(told []cell.Series, node string) int64 {
			i := slices.IndexFunc(told, func(s cell.Series) bool { return s.Metric["node"] == node })
			if i < 0 {
				return 0
			}
			_, v, _ := cell.Sample(told[i].Value)
			return int64(v)
		}
		for i := range rooms {
			r := &rooms[i]
			if used := of(uses, r.Name); used > 0 {
				r.Swapped = of(swaps, r.Name)
				r.Used = used + r.Swapped
			}
		}
	}
	b, err := json.Marshal(rooms)
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsRoom},
		Data: map[string]string{cell.ModelsRoomKey: string(b)}}
	_, err = serverApply(ctx, m.Client, cm)
	return err
}

// machineRoom is each machine's memory for pods and what the pods on it
// ask for, by name.
func machineRoom(nodes []corev1.Node, pods []corev1.Pod) []cell.MachineRoom {
	out := make([]cell.MachineRoom, len(nodes))
	by := map[string]*cell.MachineRoom{}
	for i, n := range nodes {
		out[i] = cell.MachineRoom{Name: n.Name, Memory: n.Status.Allocatable.Memory().Value(), Open: cell.NodeReady(&nodes[i]) && !n.Spec.Unschedulable}
		by[n.Name] = &out[i]
	}
	for i := range pods {
		p := &pods[i]
		r := by[p.Spec.NodeName]
		if r == nil || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		need := cell.PodMemory(p)
		r.Requested += need
		add := func(to *map[string]int64, name string) {
			if *to == nil {
				*to = map[string]int64{}
			}
			(*to)[name] += need
		}
		name := p.Labels["app.kubernetes.io/name"]
		if app, ok := strings.CutPrefix(p.Namespace, "app-"); ok {
			add(&r.Apps, app)
		} else if p.Namespace == cell.SystemNamespace && p.Labels["app.kubernetes.io/component"] == "model" {
			add(&r.Models, cell.LocalModelPrefix+strings.TrimPrefix(name, cell.ModelPrefix))
		} else if x := slices.IndexFunc(cell.ExtraServices, func(x struct{ Name, Service string }) bool { return x.Service == name }); p.Namespace == cell.SystemNamespace && x >= 0 {
			add(&r.Extras, cell.ExtraServices[x].Name)
		}
	}
	slices.SortFunc(out, func(a, b cell.MachineRoom) int { return strings.Compare(a.Name, b.Name) })
	return out
}
