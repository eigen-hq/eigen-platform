package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// System mail and invites (E-79): the cell sends through an SMTP server the
// admin sets, checked before it is taken.

// inviteValid is how long an invite link works.
const inviteValid = 7 * 24 * time.Hour

type mailView struct {
	Configured bool   `json:"configured"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	Username   string `json:"username,omitempty"`
	From       string `json:"from,omitempty"`
	TLS        bool   `json:"tls"`
	// Own: the cell sends through its own mail server (E-84).
	Own       bool           `json:"own"`
	OwnServer *ownServerView `json:"ownServer,omitempty"`
}

// ownServerView is the cell's own mail server: its sender, its mail domain
// and its name, and the DNS records it needs, each looked up now.
type ownServerView struct {
	From string `json:"from"`
	// Domain is the mail domain: the cell domain or the company's own
	// (E-340). Host, the server's name, stays on the cell domain.
	Domain     string      `json:"domain"`
	CellDomain string      `json:"cellDomain"`
	Host       string      `json:"host"`
	Records    []dnsRecord `json:"records"`
	// Proven: DNS answers with the DKIM key under the mail domain, which
	// shows the domain is the company's and lets receivers trust its mail.
	Proven bool `json:"proven"`
	// Health is the operator's daily check of the server (E-342), once it
	// checked this mail domain and address.
	Health *mailHealthView `json:"health,omitempty"`
	// Taken and Missing, before a switch: people whose address is on the
	// domain but whose mail the cell would put into another person's
	// mailbox, or bounce for want of one (strayMail).
	Taken   []string `json:"taken,omitempty" said:"platform"`
	Missing []string `json:"missing,omitempty" said:"platform"`
	// PausedSince is when the server began to answer other servers "try
	// again later" (E-630), absent while it takes mail.
	PausedSince *time.Time `json:"pausedSince,omitempty"`
	// Asleep: nothing uses the server, so it does not run; it starts by
	// itself with the first use (E-797).
	Asleep bool `json:"asleep,omitempty"`
}

type dnsRecord = mailcheck.Record

// Resolver looks up the own mail server's DNS records and its receivers'
// mail servers; *net.Resolver.
type Resolver = mailcheck.Resolver

// resolver is the cell's own DNS, the one its mail server sends by.
func (s *Server) resolver() Resolver {
	if s.DNS == nil {
		return net.DefaultResolver
	}
	return s.DNS
}

// publicDNS answers as receivers of the cell's mail see it: the cluster DNS
// answers the names the cell serves itself (E-638).
func (s *Server) publicDNS(ctx context.Context) (Resolver, error) {
	if s.DNS != nil {
		return s.DNS, nil
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	if len(cfg.PublicResolvers) == 0 {
		return s.resolver(), nil
	}
	return cfg.PublicDNS(), nil
}

// mailHealthView is what the daily check found beyond the records, which
// GET /v0/mail looks up live.
type mailHealthView struct {
	Checked    time.Time           `json:"checked"`
	Blocklists []mailcheck.Listing `json:"blocklists"`
	Policy     mailcheck.Policy    `json:"policy"`
	// Certificate is when the certificate mail apps see ends.
	Certificate *time.Time `json:"certificate,omitempty"`
	// Ports is the check of its ports from outside (E-538).
	Ports      *mailcheck.Ports `json:"ports,omitempty"`
	PortsError string           `json:"portsError,omitempty"`
	// Unchecked says, while no reputation list is switched on, that the
	// check asks none, with the lists' public pages to look the server up
	// by hand (E-553).
	Unchecked *uncheckedView `json:"unchecked,omitempty"`
}

type uncheckedView struct {
	Says    string       `json:"says" said:"platform"`
	Lookups []lookupView `json:"lookups"`
}

type lookupView struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// unchecked is what the check says while it asks no list.
func unchecked(address, domain string) *uncheckedView {
	v := &uncheckedView{Lookups: []lookupView{},
		Says: "The cell checks no blocklists: none is switched on, as most lists' terms allow only some uses. Look the server up by hand on the lists' pages, or ask an agent to switch on a list whose terms fit your company."}
	for _, k := range cell.KnownLists {
		of := address
		if k.Domains {
			of = domain
		}
		u := fmt.Sprintf(k.Lookup, of)
		if k.Lookup == "" || slices.ContainsFunc(v.Lookups, func(l lookupView) bool { return l.URL == u }) {
			continue
		}
		v.Lookups = append(v.Lookups, lookupView{Name: k.Name + " for " + of, URL: u})
	}
	return v
}

// mailHealth is the operator's last daily check of o, nil before one.
func (s *Server) mailHealth(ctx context.Context, o *ownMail) (*mailHealthView, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailcheck.ReportConfigMap}, &cm)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r mailcheck.Report
	if err := json.Unmarshal([]byte(cm.Data[mailcheck.ReportKey]), &r); err != nil {
		return nil, fmt.Errorf("configmap %s: %w", mailcheck.ReportConfigMap, err)
	}
	if r.Domain != o.domain || r.Address != o.address {
		return nil, nil
	}
	v := &mailHealthView{Checked: r.Checked, Blocklists: r.Blocklists, Policy: r.Policy, Ports: r.Ports, PortsError: r.PortsError}
	if v.Blocklists == nil {
		v.Blocklists = []mailcheck.Listing{}
	}
	if len(r.Lists) == 0 {
		v.Unchecked = unchecked(r.Address, r.Domain)
	}
	if !r.Certificate.IsZero() {
		v.Certificate = &r.Certificate
	}
	return v, nil
}

// ownMail is the cell's own mail server from ConfigMap cell.OwnMail, nil
// on a cell without one. domain is the mail domain: the admin's own
// (key cell.OwnMailDomain, E-340), else the cell domain.
type ownMail struct {
	domain, cellDomain, address, selector, dkim string
	// created is when the installer set the server up; paused, if set,
	// since when it puts other servers' mail off (E-630).
	created, paused time.Time
	// asleep is the memory it takes once it starts, 0 while it runs (E-797).
	asleep int64
}

func (s *Server) ownMail(ctx context.Context) (*ownMail, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &cm)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	o := &ownMail{domain: cm.Data[cell.OwnMailDomain], cellDomain: cm.Data["domain"], address: cm.Data["address"],
		selector: cm.Data["selector"], dkim: cm.Data["dkim"], created: cm.CreationTimestamp.Time}
	if o.domain == "" {
		o.domain = o.cellDomain
	}
	ip, err := netip.ParseAddr(o.address)
	if o.cellDomain == "" || err != nil || o.selector == "" || o.dkim == "" {
		return nil, fmt.Errorf("configmap %s: domain, address, selector and dkim are needed", cell.OwnMail)
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return nil, fmt.Errorf("configmap %s: %s is no public address; receivers would never match it", cell.OwnMail, o.address)
	}
	if t := cm.Data[cell.OwnMailPaused]; t != "" {
		if o.paused, err = time.Parse(time.RFC3339, t); err != nil {
			return nil, fmt.Errorf("configmap %s: %s: %w", cell.OwnMail, cell.OwnMailPaused, err)
		}
	}
	if n := cm.Data[cell.OwnMailAsleep]; n != "" {
		if o.asleep, err = strconv.ParseInt(n, 10, 64); err != nil {
			return nil, fmt.Errorf("configmap %s: %s: %w", cell.OwnMail, cell.OwnMailAsleep, err)
		}
	}
	return o, nil
}

func (o *ownMail) from() string { return "cell@" + o.domain }

// host is the server's name, on the cell domain whatever the mail domain:
// its certificate, A and PTR name it.
func (o *ownMail) host() string { return "mail." + o.cellDomain }

// on is the server with d as its mail domain.
func (o *ownMail) on(d string) *ownMail {
	p := *o
	p.domain = d
	return &p
}

func (o *ownMail) view(ctx context.Context, dns Resolver) *ownServerView {
	rs := o.records(ctx, dns)
	v := &ownServerView{From: o.from(), Domain: o.domain, CellDomain: o.cellDomain, Host: o.host(), Records: rs, Asleep: o.asleep > 0,
		Proven: slices.ContainsFunc(rs, func(r dnsRecord) bool { return r.Name == o.selector+"._domainkey."+o.domain && r.Set })}
	if !o.paused.IsZero() {
		v.PausedSince = &o.paused
	}
	return v
}

// server is the own server as DNS should name it.
func (o *ownMail) server() mailcheck.Server {
	return mailcheck.Server{Domain: o.domain, Host: o.host(), Address: o.address, Selector: o.selector, DKIM: o.dkim}
}

// records are the DNS records the own server needs, each looked up now.
func (o *ownMail) records(ctx context.Context, dns Resolver) []dnsRecord {
	return mailcheck.Records(ctx, dns, o.server())
}

func (s *Server) mailView(ctx context.Context, m *keycloak.Mail) (mailView, error) {
	v := mailView{}
	if m != nil {
		v = mailView{Configured: true, Host: m.Host, Port: m.Port, Username: m.Username, From: m.From, TLS: m.TLS, Own: m.Own()}
	}
	o, err := s.ownMail(ctx)
	if err != nil || o == nil {
		return v, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	dns, err := s.publicDNS(ctx)
	if err != nil {
		return v, err
	}
	v.OwnServer = o.view(ctx, dns)
	v.OwnServer.Health, err = s.mailHealth(ctx, o)
	return v, err
}

// mailDomainName is a domain mail can be on: a host name with a dot, no
// address, lowercase.
func mailDomainName(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if !strings.Contains(d, ".") || !validHost(d) || net.ParseIP(d) != nil || strings.HasPrefix(d, ".") || strings.Contains(d, "..") {
		return "", errorf(http.StatusBadRequest, "This is no domain | It looks like example.com, without https:// and without a path. | Check it for a typo.")
	}
	return d, nil
}

// counted stands in for a list of people: how many, an admin sees who.
func counted(people []string) []string {
	if len(people) == 0 {
		return people
	}
	return []string{count(len(people), "person", "people") + " (an admin sees who under Addresses and mail)"}
}

// getMailDomain shows the DNS records the own server would need with the
// mail domain ?name=, each looked up now, before an admin switches to it.
func (s *Server) getMailDomain(w http.ResponseWriter, r *http.Request, c *Caller) error {
	o, err := s.ownMail(r.Context())
	if err != nil {
		return err
	}
	if o == nil {
		return errorf(http.StatusConflict, "This cell sends its mail through another server | So there are no mailboxes here. | An admin can set up the cell's own under Mail (getMail)")
	}
	d, err := mailDomainName(r.URL.Query().Get("name"))
	if err != nil {
		return err
	}
	// Asking for its records tells the domain's own server the name: an
	// agent makes none up (E-862).
	if ok, err := s.domainKnown(r.Context(), o, d); err != nil {
		return err
	} else if !ok {
		return notNamed("the domain " + d)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	dns, err := s.publicDNS(ctx)
	if err != nil {
		return err
	}
	v := o.on(d).view(ctx, dns)
	if s.Mailboxes != nil && d != o.domain {
		if v.Taken, v.Missing, err = s.strayMail(r.Context(), d); err != nil {
			return err
		}
		// Agents see no people (E-343): how many, not who.
		if c.Role == RoleAgent {
			v.Taken, v.Missing = counted(v.Taken), counted(v.Missing)
		}
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// strayMail is who of the people with an address on domain d would lose
// the mail the cell sends them once it takes d's mail itself (E-340):
// taken, an address whose mailbox is another person's, where the cell
// would put their mail, invites aside (inviteUser), or an app's sender,
// whose login reads it (E-341); missing, an address without a mailbox
// here, whose mail would bounce.
func (s *Server) strayMail(ctx context.Context, d string) (taken, missing []string, err error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, nil, identityError(err)
	}
	// The switch renames every account, an app's too: wiki@ moves to d.
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, nil, err
	}
	senders := map[string]string{}
	for _, a := range apps.Items {
		if m := a.Status.Mail; m != nil {
			if l, _, ok := strings.Cut(m.Address, "@"); ok {
				senders[strings.ToLower(l)] = a.Name
			}
		}
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		return nil, nil, mailboxError(err)
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, u := range users {
		l, dom, ok := strings.Cut(u.Email, "@")
		if !ok || u.Machine || !strings.EqualFold(dom, d) {
			continue
		}
		if app, ok := senders[strings.ToLower(l)]; ok {
			taken = append(taken, u.Email+" of "+u.Username+", the app "+app+"'s address")
			continue
		}
		i := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == strings.ToLower(l) })
		if i < 0 {
			missing = append(missing, u.Email)
			continue
		}
		if o, ok := owner(users, owners, boxes[i]); !ok || o.Username != u.Username {
			taken = append(taken, u.Email+" of "+u.Username)
		}
	}
	return taken, missing, nil
}

// setMailDomain moves the own server's mailboxes, the logins of their mail
// apps and the cell's sender to a domain of the company's own, or back to
// the cell domain (E-340). A domain of its own needs its DKIM record first:
// it shows the domain is the company's, and without it receivers would
// file the cell's mail as spam.
func (s *Server) setMailDomain(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Domain string `json:"domain"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if o == nil || s.Mailboxes == nil {
		return errorf(http.StatusConflict, "This cell sends its mail through another server | So there are no mailboxes here. | An admin can set up the cell's own under Mail (getMail)")
	}
	d := o.cellDomain
	if req.Domain != "" {
		if d, err = mailDomainName(req.Domain); err != nil {
			return err
		}
	}
	if d != o.cellDomain {
		lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
		dns, err := s.publicDNS(lookup)
		if err != nil {
			cancel()
			return err
		}
		v := o.on(d).view(lookup, dns)
		cancel()
		if !v.Proven {
			return errorf(http.StatusConflict, "One record is missing at your domain | Without %s._domainkey.%s nobody can tell that %s is yours, and mail from it lands in spam. | Add that TXT record where you manage your domain, then try again.", o.selector, d, d)
		}
	}
	if err := s.moveMailDomain(ctx, o, d); err != nil {
		return err
	}
	return s.getMail(w, r, nil)
}

// moveMailDomain gives the own server d as its mail domain, which the
// company has shown to be its own.
func (s *Server) moveMailDomain(ctx context.Context, o *ownMail, d string) error {
	// Invites check addresses against the mail domain under this lock.
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if d != o.domain {
		taken, _, err := s.strayMail(ctx, d)
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return errorf(http.StatusConflict, "Their mail would go to someone else | %s leads into a mailbox that is not theirs. | Give them another address, or a mailbox of their own.", strings.Join(taken, ", "))
		}
	}
	if err := s.mailRoom(ctx, o); err != nil {
		return err
	}
	var val any = d
	if d == o.cellDomain {
		val = nil
	}
	if err := s.patchConfig(ctx, cell.OwnMail, map[string]any{cell.OwnMailDomain: val}); err != nil {
		return err
	}
	// The cell's own mail goes out from the new domain too.
	var sec corev1.Secret
	err = s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &sec)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	if err == nil && string(sec.Data["host"]) == cell.OwnMailHost {
		from, err := json.Marshal(map[string]any{"data": map[string][]byte{"from": []byte(o.on(d).from())}})
		if err != nil {
			return err
		}
		if err := s.Kube.Patch(ctx, &sec, client.RawPatch(types.MergePatchType, from)); err != nil {
			return err
		}
	}
	s.Mailboxes.SetDomain(d)
	// One that sleeps takes the domain when it starts.
	if err := s.Mailboxes.Setup(ctx); err != nil && (o.asleep == 0 || !errors.Is(err, stalwart.ErrAsleep) && !errors.Is(err, stalwart.ErrDown)) {
		return upstream(http.StatusBadGateway, err, "The mail domain is %s now; the mail server takes it on its next pass within 10 minutes", d)
	}
	return nil
}

// SyncMailDomain gives the mail server the mail domain ConfigMap
// cell.OwnMail names, and the relay for apps' mail: the admin's outside
// server while the cell sends its own mail through it (E-341). It runs
// before each setup pass of the server.
func (s *Server) SyncMailDomain(ctx context.Context) error {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil || s.Mailboxes == nil {
		return err
	}
	s.Mailboxes.SetDomain(o.domain)
	s.Mailboxes.SetLater(o.later(s.now()))
	var sec corev1.Secret
	err = s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &sec)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	var relay *stalwart.Relay
	if err == nil {
		m, err := cell.ReadMail(sec.Data)
		if err != nil {
			return err
		}
		if m.Host != cell.OwnMailHost {
			relay = &stalwart.Relay{Host: m.Host, Port: m.Port, Username: m.Username, Password: m.Password, TLS: m.TLS}
		}
	}
	s.Mailboxes.SetRelay(relay)
	// Its mail goes through the malware scanner once the operator runs it
	// for mail (E-470).
	st, err := cell.ReadScanState(ctx, s.Kube)
	if err != nil {
		return err
	}
	if st.Mail {
		s.Mailboxes.SetScanner(net.JoinHostPort(cell.Scan+"."+cell.SystemNamespace+".svc.cluster.local", strconv.Itoa(cell.ScanMilter)))
	}
	return nil
}

func (s *Server) getMail(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	m, err := s.Identity.GetMail(r.Context())
	if err != nil {
		return identityError(err)
	}
	v, err := s.mailView(r.Context(), m)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// getRevoking names the people whose mail passwords wait to be revoked
// (E-215), apart from the mail settings: a relay the identity provider
// cannot answer for hides no one, and a list it cannot read hides no
// settings. The own mail server starts closed to mail apps while they wait;
// one that already runs may still take the passwords.
func (s *Server) getRevoking(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx, cancel := context.WithTimeout(r.Context(), heldFor)
	defer cancel()
	_, names, err := s.heldMail(ctx)
	if err != nil {
		return upstream(http.StatusBadGateway, err, "I cannot tell whose mail passwords are still being switched off")
	}
	writeJSON(w, http.StatusOK, map[string][]string{"revoking": append([]string{}, names...)})
	return nil
}

type mailRequest struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	TLS      bool   `json:"tls"`
	Own      bool   `json:"own"`
}

// check checks what it can without the cell, and fills in the port.
func (req *mailRequest) check() error {
	if req.Own {
		if req.Host != "" || req.Port != 0 || req.Username != "" || req.Password != "" || req.From != "" || req.TLS {
			return errorf(http.StatusBadRequest, "own: the cell's own mail server takes no host, port, login, sender or tls")
		}
		return nil
	}
	if req.Host == cell.OwnMailHost {
		return errorf(http.StatusBadRequest, "This is the cell's own mail server | It is not entered like one from outside. | Choose the cell's own mail server instead.")
	}
	if req.Port == 0 {
		req.Port = 587
		if req.TLS {
			req.Port = 465
		}
	}
	// This port speaks TLS from the start everywhere (RFC 8314); without it
	// both sides would wait for the other.
	if req.Port == 465 {
		req.TLS = true
	}
	if req.Host == "" || net.ParseIP(req.Host) == nil && !validHost(req.Host) {
		return errorf(http.StatusBadRequest, "This is no server address | It looks like smtp.example.com. | Check it for a typo.")
	}
	if req.Port < 1 || req.Port > 65535 {
		return errorf(http.StatusBadRequest, "This is no port | It is a number between 1 and 65535. | The program's documentation names it.")
	}
	if a, err := mail.ParseAddress(req.From); err != nil || a.Address != req.From {
		return errorf(http.StatusBadRequest, "This is no address to send from | It looks like cell@example.com. | Check it for a typo.")
	}
	return nil
}

func (s *Server) setMail(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req mailRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := req.check(); err != nil {
		return err
	}
	if req.Own {
		return s.setOwnMail(w, r)
	}
	// Secret cell-mail is the one truth (E-82): the operator sets the
	// identity's mail stage from it, which sends invites, and mails warnings
	// with it. The last admin to save wins in both.
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}}
	// An empty password keeps the one set before for the same server and
	// login; it never goes to another server.
	if req.Username != "" && req.Password == "" {
		if err := s.Kube.Get(r.Context(), client.ObjectKeyFromObject(secret), secret); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		if string(secret.Data["host"]) == req.Host && string(secret.Data["username"]) == req.Username {
			req.Password = string(secret.Data["password"])
		}
	}
	if (req.Username == "") != (req.Password == "") {
		return errorf(http.StatusBadRequest, "The password is missing | Server or name changed, so the old one is not sent there. | Enter it again.")
	}
	m := keycloak.Mail{Host: req.Host, Port: req.Port, Username: req.Username, Password: req.Password, From: req.From, TLS: req.TLS}
	check := s.CheckMail
	if check == nil {
		check = checkSMTP
	}
	if err := check(r.Context(), m); err != nil {
		return mailSaidNo(m, err)
	}
	return s.saveMail(w, r, m)
}

// relayNow gives the own mail server the new way out for apps' mail at once,
// or as soon as it answers: one that restarts right now would hear of it only
// with the setup pass, and send the apps' mail the old way for up to 10 minutes
// (E-1459).
func (s *Server) relayNow(ctx context.Context) {
	if s.Mailboxes == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	set := func() error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := s.setupMail(ctx); !errors.Is(err, stalwart.ErrAsleep) {
			return err
		}
		return nil // it takes it when it wakes
	}
	if set() == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		_ = Retry(ctx, s.log(), "the mail server, to give it the way out for apps' mail", set)
	}()
}

// setOwnMail sends through the cell's own mail server (E-84), once it
// takes the sender and the cell reaches the mail servers of its people on
// port 25: without that its mail would only wait in its queue.
func (s *Server) setOwnMail(w http.ResponseWriter, r *http.Request) error {
	m, err := s.ownMailSends(r.Context())
	if err != nil {
		return err
	}
	return s.saveMail(w, r, m)
}

// ownMailSends is the cell's own mail server as what it sends through, once
// that works; it changes nothing but that the server runs.
func (s *Server) ownMailSends(ctx context.Context) (m keycloak.Mail, err error) {
	o, err := s.ownMail(ctx)
	if err != nil {
		return m, err
	}
	if o == nil {
		return m, errorf(http.StatusBadRequest, "This cell sends its mail through another server | So there are no mailboxes here. | An admin can set up the cell's own under Mail (getMail)")
	}
	domains, err := s.outsideDomains(ctx, o)
	if err != nil {
		return m, err
	}
	needAddress := "Give a person a mail address outside " + o.domain + " first."
	if len(domains) == 0 {
		return m, errorf(http.StatusBadRequest, "The cell has nobody to try it with | It tests whether mail gets out by reaching the mail server of a person's outside address. | %s", needAddress)
	}
	if err := s.delivers(ctx, domains); errors.Is(err, errNoMailServer) {
		return m, errorf(http.StatusBadRequest, "The cell has nobody to try it with | None of the outside addresses it knows takes mail. | %[2]s | raw: %[1]v", err, needAddress)
	} else if err != nil {
		return m, &Error{Status: http.StatusBadRequest, Code: "mail-blocked", Msg: "This server may not send mail to others yet", Raw: err.Error(),
			Detail: "Most hosts keep that way closed on new servers until you ask them to open port 25 for outgoing mail. Nothing was changed.",
			Next:   []Step{{Text: "See what to ask your host for.", Operation: "getStepElsewhere"}, {Text: "Until then, send through a mailbox you have.", Operation: "setMail"}}}
	}
	// Only now: a host that blocks port 25 has no use for the server.
	if err := s.startMail(ctx, o); err != nil {
		return m, err
	}
	m = keycloak.Mail{Host: cell.OwnMailHost, Port: cell.OwnMailPort, From: o.from()}
	check := s.CheckMail
	if check == nil {
		check = checkSMTP
	}
	if err := check(ctx, m); err != nil {
		if s.MailStarting(ctx) {
			return m, mailStarts(err)
		}
		return m, errorf(http.StatusBadRequest, "The cell's own mail server does not answer | Nothing was changed. | Try again in a minute. | raw: %v", err)
	}
	return m, nil
}

// outsideDomains are the domains of people's mail addresses that are not the
// own server's: what it can try its way out with.
func (s *Server) outsideDomains(ctx context.Context, o *ownMail) ([]string, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	// The cell's own domain is the server being switched on, which says
	// nothing about reaching others (E-274).
	// With a mail domain of its own, the cell domain's MX still names
	// this server (E-340).
	own := []string{strings.ToLower(o.domain), strings.ToLower(o.cellDomain)}
	var domains []string
	for _, u := range users {
		if _, d, ok := strings.Cut(u.Email, "@"); ok && !slices.Contains(own, strings.ToLower(d)) && !slices.Contains(domains, strings.ToLower(d)) {
			domains = append(domains, strings.ToLower(d))
		}
	}
	return domains, nil
}

// delivers tries the way to other mail servers.
func (s *Server) delivers(ctx context.Context, domains []string) error {
	if s.CheckDelivery != nil {
		return s.CheckDelivery(ctx, domains)
	}
	return checkDelivery(ctx, s.resolver(), (&net.Dialer{}).DialContext, domains)
}

// errNoMailServer: none of the domains has a mail server to try.
var errNoMailServer = errors.New("no mail server takes mail")

// checkDelivery connects to port 25 of the domains' mail servers, in their
// order, and reads a greeting; it sends nothing. A domain without MX
// records takes mail at its own address (RFC 5321 5.1); a null MX none.
func checkDelivery(ctx context.Context, dns Resolver, dial func(ctx context.Context, network, addr string) (net.Conn, error), domains []string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var tried []string
	for _, d := range domains {
		var hosts []string
		mxs, err := dns.LookupMX(ctx, d)
		var dnsErr *net.DNSError
		switch {
		case err == nil:
			for _, mx := range mxs {
				if h := strings.TrimSuffix(mx.Host, "."); h != "" {
					hosts = append(hosts, h)
				}
			}
		case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
			hosts = []string{d}
		}
		for _, host := range hosts {
			tried = append(tried, host)
			if greets(ctx, dial, host) {
				return nil
			}
		}
	}
	if len(tried) == 0 {
		return fmt.Errorf("%w for %s", errNoMailServer, strings.Join(domains, ", "))
	}
	return fmt.Errorf("port 25 of %s is not reachable from the cell; many hosting providers block it until asked", strings.Join(tried, ", "))
}

// greets reports whether host answers on port 25 with an SMTP greeting.
func greets(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error), host string) bool {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := dial(ctx, "tcp", net.JoinHostPort(host, "25"))
	if err != nil {
		return false
	}
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		_ = conn.Close()
		return false
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return false
	}
	_ = c.Close()
	return true
}

// keepMail writes Secret cell-mail and sends what waited for it.
func (s *Server) keepMail(ctx context.Context, m keycloak.Mail) error {
	if err := s.upsertSecret(ctx, cell.SystemNamespace, cell.MailSettings, m.Data()); err != nil {
		return err
	}
	s.relayNow(ctx)
	s.bringMissed(ctx, cell.ByMail)
	return nil
}

// saveMail writes Secret cell-mail and answers with the settings.
func (s *Server) saveMail(w http.ResponseWriter, r *http.Request, m keycloak.Mail) error {
	if err := s.keepMail(r.Context(), m); err != nil {
		return err
	}
	v, err := s.mailView(r.Context(), &m)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func validHost(h string) bool {
	if len(h) > 253 {
		return false
	}
	for _, c := range h {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// mailSaidNo is why a mail server cannot be used: the login, the sender or
// the way there, each with its own way out.
func mailSaidNo(m keycloak.Mail, err error) *Error {
	var dns *net.DNSError
	var said *textproto.Error
	switch {
	case errors.Is(err, cell.ErrMailLogin) && errors.As(err, &said):
		return errorf(http.StatusBadRequest, "The mail server does not take this name or password | It answers, but it refuses the login. | Enter the password again. Some providers want one made for programs, an app password from the settings of your mailbox. | raw: %v", err)
	case errors.As(err, &said):
		return errorf(http.StatusBadRequest, "This login may not send as %s | The mail server took the password and refused the sender. | Send from the address the login belongs to. | raw: %v", m.From, err)
	case errors.As(err, &dns) && dns.IsNotFound:
		return errorf(http.StatusBadRequest, "There is no mail server called %s | The internet does not know this name. | Check it for a typo. | raw: %v", m.Host, err)
	}
	return errorf(http.StatusBadRequest, "The mail server does not answer | The cell found no way in at %s, port %d. | Check server and port; your mail provider shows both under SMTP. | raw: %v", m.Host, m.Port, err)
}

// checkSMTP connects with TLS, logs in and has the sender accepted; it
// sends nothing.
func checkSMTP(ctx context.Context, m keycloak.Mail) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, err := m.Dial(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := c.Mail(m.From); err != nil {
		return fmt.Errorf("sender %s: %w", m.From, err)
	}
	return c.Quit()
}

type inviteView struct {
	Mailed   bool       `json:"mailed"`
	Link     string     `json:"link,omitempty"`
	Password string     `json:"password,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
}

// inviteUser mails an invite link or returns a one-time password. Both are
// credentials, so they are never logged.
func (s *Server) inviteUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := s.appInvites(r.Context(), c, r.PathValue("name")); err != nil {
		return err
	}
	company, err := cell.ReadCompany(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	inv, err := s.invite(keycloak.WithInviter(r.Context(), c.Username, company), r.PathValue("name"), inviteValid)
	if err != nil {
		return err
	}
	v := inviteView{Mailed: inv.Mailed, Link: inv.Link, Password: inv.Password}
	if !inv.Expires.IsZero() {
		e := inv.Expires.UTC()
		v.Expires = &e
	}
	did(r.Context(), nil, "inviteUser", "user/"+r.PathValue("name"))
	writeJSON(w, http.StatusCreated, v)
	return nil
}

// invite mails the person an invite link valid for the given time, or
// gives a one-time password where the cell sends no mail or no mail reaches
// them: they have no address, or the cell's own mail server keeps theirs. A
// mailbox here opens with the sign-in the invite is for, and its mail
// passwords end with a lost second factor (E-785).
func (s *Server) invite(ctx context.Context, name string, valid time.Duration) (keycloak.Invite, error) {
	o, err := s.ownMail(ctx)
	if err != nil {
		return keycloak.Invite{}, err
	}
	// The lock keeps the address as checked until the invite is out.
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return keycloak.Invite{}, err
	}
	defer unlock()
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return keycloak.Invite{}, identityError(err)
	}
	u, ok := userNamed(users, name)
	if !ok {
		return keycloak.Invite{}, errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", name)
	}
	if isGuest(u.Groups) {
		apps, until, err := s.letInWords(ctx, u)
		if err != nil {
			return keycloak.Invite{}, err
		}
		ctx = keycloak.WithLetIn(ctx, apps, until)
	}
	kept, err := s.keepsMail(ctx, o, u.Email)
	if err != nil {
		return keycloak.Invite{}, err
	}
	inv, err := s.Identity.InviteUser(ctx, name, valid, !kept)
	if err != nil {
		return keycloak.Invite{}, s.notInvited(ctx, u, err)
	}
	return inv, nil
}

// inviteNew mails the invite of an account just made, in the same step. An
// account no mail reaches stays without one: its one-time password is made
// when somebody is there to read it (inviteUser), and until then the account
// shows that it has no invite; why says the reason.
func (s *Server) inviteNew(ctx context.Context, u *keycloak.User, c *Caller) (why string, err error) {
	if why, err = s.noInviteMail(ctx, u.Username, u.Email); err != nil || why != "" {
		return why, err
	}
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return "", err
	}
	send, cancel := detached(ctx)
	defer cancel()
	inv, err := s.invite(keycloak.WithInviter(send, c.Username, company), u.Username, inviteValid)
	var said *Error
	if errors.As(err, &said) && said.Code == inviteNotSent {
		said.Detail += " There is no account yet either, so nothing is half done."
	}
	if err != nil || !inv.Mailed {
		return "", err
	}
	u.Invite = &keycloak.InviteNote{At: s.now(), Expires: inv.Expires, By: c.Username}
	return "", nil
}

// inviteNotSent is the code of an invite the mail server did not take.
const inviteNotSent = "invite-not-sent"

// notInvited says why a person got no invite. The sign-in only knows that its
// mail did not go out, so the mail server is asked for the reason.
func (s *Server) notInvited(ctx context.Context, u keycloak.User, err error) error {
	var ke *keycloak.Error
	if !errors.As(err, &ke) || ke.Status < 500 || !strings.Contains(ke.Body, "email") {
		return identityError(err)
	}
	m, e := s.Identity.GetMail(ctx)
	if e != nil || m == nil {
		return identityError(err)
	}
	v := &Error{Status: http.StatusBadGateway, Code: inviteNotSent, Msg: "The invitation to " + cmp.Or(u.Name, u.Username) + " did not go out", Raw: err.Error(),
		Detail: "The mail server takes the cell's mail, only not the one to " + u.Email + ".",
		Next:   []Step{{Text: "Check the address for a typo, then send it again.", Operation: "updateUser"}}}
	check := s.CheckMail
	if check == nil {
		check = checkSMTP
	}
	if e := check(ctx, *m); e != nil {
		why := mailSaidNo(*m, e)
		v.Detail, v.Raw = why.Msg+". "+why.Detail, why.Raw
		v.Next = []Step{{Text: why.Next[0].Text, Operation: "setMail"}}
	}
	return v
}

// holds tells whether an address is on a domain of the cell's own mail
// server.
func (o *ownMail) holds(address string) bool {
	_, d, _ := strings.Cut(address, "@")
	return o != nil && d != "" && (strings.EqualFold(d, o.domain) || strings.EqualFold(d, o.cellDomain))
}

// keepsMail tells whether mail to an address ends here: in a mailbox of the
// cell's own mail server, or with nobody. A company can run its cell under
// the domain its mailboxes at a provider have: then the domain's MX names the
// provider, and what the cell sends through another server gets there. Its
// own server would look for the mailbox at home.
func (s *Server) keepsMail(ctx context.Context, o *ownMail, address string) (bool, error) {
	if !o.holds(address) {
		return false, nil
	}
	m, err := s.Identity.GetMail(ctx)
	if err != nil {
		return false, identityError(err)
	}
	if m == nil || m.Own() {
		return true, nil
	}
	if at := s.mailAtOf(ctx, address); at == nil || strings.EqualFold(at.At, o.host()) {
		return true, nil
	}
	if s.Mailboxes == nil {
		return false, nil
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		s.log().Info("whose mailbox an address is was not checked, so it counts as one here", "error", err)
		return true, nil
	}
	name, _, _ := strings.Cut(address, "@")
	return slices.ContainsFunc(boxes, func(b stalwart.Mailbox) bool { return strings.EqualFold(b.Name, name) }), nil
}
