package controller

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The gateway offers an app's tools to the accounts that may use the
// app, and to no one else, whatever its groups are called.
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
						Name    string
						MCP     struct{ Host string }
						OpenAPI struct {
							Host   string
							Schema struct{ File string }
						} `json:"openapi"`
						Pol struct {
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
	if len(conf.Routes) != 3 || len(conf.Routes[0].Backends) != 1 || conf.Gateways["default"].Port != 3000 ||
		!slices.Equal(conf.Routes[0].Gateways, []string{"default"}) {
		t.Fatalf("routes: %s", out)
	}
	// The MCP endpoint and the OAuth metadata a client finds the login by.
	var paths []string
	for _, m := range conf.Routes[0].Matches {
		paths = append(paths, m.Path.Exact+m.Path.PathPrefix)
	}
	if !slices.Equal(paths, []string{"/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"}) {
		t.Errorf("matches: %v", paths)
	}
	// The listener for the API: one route per app, without the token checks.
	if conf.Gateways["agents"].Port != cell.AppToolsPort {
		t.Errorf("gateways: %v", conf.Gateways)
	}
	for i, app := range []string{"journal", "notes"} {
		r := conf.Routes[i+1]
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
	route := conf.Routes[0]
	backend := route.Backends[0].MCP
	var targets []string
	for _, tg := range backend.Targets {
		targets = append(targets, tg.Name+"="+tg.MCP.Host+tg.OpenAPI.Host)
		// Only the API gets the person's token back.
		if (tg.Pol.BackendAuth.Passthrough != nil) != (tg.Name == "cell-api") {
			t.Errorf("target %s passes the token: %v", tg.Name, tg.Pol.BackendAuth.Passthrough != nil)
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
		if tg.Name != "cell-api" && !slices.Equal(tg.Pol.RequestHeaderModifier.Remove, []string{"authorization"}) {
			t.Errorf("target %s keeps the token: %+v", tg.Name, tg.Pol)
		}
	}
	want := []string{
		"journal=http://journal.app-journal.svc.cluster.local:5230/mcp", "notes=http://notes.app-notes.svc.cluster.local:5230/mcp",
		"cell-api=http://cell-api.cell-system.svc.cluster.local:80",
	}
	if !slices.Equal(targets, want) || backend.Targets[2].OpenAPI.Schema.File != "/config/api.yaml" {
		t.Errorf("targets %v, want %v", targets, want)
	}
	if backend.StatefulMode != "stateless" || backend.FailureMode != "failOpen" || backend.PrefixMode != "always" {
		t.Errorf("backend modes: %+v", backend)
	}
	issuer, jwks := "https://auth.cell.test/realms/cell", "http://keycloak.cell-system.svc.cluster.local:8080/realms/cell/protocol/openid-connect/certs"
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
		!slices.Equal(tr.Remove, []string{"x-auth-request-user", "x-auth-request-email", "x-auth-request-groups"}) {
		t.Errorf("transformations: %+v", tr)
	}

	// The rules as the gateway runs them: any rule that holds allows.
	env, err := cel.NewEnv(cel.Variable("mcp", cel.DynType), cel.Variable("jwt", cel.DynType))
	if err != nil {
		t.Fatal(err)
	}
	allowed := func(target string, claims map[string]any) bool {
		for _, rule := range route.Policies.MCPAuthorization.Rules {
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
		{"notes", map[string]any{"groups": []any{}}, true},
		// No groups claim: an account without groups. An agent's token
		// always names its group.
		{"notes", map[string]any{}, true},
		// Someone from outside: only the apps they were let in to (E-939), on
		// whatever way they come.
		{"notes", map[string]any{"groups": []any{cell.GuestGroup}}, false},
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{cell.GuestGroup}, "realm_access": realm("cell-guest", "guest-of-board")}, false},
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{cell.GuestGroup}, "realm_access": realm("cell-guest", "guest-of-board", "guest-of-notes")}, true},
		{"notes", map[string]any{"azp": "board", "scope": app, "groups": []any{"team"}, "realm_access": realm("offline_access")}, true},
		// An app open to some: their tokens carry its access role.
		{"journal", map[string]any{"groups": []any{}, "resource_access": access("journal")}, true},
		{"journal", map[string]any{"groups": []any{hostile}}, false},
		{"journal", map[string]any{"groups": []any{"team"}, "resource_access": access("notes")}, false},
		{"journal", map[string]any{"groups": []any{}}, false},
		{"journal", map[string]any{"resource_access": access("journal")}, true},
		{"pending", map[string]any{"groups": []any{"team"}}, false},
		{"plain", map[string]any{"groups": []any{"team"}}, false},
		// An agent's own token: its tools are the API's (E-143).
		{"notes", map[string]any{"groups": []any{cell.AgentGroup}}, false},
		{"journal", map[string]any{"groups": []any{cell.AgentGroup}, "resource_access": access("journal")}, false},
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
		{"journal", map[string]any{"azp": "invoice", "scope": app, "cell_groups": []any{"/team"}}, false},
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
		// An assistant, as before.
		{"journal", map[string]any{"azp": "cell-assistant-x", "scope": "openid profile", "resource_access": access("journal")}, true},
		{"cell-api", map[string]any{"azp": "cell-assistant-x", "scope": "openid cell-app-toolsx"}, true},
	} {
		if got := allowed(c.target, c.claims); got != c.want {
			t.Errorf("%s for %v: allowed %v, want %v", c.target, c.claims, got, c.want)
		}
	}
}

// The API's tools are the operations the contract opens to assistants,
// in a form the gateway can turn into tools.
func TestAssistantContract(t *testing.T) {
	out, err := assistantContract()
	if err != nil {
		t.Fatal(err)
	}
	var doc, full struct {
		Servers    []any
		Paths      map[string]map[string]any
		Components struct{ Parameters map[string]map[string]any }
	}
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(apidoc.OpenAPI, &full); err != nil {
		t.Fatal(err)
	}
	if doc.Servers != nil {
		t.Errorf("servers left: %v", doc.Servers)
	}
	ids := func(d map[string]map[string]any, keep func(op map[string]any) bool) []string {
		var ids []string
		for _, item := range d {
			for method, v := range item {
				if op, ok := v.(map[string]any); ok && method != "parameters" && keep(op) {
					id, _ := op["operationId"].(string)
					ids = append(ids, id)
				}
			}
		}
		slices.Sort(ids)
		return ids
	}
	// A tool sends JSON: an operation that takes a file is no tool.
	marked := func(op map[string]any) bool { return op["x-assistant"] == true && !takesFile(op) }
	got := ids(doc.Paths, func(map[string]any) bool { return true })
	if want := ids(full.Paths, marked); len(want) == 0 || !slices.Equal(got, want) || slices.Contains(got, "") || slices.Contains(got, "uploadDeploy") {
		t.Errorf("operations %v, want %v", got, want)
	}
	// The gateway resolves parameter refs and schema refs inside the
	// input, and takes no cookies.
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if ref, ok := v["$ref"].(string); ok {
				if name, ok := strings.CutPrefix(ref, "#/components/parameters/"); ok {
					walk(full.Components.Parameters[name])
				} else if !strings.HasPrefix(ref, "#/components/schemas/") {
					t.Errorf("input ref %s", ref)
				}
			}
			if v["in"] == "cookie" {
				t.Errorf("cookie parameter %v", v["name"])
			}
			for _, e := range v {
				walk(e)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	for _, item := range doc.Paths {
		walk(item["parameters"])
		for _, v := range item {
			if op, ok := v.(map[string]any); ok {
				walk(op["parameters"])
				walk(op["requestBody"])
			}
		}
	}
}

// YAML reads an unquoted off, on, yes or no as true or false: the gateway
// refuses the contract then and does not start.
func TestAssistantContractWords(t *testing.T) {
	var doc any
	if err := yaml.Unmarshal(apidoc.OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, e := range v {
				if k == "true" || k == "false" {
					t.Errorf("%s: a name YAML reads as %s, quote it", path, k)
				}
				walk(path+"/"+k, e)
			}
		case []any:
			for _, e := range v {
				if _, ok := e.(bool); ok && (strings.HasSuffix(path, "/required") || strings.HasSuffix(path, "/enum")) {
					t.Errorf("%s: a word YAML reads as %v, quote it", path, e)
				}
				walk(path, e)
			}
		}
	}
	walk("", doc)
}

// An app whose tools take the key of its admin is not in people's tool
// list, which has no key for it; the API's listener still reaches it
// (E-596).
func TestGatewayLeavesKeyAppsToTheAPI(t *testing.T) {
	// Its own login, or the cell's in front of an API that takes only its
	// own keys (E-610): no token of the person goes to it.
	for _, mode := range []string{"none", "oidc"} {
		t.Run(mode, func(t *testing.T) {
			app := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "insights"}}
			app.Spec.MCP = &cellv1.MCP{Path: "/mcp"}
			app.Spec.Access.Auth = cellv1.Auth{Mode: mode, AdminKey: &cellv1.AdminKey{Scheme: "Bearer"}}
			app.Status.MCPEndpoint = "http://insights.app-insights.svc.cluster.local:3000/mcp"
			out, err := gatewayConfig(cell.Config{Domain: "cell.test"}, []cellv1.App{app})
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
