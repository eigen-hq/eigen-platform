package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func ownDeploy(name, by, mode string) *cellv1.Deploy {
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "upload"}, Requester: cellv1.Requester{Kind: "Human", Name: by, ID: "uid-" + by}}}
	if mode != "" {
		d.Spec.Start = &cellv1.DeployStart{By: by, ByID: "uid-" + by, Name: name, Mode: mode}
		if mode == "personal" {
			d.Spec.Start.Owner = by
		}
	}
	return d
}

func cellConfigWith(apps string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.org", "appsDomain": apps}}
}

// Once everyone may start own apps, a person who is no admin reaches their
// own deploys, which start as own apps, and nobody else's (E-500).
func TestMembersDeploy(t *testing.T) {
	everyone := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, Data: map[string]string{"who": "everyone"}}
	h := newHarness(t, cellConfigWith("example-apps.com"), everyone,
		ownDeploy("theirs", "viewer-user", "personal"), ownDeploy("company", "none-user", "company"), ownDeploy("mine", "none-user", ""),
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "their-notes"}, Spec: cellv1.AppSpec{Owner: "viewer-user"}})
	// Sharing an app reads its whole manifest: its owner's act alone.
	if code, body := h.do("POST", "/v0/deploys", "none", map[string]any{"kind": "app", "app": "their-notes"}); code != http.StatusForbidden {
		t.Errorf("a member shares another's app: %d %v", code, body)
	}
	for key := range memberDeploys {
		method, path, _ := strings.Cut(key, " ")
		if !strings.Contains(path, "{name}") {
			continue
		}
		var payload any
		if method != "GET" {
			payload = map[string]any{}
		}
		for _, name := range []string{"theirs", "company"} {
			if code, body := h.do(method, strings.Replace(path, "{name}", name, 1), "none", payload); code != http.StatusForbidden {
				t.Errorf("a member %s %s of %s: %d %v", method, path, name, code, body)
			}
		}
	}
	if code, body := h.do("GET", "/v0/deploys/mine", "none", nil); code != 200 {
		t.Errorf("their own deploy: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/deploys", "none", nil); len(body.([]any)) != 1 {
		t.Errorf("a member lists %v, want their own deploy only", body)
	}
	if code, body := h.do("POST", "/v0/deploys/mine/start", "none", map[string]any{"name": "tool", "mode": "company"}); code != http.StatusForbidden {
		t.Errorf("a member starts a company app: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/deploys/mine/start", "none", map[string]any{"name": "tool", "mode": "personal"}); code == http.StatusForbidden {
		t.Errorf("a member may not start their own app: %v", body)
	}
	if code, _ := h.do("GET", "/v0/own-apps", "none", nil); code != http.StatusForbidden {
		t.Errorf("a member reads the overview: %d", code)
	}
	if code, body := h.do("GET", "/v0/own-apps", "admin", nil); code != 200 || body.(map[string]any)["policy"].(map[string]any)["who"] != "everyone" {
		t.Errorf("overview: %d %v", code, body)
	}

	// Admins only: a member reaches no deploy, also not their own.
	h = newHarness(t, cellConfigWith("example-apps.com"), ownDeploy("mine", "none-user", ""))
	if code, _ := h.do("GET", "/v0/deploys/mine", "none", nil); code != http.StatusForbidden {
		t.Errorf("admins only, a member reads their deploy: %d", code)
	}
}

// Everyone may start own apps only once they answer under a second domain.
func TestOwnAppsPolicy(t *testing.T) {
	for apps, want := range map[string]int{"": http.StatusConflict, "apps.cell.example.org": http.StatusConflict, "example-apps.com": 200} {
		h := newHarness(t, cellConfigWith(apps), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}})
		if code, body := h.do("PUT", "/v0/own-apps/policy", "admin", map[string]any{"who": "everyone"}); code != want {
			t.Errorf("%q: %d %v, want %d", apps, code, body, want)
		}
	}
}

// A setup change of an own app holding a copy of company data keeps the
// copy, its room and memory (E-493, E-500): the CRD refuses to drop it.
func TestSetupKeepsCopy(t *testing.T) {
	mem := resource.MustParse("4Gi")
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "tool"}, Spec: cellv1.AppSpec{Owner: "admin-user", Access: cellv1.Access{Subdomain: "tool"},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres", Size: resource.MustParse("50Gi"), Memory: &mem, CopyOf: &cellv1.DataCopy{App: "shop", Backup: "b1"}}}}}
	h := newHarness(t, app)
	code, body := h.do("PUT", "/v0/apps/tool/setup", "admin", map[string]any{"setup": map[string]any{"internet": map[string]any{"use": true}}})
	if code != http.StatusAccepted {
		t.Fatalf("%d %v", code, body)
	}
	if patch := fmt.Sprint(body.(map[string]any)["patch"]); strings.Contains(patch, "database") {
		t.Errorf("the setup touches the copy: %s", patch)
	}
}

// A person removes an own app of theirs whatever their role and whoever
// may start own apps, with its data and at once; nobody else's (E-500).
func TestOwnerRemoves(t *testing.T) {
	h := newHarness(t,
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "my-tool"}, Spec: cellv1.AppSpec{Owner: "none-user"}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "their-tool"}, Spec: cellv1.AppSpec{Owner: "viewer-user"}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "company"}})
	for _, name := range []string{"their-tool", "company"} {
		if code, body := h.do("DELETE", "/v0/apps/"+name, "none", nil); code != http.StatusForbidden {
			t.Errorf("a member removes %s: %d %v", name, code, body)
		}
	}
	if code, body := h.do("DELETE", "/v0/apps/my-tool?deleteData=false", "none", nil); code != http.StatusAccepted {
		t.Fatalf("the owner removes their app: %d %v", code, body)
	}
	var crs cellv1.ChangeRequestList
	if err := h.server.Kube.List(t.Context(), &crs); err != nil {
		t.Fatal(err)
	}
	if len(crs.Items) != 1 {
		t.Fatalf("changes: %+v", crs.Items)
	}
	if cr := crs.Items[0].Spec; cr.App != "my-tool" || cr.Action != "remove" || !cr.DeleteData || cr.Approval.By != cellv1.PolicyPersonal || cr.Requester.Name != "none-user" {
		t.Errorf("removal: %+v", cr)
	}
}
