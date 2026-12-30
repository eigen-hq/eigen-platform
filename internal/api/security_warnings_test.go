package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
// second factor in the action record, by the names people have; the audit
// log names them (E-261). Nobody hears what they did themself, a new admin
// not that they are one, and whom it was done to reads it as theirs
// (E-1139).
func TestSecurityWarnings(t *testing.T) {
	mailSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}
	h := newHarness(t, mailSecret, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}})
	mem := &store.Memory{}
	h.server.Actions = mem
	people := h.server.Identity.(*fakeIdentity)
	people.users = map[string]keycloak.User{
		"ann":  {Username: "ann", Name: "Ann Weber", Email: "ann@example.org", Groups: []string{cell.AdminGroup}, Active: true},
		"jon":  {Username: "jon", Name: "Jon Keller", Email: "jon@example.org", Groups: []string{cell.AdminGroup}, Active: true},
		"bob":  {Username: "bob", Name: "Bob Miller", Email: "bob@example.org", Groups: []string{cell.AdminGroup}, Active: true},
		"lea":  {Username: "lea", Name: "Lea Hoffmann", Email: "lea@example.org", Groups: []string{"finance"}, Active: true},
		"gone": {Username: "gone", Name: "Tom Brandt", Email: "tom@example.org", Groups: []string{"finance"}},
	}
	var sent []string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		slices.Sort(to)
		sent = append(sent, strings.Join(to, ",")+"|"+subject+"|"+body)
		return nil
	}
	ctx := context.Background()
	now := h.server.now()
	n := 0
	record := func(kind, actor, action, detail, outcome string, ago time.Duration, targets ...string) {
		t.Helper()
		at := now.Add(-ago)
		n++
		if _, err := mem.RecordAction(ctx, store.Action{Key: fmt.Sprint("k", n), ActorKind: kind, Actor: actor, Action: action, Targets: targets, Detail: detail,
			Outcome: outcome, StartedAt: at, EndedAt: &at, Task: map[bool]string{true: "people-1"}[kind == store.ByAgent]}); err != nil {
			t.Fatal(err)
		}
	}
	// told are the mails since the last look, the pass run twice.
	told := func() string {
		t.Helper()
		sent = nil
		for range 2 {
			if err := h.server.warnSecurity(ctx); err != nil {
				t.Fatal(err)
			}
		}
		slices.Sort(sent)
		return strings.Join(sent, "\n===\n")
	}
	agent := cell.AgentAccount("people", "uid-1")
	for name, c := range map[string]struct {
		kind, actor, action, detail string
		targets                     []string
		want                        []string // the start of each mail
		say, never                  []string
	}{
		"an agent makes an admin": {store.ByAgent, agent, "changeGroupMembers", "added bob", []string{"group/" + GroupAdmins, "user/bob"},
			[]string{"ann@example.org,jon@example.org|Did you know? Bob Miller is a new admin, added by the People agent|"}, []string{"task people-1", "tell the Ops agent right away"}, []string{"ask the People agent"}},
		"an admin makes one": {store.ByPerson, "ann", "createUser", "", []string{"user/bob", "group/" + GroupAdmins},
			[]string{"jon@example.org|Did you know? Bob Miller is a new admin, added by Ann Weber|"}, []string{"ask Ann Weber. If they do not know either, tell the Ops agent", "Change their role", "https://console.example.org/team/bob"}, []string{"done by"}},
		"an admin's assistant makes one": {store.ByPerson, "ann", "changeGroupMembers", "via assistant: added bob", []string{"group/" + GroupAdmins, "user/bob"},
			[]string{"ann@example.org|Did you know? Bob Miller is a new admin, added by your assistant|", "jon@example.org|Did you know? Bob Miller is a new admin, added by the assistant of Ann Weber|"},
			[]string{"sign it out right away under Your assistant", "If not, ask Ann Weber. If they do not know either"}, []string{"ask your assistant", "ask the assistant"}},
		"someone's second step": {store.ByPerson, "ann", "resetSecondFactor", "", []string{"user/lea"},
			[]string{"bob@example.org,jon@example.org|Did you know? The second step to sign in was reset for Lea Hoffmann by Ann Weber|",
				"lea@example.org|Did you know? Your second step to sign in was reset by Ann Weber|If not, ask Ann Weber, Bob Miller or Jon Keller right away"},
			[]string{"\n\nWhen: 20"}, nil},
		"an admin's own": {store.ByPerson, "jon", "resetSecondFactor", "", []string{"user/ann"},
			[]string{"ann@example.org|Did you know? Your second step to sign in was reset by Jon Keller|", "bob@example.org|Did you know? The second step to sign in was reset for Ann Weber by Jon Keller|"},
			nil, []string{"Ann Weber right away"}},
		// Nothing was there to reset (the record says "removed 0"): no admin
		// and not the person is warned of a change that was none (E-1352).
		"a second step that was not there": {store.ByPerson, "ann", "resetSecondFactor", "removed 0", []string{"user/lea"},
			nil, nil, []string{"second step"}},
		"no admin any more": {store.ByPerson, "jon", "changeGroupMembers", "added bob; removed lea", []string{"group/" + GroupAdmins, "user/bob", "user/lea"},
			[]string{"ann@example.org|Did you know? Bob Miller is a new admin, added by Jon Keller, and Lea Hoffmann is no admin any more, taken off the list by Jon Keller|",
				"lea@example.org|Did you know? You are no admin any more, taken off the list by Jon Keller|"}, nil, nil},
		"someone left": {store.ByOperator, "cell-operator", leaveAction, "", []string{"user/gone"},
			[]string{"ann@example.org,bob@example.org,jon@example.org|Tom Brandt left as planned and has no access any more|"}, []string{"has no access any more|When: 20"}, []string{"Did you know?"}},
	} {
		record(c.kind, c.actor, c.action, c.detail, store.Succeeded, time.Minute, c.targets...)
		all := told()
		if len(sent) != len(c.want) {
			t.Errorf("%s: %d mails, want %d:\n%s", name, len(sent), len(c.want), all)
			continue
		}
		for i, w := range c.want {
			if !strings.HasPrefix(sent[i], w) {
				t.Errorf("%s: mail %d is\n%s\nwant %s", name, i, sent[i], w)
			}
		}
		for _, w := range c.say {
			if !strings.Contains(all, w) {
				t.Errorf("%s: nobody reads %q:\n%s", name, w, all)
			}
		}
		for _, w := range c.never {
			if strings.Contains(all, w) {
				t.Errorf("%s: somebody reads %q:\n%s", name, w, all)
			}
		}
	}
	// Whoever runs nothing here gets no link to a page that is shut to them.
	record(store.ByPerson, "ann", "resetSecondFactor", "", store.Succeeded, time.Minute, "user/lea")
	if all := told(); len(sent) != 2 || strings.Contains(sent[1], "https://") {
		t.Errorf("Lea's mail links a page for admins:\n%s", all)
	}
	// Another group, one that failed and one from long ago are no news.
	record(store.ByPerson, "x", "changeGroupMembers", "added lea", store.Succeeded, time.Minute, "group/finance", "user/lea")
	record(store.ByPerson, "x", "resetSecondFactor", "", store.Failed, time.Minute, "user/lea")
	record(store.ByPerson, "x", "createUser", "", store.Succeeded, 2*time.Hour, "user/old", "group/"+GroupAdmins)
	if all := told(); all != "" {
		t.Fatalf("mails: %s", all)
	}
	list, err := mem.Actions(ctx, store.ActionFilter{KeyPrefix: "warned/", Limit: 10})
	if err != nil || len(list) != 8 || list[0].Action != "warnAdmins" || list[0].Detail != "mailed 2 admins, told Lea Hoffmann: The second step to sign in was reset for Lea Hoffmann by Ann Weber" {
		t.Fatalf("marks: %v %+v", err, list)
	}
	code, body := h.do("GET", "/v0/actions", "admin", nil)
	if all := fmt.Sprint(body); code != 200 || !strings.Contains(all, "security:Bob Miller is a new admin, added by an agent") || !strings.Contains(all, "was reset for Lea Hoffmann by Ann Weber") || strings.Contains(all, "by a person") {
		t.Fatalf("audit log: %d %v", code, body)
	}

	// The mail server is away: what no way took is kept for later, not tried
	// over and over, and a letter to one person waits for them alone (E-1054).
	mailed := h.server.Send
	h.server.Send = func(context.Context, cell.Mail, []string, string, string) error {
		return errors.New("connection refused")
	}
	record(store.ByPerson, "ann", "resetSecondFactor", "", store.Succeeded, time.Minute, "user/lea")
	told()
	// So is the sign-in: whom to mail is still known, by the name in the record.
	h.server.Identity = awayIdentity{people}
	record(store.ByPerson, "jon", "resetSecondFactor", "", store.Succeeded, time.Minute, "user/ann")
	told()
	if list, err := mem.Actions(ctx, store.ActionFilter{KeyPrefix: "warned/", Limit: 10}); err != nil || len(list) != 10 ||
		!strings.HasPrefix(list[0].Detail, "nobody at first: The second step to sign in was reset for ann by jon") || !strings.HasPrefix(list[1].Detail, "nobody at first: The second step to sign in was reset for Lea Hoffmann by Ann Weber") {
		t.Fatalf("marks: %v %+v", err, list)
	}
	admins := func(context.Context) ([]cell.Reader, error) {
		return []cell.Reader{{Address: "ann@example.org"}, {Address: "bob@example.org"}}, nil
	}
	for range 2 {
		if err := notify.Later(ctx, h.server.Kube, mailed, admins, admins, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(sent)
	if len(sent) != 2 || !strings.HasPrefix(sent[0], "ann@example.org,bob@example.org,jon@example.org|2 messages from your cell that you missed|") || !strings.HasPrefix(sent[1], "lea@example.org|Did you know? Your second step to sign in was reset by Ann Weber|") {
		t.Fatalf("later: %q", sent)
	}
	h.server.Identity, h.server.Send = people, mailed

	// Changes made in the identity's own console reach the record and the
	// admins once each, also when the platform did not make them (E-264).
	people.changes = []keycloak.AdminChange{
		{ID: "ev1", At: now.Add(-time.Minute), By: "root", Kind: keycloak.AdminJoined, User: "bob"},
		{ID: "ev2", At: now.Add(-time.Minute), By: "", Kind: keycloak.RightsGranted, User: "lea", Roles: []string{"realm-admin"}},
		{ID: "ev3", At: now.Add(-time.Minute), By: "root", Kind: keycloak.SecondFactorRemoved, User: "ann"},
		{ID: "audit-off-1", At: now.Add(-time.Minute), Kind: keycloak.AuditOff},
	}
	all := told()
	for _, w := range []string{"The record of who changes sign-ins was off, and the cell turned it on again", "Bob Miller is a new admin, added by root|",
		"in the identity's own admin console", "|Did you know? Lea Hoffmann may now manage how everyone signs in, allowed by an admin of the identity|",
		"lea@example.org|Did you know? You may now manage how everyone signs in, allowed by an admin of the identity|",
		"ann@example.org|Did you know? Your second step to sign in was reset by root|", "|Did you know? The second step to sign in was reset for Ann Weber by root|"} {
		if !strings.Contains(all, w) {
			t.Errorf("nobody reads %q of the identity's changes:\n%s", w, all)
		}
	}
	if len(sent) != 6 {
		t.Errorf("%d mails of the identity's changes:\n%s", len(sent), all)
	}

	// A sensitive change an agent makes runs as a step of a plan or a
	// proposal it approves, and keeps the real change in its parts, not in
	// the name of the call around it (E-1352). The admins hear of it all the
	// same; the direct path is tested above.
	people.changes = nil
	withPart := func(action, actor, kind string, part store.Part, targets ...string) {
		t.Helper()
		at := now.Add(-time.Minute)
		n++
		if _, err := mem.RecordAction(ctx, store.Action{Key: fmt.Sprint("k", n), ActorKind: kind, Actor: actor, Action: action,
			Targets: targets, Outcome: store.Succeeded, StartedAt: at, EndedAt: &at, Parts: []store.Part{part},
			Task: map[bool]string{true: "people-1"}[kind == store.ByAgent]}); err != nil {
			t.Fatal(err)
		}
	}
	// An agent's approved proposal makes Bob an admin: the other admins hear
	// it, Bob is not warned that he is one.
	withPart("approveProposal", agent, store.ByAgent, store.Part{Action: "joinGroup", Targets: []string{"group/" + GroupAdmins, "user/bob"}}, "task/people-1", "group/"+GroupAdmins, "user/bob")
	if all := told(); len(sent) != 1 || !strings.HasPrefix(sent[0], "ann@example.org,jon@example.org|Did you know? Bob Miller is a new admin, added by the People agent|") {
		t.Errorf("admin made by an agent's proposal: %d\n%s", len(sent), all)
	}
	// A second factor reset run as a plan step reaches the same mails as the
	// direct call: the other admins and Lea herself.
	withPart("runPlan", "ann", store.ByPerson, store.Part{Action: "resetSecondFactor", Targets: []string{"user/lea"}}, "user/lea")
	if all := told(); len(sent) != 2 ||
		!strings.Contains(all, "The second step to sign in was reset for Lea Hoffmann by Ann Weber") ||
		!strings.Contains(all, "lea@example.org|Did you know? Your second step to sign in was reset by Ann Weber|") {
		t.Errorf("a second factor reset run as a plan step: %d\n%s", len(sent), all)
	}
	// A plan whose steps are harmless is no news.
	withPart("runPlan", agent, store.ByAgent, store.Part{Action: "setGuestApps", Targets: []string{"user/lea"}}, "user/lea")
	if all := told(); all != "" {
		t.Errorf("a harmless plan step warns:\n%s", all)
	}

	// A new admin set up through a plan's createUser step: the part carries
	// the group (identity.go), so the other admins hear it and the new admin
	// is not warned that they are one.
	withPart("approveProposal", agent, store.ByAgent, store.Part{Action: "createUser", Targets: []string{"user/bob", "group/" + GroupAdmins}}, "task/people-1", "user/bob", "group/"+GroupAdmins)
	if all := told(); len(sent) != 1 || !strings.HasPrefix(sent[0], "ann@example.org,jon@example.org|Did you know? Bob Miller is a new admin, added by the People agent|") {
		t.Errorf("a new admin set up through a plan's createUser step: %d\n%s", len(sent), all)
	}
}

// awayIdentity is an identity that names nobody.
type awayIdentity struct{ *fakeIdentity }

func (awayIdentity) ListUsers(context.Context) ([]keycloak.User, error) {
	return nil, errors.New("connection refused")
}

func (awayIdentity) Account(context.Context, string) (*keycloak.User, error) {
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
