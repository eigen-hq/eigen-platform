package names

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// zoneServer is a primary that takes signed updates and transfers, as BIND
// or Knot do, holding its records in memory.
type zoneServer struct {
	mu  sync.Mutex
	rrs []dns.RR
}

func (z *zoneServer) ServeDNS(w dns.ResponseWriter, r *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(r)
	t := r.IsTsig()
	if t == nil || w.TsigStatus() != nil {
		m.Rcode = dns.RcodeNotAuth
		_ = w.WriteMsg(m)
		return
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	switch {
	case r.Opcode == dns.OpcodeUpdate:
		for _, rr := range r.Ns {
			h := rr.Header()
			if h.Class == dns.ClassANY {
				z.rrs = slices.DeleteFunc(z.rrs, func(x dns.RR) bool {
					return strings.EqualFold(x.Header().Name, h.Name) && x.Header().Rrtype == h.Rrtype
				})
				continue
			}
			z.rrs = append(z.rrs, dns.Copy(rr))
		}
	case r.Question[0].Qtype == dns.TypeAXFR:
		soa, _ := dns.NewRR("cells.test. 60 IN SOA ns.cells.test. admin.cells.test. 1 60 60 60 60")
		m.Answer = append(append([]dns.RR{soa}, z.rrs...), soa)
	default:
		q := r.Question[0]
		for _, rr := range z.rrs {
			if strings.EqualFold(rr.Header().Name, q.Name) && rr.Header().Rrtype == q.Qtype {
				m.Answer = append(m.Answer, rr)
			}
		}
	}
	m.SetTsig(t.Hdr.Name, t.Algorithm, 300, time.Now().Unix())
	_ = w.WriteMsg(m)
}

// The zone lives on any DNS server that takes RFC 2136 updates (E-439):
// a record set is replaced in one update, read back, removed, and a cell's
// names come from a zone transfer.
func TestRFC2136(t *testing.T) {
	const secret = "c2VjcmV0LWtleS1mb3ItdGhlLW5hbWluZy1zZXJ2aWNl"
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	zone := &zoneServer{}
	srv := &dns.Server{Listener: l, Handler: zone, TsigSecret: map[string]string{"names.": secret},
		MsgAcceptFunc: func(dns.Header) dns.MsgAcceptAction { return dns.MsgAccept }}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })

	ctx := context.Background()
	d := &RFC2136{Server: l.Addr().String(), Zone: "cells.test", Key: "hmac-sha256:names:" + secret, Timeout: 5 * time.Second}
	for _, s := range []struct{ name, typ, value string }{
		{"a-x1y2z3", "A", "10.0.0.5"}, {"*.a-x1y2z3", "A", "10.0.0.5"}, {"forgejo.a-x1y2z3", "A", "10.0.0.5"},
		{"b-q1w2e3", "A", "10.0.0.6"}, {"_acme-challenge.a-x1y2z3", "TXT", `"LHDhK3oGRvkiefQnx7OOczTY5Tic_xZ6HcMOc_gmtoM"`},
	} {
		if err := d.Set(ctx, "", s.name, s.typ, []string{s.value}, 60); err != nil {
			t.Fatalf("set %s: %v", s.name, err)
		}
	}
	if err := d.Set(ctx, "", "a-x1y2z3", "A", []string{"10.0.0.9"}, 60); err != nil {
		t.Fatal(err)
	}
	if v, err := d.Get(ctx, "a-x1y2z3", "A"); err != nil || !slices.Equal(v, []string{"10.0.0.9"}) {
		t.Errorf("a set replaces the record set: %v %v", v, err)
	}
	if v, err := d.Get(ctx, "_acme-challenge.a-x1y2z3", "TXT"); err != nil || !slices.Equal(v, []string{`"LHDhK3oGRvkiefQnx7OOczTY5Tic_xZ6HcMOc_gmtoM"`}) {
		t.Errorf("challenge: %v %v", v, err)
	}
	if v, err := d.Get(ctx, "missing", "A"); err != nil || v != nil {
		t.Errorf("a missing record set: %v %v", v, err)
	}
	all, err := d.All(ctx, "A")
	if err != nil || !slices.Equal(all["a-x1y2z3"], []string{"10.0.0.9"}) || len(all) != 4 {
		t.Errorf("every A record: %v %v", all, err)
	}
	if names := namesOf(all, "a-x1y2z3"); !slices.Equal(slices.Sorted(slices.Values(names)), []string{"*.a-x1y2z3", "a-x1y2z3", "forgejo.a-x1y2z3"}) {
		t.Errorf("the cell's names, not another's: %v", names)
	}
	if txt, err := d.All(ctx, "TXT"); err != nil || !slices.Equal(txt["_acme-challenge.a-x1y2z3"], []string{`"LHDhK3oGRvkiefQnx7OOczTY5Tic_xZ6HcMOc_gmtoM"`}) {
		t.Errorf("every TXT record: %v %v", txt, err)
	}
	if err := d.Delete(ctx, "forgejo.a-x1y2z3", "A"); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(ctx, "forgejo.a-x1y2z3", "A"); err != nil {
		t.Errorf("deleting a record set that is not there: %v", err)
	}
	if v, _ := d.Get(ctx, "forgejo.a-x1y2z3", "A"); v != nil {
		t.Errorf("deleted record set stays: %v", v)
	}
	wrong := *d
	wrong.Key = "names:d3Jvbmc="
	if err := wrong.Set(ctx, "", "a-x1y2z3", "A", []string{"10.6.6.6"}, 60); err == nil {
		t.Error("a wrong key must fail")
	}
	if v, _ := d.Get(ctx, "a-x1y2z3", "A"); !slices.Equal(v, []string{"10.0.0.9"}) {
		t.Errorf("a wrong key changed the zone: %v", v)
	}
	for _, bad := range []string{"names", "md5:names:" + secret, "names:not base64!", ":" + secret} {
		if _, _, _, err := ParseKey(bad); err == nil {
			t.Errorf("key %q accepted", bad)
		}
	}
}
