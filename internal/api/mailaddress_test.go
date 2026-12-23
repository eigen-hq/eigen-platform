package api

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// A person takes their private address out and is mailed at their mailbox,
// goes back within the hour, and takes an address elsewhere only with the
// code mailed to it (E-785).
func TestMyMailAddress(t *testing.T) {
	h := newHarness(t)
	f := h.server.Identity.(*fakeIdentity)
	set := func(token, address, code string) (int, any) {
		body := map[string]any{"address": address}
		if code != "" {
			body["code"] = code
		}
		return h.do("PUT", "/v0/me/mail-address", token, body)
	}
	const at = "/v0/me/mail-address"

	// No mail at all: an admin's address goes in as it is.
	if code, body := set("admin", "me@home.test", ""); code != 200 || field(body, "address") != "me@home.test" || field(body, "sendsMail") != false {
		t.Fatalf("without mail: %d %v", code, body)
	}

	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.server.Kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	f.setMail(keycloak.Mail{Host: "mail"})
	var to, body string
	var sendFails error
	h.server.Send = func(_ context.Context, _ cell.Mail, tos []string, _, b string) error {
		to, body = tos[0], b
		return sendFails
	}
	if code, _ := h.do("POST", "/v0/users/admin-user/mailbox", "admin", nil); code != 201 {
		t.Fatalf("mailbox: %d", code)
	}
	if code, body := h.do("GET", at, "admin", nil); code != 200 || field(body, "address") != "me@home.test" || field(body, "mailbox") != "admin-user@example.org" {
		t.Errorf("with a mailbox: %d %v", code, body)
	}

	// Taking the private one out leads to the mailbox, and back.
	if code, body := set("assistant", "", ""); code != 200 || field(body, "address") != "admin-user@example.org" || field(body, "before") != "me@home.test" || !f.users["admin-user"].AtMailbox {
		t.Errorf("private one out: %d %v", code, body)
	}
	if code, body := set("admin", "me@home.test", ""); code != 200 || field(body, "address") != "me@home.test" || to != "" {
		t.Errorf("back: %d %v, mailed %q", code, body, to)
	}
	if code, body := set("admin", "Admin-User@example.org", ""); code != 200 || field(body, "address") != "admin-user@example.org" {
		t.Errorf("mailbox by name: %d %v", code, body)
	}

	// An address elsewhere waits for its code.
	if code, body := set("admin", "new@home.test", ""); code != 202 || field(body, "address") != "admin-user@example.org" || field(body, "waiting", "address") != "new@home.test" || to != "new@home.test" {
		t.Errorf("new: %d %v, mailed %q", code, body, to)
	}
	sent := strings.Join(strings.Fields(regexp.MustCompile(`\d{3} \d{3}`).FindString(body)), "")
	wrong := "000000"
	if sent == wrong {
		wrong = "000001"
	}
	for _, c := range []struct {
		token, address, code string
		want                 int
		is                   string
	}{
		{"admin", "new@home.test", "", 429, "code-just-sent"},
		{"admin", "new@home.test", wrong, 400, "wrong-code"},
		{"admin", "other@home.test", sent, 409, "code-expired"},
		{"admin", "not an address", "", 400, "no-mail-address"},
		{"admin", "someone@example.org", "", 409, "not-your-mailbox"},
		{"agent", "new@home.test", sent, 403, "forbidden"},
	} {
		if code, body := set(c.token, c.address, c.code); code != c.want || field(body, "code") != c.is {
			t.Errorf("%+v: %d %v", c, code, body)
		}
	}
	if code, body := set("admin", "new@home.test", sent[:3]+" "+sent[3:]); code != 200 || field(body, "address") != "new@home.test" || field(body, "waiting") != nil {
		t.Errorf("confirmed: %d %v", code, body)
	}

	// Five wrong codes end one; a mail that does not leave leaves nothing.
	set("admin", "third@home.test", "")
	for range codeTries {
		set("admin", "third@home.test", "nope")
	}
	if code, body := set("admin", "third@home.test", "nope"); code != 409 || field(body, "code") != "code-expired" {
		t.Errorf("after too many tries: %d %v", code, body)
	}
	sendFails = errors.New("no route")
	if code, body := set("admin", "fourth@home.test", ""); code != 502 || field(body, "code") != "code-not-sent" || f.users["admin-user"].NewAddress != nil {
		t.Errorf("not sent: %d %v", code, body)
	}

	// Somebody else's address, and an admin taking out a colleague's.
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "eve", "name": "Eve", "email": "eve@home.test"})
	if code, body := set("admin", "Eve@home.test", ""); code != 409 || field(body, "code") != "address-in-use" {
		t.Errorf("somebody else's: %d %v", code, body)
	}
	h.do("POST", "/v0/users/eve/mailbox", "admin", nil)
	if code, body := h.do("PATCH", "/v0/users/eve", "admin", map[string]any{"email": "", "name": "Eva"}); code != 200 || field(body, "email") != "eve@example.org" || field(body, "name") != "Eva" {
		t.Errorf("a colleague's private one out: %d %v", code, body)
	}
}

// The codes go to any address somebody types: past a few an hour the cell
// mails none, also when each one is for another address.
func TestMailCodesLimited(t *testing.T) {
	h := newHarness(t)
	h.server.RateLimits = true
	h.server.Identity.(*fakeIdentity).setMail(keycloak.Mail{Host: "mail"})
	mails := 0
	h.server.Send = func(context.Context, cell.Mail, []string, string, string) error { mails++; return nil }
	last := 0
	for i := range 30 {
		last, _ = h.do("PUT", "/v0/me/mail-address", "admin", map[string]any{"address": []string{"a@else.test", "b@else.test"}[i%2]})
	}
	if last != 429 || mails > 10 {
		t.Errorf("30 times two addresses in turn: the last %d, %d mails", last, mails)
	}
}
