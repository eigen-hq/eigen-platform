package api

import (
	"encoding/json"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A running app changes with the switches of a deploy's start (E-361): the
// app shows its setup, a setup sent becomes an update change through the
// app's approval, a personal app stays one.
func TestAppSetup(t *testing.T) {
	notes := installed("notes", "oidc")
	mine := installed("mine", "proxy")
	mine.Spec.Owner = "admin-user"
	h := newHarness(t, notes, mine)

	code, body := h.do("GET", "/v0/apps/notes", "admin", nil)
	if code != 200 || field(body, "setup", "login") != "oidc" || field(body, "setup", "cache", "use") != false {
		t.Fatalf("setup: %d %v", code, field(body, "setup"))
	}
	if _, body := h.do("GET", "/v0/apps/notes", "viewer", nil); field(body, "setup") != nil {
		t.Errorf("a viewer reads the setup: %v", field(body, "setup"))
	}

	patch := func(name string) map[string]any {
		t.Helper()
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
			t.Fatal(err)
		}
		// Its lists are whole: it runs only on the app it was made from.
		if cr.Annotations[cellv1.AnnotationAppGeneration] == "" {
			t.Errorf("change %s is not pinned to the app", name)
		}
		var p map[string]any
		if err := json.Unmarshal(cr.Spec.Patch.Raw, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	code, body = h.do("PUT", "/v0/apps/notes/setup", "admin", map[string]any{"setup": map[string]any{
		"cache": map[string]any{"use": true}, "settings": []any{map[string]any{"name": "TZ", "value": "Europe/Berlin"}}}})
	if code != 202 || field(body, "action") != "update" || field(body, "approval", "by") != "admin-user" {
		t.Fatalf("company app: %d %v", code, body)
	}
	p := patch(field(body, "name").(string))
	if env, _ := json.Marshal(field(p, "source", "image", "env")); field(p, "needs", "cache", "memory") != "256Mi" ||
		!strings.Contains(string(env), `"REDIS_URL"`) || !strings.Contains(string(env), `"Europe/Berlin"`) {
		t.Errorf("patch: %v", p)
	}

	// The owner's own change is theirs (E-190); ports stay off a personal app.
	code, body = h.do("PUT", "/v0/apps/mine/setup", "admin", map[string]any{"setup": map[string]any{
		"login": "none", "ports": []any{map[string]any{"port": 7881}}, "settings": []any{map[string]any{"name": "TZ", "value": "UTC"}}}})
	if code != 202 || field(body, "approval", "by") != cellv1.PolicyPersonal {
		t.Fatalf("personal app: %d %v", code, body)
	}
	if p := patch(field(body, "name").(string)); field(p, "access") != nil {
		t.Errorf("a personal app's access changed: %v", p)
	}

	for _, c := range []struct {
		name  string
		setup map[string]any
		want  int
	}{
		{"nothing changes", map[string]any{"login": "oidc"}, 409},
		{"a new login mode", map[string]any{"login": "proxy"}, 409},
		{"a secret as a setting", map[string]any{"settings": []any{map[string]any{"name": "API_TOKEN", "value": "x"}}}, 400},
		{"a new secret", map[string]any{"secrets": []any{map[string]any{"name": "API_TOKEN"}}}, 400},
	} {
		if code, body := h.do("PUT", "/v0/apps/notes/setup", "admin", map[string]any{"setup": c.setup}); code != c.want {
			t.Errorf("%s: %d %v, want %d", c.name, code, body, c.want)
		}
	}
	if code, _ := h.do("PUT", "/v0/apps/notes/setup", "viewer", map[string]any{"setup": map[string]any{"login": "none"}}); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
}
