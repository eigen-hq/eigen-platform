package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	crsource "sigs.k8s.io/controller-runtime/pkg/source"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

const (
	// GatewayConfig is the ConfigMap (in the system namespace) the MCP
	// gateway reads its configuration from.
	GatewayConfig = "cell-mcp"
	// apiTarget names the platform API at the gateway.
	apiTarget = "cell-api"
	// apiTools is where the platform API serves its tools (E-1200).
	apiTools = "http://cell-api." + cell.SystemNamespace + ".svc.cluster.local:80/v0/mcp"
	// behalfKeys is where the identity reads what the API signs with (E-1211).
	behalfKeys = "http://cell-api." + cell.SystemNamespace + ".svc.cluster.local:80" + cell.BehalfKeysPath
	// appToolsWay is where apps reach the tools of other apps (E-529).
	appToolsWay = "/mcp/apps"
	// GatewaySecret holds the secret of the gateway's client (key
	// client-secret), with which it exchanges a person's token (E-445);
	// the gateway reads it as a file.
	GatewaySecret     = "cell-mcp-client"
	gatewaySecretFile = "/secrets/client-secret"
)

// GatewayReconciler writes the configuration of the MCP gateway
// (agentgateway): people's assistants at the platform API, and the tools of
// each app for the apps that may use them. The gateway reloads the file when
// it changes.
type GatewayReconciler struct {
	client.Client
	// Identity lets agents and assistants act in the apps with their own
	// login as the person they work for (E-445, E-535).
	Identity interface {
		ActInApps(ctx context.Context, apps, waits []string) error
		TrustPlatform(ctx context.Context, keys string) error
	}
	// SystemCAs are the public roots of the operator image. The gateway
	// trusts them and the cell CA when it reads the identity's metadata
	// at the identity's public address.
	SystemCAs []byte
}

func (r *GatewayReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil {
		return ctrl.Result{}, err
	}
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	conf, err := gatewayConfig(cfg, apps.Items)
	if err != nil {
		return ctrl.Result{}, err
	}
	cellCA, err := cell.LoadCA(ctx, r, cfg)
	if err != nil {
		return ctrl.Result{}, err
	}
	cm := corev1ac.ConfigMap(GatewayConfig, cell.SystemNamespace).WithData(map[string]string{
		"config.yaml":         conf,
		"ca-certificates.crt": trustBundle(r.SystemCAs, cellCA),
	})
	if err := r.Apply(ctx, cm, client.FieldOwner(fieldOwner), client.ForceOwnership); err != nil {
		return ctrl.Result{}, err
	}
	// After the configuration: the gateway's client may not be there yet
	// while the identity starts, and the other tools need not wait for it.
	var own, waits []string
	for _, a := range apps.Items {
		if a.Spec.Access.Auth.Mode == "oidc" && a.DeletionTimestamp.IsZero() {
			own = append(own, a.Name)
			if a.Spec.MCP != nil && a.Spec.MCP.Waiting != "" && a.Spec.CopyOf == nil {
				waits = append(waits, a.Name)
			}
		}
	}
	// Every app with its own sign-in, MCP or not: the API reaches the others'
	// own API (E-535).
	if err := r.Identity.ActInApps(ctx, own, waits); errors.Is(err, keycloak.ErrAway) {
		// It starts: asked again soon, not ever later as after an error.
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	} else if err != nil {
		return ctrl.Result{}, fmt.Errorf("the tokens for apps: %w", err)
	}
	if err := r.Identity.TrustPlatform(ctx, behalfKeys); err != nil {
		return ctrl.Result{}, fmt.Errorf("acting for people who are not here: %w", err)
	}
	return ctrl.Result{}, nil
}

func (r *GatewayReconciler) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: GatewayConfig}}}
	})
	// Once at start: a cell without apps still needs a configuration.
	start := make(chan event.GenericEvent, 1)
	start <- event.GenericEvent{Object: &cellv1.App{}}
	return ctrl.NewControllerManagedBy(mgr).
		Named("gateway").
		Watches(&cellv1.App{}, one).
		WatchesRawSource(crsource.Channel(start, one)).
		Complete(r)
}

// gatewayConfig renders the gateway's configuration: three ways in, each with
// its own tools. Tokens must come from the identity for the gateway's client.
//
//   - /mcp is for a person's own assistant: the platform API alone, which also
//     hands it what the apps offer (E-1204).
//   - /mcp/apps is for the apps that use other apps' tools for people (E-529):
//     one target per app, and /mcp/apps/<app> for that app alone (E-1157), open to the accounts with that app's access role (if
//     it has none, to everyone who works here and to those from outside who
//     were let in, E-939), the rule the app's login follows. Tool names start
//     with the app's name.
//   - The listener agents is for the API alone, one route per app.
func gatewayConfig(cfg cell.Config, apps []cellv1.App) (string, error) {
	apps = slices.Clone(apps)
	slices.SortFunc(apps, func(a, b cellv1.App) int { return strings.Compare(a.Name, b.Name) })
	targets := []any{}
	rules := []string{}
	// The listener for the API: one route per app. The API names the
	// person in the username header after checking their rights; only the
	// API reaches it (E-143).
	routes := []any{}
	// Agents reach tools only through the API, which acts for the task's
	// requester: their own tokens get none here. An agent's token always
	// names its group; the identity leaves the claim out for an account
	// without groups.
	notAgent := "!(has(jwt.groups) && " + strconv.Quote(cell.AgentGroup) + " in jwt.groups)"
	anApp, grants := appGrants(apps)
	for _, app := range apps {
		if app.Spec.MCP == nil || app.Status.MCPEndpoint == "" || !app.DeletionTimestamp.IsZero() {
			continue
		}
		// The MCP login check already takes the person's token off; the
		// target removes it once more, so no app ever gets it (E-142).
		target := map[string]any{
			"name":     app.Name,
			"mcp":      map[string]any{"host": app.Status.MCPEndpoint},
			"policies": map[string]any{"requestHeaderModifier": map[string]any{"remove": []string{"authorization"}}},
		}
		// The API's listener: the API names the person in the username
		// header and, for an app with its own sign-in, sends a token or key
		// of theirs meant for that app alone (E-535). Only the API reaches
		// it, so the header goes on to the app.
		routes = append(routes, map[string]any{
			"gateways": []string{"agents"},
			"matches":  []any{map[string]any{"path": map[string]any{"exact": "/apps/" + app.Name + "/mcp"}}},
			"backends": []any{map[string]any{"mcp": map[string]any{"statefulMode": "stateless", "prefixMode": "conditional",
				"targets": []any{map[string]any{"name": app.Name, "mcp": map[string]any{"host": app.Status.MCPEndpoint}}}}}},
		})
		if app.Spec.Access.Auth.AdminKey != nil || len(grants[app.Name]) == 0 {
			// Its tools take the key of its admin, which the gateway does not
			// hold (E-596), or no app uses them.
			continue
		}
		if exchanged(&app) {
			// An app with its own login is reachable past the cell's sign-in,
			// so it cannot trust the username header (E-445). It gets a
			// token of the person instead: the gateway's client exchanges
			// the checked one (RFC 8693) for one whose aud is the app's
			// client alone and whose azp is the gateway's.
			target = map[string]any{
				"name": app.Name,
				"mcp":  map[string]any{"host": app.Status.MCPEndpoint},
				"policies": map[string]any{"backendAuth": map[string]any{"oauthTokenExchange": map[string]any{
					"host":         keycloakHost,
					"path":         "/realms/" + keycloak.Realm + "/protocol/openid-connect/token",
					"clientAuth":   map[string]any{"clientId": keycloak.GatewayClient, "clientSecret": map[string]any{"file": gatewaySecretFile}, "method": "clientSecretBasic"},
					"audiences":    []string{app.Name},
					"subjectToken": map[string]any{"source": map[string]any{"expression": "jwt.rawToken.unredacted()"}},
				}}},
			}
		}
		targets = append(targets, target)
		rule := "mcp.tool.target == " + strconv.Quote(app.Name) + " && " + notAgent
		// An app open to some accounts: theirs carry its access role,
		// through a group, a parent department or as the owner.
		// While it waits for its setup, the cell's admins alone (E-440).
		if len(cell.OpensTo(&app.Spec)) > 0 || app.Spec.Owner != "" {
			q := strconv.Quote(app.Name)
			rule += " && has(jwt.resource_access) && " + q + " in jwt.resource_access && \"access\" in jwt.resource_access[" + q + "].roles"
		} else {
			// Open to everyone who works here. Someone from outside passes no
			// sign-in on this way, so the gate they meet there stands here
			// too: the app's own guest role (E-939).
			rule += " && (!(has(jwt.groups) && " + strconv.Quote(cell.GuestGroup) + " in jwt.groups) || " +
				"has(jwt.realm_access) && " + strconv.Quote(keycloak.GuestOf+app.Name) + " in jwt.realm_access.roles)"
		}
		// Only the apps it was granted, for the people in the grant's groups
		// (E-529).
		rule += " && " + anApp + " && (" + strings.Join(grants[app.Name], " || ") + ")"
		rules = append(rules, rule)
	}
	// The gateway passes the client's headers on to the app. Apps behind
	// the login proxy may trust its headers, so the gateway sets them from
	// the token: the username, the rest removed, in each spelling an app may
	// read as one of them. The token itself stays at the gateway: the MCP
	// login check takes it off after checking it, and only the API gets it
	// back (passthrough).
	var remove []string
	for _, h := range proxyHeaders {
		for _, n := range spellings(h) {
			if n != proxyHeaders[0] {
				remove = append(remove, strings.ToLower(n))
			}
		}
	}
	issuer := keycloak.Issuer("https://" + cfg.Host("auth"))
	jwks := map[string]any{"url": "http://" + keycloakHost + "/realms/" + keycloak.Realm + "/protocol/openid-connect/certs"}
	conf := map[string]any{
		// Each request a JSON line, which the log store splits into fields;
		// the line of a call with a person's token names them and the
		// client that asked, an assistant's or an app's (E-529), so the API
		// counts what each app uses of the others (E-530).
		// No arguments or results: the line says which tool, not what.
		"config":           map[string]any{"logging": map[string]any{"format": "json"}},
		"frontendPolicies": map[string]any{"accessLog": map[string]any{"add": map[string]any{"cell.user": "jwt.preferred_username", "cell.client": "jwt.azp"}}},
		"gateways":         map[string]any{"default": map[string]any{"port": 3000}, "agents": map[string]any{"port": cell.AppToolsPort}},
	}
	// way is a way in with a person's token: the paths it takes, what it
	// reaches and who reaches it.
	way := func(paths []any, backend map[string]any, rules []string) map[string]any {
		// Each request stands alone, so a gateway restart loses nothing.
		backend["statefulMode"] = "stateless"
		return map[string]any{
			"gateways": []string{"default"},
			"matches":  paths,
			"backends": []any{map[string]any{"mcp": backend}},
			"policies": map[string]any{
				// The login check: every request needs a valid token from
				// the identity for the gateway, whose answer tells the
				// client where to log in. Each assistant registers a client
				// of its own with the platform API (E-430): the identity's
				// Ingress sends the registration address the gateway
				// publishes to the API, so the gateway's one-client answer
				// (clientId) is never reached; without it the gateway would
				// publish the identity's own registration instead. The
				// gateway turns it into the route's jwtAuth, so its claims
				// fill the username header; a jwtAuth of the route's own
				// would replace it and let requests without a token through.
				// The identity is the authorization server the metadata
				// names, so the issuer a client checks in the login's answer
				// (RFC 9207) is the identity's own; the gateway serves that
				// server's metadata on the identity's host (E-415, agentgateway
				// issues 3635 and 3668).
				"mcpAuthentication": map[string]any{
					"mode":      "strict",
					"issuer":    issuer,
					"audiences": []string{keycloak.GatewayClient},
					"jwks":      jwks,
					"provider":  map[string]any{"keycloak": map[string]any{}},
					"clientId":  keycloak.GatewayClient,
					"resourceMetadata": map[string]any{
						"resource":               "https://" + cfg.Host("mcp") + "/mcp",
						"authorizationServers":   []string{issuer},
						"scopesSupported":        []string{"openid", "profile", "email", "offline_access"},
						"bearerMethodsSupported": []string{"header"},
					},
				},
				"transformations": map[string]any{"request": map[string]any{
					"set":    map[string]string{strings.ToLower(proxyHeaders[0]): "jwt.preferred_username"},
					"remove": remove,
				}},
				"mcpAuthorization": map[string]any{"rules": rules},
			},
		}
	}
	at := func(kind, path string) any { return map[string]any{"path": map[string]any{kind: path}} }
	routes = append(routes, way([]any{at("exact", "/mcp"),
		// The OAuth metadata lets an MCP client (Claude, ...) find the cell's
		// login on its own (E-140).
		at("pathPrefix", "/.well-known/oauth-protected-resource"), at("pathPrefix", "/.well-known/oauth-authorization-server"),
	}, map[string]any{
		// The API answers with the person's token, so each gets the tools
		// they can use, and checks every call as any other (E-142, E-1200).
		// The tools keep the names it gives them.
		"prefixMode": "conditional",
		"targets": []any{map[string]any{
			"name":     apiTarget,
			"mcp":      map[string]any{"host": apiTools},
			"policies": map[string]any{"backendAuth": map[string]any{"passthrough": map[string]any{}}},
		}},
		// An app calls the API directly, for the operations its manifest names
		// (E-445), never through the gateway.
	}, []string{notAgent + " && !(" + anApp + ")"}))
	if len(targets) > 0 {
		// Tool names keep their app prefix however many apps there are.
		between := func(path string, targets []any, rules []string) map[string]any {
			return way([]any{at("exact", path)}, map[string]any{"prefixMode": "always", "targets": targets}, rules)
		}
		all := between(appToolsWay, targets, rules)
		// An app that is down drops out instead of failing the rest.
		all["backends"].([]any)[0].(map[string]any)["mcp"].(map[string]any)["failureMode"] = "failOpen"
		routes = append(routes, all)
		// Each app alone as well: the gateway asks all apps of a way which
		// version of MCP they speak, and one that knows only an older one
		// holds the others to it. Since 2026-07-28 an app can ask before it
		// acts, so on the shared way its question would not come through
		// (E-1157).
		for i, t := range targets {
			routes = append(routes, between(appToolsWay+"/"+t.(map[string]any)["name"].(string), []any{t}, rules[i:i+1]))
		}
	}
	conf["routes"] = routes
	out, err := yaml.Marshal(conf)
	return string(out), err
}

// appGrants reads which apps use which other apps' tools for people
// (E-529). anApp holds for a token of an app: an app gets one for
// the gateway only through the scope keycloak.AppToolsScope, which the
// token names, so the token tells, also of an app that is gone. grants
// holds, per app whose tools are used, a rule for each app that uses
// them: its client, and the person in one of the grant's groups (by path,
// so a department's teams count) unless it names none.
func appGrants(apps []cellv1.App) (anApp string, grants map[string][]string) {
	grants = map[string][]string{}
	for _, a := range apps {
		if !a.DeletionTimestamp.IsZero() {
			continue
		}
		for _, t := range a.Spec.Access.AppTools {
			// An app calls its own tools directly: through the gateway
			// they would come back to it as another app's.
			if t.App == a.Name {
				continue
			}
			rule := "jwt.azp == " + strconv.Quote(a.Name)
			if len(t.Groups) > 0 {
				var in []string
				for _, g := range t.Groups {
					in = append(in, "g.endsWith("+strconv.Quote("/"+g)+") || g.contains("+strconv.Quote("/"+g+"/")+")")
				}
				claim := "jwt." + keycloak.GroupPathsClaim
				rule += " && has(" + claim + ") && " + claim + ".exists(g, " + strings.Join(in, " || ") + ")"
			}
			grants[t.App] = append(grants[t.App], "("+rule+")")
		}
	}
	return "has(jwt.scope) && (\" \" + jwt.scope + \" \").contains(" + strconv.Quote(" "+keycloak.AppToolsScope+" ") + ")", grants
}

// keycloakHost is the identity inside the cell. Its tokens name the public
// issuer whichever address they are asked at.
const keycloakHost = "keycloak." + cell.SystemNamespace + ".svc.cluster.local:8080"

// exchanged tells whether the gateway sends an app's tools a token of the
// person (E-445): an app with MCP tools and a login of its own, unless its
// API takes only keys it makes itself (adminKey, E-610).
func exchanged(app *cellv1.App) bool {
	return app.Spec.MCP != nil && app.Status.MCPEndpoint != "" && app.DeletionTimestamp.IsZero() && app.Spec.Access.Auth.Mode == "oidc" &&
		app.Spec.Access.Auth.AdminKey == nil
}

// trustBundle is the public roots and, on a self-signed cell, the cell CA.
func trustBundle(systemCAs, cellCA []byte) string {
	bundle := string(systemCAs)
	if len(cellCA) > 0 {
		bundle += "\n" + string(cellCA)
	}
	return bundle
}
