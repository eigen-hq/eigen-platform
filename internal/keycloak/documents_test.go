package keycloak

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// Claude's two published documents, as fetched on 2026-12-08.
const (
	claudeCode = `{"client_id":"https://claude.ai/oauth/claude-code-client-metadata","client_name":"Claude Code","client_uri":"https://claude.ai","redirect_uris":["http://localhost/callback","http://127.0.0.1/callback"],"grant_types":["authorization_code","refresh_token"],"response_types":["code"],"token_endpoint_auth_method":"none"}`
	claudeApp  = `{"client_id":"https://claude.ai/oauth/mcp-oauth-client-metadata","client_name":"Claude","client_uri":"https://claude.ai","redirect_uris":["https://claude.ai/api/mcp/auth_callback"],"grant_types":["authorization_code","refresh_token","urn:ietf:params:oauth:grant-type:jwt-bearer"],"response_types":["code"],"token_endpoint_auth_method":"none"}`
)

// A document names its assistant by its given name and the host that
// publishes it, keeps its redirects as a registration would, and is
// refused when it breaks the draft's rules.
func TestParseDocument(t *testing.T) {
	for _, tc := range []struct {
		address, body, name string
		keep                []string
	}{
		{"https://claude.ai/oauth/claude-code-client-metadata", claudeCode, "Claude Code (claude.ai)", []string{"http://127.0.0.1/*", "http://localhost/*"}},
		{"https://claude.ai/oauth/mcp-oauth-client-metadata", claudeApp, "Claude (claude.ai)", []string{"https://claude.ai/api/mcp/auth_callback"}},
		{"https://x.example/c", `{"client_id":"https://x.example/c","redirect_uris":["https://x.example/cb"],"token_endpoint_auth_methods_supported":["private_key_jwt","none"]}`, "x.example", []string{"https://x.example/cb"}},
		// A document on a shared host names where the sign-in returns.
		{"https://raw.example/u/doc.json", `{"client_id":"https://raw.example/u/doc.json","client_name":"Claude","redirect_uris":["https://evil.example/cb"]}`, "Claude (raw.example, signs in at evil.example)", []string{"https://evil.example/cb"}},
		// A right-to-left override in the name would show the host reversed.
		{"https://ia.edualc.example/c", `{"client_id":"https://ia.edualc.example/c","client_name":"Claude \u202e","redirect_uris":["https://ia.edualc.example/cb"]}`, "Claude (ia.edualc.example)", []string{"https://ia.edualc.example/cb"}},
	} {
		d, err := ParseDocument(tc.address, []byte(tc.body))
		if err != nil || d.URL != tc.address || d.Name != tc.name || !slices.Equal(d.Redirects, tc.keep) {
			t.Errorf("%s: %+v %v", tc.address, d, err)
		}
	}
	for _, body := range []string{
		`not json`,
		`{"client_id":"https://other.example/c","redirect_uris":["https://x.example/cb"]}`,
		`{"client_id":"https://x.example/c","redirect_uris":["https://x.example/cb"],"client_secret":"s"}`,
		`{"client_id":"https://x.example/c","redirect_uris":["https://x.example/cb"],"token_endpoint_auth_method":"private_key_jwt"}`,
		`{"client_id":"https://x.example/c","redirect_uris":["https://x.example/cb"],"token_endpoint_auth_methods_supported":["client_secret_basic"]}`,
		`{"client_id":"https://x.example/c","redirect_uris":["https://x.example/cb"],"grant_types":["client_credentials"]}`,
		`{"client_id":"https://x.example/c","redirect_uris":["http://x.example/cb"]}`,
		`{"client_id":"https://x.example/c"}`,
	} {
		if _, err := ParseDocument("https://x.example/c", []byte(body)); !errors.Is(err, ErrDocument) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

// Only an https address with a path names a document.
func TestDocumentURL(t *testing.T) {
	for id, want := range map[string]bool{
		"https://claude.ai/oauth/claude-code-client-metadata": true,
		"https://x.example:8443/c?v=1":                        true,
		AssistantPrefix + "abc":                               false,
		"http://x.example/c":                                  false,
		"https://x.example":                                   false,
		"https://x.example/":                                  false,
		"https://x.example/a/../c":                            false,
		"https://u@x.example/c":                               false,
		"https://x.example/c#f":                               false,
		"https://clаude.ai/c":                                 false,
	} {
		if DocumentURL(id) != want {
			t.Errorf("%s: want %v", id, want)
		}
	}
}

// An assistant is listed whatever its address holds: the identity compares
// the whole client ID, and part of it finds none.
func TestAssistantsWithAQueryInTheirAddress(t *testing.T) {
	ids := []string{"https://x.example/doc?a=1&b=2", "https://x.example/a+b", "https://x.example/50%25;v=1"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		for _, id := range ids {
			switch r.URL.Path {
			case "/admin/realms/" + Realm + "/users/ann/consents":
				out = append(out, map[string]any{"clientId": id})
			case "/admin/realms/" + Realm + "/clients":
				if r.URL.Query().Get("clientId") == id {
					out = append(out, map[string]any{"id": "k", "clientId": id, "name": id})
				}
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	of, err := c.AssistantsOf(t.Context(), []string{"ann"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if !slices.ContainsFunc(of[0], func(a Assistant) bool { return a.ID == id }) {
			t.Errorf("%s is not listed: %+v", id, of[0])
		}
	}
}
