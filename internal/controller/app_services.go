package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// placeDatabase notes the machine the app's own database runs on: that of the
// instance that writes, where there are several. The API answers it from
// memory instead of asking for every app's pods. While none runs, the last
// one stays.
func (r *AppReconciler) placeDatabase(ctx context.Context, app *cellv1.App) error {
	if app.Spec.Needs.Database == nil {
		app.Status.DatabaseOn = ""
		return nil
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(Namespace(app.Name))); err != nil {
		return err
	}
	if on := databaseOn(pods.Items); on != "" {
		app.Status.DatabaseOn = on
	}
	return nil
}

func databaseOn(pods []corev1.Pod) string {
	on := ""
	for _, p := range pods {
		_, pg := p.Labels["cnpg.io/cluster"]
		_, my := p.Labels[labelDatabase]
		if !pg && !my || p.Status.Phase != corev1.PodRunning {
			continue
		}
		if on == "" || p.Labels["cnpg.io/instanceRole"] == "primary" {
			on = p.Spec.NodeName
		}
	}
	return on
}

// ensureDatabase creates the app's database cluster once. Afterwards only
// what the platform adds later is patched in: WAL archiving once the cell
// has a backup target, the managed owner role, and waking it up after the
// app was removed; and what the app changes (databaseChanges). A restored
// cluster keeps its recovery bootstrap.
func (r *AppReconciler) ensureDatabase(ctx context.Context, app *cellv1.App, target *backupTarget) (bool, string, error) {
	ns := Namespace(app.Name)
	if _, err := r.ensureSecret(ctx, ns, dbCredentials, corev1.SecretTypeBasicAuth,
		map[string]string{"username": dbName(app), "password": token()}); err != nil {
		return false, "", err
	}
	if _, err := r.apply(ctx, dbQueries(app)); err != nil {
		return false, "", err
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: dbCluster}, cluster)
	if apierrors.IsNotFound(err) {
		archive := ""
		if target != nil && app.Backed() {
			archive = newServerName(r.now(), PostgresImage)
		}
		if err := r.Create(ctx, database(app, archive)); err != nil && !apierrors.IsAlreadyExists(err) {
			return false, "", err
		}
		return false, "creating the database", nil
	}
	if err != nil {
		return false, "", err
	}
	move, err := moveMajor(ctx, apiReader(r.Reader, r), cluster, PostgresImage, r.now())
	if err != nil {
		return false, "", err
	}
	patch, notes := map[string]any{}, map[string]any{}
	drop := func(annotation string) {
		if _, ok := cluster.GetAnnotations()[annotation]; ok {
			notes[annotation] = nil
		}
	}
	maps.Copy(notes, move.notes)
	drop(hibernateKey)
	spec := map[string]any{}
	if move.fresh && serverName(cluster) != "" {
		spec["plugins"] = []any{archiverPlugin(newServerName(r.now(), move.image))}
	}
	if move.arrived && target != nil && app.Backed() && serverName(cluster) != "" {
		if err := r.afterMove(ctx, app.Name, serverName(cluster)); err != nil {
			return false, "", err
		}
	}
	if target != nil && app.Backed() && serverName(cluster) == "" {
		if ok, err := mayArchive(ctx, r, cluster); err != nil {
			return false, "", err
		} else if ok {
			spec["plugins"] = []any{archiverPlugin(newServerName(r.now(), cmp.Or(move.image, PostgresImage)))}
			drop(cell.ArchivePaused)
		}
	}
	if roles, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "managed", "roles"); !sameOwner(roles, app) {
		spec["managed"] = map[string]any{"roles": []any{ownerRole(app)}}
	}
	// CloudNativePG fills in the rest of monitoring: only the queries count.
	if q, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap"); !equality.Semantic.DeepEqual(q, dbQueriesMonitoring()["customQueriesConfigMap"]) {
		spec["monitoring"] = dbQueriesMonitoring()
	}
	if cur, _, _ := unstructured.NestedString(cluster.Object, "spec", "imageName"); cur != move.image {
		spec["imageName"] = move.image
	}
	databaseChanges(cluster, app, spec)
	if len(spec) > 0 {
		patch["spec"] = spec
	}
	if len(notes) > 0 {
		patch["metadata"] = map[string]any{"annotations": notes}
	}
	if len(patch) > 0 {
		raw, err := json.Marshal(patch)
		if err != nil {
			return false, "", err
		}
		if err := r.Patch(ctx, cluster, client.RawPatch(types.MergePatchType, raw)); err != nil {
			return false, "", err
		}
	}
	if err := growClaims(ctx, r, r, cluster); err != nil {
		return false, "", err
	}
	if cell.RanFull(cluster) {
		if why := roomNotOurs(app); why != "" {
			return false, cell.DatabaseFull + ", and gets no more by itself because " + why + "; give its database more room and it starts again", nil
		}
		return false, health.StoppedFull(ctx, apiReader(r.Reader, r)), nil
	}
	return readyCondition(cluster)
}

// sameOwner is whether the cluster's managed roles are the owner role as
// the platform declares it.
func sameOwner(roles []any, app *cellv1.App) bool {
	if len(roles) != 1 {
		return false
	}
	role, _ := roles[0].(map[string]any)
	want := ownerRole(app)
	return role["name"] == want["name"] && equality.Semantic.DeepEqual(role["inRoles"], want["inRoles"])
}

// databaseChanges adds to the merge patch spec what the app asks of its
// database cluster and the cluster lacks: more room (it only grows,
// E-383), other memory, the app's placement (E-350), its settings, and how it
// stops and leads. The rest of the cluster stays as created.
func databaseChanges(cluster *unstructured.Unstructured, app *cellv1.App, spec map[string]any) {
	want := database(app, "").Object["spec"].(map[string]any)
	room := app.Spec.Needs.Database.Room()
	cur, _, _ := unstructured.NestedString(cluster.Object, "spec", "storage", "size")
	if q, err := resource.ParseQuantity(cur); err != nil || room.Cmp(q) > 0 {
		spec["storage"] = map[string]any{"size": room.String()}
	}
	// An empty resources is what the cluster holds when none were set.
	res, _, _ := unstructured.NestedMap(cluster.Object, "spec", "resources")
	if len(res) == 0 {
		res = nil
	}
	if wantRes, _ := want["resources"].(map[string]any); !sameValues(res, wantRes) {
		spec["resources"] = wantRes // nil removes them
		// Other memory restarts the database anyway: one of before E-1123
		// takes the quicker check along.
		spec["probes"] = want["probes"]
	}
	// None restarts the database: it reads its settings anew, takes the
	// lease's times with its next start, and reads how long to wait when it
	// stops.
	have, _, _ := unstructured.NestedMap(cluster.Object, "spec")
	for _, k := range []string{"postgresql", "primaryLease", "smartShutdownTimeout"} {
		if !hasAll(have[k], want[k]) {
			spec[k] = want[k]
		}
	}
	na, _, _ := unstructured.NestedMap(cluster.Object, "spec", "affinity", "nodeAffinity")
	if wantNA := nodeAffinity(app); !sameValues(na, wantNA) {
		// Replaced as a whole: a merge patch would keep a required term the
		// app no longer has.
		patch := map[string]any{"requiredDuringSchedulingIgnoredDuringExecution": nil, "preferredDuringSchedulingIgnoredDuringExecution": nil}
		maps.Copy(patch, wantNA)
		spec["affinity"] = map[string]any{"nodeAffinity": patch}
	}
}

// sameValues reports whether a and b encode to the same JSON value.
func sameValues(a, b map[string]any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && sameJSON(x, y)
}

// ensureCache runs the app's cache until it answers, or removes one the app
// no longer needs (its password stays, like generated secrets).
func (r *AppReconciler) ensureCache(ctx context.Context, app *cellv1.App) (bool, string, error) {
	ns := Namespace(app.Name)
	if app.Spec.Needs.Cache == nil {
		// Each pass deletes both, so nothing is left whatever went wrong
		// before. ponytail: two deletes per pass that mostly find nothing.
		key := metav1.ObjectMeta{Namespace: ns, Name: cacheName}
		for _, o := range []client.Object{&corev1.Service{ObjectMeta: key}, &appsv1.Deployment{ObjectMeta: key}} {
			if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
				return false, "", err
			}
		}
		return true, "", nil
	}
	if _, err := r.ensureSecret(ctx, ns, cacheName, corev1.SecretTypeOpaque, map[string]string{"password": token()}); err != nil {
		return false, "", err
	}
	applied, err := r.apply(ctx, cacheWorkload(app)...)
	if err != nil {
		return false, "", err
	}
	var d appsv1.Deployment
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(applied, "Deployment").Object, &d); err != nil {
		return false, "", err
	}
	if !rolledOut(&d) {
		return false, "starting", nil
	}
	return true, "", nil
}

// ensureConnector runs the connector that brings the app's content into
// Knowledge (E-479), or removes one that is off. The app waits for neither:
// its page says when the connector stops.
func (r *AppReconciler) ensureConnector(ctx context.Context, app *cellv1.App, data map[string]any, address string) error {
	if !app.Connected() || ConnectorImage == "" {
		// ponytail: three deletes per pass that mostly find nothing, as for
		// the cache.
		key := metav1.ObjectMeta{Namespace: Namespace(app.Name), Name: cell.Connector}
		for _, o := range []client.Object{&corev1.Service{ObjectMeta: key}, &appsv1.Deployment{ObjectMeta: key}, &networkingv1.NetworkPolicy{ObjectMeta: key}} {
			if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
				return err
			}
		}
		return nil
	}
	if app.Reads() {
		return nil // ensureReader, once its database and the app run
	}
	url, err := serviceURL(app, data, "")
	if err != nil {
		return err
	}
	_, err = r.apply(ctx, connectorWorkload(app, url, address)...)
	return err
}

// serviceName is the app's own Service: access.service rendered with data,
// or the app's name.
func serviceName(app *cellv1.App, data map[string]any) (string, error) {
	if app.Spec.Access.Service == "" {
		return app.Name, nil
	}
	svc, err := cell.Render(app.Spec.Access.Service, data)
	if err != nil {
		return "", err
	}
	return svc, cellv1.CheckServiceName(svc)
}

// serviceURL is path on the app's own Service and access.port, as the
// platform reaches it inside the cell.
func serviceURL(app *cellv1.App, data map[string]any, path string) (string, error) {
	svc, err := serviceName(app, data)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", svc, Namespace(app.Name), app.Spec.Access.Port, path), nil
}
