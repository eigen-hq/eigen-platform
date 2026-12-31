// Package cell reads the cell configuration written by deploy/bootstrap.sh and
// provides clients that reach the cell the way a user does.
package cell

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

const (
	SystemNamespace = "cell-system"
	// Ingress is the cell's entrance as the platform's own parts reach it.
	Ingress = "traefik.kube-system.svc.cluster.local"
	// ConfigName is the ConfigMap with the cell's own config (LoadConfig).
	ConfigName = "cell-config"
	// HostPortsConfigMap holds, in "ports", what the cell's machine listens
	// on itself at the cell's address ("tcp/22 udp/5353"), as internal/program/hostports
	// last saw it (E-214).
	HostPortsConfigMap = "cell-host-ports"
	// Issuer is the ClusterIssuer every cell certificate comes from.
	Issuer = "cell"
	// AgentGroup gives its members the agent role in the platform API.
	AgentGroup = "cell-agents"
	// AdminGroup gives its members the admin role in the platform API.
	AdminGroup = "cell-admins"
	// GuestGroup are the people from outside, who open only the apps they
	// were let in to (E-939).
	GuestGroup = "cell-guests"
	// AgentPrefix and an Agent's name are the name of the agent's
	// credentials (a Secret) and its Deployment in SystemNamespace (E-97).
	AgentPrefix = "cell-agent-"
	// MetricsURL is the cell's metrics store (E-87); it answers the
	// Prometheus query API.
	MetricsURL = "http://cell-metrics.cell-system.svc.cluster.local:8428"
	// AppToolsPort is the MCP gateway's listener that only the platform
	// API reaches (E-143).
	AppToolsPort = 3001
	// SpeechURL is the speech model in the cell (E-162); only the platform
	// API reaches it. It speaks the OpenAI transcription API.
	SpeechURL = "http://cell-speech.cell-system.svc.cluster.local"
	// TTSAddr is the voice that reads answers aloud (E-210), a Wyoming
	// server; only the platform API reaches it.
	TTSAddr = "cell-tts.cell-system.svc.cluster.local:10200"
	// UserHeader names the person to an app behind the login proxy.
	UserHeader = "X-Auth-Request-Preferred-Username"
	// APIURL is the platform API inside the cell.
	APIURL = "http://cell-api.cell-system.svc.cluster.local"
	// AppEventsSecret holds, in key AppEventsKey, the key the platform signs
	// an app's events with (E-495), as Standard Webhooks writes it.
	AppEventsSecret = "cell-events"
	AppEventsKey    = "secret"
	// AppTracesSecret holds, in key AppTracesKey, the key the platform sends
	// an app the agents' traces with (E-774), in the app's namespace.
	AppTracesSecret = "cell-traces"
	AppTracesKey    = "key"
	// AppContextSecret holds, in key AppContextKey, the key an app that
	// needs.context writes to the context index with (E-239), in the
	// app's namespace.
	AppContextSecret = "cell-context"
	AppContextKey    = "key"
	// TurnSecret in the system namespace holds the secret of each app that
	// needs.turn under the app's name, which the cell's TURN server takes
	// (E-252, E-257); the app gets its own as a copy of the name in its
	// namespace, in key TurnKey.
	TurnSecret = "cell-turn"
	TurnKey    = "secret"
	// TurnPort is the TURN server's port on the cell's address (UDP and
	// TCP), TurnRelayFirst to TurnRelayLast its relay ports (UDP);
	// MeshSTUNPort is the mesh relay's STUN (UDP, E-56).
	TurnPort       = 3478
	TurnRelayFirst = 49152
	TurnRelayLast  = 49407
	MeshSTUNPort   = 41478
)

// AppDocumentsURL is where the app name writes its documents (E-239).
func AppDocumentsURL(name string) string { return APIURL + "/v0/apps/" + name + "/documents" }

// The connector that brings an app's content into the context index runs
// as Connector in the app's namespace and answers what a person may read at
// ConnectorCheckPath (E-479).
const (
	Connector = "cell-connector"
	// Computer names an app's computer and marks its pod (E-1616).
	Computer = "cell-computer"
	// ConnectorLookPath answers what an app the platform reads itself holds
	// right now (E-920).
	ConnectorLookPath  = "/look"
	ConnectorPort      = 8080
	ConnectorCheckPath = "/check"
)

// ConnectorURL is where the API asks the connector of the app name.
func ConnectorURL(name string) string {
	return fmt.Sprintf("http://%s.app-%s.svc.cluster.local:%d", Connector, name, ConnectorPort)
}

// AgentAccount is the account in the identity of the Agent name with UID
// uid (E-97). A later Agent of the name is another account, so nothing the
// earlier one held counts for it.
func AgentAccount(name, uid string) string { return AgentPrefix + name + "." + uid }

// NewsID names the platform's news of a change by its text (E-109): the
// operator records which news it told, the API which news a receipt
// answered.
func NewsID(text string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	return fmt.Sprintf("%08x", h.Sum32())
}

// SeenID names how a change stands that ended (E-1703): what an agent read of
// it in its task is no news to it. The API records it as the agent reads the
// change, the operator looks for it before it tells the task. A check that
// passes on the way to the end of the watch changes nothing about it.
func SeenID(cr *cellv1.ChangeRequest) string {
	said, over := string(cr.Status.Phase), true
	for i := range cr.Spec.Checks {
		if i >= len(cr.Status.Checks) {
			over = false
			continue
		}
		switch state := cr.Status.Checks[i].State; state {
		case "", "Ended":
			over = false
		case "Failed", "Inconclusive":
			said += fmt.Sprintf(" %d %s", i, state)
		}
	}
	return cellv1.SeenPrefix + NewsID(fmt.Sprintf("%s %t", said, over))
}

// AgentOf is the Agent name and UID of an agent's account; ok is false for
// every other username.
func AgentOf(account string) (name, uid string, ok bool) {
	name, uid, ok = strings.Cut(strings.TrimPrefix(account, AgentPrefix), ".")
	return name, uid, ok && name != "" && uid != "" && account == AgentAccount(name, uid)
}

// OperatorAccount is who the platform's own news to a task is by.
const OperatorAccount = "cell-operator"

// Who names an account in a sentence a person reads: an agent by its name,
// the operator as the platform, anyone else as they sign in.
func Who(account string) string {
	if name, _, ok := AgentOf(account); ok {
		return "the " + strings.ToUpper(name[:1]) + name[1:] + " agent"
	}
	if account == OperatorAccount {
		return "the platform"
	}
	return account
}

// CannotGoOn says why no agent could go on in task t after a reply, or
// "": the task was not worked on by an agent, or its agent is
// gone, being deleted, made again (another UID) or no longer takes such
// tasks. A person's reply (E-99) and the platform's news (E-109) both
// need an agent that goes on.
func CannotGoOn(ctx context.Context, c client.Reader, t *cellv1.Task) (string, error) {
	name, uid, ok := AgentOf(t.Status.Assignee)
	if !ok {
		return fmt.Sprintf("task %s was not worked on by an agent", t.Name), nil
	}
	var a cellv1.Agent
	err := c.Get(ctx, client.ObjectKey{Name: name}, &a)
	if client.IgnoreNotFound(err) != nil {
		return "", err
	}
	if err != nil || string(a.UID) != uid || !a.DeletionTimestamp.IsZero() || !a.Spec.Takes(t.Spec.Kind, t.Spec.App) {
		return fmt.Sprintf("agent %s that worked on task %s is gone or no longer takes it", name, t.Name), nil
	}
	return "", nil
}

// Config is the cell-system/cell-config ConfigMap.
type Config struct {
	Domain  string
	TLS     string // selfsigned | acme
	Storage string // local-path | longhorn
	// Address is the cell's address on its network, where app ports open
	// (E-214); empty on a local cell, whose apps are reached inside it only.
	Address string
	// PublicAddress is where devices reach Address: the same, or the
	// router's address in front of it (1:1 NAT).
	PublicAddress string
	// Address6 is the cell's IPv6 address, where it answers like on
	// Address (E-435): its first machine's, empty while that has none.
	// No router translates IPv6, so devices reach it as it is.
	Address6 string
	// Wildcard: one certificate for every host below Domain serves the
	// platform's services and the apps (E-422, E-604), so none asks for
	// one of its own.
	Wildcard bool
	// ACMEEmail hears from Let's Encrypt; empty without its certificates.
	ACMEEmail string
	// AppsDomain is the second domain people's own apps answer under
	// (E-500): another registrable domain than Domain, so an own app's
	// scripts never get or set the cell's cookies. Empty: they answer
	// under Domain, which only admins' own apps may.
	AppsDomain string
	// NamesURL is the naming service (E-55), which also checks from
	// outside which of the cell's ports the internet reaches (E-538);
	// empty: none.
	NamesURL string
	// PublicResolvers are DNS resolvers on the internet, host:port, which
	// say whether a device's name is public (E-538) and what receivers of
	// the cell's mail see (E-638).
	PublicResolvers []string
	// Release is the platform's release the installer brought last; a clone's
	// commit on a cell installed from one, which takes no releases (E-750).
	Release string
	// Releases is where the platform publishes them, and Early that this
	// cell takes them before the others (CELL_UPDATES=early).
	Releases string
	Early    bool
}

// InstallerURL is where the public installer of the platform's releases
// is served (installation.md); a move names it in the new server's
// command (E-616).
const InstallerURL = "https://get.eigen-platform.com"

// WildcardCert is the Certificate, and its Secret, of the cell's wildcard
// (E-422), in the system namespace.
const WildcardCert = "cell-wildcard"

// ServiceCert is the Certificate, and its Secret, a platform service of the
// system namespace serves (auth, mail): the wildcard on a cell that has
// one (E-604), else the service's own.
func (c Config) ServiceCert(service string) string {
	if c.Wildcard {
		return WildcardCert
	}
	return service + "-tls"
}

func LoadConfig(ctx context.Context, c client.Reader) (Config, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: ConfigName}, &cm); err != nil {
		return Config{}, fmt.Errorf("read cell config: %w", err)
	}
	cfg := Config{Domain: cm.Data["domain"], TLS: cm.Data["tls"], Storage: cm.Data["storage"], Address: cm.Data["address"], PublicAddress: cm.Data["publicAddress"], Address6: cm.Data["address6"], Wildcard: cm.Data["wildcard"] == "true", AppsDomain: cm.Data["appsDomain"], ACMEEmail: cm.Data["acmeEmail"],
		NamesURL: strings.TrimSuffix(cm.Data["namesUrl"], "/"), PublicResolvers: strings.FieldsFunc(cm.Data["publicResolvers"], func(r rune) bool { return r == ',' || r == ' ' }),
		Release: cm.Data["release"], Releases: strings.TrimSuffix(cm.Data["releases"], "/"), Early: cm.Data["updates"] == "early"}
	if cfg.PublicAddress == "" {
		cfg.PublicAddress = cfg.Address
	}
	if cfg.Domain == "" {
		return Config{}, fmt.Errorf("cell config has no domain")
	}
	return cfg, nil
}

// PlatformHosts are the platform's own names under the cell's domain, without
// the mail server's.
var PlatformHosts = []string{"api", "assistant", "auth", "console", "mcp", "mesh", "models", "start"}

// Host returns the full hostname of a subdomain in this cell.
func (c Config) Host(subdomain string) string { return subdomain + "." + c.Domain }

// AppHost is where people open an app: a person's own app under the second
// domain once the cell has a usable one (E-500).
func (c Config) AppHost(subdomain string, own bool) string {
	if own && c.AppsDomainProblem() == "" {
		return subdomain + "." + c.AppsDomain
	}
	return c.Host(subdomain)
}

// AppsDomainProblem says why own apps cannot answer under a second domain;
// "" when they can. A subdomain of the cell's domain is no second domain:
// browsers count both as one site and share cookies between them.
func (c Config) AppsDomainProblem() string {
	if c.AppsDomain == "" {
		return "the cell has no second domain for own apps"
	}
	a, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(c.AppsDomain))
	if err != nil {
		return "the second domain " + c.AppsDomain + " is no domain: " + err.Error()
	}
	if d, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(c.Domain)); err == nil && d == a {
		return "the second domain " + c.AppsDomain + " is part of " + d + " like the cell's domain: browsers share cookies between them"
	}
	return ""
}

// DomainProblem says why this cell cannot serve name as an app's own
// domain (E-330); "" when it can. A name under the cell's domain is a
// subdomain, reserved like one; the cell's own apex is free. Let's Encrypt
// checks the name over the internet (HTTP-01, also on a cell of the naming
// service, E-441), so the cell needs an address there; a self-signed cell
// is a local one.
func (c Config) DomainProblem(name string) string {
	switch {
	case strings.HasSuffix(name, "."+c.Domain):
		return name + " is a name of the cell's domain: give the app that subdomain instead"
	case c.TLS == "selfsigned":
		return "own domains need a cell reachable from the internet; this one is a local cell with self-signed certificates"
	case c.PublicAddress == "":
		return "own domains need a cell with a public address"
	case !onInternet(c.PublicAddress):
		return "own domains need a cell reachable from the internet; its address " + c.PublicAddress + " is inside a private network"
	}
	return ""
}

// Public tells whether devices on the internet reach PublicAddress.
func (c Config) Public() bool { return onInternet(c.PublicAddress) }

// onInternet tells whether addr is one the internet routes to.
func onInternet(addr string) bool {
	a, err := netip.ParseAddr(addr)
	return err == nil && oci.Public(a)
}

// DomainRecord is the record that points name at the cell: A or AAAA to
// its public address.
func (c Config) DomainRecord(name string) *cellv1.DNSRecord {
	r := &cellv1.DNSRecord{Type: "A", Name: name, Value: c.PublicAddress}
	if strings.Contains(c.PublicAddress, ":") {
		r.Type = "AAAA"
	}
	return r
}

// DomainRecord6 is the AAAA record that points name at the cell's IPv6
// address beside DomainRecord (E-435), nil while the cell has none.
func (c Config) DomainRecord6(name string) *cellv1.DNSRecord {
	if c.Address6 == "" || strings.Contains(c.PublicAddress, ":") {
		return nil
	}
	return &cellv1.DNSRecord{Type: "AAAA", Name: name, Value: c.Address6}
}

// Addresses are the cell's own addresses on its machine, where it takes
// its ports: Address, and Address6 when it has one.
func (c Config) Addresses() []string {
	if c.Address == "" || c.Address6 == "" {
		return []string{c.Address}
	}
	return []string{c.Address, c.Address6}
}

// PublicDNS looks names up as the internet sees them, asking the cell's
// public resolvers in turn: the cluster DNS answers the names the cell
// serves itself (E-538).
type PublicDNS struct{ resolvers []string }

// PublicDNS is public DNS, asked of the cell's public resolvers.
func (c Config) PublicDNS() PublicDNS { return PublicDNS{c.PublicResolvers} }

// publicAnswer is how long one public resolver may take to answer.
const publicAnswer = 3 * time.Second

// askPublic asks each resolver until one answers, also that there is no
// such record: only when none does is it another error.
func askPublic[T any](ctx context.Context, p PublicDNS, name string, ask func(context.Context, *net.Resolver) (T, error)) (T, error) {
	var none T
	err := errors.New("the cell names no public DNS resolver (publicResolvers)")
	for _, at := range p.resolvers {
		r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, at)
		}}
		one, cancel := context.WithTimeout(ctx, publicAnswer)
		var out T
		out, err = ask(one, r)
		cancel()
		var dnsErr *net.DNSError
		if err == nil || errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return out, err
		}
	}
	return none, fmt.Errorf("asking public DNS for %s: %w", name, err)
}

// absolute keeps the search path of the pod out of a lookup of name.
func absolute(name string) string { return strings.TrimSuffix(name, ".") + "." }

func (p PublicDNS) LookupTXT(ctx context.Context, name string) ([]string, error) {
	return askPublic(ctx, p, name, func(ctx context.Context, r *net.Resolver) ([]string, error) { return r.LookupTXT(ctx, absolute(name)) })
}

func (p PublicDNS) LookupMX(ctx context.Context, name string) ([]*net.MX, error) {
	return askPublic(ctx, p, name, func(ctx context.Context, r *net.Resolver) ([]*net.MX, error) { return r.LookupMX(ctx, absolute(name)) })
}

func (p PublicDNS) LookupHost(ctx context.Context, name string) ([]string, error) {
	return askPublic(ctx, p, name, func(ctx context.Context, r *net.Resolver) ([]string, error) { return r.LookupHost(ctx, absolute(name)) })
}

func (p PublicDNS) LookupCNAME(ctx context.Context, name string) (string, error) {
	return askPublic(ctx, p, name, func(ctx context.Context, r *net.Resolver) (string, error) { return r.LookupCNAME(ctx, absolute(name)) })
}

func (p PublicDNS) LookupAddr(ctx context.Context, addr string) ([]string, error) {
	return askPublic(ctx, p, addr, func(ctx context.Context, r *net.Resolver) ([]string, error) { return r.LookupAddr(ctx, addr) })
}

// PublicAddrs are the addresses public DNS gives name (E-538); none when
// public DNS does not know it.
func (c Config) PublicAddrs(ctx context.Context, name string) ([]netip.Addr, error) {
	addrs, err := askPublic(ctx, c.PublicDNS(), name, func(ctx context.Context, r *net.Resolver) ([]netip.Addr, error) {
		return r.LookupNetIP(ctx, "ip", absolute(name))
	})
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return nil, nil
	}
	for i, a := range addrs {
		addrs[i] = a.Unmap()
	}
	return addrs, err
}

// LoadCA returns the cell root CA (PEM) for self-signed cells, nil otherwise.
func LoadCA(ctx context.Context, c client.Reader, cfg Config) ([]byte, error) {
	if cfg.TLS != "selfsigned" {
		return nil, nil
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cert-manager", Name: "cell-ca"}, &s); err != nil {
		return nil, fmt.Errorf("read cell CA: %w", err)
	}
	return s.Data["ca.crt"], nil
}

// HTTPClient trusts the system roots for every host and the cell CA only for
// hosts in the cell's domains. *.localhost goes to the loopback address
// (RFC 6761), so it works against a local cell without any DNS setup.
func (c Config) HTTPClient(caPEM []byte) (*http.Client, error) {
	system, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("system cert pool: %w", err)
	}
	tlsCfg := &tls.Config{RootCAs: system, MinVersion: tls.VersionTLS12}
	if len(caPEM) > 0 {
		cellRoots := x509.NewCertPool()
		if !cellRoots.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("cell CA is not valid PEM")
		}
		// Standard verification is replaced, not skipped: VerifyConnection
		// checks the chain against the roots that belong to the host.
		tlsCfg.InsecureSkipVerify = true
		tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("tls: no server certificate")
			}
			if cs.ServerName == "" {
				return fmt.Errorf("tls: refusing connection without server name (IP address?)")
			}
			roots := system
			if InDomain(cs.ServerName, c.Domain) || c.AppsDomain != "" && InDomain(cs.ServerName, c.AppsDomain) {
				roots = cellRoots
			}
			opts := x509.VerifyOptions{DNSName: cs.ServerName, Roots: roots, Intermediates: x509.NewCertPool()}
			for _, between := range cs.PeerCertificates[1:] {
				opts.Intermediates.AddCert(between)
			}
			_, err := cs.PeerCertificates[0].Verify(opts)
			return err
		}
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = tlsCfg
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err == nil && InDomain(host, "localhost") {
			addr = net.JoinHostPort("127.0.0.1", port)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	return &http.Client{Transport: tr, Timeout: 15 * time.Second}, nil
}

// InDomain reports whether host is domain or one of its subdomains.
func InDomain(host, domain string) bool {
	host, domain = strings.ToLower(strings.TrimSuffix(host, ".")), strings.ToLower(domain)
	return host == domain || strings.HasSuffix(host, "."+domain)
}
