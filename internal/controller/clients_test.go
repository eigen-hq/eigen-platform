package controller

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An app's own clients on people's devices (E-331) each get a public login
// client whose tokens are meant for the app, open to the app's groups; a
// client the app drops goes, and all go with the app.
func TestAppClients(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("office")
	spec.Access.Auth = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"},
		BackchannelLogout: &cellv1.BackchannelLogout{Path: "/logout/backchannel", SessionRequired: true}}
	spec.Access.Groups = []string{"staff"}
	spec.Access.Clients = []cellv1.Client{
		{Name: "mobile", RedirectURIs: []string{"/app/callback", "com.example.office:/callback"}},
		{Name: "cli", RedirectURIs: []string{"http://127.0.0.1/callback"}},
	}
	// It hears of people's requests, each event signed with a key of its own (E-495).
	spec.Access.PlatformAPI, spec.Access.PlatformEvents = []string{"getMyRequest"}, &cellv1.PlatformEvents{Path: "/hooks/platform"}
	spec.Source.Image.Env = []corev1.EnvVar{{Name: "MOBILE", Value: "{{ .clients.mobile.clientId }}"},
		{Name: "EVENTS", Value: "{{ .auth.platformEvents.secretName }}"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	login := func(id string) (keycloak.OIDC, []string) {
		t.Helper()
		var o keycloak.OIDC
		var groups []string
		eventually(t, func() error {
			ident.mu.Lock()
			defer ident.mu.Unlock()
			var ok bool
			if o, ok = ident.oidc[id]; !ok {
				return fmt.Errorf("no client %s", id)
			}
			if groups, ok = ident.access[id]; !ok {
				return fmt.Errorf("no access for %s", id)
			}
			return nil
		})
		return o, groups
	}
	o, groups := login("office_mobile")
	if !o.Public || o.Audience != "office" || o.ClientSecret != "" || fmt.Sprint(groups) != "[staff]" ||
		fmt.Sprint(o.RedirectURIs) != "[https://office.cell.localhost/app/callback com.example.office:/callback]" {
		t.Errorf("mobile %+v, groups %v", o, groups)
	}
	if o, _ := login("office_cli"); fmt.Sprint(o.RedirectURIs) != "[http://127.0.0.1/callback]" || o.BackchannelLogoutURL != "" {
		t.Errorf("cli %+v", o)
	}
	// The identity reaches the app's back channel at its service (E-428).
	if o, _ := login("office"); o.BackchannelLogoutURL != "http://office.app-office.svc.cluster.local:80/logout/backchannel" || !o.BackchannelSessionRequired {
		t.Errorf("app %+v", o)
	}
	var d appsv1.Deployment
	eventually(t, func() error { return k8s.Get(ctx, client.ObjectKey{Namespace: "app-office", Name: "office"}, &d) })
	if env := d.Spec.Template.Spec.Containers[0].Env; !slices.Contains(env, corev1.EnvVar{Name: "MOBILE", Value: "office_mobile"}) ||
		!slices.Contains(env, corev1.EnvVar{Name: "EVENTS", Value: cell.AppEventsSecret}) {
		t.Errorf("env %+v", env)
	}
	var events corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-office", Name: cell.AppEventsSecret}, &events); err != nil {
		t.Error(err)
	}
	if key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(string(events.Data[cell.AppEventsKey]), "whsec_")); err != nil || len(key) != 32 {
		t.Errorf("key of the events: %d bytes, %v", len(key), err)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		if got := fmt.Sprint(app.Status.Clients); got != "[{mobile office_mobile https://auth.cell.localhost/realms/cell} {cli office_cli https://auth.cell.localhost/realms/cell}]" {
			return fmt.Errorf("status %s", got)
		}
		return nil
	})

	// The CLI goes.
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		app.Spec.Access.Clients = app.Spec.Access.Clients[:1]
		return k8s.Update(ctx, app)
	}); err != nil {
		t.Fatal(err)
	}
	deleted := func(id string) {
		t.Helper()
		eventually(t, func() error {
			ident.mu.Lock()
			defer ident.mu.Unlock()
			if !slices.Contains(ident.deleted, id) {
				return fmt.Errorf("%s not deleted: %v", id, ident.deleted)
			}
			return nil
		})
	}
	deleted("office_cli")
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	deleted("office_mobile")
}

// Clients need the app's own login, and a sign-in goes only to the app's
// names, the device itself or a scheme of the client's own.
func TestClientValidation(t *testing.T) {
	with := func(mode string, uris ...string) cellv1.AppSpec {
		s := plainSpec("cv")
		s.Access.Auth.Mode = mode
		s.Access.Clients = []cellv1.Client{{Name: "mobile", RedirectURIs: uris}}
		return s
	}
	for name, spec := range map[string]cellv1.AppSpec{
		"no login":      with("none", "/cb"),
		"proxy":         with("proxy", "/cb"),
		"another site":  with("oidc", "https://evil.example.com/cb"),
		"wildcard":      with("oidc", "/*"),
		"plain http":    with("oidc", "http://evil.example.com/cb"),
		"no dot scheme": with("oidc", "myapp:/cb"),
		"none":          with("oidc"),
	} {
		err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "cv"}, Spec: spec}, client.DryRunAll)
		if !apierrors.IsInvalid(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A back channel and provisioning need the app's own login (E-428);
	// provisioning names its token among the generated secrets.
	login := func(mode string, back bool, scim *cellv1.Provisioning, secrets ...string) cellv1.AppSpec {
		s := plainSpec("cv")
		s.Access.Auth.Mode = mode
		if back {
			s.Access.Auth.BackchannelLogout = &cellv1.BackchannelLogout{Path: "/bc"}
		}
		s.Provisioning, s.Needs.Secrets = scim, secrets
		return s
	}
	scim := &cellv1.Provisioning{SCIM: cellv1.SCIMProvisioning{Path: "/scim/v2", Secret: "scim"}}
	for name, spec := range map[string]cellv1.AppSpec{
		"back channel behind the proxy": login("proxy", true, nil),
		"back channel of another site": func() cellv1.AppSpec {
			s := login("oidc", true, nil)
			s.Access.Auth.BackchannelLogout.Path = "@evil/bc"
			return s
		}(),
		"provisioning behind the proxy": login("proxy", false, scim, "scim"),
		"provisioning without a token":  login("oidc", false, scim),
	} {
		if err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "cv"}, Spec: spec}, client.DryRunAll); !apierrors.IsInvalid(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "cv"}, Spec: login("oidc", true, scim, "scim")}, client.DryRunAll); err != nil {
		t.Error(err)
	}
	ok := with("oidc", "/app/cb", "http://127.0.0.1/cb", "http://localhost", "http://[::1]/cb", "com.example.office:/cb", "com.example.office://cb")
	if err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "cv"}, Spec: ok}, client.DryRunAll); err != nil {
		t.Error(err)
	}
}

func TestClientRedirects(t *testing.T) {
	c := cellv1.Client{RedirectURIs: []string{"/cb", "com.example.app:/cb"}}
	if got := fmt.Sprint(clientRedirects(c, []string{"a.cell", "a.example.com"})); got != "[https://a.cell/cb https://a.example.com/cb com.example.app:/cb]" {
		t.Error(got)
	}
}
