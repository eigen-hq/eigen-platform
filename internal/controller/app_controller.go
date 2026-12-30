// Package controller contains the App operator: it turns an App (manifest
// plus customer choices) into a running, reachable app with database, login
// and certificate, keeps it running, and removes it while keeping its data.
package controller

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

const (
	finalizer  = "cell.internal/app"
	fieldOwner = "cell-operator"

	condDatabase = "DatabaseReady"
	condLogin    = "LoginReady"
	condWorkload = "WorkloadReady"
	condReady    = "Ready"
	// condParts is False while the app runs and answers, and something it is
	// made of or gets from the cell is missing (runsOn).
	condParts  = "PartsReady"
	condChange = "LastChangeSucceeded"
)

var (
	gvkCertificate  = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}
	gvkChallenge    = schema.GroupVersionKind{Group: "acme.cert-manager.io", Version: "v1", Kind: "Challenge"}
	gvkCluster      = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"}
	gvkDatabaseRole = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "DatabaseRole"}
	gvkPooler       = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Pooler"}
	gvkHelmRelease  = schema.GroupVersionKind{Group: "helm.toolkit.fluxcd.io", Version: "v2", Kind: "HelmRelease"}
	gvkHelmRepo     = schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "HelmRepository"}
	gvkOCIRepo      = schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "OCIRepository"}
	gvkMiddleware   = schema.GroupVersionKind{Group: "traefik.io", Version: "v1alpha1", Kind: "Middleware"}
	gvkRouteTCP     = schema.GroupVersionKind{Group: "traefik.io", Version: "v1alpha1", Kind: "IngressRouteTCP"}
	gvkRoute        = schema.GroupVersionKind{Group: "traefik.io", Version: "v1alpha1", Kind: "IngressRoute"}
)

// Identity manages login clients; implemented by *keycloak.Client.
type Identity interface {
	EnsureOIDC(ctx context.Context, o keycloak.OIDC) error
	Delete(ctx context.Context, slug string) error
	// EnsureAccess limits the app to members of groups, or to its owner
	// alone (none of both: everyone).
	EnsureAccess(ctx context.Context, slug string, groups []string, owner, app string) error
	// ScopeAccess lets every assistant's tokens carry the app's access role.
	ScopeAccess(ctx context.Context, slug string) error
}

type AppReconciler struct {
	client.Client
	// People are the identity's accounts: an app gets no mail address that
	// is a person's (E-341). Nil: not checked.
	People interface {
		ListUsers(ctx context.Context) ([]keycloak.User, error)
	}
	// SignIns tells whether an assistant is signed in to its person's
	// account. Nil: taken as signed in.
	SignIns interface {
		SignedInAssistant(ctx context.Context, id, clientID string, signedOut time.Time) (bool, error)
	}
	// Send is cell.Mail.Send; tests replace it.
	Send func(ctx context.Context, m cell.Mail, to []string, subject, body string) error
	// Teams tells each group's department, so a reach rule that names a
	// department lets its teams in (E-545). Nil: groups as named.
	Teams interface {
		GroupParents(ctx context.Context) (map[string]string, error)
	}
	// people and teams are what those two said last.
	people lastSaid[[]keycloak.User]
	teams  lastSaid[map[string]string]
	// Reader reads past the cache; nil means the client.
	Reader client.Reader
	// loginSynced remembers when each app's login client was last written
	// (app name -> loginSync), so the identity is not written on every
	// reconcile but still heals drift and operator restarts.
	loginSynced sync.Map
	// bucketSynced remembers what each bucket was last ensured with
	// (bucket -> bucketSync), so Garage's admin API is not asked on every
	// reconcile but still heals drift and operator restarts.
	bucketSynced sync.Map
	// fronts is since when an app's routes wait for something new in front
	// of it (frontWaits), unnamed since when they no longer name what they
	// did (letGo).
	fronts, unnamed sync.Map
	// mysqlSynced remembers what each MariaDB or MySQL's outside logins
	// were last made with (app name -> mysqlSync).
	mysqlSynced sync.Map
	// Lookup looks up the device names apps reach (E-424); nil is the
	// cell's DNS.
	Lookup cellv1.Lookup
	// Public looks a device's name up in public DNS (E-538); nil asks
	// the cell's public resolvers.
	Public func(ctx context.Context, name string) ([]netip.Addr, error)
	// MySQLLogins makes the logins of clients outside the cell on an app's
	// MariaDB or MySQL (E-418); nil means the server itself, as root.
	MySQLLogins MySQLLogins
	Identity    Identity
	// Buckets gives apps their buckets; nil means the cell's Garage.
	Buckets Buckets
	// Mail gives apps their own mail logins (E-341); nil on a cell without
	// its own mail server.
	Mail AppMail
	// SystemCAs are the public roots of the operator image (PEM).
	SystemCAs []byte
	// BridgeImage runs the loopback bridge in local (*.localhost) cells.
	BridgeImage string
	// RcloneImage deletes retired database archives (E-269).
	RcloneImage string
	// Probe checks an app's health endpoint; nil means HTTP GET.
	Probe func(ctx context.Context, url, host string) error
	// Gathered is told what each app's placeholders are filled with, for the
	// tests: App.Unfilled says it beforehand (E-1171).
	Gathered func(app *cellv1.App, values map[string]any)
	// LookupHost resolves an app's own domain; nil means the system's
	// resolver.
	LookupHost func(ctx context.Context, host string) ([]string, error)
	Now        func() time.Time
	// Run and Logs read what an app hands its first admin (E-420): a
	// file, a setup command, its logs. Nil: not read.
	Run  Run
	Logs Logs
	// signInScanned is when each app's logs were last read for it.
	signInScanned sync.Map
	// calm is which apps need only a glance; set with the watches that tell
	// what happens to an app.
	calm *calm
}

func (r *AppReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.calm = &calm{}
	byLabel := r.wakes(func(_ context.Context, o client.Object) []reconcile.Request {
		if name := o.GetLabels()[cellv1.LabelApp]; name != "" {
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
		}
		return nil
	})
	watch := func(gvk schema.GroupVersionKind) *unstructured.Unstructured {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvk)
		return u
	}
	byApp := r.wakes(func(_ context.Context, o client.Object) []reconcile.Request {
		var name string
		switch t := o.(type) {
		case *cellv1.Backup:
			name = t.Spec.App
		case *cellv1.Restore:
			name = t.Spec.App
		case *cellv1.ChangeRequest:
			name = t.Spec.App
		}
		return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
	})
	// A new backup target, or a cell setting apps render from, reaches
	// every app at once, not only at its next periodic reconcile.
	allApps := r.wakes(func(ctx context.Context, _ client.Object) []reconcile.Request {
		var apps cellv1.AppList
		if err := mgr.GetClient().List(ctx, &apps); err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "list apps for a changed cell setting")
			return nil
		}
		out := make([]reconcile.Request, 0, len(apps.Items))
		for _, a := range apps.Items {
			out = append(out, reconcile.Request{NamespacedName: client.ObjectKey{Name: a.Name}})
		}
		return out
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&cellv1.App{}, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			r.calm.stir(o.GetName())
			return true
		}))).
		Watches(&corev1.Secret{}, allApps, named(cell.BackupTargetSecret, cell.MailSettings)).
		// Cell settings every app renders from: the cell's own config; an
		// admin switches people's assistants off or on (E-506), a place the
		// reach rules name changed (E-545), the cell's bandwidth for apps or
		// the host's ceiling changed (E-541), the company's name changed and
		// apps that show it render anew (#603), a new mail domain moves the
		// apps' mail logins (E-340, E-341), and the cell's time zone, which
		// assistants and the apps that ask for it (E-1742) go by.
		Watches(&corev1.ConfigMap{}, allApps, named(cell.ConfigName, cell.Updates, cell.BackupSettings,
			cell.Assistants, cell.PlacesConfig, cell.ProtectionConfig, cell.HostingProfile, cell.Company, cell.OwnMail, cell.WebAccess)).
		// The machine listens on another port itself: the apps it is about.
		Watches(&corev1.ConfigMap{}, r.wakes(portApps(mgr.GetClient())), named(cell.HostPortsConfigMap)).
		// An app comes under attack or the attack ends (E-541): the apps
		// named before and after.
		Watches(&corev1.ConfigMap{}, r.wakes(underAttackApps), named(cell.UnderAttackConfig)).
		// An admin adds or removes a client outside the cell (E-370).
		Watches(&corev1.ConfigMap{}, r.wakes(outsideApps), named(cell.DatabaseClients)).
		// An app starts or stops sharing a database on its own (E-372), or
		// that database changes.
		Watches(&cellv1.App{}, r.wakes(sharing(mgr.GetClient()))).
		Watches(&cellv1.Backup{}, byApp).
		Watches(&cellv1.Restore{}, byApp).
		Watches(&cellv1.ChangeRequest{}, byApp).
		Watches(&appsv1.Deployment{}, byLabel).
		Watches(&appsv1.Deployment{}, r.wakes(bucketApps(mgr.GetClient())), builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && o.GetName() == bucketBlock
		}))).
		// A machine that joins is carved out of the ranges apps reach in the
		// company's network (E-419), and its IPv6 network takes people to an
		// app open only there (E-528).
		Watches(&corev1.Node{}, r.wakes(officeApps(mgr.GetClient())), builder.WithPredicates(predicate.Funcs{
			UpdateFunc: func(e event.UpdateEvent) bool {
				return !cellv1.NetworkOf([]corev1.Node{*e.ObjectOld.(*corev1.Node)}).Equal(cellv1.NetworkOf([]corev1.Node{*e.ObjectNew.(*corev1.Node)}))
			},
		})).
		Watches(watch(gvkCluster), byLabel).
		Watches(watch(gvkHelmRelease), byLabel).
		// An app goes on, or its own domain goes live, once a certificate
		// is issued (E-330).
		Watches(watch(gvkCertificate), byLabel).
		Complete(r)
}

// ensureOfficeNames keeps what the app's device names resolve to.
func (r *AppReconciler) ensureOfficeNames(ctx context.Context, app *cellv1.App, cellNet cellv1.Network) {
	app.Status.OfficeNames = r.officeNames(ctx, app, cellNet)
	if len(app.Status.OfficeNames) == 0 {
		return
	}
	// A device gets another address in the office's DNS.
	of := app.DeepCopy()
	r.calm.tell(app.Name, "device names", fmt.Sprint(of.Status.OfficeNames), func(ctx context.Context) (string, error) {
		return fmt.Sprint(r.officeNames(ctx, of, cellNet)), nil
	})
}

// officeNames looks up the device names of the app's needs.outbound
// (E-424): each opens the addresses it resolves to now, IPv6 too on a cell
// that runs it (E-432), checked as addresses of their own. When a lookup fails, it keeps the ones it had,
// so a DNS hiccup cuts no app off. A copy reaches none of them.
func (r *AppReconciler) officeNames(ctx context.Context, app *cellv1.App, cellNet cellv1.Network) []cellv1.OfficeName {
	if app.Spec.CopyOf != nil {
		return nil
	}
	lookup := r.Lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	var out []cellv1.OfficeName
	for _, o := range app.Spec.Needs.Outbound {
		if !o.IsName() || slices.ContainsFunc(out, func(n cellv1.OfficeName) bool { return n.Name == o.Address }) {
			continue
		}
		n := cellv1.OfficeName{Name: o.Address}
		at, cancel := context.WithTimeout(ctx, 3*time.Second)
		addrs, err := cellv1.LookupAddrs(at, lookup, o.Address, cellNet.IPv6)
		cancel()
		i := slices.IndexFunc(app.Status.OfficeNames, func(was cellv1.OfficeName) bool { return was.Name == o.Address && len(was.Addresses) > 0 })
		switch why := o.Checked(addrs, cellNet); {
		case err != nil && i >= 0:
			n.Addresses = app.Status.OfficeNames[i].Addresses
			n.Message = o.Address + " cannot be found right now. The app keeps using the address it had last."
		case err != nil:
			n.Message = o.NotFound()
		case why != "":
			n.Message = why
		default:
			for _, a := range addrs {
				n.Addresses = append(n.Addresses, a.String())
			}
			// A name that moved is followed only while the office's own DNS
			// answers it, not public DNS (E-538); else it holds where it was.
			if i < 0 || !slices.Equal(n.Addresses, app.Status.OfficeNames[i].Addresses) {
				if hold := r.publicName(ctx, o, addrs); hold != "" {
					n.Addresses, n.Message = nil, hold
					if i >= 0 {
						n.Addresses = app.Status.OfficeNames[i].Addresses
						n.Message += ". The app reaches it where it was last until an admin gives its address or another name"
					}
				}
			}
		}
		out = append(out, n)
	}
	return out
}

// publicName says why o's name is not followed to addrs, "" when the
// office's own DNS answers it (E-538).
func (r *AppReconciler) publicName(ctx context.Context, o cellv1.Outbound, addrs []netip.Addr) string {
	at, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	public := r.Public
	if public == nil {
		cfg, err := cell.LoadConfig(at, r.Client)
		if err != nil {
			return "the cell could not read its config to ask public DNS about " + o.Address + ": " + err.Error()
		}
		public = cfg.PublicAddrs
	}
	pub, err := public(at, o.Address)
	if err != nil {
		return "the cell could not ask public DNS whether " + o.Address + " is a public name (" + err.Error() + ")"
	}
	return o.PublicName(addrs, pub)
}

// officeApps are the apps that reach a device in the company's network or
// take people by it.
func officeApps(c client.Client) handler.MapFunc {
	return func(ctx context.Context, _ client.Object) []reconcile.Request {
		var apps cellv1.AppList
		if err := c.List(ctx, &apps); err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "list apps for a machine's addresses")
			return nil
		}
		var out []reconcile.Request
		for _, a := range apps.Items {
			if a.Spec.Reach() == cellv1.AppReachNetwork || len(a.Spec.Rules) > 0 || slices.ContainsFunc(a.Spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Address != "" }) {
				out = append(out, reconcile.Request{NamespacedName: client.ObjectKey{Name: a.Name}})
			}
		}
		return out
	}
}

// portApps are the apps a report of the ports the machine listens on itself
// is about: one names a port of theirs, or theirs is not open yet. The machine
// opens and closes others all the time, such as for a question to DNS.
func portApps(c client.Client) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []reconcile.Request {
		var apps cellv1.AppList
		if err := c.List(ctx, &apps); err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "list apps for the machine's ports")
			return nil
		}
		host := strings.Fields(o.(*corev1.ConfigMap).Data["ports"])
		var out []reconcile.Request
		for _, a := range apps.Items {
			if shut(&a) || slices.ContainsFunc(portsOf(&a), func(p cellv1.Port) bool { return slices.Contains(host, hostPort(p)) }) {
				out = append(out, reconcile.Request{NamespacedName: client.ObjectKey{Name: a.Name}})
			}
		}
		return out
	}
}

func (r *AppReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	news := r.calm.heard(req.Name)
	var app cellv1.App
	if err := r.Get(ctx, req.NamespacedName, &app); err != nil {
		if apierrors.IsNotFound(err) {
			r.calm.forget(req.Name)
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if again, err := r.glance(ctx, &app); err != nil {
		return ctrl.Result{}, err
	} else if again > 0 {
		return ctrl.Result{RequeueAfter: again, Priority: ptr(0)}, nil
	}
	r.calm.begin(app.Name, r.now())
	// Before anything else, also while the app is paused or being removed:
	// the app's namespace gets its grants.
	_, err := r.apply(ctx, grants(&app)...)
	hasNamespace := !apierrors.IsNotFound(err)
	gone := !app.DeletionTimestamp.IsZero() && apierrors.HasStatusCause(err, corev1.NamespaceTerminatingCause)
	if err != nil && hasNamespace && !gone {
		return ctrl.Result{}, err
	}
	if !app.DeletionTimestamp.IsZero() {
		return r.remove(ctx, &app, hasNamespace)
	}
	if controllerutil.AddFinalizer(&app, finalizer) {
		if err := r.Update(ctx, &app); err != nil {
			return ctrl.Result{}, err
		}
	}

	if app.CutOff() && hasNamespace {
		if err := r.fence(ctx, &app); err != nil {
			return ctrl.Result{}, err
		}
	}

	before := app.Status.DeepCopy()
	act, err := r.activity(ctx, &app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if act.paused {
		// A restore owns the app's workloads and data until it is done; the
		// app has to pass its health check again afterwards.
		app.Status.Phase, app.Status.PausedBy, app.Status.WorkloadGeneration, app.Status.WellGeneration = act.phase, act.pausedBy, 0, 0
		r.condition(&app, condReady, false, string(act.phase), act.reason+act.again)
		apimeta.RemoveStatusCondition(&app.Status.Conditions, condParts)
		// The next restore waits for the backup credentials and stores to
		// match the target (backupReady), also those an update added (E-67).
		if target, err := appTarget(ctx, r, &app, r.now()); err != nil {
			return ctrl.Result{}, err
		} else if target != nil && app.HasData() && !app.Spec.OwnTrial() {
			if _, err := r.apply(ctx, backupResources(&app, target)...); err != nil {
				return ctrl.Result{}, err
			}
		}
		// A port the machine took or a change moved closes also while the
		// app waits.
		cfg, err := cell.LoadConfig(ctx, r)
		if err != nil {
			return ctrl.Result{}, err
		}
		if err := r.closeChanged(ctx, &app, cfg); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.updateStatus(ctx, &app, before); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: 10 * time.Second, Priority: act.priority()}, r.askAgent(ctx, &app, act)
	}
	app.Status.PausedBy = ""
	if err := r.restoreCopy(ctx, &app); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.restoreMovedIn(ctx, &app); err != nil {
		return ctrl.Result{}, err
	}
	target, err := appTarget(ctx, r, &app, r.now())
	if err != nil {
		return ctrl.Result{}, err
	}
	if app.Spec.OwnTrial() {
		// A personal app's data is a trial's: no backups (E-189). An
		// assistant's memory is kept like an app's (E-503).
		target = nil
	}
	// An app an admin paused runs nothing until they start it (E-569).
	if app.Spec.Paused {
		return r.pause(ctx, &app, target, act, before)
	}
	if app.Status.Stopped != nil {
		if err := r.unpause(ctx, &app); err != nil {
			return ctrl.Result{}, err
		}
	}
	if act.phase != "" {
		// Its pods start anew anyway.
		app.Status.FromCell = nil
	}
	p := r.pass(&app, target)
	healthy, msg, err := p.install(ctx)
	if err != nil {
		msg = err.Error()
	}
	act.runsOn = !healthy && p.runsOn(ctx, msg, act.phase != "")
	// An install that ran out of time, a step of the platform it waited on
	// fixed since, is done once the app is healthy with its spec: no
	// attention, no question to an agent.
	if healthy && act.failedInstall == app.Generation {
		act.failedChange = ""
	}
	if cerr := r.keepCopies(ctx, &app); err == nil {
		err = cerr
	}
	if derr := r.placeDatabase(ctx, &app); err == nil {
		err = derr
	}
	r.setPhase(&app, healthy, msg, act)
	app.Status.ObservedGeneration = app.Generation
	// This check started after the restart's new pods rolled out, so it is
	// the health result the restart waits for.
	if healthy && act.restarted != "" {
		app.Status.RestartChecked = act.restarted
	}
	// Records go by the clock whatever the app's health, as barman prunes
	// their base backups; only a new backup waits for a healthy app.
	if serr := r.scheduleBackup(ctx, &app, target, err == nil && healthy); err == nil {
		err = serr
	}
	if uerr := r.updateStatus(ctx, &app, before); uerr != nil {
		return ctrl.Result{}, uerr
	}
	if aerr := r.askAgent(ctx, &app, act); aerr != nil {
		return ctrl.Result{}, aerr
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	settled := act.phase == "" && act.restarted == "" && !expects(&app)
	if healthy {
		if settled {
			r.calm.well(app.Name, news)
		}
		return ctrl.Result{RequeueAfter: glanceEvery, Priority: act.priority()}, nil
	}
	if _, long := r.unhealthyTooLong(&app); long && settled {
		r.calm.sick(app.Name, news, r.now())
	}
	return ctrl.Result{RequeueAfter: r.lookAgain(&app, msg), Priority: act.priority()}, nil
}

// lookAgain is how long the operator waits before it looks again after an app
// that is not well for the reason msg. Most of what an app waits for tells the
// operator when it is there. A program that has started says to nobody that it
// answers now: the operator asks a second later, and the longer the program
// takes, the more time it leaves, up to illEvery (E-1236).
func (r *AppReconciler) lookAgain(app *cellv1.App, msg string) time.Duration {
	if msg == signInAway || strings.HasPrefix(msg, frontPrefix) {
		return signInEvery
	}
	c := apimeta.FindStatusCondition(app.Status.Conditions, condWorkload)
	if c == nil || c.Status != metav1.ConditionTrue {
		return illEvery
	}
	return min(max(r.now().Sub(c.LastTransitionTime.Time)/8, time.Second), illEvery)
}

func (r *AppReconciler) updateStatus(ctx context.Context, app *cellv1.App, before *cellv1.AppStatus) error {
	if equality.Semantic.DeepEqual(before, &app.Status) {
		return nil
	}
	return r.Status().Update(ctx, app)
}

func (r *AppReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// setPhase derives the phase: a running change shows as Updating or
// RollingBack; otherwise Ready when healthy, NeedsAttention when unhealthy
// for longer than the manifest allows or when the last change failed, and
// Installing before the app was ever ready.
func (r *AppReconciler) setPhase(app *cellv1.App, healthy bool, msg string, act activity) {
	if act.failedChange != "" {
		r.condition(app, condChange, false, "ChangeFailed", act.failedChange)
	} else {
		apimeta.RemoveStatusCondition(&app.Status.Conditions, condChange)
	}
	if healthy {
		if msg == resting {
			r.condition(app, condReady, true, cell.AssistantRests, resting)
		} else {
			r.condition(app, condReady, true, "Healthy", "health check passed")
		}
		r.partsBack(app)
		app.Status.Version, app.Status.WellGeneration = app.Spec.Version, app.Generation
		switch {
		case act.phase != "":
			app.Status.Phase = act.phase
		case act.failedChange != "":
			app.Status.Phase = cellv1.PhaseNeedsAttention
		default:
			app.Status.Phase = cellv1.PhaseReady
		}
		return
	}
	if act.runsOn {
		// Ready stays as it is, with the generation it was said for: a change
		// under way is done only once the app passes with its spec.
		r.condition(app, condParts, false, "Waiting", msg)
		if c := apimeta.FindStatusCondition(app.Status.Conditions, condReady); c == nil || c.Status != metav1.ConditionTrue {
			r.condition(app, condReady, true, "Healthy", "health check passed")
		}
		app.Status.Phase = cmp.Or(act.phase, cellv1.PhaseReady)
		if _, long := r.unhealthyTooLong(app); act.phase == "" && (long || act.failedChange != "") {
			app.Status.Phase = cellv1.PhaseNeedsAttention
		}
		return
	}
	// What is missing while nothing answers is said by condReady. A part that
	// was missing before still is, since then: through a restart or a short
	// outage it stays one problem, with one task. A pass that got as far as the
	// health check found every part.
	if strings.HasPrefix(msg, string(cell.PartHealth)) {
		r.partsBack(app)
	}
	reason := "Unhealthy"
	switch {
	case strings.HasPrefix(msg, loginProxyPrefix), strings.HasPrefix(msg, frontPrefix):
		reason = reasonLoginProxy
	case strings.Contains(msg, limitUsedUp), strings.Contains(msg, problemOfTheirs):
		reason = reasonCertWaits
	case strings.HasPrefix(msg, certPrefix):
		reason = reasonCertPending
	}
	r.condition(app, condReady, false, reason, msg)
	if act.phase != "" {
		app.Status.Phase = act.phase
		return
	}
	_, long := r.unhealthyTooLong(app)
	switch {
	case long, act.failedChange != "":
		app.Status.Phase = cellv1.PhaseNeedsAttention
	case app.Status.Version == "":
		app.Status.Phase = cellv1.PhaseInstalling
	case app.Status.Phase != cellv1.PhaseReady && app.Status.Phase != cellv1.PhaseNeedsAttention:
		app.Status.Phase = cellv1.PhaseReady // back from a change or restore, not unhealthy for long yet
	}
}

// partsBack notes that no part of app is missing any more; since when counts for
// steady.
func (r *AppReconciler) partsBack(app *cellv1.App) {
	if apimeta.FindStatusCondition(app.Status.Conditions, condParts) != nil {
		r.condition(app, condParts, true, "Ready", "every part of it is there")
	}
}

// unwell is the condition that says what is wrong with an app: it does not
// answer, or it does and a part of it waits; nil while it is well.
func unwell(app *cellv1.App) *metav1.Condition {
	for _, typ := range []string{condReady, condParts} {
		if c := apimeta.FindStatusCondition(app.Status.Conditions, typ); c != nil && c.Status == metav1.ConditionFalse {
			return c
		}
	}
	return nil
}

// steady is since when the app has been well; the zero time while it is not.
func steady(app *cellv1.App) time.Time {
	var since time.Time
	for _, typ := range []string{condReady, condParts} {
		c := apimeta.FindStatusCondition(app.Status.Conditions, typ)
		switch {
		case c == nil && typ == condParts:
		case c == nil, c.Status != metav1.ConditionTrue:
			return time.Time{}
		case c.LastTransitionTime.After(since):
			since = c.LastTransitionTime.Time
		}
	}
	return since
}

// unhealthyTooLong reports since when the app is not well and whether that is
// longer than its manifest allows. One that answers all the while has
// partsGrace.
func (r *AppReconciler) unhealthyTooLong(app *cellv1.App) (time.Time, bool) {
	c := unwell(app)
	if c == nil {
		return time.Time{}, false
	}
	deadline := healthDeadline(app, app.Generation)
	if c.Type == condParts {
		deadline = max(deadline, partsGrace)
	}
	return c.LastTransitionTime.Time, r.now().Sub(c.LastTransitionTime.Time) > deadline
}

// partsGrace is how long an app that answers may wait for a part: a service of
// the cell that is away has a check and a task of its own after 10 minutes
// (health.CheckWorkloads), and is back before that after an update.
const partsGrace = 15 * time.Minute

const (
	// loginProxyPrefix starts the message of an app that passes its own
	// health check but is not served by the login proxy yet.
	loginProxyPrefix = string(cell.PartLoginProxy) + ": "
	reasonLoginProxy = "LoginProxyPending"
	// frontPrefix starts the message of an app whose routes wait for what
	// comes in front of it: the login proxy, a check of visitors, a rule for
	// who gets in (E-1249).
	frontPrefix = string(cell.PartFront) + ": "
	// resting is what an assistant says that is stopped (E-506, E-953).
	resting = "it rests: nothing of it runs, its memory stays"
	// loginProxyGrace is the extra time such an app gets: its login proxy
	// may still be pulled or starting, which is not the app's fault (E-75).
	loginProxyGrace = 10 * time.Minute

	// certPrefix starts the message of an app that runs and has no
	// certificate for its address yet; with reasonCertWaits only time helps
	// (E-477, E-948).
	certPrefix        = string(cell.PartCertificate) + ": "
	reasonCertPending = "CertificatePending"
	reasonCertWaits   = "CertificateWaits"

	// probeAnswered starts the message of an app that answered its health
	// check, with an error.
	probeAnswered = string(cell.PartHealth) + ": HTTP "

	// fluxPrefix starts the message of a Helm app whose chart source or
	// release Flux is not done with for the current spec yet: a Helm
	// action and its wait run before that.
	fluxPrefix        = "Flux: "
	reasonFluxPending = "FluxPending"

	// reasonUnfilled is the workload's of an app whose settings name something
	// the cell has no value for: the same settings never run, so nothing waits
	// for them (E-1249).
	reasonUnfilled = "Unfilled"
	unfilled       = "one of its settings needs something that this app does not have"
)

// neverRuns tells whether the app cannot run as the given spec generation or
// a newer one has it, however long anyone waits.
func neverRuns(app *cellv1.App, generation int64) bool {
	c := apimeta.FindStatusCondition(app.Status.Conditions, condWorkload)
	return c != nil && c.Status == metav1.ConditionFalse && c.Reason == reasonUnfilled && c.ObservedGeneration >= generation
}

// healthDeadline is how long the app may fail its health check for the
// given spec generation: the manifest's timeout, plus loginProxyGrace while
// the app passes its own check for that generation and waits only for the
// login proxy.
func healthDeadline(app *cellv1.App, generation int64) time.Duration {
	timeout := time.Duration(app.Spec.Health.TimeoutSeconds) * time.Second
	if timeout == 0 {
		timeout = 300 * time.Second
	}
	c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
	// The condition's own generation, not the status's: setPhase asks
	// before the status records the generation it just checked.
	if c != nil && c.Status == metav1.ConditionFalse && c.Reason == reasonLoginProxy && c.ObservedGeneration >= generation {
		timeout += loginProxyGrace
	}
	return timeout
}

func (r *AppReconciler) condition(app *cellv1.App, typ string, ok bool, reason, msg string) {
	status := metav1.ConditionFalse
	if ok {
		status = metav1.ConditionTrue
	}
	apimeta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: typ, Status: status, Reason: reason, Message: msg,
		ObservedGeneration: app.Generation, LastTransitionTime: metav1.NewTime(r.now()),
	})
}

// deleteOwn deletes o if the operator made it; one of that name the app or
// a person made stays.
func (r *AppReconciler) deleteOwn(ctx context.Context, o client.Object) error {
	if err := r.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
		return client.IgnoreNotFound(err)
	}
	if o.GetLabels()["app.kubernetes.io/managed-by"] != "cell-operator" {
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, o))
}

// obj names an object of a kind the operator has no Go type for.
func obj(gvk schema.GroupVersionKind, ns, name string) client.Object {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	u.SetNamespace(ns)
	u.SetName(name)
	return u
}

// apply server-side applies objects with the operator as field owner and
// returns the API server's answer for each (current generation and status,
// never a cached copy).
func (r *AppReconciler) apply(ctx context.Context, objs ...client.Object) ([]*unstructured.Unstructured, error) {
	return serverApply(ctx, r.Client, objs...)
}

func serverApply(ctx context.Context, c client.Client, objs ...client.Object) ([]*unstructured.Unstructured, error) {
	var applied []*unstructured.Unstructured
	for _, o := range objs {
		u, ok := o.(*unstructured.Unstructured)
		if !ok {
			askOften(o)
			m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(o)
			if err != nil {
				return nil, err
			}
			gvk, err := apiutil.GVKForObject(o, c.Scheme())
			if err != nil {
				return nil, err
			}
			u = &unstructured.Unstructured{Object: m}
			u.SetGroupVersionKind(gvk)
			unstructured.RemoveNestedField(u.Object, "status")
			unstructured.RemoveNestedField(u.Object, "metadata", "creationTimestamp")
			unstructured.RemoveNestedField(u.Object, "spec", "template", "metadata", "creationTimestamp")
		}
		gvk := u.GroupVersionKind()
		if err := c.Apply(ctx, client.ApplyConfigurationFromUnstructured(u), client.FieldOwner(fieldOwner), client.ForceOwnership); err != nil {
			return nil, fmt.Errorf("apply %s %s/%s: %w", gvk.Kind, u.GetNamespace(), u.GetName(), err)
		}
		u.SetGroupVersionKind(gvk)
		applied = append(applied, u)
	}
	return applied, nil
}

func findKind(objs []*unstructured.Unstructured, kind string) *unstructured.Unstructured {
	for _, o := range objs {
		if o.GetKind() == kind {
			return o
		}
	}
	return nil
}
