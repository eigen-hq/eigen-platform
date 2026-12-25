//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/test/e2e/signin"
)

// testCell bundles what the e2e tests need to talk to the local cell.
type testCell struct {
	kube client.Client
	cfg  cell.Config
	ca   []byte
	hc   *http.Client
	// ident is the identity's admin API, as the platform reaches it.
	ident *keycloak.Client
}

func newTestCell(t *testing.T) *testCell {
	t.Helper()
	ctx := context.Background()
	c := kube(t)
	cfg, err := cell.LoadConfig(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := cell.LoadCA(ctx, c, cfg)
	if err != nil {
		t.Fatal(err)
	}
	hc, err := cell.HTTPClient(cfg.Domain, ca)
	if err != nil {
		t.Fatal(err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: "identity-platform"}, &s); err != nil {
		t.Fatal(err)
	}
	ident := &keycloak.Client{BaseURL: forward(t, "keycloak", 8080), ClientSecret: string(s.Data["token"]), HTTP: &http.Client{Timeout: 30 * time.Second}}
	return &testCell{kube: c, cfg: cfg, ca: ca, hc: hc, ident: ident}
}

// forward reaches a service of the system namespace through a port-forward
// until the test ends and returns its local URL: the cell does not publish
// the identity's admin API.
func forward(t *testing.T, service string, port int) string {
	t.Helper()
	if inWorld {
		return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", service, cell.SystemNamespace, port)
	}
	cmd := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), "-n", cell.SystemNamespace, "port-forward", "svc/"+service, fmt.Sprintf(":%d", port))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	r := bufio.NewReader(out)
	line, err := r.ReadString('\n') // Forwarding from 127.0.0.1:41234 -> 8080
	var local string
	if _, scanErr := fmt.Sscanf(line, "Forwarding from %s ->", &local); err != nil || scanErr != nil {
		t.Fatalf("port-forward to %s: %q %v %v", service, line, err, scanErr)
	}
	go func() { _, _ = io.Copy(io.Discard, r) }()
	return "http://" + local
}

// passwordOnly lets people without a second factor sign in with their
// password until the test ends: a cell asks everyone for one by default,
// and the test people have none. The cleanup sets back what was there;
// subtests end before it, also parallel ones.
func (tc *testCell) passwordOnly(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	before, err := tc.ident.LoginPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := tc.ident.SetLoginPolicy(ctx, before); err != nil {
			t.Error(err)
		}
	})
	p := before
	p.SecondFactorRequired = false
	if _, err := tc.ident.SetLoginPolicy(ctx, p); err != nil {
		t.Fatal(err)
	}
}

// browser is an HTTP client with cookies that follows redirects, like a
// browser without JavaScript.
func (tc *testCell) browser(t *testing.T) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	hc, err := cell.HTTPClient(tc.cfg.Domain, tc.ca)
	if err != nil {
		t.Fatal(err)
	}
	hc.Jar = jar
	hc.Timeout = 60 * time.Second
	return hc
}

// login opens start in the browser. When the app sends it to the identity's
// sign-in page, it fills in the form and follows the redirect back into the
// app. It returns the response the app finally serves.
func (tc *testCell) login(t *testing.T, b *http.Client, start, username, password string) *http.Response {
	t.Helper()
	resp, denied := tc.tryLogin(t, b, start, username, password)
	if denied != "" {
		t.Fatalf("the identity turned %s away: %s", username, denied)
	}
	return resp
}

// refusals are the identity's pages that end a sign-in, by the name of their
// words (deploy/base/identity-theme).
var refusals = []struct{ words, reason string }{
	{"cellSupportNoAccess", "support signs in only to the console"},
	{"cellClosedTitle", "the identity denied access"},
	{"loginTotpTitle", "a second factor to set up"},
	{"loginOtpOneTime", "a second factor to prove"},
	{"invalidUserMessage", "wrong name or password"},
	{"accountDisabledMessage", "the account is locked"},
}

// refused is why the identity's page ends a sign-in, "" when it does not. A
// page is in the language of its person.
func refused(t *testing.T, page string) string {
	t.Helper()
	page = html.UnescapeString(page)
	for _, lang := range cell.Languages {
		data, err := os.ReadFile(filepath.Join(repoRoot(), "deploy", "base", "identity-theme", "login.messages_"+lang+".properties"))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range refusals {
			if _, words, ok := strings.Cut("\n"+string(data), "\n"+r.words+"="); !ok {
				t.Fatalf("the sign-in pages have no %s", r.words)
			} else if words, _, _ = strings.Cut(words, "\n"); strings.Contains(page, words) {
				return r.reason
			}
		}
	}
	return ""
}

// tryLogin is login that returns the identity's reason instead of the
// app's response when the identity turns the user away.
func (tc *testCell) tryLogin(t *testing.T, b *http.Client, start, username, password string) (*http.Response, string) {
	t.Helper()
	resp, err := b.Get(start)
	if err != nil {
		t.Fatal(err)
	}
	page := readBody(t, resp)
	u := resp.Request.URL
	form := signin.With(page, "password")
	if u.Host != tc.cfg.Host("auth") || form == nil {
		t.Fatalf("%s did not lead to the sign-in page but to %s (HTTP %d)", start, u, resp.StatusCode)
	}
	action, err := u.Parse(form.Action)
	if err != nil {
		t.Fatal(err)
	}
	form.Fields.Set("username", username)
	form.Fields.Set("password", password)
	resp, err = b.PostForm(action.String(), form.Fields)
	if err != nil {
		t.Fatal(err)
	}
	// A redirect the browser was told not to follow (a service outside
	// the cell) is the sign-in passing too.
	if resp.Request.URL.Host != tc.cfg.Host("auth") || resp.StatusCode/100 == 3 {
		return resp, ""
	}
	page = readBody(t, resp)
	if reason := refused(t, page); reason != "" {
		return nil, reason
	}
	t.Fatalf("sign-in ended at the identity's %s (HTTP %d): %.300s", resp.Request.URL.Path, resp.StatusCode, page)
	return nil, ""
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// grant signs an account in at the identity with its password (a person's
// own, a machine account's app password) for one of the cell's clients.
func (tc *testCell) grant(clientID, username, password string) (*http.Response, error) {
	return tc.hc.PostForm(keycloak.Issuer("https://"+tc.cfg.Host("auth"))+"/protocol/openid-connect/token", url.Values{
		"grant_type": {"password"}, "client_id": {clientID}, "username": {username}, "password": {password}, "scope": {"openid profile"}})
}
