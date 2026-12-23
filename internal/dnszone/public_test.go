package dnszone

import (
	"context"
	"errors"
	"net"
	"testing"
)

type publicDNS map[string][]string

func (p publicDNS) ask(key string) ([]string, error) {
	switch v, ok := p[key]; {
	case !ok:
		return nil, &net.DNSError{Err: "no such host", Name: key, IsNotFound: true}
	case v == nil:
		return nil, errors.New("no answer")
	default:
		return v, nil
	}
}
func (p publicDNS) LookupTXT(_ context.Context, n string) ([]string, error) { return p.ask("TXT " + n) }
func (p publicDNS) LookupAddr(_ context.Context, a string) ([]string, error) {
	return p.ask("PTR " + a)
}
func (p publicDNS) LookupHost(_ context.Context, n string) ([]string, error) { return p.ask("A " + n) }
func (p publicDNS) LookupMX(_ context.Context, n string) ([]*net.MX, error) {
	hosts, err := p.ask("MX " + n)
	var out []*net.MX
	for _, h := range hosts {
		out = append(out, &net.MX{Host: h})
	}
	return out, err
}

// What someone set by hand is set, and nobody is asked for it again.
func TestLook(t *testing.T) {
	at := publicDNS{
		"A wildcard-check.example.com":    {"203.0.113.5"},
		"A wiki.example.org":              {"198.51.100.9"},
		"A slow.example.org":              nil,
		"TXT example.com":                 {"v=spf1 include:mail.example.net ip4:203.0.113.5 -all"},
		"TXT _dmarc.example.com":          {"v=DMARC1; p=reject"},
		"TXT cell._domainkey.example.com": {"v=DKIM1;k=rsa;p=KEY"},
		"PTR 203.0.113.5":                 {"mail.example.com."},
		"MX example.com":                  {"mx.elsewhere.example."},
	}
	for _, c := range []struct{ typ, name, value, want string }{
		{"A", "*.example.com", "203.0.113.5", Set},
		{"AAAA", "*.example.com", "2001:db8::5", Hand},
		{"A", "wiki.example.org", "203.0.113.5", Hand},
		{"A", "gone.example.org", "203.0.113.5", Hand},
		{"A", "slow.example.org", "203.0.113.5", Unknown},
		{"TXT", "example.com", "v=spf1 ip4:203.0.113.5 -all", Set},
		{"TXT", "_dmarc.example.com", "v=DMARC1; p=quarantine", Set},
		{"TXT", "cell._domainkey.example.com", "v=DKIM1; k=rsa; p=KEY", Set},
		{"PTR", "203.0.113.5", "mail.example.com", Set},
		{"MX", "example.com", "10 mail.example.com", Hand},
	} {
		steps := []Step{{Record: Record{Type: c.typ, Name: c.name, Value: c.value}, State: Hand}}
		Look(context.Background(), at, steps)
		if steps[0].State != c.want {
			t.Errorf("%s %s: %s, want %s", c.typ, c.name, steps[0].State, c.want)
		}
	}

	// The A is enough, there or still to be set; an AAAA that leads elsewhere does harm.
	at["A both.example.org"] = []string{"203.0.113.5", "2001:db8::9"}
	pair := func(name string) []Step {
		return []Step{{Record: Record{Type: "A", Name: name, Value: "203.0.113.5"}, State: Hand}, {Record: Record{Type: "AAAA", Name: name, Value: "2001:db8::5"}, State: Hand}}
	}
	for name, want := range map[string]string{"*.example.com": Spare, "both.example.org": Hand, "gone.example.org": Spare} {
		steps := pair(name)
		if Look(context.Background(), at, steps); steps[1].State != want {
			t.Errorf("AAAA %s: %s, want %s", name, steps[1].State, want)
		}
	}
}
