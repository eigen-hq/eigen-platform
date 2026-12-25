package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"
)

// Mail is one the cell sent.
type Mail struct {
	At      time.Time `json:"at"`
	To      []string  `json:"to"`
	Subject string    `json:"subject"`
	Text    string    `json:"text"`
	HTML    string    `json:"html"`
}

// mailbox is the mail server of a provider: it takes every mail from whoever
// signs in, except with a password that holds "wrong".
type mailbox struct {
	mu   sync.Mutex
	kept []Mail
}

// list answers the mails to ?to=, the newest last.
func (b *mailbox) list(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []Mail{}
	for _, m := range b.kept {
		if to := r.FormValue("to"); to == "" || slices.Contains(m.To, strings.ToLower(to)) {
			out = append(out, m)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (b *mailbox) clear(http.ResponseWriter, *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.kept = nil
}

// serve speaks SMTP on one connection; with secure it offers STARTTLS.
func (b *mailbox) serve(c net.Conn, secure *tls.Config) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
	line := func() (string, bool) {
		_ = c.SetReadDeadline(time.Now().Add(time.Minute))
		s, err := r.ReadString('\n')
		return strings.TrimRight(s, "\r\n"), err == nil
	}
	login := func(password string) {
		if strings.Contains(password, "wrong") {
			say("535 5.7.8 Authentication credentials invalid")
			return
		}
		say("235 2.7.0 ok")
	}
	plain := func(s string) string {
		p, _ := base64.StdEncoding.DecodeString(s)
		return string(p[bytes.LastIndexByte(p, 0)+1:])
	}
	var to []string
	say("220 smtp.provider.example ESMTP")
	for {
		l, ok := line()
		if !ok {
			return
		}
		verb, rest, _ := strings.Cut(l, " ")
		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			say("250-smtp.provider.example")
			if secure != nil {
				say("250-STARTTLS")
			}
			say("250-AUTH PLAIN LOGIN")
			say("250 8BITMIME")
		case "STARTTLS":
			say("220 go ahead")
			c = tls.Server(c, secure)
			r, secure = bufio.NewReader(c), nil
		case "AUTH":
			how, first, given := strings.Cut(rest, " ")
			if strings.EqualFold(how, "PLAIN") {
				if !given {
					say("334 ")
					first, _ = line()
				}
				login(plain(first))
				continue
			}
			if !given {
				say("334 VXNlcm5hbWU6")
				_, _ = line()
			}
			say("334 UGFzc3dvcmQ6")
			p, _ := line()
			login(plain(p))
		case "RCPT":
			_, address, _ := strings.Cut(rest, "<")
			address, _, _ = strings.Cut(address, ">")
			to = append(to, strings.ToLower(address))
			say("250 ok")
		case "DATA":
			say("354 go ahead")
			var raw strings.Builder
			for {
				l, ok := line()
				if !ok {
					return
				}
				if l == "." {
					break
				}
				raw.WriteString(strings.TrimPrefix(l, ".") + "\r\n")
			}
			b.keep(to, raw.String())
			to = nil
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (b *mailbox) keep(to []string, raw string) {
	m := Mail{At: time.Now().UTC(), To: to, Text: raw}
	if msg, err := mail.ReadMessage(strings.NewReader(raw)); err == nil {
		m.Subject, _ = new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
		m.Text = ""
		m.read(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Body)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.kept = append(b.kept, m)
}

// read takes the text and the page out of a mail or of a part of one.
func (m *Mail) read(kind, encoding string, body io.Reader) {
	t, params, err := mime.ParseMediaType(kind)
	if err != nil {
		t = "text/plain"
	}
	if strings.HasPrefix(t, "multipart/") {
		for parts := multipart.NewReader(body, params["boundary"]); ; {
			p, err := parts.NextRawPart()
			if err != nil {
				return
			}
			m.read(p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p)
		}
	}
	switch strings.ToLower(encoding) {
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	}
	data, _ := io.ReadAll(body)
	switch t {
	case "text/plain":
		m.Text += string(data)
	case "text/html":
		m.HTML += string(data)
	}
}
