package api

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The realm's metadata is Keycloak's with the cell's registration, the
// step before sign-in and client documents.
func TestRealmMetadata(t *testing.T) {
	h := newHarness(t)
	code, body := h.do("GET", MetadataPath, "", nil)
	if code != 200 || field(body, "issuer") != "https://auth.example.test/realms/cell" ||
		field(body, "registration_endpoint") != "https://auth.example.test"+RegistrationPath ||
		field(body, "authorization_endpoint") != "https://auth.example.test"+AuthorizePath ||
		field(body, "client_id_metadata_document_supported") != true || field(body, "token_endpoint") == nil {
		t.Errorf("%d %v", code, body)
	}
	// What was read stands while the identity is away (E-1056).
	old := *h.server.meta.Load()
	old.at = old.at.Add(-documentFresh)
	h.server.meta.Store(&old)
	h.server.Identity.(*fakeIdentity).away = keycloak.ErrAway
	if code, again := h.do("GET", MetadataPath, "", nil); code != 200 || field(again, "issuer") != field(body, "issuer") {
		t.Errorf("away: %d %v", code, again)
	}
}

// An assistant known by its document gets a client made from it and goes
// on to the identity's sign-in; a refused document stops with a page that
// says why; a registered client passes straight on.
func TestAuthorizeAssistant(t *testing.T) {
	h := newHarness(t)
	docs := map[string]string{
		"https://claude.ai/oauth/claude-code-client-metadata": `{"client_id":"https://claude.ai/oauth/claude-code-client-metadata","client_name":"Claude Code","redirect_uris":["http://localhost/callback"],"token_endpoint_auth_method":"none"}`,
		"https://bad.example/c":                               `{"client_id":"https://other.example/c","redirect_uris":["https://bad.example/cb"]}`,
	}
	h.server.FetchDocument = func(_ context.Context, address string) ([]byte, error) {
		return []byte(docs[address]), nil
	}
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(client string) (*http.Response, string) {
		t.Helper()
		resp, err := hc.Get(h.srv.URL + AuthorizePath + "?response_type=code&client_id=" + client + "&state=s1")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	resp, _ := get("https%3A%2F%2Fclaude.ai%2Foauth%2Fclaude-code-client-metadata")
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(loc, "https://auth.example.test/realms/cell/protocol/openid-connect/auth?response_type=code&client_id=https%3A%2F%2Fclaude.ai") || !strings.HasSuffix(loc, "&state=s1") {
		t.Errorf("document client: %d %s", resp.StatusCode, loc)
	}
	if d := h.server.Identity.(*fakeIdentity).docs["https://claude.ai/oauth/claude-code-client-metadata"]; d.Name != "Claude Code (claude.ai)" {
		t.Errorf("client made: %+v", d)
	}
	resp, page := get("https%3A%2F%2Fbad.example%2Fc")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(page, "cannot sign in") || !strings.Contains(page, "is not its address") {
		t.Errorf("refused document: %d %s", resp.StatusCode, page)
	}
	resp, _ = get("cell-assistant-x1")
	if resp.StatusCode != http.StatusFound || !strings.Contains(resp.Header.Get("Location"), "client_id=cell-assistant-x1") {
		t.Errorf("registered client: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// The cell reads documents only from the public internet.
func TestPublicAddr(t *testing.T) {
	for a, want := range map[string]bool{
		"160.79.104.10": true, "2606:4700::1111": true,
		"10.43.0.1": false, "127.0.0.1": false, "169.254.169.254": false, "100.64.1.1": false,
		"192.168.1.1": false, "::1": false, "fd00::1": false, "fe80::1": false, "::ffff:10.0.0.1": false, "0.0.0.0": false,
		"64:ff9b::a00:1": false, "2002:a00:1::1": false, "198.18.0.1": false, "240.0.0.1": false,
	} {
		if public(netip.MustParseAddr(a)) != want {
			t.Errorf("%s: want %v", a, want)
		}
	}
}

// A document read leaves no connection open: any caller names a new server
// with each sign-in, and an idle one would stay as long as that server likes.
func TestDocumentClientKeepsNoConnection(t *testing.T) {
	if tr, ok := documentClient.Transport.(*http.Transport); !ok || !tr.DisableKeepAlives || tr.Proxy != nil {
		t.Errorf("%+v", documentClient.Transport)
	}
}
