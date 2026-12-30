package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

type fakeMailboxes struct {
	boxes     map[string]*stalwart.Mailbox
	adminMail map[string][]string
	// removeErr: the server does not answer Remove.
	removeErr error
	n         int
	revokeErr error
	// failFor: RevokePasswords fails for this name only.
	failFor string
	// hang: RevokePasswords waits until its time is up.
	hang bool
	// recovery: the server started in recovery mode and takes no mail app.
	recovery bool
	// entered and gate, if set, hold AddPassword before it makes the
	// password.
	entered, gate chan struct{}
	// domain is the mail domain SetDomain gave; setups counts Setup.
	domain  string
	setups  int
	relay   *stalwart.Relay
	scanner string
	// later is which mail the server puts off; deaf: it takes the setting
	// and goes on taking mail.
	later stalwart.Later
	deaf  bool
	// shared are the shared mailboxes, access who uses them (SetShared).
	shared map[string]*stalwart.Shared
	access map[string]stalwart.SharedAccess
	// shareErr is how the next ShareMailbox breaks off; with ErrSharing the
	// address has moved by then.
	shareErr error
	// aliases are the further names of each mailbox (AddAliases).
	aliases map[string][]string
}

func (f *fakeMailboxes) AddAliases(_ context.Context, name string, aliases []string) error {
	if f.aliases == nil {
		f.aliases = map[string][]string{}
	}
	f.aliases[name] = append(f.aliases[name], aliases...)
	return nil
}

func (f *fakeMailboxes) Nobodys(_ context.Context, names []string) ([]string, error) {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		return f.boxes[n] != nil || f.shared[n] != nil || slices.ContainsFunc(slices.Collect(maps.Values(f.aliases)), func(as []string) bool { return slices.Contains(as, n) })
	}), nil
}

func (f *fakeMailboxes) ListShared(context.Context) ([]stalwart.Shared, error) {
	out := []stalwart.Shared{}
	for _, name := range slices.Sorted(maps.Keys(f.shared)) {
		m := *f.shared[name]
		m.Readers = slices.Clone(f.access[name].Readers)
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeMailboxes) CreateShared(_ context.Context, name, description string) (stalwart.Shared, error) {
	if _, ok := f.boxes[name]; ok {
		return stalwart.Shared{}, stalwart.ErrExists
	}
	if _, ok := f.shared[name]; ok {
		return stalwart.Shared{}, stalwart.ErrExists
	}
	if f.shared == nil {
		f.shared = map[string]*stalwart.Shared{}
	}
	f.shared[name] = &stalwart.Shared{Name: name, Address: name + "@example.org", Description: description, Created: time.Now()}
	return *f.shared[name], nil
}

func (f *fakeMailboxes) RemoveShared(_ context.Context, name string) error {
	if _, ok := f.shared[name]; !ok {
		return stalwart.ErrNotFound
	}
	delete(f.shared, name)
	delete(f.access, name)
	return nil
}

func (f *fakeMailboxes) ShareMailbox(ctx context.Context, name, description string) (stalwart.Shared, error) {
	fails := f.shareErr
	f.shareErr = nil
	m, ok := f.boxes[name]
	switch s := f.shared[name]; {
	case !ok && s != nil:
		return *s, nil
	case !ok:
		return stalwart.Shared{}, stalwart.ErrNotFound
	case fails != nil && !errors.Is(fails, stalwart.ErrSharing):
		return stalwart.Shared{}, fails
	}
	delete(f.boxes, name)
	if f.shared[name] == nil {
		if _, err := f.CreateShared(ctx, name, description); err != nil {
			return stalwart.Shared{}, err
		}
		f.shared[name].Used = m.Used
	}
	if fails != nil {
		m.Sharing = true
		f.boxes[name] = m
		return stalwart.Shared{}, fails
	}
	return *f.shared[name], nil
}

func (f *fakeMailboxes) SetShared(_ context.Context, access map[string]stalwart.SharedAccess) error {
	f.access = maps.Clone(access)
	return nil
}

func (f *fakeMailboxes) SetDomain(d string)         { f.domain = d }
func (f *fakeMailboxes) SetRelay(r *stalwart.Relay) { f.relay = r }
func (f *fakeMailboxes) SetScanner(addr string)     { f.scanner = addr }
func (f *fakeMailboxes) SetLater(l stalwart.Later)  { f.later = l }
func (f *fakeMailboxes) PutsOff(context.Context) (bool, error) {
	return f.later == stalwart.LaterAll && !f.deaf, nil
}
func (f *fakeMailboxes) AppsPortOpen(context.Context) bool { return true }
func (f *fakeMailboxes) Setup(context.Context) error       { f.setups++; return nil }

func (f *fakeMailboxes) List(context.Context) ([]stalwart.Mailbox, error) {
	out := []stalwart.Mailbox{}
	for _, m := range f.boxes {
		out = append(out, *m)
	}
	return out, nil
}

func (f *fakeMailboxes) Create(_ context.Context, name, description string) (stalwart.Mailbox, error) {
	if _, ok := f.boxes[name]; ok {
		return stalwart.Mailbox{}, stalwart.ErrExists
	}
	f.boxes[name] = &stalwart.Mailbox{Name: name, Address: name + "@example.org", Description: description, Created: time.Now(), Passwords: []stalwart.Password{}}
	return *f.boxes[name], nil
}

func (f *fakeMailboxes) Remove(_ context.Context, name string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	if _, ok := f.boxes[name]; !ok {
		return stalwart.ErrNotFound
	}
	delete(f.boxes, name)
	return nil
}

func (f *fakeMailboxes) AddPassword(_ context.Context, name, description string) (stalwart.Password, string, error) {
	if f.entered != nil {
		f.entered <- struct{}{}
		<-f.gate
	}
	m, ok := f.boxes[name]
	if !ok {
		return stalwart.Password{}, "", stalwart.ErrNotFound
	}
	if len(m.Passwords) == 5 {
		return stalwart.Password{}, "", fmt.Errorf("mail server: AppPassword: %w: overQuota", stalwart.ErrFull)
	}
	f.n++
	p := stalwart.Password{ID: fmt.Sprint(f.n), Description: description, Created: time.Now()}
	m.Passwords = append(m.Passwords, p)
	return p, "secret", nil
}

func (f *fakeMailboxes) RemovePassword(_ context.Context, name, id string) error {
	m, ok := f.boxes[name]
	if !ok {
		return stalwart.ErrNotFound
	}
	for i, p := range m.Passwords {
		if p.ID == id {
			m.Passwords = append(m.Passwords[:i], m.Passwords[i+1:]...)
			return nil
		}
	}
	return stalwart.ErrNotFound
}

func (f *fakeMailboxes) AdminMail(_ context.Context, list string) ([]string, error) {
	return append([]string{}, f.adminMail[list]...), nil
}

func (f *fakeMailboxes) SetAdminMail(_ context.Context, list string, to []string) error {
	if f.adminMail == nil {
		f.adminMail = map[string][]string{}
	}
	f.adminMail[list] = to
	return nil
}

func (f *fakeMailboxes) RevokePasswords(ctx context.Context, names ...string) map[string]error {
	failed := map[string]error{}
	if f.hang {
		<-ctx.Done()
	}
	for _, name := range names {
		switch {
		case ctx.Err() != nil:
			failed[name] = ctx.Err()
		case f.revokeErr != nil:
			failed[name] = f.revokeErr
		case name == f.failFor:
			failed[name] = errors.New("the mail server failed for " + name)
		default:
			if m, ok := f.boxes[name]; ok {
				m.Passwords = []stalwart.Password{}
			}
		}
	}
	return failed
}

// restart starts the server on its kept data the way internal/program/mailgate does: in
// recovery mode unless Secret cell.MailRevoke is gone or holds nobody.
func (f *fakeMailboxes) restart(t *testing.T, kube client.Client) {
	t.Helper()
	var sec corev1.Secret
	err := kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailRevoke}, &sec)
	// As internal/program/mailgate: an error is logged and closes.
	closed, err := cell.MailClosed(&sec, err)
	if err != nil {
		t.Log(err)
	}
	f.recovery = closed
}

// login is a mail app signing in with a mailbox's password.
func (f *fakeMailboxes) login(name, id string) bool {
	m, ok := f.boxes[name]
	return ok && !f.recovery && slices.ContainsFunc(m.Passwords, func(p stalwart.Password) bool { return p.ID == id })
}

// A person gets a mailbox and passwords for their mail clients; locking or
// removing them ends the passwords and keeps the mail.
func TestMailboxes(t *testing.T) {
	h := newHarness(t)
	if code, _ := h.do("GET", "/v0/mailboxes", "admin", nil); code != 409 {
		t.Errorf("no own mail server: %d", code)
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail

	if code, _ := h.do("POST", "/v0/users/alice/mailbox", "admin", nil); code != 404 {
		t.Errorf("mailbox without a person: %d", code)
	}
	for _, u := range []string{"alice", "postmaster", "administrator", "a..b"} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": "Name of " + u})
	}
	f := h.server.Identity.(*fakeIdentity)
	f.mu.Lock()
	f.users["chief"] = keycloak.User{Username: "chief", Active: true, Superuser: true}
	f.users["agent"] = keycloak.User{Username: "agent", Active: true, Machine: true}
	f.mu.Unlock()
	for _, u := range []string{"chief", "agent"} {
		if code, _ := h.do("POST", "/v0/users/"+u+"/mailbox", "admin", nil); code != 403 {
			t.Errorf("mailbox for %s: %d", u, code)
		}
	}
	for _, u := range []string{"postmaster", "administrator"} {
		if code, _ := h.do("POST", "/v0/users/"+u+"/mailbox", "admin", nil); code != 409 {
			t.Errorf("reserved name %s: %d", u, code)
		}
	}
	if code, _ := h.do("POST", "/v0/users/a..b/mailbox", "admin", nil); code != 400 {
		t.Errorf("no plain address: %d", code)
	}
	if code, body := h.do("POST", "/v0/users/alice/mailbox", "admin", nil); code != 201 || field(body, "address") != "alice@example.org" || field(body, "description") != "Name of alice" {
		t.Fatalf("create: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/users/alice/mailbox", "admin", nil); code != 409 {
		t.Errorf("twice: %d", code)
	}
	if code, _ := h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{}); code != 400 {
		t.Errorf("password without description: %d", code)
	}
	code, body := h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Phone"})
	if code != 201 || field(body, "secret") != "secret" {
		t.Fatalf("password: %d %v", code, body)
	}
	h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Laptop"})
	if code, _ := h.do("DELETE", "/v0/users/alice/mailbox/passwords/1", "admin", nil); code != 204 || len(mail.boxes["alice"].Passwords) != 1 {
		t.Errorf("remove password: %d %v", code, mail.boxes["alice"].Passwords)
	}
	if code, _ := h.do("DELETE", "/v0/users/alice/mailbox/passwords/1", "admin", nil); code != 404 {
		t.Errorf("remove password twice: %d", code)
	}
	// The mail server allows only so many: the answer says how many there are
	// and what makes room.
	for range 4 {
		h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Tablet"})
	}
	code, body = h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Watch"})
	if code != 409 || field(body, "code") != "too-many-mail-passwords" || !strings.Contains(fmt.Sprint(field(body, "detail")), "holds 5") || !strings.Contains(fmt.Sprint(field(body, "next")), "operation:removeMailPassword") {
		t.Errorf("one password too many: %d %v", code, body)
	}

	if code, body := h.do("POST", "/v0/users/alice/lock", "admin", nil); code != 200 || len(mail.boxes["alice"].Passwords) != 0 || field(body, "mailRevoking") != nil {
		t.Errorf("lock: %d %v %v", code, body, mail.boxes["alice"].Passwords)
	}
	if code, _ := h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Phone"}); code != 409 {
		t.Errorf("password while locked: %d", code)
	}
	code, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	boxes, _ := field(body, "mailboxes").([]any)
	if code != 200 || field(body, "host") != "mail.example.org" || len(boxes) != 1 || field(boxes[0], "person") != "locked" {
		t.Fatalf("list: %d %v", code, body)
	}

	// A server that runs but does not answer still takes the passwords.
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "mail-1", Labels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	if err := h.kube.Create(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	mail.revokeErr = errors.New("mail server down")
	if code, _ := h.do("DELETE", "/v0/users/alice?now=true", "admin", nil); code != 502 {
		t.Errorf("remove with the mail server running and not answering: %d", code)
	}
	if code, _ := h.do("GET", "/v0/mailboxes", "admin", nil); code != 200 {
		t.Fatal(code)
	}
	mail.revokeErr = nil
	if code, _ := h.do("DELETE", "/v0/users/alice?now=true", "admin", nil); code != 204 {
		t.Errorf("remove: %d", code)
	}
	_, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	if boxes, _ := field(body, "mailboxes").([]any); len(boxes) != 1 || field(boxes[0], "person") != "removed" {
		t.Errorf("mail after the person: %v", body)
	}

	// Nor does another account renamed to alice.
	f.mu.Lock()
	f.users["alice"] = keycloak.User{Username: "alice", Name: "Carol", Active: true, Joined: time.Now().Add(-time.Hour)}
	f.mu.Unlock()
	_, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	if boxes, _ := field(body, "mailboxes").([]any); len(boxes) != 1 || field(boxes[0], "person") != "removed" {
		t.Errorf("earlier mail with a renamed account: %v", body)
	}
	if code, _ := h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Phone"}); code != 409 {
		t.Errorf("password for earlier mail after a rename: %d", code)
	}
	f.mu.Lock()
	delete(f.users, "alice")
	f.mu.Unlock()

	// A new alice does not get the earlier one's mail.
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "New alice"})
	_, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	if boxes, _ := field(body, "mailboxes").([]any); len(boxes) != 1 || field(boxes[0], "person") != "removed" {
		t.Errorf("earlier mail with a new person: %v", body)
	}
	if code, _ := h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Phone"}); code != 409 || len(mail.boxes["alice"].Passwords) != 0 {
		t.Errorf("password for earlier mail: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/users/alice/mailbox", "admin", nil); code != 204 || len(mail.boxes) != 0 {
		t.Errorf("remove mailbox: %d", code)
	}
	h.do("POST", "/v0/users/alice/mailbox", "admin", nil)
	if code, _ := h.do("POST", "/v0/users/alice/mailbox/passwords", "admin", map[string]any{"description": "Phone"}); code != 201 {
		t.Errorf("password for the new mailbox: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/users/nobody/mailbox", "admin", nil); code != 404 {
		t.Errorf("remove no mailbox: %d", code)
	}

	// An invite goes into no mailbox on the cell, their own neither: it
	// opens with the sign-in the invite is for (E-785).
	f.setMail(keycloak.Mail{Host: "mail"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob", "email": "Alice@Example.org"})
	for address, mailed := range map[string]bool{"Alice@Example.org": false, "Bob@example.ORG": false, "bob@example.com": true} {
		h.do("PATCH", "/v0/users/bob", "admin", map[string]any{"email": address})
		if code, body := h.do("POST", "/v0/users/bob/invite", "admin", nil); code != 201 || field(body, "mailed") != mailed {
			t.Errorf("invite to %s: %d %v", address, code, body)
		}
	}

	// A mailbox whose record fails is taken back.
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "dan", "name": "Dan"})
	if err := h.kube.Delete(context.Background(), mailboxOwners()); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("POST", "/v0/users/dan/mailbox", "admin", nil); code == 201 || mail.boxes["dan"] != nil {
		t.Errorf("mailbox without its record: %d", code)
	}
}

// On a cell whose mail server was taken away (no_mail_server: deployment
// and cell-mail-dns gone, the mail data kept), removing, locking and
// resetting people works, and no password of theirs signs in when the
// server comes back on the kept data until it is revoked (E-215).
func TestMailRevokedAcrossRestart(t *testing.T) {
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
	people := []string{"bob", "carol", "dave", "erin"}
	ids := map[string]string{}
	for _, u := range people {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": u})
		h.do("POST", "/v0/users/"+u+"/mailbox", "admin", nil)
		if code, body := h.do("POST", "/v0/users/"+u+"/mailbox/passwords", "admin", map[string]any{"description": "Phone"}); code != 201 {
			t.Fatalf("password for %s: %d %v", u, code, body)
		} else {
			ids[u] = field(body, "id").(string)
		}
	}

	if err := h.kube.Delete(ctx, cm); err != nil {
		t.Fatal(err)
	}
	mail.revokeErr = errors.New("dial tcp: connection refused")
	// Each answer says the mail passwords are not revoked yet.
	if code, body := h.do("DELETE", "/v0/users/bob", "admin", nil); code != 200 || field(body, "mailRevoking") != true {
		t.Errorf("remove with the mail server gone: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/users/carol/lock", "admin", nil); code != 200 || field(body, "mailRevoking") != true {
		t.Errorf("lock with the mail server gone: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/users/dave/authenticators", "admin", nil); code != 200 || field(body, "mailRevoking") != true {
		t.Errorf("second-factor reset with the mail server gone: %d %v", code, body)
	}
	revoking := func() []any {
		t.Helper()
		code, body := h.do("GET", "/v0/mail/revoking", "admin", nil)
		if code != 200 {
			t.Fatalf("revoking: %d %v", code, body)
		}
		r, _ := field(body, "revoking").([]any)
		return r
	}
	if r := revoking(); fmt.Sprint(r) != "[bob carol dave]" {
		t.Errorf("revoking: %v", r)
	}
	signsIn := func(when string) {
		t.Helper()
		for _, u := range people[:3] {
			if mail.login(u, ids[u]) {
				t.Errorf("%s: the kept password of %s signs in", when, u)
			}
		}
	}

	// The server comes back on its kept data.
	mail.restart(t, h.server.Kube)
	signsIn("after the restart")
	if err := h.server.DrainMail(ctx); err == nil {
		t.Error("a drain the server does not answer succeeds")
	}
	mail.restart(t, h.server.Kube)
	signsIn("after a failed drain and a restart")
	if r := revoking(); len(r) != 3 {
		t.Errorf("revoking after a failed drain: %v", r)
	}
	// With the server back, a new password for a held person would only
	// vanish in the next pass: it is refused instead.
	back := &corev1.ConfigMap{}
	back.Namespace, back.Name, back.Data = cm.Namespace, cm.Name, cm.Data
	if err := h.kube.Create(ctx, back); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/users/dave/mailbox/passwords", "admin", map[string]any{"description": "Laptop"}); code != 409 || len(mail.boxes["dave"].Passwords) != 1 {
		t.Errorf("new password while held: %d %v, %d passwords", code, body, len(mail.boxes["dave"].Passwords))
	}

	mail.revokeErr = nil
	if err := h.server.DrainMail(ctx); err != nil {
		t.Fatal(err)
	}
	for _, u := range people[:3] {
		if n := len(mail.boxes[u].Passwords); n != 0 {
			t.Errorf("%s keeps %d mail passwords", u, n)
		}
	}
	if r := revoking(); len(r) != 0 {
		t.Errorf("revoking after the drain: %v", r)
	}
	mail.restart(t, h.server.Kube)
	signsIn("after the drain")
	if !mail.login("erin", ids["erin"]) {
		t.Error("after the drain the mail server takes no mail app")
	}
}

// A lock, reset or removal the identity refuses holds no mail passwords: a
// mailbox owner made a superuser in the identity keeps theirs (E-215).
func TestMailNotHeldWhenRefused(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"dave": {Name: "dave", Passwords: []stalwart.Password{{ID: "dave"}}}}}
	h.server.Mailboxes = mail
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "dave", "name": "Dave"})
	ids := h.server.Identity.(*fakeIdentity)
	ids.mu.Lock()
	u := ids.users["dave"]
	u.Superuser = true
	ids.users["dave"] = u
	ids.mu.Unlock()
	for _, call := range [][2]string{{"POST", "/v0/users/dave/lock"}, {"DELETE", "/v0/users/dave/authenticators"}, {"DELETE", "/v0/users/dave"}, {"DELETE", "/v0/users/dave?now=true"}} {
		if code, body := h.do(call[0], call[1], "admin", nil); code != 403 {
			t.Errorf("%s %s of a superuser: %d %v", call[0], call[1], code, body)
		}
	}
	if _, names, err := h.server.heldMail(ctx); err != nil || len(names) != 0 {
		t.Errorf("held after refused changes: %v %v", names, err)
	}
	if err := h.server.DrainMail(ctx); err != nil {
		t.Fatal(err)
	}
	if mail.restart(t, h.server.Kube); !mail.login("dave", "dave") {
		t.Error("refused changes revoked the mail password")
	}
}

// A lock, reset or removal whose request ends while it waits for a pass
// changes nothing and holds nothing (E-215).
func TestMailWaitEnded(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"dave": {Name: "dave", Passwords: []stalwart.Password{{ID: "dave"}}}}}
	h.server.Mailboxes = mail
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "dave", "name": "Dave"})
	for what, handle := range map[string]func(http.ResponseWriter, *http.Request, *Caller) error{
		"lock": h.server.lockUser, "second-factor reset": h.server.resetSecondFactor, "removal": h.server.removeUser,
	} {
		rctx, cancel := context.WithCancel(ctx)
		r := httptest.NewRequestWithContext(rctx, http.MethodPost, "/", nil)
		r.SetPathValue("name", "dave")
		unlock, _ := h.server.lock(ctx, lockMail)
		done := make(chan error)
		go func() { done <- handle(httptest.NewRecorder(), r, &Caller{Username: "admin-user"}) }()
		// The request ends while the mail lock is taken, so the handler gets
		// the lock only after it ended.
		cancel()
		unlock()
		if err := <-done; err == nil {
			t.Errorf("%s: a request that ended while it waited succeeds", what)
		}
	}
	if u, ok := h.server.Identity.(*fakeIdentity).users["dave"]; !ok || !u.Active {
		t.Errorf("dave after requests that ended: %+v %v", u, ok)
	}
	if _, names, err := h.server.heldMail(ctx); err != nil || len(names) != 0 {
		t.Errorf("held after requests that ended: %v %v", names, err)
	}
	if mail.restart(t, h.server.Kube); !mail.login("dave", "dave") {
		t.Error("requests that ended revoked the mail password")
	}
}

// A name with white space is one name: holding it and draining it revokes
// no other mailbox's passwords.
func TestMailRevokeWhitespaceName(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	for _, u := range []string{"eve", "carol"} {
		mail.boxes[u] = &stalwart.Mailbox{Name: u, Passwords: []stalwart.Password{{ID: u}}}
	}
	// The API holds only people the identity knows; the list keeps any name
	// as one.
	if err := h.server.holdMail(ctx, "eve carol"); err != nil {
		t.Fatal(err)
	}
	// Who waits shows even when the identity provider cannot tell the mail
	// settings.
	h.server.Identity = noMailSettings{h.server.Identity}
	if code, body := h.do("GET", "/v0/mail", "admin", nil); code == 200 {
		t.Errorf("mail settings with no identity provider: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/mail/revoking", "admin", nil); code != 200 || !slices.Equal(field(body, "revoking").([]any), []any{"eve carol"}) {
		t.Errorf("revoking: %d %v", code, body)
	}
	if err := h.server.DrainMail(ctx); err != nil {
		t.Fatal(err)
	}
	mail.restart(t, h.server.Kube)
	for _, u := range []string{"eve", "carol"} {
		if !mail.login(u, u) {
			t.Errorf("draining eve carol revoked the password of %s", u)
		}
	}
}

// cancelAfter is an identity that applies a lock or second-factor reset and
// then loses its client.
type cancelAfter struct {
	Identity
	cancel context.CancelFunc
}

func (c cancelAfter) LockUser(ctx context.Context, name string) (keycloak.User, error) {
	defer c.cancel()
	return c.Identity.LockUser(ctx, name)
}

func (c cancelAfter) ResetSecondFactor(ctx context.Context, name string) (int, error) {
	defer c.cancel()
	return c.Identity.ResetSecondFactor(ctx, name)
}

// crashAfter is an identity that applies a lock, and then the API ends.
type crashAfter struct{ Identity }

var errCrash = errors.New("the API ended")

func (c crashAfter) LockUser(ctx context.Context, name string) (keycloak.User, error) {
	if _, err := c.Identity.LockUser(ctx, name); err != nil {
		return keycloak.User{}, err
	}
	panic(errCrash)
}

// A pass lets go of each name it revoked and keeps the one that failed; a
// failing name does not stop the ones after it.
func TestMailDrainPartly(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}, failFor: "bob"}
	h.server.Mailboxes = mail
	for _, u := range []string{"bob", "carol"} {
		mail.boxes[u] = &stalwart.Mailbox{Name: u, Passwords: []stalwart.Password{{ID: u}}}
		if err := h.server.holdMail(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.server.DrainMail(ctx); err == nil {
		t.Error("a pass with a failing name succeeds")
	}
	if _, names, err := h.server.heldMail(ctx); err != nil || !slices.Equal(names, []string{"bob"}) {
		t.Errorf("held after the pass: %v %v", names, err)
	}
	if n := len(mail.boxes["carol"].Passwords); n != 0 {
		t.Errorf("carol keeps %d mail passwords", n)
	}
	mail.failFor = ""
	if err := h.server.DrainMail(ctx); err != nil {
		t.Fatal(err)
	}
	mail.restart(t, h.server.Kube)
	if mail.recovery || mail.login("bob", "bob") {
		t.Error("the password of bob survives the pass, or the server stays closed")
	}
}

// A list of names the API cannot read stays as it is and keeps the server
// closed; asked who waits, the API says it cannot tell, and the mail
// settings still read and save.
func TestMailQueueMalformed(t *testing.T) {
	for _, raw := range []string{`[null]`, `["bob",null]`, `null`} {
		h := newHarness(t)
		ctx := context.Background()
		mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"bob": {Name: "bob", Passwords: []stalwart.Password{{ID: "bob"}}}}}
		h.server.Mailboxes = mail
		sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailRevoke}, Data: map[string][]byte{cell.MailRevokeNames: []byte(raw)}}
		if err := h.kube.Create(ctx, sec); err != nil {
			t.Fatal(err)
		}
		if err := h.server.DrainMail(ctx); err == nil {
			t.Errorf("%s: the pass succeeds", raw)
		}
		var kept corev1.Secret
		if err := h.kube.Get(ctx, client.ObjectKeyFromObject(sec), &kept); err != nil || string(kept.Data[cell.MailRevokeNames]) != raw {
			t.Errorf("%s: the list after the pass: %v %q", raw, err, kept.Data)
		}
		mail.restart(t, h.server.Kube)
		if !mail.recovery {
			t.Errorf("%s: the server opens", raw)
		}
		if code, body := h.do("GET", "/v0/mail/revoking", "admin", nil); code != 502 {
			t.Errorf("%s: who waits: %d %v", raw, code, body)
		}
		if code, body := h.do("GET", "/v0/mail", "admin", nil); code != 200 {
			t.Errorf("%s: read the settings: %d %v", raw, code, body)
		}
		h.server.CheckMail = func(context.Context, keycloak.Mail) error { return nil }
		relay := map[string]any{"host": "smtp.example.org", "username": "cell", "password": "pw", "from": "cell@example.org"}
		if code, body := h.do("PUT", "/v0/mail", "admin", relay); code != 200 || field(body, "host") != "smtp.example.org" {
			t.Errorf("%s: save the settings: %d %v", raw, code, body)
		}
	}
}

// A list of names the API cannot read, or whose read does not answer:
// asked who waits, the API says in time that it cannot tell, and the mail
// settings still read and save.
func TestMailQueueUnreadable(t *testing.T) {
	defer func(d, h time.Duration) { drainFor, heldFor = d, h }(drainFor, heldFor)
	drainFor, heldFor = 100*time.Millisecond, 100*time.Millisecond
	for _, stall := range []bool{false, true} {
		queueUnreadable(t, stall)
	}
}

func queueUnreadable(t *testing.T, stall bool) {
	h := newHarnessWith(t, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if key.Name == cell.MailRevoke && stall {
				<-ctx.Done()
				return ctx.Err()
			}
			if key.Name == cell.MailRevoke {
				return errors.New("the API server refused")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	if err := h.server.DrainMail(context.Background()); err == nil {
		t.Errorf("the pass succeeds (stall %v)", stall)
	}
	if code, body := h.do("GET", "/v0/mail/revoking", "admin", nil); code != 502 {
		t.Errorf("who waits (stall %v): %d %v", stall, code, body)
	}
	if code, body := h.do("GET", "/v0/mail", "admin", nil); code != 200 {
		t.Errorf("read the settings (stall %v): %d %v", stall, code, body)
	}
	h.server.CheckMail = func(context.Context, keycloak.Mail) error { return nil }
	relay := map[string]any{"host": "smtp.example.org", "username": "cell", "password": "pw", "from": "cell@example.org"}
	if code, body := h.do("PUT", "/v0/mail", "admin", relay); code != 200 || field(body, "host") != "smtp.example.org" {
		t.Errorf("save the settings (stall %v): %d %v", stall, code, body)
	}
}

// A pass ends in its time when the mail server or the API server stalls,
// so the mail lock is free again, and what it could not confirm stays held.
func TestMailDrainBounded(t *testing.T) {
	var stall, stallWrite atomic.Bool
	h := newHarnessWith(t, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if stall.Load() {
				<-ctx.Done()
				return ctx.Err()
			}
			return c.Get(ctx, key, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if stallWrite.Load() {
				<-ctx.Done()
				return ctx.Err()
			}
			return c.Update(ctx, obj, opts...)
		},
	})
	ctx := context.Background()
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	for _, u := range []string{"bob", "carol"} {
		mail.boxes[u] = &stalwart.Mailbox{Name: u, Passwords: []stalwart.Password{{ID: u}}}
		if err := h.server.holdMail(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	defer func(d time.Duration) { drainFor = d }(drainFor)
	drainFor = 100 * time.Millisecond
	drain := func(what string, stop func()) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- h.server.DrainMail(ctx) }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: the pass succeeds", what)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the pass does not end", what)
		}
		stop()
		if _, names, err := h.server.heldMail(ctx); err != nil || !slices.Equal(names, []string{"bob", "carol"}) {
			t.Errorf("%s: held %v %v", what, names, err)
		}
	}
	mail.hang = true
	drain("a mail server that does not answer", func() { mail.hang = false })
	stall.Store(true)
	drain("an API server that does not answer", func() { stall.Store(false) })
	stallWrite.Store(true)
	drain("a write that does not answer", func() { stallWrite.Store(false) })
}

// A name the platform cannot hold changes nothing about the person.
func TestMailHoldFails(t *testing.T) {
	defer func(d time.Duration) { detachFor = d }(detachFor)
	detachFor = 100 * time.Millisecond
	// A hold that fails, then one whose write does not answer: neither may
	// hold the mail lock past its time.
	for _, stall := range []bool{false, true} {
		h := newHarnessWith(t, interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if obj.GetName() != cell.MailRevoke {
					return c.Create(ctx, obj, opts...)
				}
				if stall {
					<-ctx.Done()
					return ctx.Err()
				}
				return errors.New("the API server does not answer")
			},
		})
		h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
		h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "bob"})
		h.server.Identity = noChange{Identity: h.server.Identity, t: t}
		for _, op := range [][2]string{{"POST", "/v0/users/bob/lock"}, {"DELETE", "/v0/users/bob/authenticators"}, {"DELETE", "/v0/users/bob"}, {"DELETE", "/v0/users/bob?now=true"}} {
			if code, body := h.do(op[0], op[1], "admin", nil); code != 502 {
				t.Errorf("%s %s with no hold (stall %v): %d %v", op[0], op[1], stall, code, body)
			}
		}
	}
}

// A hold whose write arrives but whose answer is lost: the person is not
// changed, the answer says the mail passwords may still be revoked, and
// the name is held.
func TestMailHoldUnconfirmed(t *testing.T) {
	h := newHarnessWith(t, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if err := c.Create(ctx, obj, opts...); err != nil || obj.GetName() != cell.MailRevoke {
				return err
			}
			return context.DeadlineExceeded
		},
	})
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "bob"})
	h.server.Identity = noChange{Identity: h.server.Identity, t: t}
	code, body := h.do("POST", "/v0/users/bob/lock", "admin", nil)
	if msg, _ := field(body, "error").(string); code != 502 || !strings.Contains(msg, "look at their mail passwords") {
		t.Errorf("lock with an unconfirmed hold: %d %v", code, body)
	}
	if _, names, err := h.server.heldMail(context.Background()); err != nil || !slices.Equal(names, []string{"bob"}) {
		t.Errorf("held %v %v", names, err)
	}
}

// noMailSettings is an identity provider that cannot tell the mail
// settings.
type noMailSettings struct{ Identity }

func (noMailSettings) GetMail(context.Context) (*keycloak.Mail, error) {
	return nil, errors.New("the identity does not answer")
}

// noChange is an identity no person may change in.
type noChange struct {
	Identity
	t *testing.T
}

func (n noChange) LockUser(context.Context, string) (keycloak.User, error) {
	n.t.Error("locked without a hold")
	return keycloak.User{}, nil
}

func (n noChange) ResetSecondFactor(context.Context, string) (int, error) {
	n.t.Error("second factor reset without a hold")
	return 0, nil
}

func (n noChange) RemoveLater(context.Context, string, time.Time, bool) (keycloak.User, error) {
	n.t.Error("removed without a hold")
	return keycloak.User{}, nil
}

func (n noChange) RemoveUser(context.Context, string) error {
	n.t.Error("removed without a hold")
	return nil
}

// An API that ends right after a lock, before it revoked the mail
// passwords, leaves the name held: the mail server starts closed, and the
// next drain revokes the passwords.
func TestMailRevokeAfterCrash(t *testing.T) {
	h := newHarness(t)
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	for _, u := range []string{"bob", "erin"} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": u})
		mail.boxes[u] = &stalwart.Mailbox{Name: u, Passwords: []stalwart.Password{{ID: u}}}
	}
	h.server.Identity = crashAfter{Identity: h.server.Identity}
	func() {
		defer func() {
			if r := recover(); r != errCrash {
				t.Fatalf("the lock did not end the API: %v", r)
			}
		}()
		req := httptest.NewRequest("POST", "/", nil)
		req.SetPathValue("name", "bob")
		_ = h.server.lockUser(httptest.NewRecorder(), req, &Caller{Username: "admin", Role: "admin"})
	}()
	if n := len(mail.boxes["bob"].Passwords); n != 1 {
		t.Fatalf("the crash came after the revocation: bob has %d passwords", n)
	}
	mail.restart(t, h.server.Kube)
	if mail.login("bob", "bob") {
		t.Error("the mail password of bob signs in after the API ended")
	}
	if err := h.server.DrainMail(context.Background()); err != nil {
		t.Fatal(err)
	}
	mail.restart(t, h.server.Kube)
	if mail.login("bob", "bob") {
		t.Error("the mail password of bob signs in after the drain")
	}
	if !mail.login("erin", "erin") {
		t.Error("after the drain the mail server takes no mail app")
	}
}

// A client that goes away right after the lock or second-factor reset does
// not leave the person's mail passwords valid: they are revoked, or held
// for the drain while the mail server does not answer (E-215).
func TestMailRevokeAfterClientLeft(t *testing.T) {
	alive := func(ctx context.Context) error { return ctx.Err() }
	h := newHarnessWith(t, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := alive(ctx); err != nil {
				return err
			}
			return c.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := alive(ctx); err != nil {
				return err
			}
			return c.List(ctx, list, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if err := alive(ctx); err != nil {
				return err
			}
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if err := alive(ctx); err != nil {
				return err
			}
			return c.Update(ctx, obj, opts...)
		},
	})
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	for _, u := range []string{"bob", "dave", "erin"} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": u})
		mail.boxes[u] = &stalwart.Mailbox{Name: u, Passwords: []stalwart.Password{{ID: u}}}
	}
	identity := h.server.Identity
	call := func(name string, handler func(*Server, http.ResponseWriter, *http.Request, *Caller) error) error {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		h.server.Identity = cancelAfter{Identity: identity, cancel: cancel}
		defer func() { h.server.Identity = identity }()
		req := httptest.NewRequestWithContext(ctx, "POST", "/", nil)
		req.SetPathValue("name", name)
		return handler(h.server, httptest.NewRecorder(), req, &Caller{Username: "admin", Role: "admin"})
	}

	// The mail server answers: the passwords are revoked.
	if err := call("bob", (*Server).lockUser); err != nil {
		t.Errorf("lock: %v", err)
	}
	mail.restart(t, h.server.Kube)
	if mail.login("bob", "bob") {
		t.Error("the mail password of bob signs in after the lock")
	}

	// The mail server is gone: the name is held.
	mail.revokeErr = errors.New("dial tcp: connection refused")
	if err := call("dave", (*Server).resetSecondFactor); err != nil {
		t.Errorf("second-factor reset: %v", err)
	}
	mail.restart(t, h.server.Kube)
	if mail.login("dave", "dave") {
		t.Error("the mail password of dave signs in after the second-factor reset")
	}

	// The mail server takes all its time and then fails: the name is still
	// held, in a time of its own.
	mail.revokeErr = nil
	if err := h.server.DrainMail(context.Background()); err != nil {
		t.Fatalf("drain: %v", err)
	}
	mail.restart(t, h.server.Kube)
	if mail.recovery {
		t.Fatal("the mail server stays closed after the drain")
	}
	defer func(d time.Duration) { detachFor = d }(detachFor)
	detachFor = 100 * time.Millisecond
	mail.hang = true
	if err := call("erin", (*Server).lockUser); err != nil {
		t.Errorf("lock after a slow mail server: %v", err)
	}
	mail.hang = false
	mail.restart(t, h.server.Kube)
	if mail.login("erin", "erin") {
		t.Error("the mail password of erin signs in after a lock the mail server took all the time for")
	}
}

// A lock that comes while a mail password is being made waits for it and
// then revokes it too.
func TestMailPasswordDuringLock(t *testing.T) {
	h := newHarness(t)
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob"})
	if code, _ := h.do("POST", "/v0/users/bob/mailbox", "admin", nil); code != 201 {
		t.Fatal(code)
	}

	mail.entered, mail.gate = make(chan struct{}), make(chan struct{})
	made, locked := make(chan int, 1), make(chan int, 1)
	go func() {
		code, _ := h.do("POST", "/v0/users/bob/mailbox/passwords", "admin", map[string]any{"description": "Phone"})
		made <- code
	}()
	<-mail.entered
	go func() {
		code, _ := h.do("POST", "/v0/users/bob/lock", "admin", nil)
		locked <- code
	}()
	lock := 0
	select {
	case lock = <-locked:
		t.Error("the lock ended while a password was being made")
	case <-time.After(200 * time.Millisecond):
	}
	close(mail.gate)
	if code := <-made; code != 201 {
		t.Errorf("password: %d", code)
	}
	if lock == 0 {
		lock = <-locked
	}
	if lock != 200 {
		t.Errorf("lock: %d", lock)
	}
	if n := len(mail.boxes["bob"].Passwords); n != 0 {
		t.Errorf("%d password made during the lock outlived it", n)
	}
}

// A change of address that comes while an invite is going out waits for
// it: the invite goes to the address it was checked for.
func TestAddressDuringInvite(t *testing.T) {
	h := newHarness(t)
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob", "email": "bob@example.org"})
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	f := h.server.Identity.(*fakeIdentity)
	f.inviting, f.release = make(chan struct{}), make(chan struct{})
	invited, changed := make(chan int, 1), make(chan int, 1)
	go func() {
		code, _ := h.do("POST", "/v0/users/bob/invite", "admin", nil)
		invited <- code
	}()
	<-f.inviting
	go func() {
		code, _ := h.do("PATCH", "/v0/users/bob", "admin", map[string]any{"email": "alice@example.org"})
		changed <- code
	}()
	select {
	case <-changed:
		t.Error("the address changed while an invite was going out")
	case <-time.After(200 * time.Millisecond):
	}
	close(f.release)
	if code := <-invited; code != 201 {
		t.Errorf("invite: %d", code)
	}
}

// mailboxOwners is the empty record of mailbox owners the cell ships with.
func mailboxOwners() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailboxOwners}}
}

func sharedMailboxes() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.SharedMailboxes}}
}

func TestAdminMail(t *testing.T) {
	h := newHarness(t)
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	f := h.server.Identity.(*fakeIdentity)
	admin := []string{cell.AdminGroup}
	f.mu.Lock()
	for _, u := range []keycloak.User{
		{Username: "alice", UID: "u-alice", Active: true, Groups: admin, Email: "alice@outside.test"},
		{Username: "bob", UID: "u-bob", Active: true, Groups: admin, Email: "bob@outside.test"},
		// An address on the cell's domain takes mail only as a mailbox.
		{Username: "carol", UID: "u-carol", Active: true, Groups: admin, Email: "carol@Example.org"},
		{Username: "dave", UID: "u-dave", Groups: admin, Email: "dave@outside.test"},
		{Username: "erin", UID: "u-erin", Active: true, Email: "erin@outside.test"},
	} {
		f.users[u.Username] = u
	}
	f.mu.Unlock()
	// Without the own mail server there is nothing to set.
	if err := h.server.syncAdminMail(context.Background()); err != nil || mail.adminMail != nil {
		t.Fatalf("no own mail server: %v %v", err, mail.adminMail)
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "erin"} {
		if code, body := h.do("POST", "/v0/users/"+u+"/mailbox", "admin", nil); code != 201 {
			t.Fatalf("mailbox for %s: %d %v", u, code, body)
		}
	}
	if err := h.server.syncAdminMail(context.Background()); err != nil {
		t.Fatal(err)
	}
	// postmaster@ stays on the cell: certificate authorities mail it.
	if p, a := mail.adminMail[stalwart.Postmaster], mail.adminMail[stalwart.Abuse]; !slices.Equal(p, []string{"alice@example.org"}) || !slices.Equal(a, []string{"alice@example.org", "bob@outside.test"}) {
		t.Errorf("postmaster %v, abuse %v", p, a)
	}
	if code, body := h.do("GET", "/v0/mailboxes", "admin", nil); code != 200 || fmt.Sprint(field(body, "adminMail")) != "map[abuse:[alice@example.org bob@outside.test] postmaster:[alice@example.org]]" {
		t.Errorf("list: %d %v", code, field(body, "adminMail"))
	}
}

// The mailbox role follows the mailboxes made for their people, at once
// and on each pass, and a mailbox lists the apps that reach it as its
// person: the ones with needs.mailboxes the person may sign in to (E-446).
func TestMailboxApps(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}
	if err := h.kube.Create(ctx, cm); err != nil {
		t.Fatal(err)
	}
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	office, wiki := installed("office", "oidc"), installed("wiki", "oidc")
	office.Spec.Title, office.Spec.Needs.Mailboxes = "Office", true
	for _, a := range []*cellv1.App{office, wiki} {
		if err := h.kube.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	f := h.server.Identity.(*fakeIdentity)
	for _, u := range []string{"alice", "bob"} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": u, "name": "Name of " + u})
	}
	f.mu.Lock()
	f.access = map[[2]string]bool{{"alice", "office"}: true, {"alice", "wiki"}: true}
	f.mu.Unlock()
	holders := func() []string {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Sorted(slices.Values(f.mailboxes))
	}
	apps := func(v any) []string {
		out := []string{}
		list, _ := field(v, "apps").([]any)
		for _, a := range list {
			out = append(out, fmt.Sprint(field(a, "name"), ":", field(a, "title")))
		}
		return out
	}

	code, body := h.do("POST", "/v0/users/alice/mailbox", "admin", nil)
	if code != 201 || !slices.Equal(apps(body), []string{"office:Office"}) || !slices.Equal(holders(), []string{"alice"}) {
		t.Fatalf("alice's mailbox: %d %v, role holders %v", code, body, holders())
	}
	if code, body := h.do("POST", "/v0/users/bob/mailbox", "admin", nil); code != 201 || len(apps(body)) != 0 || !slices.Equal(holders(), []string{"alice", "bob"}) {
		t.Fatalf("bob's mailbox: %d %v, role holders %v", code, body, holders())
	}
	_, body = h.do("GET", "/v0/mailboxes", "admin", nil)
	boxes, _ := field(body, "mailboxes").([]any)
	reach := map[string][]string{}
	for _, b := range boxes {
		reach[fmt.Sprint(field(b, "name"))] = apps(b)
	}
	if len(boxes) != 2 || !slices.Equal(reach["alice"], []string{"office:Office"}) || len(reach["bob"]) != 0 {
		t.Errorf("list: %v", boxes)
	}

	// Another account under alice's username is not the mailbox's person:
	// no role, and no app reaches the mailbox for it.
	f.mu.Lock()
	u := f.users["alice"]
	u.UID = "someone-else"
	f.users["alice"] = u
	f.mu.Unlock()
	if err := h.server.SyncMailboxes(ctx, f); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(holders(), []string{"bob"}) {
		t.Errorf("role holders %v, want bob only", holders())
	}
	now := time.Now().Add(5 * time.Second)
	h.server.Now = func() time.Time { return now }
	if code, _ := h.do("DELETE", "/v0/users/bob/mailbox", "admin", nil); code != 204 || len(holders()) != 0 {
		t.Errorf("after bob's mailbox went: %d, role holders %v", code, holders())
	}

	// The server makes bob's account again for a token an app still holds,
	// in the second it went: the next passes take it away, also when bob is
	// locked in between. The mailbox the platform makes for him
	// after that stays, and so does one no removal is noted for.
	boxes2 := h.server.Mailboxes.(*fakeMailboxes).boxes
	boxes2["bob"] = &stalwart.Mailbox{Name: "bob", Created: now.Truncate(time.Second)}
	boxes2["carol"] = &stalwart.Mailbox{Name: "carol", Created: now.Add(time.Second)}
	now = now.Add(2 * time.Minute)
	for _, do := range []string{"lock", "unlock"} {
		if code, body := h.do("POST", "/v0/users/bob/"+do, "admin", nil); code != 200 {
			t.Fatalf("%s bob: %d %v", do, code, body)
		}
	}
	sync := func(want ...string) {
		t.Helper()
		if err := h.server.SyncMailboxes(ctx, f); err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(boxes2)); !slices.Equal(got, want) {
			t.Errorf("mailboxes %v, want %v", got, want)
		}
	}
	sync("alice", "carol")
	if code, body := h.do("POST", "/v0/users/bob/mailbox", "admin", nil); code != 201 {
		t.Fatalf("bob's new mailbox: %d %v", code, body)
	}
	now = now.Add(2 * time.Minute)
	sync("alice", "bob", "carol")
}

// A mail server nothing uses does not run (E-797). What only reads finds it
// empty, the first mailbox asks the operator to start it and says come back,
// and the same call works once it runs.
func TestFirstMailboxStartsTheMailServer(t *testing.T) {
	ctx := context.Background()
	own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY", cell.OwnMailAsleep: "268435456"}}
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "a", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")}, Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	h := newHarness(t, own, node, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}})
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice"})
	wish := func() string {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKeyFromObject(own), own); err != nil {
			t.Fatal(err)
		}
		return own.Data[cell.OwnMailWanted]
	}

	if code, body := h.do("GET", "/v0/mail", "admin", nil); code != 200 || field(field(body, "ownServer"), "asleep") != true {
		t.Errorf("mail: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/mailboxes", "admin", nil); code != 200 || wish() != "" {
		t.Errorf("reading: %d %v, wish %q", code, body, wish())
	}
	if code, body := h.do("POST", "/v0/users/alice/mailbox", "admin", nil); code != 409 || field(body, "code") != "no-room" || wish() != "" || strings.Contains(fmt.Sprint(field(body, "ways")), "achine") {
		t.Fatalf("without room, where one more machine does not help: %d %v, wish %q", code, body, wish())
	}
	// Asked before anyone presses anything, the question says the same.
	fits := func() (string, any) {
		_, body := h.do("POST", "/v0/room", "admin", map[string]any{"services": []string{"mail"}})
		w := body.(map[string]any)["wishes"].([]any)[0]
		code, _ := field(w, "code").(string)
		return fmt.Sprint(field(w, "fits"), code), field(body, "ways")
	}
	if f, ways := fits(); f != "nofirst-machine" || strings.Contains(fmt.Sprint(ways), "achine") {
		t.Errorf("room for the mail server: %s %v", f, ways)
	}
	node.Status.Allocatable[corev1.ResourceMemory] = resource.MustParse("2Gi")
	if err := h.kube.Status().Update(ctx, node); err != nil {
		t.Fatal(err)
	}
	if f, _ := fits(); f != "yes" || wish() != "" {
		t.Errorf("room for the mail server on a larger machine: %s, wish %q", f, wish())
	}
	for path, body := range map[string]any{"/v0/users/alice/mailbox": nil, "/v0/shared-mailboxes": map[string]any{"name": "contact", "description": "Contact"}} {
		if code, out := h.do("POST", path, "admin", body); code != 503 || field(out, "code") != "mail-starts" || wish() == "" || len(mail.boxes)+len(mail.shared) != 0 {
			t.Fatalf("%s asleep: %d %v, wish %q", path, code, out, wish())
		}
	}
	delete(own.Data, cell.OwnMailAsleep) // the operator started it
	if err := h.kube.Update(ctx, own); err != nil {
		t.Fatal(err)
	}
	if !h.server.MailStarting(ctx) {
		t.Error("its pod is not there yet: it is starting")
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "mail-1", Labels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}, CreationTimestamp: metav1.NewTime(h.server.now().Add(-time.Hour))}}
	if err := h.kube.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if h.server.MailStarting(ctx) {
		t.Error("an hour old and no answer: broken, not starting")
	}
	if code, out := h.do("POST", "/v0/users/alice/mailbox", "admin", nil); code != 201 {
		t.Errorf("once it runs: %d %v", code, out)
	}
}

// A note that the server sleeps never stands in for its answer: with a pod it
// runs, and what a restore brings back is checked once it answers.
func TestAsleepIsNoAnswer(t *testing.T) {
	ctx := context.Background()
	own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY", cell.OwnMailAsleep: "268435456"}}
	revoke := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailRevoke}, Data: map[string][]byte{cell.MailRevokeCheck: []byte("restore-1")}}
	h := newHarness(t, own, revoke)
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	if !h.server.MailAsleep(ctx) {
		t.Error("stopped and noted: asleep")
	}
	if err := h.server.syncAdminMail(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Get(ctx, client.ObjectKeyFromObject(revoke), revoke); err != nil || revoke.Data[cell.MailRevokeCheck] == nil {
		t.Errorf("the restore's check is gone before the server answered: %v %v", revoke.Data, err)
	}
	if err := h.kube.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "mail-1", Labels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}}}); err != nil {
		t.Fatal(err)
	}
	if h.server.MailAsleep(ctx) {
		t.Error("it has a pod: it runs, and its silence is no answer")
	}
}

// shutPort is a mail server whose ports opens after some looks, or never.
type shutPort struct {
	*fakeMailboxes
	looks, opens int
}

func (s *shutPort) AppsPortOpen(context.Context) bool {
	s.looks++
	return s.opens > 0 && s.looks >= s.opens
}

// A mail server set up for the first time starts once more to open its
// ports; one that is about to open them, or keeps them shut while mail
// passwords wait to be revoked, does not (E-1124).
func TestMailSetUp(t *testing.T) {
	revoke := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailRevoke}, Data: map[string][]byte{cell.MailRevokeCheck: []byte("restore-1")}}
	for name, c := range map[string]struct {
		opens int
		more  []client.Object
		want  bool
	}{
		"open":                 {opens: 1},
		"about to open":        {opens: 3},
		"shut":                 {want: true},
		"shut on purpose":      {more: []client.Object{revoke}},
		"open, with passwords": {opens: 1, more: []client.Object{revoke}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}}
				kube := fake.NewClientBuilder().WithObjects(append(c.more, own)...).Build()
				s := &Server{Kube: kube, Mailboxes: &shutPort{fakeMailboxes: &fakeMailboxes{}, opens: c.opens}}
				if err := s.MailSetUp(t.Context()); err != nil {
					t.Fatal(err)
				}
				if err := kube.Get(t.Context(), client.ObjectKeyFromObject(own), own); err != nil {
					t.Fatal(err)
				}
				if got := own.Data[cell.OwnMailSetUp] != ""; got != c.want {
					t.Errorf("asks for one more start: %v, want %v", got, c.want)
				}
			})
		})
	}
}

// restarting is a mail server that answers nobody until it is up again, and
// keeps the way out for apps' mail it was set up with then. Its certificate is
// not there yet, as on a cell's first day.
type restarting struct {
	*fakeMailboxes
	up    time.Time
	took  *stalwart.Relay
	setUp int
}

func (m *restarting) Setup(context.Context) error {
	if time.Now().Before(m.up) {
		return fmt.Errorf("%w: connection reset by peer", stalwart.ErrDown)
	}
	m.took = m.relay
	m.setUp++
	return stalwart.ErrNoCertificate
}

// The provider an admin enters while the cell's own mail server restarts is
// not lost (E-1459): the first setup ends with a restart, and the first day of
// a cell enters it just then.
func TestARestartingMailServerGetsTheRelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
			Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}
		provider := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: keycloak.Mail{Host: "smtp.provider.example", Port: 587, Username: "cell", Password: "pw", From: "cell@example.org"}.Data()}
		server := &restarting{fakeMailboxes: &fakeMailboxes{}, up: time.Now().Add(20 * time.Second)}
		s := &Server{Kube: fake.NewClientBuilder().WithObjects(own, provider).Build(), Mailboxes: server}
		asked, end := context.WithCancel(t.Context())
		s.relayNow(asked)
		end() // whoever entered it has their answer and is gone
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if server.took == nil || server.took.Host != "smtp.provider.example" {
			t.Errorf("it sends the apps' mail through %+v", server.took)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if server.setUp != 1 {
			t.Errorf("it was set up %d times for one change", server.setUp)
		}
	})
}

// A person goes at once and whole while the mail server is stopped: nothing
// is sent to it, since the cell drops that and the call would hang (E-797).
func TestRemoveWhileMailServerSleeps(t *testing.T) {
	own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY", cell.OwnMailAsleep: "268435456"}}
	h := newHarness(t, own)
	dials := 0
	h.server.Mailboxes = &stalwart.Client{URL: "http://mail.invalid", Password: "pw", Domain: "example.org", Asleep: h.server.MailAsleep, Starting: h.server.MailStarting,
		HTTP: &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			dials++
			<-ctx.Done()
			return nil, ctx.Err()
		}}}}
	for _, name := range []string{"alice", "carol"} {
		if code, out := h.do("POST", "/v0/users", "admin", map[string]any{"username": name, "name": name}); code != 201 {
			t.Fatalf("%s: %d %v", name, code, out)
		}
	}
	if code, out := h.do("GET", "/v0/mailboxes", "admin", nil); code != 200 {
		t.Errorf("mailboxes: %d %v", code, out)
	}
	for _, path := range []string{"/v0/users/alice", "/v0/users/carol?now=true&mailbox=true"} {
		if code, out := h.do("DELETE", path, "admin", nil); code >= 300 {
			t.Errorf("DELETE %s: %d %v", path, code, out)
		}
	}
	if dials != 0 {
		t.Errorf("%d connections tried to a server that is stopped", dials)
	}
}
