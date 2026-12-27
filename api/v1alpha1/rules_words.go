package v1alpha1

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/eigen-hq/eigen-platform/internal/inwords"
)

// RuleOrder is how the rules decide, in the words every answer shows (E-545).
const RuleOrder = "A deny wins, also for every path below its own. Then the allow rules of the most specific path or port that has any are its whole list: one that holds lets the visitor in, and the least it asks of them wins. Without allow rules the app's reach decides who opens it and what it needs decides where it connects. Limits and the visitor check add up. The cell's own on the web, its health checks and the devices of its mesh, which arrive through its router, count as being in every place and pass every deny and limit, but sign in where the rules ask it."

// RuleLine is one part of an app's rules in words (E-545): what holds for
// one target, the rules it comes from, and one deliberate step deeper the
// addresses and steps the cell sets.
// +kubebuilder:object:generate=false
type RuleLine struct {
	// Target: web, web:<path>, port:<name>, hosts (not covered) or out.
	Target string   `json:"target"`
	Text   string   `json:"text" said:"mixed"`
	Rules  []string `json:"rules,omitempty"`
	Raw    []string `json:"raw,omitempty"`
}

// orList joins as people do: "a, b or c", with the mark of cell.AndList where
// a name has an "or" itself.
func orList(items []string) string {
	mark := ""
	if slices.ContainsFunc(items, func(i string) bool { return strings.Contains(i, " or ") }) {
		mark = "\u2060"
	}
	if len(items) < 2 {
		return strings.Join(items, "") + mark
	}
	return strings.Join(items[:len(items)-1], ", ") + " or" + mark + " " + items[len(items)-1]
}

// countryNames are the countries by their English names: "Germany".
func countryNames(codes []string) []string {
	out := slices.Clone(codes)
	for i, c := range codes {
		if r, err := language.ParseRegion(c); err == nil {
			if n := display.English.Regions().Name(r); n != "" {
				out[i] = n
			}
		}
	}
	return out
}

// whoWords says an in-match in words.
func (m Match) whoWords() string {
	var parts []string
	if m.SignedIn && len(m.Groups)+len(m.People) == 0 {
		parts = append(parts, "signed in")
	}
	if len(m.Groups) > 0 {
		parts = append(parts, "in "+orList(m.Groups))
	}
	if len(m.People) > 0 {
		parts = append(parts, "signed in as "+orList(m.People))
	}
	if m.Network {
		parts = append(parts, "from the company network")
	}
	if m.Mesh {
		parts = append(parts, "a device in the mesh")
	}
	if len(m.Places) > 0 {
		parts = append(parts, "from "+orList(m.Places))
	}
	if len(m.Addresses) > 0 {
		parts = append(parts, "from "+orList(m.Addresses))
	}
	if len(m.Countries) > 0 {
		parts = append(parts, "from addresses registered in "+orList(countryNames(m.Countries)))
	}
	if len(parts) == 0 {
		return "anyone"
	}
	return strings.Join(parts, " and ")
}

// toWords says an out-match in words.
func (m Match) toWords() string {
	var parts []string
	if m.Apps {
		parts = append(parts, "the cell's other apps")
	}
	if m.Internet || !m.Apps && len(m.Places)+len(m.Addresses)+len(m.Names) == 0 {
		parts = append(parts, "the internet")
	}
	parts = append(parts, m.Places...)
	parts = append(parts, m.Addresses...)
	parts = append(parts, m.Names...)
	t := orList(parts)
	if len(m.Ports) > 0 {
		var ps []string
		for _, p := range m.Ports {
			ps = append(ps, fmt.Sprintf("%d/%s", p.Port, cmp.Or(string(p.Protocol), "TCP")))
		}
		t += " on port " + orList(ps)
	} else if len(m.Names) > 0 {
		t += " on port 443"
	}
	if len(m.Names) > 0 {
		t += ", over TLS"
	}
	return t
}

func (r Rule) words() string {
	var when []string
	for _, m := range r.When {
		if r.dir() == RuleIn {
			when = append(when, m.whoWords())
		} else {
			when = append(when, m.toWords())
		}
	}
	t := orList(when)
	if t == "" {
		t = "anyone"
		if r.dir() == RuleOut {
			t = "the internet"
		}
	}
	if len(r.Except) > 0 {
		var ex []string
		for _, m := range r.Except {
			if r.dir() == RuleIn {
				ex = append(ex, m.whoWords())
			} else {
				ex = append(ex, m.toWords())
			}
		}
		t += " except " + orList(ex)
	}
	return t
}

func quoted(rules []Rule) string {
	var n []string
	for _, r := range rules {
		n = append(n, fmt.Sprintf("%q", r.Name))
	}
	return strings.Join(n, ", ")
}

func ruleNames(rules []Rule) []string {
	var n []string
	for _, r := range rules {
		n = append(n, r.Name)
	}
	return n
}

// ExplainRules says the app's rules in words, as the cell holds them
// (E-545): who reaches its web address and each of its ports, and where it
// connects, worked out by the platform. Raw holds the addresses and steps.
func (s *AppSpec) ExplainRules(env *RuleEnv) []RuleLine {
	var out []RuleLine
	if s.Access.Subdomain != "" {
		targets := []string{"/"}
		for _, r := range s.Rules {
			if r.dir() == RuleIn && r.Port == "" && r.Path != "" {
				targets = append(targets, r.Path)
			}
		}
		slices.Sort(targets)
		for _, t := range slices.Compact(targets) {
			out = append(out, s.explainTarget(env, t, ""))
		}
	}
	for _, p := range s.Access.Ports {
		out = append(out, s.explainTarget(env, "", p.Name))
	}
	// Extra hosts are no part of the rules yet: say so, so nobody counts on
	// them there.
	if len(s.Access.Hosts) > 0 && slices.ContainsFunc(s.Rules, func(r Rule) bool { return r.dir() == RuleIn && r.Port == "" }) {
		var names []string
		for _, h := range s.Access.Hosts {
			names = append(names, h.Name)
		}
		out = append(out, RuleLine{Target: "hosts", Raw: names,
			Text: "Its extra hosts (" + strings.Join(names, ", ") + ") keep the reach they had: the rules do not cover them yet."})
	}
	return append(out, s.explainOut(env))
}

func (s *AppSpec) explainTarget(env *RuleEnv, path, port string) RuleLine {
	rules := s.inRules(cmp.Or(path, "/"), port)
	line := RuleLine{Target: "web", Rules: ruleNames(rules)}
	what := pathWords(path)
	if path != "/" && path != "" {
		line.Target = "web:" + path
	}
	if port != "" {
		line.Target = "port:" + port
		i := slices.IndexFunc(s.Access.Ports, func(p Port) bool { return p.Name == port })
		what = fmt.Sprintf("Port %s (%d/%s)", port, s.Access.Ports[i].Port, cmp.Or(string(s.Access.Ports[i].Protocol), "TCP"))
	}
	var parts []string
	for _, r := range rules {
		if r.Effect == RuleDeny {
			parts = append(parts, fmt.Sprintf("nobody %s gets in (rule %q)", r.words(), r.Name))
		}
	}
	if list := allowList(rules); len(list) > 0 {
		var who []string
		for _, r := range list {
			w := r.words()
			if r.Effect == RuleSignIn {
				w += ", after the cell's sign-in"
			}
			who = append(who, w)
		}
		lead := "only"
		if len(parts) > 0 {
			lead = "of the rest, only"
		}
		switch {
		case !slices.Contains(who, "anyone"):
			parts = append(parts, fmt.Sprintf("%s %s (rule %s)", lead, strings.Join(who, "; or "), quoted(list)))
		case len(parts) > 0:
			parts = append(parts, "of the rest, anyone (rule "+quoted(list)+")")
		default:
			parts = append(parts, "anyone (rule "+quoted(list)+")")
		}
	} else {
		lead := ""
		if len(parts) > 0 {
			lead = "of the rest, "
		}
		if port != "" {
			parts = append(parts, lead+"anyone who reaches the cell's address (no allow rule)")
		} else {
			parts = append(parts, lead+reachText[s.Reach()]+" (its reach)")
		}
	}
	for _, r := range rules {
		switch r.Effect {
		case RuleLimit:
			parts = append(parts, fmt.Sprintf("%s: %s (rule %q)", r.words(), limitWords(r.Limit), r.Name))
		case RuleCheck:
			parts = append(parts, fmt.Sprintf("%s: first the visitor check in the browser (rule %q)", r.words(), r.Name))
		}
	}
	if len(s.Access.Groups) > 0 && port == "" {
		parts = append(parts, "where the cell's sign-in stands, only "+orList(s.Access.Groups)+" (its groups)")
	}
	line.Text = what + ": " + strings.Join(parts, "; ") + "."
	if port != "" {
		src, all, mesh := s.PortSources(env, port)
		switch {
		case all:
			line.Raw = append(line.Raw, "network rule: every source")
		default:
			line.Raw = append(line.Raw, "network rule from: "+prefixWords(src))
		}
		line.Raw = append(line.Raw, fmt.Sprintf("in the mesh's policy: %t", mesh))
		return line
	}
	routes, err := s.targetRoutes(env, cmp.Or(path, "/"))
	if err != nil {
		line.Raw = append(line.Raw, err.Error())
	}
	for _, r := range routes {
		if r.Refuse {
			line.Raw = append(line.Raw, fmt.Sprintf("route %s from everyone else but the cell's own: refused", r.Path))
			continue
		}
		step := "to the app"
		if r.SignIn {
			step = "sign-in, then the app"
			if len(r.Groups)+len(r.People) > 0 {
				step = "sign-in for " + orList(append(slices.Clone(r.Groups), r.People...)) + ", then the app"
			}
		}
		if len(r.Limits) > 0 {
			step += ", limits " + strings.Join(r.Limits, ", ")
		}
		if r.Check {
			step += ", the visitor check"
		}
		from := "everyone"
		if r.Sources != nil {
			from = prefixWords(r.Sources)
		}
		line.Raw = append(line.Raw, fmt.Sprintf("route %s from %s: %s", r.Path, from, step))
	}
	return line
}

func prefixWords(ps []netip.Prefix) string {
	var out []string
	for i, p := range ps {
		if i == 20 {
			out = append(out, fmt.Sprintf("and %d more", len(ps)-20))
			break
		}
		out = append(out, p.String())
	}
	return strings.Join(out, ", ")
}

func limitWords(l *VisitorLimit) string {
	if l == nil {
		return "no limit"
	}
	var parts []string
	if l.PerMinute > 0 {
		parts = append(parts, fmt.Sprintf("at most %d a minute", l.PerMinute))
	}
	if l.PerDay > 0 {
		parts = append(parts, fmt.Sprintf("%d a day", l.PerDay))
	}
	if l.MaxBody != nil {
		parts = append(parts, "uploads up to "+inwords.Size(l.MaxBody.Value()))
	}
	return strings.Join(parts, ", ") + " per visitor"
}

func (s *AppSpec) explainOut(env *RuleEnv) RuleLine {
	rules := s.outRules()
	line := RuleLine{Target: "out", Rules: ruleNames(rules)}
	var parts []string
	for _, r := range rules {
		if r.Effect == RuleDeny {
			parts = append(parts, fmt.Sprintf("never %s (rule %q)", r.words(), r.Name))
		}
	}
	var allows []Rule
	for _, r := range rules {
		if r.Effect == RuleAllow {
			allows = append(allows, r)
		}
	}
	if len(allows) > 0 {
		var where []string
		for _, r := range allows {
			where = append(where, r.words())
		}
		parts = append(parts, fmt.Sprintf("only %s (rule %s), besides the cell's services it needs", orList(where), quoted(allows)))
	} else {
		var need []string
		if s.Internet() {
			need = append(need, "websites and services on the internet (ports 80 and 443)")
		}
		for _, o := range s.Needs.Outbound {
			need = append(need, o.text())
		}
		if s.Owner == "" && s.CopyOf == nil {
			need = append(need, "the cell's other apps")
		}
		if len(need) == 0 {
			need = []string{"nothing outside the cell"}
		}
		lead := ""
		if len(parts) > 0 {
			lead = "otherwise "
		}
		parts = append(parts, lead+"what it needs: "+strings.Join(need, "; "))
	}
	line.Text = "Where it connects: " + strings.Join(parts, "; ") + "."
	if p := s.OutPlan(env); p != nil {
		allow := p.Allows
		if !p.Replace {
			allow = s.needsAllows(env)
		}
		res, _ := Subtract(allow, p.Denies)
		for _, a := range res {
			ports := "every port"
			if a.Ports != nil {
				var ps []string
				for _, x := range a.Ports {
					ps = append(ps, fmt.Sprintf("%d/%s", x.Port, x.Protocol))
				}
				ports = strings.Join(ps, ", ")
			}
			line.Raw = append(line.Raw, fmt.Sprintf("network rule to %s on %s", prefixWords(a.Prefixes), ports))
		}
		line.Raw = append(line.Raw, fmt.Sprintf("other apps through the ingress: %t", p.Apps))
		for _, n := range s.OutNames() {
			line.Raw = append(line.Raw, fmt.Sprintf("relay lets through %s on %v (TLS names it)", n.Name, n.Ports))
		}
	}
	return line
}
