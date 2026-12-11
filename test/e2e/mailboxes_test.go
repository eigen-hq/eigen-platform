//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// mailApp is an app people sign in to with the cell's accounts; needs is
// its needs block. Python stands in for the app's own mail client.
func mailApp(name, needs string) string {
	return `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: ` + name + `
spec:
  title: Mailbox test
  version: "3.14.11"
  source:
    image:
      repository: python
      tag: "{{ .app.version }}-alpine"
      command: ["python3", "-m", "http.server", "8080", "--directory", "/srv"]
  ` + needs + `
  access:
    subdomain: ` + freshHost(name) + `
    port: 8080
    auth:
      mode: oidc
      redirectPaths: ["/callback"]
  firstSignIn: {way: cell}
  health:
    path: /
    timeoutSeconds: 300
`
}

// mailClient is a mail client in the app's pod: it logs in to IMAP and SMTP
// on mail.<domain> with mechanism mech and, on "send", mails itself and
// reads that mail back. It prints "ok", or "refused" for a login the server
// turned down; everything else is an error. A deploy of main takes the mail
// server away for a minute or two, so a connection that fails is tried again.
const mailClient = `
import base64, imaplib, smtplib, ssl, sys, time
do, mech, host, user, secret, subject, ca = sys.argv[1:8]
ctx = ssl.create_default_context()
if ca: ctx.load_verify_locations(cadata=ca)
asked = []
def answer(_=None):
    if asked: return "\x01" if mech == "OAUTHBEARER" else ""
    asked.append(1)
    return {"PLAIN": f"\0{user}\0{secret}",
            "XOAUTH2": f"user={user}\x01auth=Bearer {secret}\x01\x01",
            "OAUTHBEARER": f"n,a={user},\x01auth=Bearer {secret}\x01\x01"}[mech]
def smtp():
    asked.clear()
    s = smtplib.SMTP_SSL(host, 465, context=ctx, timeout=30)
    s.ehlo()
    s.auth(mech, answer)
    return s
def imap():
    asked.clear()
    i = imaplib.IMAP4_SSL(host, 993, ssl_context=ctx, timeout=30)
    i.authenticate(mech, lambda c: answer().encode())
    return i
def run():
    out = []
    for name, login in ("imap", imap), ("smtp", smtp):
        try:
            c = login()
            out.append(name + " ok")
        except (imaplib.IMAP4.abort, smtplib.SMTPServerDisconnected): raise
        except (imaplib.IMAP4.error, smtplib.SMTPAuthenticationError) as e:
            out.append(f"{name} refused")
            print(name, e, file=sys.stderr)
    if do == "send":
        smtp().sendmail(user, [user], f"From: {user}\r\nTo: {user}\r\nSubject: {subject}\r\nDate: {time.strftime('%a, %d %b %Y %H:%M:%S +0000', time.gmtime())}\r\nMessage-ID: <{subject}@{host}>\r\n\r\nhello\r\n")
        i, found = imap(), False
        for _ in range(30):
            for box in "INBOX", '"Junk Mail"':
                if i.select(box, readonly=True)[0] == "OK" and i.search(None, "SUBJECT", f'"{subject}"')[1][0]: found = box
            if found: break
            time.sleep(2)
        out.append(f"read in {found}" if found else "not delivered")
    return ", ".join(out)
end = time.monotonic() + 180
while True:
    try:
        print(run())
        break
    except (OSError, imaplib.IMAP4.abort, smtplib.SMTPServerDisconnected) as e:
        if time.monotonic() > end: raise
        print("again:", repr(e), file=sys.stderr)
        time.sleep(5)
`

// appToken signs a person in to app's own login client, as the app does:
// the sign-in's code for tokens, with the client's secret.
func (tc *testCell) appToken(t *testing.T, app string, p *apiClient) (access, refresh string) {
	t.Helper()
	back := kubectl(t, "get", "app", app, "-o", "jsonpath={.status.url}") + "/callback"
	q := url.Values{"client_id": {app}, "redirect_uri": {back}, "response_type": {"code"}, "scope": {"openid profile email"}}
	b := tc.browser(t)
	b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Host != tc.cfg.Host("auth") {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp := tc.login(t, b, keycloak.Issuer("https://"+tc.cfg.Host("auth"))+"/protocol/openid-connect/auth?"+q.Encode(), p.username, p.password)
	to, err := resp.Location()
	if err != nil {
		t.Fatal(err)
	}
	code, body := tc.appGrant(t, app, url.Values{"grant_type": {"authorization_code"}, "code": {to.Query().Get("code")}, "redirect_uri": {back}})
	if code != http.StatusOK {
		t.Fatalf("token of %s for %s: HTTP %d %v", app, p.username, code, body)
	}
	return body["access_token"].(string), body["refresh_token"].(string)
}

// appGrant asks the identity for tokens as app's login client.
func (tc *testCell) appGrant(t *testing.T, app string, form url.Values) (int, map[string]any) {
	t.Helper()
	form.Set("client_id", app)
	form.Set("client_secret", kubectl(t, "-n", "app-"+app, "get", "secret", "oidc", "-o", "go-template={{.data.clientSecret | base64decode}}"))
	resp, err := tc.hc.PostForm(keycloak.Issuer("https://"+tc.cfg.Host("auth"))+"/protocol/openid-connect/token", form)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(readBody(t, resp)), &out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

// People's mailboxes in an app (E-446), against the real mail server and
// identity: an app that declares the need logs in to IMAP and SMTP from its
// pod with the person's own token, sends and reads. A person without a
// mailbox, another person's address and the token of an app without the
// need are refused; mail passwords work as before; a lock ends it all; a
// removed mailbox stays away, also when a token outlives it.
// Mail goes only from the test person to themselves.
func TestMailboxes(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	code, boxes := admin.call(t, http.MethodGet, "/v0/mailboxes", nil)
	if code == http.StatusConflict {
		t.Skip("the cell has no mail server of its own")
	}
	domain, host := field(boxes, "domain").(string), field(boxes, "host").(string)
	const app, other = "t-mailbox", "t-mailbox-other"
	admin.testApp(t, app, mailApp(app, "needs: {mailboxes: true}"), 10*time.Minute)
	admin.testApp(t, other, mailApp(other, "needs: {}"), 10*time.Minute)

	has, none, leaver := person(t, admin, "mailbox"), person(t, admin, "nomailbox"), person(t, admin, "leaver")
	addr := func(p *apiClient) string { return p.username + "@" + domain }
	admin.do(t, http.MethodPost, "/v0/users/"+has.username+"/mailbox", nil, http.StatusCreated)
	t.Cleanup(func() {
		if code, out := admin.call(t, http.MethodDelete, "/v0/users/"+has.username+"/mailbox", nil); code >= 300 {
			t.Errorf("remove the mailbox: HTTP %d %v", code, out)
		}
	})

	client := func(do, mech, user, secret string) string {
		t.Helper()
		return kubectl(t, "-n", "app-"+app, "exec", "deploy/"+app, "--", "python3", "-c", mailClient,
			do, mech, host, user, secret, fmt.Sprintf("e2e-%d", time.Now().UnixNano()), string(tc.ca))
	}
	want := func(what, got, want string) {
		t.Helper()
		if !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q, want %q", what, got, want)
			return
		}
		t.Logf("%s: %s", what, got)
	}
	const ok, refused = "imap ok, smtp ok", "imap refused, smtp refused"

	token, refresh := tc.appToken(t, app, has)
	made := time.Now()
	want("the person's token, OAUTHBEARER", client("send", "OAUTHBEARER", addr(has), token), ok+", read in")
	want("the person's token, XOAUTH2", client("login", "XOAUTH2", addr(has), token), ok)

	noneToken, _ := tc.appToken(t, app, none)
	want("a person without a mailbox", client("login", "OAUTHBEARER", addr(none), noneToken), refused)
	want("a person without a mailbox, at another's", client("login", "OAUTHBEARER", addr(has), noneToken), refused)
	otherToken, _ := tc.appToken(t, other, has)
	want("a token of an app without the need", client("login", "OAUTHBEARER", addr(has), otherToken), refused)
	listed := func(p *apiClient) bool {
		return slices.ContainsFunc(field(admin.do(t, http.MethodGet, "/v0/mailboxes", nil, http.StatusOK), "mailboxes").([]any),
			func(m any) bool { return field(m, "name") == p.username })
	}
	if listed(none) {
		t.Error("a refused login made a mailbox")
	}

	// The mail server makes the account of a token it takes: an app that
	// still holds one brings a removed mailbox back until the platform's
	// next pass.
	admin.do(t, http.MethodPost, "/v0/users/"+leaver.username+"/mailbox", nil, http.StatusCreated)
	leaverToken, _ := tc.appToken(t, app, leaver)
	want("the leaver's token", client("login", "OAUTHBEARER", addr(leaver), leaverToken), ok)
	admin.do(t, http.MethodDelete, "/v0/users/"+leaver.username+"/mailbox", nil, http.StatusNoContent)
	t.Logf("after the mailbox went, the leaver's token: %s, mailbox listed: %v", client("login", "OAUTHBEARER", addr(leaver), leaverToken), listed(leaver))

	pw := field(admin.do(t, http.MethodPost, "/v0/users/"+has.username+"/mailbox/passwords", map[string]any{"description": "e2e"}, http.StatusCreated), "secret").(string)
	want("a mail password", client("login", "PLAIN", addr(has), pw), ok)

	// Locked: no new token, the mail password is out, and the last token
	// ends with its 5 minutes and the minute the server allows for clocks.
	admin.do(t, http.MethodPost, "/v0/users/"+has.username+"/lock", nil, http.StatusOK)
	if code, body := tc.appGrant(t, app, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); code == http.StatusOK {
		t.Errorf("a locked person's app gets a new token: %v", body)
	}
	want("a locked person's mail password", client("login", "PLAIN", addr(has), pw), refused)
	time.Sleep(time.Until(made.Add(6*time.Minute + 10*time.Second)))
	want("a locked person's last token after 6 minutes", client("login", "OAUTHBEARER", addr(has), token), refused)
	waitFor(t, 15*time.Minute, func() error { return check(!listed(leaver), "the leaver's removed mailbox is back") })
}
