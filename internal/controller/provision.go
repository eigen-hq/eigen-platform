package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/scim"
)

// condProvisioned says whether the app knows the cell's people as the
// identity has them (E-428).
const condProvisioned = "Provisioned"

// provisionEvery is how often the people are pushed when nothing tells of a
// change: for one made in the identity itself, and for an app that did not
// answer. Short: a desktop app's session in the app ends only when the app
// hears its person is locked or gone.
const provisionEvery = time.Minute

// provisionAtMost is how long one app may keep the others waiting, such as one
// that hangs at each person. The rest of its people come with the next pass.
const provisionAtMost = 3 * time.Minute

// ProvisionPeople reads the identity's accounts and who may use an app;
// implemented by *keycloak.Client.
type ProvisionPeople interface {
	ListUsers(ctx context.Context) ([]keycloak.User, error)
	CheckAccess(ctx context.Context, slug, username string) (bool, error)
}

// Provisioner keeps the people of every app that asks for it
// (spec.provisioning, E-428) as the identity has them: each pass reads the
// identity once, then per running company app what the app has, and
// changes only what differs. The identity is the truth: a person the app
// lacks is created, a changed address or name written, a locked person or
// one outside the app's groups made inactive, and an entry whose subject
// the identity no longer has deleted. Nothing is deleted after the
// identity could not be read. Each app's outcome is its condition
// Provisioned. Personal apps and copies are left alone.
type Provisioner struct {
	Client client.Client
	// Reader reads the token Secrets uncached.
	Reader client.Reader
	People ProvisionPeople
	HTTP   *http.Client
}

// SetupWithManager makes a pass at once when the API changed people or groups,
// and when an app runs or the identity knows who may open it now (E-1459): an
// app that hears of it later turns away the assistant of someone who was just
// let in, and still serves someone who was just locked out. A hundred people
// who come in one go are not a hundred passes over everybody: after each pass
// comes a rest, and what changes until then is in one.
func (p *Provisioner) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: system(cell.People)}}
	})
	opened := builder.WithPredicates(predicate.Funcs{UpdateFunc: func(e event.UpdateEvent) bool {
		before, ok := e.ObjectOld.(*cellv1.App)
		after, ok2 := e.ObjectNew.(*cellv1.App)
		return ok && ok2 && provisioned(after) && after.Status.Phase == cellv1.PhaseReady &&
			(before.Status.Phase != after.Status.Phase || before.Status.ObservedGeneration != after.Status.ObservedGeneration)
	}})
	var rests time.Time // until then; there is one pass at a time
	return ctrl.NewControllerManagedBy(mgr).Named("people").
		For(&corev1.ConfigMap{}, named(cell.People)).
		Watches(&cellv1.App{}, one, opened).
		Complete(reconcile.Func(func(ctx context.Context, _ reconcile.Request) (reconcile.Result, error) {
			if left := time.Until(rests); left > 0 {
				return reconcile.Result{RequeueAfter: left}, nil
			}
			start := time.Now()
			// Said and not returned: one app that does not answer would have
			// all the others asked again within moments.
			if err := p.Provision(ctx); err != nil {
				ctrl.LoggerFrom(ctx).Error(err, "provisioning people to apps")
			}
			rests = time.Now().Add(min(max(5*time.Since(start), time.Second), provisionEvery))
			return reconcile.Result{RequeueAfter: provisionEvery}, nil
		}))
}

// provisioned: the app asks for people and is one that gets them.
func provisioned(app *cellv1.App) bool {
	return app.Spec.Provisioning != nil && app.Spec.Owner == "" && app.Spec.CopyOf == nil &&
		app.Spec.Access.Auth.Mode == "oidc" && app.DeletionTimestamp == nil
}

// Provision runs one pass over every app.
func (p *Provisioner) Provision(ctx context.Context) error {
	var apps cellv1.AppList
	if err := p.Client.List(ctx, &apps); err != nil {
		return err
	}
	var due []*cellv1.App
	for i := range apps.Items {
		if app := &apps.Items[i]; provisioned(app) && app.Status.Phase == cellv1.PhaseReady {
			due = append(due, app)
		}
	}
	if len(due) == 0 {
		return nil
	}
	users, err := p.People.ListUsers(ctx)
	if err != nil {
		return fmt.Errorf("reading the identity's people: %w", err)
	}
	if len(users) == 0 {
		// A realm always holds its admins: an empty answer would delete
		// everyone.
		return errors.New("the identity listed no people; nothing pushed")
	}
	var errs []error
	for _, app := range due {
		its, done := context.WithTimeout(ctx, provisionAtMost)
		n, err := p.provisionApp(its, app, users)
		done()
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", app.Name, err))
		}
		if err := p.record(ctx, app, n, err); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (p *Provisioner) provisionApp(ctx context.Context, app *cellv1.App, users []keycloak.User) (int, error) {
	sc := app.Spec.Provisioning.SCIM
	var sec corev1.Secret
	// The generated secret of needs.secrets, as the reconciler names it.
	if err := p.Reader.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: "secret-" + sc.Secret}, &sec); err != nil {
		return 0, fmt.Errorf("the token in secret %s: %w", sc.Secret, err)
	}
	if len(sec.Data["password"]) == 0 {
		return 0, fmt.Errorf("the token in secret %s is empty", sc.Secret)
	}
	host := strings.TrimPrefix(app.Status.URL, "https://")
	base, err := serviceURL(app, map[string]any{
		"app":    map[string]any{"name": app.Name, "version": app.Spec.Version, "digest": versionDigest(app), "namespace": Namespace(app.Name)},
		"access": map[string]any{"host": host, "url": app.Status.URL},
	}, sc.Path)
	if err != nil {
		return 0, err
	}
	c := &scim.Client{Base: base, Token: string(sec.Data["password"]), HTTP: p.HTTP}
	// An app without groups is open to everyone who works here; someone from
	// outside has to be let in (E-939).
	guests := map[string]bool{}
	for _, u := range users {
		guests[u.Username] = slices.Contains(u.Groups, cell.GuestGroup)
	}
	may := func(username string) (bool, error) {
		if len(cell.OpensTo(&app.Spec)) == 0 && !guests[username] {
			return true, nil
		}
		return p.People.CheckAccess(ctx, app.Name, username)
	}
	return syncPeople(ctx, c, users, may)
}

// syncPeople makes the app's users what the identity says (scim.Sync), and
// returns how many may use the app. Machine and support accounts sign in to
// no app, and the app finds people by their address, the one on the cell
// when they were given none (E-540); a locked person, or one outside the
// app's groups, is inactive.
func syncPeople(ctx context.Context, c *scim.Client, users []keycloak.User, may func(username string) (bool, error)) (int, error) {
	known := map[string]bool{}
	var want []scim.User
	active := 0
	for _, u := range users {
		known[u.UID] = true
		if u.Machine || u.Support != nil || u.Address == "" || u.UID == "" {
			continue
		}
		ok := u.Active
		if ok {
			var err error
			if ok, err = may(u.Username); err != nil {
				return 0, err
			}
		}
		if ok {
			active++
		}
		want = append(want, scim.Person(u.UID, u.Address, u.Name, u.Preferences.Language, ok))
	}
	return active, c.Sync(ctx, func(id string) bool { return known[id] }, want)
}

// record keeps the outcome as the app's condition Provisioned, written
// only when it changed.
func (p *Provisioner) record(ctx context.Context, app *cellv1.App, people int, failed error) error {
	who := fmt.Sprintf("%d people", people)
	if people == 1 {
		who = "1 person"
	}
	c := metav1.Condition{Type: condProvisioned, Status: metav1.ConditionTrue, Reason: "PeopleUpToDate",
		Message: who + " may use it, as the identity has them", ObservedGeneration: app.Generation}
	if failed != nil {
		c.Status, c.Reason = metav1.ConditionFalse, "PeopleNotUpToDate"
		c.Message = "The app does not know its newest people yet. The platform tries again every minute. " + failed.Error()
	}
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var cur cellv1.App
		if err := p.Client.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			return client.IgnoreNotFound(err)
		}
		if old := apimeta.FindStatusCondition(cur.Status.Conditions, condProvisioned); old != nil &&
			old.Status == c.Status && old.Reason == c.Reason && old.Message == c.Message {
			return nil
		}
		c.LastTransitionTime = metav1.Now()
		apimeta.SetStatusCondition(&cur.Status.Conditions, c)
		return p.Client.Status().Update(ctx, &cur)
	})
}
