package api

import (
	"context"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// An admin makes contact@, lets Ann read it and send as it and Bob read
// it; locking, removing and taking away end their access; a person's
// mailbox becomes a shared one (E-573).
func TestSharedMailboxes(t *testing.T) {
	h := newHarness(t)
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	for _, u := range []string{"ann", "bob", "cid", "dora"} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": "Name of " + u})
	}
	for _, u := range []string{"ann", "bob", "dora"} {
		if code, _ := h.do("POST", "/v0/users/"+u+"/mailbox", "admin", nil); code != 201 {
			t.Fatalf("mailbox for %s: %d", u, code)
		}
	}

	for name, want := range map[string]int{"Contact": 400, "postmaster": 409, "ann": 409, "": 400} {
		if code, _ := h.do("POST", "/v0/shared-mailboxes", "admin", map[string]any{"name": name, "description": "Contact"}); code != want {
			t.Errorf("shared mailbox %q: %d, want %d", name, code, want)
		}
	}
	if code, body := h.do("POST", "/v0/shared-mailboxes", "admin", map[string]any{"name": "ann", "description": "x"}); code != 409 || field(body, "code") != "person-has-address" {
		t.Errorf("a person's address: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/shared-mailboxes", "agent", map[string]any{"name": "contact", "description": "Contact"}); code != 403 {
		t.Errorf("an agent makes a shared mailbox: %d", code)
	}
	code, body := h.do("POST", "/v0/shared-mailboxes", "admin", map[string]any{"name": "contact", "description": "Contact"})
	if code != 201 || field(body, "address") != "contact@example.org" {
		t.Fatalf("create: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/shared-mailboxes", "admin", map[string]any{"name": "contact", "description": "Contact"}); code != 409 {
		t.Errorf("twice: %d", code)
	}
	// Its address is nobody's own: its readers would get their links.
	for _, req := range []map[string]any{{"username": "eve", "name": "Eve", "email": "Contact@example.org"}, {"username": "contact", "name": "Contact"}} {
		if code, body := h.do("POST", "/v0/users", "admin", req); code != 409 || field(body, "code") != "shared-address" {
			t.Errorf("a person %v: %d %v", req, code, body)
		}
	}
	if code, body := h.do("PATCH", "/v0/users/cid", "admin", map[string]any{"email": "contact@example.org"}); code != 409 || field(body, "code") != "shared-address" {
		t.Errorf("a person's address becomes the shared one: %d %v", code, body)
	}
	if err := h.server.giveAddresses(context.Background()); err != nil || !slices.Contains(h.server.Identity.(*fakeIdentity).taken, "contact@example.org") {
		t.Errorf("addresses given out: %v", err)
	}

	put := func(who string, sends bool) (int, any) {
		return h.do("PUT", "/v0/shared-mailboxes/contact/people/"+who, "admin", map[string]any{"sends": sends})
	}
	if code, body := put("cid", false); code != 409 || field(body, "code") != "no-mailbox" {
		t.Errorf("a person without a mailbox: %d %v", code, body)
	}
	if code, _ := h.do("PUT", "/v0/shared-mailboxes/contact/people/ann", "agent", map[string]any{"sends": true}); code != 403 {
		t.Errorf("an agent widens rights: %d", code)
	}
	if code, _ := put("ann", true); code != 200 {
		t.Fatal(code)
	}
	code, body = put("bob", false)
	people, _ := field(body, "people").([]any)
	if code != 200 || len(people) != 2 || field(people[0], "username") != "ann" || field(people[0], "sends") != true || field(people[1], "state") != "reads" {
		t.Fatalf("people: %d %v", code, body)
	}
	want := map[string]stalwart.SharedAccess{"contact": {Readers: []string{"ann", "bob"}, Senders: []string{"ann"}}}
	if !accessEqual(mail.access, want) {
		t.Errorf("on the server: %+v", mail.access)
	}
	_, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	if shared, _ := field(body, "shared").([]any); len(shared) != 1 || field(shared[0], "name") != "contact" {
		t.Errorf("list: %v", body)
	}

	// Locked: reads nothing; unlocked: reads again.
	h.do("POST", "/v0/users/bob/lock", "admin", nil)
	if a := mail.access["contact"]; slices.Contains(a.Readers, "bob") {
		t.Errorf("a locked person reads: %+v", a)
	}
	h.do("POST", "/v0/users/bob/unlock", "admin", nil)
	if !accessEqual(mail.access, want) {
		t.Errorf("after unlock: %+v", mail.access)
	}

	// Taken away: only Bob.
	if code, _ := h.do("DELETE", "/v0/shared-mailboxes/contact/people/ann", "admin", nil); code != 200 {
		t.Fatal(code)
	}
	if code, _ := h.do("DELETE", "/v0/shared-mailboxes/contact/people/ann", "admin", nil); code != 404 {
		t.Errorf("twice: %d", code)
	}
	if a := mail.access["contact"]; !slices.Equal(a.Readers, []string{"bob"}) || len(a.Senders) != 0 {
		t.Errorf("after taking away: %+v", a)
	}

	// Removed: the record lets go of them.
	if code, _ := h.do("DELETE", "/v0/users/bob?now=true", "admin", nil); code != 204 {
		t.Fatalf("remove bob: %d", code)
	}
	if len(mail.access["contact"].Readers) != 0 {
		t.Errorf("bob reads after he was removed: %+v", mail.access)
	}
	if err := h.server.syncShared(context.Background()); err != nil {
		t.Fatal(err)
	}
	records, _ := h.server.sharedRecords(context.Background())
	if len(records["contact"]) != 0 || len(mail.access["contact"].Readers) != 0 {
		t.Errorf("after bob left: %v %+v", records, mail.access)
	}

	// Dora's mailbox becomes a shared one, its description kept.
	code, body = h.do("POST", "/v0/users/dora/mailbox/share", "admin", map[string]any{})
	if code != 201 || field(body, "address") != "dora@example.org" || field(body, "description") != "Name of dora" || mail.boxes["dora"] != nil {
		t.Fatalf("share: %d %v", code, body)
	}
	if mail.restart(t, h.server.Kube); mail.recovery {
		t.Error("the mail server starts in recovery after a mailbox became shared")
	}
	if code, body := h.do("GET", "/v0/mail/revoking", "admin", nil); code != 200 || field(body, "revoking") != nil && len(field(body, "revoking").([]any)) != 0 {
		t.Errorf("revoking after a mailbox became shared: %d %v", code, body)
	}
	if code, _ := put("ann", false); code != 200 {
		t.Error(code)
	}
	// Ann's mailbox goes: she stays in the record, and an admin still
	// stops her sending.
	put("ann", true)
	if code, body := h.do("DELETE", "/v0/users/ann/mailbox", "admin", nil); code != 204 {
		t.Fatalf("remove ann's mailbox: %d %v", code, body)
	}
	if code, body := put("ann", false); code != 200 || len(mail.access["contact"].Readers) != 0 {
		t.Errorf("narrow a person without a mailbox: %d %v %+v", code, body, mail.access)
	}
	if code, _ := h.do("DELETE", "/v0/shared-mailboxes/contact", "admin", nil); code != 204 || mail.shared["contact"] != nil {
		t.Errorf("remove: %d", code)
	}
	records, _ = h.server.sharedRecords(context.Background())
	if _, ok := records["contact"]; ok || len(records) != 1 {
		t.Errorf("records after removal: %v", records)
	}
}

// An admin lets the help desk answer contact@ by itself (E-985): only an
// app made for it, with a login, never a copy; taking it away and removing
// the app end it.
func TestSharedMailboxForAnApp(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(ctx, cm); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	app := func(name string, needs cellv1.Needs) *cellv1.App {
		a := &cellv1.App{}
		a.Name, a.Spec.Title, a.Spec.Version, a.Spec.Needs = name, strings.ToUpper(name), "1", needs
		a.Spec.Source.Image = &cellv1.ImageSource{Repository: "example.org/" + name}
		a.Spec.Access = cellv1.Access{Subdomain: name, Port: 80, Auth: cellv1.Auth{Mode: "oidc"}, PlatformAPI: []string{"listMailboxes", "createSharedMailbox", "setSharedMailboxApp", "removeSharedMailboxApp"}}
		if err := h.kube.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	desk := app("desk", cellv1.Needs{Mail: true, SharedMailboxes: true})
	app("wiki", cellv1.Needs{Mail: true})
	if code, _ := h.do("POST", "/v0/shared-mailboxes", "admin", map[string]any{"name": "contact", "description": "Contact"}); code != 201 {
		t.Fatal(code)
	}
	put := func(app string, sends bool) (int, any) {
		return h.do("PUT", "/v0/shared-mailboxes/contact/apps/"+app, "admin", map[string]any{"sends": sends})
	}
	if code, body := put("wiki", true); code != 409 || field(body, "code") != "app-reads-no-mail" {
		t.Errorf("an app that reads no mail: %d %v", code, body)
	}
	if code, _ := put("nobody", true); code != 404 {
		t.Errorf("an app that is not there: %d", code)
	}
	// Let in before it has its login: it waits, then reads by itself.
	code, body := put("desk", true)
	if code != 200 || field(nth(field(body, "apps"), 0), "state") != "noLogin" || len(mail.access["contact"].Readers) != 0 {
		t.Fatalf("before its login: %d %v %+v", code, body, mail.access)
	}
	desk.Status.Mail = &cellv1.MailStatus{Address: "desk@example.org", Sends: true}
	if err := h.kube.Update(ctx, desk); err != nil {
		t.Fatal(err)
	}
	if err := h.server.syncShared(ctx); err != nil {
		t.Fatal(err)
	}
	if want := map[string]stalwart.SharedAccess{"contact": {Readers: []string{"desk"}, Senders: []string{"desk"}}}; !accessEqual(mail.access, want) {
		t.Errorf("on the server: %+v", mail.access)
	}
	_, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	if apps, _ := field(body, "mailApps").([]any); len(apps) != 1 || field(apps[0], "title") != "DESK" {
		t.Errorf("apps to let in: %v", field(body, "mailApps"))
	}
	if a := nth(field(nth(field(body, "shared"), 0), "apps"), 0); field(a, "state") != "reads" || field(a, "sends") != true {
		t.Errorf("listed: %v", a)
	}
	if code, _ := put("desk", false); code != 200 || len(mail.access["contact"].Senders) != 0 || len(mail.access["contact"].Readers) != 1 {
		t.Errorf("reads only: %d %+v", code, mail.access)
	}
	// From its own setup, for the admin who is signed in to it: itself, no other app.
	if code, body := h.do("GET", "/v0/mailboxes", "app:desk", nil); code != 200 {
		t.Errorf("what mailboxes there are, for the app: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/shared-mailboxes/contact/apps/desk", "app:desk", map[string]any{"sends": true}); code != 200 || len(mail.access["contact"].Senders) != 1 {
		t.Errorf("lets itself in: %d %v", code, body)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		if code, body := h.do(method, "/v0/shared-mailboxes/contact/apps/desk", "app:wiki", map[string]any{}); code != 403 || field(body, "error") != "This app only decides about itself" {
			t.Errorf("%s for another app: %d %v", method, code, body)
		}
	}
	if code, _ := h.do("DELETE", "/v0/shared-mailboxes/contact/apps/desk", "admin", nil); code != 200 || len(mail.access["contact"].Readers) != 0 {
		t.Errorf("taken away: %d %+v", code, mail.access)
	}
	if code, _ := h.do("DELETE", "/v0/shared-mailboxes/contact/apps/desk", "admin", nil); code != 404 {
		t.Errorf("twice: %d", code)
	}
	put("desk", true)
	if err := h.kube.Delete(ctx, desk); err != nil {
		t.Fatal(err)
	}
	if err := h.server.syncShared(ctx); err != nil {
		t.Fatal(err)
	}
	if records, _ := h.server.sharedRecords(ctx); len(records["contact"]) != 0 {
		t.Errorf("after the app went: %v", records)
	}
}

func accessEqual(a, b map[string]stalwart.SharedAccess) bool {
	if len(a) != len(b) {
		return false
	}
	for k, x := range a {
		if !slices.Equal(x.Readers, b[k].Readers) || !slices.Equal(x.Senders, b[k].Senders) {
			return false
		}
	}
	return true
}
