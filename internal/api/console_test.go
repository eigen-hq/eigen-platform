package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

func TestLogin(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Company}, Data: map[string]string{"name": "Bakery"}})
	if code, _ := h.do("GET", "/v0/login", "", nil); code != http.StatusNotFound {
		t.Errorf("without a login: %d", code)
	}
	h.server.Login = &Login{Issuer: "https://auth.x/application/o/cell-console/", AuthorizationEndpoint: "https://auth.x/application/o/authorize/",
		TokenEndpoint: "https://auth.x/application/o/token/", EndSessionEndpoint: "https://auth.x/application/o/cell-console/end-session/",
		ClientID: "cell-console", RedirectURI: "https://console.x/", Scope: "openid profile email"}
	if code, body := h.do("GET", "/v0/login", "", nil); code != http.StatusOK || field(body, "clientId") != "cell-console" || field(body, "company") != "Bakery" {
		t.Errorf("login: %d %v", code, body)
	}
	// Nobody is sent to a sign-in that is away (E-1056).
	h.server.Identity.(*fakeIdentity).away = keycloak.ErrAway
	if code, body := h.do("GET", "/v0/login", "", nil); code != http.StatusServiceUnavailable || field(body, "code") != codeSignInAway {
		t.Errorf("login while the identity is away: %d %v", code, body)
	}
	h.server.Identity.(*fakeIdentity).away = nil
	// The start page signs in with a client of its own (E-981).
	h.server.Console = &Console{Host: "console.x", Start: &StartPage{Host: "start.x"}}
	for host, want := range map[string]string{"start.x": "cell-start https://start.x/", "console.x": "cell-console https://console.x/"} {
		req, _ := http.NewRequest("GET", h.srv.URL+"/v0/login", nil)
		req.Host = host
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var l Login
		err = json.NewDecoder(resp.Body).Decode(&l)
		_ = resp.Body.Close()
		if got := l.ClientID + " " + l.RedirectURI; err != nil || got != want || l.Issuer != h.server.Login.Issuer {
			t.Errorf("login on %s: %s %v", host, got, err)
		}
	}
}

// The console host serves the console's files, but every /v0/ path stays
// the API's; the API host never serves the console.
func TestConsole(t *testing.T) {
	h := newHarness(t)
	h.server.Console = &Console{Host: "console.x", MCPHost: "mcp.x", AuthOrigin: "https://auth.x", Files: fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html>console")},
		"assets/app-1a2b.js":    {Data: []byte("app()")},
		"assets/app-1a2b.js.br": {Data: []byte("in brotli")},
		"favicon.ico":           {Data: []byte("icon")},
	}, Start: &StartPage{Host: "start.x", Files: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>start")}, "sw.js": {Data: []byte("push()")}, "manifest.webmanifest": {Data: []byte("{}")}}}}
	get := func(host, path, token string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", h.srv.URL+path, nil)
		req.Host = host
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(resp.Body)
		return resp, string(data)
	}
	for _, path := range []string{"/", "/apps/notes"} {
		resp, body := get("console.x:443", path, "")
		if resp.StatusCode != 200 || body != "<!doctype html>console" || resp.Header.Get("Cache-Control") != "no-cache" ||
			!strings.HasPrefix(resp.Header.Get("Strict-Transport-Security"), "max-age=") ||
			!strings.Contains(resp.Header.Get("Content-Security-Policy"), "connect-src 'self' https://auth.x;") {
			t.Errorf("console %s: %d %q %v", path, resp.StatusCode, body, resp.Header)
		}
	}
	// In the person's language, once the build made it (E-1130): what they
	// chose, before that what their browser reads.
	h.server.Console.Files.(fstest.MapFS)["index.de.html"] = &fstest.MapFile{Data: []byte("<!doctype html>Konsole")}
	tag := ""
	for _, c := range []struct{ cookie, reads, want string }{{"", "de-AT,de;q=0.9,en;q=0.5", "Konsole"}, {"en", "de", "console"}, {"de", "en", "Konsole"}, {"fr", "fr, en;q=0.8", "console"}, {"de", "", "Konsole"}} {
		req, _ := http.NewRequest("GET", h.srv.URL+"/apps", nil)
		req.Host = "console.x"
		req.Header.Set("Accept-Language", c.reads)
		if c.cookie != "" {
			req.AddCookie(&http.Cookie{Name: "cell_lang", Value: c.cookie})
		}
		req.Header.Set("If-None-Match", tag)
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		// The browser has the page of the one before, in the other language.
		if resp.StatusCode != 200 || string(data) != "<!doctype html>"+c.want || resp.Header.Get("Vary") != "Cookie, Accept-Language" || resp.Header.Get("ETag") == tag {
			t.Errorf("%+v: %d %q %v", c, resp.StatusCode, data, resp.Header)
		}
		tag = resp.Header.Get("ETag")
	}
	if resp, body := get("console.x", "/assets/app-1a2b.js", ""); body != "app()" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %q %v", body, resp.Header)
	}
	// In brotli, as the build left it, where the browser takes it (E-593).
	req, _ := http.NewRequest("GET", h.srv.URL+"/assets/app-1a2b.js", nil)
	req.Host = "console.x"
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(data) != "in brotli" || resp.Header.Get("Content-Encoding") != "br" || resp.Header.Get("Vary") != "Accept-Encoding" ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset in brotli: %q %v", data, resp.Header)
	}
	if resp, _ := get("console.x", "/assets/app-old.js", ""); resp.StatusCode != 404 {
		t.Errorf("missing asset: %d", resp.StatusCode)
	}
	if _, body := get("console.x", "/v0/whoami", "admin"); !strings.Contains(body, `"username":"admin-user"`) {
		t.Errorf("API on the console host: %q", body)
	}
	if resp, body := get("console.x", "/v0/nothing", "admin"); resp.StatusCode != 404 || !strings.Contains(body, "nothing at this address") {
		t.Errorf("unknown API path on the console host: %d %q", resp.StatusCode, body)
	}
	// The start page on its own host (E-981), the same way.
	if resp, body := get("start.x", "/", ""); body != "<!doctype html>start" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "connect-src 'self' https://auth.x;") {
		t.Errorf("start page: %q %v", body, resp.Header)
	}
	if _, body := get("start.x", "/v0/whoami", "admin"); !strings.Contains(body, `"username":"admin-user"`) {
		t.Errorf("API on the start page's host: %q", body)
	}
	// What makes it an app on a phone that messages reach (E-1140): a browser
	// takes both only by their type, and looks for a newer one each time.
	for path, kind := range map[string]string{"/sw.js": "text/javascript", "/manifest.webmanifest": "application/manifest+json"} {
		if resp, _ := get("start.x", path, ""); !strings.HasPrefix(resp.Header.Get("Content-Type"), kind) || resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s of the start page: %v", path, resp.Header)
		}
	}
	if resp, body := get("api.x", "/", ""); resp.StatusCode != 404 || strings.Contains(body, "console") {
		t.Errorf("API host: %d %q", resp.StatusCode, body)
	}
	// The MCP host: the cell's icon for assistants, the bare address leads to
	// the page that connects one, nothing else of the console.
	if _, body := get("mcp.x", "/favicon.ico", ""); body != "icon" {
		t.Errorf("icon on the MCP host: %q", body)
	}
	h.srv.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if resp, _ := get("mcp.x", "/", ""); resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://console.x/assistant" {
		t.Errorf("bare MCP address: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, body := get("mcp.x", "/apps/notes", ""); resp.StatusCode != 404 || strings.Contains(body, "console") {
		t.Errorf("console page on the MCP host: %d %q", resp.StatusCode, body)
	}
}
