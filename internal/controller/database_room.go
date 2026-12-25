package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A PostgreSQL database never stops for room (E-1050). It keeps each change
// until the backup target took it, so a target that is away for days would
// fill the volumes of all databases, then the disks. RoomKeeper gives one
// that runs full more room for the first hour; after it, it pauses the
// archive, and the database lets go of what it kept. The archive starts anew
// once the target answers (mayArchive). One that stopped full all the same gets
// its room by growClaims.

// pauseSettles is how long a database that paused its archive has to restart
// and to let go of the changes it kept, and the metrics to show it.
const pauseSettles = 15 * time.Minute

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

// databases looks after the databases among vols and returns the volumes
// that may need more room: it pauses the archive of one that runs full of
// changes the target does not take, which needs none then, and adds the
// volume of one that stopped full, as the kubelet reports only those of pods
// something runs in.
func (k *RoomKeeper) databases(ctx context.Context, vols []cell.Volume, now time.Time) ([]cell.Volume, error) {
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
		stopped := cell.RanFull(db)
		if stopped && !slices.ContainsFunc(vols, its) {
			name, _, _ := unstructured.NestedString(db.Object, "status", "currentPrimary")
			var claim corev1.PersistentVolumeClaim
			if err := k.Reader.Get(ctx, client.ObjectKey{Namespace: db.GetNamespace(), Name: name}, &claim); err != nil {
				errs = append(errs, fmt.Errorf("the volume of %s/%s: %w", db.GetNamespace(), db.GetName(), err))
				continue
			}
			vols = append(vols, cell.Volume{Namespace: claim.Namespace, Claim: claim.Name, Size: claim.Status.Capacity.Storage().Value(), Full: 1})
		}
		since := cell.StalledSince(db)
		if !since.IsZero() && now.Sub(since) > cell.StalledAfter && slices.ContainsFunc(vols, func(v cell.Volume) bool { return its(v) && v.Full >= roomFull }) {
			if err := pauseArchive(ctx, k.Client, db, now); err != nil {
				errs = append(errs, fmt.Errorf("pausing the archive of %s/%s: %w", db.GetNamespace(), db.GetName(), err))
				continue // it gets room instead
			}
			ctrl.Log.Info("archive paused, the backup target takes nothing", "namespace", db.GetNamespace(), "database", db.GetName(), "since", since)
		}
		// One that stopped needs room to start, whatever fills it.
		if !stopped && now.Sub(cell.PausedAt(db)) < pauseSettles {
			vols = slices.DeleteFunc(vols, its)
		}
	}
	return vols, errors.Join(errs...)
}

// pauseArchive takes the archiver from a database, in one step with the note
// of when. Its log ends there in the target: what comes after needs a new
// archive with a base backup of its own.
func pauseArchive(ctx context.Context, c client.Client, db *unstructured.Unstructured, now time.Time) error {
	raw, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"annotations": map[string]any{cell.ArchivePaused: now.UTC().Format(time.RFC3339)}},
		"spec":     map[string]any{"plugins": nil},
	})
	if err != nil {
		return err
	}
	return c.Patch(ctx, db, client.RawPatch(types.MergePatchType, raw))
}

// mayArchive tells whether a database that has no archive gets one now. One
// whose archive paused waits until the target passed a check after that
// (E-262): each try restarts it.
func mayArchive(ctx context.Context, rd client.Reader, cluster *unstructured.Unstructured) (bool, error) {
	paused := cell.PausedAt(cluster)
	if paused.IsZero() {
		return true, nil
	}
	t, err := cell.ReadBackupTarget(ctx, rd)
	return t.Answered(paused), err
}
