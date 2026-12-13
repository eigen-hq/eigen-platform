package names

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// RFC2136 is the zone on any DNS server that takes dynamic updates
// (RFC 2136) signed with a TSIG key (RFC 8945): BIND, Knot, PowerDNS or a
// hosted DNS that speaks the standard. No provider's own API (E-439).
// All reads the zone by a zone transfer (AXFR, RFC 5936) with the same key,
// and a record set belongs to the cell whose label ends its name.
type RFC2136 struct {
	// Server is the zone's primary, host:port.
	Server string
	Zone   string
	// Key is the TSIG key as nsupdate -y takes it: [algorithm:]name:secret,
	// the secret in base64; the algorithm defaults to hmac-sha256.
	Key     string
	Timeout time.Duration
}

var tsigAlgorithms = map[string]bool{dns.HmacSHA1: true, dns.HmacSHA224: true, dns.HmacSHA256: true, dns.HmacSHA384: true, dns.HmacSHA512: true}

// ParseKey splits a TSIG key in nsupdate's form into its algorithm and name
// (both canonical) and its base64 secret.
func ParseKey(key string) (alg, name, secret string, err error) {
	parts := strings.Split(key, ":")
	alg = dns.HmacSHA256
	switch len(parts) {
	case 2:
	case 3:
		alg = dns.CanonicalName(parts[0])
		parts = parts[1:]
	default:
		return "", "", "", fmt.Errorf("the DNS key is not [algorithm:]name:secret")
	}
	if !tsigAlgorithms[alg] {
		return "", "", "", fmt.Errorf("the DNS key's algorithm %q is not one of hmac-sha1, -sha224, -sha256, -sha384, -sha512", strings.TrimSuffix(alg, "."))
	}
	if _, err := base64.StdEncoding.DecodeString(parts[1]); err != nil || parts[0] == "" || parts[1] == "" {
		return "", "", "", fmt.Errorf("the DNS key needs a name and a base64 secret")
	}
	return alg, dns.CanonicalName(parts[0]), parts[1], nil
}

func (d *RFC2136) Get(ctx context.Context, name, typ string) ([]string, error) {
	t, err := rrType(typ)
	if err != nil {
		return nil, err
	}
	m := new(dns.Msg)
	m.SetQuestion(d.fqdn(name), t)
	m.RecursionDesired = false
	r, err := d.exchange(ctx, m)
	if err != nil {
		return nil, err
	}
	var values []string
	for _, rr := range r.Answer {
		if h := rr.Header(); h.Rrtype == t && strings.EqualFold(h.Name, d.fqdn(name)) {
			values = append(values, strings.TrimPrefix(rr.String(), h.String()))
		}
	}
	return values, nil
}

// Set replaces the record set in one update; the cell is the label that
// ends the name, so it needs no mark of its own.
func (d *RFC2136) Set(ctx context.Context, _, name, typ string, values []string, ttl int) error {
	t, err := rrType(typ)
	if err != nil {
		return err
	}
	rrs := make([]dns.RR, len(values))
	for i, v := range values {
		if rrs[i], err = dns.NewRR(fmt.Sprintf("%s %d IN %s %s", d.fqdn(name), ttl, typ, v)); err != nil {
			return fmt.Errorf("record %s %s %s: %w", name, typ, v, err)
		}
	}
	m := new(dns.Msg)
	m.SetUpdate(dns.Fqdn(d.Zone))
	if name != "" {
		m.RemoveRRset([]dns.RR{&dns.ANY{Hdr: dns.RR_Header{Name: d.fqdn(name), Rrtype: t}}})
		m.Insert(rrs)
	} else {
		// A server keeps the apex's NS set when the set is deleted (RFC 2136
		// 3.4.2.3) and its last NS record: add the new records first, then
		// remove the old ones that are not among them, one by one.
		old, err := d.Get(ctx, name, typ)
		if err != nil {
			return err
		}
		m.Insert(rrs)
		var gone []dns.RR
		for _, v := range old {
			rr, err := dns.NewRR(fmt.Sprintf("%s %d IN %s %s", d.fqdn(name), ttl, typ, v))
			if err != nil {
				return fmt.Errorf("record %s %s %s: %w", name, typ, v, err)
			}
			if !slices.ContainsFunc(rrs, func(n dns.RR) bool { return dns.IsDuplicate(n, rr) }) {
				gone = append(gone, rr)
			}
		}
		m.Remove(gone)
	}
	_, err = d.exchange(ctx, m)
	return err
}

func (d *RFC2136) Delete(ctx context.Context, name, typ string) error {
	t, err := rrType(typ)
	if err != nil {
		return err
	}
	m := new(dns.Msg)
	m.SetUpdate(dns.Fqdn(d.Zone))
	m.RemoveRRset([]dns.RR{&dns.ANY{Hdr: dns.RR_Header{Name: d.fqdn(name), Rrtype: t}}})
	_, err = d.exchange(ctx, m)
	return err
}

// All returns the zone's record sets of a type.
// ponytail: one zone transfer per call; a zone with thousands of cells
// would want an index of its own.
func (d *RFC2136) All(_ context.Context, typ string) (map[string][]string, error) {
	t, err := rrType(typ)
	if err != nil {
		return nil, err
	}
	alg, key, secret, err := ParseKey(d.Key)
	if err != nil {
		return nil, err
	}
	m := new(dns.Msg)
	m.SetAxfr(dns.Fqdn(d.Zone))
	m.SetTsig(key, alg, 300, time.Now().Unix())
	tr := &dns.Transfer{TsigSecret: map[string]string{key: secret}, DialTimeout: d.timeout(), ReadTimeout: d.timeout(), WriteTimeout: d.timeout()}
	envs, err := tr.In(m, d.Server)
	if err != nil {
		return nil, fmt.Errorf("zone transfer of %s: %w", d.Zone, err)
	}
	suffix := "." + dns.Fqdn(d.Zone)
	all := map[string][]string{}
	for env := range envs {
		if env.Error != nil {
			return nil, fmt.Errorf("zone transfer of %s: %w", d.Zone, env.Error)
		}
		for _, rr := range env.RR {
			if h := rr.Header(); h.Rrtype == t {
				n := strings.TrimSuffix(strings.ToLower(h.Name), suffix)
				all[n] = append(all[n], strings.TrimPrefix(rr.String(), h.String()))
			}
		}
	}
	return all, nil
}

// Records returns the records of type t at the absolute name fqdn as the
// zone's primary holds them, and a CNAME there, which keeps every other
// type off the name (RFC 1034 3.6.2). No recursion: the primary's own
// answer, never a cache's.
func (d *RFC2136) Records(ctx context.Context, fqdn string, t uint16) (rrs []dns.RR, cname dns.RR, err error) {
	m := new(dns.Msg)
	m.SetQuestion(dns.CanonicalName(fqdn), t)
	m.RecursionDesired = false
	r, err := d.exchange(ctx, m)
	if err != nil {
		return nil, nil, err
	}
	for _, rr := range r.Answer {
		h := rr.Header()
		if !strings.EqualFold(h.Name, dns.CanonicalName(fqdn)) {
			continue
		}
		switch h.Rrtype {
		case t:
			rrs = append(rrs, rr)
		case dns.TypeCNAME:
			cname = rr
		}
	}
	return rrs, cname, nil
}

// Change removes and adds single records in one signed update: whole
// record sets stay untouched, so a company's other records at a name stay.
func (d *RFC2136) Change(ctx context.Context, remove, add []dns.RR) error {
	m := new(dns.Msg)
	m.SetUpdate(dns.Fqdn(d.Zone))
	m.Remove(remove)
	m.Insert(add)
	_, err := d.exchange(ctx, m)
	return err
}

// exchange sends a signed message over TCP and fails on any answer but
// success; a name that does not exist is an empty answer.
func (d *RFC2136) exchange(ctx context.Context, m *dns.Msg) (*dns.Msg, error) {
	alg, key, secret, err := ParseKey(d.Key)
	if err != nil {
		return nil, err
	}
	m.SetTsig(key, alg, 300, time.Now().Unix())
	c := &dns.Client{Net: "tcp", Timeout: d.timeout(), TsigSecret: map[string]string{key: secret}}
	r, _, err := c.ExchangeContext(ctx, m, d.Server)
	if err != nil {
		return nil, fmt.Errorf("DNS %s at %s: %w", dns.OpcodeToString[m.Opcode], d.Server, err)
	}
	missing := m.Opcode == dns.OpcodeQuery && r.Rcode == dns.RcodeNameError
	if r.Rcode != dns.RcodeSuccess && !missing {
		return nil, fmt.Errorf("DNS %s at %s: %s", dns.OpcodeToString[m.Opcode], d.Server, dns.RcodeToString[r.Rcode])
	}
	return r, nil
}

// fqdn is the name below the zone; "" is the zone's apex.
func (d *RFC2136) fqdn(name string) string {
	if name == "" {
		return dns.CanonicalName(d.Zone)
	}
	return dns.CanonicalName(name + "." + d.Zone)
}

func (d *RFC2136) timeout() time.Duration {
	if d.Timeout == 0 {
		return 20 * time.Second
	}
	return d.Timeout
}

func rrType(typ string) (uint16, error) {
	t, ok := dns.StringToType[typ]
	if !ok {
		return 0, fmt.Errorf("unknown record type %q", typ)
	}
	return t, nil
}
