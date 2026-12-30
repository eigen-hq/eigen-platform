package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Everyone who works here learns when the apps are away, a new time, and that
// the move is off; the same time twice is one mail (E-1864).
func TestAnnounceMove(t *testing.T) {
	h := newHarness(t, config(cell.MoveOut, nil), config(cell.CellEnd, nil), config(cell.BackupSettings, nil),
		config("cell-config", map[string]string{"domain": "example.org", "address": "192.0.2.1"}))
	h.server.DNS = fakeDNS{}
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"ann": {Username: "ann", Email: "ann@example.org", Active: true},
		"bob": {Username: "bob", Email: "bob@example.org", Active: true, Preferences: cell.Preferences{Language: "de"}},
		"cat": {Username: "cat", Email: "cat@example.org"},                                                // locked
		"sue": {Username: "sue", Email: "sue@host.example", Active: true, Groups: []string{GroupSupport}}, // the host's
		"bot": {Username: "bot", Email: "bot@example.org", Active: true, Machine: true},
		"dan": {Username: "dan", Active: true},
	}
	var sent []string
	fails := false
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		if fails {
			return fmt.Errorf("421 not now")
		}
		sent = append(sent, strings.Join(to, ",")+": "+subject+"\n"+body)
		return nil
	}
	at := h.server.now().UTC().Add(48 * time.Hour).Truncate(time.Minute)
	tell := func(at time.Time, want int) any {
		t.Helper()
		sent = nil
		code, body := h.do("POST", "/v0/move-out/announcement", "admin", map[string]any{"at": at})
		if code != want {
			t.Fatalf("%s: %d %v", at, code, body)
		}
		return body
	}
	tell(at, 409) // it sends no mail yet
	if err := h.kube.Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}); err != nil {
		t.Fatal(err)
	}
	tell(at.Add(-72*time.Hour), 400)
	tell(at.Add(tellAhead), 400)
	fails = true
	if body := tell(at, 502); field(body, "code") != "mail-not-sent" {
		t.Errorf("no mail went out: %v", body)
	}
	fails = false
	body := tell(at, 200)
	slices.Sort(sent)
	if len(sent) != 2 || !strings.HasPrefix(sent[0], "ann@example.org: Apps and sign-in are away on ") || !strings.HasPrefix(sent[1], "bob@example.org: Apps und Anmeldung sind ") ||
		!strings.Contains(sent[0], "about 3") || field(body, "told", "people") != float64(2) {
		t.Errorf("told %q, %v", sent, field(body, "told"))
	}
	if tell(at, 200); len(sent) != 0 {
		t.Errorf("the same time again: %q", sent)
	}
	if tell(at.Add(time.Hour), 200); len(sent) != 2 || !strings.Contains(strings.Join(sent, ""), ": New time: ") {
		t.Errorf("another time: %q", sent)
	}
	sent = nil
	code, body := h.do("DELETE", "/v0/move-out/announcement", "admin", nil)
	if code != 200 || len(sent) != 2 || !strings.Contains(strings.Join(sent, ""), "stay up on") || field(body, "told") != nil {
		t.Errorf("taken back: %d %q %v", code, sent, field(body, "told"))
	}
	if code, _ := h.do("DELETE", "/v0/move-out/announcement", "admin", nil); code != 409 {
		t.Errorf("nothing to take back: %d", code)
	}
}
