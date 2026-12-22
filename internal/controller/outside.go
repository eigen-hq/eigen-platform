package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Clients outside the cell reach an app's database (E-370, E-418): each
// with a login of its own (for Postgres a CloudNativePG DatabaseRole, for
// MariaDB and MySQL one the operator makes as root; read only unless it
// writes), devices in the mesh through the mesh's router at
// cell.mesh.internal, and the internet on the cell's address only while a
// client that connects from there is listed. The port admits only those
// logins (E-429): for Postgres CloudNativePG's PgBouncer in front of the
// server, for MariaDB and MySQL a relay in the server's pod.
const (
	// outsideLabel marks the objects that open an app's database: the
	// Service (value database), a client's Secret and DatabaseRole (value:
	// the client).
	outsideLabel = "cell.internal/outside"
	// outsideOfLabel names the app that reserved the database's port.
	outsideOfLabel = "cell.internal/outside-of"
	outsideName    = "cell-outside"
	// outsideOwner on a personal app's Service names the person whose
	// devices alone reach its database in the mesh (E-431).
	outsideOwner = "cell.internal/outside-owner"
	// outsidePooler is the PgBouncer the Postgres port leads to (E-429).
	// CloudNativePG names its Deployment and Service after it.
	outsidePooler = "cell-outside-pool"
	postgresPort  = 5432
	// outsidePorts is how many ports from the engine's own (5432, 3306)
	// the cell tries for its databases.
	outsidePorts = 100
)

// outsideClients are the clients of app's database, none for a copy's,
// which the cell never opens. A personal app's open to its owner's devices
// (E-431).
func (r *AppReconciler) outsideClients(ctx context.Context, app *cellv1.App) (map[string]cell.DatabaseClient, error) {
	if app.Spec.Needs.Database == nil || app.Spec.CopyOf != nil {
		return nil, nil
	}
	var cm corev1.ConfigMap
	if err := r.Get(ctx, system(cell.DatabaseClients), &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	return cell.DatabaseClientsOf(cm.Data, app.Name), nil
}

// ensureOutside opens the app's database to its clients outside the cell
// and closes it once none is left; app.Status.Outside says where they
// connect.
func (r *AppReconciler) ensureOutside(ctx context.Context, app *cellv1.App, cfg cell.Config) error {
	clients, err := r.outsideClients(ctx, app)
	if err != nil {
		return err
	}
	var store corev1.Secret
	if len(clients) > 0 {
		if err := r.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.DatabaseClients}, &store); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	// A MariaDB or MySQL server keeps no login no client names, also one an
	// earlier install left on its volume; a copy's is the original's.
	mysqlLogins := func() error {
		if !app.MySQL() || app.Spec.CopyOf != nil {
			return nil
		}
		return r.syncMySQLOutside(ctx, app, clients, &store)
	}
	if len(clients) == 0 {
		app.Status.Outside = nil
		if err := r.closeOutside(ctx, app, nil); err != nil {
			return err
		}
		return mysqlLogins()
	}
	if err := mysqlLogins(); err != nil {
		return err
	}
	keep := map[string]bool{}
	var objs []client.Object
	var users []string
	public := false
	for _, name := range slices.Sorted(maps.Keys(clients)) {
		c := clients[name]
		password := store.Data[cell.DatabaseClientKey(app.Name, name)]
		if len(password) == 0 {
			continue // the API writes it first: none means it was removed
		}
		// A personal app's database never answers on the internet (E-431).
		public = public || (c.Public && app.Spec.Owner == "")
		if app.MySQL() {
			continue
		}
		obj, user := "outside-"+name, cell.DatabaseClientUser(name)
		keep[obj] = true
		users = append(users, user)
		m := meta(app, obj)
		m.Labels[outsideLabel] = name
		roleLabels := toAny(m.Labels)
		// CloudNativePG reads a changed password only from a Secret so labeled.
		m.Labels["cnpg.io/reload"] = "true"
		inRoles := []any{"pg_read_all_data"}
		if c.Write {
			inRoles = append(inRoles, "pg_write_all_data")
		}
		objs = append(objs,
			&corev1.Secret{ObjectMeta: m, Type: corev1.SecretTypeBasicAuth, Data: map[string][]byte{"username": []byte(user), "password": password}},
			&unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "postgresql.cnpg.io/v1", "kind": "DatabaseRole",
				"metadata": map[string]any{"name": obj, "namespace": Namespace(app.Name), "labels": roleLabels},
				"spec": map[string]any{
					"cluster": map[string]any{"name": dbCluster}, "name": user, "login": true, "inRoles": inRoles,
					"passwordSecret": map[string]any{"name": obj},
					// Removing the client drops its login; it owns nothing, as
					// it only reads and writes the app's tables.
					"databaseRoleReclaimPolicy": "delete",
					"comment":                   "client outside the cell (E-370), added by " + c.By,
				},
			}})
	}
	st, err := r.outsidePort(ctx, app, cfg)
	if err != nil || st.Port == 0 {
		app.Status.Outside = &st
		return err
	}
	m := meta(app, outsideName)
	m.Labels[outsideLabel] = "database"
	if app.Spec.Owner != "" {
		m.Annotations = map[string]string{outsideOwner: app.Spec.Owner}
	}
	pods, port, portName := map[string]string{"cnpg.io/poolerName": outsidePooler}, int32(postgresPort), "postgres"
	if app.MySQL() {
		pods, port, portName = map[string]string{labelDatabase: app.Name}, mysqlOutsidePort, "mysql"
	} else {
		objs = append(objs, outsidePool(app, users))
		keep[outsidePooler] = true
	}
	svc := &corev1.Service{ObjectMeta: m, Spec: corev1.ServiceSpec{
		Selector: pods,
		Ports:    []corev1.ServicePort{{Name: portName, Port: st.Port, TargetPort: intstr.FromInt32(port)}},
	}}
	if public && cfg.Address != "" {
		svc.Spec.ExternalIPs = []string{cfg.Address}
		st.Public = cfg.PublicAddress
		// Traffic from the internet arrives from any source: the namespace
		// admits only the cell.
		objs = append(objs, &networkingv1.NetworkPolicy{ObjectMeta: m, Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{MatchLabels: pods},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{Ports: []networkingv1.NetworkPolicyPort{
				{Protocol: ptr(corev1.ProtocolTCP), Port: ptr(intstr.FromInt32(port))},
			}}},
		}})
		keep[outsideName+"/rule"] = true
	}
	keep[outsideName] = true
	applied, err := r.apply(ctx, append(objs, svc)...)
	if err != nil {
		return err
	}
	// A client connects once CloudNativePG made its login: until then the
	// database says so instead of Open.
	var making []string
	for _, u := range applied {
		done, _, _ := unstructured.NestedBool(u.Object, "status", "applied")
		seen, _, _ := unstructured.NestedInt64(u.Object, "status", "observedGeneration")
		if u.GetKind() == "DatabaseRole" && (!done || seen < u.GetGeneration()) {
			making = append(making, strings.TrimPrefix(u.GetName(), "outside-"))
		}
	}
	if err := r.closeOutside(ctx, app, keep); err != nil {
		return err
	}
	// The entry runs: the pooler, or the server's pod with its relay.
	entry := outsidePooler
	if app.MySQL() {
		entry = mysqlName
	}
	var d appsv1.Deployment
	err = r.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: entry}, &d)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	starting := err != nil || d.Status.ReadyReplicas == 0 || (app.MySQL() && !rolledOut(&d))
	if len(making) > 0 {
		st.State, st.Message = cellv1.PortWaiting, "making the accesses of "+strings.Join(making, ", ")
	} else if starting {
		st.State, st.Message = cellv1.PortWaiting, "almost there: the door that lets in only these accesses is starting"
	} else if cfg.Address == "" {
		st.State, st.Message = cellv1.PortInternal, fmt.Sprintf("the cell has no outside address and no mesh: reached inside it at %s.%s:%d", outsideName, Namespace(app.Name), st.Port)
	} else {
		st.State, st.Mesh = cellv1.PortOpen, cell.MeshHost
	}
	app.Status.Outside = &st
	return nil
}

// PoolerImage is CloudNativePG's PgBouncer image, set once at start from
// PGBOUNCER_IMAGE (pinned by digest, E-76); empty keeps CloudNativePG's.
var PoolerImage string

// outsidePool is the PgBouncer in front of the app's Postgres for clients
// outside the cell (E-429): it admits their logins with TLS and refuses
// every other, the owner and CloudNativePG's own included, before
// CloudNativePG's rules that admit any login.
func outsidePool(app *cellv1.App, users []string) *unstructured.Unstructured {
	var hba []any
	if len(users) > 0 {
		list := strings.Join(users, ",")
		hba = append(hba, "hostssl all "+list+" 0.0.0.0/0 scram-sha-256", "hostssl all "+list+" ::/0 scram-sha-256")
	}
	hba = append(hba, "host all all 0.0.0.0/0 reject", "host all all ::/0 reject")
	// A session per client, as BI tools and psql hold prepared statements.
	// TLS from every client before its login, so a tool without it hears
	// "SSL required", not only "login rejected".
	bouncer := map[string]any{"poolMode": "session", "pg_hba": hba, "parameters": map[string]any{"client_tls_sslmode": "require"}}
	if PoolerImage != "" {
		bouncer["image"] = PoolerImage
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Pooler",
		"metadata": map[string]any{"name": outsidePooler, "namespace": Namespace(app.Name), "labels": toAny(meta(app, outsidePooler).Labels)},
		"spec": map[string]any{
			"cluster": map[string]any{"name": dbCluster}, "instances": int64(1), "type": "rw", "pgbouncer": bouncer,
			// Where the app keeps its data: the clients' data passes it.
			"template": map[string]any{"spec": map[string]any{"containers": []any{}, "affinity": map[string]any{"nodeAffinity": nodeAffinity(app)}}},
		},
	}}
}

// outsidePort is the port the app's database holds for its clients: the
// one it reserved, else the first from the engine's own (5432, 3306) that
// no app, port or the machine holds on the cell's address. Port 0 says why
// there is none yet.
func (r *AppReconciler) outsidePort(ctx context.Context, app *cellv1.App, cfg cell.Config) (cellv1.OutsideStatus, error) {
	var held corev1.ConfigMapList
	if err := r.List(ctx, &held, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{outsideOfLabel: app.Name}); err != nil {
		return cellv1.OutsideStatus{}, err
	}
	for _, cm := range held.Items {
		var n int32
		if _, err := fmt.Sscanf(cm.Name, "port-tcp-%d", &n); err == nil {
			return cellv1.OutsideStatus{Port: n}, nil
		}
	}
	hostHolds, err := r.hostPorts(ctx, cfg)
	if err != nil {
		return cellv1.OutsideStatus{}, err
	}
	first := int32(postgresPort)
	if app.MySQL() {
		first = mysqlPort
	}
	for n := first; n < first+outsidePorts; n++ {
		p := cellv1.Port{Name: "database", Port: n, Protocol: corev1.ProtocolTCP}
		if st, holds := hostHolds(p); holds {
			if st.State == cellv1.PortWaiting {
				return cellv1.OutsideStatus{State: st.State, Message: st.Message}, nil
			}
			continue
		}
		taken, err := r.reserve(ctx, app, portReservation(p), outsideOfLabel, fmt.Sprintf("port %d/tcp", n))
		if err != nil {
			return cellv1.OutsideStatus{}, err
		}
		if taken == "" {
			return cellv1.OutsideStatus{Port: n}, nil
		}
	}
	return cellv1.OutsideStatus{State: cellv1.PortBlocked, Message: fmt.Sprintf("ports %d to %d are all taken", first, first+outsidePorts-1)}, nil
}

// closeOutside deletes what opens the app's database but keep (none: all,
// and its port goes too). A client's login goes before its Secret.
func (r *AppReconciler) closeOutside(ctx context.Context, app *cellv1.App, keep map[string]bool) error {
	ns := client.InNamespace(Namespace(app.Name))
	var secrets corev1.SecretList
	if err := r.List(ctx, &secrets, ns, client.HasLabels{outsideLabel}); err != nil {
		return err
	}
	for i := range secrets.Items {
		s := &secrets.Items[i]
		if keep[s.Name] {
			continue
		}
		role := &unstructured.Unstructured{}
		role.SetGroupVersionKind(gvkDatabaseRole)
		role.SetNamespace(s.Namespace)
		role.SetName(s.Name)
		if err := r.Delete(ctx, role); client.IgnoreNotFound(err) != nil && !apimeta.IsNoMatchError(err) {
			return err
		}
		if err := r.Delete(ctx, s); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	// Only a Postgres has one; an app without clients asks no more.
	if !keep[outsidePooler] && (keep != nil || (app.Spec.Needs.Database != nil && !app.MySQL())) {
		pool := &unstructured.Unstructured{}
		pool.SetGroupVersionKind(gvkPooler)
		pool.SetNamespace(Namespace(app.Name))
		pool.SetName(outsidePooler)
		if err := r.Delete(ctx, pool); client.IgnoreNotFound(err) != nil && !apimeta.IsNoMatchError(err) {
			return err
		}
	}
	if !keep[outsideName+"/rule"] {
		np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(app.Name), Name: outsideName}}
		if err := r.Delete(ctx, np); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	if keep[outsideName] {
		return nil
	}
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(app.Name), Name: outsideName}}
	if err := r.Delete(ctx, svc); client.IgnoreNotFound(err) != nil {
		return err
	}
	return r.release(ctx, outsideOfLabel, app.Name)
}

// outsideApps wakes the apps named in ConfigMap DatabaseClients; an app
// whose last client went is not named and closes at its next pass.
func outsideApps(_ context.Context, o client.Object) []reconcile.Request {
	cm, ok := o.(*corev1.ConfigMap)
	if !ok {
		return nil
	}
	apps := map[string]bool{}
	for k := range cm.Data {
		if app, _, ok := strings.Cut(k, "."); ok {
			apps[app] = true
		}
	}
	var out []reconcile.Request
	for app := range apps {
		out = append(out, reconcile.Request{NamespacedName: client.ObjectKey{Name: app}})
	}
	return out
}

// dropOutsideClients removes a removed app's clients and their passwords.
func (r *AppReconciler) dropOutsideClients(ctx context.Context, app *cellv1.App) error {
	var cm corev1.ConfigMap
	if err := r.Get(ctx, system(cell.DatabaseClients), &cm); client.IgnoreNotFound(err) != nil {
		return err
	}
	var store corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.DatabaseClients}, &store); client.IgnoreNotFound(err) != nil {
		return err
	}
	gone := map[string]any{}
	for name := range cell.DatabaseClientsOf(cm.Data, app.Name) {
		gone[cell.DatabaseClientKey(app.Name, name)] = nil
	}
	if len(gone) > 0 {
		patch, err := json.Marshal(map[string]any{"data": gone})
		if err != nil {
			return err
		}
		if err := r.Patch(ctx, &cm, client.RawPatch(types.MergePatchType, patch)); err != nil {
			return err
		}
	}
	// The operator may update the credentials, not patch them.
	n := len(store.Data)
	maps.DeleteFunc(store.Data, func(k string, _ []byte) bool {
		name, ok := strings.CutPrefix(k, app.Name+".")
		return ok && !strings.Contains(name, ".")
	})
	if len(store.Data) == n {
		return nil
	}
	return r.Update(ctx, &store)
}
