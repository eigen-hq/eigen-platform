package dnszone

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/miekg/dns"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// primary is a company's DNS server that takes signed updates, as BIND or
// Knot do: single records in and out (RFC 2136 2.5), and a CNAME answered
// for any type at its name.
type primary struct {
	mu  sync.Mutex
	rrs []dns.RR
}

func (p *primary) ServeDNS(w dns.ResponseWriter, r *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(r)
	t := r.IsTsig()
	if t == nil || w.TsigStatus() != nil {
		m.Rcode = dns.RcodeNotAuth
		_ = w.WriteMsg(m)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.Opcode == dns.OpcodeUpdate {
		for _, rr := range r.Ns {
			h := rr.Header()
			switch h.Class {
			case dns.ClassANY:
				p.rrs = slices.DeleteFunc(p.rrs, func(x dns.RR) bool {
					return strings.EqualFold(x.Header().Name, h.Name) && x.Header().Rrtype == h.Rrtype
				})
			case dns.ClassNONE:
				c := dns.Copy(rr)
				c.Header().Class = dns.ClassINET
				p.rrs = slices.DeleteFunc(p.rrs, func(x dns.RR) bool { return dns.IsDuplicate(x, c) })
			default:
				if !slices.ContainsFunc(p.rrs, func(x dns.RR) bool { return dns.IsDuplicate(x, rr) }) {
					p.rrs = append(p.rrs, dns.Copy(rr))
				}
			}
		}
	} else {
		q := r.Question[0]
		for _, rr := range p.rrs {
			h := rr.Header()
			if strings.EqualFold(h.Name, q.Name) && (h.Rrtype == q.Qtype || h.Rrtype == dns.TypeCNAME) {
				m.Answer = append(m.Answer, rr)
			}
		}
	}
	m.SetTsig(t.Hdr.Name, t.Algorithm, 300, time.Now().Unix())
	_ = w.WriteMsg(m)
}

func (p *primary) has(s string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	want, _ := dns.NewRR(s)
	return slices.ContainsFunc(p.rrs, func(x dns.RR) bool { return dns.IsDuplicate(x, want) })
}

func (p *primary) put(ss ...string) {
	for _, s := range ss {
		rr, err := dns.NewRR(s)
		if err != nil {
			panic(err)
		}
		p.rrs = append(p.rrs, rr)
	}
}

const secret = "c2VjcmV0LWtleS1mb3ItdGhlLWNvbXBhbnktem9uZQ=="

func serve(t *testing.T, p *primary) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{Listener: l, Handler: p, TsigSecret: map[string]string{"cell.": secret},
		MsgAcceptFunc: func(dns.Header) dns.MsgAcceptAction { return dns.MsgAccept }}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return l.Addr().String()
}

// A company connects example.com: the cell adds what is missing and fixes
// its own wildcard by itself; MX and SPF that someone else set wait for a
// person, and other TXT records at the name stay.
func TestPlanAndApply(t *testing.T) {
	ctx := context.Background()
	p := &primary{}
	p.put("*.example.com. 300 IN A 198.51.100.1",
		"example.com. 300 IN TXT \"google-site-verification=abc\"",
		"example.com. 300 IN TXT \"v=spf1 include:_spf.google.com ~all\"",
		"example.com. 300 IN MX 1 aspmx.l.google.com.",
		"wiki.example.org. 300 IN CNAME old.example.org.")
	z := Zone{Zone: "example.com", Server: serve(t, p), KeyName: "cell", Algorithm: "hmac-sha256", Secret: secret}
	org := z
	org.Zone = "example.org"
	if err := Check(ctx, z); err != nil {
		t.Fatalf("check: %v", err)
	}
	if p.has("_cell-check.example.com. 60 IN TXT \"x\"") || len(p.rrs) != 5 {
		t.Errorf("the check left records: %v", p.rrs)
	}
	bad := z
	bad.Secret = "d3Jvbmc="
	if err := Check(ctx, bad); err == nil {
		t.Error("a wrong key passed the check")
	} else if why, _ := Why(bad, err); !strings.Contains(why, "does not accept the key") {
		t.Errorf("a wrong key: %s (%v)", why, err)
	}

	needed := []Record{
		{Type: "A", Name: "*.example.com", Value: "203.0.113.5", own: true},
		{Type: "TXT", Name: "example.com", Value: "v=spf1 ip4:203.0.113.5 -all"},
		{Type: "TXT", Name: "cell._domainkey.example.com", Value: "v=DKIM1; k=rsa; p=" + strings.Repeat("K", 300), own: true},
		{Type: "TXT", Name: "_dmarc.example.com", Value: "v=DMARC1; p=quarantine"},
		{Type: "MX", Name: "example.com", Value: "10 mail.example.com"},
		{Type: "A", Name: "wiki.example.org", Value: "203.0.113.5"},
		{Type: "PTR", Name: "203.0.113.5", Value: "mail.example.com"},
		{Type: "A", Name: "shop.example.net", Value: "203.0.113.5"},
	}
	steps := Plan(ctx, []Zone{z, org}, needed, nil)
	state := map[string]string{}
	for _, s := range steps {
		state[s.Key()] = s.State
	}
	want := map[string]string{"A *.example.com": Change, "TXT example.com": Change, "TXT cell._domainkey.example.com": Add,
		"TXT _dmarc.example.com": Add, "MX example.com": Change, "A wiki.example.org": Change, "PTR 203.0.113.5": Hand, "A shop.example.net": Hand}
	for k, v := range want {
		if state[k] != v {
			t.Errorf("%s: %s, want %s", k, state[k], v)
		}
	}
	done := Apply(ctx, steps, Step.Auto)
	if len(done) != 3 {
		t.Errorf("applied by itself: %v", done)
	}
	if !p.has("*.example.com. 300 IN A 203.0.113.5") || p.has("*.example.com. 300 IN A 198.51.100.1") {
		t.Error("the wildcard was not moved to the cell's address")
	}
	if !p.has("_dmarc.example.com. 300 IN TXT \"v=DMARC1; p=quarantine\"") || !p.has("example.com. 300 IN MX 1 aspmx.l.google.com.") {
		t.Error("DMARC missing, or the company's MX replaced without a person")
	}
	// A person lets the cell take the domain's mail and join the SPF.
	steps = Plan(ctx, []Zone{z, org}, needed, nil)
	done = Apply(ctx, steps, func(s Step) bool {
		return s.Key() == "MX example.com" || s.Key() == "TXT example.com" || s.Key() == "A wiki.example.org"
	})
	for _, s := range done {
		if s.Error != "" {
			t.Errorf("%s: %s", s.Key(), s.Error)
		}
	}
	for _, rr := range []string{"example.com. 300 IN MX 10 mail.example.com.", "example.com. 300 IN TXT \"google-site-verification=abc\"",
		"example.com. 300 IN TXT \"v=spf1 ip4:203.0.113.5 include:_spf.google.com ~all\"", "wiki.example.org. 300 IN A 203.0.113.5"} {
		if !p.has(rr) {
			t.Errorf("missing %s in %v", rr, p.rrs)
		}
	}
	if p.has("example.com. 300 IN MX 1 aspmx.l.google.com.") || p.has("wiki.example.org. 300 IN CNAME old.example.org.") {
		t.Error("the replaced records stayed")
	}
	for _, s := range Plan(ctx, []Zone{z, org}, needed, nil) {
		if s.State != Set && s.State != Hand {
			t.Errorf("after both: %s %s", s.Key(), s.State)
		}
	}
}

// The status keeps what a name held before the cell first changed it, and
// a change of a record the cell set applies by itself after.
func TestRemember(t *testing.T) {
	ctx := context.Background()
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	c := fake.NewClientBuilder().WithScheme(s).Build()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	mx := Step{Record: Record{Type: "MX", Name: "example.com"}, State: Change, Now: []string{"1 aspmx.l.google.com"}}
	if err := Remember(ctx, c, []Step{mx}, &Run{At: now, Waiting: 1}, now); err != nil {
		t.Fatal(err)
	}
	if err := Remember(ctx, c, []Step{{Record: mx.Record, Now: []string{"10 mail.old.example.com"}}}, nil, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	managed, run, err := LoadStatus(ctx, c)
	if err != nil || run == nil || run.Waiting != 1 || len(managed) != 1 || managed[0].Was[0] != "1 aspmx.l.google.com" {
		t.Fatalf("status: %+v %+v %v", managed, run, err)
	}
	if !(Step{Record: mx.Record, State: Change, Managed: true}).Auto() || (Step{Record: mx.Record, State: Change}).Auto() {
		t.Error("only a record the cell set changes by itself")
	}
	app := Record{Type: "A", Name: "wiki.example.org", app: true}
	if (Step{Record: app, State: Add}).Auto() || !(Step{Record: app, State: Add}).Waits() || !(Step{Record: app, State: Add, Managed: true}).Auto() {
		t.Error("an app's new domain waits for a person until the cell set it once")
	}
}

// What the cell needs: its wildcard on a domain of its own, an app's own
// domain, and its mail server's records with SPF, DKIM, DMARC, A, PTR, MX.
func TestNeeded(t *testing.T) {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = cellv1.AddToScheme(s)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}}
	app.Status.Domain = &cellv1.DomainStatus{Name: "wiki.example.org", Record: &cellv1.DNSRecord{Type: "A", Name: "wiki.example.org", Value: "203.0.113.5"}}
	c := fake.NewClientBuilder().WithScheme(s).WithObjects(app,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
			Data: map[string]string{"domain": "example.com", "tls": "acme", "address": "203.0.113.5", "address6": "2001:db8::5"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
			Data: map[string]string{"domain": "example.com", "address": "203.0.113.5", "selector": "cell", "dkim": "KEY"}}).Build()
	got, err := Needed(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, r := range got {
		keys = append(keys, r.Key())
	}
	want := []string{"A *.example.com", "AAAA *.example.com", "A wiki.example.org", "TXT example.com", "TXT cell._domainkey.example.com",
		"TXT _dmarc.example.com", "A mail.example.com", "PTR 203.0.113.5", "MX example.com"}
	if !slices.Equal(keys, want) {
		t.Errorf("needed %v, want %v", keys, want)
	}

	// A mail server nothing uses asks for none: the mail stays where it is.
	var own corev1.ConfigMap
	if err := c.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &own); err != nil {
		t.Fatal(err)
	}
	own.Data[cell.OwnMailAsleep] = "268435456"
	if err := c.Update(context.Background(), &own); err != nil {
		t.Fatal(err)
	}
	if got, err = Needed(context.Background(), c); err != nil || len(got) != 3 {
		t.Errorf("with the mail server asleep: %v, %v; want the three of the apps", got, err)
	}
}
