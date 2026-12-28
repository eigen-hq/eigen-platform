package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/scim"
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
	if c := condition(); c == nil || c.Status != metav1.ConditionTrue || c.Message != "1 person may use it, as the identity has them" {
		t.Errorf("synced: %+v", c)
	}
	if err := p.record(ctx, app, 0, errors.New("HTTP 401")); err != nil {
		t.Fatal(err)
	}
	if c := condition(); c == nil || c.Status != metav1.ConditionFalse || c.Reason != "PeopleNotUpToDate" || !strings.HasSuffix(c.Message, "every minute. HTTP 401") {
		t.Errorf("failed: %+v", c)
	}
}

// peopleHere are the people of a cell. Which groups an app is open to, they
// know from the operator alone, as the identity does.
type peopleHere struct {
	mu    sync.Mutex
	users map[string][]string // the groups each is in
	reads int
}

func (p *peopleHere) ListUsers(context.Context) ([]keycloak.User, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads++
	var out []keycloak.User
	for name, groups := range p.users {
		out = append(out, keycloak.User{Username: name, UID: name, Name: name, Address: name + "@cell.test", Active: true, Groups: groups})
	}
	return out, nil
}

func (p *peopleHere) CheckAccess(_ context.Context, slug, username string) (bool, error) {
	ident.mu.Lock()
	opens := slices.Clone(ident.access[slug])
	ident.mu.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.ContainsFunc(p.users[username], func(g string) bool { return slices.Contains(opens, g) }), nil
}

func (p *peopleHere) puts(name string, groups ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.users[name] = groups
}

// An app hears at once who may open it now (E-1459): when it runs, when it
// opens to others and when the API says that people changed. It turned the
// assistant of someone who was just let in away for up to a minute before.
func TestAppsHearOfPeopleAtOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	said := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.People}}
	if err := k8s.Create(ctx, said); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(context.Background(), said) })

	var mu sync.Mutex
	has := map[string]scim.User{} // what the app knows
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet {
			all := []scim.User{}
			for _, u := range has {
				all = append(all, u)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"totalResults": len(all), "Resources": all})
			return
		}
		var u scim.User
		if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
			t.Error(err)
		}
		u.ID = u.ExternalID
		has[u.ID] = u
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	people := &peopleHere{users: map[string][]string{"jonas": {"books"}, "lea": {"sales"}}}
	mgr, err := ctrl.NewManager(as(operatorAccount), ManagerOptions(k8s.Scheme()))
	if err != nil {
		t.Fatal(err)
	}
	if err := (&Provisioner{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), People: people, HTTP: &http.Client{Transport: toServer{u}}}).SetupWithManager(mgr); err != nil {
		t.Fatal(err)
	}
	over := make(chan error, 1)
	go func() { over <- mgr.Start(ctx) }()
	defer func() {
		cancel()
		if err := <-over; err != nil {
			t.Error(err)
		}
	}()

	spec := plainSpec("hears")
	spec.Access.Auth = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}
	spec.Access.Groups = []string{"books"}
	spec.Needs.Secrets = []string{"scim"}
	spec.Provisioning = &cellv1.Provisioning{SCIM: cellv1.SCIMProvisioning{Path: "/scim", Secret: "scim"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "hears"}, Spec: spec}
	healthy.Store("hears", true)
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	defer removeApp(t, app)
	kubelet(t, "app-hears", "hears")
	issued(t, "hears", "hears.cell.localhost")
	phase(t, "hears", cellv1.PhaseReady)

	// Far below provisionEvery after the pass before: none by the clock helps.
	hears := func(when string, who ...string) {
		t.Helper()
		start, active := time.Now(), []string(nil)
		for time.Since(start) < provisionEvery/3 {
			mu.Lock()
			active = active[:0]
			for name, u := range has {
				if u.Active {
					active = append(active, name)
				}
			}
			mu.Unlock()
			if slices.Sort(active); slices.Equal(active, who) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: the app lets in %v, want %v", when, active, who)
	}
	hears("it runs", "jonas")
	opens := func(groups ...string) {
		t.Helper()
		eventually(t, func() error {
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
				return err
			}
			app.Spec.Access.Groups = groups
			return k8s.Update(ctx, app)
		})
	}
	opens("books", "sales")
	hears("it opened to others", "jonas", "lea")
	tell := func() {
		t.Helper()
		if err := k8s.Patch(ctx, said, client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"data":{%q:%q}}`, cell.PeopleChanged, time.Now().Format(time.RFC3339Nano)))); err != nil {
			t.Fatal(err)
		}
	}
	people.puts("jonas")
	tell()
	hears("someone left a group", "lea")
	people.puts("mira", "books")
	tell()
	hears("someone came", "lea", "mira")

	// What a pass writes about itself is no news: else it would never end.
	reads := func() int {
		people.mu.Lock()
		defer people.mu.Unlock()
		return people.reads
	}
	time.Sleep(passes)
	before := reads()
	time.Sleep(2 * passes)
	if after := reads(); after != before {
		t.Errorf("%d passes more, though nothing changed", after-before)
	}
	// Thirty who come in one go are not thirty passes over everybody.
	all := []string{"lea", "mira"}
	for i := range 30 {
		name := fmt.Sprintf("new%02d", i)
		all = append(all, name)
		people.puts(name, "books")
		tell()
		time.Sleep(50 * time.Millisecond)
	}
	slices.Sort(all)
	hears("many came", all...)
	if n := reads() - before; n > 4 {
		t.Errorf("%d passes for them", n)
	}
	cur := phase(t, "hears", cellv1.PhaseReady)
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), cur); err != nil {
			return err
		}
		if c := apimeta.FindStatusCondition(cur.Status.Conditions, condProvisioned); c == nil || c.Message != "32 people may use it, as the identity has them" {
			return fmt.Errorf("the app's page says %+v", c)
		}
		return nil
	})
}

type webOf func(*http.Request) (*http.Response, error)

func (w webOf) RoundTrip(r *http.Request) (*http.Response, error) { return w(r) }

// everybody is let into every app.
type everybody []keycloak.User

func (e everybody) ListUsers(context.Context) ([]keycloak.User, error)        { return e, nil }
func (e everybody) CheckAccess(context.Context, string, string) (bool, error) { return true, nil }

// An app that hangs at each person keeps the others waiting for minutes, not
// for hours: who was locked out would go on in them until then.
func TestAnAppThatHangsKeepsTheOthersWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var users everybody
		for i := range 60 {
			n := fmt.Sprintf("p%02d", i)
			users = append(users, keycloak.User{Username: n, UID: n, Name: n, Address: n + "@cell.test", Active: true})
		}
		heard := map[string]int{}
		web := &http.Client{Timeout: 20 * time.Second, Transport: webOf(func(r *http.Request) (*http.Response, error) {
			host, _, _ := strings.Cut(r.URL.Host, ".")
			if r.Method == http.MethodPost {
				if host == "a-hangs" {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				heard[host]++
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"totalResults":0,"Resources":[]}`))}, nil
		})}
		var have []client.Object
		for _, name := range []string{"a-hangs", "b-next"} {
			spec := plainSpec(name)
			spec.Access.Auth = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}
			spec.Provisioning = &cellv1.Provisioning{SCIM: cellv1.SCIMProvisioning{Path: "/scim", Secret: "scim"}}
			have = append(have, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(name), Name: "secret-scim"}, Data: map[string][]byte{"password": []byte("x")}})
		}
		kube := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(have...).WithStatusSubresource(&cellv1.App{}).Build()
		start := time.Now()
		err := (&Provisioner{Client: kube, Reader: kube, People: users, HTTP: web}).Provision(t.Context())
		if took := time.Since(start); took > provisionAtMost || heard["b-next"] != len(users) {
			t.Errorf("after %s the next app has heard of %d people", took, heard["b-next"])
		}
		if err == nil || !strings.Contains(err.Error(), "stopped before p") {
			t.Errorf("of the one that hangs it says %v", err)
		}
	})
}
