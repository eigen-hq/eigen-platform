package filescan

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The parts of the milter protocol the mail server and the scanner use.
const (
	milterVersion = 6
	// What the scanner does to a message: change its headers and its body.
	milterActions = 0x10 | 0x02
	// Commands it neither needs nor answers: HELO, DATA, the end of the
	// headers (no such step), and no reply to the connection, the sender,
	// each recipient, header and piece of the body.
	milterSkips = 0x02 | 0x200 | 0x40 | 0x80 | 0x1000 | 0x4000 | 0x8000 | 0x80000
	// milterFrame is the largest frame: a piece of a body is 64 KiB, a
	// header may be longer.
	milterFrame = 1 << 20
)

// message is a mail on its way through the mail server.
type message struct {
	*file
	from    string
	to      []string
	subject string
	// login is who signed in to send it, empty for mail from outside.
	login string
	// headers is whether the line between headers and body is still to come.
	headers bool
}

// lead makes clamd take the spool file for a mail, whatever its first header.
const lead = "Received: from cell-scan\r\n"

// Milter checks the mail server's mail. Mail from outside with malware is
// delivered without its content, which the quarantine keeps: the recipient
// reads who wrote and that an admin can release it. Someone who sends
// malware is told so and sends nothing.
func (s *Server) Milter(ctx context.Context, c net.Conn) error {
	r := bufio.NewReader(c)
	skips := uint32(0)
	var m *message
	defer func() {
		if m != nil && m.file != nil {
			m.drop()
		}
	}()
	reply := func(skip uint32) error {
		if skips&skip != 0 {
			return nil
		}
		return frame(c, 'c', nil)
	}
	m = &message{headers: true}
	for {
		command, data, err := readFrame(r)
		if err != nil {
			return err
		}
		if (command == 'L' || command == 'B' || command == 'N' || command == 'E') && m.file == nil {
			if m.file, err = s.take(ctx, lead); err != nil {
				return err
			}
		}
		switch command {
		case 'O':
			if len(data) < 12 {
				return errors.New("milter: no options")
			}
			version, actions, offered := binary.BigEndian.Uint32(data), binary.BigEndian.Uint32(data[4:]), binary.BigEndian.Uint32(data[8:])
			skips = milterSkips & offered
			out := binary.BigEndian.AppendUint32(nil, min(version, milterVersion))
			out = binary.BigEndian.AppendUint32(out, milterActions&actions)
			err = frame(c, 'O', binary.BigEndian.AppendUint32(out, skips))
		case 'D':
			if f := strings.Split(string(data), "\x00"); len(f) > 0 && strings.HasPrefix(f[0], "M") {
				f[0] = f[0][1:]
				for i := 0; i+1 < len(f); i += 2 {
					if f[i] == "{auth_authen}" {
						m.login = f[i+1]
					}
				}
			}
		case 'C':
			err = reply(0x1000)
		case 'M':
			m.from = address(data)
			err = reply(0x4000)
		case 'R':
			m.to = append(m.to, address(data))
			err = reply(0x8000)
		case 'L':
			name, rest, _ := bytes.Cut(data, []byte{0})
			value := bytes.TrimSuffix(rest, []byte{0})
			if strings.EqualFold(string(name), "Subject") {
				subject, err := new(mime.WordDecoder).DecodeHeader(string(value))
				if err != nil {
					subject = string(value) // an unknown character set: as it came
				}
				m.subject = line(subject)
			}
			if _, err = fmt.Fprintf(m.file, "%s: %s\r\n", name, value); err == nil {
				err = reply(0x80)
			}
		case 'N':
			err = reply(0x40)
		case 'B':
			if err = m.body(data); err == nil {
				err = reply(0x80000)
			}
		case 'E':
			if err = m.body(data); err == nil {
				err = s.judge(ctx, c, m)
			}
			m.drop()
			m = &message{headers: true}
		case 'A':
			if m.file != nil {
				m.drop()
			}
			m = &message{headers: true}
		case 'Q':
			return nil
		case 'K':
		default:
			err = reply(0)
		}
		if err != nil {
			return err
		}
	}
}

// body adds a piece of the body, after the empty line that ends the headers.
func (m *message) body(data []byte) error {
	if m.headers {
		m.headers = false
		if _, err := io.WriteString(m.file, "\r\n"); err != nil {
			return err
		}
	}
	_, err := m.Write(data)
	return err
}

// judge checks a whole message and answers what becomes of it.
func (s *Server) judge(ctx context.Context, c net.Conn, m *message) error {
	threat, err := s.scan(ctx, m.file)
	if err == nil && threat == "" {
		return frame(c, 'a', nil)
	}
	var files []cell.ScannedFile
	var v verdict
	if err == nil {
		files, err = s.attachments(ctx, m.file, threat)
	}
	if err == nil {
		v, err = s.report(ctx, cell.ScanFind{Kind: cell.ScanMail, User: m.login, From: m.from, To: m.to, Subject: m.subject, Sent: m.login != "",
			Source: source(c), Size: m.size, Files: files}, m.file)
	}
	if err != nil {
		s.Log.Error("check a mail", "error", err)
		return refuse(c, "451 4.7.1 The malware check does not answer right now. Try again in a few minutes.")
	}
	what := "It"
	if n := names(files); n != "" {
		what = "The attachment " + n
	}
	switch {
	case v.Released:
		return frame(c, 'a', nil)
	case m.login != "":
		return refuse(c, "550 5.7.1 Not sent: "+ascii(what)+" contains malware ("+threat+"). An admin of your company can look at it under Malware protection.")
	case !v.Kept:
		return refuse(c, "550 5.7.1 "+ascii(what)+" contains malware ("+threat+").")
	}
	for _, h := range [][2]string{{"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "8bit"}, {"Content-Disposition", ""}, {"MIME-Version", "1.0"}} {
		if err := frame(c, 'm', binary.BigEndian.AppendUint32(nil, 1), []byte(h[0]+"\x00"+h[1]+"\x00")); err != nil {
			return err
		}
	}
	if err := frame(c, 'b', []byte(notice(m, files))); err != nil {
		return err
	}
	return frame(c, 'a', nil)
}

// notice is what the recipient reads in place of the message.
func notice(m *message, files []cell.ScannedFile) string {
	what := "Someone sent you a mail with a virus in it"
	if n := names(files); n != "" {
		what = "Someone sent you a mail with a virus in the attachment " + n
	}
	return fmt.Sprintf("%s. Your company's mail server held it back, so nothing happened.\r\n\r\n"+
		"From: %s\r\nSubject: %s\r\n\r\n"+
		"You do not have to do anything. Please do not ask for it to be sent again: it would be held back too.\r\n\r\n"+
		"Do you know the sender and were waiting for this? Then ask your company's admin. They find it in the console under Malware protection and can release it to you.\r\n\r\n"+
		"For technicians: %s\r\n",
		what, m.from, m.subject, files[0].Threat)
}

// names are the names of the files, "" for a mail without one.
func names(files []cell.ScannedFile) string {
	var out []string
	for _, f := range files {
		if f.Name != "" && !slices.Contains(out, f.Name) {
			out = append(out, f.Name)
		}
	}
	return strings.Join(out, ", ")
}

// refuse answers the sending side with an SMTP reply of one line.
func refuse(c net.Conn, text string) error {
	return frame(c, 'y', []byte(text), []byte{0})
}

// ascii keeps an SMTP reply to the characters it may have, and to those a
// mail server does not read as a format.
func ascii(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' || r == '%' {
			return '?'
		}
		return r
	}, s)
}

// address is the address of a MAIL or RCPT command, "<anna@example.com>".
func address(data []byte) string {
	a, _, _ := bytes.Cut(data, []byte{0})
	return line(strings.Trim(string(a), "<> "))
}

// readFrame is the next command with its data.
func readFrame(r *bufio.Reader) (byte, []byte, error) {
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return 0, nil, err
	}
	if n == 0 || n > milterFrame {
		return 0, nil, fmt.Errorf("milter: a frame of %d bytes", n)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	return data[0], data[1:], nil
}

func frame(w io.Writer, command byte, data ...[]byte) error {
	body := bytes.Join(data, nil)
	out := binary.BigEndian.AppendUint32(make([]byte, 0, len(body)+5), uint32(len(body)+1))
	_, err := w.Write(append(append(out, command), body...))
	return err
}
