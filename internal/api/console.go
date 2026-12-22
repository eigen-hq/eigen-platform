package api

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// Login tells a client where and how its users log in: an OpenID Connect
// authorization code login with PKCE at the cell's identity. Every
// first-party client (the console today, native apps later) logs in the
// same way with its own client ID.
type Login struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorizationEndpoint"`
	TokenEndpoint         string `json:"tokenEndpoint"`
	EndSessionEndpoint    string `json:"endSessionEndpoint"`
	ClientID              string `json:"clientId"`
	RedirectURI           string `json:"redirectUri"`
	Scope                 string `json:"scope"`
}

// Console is the web console. The API serves it on its own host, so the
// console calls the API on the same origin.
type Console struct {
	Host string
	// MCPHost is the MCP gateway's host (mcp.<domain>). Assistants show the
	// cell by the icon they find there, so it serves the console's icons, and
	// a person who opens the address lands on the page that connects an
	// assistant.
	MCPHost string
	Files   fs.FS // the built console: index.html and assets/
	// AuthOrigin is the identity's origin; the console exchanges its login
	// code there.
	AuthOrigin string
}

func (s *Server) getLogin(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	if s.Login == nil {
		return errorf(http.StatusNotFound, "This cell has no sign-in yet | It was set up without one. | Whoever runs it finds the steps in the installation guide.")
	}
	writeJSON(w, http.StatusOK, s.Login)
	return nil
}

// onConsole reports whether a request is for the console's files.
func (s *Server) onConsole(r *http.Request) bool {
	host, _, _ := strings.Cut(r.Host, ":")
	return s.Console != nil && host == s.Console.Host && !strings.HasPrefix(r.URL.Path, "/v0/")
}

// mcpHostFiles are the console's icons the MCP host serves as well.
var mcpHostFiles = map[string]bool{"/favicon.ico": true, "/favicon.svg": true, "/apple-touch-icon.png": true}

// onMCPHost reports whether a request reached the API on the MCP host: the
// ingress sends it only the icons and the bare address.
func (s *Server) onMCPHost(r *http.Request) bool {
	host, _, _ := strings.Cut(r.Host, ":")
	return s.Console != nil && s.Console.MCPHost != "" && host == s.Console.MCPHost
}

// serveMCPHost serves the cell's icons on the MCP host, and sends the bare
// address to the page that connects an assistant.
func (s *Server) serveMCPHost(w http.ResponseWriter, r *http.Request) {
	switch {
	case mcpHostFiles[r.URL.Path]:
		s.serveConsole(w, r)
	case r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		http.Redirect(w, r, "https://"+s.Console.Host+"/assistant", http.StatusFound)
	default:
		writeError(w, errorf(http.StatusNotFound, "There is nothing at this address | It may be old or mistyped. | Go back and start from the overview. | raw: %s %s", r.Method, r.URL.Path))
	}
}

// serveConsole serves a file of the console, or index.html for any other
// path (the console routes in the browser).
func (s *Server) serveConsole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, errorf(http.StatusMethodNotAllowed, "the console only serves files"))
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self'; "+
		"connect-src 'self' "+s.Console.AuthOrigin+"; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if st, err := fs.Stat(s.Console.Files, name); name == "" || err != nil || st.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			// A tab from before a deploy asks for an old file: no page instead.
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}
	if strings.HasPrefix(name, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // file names carry a content hash
		// The build left it in brotli beside it (console/vite.config.ts).
		if _, err := fs.Stat(s.Console.Files, name+".br"); err == nil && accepts(r, "br") && r.Header.Get("Range") == "" {
			h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
			h.Set("Content-Encoding", "br")
			h.Add("Vary", "Accept-Encoding")
			name += ".br"
		}
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.Console.Files, name)
}
