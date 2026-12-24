package controller

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// certCause is why Let's Encrypt gave out no certificate, as far as it
// decides who has to do something and when to ask again.
type certCause int

const (
	causeUnknown certCause = iota
	causeLimit             // its limit of new certificates is used up
	causeName              // it issues none for this name
	causeCAA               // the domain's CAA record forbids it
	causeReach             // it could not check the name at the cell
	causeTheirs            // a problem of its own, whatever the cell does
)

// acmeError is the type a certificate authority gives its error (RFC 8555,
// 6.7); its number alone says nothing: a missing answer of the cell and a
// certificate the authority lost for a moment are both a 404.
var acmeError = regexp.MustCompile(`urn:ietf:params:acme:error:(\w+)`)

// refusedCheck is how cert-manager words an order that failed because a
// name did not pass its check; why stands only on the name's challenge.
const refusedCheck = `order is in "invalid" state:`

// certCauseOf reads the cause from cert-manager's message of a failed try
// (challenges.lastFailure).
func certCauseOf(detail string) certCause {
	kind := ""
	if m := acmeError.FindStringSubmatch(detail); m != nil {
		kind = m[1]
	}
	switch kind {
	case "rateLimited":
		return causeLimit
	case "rejectedIdentifier":
		return causeName
	case "caa":
		return causeCAA
	case "connection", "dns", "tls", "incorrectResponse":
		return causeReach
	case "serverInternal":
		return causeTheirs
	}
	if _, why, ok := strings.Cut(detail, refusedCheck); ok {
		if strings.TrimSpace(why) == "" {
			return causeUnknown
		}
		return causeReach
	}
	// Let's Encrypt took the order and then does not find it, or what
	// belongs to it. A request it finds fault with is not its problem.
	if slices.Contains([]string{"", "malformed", "orderNotReady", "badNonce"}, kind) {
		for _, step := range []string{"Failed to finalize Order", "Failed to retrieve", "Failed to fetch authorization"} {
			if strings.Contains(detail, step) {
				return causeTheirs
			}
		}
	}
	return causeUnknown
}

// askSooner is how long the cell waits after the first failures in a row of
// a cause where asking again soon has a chance; cert-manager alone waits an
// hour after the first. Let's Encrypt allows 5 failed checks of a name an
// hour and 5 certificates for the same names a week, and one it made and
// could not hand out counts.
var askSooner = map[certCause][]time.Duration{
	causeTheirs: {time.Minute, 5 * time.Minute, 15 * time.Minute},
	// Somebody may just have opened the port or set the record.
	causeReach: {15 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute},
}

// waitAfter is how long nobody asks after the tries-th failure in a row:
// first as askSooner has it, then as cert-manager does, an hour and twice as
// long after each next one, 32 hours at most.
func waitAfter(cause certCause, tries int64) time.Duration {
	soon := askSooner[cause]
	n := max(tries, 1) - 1
	if n < int64(len(soon)) {
		return soon[n]
	}
	return time.Hour << min(n-int64(len(soon)), 5)
}

// lastFailure is cert-manager's message of the last failed try for c, with
// the reason of the challenge where only that has it; "" while none failed.
func (c *challenges) lastFailure(ctx context.Context, cert *unstructured.Unstructured) (string, error) {
	conds, _, _ := unstructured.NestedSlice(cert.Object, "status", "conditions")
	detail := failedIssuing(conds)
	if !strings.HasSuffix(detail, refusedCheck) {
		return detail, nil
	}
	if err := c.load(ctx); err != nil {
		return "", err
	}
	names, _, _ := unstructured.NestedStringSlice(cert.Object, "spec", "dnsNames")
	for _, ch := range c.items {
		dns, _, _ := unstructured.NestedString(ch.Object, "spec", "dnsName")
		state, _, _ := unstructured.NestedString(ch.Object, "status", "state")
		why, _, _ := unstructured.NestedString(ch.Object, "status", "reason")
		if why != "" && slices.Contains([]string{"invalid", "errored", "expired"}, state) &&
			slices.ContainsFunc(names, func(n string) bool { return strings.TrimPrefix(n, "*.") == dns }) {
			return detail + " " + why, nil
		}
	}
	return detail, nil
}

// CertificateReconciler asks Let's Encrypt again for a certificate sooner
// than cert-manager does by itself, where that has a chance (askSooner): a
// problem of a minute at Let's Encrypt must not keep an app without its
// address for an hour (E-948).
type CertificateReconciler struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
}

func (r *CertificateReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("certificate").
		For(obj(gvkCertificate, "", "")).
		Complete(r)
}

func (r *CertificateReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	cert := obj(gvkCertificate, req.Namespace, req.Name).(*unstructured.Unstructured)
	if err := r.Get(ctx, req.NamespacedName, cert); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	detail, err := (&challenges{rd: apiReader(r.Reader, r), ns: req.Namespace, now: now}).lastFailure(ctx, cert)
	if err != nil || detail == "" || askSooner[certCauseOf(detail)] == nil {
		return ctrl.Result{}, err
	}
	next := nextTry(cert, detail)
	if next.IsZero() {
		return ctrl.Result{}, nil
	}
	if left := next.Sub(now); left > 0 {
		return ctrl.Result{RequeueAfter: left}, nil
	}
	// As "cmctl renew" does: with Issuing true, cert-manager drops the
	// failed request and starts a new one. It keeps count of the failures.
	conds, _, err := unstructured.NestedSlice(cert.Object, "status", "conditions")
	if err != nil {
		return ctrl.Result{}, err
	}
	for i := range conds {
		if c, _ := conds[i].(map[string]any); c["type"] == "Issuing" {
			conds[i] = map[string]any{"type": "Issuing", "status": "True", "reason": "AskedAgain", "message": "The cell asks again after a failure",
				"observedGeneration": cert.GetGeneration(), "lastTransitionTime": now.UTC().Format(time.RFC3339)}
		}
	}
	if err := unstructured.SetNestedSlice(cert.Object, conds, "status", "conditions"); err != nil {
		return ctrl.Result{}, err
	}
	ctrl.LoggerFrom(ctx).Info("asking for the certificate again", "failure", detail)
	return ctrl.Result{}, r.Status().Update(ctx, cert)
}
