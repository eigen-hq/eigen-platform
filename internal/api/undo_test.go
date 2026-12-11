package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	admv1 "k8s.io/api/admissionregistration/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

func TestUndoChange(t *testing.T) {
	app := installed("notes", "oidc")
	app.Generation, app.UID, app.Spec.Version = 3, "notes-1", "1.1"
	before := installed("notes", "oidc").Spec
	before.Health.TimeoutSeconds = 30
	prev, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	done := func(name string, gen int64) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.1"}`)}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: prev},
				AppliedGeneration: gen, AppUID: "notes-1"}}
	}
	h := newHarness(t, app, done("notes-update-a", 3), done("notes-update-old", 2))

	if code, _ := h.do("POST", "/v0/changes/notes-update-a/undo", "viewer", nil); code != 403 {
		t.Errorf("viewer undoes: %d", code)
	}
	if code, _ := h.do("POST", "/v0/changes/notes-update-old/undo", "admin", nil); code != 409 {
		t.Errorf("undo under a later change: %d", code)
	}
	code, body := h.do("POST", "/v0/changes/notes-update-a/undo", "admin", nil)
	if code != 202 || field(body, "action") != "update" || field(body, "patch", "version") != "1.0" ||
		field(body, "approval", "decision") != "Approved" || field(body, "approval", "by") != "admin-user" || field(body, "reason") != "Undo of notes-update-a" {
		t.Fatalf("undo: %d %v", code, body)
	}
	if field(body, "patch", "health", "timeoutSeconds") != 30.0 || field(body, "replace") != nil {
		t.Errorf("undo patch: %v", body)
	}
	if code, _ := h.do("POST", "/v0/changes/"+field(body, "name").(string)+"/undo", "admin", nil); code != 409 {
		t.Errorf("undo of a change that has not run: %d", code)
	}
}

// The cell's admission rule on decisions (deploy/base/change-approval.yaml)
// lets an undo through, one that patches the app and one that writes its
// manifest whole: against a real API server, as the API's own account.
func TestUndoPassesAdmission(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./internal/api RUN=TestUndoPassesAdmission runs this)")
	}
	ctx := context.Background()
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../deploy/crd"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	h := newHarness(t)
	as := func(user string) client.WithWatch {
		c := rest.CopyConfig(cfg)
		c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: []string{"system:masters", "system:authenticated"}}
		k, err := client.NewWithWatch(c, client.Options{Scheme: h.kube.Scheme()})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	admin := as("ada")
	raw, err := os.ReadFile("../../deploy/base/change-approval.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for doc := range strings.SplitSeq(string(raw), "\n---\n") {
		var o client.Object = &admv1.ValidatingAdmissionPolicy{}
		if strings.Contains(doc, "kind: ValidatingAdmissionPolicyBinding") {
			o = &admv1.ValidatingAdmissionPolicyBinding{}
		}
		if err := errors.Join(yaml.UnmarshalStrict([]byte(doc), o), admin.Create(ctx, o)); err != nil {
			t.Fatal(err)
		}
	}
	change := func(app, name string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{
			App: app, Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.1"}`)},
			Requester: cellv1.Requester{Kind: "Human", Name: "ada"}, Approval: cellv1.Approval{Required: true}}}
	}
	// The policy takes a moment to apply.
	deadline := time.Now().Add(30 * time.Second)
	decided := change("notes", "decided")
	decided.Spec.Approval.Decision, decided.Spec.Approval.By = "Approved", "ada"
	for admin.Create(ctx, decided.DeepCopy(), client.DryRunAll) == nil {
		if time.Now().After(deadline) {
			t.Fatal("a change recorded with a person's decision is accepted")
		}
		time.Sleep(200 * time.Millisecond)
	}
	h.server.Kube = as("system:serviceaccount:cell-system:cell-api")
	for _, name := range []string{"notes", "wiki"} {
		app := installed(name, "oidc")
		// An old manifest with a null is written whole, not as a patch.
		whole := name == "wiki"
		if whole {
			app.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://charts.example.com", Chart: "wiki", Version: "1",
				Values: &apiextensionsv1.JSON{Raw: []byte(`{"ingress":"off"}`)}}}
		}
		if err := admin.Create(ctx, app); err != nil {
			t.Fatal(err)
		}
		prev, err := json.Marshal(app.Spec)
		if err != nil {
			t.Fatal(err)
		}
		prev = bytes.Replace(prev, []byte(`"ingress":"off"`), []byte(`"ingress":null`), 1)
		app.Spec.Version = "1.1"
		if err := admin.Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		cr := change(name, name+"-update-a")
		if err := admin.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Status = cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: prev},
			AppliedGeneration: app.Generation, AppUID: string(app.UID)}
		if err := admin.Status().Update(ctx, cr); err != nil {
			t.Fatal(err)
		}
		code, body := h.do("POST", "/v0/changes/"+cr.Name+"/undo", "admin", nil)
		if code != 202 {
			t.Errorf("undo of %s: %d %v", name, code, body)
			continue
		}
		var undo cellv1.ChangeRequest
		if err := admin.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &undo); err != nil {
			t.Fatal(err)
		}
		if a := undo.Spec.Approval; a.Decision != "Approved" || a.By != "admin-user" || a.ByID != "uid-admin-user" || (undo.Spec.Replace != nil) != whole {
			t.Errorf("undo of %s: %+v", name, undo.Spec)
		}
	}
}
