package controller

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An app's own domain (E-330): nothing is asked of Let's Encrypt before DNS
// points the name at the cell; then the name gets a certificate of its
// own, and once that is issued it is the app's address: its route, its
// base URL, its URL and its login's launch address. Sign-ins return to
// both names from the start; the cell address stays the first route.
func TestAppDomain(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("lexicon")
	spec.Access.Auth = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}
	spec.Access.Domain = "wiki.example.com"
	spec.Source.Image.Env = []corev1.EnvVar{{Name: "BASE", Value: "{{ .access.url }}"}, {Name: "CELL", Value: "{{ .access.cellHost }}"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "lexicon"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	healthy.Store("lexicon", true)
	kubelet(t, "app-lexicon", "lexicon")
	issued(t, "lexicon", "lexicon.cell.localhost")
	domain := func(want string) *cellv1.App {
		t.Helper()
		var a cellv1.App
		eventually(t, func() error {
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), &a); err != nil {
				return err
			}
			got := "nil"
			if d := a.Status.Domain; d != nil {
				got = fmt.Sprintf("%s %s %q %v", d.Name, d.State, d.Message, d.Record != nil && *d.Record == cellv1.DNSRecord{Type: "A", Name: "wiki.example.com", Value: "192.0.2.10"})
			}
			if got != want {
				return fmt.Errorf("domain %s, want %s", got, want)
			}
			return nil
		})
		return &a
	}
	env := func(want string) {
		t.Helper()
		eventually(t, func() error {
			var d appsv1.Deployment
			if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-lexicon", Name: "lexicon"}, &d); err != nil {
				return err
			}
			if got := fmt.Sprint(d.Spec.Template.Spec.Containers[0].Env[:2]); got != want {
				return fmt.Errorf("env %s, want %s", got, want)
			}
			return nil
		})
	}
	domain(`wiki.example.com Waiting "DNS has no record for wiki.example.com yet" true`)
	env("[{BASE https://lexicon.cell.localhost nil} {CELL lexicon.cell.localhost nil}]")
	// A record that points elsewhere: the page says what DNS answers now.
	dns.Store("wiki.example.com", []string{"198.51.100.1"})
	a := domain(`wiki.example.com Waiting "wiki.example.com points at 198.51.100.1, not at the cell: set its record to 192.0.2.10" true`)
	if fmt.Sprint(a.Status.Domain.Answers) != "[198.51.100.1]" {
		t.Errorf("answers %v", a.Status.Domain.Answers)
	}
	if _, err := get(ctx, gvkCertificate, "app-lexicon", domainCert(app, "wiki.example.com")); !apierrors.IsNotFound(err) {
		t.Errorf("a certificate before DNS points: %v", err)
	}
	ident.mu.Lock()
	o := ident.oidc["lexicon"]
	ident.mu.Unlock()
	// Nothing has proven the name leads here: no sign-in returns to it.
	if fmt.Sprintf("%v %v %v", o.RedirectURIs, o.Origins, o.LaunchURL) != "[https://lexicon.cell.localhost/cb] [https://lexicon.cell.localhost] https://lexicon.cell.localhost" {
		t.Errorf("login %+v", o)
	}

	// DNS points the name at the cell's public address. A healthy app is
	// looked at again every 30 seconds; the test does not wait that long.
	dns.Store("wiki.example.com", []string{"192.0.2.10"})
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), &a); err != nil {
			return err
		}
		a.Annotations = map[string]string{"touch": "dns"}
		return k8s.Update(ctx, &a)
	}); err != nil {
		t.Fatal(err)
	}
	var cert *unstructured.Unstructured
	eventually(t, func() (err error) {
		cert, err = get(ctx, gvkCertificate, "app-lexicon", domainCert(app, "wiki.example.com"))
		return err
	})
	if names, _, _ := unstructured.NestedStringSlice(cert.Object, "spec", "dnsNames"); fmt.Sprint(names) != "[wiki.example.com]" {
		t.Errorf("certificate names %v", names)
	}
	domain(`wiki.example.com Issuing "" true`)
	// A lookup that fails once the certificate is asked for moves nothing.
	dns.Delete("wiki.example.com")
	setReady(t, cert)
	a = domain(`wiki.example.com Live "" true`)
	// The app restarts once with the domain as its base URL.
	env("[{BASE https://wiki.example.com nil} {CELL lexicon.cell.localhost nil}]")
	kubelet(t, "app-lexicon", "lexicon")
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), a); err != nil {
			return err
		}
		if a.Status.URL != "https://wiki.example.com" {
			return fmt.Errorf("url %s (%+v)", a.Status.URL, a.Status.Conditions)
		}
		return nil
	})
	var ing networkingv1.Ingress
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-lexicon", Name: "lexicon"}, &ing); err != nil {
			return err
		}
		if len(ing.Spec.Rules) != 2 {
			return fmt.Errorf("rules %+v", ing.Spec.Rules)
		}
		return nil
	})
	if ing.Spec.Rules[0].Host != "lexicon.cell.localhost" || ing.Spec.Rules[1].Host != "wiki.example.com" {
		t.Errorf("rules %+v", ing.Spec.Rules)
	}
	if !slices.ContainsFunc(ing.Spec.TLS, func(t networkingv1.IngressTLS) bool {
		return fmt.Sprint(t.Hosts) == "[wiki.example.com]" && t.SecretName == domainCert(app, "wiki.example.com")
	}) {
		t.Errorf("TLS %+v", ing.Spec.TLS)
	}
	eventually(t, func() error {
		ident.mu.Lock()
		defer ident.mu.Unlock()
		o := ident.oidc["lexicon"]
		if got := fmt.Sprintf("%v %v %v", o.RedirectURIs, o.Origins, o.LaunchURL); got != "[https://lexicon.cell.localhost/cb https://wiki.example.com/cb] [https://lexicon.cell.localhost https://wiki.example.com] https://wiki.example.com" {
			return fmt.Errorf("login %s", got)
		}
		return nil
	})
	// The name is the app's: another app cannot take it.
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "domain-wiki.example.com"}, &corev1.ConfigMap{}); err != nil {
		t.Errorf("reservation: %v", err)
	}

	// Without the domain the app is back on its cell address alone.
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		app.Spec.Access.Domain = ""
		return k8s.Update(ctx, app)
	}); err != nil {
		t.Fatal(err)
	}
	gone(t, cert)
	env("[{BASE https://lexicon.cell.localhost nil} {CELL lexicon.cell.localhost nil}]")
	kubelet(t, "app-lexicon", "lexicon")
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-lexicon", Name: "lexicon"}, &ing); err != nil {
			return err
		}
		if len(ing.Spec.Rules) != 1 {
			return fmt.Errorf("rules %+v", ing.Spec.Rules)
		}
		return nil
	})
	gone(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "domain-wiki.example.com"}})
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
}

// A personal app or a copy stays on the cell's address.
func TestDomainValidation(t *testing.T) {
	spec := plainSpec("dv")
	spec.Access.Domain = "dv.example.com"
	spec.Access.Auth.Mode = "proxy"
	spec.Owner = "anna"
	if err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "dv"}, Spec: spec}, client.DryRunAll); !apierrors.IsInvalid(err) {
		t.Errorf("personal app with a domain: %v", err)
	}
	spec.Owner, spec.Access.Domain = "", "Not A Domain"
	if err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "dv"}, Spec: spec}, client.DryRunAll); !apierrors.IsInvalid(err) {
		t.Errorf("bad name: %v", err)
	}
}

func TestDomainProblem(t *testing.T) {
	acme := cell.Config{Domain: "cell.example.com", TLS: "acme", PublicAddress: "192.0.2.10"}
	for name, c := range map[string]struct {
		cfg  cell.Config
		want string
	}{
		"wiki.example.com":      {acme, ""},
		"cell.example.com":      {acme, ""}, // the cell's apex is free
		"auth.cell.example.com": {acme, "auth.cell.example.com is a name of the cell's domain: give the app that subdomain instead"},
		"a.example.com":         {cell.Config{Domain: "cell.example.com", TLS: "names", PublicAddress: "192.0.2.10"}, ""}, // HTTP-01 beside the naming service (E-441)
		"b.example.com":         {cell.Config{Domain: "cell.example.com", TLS: "acme"}, "own domains need a cell with a public address"},
		"c.example.com":         {cell.Config{Domain: "cell.example.com", TLS: "names", PublicAddress: "192.168.1.20"}, "own domains need a cell reachable from the internet; its address 192.168.1.20 is inside a private network"},
		"d.example.com":         {cell.Config{Domain: "cell.example.com", TLS: "acme", PublicAddress: "100.72.0.9"}, "own domains need a cell reachable from the internet; its address 100.72.0.9 is inside a private network"},
		"e.example.com":         {cell.Config{Domain: "cell.localhost", TLS: "selfsigned", PublicAddress: "192.0.2.10"}, "own domains need a cell reachable from the internet; this one is a local cell with self-signed certificates"},
	} {
		if got := c.cfg.DomainProblem(name); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if r := (cell.Config{PublicAddress: "2001:db8::1"}).DomainRecord("x.example.com"); r.Type != "AAAA" {
		t.Errorf("record %+v", r)
	}
}

// A sign-in at the login proxy returns to the name it started at.
func TestLoginProxyDomain(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}}
	for _, o := range loginProxyObjects(app, "x.cell", "x.example.com", "auth.cell") {
		switch o := o.(type) {
		case *appsv1.Deployment:
			args := o.Spec.Template.Spec.Containers[0].Args
			if !slices.Contains(args, "--whitelist-domain=x.cell") || !slices.Contains(args, "--whitelist-domain=x.example.com") || !slices.Contains(args, "--cookie-name=__Host-login") ||
				slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--redirect-url") }) {
				t.Errorf("args %v", args)
			}
		case *networkingv1.Ingress:
			if len(o.Spec.Rules) != 2 || o.Spec.Rules[1].Host != "x.example.com" || o.Spec.TLS[1].SecretName != domainCert(app, "x.example.com") {
				t.Errorf("callbacks %+v", o.Spec)
			}
		}
	}
}

// An app's aliases (E-441) forward people to its address, path and query
// kept, each with a certificate of its own; no sign-in returns to them.
// The redirect is temporary, as any alias may become the address: a swap
// keeps both certificates and turns the redirect around. Once the app
// drops an alias, its route and certificate go.
func TestDomainAliases(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("docs")
	spec.Access.Auth = cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}
	spec.Access.Domain = "old.example.com"
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "docs"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	healthy.Store("docs", true)
	dns.Store("old.example.com", []string{"192.0.2.10"})
	dns.Store("new.example.com", []string{"192.0.2.10"})
	kubelet(t, "app-docs", "docs")
	issued(t, "docs", "docs.cell.localhost")
	cert := func(name string) *unstructured.Unstructured {
		t.Helper()
		var c *unstructured.Unstructured
		eventually(t, func() (err error) {
			c, err = get(ctx, gvkCertificate, "app-docs", domainCert(app, name))
			return err
		})
		return c
	}
	old := cert("old.example.com")
	setReady(t, old)
	kubelet(t, "app-docs", "docs")
	update := func(f func(*cellv1.Access)) {
		t.Helper()
		if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
				return err
			}
			f(&app.Spec.Access)
			return k8s.Update(ctx, app)
		}); err != nil {
			t.Fatal(err)
		}
	}
	redirect := func(want string) {
		t.Helper()
		eventually(t, func() error {
			mw, err := get(ctx, gvkMiddleware, "app-docs", aliasRoutes)
			if err != nil {
				return err
			}
			to, _, _ := unstructured.NestedString(mw.Object, "spec", "redirectRegex", "replacement")
			permanent, _, _ := unstructured.NestedBool(mw.Object, "spec", "redirectRegex", "permanent")
			if to != want || permanent {
				return fmt.Errorf("redirect to %s, permanent %v", to, permanent)
			}
			return nil
		})
	}
	update(func(a *cellv1.Access) { a.Domain, a.Aliases = "new.example.com", []string{"old.example.com"} })
	nu := cert("new.example.com")
	setReady(t, nu)
	kubelet(t, "app-docs", "docs")
	var route networkingv1.Ingress
	eventually(t, func() error {
		return k8s.Get(ctx, client.ObjectKey{Namespace: "app-docs", Name: aliasRoutes}, &route)
	})
	if len(route.Spec.Rules) != 1 || route.Spec.Rules[0].Host != "old.example.com" || route.Spec.TLS[0].SecretName != domainCert(app, "old.example.com") ||
		route.Annotations["traefik.ingress.kubernetes.io/router.middlewares"] != "app-docs-cell-aliases@kubernetescrd" {
		t.Errorf("alias route %+v", route)
	}
	redirect("https://new.example.com${1}")
	// The old name kept its certificate.
	if c := cert("old.example.com"); c.GetUID() != old.GetUID() {
		t.Error("the old name's certificate was made anew")
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		if len(app.Status.Aliases) != 1 || app.Status.Aliases[0].State != cellv1.DomainLive || app.Status.URL != "https://new.example.com" {
			return fmt.Errorf("status %+v, url %s", app.Status.Aliases, app.Status.URL)
		}
		return nil
	})
	ident.mu.Lock()
	o := ident.oidc["docs"]
	ident.mu.Unlock()
	if fmt.Sprint(o.RedirectURIs) != "[https://docs.cell.localhost/cb https://new.example.com/cb]" {
		t.Errorf("sign-ins return to %v", o.RedirectURIs)
	}

	// The old name becomes the address again: both keep their
	// certificates, the redirect turns around.
	update(func(a *cellv1.Access) { a.Domain, a.Aliases = "old.example.com", []string{"new.example.com"} })
	kubelet(t, "app-docs", "docs")
	redirect("https://old.example.com${1}")
	if c := cert("new.example.com"); c.GetUID() != nu.GetUID() {
		t.Error("the new name's certificate was made anew")
	}

	// Dropped, the alias goes.
	update(func(a *cellv1.Access) { a.Aliases = nil })
	gone(t, &route, nu, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "domain-new.example.com"}})
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
}

// Let's Encrypt's own words become what to do.
func TestIssueProblem(t *testing.T) {
	for detail, want := range map[string]string{
		`acme: urn:ietf:params:acme:error:rateLimited: too many certificates (50) already issued`:                                                                                                                                   "limit of new certificates",
		`acme: urn:ietf:params:acme:error:connection: 203.0.113.7: Timeout during connect (likely firewall problem)`:                                                                                                                "on port 80",
		`acme: urn:ietf:params:acme:error:caa: CAA record for example.com prevents issuance`:                                                                                                                                        "CAA record",
		`acme: urn:ietf:params:acme:error:rejectedIdentifier: Error creating new order :: Cannot issue for "a.example.com": The ACME server refuses to issue a certificate for this domain name, because it is forbidden by policy`: "policy forbids",
		`something else`: "did not issue the certificate yet",
		// The certificate was made and could not be handed out: the cell
		// was reached, whatever the number says (E-948).
		lostByThem: "a problem of its own at the moment. Nothing is wrong with the app, its address or the cell",
		orderFailed + `Failed to finalize Order: 403 urn:ietf:params:acme:error:orderNotReady: Order's status ("pending") is not acceptable for finalization`:                                      "a problem of its own",
		orderFailed + `Failed to create Order: 403 urn:ietf:params:acme:error:unauthorized: Account is not valid, has status "deactivated"`:                                                        "did not issue the certificate yet",
		orderFailed + `Failed to finalize Order: 400 urn:ietf:params:acme:error:badCSR: CSR contains an unsupported key`:                                                                           "did not issue the certificate yet",
		checkRefused + `Error accepting authorization: acme: authorization error for a.example.com: 403 urn:ietf:params:acme:error:unauthorized: 203.0.113.7: Invalid response from http://a: 404`: "on port 80",
		checkRefused + `Error accepting authorization: acme: authorization error for a.example.com: 400 urn:ietf:params:acme:error:dns: DNS problem: NXDOMAIN looking up A for a.example.com`:      "DNS record",
		checkRefused + `Error accepting authorization: acme: authorization error for a.example.com: 500 urn:ietf:params:acme:error:serverInternal: Remote PerformValidation RPC failed`:            "a problem of its own",
	} {
		if got := issueProblem("a.example.com", detail, time.Time{}); !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", detail, got, want)
		}
	}
}

// A used up limit says when the cell asks again with a chance: Let's
// Encrypt names the time it has room, cert-manager waits twice as long
// after each failure (E-477).
func TestLimitSaysWhen(t *testing.T) {
	cert := func(failed string, tries int64) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{"kind": "Certificate",
			"spec": map[string]any{"dnsNames": []any{"a.example.com"}},
			"status": map[string]any{"lastFailureTime": failed, "failedIssuanceAttempts": tries, "conditions": []any{
				map[string]any{"type": "Ready", "status": "False", "message": "Issuing certificate as Secret does not exist"},
				map[string]any{"type": "Issuing", "status": "False", "reason": "Failed", "message": `429 urn:ietf:params:acme:error:rateLimited: too many certificates (50) already issued for "example.com" in the last 168h0m0s, retry after 2026-12-07 15:25:07 UTC: see https://letsencrypt.org/docs/rate-limits/`},
			}}}}
	}
	for _, c := range []struct {
		failed, want string
		tries        int64
	}{
		{"2026-12-07T15:00:00Z", "2026-12-07 16:00 UTC", 1}, // an hour later there is room
		{"2026-12-07T13:10:00Z", "2026-12-07 16:10 UTC", 1}, // 14:10 is too early, then 2 hours
		{"2026-12-07T10:00:00Z", "2026-12-08 18:00 UTC", 9}, // 32 hours at most
		{"", "2026-12-07 15:25 UTC", 1},
	} {
		ok, msg, err := (&AppReconciler{}).issued(context.Background(), &cellv1.App{}, cert(c.failed, c.tries))
		if ok || err != nil || !strings.Contains(msg, "Nothing is wrong with the app or the cell") || !strings.HasSuffix(msg, c.want) || strings.Contains(msg, "429") {
			t.Errorf("failed %s, try %d: %v %v %q, want %s", c.failed, c.tries, ok, err, msg, c.want)
		}
	}
	// An app that waits for the limit alone gets no task for an agent.
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "late"}}
	app.Status.Phase = cellv1.PhaseNeedsAttention
	c := fakeClient(k8s.Scheme(), app)
	r := &AppReconciler{Client: c}
	for why, want := range map[string]bool{"certificate: " + limitUsedUp + " on 2026-12-07 16:00 UTC": false, "certificate: " + problemOfTheirs + " on 2026-12-07 15:01 UTC": false, "workload: crashed": true} {
		app.Status.Conditions = nil
		r.setPhase(app, false, why, activity{failedChange: "change x: Failed"})
		if err := r.askAgent(context.Background(), app, activity{failedChange: "change x: Failed"}); err != nil {
			t.Fatal(err)
		}
		var tasks cellv1.TaskList
		if err := c.List(context.Background(), &tasks); err != nil || (len(tasks.Items) > 0) != want {
			t.Errorf("%s: %d tasks, want any: %v (%v)", why, len(tasks.Items), want, err)
		}
		for i := range tasks.Items {
			_ = c.Delete(context.Background(), &tasks.Items[i])
		}
	}
}

// DNS points a name at the cell once its A record does; an AAAA record,
// if any, must point at the cell's IPv6 address, as Let's Encrypt checks
// over IPv6 first (E-435). The records to set name both addresses.
func TestPointsHere(t *testing.T) {
	answers := map[string][]string{
		"a.example.com":      {"203.0.113.7"},
		"both.example.com":   {"203.0.113.7", "2001:db8:1::7"},
		"stray.example.com":  {"203.0.113.7", "2001:db8:9::1"},
		"elsewhere.example":  {"198.51.100.1"},
		"mapped.example.com": {"::ffff:203.0.113.7"},
	}
	r := &AppReconciler{LookupHost: func(_ context.Context, host string) ([]string, error) { return answers[host], nil }}
	with6 := cell.Config{PublicAddress: "203.0.113.7", Address6: "2001:db8:1::7"}
	without6 := cell.Config{PublicAddress: "203.0.113.7"}
	for _, c := range []struct {
		name string
		cfg  cell.Config
		want string
	}{
		{"a.example.com", with6, ""},
		{"both.example.com", with6, ""},
		{"mapped.example.com", with6, ""},
		{"stray.example.com", with6, "not at the cell: set it to 2001:db8:1::7"},
		{"both.example.com", without6, "this cell has no IPv6 address yet"},
		{"elsewhere.example", with6, "elsewhere.example points at 198.51.100.1, not at the cell: set its record to 203.0.113.7"},
		{"none.example.com", with6, "DNS has no record for none.example.com yet"},
	} {
		if got, _ := r.pointsHere(context.Background(), c.name, c.cfg); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s (IPv6 %q): %q, want %q", c.name, c.cfg.Address6, got, c.want)
		}
	}
	if r6 := with6.DomainRecord6("docs.example.com"); r6 == nil || r6.Type != "AAAA" || r6.Value != "2001:db8:1::7" {
		t.Errorf("record6 %+v", r6)
	}
	if r6 := without6.DomainRecord6("docs.example.com"); r6 != nil {
		t.Errorf("record6 without IPv6: %+v", r6)
	}
}

// An app's port opens on the cell's IPv6 address beside the IPv4 one
// (E-435): kube-proxy takes an address only for a family the Service has.
func TestPortDualStack(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "media", UID: "u1"}}
	p := cellv1.Port{Name: "rtmp", Port: 1935, Protocol: corev1.ProtocolTCP}
	for _, c := range []struct {
		addresses []string
		dual      bool
	}{{[]string{"10.0.0.5", "2001:db8::5"}, true}, {[]string{"10.0.0.5"}, false}} {
		svc := portObjects(app, p, c.addresses, map[string]string{"app": "media"}, nil)[0].(*corev1.Service)
		if !slices.Equal(svc.Spec.ExternalIPs, c.addresses) || (svc.Spec.IPFamilyPolicy != nil) != c.dual {
			t.Errorf("%v: %v %v", c.addresses, svc.Spec.ExternalIPs, svc.Spec.IPFamilyPolicy)
		}
	}
}

// A host's own name (E-442) leads to the host once DNS points it at the
// cell and its certificate is issued: an http host on the app's Ingress, a
// tcp host on a TCP route of its own, which names its certificate. An app
// that ends TLS itself gets a certificate for its address and its live
// own names, mounted into its containers; it restarts when that is renewed.
func TestHostDomain(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("chat")
	spec.Access.Hosts = []cellv1.Host{
		{Name: "turn", Subdomain: "chat-turn", Kind: "tcp", Port: 5349, Domain: "turn.example.com"},
		{Name: "api", Subdomain: "chat-api", Domain: "api.example.com"},
	}
	spec.Needs.Certificate = true
	spec.Source.Image.Env = []corev1.EnvVar{{Name: "TURN", Value: "{{ .access.hosts.turn }}"}, {Name: "CERT", Value: "{{ .certificate.certFile }}"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "chat"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	healthy.Store("chat", true)
	dns.Store("turn.example.com", []string{"192.0.2.10"})
	dns.Store("api.example.com", []string{"192.0.2.10"})
	cert := func(name string, names string) *unstructured.Unstructured {
		t.Helper()
		var c *unstructured.Unstructured
		eventually(t, func() (err error) {
			if c, err = get(ctx, gvkCertificate, "app-chat", name); err != nil {
				return err
			}
			if got, _, _ := unstructured.NestedStringSlice(c.Object, "spec", "dnsNames"); fmt.Sprint(got) != names {
				return fmt.Errorf("%s for %v, want %s", name, got, names)
			}
			return nil
		})
		return c
	}
	// Until its own names are live, the app's certificate holds its address.
	cert(appCert(app), "[chat.cell.localhost]")
	setReady(t, cert(domainCert(app, "turn.example.com"), "[turn.example.com]"))
	setReady(t, cert(domainCert(app, "api.example.com"), "[api.example.com]"))
	own := cert(appCert(app), "[chat.cell.localhost api.example.com turn.example.com]")
	// The app waits for the certificate's Secret, as for any building block.
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-chat", Name: "chat"}, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("workload before the certificate: %v", err)
	}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-chat", Name: appCert(app), Annotations: map[string]string{"cert-manager.io/certificate-name": appCert(app)}}, Type: corev1.SecretTypeTLS,
		Data: map[string][]byte{corev1.TLSCertKey: []byte("one"), corev1.TLSPrivateKeyKey: []byte("key")}}
	if err := k8s.Create(ctx, sec); err != nil {
		t.Fatal(err)
	}
	setReady(t, own)
	d := kubelet(t, "app-chat", "chat")
	setReady(t, cert("chat-tls", "[chat.cell.localhost chat-turn.cell.localhost chat-api.cell.localhost]"))
	version := d.Spec.Template.Annotations[cellv1.AnnotationCertificateVersion]
	if c := d.Spec.Template.Spec.Containers[0]; version == "" ||
		!slices.Contains(c.Env, corev1.EnvVar{Name: "TURN", Value: "turn.example.com"}) || !slices.Contains(c.Env, corev1.EnvVar{Name: "CERT", Value: "/etc/cell/tls/tls.crt"}) ||
		!slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.MountPath == certDir && m.ReadOnly }) {
		t.Errorf("workload: version %q, container %+v", version, c)
	}

	// The tcp host's own name: a route of its own with its certificate.
	var route *unstructured.Unstructured
	eventually(t, func() (err error) {
		route, err = get(ctx, gvkRouteTCP, "app-chat", hostRoutes+"-turn")
		return err
	})
	routes, _, _ := unstructured.NestedSlice(route.Object, "spec", "routes")
	secret, _, _ := unstructured.NestedString(route.Object, "spec", "tls", "secretName")
	if fmt.Sprint(routes) != "[map[match:HostSNI(`turn.example.com`) services:[map[name:chat port:5349]]]]" || secret != domainCert(app, "turn.example.com") {
		t.Errorf("own tcp route %v, %s", routes, secret)
	}
	// The http host's own name: a rule beside its subdomain's.
	var ing networkingv1.Ingress
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-chat", Name: "chat"}, &ing); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ing.Spec.Rules, func(r networkingv1.IngressRule) bool { return r.Host == "api.example.com" }) ||
		!slices.ContainsFunc(ing.Spec.TLS, func(t networkingv1.IngressTLS) bool {
			return fmt.Sprint(t.Hosts) == "[api.example.com]" && t.SecretName == domainCert(app, "api.example.com")
		}) {
		t.Errorf("ingress %+v", ing.Spec)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		var got []string
		for _, h := range app.Status.Hosts {
			if h.Domain == nil {
				return fmt.Errorf("host %s without its own name", h.Name)
			}
			got = append(got, h.Address+" "+string(h.Domain.State))
		}
		if c := app.Status.Certificate; c == nil || !c.Ready || fmt.Sprint(got) != "[turn.example.com:443 Live https://api.example.com Live]" {
			return fmt.Errorf("hosts %v, certificate %+v", got, c)
		}
		return nil
	})

	// Renewed, the certificate restarts the app.
	sec.Data[corev1.TLSCertKey] = []byte("two")
	if err := k8s.Update(ctx, sec); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		// Each try nudges the operator, as cert-manager's status writes
		// do: it may read the Secret before its cache has the new one.
		c, err := get(ctx, gvkCertificate, "app-chat", appCert(app))
		if err != nil {
			return err
		}
		c.SetAnnotations(map[string]string{"nudge": time.Now().String()})
		if err := k8s.Update(ctx, c); err != nil {
			return err
		}
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(d), d); err != nil {
			return err
		}
		if v := d.Spec.Template.Annotations[cellv1.AnnotationCertificateVersion]; v == version {
			return fmt.Errorf("version still %s", v)
		}
		return nil
	})

	// Without them, the own route, the app's certificate and its Secret go.
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		app.Spec.Needs.Certificate = false
		app.Spec.Access.Hosts[0].Domain = ""
		app.Spec.Source.Image.Env = app.Spec.Source.Image.Env[:1]
		return k8s.Update(ctx, app)
	}); err != nil {
		t.Fatal(err)
	}
	gone(t, own, sec)
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(d), d); err != nil {
			return err
		}
		if env := d.Spec.Template.Spec.Containers[0].Env; env[0].Value != "chat-turn.cell.localhost" || slices.ContainsFunc(env, func(e corev1.EnvVar) bool { return e.Name == "CERT" }) {
			return fmt.Errorf("env %+v", d.Spec.Template.Spec.Containers[0].Env)
		}
		return nil
	})
	kubelet(t, "app-chat", "chat")
	gone(t, route)
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
}

// A name cert-manager's own check holds up says why only on its challenge
// (E-442): once that has waited a while, the name shows its reason.
func TestChallengeReason(t *testing.T) {
	ctx := context.Background()
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-chal"}}); err != nil {
		t.Fatal(err)
	}
	ch := &unstructured.Unstructured{}
	ch.SetGroupVersionKind(gvkChallenge)
	ch.SetNamespace("app-chal")
	ch.SetName("c1")
	ch.Object["spec"] = map[string]any{"dnsName": "stuck.example.com"}
	if err := k8s.Create(ctx, ch); err != nil {
		t.Fatal(err)
	}
	ch.Object["status"] = map[string]any{"reason": "Waiting for HTTP-01 challenge propagation: wrong status code '404', expected '200'"}
	if err := k8s.Status().Update(ctx, ch); err != nil {
		t.Fatal(err)
	}
	c := &challenges{rd: k8s, ns: "app-chal", now: time.Now()}
	if got, err := c.reason(ctx, "stuck.example.com"); err != nil || got != "" {
		t.Errorf("a fresh challenge: %q, %v", got, err)
	}
	c = &challenges{rd: k8s, ns: "app-chal", now: time.Now().Add(stuckAfter + time.Minute)}
	if got, err := c.reason(ctx, "stuck.example.com"); err != nil || !strings.Contains(got, "404") {
		t.Errorf("a stuck challenge: %q, %v", got, err)
	}
	for cutOff, want := range map[bool]string{false: "open port 80", true: "cut the app off"} {
		c.cutOff = cutOff
		if msg, _, err := notIssued(ctx, certificate(&cellv1.App{}, "stuck", []string{"stuck.example.com"}), c); err != nil || !strings.Contains(msg, want) {
			t.Errorf("stuck, cut off %t: %q, %v", cutOff, msg, err)
		}
	}
	if got, _ := c.reason(ctx, "other.example.com"); got != "" {
		t.Errorf("another name: %q", got)
	}
}
