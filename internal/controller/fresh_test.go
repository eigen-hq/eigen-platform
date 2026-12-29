package controller

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A new app's parts start side by side (E-1236): while its database comes up,
// its own volume, program, address and login proxy are there already, and its
// images are on their way. An app people use keeps the order: nothing of it
// changes before its database is ready.
func TestNewAppStartsSideBySide(t *testing.T) {
	ctx := context.Background()
	gate, postgres, proxy, valkey := GateImage, PostgresImage, LoginProxyImage, CacheImage
	GateImage, PostgresImage, LoginProxyImage, CacheImage = "busybox:gate", "postgres:test", "proxy:test", "valkey:test"
	t.Cleanup(func() { GateImage, PostgresImage, LoginProxyImage, CacheImage = gate, postgres, proxy, valkey })
	id := &fakeIdentity{oidc: map[string]keycloak.OIDC{}, access: map[string][]string{}}
	r := &AppReconciler{Client: k8s, Identity: id, SystemCAs: []byte("SYSTEM ROOTS"),
		Probe: func(context.Context, string, string) error { return errors.New("connection refused") }}
	// at sets up an app that has the given version by now, "" for a new one.
	at := func(name, version, database string) *cellv1.App {
		t.Helper()
		if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-" + name}}); err != nil {
			t.Fatal(err)
		}
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, UID: "a1", Generation: 1}, Status: cellv1.AppStatus{Version: version},
			Spec: cellv1.AppSpec{Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x/books"}},
				Needs: cellv1.Needs{Database: &cellv1.Database{Engine: database}, Cache: &cellv1.Cache{Memory: resource.MustParse("64Mi")},
					Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/data"}}},
				Access: cellv1.Access{Subdomain: name, Port: 80, Auth: cellv1.Auth{Mode: "proxy"}}}}
		ok, wait, err := r.pass(app, nil).install(ctx)
		if err != nil || ok || !strings.HasPrefix(wait, "database: ") {
			t.Fatalf("%s: %v %q %v", name, ok, wait, err)
		}
		return app
	}
	there := func(app, name string, o client.Object) bool {
		return k8s.Get(ctx, client.ObjectKey{Namespace: "app-" + app, Name: name}, o) == nil
	}

	for engine, first := range map[string]string{"postgres": "postgres:test", "mariadb": "mariadb:test"} {
		name := "books-" + engine
		app := at(name, "", engine)
		for part, o := range map[string]client.Object{"data": &corev1.PersistentVolumeClaim{}, name: &appsv1.Deployment{}, cacheName: &appsv1.Deployment{}, loginProxy: &appsv1.Deployment{}} {
			if !there(name, part, o) {
				t.Errorf("%s: no %T %s beside the database", engine, o, part)
			}
		}
		if !there(name, name, &networkingv1.Ingress{}) {
			t.Errorf("%s: no address beside the database", engine)
		}
		var job batchv1.Job
		if !there(name, "pull-install", &job) {
			t.Fatalf("%s: nothing downloads", engine)
		}
		var images []string
		for _, v := range job.Spec.Template.Spec.Volumes {
			images = append(images, v.Image.Reference)
		}
		if !slices.Equal(images, []string{"busybox:gate", first, "valkey:test", "x/books:1", "proxy:test"}) || job.Spec.Template.Spec.NodeName != "" {
			t.Errorf("%s: it downloads %v", engine, images)
		}
		if apimeta.IsStatusConditionTrue(app.Status.Conditions, condDatabase) || apimeta.IsStatusConditionTrue(app.Status.Conditions, condWorkload) || app.Status.URL != "" {
			t.Errorf("%s: it says too much: %+v %s", engine, app.Status.Conditions, app.Status.URL)
		}
	}

	at("books-old", "1", "mariadb")
	if there("books-old", "books-old", &appsv1.Deployment{}) || there("books-old", "pull-install", &batchv1.Job{}) || !there("books-old", mysqlName, &appsv1.Deployment{}) {
		t.Error("an app people use changed before its database was ready")
	}
}

// The operator asks soon whether a program that just started answers, and less
// often the longer it takes; what tells the operator itself is not asked for
// (E-1236).
func TestLookAgain(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	r := &AppReconciler{Now: func() time.Time { return now }}
	app := &cellv1.App{}
	if got := r.lookAgain(app, "database: starting"); got != illEvery {
		t.Errorf("without a program: %v", got)
	}
	for since, want := range map[time.Duration]time.Duration{0: time.Second, 3 * time.Second: time.Second, 40 * time.Second: 5 * time.Second, time.Hour: illEvery} {
		app.Status.Conditions = []metav1.Condition{{Type: condWorkload, Status: metav1.ConditionTrue, LastTransitionTime: metav1.NewTime(now.Add(-since))}}
		if got := r.lookAgain(app, "health check: connection refused"); got != want {
			t.Errorf("%v after it started: %v, want %v", since, got, want)
		}
	}
	if got := r.lookAgain(app, signInAway); got != signInEvery {
		t.Errorf("while the sign-in restarts: %v", got)
	}
}
