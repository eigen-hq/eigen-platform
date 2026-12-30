package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The command signs in with its own client, comes from the cell itself, and
// the page that shows a code shows nothing else (E-1890, E-1891).
func TestCommand(t *testing.T) {
	h := newHarness(t)
	h.server.APIHost, h.server.CommandDir = "api.example.com", t.TempDir()
	h.server.Login = &Login{Issuer: "https://auth.example.com/", ClientID: "cell-console", RedirectURI: "https://console.example.com/"}
	if err := os.WriteFile(filepath.Join(h.server.CommandDir, "linux-amd64"), []byte("a program"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := h.server.Handler()
	get := func(path, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "api.example.com"
		r.Header.Set("Accept", "text/html")
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	if w := get("/v0/login?client=cli", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"clientId":"cell-cli"`) || !strings.Contains(w.Body.String(), `"redirectUri":"https://api.example.com/v0/login/code"`) {
		t.Errorf("sign-in of the command: %d %s", w.Code, w.Body)
	}
	if w := get("/v0/login", ""); !strings.Contains(w.Body.String(), `"clientId":"cell-console"`) {
		t.Errorf("the console's own sign-in: %s", w.Body)
	}
	if w := get("/v0/login?client=evil", ""); w.Code != 400 {
		t.Errorf("another client: %d", w.Code)
	}

	const code = "0f8a.7c61-aaaa-bbbb"
	w := get("/v0/login/code?code="+code, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), code) || w.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("the page with the code: %d %v %s", w.Code, w.Header(), w.Body)
	}
	for _, bad := range []string{"", "?error=access_denied", "?code=%3Cscript%3Ealert(1)%3C/script%3E", "?code=call+this+number+now"} {
		if w := get("/v0/login/code"+bad, ""); w.Code != 400 || strings.Contains(w.Body.String(), "alert") || strings.Contains(w.Body.String(), "number") {
			t.Errorf("%q: %d %s", bad, w.Code, w.Body)
		}
	}

	w = get("/v0/cli/linux/amd64", "")
	tag := w.Header().Get("ETag")
	if w.Code != 200 || w.Body.String() != "a program" || tag == "" {
		t.Errorf("the program: %d %q %s", w.Code, tag, w.Body)
	}
	if w := get("/v0/cli/linux/amd64", tag); w.Code != http.StatusNotModified {
		t.Errorf("the same program again: %d", w.Code)
	}
	for _, none := range []string{"windows/amd64", "linux/..%2Fsecret", "linux/386"} {
		if w := get("/v0/cli/"+none, ""); w.Code != 404 {
			t.Errorf("%s: %d", none, w.Code)
		}
	}
	if w := get("/v0/cli/install.sh", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "https://api.example.com/v0/cli/$os/$arch") || !strings.Contains(w.Body.String(), "login example.com") {
		t.Errorf("install.sh: %d %s", w.Code, w.Body)
	}
	if w := get("/openapi.json", ""); w.Code != 200 || !strings.HasPrefix(strings.TrimSpace(w.Body.String()), "{") {
		t.Errorf("openapi.json: %d", w.Code)
	}
}
