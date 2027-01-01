// Package dnszone sets the records the cell needs at the company's own DNS
// (E-538), through signed dynamic updates (RFC 2136 with TSIG): the
// standard every DNS server and provider that takes updates speaks, never
// one provider's API (E-434). An admin connects a zone with its key once.
// The cell then adds what is missing and keeps what it set in line, and a
// person decides before it changes what someone else set there.
package dnszone

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/miekg/dns"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
	"github.com/eigen-hq/eigen-platform/internal/names"
)

const (
	// ZonesSecret in the system namespace holds the connected zones with
	// their keys; only the API writes it.
	ZonesSecret = "cell-dns-zones"
	zonesKey    = "zones.json"
	// StatusConfigMap holds the records the cell set (managed.json) and
	// the operator's last run (run.json).
	StatusConfigMap = "cell-dns-records"
	managedKey      = "managed.json"
	runKey          = "run.json"

	ttl = 300
)

// States of a record.
const (
	Set     = "set"     // the zone holds it as needed
	Add     = "add"     // the name holds nothing in its way: added by itself
	Change  = "change"  // the name holds other values, replaced by itself only where the cell set them
	Hand    = "hand"    // no connected zone holds the name and it is not there: set it by hand
	Unknown = "unknown" // the zone's server did not answer
	Spare   = "spare"   // an AAAA nobody set: the A of the name is enough
)

// Zone is a zone at the company's DNS the cell may update.
type Zone struct {
	Zone string `json:"zone"`
	// Server is the zone's primary, host:port.
	Server    string    `json:"server"`
	KeyName   string    `json:"keyName"`
	Algorithm string    `json:"algorithm"`
	Secret    string    `json:"secret,omitempty"`
	Connected time.Time `json:"connected"`
}

func (z Zone) client() *names.RFC2136 {
	return &names.RFC2136{Server: z.Server, Zone: z.Zone, Key: z.Algorithm + ":" + z.KeyName + ":" + z.Secret, Timeout: 10 * time.Second}
}

// LoadZones reads the connected zones; none on a cell without any.
func LoadZones(ctx context.Context, rd client.Reader) ([]Zone, error) {
	var sec corev1.Secret
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: ZonesSecret}, &sec)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var zones []Zone
	if err := json.Unmarshal(sec.Data[zonesKey], &zones); err != nil {
		return nil, fmt.Errorf("secret %s: %w", ZonesSecret, err)
	}
	return zones, nil
}

// SaveZones writes the connected zones.
func SaveZones(ctx context.Context, c client.Client, zones []Zone) error {
	raw, err := json.Marshal(zones)
	if err != nil {
		return err
	}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: ZonesSecret}}
	err = c.Get(ctx, client.ObjectKeyFromObject(sec), sec)
	if apierrors.IsNotFound(err) {
		sec.Data = map[string][]byte{zonesKey: raw}
		return c.Create(ctx, sec)
	}
	if err != nil {
		return err
	}
	sec.Data = map[string][]byte{zonesKey: raw}
	return c.Update(ctx, sec)
}

// Check proves that the zone takes the key's updates: it adds a record of
// its own and removes it again.
func Check(ctx context.Context, z Zone) error {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	rr := &dns.TXT{Hdr: dns.RR_Header{Name: dns.Fqdn("_cell-check." + z.Zone), Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 60}, Txt: []string{"cell " + hex.EncodeToString(b)}}
	c := z.client()
	if err := c.Change(ctx, nil, []dns.RR{rr}); err != nil {
		return err
	}
	return c.Change(ctx, []dns.RR{rr}, nil)
}

// Why says in plain words why the zone's server refused or failed, and
// what to do.
func Why(z Zone, err error) (why, next string) {
	msg := err.Error()
	var ne net.Error
	switch {
	case strings.Contains(msg, "NOTAUTH"), strings.Contains(msg, "bad signature"), strings.Contains(msg, "BADKEY"), strings.Contains(msg, "BADSIG"):
		return z.Server + " does not accept the key " + z.KeyName, "Copy the key's name, algorithm and secret again from where your DNS shows them."
	case strings.Contains(msg, "BADTIME"):
		return z.Server + " says the cell's clock is off by more than 5 minutes, so it does not trust the signature", "Ask the ops agent to check the time on the cell's machines."
	case strings.Contains(msg, "REFUSED"):
		return z.Server + " refuses changes of " + z.Zone + " with this key", "Allow the key to update " + z.Zone + " at your DNS (BIND: update-policy; Knot: an ACL with action update)."
	case strings.Contains(msg, "NOTZONE"), strings.Contains(msg, "NXDOMAIN"):
		return z.Server + " does not hold the zone " + z.Zone, "Check the zone's name, and that the server is its primary."
	case errors.As(err, &ne) || strings.Contains(msg, "no such host") || strings.Contains(msg, "connection refused"):
		return z.Server + " did not answer on TCP", "Check the server's name and port (53 by default), and that it lets the cell's address in."
	}
	return z.Server + " did not take the update", "Try again; if it fails again, ask the ops agent."
}

// Record is one record the cell needs in DNS.
type Record struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	// For says in words what it serves.
	For string `json:"for" said:"platform"`
	// own: the name is the cell's (its wildcard, its DKIM selector), so the
	// cell replaces what it holds by itself.
	own bool
	// app: an app's own domain. An agent's domain change may have applied
	// itself (E-95), so a new name waits for a person.
	app bool
}

// Needed are the records the cell needs, where it can say them: its
// wildcard on a domain of its own, each app's own domain and aliases, and
// what its own mail server needs while something uses it (PTR included, set at the hosting provider).
func Needed(ctx context.Context, rd client.Reader) ([]Record, error) {
	cfg, err := cell.LoadConfig(ctx, rd)
	if err != nil {
		return nil, err
	}
	var out []Record
	add := func(r *cellv1.DNSRecord, name, what string, own bool) {
		if r != nil && r.Value != "" {
			out = append(out, Record{Type: r.Type, Name: name, Value: r.Value, For: what, own: own, app: !own})
		}
	}
	// A cell from the naming service gets its names there (E-55).
	if cfg.TLS == "acme" {
		add(cfg.DomainRecord("*."+cfg.Domain), "*."+cfg.Domain, "every address of the cell", true)
		add(cfg.DomainRecord6("*."+cfg.Domain), "*."+cfg.Domain, "every address of the cell", true)
	}
	var apps cellv1.AppList
	if err := rd.List(ctx, &apps); err != nil {
		return nil, err
	}
	for _, a := range apps.Items {
		for _, d := range append([]cellv1.DomainStatus{ptrOr(a.Status.Domain)}, a.Status.Aliases...) {
			add(d.Record, d.Name, "the app "+a.Name+" at "+d.Name, false)
			add(d.Record6, d.Name, "the app "+a.Name+" at "+d.Name, false)
		}
	}
	var cm corev1.ConfigMap
	err = rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &cm)
	if apierrors.IsNotFound(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	d := cm.Data
	// A server that sleeps because nothing uses it (E-797) needs none: its
	// MX would take the mail from wherever the company has it today.
	if d[cell.OwnMailAsleep] != "" {
		return out, nil
	}
	srv := mailcheck.Server{Domain: d[cell.OwnMailDomain], Host: "mail." + d["domain"], Address: d["address"], Selector: d["selector"], DKIM: d["dkim"]}
	if srv.Domain == "" {
		srv.Domain = d["domain"]
	}
	if srv.Address == "" || srv.DKIM == "" {
		return out, nil
	}
	for i, r := range mailcheck.Wanted(srv) {
		what := []string{"mail: who may send for " + srv.Domain + " (SPF)", "mail: the key receivers check (DKIM)", "mail: what receivers do with forged mail (DMARC)",
			"mail: the mail server's name", "mail: the address's name back (PTR, set at your hosting provider)", "mail: where mail for " + srv.Domain + " goes"}[i]
		out = append(out, Record{Type: r.Type, Name: r.Name, Value: r.Value, For: what, own: i == 1 || i == 3})
	}
	return out, nil
}

func ptrOr(d *cellv1.DomainStatus) cellv1.DomainStatus {
	if d == nil {
		return cellv1.DomainStatus{}
	}
	return *d
}

// Step is a record and what the cell does about it.
type Step struct {
	Record
	// Zone is the connected zone that holds the name; empty: none does.
	Zone  string `json:"zone,omitempty"`
	State string `json:"state"`
	// Now is what the name holds that the step replaces.
	Now []string `json:"now,omitempty"`
	// Managed: the cell set it before, so it keeps it in line by itself.
	Managed bool   `json:"managed,omitempty"`
	Error   string `json:"error,omitempty"`

	z           *Zone
	remove, add []dns.RR
	// wrong: public DNS leads the name elsewhere.
	wrong bool
}

// Auto tells whether the cell takes the step by itself (E-95): an addition
// overwrites nothing, and a name the cell set or owns is the cell's. A new
// name for an app waits for a person: it reaches outside the cell, and the
// app's domain may come from an agent's change that applied itself.
func (s Step) Auto() bool {
	return s.State == Add && (!s.app || s.Managed) || s.State == Change && (s.Managed || s.own)
}

// Replaces tells whether the cell puts another value in the record's place by
// itself, given the names it set before: what Auto says of a Change.
func (r Record) Replaces(managed []Managed) bool {
	return Step{Record: r, State: Change, Managed: r.in(managed)}.Auto()
}

// in tells whether the cell set the record before.
func (r Record) in(managed []Managed) bool {
	return slices.ContainsFunc(managed, func(m Managed) bool { return m.Type+" "+m.Name == r.Key() })
}

// Waits tells whether the step waits for a person (setDNSRecords).
func (s Step) Waits() bool { return (s.State == Add || s.State == Change) && !s.Auto() }

// Key names the record, whatever its value.
func (r Record) Key() string { return r.Type + " " + r.Name }

// zoneOf is the longest connected zone name lies in, nil if none.
func zoneOf(zones []Zone, name string) *Zone {
	var best *Zone
	for i, z := range zones {
		in := name == z.Zone || strings.HasSuffix(name, "."+z.Zone)
		if in && (best == nil || len(z.Zone) > len(best.Zone)) {
			best = &zones[i]
		}
	}
	return best
}

// Holds is the connected zone that holds name, "" if none does.
func Holds(zones []Zone, name string) string {
	if z := zoneOf(zones, name); z != nil {
		return z.Zone
	}
	return ""
}

// Plan asks each zone's primary what it holds for every needed record.
func Plan(ctx context.Context, zones []Zone, needed []Record, managed []Managed) []Step {
	out := make([]Step, 0, len(needed))
	for _, r := range needed {
		s := Step{Record: r, State: Hand, Managed: r.in(managed)}
		if z := zoneOf(zones, r.Name); z != nil && r.Type != "PTR" {
			s.Zone, s.z = z.Zone, z
			plan(ctx, &s)
		}
		out = append(out, s)
	}
	return out
}

func plan(ctx context.Context, s *Step) {
	t := dns.StringToType[s.Type]
	have, cname, err := s.z.client().Records(ctx, s.Name, t)
	if err != nil {
		s.State, s.Error = Unknown, err.Error()
		return
	}
	want, err := rr(s.Record)
	if err != nil {
		s.State, s.Error = Unknown, err.Error()
		return
	}
	if cname != nil {
		// Nothing else may stand beside a CNAME: it goes first.
		s.State, s.remove, s.add = Change, []dns.RR{cname}, []dns.RR{want}
		s.Now = []string{"CNAME " + cname.(*dns.CNAME).Target}
		return
	}
	if t == dns.TypeTXT {
		// Other TXT records at the name are someone else's and stay.
		have = slices.DeleteFunc(have, func(x dns.RR) bool { return !sameKind(s.Value, text(x)) })
	}
	switch {
	case len(have) == 0:
		s.State, s.add = Add, []dns.RR{want}
	case strings.HasPrefix(s.Value, "v=DMARC1"):
		s.State = Set // any policy counts: a stricter one stays
	case strings.HasPrefix(s.Value, "v=spf1"):
		addr := strings.SplitN(strings.Fields(s.Value)[1], ":", 2)[1]
		if mailcheck.SPFNames(text(have[0]), addr) {
			s.State = Set
			return
		}
		// One SPF record only (RFC 7208 3.2): the address joins the one there.
		merged, _ := rr(Record{Type: "TXT", Name: s.Name, Value: mailcheck.SPFWith(text(have[0]), addr)})
		s.State, s.Value, s.remove, s.add, s.Now = Change, text(merged), have[:1], []dns.RR{merged}, []string{text(have[0])}
	case len(have) == 1 && dns.IsDuplicate(have[0], want):
		s.State = Set
	default:
		s.State, s.remove, s.add = Change, have, []dns.RR{want}
		for _, x := range have {
			s.Now = append(s.Now, value(x))
		}
	}
}

// sameKind tells whether the TXT value v is of the kind the cell needs at
// the name: an SPF, DKIM or DMARC record.
func sameKind(want, v string) bool {
	for _, p := range []string{"v=spf1", "v=DKIM1", "v=DMARC1"} {
		if strings.HasPrefix(want, p) {
			return strings.HasPrefix(v, p)
		}
	}
	return true
}

// rr is the record as DNS carries it.
func rr(r Record) (dns.RR, error) {
	h := dns.RR_Header{Name: dns.Fqdn(r.Name), Class: dns.ClassINET, Ttl: ttl}
	switch r.Type {
	case "TXT":
		h.Rrtype = dns.TypeTXT
		var parts []string
		for v := r.Value; v != ""; {
			n := min(len(v), 255)
			parts, v = append(parts, v[:n]), v[n:]
		}
		return &dns.TXT{Hdr: h, Txt: parts}, nil
	case "MX":
		f := strings.Fields(r.Value)
		if len(f) != 2 {
			return nil, fmt.Errorf("MX %q is not <preference> <host>", r.Value)
		}
		return dns.NewRR(fmt.Sprintf("%s %d IN MX %s %s", h.Name, ttl, f[0], dns.Fqdn(f[1])))
	}
	return dns.NewRR(fmt.Sprintf("%s %d IN %s %s", h.Name, ttl, r.Type, r.Value))
}

// File is records as a zone file (RFC 1035), which many DNS providers import.
func File(records []Record) string {
	var b strings.Builder
	for _, r := range records {
		if x, err := rr(r); err == nil {
			b.WriteString(x.String() + "\n")
		}
	}
	return b.String()
}

// text is a TXT record's text, its strings joined.
func text(x dns.RR) string {
	if t, ok := x.(*dns.TXT); ok {
		return strings.Join(t.Txt, "")
	}
	return value(x)
}

// value is a record's data as a person reads it.
func value(x dns.RR) string {
	if t, ok := x.(*dns.TXT); ok {
		return strings.Join(t.Txt, "")
	}
	return strings.TrimSuffix(strings.TrimPrefix(x.String(), x.Header().String()), ".")
}

// Apply takes the steps pick chooses, each in an update of its own, and
// returns them with their outcome: Set, or an Error.
func Apply(ctx context.Context, steps []Step, pick func(Step) bool) []Step {
	var done []Step
	for _, s := range steps {
		if s.z == nil || s.State != Add && s.State != Change || !pick(s) {
			continue
		}
		if err := s.z.client().Change(ctx, s.remove, s.add); err != nil {
			why, _ := Why(*s.z, err)
			s.Error = why + ": " + err.Error()
		} else {
			s.Error = ""
		}
		done = append(done, s)
	}
	return done
}

// Managed is a record the cell set.
type Managed struct {
	Type string `json:"type"`
	Name string `json:"name"`
	// Was is what the name held before the cell first changed it: the way
	// back, empty where it added the record.
	Was []string  `json:"was,omitempty"`
	At  time.Time `json:"at"`
}

// Run is the operator's last look at the records.
type Run struct {
	At time.Time `json:"at"`
	// Failed are the records it could not set or read, with their error.
	Failed []Step `json:"failed,omitempty"`
	// Waiting is how many changes wait for a person (setDNSRecords).
	Waiting int `json:"waiting"`
}

// LoadStatus reads the records the cell set and the last run, nil before one.
func LoadStatus(ctx context.Context, rd client.Reader) ([]Managed, *Run, error) {
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: StatusConfigMap}, &cm)
	if apierrors.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var managed []Managed
	if raw := cm.Data[managedKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &managed); err != nil {
			return nil, nil, fmt.Errorf("configmap %s: %w", StatusConfigMap, err)
		}
	}
	var run *Run
	if raw := cm.Data[runKey]; raw != "" {
		run = &Run{}
		if err := json.Unmarshal([]byte(raw), run); err != nil {
			return nil, nil, fmt.Errorf("configmap %s: %w", StatusConfigMap, err)
		}
	}
	return managed, run, nil
}

// Remember notes the steps the cell took, and the run when it is one.
func Remember(ctx context.Context, c client.Client, done []Step, run *Run, now time.Time) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: StatusConfigMap}}
		err := c.Get(ctx, client.ObjectKeyFromObject(cm), cm)
		if client.IgnoreNotFound(err) != nil {
			return err
		}
		var managed []Managed
		if raw := cm.Data[managedKey]; raw != "" {
			if err := json.Unmarshal([]byte(raw), &managed); err != nil {
				return fmt.Errorf("configmap %s: %w", StatusConfigMap, err)
			}
		}
		for _, s := range done {
			if s.Error != "" || slices.ContainsFunc(managed, func(m Managed) bool { return m.Type+" "+m.Name == s.Key() }) {
				continue
			}
			managed = append(managed, Managed{Type: s.Type, Name: s.Name, Was: s.Now, At: now})
		}
		raw, err := json.Marshal(managed)
		if err != nil {
			return err
		}
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data[managedKey] = string(raw)
		if run != nil {
			r, err := json.Marshal(run)
			if err != nil {
				return err
			}
			cm.Data[runKey] = string(r)
		}
		if cm.ResourceVersion == "" {
			return c.Create(ctx, cm)
		}
		return c.Update(ctx, cm)
	})
}
