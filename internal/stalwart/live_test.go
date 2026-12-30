package stalwart

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/filescan"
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
	// An unnamed domain hides nobody's mail (E-797).
	unnamed := &Client{URL: url, Password: c.Password, HTTP: http.DefaultClient}
	if holds, err := unnamed.HoldsMail(ctx); err != nil || holds {
		t.Errorf("an empty server: %v %v", holds, err)
	}
	// The server takes the word of new mail as we write it, and keeps it so.
	if err := c.ensureNews(ctx); err != nil {
		t.Fatal(err)
	}
	c.settled = true
	if err := c.ensureNews(ctx); err != nil || !c.settled {
		t.Errorf("the word of new mail is set again: %v", err)
	}
	if _, err := c.Create(ctx, "held", "Held"); err != nil {
		t.Fatal(err)
	}
	if holds, err := unnamed.HoldsMail(ctx); err != nil || !holds {
		t.Errorf("a server with a mailbox: %v %v", holds, err)
	}
	if err := c.Remove(ctx, "held"); err != nil {
		t.Fatal(err)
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
	// The guide says how many one mailbox holds (docs/guide/mailboxes.md).
	for range 4 {
		if _, _, err := c.AddPassword(ctx, "jane", "test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := c.AddPassword(ctx, "jane", "test"); !errors.Is(err, ErrFull) {
		t.Errorf("a sixth password: %v", err)
	}
	// The tests after this one need room for theirs.
	if failed := c.RevokePasswords(ctx, "jane"); len(failed) > 0 {
		t.Error(failed)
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

// provider is a company's mail provider at port: it takes mail from who
// signs in as the relay does, and hands on what it took.
func provider(t *testing.T, port string) <-chan string {
	t.Helper()
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	took := make(chan string, 8)
	meet := func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		c, in := textproto.NewConn(conn), false
		for answer := "220 provider.test ESMTP"; c.PrintfLine("%s", answer) == nil; {
			line, err := c.ReadLine()
			if err != nil {
				return
			}
			words := strings.Fields(line + " .")
			switch strings.ToUpper(words[0]) {
			case "EHLO":
				answer = "250-provider.test\r\n250 AUTH PLAIN"
			case "AUTH":
				login, _ := base64.StdEncoding.DecodeString(words[len(words)-2])
				if answer, in = "535 5.7.8 who?", string(login) == "\x00cell\x00relaypw"; in {
					answer = "235 2.7.0 welcome"
				}
			case "MAIL":
				if answer = "250 2.1.0 go on"; !in {
					answer = "530 5.7.0 sign in first"
				}
			case "DATA":
				_ = c.PrintfLine("354 go on")
				mail, err := c.ReadDotBytes()
				if err != nil {
					return
				}
				took <- string(mail)
				answer = "250 2.0.0 taken"
			default:
				answer = "250 2.0.0 fine"
			}
		}
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go meet(conn)
		}
	}()
	return took
}

// greets waits until the server takes mail at addr. It binds a listener that
// Setup made only when it starts, as the operator has it do in a cell
// (E-1124): STALWART_TEST_RESTART is the command that starts it again.
func greets(t *testing.T, addr string) {
	t.Helper()
	for i := range 60 {
		s, err := smtp.Dial(addr)
		if err == nil {
			_ = s.Close()
			return
		}
		if i == 0 {
			if out, err := exec.Command("sh", "-c", os.Getenv("STALWART_TEST_RESTART")).CombinedOutput(); err != nil {
				t.Fatalf("the server does not start again: %v %s", err, out)
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("nobody greets at %s", addr)
}

// TestLiveAppMail gives an app a login of its own (E-341) on the server of
// TestLiveMailDomain, and relays its mail to a provider this test plays at
// STALWART_TEST_RELAY (host:port as the server reaches it).
// STALWART_TEST_APPS is the apps' port; STALWART_TEST_MX is port 25, if set.
func TestLiveAppMail(t *testing.T) {
	url, apps, relay := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_APPS"), os.Getenv("STALWART_TEST_RELAY")
	if url == "" || apps == "" || relay == "" {
		t.Skip("STALWART_TEST_URL, STALWART_TEST_APPS or STALWART_TEST_RELAY is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "corp.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	host, port, _ := net.SplitHostPort(relay)
	p, _ := strconv.Atoi(port)
	took := provider(t, port)
	c.SetRelay(&Relay{Host: host, Port: p, Username: "cell", Password: "relaypw"})
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	greets(t, apps)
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
	select {
	case mail := <-took:
		if !strings.Contains(mail, "Subject: "+subject) || !strings.Contains(mail, "From: wiki@corp.test") {
			t.Errorf("the relay got %s", mail)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the app's mail did not reach the relay")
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

// front starts the front of the cell's scanner on the ClamAV at clamd, for
// mail at port, and hands on what it tells the platform API.
func front(t *testing.T, clamd, port string) <-chan cell.ScanFind {
	t.Helper()
	finds := make(chan cell.ScanFind, 8)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var find cell.ScanFind
		if err := json.Unmarshal([]byte(r.FormValue("find")), &find); err != nil || r.URL.Path != "/v0/quarantine" {
			t.Errorf("a find at %s: %v", r.URL.Path, err)
		}
		finds <- find
		_, _ = w.Write([]byte(`{"kept": true}`))
	}))
	t.Cleanup(api.Close)
	state := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(state, []byte(`{"phase": "on", "armed": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := filescan.New(&filescan.Server{Clamd: clamd, Spool: t.TempDir(), State: state, API: api.URL, HTTP: api.Client(), Log: slog.New(slog.DiscardHandler)})
	for i := 0; ; i++ {
		if _, err := s.Version(t.Context()); err == nil {
			break
		} else if i == 60 {
			t.Fatalf("ClamAV does not answer: %v", err)
		}
		time.Sleep(time.Second)
	}
	go func() {
		if err := s.Listen(t.Context(), ":"+port, s.Milter); err != nil {
			t.Error(err)
		}
	}()
	return finds
}

// TestLiveScanner has the server of TestLiveMailDomain check its mail with
// the front of the cell's scanner, which this test runs at
// STALWART_TEST_SCANNER (host:port as the server reaches it) on the ClamAV at
// STALWART_TEST_CLAMD: mail from outside with the EICAR test file arrives
// without it, and whoever sends it from a mailbox is refused. Needs
// STALWART_TEST_MX (port 25), STALWART_TEST_SMTP (465), STALWART_TEST_IMAP
// (993) and STALWART_TEST_OWN (587, the cell's own services).
func TestLiveScanner(t *testing.T) {
	url, scanner, mx, smtps, imaps := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_SCANNER"), os.Getenv("STALWART_TEST_MX"), os.Getenv("STALWART_TEST_SMTP"), os.Getenv("STALWART_TEST_IMAP")
	clamd, own := os.Getenv("STALWART_TEST_CLAMD"), os.Getenv("STALWART_TEST_OWN")
	if url == "" || scanner == "" || mx == "" || smtps == "" || imaps == "" || clamd == "" || own == "" {
		t.Skip("STALWART_TEST_URL, _SCANNER, _CLAMD, _MX, _SMTP, _IMAP or _OWN is not set")
	}
	_, port, _ := net.SplitHostPort(scanner)
	finds := front(t, clamd, port)
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "corp.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	c.SetScanner(scanner)
	for range 2 {
		if err := c.Setup(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// The front goes with this test: no later mail waits for it.
	t.Cleanup(func() {
		var milters []map[string]any
		if err := c.list(ctx, "MtaMilter", nil, &milters); err != nil || len(milters) != 1 {
			t.Fatalf("one scanner: %v %v", milters, err)
		}
		_, err := c.set(ctx, "MtaMilter", map[string]any{"destroy": []any{milters[0]["id"]}})
		c.SetScanner("")
		c.settled = false
		if err := errors.Join(err, c.Setup(ctx)); err != nil {
			t.Error(err)
		}
	})
	greets(t, own)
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
	if !strings.Contains(box, "bad "+run) || !strings.Contains(box, "a virus in the attachment offer.com") || strings.Contains(box, enc) || strings.Contains(box, "sent "+run) {
		t.Errorf("the mail with the test file: %s", box)
	}

	// The platform API heard of both, with who sent it and what was in it.
	for _, want := range []cell.ScanFind{{From: "eve@outside.test", Subject: "bad " + run}, {From: "jane@corp.test", Subject: "sent " + run, Sent: true}} {
		select {
		case got := <-finds:
			if got.Kind != cell.ScanMail || got.From != want.From || got.Subject != want.Subject || got.Sent != want.Sent || !slices.Equal(got.To, []string{"jane@corp.test"}) || len(got.Files) != 1 || got.Files[0].Name != "offer.com" {
				t.Errorf("a find: %+v, want %+v", got, want)
			}
		default:
			t.Errorf("no find of %q", want.Subject)
		}
	}

	// A released mail goes on as the platform API hands it over, unchecked.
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
	// A move that goes on after a restart knows what it brought (E-631).
	for path, b := range boxes {
		held, err := c.Held(ctx, dst, got[slices.IndexFunc(got, func(f Folder) bool { return f.Path == path })].ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := ReadMbox(strings.NewReader(b.String()), func(m Message, raw []byte) error {
			if held[KeyOf(m, raw)] != 1 {
				t.Errorf("%s: %+v is not among the held %v", path, KeyOf(m, raw), held)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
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

// TestLiveShared has two people read a shared mailbox (E-573) on the
// server of TestLiveMailDomain, one of them send as it, and a third
// neither, and an app read and answer it by itself (E-985); then takes the
// access away again, and turns a person's mailbox into a shared one. Needs STALWART_TEST_MX (port 25),
// STALWART_TEST_SMTP (465) and STALWART_TEST_IMAP (993).
func TestLiveShared(t *testing.T) {
	url, mx, smtps, imaps := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_MX"), os.Getenv("STALWART_TEST_SMTP"), os.Getenv("STALWART_TEST_IMAP")
	if url == "" || mx == "" || smtps == "" || imaps == "" {
		t.Skip("STALWART_TEST_URL, STALWART_TEST_MX, STALWART_TEST_SMTP or STALWART_TEST_IMAP is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "corp.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"desk", "dora"} {
		if err := c.RemoveShared(ctx, n); err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	secret := map[string]string{}
	t.Cleanup(func() {
		for _, n := range []string{"ann", "bob", "cid"} {
			_ = c.Remove(ctx, n)
		}
	})
	for _, n := range []string{"ann", "bob", "cid"} {
		if _, err := c.Create(ctx, n, n); err != nil && !errors.Is(err, ErrExists) {
			t.Fatal(err)
		}
		if err := c.RevokePasswords(ctx, n)[n]; err != nil {
			t.Fatal(err)
		}
		_, s, err := c.AddPassword(ctx, n, "shared test")
		if err != nil {
			t.Fatal(err)
		}
		secret[n] = s
	}
	s, err := c.CreateShared(ctx, "desk", "Front desk")
	if err != nil || s.Address != "desk@corp.test" || len(s.Readers) != 0 {
		t.Fatalf("created %+v %v", s, err)
	}
	// Before the platform says who sends, nobody does (fail closed).
	if err := sendFrom(smtps, "ann", secret["ann"], "desk@corp.test"); err == nil {
		t.Error("a shared address sends before anyone may")
	}
	if err := c.SetShared(ctx, map[string]SharedAccess{"desk": {Readers: []string{"ann", "bob"}, Senders: []string{"ann", "cid"}}}); err != nil {
		t.Fatal(err)
	}
	if list, err := c.ListShared(ctx); err != nil || !slices.ContainsFunc(list, func(s Shared) bool { return s.Name == "desk" && slices.Equal(s.Readers, []string{"ann", "bob"}) }) {
		t.Fatalf("shared %+v %v", list, err)
	}
	if boxes, _ := c.List(ctx); slices.ContainsFunc(boxes, func(m Mailbox) bool { return m.Name == "desk" }) {
		t.Error("the shared mailbox is listed as a person's")
	}

	// Mail from outside lands in the shared mailbox.
	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	m, err := smtp.Dial(mx)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(m.Hello("outside.test"), m.Mail("eve@outside.test"), m.Rcpt("desk@corp.test")); err != nil {
		t.Fatal(err)
	}
	w, err := m.Data()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("From: eve@outside.test\r\nTo: desk@corp.test\r\nSubject: request " + run + "\r\n\r\nPlease call back.\r\n"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_ = m.Close()

	folder := SharedFolders + "/desk@corp.test/INBOX"
	imap := func(name, cmds string) string {
		ic, err := tls.Dial("tcp", imaps, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fmt.Fprintf(ic, "a LOGIN %s@corp.test %s\r\n%sz LOGOUT\r\n", name, secret[name], cmds)
		raw, _ := io.ReadAll(ic)
		return string(raw)
	}
	look := "b NAMESPACE\r\nc LIST \"\" \"*\"\r\nd MYRIGHTS \"" + folder + "\"\r\ne EXAMINE \"" + folder + "\"\r\nf SEARCH SUBJECT \"" + run + "\"\r\ng EXAMINE \"" + SharedFolders + "/desk@corp.test/Junk Mail\"\r\nh SEARCH SUBJECT \"" + run + "\"\r\n"
	var ann string
	for i := 0; i < 20; i++ {
		if ann = imap("ann", look); strings.Count(ann, "* SEARCH 1") > 0 {
			break
		}
		time.Sleep(time.Second)
	}
	t.Logf("ann over IMAP:\n%s", ann)
	if !strings.Contains(ann, `* NAMESPACE (("" "/")) (("Shared Folders" "/")) NIL`) || !strings.Contains(ann, `"`+folder+`"`) ||
		!strings.Contains(ann, `* MYRIGHTS "`+folder+`" lrswipkxtena`) || !strings.Contains(ann, "* SEARCH 1") {
		t.Errorf("ann does not read the shared mailbox:\n%s", ann)
	}
	if cid := imap("cid", look); strings.Contains(cid, "desk@corp.test") || !strings.Contains(cid, `* NAMESPACE (("" "/")) NIL NIL`) {
		t.Errorf("cid reads the shared mailbox:\n%s", cid)
	}

	// Only who may sends as it, in the envelope and the From header.
	for name, ok := range map[string]bool{"ann": true, "bob": false, "cid": false} {
		if err := sendFrom(smtps, name, secret[name], "desk@corp.test"); ok != (err == nil) {
			t.Errorf("%s sends as desk@: %v", name, err)
		}
	}
	if err := sendFrom(smtps, "ann", secret["ann"], "ann@corp.test"); err != nil {
		t.Errorf("ann sends as herself: %v", err)
	}
	// The operator's client, which never knows who sends, leaves the rule
	// the API keeps.
	op := &Client{URL: url, Password: c.Password, HTTP: http.DefaultClient}
	op.SetDomain("corp.test")
	if changed, err := op.ensureMailScripts(ctx); err != nil || changed {
		t.Errorf("the operator's pass changed the scripts: %v %v", changed, err)
	}
	if err := sendFrom(smtps, "ann", secret["ann"], "desk@corp.test"); err != nil {
		t.Errorf("ann sends as desk@ after the operator's pass: %v", err)
	}

	// The cell's apps log in with the person's token (E-446): the same.
	if host := os.Getenv("STALWART_TEST_ISSUER_HOST"); host != "" {
		token := tokenLogins(t, c, host)
		for name, reads := range map[string]bool{"ann": true, "cid": false} {
			got := imapToken(t, imaps, name, token(name), look)
			t.Logf("%s over IMAP with a token:\n%s", name, got)
			if !strings.Contains(got, "a OK") || reads != strings.Contains(got, "* SEARCH 1") {
				t.Errorf("%s with a token reads the shared mailbox: %v", name, !reads)
			}
		}
		for name, ok := range map[string]bool{"ann": true, "bob": false} {
			if err := sendToken(smtps, name, token(name), "desk@corp.test"); ok != (err == nil) {
				t.Errorf("%s with a token sends as desk@: %v", name, err)
			}
		}
	}

	// An app reads and answers it with the login it sends mail with (E-985),
	// and one that was not let in does neither.
	for _, app := range []string{"helpdesk", "notes"} {
		_ = c.RemoveApp(ctx, app)
		login, err := c.AppLogin(ctx, app, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.RemoveApp(ctx, app) })
		secret[app] = login.Secret
	}
	if err := c.SetShared(ctx, map[string]SharedAccess{"desk": {Readers: []string{"ann", "bob", "helpdesk"}, Senders: []string{"ann", "helpdesk"}}}); err != nil {
		t.Fatal(err)
	}
	for app, let := range map[string]bool{"helpdesk": true, "notes": false} {
		if got := imap(app, look); let != strings.Contains(got, "* SEARCH 1") {
			t.Errorf("the app %s reads the shared mailbox: %v\n%s", app, !let, got)
		}
		if err := sendFrom(smtps, app, secret[app], "desk@corp.test"); let != (err == nil) {
			t.Errorf("the app %s answers as desk@: %v", app, err)
		}
	}
	if list, err := c.ListShared(ctx); err != nil || !slices.ContainsFunc(list, func(s Shared) bool { return s.Name == "desk" && slices.Contains(s.Readers, "helpdesk") }) {
		t.Errorf("shared %+v %v", list, err)
	}

	// Taken away: neither ann nor the app reads or sends.
	if err := c.SetShared(ctx, map[string]SharedAccess{"desk": {Readers: []string{"bob"}}}); err != nil {
		t.Fatal(err)
	}
	if got := imap("helpdesk", look); strings.Contains(got, "* SEARCH 1") {
		t.Errorf("the app still reads the shared mailbox:\n%s", got)
	}
	if err := sendFrom(smtps, "helpdesk", secret["helpdesk"], "desk@corp.test"); err == nil {
		t.Error("the app still answers as desk@")
	}
	if got := imap("ann", look); strings.Contains(got, "desk@corp.test/INBOX\"\r\n") || strings.Contains(got, "* SEARCH 1") {
		t.Errorf("ann still reads the shared mailbox:\n%s", got)
	}
	if err := sendFrom(smtps, "ann", secret["ann"], "desk@corp.test"); err == nil {
		t.Error("ann still sends as desk@")
	}
	if got := imap("bob", look); !strings.Contains(got, "* SEARCH 1") {
		t.Errorf("bob lost the shared mailbox:\n%s", got)
	}

	// A person's mailbox becomes a shared one, with its mail and all its
	// addresses.
	if _, err := c.Create(ctx, "dora", "Dora"); err != nil && !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	dora, err := c.AccountID(ctx, "dora")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := c.EnsureFolder(ctx, dora, "Orders/2026", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Import(ctx, dora, sub, Message{Received: time.Now(), Keywords: []string{"$seen"}}, []byte("From: x@example.org\r\nTo: dora@corp.test\r\nSubject: order "+run+"\r\n\r\nbody\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := c.AddAliases(ctx, "dora", []string{"orders"}); err != nil {
		t.Fatal(err)
	}
	shared, err := c.ShareMailbox(ctx, "dora", "Orders")
	if err != nil || shared.Address != "dora@corp.test" || shared.Description != "Orders" {
		t.Fatalf("shared %+v %v", shared, err)
	}
	if boxes, _ := c.List(ctx); slices.ContainsFunc(boxes, func(m Mailbox) bool { return strings.HasPrefix(m.Name, "dora") }) {
		t.Errorf("the person's mailbox stays: %+v", boxes)
	}
	g, err := c.sharingGroup(ctx, "dora")
	if err != nil || g == nil {
		t.Fatal(g, err)
	}
	if len(g.Aliases) != 1 || g.Aliases["0"].Name != "orders" {
		t.Errorf("its other addresses after the move: %+v", g.Aliases)
	}
	folders, err := c.Folders(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(folders, func(f Folder) bool { return f.Path == "Orders/2026" }); i < 0 || folders[i].Total != 1 {
		t.Errorf("folders after the move: %+v", folders)
	}

	// Removed: bob loses it at once.
	for _, n := range []string{"desk", "dora"} {
		if err := c.RemoveShared(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	if got := imap("bob", look); strings.Contains(got, "desk@corp.test") {
		t.Errorf("bob still sees the removed shared mailbox:\n%s", got)
	}
}

// sendFrom logs in as name on the submission port and sends one message
// from address, in the envelope and the From header. The server takes
// five connections a second from one address.
func sendFrom(addr, name, password, from string) error {
	time.Sleep(250 * time.Millisecond)
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
	if err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(addr)
	s, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	if err := s.Auth(smtp.PlainAuth("", name+"@corp.test", password, host)); err != nil {
		return err
	}
	return sendAs(s, from, from)
}

// tokenLogins makes the server take access tokens of an issuer this test
// runs on host (as the server reaches this machine, such as
// host.docker.internal) and returns a token per person, as the cell's
// identity issues them to an app (E-446). The issuer goes again when the
// test ends.
func tokenLogins(t *testing.T, c *Client, host string) func(name string) string {
	t.Helper()
	ctx := context.Background()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	issuer := "https://" + host + ":" + port
	b64 := base64.RawURLEncoding.EncodeToString
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "jwks_uri": issuer + "/jwks", "authorization_endpoint": issuer + "/auth",
				"token_endpoint": issuer + "/token", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "k", "use": "sig", "alg": "RS256",
				"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}}})
		default:
			http.NotFound(w, r)
		}
	}))
	srv.Listener = ln
	srv.StartTLS()
	c.Issuer, c.Audience = issuer, "mail-test"
	if err := c.ensureDirectory(ctx); err != nil {
		t.Fatal(err)
	}
	var dirs []map[string]any
	if err := c.list(ctx, "Directory", nil, &dirs); err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d["description"] == directoryName {
			if _, err := c.set(ctx, "Directory", map[string]any{"update": map[string]any{d["id"].(string): map[string]any{"allowInvalidCerts": true}}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := c.action(ctx, "ReloadSettings"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.update(ctx, "Authentication", map[string]any{"directoryId": nil})
		for _, d := range dirs {
			if d["description"] == directoryName {
				_, _ = c.set(ctx, "Directory", map[string]any{"destroy": []string{d["id"].(string)}})
			}
		}
		_ = c.action(ctx, "ReloadSettings")
		srv.Close()
		c.Issuer = ""
	})
	return func(name string) string {
		head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "at+jwt", "kid": "k"})
		now := time.Now().Unix()
		claims, _ := json.Marshal(map[string]any{"iss": issuer, "aud": "mail-test", "sub": name, "preferred_username": name, "azp": "office",
			"iat": now, "exp": now + 300, "scope": "openid urn:ietf:params:oauth:scope:mail"})
		signed := b64(head) + "." + b64(claims)
		sum := sha256.Sum256([]byte(signed))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		return signed + "." + b64(sig)
	}
}

// imapToken logs in to IMAP with OAUTHBEARER (RFC 7628) and runs cmds.
func imapToken(t *testing.T, addr, name, token, cmds string) string {
	ic, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
	if err != nil {
		t.Fatal(err)
	}
	ir := base64.StdEncoding.EncodeToString([]byte("n,a=" + name + "@corp.test,\x01auth=Bearer " + token + "\x01\x01"))
	_, _ = fmt.Fprintf(ic, "a AUTHENTICATE OAUTHBEARER %s\r\n%sz LOGOUT\r\n", ir, cmds)
	raw, _ := io.ReadAll(ic)
	return string(raw)
}

// sendToken is sendFrom with an OAUTHBEARER login.
func sendToken(addr, name, token, from string) error {
	time.Sleep(250 * time.Millisecond)
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}) // the test server's own certificate
	if err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(addr)
	s, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	if err := s.Auth(bearerAuth{name + "@corp.test", token}); err != nil {
		return err
	}
	return sendAs(s, from, from)
}

// bearerAuth is AUTH OAUTHBEARER (RFC 7628), which net/smtp lacks.
type bearerAuth struct{ user, token string }

func (a bearerAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "OAUTHBEARER", []byte("n,a=" + a.user + ",\x01auth=Bearer " + a.token + "\x01\x01"), nil
}
func (a bearerAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return []byte("\x01"), nil
	}
	return nil, nil
}

// TestLiveLater: the two ways a cell on the move puts mail off (E-630),
// asked at port 25 as another mail server does: STALWART_TEST_SMTP25. It
// needs a mailbox jane@corp.test and no postmaster (TestLiveMailDomain
// leaves the server so).
func TestLiveLater(t *testing.T) {
	url, port := os.Getenv("STALWART_TEST_URL"), os.Getenv("STALWART_TEST_SMTP25")
	if url == "" || port == "" {
		t.Skip("STALWART_TEST_URL or STALWART_TEST_SMTP25 is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, SMTP: port, Password: os.Getenv("STALWART_TEST_PASSWORD"), Domain: "corp.test", Host: "mail.cell.test", HTTP: http.DefaultClient}
	rcpt := func(to string) int {
		t.Helper()
		time.Sleep(300 * time.Millisecond) // the server takes 5 connections a second from one address
		s, err := smtp.Dial(port)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close() //nolint:errcheck // a test
		if err := errors.Join(s.Hello("out.example.org"), s.Mail("a@out.example.org")); err != nil {
			t.Fatal(err)
		}
		var no *textproto.Error
		if err := s.Rcpt(to); errors.As(err, &no) {
			return no.Code
		} else if err != nil {
			t.Fatal(err)
		}
		return 250
	}
	for _, x := range []struct {
		later                   Later
		known, unknown, foreign int
	}{
		{LaterAll, 451, 451, 451},
		{LaterUnknown, 250, 451, 451},
		{LaterNone, 250, 550, 550},
	} {
		c.SetLater(x.later)
		if err := c.Setup(ctx); err != nil && !errors.Is(err, ErrNoCertificate) {
			t.Fatal(err)
		}
		if off, _ := c.PutsOff(ctx); off != (x.unknown == 451) {
			t.Errorf("later %d: puts off %v", x.later, off)
		}
		if a, b, d := rcpt("jane@corp.test"), rcpt("nobody@corp.test"), rcpt("x@example.net"); a != x.known || b != x.unknown || d != x.foreign {
			t.Errorf("later %d: known %d, unknown %d, foreign %d; want %d, %d, %d", x.later, a, b, d, x.known, x.unknown, x.foreign)
		}
	}
}
