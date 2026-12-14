package v1alpha1

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Servers by name (E-547): an app's allow rules that name servers go
// through a relay of its own, which answers the app's lookups of those
// names with itself and passes on only connections whose TLS names one.

// ruleName is a server's name in a rule: a DNS name of two labels or more,
// the last starting with a letter, or *. and such a name for every name
// below it.
var ruleName = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ServerName tells whether n is a server's name a rule or a check can
// take: a full DNS name, or *. and one.
func ServerName(n string) bool { return len(n) <= 253 && ruleName.MatchString(n) }

// NameHolds tells whether rule name pattern holds for name: the same name,
// or for *.example.com a name below example.com at any depth.
func NameHolds(pattern, name string) bool {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	if rest, ok := strings.CutPrefix(pattern, "*"); ok {
		return strings.HasSuffix(name, rest) && len(name) > len(rest)
	}
	return name == pattern
}

// NamePort is a name the app's relay lets through, on its ports.
// +kubebuilder:object:generate=false
type NamePort struct {
	Name  string
	Ports []int32
}

// OutNames are the names the app's allow rules let it connect to, each
// with its ports (443 unless a rule names others), sorted by name.
func (s *AppSpec) OutNames() []NamePort {
	ports := map[string][]int32{}
	for _, r := range s.outRules() {
		if r.Effect != RuleAllow {
			continue
		}
		for _, m := range r.When {
			ps := []int32{443}
			if len(m.Ports) > 0 {
				ps = nil
				for _, p := range m.Ports {
					ps = append(ps, p.Port)
				}
			}
			for _, n := range m.Names {
				ports[n] = append(ports[n], ps...)
			}
		}
	}
	var out []NamePort
	for n, ps := range ports {
		slices.Sort(ps)
		out = append(out, NamePort{Name: n, Ports: slices.Compact(ps)})
	}
	slices.SortFunc(out, func(a, b NamePort) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// RelayPorts are the ports the app's relay listens on, sorted.
func RelayPorts(names []NamePort) []int32 {
	var out []int32
	for _, n := range names {
		out = append(out, n.Ports...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
