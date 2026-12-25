package api

import (
	"net/http"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A list names an app's files and leaves what is in them to the app's own
// page (E-1232): a spec taken from a list never empties them.
func TestListsLeaveOutFileContents(t *testing.T) {
	app := installed("notes", "oidc")
	app.Spec.Source.Image.Files = []cellv1.File{{Path: "/etc/notes.conf", Content: "color: blue", Executable: true}}
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "d1"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "image", URL: "example/notes"}, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}}, Status: cellv1.DeployStatus{Manifest: &apiextensionsv1.JSON{Raw: mustJSON(app.Spec)}}}
	h := newHarness(t, app, d)
	files := func(path, key string) map[string]any {
		t.Helper()
		status, got := h.do("GET", path, "admin", nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s answered %d: %v", path, status, got)
		}
		if l, ok := got.([]any); ok {
			got = l[0]
		}
		spec := got.(map[string]any)[key].(map[string]any)
		if spec["title"] != "Notes" {
			t.Fatalf("GET %s: %v", path, spec)
		}
		return spec["source"].(map[string]any)["image"].(map[string]any)["files"].([]any)[0].(map[string]any)
	}
	for path, key := range map[string]string{"/v0/apps": "spec", "/v0/deploys": "manifest"} {
		f := files(path, key)
		if _, there := f["content"]; there || f["path"] != "/etc/notes.conf" || f["executable"] != true {
			t.Errorf("GET %s: %v", path, f)
		}
	}
	for path, key := range map[string]string{"/v0/apps/notes": "spec", "/v0/deploys/d1": "manifest"} {
		if f := files(path, key); f["content"] != "color: blue" {
			t.Errorf("GET %s: %v", path, f)
		}
	}
	// Sent back as the list gave it, it is refused.
	_, l := h.do("GET", "/v0/apps", "admin", nil)
	if status, got := h.do("POST", "/v0/apps", "admin", map[string]any{"name": "again", "manifest": l.([]any)[0].(map[string]any)["spec"]}); status < 400 || status >= 500 {
		t.Errorf("a spec without what its files hold: %d %v", status, got)
	}
}
