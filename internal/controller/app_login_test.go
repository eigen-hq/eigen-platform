package controller

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An app whose login stands goes on while the sign-in is away: it is repaired
// and updated (E-1056). What the sign-in would have to do for the app first,
// such as letting fewer people in, waits, and nothing says it is done.
func TestAppWhileSignInAway(t *testing.T) {
	ctx := context.Background()
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-away"}}); err != nil {
		t.Fatal(err)
	}
	id, now := &fakeIdentity{oidc: map[string]keycloak.OIDC{}, access: map[string][]string{}}, time.Now()
	operator := func() *AppReconciler {
		return &AppReconciler{Client: k8s, Identity: id, SystemCAs: []byte("SYSTEM ROOTS"), BridgeImage: "bridge:test", calm: &calm{},
			Probe: func(context.Context, string, string) error { return nil }, Now: func() time.Time { return now }}
	}
	r := operator()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "away", UID: "away", Generation: 1}, Spec: cellv1.AppSpec{
		Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/away"}},
		Access: cellv1.Access{Subdomain: "away", Port: 80, Auth: cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}},
	}}
	// pass is one install; it tells how far it came: to the login, or to the app itself.
	pass := func(why string, runs bool) {
		t.Helper()
		r.calm.begin(app.Name, now)
		_, msg, err := r.install(ctx, app, nil)
		if err != nil || (msg == signInAway) == runs {
			t.Errorf("%s: %q, %v; want the app itself: %v", why, msg, err, runs)
		}
		c := apimeta.FindStatusCondition(app.Status.Conditions, condLogin)
		if (c.Status == metav1.ConditionTrue) != runs {
			t.Errorf("%s: %+v", why, c)
		}
		if a, _ := r.calm.of(app.Name, now); runs && id.away && a.until.After(now.Add(time.Minute)) {
			t.Errorf("%s: the login is tried again at %s, want within a minute", why, a.until)
		}
	}
	change := func(f func(*cellv1.AppSpec)) { f(&app.Spec); app.Generation++; now = now.Add(loginResync) }

	id.away = true
	pass("a new app has no login yet", false)
	id.away = false
	pass("the sign-in is back", true)
	id.away = true
	change(func(s *cellv1.AppSpec) { s.Version = "2" })
	pass("an update that leaves the login as it is", true)
	r = operator()
	pass("an operator that starts meanwhile", true)
	change(func(s *cellv1.AppSpec) { s.Access.Groups = []string{"finance"} })
	pass("fewer people", false)
	id.away = false
	pass("the sign-in is back for fewer people", true)
	if got := id.access["away"]; len(got) != 1 || got[0] != "finance" {
		t.Errorf("the app opens to %v", got)
	}

	// The login proxy an app no longer needs goes, and its client with it,
	// also when the sign-in is away at first.
	l := map[string]string{"app": "guard"}
	proxy := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "app-away", Name: loginProxy}, Spec: appsv1.DeploymentSpec{
		Selector: &metav1.LabelSelector{MatchLabels: l},
		Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: l}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "x", Image: "x"}}}},
	}}
	if err := k8s.Create(ctx, proxy); err != nil {
		t.Fatal(err)
	}
	for _, id.away = range []bool{true, false} {
		for range 2 { // it stays until the ingress knows that no route names it
			if err := r.dropSetupGuard(ctx, app); err != nil {
				t.Fatal(err)
			}
			now = now.Add(frontSettles)
		}
		if got := fmt.Sprint(id.deleted); (got == "[cell-setup-away]") == id.away {
			t.Errorf("sign-in away %v: clients %s gone", id.away, got)
		}
	}
	gone(t, proxy)
}

// watched looks at the cell after each write.
type watched struct {
	client.Client
	look func()
}

func (s watched) Apply(ctx context.Context, o runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	defer s.look()
	return s.Client.Apply(ctx, o, opts...)
}

func (s watched) Delete(ctx context.Context, o client.Object, opts ...client.DeleteOption) error {
	defer s.look()
	return s.Client.Delete(ctx, o, opts...)
}

// Whoever has an app open while its reach changes goes on. The ingress reads
// routes and what they name each in its own time, so at any step, and for a
// while before and after, what a route names is there and runs. Else people get
// its bare "404 page not found", or an empty page with HTTP 500.
func TestReachChangesUnderPeople(t *testing.T) {
	const notRunning = "the login is in front and does not run"
	ctx, ns, now := context.Background(), "app-crm", time.Date(2026, 12, 26, 2, 0, 0, 0, time.UTC)
	base := fakeClient(k8s.Scheme())
	proxy := client.ObjectKey{Namespace: ns, Name: loginProxy}
	broken, runs := map[string]bool{}, false
	began := now
	there, named := map[string]time.Time{}, map[string]time.Time{} // since when, and until when a route named it
	look := func() {
		var routes networkingv1.IngressList
		mws := &unstructured.UnstructuredList{}
		mws.SetGroupVersionKind(gvkMiddleware.GroupVersion().WithKind(gvkMiddleware.Kind + "List"))
		if err := errors.Join(base.List(ctx, &routes, client.InNamespace(ns)), base.List(ctx, mws, client.InNamespace(ns))); err != nil {
			t.Fatal(err)
		}
		is := map[string]time.Time{}
		for _, m := range mws.Items {
			is[m.GetName()] = now
			if at, ok := there[m.GetName()]; ok {
				is[m.GetName()] = at
			}
		}
		there = is
		for _, route := range routes.Items {
			for m := range strings.SplitSeq(route.Annotations[routerMiddlewares], ",") {
				if name, own := strings.CutPrefix(strings.TrimSuffix(m, "@kubernetescrd"), ns+"-"); own {
					named[name] = now
					if at, ok := there[name]; !ok || at.After(began) && now.Sub(at) < frontSettles {
						broken[route.Name+" names "+name+" too early"] = true
					}
					if name == authMiddle && !runs {
						broken[notRunning] = true
					}
				}
			}
		}
		for name, at := range named {
			if _, ok := there[name]; !ok && now.Sub(at) < frontSettles {
				broken[name+" is gone too early"] = true
			}
		}
	}
	r := &AppReconciler{Client: watched{base, look}, Identity: &fakeIdentity{}, Now: func() time.Time { return now }}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm"}, Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "crm", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}}}}
	pass := func() string {
		p := &installPass{AppReconciler: r, app: app, ns: ns, host: "crm.cell.example", svc: "crm", inside: []string{"10.0.0.0/8"}}
		if wait, err := p.hosts(ctx); err != nil || wait != "" {
			t.Fatal(wait, err)
		}
		wait, err := p.publish(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return wait
	}
	// Closely while the login starts and things settle, then in steps of ten seconds.
	later := func(waited time.Duration) time.Duration {
		step := time.Second
		if waited >= 20*time.Second {
			step = 10 * time.Second
		}
		now = now.Add(step)
		return waited + step
	}
	for i, reach := range []string{cellv1.AppReachAnyone, cellv1.AppReachSignedIn, cellv1.AppReachNetwork, cellv1.AppReachAnyone, cellv1.AppReachSignedIn} {
		app.Spec.Access.Reach = reach
		waited := time.Duration(0)
		for ; pass() != ""; waited = later(waited) {
			if waited > 2*frontWithin {
				t.Fatalf("%s: never there", reach)
			}
			// The login proxy takes ten seconds to start; the last one never does.
			var d appsv1.Deployment
			if err := base.Get(ctx, proxy, &d); err == nil && waited == 10*time.Second && i < 4 {
				d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
				if err := base.Status().Update(ctx, &d); err != nil {
					t.Fatal(err)
				}
				runs = true
			}
		}
		switch {
		case i == 4:
			// Better an error than an app that stays open to anyone.
			if waited != frontWithin || !broken[notRunning] {
				t.Errorf("a login that does not start keeps the app open for %s: %v", waited, broken)
			}
			return
		case len(broken) > 0:
			t.Errorf("%s: %v", reach, slices.Collect(maps.Keys(broken)))
		}
		clear(broken)
		for since := time.Duration(0); since < 40*time.Second; {
			since = later(since)
			if wait := pass(); wait != "" || len(broken) > 0 {
				t.Fatalf("%s, later: %q %v", reach, wait, slices.Collect(maps.Keys(broken)))
			}
		}
		if err := base.Get(ctx, proxy, &appsv1.Deployment{}); apierrors.IsNotFound(err) != (reach == cellv1.AppReachAnyone) {
			t.Errorf("%s: the login proxy: %v", reach, err)
		} else if err != nil {
			runs = false
		}
	}
}

// What the identity said last stands while it is away, and only then.
func TestLastSaid(t *testing.T) {
	var l lastSaid[string]
	away := fmt.Errorf("get: %w", keycloak.ErrAway)
	if _, err := l.or("", away); !errors.Is(err, keycloak.ErrAway) {
		t.Errorf("before any answer: %v", err)
	}
	for _, x := range []struct {
		said string
		err  error
		want string
		ok   bool
	}{{"one", nil, "one", true}, {"", away, "one", true}, {"", errors.New("refused"), "", false}, {"two", nil, "two", true}, {"", away, "two", true}} {
		if got, err := l.or(x.said, x.err); got != x.want || (err == nil) != x.ok {
			t.Errorf("%q, %v: got %q, %v", x.said, x.err, got, err)
		}
	}
}
