package controller

import (
	"cmp"
	"slices"
	"strings"

	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// How people reach an app.

// certificate for the app's hosts from the cell issuer, in the Secret of
// its name. The operator owns it (instead of the ingress annotation) so it
// can wait for its issuance.
func certificate(app *cellv1.App, name string, hosts []string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
		"metadata": map[string]any{"name": name, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
		"spec": map[string]any{
			"secretName": name,
			"dnsNames":   toAnySlice(hosts),
			"issuerRef":  map[string]any{"kind": "ClusterIssuer", "name": cell.Issuer},
		},
	}}
}

// onWildcard serves the app's hosts with the cell's wildcard certificate
// (E-422): no certificate of its own, and its routes name no Secret, so the
// ingress answers with its default one, the wildcard. An own domain keeps
// its certificate.
func onWildcard(app *cellv1.App, objs []client.Object) []client.Object {
	own := app.Name + "-tls"
	return slices.DeleteFunc(objs, func(o client.Object) bool {
		switch o := o.(type) {
		case *networkingv1.Ingress:
			for i := range o.Spec.TLS {
				if o.Spec.TLS[i].SecretName == own {
					o.Spec.TLS[i].SecretName = ""
				}
			}
		case *unstructured.Unstructured:
			switch o.GetKind() {
			case "Certificate":
				return o.GetName() == own
			case "IngressRouteTCP":
				// A host's own name keeps its certificate (E-442).
				if o.GetName() == hostRoutes {
					o.Object["spec"].(map[string]any)["tls"] = map[string]any{}
				}
			}
		}
		return false
	})
}

// extraHost is a host of access.hosts as the routes serve it.
type extraHost struct {
	cellv1.Host
	FQDN, Service string
	// PortName names the TCP port of a service the app makes, when it has
	// a name.
	PortName string
	// Own is the host's own name once it is live (E-442).
	Own string
}

// extraHosts resolves the app's hosts of access.hosts: their names, kinds,
// ports and services. A host's service reads the app's name only, like a
// port's: no change moves a host onto other pods. wait says what is wrong.
func extraHosts(app *cellv1.App, cfg cell.Config) (hosts []extraHost, wait string) {
	for _, h := range app.Spec.Access.Hosts {
		tmpl := cmp.Or(h.Service, app.Spec.Access.Service)
		svc, err := cellv1.ServiceName(tmpl, app.Name)
		if err != nil {
			return nil, "host " + h.Name + ": service " + tmpl + " reads only the app's name and namespace: " + err.Error()
		}
		if errs := validation.IsDNS1123Label(svc); len(errs) > 0 {
			return nil, "host " + h.Name + ": " + svc + " is not a service name: " + strings.Join(errs, "; ")
		}
		h.Kind, h.Port = cmp.Or(h.Kind, "http"), cmp.Or(h.Port, app.Spec.Access.Port)
		hosts = append(hosts, extraHost{Host: h, FQDN: cfg.Host(h.Subdomain), Service: svc})
	}
	return hosts, ""
}

// ingress publishes the app under its subdomain and its extra hosts with its
// certificate: http hosts on its Ingress, tcp hosts on a TCP route whose TLS
// ends at the ingress. An app with the cell login in front (never with
// extra hosts) goes through the login proxy's middleware
// (loginProxyObjects); one open only in the company's network first through
// the ranges of inside (Network.Inside, E-528). A live own domain (E-330) leads to the app
// as its subdomain does, with its own certificate; the subdomain stays the
// first rule.
// Limited and checked paths get routes of their own (edge, E-541).
func ingress(app *cellv1.App, host, svc string, extra []extraHost, domain string, inside []string, attack cell.UnderAttack, attacked bool) []client.Object {
	prefix := networkingv1.PathTypePrefix
	rule := func(host, path, service string, port int32) networkingv1.IngressRule {
		return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{Path: path, PathType: &prefix, Backend: networkingv1.IngressBackend{
				Service: &networkingv1.IngressServiceBackend{Name: service, Port: networkingv1.ServiceBackendPort{Number: port}},
			}}},
		}}}
	}
	ing := &networkingv1.Ingress{
		ObjectMeta: meta(app, app.Name),
		Spec: networkingv1.IngressSpec{
			IngressClassName: ptr("traefik"),
			TLS:              []networkingv1.IngressTLS{{Hosts: []string{host}, SecretName: app.Name + "-tls"}},
			Rules:            []networkingv1.IngressRule{rule(host, "/", svc, app.Spec.Access.Port)},
		},
	}
	names := []string{host}
	var routes []any
	var ownRoutes []client.Object
	for _, h := range extra {
		names = append(names, h.FQDN)
		if h.Kind == "tcp" {
			port := any(int64(h.Port))
			if h.PortName != "" {
				port = h.PortName
			}
			route := func(name string) map[string]any {
				return map[string]any{
					"match":    "HostSNI(`" + name + "`)",
					"services": []any{map[string]any{"name": h.Service, "port": port}},
				}
			}
			routes = append(routes, route(h.FQDN))
			// A host's own name has a route of its own: a TCP route names
			// one certificate, and Traefik picks it by the name (E-442).
			if h.Own != "" {
				ownRoutes = append(ownRoutes, &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRouteTCP",
					"metadata": map[string]any{"name": hostRoutes + "-" + h.Name, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
					"spec": map[string]any{
						"entryPoints": []any{"websecure"},
						"routes":      []any{route(h.Own)},
						"tls":         map[string]any{"secretName": domainCert(app, h.Own)},
					},
				}})
			}
			continue
		}
		for _, name := range []string{h.FQDN, h.Own} {
			if name == "" {
				continue
			}
			r := rule(name, "/", h.Service, h.Port)
			if h.PortName != "" {
				r.HTTP.Paths[0].Backend.Service.Port = networkingv1.ServiceBackendPort{Name: h.PortName}
			}
			ing.Spec.Rules = append(ing.Spec.Rules, r)
		}
		ing.Spec.TLS[0].Hosts = append(ing.Spec.TLS[0].Hosts, h.FQDN)
		if h.Own != "" {
			ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{h.Own}, SecretName: domainCert(app, h.Own)})
		}
	}
	if domain != "" {
		ing.Spec.Rules = append(ing.Spec.Rules, rule(domain, "/", svc, app.Spec.Access.Port))
		ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{domain}, SecretName: domainCert(app, domain)})
	}
	objs := []client.Object{certificate(app, app.Name+"-tls", names), ing}
	if routes != nil {
		objs = append(objs, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRouteTCP",
			"metadata": map[string]any{"name": hostRoutes, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
			"spec": map[string]any{
				"entryPoints": []any{"websecure"},
				"routes":      routes,
				"tls":         map[string]any{"secretName": app.Name + "-tls"},
			},
		}})
	}
	objs = append(objs, ownRoutes...)
	ing.Annotations = map[string]string{}
	var chain []string
	if app.Spec.Reach() == cellv1.AppReachNetwork {
		chain = append(chain, insideMiddle)
		objs = append(objs, middleware(app, insideMiddle, map[string]any{"ipAllowList": map[string]any{
			// No ipStrategy: the connection's own address, which no
			// header can fake.
			"sourceRange": toAnySlice(inside),
		}}))
	}
	if app.Spec.Access.Auth.Mode == "proxy" {
		// The app trusts the login's headers: nobody may send them to pass as
		// a person signed in, with or without a login in front.
		chain = append(chain, stripMiddle)
		objs = append(objs, middleware(app, stripMiddle, dropLoginHeaders()))
	}
	if app.Spec.CellLogin() || app.Spec.Guarded() {
		chain = append(chain, authMiddle)
	}
	if len(chain) > 0 {
		ing.Annotations[routerMiddlewares] = middlewares(app, chain...)
	}
	return append(objs, edge(app, ing, svc, chain, attack, attacked)...)
}

const routerMiddlewares = "traefik.ingress.kubernetes.io/router.middlewares"

// middlewares names the app's middlewares as an Ingress lists them.
func middlewares(app *cellv1.App, names ...string) string {
	full := make([]string, len(names))
	for i, n := range names {
		full[i] = Namespace(app.Name) + "-" + n + "@kubernetescrd"
	}
	return strings.Join(full, ",")
}

// middleware is a Traefik middleware of the app's.
func middleware(app *cellv1.App, name string, spec map[string]any) client.Object {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "traefik.io/v1alpha1", "kind": "Middleware",
		"metadata": map[string]any{"name": name, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
		"spec":     spec,
	}}
}
