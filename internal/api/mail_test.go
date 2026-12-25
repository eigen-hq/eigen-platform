package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// Mail is taken only after its check passes; an invite mails the link once
// mail is set and returns it before.
func TestMailAndInvites(t *testing.T) {
	h := newHarness(t)
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice", "email": "a@example.org"})
	code, body := h.do("POST", "/v0/users/alice/invite", "admin", nil)
	if code != 201 || field(body, "mailed") != false || field(body, "link") == nil {
		t.Fatalf("invite without mail: %d %v", code, body)
	}
	if code, _ = h.do("POST", "/v0/users/alice/invite", "viewer", nil); code != 403 {
		t.Errorf("viewer invites: %d", code)
	}
	if code, body = h.do("GET", "/v0/mail", "admin", nil); code != 200 || field(body, "configured") != false {
		t.Errorf("mail before: %d %v", code, body)
	}
	smtp := map[string]any{"host": "smtp.example.org", "username": "cell", "password": "pw", "from": "cell@example.org"}
	// Each no says which one it is: what a person does next depends on it.
	for want, err := range map[string]error{
		"The mail server does not answer":                     errors.New("connection refused"),
		"The mail server does not take this name or password": fmt.Errorf("%w: %w", cell.ErrMailLogin, &textproto.Error{Code: 535, Msg: "authentication failed"}),
		"This login may not send as cell@example.org":         &textproto.Error{Code: 553, Msg: "sender rejected"},
		"There is no mail server called smtp.example.org":     &net.DNSError{IsNotFound: true},
	} {
		h.server.CheckMail = func(context.Context, keycloak.Mail) error { return err }
		if code, body = h.do("PUT", "/v0/mail", "admin", smtp); code != 400 || field(body, "error") != want {
			t.Errorf("failed check: %d %v, want %s", code, body, want)
		}
	}
	// Port 465 speaks TLS from the start, whatever a form says.
	h.server.CheckMail = func(_ context.Context, m keycloak.Mail) error {
		if !m.TLS {
			t.Error("port 465 without TLS")
		}
		return errors.New("enough")
	}
	h.do("PUT", "/v0/mail", "admin", map[string]any{"host": "smtp.example.org", "port": 465, "tls": false, "from": "cell@example.org"})
	h.server.CheckMail = func(context.Context, keycloak.Mail) error { return nil }
	if code, _ = h.do("PUT", "/v0/mail", "admin", map[string]any{"host": "smtp.example.org", "from": "Cell <cell@example.org>"}); code != 400 {
		t.Errorf("display name in from: %d", code)
	}
	if code, body = h.do("PUT", "/v0/mail", "admin", smtp); code != 200 || field(body, "port") != float64(587) {
		t.Fatalf("set mail: %d %v", code, body)
	}
	// The API writes only Secret cell-mail; the operator sets the identity
	// from it (TestMailSync).
	var s corev1.Secret
	if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: "cell-system", Name: "cell-mail"}, &s); err != nil || string(s.Data["password"]) != "pw" || string(s.Data["port"]) != "587" {
		t.Fatalf("mail settings for the operator: %v %v", err, s.Data)
	}
	// An empty password keeps the one set before, but only for the same
	// server and login.
	if code, body = h.do("PUT", "/v0/mail", "admin", map[string]any{"host": "smtp.example.org", "username": "cell", "from": "it@example.org"}); code != 200 {
		t.Fatalf("change sender only: %d %v", code, body)
	}
	if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: "cell-system", Name: "cell-mail"}, &s); err != nil || string(s.Data["password"]) != "pw" || string(s.Data["from"]) != "it@example.org" {
		t.Fatalf("password kept: %v %v", err, s.Data)
	}
	if code, _ = h.do("PUT", "/v0/mail", "admin", map[string]any{"host": "smtp.other.example", "username": "cell", "from": "it@example.org"}); code != 400 {
		t.Errorf("password to another server: %d", code)
	}
	m, err := cell.ReadMail(s.Data)
	if err != nil {
		t.Fatal(err)
	}
	h.server.Identity.(*fakeIdentity).setMail(m)
	if code, body = h.do("GET", "/v0/mail", "admin", nil); code != 200 || field(body, "configured") != true || field(body, "password") != nil {
		t.Errorf("mail after: %d %v", code, body)
	}
	if code, body = h.do("POST", "/v0/users/alice/invite", "admin", nil); code != 201 || field(body, "mailed") != true || field(body, "link") != nil {
		t.Errorf("invite with mail: %d %v", code, body)
	}
	if code, _ = h.do("POST", "/v0/users/bob/invite", "admin", nil); code != 404 {
		t.Errorf("invite unknown: %d", code)
	}
}

// A company that runs its cell under the domain its mail at a provider has:
// an invite goes by mail to whom the provider keeps the mailbox, and is handed
// over where the cell's own server has it or nobody.
func TestInviteWhereTheMailIs(t *testing.T) {
	h := newHarness(t)
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	f := h.server.Identity.(*fakeIdentity)
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"bob": {Name: "bob", Address: "bob@example.org"}}}
	for _, name := range []string{"lea", "bob"} {
		if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": name, "name": name, "email": name + "@example.org"}); code != 201 {
			t.Fatalf("create %s: %d %v", name, code, body)
		}
	}
	provider := keycloak.Mail{Host: "smtp.provider.example", Port: 587, From: "it@example.org"}
	for _, c := range []struct {
		why    string
		mail   keycloak.Mail
		mx     []string
		mailed map[string]bool
	}{
		{"the provider has the mailboxes", provider, []string{"mx1.provider.example."}, map[string]bool{"lea": true, "bob": false}},
		{"the cell's own server has them", provider, []string{"mail.example.org."}, map[string]bool{"lea": false, "bob": false}},
		{"nobody takes mail for the domain", provider, nil, map[string]bool{"lea": false}},
		{"the own server sends, and looks at home", keycloak.Mail{Host: cell.OwnMailHost, Port: cell.OwnMailPort, From: "cell@example.org"}, []string{"mx1.provider.example."}, map[string]bool{"lea": false}},
	} {
		f.setMail(c.mail)
		dns := fakeDNS{}
		if c.mx != nil {
			dns["mx:example.org"] = c.mx
		}
		h.server.DNS, h.server.mailLooks.at = dns, nil
		for name, want := range c.mailed {
			if code, body := h.do("POST", "/v0/users/"+name+"/invite", "admin", nil); code != 201 || field(body, "mailed") != want {
				t.Errorf("%s: invite of %s: %d %v, want mailed %v", c.why, name, code, body, want)
			}
		}
	}
}

// Admins remove people, but not themselves, superusers or service accounts.
// DELETE ?now=true deletes a person at once.
func TestRemoveUser(t *testing.T) {
	h := newHarness(t)
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "admin-user", "name": "Me"})
	for _, c := range []struct {
		name, caller string
		want         int
	}{
		{"alice", "viewer", 403},
		{"admin-user", "admin", 400},
		{"admin", "admin", 403},
		{"cell-agent-ops", "admin", 400},
		{"bob", "admin", 404},
		{"alice", "admin", 204},
		{"alice", "admin", 404},
	} {
		if code, body := h.do("DELETE", "/v0/users/"+c.name+"?now=true", c.caller, nil); code != c.want {
			t.Errorf("%s removes %s: %d %v, want %d", c.caller, c.name, code, body, c.want)
		}
	}
}

type fakeDNS map[string][]string

func (f fakeDNS) LookupTXT(_ context.Context, name string) ([]string, error) { return f[name], nil }
func (f fakeDNS) LookupAddr(_ context.Context, addr string) ([]string, error) {
	return f["ptr:"+addr], nil
}
func (f fakeDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	return f["host:"+host], nil
}
func (f fakeDNS) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	hosts, ok := f["mx:"+name]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	var mxs []*net.MX
	for _, h := range hosts {
		mxs = append(mxs, &net.MX{Host: h})
	}
	return mxs, nil
}

// The delivery check tries each mail server in turn, takes a domain without
// MX records as its own server, and none behind a null MX.
func TestCheckDelivery(t *testing.T) {
	var dialed []string
	dial := func(_ context.Context, _, addr string) (net.Conn, error) {
		dialed = append(dialed, addr)
		if addr != "up.example:25" {
			return nil, errors.New("blocked")
		}
		conn, peer := net.Pipe()
		go func() { _, _ = peer.Write([]byte("220 up.example ESMTP\r\n")); _, _ = io.Copy(io.Discard, peer) }()
		return conn, nil
	}
	dns := fakeDNS{"mx:a.example": {"down.example.", "up.example."}, "mx:null.example": {"."}}
	for _, c := range []struct {
		domains []string
		ok      bool
		dialed  []string
	}{
		{[]string{"a.example"}, true, []string{"down.example:25", "up.example:25"}},
		{[]string{"up.example"}, true, []string{"up.example:25"}},
		{[]string{"null.example"}, false, nil},
		{[]string{"null.example", "b.example"}, false, []string{"b.example:25"}},
	} {
		dialed = nil
		err := checkDelivery(context.Background(), dns, dial, c.domains)
		if (err == nil) != c.ok || !slices.Equal(dialed, c.dialed) {
			t.Errorf("%v: %v, dialed %v", c.domains, err, dialed)
		}
	}
}

// The cell's own mail server: its DNS records show before it is used, and
// it is taken only once the cell reaches its people's mail servers.
func TestOwnMail(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if code, _ := h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true}); code != 400 {
		t.Errorf("own without a server: %d", code)
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(ctx, cm); err != nil {
		t.Fatal(err)
	}
	h.server.DNS = fakeDNS{"example.org": {"v=spf1 ip4:192.0.2.1 -all"}, "mail._domainkey.example.org": {"v=DKIM1; k=rsa; p=OTHER"},
		"ptr:192.0.2.1": {"mail.example.org."}, "host:mail.example.org": {"192.0.2.9"}, "mx:example.org": {"Mail.example.org."}}
	code, body := h.do("GET", "/v0/mail", "admin", nil)
	own, _ := field(body, "ownServer").(map[string]any)
	if code != 200 || field(body, "own") != false || own == nil || own["from"] != "cell@example.org" {
		t.Fatalf("mail with own server: %d %v", code, body)
	}
	set := map[string]bool{}
	for _, r := range own["records"].([]any) {
		r := r.(map[string]any)
		set[r["type"].(string)+" "+r["name"].(string)] = r["set"].(bool)
	}
	if !set["TXT example.org"] || set["TXT mail._domainkey.example.org"] || set["TXT _dmarc.example.org"] || set["A mail.example.org"] || !set["PTR 192.0.2.1"] || !set["MX example.org"] {
		t.Errorf("records: %v", set)
	}

	if code, _ = h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true, "host": "smtp.example.org"}); code != 400 {
		t.Errorf("own with a host: %d", code)
	}
	if code, _ = h.do("PUT", "/v0/mail", "admin", map[string]any{"host": cell.OwnMailHost, "from": "x@example.org"}); code != 400 {
		t.Errorf("own server as relay: %d", code)
	}
	var checked keycloak.Mail
	h.server.CheckMail = func(_ context.Context, m keycloak.Mail) error { checked = m; return nil }
	if code, _ = h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true}); code != 400 {
		t.Errorf("own with nobody to reach: %d", code)
	}
	// An address on the cell's own domain is the server being switched on:
	// nothing to reach (E-274).
	var reached []string
	h.server.CheckDelivery = func(_ context.Context, d []string) error { reached = d; return errors.New("port 25 blocked") }
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob", "email": "bob@Example.org"})
	if code, body := h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true}); code != 400 || reached != nil || !strings.Contains(fmt.Sprint(body), "mail address outside example.org") {
		t.Errorf("only the own domain: %d %v %v", code, body, reached)
	}
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice", "email": "a@Mail.Example.NET"})
	if code, body := h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true}); code != 400 || !slices.Equal(reached, []string{"mail.example.net"}) || !strings.Contains(fmt.Sprint(body), "port 25 blocked") {
		t.Errorf("blocked port 25: %d %v %v", code, body, reached)
	}
	// Only null MX left: the addresses are the problem, not port 25.
	h.server.CheckDelivery = func(_ context.Context, d []string) error { return fmt.Errorf("%w for %s", errNoMailServer, d[0]) }
	if code, body := h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true}); code != 400 || !strings.Contains(fmt.Sprint(body), "a mail address outside") {
		t.Errorf("null MX only: %d %v", code, body)
	}
	var s corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-mail"}, &s); err == nil {
		t.Errorf("settings changed after a failed check: %v", s.Data)
	}
	h.server.CheckDelivery = func(context.Context, []string) error { return nil }
	if code, body = h.do("PUT", "/v0/mail", "admin", map[string]any{"own": true}); code != 200 || field(body, "own") != true || !checked.Own() {
		t.Fatalf("own: %d %v %+v", code, body, checked)
	}
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-mail"}, &s); err != nil || string(s.Data["host"]) != cell.OwnMailHost || string(s.Data["from"]) != "cell@example.org" || string(s.Data["username"]) != "" {
		t.Fatalf("own settings: %v %v", err, s.Data)
	}
}

// A mail domain of the company's own: its records show before the switch,
// which waits for the DKIM record and moves the mailboxes and the cell's
// sender; the server keeps its name on the cell domain (E-340).
func TestOwnMailDomain(t *testing.T) {
	wiki := installed("wiki", "oidc")
	wiki.Status.Mail = &cellv1.MailStatus{Address: "wiki@example.org", Sends: true}
	h := newHarness(t, wiki)
	ctx := context.Background()
	mail := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = mail
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}); err != nil {
		t.Fatal(err)
	}
	own := keycloak.Mail{Host: cell.OwnMailHost, Port: cell.OwnMailPort, From: "cell@example.org"}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.MailSettings}, Data: own.Data()}); err != nil {
		t.Fatal(err)
	}
	dns := fakeDNS{}
	h.server.DNS = dns
	code, body := h.do("GET", "/v0/mail/domain?name=Example.COM.", "admin", nil)
	names := map[string]bool{}
	for _, r := range field(body, "records").([]any) {
		r := r.(map[string]any)
		names[r["type"].(string)+" "+r["name"].(string)] = true
	}
	if code != 200 || field(body, "domain") != "example.com" || field(body, "host") != "mail.example.org" || field(body, "proven") != false ||
		!names["TXT example.com"] || !names["TXT mail._domainkey.example.com"] || !names["MX example.com"] || !names["A mail.example.org"] {
		t.Fatalf("preview: %d %v", code, body)
	}
	for _, c := range []struct {
		caller, domain string
		want           int
	}{
		{"viewer", "example.com", 403},
		{"admin", "192.0.2.1", 400},
		{"admin", "localhost", 400},
		{"admin", "example.com", 409}, // no DKIM record yet
	} {
		if code, body := h.do("PUT", "/v0/mail/domain", c.caller, map[string]any{"domain": c.domain}); code != c.want {
			t.Errorf("%s sets %s: %d %v, want %d", c.caller, c.domain, code, body, c.want)
		}
	}
	dns["mail._domainkey.example.com"] = []string{"v=DKIM1; k=rsa; p=KEY"}
	// Mail to a person's address on the domain goes to the mailbox of its
	// name once the cell takes the domain: another person's is refused.
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "anna", "name": "Anna", "email": "anna@example.org"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "anna.smith", "name": "Anna Smith", "email": "Anna@example.com"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob", "email": "bob@example.com"})
	if code, body := h.do("POST", "/v0/users/anna/mailbox", "admin", nil); code != 201 {
		t.Fatalf("mailbox: %d %v", code, body)
	}
	code, body = h.do("GET", "/v0/mail/domain?name=example.com", "admin", nil)
	if code != 200 || fmt.Sprint(field(body, "taken")) != "[Anna@example.com of anna.smith]" || fmt.Sprint(field(body, "missing")) != "[bob@example.com]" {
		t.Errorf("stray mail: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/mail/domain", "admin", map[string]any{"domain": "example.com"}); code != 409 || !strings.Contains(fmt.Sprint(body), "anna.smith") {
		t.Errorf("switch with another person's mailbox: %d %v", code, body)
	}
	h.do("PATCH", "/v0/users/anna.smith", "admin", map[string]any{"email": "smith@example.org"})
	// The switch moves the wiki's login to wiki@example.com too (E-341).
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "wendy", "name": "Wendy", "email": "Wiki@example.com"})
	if code, body := h.do("PUT", "/v0/mail/domain", "admin", map[string]any{"domain": "example.com"}); code != 409 || !strings.Contains(fmt.Sprint(body), "Wiki@example.com of wendy, the app wiki's address") {
		t.Errorf("switch onto an app's address: %d %v", code, body)
	}
	h.do("PATCH", "/v0/users/wendy", "admin", map[string]any{"email": "wendy@example.org"})
	if code, body = h.do("PUT", "/v0/mail/domain", "admin", map[string]any{"domain": "example.com"}); code != 200 {
		t.Fatalf("switch: %d %v", code, body)
	}
	srv, _ := field(body, "ownServer").(map[string]any)
	if srv["domain"] != "example.com" || srv["from"] != "cell@example.com" || srv["host"] != "mail.example.org" || srv["proven"] != true {
		t.Errorf("after the switch: %v", srv)
	}
	if mail.domain != "example.com" || mail.setups != 1 {
		t.Errorf("mail server on %q after %d setups", mail.domain, mail.setups)
	}
	var s corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: cell.MailSettings}, &s); err != nil || string(s.Data["from"]) != "cell@example.com" {
		t.Errorf("the cell's sender: %v %s", err, s.Data["from"])
	}
	if code, body = h.do("GET", "/v0/mailboxes", "admin", nil); code != 200 || field(body, "domain") != "example.com" || field(body, "host") != "mail.example.org" {
		t.Errorf("mailboxes: %d %v", code, body)
	}
	// On the domain, a mailbox for a name another person's address has
	// would take that person's mail.
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "carol", "name": "Carol", "email": "dave@Example.com"})
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "dave", "name": "Dave", "email": "d@example.org"})
	if code, body := h.do("POST", "/v0/users/dave/mailbox", "admin", nil); code != 409 || !strings.Contains(fmt.Sprint(body), "carol") {
		t.Errorf("mailbox for another person's address: %d %v", code, body)
	}
	mail.domain = ""
	if err := h.server.SyncMailDomain(ctx); err != nil || mail.domain != "example.com" {
		t.Errorf("sync: %v %q", err, mail.domain)
	}
	// Back to the cell domain needs no record.
	if code, body = h.do("PUT", "/v0/mail/domain", "admin", map[string]any{"domain": ""}); code != 200 || mail.domain != "example.org" {
		t.Fatalf("back: %d %v %q", code, body, mail.domain)
	}
	var cm corev1.ConfigMap
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: cell.OwnMail}, &cm); err != nil || cm.Data[cell.OwnMailDomain] != "" || cm.Data["domain"] != "example.org" {
		t.Errorf("configmap: %v %v", err, cm.Data)
	}
}

// GET /v0/mail shows the operator's daily check of the server, and none
// of a check that was about another mail domain (E-342).
func TestMailHealthView(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}); err != nil {
		t.Fatal(err)
	}
	h.server.DNS = fakeDNS{}
	report := mailcheck.Report{Checked: time.Now().UTC(), Domain: "example.org", Address: "192.0.2.1", Lists: []string{"zen.spamhaus.org"},
		Blocklists: []mailcheck.Listing{{List: "Spamhaus ZEN", Zone: "zen.spamhaus.org", Of: "192.0.2.1", State: mailcheck.Listed, Code: "127.0.0.2"}},
		Policy:     mailcheck.Policy{State: mailcheck.None}, Certificate: time.Now().Add(60 * 24 * time.Hour).UTC()}
	raw, _ := json.Marshal(report)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: mailcheck.ReportConfigMap}, Data: map[string]string{mailcheck.ReportKey: string(raw)}}
	if err := h.kube.Create(ctx, cm); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("GET", "/v0/mail", "admin", nil)
	health, _ := field(body, "ownServer").(map[string]any)["health"].(map[string]any)
	if code != 200 || health == nil || health["blocklists"].([]any)[0].(map[string]any)["state"] != "listed" || health["certificate"] == nil || health["unchecked"] != nil {
		t.Fatalf("health: %d %v", code, body)
	}
	// With no list switched on it says so, with the pages to look by hand
	// (E-553).
	report.Lists, report.Blocklists = nil, nil
	raw, _ = json.Marshal(report)
	cm.Data[mailcheck.ReportKey] = string(raw)
	if err := h.kube.Update(ctx, cm); err != nil {
		t.Fatal(err)
	}
	_, body = h.do("GET", "/v0/mail", "admin", nil)
	un, _ := field(body, "ownServer").(map[string]any)["health"].(map[string]any)["unchecked"].(map[string]any)
	if un == nil || !strings.Contains(fmt.Sprint(un["lookups"]), "https://check.spamhaus.org/results/?query=192.0.2.1") || !strings.Contains(fmt.Sprint(un["lookups"]), "https://www.spamcop.net/bl.shtml?192.0.2.1") {
		t.Fatalf("unchecked: %v", body)
	}
	report.Domain = "example.com"
	raw, _ = json.Marshal(report)
	cm.Data[mailcheck.ReportKey] = string(raw)
	if err := h.kube.Update(ctx, cm); err != nil {
		t.Fatal(err)
	}
	if _, body = h.do("GET", "/v0/mail", "admin", nil); field(body, "ownServer").(map[string]any)["health"] != nil {
		t.Errorf("a check of another domain: %v", body)
	}
}

// The app's page shows how it sends mail (E-341).
func TestAppMailView(t *testing.T) {
	wiki := installed("wiki", "oidc")
	wiki.Status.Mail = &cellv1.MailStatus{Address: "wiki@example.com", Sends: true, Relay: "smtp.provider.example"}
	h := newHarness(t, wiki)
	code, body := h.do("GET", "/v0/apps/wiki", "admin", nil)
	if code != 200 {
		t.Fatalf("%d %v", code, body)
	}
	m, _ := field(body, "mail").(map[string]any)
	if m["address"] != "wiki@example.com" || m["sends"] != true || m["relay"] != "smtp.provider.example" {
		t.Fatalf("mail: %v", body)
	}
}

// A removal takes the person's own apps along, their assistant too, each
// as a remove change the removal decided, and cancels their own deploys
// under way (E-524). Delete now after it records nothing twice, and
// nobody else's app goes.
func TestRemoveUserTakesOwnApps(t *testing.T) {
	ctx := context.Background()
	notes := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes-alice"}, Spec: cellv1.AppSpec{Owner: "alice", Title: "Notes",
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "docker.io/neosmemo/memos"}}}}
	assistant := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-alice"}, Spec: cellv1.AppSpec{Owner: "alice", Assistant: &cellv1.AssistantSettings{}}}
	theirs := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes-bob"}, Spec: cellv1.AppSpec{Owner: "bob"}}
	building := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "dep-alice"},
		Spec:   cellv1.DeploySpec{Start: &cellv1.DeployStart{By: "alice", Name: "wiki-alice", Mode: "personal", Owner: "alice"}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild}}
	h := newHarness(t, theirs)
	// Made after the person: an app or deploy of the name holds it.
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice"}); code != 201 {
		t.Fatalf("alice: %d %v", code, body)
	}
	for _, o := range []client.Object{notes, assistant, building} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	asSlice := func(v any) []any { l, _ := v.([]any); return l }
	names := func(body any, key string) []string {
		var out []string
		for _, a := range asSlice(field(body, key)) {
			out = append(out, fmt.Sprint(field(a, "name"), " ", field(a, "change")))
		}
		return out
	}
	_, list := h.do("GET", "/v0/users", "admin", nil)
	for _, u := range asSlice(list) {
		if field(u, "username") == "alice" {
			if got := names(u, "ownApps"); len(got) != 2 || field(asSlice(field(u, "ownApps"))[1], "image") != "docker.io/neosmemo/memos" {
				t.Errorf("alice's own apps before: %v", field(u, "ownApps"))
			}
		}
	}
	code, body := h.do("DELETE", "/v0/users/alice", "admin", nil)
	if code != 200 || len(names(body, "ownApps")) != 2 || fmt.Sprint(field(body, "cancelledDeploys")) != "[dep-alice]" {
		t.Fatalf("removal: %d %v", code, body)
	}
	var crs cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	for _, cr := range crs.Items {
		if cr.Spec.Action != "remove" || !cr.Spec.DeleteData || cr.Spec.Approval.Decision != "Approved" || cr.Spec.Approval.By != "admin-user" || cr.Annotations[cellv1.AnnotationAppUID] == "" {
			t.Errorf("change %s: %+v %v", cr.Name, cr.Spec, cr.Annotations)
		}
	}
	if len(crs.Items) != 2 || slices.ContainsFunc(crs.Items, func(cr cellv1.ChangeRequest) bool { return cr.Spec.App == "notes-bob" }) {
		t.Errorf("changes: %d", len(crs.Items))
	}
	var d cellv1.Deploy
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "dep-alice"}, &d); err != nil || !d.Spec.Cancelled || d.Spec.CancelledBy != "admin-user" {
		t.Errorf("their deploy: %v %+v", err, d.Spec)
	}
	code, again := h.do("DELETE", "/v0/users/alice?now=true", "admin", nil)
	if code != 200 || fmt.Sprint(names(again, "ownApps")) != fmt.Sprint(names(body, "ownApps")) || field(again, "cancelledDeploys") != nil {
		t.Errorf("delete now after: %d %v, before %v", code, again, body)
	}
	if err := h.kube.List(ctx, &crs); err != nil || len(crs.Items) != 2 {
		t.Errorf("recorded again: %d %v", len(crs.Items), err)
	}
}

// TestAccountWithInvite: an account and its invitation are one step (E-1136):
// nobody has an account they never hear of.
func TestAccountWithInvite(t *testing.T) {
	h := newHarness(t)
	f := h.server.Identity.(*fakeIdentity)
	f.setMail(keycloak.Mail{Host: "smtp.example.org", From: "cell@example.org"})
	h.server.CheckMail = func(context.Context, keycloak.Mail) error { return nil }
	there := func(name string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		_, ok := f.users[name]
		return ok
	}
	add := func(name, email string) (int, any) {
		return h.do("POST", "/v0/users", "admin", map[string]any{"username": name, "name": "Anna Weber", "email": email, "invite": true})
	}
	if code, body := add("anna", "anna@example.com"); code != 201 || field(body, "invite", "expires") == nil || field(body, "invite", "by") != "admin-user" {
		t.Errorf("an account with its invite: %d %v", code, body)
	}
	// No mail reaches her: the password is made when somebody reads it.
	if code, body := add("berta", ""); code != 201 || field(body, "invite") != nil || field(body, "notInvited") != "No invitation went out: there is no mail address for berta." || !there("berta") {
		t.Errorf("without an address: %d %v", code, body)
	}
	// The mail does not go out: no account, and the reason comes from the
	// mail server.
	f.inviteErr = &keycloak.Error{Status: 500, Body: `{"errorMessage":"Failed to send execute actions email"}`}
	code, body := add("carla", "carla@example.com")
	if code != 502 || field(body, "code") != "invite-not-sent" || field(body, "error") != "The invitation to Anna Weber did not go out" || !strings.Contains(fmt.Sprint(field(body, "detail")), "only not the one to carla@example.com. There is no account yet") || there("carla") {
		t.Errorf("an address the mail server refuses: %d %v", code, body)
	}
	h.server.CheckMail = func(context.Context, keycloak.Mail) error {
		return fmt.Errorf("%w: %w", cell.ErrMailLogin, &textproto.Error{Code: 535, Msg: "authentication failed"})
	}
	if code, body = add("carla", "carla@example.com"); code != 502 || !strings.HasPrefix(fmt.Sprint(field(body, "detail")), "The mail server does not take this name or password.") || !strings.Contains(fmt.Sprint(field(body, "next")), "setMail") {
		t.Errorf("a login that went bad: %d %v", code, body)
	}
	f.inviteErr = nil
	// Who asked is gone in the middle of it: it goes to its end.
	f.inviting, f.release = make(chan struct{}), make(chan struct{})
	ctx, leave := context.WithCancel(context.Background())
	r := httptest.NewRequestWithContext(ctx, "POST", "/v0/users", strings.NewReader(`{"username": "dora", "name": "Dora", "email": "dora@example.com", "invite": true}`))
	done := make(chan error, 1)
	go func() {
		done <- h.server.createUser(httptest.NewRecorder(), r, &Caller{Username: "admin", Role: RoleAdmin})
	}()
	<-f.inviting
	leave()
	close(f.release)
	if err := <-done; err != nil || !there("dora") {
		t.Errorf("a page closed halfway: %v, there %v", err, there("dora"))
	}
	f.inviting = nil
	for _, extra := range []string{"machine", "password"} {
		if code, body = h.do("POST", "/v0/users", "admin", map[string]any{"username": "eva", "name": "Eva", "invite": true, "machine": extra == "machine", "password": map[string]string{"password": "a-long-password"}[extra]}); code != 400 {
			t.Errorf("an invite with %s: %d %v", extra, code, body)
		}
	}
}
