package controller

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Let's Encrypt gives a domain 50 new certificates a week and one set of
// names 5 (E-477). A removed app's certificate therefore waits in
// CredentialsNamespace for the app's next installation: one installed
// again, the next copy of an app, a live test's next run. cert-manager
// takes a Secret that fits the Certificate as it is and asks for none.

// keptName names the Secret a certificate for names waits in; the stores of
// credentials hold a dot, so none has the name. It goes by the certificate's
// own name too: an app reads the key of the one for its ports (E-442), which
// must not come to serve another app.
func keptName(certificate string, names []string) string {
	names = slices.Sorted(slices.Values(names))
	h := sha256.Sum256([]byte(certificate + "/" + strings.Join(names, ",")))
	return "kept-tls-" + hex.EncodeToString(h[:12])
}

// keepCertificate sets the certificate in Secret name of ns aside before
// the app goes. One of the cell's own authority (it comes with ca.crt) has
// no limit, and one cert-manager did not write is not the cell's.
// ponytail: one that nobody takes stays after it expired, a few KB per
// removed name; sweep them once that adds up.
func (r *AppReconciler) keepCertificate(ctx context.Context, ns, name string) error {
	var s corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil {
		return client.IgnoreNotFound(err)
	}
	block, _ := pem.Decode(s.Data[corev1.TLSCertKey])
	if s.Annotations["cert-manager.io/certificate-name"] != name || len(s.Data["ca.crt"]) > 0 || block == nil {
		return nil
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil // cert-manager replaces such a one, so nobody misses it
	}
	kept := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: keptName(name, leaf.DNSNames), Annotations: map[string]string{}},
		Type:       s.Type, Data: s.Data,
	}
	for k, v := range s.Annotations {
		if strings.HasPrefix(k, "cert-manager.io/") {
			kept.Annotations[k] = v
		}
	}
	if err := r.Create(ctx, kept); !apierrors.IsAlreadyExists(err) {
		return err
	}
	return r.Update(ctx, kept)
}

// takeCertificates puts a kept certificate where each Certificate of objs
// that has none yet looks for it.
func (r *AppReconciler) takeCertificates(ctx context.Context, objs ...client.Object) error {
	for _, o := range objs {
		u, ok := o.(*unstructured.Unstructured)
		if !ok || u.GetKind() != gvkCertificate.Kind {
			continue
		}
		err := r.Get(ctx, client.ObjectKeyFromObject(u), &corev1.Secret{})
		if err == nil {
			continue
		}
		if !apierrors.IsNotFound(err) {
			return err
		}
		names, _, err := unstructured.NestedStringSlice(u.Object, "spec", "dnsNames")
		if err != nil {
			return err
		}
		var kept corev1.Secret
		err = r.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: keptName(u.GetName(), names)}, &kept)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := r.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: u.GetNamespace(), Name: u.GetName(), Labels: u.GetLabels(), Annotations: kept.Annotations},
			Type:       kept.Type, Data: kept.Data,
		}); err != nil && !apierrors.IsAlreadyExists(err) {
			return err
		}
		if err := r.Delete(ctx, &kept); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

// beingIssued is a certificate nothing holds up: it takes a moment, some
// minutes on a busy cell.
const beingIssued = "being issued"

// issued tells whether certificate c of app is there, and if not why in plain
// words.
func (r *AppReconciler) issued(ctx context.Context, app *cellv1.App, c *unstructured.Unstructured) (bool, string, error) {
	ok, _, err := readyCondition(c)
	if err != nil || ok {
		return ok, "", err
	}
	msg, detail, err := notIssued(ctx, c, &challenges{rd: apiReader(r.Reader, r), ns: c.GetNamespace(), now: r.now(), cutOff: app.CutOff()})
	switch msg {
	case "":
		msg = beingIssued
	case notIssuedYet:
		msg += ": " + detail
	}
	return false, msg, err
}

// shownWithin is how long an app that comes up waits for the ingress to show
// its new certificate.
const shownWithin = 5 * time.Second

// ingressAddr is where the ingress shows certificates; tests replace it.
var ingressAddr = cell.Ingress + ":443"

// shown waits until the ingress shows a certificate for each of names. It
// takes up what is new every two seconds, and until then whoever opens the
// address meets their browser's warning. What does not come in time, or an
// ingress that does not answer, holds no app up.
func (r *AppReconciler) shown(ctx context.Context, names []string) {
	if r.Probe != nil {
		return // no ingress in a test
	}
	ctx, cancel := context.WithTimeout(ctx, shownWithin)
	defer cancel()
	for _, name := range names {
		for !shows(ctx, name) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
}

// shows tells whether the ingress has a certificate for name, also where it
// does not answer.
func shows(ctx context.Context, name string) bool {
	// Which one it shows is the question here, not whether to trust it.
	d := tls.Dialer{Config: &tls.Config{ServerName: name, InsecureSkipVerify: true}}
	c, err := d.DialContext(ctx, "tcp", ingressAddr)
	if err != nil {
		return true
	}
	defer func() { _ = c.Close() }()
	return c.(*tls.Conn).ConnectionState().PeerCertificates[0].VerifyHostname(name) == nil
}

// notIssued says in plain words what holds certificate c up, with
// cert-manager's own message; both are empty while nothing does.
func notIssued(ctx context.Context, c *unstructured.Unstructured, ch *challenges) (msg, detail string, err error) {
	names, _, _ := unstructured.NestedStringSlice(c.Object, "spec", "dnsNames")
	if detail, err = ch.lastFailure(ctx, c); err != nil {
		return "", "", err
	}
	if detail != "" && len(names) > 0 {
		if ch.cutOff && certCauseOf(detail) == causeReach {
			return cutOffProblem(names[0]), detail, nil
		}
		return issueProblem(names[0], detail, nextTry(c, detail)), detail, nil
	}
	// Let's Encrypt was not asked yet: the cell's own check holds a name up.
	for _, name := range names {
		if detail, err = ch.reason(ctx, name); err != nil || detail != "" {
			if ch.cutOff {
				return cutOffProblem(name), detail, err
			}
			return selfCheckProblem(name), detail, err
		}
	}
	return "", "", nil
}

// retryAfter is when Let's Encrypt says a used up limit has room again.
var retryAfter = regexp.MustCompile(`retry after (\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) UTC`)

// nextTry is when the cell asks again for certificate c, whose last try
// failed with detail (waitAfter). A used up limit makes every try before it
// has room again fail too, so it is the first one after that. Zero when
// that is not known.
func nextTry(c *unstructured.Unstructured, detail string) time.Time {
	cause := certCauseOf(detail)
	var room time.Time
	if cause == causeLimit {
		m := retryAfter.FindStringSubmatch(detail)
		if m == nil {
			return time.Time{}
		}
		var err error
		if room, err = time.Parse(time.DateTime, m[1]); err != nil {
			return time.Time{}
		}
	}
	failed, _, _ := unstructured.NestedString(c.Object, "status", "lastFailureTime")
	at, err := time.Parse(time.RFC3339, failed)
	if err != nil {
		return room
	}
	tries, _, _ := unstructured.NestedInt64(c.Object, "status", "failedIssuanceAttempts")
	for at = at.Add(waitAfter(cause, tries)); at.Before(room); at = at.Add(waitAfter(cause, tries)) {
		tries = max(tries, 1) + 1
	}
	return at
}
