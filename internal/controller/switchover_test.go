package controller

import (
	"os"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The mover runs only while a company moves over, with room for its mail,
// and leaves nothing behind (E-960).
func TestSwitchover(t *testing.T) {
	ctx := t.Context()
	raw, err := os.ReadFile("../../deploy/base/mover.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var d appsv1.Deployment
	if err := yaml.Unmarshal([]byte(strings.Split(string(raw), "\n---\n")[0]), &d); err != nil || d.Name != cell.Mover || d.Spec.Replicas != nil {
		t.Fatal("an update must not start it:", d.Name, d.Spec.Replicas, err)
	}
	none := int32(0)
	d.Spec.Replicas = &none
	setting := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Switchover}}
	c := fakeClient(healthScheme(), longhornCell(), setting, &d, sized(claim(cell.SystemNamespace, mailStore, "pv-mail", nil), "10Gi"))
	s := &Switchover{Client: c, Reader: c}
	pass := func(data string) (runs bool, mover, mail int64) {
		t.Helper()
		if err := c.Patch(ctx, setting, client.RawPatch("application/merge-patch+json", []byte(`{"data":`+data+`}`))); err != nil {
			t.Fatal(err)
		}
		for range 2 { // the second changes nothing
			if err := s.Sync(ctx); err != nil {
				t.Fatal(err)
			}
		}
		size := func(name string) int64 {
			var v corev1.PersistentVolumeClaim
			if err := c.Get(ctx, system(name), &v); apierrors.IsNotFound(err) {
				return 0
			} else if err != nil {
				t.Fatal(err)
			}
			return v.Spec.Resources.Requests.Storage().Value() / giB
		}
		var now appsv1.Deployment
		if err := c.Get(ctx, system(cell.Mover), &now); err != nil {
			t.Fatal(err)
		}
		return *now.Spec.Replicas == 1, size(cell.Mover), size(mailStore)
	}
	if runs, mover, mail := pass(`{}`); runs || mover != 0 || mail != 10 {
		t.Error("nobody moves:", runs, mover, mail)
	}
	if err := c.Patch(ctx, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Mover}}, client.RawPatch("application/merge-patch+json", []byte(`{"spec":{"replicas":1}}`))); err != nil {
		t.Fatal(err)
	}
	if runs, mover, mail := pass(`{}`); runs || mover != 0 || mail != 10 {
		t.Error("started by hand while nobody moves:", runs, mover, mail)
	}
	if runs, mover, mail := pass(`{"run":"a","mail":"42949672960"}`); !runs || mover != 45 || mail != 60 {
		t.Error("40 GiB of mail:", runs, mover, mail)
	}
	if runs, mover, mail := pass(`{"mail":"85899345920"}`); !runs || mover != 85 || mail != 110 {
		t.Error("more people came along:", runs, mover, mail)
	}
	if runs, mover, mail := pass(`{"run":null,"mail":null}`); runs || mover != 0 || mail != 110 {
		t.Error("over:", runs, mover, mail)
	}
	if runs, mover, mail := pass(`{"run":"b","mail":"0"}`); !runs || mover != 5 || mail != 110 {
		t.Error("another one, files only:", runs, mover, mail)
	}
}
