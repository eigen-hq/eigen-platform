package api

import (
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A certificate reads as its names, its end and renewal, and is late once
// under a fifth of its life is left, with cert-manager's reason (E-566).
func TestCertificateOf(t *testing.T) {
	cert := func(before, after, renews, ready string) unstructured.Unstructured {
		return unstructured.Unstructured{Object: map[string]any{
			"metadata": map[string]any{"name": "cell-wildcard", "namespace": "cell-system"},
			"spec":     map[string]any{"dnsNames": []any{"*.cell.example"}},
			"status": map[string]any{"notBefore": before, "notAfter": after, "renewalTime": renews,
				"conditions": []any{map[string]any{"type": "Ready", "status": ready}, map[string]any{"type": "Issuing", "message": "Waiting on certificate issuance"}}},
		}}
	}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	v := certificateOf(cert("2026-12-01T00:00:00Z", "2027-03-01T00:00:00Z", "2027-01-30T00:00:00Z", "True"), now)
	if v.Name != "cell-wildcard" || len(v.Names) != 1 || v.Names[0] != "*.cell.example" || !v.Ready || v.Late || v.Why != "" {
		t.Fatalf("fresh: %+v", v)
	}
	if !v.NotAfter.Equal(time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)) || !v.Renews.Equal(time.Date(2027, 1, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("times: %v, %v", v.NotAfter, v.Renews)
	}
	// 90 days, 10 left: past its renewal, not renewed.
	v = certificateOf(cert("2026-09-25T12:00:00Z", "2026-12-24T12:00:00Z", "2026-11-24T12:00:00Z", "True"), now)
	if !v.Late || v.Why != "Waiting on certificate issuance" {
		t.Errorf("late: %+v", v)
	}
	// Not issued yet: no times, not ready.
	v = certificateOf(cert("", "", "", "False"), now)
	if v.NotAfter != nil || v.Renews != nil || v.Ready || v.Late {
		t.Errorf("new: %+v", v)
	}
}

// The cell's certificates and an app's, the one that ends first first;
// auditors read them, viewers do not (E-566).
func TestListCertificates(t *testing.T) {
	cert := func(ns, name, host, after string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
			"metadata": map[string]any{"name": name, "namespace": ns},
			"spec":     map[string]any{"dnsNames": []any{host}},
			"status":   map[string]any{"notBefore": "2026-10-01T00:00:00Z", "notAfter": after, "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
		}}
	}
	h := newHarness(t, installed("notes", "oidc"),
		cert(cell.SystemNamespace, "cell-wildcard", "*.cell.test", "2026-12-30T00:00:00Z"),
		cert("app-notes", "notes-tls", "notes.example.org", "2026-12-20T00:00:00Z"))
	if code, _ := h.do("GET", "/v0/certificates", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads the certificates: %d", code)
	}
	code, body := h.do("GET", "/v0/certificates", "auditor", nil)
	if code != 200 {
		t.Fatalf("certificates: %d %v", code, body)
	}
	var v struct{ Certificates []certificateView }
	decode(t, body, &v)
	if len(v.Certificates) != 2 || v.Certificates[0].Name != "notes-tls" || v.Certificates[1].Names[0] != "*.cell.test" || !v.Certificates[0].Ready {
		t.Errorf("certificates: %+v", v.Certificates)
	}
}
