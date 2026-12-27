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
	block := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "stockroom"}, Spec: cellv1.AppSpec{
		Title: "stockroom", Version: "postgres", Backup: cellv1.BackupPolicy{Schedule: "none"},
		Needs:  cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}},
		Access: cellv1.Access{Subdomain: "db-stockroom", Port: 5432, Auth: cellv1.Auth{Mode: "none"}},
	}}
	if err := k8s.Create(ctx, block); err != nil {
		t.Fatal(err)
	}
	sharer := func(name string) {
		t.Helper()
		spec := plainSpec(name)
		spec.Needs.SharedDatabase = "stockroom"
		spec.Source.Image.Env = []corev1.EnvVar{{Name: "DB", Value: "{{ .database.host }}/{{ .database.name }}"}}
		if err := k8s.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}); err != nil {
			t.Fatal(err)
		}
	}
	// An app that shares it waits for it.
	sharer("stock-shop")
	waitPhaseMessage(t, "stock-shop", "database stockroom is starting")

	setReady(t, mustGet(t, "app-stockroom"))
	// Set up as an app is: a restore of it may start.
	ready := phase(t, "stockroom", cellv1.PhaseReady)
	if c := apimeta.FindStatusCondition(ready.Status.Conditions, condWorkload); c == nil || c.Status != metav1.ConditionTrue || ready.Status.WorkloadGeneration != ready.Generation {
		t.Errorf("workload condition %+v, generation %d of %d", c, ready.Status.WorkloadGeneration, ready.Generation)
	}
	var routes networkingv1.IngressList
	if err := k8s.List(ctx, &routes, client.InNamespace("app-stockroom")); err != nil || len(routes.Items) != 0 {
		t.Errorf("a database on its own has routes: %v %d", err, len(routes.Items))
	}

	d := kubelet(t, "app-stock-shop", "stock-shop")
	if env := d.Spec.Template.Spec.Containers[0].Env; len(env) == 0 || env[0].Value != "db-rw.app-stockroom.svc.cluster.local/stockroom" {
		t.Errorf("shop's database %v", env)
	}
	var owner, copied corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-stockroom", Name: dbCredentials}, &owner); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-stock-shop", Name: dbCredentials}, &copied); err != nil {
			return err
		}
		return holds(string(copied.Data["password"]) == string(owner.Data["password"]) && string(copied.Data["username"]) == "stockroom", "login %v", copied.Data)
	})
	admits := func(want string) {
		t.Helper()
		eventually(t, func() error {
			var np networkingv1.NetworkPolicy
			err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-stockroom", Name: sharedName}, &np)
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
	admits("[app-stock-shop]")
	// It does not switch to a database of its own: the copied login would
	// become its owner's.
	var shop cellv1.App
	eventually(t, func() error { // the operator writes its status meanwhile
		if err := k8s.Get(ctx, client.ObjectKey{Name: "stock-shop"}, &shop); err != nil {
			return err
		}
		shop.Spec.Needs.SharedDatabase, shop.Spec.Needs.Database = "", &cellv1.Database{Engine: "postgres"}
		err := k8s.Update(ctx, &shop)
		return holds(err != nil && strings.Contains(err.Error(), "does not switch"), "switch to a database of its own: %v", err)
	})
	sharer("stock-books")
	admits("[app-stock-books app-stock-shop]")

	// An app that stops sharing loses its way in and its copy of the login.
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Name: "stock-books"}, &shop); err != nil {
			return err
		}
		shop.Spec.Needs.SharedDatabase, shop.Spec.Source.Image.Env = "", nil
		return k8s.Update(ctx, &shop)
	})
	admits("[app-stock-shop]")
	gone(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-stock-books", Name: dbCredentials}})
	// A database kept on trusted machines admits only apps that run there.
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Name: "stockroom"}, block); err != nil {
			return err
		}
		block.Spec.Placement.Sensitive = true
		return k8s.Update(ctx, block)
	})
	admits("")
	waitPhaseMessage(t, "stock-shop", "on trusted machines")
	gone(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-stock-shop", Name: dbCredentials}})

	for _, name := range []string{"stock-shop", "stock-books"} {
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

// A MariaDB or MySQL of the cell on its own is shared like a PostgreSQL
// (E-418): its server is an app's, the apps that share it get its owner's
// login in db-credentials and reach it on 3306.
func TestSharedMySQL(t *testing.T) {
	ctx := context.Background()
	block := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "mysqlbook"}, Spec: cellv1.AppSpec{
		Title: "mysqlbook", Version: "mariadb", Backup: cellv1.BackupPolicy{Schedule: "none"},
		Needs:  cellv1.Needs{Database: &cellv1.Database{Engine: "mariadb"}},
		Access: cellv1.Access{Subdomain: "db-mysqlbook", Port: 3306, Auth: cellv1.Auth{Mode: "none"}},
	}}
	if err := k8s.Create(ctx, block); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, block)
	spec := plainSpec("mysqlbook-shop")
	spec.Needs.SharedDatabase = "mysqlbook"
	spec.Source.Image.Env = []corev1.EnvVar{{Name: "DB", Value: "{{ .database.scheme }}://{{ .database.user }}@{{ .database.host }}:{{ .database.port }}/{{ .database.name }}"}}
	shop := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "mysqlbook-shop"}, Spec: spec}
	if err := k8s.Create(ctx, shop); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, shop)
	waitPhaseMessage(t, "mysqlbook-shop", "database mysqlbook is starting")

	kubelet(t, "app-mysqlbook", mysqlName)
	phase(t, "mysqlbook", cellv1.PhaseReady)
	if _, err := get(ctx, gvkCluster, "app-mysqlbook", dbCluster); err == nil {
		t.Errorf("a MariaDB on its own got a PostgreSQL")
	}
	d := kubelet(t, "app-mysqlbook-shop", "mysqlbook-shop")
	if env := d.Spec.Template.Spec.Containers[0].Env; len(env) == 0 || env[0].Value != "mysql://mysqlbook@cell-mysql.app-mysqlbook.svc.cluster.local:3306/mysqlbook" {
		t.Errorf("shop's database %v", env)
	}
	var owner, copied corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-mysqlbook", Name: mysqlName}, &owner); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-mysqlbook-shop", Name: dbCredentials}, &copied); err != nil {
			return err
		}
		return holds(string(copied.Data["password"]) == string(owner.Data["password"]) && string(copied.Data["username"]) == "mysqlbook", "login %v", copied.Data)
	})
	eventually(t, func() error {
		var np networkingv1.NetworkPolicy
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-mysqlbook", Name: sharedName}, &np); err != nil {
			return err
		}
		return holds(np.Spec.PodSelector.MatchLabels[labelDatabase] == "mysqlbook" && np.Spec.Ingress[0].Ports[0].Port.IntValue() == mysqlPort &&
			fmt.Sprint(np.Spec.Ingress[0].From[0].NamespaceSelector.MatchExpressions[0].Values) == "[app-mysqlbook-shop]", "rule %+v", np.Spec)
	})
	// The login goes with the app.
	removeApp(t, shop)
	gone(t, &copied)
}
