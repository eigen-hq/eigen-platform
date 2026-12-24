package controller

import (
	"context"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const (
	// glanceEvery is how often the operator looks whether a healthy app
	// still answers.
	glanceEvery = 30 * time.Second
	// calmFor is how long a healthy app keeps its parts as they are before
	// the operator goes over all of them again. Whatever happens to the app
	// goes over them at once; this heals what changed unnoticed.
	calmFor = 5 * time.Minute
)

// calm remembers which apps a whole pass found well and nothing happened to
// since (E-991): those get a glance instead of the next whole pass. It lives
// in memory, so an operator that starts goes over every app once. A nil calm
// remembers nothing: every pass is a whole one.
type calm struct {
	mu   sync.Mutex
	apps map[string]*calmApp
}

type calmApp struct {
	// news counts what happened to the app; known is the count before the
	// last whole pass read anything, if it found the app well, else 0.
	news, known int
	// until is when the next whole pass is due.
	until time.Time
	// url and host are where the app answers its health check; none for a
	// database of its own.
	url, host string
	// credentials is the version of what people entered for the app.
	credentials string
}

// change changes what calm knows of the app.
func (c *calm) change(app string, f func(*calmApp)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.apps[app]
	if a == nil {
		if c.apps == nil {
			c.apps = map[string]*calmApp{}
		}
		a = &calmApp{news: 1}
		c.apps[app] = a
	}
	f(a)
}

// stir says that something happened to the app.
func (c *calm) stir(app string) {
	c.change(app, func(a *calmApp) { a.news++ })
}

// heard is the count of what happened to the app until now.
func (c *calm) heard(app string) (news int) {
	c.change(app, func(a *calmApp) { news = a.news })
	return news
}

// begin starts a whole pass.
func (c *calm) begin(app string, now time.Time) {
	c.change(app, func(a *calmApp) { *a = calmApp{news: a.news, until: now.Add(calmFor)} })
}

// by makes the next whole pass due at the given time at the latest: what the
// app waits for by the clock tells nobody.
func (c *calm) by(app string, at time.Time) {
	c.change(app, func(a *calmApp) {
		if at.Before(a.until) {
			a.until = at
		}
	})
}

// well says that a whole pass found the app well, which had heard news before
// it read anything: what happened since counts as unseen.
func (c *calm) well(app string, news int) {
	c.change(app, func(a *calmApp) { a.known = news })
}

// of returns what a glance needs, if one is enough now.
func (c *calm) of(app string, now time.Time) (is calmApp, ok bool) {
	c.change(app, func(a *calmApp) { is, ok = *a, a.known == a.news && now.Before(a.until) })
	return is, ok
}

// forget lets go of an app that is gone.
func (c *calm) forget(app string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.apps, app)
}

// wakes are the apps f names for an object: something happened to them.
func (r *AppReconciler) wakes(f handler.MapFunc) handler.EventHandler {
	return handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, o client.Object) []reconcile.Request {
		out := f(ctx, o)
		for _, q := range out {
			r.calm.stir(q.Name)
		}
		return out
	})
}

// glance looks after an app that was well and that nothing happened to since:
// it asks whether the app answers, whether people entered a credential anew,
// and where its second copies are. false when the app needs a whole pass.
func (r *AppReconciler) glance(ctx context.Context, app *cellv1.App) (bool, error) {
	was, ok := r.calm.of(app.Name, r.now())
	if !ok {
		return false, nil
	}
	if len(app.Spec.Needs.Credentials) > 0 {
		// The API writes them where no watch of the operator looks.
		store, err := r.credentialStore(ctx, app)
		if err != nil || store.ResourceVersion != was.credentials {
			return false, err
		}
	}
	if was.url != "" && r.probe(ctx, was.url, was.host) != nil {
		return false, nil
	}
	if app.Spec.SecondCopy {
		before := app.Status.DeepCopy()
		if err := r.keepCopies(ctx, app); err != nil {
			return false, err
		}
		if !equality.Semantic.DeepEqual(before, &app.Status) {
			return true, r.Status().Update(ctx, app)
		}
	}
	return true, nil
}

// credentialStore is where the API keeps what people entered for the app;
// empty while nobody entered anything.
func (r *AppReconciler) credentialStore(ctx context.Context, app *cellv1.App) (*corev1.Secret, error) {
	var s corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(app.Name, app.Spec.Owner)}, &s)
	return &s, client.IgnoreNotFound(err)
}

// expects tells whether something of a healthy app may change with nothing
// that says so to the operator, so that it goes over the whole app each time:
// a name that is not live yet, a port it waits for, the addresses of a
// device's name, a person's address an assistant reads.
func expects(app *cellv1.App) bool {
	st := &app.Status
	waits := func(d *cellv1.DomainStatus) bool { return d != nil && d.State != cellv1.DomainLive }
	shut := func(state string) bool { return state != cellv1.PortOpen && state != cellv1.PortInternal }
	return app.Spec.IsAssistant() || app.Spec.CopyOf != nil || app.Spec.Guarded() || app.CutOff() ||
		len(st.Without) > 0 || len(st.OfficeNames) > 0 || waits(st.Domain) ||
		slices.ContainsFunc(st.Aliases, func(d cellv1.DomainStatus) bool { return waits(&d) }) ||
		slices.ContainsFunc(st.Hosts, func(h cellv1.HostStatus) bool { return waits(h.Domain) }) ||
		slices.ContainsFunc(st.Ports, func(p cellv1.PortStatus) bool { return shut(p.State) }) ||
		st.Outside != nil && shut(st.Outside.State)
}
