package api

import (
	"fmt"
	"testing"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Everyone who works here learns where they are and whom to ask (E-981):
// the admins by name, without themselves, and the console only with a role.
func TestMyWorkplace(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Company}, Data: map[string]string{"name": "Bakery Krume"}})
	h.server.Console = &Console{Host: "console.x"}
	ident := h.server.Identity.(*fakeIdentity)
	for _, u := range []keycloak.User{
		{Username: "admin-user", Name: "Me Myself", Active: true, Groups: []string{GroupAdmins}},
		{Username: "murat", Name: "Murat Aydin", Active: true, Groups: []string{GroupAdmins}},
		{Username: "eva", Active: true, Groups: []string{GroupAdmins}},
		{Username: "gone", Name: "Gone", Groups: []string{GroupAdmins}},
		{Username: "admin", Name: "Built in", Active: true, Groups: []string{GroupAdmins}},
		{Username: "lena", Name: "Lena", Active: true},
	} {
		ident.users[u.Username] = u
	}
	for token, want := range map[string]string{
		"admin": "map[admins:[Murat Aydin eva] company:Bakery Krume console:https://console.x/ voice:true]",
		"none":  "map[admins:[Me Myself Murat Aydin eva] company:Bakery Krume voice:true]",
	} {
		if code, body := h.do("GET", "/v0/me/workplace", token, nil); code != 200 || fmt.Sprint(body) != want {
			t.Errorf("%s: %d %v", token, code, body)
		}
	}
	if code, _ := h.do("GET", "/v0/me/workplace", "guest:lena.steuer", nil); code != 403 {
		t.Errorf("someone from outside: %d", code)
	}
}

// An app says what product it is, for its logo, and that it is down.
func TestMyAppsLogoAndDown(t *testing.T) {
	files, notes := installed("files", "oidc"), installed("notes", "oidc")
	files.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{Chart: "nextcloud"}}
	files.Status.Phase = cellv1.PhaseNeedsAttention
	apimeta.SetStatusCondition(&files.Status.Conditions, metav1.Condition{Type: "Ready", Status: metav1.ConditionFalse, Reason: "Unhealthy"})
	notes.Spec.Source = cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/example/memos"}}
	h := newHarness(t, files, notes)
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"admin-user", "files"}: true, {"admin-user", "notes"}: true}
	_, body := h.do("GET", "/v0/me/apps", "admin", nil)
	if f, n := nth(body, 0), nth(body, 1); field(f, "logo") != "nextcloud" || field(f, "down") != true || field(n, "logo") != "memos" || field(n, "down") != nil {
		t.Errorf("my apps: %v", body)
	}
}
