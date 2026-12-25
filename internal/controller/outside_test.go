package controller

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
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
		setDatabaseClients(t, passwords, list)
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
	outside("&{State:Waiting Message:making the accesses of bi, etl Port:5433 Mesh: Public:192.0.2.10}")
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
	// Then once the PgBouncer in front of it runs, which admits only the
	// clients' logins (E-429).
	outside("&{State:Waiting Message:almost there: the door that lets in only these accesses is starting Port:5433 Mesh: Public:192.0.2.10}")
	pool := func(want ...string) {
		t.Helper()
		eventually(t, func() error {
			u, err := get(ctx, gvkPooler, ns, outsidePooler)
			if err != nil {
				return err
			}
			hba, _, _ := unstructured.NestedStringSlice(u.Object, "spec", "pgbouncer", "pg_hba")
			cluster, _, _ := unstructured.NestedString(u.Object, "spec", "cluster", "name")
			tls, _, _ := unstructured.NestedString(u.Object, "spec", "pgbouncer", "parameters", "client_tls_sslmode")
			return holds(slices.Equal(hba, append(want, "host all all 0.0.0.0/0 reject", "host all all ::/0 reject")) && cluster == "db" && tls == "require", "pooler %v", u.Object["spec"])
		})
	}
	pool("hostssl all outside_bi,outside_etl 0.0.0.0/0 scram-sha-256", "hostssl all outside_bi,outside_etl ::/0 scram-sha-256")
	poolerUp(t, ns)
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
		fmt.Sprint(svc.Spec.ExternalIPs) != "[10.0.0.5]" || fmt.Sprint(svc.Spec.Selector) != "map[cnpg.io/poolerName:"+outsidePooler+"]" {
		t.Errorf("service %+v", svc.Spec)
	}
	var np networkingv1.NetworkPolicy
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &np); err != nil ||
		fmt.Sprint(np.Spec.PodSelector.MatchLabels) != "map[cnpg.io/poolerName:"+outsidePooler+"]" || np.Spec.Ingress[0].Ports[0].Port.IntValue() != postgresPort {
		t.Errorf("rule for the internet %+v: %v", np.Spec, err)
	}
	if err := k8s.Get(ctx, system("port-tcp-5433"), &corev1.ConfigMap{}); err != nil {
		t.Errorf("port not reserved: %v", err)
	}

	// The client from the internet goes: its login goes, the database
	// leaves the cell's address and stays in the mesh.
	clients(map[string]string{"report.bi": "pw-bi"}, map[string]cell.DatabaseClient{"report.bi": {}})
	outside("&{State:Open Message: Port:5433 Mesh:cell.mesh.internal Public:}")
	pool("hostssl all outside_bi 0.0.0.0/0 scram-sha-256", "hostssl all outside_bi ::/0 scram-sha-256")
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
	eventually(t, func() error {
		_, err := get(ctx, gvkPooler, ns, outsidePooler)
		return holds(apierrors.IsNotFound(err), "the pooler stays: %v", err)
	})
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

// poolerUp plays CloudNativePG running the PgBouncer of a Postgres opened
// to clients outside the cell.
func poolerUp(t *testing.T, ns string) {
	t.Helper()
	labels := map[string]string{"cnpg.io/poolerName": outsidePooler}
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: outsidePooler}, Spec: appsv1.DeploymentSpec{
		Selector: &metav1.LabelSelector{MatchLabels: labels},
		Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "pgbouncer", Image: "pgbouncer"}}}},
	}}
	if err := k8s.Create(context.Background(), d); err != nil && !apierrors.IsAlreadyExists(err) {
		t.Fatal(err)
	}
	kubelet(t, ns, outsidePooler)
}

// setDatabaseClients writes the clients outside the cell and their
// passwords as the API does.
func setDatabaseClients(t *testing.T, passwords map[string]string, list map[string]cell.DatabaseClient) {
	t.Helper()
	ctx := context.Background()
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

// A MariaDB or MySQL opens to clients outside the cell like a PostgreSQL
// (E-418): the operator makes the server's logins itself, the database is
// reached on a port from 3306, and its last client closes it and takes
// every login along.
func TestDatabaseOutsideMySQL(t *testing.T) {
	ctx := context.Background()
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostPortsConfigMap}}
	hostPorts := func(ports string) {
		t.Helper()
		if err := k8s.Patch(ctx, cm, client.RawPatch(types.MergePatchType, []byte(`{"data":{"address":"10.0.0.5","ports":"`+ports+`"}}`))); err != nil {
			t.Fatal(err)
		}
	}
	hostPorts("tcp/2222 tcp/3306")
	t.Cleanup(func() { hostPorts("tcp/2222 udp/5353") })
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.CredentialsNamespace}}); err != nil && !apierrors.IsAlreadyExists(err) {
		t.Fatal(err)
	}
	spec := plainSpec("crm")
	spec.Needs.Database = &cellv1.Database{Engine: "mysql"}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, app)
	ns, addr := "app-crm", "cell-mysql.app-crm.svc.cluster.local:3306"
	kubelet(t, ns, mysqlName)
	kubelet(t, ns, "crm")
	logins := func(want string) {
		t.Helper()
		eventually(t, func() error {
			got, _ := madeLogins.Load(addr)
			return holds(fmt.Sprint(got) == want, "logins %v, want %s", got, want)
		})
	}
	// The server's logins match the clients even before the first one.
	logins("map[]")
	setDatabaseClients(t, map[string]string{"crm.bi": "pwbi", "crm.etl": "pwetl"}, map[string]cell.DatabaseClient{"crm.bi": {}, "crm.etl": {Write: true, Public: true}})
	logins("map[outside_bi:{pwbi false} outside_etl:{pwetl true}]")
	eventually(t, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKey{Name: "crm"}, &a); err != nil {
			return err
		}
		// 3306 is the machine's: the database takes the next port.
		return holds(fmt.Sprintf("%+v", a.Status.Outside) == "&{State:Open Message: Port:3307 Mesh:cell.mesh.internal Public:192.0.2.10}", "outside %+v", a.Status.Outside)
	})
	var svc corev1.Service
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &svc); err != nil {
		t.Fatal(err)
	}
	// The relay in the server's pod, where only the clients' logins exist.
	if p := svc.Spec.Ports; len(p) != 1 || p[0].Port != 3307 || p[0].TargetPort.IntValue() != mysqlOutsidePort || svc.Spec.Selector[labelDatabase] != "crm" {
		t.Errorf("service %+v", svc.Spec)
	}
	var np networkingv1.NetworkPolicy
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &np); err != nil || np.Spec.PodSelector.MatchLabels[labelDatabase] != "crm" ||
		np.Spec.Ingress[0].Ports[0].Port.IntValue() != mysqlOutsidePort {
		t.Errorf("rule for the internet %+v: %v", np.Spec, err)
	}
	if _, err := get(ctx, gvkDatabaseRole, ns, "outside-bi"); !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err) {
		t.Errorf("a MySQL got a CloudNativePG role: %v", err)
	}

	// The last client goes: its login with it, the port too.
	setDatabaseClients(t, nil, nil)
	logins("map[]")
	gone(t, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: outsideName}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "port-tcp-3307"}})
}

// A server that takes the call and never says a word holds the other apps up
// for a moment, not for good (E-1244).
func TestSilentMySQL(t *testing.T) {
	web := httptest.NewTLSServer(nil) // for its certificate
	defer web.Close()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: web.Certificate().Raw})
	silent, err := net.Listen("tcp", "127.0.0.1:0") // the kernel takes the call
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	mysqlPatience = 200 * time.Millisecond
	defer func() { mysqlPatience = 30 * time.Second }()
	ended := make(chan error, 1)
	go func() { ended <- syncMySQLLogins(t.Context(), silent.Addr().String(), "pw", cert, "app", nil) }()
	select {
	case err := <-ended:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("a silent server: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("still waiting for a server that says nothing")
	}
}

// A personal app's database opens to its owner's devices (E-431): the
// Service names the owner for the mesh's rule, and a client marked public
// still never puts it on the cell's address.
func TestDatabaseOutsidePersonal(t *testing.T) {
	ctx := context.Background()
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.CredentialsNamespace}}); err != nil && !apierrors.IsAlreadyExists(err) {
		t.Fatal(err)
	}
	spec := plainSpec("jotter")
	spec.Owner = "ada"
	spec.Access.Auth.Mode = "proxy"
	spec.Needs.Database = &cellv1.Database{Engine: "postgres"}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "jotter"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	// Removing a personal app waits on what envtest does not run.
	t.Cleanup(func() { _ = k8s.Delete(ctx, app) })
	ns := "app-jotter"
	var cluster *unstructured.Unstructured
	eventually(t, func() (err error) { cluster, err = get(ctx, gvkCluster, ns, "db"); return err })
	setReady(t, cluster)
	kubelet(t, ns, "jotter")
	setDatabaseClients(t, map[string]string{"jotter.laptop": "pw"}, map[string]cell.DatabaseClient{"jotter.laptop": {Public: true}})
	t.Cleanup(func() { setDatabaseClients(t, nil, nil) })
	var svc corev1.Service
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &svc); err != nil {
			return err
		}
		return holds(svc.Annotations[outsideOwner] == "ada" && len(svc.Spec.ExternalIPs) == 0, "service %v %v", svc.Annotations, svc.Spec.ExternalIPs)
	})
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: outsideName}, &networkingv1.NetworkPolicy{}); !apierrors.IsNotFound(err) {
		t.Errorf("a personal database open to the internet: %v", err)
	}
	if _, err := get(ctx, gvkDatabaseRole, ns, "outside-laptop"); err != nil {
		t.Errorf("no login for the owner's client: %v", err)
	}
}

// The router forwards each opened database on its port, and the mesh lets
// devices reach only those ports of it.
func TestMeshServe(t *testing.T) {
	db := func(ns string, port int32) corev1.Service {
		return corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: outsideName, Namespace: ns},
			Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: port}}}}
	}
	mine := db("app-c", 5434)
	mine.Annotations = map[string]string{outsideOwner: "ada"}
	serve, routed, err := meshServe([]corev1.Service{db("app-b", 5433), db("app-a", 5432), mine})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"TCP":{"5432":{"TCPForward":"cell-outside.app-a.svc.cluster.local:5432"},"5433":{"TCPForward":"cell-outside.app-b.svc.cluster.local:5433"},"5434":{"TCPForward":"cell-outside.app-c.svc.cluster.local:5434"}}}`; serve != want {
		t.Errorf("serve %s", serve)
	}
	policy, err := meshRules([]string{"10.0.0.5"}, nil, routed)
	if err != nil {
		t.Fatal(err)
	}
	// A personal app's database: its owner's devices only (E-431).
	if !strings.Contains(policy, `"tag:cell:5432,5433"`) || !strings.Contains(policy, `"src": [
        "ada@"
      ],
      "proto": "tcp",
      "dst": [
        "tag:cell:5434"`) {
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
