package api

import (
	"context"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app that looks after people takes them in, invites them and says when
// they leave, for the admin signed in to it, and nothing beyond (E-1020).
func TestAppTakesPeopleInAndOut(t *testing.T) {
	h := newLeaveHarness(t)
	for name, calls := range map[string][]string{"people": {"createUser", "inviteUser", "setLeave"}, "wiki": {"listMyApps"}} {
		a := &cellv1.App{}
		a.Name, a.Spec.Title, a.Spec.Version = name, name, "1"
		a.Spec.Source.Image = &cellv1.ImageSource{Repository: "example.org/" + name}
		a.Spec.Access = cellv1.Access{Subdomain: name, Port: 80, Auth: cellv1.Auth{Mode: "oidc"}, PlatformAPI: calls}
		if err := h.kube.Create(context.Background(), a); err != nil {
			t.Fatal(err)
		}
		if err := checkPlatformAPI(&a.Spec); err != nil {
			t.Errorf("%s does not install: %v", name, err)
		}
	}
	nele := map[string]any{"username": "nele", "name": "Nele Friedrich", "email": "nele@example.com"}
	h.want("POST", "/v0/users", "app:wiki", nele, 403)
	h.want("POST", "/v0/users", "member-app:people", nele, 403)
	for k, v := range map[string]any{"groups": []string{GroupAdmins}, "machine": true, "password": "a-long-enough-one", "guest": true, "apps": []string{"wiki"}} {
		with := map[string]any{k: v}
		for k, v := range nele {
			with[k] = v
		}
		h.want("POST", "/v0/users", "app:people", with, 403)
	}
	h.want("POST", "/v0/users", "app:people", nele, 201)

	// Only who never came is invited, and nobody with a role in the cell.
	h.change("nele", func(u *keycloak.User) { u.Joined = h.now })
	h.want("POST", "/v0/users/nele/invite", "app:people", nil, 201)
	h.want("POST", "/v0/users/nobody/invite", "app:people", nil, 404)
	h.change("nele", func(u *keycloak.User) { u.Groups = []string{GroupAdmins} })
	if v := h.want("POST", "/v0/users/nele/invite", "app:people", nil, 409); field(v, "code") != "has-a-way-in" {
		t.Errorf("an admin's invitation: %v", v)
	}
	h.change("nele", func(u *keycloak.User) { u.Groups, u.LastLogin = nil, &h.now })
	h.want("POST", "/v0/users/nele/invite", "app:people", nil, 409)
	h.want("POST", "/v0/users/nele/invite", "admin", nil, 201)

	// The day is the app's to say, who reads the mail on is not.
	for _, more := range []map[string]any{{"mailbox": "shared", "reader": "nele"}, {"mailbox": "goes"}, {"reader": "nele"}} {
		h.set("app:people", time.Hour, more, 403)
	}
	h.set("admin", 48*time.Hour, map[string]any{"mailbox": "shared", "reader": "jonas"}, 200)
	if v := h.set("app:people", 72*time.Hour, nil, 200); field(v, "leave", "reader") != "jonas" || field(v, "leave", "at") != "2026-12-25T12:00:00Z" {
		t.Errorf("moved by the app: %v", v)
	}
	if v := h.set("app:people", 72*time.Hour, map[string]any{"mailbox": "stays"}, 200); field(v, "leave", "mailbox") != "shared" {
		t.Errorf("an admin's word about the mail is gone: %v", v)
	}
}
