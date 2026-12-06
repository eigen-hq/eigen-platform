package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin opens an app's database to clients outside the cell (E-370):
// each gets a login of its own, read only unless it writes; the database
// is reached from the mesh on a port the machine does not take, on the
// cell's address only while a client connects from the internet, and it
// closes with its last client.
func TestDatabaseOutside(t *testing.T) {
	ctx := context.Background()
	hostPorts := func(ports string) {
		t.Helper()
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostPortsConfigMap}}
		if err := k8s.Patch(ctx, cm, client.RawPatch(types.MergePatchType, []byte(`{"data":{"address":"10.0.0.5","ports":"`+ports+`"}}`))); err != nil {
			t.Fatal(err)
		}
	}
	hostPorts("tcp/2222 tcp/5432")
	t.Cleanup(func() { hostPorts("tcp/2222 udp/5353") })
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.CredentialsNamespace}}); err != nil && !apierrors.IsAlreadyExists(err) {
		t.Fatal(err)
	}
	clients := func(passwords map[string]string, list map[string]cell.DatabaseClient) {
		t.Helper()
		data := map[string]any{}
		for k, v := range passwords {
			data[k] = []byte(v)
		}
		for _, o := range []client.Object{
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.DatabaseClients}},
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.DatabaseClients}},
		} {
			if _, ok := o.(*corev1.ConfigMap); ok {
				data = map[string]any{}
				for k, c := range list {
					b, _ := json.Marshal(c)
					data[k] = string(b)
				}
			}
			_ = k8s.Delete(ctx, o)
			raw, _ := json.Marshal(map[string]any{"data": data})
			if err := k8s.Create(ctx, o); err != nil {
				t.Fatal(err)
			}
			if err := k8s.Patch(ctx, o, client.RawPatch(types.MergePatchType, raw)); err != nil {
				t.Fatal(err)
			}
		}
	}

	spec := plainSpec("report")
	spec.Needs.Database = &cellv1.Database{Engine: "postgres"}
	if err := k8s.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "report"}, Spec: spec}); err != nil {
		t.Fatal(err)
	}
	ns := "app-report"
	var cluster *unstructured.Unstructured
	eventually(t, func() (err error) { cluster, err = get(ctx, gvkCluster, ns, "db"); return err })
	if hba, _, _ := unstructured.NestedStringSlice(cluster.Object, "spec", "postgresql", "pg_hba"); !slices.Equal(hba, []string{outsideTLS}) {
		t.Errorf("pg_hba %v", hba)
	}
	setReady(t, cluster)
	kubelet(t, ns, "report")

	clients(map[string]string{"report.bi": "pw-bi", "report.etl": "pw-etl"}, map[string]cell.DatabaseClient{
		"report.bi": {}, "report.etl": {Write: true, Public: true},
	})
	role := func(name string) []string {
		t.Helper()
		var roles []string
		eventually(t, func() error {
			u, err := get(ctx, gvkDatabaseRole, ns, name)
			if err != nil {
				return err
			}
			roles, _, _ = unstructured.NestedStringSlice(u.Object, "spec", "inRoles")
			user, _, _ := unstructured.NestedString(u.Object, "spec", "name")
			secret, _, _ := unstructured.NestedString(u.Object, "spec", "passwordSecret", "name")
			reclaim, _, _ := unstructured.NestedString(u.Object, "spec", "databaseRoleReclaimPolicy")
			return holds(user == "outside_"+strings.TrimPrefix(name, "outside-") && secret == name && reclaim == "delete", "role %s: %v", name, u.Object["spec"])
		})
		return roles
	}
	if got := role("outside-bi"); !slices.Equal(got, []string{"pg_read_all_data"}) {
		t.Errorf("bi reads only: %v", got)
	}
	if got := role("outside-etl"); !slices.Equal(got, []string{"pg_read_all_data", "pg_write_all_data"}) {
		t.Errorf("etl writes: %v", got)
	}
	outside := func(want string) *cellv1.OutsideStatus {
		t.Helper()
		var app cellv1.App
		eventually(t, func() error {
			if err := k8s.Get(ctx, client.ObjectKey{Name: "report"}, &app); err != nil {
				return err
			}
			return holds(fmt.Sprintf("%+v", app.Status.Outside) == want, "outside %+v, want %s", app.Status.Outside, want)
		})
		return app.Status.Outside
	}
	// Open once CloudNativePG made the logins.
	outside("&{State:Waiting Message:making the logins of bi, etl Port:5433 Mesh: Public:192.0.2.10}")
	applied := func(names ...string) {
		t.Helper()
		for _, n := range names {
			eventually(t, func() error {
				u, err := get(ctx, gvkDatabaseRole, ns, n)
				if err != nil {
					return err
				}
				_ = unstructured.SetNestedField(u.Object, true, "status", "applied")
				_ = unstructured.SetNestedField(u.Object, u.GetGeneration(), "status", "observedGeneration")
				return k8s.Status().Update(ctx, u)
			})
		}
	}
	applied("outside-bi", "outside-etl")
	var pw corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "outside-bi"}, &pw); err != nil {
		t.Fatal(err)
	}
	if string(pw.Data["username"]) != "outside_bi" || string(pw.Data["password"]) != "pw-bi" || pw.Labels["cnpg.io/reload"] != "true" {
		t.Errorf("bi's secret %v %v", pw.Labels, pw.Data)
	}
	// 5432 is the machine's: the database takes the next port.
	outside("&{State:Open Message: Port:5433 Mesh:cell.mesh.internal Public:192.0.2.10}")
	var svc corev1.Service
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &svc); err != nil {
		t.Fatal(err)
	}
	if p := svc.Spec.Ports; len(p) != 1 || p[0].Port != 5433 || p[0].TargetPort.IntValue() != 5432 ||
		fmt.Sprint(svc.Spec.ExternalIPs) != "[10.0.0.5]" || svc.Spec.Selector["cnpg.io/instanceRole"] != "primary" {
		t.Errorf("service %+v", svc.Spec)
	}
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &networkingv1.NetworkPolicy{}); err != nil {
		t.Errorf("no rule for the internet: %v", err)
	}
	if err := k8s.Get(ctx, system("port-tcp-5433"), &corev1.ConfigMap{}); err != nil {
		t.Errorf("port not reserved: %v", err)
	}

	// The client from the internet goes: its login goes, the database
	// leaves the cell's address and stays in the mesh.
	clients(map[string]string{"report.bi": "pw-bi"}, map[string]cell.DatabaseClient{"report.bi": {}})
	outside("&{State:Open Message: Port:5433 Mesh:cell.mesh.internal Public:}")
	gone(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "outside-etl"}},
		&networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: outsideName}})
	eventually(t, func() error {
		_, err := get(ctx, gvkDatabaseRole, ns, "outside-etl")
		return holds(apierrors.IsNotFound(err), "etl's login stays: %v", err)
	})
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &svc); err != nil || len(svc.Spec.ExternalIPs) != 0 {
		t.Errorf("service on the cell's address: %v %v", err, svc.Spec.ExternalIPs)
	}

	// The last client goes: the database closes and gives up its port.
	clients(nil, nil)
	outside("<nil>")
	gone(t, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: outsideName}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "outside-bi"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "port-tcp-5433"}})

	// Removing the app removes its clients and their passwords, not other
	// apps': one installed again under the name opens only when an admin
	// says so.
	clients(map[string]string{"report.bi": "pw-bi", "other.x": "pw-x"}, map[string]cell.DatabaseClient{"report.bi": {}, "other.x": {}})
	applied("outside-bi")
	outside("&{State:Open Message: Port:5433 Mesh:cell.mesh.internal Public:}")
	if err := k8s.Delete(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "report"}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		var cm corev1.ConfigMap
		var store corev1.Secret
		if err := k8s.Get(ctx, system(cell.DatabaseClients), &cm); err != nil {
			return err
		}
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.DatabaseClients}, &store); err != nil {
			return err
		}
		_, kept := store.Data["other.x"]
		return holds(len(cm.Data) == 1 && cm.Data["other.x"] != "" && len(store.Data) == 1 && kept, "after removal: clients %v, passwords %d", cm.Data, len(store.Data))
	})
	gone(t, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: outsideName}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "port-tcp-5433"}})
}

// The router forwards each opened database on its port, and the mesh lets
// devices reach only those ports of it.
func TestMeshServe(t *testing.T) {
	db := func(ns string, port int32) corev1.Service {
		return corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: outsideName, Namespace: ns},
			Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: port}}}}
	}
	serve, routed, err := meshServe([]corev1.Service{db("app-b", 5433), db("app-a", 5432)})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"TCP":{"5432":{"TCPForward":"cell-outside.app-a.svc.cluster.local:5432"},"5433":{"TCPForward":"cell-outside.app-b.svc.cluster.local:5433"}}}`; serve != want {
		t.Errorf("serve %s", serve)
	}
	policy, err := meshRules("10.0.0.5", nil, routed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(policy, `"tag:cell:5432,5433"`) {
		t.Errorf("policy %s", policy)
	}
	if serve, _, _ := meshServe(nil); serve != `{"TCP":{}}` {
		t.Errorf("no database: %s", serve)
	}
}

func holds(ok bool, format string, args ...any) error {
	if ok {
		return nil
	}
	return fmt.Errorf(format, args...)
}
