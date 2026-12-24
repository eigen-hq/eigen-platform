package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A person changes how they sign in without an admin (E-933).
func TestMySignIn(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example"}})
	ident := h.server.Identity.(*fakeIdentity)
	me := ident.users["admin-user"]
	me.Email = "me@example.com"
	ident.users["admin-user"], ident.factors = me, map[string]int{"admin-user": 2}
	code, body := h.do("GET", "/v0/me/sign-in", "admin", nil)
	if phones, _ := field(body, "phones").([]any); code != 200 || len(phones) != 2 || field(body, "changePassword") != "https://console.cell.example/me?change=password" || field(body, "forgotten") != "admin" {
		t.Fatalf("how they sign in: %d %v", code, body)
	}
	ident.setMail(keycloak.Mail{Host: "smtp.example.com", From: "cell@example.com"})
	if _, body := h.do("GET", "/v0/me/sign-in", "admin", nil); field(body, "forgotten") != "mail" {
		t.Errorf("a forgotten password with mail: %v", body)
	}
	if code, _ := h.do("DELETE", "/v0/me/sign-in/phones/nope", "admin", nil); code != 404 {
		t.Errorf("a phone that is not theirs: %d", code)
	}
	if code, body := h.do("DELETE", "/v0/me/sign-in/phones/phone-0", "admin", nil); code != 200 || len(field(body, "phones").([]any)) != 1 {
		t.Errorf("the old phone: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/me/sign-in/phones/phone-0", "admin", nil); code != 409 || field(body, "code") != "only-phone" {
		t.Errorf("the only phone: %d %v", code, body)
	}
}
