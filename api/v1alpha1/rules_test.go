package v1alpha1

import (
	"math/rand/v2"
	"net/netip"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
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
	// (e) block one country's addresses except the partner there: the
	// country is refused for now; the same with a place holds.
	e := wiki()
	e.Rules = []Rule{{Name: "no X", Effect: RuleDeny, When: []Match{{Countries: []string{"XX"}}}, Except: []Match{{Places: []string{"Partner Acme"}}}}}
	if err := e.CheckRules(env, false); err == nil || err.Code != "rule-country" {
		t.Errorf("(e) %v", err)
	}
	e.Rules[0].When = []Match{{Addresses: []string{"45.10.0.0/16"}}}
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
		"names":             {[]Rule{{Name: "x", Direction: RuleOut, Effect: RuleAllow, When: []Match{{Names: []string{"api.stripe.com"}}}}}, "rule-names"},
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
