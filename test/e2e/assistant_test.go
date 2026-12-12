//go:build e2e

package e2e

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// assistantMail is a mail client in a test app's pod: "wait" logs in to
// IMAP and waits up to ten minutes for mail from an address, "send" mails
// an address over SMTP. It logs in with a person's token (OAUTHBEARER) or
// a password (PLAIN). It prints what happened: "got <subject>", "nothing",
// "accepted", "refused <code>" or "no login <code>".
const assistantMail = `
import imaplib, smtplib, ssl, sys, time, email
do, mech, host, user, secret, other, ca = sys.argv[1:8]
ctx = ssl.create_default_context()
if ca: ctx.load_verify_locations(cadata=ca)
def answer(_=None):
    return {"PLAIN": f"\0{user}\0{secret}", "OAUTHBEARER": f"n,a={user},\x01auth=Bearer {secret}\x01\x01"}[mech]
if do == "wait":
    i = imaplib.IMAP4_SSL(host, 993, ssl_context=ctx, timeout=30)
    i.authenticate(mech, lambda c: answer().encode())
    end = time.monotonic() + 600
    while time.monotonic() < end:
        for box in "INBOX", '"Junk Mail"':
            if i.select(box, readonly=True)[0] != "OK": continue
            ids = i.search(None, "FROM", f'"{other}"')[1][0].split()
            if ids:
                msg = email.message_from_bytes(i.fetch(ids[-1], "(RFC822)")[1][0][1])
                print("got", msg["Subject"]); sys.exit()
        time.sleep(10)
    print("nothing")
else:
    s = smtplib.SMTP_SSL(host, 465, context=ctx, timeout=30)
    s.ehlo()
    try:
        s.auth(mech, answer)
        s.sendmail(user, [other], f"From: {user}\r\nTo: {other}\r\nSubject: e2e\r\n\r\nHello, what can you do?\r\n")
        print("accepted")
    except smtplib.SMTPRecipientsRefused as e:
        print("refused", list(e.recipients.values())[0][0])
    except smtplib.SMTPDataError as e:
        print("refused", e.smtp_code)
    except smtplib.SMTPAuthenticationError as e:
        print("no login", e.smtp_code)
`

// A person switches on their assistant in the cell (E-502 to E-506): one
// consent on the identity's page, the copy starts and signs in to the MCP
// gateway as its person, writes them a welcome mail in the cell, takes mail
// from them alone and writes nobody else; an admin sees it but not its
// logs; pausing stops it and removing it takes it and its client away.
// Needs: the cell's own mail server, an AI model, about 400 MB of memory
// and room for the Hermes image (about 2 GB, pulled on the first run).
func TestOwnAssistant(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	code, boxes := admin.call(t, http.MethodGet, "/v0/mailboxes", nil)
	if code == http.StatusConflict {
		t.Skip("the cell has no mail server of its own")
	}
	domain, host := field(boxes, "domain").(string), field(boxes, "host").(string)
	me, stranger := person(t, admin, "assistant"), person(t, admin, "stranger")
	if why, _ := field(me.do(t, http.MethodGet, "/v0/me/assistant", nil, http.StatusOK), "unavailable").(string); why != "" {
		t.Skip(why)
	}
	for _, p := range []*apiClient{me, stranger} {
		admin.do(t, http.MethodPost, "/v0/users/"+p.username+"/mailbox", nil, http.StatusCreated)
		t.Cleanup(func() {
			if code, out := admin.call(t, http.MethodDelete, "/v0/users/"+p.username+"/mailbox", nil); code >= 300 {
				t.Errorf("remove %s's mailbox: HTTP %d %v", p.username, code, out)
			}
		})
	}
	const box = "t-assistant-mail"
	admin.testApp(t, box, mailApp(box, "needs: {mailboxes: true}"), 10*time.Minute)
	client := func(do, mech, user, secret, other string) string {
		t.Helper()
		out := kubectl(t, "-n", "app-"+box, "exec", "deploy/"+box, "--", "python3", "-c", assistantMail, do, mech, host, user, secret, other, string(tc.ca))
		t.Logf("%s %s as %s to %s: %s", do, mech, user, other, out)
		return strings.TrimSpace(out)
	}

	// The console's steps: the identity's page asks once, the browser
	// comes back to the console's page with the code, which goes to the API.
	authorize := field(me.do(t, http.MethodPost, "/v0/me/assistant", nil, http.StatusOK), "authorizeUrl").(string)
	b := tc.browser(t)
	b.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Host == tc.cfg.Host("console") {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := b.Get(authorize)
	if err != nil {
		t.Fatal(err)
	}
	resp = me.signIn(t, b, resp)
	resp.Body.Close()
	back, err := resp.Location()
	if err != nil || back.Host != tc.cfg.Host("console") || back.Path != "/assistant" || back.Query().Get("code") == "" {
		t.Fatalf("the consent ended at HTTP %d, %v %v", resp.StatusCode, back, err)
	}
	mine := me.do(t, http.MethodPost, "/v0/me/assistant/signin", map[string]any{"code": back.Query().Get("code"), "state": back.Query().Get("state")}, http.StatusOK)
	app, signedAt := field(mine, "app").(string), time.Now()
	if field(mine, "state") != "starting" || !strings.HasPrefix(app, "assistant-") {
		t.Fatalf("switched on: %v", mine)
	}
	t.Cleanup(func() {
		if code, out := me.call(t, http.MethodDelete, "/v0/me/assistant", nil); code != http.StatusNoContent {
			t.Errorf("remove the assistant: HTTP %d %v", code, out)
		}
	})

	// It runs, signs in to the gateway as its person and writes them.
	waitFor(t, 20*time.Minute, func() error {
		mine = me.do(t, http.MethodGet, "/v0/me/assistant", nil, http.StatusOK)
		if s := field(mine, "state"); s == "failed" {
			t.Fatalf("it does not start: %v", field(mine, "why"))
		} else if s != "running" {
			return fmt.Errorf("after 20 minutes it is %v: %v", s, field(mine, "why"))
		}
		return nil
	})
	address := field(mine, "address").(string)
	if address != app+"@"+domain {
		t.Errorf("its address %q, want %s@%s", address, app, domain)
	}
	waitFor(t, 5*time.Minute, func() error {
		// The consent's own code exchange counts as a use: its copy's
		// refresh comes after the sign-in returned.
		for _, a := range me.do(t, http.MethodGet, "/v0/me/assistants", nil, http.StatusOK).([]any) {
			used, _ := field(a, "lastUsed").(string)
			if at, err := time.Parse(time.RFC3339, used); field(a, "id") == "cell-assistant-"+app && err == nil && at.After(signedAt.Add(5*time.Second)) {
				return nil
			}
		}
		return errors.New("its copy never renewed its sign-in: it did not reach the MCP gateway")
	})
	token, _ := tc.appToken(t, box, me)
	if got := client("wait", "OAUTHBEARER", me.username+"@"+domain, token, address); !strings.HasPrefix(got, "got ") {
		t.Errorf("no welcome mail in the person's mailbox: %s", got)
	}

	// It hears its person alone and writes nobody else.
	token, _ = tc.appToken(t, box, me)
	if got := client("send", "OAUTHBEARER", me.username+"@"+domain, token, address); got != "accepted" {
		t.Errorf("its person's mail: %s", got)
	}
	strangerToken, _ := tc.appToken(t, box, stranger)
	if got := client("send", "OAUTHBEARER", stranger.username+"@"+domain, strangerToken, address); !strings.HasPrefix(got, "refused 5") {
		t.Errorf("a stranger's mail: %s", got)
	}
	password := kubectl(t, "-n", "app-"+app, "get", "secret", "cell-smtp", "-o", "go-template={{.data.password | base64decode}}")
	if got := client("send", "PLAIN", address, password, stranger.username+"@"+domain); !strings.HasPrefix(got, "refused 5") {
		t.Errorf("it writes a stranger: %s", got)
	}

	// An admin sees it and its cost, never its logs.
	found := false
	for _, p := range field(admin.do(t, http.MethodGet, "/v0/assistants", nil, http.StatusOK), "people").([]any) {
		found = found || field(p, "app") == app && field(p, "state") == "running"
	}
	if !found {
		t.Error("an admin does not see it")
	}
	if code, _ := admin.call(t, http.MethodGet, "/v0/apps/"+app+"/logs", nil); code != http.StatusForbidden {
		t.Errorf("an admin reads its logs: HTTP %d", code)
	}

	// Paused, it runs no pod; removed, it and its client are gone.
	me.do(t, http.MethodPatch, "/v0/me/assistant", map[string]any{"paused": true}, http.StatusOK)
	waitFor(t, 5*time.Minute, func() error {
		if s := field(me.do(t, http.MethodGet, "/v0/me/assistant", nil, http.StatusOK), "state"); s != "paused" {
			return fmt.Errorf("pausing: %v", s)
		}
		if r := kubectl(t, "-n", "app-"+app, "get", "deploy", app, "-o", "jsonpath={.spec.replicas}/{.status.replicas}"); r != "0/" && r != "0/0" {
			return fmt.Errorf("paused, it still runs: replicas %s", r)
		}
		return nil
	})
	me.do(t, http.MethodDelete, "/v0/me/assistant", nil, http.StatusNoContent)
	waitFor(t, 5*time.Minute, func() error {
		if s := field(me.do(t, http.MethodGet, "/v0/me/assistant", nil, http.StatusOK), "state"); s != "off" {
			return fmt.Errorf("removing: %v", s)
		}
		return nil
	})
	for _, a := range me.do(t, http.MethodGet, "/v0/me/assistants", nil, http.StatusOK).([]any) {
		if field(a, "id") == "cell-assistant-"+app {
			t.Error("its client stays at the identity")
		}
	}
}
