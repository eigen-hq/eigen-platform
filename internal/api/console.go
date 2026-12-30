package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The assistant's figures in 3D: a type Go does not know by itself.
func init() { _ = mime.AddExtensionType(".glb", "model/gltf-binary") }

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
	// Company is whose sign-in it is, as its page says too; another
	// company's platform names it so (E-1420).
	Company string `json:"company,omitempty"`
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
	Files   fs.FS // the built console: index.html, index.de.html and assets/
	// AuthOrigin is the identity's origin; the console exchanges its login
	// code there.
	AuthOrigin string
	// Start is the page for everyone who works here (E-981), served the same
	// way on a host of its own; nil without one.
	Start *StartPage
}

// StartPage is where people open their apps, ask the agent and see their
// computer. It is a client of this API like the console, with a login
// client of its own (keycloak.StartClient).
type StartPage struct {
	Host string
	// Assistant is the host of a person's own assistant (E-1710), a second
	// page of the same build: it signs in with the same client. "" without one.
	Assistant string
	Files     fs.FS // index.html, assistant.html and assets/, built in its own repo
}

// getLogin answers each page with its own client. While the identity is away
// it says so instead: a browser sent there now would end on an empty page
// (E-1056).
func (s *Server) getLogin(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	of := r.URL.Query().Get("client")
	if of != "" && of != "cli" {
		return errorf(http.StatusBadRequest, "This kind of program has no sign-in here | Only the command for the terminal names one. | Leave client out, or set it to cli. | raw: client is cli, or left out")
	}
	if s.Login == nil {
		return errorf(http.StatusNotFound, "This cell has no sign-in yet | It was set up without one. | Whoever runs it finds the steps in the installation guide.")
	}
	l, err := s.loginFor(r, awayPatience)
	if err != nil {
		return signInAway(err)
	}
	if of == "cli" {
		l.ClientID, l.RedirectURI = keycloak.CommandClient, "https://"+s.APIHost+CommandCodePath
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

// loginFor is where the people of the page whose host a request reached sign
// in, once the identity answers.
func (s *Server) loginFor(r *http.Request, patience time.Duration) (Login, error) {
	ctx, cancel := context.WithTimeout(r.Context(), patience)
	defer cancel()
	if _, err := cell.Together(ctx, &s.asked, "identity", s.Identity.Discovery); err != nil {
		return Login{}, err
	}
	l := *s.Login
	// Without its name one signs in just the same.
	l.Company, _ = cell.ReadCompany(r.Context(), s.Kube)
	if p := s.start(); p.on(onHost(r)) {
		l.ClientID, l.RedirectURI = keycloak.StartClient, "https://"+onHost(r)+"/"
	}
	return l, nil
}

// pagePatience is how long a page waits for the identity before it leaves
// without saying where to sign in: it asks getLogin then, which waits longer.
const pagePatience = 300 * time.Millisecond

// withLogin puts into a page what getLogin answers (E-1465): it is on its way
// to the sign-in, and back from it, without asking first. It is data, not a
// script, so the page's policy stays as strict as it is.
func (s *Server) withLogin(r *http.Request, page []byte) []byte {
	head, rest, ok := bytes.Cut(page, []byte("</head>"))
	if s.Login == nil || !ok {
		return page
	}
	l, err := s.loginFor(r, pagePatience)
	if err != nil {
		return page
	}
	data, err := json.Marshal(l) // writes < and > as \u003c and \u003e, so nothing in it ends the element
	if err != nil {
		return page
	}
	return slices.Concat(head, []byte(`<script type="application/json" id="cell-login">`), data, []byte("</script></head>"), rest)
}

// start is the start page, nil when the cell serves none.
func (s *Server) start() *StartPage {
	if s.Console == nil {
		return nil
	}
	return s.Console.Start
}

// on reports whether a host is one of the page's.
func (p *StartPage) on(host string) bool {
	return p != nil && host != "" && (host == p.Host || host == p.Assistant)
}

// assistantAt is the address of the page of a person's own assistant, "" when
// the cell serves none.
func (s *Server) assistantAt() string {
	if p := s.start(); p != nil && p.Assistant != "" {
		return "https://" + p.Assistant
	}
	return ""
}

// onHost is the host a request reached.
func onHost(r *http.Request) string {
	host, _, _ := strings.Cut(r.Host, ":")
	return host
}

// pageFiles are the files of the page whose host a request reached, the
// console's or the start page's; nil on any other host and for the API.
func (s *Server) pageFiles(r *http.Request) fs.FS {
	host := onHost(r)
	switch p := s.start(); {
	case s.Console == nil || strings.HasPrefix(r.URL.Path, "/v0/"):
		return nil
	case host == s.Console.Host:
		return s.Console.Files
	case p.on(host):
		return p.Files
	}
	return nil
}

// mcpHostFiles are the console's icons the MCP host serves as well.
var mcpHostFiles = map[string]bool{"/favicon.ico": true, "/favicon.svg": true, "/apple-touch-icon.png": true}

// onMCPHost reports whether a request reached the API on the MCP host: the
// ingress sends it only the icons and the bare address.
func (s *Server) onMCPHost(r *http.Request) bool {
	return s.Console != nil && s.Console.MCPHost != "" && onHost(r) == s.Console.MCPHost
}

// serveMCPHost serves the cell's icons on the MCP host, and sends the bare
// address to the page that connects an assistant.
func (s *Server) serveMCPHost(w http.ResponseWriter, r *http.Request) {
	switch {
	case mcpHostFiles[r.URL.Path]:
		s.servePage(w, r, s.Console.Files)
	case r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		http.Redirect(w, r, "https://"+s.Console.Host+"/assistant", http.StatusFound)
	default:
		writeError(w, errorf(http.StatusNotFound, "There is nothing at this address | It may be old or mistyped. | Go back and start from the overview. | raw: %s %s", r.Method, r.URL.Path))
	}
}

// pageIn is the page of files in the language of who asks (E-1130), where the
// build made one of its own: as the cookie says that the platform's pages
// share once they know the person (console/src/lib/languages.ts), before that
// as the browser does.
func (s *Server) pageIn(r *http.Request, files fs.FS) string {
	if p := s.start(); p != nil && p.Assistant != "" && onHost(r) == p.Assistant {
		return "assistant.html"
	}
	reads := cell.LanguageOf(r.Header.Get("Accept-Language"))
	if c, err := r.Cookie("cell_lang"); err == nil && slices.Contains(cell.Languages, c.Value) {
		reads = c.Value
	}
	if name := "index." + reads + ".html"; reads != "" {
		if _, err := fs.Stat(files, name); err == nil {
			return name
		}
	}
	return "index.html"
}

// servePage serves a file of the console or the start page, or index.html
// for any other path (both route in the browser).
func (s *Server) servePage(w http.ResponseWriter, r *http.Request, files fs.FS) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, errorf(http.StatusMethodNotAllowed, "this address only serves files"))
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self'; "+
		"connect-src 'self' blob: "+s.Console.AuthOrigin+"; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	// The next visit asks for HTTPS by itself, so nobody on the way can answer
	// the first request of it in the cell's name (E-1074).
	h.Set("Strict-Transport-Security", "max-age=31536000")
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if st, err := fs.Stat(files, name); name == "" || err != nil || st.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			// A tab from before a deploy asks for an old file: no page instead.
			http.NotFound(w, r)
			return
		}
		name = s.pageIn(r, files)
		page, err := fs.ReadFile(files, name)
		if err != nil {
			writeError(w, unexpected(err))
			return
		}
		page = s.withLogin(r, page)
		// Not the time of the file: a page in another language may be older.
		h.Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(page)))
		h.Set("Vary", "Cookie, Accept-Language")
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(page))
		return
	}
	if strings.HasPrefix(name, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // file names carry a content hash
		// The build left it in brotli beside it (console/vite.config.ts).
		if _, err := fs.Stat(files, name+".br"); err == nil && accepts(r, "br") && r.Header.Get("Range") == "" {
			h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
			h.Set("Content-Encoding", "br")
			h.Add("Vary", "Accept-Encoding")
			name += ".br"
		}
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	if path.Ext(name) == ".webmanifest" { // no type Go knows by itself
		h.Set("Content-Type", "application/manifest+json")
	}
	http.ServeFileFS(w, r, files, name)
}
