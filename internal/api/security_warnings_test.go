package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/notify"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The admins hear once of each change to who is an admin and of each reset
// second factor in the action record; the audit log names them (E-261).
func TestSecurityWarnings(t *testing.T) {
	mailSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}
	h := newHarness(t, mailSecret, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}})
	mem := &store.Memory{}
	h.server.Actions = mem
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"ann": {Username: "ann", Email: "ann@example.org", Groups: []string{cell.AdminGroup}, Active: true},
		"bob": {Username: "bob", Email: "bob@example.org", Groups: []string{"finance"}, Active: true},
	}
	var sent []string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		sent = append(sent, strings.Join(to, ",")+"|"+subject+"|"+body)
		return nil
	}
	ctx := context.Background()
	now := h.server.now()
	record := func(key, kind, action, detail, outcome string, ago time.Duration, targets ...string) {
		t.Helper()
		at := now.Add(-ago)
		if _, err := mem.RecordAction(ctx, store.Action{Key: key, ActorKind: kind, Actor: "x", Action: action, Targets: targets, Detail: detail,
			Outcome: outcome, StartedAt: at, EndedAt: &at, Task: map[bool]string{true: "people-1"}[kind == store.ByAgent]}); err != nil {
			t.Fatal(err)
		}
	}
	record("a", store.ByAgent, "changeGroupMembers", "added bob", store.Succeeded, time.Minute, "group/"+GroupAdmins, "user/bob")
	record("b", store.ByPerson, "resetSecondFactor", "", store.Succeeded, 2*time.Minute, "user/bob")
	record("c", store.ByPerson, "changeGroupMembers", "added bob", store.Succeeded, time.Minute, "group/finance", "user/bob")
	record("d", store.ByPerson, "resetSecondFactor", "", store.Failed, time.Minute, "user/bob")
	record("e", store.ByPerson, "createUser", "", store.Succeeded, 2*time.Hour, "user/old", "group/"+GroupAdmins)
	for range 2 {
		if err := h.server.warnSecurity(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 2 || !strings.HasPrefix(sent[0], "ann@example.org|Did you know? The list of admins was changed by an agent (added bob)|") ||
		!strings.Contains(sent[0], "task people-1") || !strings.Contains(sent[1], "|Did you know? The second step to sign in was reset for bob by a person|") {
		t.Fatalf("mails: %q", sent)
	}
	list, err := mem.Actions(ctx, store.ActionFilter{KeyPrefix: "warned/", Limit: 10})
	if err != nil || len(list) != 2 || list[0].Action != "warnAdmins" || !strings.HasPrefix(list[0].Detail, "mailed 1 admins: ") {
		t.Fatalf("marks: %v %+v", err, list)
	}
	code, body := h.do("GET", "/v0/actions", "admin", nil)
	if code != 200 || !strings.Contains(fmt.Sprint(body), "security:The list of admins was changed by an agent (added bob)") {
		t.Fatalf("audit log: %d %v", code, body)
	}

	// The sign-in and the mail server are away: whom to mail is still known,
	// and what no way took is kept for later, not tried over and over (E-1054).
	sent = nil
	fake := h.server.Identity.(*fakeIdentity)
	h.server.Identity = awayIdentity{fake}
	mailed := h.server.Send
	h.server.Send = func(context.Context, cell.Mail, []string, string, string) error {
		return errors.New("connection refused")
	}
	record("f", store.ByPerson, "resetSecondFactor", "", store.Succeeded, time.Minute, "user/ann")
	for range 2 {
		if err := h.server.warnSecurity(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := mem.Actions(ctx, store.ActionFilter{KeyPrefix: "warned/", Limit: 10}); err != nil || len(list) != 3 || !strings.HasPrefix(list[0].Detail, "nobody at first: The second step to sign in was reset for ann") {
		t.Fatalf("marks: %v %+v", err, list)
	}
	who := func(context.Context) ([]string, error) { return h.server.warned(ctx, store.Action{}) }
	for range 2 {
		if err := notify.Later(ctx, h.server.Kube, mailed, who, who, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "ann@example.org|Did you know? The second step to sign in was reset for ann") {
		t.Fatalf("later: %q", sent)
	}
	h.server.Identity, h.server.Send = fake, mailed

	// Changes made in the identity's own console reach the record and the
	// admins once each, also when the platform did not make them (E-264).
	sent = nil
	h.server.Identity.(*fakeIdentity).changes = []keycloak.AdminChange{
		{ID: "ev1", At: now.Add(-time.Minute), By: "root", Kind: keycloak.AdminJoined, User: "bob"},
		{ID: "ev2", At: now.Add(-time.Minute), By: "", Kind: keycloak.RightsGranted, User: "bob", Roles: []string{"realm-admin"}},
		{ID: "ev3", At: now.Add(-time.Minute), By: "root", Kind: keycloak.SecondFactorRemoved, User: "ann"},
		{ID: "audit-off-1", At: now.Add(-time.Minute), Kind: keycloak.AuditOff},
	}
	for range 2 {
		if err := h.server.warnSecurity(ctx); err != nil {
			t.Fatal(err)
		}
	}
	all := strings.Join(sent, "\n")
	if len(sent) != 4 || !strings.Contains(all, "The record of who changes sign-ins was off, and the cell turned it on again") || !strings.Contains(all, "The list of admins was changed by a person (added bob, in the identity's own admin console)") ||
		!strings.Contains(all, "bob may now manage how everyone signs in, allowed by a person") || !strings.Contains(all, "It was done by an admin of the identity on ") ||
		!strings.Contains(all, "The second step to sign in was reset for ann by a person") {
		t.Fatalf("mails of the identity's changes: %q", sent)
	}

	// Who becomes an admin with their account has their invite, and hears no warning of themselves.
	sent = nil
	fake.users["cleo"] = keycloak.User{Username: "cleo", Email: "cleo@example.org", Groups: []string{cell.AdminGroup}, Active: true}
	record("g", store.ByPerson, "createUser", "", store.Succeeded, time.Second, "user/cleo", "group/"+GroupAdmins)
	if err := h.server.warnSecurity(ctx); err != nil || len(sent) != 1 || !strings.HasPrefix(sent[0], "ann@example.org|Did you know? cleo is a new admin, added by a person|") {
		t.Fatalf("a new admin: %v %q", err, sent)
	}
}

// awayIdentity is an identity that names nobody.
type awayIdentity struct{ *fakeIdentity }

func (awayIdentity) ListUsers(context.Context) ([]keycloak.User, error) {
	return nil, errors.New("connection refused")
}

func (f *fakeIdentity) AdminChanges(_ context.Context, since time.Time) ([]keycloak.AdminChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []keycloak.AdminChange
	for _, ch := range f.changes {
		if !ch.At.Before(since) {
			out = append(out, ch)
		}
	}
	return out, nil
}
