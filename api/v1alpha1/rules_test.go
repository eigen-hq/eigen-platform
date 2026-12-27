package v1alpha1

import (
	"math/rand/v2"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func ruleEnv() *RuleEnv {
	p := netip.MustParsePrefix
	return &RuleEnv{
		Places: map[string][]netip.Prefix{
			"Office Berlin": {p("203.0.113.0/28")},
			"Office Munich": {p("198.51.100.16/29"), p("2001:db8:10::/48")},
			"Accountant":    {p("192.0.2.77/32")},
			"Partner Acme":  {p("45.10.20.0/24")},
			"Mail provider": {p("185.70.40.0/24")},
			"Payments":      {p("54.187.174.169/32"), p("54.187.205.235/32")},
		},
		Network: []netip.Prefix{p("10.42.0.0/16"), p("10.43.0.0/16")},
	}
}

func wiki() *AppSpec {
	return &AppSpec{Access: Access{Subdomain: "wiki", Port: 80, Auth: Auth{Mode: "oidc"}}}
}

func visitor(a string) Visitor { return Visitor{Addr: netip.MustParseAddr(a)} }

func TestRuleUseCases(t *testing.T) {
	env := ruleEnv()
	// (a) payroll opens only from the office and the accountant's.
	payroll := wiki()
	payroll.Rules = []Rule{{Name: "offices only", Effect: RuleAllow, When: []Match{{Places: []string{"Office Berlin", "Accountant"}}}}}
	if err := payroll.CheckRules(env, false); err != nil {
		t.Fatalf("(a) refused: %v", err)
	}
	for addr, want := range map[string]bool{"203.0.113.5": true, "192.0.2.77": true, "8.8.8.8": false} {
		if d := payroll.EvalIn(env, visitor(addr), "/salaries", ""); d.Allow != want {
			t.Errorf("(a) %s: %+v", addr, d)
		}
	}
	// (b) a partner's server reaches the API port, nobody else.
	api := wiki()
	api.Access.Ports = []Port{{Name: "api", Port: 8443, Protocol: corev1.ProtocolTCP}}
	api.Rules = []Rule{{Name: "partner api", Effect: RuleAllow, Port: "api", When: []Match{{Places: []string{"Partner Acme"}}}}}
	if err := api.CheckRules(env, false); err != nil {
		t.Fatalf("(b) refused: %v", err)
	}
	if src, all, mesh := api.PortSources(env, "api"); all || mesh || len(src) != 1 || src[0].String() != "45.10.20.0/24" {
		t.Errorf("(b) port sources %v %t %t", src, all, mesh)
	}
	if api.EvalIn(env, visitor("8.8.8.8"), "", "api").Allow || !api.EvalIn(env, visitor("45.10.20.9"), "", "api").Allow {
		t.Error("(b) port decisions")
	}
	// The web address stays as it was.
	if !api.EvalIn(env, visitor("8.8.8.8"), "/", "").Allow {
		t.Error("(b) the web address changed")
	}
	// (c) the CRM talks only to its mail and payment providers.
	crm := wiki()
	crm.Rules = []Rule{{Name: "providers only", Direction: RuleOut, Effect: RuleAllow, When: []Match{
		{Places: []string{"Mail provider"}, Ports: []RulePort{{Port: 993}, {Port: 465}}},
		{Places: []string{"Payments"}, Ports: []RulePort{{Port: 443}}}}}}
	if err := crm.CheckRules(env, false); err != nil {
		t.Fatalf("(c) refused: %v", err)
	}
	out := func(a string, port int32) bool {
		return crm.EvalOut(env, Destination{Addr: netip.MustParseAddr(a), Port: port}).Allow
	}
	if !out("185.70.40.3", 993) || out("185.70.40.3", 443) || !out("54.187.174.169", 443) || out("1.1.1.1", 443) {
		t.Error("(c) destinations")
	}
	if crm.EvalOut(env, Destination{App: true, Port: 443}).Allow {
		t.Error("(c) still reaches other apps")
	}
	plan := crm.OutPlan(env)
	if !plan.Replace || plan.Apps || len(plan.Allows) != 2 {
		t.Errorf("(c) plan %+v", plan)
	}
	// (d) the wiki only from two offices, /public to anyone; it narrows.
	d := wiki()
	d.Rules = []Rule{
		{Name: "offices", Effect: RuleAllow, When: []Match{{Places: []string{"Office Berlin", "Office Munich"}}}},
		{Name: "public", Effect: RuleAllow, Path: "/public"}}
	if err := d.CheckRules(env, false); err != nil {
		t.Fatalf("(d) refused: %v", err)
	}
	if d.EvalIn(env, visitor("8.8.8.8"), "/docs", "").Allow || !d.EvalIn(env, visitor("8.8.8.8"), "/public/a", "").Allow || !d.EvalIn(env, visitor("2001:db8:10::5"), "/docs", "").Allow {
		t.Error("(d) decisions")
	}
	if !wiki().RulesNarrow(&AppSpec{Access: wiki().Access, Rules: d.Rules[:1]}) {
		t.Error("(d) closing to the offices should narrow")
	}
	if wiki().RulesNarrow(d) {
		// /public opens nothing new on an app open to anyone, so it narrows too.
		t.Log("(d) with /public narrows")
	}
	if (&AppSpec{Access: wiki().Access, Rules: d.Rules[:1]}).RulesNarrow(d) {
		t.Error("(d) opening /public again widens")
	}
	// (e) block one country except the partner there (E-547): the
	// partner's addresses pass, the rest pass unless they are from there.
	e := wiki()
	e.Rules = []Rule{{Name: "no X", Effect: RuleDeny, When: []Match{{Countries: []string{"XX"}}}, Except: []Match{{Places: []string{"Partner Acme"}}}}}
	if err := e.CheckRules(env, false); err != nil {
		t.Fatalf("(e) refused: %v", err)
	}
	from := func(a, c string) Visitor { v := visitor(a); v.Country = c; return v }
	if e.EvalIn(env, from("45.11.0.1", "XX"), "/", "").Allow || !e.EvalIn(env, from("45.10.20.1", "XX"), "/", "").Allow || !e.EvalIn(env, from("8.8.8.8", "DE"), "/", "").Allow {
		t.Error("(e) country decisions")
	}
	routes, err := e.WebRoutes(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	var filtered, partner bool
	for _, r := range routes {
		filtered = filtered || slices.Equal(r.NotCountries, []string{"XX"}) && !within(netip.MustParseAddr("45.10.20.1"), r.Sources)
		partner = partner || r.NotCountries == nil && !r.Refuse && within(netip.MustParseAddr("45.10.20.1"), r.Sources)
	}
	if !filtered || !partner {
		t.Errorf("(e) routes %+v", routes)
	}
	// Open from one country, a sign-in from the rest: a route cannot ask.
	e.Rules = []Rule{{Name: "de", Effect: RuleAllow, When: []Match{{Countries: []string{"DE"}}}}, {Name: "rest", Effect: RuleSignIn}}
	if err := e.CheckRules(env, false); err == nil || err.Code != "rule-country-mix" {
		t.Errorf("(e) mix %v", err)
	}
	e.Rules = []Rule{{Name: "no X", Effect: RuleDeny, When: []Match{{Addresses: []string{"45.10.0.0/16"}}}, Except: []Match{{Places: []string{"Partner Acme"}}}}}
	if err := e.CheckRules(env, false); err != nil {
		t.Fatalf("(e) refused: %v", err)
	}
	if e.EvalIn(env, visitor("45.10.9.9"), "/", "").Allow || !e.EvalIn(env, visitor("45.10.20.1"), "/", "").Allow || !e.EvalIn(env, visitor("8.8.8.8"), "/", "").Allow {
		t.Error("(e) decisions")
	}
	// (f) no rules: nothing changes.
	f := wiki()
	if routes, _ := f.WebRoutes(env, []string{"/api"}); routes != nil || f.OutPlan(env) != nil || f.CheckRules(env, false) != nil {
		t.Error("(f) an app without rules changed")
	}
}

func TestRuleRefusals(t *testing.T) {
	env := ruleEnv()
	ports := wiki()
	ports.Access.Ports = []Port{{Name: "voice", Port: 7881, Protocol: corev1.ProtocolUDP}}
	for name, c := range map[string]struct {
		rules []Rule
		code  string
	}{
		"sign-in on a port": {[]Rule{{Name: "x", Effect: RuleAllow, Port: "voice", When: []Match{{SignedIn: true}}}}, "rule-port-sign-in"},
		"deny by group":     {[]Rule{{Name: "x", Effect: RuleDeny, When: []Match{{Groups: []string{"interns"}}}}}, "rule-identity"},
		"deny everyone":     {[]Rule{{Name: "x", Effect: RuleDeny}}, "rule-locks-out"},
		"contradiction":     {[]Rule{{Name: "x", Effect: RuleAllow, When: []Match{{Network: true, Places: []string{"Office Berlin"}}}}}, "rule-never"},
		"shadowed":          {[]Rule{{Name: "a", Effect: RuleAllow, When: []Match{{Places: []string{"Accountant"}}}}, {Name: "d", Effect: RuleDeny, When: []Match{{Addresses: []string{"192.0.2.0/24"}}}}}, "rule-shadowed"},
		"unknown place":     {[]Rule{{Name: "x", Effect: RuleAllow, When: []Match{{Places: []string{"Mars"}}}}}, "rule-place"},
		"deny a name":       {[]Rule{{Name: "x", Direction: RuleOut, Effect: RuleDeny, When: []Match{{Names: []string{"tracker.example.com"}}}}}, "rule-names-deny"},
		"name and place":    {[]Rule{{Name: "x", Direction: RuleOut, Effect: RuleAllow, When: []Match{{Names: []string{"api.example.com"}, Places: []string{"Payments"}}}}}, "rule-names-mix"},
		"name inside":       {[]Rule{{Name: "x", Direction: RuleOut, Effect: RuleAllow, When: []Match{{Names: []string{"db.app-x.svc.cluster.local"}}}}}, "rule-names-inside"},
		"bad name":          {[]Rule{{Name: "x", Direction: RuleOut, Effect: RuleAllow, When: []Match{{Names: []string{"API.Example.com"}}}}}, "rule-name-server"},
		"mesh deny":         {[]Rule{{Name: "x", Effect: RuleDeny, When: []Match{{Mesh: true}}}}, "rule-mesh"},
		"port split":        {[]Rule{{Name: "x", Direction: RuleOut, Effect: RuleAllow}, {Name: "y", Direction: RuleOut, Effect: RuleDeny, When: []Match{{Ports: []RulePort{{Port: 25}}}}}}, "rule-port-split"},
		"groups or people":  {[]Rule{{Name: "x", Effect: RuleAllow, When: []Match{{Groups: []string{"it"}}, {People: []string{"ada"}}}}}, "rule-groups-or-people"},
	} {
		s := *ports
		s.Rules = c.rules
		if err := s.CheckRules(env, false); err == nil || err.Code != c.code {
			t.Errorf("%s: want %s, got %v", name, c.code, err)
		}
	}
}

// A rule the cell would take and not hold is worse than none: whoever set it
// believes it. Each of these is refused, one by one.
func TestRulesNobodyWouldHold(t *testing.T) {
	env := ruleEnv()
	who := func(m Match) []Match { return []Match{m} }
	here, name, nothing := []string{"192.0.2.0/24"}, []string{"api.example.com"}, resource.MustParse("0")
	for _, c := range []struct {
		code string
		r    Rule
	}{
		// What a rule on where the app connects cannot say, and one on who reaches it.
		{"rule-effect", Rule{Direction: RuleOut, Effect: RuleLimit, Limit: &VisitorLimit{PerDay: 5}}},
		{"rule-effect", Rule{Direction: RuleOut, Effect: RuleSignIn}},
		{"rule-target", Rule{Direction: RuleOut, Effect: RuleDeny, Path: "/admin"}},
		{"rule-target", Rule{Direction: RuleOut, Effect: RuleDeny, Port: "voice"}},
		{"rule-condition", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{SignedIn: true})}},
		{"rule-condition", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Mesh: true})}},
		{"rule-condition", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Countries: []string{"DE"}})}},
		{"rule-out-network", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Network: true})}},
		{"rule-condition", Rule{Effect: RuleAllow, When: who(Match{Internet: true})}},
		{"rule-condition", Rule{Effect: RuleAllow, When: who(Match{Apps: true})}},
		{"rule-condition", Rule{Effect: RuleAllow, When: who(Match{Names: name})}},
		{"rule-condition", Rule{Effect: RuleAllow, When: who(Match{Ports: []RulePort{{Port: 443}}})}},
		// What it holds for.
		{"rule-target", Rule{Effect: RuleDeny, Path: "/admin", Port: "voice", When: who(Match{Addresses: here})}},
		{"rule-path", Rule{Effect: RuleDeny, Path: "/a b", When: who(Match{Addresses: here})}},
		{"rule-path", Rule{Effect: RuleDeny, Path: "/oauth2/start", When: who(Match{Addresses: here})}},
		{"rule-port", Rule{Effect: RuleDeny, Port: "video", When: who(Match{Addresses: here})}},
		{"rule-port-effect", Rule{Effect: RuleSignIn, Port: "voice"}},
		{"rule-port-effect", Rule{Effect: RuleCheck, Port: "voice"}},
		{"rule-port-effect", Rule{Effect: RuleLimit, Port: "voice", Limit: &VisitorLimit{PerMinute: 5}}},
		{"rule-country-port", Rule{Effect: RuleAllow, Port: "voice", When: who(Match{Countries: []string{"DE"}})}},
		// Its limit.
		{"rule-limit", Rule{Effect: RuleLimit}},
		{"rule-limit", Rule{Effect: RuleLimit, Limit: &VisitorLimit{}}},
		{"rule-limit", Rule{Effect: RuleLimit, Limit: &VisitorLimit{MaxBody: &nothing}}},
		{"rule-limit", Rule{Effect: RuleDeny, Limit: &VisitorLimit{PerMinute: 5}, When: who(Match{Addresses: here})}},
		{"rule-limit-identity", Rule{Effect: RuleLimit, Limit: &VisitorLimit{PerMinute: 5}, When: who(Match{Groups: []string{"interns"}})}},
		{"rule-limit-identity", Rule{Effect: RuleCheck, When: who(Match{People: []string{"ada"}})}},
		// Nobody is kept out by who they are, by a name or by the mesh.
		{"rule-identity", Rule{Effect: RuleAllow, Except: who(Match{Groups: []string{"interns"}})}},
		{"rule-mesh", Rule{Effect: RuleAllow, Except: who(Match{Mesh: true})}},
		{"rule-mesh", Rule{Effect: RuleCheck, When: who(Match{Mesh: true})}},
		{"rule-names-deny", Rule{Direction: RuleOut, Effect: RuleAllow, Except: who(Match{Names: name})}},
		// Nobody is left, or everybody is out.
		{"rule-never", Rule{Effect: RuleAllow, When: who(Match{Addresses: here}), Except: who(Match{Addresses: here})}},
		{"rule-never", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Addresses: here}), Except: who(Match{Addresses: here})}},
		{"rule-locks-out", Rule{Effect: RuleDeny, Port: "voice"}},
		// What it names.
		{"rule-names-mix", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Names: name, Internet: true})}},
		{"rule-names-mix", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Names: name, Apps: true})}},
		{"rule-names-mix", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Names: name, Addresses: here})}},
		{"rule-names-port", Rule{Direction: RuleOut, Effect: RuleAllow, When: who(Match{Names: name, Ports: []RulePort{{Port: 443, Protocol: corev1.ProtocolUDP}}})}},
		{"rule-country-code", Rule{Effect: RuleAllow, When: who(Match{Countries: []string{"de"}})}},
		{"rule-address", Rule{Effect: RuleAllow, When: who(Match{Addresses: []string{"the office"}})}},
		{"rule-address", Rule{Effect: RuleAllow, When: who(Match{Addresses: []string{CellRanges[0].String()}})}},
	} {
		s := wiki()
		s.Access.Ports = []Port{{Name: "voice", Port: 7881, Protocol: corev1.ProtocolUDP}}
		c.r.Name = "x"
		s.Rules = []Rule{c.r}
		if err := s.CheckRules(env, false); err == nil || err.Code != c.code {
			t.Errorf("%+v: want %s, got %v", c.r, c.code, err)
		} else if err.Rule != "x" || err.Detail == "" || len(err.Next) == 0 {
			t.Errorf("%s names no rule, no reason or no way on: %+v", c.code, err)
		}
	}

	// And what depends on the app it is for.
	offices := Rule{Name: "offices", Effect: RuleAllow, When: who(Match{Places: []string{"Office Berlin"}})}
	staff := Rule{Name: "staff", Effect: RuleAllow, When: who(Match{SignedIn: true})}
	signIn := Rule{Name: "sign-in", Effect: RuleSignIn}
	refused := func(what, code string, block bool, change func(*AppSpec), rules ...Rule) {
		t.Helper()
		s := wiki()
		s.Rules = rules
		change(s)
		got := ""
		if err := s.CheckRules(env, block); err != nil {
			got = err.Code
		}
		if got != code {
			t.Errorf("%s: refused as %q, want %q", what, got, code)
		}
	}
	as := func(*AppSpec) {}
	clients := func(s *AppSpec) { s.Access.Clients = []Client{{}} }
	hosts := func(s *AppSpec) { s.Access.Hosts = []Host{{}} }
	refused("two rules of one name", "rule-name", false, as, offices, offices)
	refused("a rule for somebody's own app", "rule-personal", false, func(s *AppSpec) { s.Owner = "ada" }, offices)
	refused("a rule for a block", "rule-no-web", true, as, offices)
	refused("a rule for an app without an address", "rule-no-web", false, func(s *AppSpec) { s.Access.Subdomain = "" }, offices)
	for name, change := range map[string]func(*AppSpec){"apps on phones": clients, "names of its own": hosts} {
		refused("staff only, with "+name, "rule-clients", false, change, staff)
		refused("a sign-in, with "+name, "rule-clients", false, change, signIn)
		refused("offices only, with "+name, "", false, change, offices)
		refused("staff only behind the sign-in, with "+name, "", false, func(s *AppSpec) { change(s); s.Access.Auth.Mode = "proxy" }, staff)
	}
}

// What the routes take is what EvalIn says: the same rules, two ways.
func TestRoutesMatchEval(t *testing.T) {
	env := ruleEnv()
	s := wiki()
	s.Rules = []Rule{
		{Name: "no acme", Effect: RuleDeny, When: []Match{{Places: []string{"Partner Acme"}}}},
		{Name: "offices open", Effect: RuleAllow, When: []Match{{Places: []string{"Office Berlin", "Office Munich"}}}},
		{Name: "it from anywhere", Effect: RuleAllow, When: []Match{{Groups: []string{"it"}}}},
		{Name: "staff sign in", Effect: RuleSignIn, When: []Match{{Addresses: []string{"45.0.0.0/8"}}}},
		{Name: "slow", Effect: RuleLimit, Limit: &VisitorLimit{PerMinute: 10}, Except: []Match{{Places: []string{"Office Berlin"}}}},
		{Name: "admin", Effect: RuleAllow, Path: "/admin", When: []Match{{Places: []string{"Office Berlin"}}}},
		{Name: "hr", Effect: RuleSignIn, Path: "/hr", When: []Match{{Places: []string{"Office Berlin"}, Groups: []string{"hr"}}}},
	}
	if err := s.CheckRules(env, false); err != nil {
		t.Fatal(err)
	}
	routes, err := s.WebRoutes(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	// As the ingress picks: the longest path first, its refusal last.
	pick := func(a netip.Addr, path string) *WebRoute {
		var best *WebRoute
		for i, r := range routes {
			if len(r.Path) > len(path) || path[:len(r.Path)] != r.Path || r.Sources != nil && !within(a, r.Sources) {
				continue
			}
			if best == nil || len(r.Path) > len(best.Path) || len(r.Path) == len(best.Path) && best.Refuse {
				best = &routes[i]
			}
		}
		if best != nil && best.Refuse {
			return nil
		}
		return best
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	samples := []string{"10.42.3.4", "203.0.113.3", "45.10.20.1", "45.1.1.1", "198.51.100.17", "8.8.8.8", "2001:db8:10::9"}
	for range 500 {
		samples = append(samples, netip.AddrFrom4([4]byte{byte(rnd.IntN(256)), byte(rnd.IntN(256)), byte(rnd.IntN(256)), byte(rnd.IntN(256))}).String())
	}
	for _, a := range samples {
		addr := netip.MustParseAddr(a)
		for _, path := range []string{"/", "/admin/x", "/hr"} {
			d := s.EvalIn(env, Visitor{Addr: addr, Cell: within(addr, CellRanges)}, path, "")
			r := pick(addr, path)
			if (r != nil) != d.Allow {
				t.Fatalf("%s %s: eval %+v, route %+v", a, path, d, r)
			}
			if r != nil && (r.SignIn != d.SignIn || !slices.Equal(r.Limits, d.Limits) || !slices.Equal(r.Groups, d.Groups)) {
				t.Fatalf("%s %s: eval %+v, route %+v", a, path, d, r)
			}
		}
	}
}

// The cell's own (the mesh's devices through its router) pass where and
// denies, never the sign-in; an app kept to places without a sign-in is
// not worked in through the platform, whatever path the rule holds for;
// a place outward passes the same test as an address.
func TestRuleCellAndWhere(t *testing.T) {
	env := ruleEnv()
	s := wiki()
	s.Rules = []Rule{{Name: "hr", Effect: RuleSignIn, Path: "/hr", When: []Match{{Places: []string{"Office Berlin"}, Groups: []string{"hr"}}}}}
	if d := s.EvalIn(env, Visitor{Mesh: true}, "/hr", ""); !d.Allow || !d.SignIn || !slices.Equal(d.Groups, []string{"hr"}) {
		t.Errorf("the mesh at /hr: %+v", d)
	}
	open := &AppSpec{Access: Access{Subdomain: "site", Port: 80, Auth: Auth{Mode: "none"}}}
	if open.ByWhere() {
		t.Error("an open app counts as kept by where")
	}
	open.Rules = []Rule{{Name: "admin", Effect: RuleAllow, Path: "/admin", When: []Match{{Places: []string{"Office Berlin"}}}}}
	if !open.ByWhere() {
		t.Error("/admin kept to the office does not count")
	}
	open.Rules = []Rule{{Name: "all", Effect: RuleAllow, Path: "/"}}
	if open.ByWhere() {
		t.Error("an explicit / for everyone counts")
	}
	env.Places["Lab"] = []netip.Prefix{netip.MustParsePrefix("169.254.169.254/32")}
	out := wiki()
	out.Rules = []Rule{{Name: "lab", Direction: RuleOut, Effect: RuleAllow, When: []Match{{Places: []string{"Lab"}}}}}
	if err := out.CheckRules(env, false); err == nil || err.Code != "rule-office" {
		t.Errorf("a place on a link-local address outward: %v", err)
	}
}

// The rules' answer says that extra hosts are not covered.
func TestRuleLinesNameExtraHosts(t *testing.T) {
	s := wiki()
	s.Access.Hosts = []Host{{Name: "office", Subdomain: "office", Kind: "http"}}
	s.Rules = []Rule{{Name: "offices", Effect: RuleAllow, When: []Match{{Places: []string{"Office Berlin"}}}}}
	if !slices.ContainsFunc(s.ExplainRules(ruleEnv()), func(l RuleLine) bool { return l.Target == "hosts" && slices.Contains(l.Raw, "office") }) {
		t.Errorf("no line on the extra hosts: %+v", s.ExplainRules(ruleEnv()))
	}
}

// (c) by name: the CRM reaches its payment API and its mail provider by
// name over TLS through its relay, nothing else; adding a name widens,
// dropping one narrows (E-547).
func TestRuleNames(t *testing.T) {
	env := ruleEnv()
	crm := wiki()
	crm.Rules = []Rule{{Name: "providers", Direction: RuleOut, Effect: RuleAllow, When: []Match{
		{Names: []string{"api.stripe.com"}},
		{Names: []string{"*.mail.example"}, Ports: []RulePort{{Port: 993}, {Port: 465}}}}}}
	if err := crm.CheckRules(env, false); err != nil {
		t.Fatalf("refused: %v", err)
	}
	out := func(s *AppSpec, name string, port int32) bool {
		return s.EvalOut(env, Destination{Name: name, Port: port}).Allow
	}
	if !out(crm, "api.stripe.com", 443) || out(crm, "api.stripe.com", 80) || !out(crm, "imap.mail.example", 993) || out(crm, "mail.example", 993) || out(crm, "evil.example", 443) {
		t.Error("names")
	}
	if p := crm.OutPlan(env); !p.Replace || len(p.Allows) != 0 {
		t.Errorf("a name opens an address: %+v", p)
	}
	names := crm.OutNames()
	if len(names) != 2 || names[0].Name != "*.mail.example" || !slices.Equal(names[0].Ports, []int32{465, 993}) || !slices.Equal(RelayPorts(names), []int32{443, 465, 993}) {
		t.Errorf("relay names %+v", names)
	}
	less := wiki()
	less.Rules = []Rule{{Name: "providers", Direction: RuleOut, Effect: RuleAllow, When: []Match{{Names: []string{"api.stripe.com"}}}}}
	if !crm.RulesNarrow(less) || less.RulesNarrow(crm) {
		t.Error("dropping a name narrows, adding one widens")
	}
}

// Routes with country filters give the same answer as the evaluation, for
// every country, the unknown one included (E-547).
func TestCountryRoutesMatchEval(t *testing.T) {
	env := ruleEnv()
	s := wiki()
	s.Rules = []Rule{
		{Name: "dach", Effect: RuleAllow, When: []Match{{Countries: []string{"DE", "AT", "CH"}}, {Places: []string{"Office Berlin"}}}},
		{Name: "no cn at admin", Effect: RuleDeny, Path: "/admin", When: []Match{{Countries: []string{"CN"}}}, Except: []Match{{Places: []string{"Partner Acme"}}}},
	}
	if err := s.CheckRules(env, false); err != nil {
		t.Fatal(err)
	}
	routes, err := s.WebRoutes(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	pick := func(a netip.Addr, country, path string) (*WebRoute, bool) {
		var best *WebRoute
		for i, r := range routes {
			if len(r.Path) > len(path) || path[:len(r.Path)] != r.Path || r.Sources != nil && !within(a, r.Sources) {
				continue
			}
			if best == nil || len(r.Path) > len(best.Path) || len(r.Path) == len(best.Path) && best.Refuse {
				best = &routes[i]
			}
		}
		if best == nil || best.Refuse {
			return nil, false
		}
		passes := (best.Countries == nil || slices.Contains(best.Countries, country)) && !slices.Contains(best.NotCountries, country)
		return best, passes
	}
	for _, a := range []string{"10.42.3.4", "203.0.113.3", "45.10.20.1", "8.8.8.8", "2001:db8:10::9"} {
		addr := netip.MustParseAddr(a)
		for _, c := range []string{"DE", "CH", "CN", "US", "FR", ""} {
			for _, path := range []string{"/", "/admin/x"} {
				v := Visitor{Addr: addr, Country: c, Cell: within(addr, CellRanges)}
				d := s.EvalIn(env, v, path, "")
				r, ok := pick(addr, c, path)
				if ok != d.Allow || ok && !slices.Equal(r.Limits, d.Limits) {
					t.Fatalf("%s %q %s: eval %+v, route %+v", a, c, path, d, r)
				}
			}
		}
	}
}

// Narrowing holds over countries (E-547): keeping a country out narrows,
// letting one in widens.
func TestRulesNarrowCountries(t *testing.T) {
	open := wiki()
	deny := wiki()
	deny.Rules = []Rule{{Name: "no xx", Effect: RuleDeny, When: []Match{{Countries: []string{"XX"}}}}}
	only := wiki()
	only.Rules = []Rule{{Name: "de only", Effect: RuleAllow, When: []Match{{Countries: []string{"DE"}}}}}
	for _, c := range []struct {
		from, to *AppSpec
		want     bool
	}{{open, deny, true}, {deny, open, false}, {open, only, true}, {only, open, false}, {deny, only, true}, {only, deny, false}} {
		if got := c.from.RulesNarrow(c.to); got != c.want {
			t.Errorf("%v -> %v: narrow %v, want %v", c.from.Rules, c.to.Rules, got, c.want)
		}
	}
}

// Countries read as where addresses are registered, by name (E-547).
func TestCountryWords(t *testing.T) {
	if got := (Match{Countries: []string{"DE", "AT"}}).whoWords(); !strings.Contains(got, "addresses registered in Germany or Austria") {
		t.Errorf("words %q", got)
	}
}

// An app behind the cell's login: an allow rule for one place drops the
// login there, so it is no narrowing; a sign-in rule for the place is.
func TestRulesNarrowKeepsLogin(t *testing.T) {
	signedIn := &AppSpec{Access: Access{Subdomain: "who", Port: 80, Reach: AppReachSignedIn}}
	allow, signIn := *signedIn, *signedIn
	allow.Rules = []Rule{{Name: "office", Effect: RuleAllow, When: []Match{{Places: []string{"Office Berlin"}}}}}
	signIn.Rules = []Rule{{Name: "office", Effect: RuleSignIn, When: []Match{{Places: []string{"Office Berlin"}}}}}
	if signedIn.RulesNarrow(&allow) {
		t.Error("allow from the office counts as narrowing, but lets the office in without login")
	}
	if !signedIn.RulesNarrow(&signIn) {
		t.Error("sign-in from the office does not count as narrowing")
	}
}

// The mesh's devices skip where the rules ask on the web: an allow for
// them drops the sign-in and the group, so it is no narrowing.
func TestRulesNarrowSeesTheMeshOnTheWeb(t *testing.T) {
	hr := &AppSpec{Access: Access{Subdomain: "hr", Port: 80, Reach: AppReachSignedIn},
		Rules: []Rule{{Name: "hr", Effect: RuleSignIn, When: []Match{{Groups: []string{"hr"}}}}}}
	mesh := *hr
	mesh.Rules = append(slices.Clone(hr.Rules), Rule{Name: "mesh", Effect: RuleAllow, When: []Match{{Mesh: true}}})
	if hr.RulesNarrow(&mesh) {
		t.Error("an allow for the mesh counts as narrowing, but lets every mesh device in without sign-in")
	}
	if !mesh.RulesNarrow(hr) {
		t.Error("dropping the mesh's allow does not count as narrowing")
	}
}

// Rules of a company with four sites and four departments: every single
// change that lets more in is seen, and the answer comes at once.
func TestRulesNarrowManyCases(t *testing.T) {
	many := func(change func(r *Rule)) *AppSpec {
		s := &AppSpec{Access: Access{Subdomain: "crm", Port: 80, Auth: Auth{Mode: "proxy"}}}
		for i, site := range []string{"Berlin", "Hamburg", "Munich", "Vienna"} {
			s.Rules = append(s.Rules, Rule{Name: site, Effect: RuleAllow, Path: "/" + site, When: []Match{
				{Places: []string{site}, Groups: []string{"team " + site}, Addresses: []string{"203.0." + string(rune('1'+i)) + ".0/25"}},
				{People: []string{"anna " + site, "ben " + site, "cleo " + site}},
			}})
			if change != nil {
				change(&s.Rules[i])
			}
		}
		return s
	}
	start := time.Now()
	for _, site := range []string{"Berlin", "Vienna"} {
		only := func(change func(r *Rule)) *AppSpec {
			return many(func(r *Rule) {
				if r.Name == site {
					change(r)
				}
			})
		}
		for name, c := range map[string]struct {
			to   *AppSpec
			want bool
		}{
			"another name":    {only(func(r *Rule) { r.Name = "x" }), true},
			"a person less":   {only(func(r *Rule) { r.When[1].People = r.When[1].People[1:] }), true},
			"fewer addresses": {only(func(r *Rule) { r.When[0].Addresses[0] = strings.Replace(r.When[0].Addresses[0], "/25", "/26", 1) }), true},
			"an exception":    {only(func(r *Rule) { r.Except = []Match{{Places: []string{"Hamburg"}}} }), true},
			"a person more":   {only(func(r *Rule) { r.When[1].People = append(r.When[1].People, "dora") }), false},
			"a group more":    {only(func(r *Rule) { r.When[0].Groups = append(r.When[0].Groups, "team Hamburg") }), false},
			"a place more":    {only(func(r *Rule) { r.When[0].Places = append(r.When[0].Places, "Hamburg") }), false},
			"more addresses":  {only(func(r *Rule) { r.When[0].Addresses[0] = strings.Replace(r.When[0].Addresses[0], "/25", "/24", 1) }), false},
			"no sign-in":      {only(func(r *Rule) { r.When = r.When[:1]; r.When[0].Groups = nil }), false},
			"a path open":     {only(func(r *Rule) { r.Path += "/below" }), false},
		} {
			if got := many(nil).RulesNarrow(c.to); got != c.want {
				t.Errorf("%s in %s: narrow %v, want %v", name, site, got, c.want)
			}
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("twenty comparisons took %s", took)
	}
}
