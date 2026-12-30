package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// People paste what stands in their browser or their invitation; it leads to
// the platform's domain, and nothing else does.
func TestCompanyDomains(t *testing.T) {
	for in, want := range map[string][]string{
		"start.bakery.example":                      {"bakery.example"},
		" https://Console.Bakery.example/me?x=1#a ": {"bakery.example"},
		"https://auth.bakery.example/realms/cell":   {"bakery.example"},
		"bakery.example":                            {"bakery.example"},
		"office.bakery.example/files":               {"office.bakery.example", "bakery.example"},
		"lea@bakery.example":                        {"bakery.example"},
		"https://bakery.example@evil.example/":      {"evil.example"},
		"http://bakery.example:8443":                {"bakery.example"},
		"bakery.co.uk":                              {"bakery.co.uk"},
		"bäckerei.de":                               {"xn--bckerei-5wa.de"},
		"":                                          nil,
		"Bakery":                                    nil,
		"localhost":                                 nil,
		"192.168.1.10":                              nil,
		"[::1]:80":                                  nil,
		"bakery .example":                           nil,
		"-x.example":                                nil,
		strings.Repeat("a.", 200) + "bakery.example.de": nil,
	} {
		if got := companyDomains(in); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

// fromElsewhere answers for other companies' hosts, by host.
func fromElsewhere(t *testing.T, hosts map[string]http.HandlerFunc) *http.Client {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hosts[r.Host](w, r) }))
	t.Cleanup(srv.Close)
	c := srv.Client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	tr := c.Transport.(*http.Transport)
	tr.TLSClientConfig.InsecureSkipVerify = true // the test server's certificate knows none of these names
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(addr)
		if hosts[host] == nil {
			return nil, fmt.Errorf("lookup %s: no such host", host)
		}
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	return c
}

func platformAt(domain, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/login" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, Login{Issuer: "https://auth." + domain, AuthorizationEndpoint: "https://auth." + domain + "/auth", ClientID: keycloak.StartClient, RedirectURI: "https://start." + domain + "/", Company: name})
	}
}

// Someone with a second job adds that company by its address and switches
// there (E-1420): only a platform that answers for that very address gets on
// the list, by the name it gives itself, and only the person sees it.
func TestMyCompanies(t *testing.T) {
	h := newHarness(t)
	h.server.Domain = "here.example"
	who := h.server.Identity.(*fakeIdentity)
	who.users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Active: true}
	who.users["gast"] = keycloak.User{UID: "uid-gast", Username: "gast", Active: true, Groups: []string{GroupGuests}}
	h.server.Companies = fromElsewhere(t, map[string]http.HandlerFunc{
		"start.bakery.example": platformAt("bakery.example", "Backhaus Krume"),
		"start.plain.example":  platformAt("plain.example", ""),
		"start.odd.example":    platformAt("odd.example", "Bad\u0007Name"),
		"start.copy.example":   platformAt("bakery.example", "Backhaus Krume"),
		"start.page.example":   func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
		"start.moved.example": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://start.bakery.example/v0/login", http.StatusFound)
		},
		"start.busy.example": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) },
	})
	add := func(token, address string) (int, any) {
		return h.do("POST", "/v0/me/companies", token, map[string]any{"address": address})
	}
	if code, body := h.do("GET", "/v0/me/companies", "none", nil); code != 200 || field(body, "here", "domain") != "here.example" || len(field(body, "items").([]any)) != 0 {
		t.Fatalf("none yet: %d %v", code, body)
	}
	code, body := add("none", "https://office.bakery.example/files")
	items := field(body, "items").([]any)
	if code != 200 || len(items) != 1 || field(items[0], "name") != "Backhaus Krume" || field(items[0], "domain") != "bakery.example" ||
		field(items[0], "start") != "https://start.bakery.example/" || field(items[0], "console") != "https://console.bakery.example/" {
		t.Fatalf("added: %d %v", code, body)
	}
	for _, c := range []struct {
		token, address, says string
		code, n              int
	}{
		{"none", "start.bakery.example", "", 200, 1}, // again: once on the list
		{"none", "plain.example", "", 200, 2},
		{"none", "odd.example", "", 200, 3},
		{"none", "console.here.example", "own-company", 409, 0},
		{"none", "my company", "no-company-address", 400, 0},
		{"none", "copy.example", "no-company-there", 422, 0},
		{"none", "page.example", "no-company-there", 422, 0},
		{"none", "moved.example", "no-company-there", 422, 0},
		{"none", "busy.example", "company-away", 422, 0},
		{"none", "typo.example", "company-away", 422, 0},
		{"member-app:crm", "bakery.example", "forbidden", 403, 0},
		{"agent", "bakery.example", "forbidden", 403, 0},
		{"guest:gast", "bakery.example", "", 200, 1},
		{"assistant", "bakery.example", "", 200, 1},
	} {
		code, body := add(c.token, c.address)
		if code != c.code || c.says != "" && field(body, "code") != c.says || c.n > 0 && len(field(body, "items").([]any)) != c.n {
			t.Errorf("%s adds %q: %d %v", c.token, c.address, code, body)
		}
	}
	if got := who.users["none-user"].Companies; len(got) != 3 || got[1] != (cell.OtherCompany{Domain: "plain.example"}) || got[2].Name != "" {
		t.Errorf("kept: %+v", got)
	}
	if code, _ := h.do("GET", "/v0/me/companies", "member-app:crm", nil); code != 403 {
		t.Errorf("an app reads where else they work: %d", code)
	}
	if code, body := h.do("DELETE", "/v0/me/companies/plain.example", "none", nil); code != 200 || len(field(body, "items").([]any)) != 2 {
		t.Errorf("taken off: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/me/companies/plain.example", "none", nil); code != 404 {
		t.Errorf("taken off twice: %d", code)
	}
	full := who.users["none-user"]
	full.Companies = make([]cell.OtherCompany, cell.MaxOtherCompanies)
	who.users["none-user"] = full
	if code, body := add("none", "plain.example"); code != 409 || field(body, "code") != "too-many-companies" {
		t.Errorf("one too many: %d %v", code, body)
	}
}

// Nobody looks around in the cell's own network through it.
func TestCompaniesStayOutside(t *testing.T) {
	srv := httptest.NewTLSServer(platformAt("x", ""))
	defer srv.Close()
	if resp, err := (&Server{}).otherCompanies().Get(srv.URL); err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Errorf("reached %v %v", resp, err)
	}
}
