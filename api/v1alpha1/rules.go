package v1alpha1

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Reach rules (E-545): one model for who reaches an app and where it
// connects. A rule names a target (the whole app, a path, a port, or where
// the app connects), an effect and conditions. The order, the same in both
// directions:
//  1. The cell's own pass every web rule: its health checks, and the
//     devices of its mesh, which arrive through its router (E-528).
//  2. A deny whose conditions hold wins, also for every path below its own.
//  3. The allow rules (allow, signIn) of the most specific target that has
//     any are its whole list: one that holds lets the visitor in (the least
//     it asks of them wins); none holding keeps them out.
//  4. Without allow rules the app's reach (E-528) and, outward, what it
//     needs (E-386, E-491) decide, as before.
//  5. Limits and the visitor check whose conditions hold add up.
const (
	RuleIn  = "in"
	RuleOut = "out"

	RuleAllow  = "allow"
	RuleDeny   = "deny"
	RuleSignIn = "signIn"
	RuleLimit  = "limit"
	RuleCheck  = "check"
)

// Rule is one reach rule of an app (E-545).
type Rule struct {
	// Name says what the rule is for, in words, such as "offices only";
	// answers name the rule that decided by it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=80
	Name string `json:"name"`
	// Direction: in, who reaches the app (default); out, where it connects.
	// +kubebuilder:validation:Enum=in;out
	// +optional
	Direction string `json:"direction,omitempty"`
	// Effect: allow, deny, signIn (allow, after the cell's sign-in), limit
	// (what one visitor may ask, E-541) or check (the visitor check, E-541).
	// Outward only allow and deny.
	// +kubebuilder:validation:Enum=allow;deny;signIn;limit;check
	Effect string `json:"effect"`
	// Path (in, web) starts with /: the rule holds for every path that
	// begins with it, as the ingress matches. Empty: the whole app.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~%/-]*$`
	// +optional
	Path string `json:"path,omitempty"`
	// Port (in) names one of access.ports: the rule holds for it alone.
	// +kubebuilder:validation:MaxLength=15
	// +optional
	Port string `json:"port,omitempty"`
	// When: the rule holds for whoever (in) or wherever (out) matches any
	// of these. Empty: everyone, everywhere (out: the internet).
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	When []Match `json:"when,omitempty"`
	// Except: never for one who matches any of these.
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	Except []Match `json:"except,omitempty"`
	// Limit is what one visitor may ask, for effect limit.
	// +optional
	Limit *VisitorLimit `json:"limit,omitempty"`
	// Why is what the rule is for, in the words of whoever set it.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Why string `json:"why,omitempty"`
}

// Match holds when every condition it names holds; a list holds when any
// of its entries does (E-545). In: signedIn, groups, people, network, mesh,
// places, addresses, countries. Out: internet, places, addresses, apps,
// names, ports.
type Match struct {
	// SignedIn: signed in to the cell.
	SignedIn bool `json:"signedIn,omitempty"`
	// Groups: signed in and in one of these groups (a department's teams
	// count).
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	Groups []string `json:"groups,omitempty"`
	// People: signed in as one of these usernames.
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	People []string `json:"people,omitempty"`
	// Network: from the company's network, as reach network has it.
	Network bool `json:"network,omitempty"`
	// Mesh: a device in the cell's mesh.
	Mesh bool `json:"mesh,omitempty"`
	// Places: from or to one of the cell's places (setPlace).
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	Places []string `json:"places,omitempty"`
	// Addresses: from or to one of these addresses or ranges, IPv4 or IPv6.
	// +kubebuilder:validation:MaxItems=32
	// +listType=atomic
	// +kubebuilder:validation:items:MaxLength=43
	Addresses []string `json:"addresses,omitempty"`
	// Countries (ISO 3166 codes): refused until the cell can tell them.
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	Countries []string `json:"countries,omitempty"`
	// Internet: any address on the internet (out).
	Internet bool `json:"internet,omitempty"`
	// Apps: the cell's other apps, through their addresses (out).
	Apps bool `json:"apps,omitempty"`
	// Names: servers by name (out), such as api.example.com, or
	// *.example.com for every name below it: reached over TLS through the
	// app's own relay, which lets through only these names (E-547).
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:items:MaxLength=253
	// +listType=atomic
	Names []string `json:"names,omitempty"`
	// Ports (out): on one of these ports. Empty: every port and protocol.
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	Ports []RulePort `json:"ports,omitempty"`
}

// RulePort is a port an app connects to (E-545).
type RulePort struct {
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port"`
	// +kubebuilder:validation:Enum=TCP;UDP
	// +optional
	Protocol corev1.Protocol `json:"protocol,omitempty"`
}

// VisitorLimit is what one visitor (an address, an IPv6 /64) may ask (E-541).
type VisitorLimit struct {
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100000
	// +optional
	PerMinute int32 `json:"perMinute,omitempty"`
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10000000
	// +optional
	PerDay int32 `json:"perDay,omitempty"`
	// +optional
	MaxBody *resource.Quantity `json:"maxBody,omitempty"`
}

// RuleEnv is what rules name that the app does not hold: the cell's places
// and networks (E-545).
// +kubebuilder:object:generate=false
type RuleEnv struct {
	// Places by name.
	Places map[string][]netip.Prefix
	// Network is the company network as reach network takes it
	// (Network.Inside).
	Network []netip.Prefix
	// Net is the cell's own network.
	Net Network
	// Domain is the cell's domain, whose names are its own.
	Domain string
	// country stands for a class of countries while routes are compiled:
	// a condition on countries holds when it names it.
	country string
}

// Visitor is who asks to reach an app (E-545).
// +kubebuilder:object:generate=false
type Visitor struct {
	// Addr is where they come from; unset for the mesh and the cell.
	Addr netip.Addr
	// Mesh: a device in the cell's mesh.
	Mesh bool
	// Cell: the cell itself, a pod or a machine.
	Cell bool
	// Person is who is signed in; empty: nobody, or not known.
	Person string
	// Groups are the person's, the departments of their teams included.
	Groups []string
	// Country (ISO code) the visitor's address lies in; empty: not known.
	Country string
	// in, when set, says which places ("" the network) the visitor is in,
	// whatever their addresses: how two rule sets are compared.
	in map[string]bool
}

// Destination is where an app connects (E-545).
// +kubebuilder:object:generate=false
type Destination struct {
	Addr netip.Addr
	// Name: a server by its name, as the app asks for it.
	Name string
	// App: another app of the cell, at its address.
	App      bool
	Port     int32
	Protocol corev1.Protocol
	// in, as Visitor's; "internet" says the internet.
	in map[string]bool
}

// Decision is what the rules make of a visitor or a destination (E-545).
// +kubebuilder:object:generate=false
type Decision struct {
	Allow bool `json:"allow"`
	// SignIn: the cell's sign-in asks first.
	SignIn bool `json:"signIn,omitempty"`
	// Groups and People: only they get past the sign-in.
	Groups []string `json:"groups,omitempty"`
	People []string `json:"people,omitempty"`
	// Rule decided; empty: the app's reach or needs.
	Rule string `json:"rule,omitempty"`
	Why  string `json:"why" said:"platform"`
	// Limits are the limit rules that hold; Check: the visitor check.
	Limits []string `json:"limits,omitempty"`
	Check  bool     `json:"check,omitempty"`
}

func (r Rule) dir() string { return cmp.Or(r.Direction, RuleIn) }

func (r Rule) allows() bool { return r.Effect == RuleAllow || r.Effect == RuleSignIn }

// covers tells whether in-rule r holds at path (web) or port.
func (r Rule) covers(path, port string) bool {
	if port != "" {
		return r.Port == port
	}
	return r.Port == "" && strings.HasPrefix(path, r.Path)
}

// identity tells whether m asks who the visitor is.
func (m Match) identity() bool { return m.SignedIn || len(m.Groups) > 0 || len(m.People) > 0 }

// where tells whether m names where someone is or something lies.
func (m Match) where() bool {
	return m.Network || m.Mesh || len(m.Places) > 0 || len(m.Addresses) > 0 || len(m.Countries) > 0 || m.Internet || m.Apps || len(m.Names) > 0
}

func prefixesOf(s []string) []netip.Prefix {
	var out []netip.Prefix
	for _, a := range s {
		if p, err := ParseRange(a); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// ParseRange reads an address or a range from its first address.
func ParseRange(s string) (netip.Prefix, error) {
	if !strings.Contains(s, "/") {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), nil
	}
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return p, err
	}
	if p.Masked() != p {
		return p, fmt.Errorf("%s starts at %s", s, p.Masked().Addr())
	}
	return p, nil
}

func within(a netip.Addr, ps []netip.Prefix) bool {
	return a.IsValid() && slices.ContainsFunc(ps, func(p netip.Prefix) bool { return p.Contains(a.Unmap()) })
}

func (v Visitor) inNetwork(env *RuleEnv) bool {
	switch {
	case v.in != nil:
		return v.in[""]
	case v.Mesh:
		return true // reach network takes the mesh's devices in (E-528)
	}
	return within(v.Addr, env.Network)
}

func (v Visitor) inPlace(env *RuleEnv, name string) bool {
	switch {
	case v.in != nil:
		return v.in[name]
	case v.Mesh:
		return false
	}
	return within(v.Addr, env.Places[name])
}

// whereHolds tells whether the conditions of m on where the visitor is hold.
func (m Match) whereHolds(env *RuleEnv, v Visitor) bool {
	return (!m.Network || v.inNetwork(env)) && (!m.Mesh || v.Mesh) &&
		(len(m.Places) == 0 || slices.ContainsFunc(m.Places, func(n string) bool { return v.inPlace(env, n) })) &&
		(len(m.Addresses) == 0 || !v.Mesh && within(v.Addr, prefixesOf(m.Addresses))) &&
		(len(m.Countries) == 0 || !v.Mesh && slices.Contains(m.Countries, v.Country))
}

// whoHolds tells whether the person signed in meets m.
func (m Match) whoHolds(v Visitor) bool {
	return v.Person != "" && (len(m.Groups) == 0 || slices.ContainsFunc(m.Groups, func(g string) bool { return slices.Contains(v.Groups, g) })) &&
		(len(m.People) == 0 || slices.Contains(m.People, v.Person))
}

// excepted tells whether an exception of r holds for v (by where alone:
// exceptions name no one).
func (r Rule) excepted(env *RuleEnv, v Visitor) bool {
	return slices.ContainsFunc(r.Except, func(m Match) bool { return m.whereHolds(env, v) })
}

// holdsIn tells whether r, a deny, limit or check, holds for v.
func (r Rule) holdsIn(env *RuleEnv, v Visitor) bool {
	return (len(r.When) == 0 || slices.ContainsFunc(r.When, func(m Match) bool { return m.whereHolds(env, v) })) && !r.excepted(env, v)
}

// InRules are the app's rules for who reaches it at path or port.
func (s *AppSpec) inRules(path, port string) []Rule {
	var out []Rule
	for _, r := range s.Rules {
		if r.dir() == RuleIn && r.covers(path, port) {
			out = append(out, r)
		}
	}
	return out
}

// allowList is the allow rules of the most specific target among rules.
func allowList(rules []Rule) []Rule {
	best := -1
	for _, r := range rules {
		if r.allows() && len(r.Path) > best {
			best = len(r.Path)
		}
	}
	var out []Rule
	for _, r := range rules {
		if r.allows() && len(r.Path) == best {
			out = append(out, r)
		}
	}
	return out
}

// EvalIn says whether v reaches the app at path (on its web address) or at
// port (a name of access.ports), and which rule decides (E-545).
func (s *AppSpec) EvalIn(env *RuleEnv, v Visitor, path, port string) Decision {
	web := port == ""
	if v.Cell && !web {
		return Decision{Allow: true, Why: "the cell itself reaches its ports, whatever the rules say"}
	}
	// The cell's own on the web (its health checks, and the devices of its
	// mesh, which arrive through its router) count as being in every place
	// and pass every deny and limit, but sign in where the rules ask it.
	own := web && (v.Cell || v.Mesh)
	rules := s.inRules(path, port)
	for _, r := range rules {
		if !own && r.Effect == RuleDeny && r.holdsIn(env, v) {
			return Decision{Rule: r.Name, Why: fmt.Sprintf("rule %q keeps it out", r.Name)}
		}
	}
	var d Decision
	if list := allowList(rules); len(list) > 0 {
		d = s.evalList(env, v, list, own)
	} else {
		d = s.preset(env, v, web, own)
	}
	if d.Allow && d.SignIn && v.Person != "" && !s.inAccess(v) {
		return Decision{Rule: d.Rule, Why: v.Person + " is in none of the app's groups (" + strings.Join(s.Access.Groups, ", ") + ")"}
	}
	if d.Allow && !own {
		for _, r := range rules {
			if (r.Effect == RuleLimit || r.Effect == RuleCheck) && r.holdsIn(env, v) {
				if r.Effect == RuleLimit {
					d.Limits = append(d.Limits, r.Name)
				} else {
					d.Check = true
				}
			}
		}
	}
	return d
}

// inAccess tells whether v is in one of the app's groups, if it has any.
func (s *AppSpec) inAccess(v Visitor) bool {
	return len(s.Access.Groups) == 0 || slices.ContainsFunc(s.Access.Groups, func(g string) bool { return slices.Contains(v.Groups, g) })
}

// evalList lets v in by the allow rules of one target.
func (s *AppSpec) evalList(env *RuleEnv, v Visitor, list []Rule, own bool) Decision {
	var names []string
	var signIn *Decision
	for _, r := range list {
		names = append(names, fmt.Sprintf("%q", r.Name))
		if !own && r.excepted(env, v) {
			continue
		}
		when := r.When
		if len(when) == 0 {
			when = []Match{{}}
		}
		for _, m := range when {
			if !own && !m.whereHolds(env, v) {
				continue
			}
			if r.Effect != RuleSignIn && !m.identity() {
				return Decision{Allow: true, Rule: r.Name, Why: fmt.Sprintf("rule %q lets it in", r.Name)}
			}
			switch {
			case v.Person != "" && m.whoHolds(v):
				return Decision{Allow: true, SignIn: true, Rule: r.Name, Why: fmt.Sprintf("rule %q lets %s in, signed in", r.Name, v.Person)}
			case v.Person != "":
			case signIn == nil:
				signIn = &Decision{Allow: true, SignIn: true, Rule: r.Name, Groups: m.Groups, People: m.People,
					Why: fmt.Sprintf("rule %q lets in who signs in", r.Name)}
			case len(signIn.Groups)+len(signIn.People) > 0:
				if len(m.Groups)+len(m.People) == 0 {
					signIn.Groups, signIn.People = nil, nil
				} else {
					signIn.Groups, signIn.People = union(signIn.Groups, m.Groups), union(signIn.People, m.People)
				}
			}
		}
	}
	if signIn != nil {
		return *signIn
	}
	if v.Person != "" {
		return Decision{Why: fmt.Sprintf("signed in as %s, but no allow rule of this target lets them in (%s)", v.Person, strings.Join(names, ", "))}
	}
	return Decision{Why: fmt.Sprintf("only the allow rules of this target let people in (%s), and none holds", strings.Join(names, ", "))}
}

func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

// preset is the app's reach (E-528) as an allow list: what holds without
// allow rules. A port is open to everyone who reaches the cell (E-214).
func (s *AppSpec) preset(env *RuleEnv, v Visitor, web, own bool) Decision {
	switch {
	case !web:
		return Decision{Allow: true, Why: "its port is open to everyone who reaches the cell's address"}
	case s.Reach() == AppReachNetwork && !own && !v.inNetwork(env):
		return Decision{Why: "its reach is the company network alone"}
	case s.CellLogin():
		return Decision{Allow: true, SignIn: true, Groups: s.Access.Groups, Why: "its reach: " + reachText[s.Reach()]}
	}
	return Decision{Allow: true, Why: "its reach: " + reachText[s.Reach()]}
}

var reachText = map[string]string{
	AppReachAnyone:   "anyone who reaches the cell",
	AppReachSignedIn: "people signed in to the cell",
	AppReachNetwork:  "the company network and the mesh",
}

// OutRules are the app's rules on where it connects.
func (s *AppSpec) outRules() []Rule {
	var out []Rule
	for _, r := range s.Rules {
		if r.dir() == RuleOut {
			out = append(out, r)
		}
	}
	return out
}

func (d Destination) inPlace(env *RuleEnv, name string) bool {
	if d.in != nil {
		return d.in[name]
	}
	return !d.App && within(d.Addr, env.Places[name])
}

func (d Destination) internet(env *RuleEnv) bool {
	if d.in != nil {
		return d.in["internet"]
	}
	return !d.App && d.Addr.IsValid() && PublicSet(env.Net).Contains(d.Addr.Unmap())
}

// to tells whether out-match m holds for d. A match that names no
// destination means the internet.
func (m Match) to(env *RuleEnv, d Destination) bool {
	if d.Name != "" {
		// A name holds by name alone, on its ports (443 unless named).
		ports := m.Ports
		if len(ports) == 0 {
			ports = []RulePort{{Port: 443}}
		}
		return slices.ContainsFunc(m.Names, func(n string) bool { return NameHolds(n, d.Name) }) &&
			cmp.Or(d.Protocol, corev1.ProtocolTCP) == corev1.ProtocolTCP && slices.ContainsFunc(ports, func(p RulePort) bool { return p.Port == d.Port })
	}
	if !m.Apps && !m.Internet && len(m.Places) == 0 && len(m.Addresses) == 0 && len(m.Names) == 0 && !d.internet(env) {
		return false
	}
	port := len(m.Ports) == 0 || slices.ContainsFunc(m.Ports, func(p RulePort) bool {
		return p.Port == d.Port && cmp.Or(p.Protocol, corev1.ProtocolTCP) == cmp.Or(d.Protocol, corev1.ProtocolTCP)
	})
	return port && (!m.Apps || d.App) && (!m.Internet || d.internet(env)) &&
		(len(m.Places) == 0 || slices.ContainsFunc(m.Places, func(n string) bool { return d.inPlace(env, n) })) &&
		(len(m.Addresses) == 0 || !d.App && within(d.Addr, prefixesOf(m.Addresses))) &&
		len(m.Names) == 0
}

func (r Rule) holdsOut(env *RuleEnv, d Destination) bool {
	return (len(r.When) == 0 || slices.ContainsFunc(r.When, func(m Match) bool { return m.to(env, d) })) &&
		!slices.ContainsFunc(r.Except, func(m Match) bool { return m.to(env, d) })
}

// EvalOut says whether the app reaches d, and which rule decides (E-545).
// The services of the cell it needs (identity, mail, models, its database)
// are no destination: no rule touches them.
func (s *AppSpec) EvalOut(env *RuleEnv, d Destination) Decision {
	rules := s.outRules()
	if d.Name != "" {
		// A name a rule lets out goes through the app's relay; any other
		// name is the addresses behind it, which the rest decides.
		for _, r := range rules {
			if r.Effect == RuleAllow && r.holdsOut(env, d) {
				return Decision{Allow: true, Rule: r.Name, Why: fmt.Sprintf("rule %q lets it connect to %s, over TLS through its relay", r.Name, d.Name)}
			}
		}
		dec := s.EvalOut(env, Destination{Port: d.Port, Protocol: d.Protocol, in: map[string]bool{"internet": true}})
		dec.Why = "no rule names " + d.Name + ", so the addresses behind it decide: " + dec.Why
		return dec
	}
	for _, r := range rules {
		if r.Effect == RuleDeny && r.holdsOut(env, d) {
			return Decision{Rule: r.Name, Why: fmt.Sprintf("rule %q keeps it from there", r.Name)}
		}
	}
	var names []string
	for _, r := range rules {
		if r.Effect != RuleAllow {
			continue
		}
		names = append(names, fmt.Sprintf("%q", r.Name))
		if r.holdsOut(env, d) {
			return Decision{Allow: true, Rule: r.Name, Why: fmt.Sprintf("rule %q lets it connect", r.Name)}
		}
	}
	if len(names) > 0 {
		return Decision{Why: "only its allow rules say where it connects (" + strings.Join(names, ", ") + "), and none holds"}
	}
	return s.needsOut(env, d)
}

// needsOut is where the app connects without allow rules: what it needs.
func (s *AppSpec) needsOut(env *RuleEnv, d Destination) Decision {
	company := s.Owner == "" && s.CopyOf == nil
	if d.App {
		if company {
			return Decision{Allow: true, Why: "every company app reaches the cell's other apps at their addresses"}
		}
		return Decision{Why: "a personal app and a copy reach no other app"}
	}
	proto := cmp.Or(d.Protocol, corev1.ProtocolTCP)
	if d.internet(env) {
		if s.Internet() && proto == corev1.ProtocolTCP && (d.Port == 80 || d.Port == 443) {
			return Decision{Allow: true, Why: "it needs the internet on ports 80 and 443"}
		}
		for _, o := range s.Needs.Outbound {
			if o.Address == "" && (o.Port == 0 || o.Port == d.Port && cmp.Or(o.Protocol, corev1.ProtocolTCP) == proto) {
				return Decision{Allow: true, Why: "it needs " + o.text()}
			}
		}
		return Decision{Why: "it does not need that port on the internet"}
	}
	for _, o := range s.Needs.Outbound {
		if o.Address == "" || o.IsName() {
			continue
		}
		if p, why := o.Office(env.Net); why == "" && d.in == nil && p.Contains(d.Addr.Unmap()) && (o.Port == 0 || o.Port == d.Port && cmp.Or(o.Protocol, corev1.ProtocolTCP) == proto) {
			return Decision{Allow: true, Why: "it needs " + cmp.Or(o.Purpose, o.Address)}
		}
	}
	return Decision{Why: "it does not need that device"}
}
