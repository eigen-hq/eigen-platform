package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/garage"
)

const (
	giB = int64(1) << 30
	// fileReserve is the room on the object storage's volume that stays
	// free: its index must always be able to write, also to delete.
	fileReserve = giB
	// quotaStep is by how much a bucket's quota may be off before it is
	// written again.
	quotaStep = 64 << 20
)

// FileStore measures and limits the buckets of the cell's object storage;
// implemented by *garage.Client.
type FileStore interface {
	Usage(ctx context.Context, token string) ([]garage.Usage, int64, error)
	SetQuota(ctx context.Context, token, id string, bytes int64) error
}

// FileRoom gives the apps' files their room (E-642), once a minute: it
// measures the disk and the buckets, grows the object storage's volume to
// the limit (cell.Files.Room: half of the disk, the plan's room or the
// admin's own), and holds the buckets to it together. The limit is a quota
// on each bucket, what it holds plus what is still free for all, so a
// lower limit takes effect too, which a volume that never shrinks could
// not. A cell without Longhorn measures no disk and limits nothing.
//
// ponytail: buckets that fill at once share the free room only at the next
// pass; the volume's own reserve takes what they write above it.
type FileRoom struct {
	Client client.Client
	// Reader reads uncached.
	Reader client.Reader
	// Store is Garage's admin API if nil.
	Store FileStore
}

func (f *FileRoom) Start(ctx context.Context) error {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := f.Pass(ctx); err != nil {
			ctrl.Log.Error(err, "the room for files")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Pass measures and limits once.
func (f *FileRoom) Pass(ctx context.Context) error {
	cfg, err := cell.LoadConfig(ctx, f.Reader)
	if err != nil || cfg.Storage != "longhorn" {
		return err
	}
	var claim corev1.PersistentVolumeClaim
	err = f.Reader.Get(ctx, system(bucketBlock), &claim)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	exists := err == nil
	m, own, before, err := measureFiles(ctx, f.Reader, claim.Spec.VolumeName)
	if err != nil {
		return err
	}
	if m.DiskSize == 0 {
		return nil // Longhorn has reported no disk yet
	}
	var grow error
	if exists {
		grow = growClaim(ctx, f.Client, &claim, m.Files, own, m.fits)
	}
	var d appsv1.Deployment
	if err := f.Reader.Get(ctx, system(bucketBlock), &d); client.IgnoreNotFound(err) != nil {
		return err
	}
	var limit error
	if d.Status.AvailableReplicas > 0 {
		limit = f.limit(ctx, &m.Files, own)
	}
	if before == nil || !sameFiles(*before, m.Files) {
		raw, err := json.Marshal(m.Files)
		if err != nil {
			return err
		}
		patch, err := json.Marshal(map[string]any{"data": map[string]string{cell.FilesStatusKey: string(raw)}})
		if err != nil {
			return err
		}
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FilesConfig}}
		if err := f.Client.Patch(ctx, cm, client.RawPatch("application/merge-patch+json", patch)); err != nil {
			return err
		}
	}
	if grow != nil {
		return fmt.Errorf("growing the volume: %w", grow)
	}
	return limit
}

// limit reads what the buckets hold and sets each one's quota.
func (f *FileRoom) limit(ctx context.Context, m *cell.Files, own int64) error {
	var s corev1.Secret
	if err := f.Reader.Get(ctx, system(bucketBlock), &s); err != nil {
		return err
	}
	token := string(s.Data["adminToken"])
	store := f.Store
	if store == nil {
		store = orGarage(nil).(FileStore)
	}
	buckets, avail, err := store.Usage(ctx, token)
	if err != nil {
		return err
	}
	m.Volume = max(0, avail-fileReserve)
	m.Buckets = map[string]int64{}
	for _, b := range buckets {
		m.Buckets[b.Name] = b.Bytes
	}
	free := m.Room(own).Free
	for _, b := range buckets {
		want := b.Bytes + free
		if off := want - b.Quota; b.Quota > 0 && off > -quotaStep && off < quotaStep && free > quotaStep {
			continue
		}
		// Garage takes no quota of 0; one byte holds nothing either.
		if want = max(want, 1); want == b.Quota {
			continue
		}
		if err := store.SetQuota(ctx, token, b.ID, want); err != nil {
			return err
		}
	}
	return nil
}

// sameFiles tells whether a measurement says the same but for a disk that
// moved by less than 100 MiB.
func sameFiles(a, b cell.Files) bool {
	near := func(x, y int64) bool { return x-y < 100<<20 && y-x < 100<<20 }
	return near(a.DiskFree, b.DiskFree) && near(a.Volume, b.Volume) && a.DiskSize == b.DiskSize && a.Machine == b.Machine && a.Plan == b.Plan &&
		maps.Equal(a.Buckets, b.Buckets)
}

// measured is a measurement and what a volume on its disk may still ask
// for before Longhorn refuses it.
type measured struct {
	cell.Files
	fits int64
}

// measureFiles reads the disk the object storage lies on: the one of the
// machine its volume is in use on, else the machine it was on last, else
// the largest. What the buckets hold stays as measured before.
func measureFiles(ctx context.Context, rd client.Reader, volume string) (m measured, own int64, before *cell.Files, err error) {
	var cm, host corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.FilesConfig), &cm); client.IgnoreNotFound(err) != nil {
		return m, 0, nil, err
	}
	if before, own, err = cell.ReadFiles(&cm); err != nil {
		return m, 0, nil, err
	}
	m.Volume = -1
	at := ""
	if before != nil {
		at, m.Buckets = before.Machine, before.Buckets
	}
	if err := rd.Get(ctx, system(cell.HostingProfile), &host); client.IgnoreNotFound(err) != nil {
		return m, 0, nil, err
	}
	h, err := cell.ReadHosting(host.Data)
	if err != nil {
		return m, 0, nil, err
	}
	m.Plan = h.Files
	if volume != "" {
		v := &unstructured.Unstructured{}
		v.SetGroupVersionKind(gvkVolume)
		if err := rd.Get(ctx, client.ObjectKey{Namespace: "longhorn-system", Name: volume}, v); client.IgnoreNotFound(err) != nil {
			return m, 0, nil, err
		}
		if node, _, _ := unstructured.NestedString(v.Object, "status", "currentNodeID"); node != "" {
			at = node
		}
	}
	nodes := &unstructured.UnstructuredList{}
	nodes.SetGroupVersionKind(gvkVolume.GroupVersion().WithKind("NodeList"))
	if err := rd.List(ctx, nodes, client.InNamespace("longhorn-system")); err != nil {
		return m, 0, nil, err
	}
	take := func(only string) {
		for _, n := range nodes.Items {
			if only != "" && n.GetName() != only {
				continue
			}
			disks, _, _ := unstructured.NestedMap(n.Object, "status", "diskStatus")
			for name, raw := range disks {
				d, _ := raw.(map[string]any)
				size := wholeNumber(d["storageMaximum"])
				if size <= m.DiskSize {
					continue
				}
				reserved, _, _ := unstructured.NestedFieldNoCopy(n.Object, "spec", "disks", name, "storageReserved")
				m.Machine, m.DiskSize, m.DiskFree = n.GetName(), size, wholeNumber(d["storageAvailable"])
				// As Longhorn counts, over-provisioning 200 % (health.Room, E-487).
				m.fits = 2*(size-wholeNumber(reserved)) - wholeNumber(d["storageScheduled"])
			}
		}
	}
	if take(at); m.DiskSize == 0 {
		take("")
	}
	return m, own, before, nil
}

func wholeNumber(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}

// claimFor is the size of the volume for a limit: the files, a twentieth
// for their index and what was just deleted, and the reserve.
func claimFor(limit int64) int64 {
	return (limit + limit/20 + 2*fileReserve + giB - 1) / giB * giB
}

// growClaim asks for a larger volume when the limit grew, by as much as
// Longhorn takes; while the disk is near its line it takes none.
func growClaim(ctx context.Context, c client.Client, claim *corev1.PersistentVolumeClaim, m cell.Files, own, fits int64) error {
	have := claim.Spec.Resources.Requests.Storage().Value()
	want := min(claimFor(m.Room(own).Limit), have+max(0, fits)/giB*giB)
	if want <= have || m.DiskFree <= m.DiskSize/4 {
		return nil
	}
	before := claim.DeepCopy()
	claim.Spec.Resources.Requests[corev1.ResourceStorage] = *resource.NewQuantity(want, resource.BinarySI)
	return c.Patch(ctx, claim, client.MergeFrom(before))
}

// ensureFileClaim makes the object storage's volume once, as large as the
// files may get. It takes only what is written (Longhorn).
func ensureFileClaim(ctx context.Context, c client.Client, rd client.Reader) error {
	var claim corev1.PersistentVolumeClaim
	if err := rd.Get(ctx, system(bucketBlock), &claim); !apierrors.IsNotFound(err) {
		return err
	}
	size := 20 * giB
	cfg, err := cell.LoadConfig(ctx, rd)
	if err != nil {
		return err
	}
	if cfg.Storage == "longhorn" {
		m, own, _, err := measureFiles(ctx, rd, "")
		if err != nil {
			return err
		}
		if m.DiskSize > 0 {
			size = max(5*giB, min(claimFor(m.Room(own).Limit), m.fits/giB*giB))
		}
	}
	return createOnce(ctx, c, &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: bucketBlock, Labels: map[string]string{"app.kubernetes.io/name": bucketBlock}},
		Spec: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: *resource.NewQuantity(size, resource.BinarySI)}}},
	})
}
