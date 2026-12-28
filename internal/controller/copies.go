package controller

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

var gvkVolume = gvkReplicaList.GroupVersion().WithKind("Volume")

// goodCopies maps each Longhorn volume to the machines that hold a healthy
// copy of it (rebuilt once and not failed since), each to its replica.
func goodCopies(ctx context.Context, rd client.Reader) (map[string]map[string]string, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkReplicaList)
	if err := rd.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		return nil, err
	}
	good := map[string]map[string]string{}
	for _, r := range list.Items {
		volume, _, _ := unstructured.NestedString(r.Object, "spec", "volumeName")
		node, _, _ := unstructured.NestedString(r.Object, "spec", "nodeID")
		healthy, _, _ := unstructured.NestedString(r.Object, "spec", "healthyAt")
		failed, _, _ := unstructured.NestedString(r.Object, "spec", "failedAt")
		if node == "" || healthy == "" || failed != "" {
			continue
		}
		if good[volume] == nil {
			good[volume] = map[string]string{}
		}
		good[volume][node] = r.GetName()
	}
	return good, nil
}

// copying lets one app at a time find room for its second copy: when a
// machine joins, all of them look at once (E-1673).
var copying sync.Mutex

// keepCopies sets how many copies each of the app's Longhorn volumes
// keeps: two with a second copy, else one (E-244); a personal app keeps
// one. A second copy the platform makes by itself (E-1673) starts only with
// two machines ready and room on a disk, stays while a machine is down, and
// goes when the app has only one machine left to be on. Only claims bound to their volume count, so a claim cannot name
// another app's volume. Claims made later (a
// move, a restore) get theirs on the next pass. A second copy waits while no
// other machine's disk keeps a quarter free with it: Longhorn would fill the
// disk to 95 % (E-1053). Turned off, it removes the
// copy away from the machine the volume is used on, as Longhorn may keep
// it. It records the app's data in its status. Cells without Longhorn keep
// one copy on one machine.
func (r *AppReconciler) keepCopies(ctx context.Context, app *cellv1.App) error {
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil || cfg.Storage != "longhorn" {
		return err
	}
	rd := apiReader(r.Reader, r)
	var pvcs corev1.PersistentVolumeClaimList
	if err := rd.List(ctx, &pvcs, client.InNamespace(Namespace(app.Name))); err != nil {
		return err
	}
	good, err := goodCopies(ctx, rd)
	if err != nil {
		return err
	}
	said, err := cell.ReadMachines(ctx, rd)
	if err != nil {
		return err
	}
	// An app's copies stay on machines of its site, a sensitive app's on
	// trusted ones (E-350): Longhorn places them only on machines with
	// those tags (labelMachines).
	p := app.Spec.Placement
	sel := dataTags(p.Site, p.Sensitive)
	allowed := func(node string) bool {
		m := said[node]
		return (p.Site == "" || m.Site == p.Site) && (!p.Sensitive || m.Trusted)
	}
	held := map[string]bool{}
	on, byItself := app.KeepsCopy()
	ready := 0
	if on {
		n, all, err := cell.Places(ctx, rd, &app.Spec)
		if err != nil {
			return err
		}
		ready, on = n, !byItself || all > 1
	}
	if on {
		copying.Lock()
		defer copying.Unlock()
	}
	asks := false // for a second copy of any volume
	d := &cellv1.DataStatus{SecondCopy: cellv1.CopyOff}
	var disks []health.Disk
	full := false
	var errs []error
	for _, p := range pvcs.Items {
		if p.Status.Phase != corev1.ClaimBound || !p.DeletionTimestamp.IsZero() {
			continue
		}
		v := &unstructured.Unstructured{}
		v.SetGroupVersionKind(gvkVolume)
		if err := rd.Get(ctx, client.ObjectKey{Namespace: "longhorn-system", Name: p.Spec.VolumeName}, v); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			errs = append(errs, err)
			continue
		}
		if q, ok := p.Spec.Resources.Requests[corev1.ResourceStorage]; ok {
			d.Size.Add(q)
		}
		d.Volumes++
		copies := good[v.GetName()]
		if len(copies) >= 2 {
			d.Copied++
		}
		for node := range copies {
			held[node] = true
		}
		spec := map[string]any{}
		n, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas")
		want := int64(1)
		if on && (!byItself || ready > 1 || n > 1) {
			want = 2
		}
		if n != want {
			spec["numberOfReplicas"] = want
		}
		// A copy Longhorn still builds takes its room too, which the disk does
		// not show yet.
		if want == 2 && len(copies) < 2 {
			if disks == nil {
				if disks, err = roomForCopies(ctx, rd, Namespace(app.Name), good); err != nil {
					return err
				}
			}
			holds, _, _ := unstructured.NestedFieldNoCopy(v.Object, "status", "actualSize")
			if !takeCopy(disks, wholeNumber(holds), volumeSize(v), func(node string) bool { return allowed(node) && copies[node] == "" }) && n < want {
				delete(spec, "numberOfReplicas")
				full = true
			}
		}
		asks = asks || want == 2 && (n == 2 || spec["numberOfReplicas"] != nil)
		if have, _, _ := unstructured.NestedStringSlice(v.Object, "spec", "nodeSelector"); !slices.Equal(have, sel) && len(have)+len(sel) > 0 {
			spec["nodeSelector"] = sel
		}
		if len(spec) > 0 {
			patch, err := json.Marshal(map[string]any{"spec": spec})
			if err == nil {
				err = r.Patch(ctx, v, client.RawPatch(types.MergePatchType, patch))
			}
			errs = append(errs, err)
			continue
		}
		// A copy on a machine it may not be on goes once one on an allowed
		// machine is healthy: Longhorn builds its replacement on another
		// allowed machine. The surplus copy waits for the next pass, which
		// sees the copies left: this pass's list still holds the ones just
		// deleted.
		if len(sel) > 0 && slices.ContainsFunc(slices.Collect(maps.Keys(copies)), allowed) {
			dropped := false
			for node, name := range copies {
				if !allowed(node) {
					errs = append(errs, r.deleteReplica(ctx, name))
					dropped = true
				}
			}
			if dropped {
				continue
			}
		}
		// The surplus copy goes only while the volume is in use, so the one
		// left is the one the app runs on.
		at, _, _ := unstructured.NestedString(v.Object, "status", "currentNodeID")
		if want == 1 && len(copies) >= 2 && copies[at] != "" {
			for node, name := range copies {
				if node == at {
					continue
				}
				errs = append(errs, r.deleteReplica(ctx, name))
			}
		}
	}
	d.Machines = slices.Sorted(maps.Keys(held))
	switch {
	case !on, byItself && !asks:
	case d.Copied == d.Volumes:
		d.SecondCopy = cellv1.CopyOn
	case ready < 2 || full:
		// A copy is of use only on a machine the app can start on.
		d.SecondCopy = cellv1.CopyWaiting
	default:
		d.SecondCopy = cellv1.CopyCopying
	}
	app.Status.Data = d
	return errors.Join(errs...)
}

// roomForCopies are the disks with their room (health.Disks) less what the
// copies other apps' volumes still wait for will take: the disks do not show
// it yet. ns is the app that asks; it counts its own.
func roomForCopies(ctx context.Context, rd client.Reader, ns string, good map[string]map[string]string) ([]health.Disk, error) {
	disks, _, err := health.Disks(ctx, rd)
	if err != nil {
		return nil, err
	}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkVolume.GroupVersion().WithKind("VolumeList"))
	if err := rd.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		return nil, err
	}
	for _, v := range list.Items {
		of, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "namespace")
		n, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas")
		if have := good[v.GetName()]; of != ns && int64(len(have)) < n {
			holds, _, _ := unstructured.NestedFieldNoCopy(v.Object, "status", "actualSize")
			if !takeCopy(disks, wholeNumber(holds), volumeSize(&v), func(node string) bool { return have[node] == "" }) {
				// It fits nowhere and waits; whatever comes after it does too.
				for i := range disks {
					disks[i].Free = 0
				}
			}
		}
	}
	return disks, nil
}

// takeCopy takes what a volume holds from the roomiest disk of a machine that
// may have the copy, and the size it asks for from what that disk may promise,
// which Longhorn holds to; or says that no disk has so much. Where Longhorn
// reported no disk yet, it decides.
func takeCopy(disks []health.Disk, holds, size int64, may func(node string) bool) bool {
	best, any := -1, false
	for i, d := range disks {
		if !may(d.Machine) {
			continue
		}
		any = true
		if d.Free >= max(holds, 1) && d.Promise >= size && (best < 0 || d.Free > disks[best].Free) {
			best = i
		}
	}
	if best < 0 {
		return !any
	}
	disks[best].Free -= holds
	disks[best].Promise -= size
	return true
}

// volumeSize is how much a Longhorn volume may grow to hold.
func volumeSize(v *unstructured.Unstructured) int64 {
	s, _, _ := unstructured.NestedString(v.Object, "spec", "size")
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// deleteReplica deletes a Longhorn replica by name.
func (r *AppReconciler) deleteReplica(ctx context.Context, name string) error {
	rep := &unstructured.Unstructured{}
	rep.SetGroupVersionKind(gvkReplicaList.GroupVersion().WithKind("Replica"))
	rep.SetNamespace("longhorn-system")
	rep.SetName(name)
	return client.IgnoreNotFound(r.Delete(ctx, rep))
}

// moveCopied force-deletes the pods of apps with a second copy (E-244)
// that Kubernetes evicted from a machine that is down: they would wait for
// it forever. Their replacements start on another machine, on the copy
// there. A pod whose volume has no healthy copy elsewhere stays: the app
// waits for its machine, or moves off it when an admin declares it gone
// (E-229). Longhorn's own policy for this leaves out database pods.
func (h *HealthChecker) moveCopied(ctx context.Context, cfg cell.Config, now time.Time) error {
	if cfg.Storage != "longhorn" {
		return nil
	}
	var apps cellv1.AppList
	if err := h.List(ctx, &apps); err != nil {
		return err
	}
	apps.Items = slices.DeleteFunc(apps.Items, func(a cellv1.App) bool {
		on, _ := a.KeepsCopy()
		return !on || !a.DeletionTimestamp.IsZero()
	})
	if len(apps.Items) == 0 {
		return nil
	}
	var nodes corev1.NodeList
	if err := h.Reader.List(ctx, &nodes); err != nil {
		return err
	}
	down := map[string]bool{}
	any := false
	for _, n := range nodes.Items {
		down[n.Name] = !cell.NodeReady(&n)
		any = any || down[n.Name]
	}
	if !any {
		return nil // nothing was evicted for good
	}
	var good map[string]map[string]string
	var errs []error
	for _, app := range apps.Items {
		ns := Namespace(app.Name)
		var pods corev1.PodList
		if err := h.Reader.List(ctx, &pods, client.InNamespace(ns)); err != nil {
			errs = append(errs, err)
			continue
		}
		for _, pod := range pods.Items {
			at := pod.DeletionTimestamp
			if at == nil || now.Before(at.Time) || !down[pod.Spec.NodeName] {
				continue
			}
			if good == nil {
				var err error
				if good, err = goodCopies(ctx, h.Reader); err != nil {
					return errors.Join(append(errs, err)...)
				}
			}
			ok, err := copiedOff(ctx, h.Reader, &pod, good)
			if err == nil && ok {
				err = client.IgnoreNotFound(h.Delete(ctx, &pod, client.GracePeriodSeconds(0), client.Preconditions{UID: &pod.UID}))
			}
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// copiedOff tells whether every volume the pod mounts has a healthy copy
// on a machine other than the pod's.
func copiedOff(ctx context.Context, rd client.Reader, pod *corev1.Pod, good map[string]map[string]string) (bool, error) {
	for _, vol := range pod.Spec.Volumes {
		if vol.PersistentVolumeClaim == nil {
			continue
		}
		var p corev1.PersistentVolumeClaim
		if err := rd.Get(ctx, client.ObjectKey{Namespace: pod.Namespace, Name: vol.PersistentVolumeClaim.ClaimName}, &p); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		elsewhere := false
		for n := range good[p.Spec.VolumeName] {
			elsewhere = elsewhere || n != pod.Spec.NodeName
		}
		if !elsewhere {
			return false, nil
		}
	}
	return true, nil
}
