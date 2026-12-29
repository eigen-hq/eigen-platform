package controller

import (
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The login proxy in front of an app that has no sign-in of its own (E-207).

// proxied tells whether the login proxy stands in front of the app: its
// reach puts the cell login there (E-528), or it waits for its setup
// (E-420). An assistant has no address to stand in front of (E-1629).
func proxied(app *cellv1.App) bool {
	return !app.Spec.IsAssistant() && (app.Spec.CellLogin() || app.Spec.Guarded() || app.Spec.RulesSignIn())
}

// setupClient is the login client of the proxy in front of an app with a
// login of its own (or none) while it waits for its setup (E-420).
func setupClient(app *cellv1.App) string { return cell.SetupClient(app.Name) }

// proxyClient is the login client the app's login proxy signs in with.
func proxyClient(app *cellv1.App) string {
	if app.Spec.Access.Auth.Mode == "proxy" {
		return app.Name
	}
	return setupClient(app)
}

// loginProxyObjects put an oauth2-proxy in front of a proxy app (E-207):
// Traefik asks it about every request (forward auth); it sends who is not
// signed in to the identity and passes the person on as headers. Its own
// paths (/oauth2: callback, sign-out) bypass the check. It redeems the
// sign-in at the identity inside the cell; the browser goes to the public
// one. An app open to some accounts lets in only those with its access
// role. It asks the identity again once a minute, so whoever was signed out,
// locked or shut out there is out here within that minute. It sends a sign-in
// back to the host it started at: the subdomain or the app's live own
// domain.
func loginProxyObjects(app *cellv1.App, host, domain, authHost string) []client.Object {
	// No app label: the app's services select by it.
	pods := map[string]string{componentLabel: loginProxy}
	issuer := keycloak.Issuer("https://" + authHost)
	inside := "http://keycloak." + cell.SystemNamespace + ".svc.cluster.local:8080/realms/" + keycloak.Realm + "/protocol/openid-connect/"
	args := []string{
		"--provider=keycloak-oidc", "--client-id=" + proxyClient(app),
		"--whitelist-domain=" + host,
		"--oidc-issuer-url=" + issuer, "--skip-oidc-discovery", "--login-url=" + issuer + "/protocol/openid-connect/auth",
		"--redeem-url=" + inside + "token", "--oidc-jwks-url=" + inside + "certs",
		"--profile-url=" + inside + "userinfo", "--validate-url=" + inside + "userinfo",
		"--upstream=static://202", "--reverse-proxy", "--set-xauthrequest", "--skip-provider-button",
		// A browser takes a __Host- cookie only from the host itself: people's
		// own apps share a domain (E-500), and one could overwrite the others'.
		"--cookie-name=" + loginCookie,
		"--code-challenge-method=S256", "--cookie-refresh=1m", "--cookie-expire=24h",
		// People need no mail address: the username stands in for it.
		"--scope=openid profile", "--oidc-email-claim=preferred_username", "--insecure-oidc-allow-unverified-email", "--email-domain=*",
		fmt.Sprintf("--http-address=0.0.0.0:%d", loginPort),
	}
	if domain != "" {
		args = append(args, "--whitelist-domain="+domain)
	}
	if len(cell.OpensTo(&app.Spec)) > 0 || app.Spec.Owner != "" {
		args = append(args, "--allowed-role="+proxyClient(app)+":access")
	}
	callback := func(host string) networkingv1.IngressRule {
		return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{Path: "/oauth2", PathType: ptr(networkingv1.PathTypePrefix), Backend: networkingv1.IngressBackend{
				Service: &networkingv1.IngressServiceBackend{Name: loginProxy, Port: networkingv1.ServiceBackendPort{Number: loginPort}},
			}}},
		}}}
	}
	callbacks := &networkingv1.Ingress{
		ObjectMeta: meta(app, loginProxy),
		Spec: networkingv1.IngressSpec{
			IngressClassName: ptr("traefik"),
			TLS:              []networkingv1.IngressTLS{{Hosts: []string{host}, SecretName: app.Name + "-tls"}},
			Rules:            []networkingv1.IngressRule{callback(host)},
		},
	}
	if domain != "" {
		callbacks.Spec.TLS = append(callbacks.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{domain}, SecretName: domainCert(app, domain)})
		callbacks.Spec.Rules = append(callbacks.Spec.Rules, callback(domain))
	}
	if app.Spec.Reach() == cellv1.AppReachNetwork {
		// The sign-in's own paths answer only where the app does (E-528).
		callbacks.Annotations = map[string]string{routerMiddlewares: middlewares(app, insideMiddle)}
	}
	secret := func(env, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: env, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: loginProxy}, Key: key}}}
	}
	port := intstr.FromInt32(loginPort)
	return []client.Object{
		&appsv1.Deployment{
			ObjectMeta: meta(app, loginProxy),
			Spec: appsv1.DeploymentSpec{
				Replicas:        ptr(int32(1)),
				MinReadySeconds: knownAfter,
				Selector:        &metav1.LabelSelector{MatchLabels: pods},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods},
					// The login stays with the platform (E-240).
					Spec: corev1.PodSpec{EnableServiceLinks: ptr(false), AutomountServiceAccountToken: ptr(false), NodeSelector: map[string]string{serverLabel: "true"}, Containers: []corev1.Container{{
						Name: "proxy", Image: LoginProxyImage, Args: args,
						Env:            []corev1.EnvVar{secret("OAUTH2_PROXY_CLIENT_SECRET", "client-secret"), secret("OAUTH2_PROXY_COOKIE_SECRET", "cookie-secret")},
						Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: loginPort}},
						ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/ping", Port: port}}},
						// Who may open the app is an argument, so sharing it restarts
						// this: keep serving while the ingress stops sending requests
						// to this pod, or a sign-in at that moment gets a 502.
						Lifecycle: &corev1.Lifecycle{PreStop: &corev1.LifecycleHandler{Sleep: &corev1.SleepAction{Seconds: 5}}},
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("32Mi")},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
						},
						SecurityContext: &corev1.SecurityContext{
							RunAsUser: ptr(int64(65532)), RunAsNonRoot: ptr(true), ReadOnlyRootFilesystem: ptr(true),
							AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
						},
					}}},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, loginProxy),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "http", Port: loginPort, TargetPort: port}}},
		},
		middleware(app, authMiddle, map[string]any{"forwardAuth": map[string]any{
			"address":             fmt.Sprintf("http://%s.%s.svc.cluster.local:%d/", loginProxy, Namespace(app.Name), loginPort),
			"trustForwardHeader":  true,
			"authResponseHeaders": toAnySlice(proxyHeaders),
			// The cookie of a refreshed sign-in goes on to the browser, or the
			// proxy asks the identity at every request once the first is old.
			"addAuthCookiesToResponse": loginCookies(),
		}}),
		callbacks,
	}
}

// loginCookie holds a sign-in at the login proxy; one that is too long for a
// cookie goes into numbered ones.
const loginCookie = "__Host-login"

func loginCookies() []any {
	out := []any{loginCookie}
	for i := range 4 {
		out = append(out, fmt.Sprintf("%s_%d", loginCookie, i))
	}
	return out
}

// proxyHeaders name the person the login proxy let in (auth mode proxy).
// Apps may trust them; the MCP gateway sets the first and removes the rest.
var proxyHeaders = []string{cell.UserHeader, "X-Auth-Request-User", "X-Auth-Request-Email", "X-Auth-Request-Groups"}

// dropLoginHeaders takes the login's headers off a visitor's request, in each
// spelling an app may read as one: PHP, WSGI and CGI turn every dash of a
// name into an underscore, and PHP every dot too, so X_Auth.Request-User
// would name the person there beside the login's own (E-1074). Not all names
// with an underscore: some apps take their API key in one.
func dropLoginHeaders() map[string]any {
	drop := map[string]any{}
	for _, h := range proxyHeaders {
		for _, n := range spellings(h) {
			drop[n] = ""
		}
	}
	return map[string]any{"headers": map[string]any{"customRequestHeaders": drop}}
}

// spellings are header h and its names with a dot or an underscore for any
// of its dashes.
func spellings(h string) []string {
	out := []string{""}
	for i, part := range strings.Split(h, "-") {
		var next []string
		for _, o := range out {
			if i == 0 {
				next = append(next, part)
				continue
			}
			for _, sep := range []string{"-", "_", "."} {
				next = append(next, o+sep+part)
			}
		}
		out = next
	}
	return out
}

func toAnySlice(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}
