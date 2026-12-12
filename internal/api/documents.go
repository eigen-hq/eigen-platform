package api

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The realm's metadata for assistants and the step before their sign-in
// (E-438). The metadata is Keycloak's own, with the cell's registration
// (E-430), this step as the authorization endpoint, and support for client
// ID metadata documents: an assistant whose client ID is the https address
// of its document needs no registration. The step reads that document and
// keeps a client of that ID, then hands the request to Keycloak unchanged;
// tokens stay Keycloak's.

const (
	// MetadataPath is the realm's OAuth metadata (RFC 8414) on the
	// identity's host, which assistants read first (E-415).
	MetadataPath = "/.well-known/oauth-authorization-server/realms/" + keycloak.Realm
	// AuthorizePath is the step before an assistant's sign-in.
	AuthorizePath = "/assistants/authorize"
	// documentFresh is how long the cell trusts a document it read; the
	// draft asks for at least a few minutes and at most a day.
	// ponytail: fixed, the document's Cache-Control is not read.
	documentFresh = 10 * time.Minute
	// documentMax is the most of a document the cell reads (the draft's 5 KB).
	documentMax = 5 << 10
)

// metadata is the realm's metadata as the cell answers it, and where
// Keycloak's own sign-in is.
type metadata struct {
	doc       map[string]any
	authorize string
	at        time.Time
}

// realmMetadata reads Keycloak's metadata at most every ten minutes.
func (s *Server) realmMetadata(ctx context.Context) (*metadata, error) {
	s.metaMu.Lock()
	defer s.metaMu.Unlock()
	if s.meta != nil && time.Since(s.meta.at) < documentFresh {
		return s.meta, nil
	}
	doc, err := s.Identity.Discovery(ctx)
	if err != nil {
		return nil, err
	}
	issuer, _ := doc["issuer"].(string)
	authorize, _ := doc["authorization_endpoint"].(string)
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" || authorize == "" {
		return nil, fmt.Errorf("the identity's metadata names no issuer or authorization endpoint")
	}
	origin := u.Scheme + "://" + u.Host
	doc["registration_endpoint"] = origin + RegistrationPath
	doc["authorization_endpoint"] = origin + AuthorizePath
	doc["client_id_metadata_document_supported"] = true
	s.meta = &metadata{doc: doc, authorize: authorize, at: time.Now()}
	return s.meta, nil
}

func (s *Server) getMetadata(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	m, err := s.realmMetadata(r.Context())
	if err != nil {
		return upstream(http.StatusBadGateway, err, "The sign-in service did not answer")
	}
	writeJSON(w, http.StatusOK, m.doc)
	return nil
}

// authorizeAssistant reads the document of an assistant known by one, then
// sends the browser on to Keycloak's sign-in with the same request.
func (s *Server) authorizeAssistant(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	m, err := s.realmMetadata(r.Context())
	if err != nil {
		s.signInPage(w, http.StatusBadGateway, "", fmt.Errorf("the cell's sign-in did not answer: %w", err), true)
		return nil
	}
	if id := r.URL.Query().Get("client_id"); keycloak.DocumentURL(id) {
		if err := s.readDocument(r.Context(), id); err != nil {
			var f *fetchError
			transient := errors.As(err, &f) && f.transient
			status := http.StatusBadRequest
			if transient {
				status = http.StatusServiceUnavailable
			} else if !errors.Is(err, keycloak.ErrDocument) && !errors.As(err, &f) {
				s.log().Error("reading an assistant's document", "client", id, "error", err)
				status, transient = http.StatusBadGateway, true
			}
			s.signInPage(w, status, id, err, transient)
			return nil
		}
	}
	http.Redirect(w, r, m.authorize+"?"+r.URL.RawQuery, http.StatusFound)
	return nil
}

// readDocument keeps the client of the assistant whose document is at
// address up to date: read again when the last read is older than
// documentFresh, kept as it was when the read fails for a while.
func (s *Server) readDocument(ctx context.Context, address string) error {
	at, known, err := s.Identity.DocumentFetched(ctx, address)
	if err != nil {
		return err
	}
	if known && time.Since(at) < documentFresh {
		return nil
	}
	body, err := s.fetchDocument(ctx, address)
	var f *fetchError
	if err != nil && known && errors.As(err, &f) && f.transient {
		s.log().Warn("an assistant's document did not answer; its client stays as it was", "client", address, "error", err)
		return nil
	}
	if err != nil {
		return err
	}
	d, err := keycloak.ParseDocument(address, body)
	if err != nil {
		return err
	}
	if err := s.Identity.EnsureDocument(ctx, d); err != nil {
		return err
	}
	if !known {
		s.pruneAssistants()
	}
	return nil
}

// fetchError is a document the cell could not read.
type fetchError struct {
	msg       string
	transient bool
}

func (e *fetchError) Error() string { return e.msg }

// documentClient is the one every document read shares. A client's
// document is read only now and then, so it keeps no connection open: one
// per read would stay open as long as the server holding it likes, and any
// caller names a new server with each sign-in.
var documentClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 5 * time.Second, Control: publicOnly}).DialContext,
		DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
	},
}

// fetchDocument reads a document by the draft's rules: GET, JSON, 200 only,
// no redirect, 5 KB at most, and only from a public address, so nobody can
// make the cell read inside its own network.
func (s *Server) fetchDocument(ctx context.Context, address string) ([]byte, error) {
	if s.FetchDocument != nil {
		return s.FetchDocument(ctx, address)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, &fetchError{msg: err.Error()}
	}
	req.Header.Set("Accept", "application/json")
	resp, err := documentClient.Do(req)
	if err != nil {
		var refused *addressError
		if errors.As(err, &refused) {
			return nil, &fetchError{msg: refused.Error()}
		}
		return nil, &fetchError{msg: "it did not answer: " + err.Error(), transient: true}
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return nil, &fetchError{msg: "it redirects elsewhere, which a client's document must not"}
	case resp.StatusCode >= 500:
		return nil, &fetchError{msg: fmt.Sprintf("its server answered HTTP %d", resp.StatusCode), transient: true}
	case resp.StatusCode != http.StatusOK:
		return nil, &fetchError{msg: fmt.Sprintf("its server answered HTTP %d", resp.StatusCode)}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, documentMax+1))
	if err != nil {
		return nil, &fetchError{msg: "reading it failed: " + err.Error(), transient: true}
	}
	if len(body) > documentMax {
		return nil, &fetchError{msg: "it is larger than 5 KB"}
	}
	return body, nil
}

// addressError is a connection the cell refuses to open.
type addressError struct{ addr string }

func (e *addressError) Error() string {
	return "its address " + e.addr + " is not on the public internet"
}

// publicOnly refuses a connection to any address that is not public, at
// the moment it is made, so a name cannot point elsewhere after a check.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !public(ip) {
		return &addressError{host}
	}
	return nil
}

var signInPage = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark"><title>This assistant cannot sign in</title>
<style>
body{font:16px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:Canvas;color:CanvasText}
main{max-width:34rem;padding:2rem}h1{font-size:1.4rem;margin:0 0 1rem}code{font-size:.9em;word-break:break-all}
p{margin:.75rem 0}.why{padding:.75rem 1rem;border-left:3px solid #d97706;background:color-mix(in srgb,CanvasText 6%,Canvas)}
</style></head><body><main>
<h1>This assistant cannot sign in to the cell</h1>
{{if .Address}}<p>It names itself by the description at <code>{{.Address}}</code>, and the cell could not use it.</p>{{end}}
<p class="why">{{.Why}}</p>
{{if .Again}}<p>This is most likely brief. Go back to the assistant and connect again in a minute.</p>
{{else}}<p>Connect the assistant again; if it keeps failing, tell the people who run your cell which assistant you use. In the console, Your assistant shows the steps for each assistant.</p>{{end}}
</main></body></html>`))

// signInPage tells the person in the browser why their assistant's sign-in
// stopped, and what to do.
func (s *Server) signInPage(w http.ResponseWriter, status int, address string, err error, again bool) {
	why := err.Error()
	for _, p := range []string{keycloak.ErrDocument.Error() + ": ", keycloak.ErrRedirect.Error() + ": "} {
		why = strings.ReplaceAll(why, p, "")
	}
	why = strings.ToUpper(why[:1]) + why[1:] + "."
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := signInPage.Execute(w, map[string]any{"Address": address, "Why": why, "Again": again}); err != nil {
		s.log().Error("writing the sign-in page", "error", err)
	}
}
