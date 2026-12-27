package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// People see where they are signed in, on what, and end one or all others;
// the one they sit at stays (E-1143).
func TestMySessions(t *testing.T) {
	h := newHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	auth := h.server.Authenticate
	via := ""
	h.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
		c, err := auth(ctx, token)
		if err != nil {
			return nil, err
		}
		as := *c
		as.Session, as.Via = "phone", via
		return &as, nil
	}
	me := id.users["viewer-user"]
	me.Username, me.UID, me.Active = "viewer-user", "uid-viewer-user", true
	id.users["viewer-user"] = me
	call := func(method, path string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, h.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer viewer")
		req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.1 Mobile/15E148 Safari/604.1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		short := ""
		if l, ok := out.([]any); ok {
			for _, x := range l {
				short += fmt.Sprintf("%v here=%v %v %v|", field(x, "id"), field(x, "here"), field(x, "browser"), field(x, "system"))
			}
		} else {
			short = fmt.Sprint(field(out, "ended"))
		}
		return resp.StatusCode, short
	}
	want := func(method, path string, code int, says string) {
		t.Helper()
		if c, out := call(method, path); c != code || says != "" && out != says {
			t.Errorf("%s %s: %d %s, want %d %s", method, path, c, out, code, says)
		}
	}
	want("GET", "/v0/whoami", 200, "")
	want("GET", "/v0/me/sessions", 200, "phone here=true Safari iPhone|laptop here=false <nil> <nil>|")
	want("DELETE", "/v0/me/sessions/someone-elses", 404, "")
	want("DELETE", "/v0/me/sessions/laptop", 200, "phone here=true Safari iPhone|")
	want("DELETE", "/v0/me/sessions/laptop", 404, "")
	id.over = nil
	want("DELETE", "/v0/me/sessions", 200, "1")
	if fmt.Sprint(id.over) != "[laptop]" {
		t.Errorf("ended %v, want the other one", id.over)
	}
	// An assistant does not sit where its person does: all end, and what was noted goes.
	id.over, via = nil, ViaAssistant
	want("GET", "/v0/me/sessions", 200, "laptop here=false <nil> <nil>|phone here=false Safari iPhone|")
	want("DELETE", "/v0/me/sessions", 200, "2")
	if raw, err := h.server.shared().State(t.Context(), deviceState+"phone"); err != nil || raw != nil {
		t.Errorf("the ended sign-in's device is kept: %s %v", raw, err)
	}
}

func TestDeviceOf(t *testing.T) {
	for agent, want := range map[string]browserOn{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":     {"Edge", "Windows"},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36":             {"Chrome", "Mac"},
		"Mozilla/5.0 (Linux; Android 15; SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130 Mobile Safari/537": {"Samsung Internet", "Android"},
		"Mozilla/5.0 (X11; Linux x86_64; rv:143.0) Gecko/20100101 Firefox/143.0":                                                            {"Firefox", "Linux"},
		"Go-http-client/2.0": {},
	} {
		if got := deviceOf(agent); got != want {
			t.Errorf("%s: %+v, want %+v", agent, got, want)
		}
	}
}

// The link of an invite tells whom it is for, hands out a one-time password
// and says why it opens nothing (E-1132).
func TestInvitationLink(t *testing.T) {
	h := newHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	id.links = map[string]keycloak.Invitation{"new": {Username: "lea", Name: "Lea Kurz", By: "Anna Müller", Company: "Müller Bau", Expires: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}}
	call := func(method, shown string) (int, any) {
		t.Helper()
		req, err := http.NewRequest(method, h.srv.URL+"/v0/invitation", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+shown)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, out
	}
	if code, out := call("GET", "new"); code != 200 || field(out, "by") != "Anna Müller" || field(out, "password") != nil {
		t.Errorf("a look: %d %v", code, out)
	}
	if code, out := call("POST", "new"); code != 201 || field(out, "username") != "lea" || field(out, "password") != "ONCE" {
		t.Errorf("opened: %d %v", code, out)
	}
	// Who has no link that works does not stand in line for the lock.
	unlock, err := h.server.lock(t.Context(), lockMail)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { code, _ := call("POST", "garbage"); done <- code }()
	select {
	case code := <-done:
		if code != 404 {
			t.Errorf("garbage: %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Error("garbage waits for the lock")
	}
	unlock()
	for shown, err := range map[string]error{"old": nil, "new": keycloak.ErrInviteExpired} {
		id.linkErr = err
		for _, m := range []string{"GET", "POST"} {
			if code, out := call(m, shown); code != 404 || field(out, "code") != "link-over" {
				t.Errorf("%s %q: %d %v", m, shown, code, out)
			}
		}
	}
}
