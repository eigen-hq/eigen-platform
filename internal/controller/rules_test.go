package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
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

// Reach rules become a port's network rule from the places it names, and an
// egress rule that holds only what the rules let out (E-545, E-546).
func TestReachRules(t *testing.T) {
	p := netip.MustParsePrefix
	env := &cellv1.RuleEnv{Places: map[string][]netip.Prefix{
		"Partner Acme":  {p("45.10.20.0/24")},
		"Mail provider": {p("185.70.40.0/24")},
	}}
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Subdomain: "wiki", Port: 80, Auth: cellv1.Auth{Mode: "oidc"},
		Ports: []cellv1.Port{{Name: "api", Port: 8443, Protocol: corev1.ProtocolTCP}}}}}
	app.Name = "wiki"
	app.Spec.Rules = []cellv1.Rule{
		{Name: "partner api", Effect: cellv1.RuleAllow, Port: "api", When: []cellv1.Match{{Places: []string{"Partner Acme"}}}},
		{Name: "mail only", Direction: cellv1.RuleOut, Effect: cellv1.RuleAllow, When: []cellv1.Match{{Places: []string{"Mail provider"}, Ports: []cellv1.RulePort{{Port: 465}}}}},
	}
	if why := app.Spec.CheckRules(env, false); why != nil {
		t.Fatalf("refused: %+v", why)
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
				for _, p := range e.Ports {
					outs = append(outs, p.Port.String())
				}
			}
			if to.PodSelector != nil && to.PodSelector.MatchLabels["app.kubernetes.io/name"] == "traefik" {
				t.Error("still reaches the other apps through the ingress")
			}
		}
	}
	if strings.Join(outs, " ") != "185.70.40.0/24 465" {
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

// What the ingress gets of an app's rules, a line per middleware and route
// (E-545, E-547): who comes in by their address, their country, the sign-in,
// their group or name, how often, and through which check. A closed path is
// closed in every way to write it (E-1074), and whoever is let in stands
// above the refusal of everyone else.
func TestRuleRoutes(t *testing.T) {
	p := netip.MustParsePrefix
	env := &cellv1.RuleEnv{Places: map[string][]netip.Prefix{"Office": {p("203.0.113.0/28"), p("198.51.100.0/24")}, "Partner": {p("45.10.20.0/24")}}}
	in := func(m cellv1.Match) []cellv1.Match { return []cellv1.Match{m} }
	office := cellv1.Rule{Name: "office", Effect: cellv1.RuleSignIn, When: in(cellv1.Match{Places: []string{"Office"}})}
	help := cellv1.Rule{Name: "help", Effect: cellv1.RuleAllow, Path: "/help.html"}
	for name, c := range map[string]struct {
		spec   cellv1.AppSpec
		mode   string
		attack []string
		want   string
	}{
		"every kind": {mode: "proxy", attack: []string{"/hr.old"}, spec: cellv1.AppSpec{
			Access: cellv1.Access{Limits: []cellv1.RouteLimit{{Path: "/shop/de", PerMinute: 20}, {Path: "/", PerMinute: 60}, {Path: "/hr.old", PerMinute: 30}}},
			Rules: []cellv1.Rule{office, help,
				{Name: "abroad", Effect: cellv1.RuleDeny, Path: "/shop/de", When: in(cellv1.Match{Countries: []string{"XX", "YY"}})},
				{Name: "at home", Effect: cellv1.RuleAllow, Path: "/news", When: in(cellv1.Match{Countries: []string{"DE"}})},
				{Name: "hr", Effect: cellv1.RuleSignIn, Path: "/hr.old", When: in(cellv1.Match{Groups: []string{"HR"}, People: []string{"mara@example.com"}})},
				{Name: "boss", Effect: cellv1.RuleSignIn, Path: "/pay", When: in(cellv1.Match{People: []string{"mara@example.com"}})}}},
			want: `
				refused {"ipAllowList":{"sourceRange":["127.0.0.1/32"]}}
				geo-50d436e4 {"forwardAuth":{"address":"http://cell-api.cell-system.svc.cluster.local/v0/geo/pass?deny=XX%2CYY","trustForwardHeader":false}}
				gate-14ad2fff {"forwardAuth":{"address":"http://login-proxy.app-wiki.svc.cluster.local:4180/oauth2/auth?allowed_emails=mara%40example.com&allowed_groups=HR","authResponseHeaders":["X-Auth-Request-Preferred-Username","X-Auth-Request-User","X-Auth-Request-Email","X-Auth-Request-Groups"]}}
				geo-319dd37a {"forwardAuth":{"address":"http://cell-api.cell-system.svc.cluster.local/v0/geo/pass?allow=DE","trustForwardHeader":false}}
				gate-4b0b687b {"forwardAuth":{"address":"http://login-proxy.app-wiki.svc.cluster.local:4180/oauth2/auth?allowed_emails=mara%40example.com","authResponseHeaders":["X-Auth-Request-Preferred-Username","X-Auth-Request-User","X-Auth-Request-Email","X-Auth-Request-Groups"]}}
				no-login-headers
				42 PathPrefix('/help.html') by no-login-headers, limit-2a0c975e-minute to wiki:80
				40 PathPrefix('/help.html') from elsewhere by refused to wiki:80
				34 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+shop(?:;[^/\\]*?)?(?:/|\\|%2f|%5c)+de') from 198.51.100.0/24 203.0.113.0/28 by geo-50d436e4, no-login-headers, login, limit-cd8e3ae4-minute to wiki:80
				34 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+shop(?:;[^/\\]*?)?(?:/|\\|%2f|%5c)+de') from 10.42.0.0/15 fd42::/56 fd43::/112 fd44::/96 by no-login-headers, login, limit-cd8e3ae4-minute to wiki:80
				32 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+shop(?:;[^/\\]*?)?(?:/|\\|%2f|%5c)+de') from elsewhere by refused to wiki:80
				30 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+hr\.old') by no-login-headers, login, gate-14ad2fff, limit-308302e7-minute to anubis:8923
				28 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+hr\.old') from elsewhere by refused to wiki:80
				22 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+news') from elsewhere by geo-319dd37a, no-login-headers, limit-2a0c975e-minute to wiki:80
				22 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+news') from 10.42.0.0/15 fd42::/56 fd43::/112 fd44::/96 by no-login-headers, limit-2a0c975e-minute to wiki:80
				18 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+pay') by no-login-headers, login, gate-4b0b687b, limit-2a0c975e-minute to wiki:80
				16 PathRegexp('(?i)^(?:/|\\|%2f|%5c)+pay') from elsewhere by refused to wiki:80
				6 PathPrefix('/') from 10.42.0.0/15 198.51.100.0/24 203.0.113.0/28 fd42::/56 fd43::/112 fd44::/96 by no-login-headers, login, limit-2a0c975e-minute to wiki:80
				4 PathPrefix('/') from elsewhere by refused to wiki:80
				808 PathPrefix('/oauth2') to login-proxy:4180
				1000000 PathRegexp('(?i)(?:^|/|\\|%2f|%5c)\.\.?(?:;|%3b|/|\\|%2f|%5c|$)') by refused to wiki:80
			`},
		// Only who may sign in reaches the sign-in's own paths.
		"the office alone": {mode: "oidc", spec: cellv1.AppSpec{Rules: []cellv1.Rule{office}}, want: `
				refused {"ipAllowList":{"sourceRange":["127.0.0.1/32"]}}
				6 PathPrefix('/') from 10.42.0.0/15 198.51.100.0/24 203.0.113.0/28 fd42::/56 fd43::/112 fd44::/96 by login to wiki:80
				4 PathPrefix('/') from elsewhere by refused to wiki:80
				808 PathPrefix('/oauth2') from 10.42.0.0/15 198.51.100.0/24 203.0.113.0/28 fd42::/56 fd43::/112 fd44::/96 to login-proxy:4180
			`},
		// Until its first admin is set up only admins get in, whatever is open later (E-420).
		"being set up": {mode: "proxy", spec: cellv1.AppSpec{FirstSignIn: &cellv1.FirstSignIn{Pending: true}, Rules: []cellv1.Rule{office, help}}, want: `
				refused {"ipAllowList":{"sourceRange":["127.0.0.1/32"]}}
				no-login-headers
				42 PathPrefix('/help.html') by no-login-headers, login to wiki:80
				40 PathPrefix('/help.html') from elsewhere by refused to wiki:80
				6 PathPrefix('/') from 10.42.0.0/15 198.51.100.0/24 203.0.113.0/28 fd42::/56 fd43::/112 fd44::/96 by no-login-headers, login to wiki:80
				4 PathPrefix('/') from elsewhere by refused to wiki:80
				808 PathPrefix('/oauth2') to login-proxy:4180
				1000000 PathRegexp('(?i)(?:^|/|\\|%2f|%5c)\.\.?(?:;|%3b|/|\\|%2f|%5c|$)') by refused to wiki:80
			`},
		// The country is asked first where it is filtered; the partner's own way in asks for none.
		"a country kept out but for a partner": {spec: cellv1.AppSpec{Rules: []cellv1.Rule{{Name: "no xx", Effect: cellv1.RuleDeny,
			When: in(cellv1.Match{Countries: []string{"XX"}}), Except: in(cellv1.Match{Places: []string{"Partner"}})}}}, want: `
				refused {"ipAllowList":{"sourceRange":["127.0.0.1/32"]}}
				geo-073537ee {"forwardAuth":{"address":"http://cell-api.cell-system.svc.cluster.local/v0/geo/pass?deny=XX","trustForwardHeader":false}}
				6 PathPrefix('/') from elsewhere by geo-073537ee to wiki:80
				6 PathPrefix('/') from 10.42.0.0/15 45.10.20.0/24 fd42::/56 fd43::/112 fd44::/96 to wiki:80
				4 PathPrefix('/') from elsewhere by refused to wiki:80
			`},
		// The filtered way in has the match of the refusal, which goes: the ingress would keep it
		// in the other's place and refuse everyone (seen live).
		"a country kept out": {spec: cellv1.AppSpec{Rules: []cellv1.Rule{{Name: "no de", Effect: cellv1.RuleDeny, When: in(cellv1.Match{Countries: []string{"DE"}})}}}, want: `
				refused {"ipAllowList":{"sourceRange":["127.0.0.1/32"]}}
				geo-24175081 {"forwardAuth":{"address":"http://cell-api.cell-system.svc.cluster.local/v0/geo/pass?deny=DE","trustForwardHeader":false}}
				6 PathPrefix('/') from elsewhere by geo-24175081 to wiki:80
				6 PathPrefix('/') from 10.42.0.0/15 fd42::/56 fd43::/112 fd44::/96 to wiki:80
			`},
	} {
		t.Run(name, func(t *testing.T) {
			app := &cellv1.App{Spec: c.spec}
			app.Name = "wiki"
			app.Spec.Access.Subdomain, app.Spec.Access.Port, app.Spec.Access.Auth.Mode = "wiki", 80, c.mode
			if got := routesOf(t, app, env, c.attack); got != strings.TrimSpace(strings.ReplaceAll(c.want, "\t", "")) {
				t.Errorf("got\n%s\nwant%s", got, c.want)
			}
		})
	}
}

// routesOf writes down what the ingress gets of app's rules, while it is
// attacked on paths: a middleware with what it does, a route with its
// priority, path, the addresses it is for, its middlewares and its service.
func routesOf(t *testing.T, app *cellv1.App, env *cellv1.RuleEnv, attacked []string) string {
	t.Helper()
	if why := app.Spec.CheckRules(env, false); why != nil {
		t.Fatalf("refused: %+v", why)
	}
	routes, err := app.Spec.WebRoutes(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy := proxied(app)
	objs, err := (&AppReconciler{}).ruleObjects(context.Background(), app, routes, []string{"wiki.cell.example", "wiki.example.com"}, "wiki", cell.UnderAttack{Paths: attacked}, attacked != nil, proxy)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	matches := map[string]bool{}
	for _, o := range objs {
		u := o.(*unstructured.Unstructured)
		if u.GetLabels()[edgeLabel] != "true" {
			t.Errorf("%s: nobody clears it away: %v", u.GetName(), u.GetLabels())
		}
		if u.GetKind() == "Middleware" {
			does := u.GetName()
			if u.GetName() != stripMiddle {
				spec, _ := json.Marshal(u.Object["spec"])
				does += " " + strings.ReplaceAll(string(spec), `\u0026`, "&")
			}
			out = append(out, does)
			continue
		}
		list, _, _ := unstructured.NestedSlice(u.Object, "spec", "routes")
		for _, x := range list {
			m := x.(map[string]any)
			match := m["match"].(string)
			// The ingress names a route by its match and keeps one of two that share it (seen live).
			if matches[match] {
				t.Errorf("two routes with one match: %s", match)
			}
			matches[match] = true
			parts := strings.Split(match, " && ")
			if parts[0] != "(Host(`wiki.cell.example`) || Host(`wiki.example.com`))" {
				t.Errorf("for other hosts: %s", match)
			}
			line := fmt.Sprintf("%d %s", m["priority"].(int64)-rulesPriority, strings.ReplaceAll(parts[1], "`", "'"))
			for _, part := range parts[2:] {
				ips := strings.Split(strings.Trim(part, "()")+")", " || ")
				switch {
				case part == "!PathPrefix(`/oauth2`)":
					if !proxy {
						t.Errorf("leaves out a sign-in that is not there: %s", match)
					}
					continue
				case strings.Contains(part, "`0.0.0.0/"):
					ips = []string{"elsewhere"}
				default:
					// The ingress takes one range per ClientIP, and refuses the route otherwise (seen live with Traefik 3.7).
					for i, ip := range ips {
						if ips[i] = strings.TrimSuffix(strings.TrimPrefix(ip, "ClientIP(`"), "`)"); ips[i] != netip.MustParsePrefix(ips[i]).String() {
							t.Errorf("not one range: %s", ip)
						}
					}
				}
				line += " from " + strings.Join(ips, " ")
			}
			mws, _ := m["middlewares"].([]any)
			for i, w := range mws {
				line += map[bool]string{true: " by "}[i == 0] + map[bool]string{true: ", "}[i > 0] + w.(map[string]any)["name"].(string)
			}
			to := m["services"].([]any)[0].(map[string]any)
			out = append(out, fmt.Sprintf("%s to %s:%d", line, to["name"], to["port"]))
		}
	}
	return strings.Join(out, "\n")
}
