package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A PostgreSQL database never stops for room (E-1050). RoomKeeper gives one
// that runs full more; one that stopped full all the same gets its room by
// growClaims.

// growClaims gives the volumes of a database that stopped full the size its
// cluster asks for. CloudNativePG grows them only while the database runs: it
// looks for the room before the size (1.30, ensureNoFailoverOnFullDisk), so
// it would wait forever.
func growClaims(ctx context.Context, rd client.Reader, c client.Client, cluster *unstructured.Unstructured) error {
	if !cell.RanFull(cluster) {
		return nil
	}
	s, _, _ := unstructured.NestedString(cluster.Object, "spec", "storage", "size")
	size, err := resource.ParseQuantity(s)
	if err != nil {
		return fmt.Errorf("its size: %w", err)
	}
	raw, err := json.Marshal(claimSize(size.String()))
	if err != nil {
		return err
	}
	for _, name := range instances(cluster) {
		var claim corev1.PersistentVolumeClaim
		if err := rd.Get(ctx, client.ObjectKey{Namespace: cluster.GetNamespace(), Name: name}, &claim); client.IgnoreNotFound(err) != nil {
			return err
		} else if err != nil || claim.Spec.Resources.Requests.Storage().Cmp(size) >= 0 {
			continue
		}
		if err := c.Patch(ctx, &claim, client.RawPatch(types.MergePatchType, raw)); err != nil {
			return err
		}
		ctrl.Log.Info("more room for a database that stopped full", "namespace", claim.Namespace, "claim", name, "to", size.String())
	}
	return nil
}

func claimSize(size string) map[string]any {
	return map[string]any{"spec": map[string]any{"resources": map[string]any{"requests": map[string]any{"storage": size}}}}
}

// instances are the names of a database's pods, each also its volume's.
func instances(cluster *unstructured.Unstructured) []string {
	names, _, _ := unstructured.NestedStringSlice(cluster.Object, "status", "instanceNames")
	return names
}

// databases adds to vols the volume of each database that stopped full, as the
// kubelet reports only those of pods something runs in.
func (k *RoomKeeper) databases(ctx context.Context, vols []cell.Volume) ([]cell.Volume, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkCluster.GroupVersion().WithKind("ClusterList"))
	if err := k.Reader.List(ctx, list); err != nil {
		return vols, err
	}
	var errs []error
	for i := range list.Items {
		db := &list.Items[i]
		its := func(v cell.Volume) bool {
			return v.Namespace == db.GetNamespace() && slices.Contains(instances(db), v.Claim)
		}
		if cell.RanFull(db) && !slices.ContainsFunc(vols, its) {
			name, _, _ := unstructured.NestedString(db.Object, "status", "currentPrimary")
			var claim corev1.PersistentVolumeClaim
			if err := k.Reader.Get(ctx, client.ObjectKey{Namespace: db.GetNamespace(), Name: name}, &claim); err != nil {
				errs = append(errs, fmt.Errorf("the volume of %s/%s: %w", db.GetNamespace(), db.GetName(), err))
				continue
			}
			vols = append(vols, cell.Volume{Namespace: claim.Namespace, Claim: claim.Name, Size: claim.Status.Capacity.Storage().Value(), Full: 1})
		}
	}
	return vols, errors.Join(errs...)
}
