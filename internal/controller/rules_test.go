package controller

import (
	"context"
	"encoding/json"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Reach rules become routes by the visitor's own address in front of the
// app's own, a port's network rule from the places it names, and an egress
// rule that holds only what the rules let out (E-545, E-546).
func TestReachRules(t *testing.T) {
	p := netip.MustParsePrefix
	env := &cellv1.RuleEnv{Places: map[string][]netip.Prefix{
		"Office Berlin": {p("203.0.113.0/28")},
		"Partner Acme":  {p("45.10.20.0/24")},
		"Mail provider": {p("185.70.40.0/24")},
	}}
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "wiki", Port: 80, Auth: cellv1.Auth{Mode: "oidc"},
		Ports: []cellv1.Port{{Name: "api", Port: 8443, Protocol: corev1.ProtocolTCP}}}}}
	app.Name = "wiki"
	app.Spec.Rules = []cellv1.Rule{
		{Name: "offices", Effect: cellv1.RuleAllow, When: []cellv1.Match{{Places: []string{"Office Berlin"}}}},
		{Name: "public", Effect: cellv1.RuleAllow, Path: "/public"},
		{Name: "hr", Effect: cellv1.RuleSignIn, Path: "/hr", When: []cellv1.Match{{Groups: []string{"HR"}}}},
		{Name: "partner api", Effect: cellv1.RuleAllow, Port: "api", When: []cellv1.Match{{Places: []string{"Partner Acme"}}}},
		{Name: "mail only", Direction: cellv1.RuleOut, Effect: cellv1.RuleAllow, When: []cellv1.Match{{Places: []string{"Mail provider"}, Ports: []cellv1.RulePort{{Port: 465}}}}},
	}
	if why := app.Spec.CheckRules(env, false); why != nil {
		t.Fatalf("refused: %+v", why)
	}

	routes, err := app.Spec.WebRoutes(env, nil)
	if err != nil || routes == nil {
		t.Fatalf("routes %v %v", routes, err)
	}
	r := &AppReconciler{}
	objs, err := r.ruleObjects(context.Background(), app, routes, []string{"wiki.cell.example"}, "wiki", cell.UnderAttack{}, false, proxied(app))
	if err != nil {
		t.Fatal(err)
	}
	var route *unstructured.Unstructured
	names := map[string]bool{}
	for _, o := range objs {
		names[o.GetName()] = true
		if u, ok := o.(*unstructured.Unstructured); ok && u.GetKind() == "IngressRoute" {
			route = u
		}
	}
	if route == nil || route.GetName() != rulesRoute {
		t.Fatalf("no IngressRoute: %v", names)
	}
	for _, want := range []string{refuseMiddle} {
		if !names[want] {
			t.Errorf("no middleware %s: %v", want, names)
		}
	}
	list, _, _ := unstructured.NestedSlice(route.Object, "spec", "routes")
	type seen struct {
		match    string
		priority int64
		mws      string
	}
	var got []seen
	for _, x := range list {
		m := x.(map[string]any)
		var mws []string
		if l, ok := m["middlewares"].([]any); ok {
			for _, mw := range l {
				mws = append(mws, mw.(map[string]any)["name"].(string))
			}
		}
		got = append(got, seen{m["match"].(string), m["priority"].(int64), strings.Join(mws, ",")})
	}
	// The ingress takes one range per ClientIP, and refuses the route
	// otherwise (seen live with Traefik 3.7).
	one := regexp.MustCompile("ClientIP\\(`[^`]+`\\)")
	for _, g := range got {
		if n := strings.Count(g.match, "ClientIP("); n != len(one.FindAllString(g.match, -1)) {
			t.Errorf("a ClientIP with more than one range: %s", g.match)
		}
	}
	find := func(path string, refuse bool) *seen {
		for i, s := range got {
			if strings.Contains(s.match, pathMatch(path, path == "/public")) && (s.mws == refuseMiddle) == refuse {
				return &got[i]
			}
		}
		return nil
	}
	// The office reaches /, by its own address; the rest of / is refused
	// below it.
	office, refused := find("/", false), find("/", true)
	if office == nil || !strings.Contains(office.match, "ClientIP(") || !strings.Contains(office.match, "`203.0.113.0/28`") || refused == nil || refused.priority >= office.priority {
		t.Errorf("/ routes %+v", got)
	}
	// /public is open to anyone, no address on its match.
	if pub := find("/public", false); pub == nil || strings.Contains(pub.match, "ClientIP(") || pub.priority <= office.priority {
		t.Errorf("/public %+v", got)
	}
	// /hr asks the sign-in, then lets HR alone past it.
	if hr := find("/hr", false); hr == nil || !strings.Contains(hr.mws, authMiddle) || !strings.Contains(hr.mws, "gate-") {
		t.Errorf("/hr %+v", got)
	}
	var gate *unstructured.Unstructured
	for _, o := range objs {
		if strings.HasPrefix(o.GetName(), "gate-") {
			gate = o.(*unstructured.Unstructured)
		}
	}
	if addr, _, _ := unstructured.NestedString(gate.Object, "spec", "forwardAuth", "address"); !strings.Contains(addr, "/oauth2/auth?allowed_groups=HR") {
		t.Errorf("gate %s", addr)
	}
	if !slices.ContainsFunc(got, func(s seen) bool { return strings.Contains(s.match, "PathPrefix(`/oauth2`)") }) {
		t.Errorf("no route for the sign-in's own paths: %+v", got)
	}

	// The port keeps the visitor's own address and lets in the partner.
	port := portObjects(app, app.Spec.Access.Ports[0], []string{"10.0.0.5"}, map[string]string{"app": "wiki"}, env)
	svc, np := port[0].(*corev1.Service), port[1].(*networkingv1.NetworkPolicy)
	if svc.Spec.ExternalTrafficPolicy != corev1.ServiceExternalTrafficPolicyLocal || svc.Annotations[meshAnnotation] != "false" {
		t.Errorf("port service %+v %v", svc.Spec, svc.Annotations)
	}
	if f := np.Spec.Ingress[0].From; len(f) != 1 || f[0].IPBlock.CIDR != "45.10.20.0/24" {
		t.Errorf("port from %+v", f)
	}
	if aff := placement(app); aff == nil || !strings.Contains(aff.String(), serverLabel) {
		t.Errorf("a port by address runs on the server: %v", aff)
	}

	// Out: only the mail provider on 465, and no other app.
	var egress *networkingv1.NetworkPolicy
	for _, o := range network(app, cellv1.Network{}, env) {
		if o.GetName() == appEgress {
			egress = o.(*networkingv1.NetworkPolicy)
		}
	}
	var outs []string
	for _, e := range egress.Spec.Egress {
		for _, to := range e.To {
			if to.IPBlock != nil {
				outs = append(outs, to.IPBlock.CIDR)
			}
			if to.PodSelector != nil && to.PodSelector.MatchLabels["app.kubernetes.io/name"] == "traefik" {
				t.Error("still reaches the other apps through the ingress")
			}
		}
	}
	if strings.Join(outs, " ") != "185.70.40.0/24" {
		t.Errorf("egress to %v", outs)
	}
}

// The relay answers the names with itself and passes TLS on only to them;
// it reaches the internet on their ports, and the app's pods ask it for
// names (E-547).
func TestRelay(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "crm", Port: 80}}}
	app.Name = "crm"
	app.Spec.Rules = []cellv1.Rule{{Name: "providers", Direction: cellv1.RuleOut, Effect: cellv1.RuleAllow, When: []cellv1.Match{
		{Names: []string{"api.stripe.com"}}, {Names: []string{"*.mail.example"}, Ports: []cellv1.RulePort{{Port: 993}}}}}}
	names := app.Spec.OutNames()
	objs := relayObjects(app, names, "10.43.9.9", "10.43.0.10", cellv1.Network{})
	conf := objs[0].(*corev1.ConfigMap).Data
	if c := conf["Corefile"]; !strings.Contains(c, `match "^(.+\.mail\.example|api\.stripe\.com)\.$"`) || !strings.Contains(c, "IN A 10.43.9.9") || !strings.Contains(c, "forward . 10.43.0.10") {
		t.Errorf("Corefile:\n%s", c)
	}
	if n := conf["nginx.conf"]; !strings.Contains(n, "listen 20000;") || !strings.Contains(n, "api.stripe.com $ssl_preread_server_name:443;") ||
		!strings.Contains(n, "*.mail.example $ssl_preread_server_name:993;") || strings.Contains(n, "*.mail.example $ssl_preread_server_name:443;") {
		t.Errorf("nginx.conf:\n%s", n)
	}
	// CoreDNS starts only with the capability its binary carries (seen live).
	if c := objs[1].(*appsv1.Deployment).Spec.Template.Spec.Containers[0]; c.Name != "dns" || !slices.Contains(c.SecurityContext.Capabilities.Add, "NET_BIND_SERVICE") {
		t.Errorf("relay dns container %+v", c.SecurityContext)
	}
	np := objs[2].(*networkingv1.NetworkPolicy)
	if e := np.Spec.Egress[1]; len(e.Ports) != 2 || e.To[0].IPBlock.CIDR != "0.0.0.0/0" || !slices.Contains(e.To[0].IPBlock.Except, "10.0.0.0/8") {
		t.Errorf("relay egress %+v", e)
	}
	svc := relayService(app, cellv1.RelayPorts(names))
	if p := svc.Spec.Ports; len(p) != 4 || p[2].Port != 443 || p[2].TargetPort.IntValue() != 20000 || p[3].Port != 993 {
		t.Errorf("relay ports %+v", p)
	}
	dns := &corev1.PodDNSConfig{Nameservers: []string{"10.43.9.9"}}
	work := imageWorkload(app, cellv1.ImageSource{Repository: "crm"}, "", nil, nil)
	withRelayDNS(work, dns)
	for _, o := range work {
		if d, ok := o.(*appsv1.Deployment); ok && (d.Spec.Template.Spec.DNSPolicy != corev1.DNSNone || d.Spec.Template.Spec.DNSConfig != dns) {
			t.Errorf("the app's pods ask %v %v", d.Spec.Template.Spec.DNSPolicy, d.Spec.Template.Spec.DNSConfig)
		}
	}
	chart, err := helmWorkload(app, cellv1.HelmSource{Repo: "https://charts.example", Chart: "x", Version: "1"}, nil, dns)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(chart); !strings.Contains(string(b), `\"dnsPolicy\":\"None\"`) {
		t.Error("a chart's pods do not ask the relay")
	}
}

// A rule by country puts the API's country check first on the routes it
// filters (E-547); the partner's own route has none.
func TestCountryGate(t *testing.T) {
	env := &cellv1.RuleEnv{Places: map[string][]netip.Prefix{"Partner Acme": {netip.MustParsePrefix("45.10.20.0/24")}}}
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "wiki", Port: 80}}}
	app.Name = "wiki"
	app.Spec.Rules = []cellv1.Rule{{Name: "no xx", Effect: cellv1.RuleDeny, When: []cellv1.Match{{Countries: []string{"XX"}}}, Except: []cellv1.Match{{Places: []string{"Partner Acme"}}}}}
	routes, err := app.Spec.WebRoutes(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	objs, err := (&AppReconciler{}).ruleObjects(context.Background(), app, routes, []string{"wiki.cell.example"}, "wiki", cell.UnderAttack{}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	var gate string
	var list []any
	for _, o := range objs {
		u := o.(*unstructured.Unstructured)
		if strings.HasPrefix(u.GetName(), "geo-") {
			addr, _, _ := unstructured.NestedString(u.Object, "spec", "forwardAuth", "address")
			if addr != "http://cell-api.cell-system.svc.cluster.local/v0/geo/pass?deny=XX" {
				t.Errorf("gate address %q", addr)
			}
			gate = u.GetName()
		}
		if u.GetKind() == "IngressRoute" {
			list, _, _ = unstructured.NestedSlice(u.Object, "spec", "routes")
		}
	}
	// Every route has a match of its own: the ingress names routes by it,
	// and of two with one match keeps only one (seen live).
	matches := map[string]bool{}
	for _, x := range list {
		m := x.(map[string]any)["match"].(string)
		if matches[m] {
			t.Errorf("two routes with one match: %s", m)
		}
		matches[m] = true
	}
	gated, partner := 0, 0
	for _, x := range list {
		m := x.(map[string]any)
		mws, _ := m["middlewares"].([]any)
		switch {
		case len(mws) > 0 && mws[0].(map[string]any)["name"] == gate:
			gated++
		case strings.Contains(m["match"].(string), "`45.10.20.0/24`") && len(mws) == 0:
			partner++
		}
	}
	if gate == "" || gated == 0 || partner != 1 {
		t.Errorf("gate %q, gated %d, partner %d: %v", gate, gated, partner, list)
	}
}

// A copy reaches nothing outside the cell, so it gets no relay (E-547).
func TestRelayedCopy(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Rules: []cellv1.Rule{{Name: "stripe", Direction: cellv1.RuleOut, Effect: cellv1.RuleAllow, When: []cellv1.Match{{Names: []string{"api.stripe.com"}}}}}}}
	if !relayed(app) {
		t.Fatal("an app with a name rule gets a relay")
	}
	app.Spec.CopyOf = &cellv1.CopyOf{App: "crm", Backup: "crm-1"}
	if relayed(app) {
		t.Error("a copy gets a relay")
	}
}

// A deny by country alone gives its filtered route the match of the
// path's refusal; the refusal goes, or the ingress would keep it in the
// filtered route's place and refuse everyone (seen live).
func TestCountryRouteKept(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "wiki", Port: 80}}}
	app.Name = "wiki"
	app.Spec.Rules = []cellv1.Rule{{Name: "no de", Effect: cellv1.RuleDeny, When: []cellv1.Match{{Countries: []string{"DE"}}}}}
	routes, err := app.Spec.WebRoutes(&cellv1.RuleEnv{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	objs, err := (&AppReconciler{}).ruleObjects(context.Background(), app, routes, []string{"wiki.cell.example"}, "wiki", cell.UnderAttack{}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	var list []any
	for _, o := range objs {
		if u := o.(*unstructured.Unstructured); u.GetKind() == "IngressRoute" {
			list, _, _ = unstructured.NestedSlice(u.Object, "spec", "routes")
		}
	}
	matches, geo := map[string]bool{}, 0
	for _, x := range list {
		m := x.(map[string]any)
		if matches[m["match"].(string)] {
			t.Errorf("two routes with one match: %v", m["match"])
		}
		matches[m["match"].(string)] = true
		if mws, _ := m["middlewares"].([]any); len(mws) > 0 && strings.HasPrefix(mws[0].(map[string]any)["name"].(string), "geo-") {
			geo++
		}
	}
	if geo != 1 {
		t.Errorf("filtered routes %d, want 1: %v", geo, list)
	}
}
