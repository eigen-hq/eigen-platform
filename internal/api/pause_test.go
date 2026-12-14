package api

import (
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A paused app (E-569) says who paused it and when, to every role, the
// reason not to viewers; it refuses every change but its start and its
// removal, and a backup; a pause and a start are rated low.
func TestPausedApp(t *testing.T) {
	survey := installed("survey", "oidc")
	survey.Spec.Paused = true
	survey.Status.Phase = cellv1.PhasePaused
	survey.UID = "uid-survey"
	at := metav1.NewTime(time.Date(2026, 12, 11, 14, 20, 0, 0, time.UTC))
	pause := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "survey-pause"},
		Spec: cellv1.ChangeRequestSpec{App: "survey", Action: "update", Reason: "No survey runs until spring.",
			Requester: cellv1.Requester{Kind: "Human", Name: "jonas"}, Patch: &apiextensionsv1.JSON{Raw: []byte(`{"paused":true}`)}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, AppUID: "uid-survey", FinishedAt: &at}}
	h := newHarness(t, survey, installed("notes", "oidc"), pause)

	_, body := h.do("GET", "/v0/apps/survey", "admin", nil)
	if field(body, "phase") != "Paused" || field(body, "paused", "by") != "jonas" || field(body, "paused", "since") != "2026-12-11T14:20:00Z" || field(body, "paused", "reason") != "No survey runs until spring." {
		t.Errorf("paused app for an admin: %v", field(body, "paused"))
	}
	_, list := h.do("GET", "/v0/apps", "viewer", nil)
	for _, a := range list.([]any) {
		if field(a, "name") == "survey" && (field(a, "paused", "by") != "jonas" || field(a, "paused", "reason") != nil) {
			t.Errorf("paused app for a viewer: %v", field(a, "paused"))
		}
		if field(a, "name") == "notes" && field(a, "paused") != nil {
			t.Errorf("a running app reads as paused: %v", a)
		}
	}

	update := map[string]any{"patch": map[string]any{"version": "2.0"}}
	for _, refused := range []struct {
		method, path string
		body         map[string]any
	}{{"PATCH", "/v0/apps/survey", update}, {"POST", "/v0/apps/survey/restart", map[string]any{}}, {"POST", "/v0/apps/survey/backups", map[string]any{}}} {
		code, body := h.do(refused.method, refused.path, "admin", refused.body)
		if code != 409 || field(body, "code") != "app-paused" {
			t.Errorf("%s %s on a paused app: %d %v", refused.method, refused.path, code, body)
		}
	}
	if code, body := h.do("PATCH", "/v0/apps/survey", "admin", map[string]any{"patch": map[string]any{"paused": false}}); code != 202 || field(body, "risk") != "low" {
		t.Errorf("start: %d %v", code, body)
	}
	if code, body := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"paused": true}}); code != 202 || field(body, "risk") != "low" {
		t.Errorf("pause: %d %v", code, body)
	}
}

func TestPausePatch(t *testing.T) {
	for raw, want := range map[string][2]bool{
		`{"paused":true}`: {true, true}, `{"paused":false}`: {false, true}, `{"paused":null}`: {false, true},
		`{"paused":true,"version":"2"}`: {false, false}, `{"version":"2"}`: {false, false}, `[]`: {false, false},
	} {
		if p, ok := cellv1.PausePatch([]byte(raw)); p != want[0] || ok != want[1] {
			t.Errorf("%s: %v %v, want %v", raw, p, ok, want)
		}
	}
}
