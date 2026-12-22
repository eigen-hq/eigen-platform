//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A person leaves on a set date (E-627): until then they are here with the
// date on them, it can be moved and taken off, and at the moment the
// platform closes their access itself and hands their mailbox over. The
// cell's second factor stays as it is: what the identity says to the right
// password tells an open account from a closed one.
func TestLeaveOnDate(t *testing.T) {
	const name, reader = "e2e-leave", "e2e-leave-reader"
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	person := func(username string) any {
		for _, u := range admin.do(t, http.MethodGet, "/v0/users", nil, http.StatusOK).([]any) {
			if field(u, "username") == username {
				return u
			}
		}
		return nil
	}
	for _, u := range []string{name, reader} {
		if person(u) != nil {
			t.Fatalf("%s is here already", u)
		}
		admin.do(t, http.MethodPost, "/v0/users", map[string]any{"username": u, "name": "E2E " + u, "email": u + "@example.org", "password": e2ePassword}, http.StatusCreated)
		t.Cleanup(func() {
			if code, body := admin.call(t, http.MethodDelete, "/v0/users/"+u+"?now=true", nil); code >= 300 {
				t.Errorf("remove %s: %d %v", u, code, body)
			}
		})
	}
	disabled := func() bool {
		resp, err := tc.hc.PostForm(keycloak.Issuer("https://"+tc.cfg.Host("auth"))+"/protocol/openid-connect/token", url.Values{
			"grant_type": {"password"}, "client_id": {"cell-api"}, "username": {name}, "password": {e2ePassword}})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(readBody(t, resp), "Account disabled")
	}

	leave := map[string]any{}
	if code, _ := admin.call(t, http.MethodGet, "/v0/mailboxes", nil); code == http.StatusOK {
		for _, u := range []string{name, reader} {
			admin.do(t, http.MethodPost, "/v0/users/"+u+"/mailbox", nil, http.StatusCreated)
			t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/users/"+u+"/mailbox", nil) })
		}
		t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/shared-mailboxes/"+name, nil) })
		leave["mailbox"], leave["reader"] = "shared", reader
	}
	set := func(at time.Time) {
		leave["at"] = at.UTC().Format(time.RFC3339)
		u := admin.do(t, http.MethodPut, "/v0/users/"+name+"/leave", leave, http.StatusOK)
		if field(u, "active") != true || field(u, "leave", "at") != leave["at"] {
			t.Fatalf("after the date is set: %v", u)
		}
	}
	set(time.Now().Add(48 * time.Hour))
	admin.do(t, http.MethodDelete, "/v0/users/"+name+"/leave", nil, http.StatusNoContent)
	if u := person(name); field(u, "leave") != nil {
		t.Fatalf("cancelled, but the list shows %v", u)
	}
	set(time.Now().Add(48 * time.Hour))
	at := time.Now().Add(2 * time.Minute)
	set(at)
	if disabled() {
		t.Fatal("the account is closed before its date")
	}

	waitFor(t, 6*time.Minute, func() error {
		u := person(name)
		return check(field(u, "active") == false && field(u, "deleteAt") != nil && field(u, "leave") == nil, "the person is %v", u)
	})
	t.Logf("closed %s after the date", time.Since(at).Round(time.Second))
	if time.Now().Before(at) {
		t.Error("the access closed before the date")
	}
	if !disabled() {
		t.Error("the identity does not refuse the person")
	}
	done := 0
	for _, a := range field(admin.do(t, http.MethodGet, "/v0/actions?since="+at.Add(-time.Minute).UTC().Format(time.RFC3339), nil, http.StatusOK), "actions").([]any) {
		if field(a, "action") == "leave" && field(a, "targets").([]any)[0] == "user/"+name {
			t.Logf("the record says %v: %v", field(a, "outcome"), field(a, "detail"))
			done++
		}
	}
	if done != 1 {
		t.Errorf("the record holds %d entries of the leave, want one", done)
	}
	if leave["reader"] != nil {
		handed := false
		for _, b := range field(admin.do(t, http.MethodGet, "/v0/mailboxes", nil, http.StatusOK), "shared").([]any) {
			people, _ := field(b, "people").([]any)
			handed = handed || field(b, "name") == name && len(people) == 1 && field(people[0], "username") == reader
		}
		if !handed {
			t.Errorf("%s does not read the mailbox of %s", reader, name)
		}
	}

	if u := admin.do(t, http.MethodPost, "/v0/users/"+name+"/unlock", nil, http.StatusOK); field(u, "active") != true {
		t.Errorf("brought back, but %v", u)
	}
	if disabled() {
		t.Error("brought back, but the identity still refuses the person")
	}
}
