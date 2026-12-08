package keycloak

import (
	"errors"
	"slices"
	"testing"
)

// An assistant's registration keeps loopback as any port and path, any
// other address exactly; the consent page names a web callback by its host,
// never by the name an assistant claims, and an assistant on the person's
// computer by the name it gave.
func TestAssistantClient(t *testing.T) {
	for _, tc := range []struct {
		name      string
		redirects []string
		want      string
		keep      []string
	}{
		{"Codex", []string{"http://127.0.0.1:1455/auth/callback"}, "Codex on this computer", []string{"http://127.0.0.1/*"}},
		{"Claude Code", []string{"http://localhost:4711/callback", "http://localhost:4712/callback"}, "Claude Code on this computer", []string{"http://localhost/*"}},
		{"ChatGPT", []string{"https://chatgpt.com/connector_platform_oauth_redirect"}, "chatgpt.com", []string{"https://chatgpt.com/connector_platform_oauth_redirect"}},
		// A claimed name does not count for a web callback.
		{"Totally ChatGPT", []string{"https://claude.ai/api/mcp/auth_callback"}, "claude.ai", []string{"https://claude.ai/api/mcp/auth_callback"}},
		{"Langdock", []string{"https://app.langdock.com/api/mcp/7f3a/callback"}, "app.langdock.com", []string{"https://app.langdock.com/api/mcp/7f3a/callback"}},
		{"Claude", []string{"https://claude.com/cb", "https://claude.ai/cb"}, "claude.ai and claude.com", []string{"https://claude.ai/cb", "https://claude.com/cb"}},
		{"Visual Studio Code", []string{"http://127.0.0.1:33418", "https://vscode.dev/redirect"}, "vscode.dev and this computer", []string{"http://127.0.0.1/*", "https://vscode.dev/redirect"}},
		{"Cursor", []string{"cursor://anysphere.cursor-mcp/oauth/callback"}, "Cursor on this computer", []string{"cursor://anysphere.cursor-mcp/oauth/callback"}},
		{"", []string{"http://127.0.0.1:6274/oauth/callback"}, "An assistant on this computer", []string{"http://127.0.0.1/*"}},
		{"${oauthGrantTitle}\n", []string{"http://127.0.0.1:1/cb"}, "oauthGrantTitle on this computer", []string{"http://127.0.0.1/*"}},
	} {
		got, keep, err := assistantClient(tc.name, tc.redirects)
		if err != nil || got != tc.want || !slices.Equal(keep, tc.keep) {
			t.Errorf("%q %v: %q %v %v", tc.name, tc.redirects, got, keep, err)
		}
	}
	for _, redirects := range [][]string{
		nil,
		{"http://evil.example/cb"},
		{"http://127.0.0.1.evil.example/cb"},
		{"https://user@example.com/cb"},
		{"https://example.com/cb#x"},
		{"http://user@localhost/cb"},
		{"javascript:alert(1)"},
		{"file:///etc/passwd"},
		{"/relative/cb"},
	} {
		if _, _, err := assistantClient("x", redirects); !errors.Is(err, ErrRedirect) {
			t.Errorf("%v: %v", redirects, err)
		}
	}
}
