package controller

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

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
		if err := r.dropSetupGuard(ctx, app); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(id.deleted); (got == "[cell-setup-away]") == id.away {
			t.Errorf("sign-in away %v: clients %s gone", id.away, got)
		}
	}
	gone(t, proxy)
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
