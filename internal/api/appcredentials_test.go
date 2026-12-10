package api

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin enters an optional key on the app's page and takes it away
// again; a required one can be replaced, never removed; the page shows
// which are set (E-444).
func TestAppCredentials(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "slides"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Credentials: []cellv1.Credential{
		{Name: "UNSPLASH_ACCESS_KEY", Optional: true, Without: "No stock photos"},
		{Name: "LICENSE_KEY"},
	}}}, Status: cellv1.AppStatus{Without: []cellv1.Without{{Need: "credential", Name: "UNSPLASH_ACCESS_KEY", Message: "No stock photos: UNSPLASH_ACCESS_KEY is not set"}},
		Conditions: []metav1.Condition{{Type: "Ready", Status: metav1.ConditionFalse, Reason: "Unhealthy", Message: "credentials: LICENSE_KEY not entered"}}}}
	h := newHarness(t, app)
	store := func() map[string][]byte {
		t.Helper()
		var s corev1.Secret
		if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("slides", "")}, &s); err != nil {
			t.Fatal(err)
		}
		return s.Data
	}

	if _, body := h.do("GET", "/v0/apps/slides", "admin", nil); jsonOf(field(body, "credentials")) !=
		`[{"name":"UNSPLASH_ACCESS_KEY","optional":true,"set":false,"without":"No stock photos"},{"name":"LICENSE_KEY","set":false}]` {
		t.Errorf("credentials: %v", jsonOf(field(body, "credentials")))
	}
	// A viewer reads what it runs without by need only, and no keys (E-63).
	if _, body := h.do("GET", "/v0/apps/slides", "viewer", nil); jsonOf(field(body, "credentials")) != `[]` || jsonOf(field(body, "without")) != `[{"message":"","need":"credential"}]` {
		t.Errorf("viewer: %v %v", jsonOf(field(body, "credentials")), jsonOf(field(body, "without")))
	}
	if code, _ := h.do("PUT", "/v0/apps/slides/credentials", "agent", map[string]any{"values": map[string]string{"UNSPLASH_ACCESS_KEY": "k"}}); code != 403 {
		t.Errorf("an agent enters a key: %d", code)
	}
	if code, _ := h.do("PUT", "/v0/apps/slides/credentials", "admin", map[string]any{"values": map[string]string{"OTHER": "k"}}); code != 400 {
		t.Errorf("a name the app reads not: %d", code)
	}
	if code, _ := h.do("PUT", "/v0/apps/slides/credentials", "admin", map[string]any{"values": map[string]string{"LICENSE_KEY": ""}}); code != 400 {
		t.Errorf("a required key taken away: %d", code)
	}
	if code, body := h.do("PUT", "/v0/apps/slides/credentials", "admin", map[string]any{"values": map[string]string{"UNSPLASH_ACCESS_KEY": "k", "LICENSE_KEY": "l"}}); code != 204 {
		t.Fatalf("enter: %d %v", code, body)
	}
	if s := store(); string(s["UNSPLASH_ACCESS_KEY"]) != "k" || string(s["LICENSE_KEY"]) != "l" {
		t.Fatalf("store: %v", s)
	}
	if code, _ := h.do("PUT", "/v0/apps/slides/credentials", "admin", map[string]any{"values": map[string]string{"UNSPLASH_ACCESS_KEY": ""}}); code != 204 {
		t.Fatalf("take away: %d", code)
	}
	if s := store(); s["UNSPLASH_ACCESS_KEY"] != nil || string(s["LICENSE_KEY"]) != "l" {
		t.Fatalf("store after taking away: %v", s)
	}
}
