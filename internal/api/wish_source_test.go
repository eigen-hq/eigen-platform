package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An admin's yes to a colleague's wish is for what comes from the repository
// they saw (E-496): another image an agent put into it waits for a look.
func TestAWishRunsWhatItsAdminSaw(t *testing.T) {
	for name, c := range map[string]struct {
		by, image, decided string
	}{
		"built from it":     {"Agent", "apps.cell.internal/apps/tool", "Approved"},
		"named by it":       {"Agent", "ghcr.io/acme/worker", "Approved"},
		"read in it":        {"Human", "ghcr.io/acme/tool", "Approved"},
		"a stranger's":      {"Agent", "evil.example/x/tool", ""},
		"another app's own": {"Agent", "apps.cell.internal/apps/payroll", ""},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			h := newRequests(t)
			id := field(h.as("person:ana", "POST", "/v0/me/requests", map[string]any{"kind": "app", "product": "Acme Tool", "for": "everyone"}, 201), "id").(string)
			v := h.as("admin", "GET", "/v0/requests/"+id+"?git=https://git.example/acme/tool", nil, 200)
			h.as("admin", "POST", "/v0/requests/"+id+"/decision", map[string]any{"outcome": "yes", "revision": field(v, "revision"), "access": []string{"everyone"},
				"instead": map[string]any{"source": map[string]any{"kind": "git", "url": "https://git.example/acme/tool"}}}, 200)
			dep := h.view(id)["deploy"].(string)
			var d cellv1.Deploy
			if err := h.kube.Get(ctx, client.ObjectKey{Name: dep}, &d); err != nil {
				t.Fatal(err)
			}
			d.Status = cellv1.DeployStatus{Stage: cellv1.DeployUnderstood, Name: "tool", Detected: &cellv1.DeployDetected{Kind: "compose", Port: 80,
				Scan: &cellv1.DeployScan{Services: []cellv1.ScanService{{Name: "worker", Image: "ghcr.io/acme/worker:1.0"}}}}}
			if err := h.kube.Update(ctx, &d); err != nil {
				t.Fatal(err)
			}
			h.tick()
			if err := h.kube.Get(ctx, client.ObjectKey{Name: dep}, &d); err != nil || d.Spec.Start == nil {
				t.Fatalf("start: %+v %v", d.Spec.Start, err)
			}
			spec := installed(d.Spec.Start.Name, "proxy").Spec
			spec.Source.Image.Repository, spec.Access.Groups = strings.Replace(c.image, "apps/tool", "apps/"+d.Spec.Start.Name, 1), nil
			raw, err := json.Marshal(spec)
			if err != nil {
				t.Fatal(err)
			}
			cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: dep + "-r1", Labels: map[string]string{cellv1.LabelDeploy: dep}}, Spec: cellv1.ChangeRequestSpec{App: d.Spec.Start.Name, Action: "install",
				Patch: &apiextensionsv1.JSON{Raw: raw}, Requester: cellv1.Requester{Kind: c.by, Name: "packer"}, Approval: cellv1.Approval{Required: true}}}
			if err := h.kube.Create(ctx, cr); err != nil {
				t.Fatal(err)
			}
			// As the operator records the packer's manifest (recorded).
			d.Status.Stage, d.Status.Change, d.Status.Image = cellv1.DeployWaitingForApproval, cr.Name, spec.Source.Image.Repository+":1.0"
			if err := h.kube.Update(ctx, &d); err != nil {
				t.Fatal(err)
			}
			h.tick()
			if got := h.changes(d.Spec.Start.Name)[0].Spec.Approval.Decision; got != c.decided {
				t.Errorf("%s: decision %q, want %q", spec.Source.Image.Repository, got, c.decided)
			}
		})
	}
}

// The name on a wish is what a colleague typed. An admin says yes to a
// repository, so its address and its version stand with what they agree to,
// before the platform has read it and after.
func TestAWishSaysWhereItComesFrom(t *testing.T) {
	h := newRequests(t)
	id := field(h.as("person:ana", "POST", "/v0/me/requests", map[string]any{"kind": "app", "product": "Excalidraw", "for": "everyone"}, 201), "id").(string)
	from := func(v any) string {
		t.Helper()
		gets, _ := field(v, "plan", "gets").([]any)
		for _, g := range gets {
			if says, _ := field(g, "says").(string); strings.Contains(says, "git.example/x/excalidraw") && field(g, "wide") == true {
				return says
			}
		}
		t.Errorf("%v says yes to %q, and nothing says where that comes from: %v", field(v, "plan", "title"), field(v, "plan", "source", "url"), gets)
		return ""
	}
	at := "/v0/requests/" + id + "?git=https://git.example/x/excalidraw"
	from(h.as("admin", "GET", at, nil, 200))
	if says := from(h.as("admin", "GET", at+"&ref=refs/pull/7/head", nil, 200)); !strings.Contains(says, "refs/pull/7/head") {
		t.Errorf("which version: %q", says)
	}

	// Once read, beside what it gets.
	dep := understoodDeploy("dep-excalidraw")
	dep.Spec.Input = cellv1.DeployInput{Kind: "git", URL: "https://git.example/x/excalidraw"}
	dep.Status.Name, dep.Status.Manifest = "excalidraw", &apiextensionsv1.JSON{Raw: mustJSON(installed("excalidraw", "proxy").Spec)}
	if err := h.kube.Create(context.Background(), dep); err != nil {
		t.Fatal(err)
	}
	if _, err := h.server.onRequest(context.Background(), id, func(q *cellv1.Request) error {
		q.Status.Deploy = dep.Name
		q.Status.Found = &cellv1.RequestFound{By: "ops", Summary: "The maintained build.", Source: &cellv1.RequestSource{Kind: "git", URL: dep.Spec.Input.URL}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	v := h.view(id)
	from(v)
	if gets, _ := field(v, "plan", "gets").([]any); len(gets) < 2 {
		t.Errorf("what it gets is gone: %v", gets)
	}
}
