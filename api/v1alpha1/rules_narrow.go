package v1alpha1

import (
	"cmp"
	"net/netip"
	"reflect"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// RulesNarrow tells whether next's rules let in nobody, and reach nothing,
// that s's keep out, and lift no limit or check (E-95, E-545): an agent's
// change of them then applies itself. It holds for whatever addresses the
// places and the company network hold, since both stay as they are: every
// visitor and destination stands for one case of being in each place or
// not, at each edge of an address the rules name, as each person the rules
// name and in each set of the groups they name. Cases that every condition
// answers the same get the same decision, so one of them stands for all
// (alike). Where the cases grow past counting, a person decides.
func (s *AppSpec) RulesNarrow(next *AppSpec) bool {
	if reflect.DeepEqual(s.Rules, next.Rules) {
		return true
	}
	for _, r := range s.Rules {
		if (r.Effect == RuleLimit || r.Effect == RuleCheck) && !slices.ContainsFunc(next.Rules, func(n Rule) bool { return reflect.DeepEqual(n, r) }) {
			return false
		}
	}
	both := slices.Concat(s.Rules, next.Rules)
	all := conditions(both)
	var places, groups, people, countries []string
	var addrs []netip.Addr
	paths, ports := []string{"/"}, map[string]bool{}
	outPorts := []RulePort{{Port: 80}, {Port: 443}, {Port: 1}, {Port: 1, Protocol: corev1.ProtocolUDP}}
	for _, o := range s.Needs.Outbound {
		outPorts = append(outPorts, RulePort{Port: max(o.Port, 1), Protocol: o.Protocol})
	}
	for _, r := range both {
		if r.Path != "" {
			paths = append(paths, r.Path)
		}
		if r.Port != "" {
			ports[r.Port] = true
		}
	}
	for _, m := range all {
		places, groups, people = union(places, m.Places), union(groups, m.Groups), union(people, m.People)
		countries = union(countries, m.Countries)
		outPorts = append(outPorts, m.Ports...)
		for _, p := range prefixesOf(m.Addresses) {
			addrs = append(addrs, p.Addr())
			if last := netipLast(p); last.Next().IsValid() {
				addrs = append(addrs, last.Next())
			}
		}
	}
	groups = union(groups, slices.Concat(s.Access.Groups, next.Access.Groups))
	addrs = append(addrs, netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("2001:db8::1"))
	// The places, the network ("") and, outward, the internet.
	vars := append([]string{"", "internet"}, places...)
	// Each country a rule names, and any other ("").
	countries = append(countries, "")
	if len(vars)+len(groups) > 10 || len(addrs) > 64 || len(countries) > 6 {
		return false
	}
	env := &RuleEnv{}
	addrs = alike(addrs, func(a netip.Addr) string {
		return answers(all, func(m Match) bool { return within(a, prefixesOf(m.Addresses)) })
	})
	slices.SortFunc(outPorts, func(a, b RulePort) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.Protocol, b.Protocol))
	})
	outPorts = slices.Compact(outPorts)
	where := func(ms []Match) func(Visitor) string {
		return func(v Visitor) string {
			return answers(ms, func(m Match) bool { return m.whereHolds(env, v) }, v.inNetwork(env))
		}
	}
	who := func(ms []Match) func(Visitor) string {
		return func(v Visitor) string {
			return answers(ms, func(m Match) bool { return m.whoHolds(v) }, v.Person != "", s.inAccess(v), next.inAccess(v))
		}
	}
	var wheres []Visitor
	for mask := 0; mask < 1<<len(vars); mask++ {
		in := map[string]bool{}
		for i, v := range vars {
			in[v] = mask&(1<<i) != 0
		}
		for _, a := range addrs {
			for _, c := range countries {
				wheres = append(wheres, Visitor{Addr: a, Country: c, in: in})
			}
			for _, port := range outPorts {
				d := Destination{Addr: a, Port: port.Port, Protocol: port.Protocol, in: in}
				if next.EvalOut(env, d).Allow && !s.EvalOut(env, d).Allow {
					return false
				}
			}
		}
	}
	whos := []Visitor{{}}
	for mask := 0; mask < 1<<len(groups); mask++ {
		var gs []string
		for i, g := range groups {
			if mask&(1<<i) != 0 {
				gs = append(gs, g)
			}
		}
		for _, p := range append(slices.Clone(people), "someone-else") {
			whos = append(whos, Visitor{Person: p, Groups: gs})
		}
	}
	wheres, whos = alike(wheres, where(all)), alike(whos, who(all))
	// narrower compares what stands in front of a path or a port.
	narrower := func(path, port string) bool {
		ms := conditions(slices.Concat(s.inRules(path, port), next.inRules(path, port)))
		for _, w := range alike(whos, who(ms)) {
			for _, v := range alike(wheres, where(ms)) {
				v.Person, v.Groups = w.Person, w.Groups
				if !atMost(next.EvalIn(env, v, path, port), s.EvalIn(env, v, path, port)) {
					return false
				}
			}
			// The mesh's devices and the cell's own skip where the rules ask
			// on the web, so they are compared apart.
			if port != "" {
				continue
			}
			for _, v := range []Visitor{{Mesh: true}, {Cell: true}} {
				v.Person, v.Groups = w.Person, w.Groups
				if !atMost(next.EvalIn(env, v, path, ""), s.EvalIn(env, v, path, "")) {
					return false
				}
			}
		}
		return true
	}
	for _, p := range union(paths, nil) {
		if !narrower(p, "") {
			return false
		}
	}
	for p := range ports {
		if !narrower("", p) || next.EvalIn(env, Visitor{Mesh: true}, "", p).Allow && !s.EvalIn(env, Visitor{Mesh: true}, "", p).Allow {
			return false
		}
	}
	// Each name a rule says, on each port: what the relay lets through.
	for _, n := range append(s.OutNames(), next.OutNames()...) {
		name := strings.Replace(n.Name, "*", "w", 1)
		for _, port := range append(slices.Clone(n.Ports), 443, 993) {
			d := Destination{Name: name, Port: port}
			if next.EvalOut(env, d).Allow && !s.EvalOut(env, d).Allow {
				return false
			}
		}
	}
	app := Destination{App: true, Port: 443}
	return !next.EvalOut(env, app).Allow || s.EvalOut(env, app).Allow
}

// conditions are the matches of rules, exceptions included.
func conditions(rules []Rule) []Match {
	var out []Match
	for _, r := range rules {
		out = append(slices.Concat(out, r.When), r.Except...)
	}
	return out
}

// answers says which of the matches hold, and more, as a key.
func answers(ms []Match, holds func(Match) bool, more ...bool) string {
	key := make([]byte, 0, len(ms)+len(more))
	add := func(yes bool) {
		if yes {
			key = append(key, '1')
		} else {
			key = append(key, '0')
		}
	}
	for _, m := range ms {
		add(holds(m))
	}
	for _, yes := range more {
		add(yes)
	}
	return string(key)
}

// alike keeps the first of the cases with the same key.
func alike[T any](cases []T, key func(T) string) []T {
	var out []T
	seen := map[string]bool{}
	for _, c := range cases {
		if k := key(c); !seen[k] {
			seen[k] = true
			out = append(out, c)
		}
	}
	return out
}

// atMost tells whether decision a lets in no more than b.
func atMost(a, b Decision) bool {
	switch {
	case !a.Allow:
		return true
	case !b.Allow:
		return false
	case b.SignIn && !a.SignIn:
		return false
	case b.SignIn && len(b.Groups)+len(b.People) > 0 && len(a.Groups)+len(a.People) == 0:
		return false
	case b.Check && !a.Check:
		return false
	}
	return true
}

func netipLast(p netip.Prefix) netip.Addr {
	a := p.Masked().Addr().As16()
	bits := p.Bits()
	if p.Addr().Is4() {
		bits += 96
	}
	for i := bits; i < 128; i++ {
		a[i/8] |= 1 << (7 - i%8)
	}
	out := netip.AddrFrom16(a)
	if p.Addr().Is4() {
		return out.Unmap()
	}
	return out
}
