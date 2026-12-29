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
	// illEvery is how often the operator looks after an app that does not
	// run right; one that has not for longer than it may gets its whole pass
	// less and less often, down to every illFor (E-1117).
	illEvery = 10 * time.Second
	illFor   = time.Minute
	// signInEvery is how often an app that waits for the cell's sign-in asks
	// whether it answers: that is a restart of seconds (E-1236).
	signInEvery = 3 * time.Second
)

// calm remembers which apps a whole pass found well and nothing happened to
// since (E-991): those get a glance instead of the next whole pass. So do
// those it finds ill again and again (E-1117). It lives in memory, so an operator that starts goes over every app once. A nil calm
// remembers nothing: every pass is a whole one.
type calm struct {
	mu   sync.Mutex
	apps map[string]*calmApp
}

type calmApp struct {
	// news counts what happened to the app; known is the count before the
	// last whole pass read anything, if it found the app well or ill for
	// long, else 0.
	news, known int
	// ill is how long the operator waits between two whole passes over an
	// app it finds ill for long; 0 for any other.
	ill time.Duration
	// until is when the next whole pass is due.
	until time.Time
	// url and host are where the app answers its health check; none for a
	// database of its own. silent says that it did not answer there.
	url, host string
	silent    bool
	// told are the answers the last whole pass got where nothing tells the
	// operator of a change: the identity, the mail server, DNS, and what
	// people entered. The same answers again mean nothing changed (E-996).
	told map[string]answer
}

// answer is what the operator was told, and how it asks again.
type answer struct {
	was string
	ask func(context.Context) (string, error)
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
	c.change(app, func(a *calmApp) {
		ill := a.ill
		if a.known != a.news {
			ill = 0 // something happened: the app may be on its way back
		}
		*a = calmApp{news: a.news, until: now.Add(calmFor), ill: ill}
	})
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

// tell keeps an answer about the app for the glances after this whole pass:
// was is what it said, ask asks the same again.
func (c *calm) tell(app, about, was string, ask func(context.Context) (string, error)) {
	c.change(app, func(a *calmApp) {
		if a.told == nil {
			a.told = map[string]answer{}
		}
		a.told[about] = answer{was: was, ask: ask}
	})
}

// well says that a whole pass found the app well, which had heard news before
// it read anything: what happened since counts as unseen.
func (c *calm) well(app string, news int) {
	c.change(app, func(a *calmApp) { a.known, a.ill = news, 0 })
}

// sick says that a whole pass found the app ill, as it has been for long: the
// next one waits twice as long as the last, illFor at most.
func (c *calm) sick(app string, news int, now time.Time) {
	c.change(app, func(a *calmApp) {
		a.known, a.ill = news, min(max(2*a.ill, 2*illEvery), illFor)
		if at := now.Add(a.ill); at.Before(a.until) {
			a.until = at
		}
	})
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

// glance looks after an app that nothing happened to since its last whole
// pass: it asks whether the app answers, whether it is told the same about the
// app as before (calmApp.told), and where its second copies are. It returns
// when to look again, 0 when the app needs a whole pass: one that answered and
// does not now, one that did not and does.
func (r *AppReconciler) glance(ctx context.Context, app *cellv1.App) (time.Duration, error) {
	was, ok := r.calm.of(app.Name, r.now())
	if !ok {
		return 0, nil
	}
	for _, a := range was.told {
		if now, err := a.ask(ctx); err != nil || now != a.was {
			return 0, nil // the whole pass says what an error means for the app
		}
	}
	if was.ill > 0 {
		if was.url != "" && was.silent == (r.probe(ctx, was.url, was.host) == nil) {
			return 0, nil
		}
		return min(illEvery, max(was.until.Sub(r.now()), time.Second)), nil
	}
	if was.url != "" && r.probe(ctx, was.url, was.host) != nil {
		return 0, nil
	}
	if d := app.Status.Data; d != nil && d.SecondCopy != cellv1.CopyOff {
		before := app.Status.DeepCopy()
		if err := r.keepCopies(ctx, app); err != nil {
			return 0, err
		}
		if !equality.Semantic.DeepEqual(before, &app.Status) {
			return glanceEvery, r.Status().Update(ctx, app)
		}
	}
	return glanceEvery, nil
}

// credentialStore is where the API keeps what people entered for the app;
// empty while nobody entered anything.
func (r *AppReconciler) credentialStore(ctx context.Context, app *cellv1.App) (*corev1.Secret, error) {
	var s corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(app.Name, app.Spec.Owner)}, &s)
	return &s, client.IgnoreNotFound(err)
}

// expects tells whether something of a healthy app may change with nothing
// that says so to the operator, and no single question tells (calmApp.told),
// so that it goes over the whole app each time: a certificate on its way, a
// port it waits for, a copy, an app cut off or not set up yet.
func expects(app *cellv1.App) bool {
	st := &app.Status
	waits := func(d *cellv1.DomainStatus) bool { return d != nil && d.State == cellv1.DomainIssuing }
	return app.Spec.CopyOf != nil || app.Spec.Guarded() || app.CutOff() || waits(st.Domain) ||
		slices.ContainsFunc(st.Aliases, func(d cellv1.DomainStatus) bool { return waits(&d) }) ||
		slices.ContainsFunc(st.Hosts, func(h cellv1.HostStatus) bool { return waits(h.Domain) }) || shut(app)
}

// shut tells whether a port of the app is not open yet, or its database not
// for the clients outside the cell.
func shut(app *cellv1.App) bool {
	is := func(state string) bool { return state != cellv1.PortOpen && state != cellv1.PortInternal }
	return slices.ContainsFunc(app.Status.Ports, func(p cellv1.PortStatus) bool { return is(p.State) }) ||
		app.Status.Outside != nil && is(app.Status.Outside.State)
}
