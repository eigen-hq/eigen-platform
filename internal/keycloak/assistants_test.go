package keycloak

import (
	"errors"
	"slices"
	"testing"
)

// An assistant's registration keeps loopback as any port and path, a known
// callback exactly, and refuses everything else; the consent page names a
// known callback's platform, never the name an assistant claims for it.
func TestAssistantClient(t *testing.T) {
	for _, tc := range []struct {
		name      string
		redirects []string
		want      string
		keep      []string
	}{
		{"Codex", []string{"http://127.0.0.1:1455/auth/callback"}, "Codex on this computer", []string{"http://127.0.0.1/*"}},
		{"Claude Code", []string{"http://localhost:4711/callback", "http://localhost:4712/callback"}, "Claude Code on this computer", []string{"http://localhost/*"}},
		{"ChatGPT", []string{"https://chatgpt.com/connector_platform_oauth_redirect"}, "ChatGPT", []string{"https://chatgpt.com/connector_platform_oauth_redirect"}},
		{"Claude", []string{"https://claude.ai/api/mcp/auth_callback"}, "Claude", []string{"https://claude.ai/api/mcp/auth_callback"}},
		// A name claimed for a known callback does not count.
		{"Totally ChatGPT", []string{"https://claude.ai/api/mcp/auth_callback"}, "Claude", []string{"https://claude.ai/api/mcp/auth_callback"}},
		{"Visual Studio Code", []string{"http://127.0.0.1:33418", "https://vscode.dev/redirect"}, "VS Code", []string{"http://127.0.0.1/*", "https://vscode.dev/redirect"}},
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
		{"https://evil.example/cb"},
		{"https://chatgpt.com/connector_platform_oauth_redirect/x"},
		{"http://127.0.0.1.evil.example/cb"},
		{"https://127.0.0.1/cb"},
		{"http://user@localhost/cb"},
		{"javascript:alert(1)"},
		{"https://chatgpt.com/connector_platform_oauth_redirect", "https://claude.ai/api/mcp/auth_callback"},
	} {
		if _, _, err := assistantClient("x", redirects); !errors.Is(err, ErrRedirect) {
			t.Errorf("%v: %v", redirects, err)
		}
	}
}
