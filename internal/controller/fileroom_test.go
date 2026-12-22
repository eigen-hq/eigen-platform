package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/garage"
)

type fakeFiles struct {
	usage []garage.Usage
	avail int64
}

func (f *fakeFiles) Usage(context.Context, string) ([]garage.Usage, int64, error) {
	return f.usage, f.avail, nil
}

func (f *fakeFiles) SetQuota(_ context.Context, _, id string, n int64) error {
	for i := range f.usage {
		if f.usage[i].ID == id {
			f.usage[i].Quota = n
		}
	}
	return nil
}

func longhornNode(name string, size, free, scheduled int64) *unstructured.Unstructured {
	n := &unstructured.Unstructured{Object: map[string]any{
		"spec":   map[string]any{"disks": map[string]any{"d": map[string]any{"storageReserved": size / 10 * 3}}},
		"status": map[string]any{"diskStatus": map[string]any{"d": map[string]any{"storageMaximum": size, "storageAvailable": free, "storageScheduled": scheduled}}}}}
	n.SetGroupVersionKind(gvkVolume.GroupVersion().WithKind("Node"))
	n.SetNamespace("longhorn-system")
	n.SetName(name)
	return n
}

// The files get half of the disk they lie on, the volume grows to it, and
// the buckets share what is free; an admin's limit works both ways (E-642).
func TestFileRoom(t *testing.T) {
	ctx := context.Background()
	d := bucketDeployment("garage:test", "", "")
	d.Status.AvailableReplicas = 1
	c := fakeClient(healthScheme(), longhornCell(), d,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: bucketBlock}, Data: map[string][]byte{"adminToken": []byte("t")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FilesConfig}},
		sized(claim(cell.SystemNamespace, bucketBlock, "pv-s3", nil), "20Gi"), volume("pv-s3", 1, "m1"),
		longhornNode("m1", 1000*giB, 900*giB, 20*giB), longhornNode("m2", 4000*giB, 3900*giB, 0))
	store := &fakeFiles{avail: 300 * giB, usage: []garage.Usage{{ID: "1", Name: "app-a-aaaaaa", Bytes: 100 * giB}, {ID: "2", Name: "app-b-bbbbbb", Bytes: 50 * giB}}}
	f := &FileRoom{Client: c, Reader: c, Store: store}
	pass := func() (cell.FilesRoom, int64) {
		t.Helper()
		if err := f.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		var pvc corev1.PersistentVolumeClaim
		if err := c.Get(ctx, system(cell.FilesConfig), &cm); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, system(bucketBlock), &pvc); err != nil {
			t.Fatal(err)
		}
		m, own, err := cell.ReadFiles(&cm)
		if err != nil || m == nil || m.Machine != "m1" {
			t.Fatalf("status %+v %v", m, err)
		}
		return m.Room(own), pvc.Spec.Resources.Requests.Storage().Value() / giB
	}
	if r, size := pass(); r.Limit != 500*giB || r.Used != 150*giB || size != 527 || store.usage[0].Quota != 399*giB || store.usage[1].Quota != 349*giB {
		t.Errorf("by the rule: %+v, volume %d GiB, quotas %+v", r, size, store.usage)
	}
	set := func(v string) {
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(cell.FilesConfig), &cm); err != nil {
			t.Fatal(err)
		}
		cm.Data[cell.FilesLimitKey] = v
		if err := c.Update(ctx, &cm); err != nil {
			t.Fatal(err)
		}
	}
	// Lower than what they take: nothing new, the volume stays.
	set("107374182400")
	if r, size := pass(); r.Free != 0 || size != 527 || store.usage[0].Quota != 100*giB || store.usage[1].Quota != 50*giB {
		t.Errorf("a lower limit: %+v, volume %d GiB, quotas %+v", r, size, store.usage)
	}
	set("644245094400")
	if r, size := pass(); r.Limit != 600*giB || size != 632 {
		t.Errorf("a higher limit: %+v, volume %d GiB", r, size)
	}
	// Paused, it keeps what it measured.
	var cur appsv1.Deployment
	if err := c.Get(ctx, system(bucketBlock), &cur); err != nil {
		t.Fatal(err)
	}
	cur.Status.AvailableReplicas = 0
	if err := c.Status().Update(ctx, &cur); err != nil {
		t.Fatal(err)
	}
	if r, _ := pass(); r.Used != 150*giB {
		t.Errorf("paused: %+v", r)
	}
}
