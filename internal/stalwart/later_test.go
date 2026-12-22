package stalwart

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
)

// Only the answer of the pause proves it: the server's own limits answer
// 4xx too while mail still comes in.
func TestPutsOffTellsOurAnswer(t *testing.T) {
	for answer, want := range map[string]bool{
		"451 4.3.2 This server is moving: please try again later.": true,
		"452 4.4.5 Rate limit exceeded, try again later.":          false,
		"451 4.7.1 Greylisted.":                                    false,
		"250 2.1.5 OK":                                             false,
		"550 5.1.2 Mailbox does not exist.":                        false,
	} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			defer conn.Close() //nolint:errcheck // a test's end
			say := func(line string) { _, _ = fmt.Fprint(conn, line+"\r\n") }
			say("220 mail ESMTP")
			for in := bufio.NewScanner(conn); in.Scan(); {
				if strings.HasPrefix(in.Text(), "RCPT") {
					say(answer)
				} else {
					say("250 2.0.0 OK")
				}
			}
		}()
		c := &Client{URL: "http://127.0.0.1", SMTP: l.Addr().String()}
		if got, _ := c.PutsOff(t.Context()); got != want {
			t.Errorf("%q: puts off %v, want %v", answer, got, want)
		}
		_ = l.Close()
	}
}
