package cell

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/smtp"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// The own mail server opens to mail apps only when the read says that
// nobody waits for their mail passwords to be revoked (E-215).
func TestMailClosed(t *testing.T) {
	held := func(names string) *corev1.Secret {
		return &corev1.Secret{Data: map[string][]byte{MailRevokeNames: []byte(names)}}
	}
	for _, c := range []struct {
		what   string
		sec    *corev1.Secret
		err    error
		closed bool
		fails  bool
	}{
		{"gone", &corev1.Secret{}, apierrors.NewNotFound(schema.GroupResource{Resource: "secrets"}, MailRevoke), false, false},
		{"emptied", &corev1.Secret{}, nil, false, false},
		{"nobody", held("[]"), nil, false, false},
		{"one", held(`["bob"]`), nil, true, false},
		{"a name with a space", held(`["eve carol"]`), nil, true, false},
		{"not JSON", held("bob\ncarol"), nil, true, true},
		{"null", held("null"), nil, true, true},
		{"empty value", held(""), nil, true, true},
		{"not an array", held(`"bob"`), nil, true, true},
		{"an object", held(`{"bob":true}`), nil, true, true},
		{"not strings", held(`[1]`), nil, true, true},
		{"a null name", held(`["bob",null]`), nil, true, true},
		{"an empty name", held(`[""]`), nil, true, true},
		{"unreadable", &corev1.Secret{}, errors.New("connection refused"), true, true},
		{"forbidden", &corev1.Secret{}, apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, MailRevoke, errors.New("no")), true, true},
	} {
		closed, err := MailClosed(c.sec, c.err)
		if closed != c.closed || (err != nil) != c.fails {
			t.Errorf("%s: closed %v, error %v", c.what, closed, err)
		}
	}
	if names, err := MailRevokeHeld(held(`["eve carol","bob"]`)); err != nil || len(names) != 2 || names[0] != "eve carol" {
		t.Errorf("held: %q %v", names, err)
	}
}

// TestMailGreeting: the client greets with the sender's domain.
func TestMailGreeting(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	got := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			got <- err.Error()
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = conn.Write([]byte("220 test\r\n"))
		line, _ := bufio.NewReader(conn).ReadString('\n')
		got <- strings.TrimSpace(line)
		_, _ = conn.Write([]byte("250 test\r\n"))
	}()
	port := l.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := Mail{Host: "127.0.0.1", Port: port, From: "cell@cell.example.com"}
	if _, err := m.Dial(ctx); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("Dial without STARTTLS: %v, want its error", err)
	}
	if line := <-got; line != "EHLO cell.example.com" {
		t.Errorf("greeting %q, want EHLO cell.example.com", line)
	}
}

// One address the server refuses keeps nobody else from the mail (E-1054): the
// error names it, and only when nobody has the mail it counts as not sent.
func TestSendSkipsRefused(t *testing.T) {
	// A server that knows ann and bob, puts eve off, and drops who comes with
	// "gone" in the middle.
	send := func(to ...string) (got string, err error) {
		ours, theirs := net.Pipe()
		mail := make(chan string, 1)
		go func() {
			defer func() { _ = theirs.Close(); close(mail) }()
			in := bufio.NewReader(theirs)
			say := func(s string) { _, _ = theirs.Write([]byte(s + "\r\n")) }
			say("220 mail")
			for {
				line, err := in.ReadString('\n')
				switch {
				case err != nil:
					return
				case strings.HasPrefix(line, "RCPT") && strings.Contains(line, "gone@"):
					return
				case strings.HasPrefix(line, "RCPT") && strings.Contains(line, "eve@"):
					say("451 4.7.1 try later")
				case strings.HasPrefix(line, "RCPT") && !strings.Contains(line, "ann@") && !strings.Contains(line, "bob@"):
					say("550 5.1.1 unknown user")
				case strings.HasPrefix(line, "DATA"):
					say("354 go on")
					var text strings.Builder
					for line != ".\r\n" {
						if line, err = in.ReadString('\n'); err != nil {
							return
						}
						text.WriteString(line)
					}
					say("250 taken")
					mail <- text.String()
					// It hangs up instead of saying goodbye: it has the mail.
					return
				default:
					say("250 ok")
				}
			}
		}()
		c, err := smtp.NewClient(ours, "mail")
		if err != nil {
			t.Fatal(err)
		}
		err = handOver(c, "cell@example.org", to, "Subject: s\r\n\r\nb\r\n")
		_ = c.Close()
		return <-mail, err
	}
	if got, err := send("ann@example.org", "bob@example.org"); err != nil || !strings.Contains(got, "Subject: s") {
		t.Fatalf("%q %v", got, err)
	}
	got, err := send("old@example.org", "ann@example.org", "eve@example.org")
	refused := (*Refused)(nil)
	if !errors.As(err, &refused) || len(refused.By) != 2 || refused.Nobody || Reached(err) != nil || got == "" ||
		err.Error() != "recipient eve@example.org: 451 \"4.7.1 try later\"; recipient old@example.org: 550 \"5.1.1 unknown user\"" {
		t.Fatalf("one refused: %q %v", got, err)
	}
	if got, err := send("old@example.org"); !errors.As(err, &refused) || !refused.Nobody || Reached(err) == nil || got != "" {
		t.Fatalf("all refused: %q %v", got, err)
	}
	if got, err := send("ann@example.org", "gone@example.org"); Reached(err) == nil || got != "" {
		t.Fatalf("the server went away: %q %v", got, err)
	}
}
