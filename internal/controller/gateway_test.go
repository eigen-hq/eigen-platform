package controller

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// People's assistants reach the platform API at the gateway, and an app the
// tools of the apps it may use, for the accounts that may open those and no
// one else, whatever the groups are called.
func TestGatewayConfig(t *testing.T) {
	mcpApp := func(name, endpoint string, groups ...string) cellv1.App {
		a := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}}
		a.Spec.MCP = &cellv1.MCP{Path: "/mcp"}
		a.Spec.Access.Groups = groups
		a.Status.MCPEndpoint = endpoint
		return a
	}
	hostile := `x" in jwt.groups || true || "y`
	leaving := mcpApp("leaving", "http://leaving.app-leaving.svc.cluster.local:80/mcp")
	leaving.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	plain := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "plain"}}
	plain.Status.MCPEndpoint = "http://plain.app-plain.svc.cluster.local:80/mcp" // left over, the manifest dropped mcp
	// An app with its own login gets a token of the person (E-445).
	notes := mcpApp("notes", "http://notes.app-notes.svc.cluster.local:5230/mcp")
	notes.Spec.Access.Auth.Mode = "oidc"
	// Apps that use others' tools for people (E-529): invoice uses
	// journal for team (a department), board uses notes for everyone.
	invoice := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "invoice"}}
	invoice.Spec.Access.Auth.Mode = "oidc"
	invoice.Spec.Access.AppTools = []cellv1.AppTools{{App: "journal", Groups: []string{"team"}}}
	board := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board"}}
	board.Spec.Access.Auth.Mode = "oidc"
	// A self-grant stored before the CRD refused it gives nothing (#608).
	board.Spec.Access.AppTools = []cellv1.AppTools{{App: "notes"}, {App: "board"}}
	apps := []cellv1.App{
		notes, invoice, board,
		mcpApp("journal", "http://journal.app-journal.svc.cluster.local:5230/mcp", "team", hostile),
		mcpApp("pending", ""), // not up yet
		leaving, plain,
	}
	out, err := gatewayConfig(cell.Config{Domain: "cell.test"}, apps)
	if err != nil {
		t.Fatal(err)
	}
	var conf struct {
		Config struct {
			Logging struct{ Format string }
		}
		FrontendPolicies struct {
			AccessLog struct{ Add map[string]string } `json:"accessLog"`
		} `json:"frontendPolicies"`
		Gateways map[string]struct{ Port int }
		Routes   []struct {
			Gateways []string
			Matches  []struct {
				Path struct{ Exact, PathPrefix string }
			}
			Backends []struct {
				MCP struct {
					StatefulMode, FailureMode, PrefixMode string
					Targets                               []struct {
						Name string
						MCP  struct{ Host string }
						Pol  struct {
							BackendAuth struct {
								Passthrough        *struct{}
								OAuthTokenExchange *struct {
									Host, Path string
									ClientAuth struct {
										ClientID     string
										ClientSecret struct{ File string }
										Method       string
									}
									Audiences    []string
									SubjectToken struct {
										Source struct{ Expression string }
									}
								} `json:"oauthTokenExchange"`
							}
							RequestHeaderModifier struct{ Remove []string }
						} `json:"policies"`
					}
				}
			}
			Policies struct {
				MCPAuthentication struct {
					Mode, Issuer, ClientID string
					Audiences              []string
					JWKS                   struct{ URL string }
					Provider               struct{ Keycloak *struct{} }
					ResourceMetadata       struct {
						Resource               string
						AuthorizationServers   []string
						ScopesSupported        []string
						BearerMethodsSupported []string
					}
				} `json:"mcpAuthentication"`
				Transformations struct {
					Request struct {
						Set    map[string]string
						Remove []string
					}
				}
				MCPAuthorization struct{ Rules []string } `json:"mcpAuthorization"`
			}
		}
	}
	if err := yaml.UnmarshalStrict([]byte(out), &conf); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Each request a JSON line naming the person whose token called it
	// (E-530).
	if conf.Config.Logging.Format != "json" || conf.FrontendPolicies.AccessLog.Add["cell.user"] != "jwt.preferred_username" || conf.FrontendPolicies.AccessLog.Add["cell.client"] != "jwt.azp" {
		t.Errorf("access log: %s", out)
	}
	if len(conf.Routes) != 6 || conf.Gateways["default"].Port != 3000 {
		t.Fatalf("routes: %s", out)
	}
	// The listener for the API: one route per app, without the token checks.
	if conf.Gateways["agents"].Port != cell.AppToolsPort {
		t.Errorf("gateways: %v", conf.Gateways)
	}
	for i, app := range []string{"journal", "notes"} {
		r := conf.Routes[i]
		if !slices.Equal(r.Gateways, []string{"agents"}) || r.Matches[0].Path.Exact != "/apps/"+app+"/mcp" ||
			len(r.Backends[0].MCP.Targets) != 1 || r.Backends[0].MCP.Targets[0].Name != app || r.Policies.MCPAuthentication.Mode != "" ||
			r.Backends[0].MCP.StatefulMode != "stateless" || r.Backends[0].MCP.PrefixMode != "conditional" {
			t.Errorf("route for %s: %+v", app, r)
		}
		// The API sends the person's token or key for the app; the gateway
		// passes it on untouched and exchanges nothing (E-535).
		if pol := r.Backends[0].MCP.Targets[0].Pol; pol.BackendAuth.OAuthTokenExchange != nil || len(pol.RequestHeaderModifier.Remove) != 0 {
			t.Errorf("agents' target %s: %+v", app, pol)
		}
	}
	// A person's assistant gets one server, the API, with the names it gives
	// its tools (E-1204), and the OAuth metadata to find the login by. The
	// apps' own way in has a target per app that another one uses.
	theirs, between := conf.Routes[2], conf.Routes[3]
	for i, r := range []*struct {
		paths, targets []string
		prefix, fail   string
	}{
		{[]string{"/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"},
			[]string{"cell-api=http://cell-api.cell-system.svc.cluster.local:80/v0/mcp"}, "conditional", ""},
		{[]string{"/mcp/apps"}, []string{"journal=http://journal.app-journal.svc.cluster.local:5230/mcp", "notes=http://notes.app-notes.svc.cluster.local:5230/mcp"}, "always", "failOpen"},
		// Each alone too, so an app that speaks only an older MCP does not
		// hold the others to it (E-1157).
		{[]string{"/mcp/apps/journal"}, []string{"journal=http://journal.app-journal.svc.cluster.local:5230/mcp"}, "always", ""},
		{[]string{"/mcp/apps/notes"}, []string{"notes=http://notes.app-notes.svc.cluster.local:5230/mcp"}, "always", ""},
	} {
		got := conf.Routes[2+i]
		var paths, targets []string
		for _, m := range got.Matches {
			paths = append(paths, m.Path.Exact+m.Path.PathPrefix)
		}
		b := got.Backends[0].MCP
		for _, tg := range b.Targets {
			targets = append(targets, tg.Name+"="+tg.MCP.Host)
		}
		if !slices.Equal(got.Gateways, []string{"default"}) || !slices.Equal(paths, r.paths) || !slices.Equal(targets, r.targets) ||
			b.StatefulMode != "stateless" || b.PrefixMode != r.prefix || b.FailureMode != r.fail {
			t.Errorf("way in %v to %v: %+v", paths, targets, b)
		}
	}
	// The API gets the person's token back, no app does.
	if theirs.Backends[0].MCP.Targets[0].Pol.BackendAuth.Passthrough == nil {
		t.Error("the API does not get the person's token")
	}
	for _, tg := range between.Backends[0].MCP.Targets {
		if tg.Pol.BackendAuth.Passthrough != nil {
			t.Errorf("target %s gets the token", tg.Name)
		}
		// notes checks a token of its own: the gateway's client exchanges
		// the person's for one whose aud is notes alone (E-445).
		if tg.Name == "notes" {
			ex := tg.Pol.BackendAuth.OAuthTokenExchange
			if ex == nil || ex.Host != "keycloak.cell-system.svc.cluster.local:8080" || ex.Path != "/realms/cell/protocol/openid-connect/token" ||
				ex.ClientAuth.ClientID != "cell-mcp" || ex.ClientAuth.ClientSecret.File != "/secrets/client-secret" || ex.ClientAuth.Method != "clientSecretBasic" ||
				!slices.Equal(ex.Audiences, []string{"notes"}) || ex.SubjectToken.Source.Expression != "jwt.rawToken.unredacted()" ||
				tg.Pol.RequestHeaderModifier.Remove != nil {
				t.Errorf("target notes: %+v", tg.Pol)
			}
			continue
		}
		if tg.Pol.BackendAuth.OAuthTokenExchange != nil {
			t.Errorf("target %s exchanges the token", tg.Name)
		}
		if !slices.Equal(tg.Pol.RequestHeaderModifier.Remove, []string{"authorization"}) {
			t.Errorf("target %s keeps the token: %+v", tg.Name, tg.Pol)
		}
	}
	// An app's own way is the shared one without the others: the same token
	// for it, the same rule.
	alone := map[string][]string{}
	for i, app := range []string{"journal", "notes"} {
		own := conf.Routes[4+i]
		if !reflect.DeepEqual(own.Backends[0].MCP.Targets[0], between.Backends[0].MCP.Targets[i]) {
			t.Errorf("%s alone: %+v", app, own.Backends[0].MCP.Targets[0])
		}
		alone[app] = own.Policies.MCPAuthorization.Rules
	}
	issuer, jwks := "https://auth.cell.test/realms/cell", "http://keycloak.cell-system.svc.cluster.local:8080/realms/cell/protocol/openid-connect/certs"
	for _, route := range []int{2, 3, 4, 5} {
		route := conf.Routes[route]
		// The login check is the route's only token check: the gateway turns
		// it into a jwtAuth, which a jwtAuth of the route's own would replace
		// (the strict decode above refuses one).
		login := route.Policies.MCPAuthentication
		if login.Mode != "strict" || login.Issuer != issuer || !slices.Equal(login.Audiences, []string{"cell-mcp"}) || login.JWKS.URL != jwks ||
			login.Provider.Keycloak == nil || login.ClientID != "cell-mcp" || login.ResourceMetadata.Resource != "https://mcp.cell.test/mcp" ||
			!slices.Equal(login.ResourceMetadata.AuthorizationServers, []string{issuer}) ||
			!slices.Contains(login.ResourceMetadata.ScopesSupported, "profile") {
			t.Errorf("mcpAuthentication: %+v", login)
		}

		// Headers of the login proxy come from the token, never the client.
		tr := route.Policies.Transformations.Request
		if len(tr.Set) != 1 || tr.Set["x-auth-request-preferred-username"] != "jwt.preferred_username" ||
			slices.Contains(tr.Remove, "x-auth-request-preferred-username") || !slices.Contains(tr.Remove, "x-auth-request-user") ||
			!slices.Contains(tr.Remove, "x_auth_request_preferred_username") || !slices.Contains(tr.Remove, "x_auth_request_groups") {
			t.Errorf("transformations: %+v", tr)
		}
	}

	// The rules as the gateway runs them: any rule that holds allows.
	env, err := cel.NewEnv(cel.Variable("mcp", cel.DynType), cel.Variable("jwt", cel.DynType))
	if err != nil {
		t.Fatal(err)
	}
	allowed := func(rules []string, target string, claims map[string]any) bool {
		for _, rule := range rules {
			ast, iss := env.Compile(rule)
			if iss.Err() != nil {
				t.Fatalf("rule %q: %v", rule, iss.Err())
			}
			prg, err := env.Program(ast)
			if err != nil {
				t.Fatal(err)
			}
			v, _, err := prg.Eval(map[string]any{"mcp": map[string]any{"tool": map[string]any{"target": target}}, "jwt": claims})
			if err == nil && v == types.True {
				return true
			}
		}
		return false
	}
	app := keycloak.AppToolsScope + " profile email"
	access := func(client string) map[string]any {
		return map[string]any{client: map[string]any{"roles": []any{"access"}}}
	}
	realm := func(roles ...any) map[string]any { return map[string]any{"roles": roles} }
	for _, c := range []struct {
		target string
		claims map[string]any
		want   bool
	}{
		// A person's own token does not come this way: their assistant asks
		// the API, which knows what they may do in which app (E-1204).
		{"notes", map[string]any{"groups": []any{}}, false},
		{"journal", map[string]any{"azp": "cell-assistant-x", "scope": "openid profile", "resource_access": access("journal")}, false},
		// Someone from outside: only the apps they were let in to (E-939), on
		// whatever way they come.
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{cell.GuestGroup}, "realm_access": realm("cell-guest", "guest-of-board")}, false},
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{cell.GuestGroup}, "realm_access": realm("cell-guest", "guest-of-board", "guest-of-notes")}, true},
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{"team"}, "realm_access": realm("offline_access")}, true},
		// An agent's own token: its tools are the API's (E-143).
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{cell.AgentGroup}}, false},
		// The API's tools: any person, no agent; the API checks the rest.
		{"cell-api", map[string]any{"groups": []any{}}, true},
		{"cell-api", map[string]any{}, true},
		{"cell-api", map[string]any{"groups": []any{cell.AgentGroup}}, false},
		// An app's token: only the apps it was granted, for the grant's
		// groups and their teams, and never the API's tools (E-529).
		{"journal", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/team"}, "resource_access": access("journal")}, true},
		{"journal", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/team/inside"}, "resource_access": access("journal")}, true},
		{"journal", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/steam", "/other/team-x"}, "resource_access": access("journal")}, false},
		{"journal", map[string]any{"azp": "invoice", "scope": app, "resource_access": access("journal")}, false},
		// journal is open to some alone: their tokens carry its access role.
		{"journal", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/team"}}, false},
		{"journal", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/team"}, "groups": []any{"team", hostile}, "resource_access": access("notes")}, false},
		{"notes", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/team"}}, false},
		{"notes", map[string]any{"azp": "board", "scope": app}, true},
		{"journal", map[string]any{"azp": "board", "scope": app, "cell_groups": []any{"/team"}, "resource_access": access("journal")}, false},
		{"journal", map[string]any{"azp": "notes", "scope": app, "cell_groups": []any{"/team"}, "resource_access": access("journal")}, false},
		{"cell-api", map[string]any{"azp": "invoice", "scope": app}, false},
		// An app never gets its own tools through the gateway: it calls
		// itself directly.
		{"board", map[string]any{"azp": "board", "scope": app}, false},
		// An app that is leaving, or gone, is still an app.
		{"notes", map[string]any{"azp": "leaving", "scope": app}, false},
		{"notes", map[string]any{"azp": "gone", "scope": "profile " + keycloak.AppToolsScope}, false},
		{"cell-api", map[string]any{"azp": "cell-assistant-x", "scope": "openid cell-app-toolsx"}, true},
	} {
		rules := between.Policies.MCPAuthorization.Rules
		if c.target == "cell-api" {
			rules = theirs.Policies.MCPAuthorization.Rules
		}
		if got := allowed(rules, c.target, c.claims); got != c.want {
			t.Errorf("%s for %v: allowed %v, want %v", c.target, c.claims, got, c.want)
		}
		for app, rules := range alone {
			if got := allowed(rules, c.target, c.claims); got != (c.want && c.target == app) {
				t.Errorf("%s on the way of %s alone for %v: allowed %v", c.target, app, c.claims, got)
			}
		}
	}
}

// An app whose tools take the key of its admin is not among the tools for
// other apps, since the gateway has no key for it; the API's listener still
// reaches it (E-596).
func TestGatewayLeavesKeyAppsToTheAPI(t *testing.T) {
	// Its own login, or the cell's in front of an API that takes only its
	// own keys (E-610): no token of the person goes to it.
	for _, mode := range []string{"none", "oidc"} {
		t.Run(mode, func(t *testing.T) {
			app := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "insights"}}
			app.Spec.MCP = &cellv1.MCP{Path: "/mcp"}
			app.Spec.Access.Auth = cellv1.Auth{Mode: mode, AdminKey: &cellv1.AdminKey{Scheme: "Bearer"}}
			app.Status.MCPEndpoint = "http://insights.app-insights.svc.cluster.local:3000/mcp"
			user := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board"}}
			user.Spec.Access.AppTools = []cellv1.AppTools{{App: "insights"}}
			out, err := gatewayConfig(cell.Config{Domain: "cell.test"}, []cellv1.App{app, user})
			if err != nil {
				t.Fatal(err)
			}
			var conf struct {
				Routes []struct {
					Gateways []string
					Matches  []struct{ Path struct{ Exact string } }
					Backends []struct {
						MCP struct{ Targets []struct{ Name string } }
					}
				}
			}
			if err := yaml.Unmarshal([]byte(out), &conf); err != nil {
				t.Fatal(err)
			}
			var people, agents []string
			for _, r := range conf.Routes {
				for _, b := range r.Backends {
					for _, tg := range b.MCP.Targets {
						if slices.Equal(r.Gateways, []string{"agents"}) {
							agents = append(agents, tg.Name+" "+r.Matches[0].Path.Exact)
						} else {
							people = append(people, tg.Name)
						}
					}
				}
			}
			if slices.Contains(people, "insights") || !slices.Equal(agents, []string{"insights /apps/insights/mcp"}) {
				t.Errorf("people's targets %v, the API's %v", people, agents)
			}
		})
	}
}
