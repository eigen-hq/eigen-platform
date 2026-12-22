package api

import (
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// People get what the platform took over of an app's first sign-in; agents,
// assistants and viewers get the way only, never a value (E-420). An admin
// marks a waiting app's setup done with a change.
func TestFirstSignIn(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.FirstSignIn = &cellv1.FirstSignIn{Way: "wizard", Pending: true}
	mine := installed("mine", "proxy")
	mine.Spec.Owner = "none-user"
	state, _ := json.Marshal(cell.SignIn{Values: []cell.SignInValue{{PrintedValue: cell.PrintedValue{Label: "Setup token", Value: "q7Rk2mZx9LwT3vPb8NcY4hJd"}, Source: "log"}}})
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-notes", Name: cell.SignInSecret}, Data: map[string][]byte{cell.SignInKey: state}}
	h := newHarness(t, notes, mine, secret)

	for _, c := range []struct {
		token, app string
		want       int
	}{{"admin", "notes", 200}, {"none", "mine", 200}, {"none", "notes", 403}, {"viewer", "notes", 403},
		{"agent", "notes", 403}, {"assistant", "notes", 403}} {
		code, body := h.do("GET", "/v0/apps/"+c.app+"/first-sign-in", c.token, nil)
		if code != c.want {
			t.Errorf("%s reads the first sign-in of %s: %d %v", c.token, c.app, code, body)
		}
		if c.app != "notes" || code != 200 {
			continue
		}
		v := body.(map[string]any)
		values, _ := v["values"].([]any)
		if v["way"] != "wizard" || v["pending"] != true || len(values) != 1 || values[0].(map[string]any)["value"] != "q7Rk2mZx9LwT3vPb8NcY4hJd" {
			t.Errorf("first sign-in: %v", v)
		}
	}

	// An agent reads how to get in, never a value.
	code, body := h.do("GET", "/v0/apps/notes", "agent", nil)
	raw, _ := json.Marshal(body)
	if code != 200 || !strings.Contains(string(raw), `"firstSignIn":{"pending":true,"reset":false,"way":"wizard"}`) || strings.Contains(string(raw), "q7Rk2mZx") {
		t.Errorf("an agent reads app notes: %d %s", code, raw)
	}

	if code, _ := h.do("POST", "/v0/apps/notes/first-sign-in/done", "viewer", nil); code != 403 {
		t.Errorf("a viewer marks the setup done: %d", code)
	}
	if code, _ := h.do("POST", "/v0/apps/mine/first-sign-in/done", "admin", nil); code != 409 {
		t.Errorf("setup done of an app that does not wait: %d", code)
	}
	code, body = h.do("POST", "/v0/apps/notes/first-sign-in/done", "admin", nil)
	if code != 202 {
		t.Fatalf("setup done: %d %v", code, body)
	}
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &changes); err != nil {
		t.Fatal(err)
	}
	if len(changes.Items) != 1 || string(changes.Items[0].Spec.Patch.Raw) != `{"firstSignIn":{"pending":null}}` || !changes.Items[0].Spec.Approval.Required {
		t.Errorf("changes %+v", changes.Items)
	}
}

// Whoever reads how an app's admin signs in makes a new password for it, and
// nobody else (E-635): the change waits for the yes of an admin, or is the
// owner's own. An app that names no command for it says who finds one.
func TestNewPassword(t *testing.T) {
	reset := []string{"sh", "-c", "read -r PASS && export PASS && exec set-password"}
	notes := installed("notes", "oidc")
	notes.Spec.FirstSignIn = &cellv1.FirstSignIn{Way: "password", Secret: "admin", Login: "admin", Reset: reset}
	mine := installed("mine", "proxy")
	mine.Spec.Owner = "none-user"
	mine.Spec.FirstSignIn = &cellv1.FirstSignIn{Way: "log", Login: "admin", Reset: reset}
	h := newHarness(t, notes, mine, installed("plain", "oidc"))

	for _, c := range []struct {
		token, app string
		want       int
	}{{"none", "notes", 403}, {"viewer", "notes", 403}, {"agent", "notes", 403}, {"assistant", "notes", 403},
		{"admin", "plain", 409}, {"admin", "notes", 202}, {"none", "mine", 202}} {
		code, body := h.do("POST", "/v0/apps/"+c.app+"/first-sign-in/password", c.token, nil)
		if code != c.want {
			t.Errorf("%s makes a new password for %s: %d %v", c.token, c.app, code, body)
		}
		if code == 409 && body.(map[string]any)["code"] != "no-password-command" {
			t.Errorf("without a command: %v", body)
		}
	}
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &changes); err != nil {
		t.Fatal(err)
	}
	if len(changes.Items) != 2 {
		t.Fatalf("changes %+v", changes.Items)
	}
	for _, cr := range changes.Items {
		by := map[string]string{"notes": "admin-user", "mine": cellv1.PolicyPersonal}[cr.Spec.App]
		if cr.Spec.Action != "password" || cr.Spec.Patch != nil || !cr.Spec.Approval.Required || cr.Spec.Approval.By != by {
			t.Errorf("change of %s: %+v", cr.Spec.App, cr.Spec)
		}
	}

	code, body := h.do("GET", "/v0/apps/notes", "agent", nil)
	if raw, _ := json.Marshal(body); code != 200 || !strings.Contains(string(raw), `"firstSignIn":{"pending":false,"reset":true,"way":"password"}`) {
		t.Errorf("an agent reads app notes: %d %s", code, raw)
	}
}
