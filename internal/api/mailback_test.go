package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A cell that took another's place sends its mail as that one did once its
// host lets it, says until then why not, and leaves alone what an admin chose
// (E-1861).
func TestSendsAsBefore(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, config(cell.OwnMail, map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}),
		config(cell.AskedMoveConfig, map[string]string{"export": cell.MovedInBackups, "asked": "2026-12-05T10:00:00Z"}),
		config(cell.SettingsBackup, map[string]string{cell.SettingsFrom: "20261205T090000Z", cell.SettingsSends: cell.SettingsOwnMail}))
	h.do("POST", "/v0/users", "admin", map[string]any{"username": "alice", "name": "Alice", "email": "a@mail.example.net"})
	h.server.CheckMail = func(context.Context, keycloak.Mail) error { return nil }
	h.server.CheckDelivery = func(context.Context, []string) error { return errors.New("port 25 blocked") }
	step := func() string {
		t.Helper()
		if err := h.server.sendAsBefore(ctx); err != nil {
			t.Fatal(err)
		}
		_, body := h.do("GET", "/v0/inbox", "admin", nil)
		return fmt.Sprint(body)
	}
	if in := step(); !strings.Contains(in, "The apps are coming back") || !strings.Contains(in, "The new server sends no mail yet") || !strings.Contains(in, "open port 25") || strings.Contains(in, "port 25 blocked") {
		t.Errorf("while the host keeps the way closed: %s", in)
	}
	h.server.CheckDelivery = func(context.Context, []string) error { return nil }
	if in := step(); strings.Contains(in, "sends no mail yet") {
		t.Errorf("once it is open: %s", in)
	}
	var sec corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &sec); err != nil || string(sec.Data["host"]) != cell.OwnMailHost {
		t.Fatalf("%v %v", err, sec.Data)
	}
	// Mail taken away later stays away.
	if err := h.kube.Delete(ctx, &sec); err != nil {
		t.Fatal(err)
	}
	step()
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &sec); err == nil {
		t.Error("it is set a second time")
	}
}
