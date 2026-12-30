package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-platform/api"
	"github.com/eigen-hq/eigen-platform/internal/cli/name"
)

// The command for the terminal (E-1890). The cell hands it out itself, so it
// always fits the cell, and nobody has to trust or reach another server.

// CommandCodePath is the page the sign-in goes to where no browser can open
// (E-1891): it shows the code to type into the terminal.
const CommandCodePath = "/v0/login/code"

// commandSystems are the systems it is built for (Dockerfile).
var commandSystems = []string{"darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64"}

func (s *Server) openapiJSON(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	b, err := api.JSON()
	if err != nil {
		return err
	}
	encode(w, http.StatusOK, json.RawMessage(b))
	return nil
}

var codeForm = regexp.MustCompile(`^[A-Za-z0-9._~-]{16,512}$`)

func (s *Server) showCode(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	code := r.URL.Query().Get("code")
	if !codeForm.MatchString(code) {
		return stopped{Title: "The sign-in did not go through", Text: []string{"Start it again in the terminal."}}.answer(w, r, http.StatusBadRequest)
	}
	return stopped{Title: "Copy this code into your terminal", Code: code,
		// The one way to abuse this page is to have somebody start here
		// from a link and hand the code over.
		Text: []string{"Did you not start this yourself? Then close this page and give the code to nobody: it lets them act as you."}}.answer(w, r, http.StatusOK)
}

func (s *Server) commandInstallScript(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	w.Header().Set("Content-Type", "text/x-shellscript")
	w.Header().Set("Cache-Control", "no-store")
	_, err := io.WriteString(w, strings.NewReplacer("CELL_HOST", s.APIHost, "CELL_DOMAIN", strings.TrimPrefix(s.APIHost, "api."), "CELL_COMMAND", name.Name).Replace(commandScript))
	return err
}

// commandScript puts the command into the person's own programs: no password,
// nothing of the system changes. Read as a whole before it runs, so a
// download cut short does nothing.
const commandScript = `#!/bin/sh
# Installs CELL_COMMAND, the command for your company's platform, for you
# alone: into ~/.local/bin, or into BIN when you set it.
set -eu
main() {
  case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in de*) de=1 ;; *) de= ;; esac
  say() { if [ -n "$de" ]; then echo "$2"; else echo "$1"; fi; }
  case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) say "✗ This works on macOS and Linux." "✗ Das geht unter macOS und Linux." >&2; exit 1 ;; esac
  case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; arm64 | aarch64) arch=arm64 ;; *) say "✗ There is none for this processor." "✗ Für diesen Prozessor gibt es keine Version." >&2; exit 1 ;; esac
  # Rosetta: a shell of the other kind on an Apple processor.
  if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || echo 0)" = 1 ]; then arch=arm64; fi
  bin=${BIN:-$HOME/.local/bin}
  mkdir -p "$bin"
  new=$(mktemp "$bin/.CELL_COMMAND.XXXXXX")
  trap 'rm -f "$new"' EXIT
  curl -fsSL --proto '=https' "https://CELL_HOST/v0/cli/$os/$arch" -o "$new"
  chmod 755 "$new"
  "$new" --version >/dev/null
  mv -f "$new" "$bin/CELL_COMMAND"
  say "✓ CELL_COMMAND is installed" "✓ CELL_COMMAND ist installiert"
  echo
  case ":$PATH:" in
  *":$bin:"*) ;;
  *)
    say "  Your shell does not look in $bin yet. Add this line to its settings:" "  Deine Shell sucht noch nicht in $bin. Trage diese Zeile in ihre Einstellungen ein:"
    echo "  export PATH=\"$bin:\$PATH\""
    echo ;;
  esac
  echo "  CELL_COMMAND login CELL_DOMAIN"
}
main
`

// getCommand is the program itself. Its ETag is its own checksum, so the
// command asks with its own whether there is a newer one (update).
func (s *Server) getCommand(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	system := r.PathValue("os") + "-" + r.PathValue("arch")
	if s.CommandDir == "" || !slices.Contains(commandSystems, system) {
		return errorf(http.StatusNotFound, "There is no command for this kind of computer | It runs on a Mac and on Linux, with Intel, AMD and ARM. | Take one of those.")
	}
	f, err := os.Open(filepath.Join(s.CommandDir, system))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	sum, known := s.commandSums.Load(system)
	if !known {
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		sum = hex.EncodeToString(h.Sum(nil))
		s.commandSums.Store(system, sum)
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", `"`+sum.(string)+`"`)
	http.ServeContent(w, r, "", st.ModTime(), f)
	return nil
}
