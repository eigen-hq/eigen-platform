package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// spareCopy is an app's second copy that the platform made by itself and may
// give up now: every volume of the app is in use on a machine with a healthy
// copy, and what goes lies elsewhere.
type spareCopy struct {
	app      string
	volumes  []*unstructured.Unstructured
	replicas []string
	// gives is what each disk gets back, by its place in the list of disks.
	gives map[int]health.Yield
}

// makeWay gives up second copies nobody asked for where something needs their
// room (E-1675): a volume that finds no disk, one that is to grow, and what a
// disk keeps for the next app. It takes as little data as it can, of whole
// apps, and writes on Longhorn's Nodes what the copies left would still give, so that
// what asks for room counts on it (health.Disks).
func (h *HealthChecker) makeWay(ctx context.Context, cfg cell.Config) error {
	if cfg.Storage != "longhorn" {
		return nil
	}
	disks, err := health.DisksNow(ctx, h.Reader)
	if err != nil || len(disks) == 0 {
		return err
	}
	var vols unstructured.UnstructuredList
	vols.SetGroupVersionKind(gvkVolume.GroupVersion().WithKind("VolumeList"))
	if err := h.Reader.List(ctx, &vols, client.InNamespace("longhorn-system")); err != nil {
		return err
	}
	placed, err := placedCopies(ctx, h.Reader)
	if err != nil {
		return err
	}
	good, err := goodCopies(ctx, h.Reader)
	if err != nil {
		return err
	}
	// at is the disk a replica lies on, -1 when Longhorn did not say.
	at := func(r *unstructured.Unstructured) int {
		node, _, _ := unstructured.NestedString(r.Object, "spec", "nodeID")
		id, _, _ := unstructured.NestedString(r.Object, "spec", "diskID")
		here := func(d health.Disk) bool { return d.Machine == node && (id == "" || d.ID == "" || d.ID == id) }
		return slices.IndexFunc(disks, here)
	}
	var apps cellv1.AppList
	if err := h.List(ctx, &apps); err != nil {
		return err
	}
	// Only what changes right now can be about to grow.
	changes := map[string]bool{cell.SystemNamespace: true}
	for i := range apps.Items {
		changes[Namespace(apps.Items[i].Name)] = apps.Items[i].Status.Phase != cellv1.PhaseReady
	}
	// While a machine is away its copies are what the apps go on with.
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes); err != nil {
		return err
	}
	var spares []spareCopy
	if !slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool { return !cell.NodeReady(&n) }) {
		spares = spareCopies(apps.Items, vols.Items, placed, good, at)
	}
	short, err := h.shortOf(ctx, disks, vols.Items, placed, spares, changes, at)
	if err != nil {
		return err
	}
	var errs []error
	for i := range disks {
		if short[i].Promise <= 0 && short[i].Free <= 0 {
			continue
		}
		gone := yields(spares, i, short[i])
		for _, k := range gone {
			s := spares[k]
			ctrl.Log.Info("a second copy makes way", "app", s.app, "machine", disks[i].Machine)
			errs = append(errs, h.giveUp(ctx, s))
			for j, g := range s.gives {
				short[j].Promise -= g.Promise
				short[j].Free -= g.Free
			}
		}
		var left []spareCopy
		for k, s := range spares {
			if !slices.Contains(gone, k) {
				left = append(left, s)
			}
		}
		spares = left
	}
	return errors.Join(append(errs, h.tellSpare(ctx, disks, spares))...)
}

// yields are the copies to give up for what disk i is short of, by their
// place in spares: the smallest first, so that the apps with the most data keep
// theirs, and none that the others do without. All that give anything when even
// they are not enough.
func yields(spares []spareCopy, i int, short health.Yield) []int {
	var out []int
	for j, s := range spares {
		if g := s.gives[i]; short.Promise > 0 && g.Promise > 0 || short.Free > 0 && g.Free > 0 {
			out = append(out, j)
		}
	}
	slices.SortFunc(out, func(a, b int) int {
		return cmp.Or(cmp.Compare(spares[a].gives[i].Promise, spares[b].gives[i].Promise), cmp.Compare(spares[a].app, spares[b].app))
	})
	enough := func(some []int) bool {
		var sum health.Yield
		for _, j := range some {
			sum.Promise += spares[j].gives[i].Promise
			sum.Free += spares[j].gives[i].Free
		}
		return sum.Promise >= short.Promise && sum.Free >= short.Free
	}
	if !enough(out) {
		return out
	}
	for k := len(out) - 1; k >= 0; k-- {
		if rest := slices.Delete(slices.Clone(out), k, k+1); enough(rest) {
			out = rest
		}
	}
	return out
}

// spareCopies are the second copies that may go now.
func spareCopies(apps []cellv1.App, vols []unstructured.Unstructured, placed map[string]map[string]*unstructured.Unstructured,
	good map[string]map[string]string, at func(*unstructured.Unstructured) int) []spareCopy {
	var out []spareCopy
	for i := range apps {
		a := &apps[i]
		if on, byItself := a.KeepsCopy(); !on || !byItself || !a.DeletionTimestamp.IsZero() {
			continue
		}
		s := spareCopy{app: a.Name, gives: map[int]health.Yield{}}
		whole := true
		for j := range vols {
			v := &vols[j]
			if of, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "namespace"); of != Namespace(a.Name) {
				continue
			}
			if len(placed[v.GetName()]) < 2 {
				continue
			}
			node, _, _ := unstructured.NestedString(v.Object, "status", "currentNodeID")
			if whole = whole && good[v.GetName()][node] != ""; !whole {
				break
			}
			holds, _, _ := unstructured.NestedFieldNoCopy(v.Object, "status", "actualSize")
			s.volumes = append(s.volumes, v)
			for on, r := range placed[v.GetName()] {
				if on == node {
					continue
				}
				s.replicas = append(s.replicas, r.GetName())
				if d := at(r); d >= 0 {
					g := s.gives[d]
					// In whole GiB: what an app writes would change it with every look.
					s.gives[d] = health.Yield{Free: g.Free + wholeNumber(holds)/giB*giB, Promise: g.Promise + volumeSize(v)}
				}
			}
		}
		if whole && len(s.volumes) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// shortOf is what each disk lacks: for the next app, for volumes that found no
// disk, and for those that are to grow.
func (h *HealthChecker) shortOf(ctx context.Context, disks []health.Disk, vols []unstructured.Unstructured,
	placed map[string]map[string]*unstructured.Unstructured, spares []spareCopy, changes map[string]bool, at func(*unstructured.Unstructured) int) ([]health.Yield, error) {
	short := make([]health.Yield, len(disks))
	asked := make([]int64, len(disks))
	for i := range vols {
		v := &vols[i]
		if len(placed[v.GetName()]) > 0 || !v.GetDeletionTimestamp().IsZero() {
			continue
		}
		// It goes to the disk that has the most once its copies are gone.
		best, most := -1, int64(0)
		for d := range disks {
			n := disks[d].Promise - asked[d]
			for _, s := range spares {
				n += s.gives[d].Promise
			}
			if best < 0 || n > most {
				best, most = d, n
			}
		}
		if most >= volumeSize(v) {
			asked[best] += volumeSize(v)
		}
	}
	for i := range vols {
		v := &vols[i]
		ns, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "namespace")
		name, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "pvcName")
		if name == "" || !changes[ns] {
			continue
		}
		var c corev1.PersistentVolumeClaim
		if err := h.Reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &c); err != nil {
			if client.IgnoreNotFound(err) != nil {
				return nil, err
			}
			continue
		}
		more := c.Spec.Resources.Requests.Storage().Value() - volumeSize(v)
		if more <= 0 || c.Spec.VolumeName != v.GetName() {
			continue
		}
		for _, r := range placed[v.GetName()] {
			if d := at(r); d >= 0 {
				asked[d] += more
			}
		}
	}
	for i, d := range disks {
		low := d.Total / spareLow
		if asked[i] > 0 {
			// Longhorn places what is asked for first, then the disk is looked at again.
			low = asked[i]
		}
		short[i] = health.Yield{Promise: low - d.Promise, Free: -d.Free - d.Size/spareLow}
	}
	return short, nil
}

// giveUp lets go of a second copy: Longhorn makes no new one, and what lies
// away from where the app runs is removed.
func (h *HealthChecker) giveUp(ctx context.Context, s spareCopy) error {
	for _, v := range s.volumes {
		if err := h.Patch(ctx, v, client.RawPatch(types.MergePatchType, []byte(`{"spec":{"numberOfReplicas":1}}`))); client.IgnoreNotFound(err) != nil {
			return err // the copies stay: Longhorn would only build them again
		}
	}
	var errs []error
	for _, name := range s.replicas {
		errs = append(errs, deleteReplica(ctx, h.Client, name))
	}
	return errors.Join(errs...)
}

// tellSpare writes on Longhorn's Nodes what the second copies left would give.
func (h *HealthChecker) tellSpare(ctx context.Context, disks []health.Disk, spares []spareCopy) error {
	by := map[string]map[string]health.Yield{}
	for i, d := range disks {
		if by[d.Machine] == nil {
			by[d.Machine] = map[string]health.Yield{}
		}
		var sum health.Yield
		for _, s := range spares {
			sum.Free += s.gives[i].Free
			sum.Promise += s.gives[i].Promise
		}
		if sum != (health.Yield{}) {
			by[d.Machine][d.Name] = sum
		}
	}
	var nodes unstructured.UnstructuredList
	nodes.SetGroupVersionKind(gvkVolume.GroupVersion().WithKind("NodeList"))
	if err := h.Reader.List(ctx, &nodes, client.InNamespace("longhorn-system")); err != nil {
		return err
	}
	var errs []error
	for i := range nodes.Items {
		n := &nodes.Items[i]
		var want any
		if m := by[n.GetName()]; len(m) > 0 {
			raw, err := json.Marshal(m)
			if err != nil {
				return err
			}
			want = string(raw)
		}
		have, ok := n.GetAnnotations()[health.SpareAnnotation]
		if want == nil && !ok || ok && want == have {
			continue
		}
		patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": map[string]any{health.SpareAnnotation: want}}})
		if err != nil {
			return err
		}
		errs = append(errs, client.IgnoreNotFound(h.Patch(ctx, n, client.RawPatch(types.MergePatchType, patch))))
	}
	return errors.Join(errs...)
}
