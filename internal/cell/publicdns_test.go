package cell

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/miekg/dns"
)

// Public DNS is asked, not the cluster's: a resolver that fails leaves the
// question to the next, one that knows no such record ends it (E-635).
func TestPublicDNS(t *testing.T) {
	serve := func(h dns.HandlerFunc) string {
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := &dns.Server{PacketConn: pc, Handler: h}
		go func() { _ = srv.ActivateAndServe() }()
		t.Cleanup(func() { _ = srv.Shutdown() })
		return pc.LocalAddr().String()
	}
	broken := serve(func(w dns.ResponseWriter, q *dns.Msg) {
		_ = w.WriteMsg(new(dns.Msg).SetRcode(q, dns.RcodeServerFailure))
	})
	good := serve(func(w dns.ResponseWriter, q *dns.Msg) {
		m := new(dns.Msg).SetReply(q)
		m.RecursionAvailable = true
		for _, s := range []string{`example.com. 60 IN MX 10 mail.example.com.`, `example.com. 60 IN TXT "v=spf1 -all"`, `example.com. 60 IN A 192.0.2.1`} {
			rr, err := dns.NewRR(s)
			if err == nil && rr.Header().Name == q.Question[0].Name && rr.Header().Rrtype == q.Question[0].Qtype {
				m.Answer = append(m.Answer, rr)
			}
		}
		_ = w.WriteMsg(m)
	})
	ctx := context.Background()
	cfg := Config{PublicResolvers: []string{broken, good}}
	p := cfg.PublicDNS()
	if mx, err := p.LookupMX(ctx, "example.com"); err != nil || len(mx) != 1 || mx[0].Host != "mail.example.com." {
		t.Errorf("MX: %v %v", mx, err)
	}
	if txt, err := p.LookupTXT(ctx, "example.com"); err != nil || len(txt) != 1 || txt[0] != "v=spf1 -all" {
		t.Errorf("TXT: %v %v", txt, err)
	}
	if at, err := cfg.PublicAddrs(ctx, "example.com"); err != nil || len(at) != 1 || at[0].String() != "192.0.2.1" {
		t.Errorf("addresses: %v %v", at, err)
	}
	var dnsErr *net.DNSError
	if _, err := p.LookupTXT(ctx, "none.example.com"); !errors.As(err, &dnsErr) || !dnsErr.IsNotFound {
		t.Errorf("no record: %v", err)
	}
	if at, err := cfg.PublicAddrs(ctx, "none.example.com"); err != nil || len(at) != 0 {
		t.Errorf("no address: %v %v", at, err)
	}
	if _, err := (Config{PublicResolvers: []string{broken}}).PublicDNS().LookupMX(ctx, "example.com"); err == nil || errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		t.Errorf("no resolver answers: %v", err)
	}
}
