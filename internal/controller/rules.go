package controller

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Reach rules on the app's routes, ports and network rules (E-545). The
// rules' routes stand in front of the app's own: one IngressRoute takes each
// visitor by the connection's own address (ClientIP, which no header fakes)
// at the most specific path to the app through what the rules ask (sign-in,
// groups, limits, the check), and refuses the rest of each path. What falls
// past them is the cell's own (its health checks and the mesh's router),
// the sign-in's own paths, and the app's extra hosts, which the rules do
// not cover.

const (
	// rulesRoute is the app's IngressRoute of its rules.
	rulesRoute = "cell-rules"
	// refuseMiddle refuses everyone it sees.
	refuseMiddle = "refused"
	// rulesPriority puts the rules' routes before the app's own, which the
	// ingress ranks by the length of their rule.
	rulesPriority = 1_000_000
	// meshAnnotation "false" on a port's Service keeps the port out of the
	// mesh's policy: its rules keep the mesh's devices out.
	meshAnnotation = "cell.internal/mesh"
)

// readPlaces reads the cell's places.
func readPlaces(ctx context.Context, c client.Reader) ([]cell.Place, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, system(cell.PlacesConfig), &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	return cell.ReadPlaces(cm.Data)
}

// teamsOf are groups with their teams: the login's groups claim names a
// person's own groups, not the departments above them.
func (r *AppReconciler) teamsOf(ctx context.Context, app string, groups []string) ([]string, error) {
	if r.Teams == nil || len(groups) == 0 {
		return groups, nil
	}
	out, err := r.withTeams(ctx, groups)
	if err != nil {
		return nil, err
	}
	// A department's teams change in the identity.
	r.calm.tell(app, "teams of "+strings.Join(groups, ","), strings.Join(out, ","), func(ctx context.Context) (string, error) {
		now, err := r.withTeams(ctx, groups)
		return strings.Join(now, ","), err
	})
	return out, nil
}

// withTeams asks the identity for the teams of groups.
func (r *AppReconciler) withTeams(ctx context.Context, groups []string) ([]string, error) {
	parents, err := r.teams.or(r.Teams.GroupParents(ctx))
	if err != nil {
		return nil, err
	}
	out := slices.Clone(groups)
	for g, p := range parents {
		if p != "" && slices.Contains(groups, p) {
			out = append(out, g)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// ruleObjects are the app's routes under its rules and their middlewares.
// hosts are the app's own names (subdomain, live domain), svc its service;
// proxy says the login proxy runs, guarded that only admins may pass it.
func (r *AppReconciler) ruleObjects(ctx context.Context, app *cellv1.App, routes []cellv1.WebRoute, hosts []string, svc string, attack cell.UnderAttack, attacked, proxy bool) ([]client.Object, error) {
	ns := Namespace(app.Name)
	var objs []client.Object
	mw := func(name string, spec map[string]any) {
		u := middleware(app, name, spec)
		u.SetLabels(edgeMeta(app, name).Labels)
		objs = append(objs, u)
	}
	ref := func(name string) any { return map[string]any{"name": name, "namespace": ns} }
	mw(refuseMiddle, map[string]any{"ipAllowList": map[string]any{"sourceRange": []any{"127.0.0.1/32"}}})
	var hostRule []string
	for _, h := range hosts {
		hostRule = append(hostRule, "Host(`"+h+"`)")
	}
	on := strings.Join(hostRule, " || ")
	if len(hostRule) > 1 {
		on = "(" + on + ")"
	}
	// The paths anyone may open just like that, and whether any path has
	// rules of its own.
	open, paths := map[string]bool{}, false
	for _, rt := range routes {
		paths = paths || rt.Path != "/"
		if !rt.Refuse && !rt.SignIn && rt.Sources == nil && rt.Countries == nil && rt.NotCountries == nil {
			open[rt.Path] = true
		}
	}
	// An open path below one that asks for something is taken as it is
	// written alone: another spelling may be another page, and stays with
	// the rules of the path above.
	asWritten := func(path string) bool {
		return path == "/oauth2" || open[path] && slices.ContainsFunc(routes, func(rt cellv1.WebRoute) bool {
			return !open[rt.Path] && strings.HasPrefix(path, rt.Path)
		})
	}
	match := func(path string, sources []netip.Prefix, skipLogin bool) string {
		m := on + " && " + pathMatch(path, asWritten(path))
		if skipLogin {
			m += " && !PathPrefix(`/oauth2`)"
		}
		if sources != nil {
			// ClientIP takes one range: the ingress refuses a route that
			// gives it more.
			var ips []string
			for _, p := range sources {
				ips = append(ips, "ClientIP(`"+p.String()+"`)")
			}
			m += " && (" + strings.Join(ips, " || ") + ")"
		}
		return m
	}
	backend := func(name string, port int32) []any {
		return []any{map[string]any{"name": name, "port": int64(port)}}
	}
	gates := map[string]bool{}
	var out []any
	var signIn []netip.Prefix
	signInAll := false
	for _, rt := range routes {
		route := map[string]any{"kind": "Rule", "match": match(rt.Path, rt.Sources, proxy),
			"priority": int64(rulesPriority + 4*len(rt.Path) + 2), "services": backend(svc, app.Spec.Access.Port)}
		if rt.Refuse {
			route["priority"] = int64(rulesPriority + 4*len(rt.Path))
			route["middlewares"] = []any{ref(refuseMiddle)}
			out = append(out, route)
			continue
		}
		var chain []any
		if rt.Countries != nil || rt.NotCountries != nil {
			// The country first (E-547): the API looks the connection's
			// own address up, which the ingress names in X-Forwarded-For.
			q := url.Values{}
			if rt.Countries != nil {
				q.Set("allow", strings.Join(rt.Countries, ","))
			} else {
				q.Set("deny", strings.Join(rt.NotCountries, ","))
			}
			name := "geo-" + edgeKey(q.Encode())
			if !gates[name] {
				gates[name] = true
				mw(name, map[string]any{"forwardAuth": map[string]any{
					"address":            cell.APIURL + "/v0/geo/pass?" + q.Encode(),
					"trustForwardHeader": false,
				}})
			}
			chain = append(chain, ref(name))
		}
		if app.Spec.Guarded() {
			rt.SignIn, rt.Groups, rt.People = true, nil, nil // the setup guard wins (E-420)
		}
		if app.Spec.Access.Auth.Mode == "proxy" {
			chain = append(chain, ref(stripMiddle))
		}
		if rt.SignIn {
			chain = append(chain, ref(authMiddle))
			if rt.Sources == nil {
				signInAll = true
			}
			signIn = append(signIn, rt.Sources...)
			if len(rt.Groups)+len(rt.People) > 0 {
				groups, err := r.teamsOf(ctx, app.Name, rt.Groups)
				if err != nil {
					return nil, err
				}
				q := url.Values{}
				if len(groups) > 0 {
					q.Set("allowed_groups", strings.Join(groups, ","))
				}
				if len(rt.People) > 0 {
					q.Set("allowed_emails", strings.Join(rt.People, ","))
				}
				name := "gate-" + edgeKey(q.Encode())
				if !gates[name] {
					gates[name] = true
					// After the sign-in: 202 for who may pass, 403 for the rest.
					mw(name, map[string]any{"forwardAuth": map[string]any{
						"address":             fmt.Sprintf("http://%s.%s.svc.cluster.local:%d/oauth2/auth?%s", loginProxy, ns, loginPort, q.Encode()),
						"authResponseHeaders": toAnySlice(proxyHeaders),
					}})
				}
				chain = append(chain, ref(name))
			}
		}
		var limits []string
		if l, ok := limitAt(app, rt.Path); ok {
			for _, m := range limitMiddlewares(app, edgeKey(l.Path), l) {
				limits = append(limits, m.GetName())
			}
		}
		for _, name := range rt.Limits {
			rule, _ := app.Spec.RuleNamed(name)
			for _, m := range limitMiddlewares(app, "rule-"+edgeKey(name), rule.LimitOf(rt.Path)) {
				if !slices.ContainsFunc(objs, func(o client.Object) bool { return o.GetName() == m.GetName() }) {
					objs = append(objs, m)
				}
				limits = append(limits, m.GetName())
			}
		}
		for _, l := range limits {
			// Same namespace as the route: the refused page lives in
			// cell-system, and an IngressRoute may not reach a middleware
			// in another namespace (allowCrossNamespace is off), which
			// drops the whole route and closes the path. The rate limit
			// still answers 413 and 429; the edge Ingress of a path that
			// has no reach rules keeps the cell's page (E-541).
			chain = append(chain, ref(l))
		}
		if chain != nil {
			route["middlewares"] = chain
		}
		if rt.Check || attacked && attack.Checks(rt.Path) {
			route["services"] = backend(anubis, anubisPort)
		}
		out = append(out, route)
	}
	if proxy && (signInAll || len(signIn) > 0) {
		// The sign-in's own paths, for who signs in.
		var from []netip.Prefix
		if !signInAll {
			from = signIn
		}
		out = append(out, map[string]any{"kind": "Rule", "match": match("/oauth2", from, false),
			"priority": int64(rulesPriority + 4*200 + 8), "services": backend(loginProxy, loginPort)})
	}
	if app.Spec.Access.Auth.Mode == "proxy" {
		mw(stripMiddle, dropLoginHeaders())
	}
	if paths {
		out = append(out, map[string]any{"kind": "Rule", "match": on + " && PathRegexp(`" + stepsLeft + "`)",
			"priority": int64(2 * rulesPriority), "services": backend(svc, app.Spec.Access.Port), "middlewares": []any{ref(refuseMiddle)}})
	}
	// The ingress names a route by its match alone, so of two with one
	// match it keeps one: a refusal with the match of a way in lies wholly
	// below it (a country filter refuses there itself) and goes.
	top := map[string]int64{}
	for _, r := range out {
		m := r.(map[string]any)
		top[m["match"].(string)] = max(top[m["match"].(string)], m["priority"].(int64))
	}
	out = slices.DeleteFunc(out, func(r any) bool {
		m := r.(map[string]any)
		if m["priority"].(int64) < top[m["match"].(string)] {
			return true
		}
		top[m["match"].(string)]++ // one route per match
		return false
	})
	route := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRoute",
		"metadata": map[string]any{"name": rulesRoute, "namespace": ns, "labels": toAny(edgeMeta(app, rulesRoute).Labels)},
		"spec":     map[string]any{"entryPoints": []any{"websecure"}, "routes": out, "tls": map[string]any{}},
	}}
	return append(objs, route), nil
}

// The ingress compares a path as it was sent, once it resolved the steps
// (/a/../b) and letters written as %61. Many apps read more into it: %2f and
// a backslash as a slash, two slashes as one, ;x as nothing, /Admin as
// /admin. So a path that asks for something is taken in each of these
// spellings, or a visitor reaches it as part of the open rest of the app
// (E-1074).
const (
	slashes = `(?:/|\\|%2f|%5c)+`
	// stepsLeft are steps the ingress did not take for such: an app that
	// does goes from an open path to a closed one (/public%2f..%2fadmin,
	// /public/..;/admin). No link holds them.
	stepsLeft = `(?i)(?:^|/|\\|%2f|%5c)\.\.?(?:;|%3b|/|\\|%2f|%5c|$)`
)

// pathMatch takes the paths starting with path, asWritten or in each spelling.
func pathMatch(path string, asWritten bool) string {
	if path == "/" || asWritten {
		return "PathPrefix(`" + path + "`)"
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	return "PathRegexp(`(?i)^" + slashes + strings.Join(parts, `(?:;[^/\\]*?)?`+slashes) + "`)"
}

// limitAt is the app's route limit that holds at path: the longest whose
// path path starts with, as its own routes pick it (E-541).
func limitAt(app *cellv1.App, path string) (cellv1.RouteLimit, bool) {
	best := -1
	for i, l := range app.Spec.Access.Limits {
		if cell.Below(path, l.Path) && (best < 0 || len(l.Path) > len(app.Spec.Access.Limits[best].Path)) {
			best = i
		}
	}
	if best < 0 {
		return cellv1.RouteLimit{}, false
	}
	return app.Spec.Access.Limits[best], true
}

// rulePaths are the paths the rules' routes must hold besides the rules'
// own: those with limits and, under attack, those checked.
func rulePaths(app *cellv1.App, attack cell.UnderAttack, attacked bool) []string {
	var out []string
	for _, l := range app.Spec.Access.Limits {
		out = append(out, l.Path)
	}
	if attacked {
		out = append(out, attack.Paths...)
	}
	return out
}

// portSources limit the network rule of a port to who its rules let in
// (E-545): the port then keeps each visitor's own address (traffic to the
// cell's address stays on the machine that holds it, which the app's pods
// then run on), and the mesh's policy leaves the port out when the rules
// keep the mesh's devices out.
func portSources(app *cellv1.App, env *cellv1.RuleEnv, p cellv1.Port, svc *corev1.Service, np *networkingv1.NetworkPolicy) {
	if env == nil {
		return
	}
	src, all, mesh := app.Spec.PortSources(env, p.Name)
	if !mesh {
		svc.Annotations[meshAnnotation] = "false"
	}
	if all {
		return
	}
	if len(svc.Spec.ExternalIPs) > 0 {
		svc.Spec.ExternalTrafficPolicy = corev1.ServiceExternalTrafficPolicyLocal
	}
	var from []networkingv1.NetworkPolicyPeer
	for _, s := range src {
		from = append(from, networkingv1.NetworkPolicyPeer{IPBlock: &networkingv1.IPBlock{CIDR: s.String()}})
	}
	if len(from) == 0 {
		np.Spec.Ingress = nil // nobody from outside; the cell's own as ever
		return
	}
	np.Spec.Ingress[0].From = from
}

// outside applies the app's rules on where it connects to its rules
// outside the cell (E-545): allow rules replace what its needs open on the
// internet and in the company network, denies come off. The cell's
// services it needs are no part of outside and stay.
func outside(app *cellv1.App, env *cellv1.RuleEnv, rules []networkingv1.NetworkPolicyEgressRule) (out []networkingv1.NetworkPolicyEgressRule, apps bool) {
	plan := app.Spec.OutPlan(env)
	if plan == nil {
		return rules, true
	}
	var allows []cellv1.OutAllow
	if plan.Replace {
		allows = plan.Allows
	} else {
		for _, r := range rules {
			allows = append(allows, allowOf(r))
		}
	}
	// ponytail: a deny on some ports of a destination reached on every port
	// takes its addresses on every port; the API refuses such rules first.
	res, _ := cellv1.Subtract(allows, plan.Denies)
	for _, a := range res {
		rule := networkingv1.NetworkPolicyEgressRule{}
		for _, p := range a.Prefixes {
			rule.To = append(rule.To, networkingv1.NetworkPolicyPeer{IPBlock: &networkingv1.IPBlock{CIDR: p.String()}})
		}
		for _, p := range a.Ports {
			rule.Ports = append(rule.Ports, networkingv1.NetworkPolicyPort{Protocol: ptr(cmp.Or(p.Protocol, corev1.ProtocolTCP)), Port: ptr(intstr.FromInt32(p.Port))})
		}
		out = append(out, rule)
	}
	return out, plan.Apps
}

// allowOf reads a network rule to addresses back as an allow.
func allowOf(r networkingv1.NetworkPolicyEgressRule) cellv1.OutAllow {
	var a cellv1.OutAllow
	for _, peer := range r.To {
		if peer.IPBlock == nil {
			continue
		}
		p, err := netip.ParsePrefix(peer.IPBlock.CIDR)
		if err != nil {
			continue
		}
		set := []netip.Prefix{p}
		for _, e := range peer.IPBlock.Except {
			if x, err := netip.ParsePrefix(e); err == nil {
				set = cellv1.Except(set, x)
			}
		}
		a.Prefixes = append(a.Prefixes, set...)
	}
	for _, p := range r.Ports {
		if p.Port != nil {
			a.Ports = append(a.Ports, cellv1.RulePort{Port: p.Port.IntVal, Protocol: cmp.Or(ptrValue(p.Protocol), corev1.ProtocolTCP)})
		}
	}
	return a
}

func ptrValue[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// rulesRouters are the router names the ingress gives the rules' routes:
// its makeServiceKey, the IngressRoute's namespace and name and the first
// ten bytes of the rule's SHA-256, normalized, as the access log names
// them (Traefik v3, without safeNaming).
func rulesRouters(u *unstructured.Unstructured) []string {
	routes, _, _ := unstructured.NestedSlice(u.Object, "spec", "routes")
	var out []string
	for _, r := range routes {
		m, _ := r.(map[string]any)["match"].(string)
		key := fmt.Sprintf("%s-%s-%.10x", u.GetNamespace(), u.GetName(), sha256.Sum256([]byte(m)))
		key = strings.Join(strings.FieldsFunc(key, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) }), "-")
		out = append(out, key+"@kubernetescrd")
	}
	return out
}

// uniqueObjects keeps the first of objects of one kind and name.
func uniqueObjects(objs []client.Object) []client.Object {
	seen := map[string]bool{}
	return slices.DeleteFunc(objs, func(o client.Object) bool {
		key := fmt.Sprintf("%T/%s/%s", o, o.GetObjectKind().GroupVersionKind().Kind, o.GetName())
		if seen[key] {
			return true
		}
		seen[key] = true
		return false
	})
}
