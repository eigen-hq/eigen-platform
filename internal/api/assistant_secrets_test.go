package api

import (
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Passwords and keys never go through an assistant (the guide, Connect your
// own assistant): what it reads goes to its maker's model, as what an agent
// reads goes to the cell's (E-103), and a hostile text can make it pass them
// on. A person in the console still reads them.
func TestNoPasswordGoesThroughAnAssistant(t *testing.T) {
	const secret = "Kr7mQ2vX9pLw4t"
	app := installed("shop", "oidc")
	app.Spec.Source.Image.Env = []corev1.EnvVar{{Name: "SMTP_PASSWORD", Value: secret}, {Name: "COLOR", Value: "blue"}}
	change := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "shop-1"}, Spec: cellv1.ChangeRequestSpec{App: "shop", Action: "update", Risk: "low", Reason: "New password",
		Patch:     &apiextensionsv1.JSON{Raw: []byte(`{"source":{"image":{"env":[{"name":"SMTP_PASSWORD","value":"` + secret + `"}]}}}`)},
		Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}, Approval: cellv1.Approval{Required: true}}}
	deploy := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-1"}, Spec: cellv1.DeploySpec{
		Input: cellv1.DeployInput{Kind: "compose", Text: "services:\n  shop:\n    environment:\n      SMTP_PASSWORD: " + secret + "\n"}, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}}}
	h := newHarness(t, app, change, deploy)
	for _, path := range []string{"/v0/apps/shop", "/v0/apps", "/v0/changes/shop-1", "/v0/changes", "/v0/deploys/deploy-1", "/v0/deploys"} {
		for _, who := range []string{"admin", "assistant"} {
			code, body := h.do("GET", path, who, nil)
			if code != 200 {
				t.Errorf("%s reads %s: %d %v", who, path, code, body)
			}
			if got := strings.Contains(fmt.Sprint(body), secret); got != (who == "admin") {
				t.Errorf("%s reads the password in %s: %v", who, path, got)
			}
		}
	}
	// Logs hold more of them than anything else.
	for who, c := range map[string]*Caller{"an assistant": {Role: RoleAdmin, Via: ViaAssistant}, "an app": {Role: RoleAdmin, Via: ViaApp}, "an agent": {Role: RoleAgent}} {
		if got := readLog("The admin password is "+secret, "", 10, withholds(c)); strings.Contains(got, secret) {
			t.Errorf("%s reads the password in a log", who)
		}
	}
	if withholds(&Caller{Role: RoleAdmin}) {
		t.Error("an admin in the console reads a log with holes")
	}
}
