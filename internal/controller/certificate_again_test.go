package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// How cert-manager 1.21 words a failed try.
const (
	orderFailed  = `The certificate request has failed to complete and will be retried: Failed to wait for order resource "wiki-tls-1-42" to become ready: order is in "errored" state: `
	checkRefused = `The certificate request has failed to complete and will be retried: Failed to wait for order resource "wiki-tls-1-42" to become ready: order is in "invalid" state: `
	lostByThem   = orderFailed + `Failed to finalize Order: 404 urn:ietf:params:acme:error:malformed: Certificate not found`
)

// After a problem of Let's Encrypt's own the cell asks again a minute later
// and not an hour, then waits longer each time; after a check that did not
// reach the cell it asks every quarter of an hour; a used up limit and a
// refused name stay with cert-manager (E-948). It does so with the rights
// deploy/base gives the operator.
func TestAskAgainForCertificate(t *testing.T) {
	ctx := context.Background()
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-again"}}); err != nil {
		t.Fatal(err)
	}
	operator, err := client.New(as(operatorAccount), client.Options{Scheme: k8s.Scheme()})
	if err != nil {
		t.Fatal(err)
	}
	failed := time.Date(2026, 12, 24, 13, 54, 23, 0, time.UTC)
	for name, c := range map[string]struct {
		detail, challenge string
		tries             int64
		wait              time.Duration // 0: not this rule's
	}{
		"start-tls":    {detail: lostByThem, tries: 1, wait: time.Minute}, // an address of the platform's own
		"theirs":       {detail: lostByThem, tries: 1, wait: time.Minute},
		"theirs-twice": {detail: lostByThem, tries: 2, wait: 5 * time.Minute},
		"theirs-long":  {detail: lostByThem, tries: 5, wait: 2 * time.Hour},
		"port-closed": {detail: checkRefused, tries: 1, wait: 15 * time.Minute,
			challenge: "Error accepting authorization: acme: authorization error for port-closed.example.com: 400 urn:ietf:params:acme:error:connection: 203.0.113.7: Timeout during connect (likely firewall problem)"},
		"limit":   {detail: orderFailed + "Failed to create Order: 429 urn:ietf:params:acme:error:rateLimited: too many certificates (50) already issued", tries: 1},
		"policy":  {detail: orderFailed + "Failed to create Order: 400 urn:ietf:params:acme:error:rejectedIdentifier: forbidden by policy", tries: 1},
		"unknown": {detail: checkRefused, tries: 1},
	} {
		ns := "app-again"
		if name == "start-tls" {
			ns = cell.SystemNamespace
		}
		cert := obj(gvkCertificate, ns, name).(*unstructured.Unstructured)
		cert.Object["spec"] = map[string]any{"dnsNames": []any{name + ".example.com"}, "secretName": name}
		if err := k8s.Create(ctx, cert); err != nil {
			t.Fatal(err)
		}
		cert.Object["status"] = map[string]any{"lastFailureTime": failed.Format(time.RFC3339), "failedIssuanceAttempts": c.tries, "conditions": []any{
			map[string]any{"type": "Ready", "status": "False", "reason": "DoesNotExist", "message": "Issuing certificate as Secret does not exist"},
			map[string]any{"type": "Issuing", "status": "False", "reason": "Failed", "message": c.detail, "lastTransitionTime": failed.Format(time.RFC3339)},
		}}
		if err := k8s.Status().Update(ctx, cert); err != nil {
			t.Fatal(err)
		}
		if c.challenge != "" {
			ch := obj(gvkChallenge, ns, name).(*unstructured.Unstructured)
			ch.Object["spec"] = map[string]any{"dnsName": name + ".example.com"}
			if err := k8s.Create(ctx, ch); err != nil {
				t.Fatal(err)
			}
			ch.Object["status"] = map[string]any{"state": "invalid", "reason": c.challenge}
			if err := k8s.Status().Update(ctx, ch); err != nil {
				t.Fatal(err)
			}
		}
		at := func(d time.Duration) (time.Duration, string) {
			t.Helper()
			r := &CertificateReconciler{Client: operator, Now: func() time.Time { return failed.Add(d) }}
			res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cert)})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(cert), cert); err != nil {
				t.Fatal(err)
			}
			conds, _, _ := unstructured.NestedSlice(cert.Object, "status", "conditions")
			issuing := conds[1].(map[string]any)
			return res.RequeueAfter, issuing["status"].(string)
		}
		if c.wait == 0 {
			if left, asked := at(100 * time.Hour); left != 0 || asked != "False" {
				t.Errorf("%s: asked again (%v, issuing %s)", name, left, asked)
			}
			continue
		}
		if left, asked := at(c.wait - 10*time.Second); left != 10*time.Second || asked != "False" {
			t.Errorf("%s: too early, %v left, issuing %s", name, left, asked)
		}
		if left, asked := at(c.wait); left != 0 || asked != "True" {
			t.Errorf("%s: %v left, issuing %s", name, left, asked)
		}
		// cert-manager goes on counting, and tells the new try from the old
		// by when it began.
		tries, _, _ := unstructured.NestedInt64(cert.Object, "status", "failedIssuanceAttempts")
		if conds, _, _ := unstructured.NestedSlice(cert.Object, "status", "conditions"); tries != c.tries || len(conds) != 2 ||
			conds[1].(map[string]any)["lastTransitionTime"] != failed.Add(c.wait).Format(time.RFC3339) {
			t.Errorf("%s: status after asking again: %v", name, cert.Object["status"])
		}
	}
	// What people read of a name that did not pass has the challenge's
	// reason, and when the cell asks again.
	cert := obj(gvkCertificate, "app-again", "port-closed").(*unstructured.Unstructured)
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(cert), cert); err != nil {
		t.Fatal(err)
	}
	_ = unstructured.SetNestedSlice(cert.Object, []any{map[string]any{"type": "Issuing", "status": "False", "reason": "Failed", "message": strings.TrimSpace(checkRefused)}}, "status", "conditions")
	msg, detail, err := notIssued(ctx, cert, &challenges{rd: k8s, ns: "app-again", now: failed})
	if err != nil || !strings.Contains(msg, "blocks port 80; the cell tries again by itself on 2026-12-24 14:09 UTC") || !strings.Contains(detail, "likely firewall problem") {
		t.Errorf("%q (%s), %v", msg, detail, err)
	}
	// An app that is cut off passes no check: its port is not the cause.
	if msg, _, err := notIssued(ctx, cert, &challenges{rd: k8s, ns: "app-again", now: failed, cutOff: true}); err != nil || !strings.Contains(msg, "disconnected the app") {
		t.Errorf("disconnected: %q, %v", msg, err)
	}
}
