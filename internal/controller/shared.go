package controller

import (
	"context"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A database of the cell on its own (E-372) is an app without a workload:
// its namespace, database, backups and clients from outside as an app's,
// no route or login. Apps that name it in needs.sharedDatabase use its
// database with its owner's login, so what one creates the others read
// and write.
const (
	sharedName = "cell-shared"
	// sharedOfLabel marks the copy of a shared database's login in a
	// sharer's namespace, with the database's name.
	sharedOfLabel = "cell.internal/shared-of"
)

// installBlock runs a database of the cell on its own.
func (r *AppReconciler) installBlock(ctx context.Context, app *cellv1.App, cfg cell.Config, target *backupTarget) (bool, string, error) {
	objs := append([]client.Object{namespaceObj(app, false)}, grants(app)...)
	if _, err := r.apply(ctx, append(objs, network(app, cellv1.Network{}, nil)...)...); err != nil {
		return false, "", err
	}
	// Who may reach the database follows who shares it, also while the
	// cluster rolls out a change (a placement that shuts an app out).
	if err := r.admitSharers(ctx, app); err != nil {
		return false, "", err
	}
	if target != nil {
		if _, err := r.apply(ctx, backupResources(app, target)...); err != nil {
			return false, "", err
		}
	}
	ready, msg, err := false, "", error(nil)
	if app.MySQL() {
		// The server of an app's own (E-301): its dump goes into the
		// database's backups.
		_, msg, err = r.ensureMySQL(ctx, app)
		ready = msg == ""
	} else {
		ready, msg, err = r.ensureDatabase(ctx, app, target)
	}
	if err != nil || !ready {
		r.condition(app, condDatabase, false, "Waiting", msg)
		return false, cell.PartDatabase.Waits(msg), err
	}
	r.condition(app, condDatabase, true, "Ready", "")
	// Set up and configured for its spec, which a restore waits for: no
	// workload runs.
	r.condition(app, condWorkload, true, "Ready", "a database on its own runs no workload")
	app.Status.WorkloadGeneration = app.Generation
	if err := r.ensureOutside(ctx, app, cfg); err != nil {
		return false, "", err
	}
	return true, "", nil
}

// admitSharers lets the apps that share the block's database reach it,
// and only them; the rule goes with the last of them.
func (r *AppReconciler) admitSharers(ctx context.Context, block *cellv1.App) error {
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return err
	}
	var from []string
	for _, a := range apps.Items {
		if a.Spec.Needs.SharedDatabase == block.Name && a.DeletionTimestamp.IsZero() && placedWith(block, &a) {
			from = append(from, Namespace(a.Name))
		}
	}
	np := &networkingv1.NetworkPolicy{ObjectMeta: meta(block, sharedName)}
	if len(from) == 0 {
		return client.IgnoreNotFound(r.Delete(ctx, np))
	}
	slices.Sort(from)
	pods, port := map[string]string{"cnpg.io/cluster": dbCluster}, int32(postgresPort)
	if block.MySQL() {
		pods, port = map[string]string{labelDatabase: block.Name}, mysqlPort
	}
	np.Spec = networkingv1.NetworkPolicySpec{
		PodSelector: metav1.LabelSelector{MatchLabels: pods},
		PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
		Ingress: []networkingv1.NetworkPolicyIngressRule{{
			From: []networkingv1.NetworkPolicyPeer{{NamespaceSelector: &metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
				{Key: corev1.LabelMetadataName, Operator: metav1.LabelSelectorOpIn, Values: from},
			}}}},
			Ports: []networkingv1.NetworkPolicyPort{{Protocol: ptr(corev1.ProtocolTCP), Port: ptr(intstr.FromInt32(port))}},
		}},
	}
	_, err := r.apply(ctx, np)
	return err
}

// ensureShared gives the app the database it shares: the block's owner
// login in Secret db-credentials of the app's namespace, whatever the
// engine (a cell-mysql Secret there may be a former database's own), and
// the values templates see as {{ .database.* }}. A wait says why not yet.
func (r *AppReconciler) ensureShared(ctx context.Context, app *cellv1.App) (map[string]any, string, error) {
	name := app.Spec.Needs.SharedDatabase
	var block cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &block); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, "database " + name + " is not there", nil
		}
		return nil, "", err
	}
	if !block.Block() || block.Spec.Needs.Database == nil {
		return nil, "app " + name + " is not a database of the cell on its own", nil
	}
	// Its data stays where the database keeps it (E-350): an app that reads
	// it runs there too.
	if !placedWith(&block, app) {
		return nil, fmt.Sprintf("database %s keeps its data %s: the app must run there too (placement)", name, placed(block.Spec.Placement)), r.dropSharedLogin(ctx, Namespace(app.Name))
	}
	if !apimeta.IsStatusConditionTrue(block.Status.Conditions, condDatabase) {
		return nil, "database " + name + " is starting", nil
	}
	owner := dbCredentials
	if block.MySQL() {
		owner = mysqlName
	}
	var login corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: Namespace(name), Name: owner}, &login); err != nil {
		return nil, "", err
	}
	// Applied each pass: a new password of the block reaches its sharers.
	m := meta(app, dbCredentials)
	m.Labels[sharedOfLabel] = name
	if _, err := r.apply(ctx, &corev1.Secret{ObjectMeta: m, Type: corev1.SecretTypeBasicAuth,
		Data: map[string][]byte{"username": login.Data["username"], "password": login.Data["password"]}}); err != nil {
		return nil, "", err
	}
	if block.MySQL() {
		return map[string]any{
			"host": mysqlName + "." + Namespace(name) + ".svc.cluster.local", "port": fmt.Sprint(mysqlPort),
			"name": dbName(&block), "user": string(login.Data["username"]), "secretName": dbCredentials, "scheme": "mysql",
		}, "", nil
	}
	return map[string]any{
		"host": dbCluster + "-rw." + Namespace(name) + ".svc.cluster.local", "port": "5432",
		"name": dbName(&block), "user": dbName(&block), "secretName": dbCredentials, "scheme": "postgresql",
	}, "", nil
}

// sharing wakes the database an app shares, which admits the app, and the
// apps that share a database, which take its login.
func sharing(c client.Client) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []reconcile.Request {
		app, ok := o.(*cellv1.App)
		if !ok {
			return nil
		}
		if name := app.Spec.Needs.SharedDatabase; name != "" {
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
		}
		if !app.Block() {
			return nil
		}
		var apps cellv1.AppList
		if err := c.List(ctx, &apps); err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "list apps that share a database")
			return nil
		}
		var out []reconcile.Request
		for _, a := range apps.Items {
			if a.Spec.Needs.SharedDatabase == app.Name {
				out = append(out, reconcile.Request{NamespacedName: client.ObjectKey{Name: a.Name}})
			}
		}
		return out
	}
}

func placed(p cellv1.Placement) string {
	switch {
	case p.Site != "" && p.Sensitive:
		return "at site " + p.Site + " on trusted machines"
	case p.Site != "":
		return "at site " + p.Site
	}
	return "on trusted machines"
}

// placedWith tells whether app runs where block keeps its data (E-350).
func placedWith(block, app *cellv1.App) bool {
	p := block.Spec.Placement
	return (!p.Sensitive || app.Spec.Placement.Sensitive) && (p.Site == "" || app.Spec.Placement.Site == p.Site)
}

// dropSharedLogin deletes the copy of a shared database's login from
// namespace ns, once its app no longer may use it.
func (r *AppReconciler) dropSharedLogin(ctx context.Context, ns string) error {
	var s corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: dbCredentials}, &s); err != nil {
		return client.IgnoreNotFound(err)
	}
	if s.Labels[sharedOfLabel] == "" {
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, &s, client.Preconditions{UID: &s.UID}))
}
