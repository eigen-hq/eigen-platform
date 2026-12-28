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

// removePass is one removal of an app: what the steps before found out for
// those after them.
type removePass struct {
	*AppReconciler
	app *cellv1.App
	ns  string
	// inside: the app has a namespace, and what stands in it is its own.
	inside bool
	// own is the namespace made for a personal app or a copy, which goes with
	// it; ownGone, that it went already.
	own     *corev1.Namespace
	ownGone bool
}

// A removeStep that says how long to wait ends the look: the removal goes on
// with the next one.
type removeStep func(context.Context) (time.Duration, error)

// remove deletes the running parts of an app and its login client but keeps
// its data: volumes stay, the database is hibernated, and the namespace is
// marked as retained. Installing the app again picks the data up. An app
// that never got its namespace has nothing in one to remove or keep. A
// personal app or a copy takes its namespace and bucket along. What an app
// leaves behind is counted in TestARemovedAppLeavesItsData.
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
	p := &removePass{AppReconciler: r, app: app, ns: Namespace(app.Name), inside: hasNamespace}
	if again, err := inOrder(ctx, p.unused, p.close, p.signIns, p.entered, p.belongs, p.certificates, p.trial); err != nil || again > 0 {
		return ctrl.Result{RequeueAfter: again}, err
	}
	rest := []removeStep{p.workload, p.addresses, p.uninstalled, p.secrets, p.database, p.keep}
	if !p.inside {
		rest = []removeStep{p.bucket}
	}
	if again, err := inOrder(ctx, append(rest, p.giveBack)...); err != nil || again > 0 {
		return ctrl.Result{RequeueAfter: again}, err
	}
	controllerutil.RemoveFinalizer(app, finalizer)
	return ctrl.Result{}, r.Update(ctx, app)
}

func inOrder(ctx context.Context, steps ...removeStep) (time.Duration, error) {
	for _, step := range steps {
		if again, err := step(ctx); err != nil || again > 0 {
			return again, err
		}
	}
	return 0, nil
}

// unused waits for a running restore or change: a restore may be writing the
// volumes, and a reinstall must not start on them meanwhile (the app's name
// stays taken until removal is done).
func (p *removePass) unused(ctx context.Context) (time.Duration, error) {
	holder := p.app.Annotations[lockKey]
	if holder == "" {
		return 0, nil
	}
	if active, err := operationActive(ctx, p, holder); err != nil || !active {
		return 0, err
	}
	before := p.app.Status.DeepCopy()
	p.condition(p.app, condReady, false, "Removing", "waiting for "+holder+" to end")
	return 5 * time.Second, p.updateStatus(ctx, p.app, before)
}

// close closes the app's ports before anything else of the removal can hold
// them up. Its clients outside the cell go with it (E-370): an app installed
// again under the name opens its database only when an admin says so.
func (p *removePass) close(ctx context.Context) (time.Duration, error) {
	if p.inside {
		if _, err := p.closePorts(ctx, p.app, nil); err != nil {
			return 0, err
		}
		if err := p.closeOutside(ctx, p.app, nil); err != nil {
			return 0, err
		}
	}
	return 0, p.dropOutsideClients(ctx, p.app)
}

// signIns ends the app's clients at the sign-in, and its mail login.
func (p *removePass) signIns(ctx context.Context) (time.Duration, error) {
	for _, client := range []string{p.app.Name, setupClient(p.app)} {
		if err := p.Identity.Delete(ctx, client); err != nil {
			return 0, err
		}
	}
	if err := p.endMail(ctx, p.app); err != nil {
		return 0, err
	}
	for _, c := range p.app.Status.Clients {
		if err := p.Identity.Delete(ctx, c.ClientID); err != nil {
			return 0, err
		}
	}
	for _, c := range p.app.Spec.Access.Clients {
		if err := p.Identity.Delete(ctx, nativeClient(p.app, c.Name)); err != nil {
			return 0, err
		}
	}
	return 0, nil
}

// entered deletes what people entered: it goes with the app, not to a later
// one of its name.
func (p *removePass) entered(ctx context.Context) (time.Duration, error) {
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(p.app.Name, p.app.Spec.Owner)}}
	if err := p.Delete(ctx, store); client.IgnoreNotFound(err) != nil {
		return 0, err
	}
	p.loginSynced.Delete(p.app.Name)
	return 0, nil
}

// belongs finds out whose the namespace is. A personal app or a copy reads
// its real state: on the pass after it went, inside is false already.
func (p *removePass) belongs(ctx context.Context) (time.Duration, error) {
	if p.app.Spec.Owner == "" && p.app.Spec.CopyOf == nil {
		return 0, nil
	}
	var cur corev1.Namespace
	err := p.Get(ctx, client.ObjectKey{Name: p.ns}, &cur)
	if client.IgnoreNotFound(err) != nil {
		return 0, err
	}
	p.ownGone = err != nil
	if err == nil && madeNamespace(&cur, p.app) {
		p.own = &cur
	} else {
		// What another app left behind (the install refused it) is not
		// this app's to delete.
		p.inside = false
	}
	return 0, nil
}

// certificates keeps the app's certificates for its next installation
// (E-477).
func (p *removePass) certificates(ctx context.Context) (time.Duration, error) {
	if !p.inside {
		return 0, nil
	}
	for _, name := range []string{p.app.Name + "-tls", sfuName + "-tls", appCert(p.app)} {
		if err := p.keepCertificate(ctx, p.ns, name); err != nil {
			return 0, err
		}
	}
	return 0, nil
}

// trial takes a personal app's namespace along at once: its data is a trial's
// (E-189). A copy holds no one's work (E-318): its namespace goes once the
// later steps took its chart out. Once it is gone, the next pass finishes the
// removal.
func (p *removePass) trial(ctx context.Context) (time.Duration, error) {
	if p.own != nil && (p.app.Spec.Owner != "" || !p.own.DeletionTimestamp.IsZero()) {
		return p.dropNamespace(ctx, p.own)
	}
	return 0, nil
}

// bucket deletes a personal app's or a copy's bucket once its namespace is
// gone; one that holds another app's data keeps its buckets.
func (p *removePass) bucket(ctx context.Context) (time.Duration, error) {
	if !p.ownGone {
		return 0, nil
	}
	if done, err := dropBuckets(ctx, p.Client, apiReader(p.Reader, p), p.buckets(), p.ns); err != nil || done {
		return 0, err
	}
	return time.Second, nil
}

// workload stops the app and what runs beside it.
func (p *removePass) workload(ctx context.Context) (time.Duration, error) {
	if err := p.deleteOtherSources(ctx, p.app, ""); err != nil && !apimeta.IsNoMatchError(err) {
		return 0, err
	}
	// Flux skips the uninstall of a suspended release; a failed restore
	// leaves the release suspended.
	resume := client.RawPatch(types.MergePatchType, []byte(`{"spec":{"suspend":false}}`))
	if err := p.Patch(ctx, obj(gvkHelmRelease, p.ns, p.app.Name), resume); err != nil && !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err) {
		return 0, err
	}
	at := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: p.ns, Name: name} }
	return 0, p.deleteAll(ctx,
		obj(gvkHelmRelease, p.ns, p.app.Name),
		&appsv1.Deployment{ObjectMeta: at(p.app.Name)},
		&corev1.Service{ObjectMeta: at(p.app.Name)},
		&corev1.ConfigMap{ObjectMeta: at(filesConfig)},
		&appsv1.Deployment{ObjectMeta: at(cacheName)},
		&corev1.Service{ObjectMeta: at(cacheName)},
		&appsv1.Deployment{ObjectMeta: at(computerName)},
		&corev1.Service{ObjectMeta: at(computerName)},
		&corev1.PersistentVolumeClaim{ObjectMeta: at(computerName)},
		&corev1.Secret{ObjectMeta: at(computerName)},
		&networkingv1.NetworkPolicy{ObjectMeta: at(computerName)},
		&appsv1.Deployment{ObjectMeta: at(cell.Connector)},
		&corev1.Service{ObjectMeta: at(cell.Connector)},
		&networkingv1.NetworkPolicy{ObjectMeta: at(cell.Connector)},
		// The call server and its route, released with the host (E-448).
		&appsv1.Deployment{ObjectMeta: at(sfuName)},
		&corev1.Service{ObjectMeta: at(sfuName)},
		&networkingv1.Ingress{ObjectMeta: at(sfuName)},
		obj(gvkCertificate, p.ns, sfuName+"-tls"),
		&corev1.Secret{ObjectMeta: at(sfuName + "-tls")},
		&corev1.Secret{ObjectMeta: at(sfuConfig)},
		&corev1.Secret{ObjectMeta: at(sfuName)},
	)
}

// addresses takes away what leads people to the app and what stands in front
// of it.
func (p *removePass) addresses(ctx context.Context) (time.Duration, error) {
	at := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: p.ns, Name: name} }
	if err := p.deleteAll(ctx,
		&networkingv1.Ingress{ObjectMeta: at(p.app.Name)},
		// The host is released: cert-manager must not renew it, and keeps
		// the Secret when the Certificate goes.
		obj(gvkCertificate, p.ns, p.app.Name+"-tls"),
		&corev1.Secret{ObjectMeta: at(p.app.Name + "-tls")},
		&networkingv1.Ingress{ObjectMeta: at(aliasRoutes)},
		obj(gvkMiddleware, p.ns, aliasRoutes),
		obj(gvkMiddleware, p.ns, authMiddle),
		obj(gvkMiddleware, p.ns, insideMiddle),
		obj(gvkMiddleware, p.ns, stripMiddle),
		&networkingv1.Ingress{ObjectMeta: at(loginProxy)},
		&appsv1.Deployment{ObjectMeta: at(loginProxy)},
		&corev1.Service{ObjectMeta: at(loginProxy)},
		&networkingv1.NetworkPolicy{ObjectMeta: at(loginProxy)},
	); err != nil {
		return 0, err
	}
	// The rules, limits and checks in front of it go as well.
	if err := p.removeEdge(ctx, p.ns); err != nil && !apimeta.IsNoMatchError(err) {
		return 0, err
	}
	// Its relay to servers by name goes too (E-547): left in the kept
	// namespace, it would hold a way out nobody uses.
	if err := p.dropRelay(ctx, p.app); err != nil {
		return 0, err
	}
	if err := p.dropDomains(ctx, p.app); err != nil && !apimeta.IsNoMatchError(err) {
		return 0, err
	}
	if err := p.dropAppCert(ctx, p.app); err != nil {
		return 0, err
	}
	routes := []string{hostRoutes}
	for _, h := range p.app.Spec.Access.Hosts {
		routes = append(routes, hostRoutes+"-"+h.Name)
	}
	for _, name := range routes {
		if err := p.deleteOwn(ctx, obj(gvkRouteTCP, p.ns, name)); err != nil && !apimeta.IsNoMatchError(err) {
			return 0, err
		}
	}
	return 0, nil
}

// uninstalled waits for Flux, which uninstalls the chart before the
// HelmRelease disappears. Until then the app keeps running and must not be
// reported as removed.
func (p *removePass) uninstalled(ctx context.Context) (time.Duration, error) {
	hr := obj(gvkHelmRelease, p.ns, p.app.Name)
	if err := p.Get(ctx, client.ObjectKeyFromObject(hr), hr); apierrors.IsNotFound(err) || apimeta.IsNoMatchError(err) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	p.condition(p.app, condWorkload, false, "Uninstalling", "waiting for the Helm release to be uninstalled")
	return 5 * time.Second, p.Status().Update(ctx, p.app)
}

// secrets deletes the copy of what people entered, also from a namespace kept
// for its data, and ends the app's TURN secret; a chart's uninstall hook may
// still read them.
func (p *removePass) secrets(ctx context.Context) (time.Duration, error) {
	if err := p.dropCopy(ctx, p.ns, p.app, cell.AppCredentialsSecret); err != nil {
		return 0, err
	}
	// The login of a database it shared stays with that database (E-372).
	if err := p.dropSharedLogin(ctx, p.ns); err != nil {
		return 0, err
	}
	// Past the cache: a key added just now must not outlive the app.
	return 0, p.dropTurn(ctx, p.ns, p.app, apiReader(p.Reader, p))
}

// database stops the app's database. A MariaDB or MySQL server goes; its
// volume and credentials stay with the namespace, like a hibernated Postgres.
func (p *removePass) database(ctx context.Context) (time.Duration, error) {
	if err := p.dropMySQL(ctx, p.ns); err != nil || !p.app.Postgres() {
		return 0, err
	}
	hibernate := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"`+hibernateKey+`":"on"}}}`))
	return 0, client.IgnoreNotFound(p.Patch(ctx, obj(gvkCluster, p.ns, dbCluster), hibernate))
}

// keep marks the namespace as kept for its data; a copy's goes.
func (p *removePass) keep(ctx context.Context) (time.Duration, error) {
	if p.own != nil {
		return p.dropNamespace(ctx, p.own)
	}
	// Named by its UID, so it is marked and never made anew: a second look at
	// the app, once the removal deleted the namespace, would bring it back.
	var standing corev1.Namespace
	if err := p.Get(ctx, client.ObjectKey{Name: p.ns}, &standing); err != nil {
		return 0, err
	}
	kept := namespaceObj(p.app, true)
	kept.UID = standing.UID
	_, err := p.apply(ctx, kept)
	return 0, err
}

// giveBack frees the app's names and ports for others.
func (p *removePass) giveBack(ctx context.Context) (time.Duration, error) {
	for _, label := range []string{hostLabel, portOfLabel, outsideOfLabel} {
		if err := p.release(ctx, label, p.app.Name); err != nil {
			return 0, err
		}
	}
	return 0, p.publicBucketHost(ctx, nil)
}

// deleteAll deletes objects of the app that may be gone already, or of a kind
// this cell does not know.
func (r *AppReconciler) deleteAll(ctx context.Context, objs ...client.Object) error {
	for _, o := range objs {
		if err := r.Delete(ctx, o); err != nil && !apierrors.IsNotFound(err) && !apimeta.IsNoMatchError(err) {
			return fmt.Errorf("delete %T %s: %w", o, o.GetName(), err)
		}
	}
	return nil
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
func (r *AppReconciler) dropNamespace(ctx context.Context, ns *corev1.Namespace) (time.Duration, error) {
	if ns.DeletionTimestamp.IsZero() {
		if err := r.Delete(ctx, ns, client.Preconditions{UID: &ns.UID}); client.IgnoreNotFound(err) != nil {
			return 0, err
		}
	}
	return 5 * time.Second, nil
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
