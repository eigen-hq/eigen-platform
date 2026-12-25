package api

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

// Where a company's mail is today (E-680), read from the mail servers its
// domain names in DNS: the setup then says that it stays there, and fills
// in the server the cell can send through.

type mailAt struct {
	// At is who keeps the mailboxes, by name where known, else the server.
	At string `json:"at"`
	// Server and Port to send through with the mailbox's own login; absent
	// where not known.
	Server string `json:"server,omitempty"`
	Port   int    `json:"port,omitempty"`
	// Note is what to know before using it.
	Note string `json:"note,omitempty" said:"platform"`
}

// mailHosts are display names and send servers by where a domain's mail
// servers live. Servers and ports as Thunderbird's list has them
// (github.com/thunderbird/autoconfig, read 2026-12-22), IONOS by its own
// help pages.
var mailHosts = []struct {
	under []string
	at    mailAt
}{
	{[]string{"google.com", "googlemail.com"}, mailAt{"Google", "smtp.gmail.com", 465, "Google takes an app password here, not your usual one."}},
	{[]string{"outlook.com", "mx.microsoft"}, mailAt{"Microsoft 365", "smtp.office365.com", 587, "Microsoft switches this way of sending off by default from the end of January 2027. Another mailbox lasts longer."}},
	{[]string{"ionos.de", "ionos.com", "kundenserver.de"}, mailAt{"IONOS", "smtp.ionos.de", 465, ""}},
	{[]string{"rzone.de"}, mailAt{"STRATO", "smtp.strato.de", 465, ""}},
	{[]string{"your-server.de"}, mailAt{"Hetzner", "mail.your-server.de", 465, ""}},
	{[]string{"gmx.net"}, mailAt{"GMX", "mail.gmx.net", 465, "GMX sends for others only after you allow it in its settings, under POP3 and IMAP."}},
	{[]string{"web.de"}, mailAt{"WEB.DE", "smtp.web.de", 465, "WEB.DE sends for others only after you allow it in its settings, under POP3 and IMAP."}},
	{[]string{"zoho.eu"}, mailAt{"Zoho", "smtp.zoho.eu", 465, ""}},
	{[]string{"zoho.com"}, mailAt{"Zoho", "smtp.zoho.com", 465, ""}},
	{[]string{"ovh.net"}, mailAt{"OVHcloud", "ssl0.ovh.net", 465, ""}},
	{[]string{"posteo.de"}, mailAt{"Posteo", "posteo.de", 465, ""}},
	{[]string{"gandi.net"}, mailAt{"Gandi", "mail.gandi.net", 465, ""}},
}

// mailLooks keeps what DNS said, since the console reads the setup every
// few seconds.
type mailLooks struct {
	mu sync.Mutex
	at map[string]mailLook
}

type mailLook struct {
	found *mailAt
	until time.Time
}

// mailAtOf is where the mail of an address is; nil when DNS does not say.
func (s *Server) mailAtOf(ctx context.Context, email string) *mailAt {
	_, domain, ok := strings.Cut(strings.ToLower(email), "@")
	if !ok || domain == "" {
		return nil
	}
	s.mailLooks.mu.Lock()
	l, known := s.mailLooks.at[domain]
	s.mailLooks.mu.Unlock()
	if known && s.now().Before(l.until) {
		return l.found
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	l = mailLook{until: s.now().Add(5 * time.Minute)}
	if dns, err := s.publicDNS(ctx); err == nil {
		if mxs, err := dns.LookupMX(ctx, domain); err == nil {
			if l.found = mailAtHosts(mxs); l.found != nil {
				l.until = s.now().Add(time.Hour)
			}
		}
	}
	s.mailLooks.mu.Lock()
	defer s.mailLooks.mu.Unlock()
	if s.mailLooks.at == nil || len(s.mailLooks.at) > 100 {
		s.mailLooks.at = map[string]mailLook{}
	}
	s.mailLooks.at[domain] = l
	return l.found
}

func mailAtHosts(mxs []*net.MX) *mailAt {
	for _, mx := range mxs {
		host := strings.TrimSuffix(strings.ToLower(mx.Host), ".")
		if host == "" {
			continue
		}
		for _, h := range mailHosts {
			if slices.ContainsFunc(h.under, func(d string) bool { return host == d || strings.HasSuffix(host, "."+d) }) {
				at := h.at
				return &at
			}
		}
		return &mailAt{At: host}
	}
	return nil
}
