package api

import (
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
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
