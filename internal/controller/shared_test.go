package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A database of the cell on its own runs without a workload, and the apps
// that share it reach it with its owner's login (E-372); the rule that
// admits them follows who shares it.
func TestSharedDatabase(t *testing.T) {
	ctx := context.Background()
	block := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "ledger"}, Spec: cellv1.AppSpec{
		Title: "ledger", Version: "postgres", Backup: cellv1.BackupPolicy{Schedule: "none"},
		Needs:  cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}},
		Access: cellv1.Access{Subdomain: "db-ledger", Port: 5432, Auth: cellv1.Auth{Mode: "none"}},
	}}
	if err := k8s.Create(ctx, block); err != nil {
		t.Fatal(err)
	}
	sharer := func(name string) {
		t.Helper()
		spec := plainSpec(name)
		spec.Needs.SharedDatabase = "ledger"
		spec.Source.Image.Env = []corev1.EnvVar{{Name: "DB", Value: "{{ .database.host }}/{{ .database.name }}"}}
		if err := k8s.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}); err != nil {
			t.Fatal(err)
		}
	}
	// An app that shares it waits for it.
	sharer("shop")
	waitPhaseMessage(t, "shop", "database ledger is starting")

	setReady(t, mustGet(t, "app-ledger"))
	// Set up as an app is: a restore of it may start.
	if c := apimeta.FindStatusCondition(phase(t, "ledger", cellv1.PhaseReady).Status.Conditions, condWorkload); c == nil || c.Status != metav1.ConditionTrue {
		t.Errorf("workload condition %+v", c)
	}
	var routes networkingv1.IngressList
	if err := k8s.List(ctx, &routes, client.InNamespace("app-ledger")); err != nil || len(routes.Items) != 0 {
		t.Errorf("a database on its own has routes: %v %d", err, len(routes.Items))
	}

	d := kubelet(t, "app-shop", "shop")
	if env := d.Spec.Template.Spec.Containers[0].Env; len(env) == 0 || env[0].Value != "db-rw.app-ledger.svc.cluster.local/ledger" {
		t.Errorf("shop's database %v", env)
	}
	var owner, copied corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-ledger", Name: dbCredentials}, &owner); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-shop", Name: dbCredentials}, &copied); err != nil {
			return err
		}
		return holds(string(copied.Data["password"]) == string(owner.Data["password"]) && string(copied.Data["username"]) == "ledger", "login %v", copied.Data)
	})
	admits := func(want string) {
		t.Helper()
		eventually(t, func() error {
			var np networkingv1.NetworkPolicy
			err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-ledger", Name: sharedName}, &np)
			if want == "" {
				return holds(err != nil, "rule stays")
			}
			if err != nil {
				return err
			}
			got := fmt.Sprint(np.Spec.Ingress[0].From[0].NamespaceSelector.MatchExpressions[0].Values)
			return holds(got == want, "admits %s, want %s", got, want)
		})
	}
	admits("[app-shop]")
	// It does not switch to a database of its own: the copied login would
	// become its owner's.
	var shop cellv1.App
	if err := k8s.Get(ctx, client.ObjectKey{Name: "shop"}, &shop); err != nil {
		t.Fatal(err)
	}
	shop.Spec.Needs.SharedDatabase, shop.Spec.Needs.Database = "", &cellv1.Database{Engine: "postgres"}
	if err := k8s.Update(ctx, &shop); err == nil || !strings.Contains(err.Error(), "does not switch") {
		t.Errorf("switch to a database of its own: %v", err)
	}
	sharer("books")
	admits("[app-books app-shop]")

	// An app that stops sharing loses its way in and its copy of the login.
	if err := k8s.Get(ctx, client.ObjectKey{Name: "books"}, &shop); err != nil {
		t.Fatal(err)
	}
	shop.Spec.Needs.SharedDatabase, shop.Spec.Source.Image.Env = "", nil
	if err := k8s.Update(ctx, &shop); err != nil {
		t.Fatal(err)
	}
	admits("[app-shop]")
	gone(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-books", Name: dbCredentials}})
	// A database kept on trusted machines admits only apps that run there.
	if err := k8s.Get(ctx, client.ObjectKey{Name: "ledger"}, block); err != nil {
		t.Fatal(err)
	}
	block.Spec.Placement.Sensitive = true
	if err := k8s.Update(ctx, block); err != nil {
		t.Fatal(err)
	}
	admits("")
	waitPhaseMessage(t, "shop", "on trusted machines")
	gone(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shop", Name: dbCredentials}})

	for _, name := range []string{"shop", "books"} {
		if err := k8s.Delete(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}}); err != nil {
			t.Fatal(err)
		}
	}
	admits("")
}

func mustGet(t *testing.T, ns string) *unstructured.Unstructured {
	t.Helper()
	var u *unstructured.Unstructured
	eventually(t, func() (err error) { u, err = get(context.Background(), gvkCluster, ns, dbCluster); return err })
	return u
}

func waitPhaseMessage(t *testing.T, name, want string) {
	t.Helper()
	eventually(t, func() error {
		var app cellv1.App
		if err := k8s.Get(context.Background(), client.ObjectKey{Name: name}, &app); err != nil {
			return err
		}
		c := apimeta.FindStatusCondition(app.Status.Conditions, condDatabase)
		return holds(c != nil && strings.Contains(c.Message, want), "database condition %+v", c)
	})
}
