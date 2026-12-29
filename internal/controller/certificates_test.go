package controller

import (
	"context"
	"fmt"
	"slices"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A restore test's copy needs nothing that has nothing to do with the
// backup: it comes up without a certificate, a route, an address, a login
// in front or a call server, and nobody reaches it (E-476).
func TestRestoreTestCopyIsHidden(t *testing.T) {
	SFUImage = "livekit:test"
	t.Run("behind the cell login", func(t *testing.T) {
		spec := plainSpec("ledger")
		spec.Access.Auth.Mode = "proxy"
		hiddenCopy(t, "ledger", spec)
	})
	// What the copy goes without is empty in its templates.
	t.Run("with a host and a call server", func(t *testing.T) {
		spec := plainSpec("meet")
		spec.Access.Hosts = []cellv1.Host{{Name: "api", Subdomain: "meet-api"}}
		spec.Needs = cellv1.Needs{SFU: &cellv1.SFU{}}
		spec.Source.Image.Env = []corev1.EnvVar{{Name: "SFU", Value: "{{ .sfu.url }}"}, {Name: "API", Value: "{{ .access.hosts.api }}"}}
		env := hiddenCopy(t, "meet", spec)
		if !slices.Contains(env, corev1.EnvVar{Name: "SFU"}) || !slices.Contains(env, corev1.EnvVar{Name: "API"}) {
			t.Errorf("env %v", env)
		}
	})
}

// hiddenCopy runs a restore test's copy of an app and returns the copy's env.
func hiddenCopy(t *testing.T, name string, spec cellv1.AppSpec) []corev1.EnvVar {
	ctx := context.Background()
	spec.Needs.Certificate = true
	original := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}
	if err := k8s.Create(ctx, original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeApp(t, original) })
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name + restoreTestSuffix, Labels: map[string]string{cellv1.LabelRestoreTest: name}},
		Spec: original.CopySpec(name+"-1", restoreTestSuffix, "restore test")}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeApp(t, app) })
	healthy.Store(app.Name, true)
	// Nobody plays cert-manager here: the app starts on a certificate it
	// signed itself.
	ns := Namespace(app.Name)
	d := kubelet(t, ns, app.Name)
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		if app.Status.Phase != cellv1.PhaseReady {
			return fmt.Errorf("phase %s %+v", app.Status.Phase, app.Status.Conditions)
		}
		return nil
	})
	if app.Status.URL != "" {
		t.Errorf("address %s", app.Status.URL)
	}
	for _, c := range []string{app.Name + "-tls", appCert(app), sfuName + "-tls"} {
		if _, err := get(ctx, gvkCertificate, ns, c); !apierrors.IsNotFound(err) {
			t.Errorf("certificate %s: %v", c, err)
		}
	}
	var ings networkingv1.IngressList
	if err := k8s.List(ctx, &ings, client.InNamespace(ns)); err != nil || len(ings.Items) != 0 {
		t.Errorf("routes: %v %+v", err, ings.Items)
	}
	// Also a route of its chart's own leads nowhere.
	var np networkingv1.NetworkPolicy
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: appNetwork}, &np); err != nil {
		t.Fatal(err)
	}
	for _, p := range np.Spec.Ingress[0].From {
		if p.NamespaceSelector != nil && p.NamespaceSelector.MatchLabels[corev1.LabelMetadataName] == "kube-system" {
			t.Errorf("the ingress reaches it: %+v", np.Spec.Ingress)
		}
	}
	return d.Spec.Template.Spec.Containers[0].Env
}

// Nobody opens a person's own assistant at an address, so it needs none to
// run: no certificate it could wait for, no route and no login in front. One
// that had them from before loses them and runs on (E-1629).
func TestAssistantHasNoAddress(t *testing.T) {
	ctx := context.Background()
	mail := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "firma.example"}}
	if err := k8s.Create(ctx, mail); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, mail) })
	spec := plainSpec("mika")
	spec.Owner, spec.Assistant, spec.Access.Auth.Mode = "ada", &cellv1.AssistantSettings{}, "proxy"
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "mika"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeApp(t, app) })
	healthy.Store(app.Name, true)
	ns := Namespace(app.Name)
	kubelet(t, ns, app.Name)
	ready := func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		if app.Status.Phase != cellv1.PhaseReady || app.Status.ObservedGeneration != app.Generation {
			return fmt.Errorf("phase %s %+v", app.Status.Phase, app.Status.Conditions)
		}
		return nil
	}
	eventually(t, ready)
	bare := func() error {
		if app.Status.URL != "" {
			return fmt.Errorf("address %s", app.Status.URL)
		}
		if _, err := get(ctx, gvkCertificate, ns, app.Name+"-tls"); !apierrors.IsNotFound(err) {
			return fmt.Errorf("certificate: %v", err)
		}
		var ings networkingv1.IngressList
		if err := k8s.List(ctx, &ings, client.InNamespace(ns)); err != nil || len(ings.Items) != 0 {
			return fmt.Errorf("routes: %v %d", err, len(ings.Items))
		}
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: loginProxy}, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
			return fmt.Errorf("login proxy: %v", err)
		}
		return nil
	}
	if err := bare(); err != nil {
		t.Error(err)
	}
	var np networkingv1.NetworkPolicy
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: appNetwork}, &np); err != nil {
		t.Fatal(err)
	}
	for _, p := range np.Spec.Ingress[0].From {
		if p.NamespaceSelector != nil && p.NamespaceSelector.MatchLabels[corev1.LabelMetadataName] == "kube-system" {
			t.Errorf("the ingress reaches it: %+v", np.Spec.Ingress)
		}
	}

	// As the version before left it.
	before := ingress(app, "mika.example.com", app.Name, nil, "", nil, cell.UnderAttack{}, false)
	before = append(before, loginProxyObjects(app, "mika.example.com", "", "auth.example.com")...)
	for _, o := range before {
		if _, err := serverApply(ctx, k8s, o); err != nil {
			t.Fatal(err)
		}
	}
	was := app.DeepCopy()
	app.Status.URL = "https://mika.example.com"
	if err := k8s.Status().Patch(ctx, app, client.MergeFrom(was)); err != nil {
		t.Fatal(err)
	}
	was = app.DeepCopy()
	app.Spec.Assistant.QuietFrom = "21:00"
	if err := k8s.Patch(ctx, app, client.MergeFrom(was)); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		if err := ready(); err != nil {
			return err
		}
		return bare()
	})
}

// A removed app's certificate waits for its next installation,
// which then asks Let's Encrypt for none (E-477); one of the cell's own
// authority, which has no limit, goes.
func TestCertificateKept(t *testing.T) {
	ctx := context.Background()
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.CredentialsNamespace}}); err != nil && !apierrors.IsAlreadyExists(err) {
		t.Fatal(err)
	}
	for _, public := range []bool{true, false} {
		name := fmt.Sprintf("kiosk-%v", public)
		host := name + ".cell.localhost"
		install := func() *cellv1.App {
			t.Helper()
			app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: plainSpec(name)}
			if err := k8s.Create(ctx, app); err != nil {
				t.Fatal(err)
			}
			healthy.Store(name, true)
			kubelet(t, "app-"+name, name)
			return app
		}
		app := install()
		issued(t, name, host)
		crt, key, err := serverCert(host)
		if err != nil {
			t.Fatal(err)
		}
		// As cert-manager writes it.
		sec := &corev1.Secret{Type: corev1.SecretTypeTLS, Data: map[string][]byte{corev1.TLSCertKey: []byte(crt), corev1.TLSPrivateKeyKey: []byte(key)},
			ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + name, Name: name + "-tls", Annotations: map[string]string{
				"cert-manager.io/certificate-name": name + "-tls", "cert-manager.io/issuer-name": cell.Issuer, "cert-manager.io/issuer-kind": "ClusterIssuer"}}}
		if !public {
			sec.Data["ca.crt"] = []byte(crt)
		}
		if err := k8s.Create(ctx, sec); err != nil {
			t.Fatal(err)
		}
		removeApp(t, app)
		kept := client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: keptName(name+"-tls", []string{host})}
		if err := k8s.Get(ctx, kept, &corev1.Secret{}); (err == nil) != public {
			t.Fatalf("%s kept: %v", name, err)
		}
		if !public {
			continue
		}
		// Nor does the web address take the one whose key the app reads.
		if keptName(name+"-cert", []string{host}) == kept.Name {
			t.Error("one slot for the app's own certificate and its address's")
		}
		gone(t, sec.DeepCopy())

		app = install()
		t.Cleanup(func() { removeApp(t, app) })
		eventually(t, func() error {
			var s corev1.Secret
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(sec), &s); err != nil {
				return err
			}
			if string(s.Data[corev1.TLSCertKey]) != crt || string(s.Data[corev1.TLSPrivateKeyKey]) != key || s.Annotations["cert-manager.io/issuer-name"] != cell.Issuer {
				return fmt.Errorf("another certificate: %v", s.Annotations)
			}
			return nil
		})
		gone(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: kept.Namespace, Name: kept.Name}})
	}
}
