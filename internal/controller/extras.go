package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// extraGives is the share of a machine's memory its pods may ask for before
// an extra on it stops for them. Above health.Busy, where it starts, so it
// does not go on and off around one line.
const extraGives = 0.9

// Extras runs the services a cell can do without where memory is left for
// them, and stops them when the apps need it (E-700). What an admin set
// (on, off) stays as it is.
type Extras struct {
	Client client.Client
	// Reader lists pods and machines uncached.
	Reader client.Reader
}

// Sync brings the extras to the room there is, in their order, and writes
// how they are. It runs after the malware scanner, which goes first.
func (e *Extras) Sync(ctx context.Context) error {
	was, err := cell.ReadExtras(ctx, e.Client)
	if err != nil {
		return err
	}
	mode, err := extraModes(ctx, e.Client)
	if err != nil {
		return err
	}
	scan, err := cell.ReadScanState(ctx, e.Client)
	if err != nil {
		return err
	}
	var nodes corev1.NodeList
	var pods corev1.PodList
	for _, l := range []client.ObjectList{&nodes, &pods} {
		if err := e.Reader.List(ctx, l); err != nil {
			return err
		}
	}
	machines := machineRoom(nodes.Items, pods.Items)
	// An engine that starts has no pod on a machine yet.
	if scan.Phase == cell.ScanPhaseStarting && !onMachine(podOf(pods.Items, scanEngine)) {
		_, most, _, _ := pick(machines, scan.Need)
		hold(machines, most, scan.Need)
	}
	out := map[string]cell.ExtraState{}
	for _, x := range cell.ExtraServices {
		var d appsv1.Deployment
		if err := e.Client.Get(ctx, system(x.Service), &d); apierrors.IsNotFound(err) {
			continue // the install has not brought it yet
		} else if err != nil {
			return err
		}
		before, forced := was[x.Name], mode[x.Name] == cell.ScanOn
		st := cell.ExtraState{Phase: cell.ScanPhaseStarting, Need: cell.PodMemory(&corev1.Pod{Spec: d.Spec.Template.Spec}), Since: before.Since}
		p := podOf(pods.Items, x.Service)
		// Judged as if it did not run: its own memory is no reason to stop it.
		if onMachine(p) {
			hold(machines, p.Spec.NodeName, -cell.PodMemory(p))
		}
		share := health.Busy
		if before.Phase == cell.ScanPhaseStarting || before.Phase == cell.ScanPhaseOn {
			share = extraGives
		}
		at := ""
		switch {
		case mode[x.Name] == cell.ScanOff:
			st.Phase = cell.ScanPhaseOff
		case onMachine(p) && (d.Spec.Replicas == nil || *d.Spec.Replicas > 0) && (forced || takes(machines, p.Spec.NodeName, st.Need, share)):
			at = p.Spec.NodeName
			if podReady(p) {
				st.Phase = cell.ScanPhaseOn
			} else {
				st.Why = cmp.Or(podWhy(p), "it loads its model")
			}
		default:
			if at, st.Machine, st.Free, st.Why = pick(machines, st.Need); st.Why != "" && !forced {
				st.Phase = cell.ScanPhaseNoRoom
			}
			// A short machine that has the bytes takes one an admin wants anyway.
			if forced && at == "" && st.Free >= st.Need {
				at, st.Why = st.Machine, ""
			}
		}
		runs := st.Phase == cell.ScanPhaseStarting || st.Phase == cell.ScanPhaseOn
		if runs {
			hold(machines, at, st.Need)
		}
		if err := e.run(ctx, &d, runs, at); err != nil {
			return err
		}
		if st.Phase != before.Phase {
			st.Since = time.Now().UTC().Truncate(time.Second)
		}
		out[x.Name] = st
	}
	if maps.Equal(out, was) {
		return nil
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = serverApply(ctx, e.Client, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExtrasState},
		Data: map[string]string{cell.ScanStateKey: string(raw)}})
	return err
}

// run scales an extra and keeps it to the machine the room was found on, so
// the scheduler does not take a fuller one.
func (e *Extras) run(ctx context.Context, d *appsv1.Deployment, on bool, at string) error {
	const host = "kubernetes.io/hostname"
	up := d.Spec.Replicas == nil || *d.Spec.Replicas > 0
	if !on {
		if !up {
			return nil
		}
		return patchService(ctx, e.Client, d.Name, `{"spec":{"replicas":0}}`)
	}
	if up && d.Spec.Template.Spec.NodeSelector[host] == at {
		return nil
	}
	pin := "null"
	if at != "" {
		pin = fmt.Sprintf("{%q:%q}", host, at)
	}
	return patchService(ctx, e.Client, d.Name, `{"spec":{"replicas":1,"template":{"spec":{"nodeSelector":`+pin+`}}}}`)
}

// extraModes are how the extras run, by name (cell.ExtraMode).
func extraModes(ctx context.Context, c client.Client) (map[string]string, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, system(cell.Extras), &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	var apps cellv1.AppList
	if err := c.List(ctx, &apps); err != nil {
		return nil, err
	}
	speaks := slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Spec.Needs.Speech })
	var models corev1.Secret
	if err := c.Get(ctx, system(cell.ModelSettings), &models); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	ways := cell.ReadModels(models.Data).Ways
	out := map[string]string{}
	for _, x := range cell.ExtraServices {
		out[x.Name] = cell.ExtraMode(cm.Data[x.Name], speaks && !cell.Spared(ways, x.Name))
	}
	return out, nil
}

// withoutExtras leaves out the pods of the extras no admin insists on: the
// malware scanner takes their room before it goes without.
func withoutExtras(pods []corev1.Pod, mode map[string]string) []corev1.Pod {
	return slices.DeleteFunc(slices.Clone(pods), func(p corev1.Pod) bool {
		return p.Namespace == cell.SystemNamespace && slices.ContainsFunc(cell.ExtraServices, func(x struct{ Name, Service string }) bool {
			return x.Service == p.Labels["app.kubernetes.io/name"] && mode[x.Name] != cell.ScanOn
		})
	})
}

// pick finds a machine for an optional service that needs memory (E-700):
// the one with the most free, if it and the cell keep the fifth free they
// need for a spike or a move (E-357). Without one, at is empty and why says
// so; most is the machine with the most free, and free how much.
func pick(machines []cell.MachineRoom, need int64) (at, most string, free int64, why string) {
	var size, asked int64
	for _, m := range machines {
		if !m.Open {
			continue
		}
		size, asked = size+m.Memory, asked+m.Requested
		if left := max(0, m.Memory-m.Requested); left > free || most == "" {
			most, free = m.Name, left
		}
		// The most free of those that keep their fifth: a large machine may
		// have more free and still be too full.
		if takes(machines, m.Name, need, health.Busy) && (at == "" || m.Memory-m.Requested > roomOf(machines, at)) {
			at = m.Name
		}
	}
	switch {
	case free < need:
		return "", most, free, "no machine has that much left"
	case at == "" || float64(asked+need) > health.Busy*float64(size):
		return "", most, free, "less than a fifth of the memory would stay free, which the cell needs when an app gets busy or moves to another machine"
	}
	return at, most, free, ""
}

// takes is whether a machine that takes need more asks for at most share of
// its memory.
func takes(machines []cell.MachineRoom, name string, need int64, share float64) bool {
	i := slices.IndexFunc(machines, func(m cell.MachineRoom) bool { return m.Name == name })
	return i >= 0 && float64(machines[i].Requested+need) <= share*float64(machines[i].Memory)
}

func roomOf(machines []cell.MachineRoom, name string) int64 {
	for _, m := range machines {
		if m.Name == name {
			return m.Memory - m.Requested
		}
	}
	return 0
}

// hold counts n more bytes as asked for on a machine.
func hold(machines []cell.MachineRoom, name string, n int64) {
	for i := range machines {
		if machines[i].Name == name {
			machines[i].Requested += n
		}
	}
}

// onMachine is whether a pod holds its memory on a machine.
func onMachine(p *corev1.Pod) bool {
	return p != nil && p.Spec.NodeName != "" && p.Status.Phase != corev1.PodFailed && p.Status.Phase != corev1.PodSucceeded
}

func podReady(p *corev1.Pod) bool {
	return slices.ContainsFunc(p.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue
	})
}
