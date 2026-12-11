package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A copy starts like the app on a new cell, with keys of its own, and fills
// itself, its original's keys included (E-500), from the backup it names by
// a restore of its own, which goes with it (E-318). Its copyOf never changes.
func TestCopyOfApp(t *testing.T) {
	ctx := context.Background()
	orig := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-abacus"}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-abacus", Name: "secret-key"}, Data: map[string][]byte{"password": []byte("the-original-key")}}
	spec := cellv1.AppSpec{
		Version: "1.0",
		Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/abacus"}},
		Needs:   cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/data"}}, Secrets: []string{"key"}},
		Access:  cellv1.Access{Subdomain: "abacus", Port: 8080, Auth: cellv1.Auth{Mode: "none"}},
		Backup:  cellv1.BackupPolicy{Schedule: "none"},
	}
	original := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "abacus"}, Spec: spec}
	for _, o := range []client.Object{orig, secret, original} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { removeApp(t, original) })
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "abacus-copy"}, Spec: *spec.DeepCopy()}
	app.Spec.CopyOf = &cellv1.CopyOf{App: "abacus", Backup: "abacus-1"}
	app.Spec.Access.Subdomain = "abacus-copy"
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeApp(t, app) })

	eventually(t, func() error {
		var s corev1.Secret
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-abacus-copy", Name: "secret-key"}, &s); err != nil {
			var a cellv1.App
			_ = k8s.Get(ctx, client.ObjectKeyFromObject(app), &a)
			return fmt.Errorf("%v; app %s %+v", err, a.Status.Phase, a.Status.Conditions)
		}
		if v := string(s.Data["password"]); v == "" || v == "the-original-key" {
			return fmt.Errorf("copy's secret %q", v)
		}
		return nil
	})
	// Its namespace names its original: its removal takes it along.
	var ns corev1.Namespace
	if err := k8s.Get(ctx, client.ObjectKey{Name: "app-abacus-copy"}, &ns); err != nil || ns.Annotations[cellv1.AnnotationCopyOf] != "abacus" {
		t.Errorf("copy's namespace: %v %v", err, ns.Annotations)
	}
	eventually(t, func() error {
		var list cellv1.RestoreList
		if err := k8s.List(ctx, &list); err != nil {
			return err
		}
		for _, rs := range list.Items {
			if rs.Spec.App == app.Name {
				if rs.Spec.Backup != "abacus-1" || len(rs.OwnerReferences) != 1 || rs.OwnerReferences[0].Name != app.Name {
					return fmt.Errorf("restore %+v %v", rs.Spec, rs.OwnerReferences)
				}
				return nil
			}
		}
		return fmt.Errorf("no restore of the copy yet")
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	app.Spec.CopyOf.App = "other"
	if err := k8s.Update(ctx, app); err == nil {
		t.Error("copyOf changed")
	}
}

// A copy, also one of a database of the cell, never starts in a namespace
// another app left behind: its removal would delete it (E-318).
func TestCopyForeignNamespace(t *testing.T) {
	ctx := context.Background()
	left := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ledger-copy", Labels: map[string]string{cellv1.LabelRetained: "true"}}}
	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-config"}, Data: map[string]string{"domain": "cell.test"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "ledger-copy"}, Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "ledger", Backup: "ledger-1"},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	r := &AppReconciler{Client: fakeClient(k8s.Scheme(), left, config)}
	if _, wait, err := r.install(ctx, app, nil); err != nil || !strings.Contains(wait, "left behind") {
		t.Errorf("wait %q, err %v", wait, err)
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(left), left); err != nil || left.Annotations[cellv1.AnnotationCopyOf] != "" {
		t.Errorf("the namespace was taken over: %v %v", err, left.Annotations)
	}
}
