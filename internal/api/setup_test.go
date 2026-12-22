package api

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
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
		{"a new secret without a value", map[string]any{"secrets": []any{map[string]any{"name": "API_TOKEN"}}}, 400},
	} {
		if code, body := h.do("PUT", "/v0/apps/notes/setup", "admin", map[string]any{"setup": c.setup}); code != c.want {
			t.Errorf("%s: %d %v, want %d", c.name, code, body, c.want)
		}
	}
	if code, _ := h.do("PUT", "/v0/apps/notes/setup", "viewer", map[string]any{"setup": map[string]any{"login": "none"}}); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
}

// Any value can be a secret, whatever its name (E-800): entered with it, or
// taken over from the setting it was. No change and no answer holds it.
func TestSetupSecrets(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.Source.Image.Env = []corev1.EnvVar{{Name: "HOSTING_ACCESS", Value: "was-readable"}, {Name: "TZ", Value: "UTC"}, {Name: "LINK", Value: "https://{{ .domain }}"}}
	mine := installed("mine", "proxy")
	mine.Spec.Owner = "someone"
	chart := installed("chart", "oidc")
	chart.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{}}
	h := newHarness(t, notes, mine, chart)
	put := func(app, as string, names []string, values map[string]string) (int, map[string]any) {
		t.Helper()
		var secrets []any
		for _, n := range names {
			secrets = append(secrets, map[string]any{"name": n})
		}
		body := map[string]any{"setup": map[string]any{"secrets": secrets}}
		if values != nil {
			body["values"] = values
		}
		code, out := h.do("PUT", "/v0/apps/"+app+"/setup", as, body)
		return code, out.(map[string]any)
	}

	code, body := put("notes", "admin", []string{"HOSTING_ACCESS", "DOOR"}, map[string]string{"DOOR": "4711-new"})
	if code != 202 {
		t.Fatalf("setup: %d %v", code, body)
	}
	var kept corev1.Secret
	if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("notes", "")}, &kept); err != nil {
		t.Fatal(err)
	}
	if string(kept.Data["HOSTING_ACCESS"]) != "was-readable" || string(kept.Data["DOOR"]) != "4711-new" {
		t.Errorf("kept: %v", kept.Data)
	}
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil {
		t.Fatal(err)
	}
	all := jsonOf(cr) + jsonOf(body)
	if patch := string(cr.Spec.Patch.Raw); strings.Contains(patch, `"value":"was-readable"`) || !strings.Contains(patch, `"DOOR"`) || !strings.Contains(patch, `"TZ"`) || strings.Contains(all, "4711-new") || strings.Contains(all, "was-readable") {
		t.Errorf("patch: %s", patch)
	}
	// Whoever edits the change before their yes may keep its secrets.
	if got := credentialsIn(cr.Spec.Patch); !slices.Equal(got, []string{"HOSTING_ACCESS", "DOOR"}) {
		t.Errorf("credentials of the change: %v", got)
	}

	for _, c := range []struct {
		why, app, as string
		names        []string
		values       map[string]string
		want         int
	}{
		{"an agent enters a value", "notes", "agent", []string{"DOOR"}, map[string]string{"DOOR": "x"}, 403},
		{"an agent turns a setting into a secret", "notes", "agent", []string{"HOSTING_ACCESS"}, nil, 202},
		{"someone else's own app", "mine", "admin", []string{"DOOR"}, map[string]string{"DOOR": "x"}, 403},
		{"a value for no new secret", "notes", "admin", []string{"DOOR"}, map[string]string{"DOOR": "x", "OTHER": "y"}, 400},
		{"a value the platform fills in", "notes", "admin", []string{"LINK"}, nil, 400},
		{"a chart reads no new name", "chart", "admin", []string{"DOOR"}, map[string]string{"DOOR": "x"}, 409},
	} {
		if code, body := put(c.app, c.as, c.names, c.values); code != c.want {
			t.Errorf("%s: %d %v, want %d", c.why, code, body, c.want)
		}
	}
}
