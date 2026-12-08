package api

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An app's own domain (E-330) is a change like any other, refused before
// anyone approves it when the cell cannot serve it or another app has it;
// the app shows how far it is.
func TestAppDomain(t *testing.T) {
	taken := installed("plain", "none")
	taken.Spec.Access.Domain = "plain.example.com"
	notes := installed("notes", "oidc")
	notes.Status.Domain = &cellv1.DomainStatus{Name: "old.example.com", State: cellv1.DomainWaiting,
		Record: &cellv1.DNSRecord{Type: "A", Name: "old.example.com", Value: "192.0.2.10"}}
	building := func(name, owner string) *cellv1.Deploy {
		d := ranDeploy(name, "image", strings.TrimPrefix(name, "dep-"), owner)
		d.Status.Stage, d.Spec.Start.At = cellv1.DeployBuild, metav1.Now()
		return d
	}
	h := newHarness(t, notes, taken, building("dep-wiki", ""), building("dep-mine", "ada"), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "cell.localhost", "tls": "acme", "publicAddress": "192.0.2.10"}})

	code, body := h.do("GET", "/v0/apps/notes", "viewer", nil)
	if code != 200 || field(body, "domain", "record", "value") != "192.0.2.10" || field(body, "domain", "state") != "Waiting" {
		t.Errorf("app: %d %v", code, body)
	}
	use := func(domain string) int {
		code, _ := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"access": map[string]any{"domain": domain}}})
		return code
	}
	if code := use("wiki.example.com"); code != 202 {
		t.Errorf("own domain: %d", code)
	}
	if code := use("plain.example.com"); code != 409 {
		t.Errorf("another app's domain: %d", code)
	}
	if code := use("x.cell.localhost"); code != 409 {
		t.Errorf("a name of the cell's domain: %d", code)
	}
	// Any number of aliases; another app's alias stays its.
	taken.Spec.Access.Aliases = []string{"older.example.com"}
	if err := h.kube.Update(t.Context(), taken); err != nil {
		t.Fatal(err)
	}
	alias := func(aliases ...string) int {
		code, _ := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"access": map[string]any{"domain": "new.example.com", "aliases": aliases}}})
		return code
	}
	if code := alias("old.example.com", "shop.example.org", "random.foo.com", "www.shop.example.org", "brand.example.net"); code != 202 {
		t.Errorf("aliases: %d", code)
	}
	if code := alias("older.example.com"); code != 409 {
		t.Errorf("another app's alias: %d", code)
	}

	// An app whose manifest brings a domain is refused the same way, on
	// install and on a deploy; a personal app's manifest keeps none.
	access := func(domain string, aliases ...string) map[string]any {
		return map[string]any{"title": "Wiki", "version": "1", "source": map[string]any{"image": map[string]any{"repository": "example/wiki"}},
			"access": map[string]any{"port": 80, "auth": map[string]any{"mode": "none"}, "domain": domain, "aliases": aliases}}
	}
	for _, c := range []struct {
		path    string
		body    map[string]any
		want    int
		because string
	}{
		{"POST /v0/apps", map[string]any{"name": "wiki", "manifest": access("plain.example.com")}, 409, "install on another app's domain"},
		{"POST /v0/apps", map[string]any{"name": "wiki", "manifest": access("wiki.example.com", "older.example.com")}, 409, "install with another app's alias"},
		{"POST /v0/apps", map[string]any{"name": "wiki", "manifest": access("wiki.example.com")}, 202, "install on a free domain"},
		{"PUT /v0/deploys/dep-wiki/manifest", map[string]any{"manifest": access("plain.example.com")}, 409, "deploy on another app's domain"},
		{"PUT /v0/deploys/dep-mine/manifest", map[string]any{"manifest": access("plain.example.com")}, 202, "personal deploy"},
	} {
		method, path, _ := strings.Cut(c.path, " ")
		if code, body := h.do(method, path, "admin", c.body); code != c.want {
			t.Errorf("%s: %d %v", c.because, code, body)
		}
	}
}
