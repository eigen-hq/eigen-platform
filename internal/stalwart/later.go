package stalwart

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

// Later is which mail from other servers a cell on the move answers "try
// again later" (E-630): the sender keeps it and tries again for days, so
// it reaches the server the address points to by then.
type Later int

const (
	// LaterNone: every address answers as it is.
	LaterNone Later = iota
	// LaterUnknown puts off only mail to addresses the server does not
	// have: a new cell's people may still be on their way.
	LaterUnknown
	// LaterAll puts off all of it: a cell after its final export.
	LaterAll
)

const (
	laterScript = "mail-pause"
	// laterCode (RFC 3463: system not accepting messages) tells the answer
	// of laterScript from the server's own limits and faults.
	laterCode  = "4.3.2"
	laterSieve = `require ["reject"];
reject "451 ` + laterCode + ` This server is moving: please try again later.";
`
)

// rcptScript is what runs at RCPT TO: noReplyScript, and before it
// laterScript for the mail l puts off. Only on port 25 without a login,
// where other servers deliver: people and the cell's services keep sending.
func rcptScript(l Later) rule {
	match := `{}`
	if l != LaterNone {
		cond := "local_port == 25 && is_empty(authenticated_as)"
		if l == LaterUnknown {
			cond += " && !is_local_address(rcpt)"
		}
		match = `{"0":{"if":"` + cond + `","then":"'` + laterScript + `'"}}`
	}
	return rule{"MtaStageRcpt", "script", `{"match":` + match + `,"else":"'` + noReplyScript + `'"}`}
}

// SetLater says which mail from other servers is put off; the next Setup
// makes it so.
func (c *Client) SetLater(l Later) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.later = l
}

// PutsOff knocks at the server as another mail server does and says
// whether it puts mail off. A rule the server does not follow lets mail in
// without a word, so what it does is asked, not what it was told.
func (c *Client) PutsOff(ctx context.Context) (bool, error) {
	u, err := url.Parse(c.URL)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", cmp.Or(c.SMTP, net.JoinHostPort(u.Hostname(), "25")))
	if err != nil {
		return false, err
	}
	defer conn.Close() //nolint:errcheck // read only, nothing to lose
	if d, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(d); err != nil {
			return false, err
		}
	}
	s, err := smtp.NewClient(conn, c.host())
	if err != nil {
		return false, err
	}
	if err := s.Hello(c.host()); err != nil {
		return false, err
	}
	if err := s.Mail(""); err != nil {
		return false, err
	}
	err = s.Rcpt(Postmaster + "@" + c.domain())
	var no *textproto.Error
	if errors.As(err, &no) && no.Code == 451 && strings.HasPrefix(no.Msg, laterCode) {
		return true, nil
	}
	return false, err
}
