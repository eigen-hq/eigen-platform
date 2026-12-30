package api

import (
	"fmt"
	"strings"
	"testing"

	apiextv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An agent reads a deploy's setup without the secret a person typed into
// its settings; people see it as typed (E-255).
func TestDeploySetupWithheldFromAgents(t *testing.T) {
	d := &cellv1.Deploy{Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{Name: "app", Setup: &cellv1.DeploySetup{
		Settings: []cellv1.SetupSetting{{Name: "SMTP_PASSWORD", Value: "hunter2-secret"}, {Name: "TZ", Value: "UTC"}}}}}}
	agent := viewDeployAs(&Caller{Role: RoleAgent}, d).Start.Setup.Settings
	if agent[0].Value == "hunter2-secret" || agent[1].Value != "UTC" {
		t.Errorf("agent reads %+v", agent)
	}
	if person := viewDeployAs(&Caller{Role: "admin"}, d).Start.Setup.Settings; person[0].Value != "hunter2-secret" {
		t.Errorf("person reads %+v", person)
	}
	if d.Spec.Start.Setup.Settings[0].Value != "hunter2-secret" {
		t.Error("the view changed the deploy")
	}
}

// A renamed app has its new name on its install too, and one that came later
// under the same name lends an old install nothing.
func TestAnInstallIsCalledLikeItsApp(t *testing.T) {
	of := func(name, uid string) *cellv1.Deploy {
		return &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "image", URL: "ghcr.io/o/board:1"}, Requester: cellv1.Requester{Kind: "Human", Name: "ada"}}, Status: cellv1.DeployStatus{App: "board", AppUID: uid,
			Manifest: &apiextv1.JSON{Raw: []byte(`{"title":"Board of old"}`)}}}
	}
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board", UID: "one"}, Spec: cellv1.AppSpec{Title: "Our board"}}, of("dep-now", "one"), of("dep-before", "zero"))
	if code, body := h.do("GET", "/v0/deploys", "admin", nil); code != 200 || !strings.Contains(fmt.Sprint(body), "title:Our board") {
		t.Errorf("the list: %d, %v", code, body)
	}
	for name, want := range map[string]any{"dep-now": "Our board", "dep-before": nil} {
		if code, body := h.do("GET", "/v0/deploys/"+name, "admin", nil); code != 200 || body.(map[string]any)["title"] != want {
			t.Errorf("%s: %d, %v, want %v", name, code, body, want)
		}
	}
}
