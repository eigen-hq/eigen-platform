package controller

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ownDomain labels the certificates of the app's own names.
const ownDomain = "cell.internal/own-domain"

// domainCert names the certificate (and its Secret) of one of the app's
// own names, apart from the one of its cell names: a name whose renewal
// fails never takes the cell address down with it. It goes by the name,
// so a move keeps the old name's certificate.
func domainCert(app *cellv1.App, name string) string {
	h := sha256.Sum256([]byte(name))
	return app.Name + "-d" + hex.EncodeToString(h[:4]) + "-tls"
}

// ownNames are the app's own names the cell can serve: its domain and
// its aliases (E-441).
func ownNames(app *cellv1.App, cfg cell.Config) []string {
	var names []string
	for _, n := range app.Spec.Access.Domains() {
		if cfg.DomainProblem(n) == "" {
			names = append(names, n)
		}
	}
	return names
}

// ownServed are the app's own names as far as they are served.
type ownServed struct {
	// live is the domain once it is the app's address; aliases are the
	// aliases that forward people.
	live    string
	aliases []string
	// hosts are its hosts' own names (E-442) by the host's name.
	hosts map[string]*cellv1.DomainStatus
}

// names are the own names that are live, the domain first.
func (s ownServed) names() []string {
	var names []string
	if s.live != "" {
		names = append(names, s.live)
	}
	names = append(names, s.aliases...)
	for _, h := range slices.Sorted(maps.Keys(s.hosts)) {
		if st := s.hosts[h]; st.State == cellv1.DomainLive {
			names = append(names, st.Name)
		}
	}
	return names
}

// ensureDomains serves the app's own names (E-330, E-441, E-442): its
// domain, which is the app's address once live, its aliases, which forward
// people once live, and its hosts' own names, which lead to their host. A
// host's own name waits like the host while the app waits for its setup
// (E-440). The names never hold the app up: the cell address serves on
// whatever DNS does.
func (r *AppReconciler) ensureDomains(ctx context.Context, app *cellv1.App, cfg cell.Config) (out ownServed, err error) {
	app.Status.Domain, app.Status.Aliases = nil, nil
	ch := &challenges{rd: apiReader(r.Reader, r), ns: Namespace(app.Name), now: r.now(), cutOff: app.CutOff()}
	var want []string
	if d := app.Spec.Access.Domain; d != "" {
		if app.Status.Domain, err = r.serveName(ctx, app, cfg, d, ch); err != nil {
			return ownServed{}, err
		}
		if app.Status.Domain.State == cellv1.DomainLive {
			out.live = d
		}
		want = append(want, domainCert(app, d))
	}
	for _, d := range app.Spec.Access.Aliases {
		st, err := r.serveName(ctx, app, cfg, d, ch)
		if err != nil {
			return ownServed{}, err
		}
		app.Status.Aliases = append(app.Status.Aliases, *st)
		if st.State == cellv1.DomainLive {
			out.aliases = append(out.aliases, d)
		}
		want = append(want, domainCert(app, d))
	}
	out.hosts = map[string]*cellv1.DomainStatus{}
	for _, h := range app.Spec.Access.Hosts {
		if h.Domain == "" || app.Spec.Guarded() {
			continue
		}
		st, err := r.serveName(ctx, app, cfg, h.Domain, ch)
		if err != nil {
			return ownServed{}, err
		}
		out.hosts[h.Name] = st
		want = append(want, domainCert(app, h.Domain))
	}
	// The certificates of names the app no longer has go.
	var certs unstructured.UnstructuredList
	certs.SetGroupVersionKind(gvkCertificate.GroupVersion().WithKind(gvkCertificate.Kind + "List"))
	if err := r.List(ctx, &certs, client.InNamespace(Namespace(app.Name)), client.HasLabels{ownDomain}); err != nil {
		return ownServed{}, err
	}
	for i := range certs.Items {
		if !slices.Contains(want, certs.Items[i].GetName()) {
			if err := r.deleteOwn(ctx, &certs.Items[i]); err != nil {
				return ownServed{}, err
			}
		}
	}
	return out, nil
}

// challenges are cert-manager's ACME challenges of an app's namespace,
// read once per reconcile and only when a name is stuck: before Let's
// Encrypt checks a name, cert-manager checks it from inside the cell, and
// only the challenge says why that fails.
type challenges struct {
	rd     client.Reader
	ns     string
	now    time.Time
	cutOff bool // the app is cut off from the network, and the answer to a check with it
	items  []unstructured.Unstructured
	loaded bool
}

// stuckAfter is how long a challenge may wait before its reason shows: a
// new route takes some seconds to serve it.
const stuckAfter = 3 * time.Minute

func (c *challenges) load(ctx context.Context) error {
	if c.loaded {
		return nil
	}
	var list unstructured.UnstructuredList
	list.SetGroupVersionKind(gvkChallenge.GroupVersion().WithKind(gvkChallenge.Kind + "List"))
	if err := c.rd.List(ctx, &list, client.InNamespace(c.ns)); err != nil && !apimeta.IsNoMatchError(err) {
		return err
	}
	c.items, c.loaded = list.Items, true
	return nil
}

// reason is why the challenge of name has waited for longer than
// stuckAfter, "" when none has.
func (c *challenges) reason(ctx context.Context, name string) (string, error) {
	if err := c.load(ctx); err != nil {
		return "", err
	}
	for _, ch := range c.items {
		dns, _, _ := unstructured.NestedString(ch.Object, "spec", "dnsName")
		why, _, _ := unstructured.NestedString(ch.Object, "status", "reason")
		if dns == name && why != "" && c.now.Sub(ch.GetCreationTimestamp().Time) > stuckAfter {
			return why, nil
		}
	}
	return "", nil
}

// dropDomains deletes the certificates of the app's own names and their
// Secrets: the names are released, cert-manager must not renew them.
func (r *AppReconciler) dropDomains(ctx context.Context, app *cellv1.App) error {
	var certs unstructured.UnstructuredList
	certs.SetGroupVersionKind(gvkCertificate.GroupVersion().WithKind(gvkCertificate.Kind + "List"))
	if err := r.List(ctx, &certs, client.InNamespace(Namespace(app.Name)), client.HasLabels{ownDomain}); err != nil {
		return err
	}
	for i := range certs.Items {
		c := &certs.Items[i]
		if err := r.keepCertificate(ctx, c.GetNamespace(), c.GetName()); err != nil {
			return err
		}
		if err := client.IgnoreNotFound(r.Delete(ctx, c)); err != nil {
			return err
		}
		if err := client.IgnoreNotFound(r.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: c.GetNamespace(), Name: c.GetName()}})); err != nil {
			return err
		}
	}
	return nil
}

// serveName asks for the certificate of one of the app's own names once
// DNS points it at the cell, as every failed validation counts against
// Let's Encrypt's limits; once asked for, a lookup that fails moves
// nothing.
func (r *AppReconciler) serveName(ctx context.Context, app *cellv1.App, cfg cell.Config, name string, ch *challenges) (*cellv1.DomainStatus, error) {
	st := &cellv1.DomainStatus{Name: name, State: cellv1.DomainWaiting, Message: cfg.DomainProblem(name)}
	if st.Message != "" {
		return st, nil
	}
	st.Record, st.Record6 = cfg.DomainRecord(name), cfg.DomainRecord6(name)
	cert := certificate(app, domainCert(app, name), []string{name})
	l := labels(app)
	l[ownDomain] = "true"
	cert.SetLabels(l)
	cur := obj(gvkCertificate, cert.GetNamespace(), cert.GetName())
	err := r.Get(ctx, client.ObjectKeyFromObject(cur), cur)
	if client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	if err != nil {
		if st.Message, st.Answers = r.pointsHere(ctx, name, cfg); st.Message != "" {
			// Its owner changes the record at their DNS provider.
			r.calm.tell(app.Name, "name "+name, st.Message, func(ctx context.Context) (string, error) {
				now, _ := r.pointsHere(ctx, name, cfg)
				return now, nil
			})
			return st, nil
		}
	}
	if err := r.takeCertificates(ctx, cert); err != nil {
		return nil, err
	}
	published, err := r.apply(ctx, cert)
	if err != nil {
		return nil, err
	}
	c := findKind(published, "Certificate")
	ok, _, err := readyCondition(c)
	if err != nil || !ok {
		st.State = cellv1.DomainIssuing
		if err == nil {
			st.Message, st.Detail, err = notIssued(ctx, c, ch)
		}
		return st, err
	}
	st.State = cellv1.DomainLive
	return st, nil
}

// notIssuedYet is all there is to say about a failure nobody named yet.
const notIssuedYet = "Let's Encrypt did not issue the certificate yet; the cell tries again by itself"

// limitUsedUp starts the message of a certificate that waits for Let's
// Encrypt's limit alone: nobody can do anything about it.
const limitUsedUp = "Let's Encrypt's limit of new certificates for this domain is used up for now. Nothing is wrong with the app or the cell, which asks again by itself"

// problemOfTheirs starts the message of a certificate that failed for a
// reason of Let's Encrypt's own: nobody can do anything about it either.
const problemOfTheirs = "Let's Encrypt, which gives out the certificates, has a problem of its own at the moment. Nothing is wrong with the app, its address or the cell, which asks again by itself"

// issueProblem says in plain words why Let's Encrypt did not issue the
// certificate of name, from cert-manager's message, and what to do; next
// is when the cell asks again, zero when unknown.
func issueProblem(name, detail string, next time.Time) string {
	when := ""
	if !next.IsZero() {
		when = " on " + next.UTC().Format(cell.Stamp)
	}
	switch certCauseOf(detail) {
	case causeLimit:
		return limitUsedUp + cmp.Or(when, ", within a week at most")
	case causeTheirs:
		return problemOfTheirs + when
	case causeReach:
		return "Let's Encrypt could not reach the cell at " + name + " on port 80: check that its DNS record points at the cell and that no router or firewall in front of the cell blocks port 80; the cell tries again by itself" + when
	case causeName:
		return "Let's Encrypt does not issue certificates for " + name + ": its policy forbids this name; use another name"
	case causeCAA:
		return "a CAA record of the domain does not allow Let's Encrypt: add letsencrypt.org to it, or remove it; the cell tries again by itself"
	}
	return notIssuedYet
}

// selfCheckProblem says what to do when cert-manager's own check of name,
// before it asks Let's Encrypt, keeps failing (E-442).
func selfCheckProblem(name string) string {
	return "the cell cannot reach itself at " + name + " on port 80, so it has not asked Let's Encrypt yet: a proxy or CDN in front of the name, or a firewall that lets port 443 through but not port 80, usually holds it up; point the name straight at the cell and open port 80; the cell tries again by itself"
}

// cutOffProblem says why no check of name comes through while its app is cut
// off (E-463, E-516): a closed port or a proxy would be the wrong trail.
func cutOffProblem(name string) string {
	return "the cell disconnected the app from the network, so Let's Encrypt cannot check " + name + " and gives out no certificate; nothing is wrong with the name, a proxy or a firewall; see on the app's page why it was disconnected and decide how it comes back; the certificate then follows by itself"
}

// aliasRoute forwards people from the app's aliases to its address, path
// and query kept: a Middleware and an Ingress of the app's, which never
// reach its pods. The redirect is temporary (302, 307 for methods other
// than GET): a browser keeps a permanent one for good, and any alias may
// become the address.
func aliasRoute(app *cellv1.App, svc string, aliases []string, addr string) []client.Object {
	ns := Namespace(app.Name)
	mw := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "traefik.io/v1alpha1", "kind": "Middleware",
		"metadata": map[string]any{"name": aliasRoutes, "namespace": ns, "labels": toAny(labels(app))},
		"spec": map[string]any{"redirectRegex": map[string]any{
			"regex": "^https?://[^/]+(.*)", "replacement": "https://" + addr + "${1}",
		}},
	}}
	prefix := networkingv1.PathTypePrefix
	ing := &networkingv1.Ingress{ObjectMeta: meta(app, aliasRoutes), Spec: networkingv1.IngressSpec{IngressClassName: ptr("traefik")}}
	ing.Annotations = map[string]string{"traefik.ingress.kubernetes.io/router.middlewares": ns + "-" + aliasRoutes + "@kubernetescrd"}
	for _, name := range aliases {
		ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{name}, SecretName: domainCert(app, name)})
		ing.Spec.Rules = append(ing.Spec.Rules, networkingv1.IngressRule{Host: name, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{Path: "/", PathType: &prefix, Backend: networkingv1.IngressBackend{
				Service: &networkingv1.IngressServiceBackend{Name: svc, Port: networkingv1.ServiceBackendPort{Number: app.Spec.Access.Port}},
			}}},
		}}})
	}
	return []client.Object{mw, ing}
}

// pointsHere says why DNS does not point name at the cell yet, "" when it
// does, and what DNS answers for it now: its A record at the cell's public
// address, and an AAAA record, if it has one, at the cell's IPv6 address
// (E-435). Let's Encrypt checks over IPv6 first when there is one, so a
// stray one fails the certificate.
func (r *AppReconciler) pointsHere(ctx context.Context, name string, cfg cell.Config) (string, []string) {
	lookup := net.DefaultResolver.LookupHost
	if r.LookupHost != nil {
		lookup = r.LookupHost
	}
	want, err := netip.ParseAddr(cfg.PublicAddress)
	if err != nil {
		return "DNS does not point " + name + " at the cell yet", nil
	}
	want6, _ := netip.ParseAddr(cfg.Address6)
	// An app's names are looked up one after the other: a resolver that
	// does not answer holds none up for long.
	at, cancel := context.WithTimeout(ctx, 3*time.Second)
	addrs, _ := lookup(at, name)
	cancel()
	found := false
	for _, a := range addrs {
		p, err := netip.ParseAddr(a)
		if err != nil {
			continue
		}
		switch p = p.Unmap(); {
		case p == want.Unmap():
			found = true
		case p.Is6() && p != want6 && want.Unmap().Is4():
			if !want6.IsValid() {
				return "the AAAA record of " + name + " points at " + p.String() + ", and this cell has no IPv6 address yet: remove the AAAA record", addrs
			}
			return "the AAAA record of " + name + " points at " + p.String() + ", not at the cell: set it to " + want6.String() + ", or remove it", addrs
		}
	}
	switch {
	case len(addrs) == 0:
		return "DNS has no record for " + name + " yet", nil
	case !found:
		return name + " points at " + strings.Join(addrs, ", ") + ", not at the cell: set its record to " + cfg.PublicAddress, addrs
	}
	return "", nil
}

// appCert names the certificate, and its Secret, the app ends TLS with
// itself on its ports (E-442).
func appCert(app *cellv1.App) string { return app.Name + "-cert" }

// certDir is where an image app finds that certificate's files.
const certDir = "/etc/cell/tls"

// ensureAppCert keeps the certificate of names for TLS the app ends itself
// (needs.certificate, E-442): its cell name and its live own names, which
// DNS already points at the cell. Only the first one holds the app up: on
// a renewal or a change of names it goes on with the one it has, and its
// pods restart once the new one is there.
func (r *AppReconciler) ensureAppCert(ctx context.Context, app *cellv1.App, cfg cell.Config, names []string) (map[string]any, string, error) {
	var msg string
	if !app.Hidden() {
		if err := ensureACMEAccount(ctx, r.Client, cfg, names[0]); err != nil {
			return nil, "", err
		}
		cert := certificate(app, appCert(app), names)
		if err := r.takeCertificates(ctx, cert); err != nil {
			return nil, "", err
		}
		published, err := r.apply(ctx, cert)
		if err != nil {
			return nil, "", err
		}
		ok, why, err := r.issued(ctx, app, findKind(published, "Certificate"))
		if err != nil {
			return nil, "", err
		}
		msg = why
		app.Status.Certificate = &cellv1.CertificateStatus{SecretName: appCert(app), Names: names, Ready: ok, Message: why}
	}
	var sec corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: appCert(app)}, &sec)
	if client.IgnoreNotFound(err) != nil {
		return nil, "", err
	}
	if err != nil && app.Hidden() {
		// Nobody opens a restore test's copy (E-476): one it signs itself
		// lets the app start.
		crt, key, err := serverCert(names...)
		if err != nil {
			return nil, "", err
		}
		sec = corev1.Secret{ObjectMeta: meta(app, appCert(app)), Type: corev1.SecretTypeTLS,
			Data: map[string][]byte{corev1.TLSCertKey: []byte(crt), corev1.TLSPrivateKeyKey: []byte(key)}}
		if err := r.Create(ctx, &sec); err != nil {
			return nil, "", err
		}
	}
	if len(sec.Data[corev1.TLSCertKey]) == 0 {
		return nil, "certificate for its own TLS: " + cmp.Or(msg, beingIssued), nil
	}
	h := sha256.Sum256(sec.Data[corev1.TLSCertKey])
	return map[string]any{"secretName": appCert(app), "version": hex.EncodeToString(h[:8]),
		"certFile": certDir + "/" + corev1.TLSCertKey, "keyFile": certDir + "/" + corev1.TLSPrivateKeyKey}, "", nil
}

// dropAppCert deletes that certificate and its Secret once the app ends
// TLS no longer itself; a Secret of that name cert-manager did not write
// for it stays.
func (r *AppReconciler) dropAppCert(ctx context.Context, app *cellv1.App) error {
	app.Status.Certificate = nil
	ns := Namespace(app.Name)
	if err := r.deleteOwn(ctx, obj(gvkCertificate, ns, appCert(app))); err != nil && !apimeta.IsNoMatchError(err) {
		return err
	}
	var sec corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: appCert(app)}, &sec); err != nil {
		return client.IgnoreNotFound(err)
	}
	if sec.Annotations["cert-manager.io/certificate-name"] != appCert(app) {
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, &sec))
}

// nativeClient is the client ID of one of the app's own clients (E-331):
// "_" is in no app's name, so no app's client ID is another's.
func nativeClient(app *cellv1.App, name string) string { return cell.NativeClient(app.Name, name) }

// clientRedirects are where a client of the app receives the sign-in: a
// path on each of the app's names, anything else as declared.
func clientRedirects(c cellv1.Client, hosts []string) []string {
	var out []string
	for _, u := range c.RedirectURIs {
		if !strings.HasPrefix(u, "/") {
			out = append(out, u)
			continue
		}
		for _, h := range hosts {
			out = append(out, "https://"+h+u)
		}
	}
	return out
}
