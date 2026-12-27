package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// endMail takes the app's mail login along with it (E-341). One that never got
// any does not wait for a server that sleeps: nothing would start it (E-1243).
func (r *AppReconciler) endMail(ctx context.Context, app *cellv1.App) error {
	if !mailSends(app) {
		return nil
	}
	if app.Status.Mail == nil {
		if asleep, err := r.mailSleeps(ctx); err != nil || asleep {
			return err
		}
	}
	return r.removeMail(ctx, app)
}

// remove deletes the running parts of an app and its login client but keeps
// its data: volumes stay, the database is hibernated, and the namespace is
// marked as retained. Installing the app again picks the data up. An app
// that never got its namespace has nothing in one to remove or keep. A
// personal app or a copy takes its namespace and bucket along.
func (r *AppReconciler) remove(ctx context.Context, app *cellv1.App, hasNamespace bool) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(app, finalizer) {
		return ctrl.Result{}, nil
	}
	if app.Status.Phase != cellv1.PhaseRemoving {
		app.Status.Phase = cellv1.PhaseRemoving
		if err := r.Status().Update(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
	}
	// A running restore or change finishes first: a restore may be writing
	// the volumes, and a reinstall must not start on them meanwhile (the
	// app's name stays taken until removal is done).
	if holder := app.Annotations[lockKey]; holder != "" {
		active, err := operationActive(ctx, r, holder)
		if err != nil {
			return ctrl.Result{}, err
		}
		if active {
			before := app.Status.DeepCopy()
			r.condition(app, condReady, false, "Removing", "waiting for "+holder+" to end")
			return ctrl.Result{RequeueAfter: 5 * time.Second}, r.updateStatus(ctx, app, before)
		}
	}
	// Its ports close first: nothing else of the removal holds them up.
	if hasNamespace {
		if _, err := r.closePorts(ctx, app, nil); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.closeOutside(ctx, app, nil); err != nil {
			return ctrl.Result{}, err
		}
	}
	// Its clients outside the cell go with it (E-370): an app installed
	// again under the name opens its database only when an admin says so.
	if err := r.dropOutsideClients(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Identity.Delete(ctx, app.Name); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Identity.Delete(ctx, setupClient(app)); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.endMail(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	for _, c := range app.Status.Clients {
		if err := r.Identity.Delete(ctx, c.ClientID); err != nil {
			return ctrl.Result{}, err
		}
	}
	for _, c := range app.Spec.Access.Clients {
		if err := r.Identity.Delete(ctx, nativeClient(app, c.Name)); err != nil {
			return ctrl.Result{}, err
		}
	}
	// What people entered goes with the app, not to a later one of its name.
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(app.Name, app.Spec.Owner)}}
	if err := r.Delete(ctx, store); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	r.loginSynced.Delete(app.Name)
	ns := Namespace(app.Name)
	// A personal app or a copy reads its namespace's real state: on the
	// pass after it went, hasNamespace is false already.
	nsGone := false
	var own *corev1.Namespace
	if app.Spec.Owner != "" || app.Spec.CopyOf != nil {
		var cur corev1.Namespace
		err := r.Get(ctx, client.ObjectKey{Name: ns}, &cur)
		if client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
		nsGone = err != nil
		if err == nil && madeNamespace(&cur, app) {
			own = &cur
		} else {
			// What another app left behind (the install refused it) is not
			// this app's to delete.
			hasNamespace = false
		}
	}
	// Its certificates wait for its next installation (E-477).
	if hasNamespace {
		for _, name := range []string{app.Name + "-tls", sfuName + "-tls", appCert(app)} {
			if err := r.keepCertificate(ctx, ns, name); err != nil {
				return ctrl.Result{}, err
			}
		}
	}
	// A personal app's data is a trial's (E-189): its namespace goes with
	// it at once. A copy holds no one's work (E-318): its namespace goes
	// once the steps below took its chart out. Once it is gone, the next
	// pass finishes the removal.
	if own != nil && (app.Spec.Owner != "" || !own.DeletionTimestamp.IsZero()) {
		return r.dropNamespace(ctx, own)
	}
	if !hasNamespace {
		// A personal app's or a copy's bucket goes with its namespace, once
		// that is gone; one that holds another app's data keeps its buckets.
		if nsGone {
			done, err := dropBuckets(ctx, r.Client, apiReader(r.Reader, r), r.buckets(), ns)
			if err != nil {
				return ctrl.Result{}, err
			}
			if !done {
				return ctrl.Result{RequeueAfter: time.Second}, nil
			}
		}
		for _, label := range []string{hostLabel, portOfLabel, outsideOfLabel} {
			if err := r.release(ctx, label, app.Name); err != nil {
				return ctrl.Result{}, err
			}
		}
		if err := r.publicBucketHost(ctx, nil); err != nil {
			return ctrl.Result{}, err
		}
		controllerutil.RemoveFinalizer(app, finalizer)
		return ctrl.Result{}, r.Update(ctx, app)
	}
	if err := r.deleteOtherSources(ctx, app, ""); err != nil && !apimeta.IsNoMatchError(err) {
		return ctrl.Result{}, err
	}
	// Flux skips the uninstall of a suspended release; a failed restore
	// leaves the release suspended.
	resume := client.RawPatch(types.MergePatchType, []byte(`{"spec":{"suspend":false}}`))
	if err := r.Patch(ctx, obj(gvkHelmRelease, ns, app.Name), resume); err != nil && !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err) {
		return ctrl.Result{}, err
	}
	for _, o := range []client.Object{
		obj(gvkHelmRelease, ns, app.Name),
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: app.Name}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: app.Name}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cacheName}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cacheName}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cell.Connector}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cell.Connector}},
		&networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cell.Connector}},
		// The call server and its route, released with the host (E-448).
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		obj(gvkCertificate, ns, sfuName+"-tls"),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName + "-tls"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuConfig}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: filesConfig}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: app.Name}},
		// The host is released: cert-manager must not renew it, and keeps
		// the Secret when the Certificate goes.
		obj(gvkCertificate, ns, app.Name+"-tls"),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: app.Name + "-tls"}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: aliasRoutes}},
		obj(gvkMiddleware, ns, aliasRoutes),
		obj(gvkMiddleware, ns, authMiddle),
		obj(gvkMiddleware, ns, insideMiddle),
		obj(gvkMiddleware, ns, stripMiddle),
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}},
		&networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}},
	} {
		if err := r.Delete(ctx, o); err != nil && !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err) {
			return ctrl.Result{}, fmt.Errorf("delete %T %s: %w", o, o.GetName(), err)
		}
	}
	// The rules, limits and checks in front of it go as well.
	if err := r.removeEdge(ctx, ns); err != nil && !apimeta.IsNoMatchError(err) {
		return ctrl.Result{}, err
	}
	// Its relay to servers by name goes too (E-547): left in the kept
	// namespace, it would hold a way out nobody uses.
	if err := r.dropRelay(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.dropDomains(ctx, app); err != nil && !apimeta.IsNoMatchError(err) {
		return ctrl.Result{}, err
	}
	if err := r.dropAppCert(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	routes := []client.Object{obj(gvkRouteTCP, ns, hostRoutes)}
	for _, h := range app.Spec.Access.Hosts {
		routes = append(routes, obj(gvkRouteTCP, ns, hostRoutes+"-"+h.Name))
	}
	for _, o := range routes {
		if err := r.deleteOwn(ctx, o); err != nil && !apimeta.IsNoMatchError(err) {
			return ctrl.Result{}, err
		}
	}
	// Flux uninstalls the chart before the HelmRelease disappears. Until then
	// the app keeps running and must not be reported as removed.
	hr := &unstructured.Unstructured{}
	hr.SetGroupVersionKind(gvkHelmRelease)
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: app.Name}, hr)
	switch {
	case err == nil:
		r.condition(app, condWorkload, false, "Uninstalling", "waiting for the Helm release to be uninstalled")
		if uerr := r.Status().Update(ctx, app); uerr != nil {
			return ctrl.Result{}, uerr
		}
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	case !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err):
		return ctrl.Result{}, err
	}
	// The copy of what people entered goes, also from a namespace kept for
	// its data, and the app's TURN secret stops working; a chart's
	// uninstall hook may still read them.
	if err := r.dropCopy(ctx, ns, app, cell.AppCredentialsSecret); err != nil {
		return ctrl.Result{}, err
	}
	// The login of a database it shared stays with that database (E-372).
	if err := r.dropSharedLogin(ctx, ns); err != nil {
		return ctrl.Result{}, err
	}
	// Past the cache: a key added just now must not outlive the app.
	if err := r.dropTurn(ctx, ns, app, apiReader(r.Reader, r)); err != nil {
		return ctrl.Result{}, err
	}
	// A MariaDB or MySQL server goes; its volume and credentials stay with
	// the namespace, like a hibernated Postgres.
	if err := r.dropMySQL(ctx, ns); err != nil {
		return ctrl.Result{}, err
	}
	if app.Postgres() {
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(gvkCluster)
		cluster.SetNamespace(ns)
		cluster.SetName(dbCluster)
		hibernate := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"`+hibernateKey+`":"on"}}}`))
		if err := r.Patch(ctx, cluster, hibernate); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
	}
	if own != nil {
		return r.dropNamespace(ctx, own)
	}
	// Named by its UID, so it is marked and never made anew: a second look at
	// the app, once the removal deleted the namespace, would bring it back.
	var standing corev1.Namespace
	if err := r.Get(ctx, client.ObjectKey{Name: ns}, &standing); err != nil {
		return ctrl.Result{}, err
	}
	kept := namespaceObj(app, true)
	kept.UID = standing.UID
	if _, err := r.apply(ctx, kept); err != nil {
		return ctrl.Result{}, err
	}
	for _, label := range []string{hostLabel, portOfLabel} {
		if err := r.release(ctx, label, app.Name); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := r.publicBucketHost(ctx, nil); err != nil {
		return ctrl.Result{}, err
	}
	controllerutil.RemoveFinalizer(app, finalizer)
	return ctrl.Result{}, r.Update(ctx, app)
}

// madeNamespace tells whether the operator made ns for app, a personal
// app (ns names its owner) or a copy (ns names its original).
func madeNamespace(ns *corev1.Namespace, app *cellv1.App) bool {
	if app.Spec.CopyOf != nil {
		return ns.Annotations[cellv1.AnnotationCopyOf] == app.Spec.CopyOf.App
	}
	return ns.Annotations[cellv1.AnnotationOwner] == app.Spec.Owner
}

// dropNamespace deletes the namespace made for a personal app or a copy
// and looks again until it is gone.
func (r *AppReconciler) dropNamespace(ctx context.Context, ns *corev1.Namespace) (ctrl.Result, error) {
	if ns.DeletionTimestamp.IsZero() {
		if err := r.Delete(ctx, ns, client.Preconditions{UID: &ns.UID}); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// dropSetupGuard takes the login proxy away from an app once neither its
// setup (E-420) nor its reach (E-528) puts it in front, with its client.
func (r *AppReconciler) dropSetupGuard(ctx context.Context, app *cellv1.App) error {
	ns := Namespace(app.Name)
	var d appsv1.Deployment
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: loginProxy}, &d); apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := r.Delete(ctx, &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}}); client.IgnoreNotFound(err) != nil {
		return err
	}
	if !r.letGo(app, "Deployment", loginProxy) {
		return nil
	}
	for _, o := range []client.Object{
		obj(gvkMiddleware, ns, authMiddle),
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}},
		&networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: loginProxy}},
	} {
		if err := r.Delete(ctx, o); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete %T %s: %w", o, o.GetName(), err)
		}
	}
	// The Deployment goes last: while it is there, the client may be too.
	if err := r.Identity.Delete(ctx, setupClient(app)); errors.Is(err, keycloak.ErrAway) {
		r.calm.by(app.Name, r.now().Add(time.Minute))
		return nil
	} else if err != nil {
		return err
	}
	return client.IgnoreNotFound(r.Delete(ctx, &d))
}
