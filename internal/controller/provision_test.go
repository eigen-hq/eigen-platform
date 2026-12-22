package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// toServer sends every request to srv, whatever host it names.
type toServer struct{ srv *url.URL }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Asked-Host", r.URL.Host)
	r.URL.Scheme, r.URL.Host = t.srv.Scheme, t.srv.Host
	return http.DefaultTransport.RoundTrip(r)
}

// An app that asks for provisioning gets the cell's people at its SCIM
// base on its service, with the token of its generated secret; the
// outcome is its condition Provisioned (E-428).
func TestProvisionApp(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("prov")
	spec.Access.Port = 8787
	spec.Access.Auth = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}
	spec.Needs.Secrets = []string{"scim"}
	spec.Provisioning = &cellv1.Provisioning{SCIM: cellv1.SCIMProvisioning{Path: "/api/scim/v2", Secret: "scim"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "prov"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, app) })
	var sec corev1.Secret
	eventually(t, func() error {
		return k8s.Get(ctx, client.ObjectKey{Namespace: "app-prov", Name: "secret-scim"}, &sec)
	})

	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+string(sec.Data["password"]) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		calls = append(calls, r.Method+" "+r.Header.Get("X-Asked-Host")+r.URL.Path)
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		_, _ = w.Write([]byte(`{"totalResults":0,"Resources":[]}`))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	p := &Provisioner{Client: k8s, Reader: k8s, HTTP: &http.Client{Transport: toServer{u}}}

	users := []keycloak.User{
		// Ann was given no address: apps get hers on the cell (E-540).
		{Username: "ann", UID: "u-ann", Address: "ann@cell.test", Name: "Ann", Active: true},
		{Username: "bot", UID: "u-bot", Email: "bot@example.com", Address: "bot@example.com", Active: true, Machine: true},
		{Username: "lee", UID: "u-lee", Email: "lee@example.com", Address: "lee@example.com", Active: false},
	}
	n, err := p.provisionApp(ctx, app, users)
	if err != nil || n != 1 {
		t.Fatalf("provisioned %d: %v", n, err)
	}
	got := strings.Join(calls, ", ")
	const base = "prov.app-prov.svc.cluster.local:8787/api/scim/v2/Users"
	if want := "GET " + base + ", GET " + base + ", POST " + base; got != want {
		t.Errorf("calls\n got %s\nwant %s", got, want)
	}

	// The outcome on the app, written only when it changes.
	condition := func() *metav1.Condition {
		t.Helper()
		var cur cellv1.App
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		return apimeta.FindStatusCondition(cur.Status.Conditions, condProvisioned)
	}
	if err := p.record(ctx, app, n, nil); err != nil {
		t.Fatal(err)
	}
	if c := condition(); c == nil || c.Status != metav1.ConditionTrue || c.Message != "1 people may use it, as the identity has them" {
		t.Errorf("synced: %+v", c)
	}
	if err := p.record(ctx, app, 0, errors.New("HTTP 401")); err != nil {
		t.Fatal(err)
	}
	if c := condition(); c == nil || c.Status != metav1.ConditionFalse || c.Reason != "PeopleNotUpToDate" || !strings.HasSuffix(c.Message, "every minute. HTTP 401") {
		t.Errorf("failed: %+v", c)
	}
}
