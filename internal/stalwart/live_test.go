package stalwart

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	neturl "net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLiveAdminMail runs against a Stalwart started by hand from the image
// cells run (deploy/images.lock), never upstream's: ours lacks the
// enterprise code and refuses its fields (E-208). E.g. with config.json
// as in deploy/base/mail.yaml:
// docker run -p 18081:8080 -v $PWD/config.json:/etc/stalwart/config.json:ro
// -e STALWART_RECOVERY_ADMIN=admin:testpw ghcr.io/eigen-hq/cell-mail:v1.2.2,
// with STALWART_TEST_URL=http://localhost:18081 and
// STALWART_TEST_PASSWORD=testpw.
func TestLiveAdminMail(t *testing.T) {
	url := os.Getenv("STALWART_TEST_URL")
	if url == "" {
		t.Skip("STALWART_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "live.test", HTTP: http.DefaultClient}
	if id, err := c.domainID(ctx); err != nil {
		t.Fatal(err)
	} else if id == "" {
		manual := map[string]any{"@type": "Manual"}
		if _, err := c.create(ctx, "Domain", map[string]any{"name": c.Domain, "certificateManagement": manual, "dkimManagement": manual, "dnsManagement": manual}); err != nil {
			t.Fatal(err)
		}
	}
	d, err := c.domainID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// postmaster@ once carried abuse@ as an alias: the abuse list takes
	// the address once postmaster lets go of it.
	if _, err := c.create(ctx, "MailingList", map[string]any{"name": Postmaster, "domainId": d, "recipients": map[string]bool{"a@live.test": true},
		"aliases": map[string]any{"0": map[string]any{"name": Abuse, "domainId": d, "enable": true}}}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name string
		to   []string
	}{
		{Postmaster, []string{"a@live.test"}},
		{Abuse, []string{"b@outside.test", "a@live.test"}},
		{Abuse, []string{"a@live.test"}},
		{Postmaster, []string{}},
		{Abuse, []string{}},
		{Abuse, []string{}},
	} {
		if err := c.SetAdminMail(ctx, step.name, step.to); err != nil {
			t.Fatal(step, err)
		}
		got, err := c.AdminMail(ctx, step.name)
		slices.Sort(step.to)
		if err != nil || !slices.Equal(got, step.to) {
			t.Fatalf("set %v, got %v %v", step, got, err)
		}
	}
	for _, name := range []string{Postmaster, Abuse} {
		if l, err := c.mailingList(ctx, d, name); l != nil || err != nil {
			t.Fatalf("%s stays without recipients: %v %v", name, l, err)
		}
	}
}

// TestLiveMailDomain moves the server to a mail domain of the company's own
// (E-340): the mailbox and its login follow, and the server keeps its
// name. Needs the server of TestLiveAdminMail with the DKIM key and a
// certificate mounted at the paths of deploy/base/mail.yaml, and
// STALWART_TEST_SMTP, its port 465 (e.g. localhost:18165).
func TestLiveMailDomain(t *testing.T) {
	url, smtpAddr := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_SMTP")
	if url == "" || smtpAddr == "" {
		t.Skip("STALWART_TEST_URL or STALWART_TEST_SMTP is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "cell.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Create(ctx, "jane", "Jane"); err != nil && !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	c.SetDomain("corp.test")
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	boxes, err := c.List(ctx)
	if err != nil || len(boxes) != 1 || boxes[0].Address != "jane@corp.test" {
		t.Fatalf("mailboxes after the move: %v %v", boxes, err)
	}
	_, secret, err := c.AddPassword(ctx, "jane", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := login(smtpAddr, "jane@corp.test", secret, "jane@corp.test"); err != nil {
		t.Errorf("login on the new domain: %v", err)
	}
	var sys struct{ DefaultHostname string }
	if err := c.singleton(ctx, "SystemSettings", []string{"defaultHostname"}, &sys); err != nil || sys.DefaultHostname != "mail.cell.test" {
		t.Errorf("host name %q %v", sys.DefaultHostname, err)
	}
}

// login signs in over implicit TLS and has from accepted as the sender.
func login(addr, user, password, from string) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
	if err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(addr)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := c.Auth(smtp.PlainAuth("", user, password, host)); err != nil {
		return err
	}
	return c.Mail(from)
}

// TestLiveAppMail gives an app a login of its own (E-341) on the server of
// TestLiveMailDomain, and relays its mail to STALWART_TEST_RELAY (host:port as the server
// reaches it, e.g. a Mailpit with MP_SMTP_AUTH_ACCEPT_ANY=1), whose API is
// at STALWART_TEST_PIT. STALWART_TEST_APPS is the apps' port, which the
// server binds after a restart that follows the first run; STALWART_TEST_MX
// is its port 25, if set.
func TestLiveAppMail(t *testing.T) {
	url, apps, relay, pit := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_APPS"), os.Getenv("STALWART_TEST_RELAY"), os.Getenv("STALWART_TEST_PIT")
	if url == "" || apps == "" || relay == "" || pit == "" {
		t.Skip("STALWART_TEST_URL, STALWART_TEST_APPS, STALWART_TEST_RELAY or STALWART_TEST_PIT is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "corp.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	host, port, _ := net.SplitHostPort(relay)
	p, _ := strconv.Atoi(port)
	c.SetRelay(&Relay{Host: host, Port: p, Username: "cell", Password: "relaypw"})
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", apps)
	if err != nil {
		t.Skipf("the apps' port does not answer yet: restart the server and run again (%v)", err)
	}
	_ = conn.Close()
	_ = c.RemoveApp(ctx, "wiki")
	login, err := c.AppLogin(ctx, "wiki", "")
	if err != nil || login.Address != "wiki@corp.test" || login.Secret == "" {
		t.Fatalf("login: %+v %v", login, err)
	}
	if again, err := c.AppLogin(ctx, "wiki", login.PasswordID); err != nil || again.PasswordID != login.PasswordID || again.Secret != "" {
		t.Errorf("held password changed: %+v %v", again, err)
	}
	if _, err := c.AppLogin(ctx, "jane", ""); !errors.Is(err, ErrTaken) {
		t.Errorf("a person's mailbox as an app's: %v", err)
	}
	if boxes, _ := c.List(ctx); slices.ContainsFunc(boxes, func(m Mailbox) bool { return m.Name == "wiki" }) {
		t.Error("the app's account is listed as a mailbox")
	}
	// A reply to the app's address is refused while the sender is still
	// connected; a person's address takes mail (STALWART_TEST_MX, port 25).
	if mx := os.Getenv("STALWART_TEST_MX"); mx != "" {
		for to, refused := range map[string]bool{"Wiki@corp.test": true, "jane@corp.test": false} {
			s, err := smtp.Dial(mx)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Hello("outside.test"); err != nil {
				t.Fatal(err)
			}
			if err := s.Mail("someone@outside.test"); err != nil {
				t.Fatal(err)
			}
			err = s.Rcpt(to)
			if refused != (err != nil) || (refused && !strings.Contains(err.Error(), "nobody reads mail to it")) {
				t.Errorf("mail to %s: %v", to, err)
			}
			_ = s.Close()
		}
	}
	s, err := smtp.Dial(apps)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if err := s.Hello("app.test"); err != nil {
		t.Fatal(err)
	}
	if _, mechs := s.Extension("AUTH"); strings.Contains(mechs, "PLAIN") || !strings.Contains(mechs, "LOGIN") {
		t.Errorf("mechanisms %q, want LOGIN only", mechs)
	}
	if err := s.Mail("wiki@corp.test"); err == nil {
		t.Fatal("mail without a login taken")
	}
	if err := s.Auth(loginAuth{"wiki@corp.test", login.Secret}); err != nil {
		t.Fatal(err)
	}
	if err := s.Mail("jane@corp.test"); err == nil {
		t.Fatal("another sender taken")
	}
	_ = s.Reset()
	subject := "app mail " + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := s.Mail("wiki@corp.test"); err != nil {
		t.Fatal(err)
	}
	if err := s.Rcpt("someone@outside.test"); err != nil {
		t.Fatal(err)
	}
	wc, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = wc.Write([]byte("From: wiki@corp.test\r\nTo: someone@outside.test\r\nSubject: " + subject + "\r\n\r\nhello\r\n"))
	if err := wc.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		resp, err := http.Get(pit + "/api/v1/search?query=" + neturl.QueryEscape(subject))
		if err == nil {
			var r struct {
				MessagesCount int `json:"messages_count"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&r)
			_ = resp.Body.Close()
			if r.MessagesCount == 1 {
				break
			}
		}
		if i == 30 {
			t.Fatal("the app's mail did not reach the relay")
		}
		time.Sleep(time.Second)
	}
	// The From: header people see is bound to the address too.
	if err := s.Mail("wiki@corp.test"); err != nil {
		t.Fatal(err)
	}
	if err := s.Rcpt("someone@outside.test"); err != nil {
		t.Fatal(err)
	}
	if wc, err = s.Data(); err != nil {
		t.Fatal(err)
	}
	_, _ = wc.Write([]byte("From: jane@corp.test\r\nTo: someone@outside.test\r\nSubject: as jane\r\n\r\nhello\r\n"))
	if err := wc.Close(); err == nil {
		t.Error("an app's mail from another address in From: taken")
	}
	// One address only: a list in From: would pass with the app's among them.
	if err := sendAs(s, "wiki@corp.test", "wiki@corp.test, jane@corp.test"); err == nil {
		t.Error("an app's mail from two addresses in From: taken")
	}
	// The public submission port binds the From: header too, for any login.
	if smtpAddr := os.Getenv("STALWART_TEST_SMTP"); smtpAddr != "" {
		conn, err := tls.Dial("tcp", smtpAddr, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
		if err != nil {
			t.Fatal(err)
		}
		host, _, _ := net.SplitHostPort(smtpAddr)
		p, err := smtp.NewClient(conn, host)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = p.Close() }()
		if err := p.Auth(smtp.PlainAuth("", "wiki@corp.test", login.Secret, host)); err != nil {
			t.Fatal(err)
		}
		if err := sendAs(p, "wiki@corp.test", "jane@corp.test"); err == nil {
			t.Error("mail from another address in From: taken on the public port")
		}
		if err := sendAs(p, "wiki@corp.test", "Wiki <wiki@corp.test>"); err != nil {
			t.Errorf("mail from the login's own address refused on the public port: %v", err)
		}
	}
	if err := c.RemoveApp(ctx, "wiki"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveApp(ctx, "jane"); err != nil {
		t.Errorf("removing an app named like a person: %v", err)
	}
	if boxes, _ := c.List(ctx); !slices.ContainsFunc(boxes, func(m Mailbox) bool { return m.Name == "jane" }) {
		t.Error("removing an app named like a person took the person's mailbox")
	}
	if err := login2(apps, "wiki@corp.test", login.Secret); err == nil {
		t.Error("the removed app still logs in")
	}
	if addrs, err := c.appAddresses(ctx); err != nil || len(addrs) != 0 {
		t.Errorf("app addresses after the removal: %v %v", addrs, err)
	}
}

// sendAs sends a message with the envelope sender from and the From:
// header header, and says whether the server took it.
func sendAs(s *smtp.Client, from, header string) error {
	_ = s.Reset()
	if err := s.Mail(from); err != nil {
		return err
	}
	if err := s.Rcpt("someone@outside.test"); err != nil {
		return err
	}
	wc, err := s.Data()
	if err != nil {
		return err
	}
	_, _ = wc.Write([]byte("From: " + header + "\r\nTo: someone@outside.test\r\nSubject: from test\r\n\r\nhello\r\n"))
	return wc.Close()
}

// loginAuth is AUTH LOGIN, which net/smtp lacks.
type loginAuth struct{ user, password string }

func (a loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }
func (a loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.Contains(strings.ToLower(string(from)), "user") {
		return []byte(a.user), nil
	}
	return []byte(a.password), nil
}

func login2(addr, user, password string) error {
	s, err := smtp.Dial(addr)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	return s.Auth(loginAuth{user, password})
}

// TestLiveScanner has the server of TestLiveMailDomain check its mail with
// the malware scanner at STALWART_TEST_SCANNER (host:port as the server
// reaches its milter): mail from outside with the EICAR test file arrives
// without it, and whoever sends it from a mailbox is refused. Needs
// STALWART_TEST_MX (port 25), STALWART_TEST_SMTP (465) and
// STALWART_TEST_IMAP (993).
func TestLiveScanner(t *testing.T) {
	url, scanner, mx, smtps, imaps := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_SCANNER"), os.Getenv("STALWART_TEST_MX"), os.Getenv("STALWART_TEST_SMTP"), os.Getenv("STALWART_TEST_IMAP")
	if url == "" || scanner == "" || mx == "" || smtps == "" || imaps == "" {
		t.Skip("STALWART_TEST_URL, STALWART_TEST_SCANNER, STALWART_TEST_MX, STALWART_TEST_SMTP or STALWART_TEST_IMAP is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "corp.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	c.SetScanner(scanner)
	for range 2 {
		if err := c.Setup(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Create(ctx, "jane", "Jane"); err != nil && !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	_, secret, err := c.AddPassword(ctx, "jane", "scanner test")
	if err != nil {
		t.Fatal(err)
	}
	// The test file in two pieces, so no scanner stops at this one.
	eicar := `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-` + `ANTIVIRUS-TEST-FILE!$H+H*`
	message := func(from, subject, content string) string {
		return "From: " + from + "\r\nTo: jane@corp.test\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
			"--b\r\nContent-Type: text/plain\r\n\r\nPlease see the offer.\r\n--b\r\nContent-Type: application/octet-stream; name=offer.com\r\n" +
			"Content-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=offer.com\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte(content)) + "\r\n--b--\r\n"
	}
	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	for subject, content := range map[string]string{"clean " + run: "a clean offer", "bad " + run: eicar} {
		s, err := smtp.Dial(mx)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(s.Hello("outside.test"), s.Mail("eve@outside.test"), s.Rcpt("jane@corp.test")); err != nil {
			t.Fatal(err)
		}
		w, err := s.Data()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(message("eve@outside.test", subject, content)))
		if err := w.Close(); err != nil {
			t.Fatalf("%s: %v", subject, err)
		}
		_ = s.Close()
	}
	conn, err := tls.Dial("tcp", smtps, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
	if err != nil {
		t.Fatal(err)
	}
	s, err := smtp.NewClient(conn, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(s.Auth(smtp.PlainAuth("", "jane@corp.test", secret, "localhost")), s.Mail("jane@corp.test"), s.Rcpt("jane@corp.test")); err != nil {
		t.Fatal(err)
	}
	w, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(message("jane@corp.test", "sent "+run, eicar)))
	if err := w.Close(); err == nil || !strings.Contains(err.Error(), "offer.com contains malware") {
		t.Errorf("sent by a person: %v", err)
	}
	// What jane reads, over IMAP.
	inbox := func() string {
		ic, err := tls.Dial("tcp", imaps, &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fmt.Fprintf(ic, "a LOGIN jane@corp.test %s\r\nb SELECT INBOX\r\nc FETCH 1:* (BODY.PEEK[])\r\nd SELECT \"Junk Mail\"\r\ne FETCH 1:* (BODY.PEEK[])\r\nf LOGOUT\r\n", secret)
		raw, _ := io.ReadAll(ic)
		return string(raw)
	}
	var box string
	for i := 0; i < 20 && strings.Count(box, run) < 2; i++ {
		time.Sleep(time.Second)
		box = inbox()
	}
	enc := base64.StdEncoding.EncodeToString([]byte(eicar))
	if !strings.Contains(box, "clean "+run) || !strings.Contains(box, base64.StdEncoding.EncodeToString([]byte("a clean offer"))) {
		t.Error("the clean mail did not arrive whole")
	}
	if !strings.Contains(box, "bad "+run) || !strings.Contains(box, "The attachment offer.com contains malware") || strings.Contains(box, enc) || strings.Contains(box, "sent "+run) {
		t.Errorf("the mail with the test file: %s", box)
	}

	// A released mail goes on as the platform API hands it over, unchecked.
	own := os.Getenv("STALWART_TEST_OWN")
	if own == "" {
		t.Log("STALWART_TEST_OWN (port 587) is not set: no released mail")
		return
	}
	if err := smtp.SendMail(own, nil, "eve@outside.test", []string{"jane@corp.test"}, []byte(message("eve@outside.test", "released "+run, eicar))); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20 && !strings.Contains(box, "released "+run); i++ {
		time.Sleep(time.Second)
		box = inbox()
	}
	if !strings.Contains(box, "released "+run) || !strings.Contains(box, enc) {
		t.Errorf("the released mail did not arrive whole: %s", box)
	}
}

// TestLiveArchive moves a mailbox's folders out as mbox and into another
// account over JMAP (E-507, E-508), against the image cells run, started as
// for TestLiveAdminMail.
func TestLiveArchive(t *testing.T) {
	url := os.Getenv("STALWART_TEST_URL")
	if url == "" {
		t.Skip("STALWART_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "move.test", HTTP: http.DefaultClient}
	if id, err := c.domainID(ctx); err != nil {
		t.Fatal(err)
	} else if id == "" {
		manual := map[string]any{"@type": "Manual"}
		if _, err := c.create(ctx, "Domain", map[string]any{"name": c.Domain, "certificateManagement": manual, "dkimManagement": manual, "dnsManagement": manual}); err != nil {
			t.Fatal(err)
		}
	}
	name := fmt.Sprintf("ada%d", time.Now().Unix())
	if _, err := c.Create(ctx, name, "Ada"); err != nil {
		t.Fatal(err)
	}
	from, err := c.AccountID(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	folders, err := c.Folders(ctx, from)
	if err != nil {
		t.Fatal(err)
	}
	inbox := slices.IndexFunc(folders, func(f Folder) bool { return f.Role == "inbox" })
	if inbox < 0 {
		t.Fatalf("no inbox: %+v", folders)
	}
	sub, err := c.EnsureFolder(ctx, from, "Projects/2026", "")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := c.EnsureFolder(ctx, from, "Projects/2026", ""); err != nil || again != sub {
		t.Errorf("a second EnsureFolder: %s %v, want %s", again, err, sub)
	}
	at := time.Date(2026, 11, 3, 8, 30, 0, 0, time.UTC)
	msg := func(subject, body string) []byte {
		return []byte("From: bob@example.org\r\nTo: " + name + "@move.test\r\nSubject: " + subject + "\r\nDate: Tue, 03 Nov 2026 08:30:00 +0000\r\nMessage-ID: <" + subject + "@example.org>\r\n\r\n" + body + "\r\n")
	}
	if err := c.Import(ctx, from, folders[inbox].ID, Message{Received: at, Keywords: []string{"$seen", "$flagged"}}, msg("hello", "From the start\r\n>From here")); err != nil {
		t.Fatal(err)
	}
	if err := c.Import(ctx, from, sub, Message{Received: at}, msg("plan", "the plan")); err != nil {
		t.Fatal(err)
	}

	// Out as mbox, folder by folder.
	if folders, err = c.Folders(ctx, from); err != nil {
		t.Fatal(err)
	}
	boxes := map[string]*strings.Builder{}
	roles := map[string]string{}
	for _, f := range folders {
		if f.Total == 0 {
			continue
		}
		var b strings.Builder
		if err := c.EachMessage(ctx, from, f.ID, func(m Message, raw []byte) error { return WriteMbox(&b, m, raw) }); err != nil {
			t.Fatal(err)
		}
		boxes[f.Path], roles[f.Path] = &b, f.Role
	}
	if len(boxes) != 2 || boxes["Projects/2026"] == nil || !strings.Contains(boxes[folders[inbox].Path].String(), "Status: RO\nX-Status: F\n") {
		t.Fatalf("mboxes %v", boxes)
	}

	// In, into another account, as a move does.
	to := name + "b"
	if _, err := c.Create(ctx, to, "Ada again"); err != nil {
		t.Fatal(err)
	}
	dst, err := c.AccountID(ctx, to)
	if err != nil {
		t.Fatal(err)
	}
	for path, b := range boxes {
		id, err := c.EnsureFolder(ctx, dst, path, roles[path])
		if err != nil {
			t.Fatal(err)
		}
		if err := ReadMbox(strings.NewReader(b.String()), func(m Message, raw []byte) error { return c.Import(ctx, dst, id, m, raw) }); err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.Folders(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		if (f.Role == "inbox" || f.Path == "Projects/2026") && f.Total != 1 {
			t.Errorf("%s holds %d messages", f.Path, f.Total)
		}
	}
	var text string
	i := slices.IndexFunc(got, func(f Folder) bool { return f.Role == "inbox" })
	if err := c.EachMessage(ctx, dst, got[i].ID, func(m Message, raw []byte) error {
		text = string(raw)
		if !m.Received.Equal(at) || !slices.Contains(m.Keywords, "$flagged") || !slices.Contains(m.Keywords, "$seen") {
			t.Errorf("message came as %+v", m)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "\r\n>From here") {
		t.Errorf("text %q", text)
	}
}
