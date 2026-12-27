package v1alpha1

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"go4.org/netipx"
	corev1 "k8s.io/api/core/v1"
)

// RuleRefusal says why the cell cannot hold rules, in plain words, and what
// would work instead (E-519, E-545).
// +kubebuilder:object:generate=false
type RuleRefusal struct {
	Code   string
	Msg    string
	Detail string
	Next   []RuleStep
	// Rule is the rule it is about.
	Rule string
}

// RuleStep is a next step: text, and the operation that does it.
// +kubebuilder:object:generate=false
type RuleStep struct {
	Text      string
	Operation string
}

func (e *RuleRefusal) Error() string { return e.Msg }

func pathWords(t string) string {
	if t == "" || t == "/" {
		return "the whole app"
	}
	return "paths starting with " + t
}

func refuse(r Rule, code, msg, detail string, next ...RuleStep) *RuleRefusal {
	return &RuleRefusal{Code: code, Msg: msg, Detail: detail, Next: next, Rule: r.Name}
}

var again = RuleStep{Text: "Change the rule and set the rules again.", Operation: "setReachRules"}

// CheckRules says why the cell cannot hold the app's rules as they are
// (E-545): a condition its layer cannot see, a contradiction, a rule that
// holds for nobody or one that locks everybody out. Nil: they hold.
// Groups and people are checked against the identity by the API.
func (s *AppSpec) CheckRules(env *RuleEnv, block bool) *RuleRefusal {
	if len(s.Rules) > 0 && s.Owner != "" {
		return &RuleRefusal{Code: "rule-personal", Msg: "A personal app takes no rules",
			Detail: "Only its owner opens it, through the cell's sign-in, and where it connects is their switch.",
			Next:   []RuleStep{{Text: "Make it a company app first.", Operation: "createDeploy"}}}
	}
	seen := map[string]bool{}
	for _, r := range s.Rules {
		if seen[r.Name] {
			return refuse(r, "rule-name", "Two rules have one name", fmt.Sprintf("%q is named twice: answers name the rule that decided.", r.Name), again)
		}
		seen[r.Name] = true
		if why := s.checkRule(env, r, block); why != nil {
			return why
		}
	}
	plan := s.OutPlan(env)
	if plan != nil {
		allows := plan.Allows
		if !plan.Replace {
			allows = s.needsAllows(env)
		}
		if _, split := Subtract(allows, plan.Denies); split {
			return &RuleRefusal{Code: "rule-port-split", Msg: "A deny on some ports cuts into a destination reached on every port",
				Detail: "The network names the ports an app reaches, never \"every port but these\": where the app may reach every port, a deny takes whole addresses.",
				Next:   []RuleStep{{Text: "Deny the addresses on every port.", Operation: "setReachRules"}, {Text: "Or name the ports the app reaches there instead of every port.", Operation: "setReachRules"}}}
		}
	}
	if _, err := s.WebRoutes(env, nil); err != nil {
		return err.(*RuleRefusal)
	}
	return s.lockout(env)
}

func (s *AppSpec) checkRule(env *RuleEnv, r Rule, block bool) *RuleRefusal {
	in := r.dir() == RuleIn
	conds := slices.Concat(r.When, r.Except)
	switch {
	case !in && r.Effect != RuleAllow && r.Effect != RuleDeny:
		return refuse(r, "rule-effect", "Where an app connects is allowed or denied", fmt.Sprintf("Rule %q says %s: limits, checks and sign-ins are for who reaches the app.", r.Name, r.Effect), again)
	case !in && (r.Path != "" || r.Port != ""):
		return refuse(r, "rule-target", "A rule on where the app connects names no path or port of its own",
			fmt.Sprintf("Rule %q: name the ports it connects to in its conditions (ports).", r.Name), again)
	case in && r.Path != "" && r.Port != "":
		return refuse(r, "rule-target", "A rule holds for a path or a port, not both", fmt.Sprintf("Rule %q names both.", r.Name), again)
	case r.Effect == RuleLimit && (r.Limit == nil || r.Limit.PerMinute == 0 && r.Limit.PerDay == 0 && r.Limit.MaxBody == nil):
		return refuse(r, "rule-limit", "A limit rule says its limit", fmt.Sprintf("Rule %q names none: say how many requests a minute or a day one visitor may make, or how large an upload may be.", r.Name), again)
	case r.Effect != RuleLimit && r.Limit != nil:
		return refuse(r, "rule-limit", "Only a limit rule has a limit", fmt.Sprintf("Rule %q is %s.", r.Name, r.Effect), again)
	case r.Limit != nil && r.Limit.MaxBody != nil && r.Limit.MaxBody.Sign() <= 0:
		return refuse(r, "rule-limit", "The largest upload is more than 0", fmt.Sprintf("Rule %q: give a size such as 2 MB, or leave it out for no limit.", r.Name), again)
	case in && r.Path != "" && (!routePath(r.Path) || strings.HasPrefix(r.Path, "/oauth2")):
		return refuse(r, "rule-path", "That is no path a rule can hold",
			fmt.Sprintf("%q: a path starts with / and holds letters, digits and . _ ~ %% / - only; /oauth2 is the cell's sign-in.", r.Path), again)
	case in && r.Port == "" && (block || s.Access.Subdomain == ""):
		return refuse(r, "rule-no-web", "The app has no web address", "Nobody opens it in a browser: the apps that use it reach it inside the cell.")
	}
	var port *Port
	if in && r.Port != "" {
		i := slices.IndexFunc(s.Access.Ports, func(p Port) bool { return p.Name == r.Port })
		if i < 0 {
			var names []string
			for _, p := range s.Access.Ports {
				names = append(names, p.Name)
			}
			return refuse(r, "rule-port", "The app has no port of that name",
				fmt.Sprintf("Rule %q names port %q; its ports are: %s.", r.Name, r.Port, strings.Join(append(names, "none")[:max(len(names), 1)], ", ")), again)
		}
		port = &s.Access.Ports[i]
		if r.Effect == RuleLimit || r.Effect == RuleCheck || r.Effect == RuleSignIn {
			return refuse(r, "rule-port-effect", "A port is allowed or denied by address",
				fmt.Sprintf("Port %d sees only addresses and ports, no request: no sign-in, limit or check stands in front of it.", port.Port),
				RuleStep{Text: "Allow or deny the addresses that reach it; the app checks who talks to it.", Operation: "setReachRules"})
		}
	}
	for i, m := range conds {
		except := i >= len(r.When)
		if why := s.checkMatch(env, r, m, in, port != nil, except); why != nil {
			return why
		}
	}
	if in && port == nil && (r.Effect == RuleSignIn || slices.ContainsFunc(r.When, Match.identity)) && s.Access.Auth.Mode != "proxy" && (len(s.Access.Clients) > 0 || len(s.Access.Hosts) > 0) {
		return refuse(r, "rule-clients", "The app cannot stand behind the cell's sign-in",
			"The cell's sign-in in front of it would turn away its apps on phones and computers, or the devices on its extra names, which sign in by themselves.",
			RuleStep{Text: "Let people in by where they are instead: its own sign-in stays.", Operation: "setReachRules"})
	}
	return s.never(env, r)
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// insideName tells whether a server's name is one of the cell's own: its
// cluster's, or under its domain.
func insideName(n, domain string) bool {
	n = strings.TrimPrefix(n, "*.")
	for _, d := range []string{"cluster.local", "svc", "local", "localhost", "internal", domain} {
		if d != "" && (n == d || strings.HasSuffix(n, "."+d)) {
			return true
		}
	}
	return false
}

func (s *AppSpec) checkMatch(env *RuleEnv, r Rule, m Match, in, port, except bool) *RuleRefusal {
	switch {
	case in && (m.Internet || m.Apps || len(m.Names) > 0 || len(m.Ports) > 0):
		return refuse(r, "rule-condition", "That condition is for where the app connects",
			fmt.Sprintf("Rule %q is about who reaches the app: internet, apps, names and ports say where it connects (direction out).", r.Name), again)
	case !in && (m.identity() || m.Mesh || len(m.Countries) > 0):
		return refuse(r, "rule-condition", "That condition is for who reaches the app",
			fmt.Sprintf("Rule %q is about where the app connects: sign-ins, groups, people, the mesh and countries say who reaches it.", r.Name), again)
	case !in && m.Network:
		return refuse(r, "rule-out-network", "Name the devices in the company network",
			"An app reaches the company's devices one by one: the whole network would hold the office's computers too.",
			RuleStep{Text: "Name the devices' addresses, or a place that holds them.", Operation: "setReachRules"})
	case m.identity() && (except || r.Effect == RuleDeny):
		return refuse(r, "rule-identity", "The cell's sign-in lets people in; it keeps nobody out",
			fmt.Sprintf("Rule %q keeps out by who is signed in. The sign-in can let in groups and people, never all but some.", r.Name),
			RuleStep{Text: "Allow the groups and people who may open it instead.", Operation: "setReachRules"})
	case m.identity() && (r.Effect == RuleLimit || r.Effect == RuleCheck):
		return refuse(r, "rule-limit-identity", "Limits and the check go by address",
			fmt.Sprintf("Rule %q: a visitor is counted and checked by their address, before any sign-in.", r.Name),
			RuleStep{Text: "Name the addresses or places the limit holds for.", Operation: "setReachRules"})
	case m.identity() && port:
		return refuse(r, "rule-port-sign-in", "A port sees addresses, not people",
			fmt.Sprintf("Rule %q: the port takes connections, not requests, so no sign-in stands in front of it.", r.Name),
			RuleStep{Text: "Allow the addresses or places that reach the port; the app checks who talks to it.", Operation: "setReachRules"})
	case in && !port && m.Mesh && (except || r.Effect != RuleAllow && r.Effect != RuleSignIn):
		return refuse(r, "rule-mesh", "The mesh's devices always reach the web address",
			"They arrive through the cell's own router, which every rule on the web lets in with the cell's health checks.",
			RuleStep{Text: "Take the device out of the mesh, or ask for the sign-in.", Operation: "setReachRules"})
	case len(m.Countries) > 0 && port:
		return refuse(r, "rule-country-port", "A port is held by address, and a country is too many of them",
			fmt.Sprintf("Rule %q names a country at a port: the network rule in front of a port lists addresses, and a country holds hundreds of thousands.", r.Name),
			RuleStep{Text: "Name the addresses, or a place that holds them, such as a partner's.", Operation: "setReachRules"})
	case slices.ContainsFunc(m.Countries, func(c string) bool { return !countryCode.MatchString(c) }):
		return refuse(r, "rule-country-code", "That is no country's code",
			fmt.Sprintf("Rule %q: name countries by their two capital letters (ISO 3166), such as DE, AT or US.", r.Name), again)
	case len(m.Names) > 0 && (except || r.Effect != RuleAllow):
		return refuse(r, "rule-names-deny", "A name can let the app out, never keep it in",
			fmt.Sprintf("Rule %q keeps the app from a name: while it reaches the internet it would still reach the addresses behind it, which serve many other names too.", r.Name),
			RuleStep{Text: "Let the app out only to the names and addresses it needs; the rest stays closed.", Operation: "setReachRules"})
	case len(m.Names) > 0 && (m.Internet || m.Apps || len(m.Places) > 0 || len(m.Addresses) > 0):
		return refuse(r, "rule-names-mix", "A name is a destination of its own",
			fmt.Sprintf("Rule %q names servers and addresses, places, the internet or the cell's apps in one condition: a connection goes to a name or to an address, never to both.", r.Name),
			RuleStep{Text: "Put the names in a condition of their own, beside the others.", Operation: "setReachRules"})
	case len(m.Names) > 0 && slices.ContainsFunc(m.Ports, func(p RulePort) bool { return p.Protocol == corev1.ProtocolUDP }):
		return refuse(r, "rule-names-port", "A name is reached over TCP",
			fmt.Sprintf("Rule %q names a UDP port: the relay tells the name from the start of a TLS connection, which UDP does not carry.", r.Name), again)
	}
	for _, n := range m.Names {
		switch {
		case !ServerName(n):
			return refuse(r, "rule-name-server", "That is no server's name",
				fmt.Sprintf("%q: give a full name in small letters, such as api.example.com, or *.example.com for every name below it.", n), again)
		case insideName(n, env.Domain):
			return refuse(r, "rule-names-inside", "That name is inside the cell",
				fmt.Sprintf("%q is one of the cell's own names: an app reaches the cell's apps and services through what it needs, never by a rule.", n),
				RuleStep{Text: "To reach the cell's other apps, allow apps instead.", Operation: "setReachRules"})
		}
	}
	for _, n := range m.Places {
		if _, ok := env.Places[n]; !ok {
			return refuse(r, "rule-place", fmt.Sprintf("There is no place %q", n), fmt.Sprintf("Rule %q names it.", r.Name),
				RuleStep{Text: "Make the place with its addresses.", Operation: "setPlace"})
		}
	}
	addrs := slices.Clone(m.Addresses)
	if !in {
		// A place's addresses outward pass the same test as an address.
		for _, n := range m.Places {
			for _, p := range env.Places[n] {
				addrs = append(addrs, p.String())
			}
		}
	}
	for _, a := range addrs {
		p, err := ParseRange(a)
		switch {
		case err != nil:
			return refuse(r, "rule-address", "That is no address or range", fmt.Sprintf("%q: %v. Give an address such as 203.0.113.7 or a range such as 203.0.113.0/24, IPv6 alike.", a, err), again)
		case slices.ContainsFunc(CellRanges, func(c netip.Prefix) bool { return c.Overlaps(p) }):
			return refuse(r, "rule-address", "That is the cell's own network",
				fmt.Sprintf("%s lies in the cell's own networks, which the rules never touch: its apps, its health checks and its mesh.", a), again)
		case !in && !PublicSet(env.Net).ContainsPrefix(p):
			if _, why := (Outbound{Address: a}).Office(env.Net); why != "" {
				return refuse(r, "rule-office", "The app cannot reach that address", why, again)
			}
		}
	}
	return nil
}

// routePath is a path a route takes, as RouteLimit's.
func routePath(p string) bool {
	return strings.HasPrefix(p, "/") && !strings.ContainsFunc(p, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("._~%/-", c)
	})
}

// never refuses a rule that holds for nobody: its conditions contradict
// each other, or a deny of its target keeps out all it lets in.
func (s *AppSpec) never(env *RuleEnv, r Rule) *RuleRefusal {
	in := r.dir() == RuleIn
	port := r.Port != ""
	when := r.When
	if len(when) == 0 {
		when = []Match{{}}
	}
	var set *netipx.IPSet
	if in {
		var ss []*netipx.IPSet
		for _, m := range when {
			if !port || !m.Mesh {
				// A condition on countries holds for its first.
				e := *env
				if len(m.Countries) > 0 {
					e.country = m.Countries[0]
				}
				ss = append(ss, m.whereSet(&e, port))
			}
		}
		set = minus(or(ss...), r.exceptSet(env, port))
		if port && slices.ContainsFunc(when, func(m Match) bool { return m.Mesh || m.Network }) {
			return nil // the mesh's devices
		}
	} else {
		if slices.ContainsFunc(when, func(m Match) bool { return m.Apps || len(m.Names) > 0 }) {
			return nil
		}
		var ss, ex []*netipx.IPSet
		for _, m := range when {
			ss = append(ss, m.toSet(env))
		}
		for _, m := range r.Except {
			ex = append(ex, m.toSet(env))
		}
		set = minus(or(ss...), or(ex...))
	}
	if empty(set) {
		return refuse(r, "rule-never", "The rule holds for nobody",
			fmt.Sprintf("Rule %q: no address meets its conditions together (a place outside the company network, an exception that covers all it names, or a place without addresses).", r.Name), again)
	}
	if !in || !r.allows() {
		return nil
	}
	var denies []*netipx.IPSet
	for _, d := range s.inRules(cmpPath(r.Path), r.Port) {
		if d.Effect == RuleDeny {
			denies = append(denies, d.inSet(env, port))
		}
	}
	if len(denies) > 0 && empty(minus(set, or(denies...))) {
		return refuse(r, "rule-shadowed", "A deny keeps out everyone the rule lets in",
			fmt.Sprintf("Rule %q lets in only visitors that a deny of %s keeps out: a deny always wins.", r.Name, pathWords(r.Path)),
			RuleStep{Text: "Add the visitors as an exception to the deny.", Operation: "setReachRules"})
	}
	return nil
}

func cmpPath(p string) string {
	if p == "" {
		return "/"
	}
	return p
}

// lockout refuses rules that would let nobody open a path of the app, or
// reach one of its ports: the admins could not open it either.
func (s *AppSpec) lockout(env *RuleEnv) *RuleRefusal {
	for _, r := range s.Rules {
		if r.dir() != RuleIn {
			continue
		}
		if r.Port != "" {
			if src, _, mesh := s.PortSources(env, r.Port); len(src) == 0 && !mesh {
				return refuse(r, "rule-locks-out", fmt.Sprintf("Nobody would reach port %s", r.Port),
					"The rules keep out every address and the mesh: the app's clients could not connect, the admins' neither.",
					RuleStep{Text: "Allow at least the places that use it.", Operation: "setReachRules"},
					RuleStep{Text: "Or take the port away in its setup.", Operation: "setAppSetup"})
			}
			continue
		}
		routes, err := s.targetRoutes(env, cmpPath(r.Path))
		outside := slices.ContainsFunc(routes, func(w WebRoute) bool {
			return !w.Refuse && (w.Sources == nil || !empty(minus(setOf(w.Sources...), setOf(CellRanges...))))
		})
		if err == nil && !outside {
			return refuse(r, "rule-locks-out", "Nobody would open "+pathWords(r.Path),
				"The rules keep out every visitor, the admins too; only the cell's own health checks would pass.",
				RuleStep{Text: "Allow at least the places or groups that work with it.", Operation: "setReachRules"},
				RuleStep{Text: "To take the app away, remove it instead.", Operation: "removeApp"})
		}
	}
	return nil
}

// CountryCode tells whether c is a country's ISO code.
func CountryCode(c string) bool { return countryCode.MatchString(c) }

// NamesCountries tells whether the rules name a country (E-547).
func (s *AppSpec) NamesCountries() bool {
	for _, r := range s.Rules {
		for _, m := range slices.Concat(r.When, r.Except) {
			if len(m.Countries) > 0 {
				return true
			}
		}
	}
	return false
}
