package v1alpha1

import (
	"cmp"
	"fmt"
	"maps"
	"net/netip"
	"slices"

	"go4.org/netipx"
	corev1 "k8s.io/api/core/v1"
)

// How rules become what the ingress and the network hold (E-545): every
// condition on where someone is becomes a set of addresses, and a target's
// rules become routes, each taking one set of addresses through one chain
// (sign-in, groups, limits, check). The sets are exact: "anyone except
// Partner Acme" is the address space without Acme's ranges.

var (
	all4     = netip.MustParsePrefix("0.0.0.0/0")
	all6     = netip.MustParsePrefix("::/0")
	everyone = setOf(all4, all6)
	// private4 is what the internet leaves out over IPv4, as the app's
	// network rules do.
	private4 = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16")}
)

// Private4 are the IPv4 ranges outside the internet, for an app's network
// rules.
func Private4() []string {
	out := make([]string, len(private4))
	for i, p := range private4 {
		out[i] = p.String()
	}
	return out
}

func setOf(ps ...netip.Prefix) *netipx.IPSet {
	var b netipx.IPSetBuilder
	for _, p := range ps {
		b.AddPrefix(p)
	}
	s, _ := b.IPSet() // prefixes alone never fail
	return s
}

func build(f func(b *netipx.IPSetBuilder)) *netipx.IPSet {
	var b netipx.IPSetBuilder
	f(&b)
	s, _ := b.IPSet()
	return s
}

func minus(a, b *netipx.IPSet) *netipx.IPSet {
	return build(func(x *netipx.IPSetBuilder) { x.AddSet(a); x.RemoveSet(b) })
}

func and(a, b *netipx.IPSet) *netipx.IPSet {
	return build(func(x *netipx.IPSetBuilder) { x.AddSet(a); x.Intersect(b) })
}

func or(sets ...*netipx.IPSet) *netipx.IPSet {
	return build(func(x *netipx.IPSetBuilder) {
		for _, s := range sets {
			x.AddSet(s)
		}
	})
}

func empty(s *netipx.IPSet) bool { return len(s.Prefixes()) == 0 }

// PublicSet is the internet as an app's network rules reach it: IPv4
// without the private and special ranges, and IPv6 on a cell that runs it,
// without the tunnels and the machines' sites (E-435).
func PublicSet(n Network) *netipx.IPSet {
	return build(func(b *netipx.IPSetBuilder) {
		b.AddPrefix(all4)
		for _, p := range private4 {
			b.RemovePrefix(p)
		}
		if n.IPv6 {
			b.AddPrefix(GlobalRange6)
			for _, c := range n.Closed6() {
				b.RemovePrefix(netip.MustParsePrefix(c))
			}
		}
	})
}

// whereSet is the addresses where in-match m holds; port: at a port, where
// the mesh's devices are no addresses (the mesh's own rules hold them).
func (m Match) whereSet(env *RuleEnv, port bool) *netipx.IPSet {
	s := everyone
	if m.Network {
		s = and(s, setOf(env.Network...))
	}
	if m.Mesh {
		if port {
			return setOf()
		}
		s = and(s, setOf(CellRanges...))
	}
	if len(m.Places) > 0 {
		var ps []netip.Prefix
		for _, n := range m.Places {
			ps = append(ps, env.Places[n]...)
		}
		s = and(s, setOf(ps...))
	}
	if len(m.Addresses) > 0 {
		s = and(s, setOf(prefixesOf(m.Addresses)...))
	}
	if len(m.Countries) > 0 && !slices.Contains(m.Countries, env.country) {
		// Countries are no addresses: a route holds them as a filter, for
		// one class of countries at a time (env.country).
		return setOf()
	}
	return s
}

// toSet is the addresses where out-match m leads: none for one that names
// only the cell's apps or names.
func (m Match) toSet(env *RuleEnv) *netipx.IPSet {
	if len(m.Names) > 0 || m.Apps && !m.Internet && len(m.Places) == 0 && len(m.Addresses) == 0 {
		return setOf()
	}
	s := everyone
	if m.Internet || len(m.Places) == 0 && len(m.Addresses) == 0 {
		s = PublicSet(env.Net)
	}
	if len(m.Places) > 0 {
		var ps []netip.Prefix
		for _, n := range m.Places {
			ps = append(ps, env.Places[n]...)
		}
		s = and(s, setOf(ps...))
	}
	if len(m.Addresses) > 0 {
		s = and(s, setOf(prefixesOf(m.Addresses)...))
	}
	// Never the cell's own networks or machines: what it needs there its
	// needs open (E-386, E-419).
	return minus(s, cellOwn(env))
}

func cellOwn(env *RuleEnv) *netipx.IPSet {
	ps := slices.Clone(CellRanges)
	for _, m := range env.Net.Machines {
		ps = append(ps, netip.PrefixFrom(m, m.BitLen()))
	}
	return setOf(ps...)
}

// inSet is where in-rule r (deny, limit, check) holds.
func (r Rule) inSet(env *RuleEnv, port bool) *netipx.IPSet {
	s := everyone
	if len(r.When) > 0 {
		var ss []*netipx.IPSet
		for _, m := range r.When {
			ss = append(ss, m.whereSet(env, port))
		}
		s = or(ss...)
	}
	return minus(s, r.exceptSet(env, port))
}

func (r Rule) exceptSet(env *RuleEnv, port bool) *netipx.IPSet {
	var ss []*netipx.IPSet
	for _, m := range r.Except {
		ss = append(ss, m.whereSet(env, port))
	}
	return or(ss...)
}

// WebRoute is one route of an app's web address under its rules (E-545):
// at Path, the visitors from Sources (nil: everyone) go to the app through
// what stands in its way. Routes of one path never overlap.
// +kubebuilder:object:generate=false
type WebRoute struct {
	Path    string
	Sources []netip.Prefix
	// SignIn: the cell's sign-in first; then only Groups or People, if named.
	SignIn bool
	Groups []string
	People []string
	// Limits name the limit rules that hold; Check: the visitor check.
	Limits []string
	Check  bool
	// Refuse: the visitors from Sources are refused at Path, below its other
	// routes, so none falls through to a shorter path's.
	Refuse bool
	// Countries (ISO codes): only visitors from these pass, or with
	// NotCountries all but those (E-547). Neither: every country.
	Countries, NotCountries []string
}

// region is where one way through a target holds.
// +kubebuilder:object:generate=false
type region struct {
	set            *netipx.IPSet
	signIn         bool
	groups, people []string
}

// maxRoutes bounds an app's routes: past it the ingress would carry more
// than people can read back.
const maxRoutes = 100

// WebRoutes are the routes of the app's web address under its rules, for
// each of its paths with rules and the paths given (its limits, the paths
// under attack); nil when no rule holds for its web address, which then
// keeps its routes as they were.
func (s *AppSpec) WebRoutes(env *RuleEnv, paths []string) ([]WebRoute, error) {
	targets := []string{"/"}
	web := false
	for _, r := range s.Rules {
		if r.dir() == RuleIn && r.Port == "" {
			web = true
			targets = append(targets, cmp.Or(r.Path, "/"))
		}
	}
	if !web {
		return nil, nil
	}
	targets = append(targets, paths...)
	slices.SortFunc(targets, func(a, b string) int { return cmp.Or(len(b)-len(a), cmp.Compare(a, b)) })
	targets = slices.Compact(targets)
	var out []WebRoute
	for _, t := range targets {
		routes, err := s.targetRoutes(env, t)
		if err != nil {
			return nil, err
		}
		out = append(out, routes...)
		if len(out) > maxRoutes+len(targets) {
			return nil, &RuleRefusal{Code: "rule-too-many", Msg: "The rules make too many ways in",
				Detail: fmt.Sprintf("They take more than %d routes: each limit, check and group that holds for part of the visitors doubles them.", maxRoutes),
				Next:   []RuleStep{{Text: "Join rules that say the same, or name fewer groups and limits per path.", Operation: "setReachRules"}}}
		}
	}
	return out, nil
}

// targetRoutes are the routes of path t: the regions of its allow list
// without what its denies keep out, each split by the limits and checks
// that hold there.
func (s *AppSpec) targetRoutes(env *RuleEnv, t string) ([]WebRoute, error) {
	classes := countryClasses(s.inRules(t, ""))
	if len(classes) == 0 {
		return s.addressRoutes(env, t)
	}
	if len(classes) > 5 {
		return nil, &RuleRefusal{Code: "rule-too-many", Msg: "Too many sets of countries for one path",
			Detail: fmt.Sprintf("The rules of %s treat more than 5 sets of countries differently.", pathWords(t)),
			Next:   []RuleStep{{Text: "Name the same countries in the rules that go together.", Operation: "setReachRules"}}}
	}
	// Each class of countries, and the rest of the world (""), on its own:
	// a country can only be a filter on a route the address chose, so for
	// each address all classes that get in must get in the same way.
	classes = append(classes, nil)
	sets := make([]map[string]*netipx.IPSet, len(classes))
	ways := map[string]WebRoute{}
	for i, c := range classes {
		e := *env
		e.country = "-"
		if len(c) > 0 {
			e.country = c[0]
		}
		routes, err := s.addressRoutes(&e, t)
		if err != nil {
			return nil, err
		}
		sets[i] = map[string]*netipx.IPSet{}
		for _, r := range routes {
			if r.Refuse {
				continue
			}
			k := fmt.Sprint(r.SignIn, r.Groups, r.People, r.Limits, r.Check)
			ways[k] = WebRoute{Path: t, SignIn: r.SignIn, Groups: r.Groups, People: r.People, Limits: r.Limits, Check: r.Check}
			set := everyone
			if r.Sources != nil {
				set = setOf(r.Sources...)
			}
			sets[i][k] = or(sets[i][k], set)
		}
	}
	for i := range classes {
		for j := range classes {
			for a, sa := range sets[i] {
				for b, sb := range sets[j] {
					if i != j && a != b && sa.Overlaps(sb) {
						return nil, &RuleRefusal{Code: "rule-country-mix", Msg: "A country can let visitors in or keep them out, not choose how",
							Detail: fmt.Sprintf("At %s visitors from the same place would get in one way from %s and another way from %s: the cell tells the country only after it chose the way in.", pathWords(t), countryWords(classes[i]), countryWords(classes[j])),
							Next:   []RuleStep{{Text: "Let the countries in, or keep them out, the same way for each place; ask for the sign-in by where or by group instead.", Operation: "setReachRules"}}}
					}
				}
			}
		}
	}
	keys := slices.Sorted(maps.Keys(ways))
	var out []WebRoute
	for _, k := range keys {
		for mask := 1; mask < 1<<len(classes); mask++ {
			set := everyone
			var in, notIn []string
			for i, c := range classes {
				ci := sets[i][k]
				if ci == nil {
					ci = setOf()
				}
				if mask&(1<<i) != 0 {
					set = and(set, ci)
					in = append(in, c...)
				} else {
					set = minus(set, ci)
					notIn = append(notIn, c...)
				}
			}
			if empty(set) {
				continue
			}
			r := ways[k]
			switch {
			case mask == 1<<len(classes)-1:
			case mask&(1<<(len(classes)-1)) != 0:
				r.NotCountries = notIn
			default:
				r.Countries = in
			}
			if !set.Equal(everyone) {
				r.Sources = set.Prefixes()
			}
			out = append(out, r)
		}
	}
	return append(out, WebRoute{Path: t, Sources: minus(everyone, setOf(CellRanges...)).Prefixes(), Refuse: true}), nil
}

// countryClasses splits the countries rules name into classes that every
// rule treats alike, each sorted, the classes by their first.
func countryClasses(rules []Rule) [][]string {
	sig := map[string]string{}
	n := 0
	for _, r := range rules {
		for _, m := range slices.Concat(r.When, r.Except) {
			if len(m.Countries) == 0 {
				continue
			}
			n++
			for _, c := range m.Countries {
				sig[c] += fmt.Sprintf("%d,", n)
			}
		}
	}
	by := map[string][]string{}
	for c, k := range sig {
		by[k] = append(by[k], c)
	}
	var out [][]string
	for _, cs := range by {
		slices.Sort(cs)
		out = append(out, cs)
	}
	slices.SortFunc(out, func(a, b []string) int { return cmp.Compare(a[0], b[0]) })
	return out
}

func countryWords(c []string) string {
	if len(c) == 0 {
		return "the rest of the world"
	}
	return "addresses registered in " + orList(countryNames(c))
}

// addressRoutes are the routes of path t by address alone, for the class
// of countries env.country stands for.
func (s *AppSpec) addressRoutes(env *RuleEnv, t string) ([]WebRoute, error) {
	rules := s.inRules(t, "")
	var denies []*netipx.IPSet
	for _, r := range rules {
		if r.Effect == RuleDeny {
			denies = append(denies, r.inSet(env, false))
		}
	}
	// The cell's own count as being in every place and pass every deny
	// and limit, but sign in where the rules ask it.
	own := setOf(CellRanges...)
	denied := minus(or(denies...), own)
	var clauses []region
	if list := allowList(rules); len(list) > 0 {
		for _, r := range list {
			when := r.When
			if len(when) == 0 {
				when = []Match{{}}
			}
			for _, m := range when {
				clauses = append(clauses, region{set: or(minus(m.whereSet(env, false), r.exceptSet(env, false)), own),
					signIn: r.Effect == RuleSignIn || m.identity(), groups: m.Groups, people: m.People})
			}
		}
	} else {
		set := everyone
		if s.Reach() == AppReachNetwork {
			set = setOf(append(slices.Clone(env.Network), CellRanges...)...)
		}
		clauses = []region{{set: set, signIn: s.CellLogin()}}
	}
	var open, plain []*netipx.IPSet
	var restricted []region
	for _, c := range clauses {
		c.set = minus(c.set, denied)
		switch {
		case !c.signIn:
			open = append(open, c.set)
		case len(c.groups)+len(c.people) == 0:
			plain = append(plain, c.set)
		default:
			restricted = append(restricted, c)
		}
	}
	regions := []region{{set: or(open...)}, {set: minus(or(plain...), or(open...)), signIn: true}}
	taken := or(append(open, plain...)...)
	if len(restricted) > 6 {
		return nil, &RuleRefusal{Code: "rule-too-many", Msg: "Too many groups and people for one path",
			Detail: fmt.Sprintf("%s names more than 6 lists of groups or people.", pathWords(t)),
			Next:   []RuleStep{{Text: "Name the groups in one rule, or make a group of them.", Operation: "setReachRules"}}}
	}
	for mask := 1; mask < 1<<len(restricted); mask++ {
		set := minus(everyone, taken)
		var in []region
		for i, c := range restricted {
			if mask&(1<<i) != 0 {
				set = and(set, c.set)
				in = append(in, c)
			} else {
				set = minus(set, c.set)
			}
		}
		if empty(set) {
			continue
		}
		r := region{set: set, signIn: true}
		for _, c := range in {
			r.groups, r.people = union(r.groups, c.groups), union(r.people, c.people)
		}
		if len(in) > 1 && slices.ContainsFunc(in, func(c region) bool { return len(c.people) > 0 }) && slices.ContainsFunc(in, func(c region) bool { return len(c.groups) > 0 }) {
			return nil, &RuleRefusal{Code: "rule-groups-or-people", Msg: "The sign-in lets in groups or people, not either",
				Detail: fmt.Sprintf("At %s some visitors would get in as members of %v or as %v: the cell's sign-in checks one list of groups or one of people at a time.", pathWords(t), r.groups, r.people),
				Next:   []RuleStep{{Text: "Put those people into a group and name the group.", Operation: "changeGroupMembers"}}}
		}
		regions = append(regions, r)
	}
	var lims []Rule
	for _, r := range rules {
		if r.Effect == RuleLimit || r.Effect == RuleCheck {
			lims = append(lims, r)
		}
	}
	if len(lims) > 4 {
		return nil, &RuleRefusal{Code: "rule-too-many", Msg: "Too many limits for one path",
			Detail: pathWords(t) + " has more than 4 limit and check rules.", Next: []RuleStep{{Text: "Join limits that hold for the same visitors.", Operation: "setReachRules"}}}
	}
	var out []WebRoute
	for _, g := range regions {
		if empty(g.set) {
			continue
		}
		for mask := 0; mask < 1<<len(lims); mask++ {
			set := g.set
			route := WebRoute{Path: t, SignIn: g.signIn, Groups: g.groups, People: g.people}
			for i, l := range lims {
				if mask&(1<<i) != 0 {
					set = and(set, minus(l.inSet(env, false), own))
					if l.Effect == RuleLimit {
						route.Limits = append(route.Limits, l.Name)
					} else {
						route.Check = true
					}
				} else {
					set = minus(set, minus(l.inSet(env, false), own))
				}
			}
			if empty(set) {
				continue
			}
			if !set.Equal(everyone) {
				route.Sources = set.Prefixes()
			}
			out = append(out, route)
		}
	}
	// The rest of the path is refused, but the cell's own: past the rules
	// they reach the app's own routes, as without them.
	return append(out, WebRoute{Path: t, Sources: minus(everyone, own).Prefixes(), Refuse: true}), nil
}

// PortSources are who reach the app's port under its rules (E-545):
// sources (all: everyone), and whether the mesh's devices do.
func (s *AppSpec) PortSources(env *RuleEnv, port string) (sources []netip.Prefix, all, mesh bool) {
	rules := s.inRules("", port)
	if len(rules) == 0 {
		return nil, true, true
	}
	set := everyone
	if list := allowList(rules); len(list) > 0 {
		var ss []*netipx.IPSet
		for _, r := range list {
			if len(r.When) == 0 {
				ss = append(ss, minus(everyone, r.exceptSet(env, true)))
			}
			for _, m := range r.When {
				ss = append(ss, minus(m.whereSet(env, true), r.exceptSet(env, true)))
			}
		}
		set = or(ss...)
	}
	for _, r := range rules {
		if r.Effect == RuleDeny {
			set = minus(set, r.inSet(env, true))
		}
	}
	mesh = s.EvalIn(env, Visitor{Mesh: true}, "", port).Allow
	if set.Equal(everyone) {
		return nil, true, mesh
	}
	return set.Prefixes(), false, mesh
}

// SourceRules tells whether a rule limits who reaches one of the app's
// ports by address: the port must then see each visitor's own address.
func (s *AppSpec) SourceRules() bool {
	return slices.ContainsFunc(s.Rules, func(r Rule) bool {
		return r.dir() == RuleIn && r.Port != "" && r.Effect != RuleLimit && r.Effect != RuleCheck
	})
}

// OutAllow is where an app connects under its rules: Prefixes on Ports
// (nil: every port and protocol, ping too).
// +kubebuilder:object:generate=false
type OutAllow struct {
	Prefixes []netip.Prefix
	Ports    []RulePort
}

// OutPlan is what the app's rules make of where it connects (E-545).
// +kubebuilder:object:generate=false
type OutPlan struct {
	// Replace: its allow rules replace what it needs on the internet and
	// in the company network; Allows are then all it reaches there.
	Replace bool
	Allows  []OutAllow
	// Denies come off every destination outside the cell.
	Denies []OutAllow
	// Apps: it reaches the cell's other apps at their addresses.
	Apps bool
}

// OutPlan is nil for an app without rules on where it connects.
func (s *AppSpec) OutPlan(env *RuleEnv) *OutPlan {
	rules := s.outRules()
	if len(rules) == 0 {
		return nil
	}
	p := &OutPlan{Apps: s.Owner == "" && s.CopyOf == nil}
	for _, r := range rules {
		if r.Effect == RuleAllow {
			p.Replace, p.Apps = true, false
			break
		}
	}
	for _, r := range rules {
		when := r.When
		if len(when) == 0 {
			when = []Match{{}}
		}
		var except []*netipx.IPSet
		for _, m := range r.Except {
			except = append(except, m.toSet(env))
		}
		for _, m := range when {
			if len(m.Names) > 0 {
				continue // through the app's relay (E-547)
			}
			a := OutAllow{Prefixes: minus(m.toSet(env), or(except...)).Prefixes(), Ports: m.Ports}
			switch r.Effect {
			case RuleAllow:
				p.Apps = p.Apps || m.Apps
				p.Allows = append(p.Allows, a)
			case RuleDeny:
				if m.Apps {
					p.Apps = false
				}
				p.Denies = append(p.Denies, a)
			}
		}
	}
	return p
}

func portKey(p RulePort) RulePort {
	p.Protocol = cmp.Or(p.Protocol, corev1.ProtocolTCP)
	return p
}

// Subtract takes denies off allows: per port, what a deny on that port
// (or every port) holds comes off. A deny on some ports of an allow on
// every port cannot be held by a network rule, which names ports but no
// "every port but": its addresses lose every port, and split says so.
func Subtract(allows, denies []OutAllow) (out []OutAllow, split bool) {
	for _, a := range allows {
		set := setOf(a.Prefixes...)
		if a.Ports == nil {
			for _, d := range denies {
				ds := setOf(d.Prefixes...)
				if d.Ports != nil && set.Overlaps(ds) {
					split = true
				}
				set = minus(set, ds)
			}
			if !empty(set) {
				out = append(out, OutAllow{Prefixes: set.Prefixes()})
			}
			continue
		}
		for _, port := range a.Ports {
			s := set
			for _, d := range denies {
				if d.Ports == nil || slices.Contains(mapPorts(d.Ports), portKey(port)) {
					s = minus(s, setOf(d.Prefixes...))
				}
			}
			if empty(s) {
				continue
			}
			// Ports with the same addresses share one entry.
			ps := s.Prefixes()
			if i := slices.IndexFunc(out, func(o OutAllow) bool { return o.Ports != nil && slices.Equal(o.Prefixes, ps) }); i >= 0 {
				out[i].Ports = append(out[i].Ports, portKey(port))
			} else {
				out = append(out, OutAllow{Prefixes: ps, Ports: []RulePort{portKey(port)}})
			}
		}
	}
	return out, split
}

func mapPorts(ps []RulePort) []RulePort {
	out := make([]RulePort, len(ps))
	for i, p := range ps {
		out[i] = portKey(p)
	}
	return out
}

// needsAllows are where the app's needs let it connect outside the cell,
// as its network rules open them; names of office devices are left out
// (their addresses are only known as it runs).
func (s *AppSpec) needsAllows(env *RuleEnv) []OutAllow {
	public := PublicSet(env.Net).Prefixes()
	var out []OutAllow
	if s.Internet() {
		out = append(out, OutAllow{Prefixes: public, Ports: []RulePort{{Port: 80}, {Port: 443}}})
	}
	for _, o := range s.Needs.Outbound {
		switch {
		case o.Address == "" && o.Port == 0:
			out = append(out, OutAllow{Prefixes: public})
		case o.Address == "":
			out = append(out, OutAllow{Prefixes: public, Ports: []RulePort{{Port: o.Port, Protocol: o.Protocol}}})
		case !o.IsName():
			if p, why := o.Office(env.Net); why == "" {
				a := OutAllow{Prefixes: minus(setOf(p), cellOwn(env)).Prefixes()}
				if o.Port != 0 {
					a.Ports = []RulePort{{Port: o.Port, Protocol: o.Protocol}}
				}
				out = append(out, a)
			}
		}
	}
	return out
}

// RulesSignIn tells whether a rule puts the cell's sign-in in front of
// some visitors of the app's web address: its login proxy then runs.
func (s *AppSpec) RulesSignIn() bool {
	return slices.ContainsFunc(s.Rules, func(r Rule) bool {
		return r.dir() == RuleIn && r.Port == "" && (r.Effect == RuleSignIn || r.allows() && slices.ContainsFunc(r.When, Match.identity))
	})
}

// RulesCheck tells whether a rule puts the visitor check in front of some
// visitors: the check then runs.
func (s *AppSpec) RulesCheck() bool {
	return slices.ContainsFunc(s.Rules, func(r Rule) bool { return r.dir() == RuleIn && r.Effect == RuleCheck })
}

// LimitOf is a limit rule's limit as a route limit at path.
func (r Rule) LimitOf(path string) RouteLimit {
	l := RouteLimit{Path: path}
	if r.Limit != nil {
		l.PerMinute, l.PerDay, l.MaxBody = r.Limit.PerMinute, r.Limit.PerDay, r.Limit.MaxBody
	}
	return l
}

// RuleNamed is the app's rule of that name.
func (s *AppSpec) RuleNamed(name string) (Rule, bool) {
	i := slices.IndexFunc(s.Rules, func(r Rule) bool { return r.Name == name })
	if i < 0 {
		return Rule{}, false
	}
	return s.Rules[i], true
}

// Except is ps without x.
func Except(ps []netip.Prefix, x netip.Prefix) []netip.Prefix {
	return minus(setOf(ps...), setOf(x)).Prefixes()
}

// ByWhere tells whether an app with no login of its own keeps anyone from
// a part of its web address by where they are alone (E-542, E-545): its
// reach is the company network and no rule of the whole app replaces it,
// or a web rule lets some in, or keeps some out, by where they are without
// a sign-in. The platform reaches apps from inside the cell, so a call
// through it would pass that gate from anywhere.
func (s *AppSpec) ByWhere() bool {
	if s.Access.Auth.Mode != "none" && s.Access.Auth.Mode != "proxy" {
		return false
	}
	whole := slices.ContainsFunc(s.inRules("/", ""), func(r Rule) bool { return r.allows() && cmpPath(r.Path) == "/" })
	if !whole && s.Open() && s.Reach() == AppReachNetwork {
		return true
	}
	for _, r := range s.Rules {
		if r.dir() != RuleIn || r.Port != "" || r.Effect == RuleSignIn || r.Effect == RuleLimit || r.Effect == RuleCheck {
			continue
		}
		if len(r.Except) > 0 || slices.ContainsFunc(r.When, func(m Match) bool { return !m.identity() && m.where() }) {
			return true
		}
	}
	return false
}

// ByWho is the decision at path of the web address for person, in groups,
// wherever they are: what the platform checks before it calls an app as
// them, since that call reaches the app past its ingress (E-545). A deny
// that holds everywhere keeps them out, and the allow rules of the path
// must let them in from somewhere. Where they are is left to ByWhere, or
// to the app's own login.
func (s *AppSpec) ByWho(person string, groups []string, path string) Decision {
	rules := s.inRules(path, "")
	for _, r := range rules {
		if r.Effect == RuleDeny && len(r.When) == 0 && len(r.Except) == 0 {
			return Decision{Rule: r.Name, Why: fmt.Sprintf("rule %q keeps it out", r.Name)}
		}
	}
	if list := allowList(rules); len(list) > 0 {
		return s.evalList(nil, Visitor{Person: person, Groups: groups}, list, true)
	}
	return Decision{Allow: true, Why: "no rule names the path"}
}
