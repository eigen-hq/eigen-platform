package controller

import (
	"context"
	"encoding/json"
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

// machineNeeds is the memory all that runs on each machine needs: in use and
// swapped out. The kubelet moves no pod to swap, but k3s and the rest of the
// machine go there when it runs short, and in use alone then stops growing.
const machineNeeds = `last_over_time(node_memory_working_set_bytes[2m]) + on(node) (last_over_time(node_swap_usage_bytes[2m]) or on(node) 0 * last_over_time(node_memory_working_set_bytes[2m]))`

func (m *ModelRoom) Start(ctx context.Context) error {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if err := m.Sync(ctx); err != nil {
			ctrl.Log.Error(err, "writing the machines' room for models")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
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
		// A store that does not answer is no reason to tell nothing.
		if used, err := m.Metrics(ctx, machineNeeds); err != nil {
			ctrl.Log.Error(err, "reading what the machines use")
		} else {
			for _, s := range used {
				i := slices.IndexFunc(rooms, func(r cell.MachineRoom) bool { return r.Name == s.Metric["node"] })
				if _, v, ok := cell.Sample(s.Value); ok && i >= 0 {
					rooms[i].Used = int64(v)
				}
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
		need := podMemory(p)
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

// podMemory is the memory the scheduler holds for p: what its containers
// ask for, or its largest init container when that asks more, and its
// overhead.
// ponytail: an init container that keeps running (a sidecar) counts as an
// init container, not on top.
func podMemory(p *corev1.Pod) int64 {
	var n int64
	for _, c := range p.Spec.Containers {
		n += c.Resources.Requests.Memory().Value()
	}
	for _, c := range p.Spec.InitContainers {
		n = max(n, c.Resources.Requests.Memory().Value())
	}
	return n + p.Spec.Overhead.Memory().Value()
}
