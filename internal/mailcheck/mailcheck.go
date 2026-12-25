// Package mailcheck looks at what decides whether the cell's own mail
// server is trusted and reached, as receivers and senders see it (E-340,
// E-342): its DNS records, the blocklists receivers ask, and the MTA-STS
// policy of its mail domain. The API shows the records live; the operator
// checks all of it once a day and warns the admins of what changed.
package mailcheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Resolver looks up DNS; *net.Resolver.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// Server is the own mail server as DNS should name it.
type Server struct {
	// Domain is the mail domain, Host the server's name on the cell
	// domain (E-340), Address the public address its mail leaves from.
	Domain, Host, Address string
	// Selector and DKIM are the DKIM selector and public key.
	Selector, DKIM string
	// Lists are the reputation lists an admin switched on (E-553), Key
	// their key; the check asks only those.
	Lists []cell.ReputationList
	Key   string
}

// Record is one DNS record the server needs, and whether DNS answers with
// it now.
type Record struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Set   bool   `json:"set"`
	// Unknown is set when the lookup failed (a timeout, a failing
	// resolver) instead of answering that the record is not there.
	Unknown bool `json:"unknown,omitempty"`
}

// Key names the record, whatever its value.
func (r Record) Key() string { return r.Type + " " + r.Name }

// Records are the DNS records receivers check before they take the
// server's mail (SPF and DKIM for the mail domain, DMARC, the server's
// name as A or AAAA and PTR back, matching its greeting) and MX, which
// brings mail for the domain to it (E-120).
func Records(ctx context.Context, dns Resolver, s Server) []Record {
	w := Wanted(s)
	txt := func(r Record, ok func(string) bool) Record {
		vals, err := dns.LookupTXT(ctx, r.Name)
		return record(r.Type, r.Name, r.Value, slices.ContainsFunc(vals, ok), err)
	}
	// All at once: a resolver that does not answer holds up one lookup's
	// time, not six.
	out := make([]Record, len(w))
	var all sync.WaitGroup
	for i, look := range []func() Record{
		func() Record { return txt(w[0], func(v string) bool { return SPFNames(v, s.Address) }) },
		func() Record {
			return txt(w[1], func(v string) bool { return strings.Contains(strings.ReplaceAll(v, " ", ""), "p="+s.DKIM) })
		},
		func() Record { return txt(w[2], func(v string) bool { return strings.HasPrefix(v, "v=DMARC1") }) },
		func() Record {
			addrs, err := dns.LookupHost(ctx, s.Host)
			return record(w[3].Type, s.Host, s.Address, slices.ContainsFunc(addrs, func(v string) bool {
				p, err := netip.ParseAddr(v)
				return err == nil && p.String() == netip.MustParseAddr(s.Address).String()
			}), err)
		},
		func() Record {
			names, err := dns.LookupAddr(ctx, s.Address)
			return record("PTR", s.Address, s.Host, slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(strings.TrimSuffix(n, "."), s.Host) }), err)
		},
		func() Record {
			mxs, err := dns.LookupMX(ctx, s.Domain)
			return record("MX", s.Domain, w[5].Value, slices.ContainsFunc(mxs, func(m *net.MX) bool { return strings.EqualFold(strings.TrimSuffix(m.Host, "."), s.Host) }), err)
		},
	} {
		all.Go(func() { out[i] = look() })
	}
	all.Wait()
	return out
}

// Wanted are the records Records looks up, with the values to set, in its
// order: SPF, DKIM, DMARC, the server's A or AAAA, PTR and MX.
func Wanted(s Server) []Record {
	a := "A"
	if strings.Contains(s.Address, ":") {
		a = "AAAA"
	}
	return []Record{
		{Type: "TXT", Name: s.Domain, Value: "v=spf1 " + spfMech(s.Address) + " -all"},
		{Type: "TXT", Name: s.Selector + "._domainkey." + s.Domain, Value: "v=DKIM1; k=rsa; p=" + s.DKIM},
		{Type: "TXT", Name: "_dmarc." + s.Domain, Value: "v=DMARC1; p=quarantine"},
		{Type: a, Name: s.Host, Value: s.Address},
		{Type: "PTR", Name: s.Address, Value: s.Host},
		{Type: "MX", Name: s.Domain, Value: "10 " + s.Host},
	}
}

// spfMech is the SPF mechanism that names addr.
func spfMech(addr string) string {
	if strings.Contains(addr, ":") {
		return "ip6:" + addr
	}
	return "ip4:" + addr
}

// SPFNames tells whether v is an SPF record that names addr.
func SPFNames(v, addr string) bool {
	return strings.HasPrefix(v, "v=spf1 ") && slices.Contains(strings.Fields(v), spfMech(addr))
}

// SPFWith is the SPF record v with addr added before its other mechanisms,
// so every sender it allowed stays allowed.
func SPFWith(v, addr string) string {
	if SPFNames(v, addr) {
		return v
	}
	return "v=spf1 " + spfMech(addr) + strings.TrimPrefix(v, "v=spf1")
}

// record is a Record whose lookup ended in err: a failure other than "no
// such record" leaves it unknown, not missing.
func record(typ, name, value string, set bool, err error) Record {
	var dnsErr *net.DNSError
	notFound := errors.As(err, &dnsErr) && dnsErr.IsNotFound
	return Record{Type: typ, Name: name, Value: value, Set: set, Unknown: err != nil && !set && !notFound}
}

// Listing is what one blocklist says of the server's address or domain.
type Listing struct {
	// List names it, Zone is where DNS asks it, Of what was asked.
	List string `json:"list"`
	Zone string `json:"zone"`
	Of   string `json:"of"`
	// State: clear, listed, or unknown when the list did not answer or
	// refused the cell's resolver.
	State string `json:"state"`
	// Code is its answer, such as 127.0.0.2.
	Code string `json:"code,omitempty"`
	// Lookup is the list's public page for what was asked, where the cell
	// knows one.
	Lookup string `json:"lookup,omitempty"`
}

const (
	Clear   = "clear"
	Listed  = "listed"
	Unknown = "unknown"
)

// Blocklists asks each list about the server's address, or a domain list
// about the mail domain (E-553). A list that refuses the query (a public
// resolver, past its limit, a wrong key) is unknown, never clear.
func Blocklists(ctx context.Context, dns Resolver, s Server) []Listing {
	rev, err := reversed(s.Address)
	var out []Listing
	for _, l := range s.Lists {
		of, subject := s.Address, rev
		if l.Domains {
			of, subject = s.Domain, s.Domain
		} else if err != nil {
			continue
		}
		k := l.Known()
		r := Listing{List: k.Name, Zone: l.Zone, Of: of, State: Unknown}
		if k.Lookup != "" {
			r.Lookup = fmt.Sprintf(k.Lookup, of)
		}
		// The error, which names the query and so the key, stays here.
		addrs, err := dns.LookupHost(ctx, l.QueryName(subject, s.Key))
		var dnsErr *net.DNSError
		switch {
		case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
			r.State = Clear
		case err != nil || len(addrs) == 0:
		default:
			r.Code = addrs[0]
			if cell.ReputationListed(r.Code) {
				r.State = Listed
			}
		}
		out = append(out, r)
	}
	return out
}

// reversed is the address in DNSBL order: IPv4 octets backwards, IPv6
// nibbles backwards.
func reversed(addr string) (string, error) {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return "", err
	}
	var parts []string
	if ip.Is4() {
		for _, b := range ip.As4() {
			parts = append([]string{fmt.Sprint(b)}, parts...)
		}
	} else {
		for _, b := range ip.As16() {
			parts = append([]string{fmt.Sprintf("%x", b&0xf), fmt.Sprintf("%x", b>>4)}, parts...)
		}
	}
	return strings.Join(parts, "."), nil
}

// Policy is the mail domain's MTA-STS policy (RFC 8461), as senders that
// follow it see it.
type Policy struct {
	// State: none (no _mta-sts record), ok (the policy names the server),
	// elsewhere (it names other servers only), or unreadable.
	State string `json:"state"`
	Mode  string `json:"mode,omitempty"`
	// MX are the policy's mx lines.
	MX     []string `json:"mx,omitempty"`
	Detail string   `json:"detail,omitempty" said:"platform"`
}

const (
	None       = "none"
	OK         = "ok"
	Elsewhere  = "elsewhere"
	Unreadable = "unreadable"
)

// Fetch reads a URL; nil means plain HTTPS with a 10-second limit.
type Fetch func(ctx context.Context, url string) ([]byte, error)

// MTASTS reads the policy of the mail domain. A policy left from an
// earlier provider names that provider's servers: senders that follow it
// refuse to deliver to this one once MX names it.
func MTASTS(ctx context.Context, dns Resolver, fetch Fetch, s Server) Policy {
	txts, _ := dns.LookupTXT(ctx, "_mta-sts."+s.Domain)
	if !slices.ContainsFunc(txts, func(v string) bool { return strings.HasPrefix(v, "v=STSv1") }) {
		return Policy{State: None}
	}
	if fetch == nil {
		fetch = get
	}
	body, err := fetch(ctx, "https://mta-sts."+s.Domain+"/.well-known/mta-sts.txt")
	if err != nil {
		return Policy{State: Unreadable, Detail: err.Error()}
	}
	p := Policy{}
	version := ""
	for _, line := range strings.Split(string(body), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "version":
			version = v
		case "mode":
			p.Mode = v
		case "mx":
			p.MX = append(p.MX, v)
		}
	}
	switch {
	case version != "STSv1" || p.Mode == "":
		return Policy{State: Unreadable, Detail: "no STSv1 policy at https://mta-sts." + s.Domain + "/.well-known/mta-sts.txt"}
	case p.Mode == "none" || slices.ContainsFunc(p.MX, func(m string) bool { return matches(m, s.Host) }):
		p.State = OK
	default:
		p.State = Elsewhere
	}
	return p
}

// matches is whether an mx line of a policy names host: the name itself,
// or *. for one label (RFC 8461 4.1).
func matches(pattern, host string) bool {
	pattern, host = strings.ToLower(strings.TrimSuffix(pattern, ".")), strings.ToLower(strings.TrimSuffix(host, "."))
	if rest, ok := strings.CutPrefix(pattern, "*."); ok {
		_, parent, found := strings.Cut(host, ".")
		return found && parent == rest
	}
	return pattern == host
}

func get(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// RFC 8461 3.3: no redirects.
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}

// Report is one check of everything, kept by the operator (ConfigMap
// ReportConfigMap) for the warnings and the console.
type Report struct {
	Checked time.Time `json:"checked"`
	Domain  string    `json:"domain"`
	Address string    `json:"address"`
	Records []Record  `json:"records"`
	// Seen are the records (Record.Key) DNS answered with at this check
	// or an earlier one for the same domain: one that goes missing after
	// is a change worth a warning, one never set is not.
	Seen []string `json:"seen"`
	// Lists are the zones of the reputation lists asked, none while no
	// list is switched on; Blocklists what they answered.
	Lists      []string  `json:"lists"`
	Blocklists []Listing `json:"blocklists"`
	Policy     Policy    `json:"policy"`
	// Receives: the mail domain's MX names the server.
	Receives bool `json:"receives"`
	// Certificate is when the certificate mail apps see ends; zero
	// before cert-manager issued it.
	Certificate time.Time `json:"certificate,omitzero"`
	// Ports is the check from outside (E-538); nil on a cell without a
	// checker, PortsError why the check failed.
	Ports      *Ports `json:"ports,omitempty"`
	PortsError string `json:"portsError,omitempty"`
}

// ReportConfigMap in the system namespace holds the last Report under key
// ReportKey.
const (
	ReportConfigMap = "cell-mail-health"
	ReportKey       = "report.json"
)

// Check checks s now; prev is the report before, whose Seen carries over
// while the domain and address stay.
func Check(ctx context.Context, dns, lists Resolver, fetch Fetch, s Server, prev Report, now time.Time) Report {
	r := Report{Checked: now, Domain: s.Domain, Address: s.Address, Records: Records(ctx, dns, s),
		Lists: Zones(s.Lists), Blocklists: Blocklists(ctx, lists, s), Policy: MTASTS(ctx, dns, fetch, s), Seen: []string{}}
	r.Receives = r.Records[len(r.Records)-1].Set
	if prev.Domain == s.Domain && prev.Address == s.Address {
		r.Seen = append(r.Seen, prev.Seen...)
	}
	for _, rec := range r.Records {
		if rec.Set && !slices.Contains(r.Seen, rec.Key()) {
			r.Seen = append(r.Seen, rec.Key())
		}
	}
	slices.Sort(r.Seen)
	return r
}

// Gone are the records seen before that DNS no longer answers with.
func (r Report) Gone() []Record {
	var out []Record
	for _, rec := range r.Records {
		if !rec.Set && !rec.Unknown && slices.Contains(r.Seen, rec.Key()) {
			out = append(out, rec)
		}
	}
	return out
}

// Zones are the lists' zones.
func Zones(lists []cell.ReputationList) []string {
	out := []string{}
	for _, l := range lists {
		out = append(out, l.Zone)
	}
	return out
}

// Why says in a sentence what a record of Records does for the domain.
func Why(r Record, domain string) string {
	switch {
	case r.Type == "MX":
		return "mail to " + domain + " no longer reaches the cell."
	case r.Type == "PTR":
		return "many receivers refuse mail from an address whose name does not lead back to the server."
	case r.Type == "A" || r.Type == "AAAA":
		return "mail apps and receivers find the server by this name."
	case strings.HasPrefix(r.Name, "_dmarc."):
		return "receivers read in it how to treat mail that fails SPF and DKIM."
	case strings.Contains(r.Name, "._domainkey."):
		return "receivers check the cell's DKIM signature with it; without it they file mail from " + domain + " as spam."
	}
	return "receivers check with it that the cell may send for " + domain + "."
}
