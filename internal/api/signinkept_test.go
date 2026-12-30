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
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func (f *fakeIdentity) PolicyChanged(context.Context, keycloak.LoginPolicy, keycloak.LoginPolicy, time.Time) (*keycloak.PolicyChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.policyChanged, nil
}

func (f *fakeIdentity) Admins(context.Context) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for name, u := range f.users {
		if slices.Contains(u.Groups, GroupAdmins) || slices.Contains(f.groups[GroupAdmins], name) {
			out[strings.ToLower(name)] = "id-" + name // as the identity keeps it
		}
	}
	return out, nil
}

func (f *fakeIdentity) AdminMade(_ context.Context, id string) (*keycloak.AdminChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.adminMade[id], nil
}

// keptCell is a cell with three admins whose changes past the platform are
// watched, and what the admins are mailed.
type keptCell struct {
	*harness
	t     *testing.T
	fake  *fakeIdentity
	clock time.Time
	watch func(context.Context) error
	sent  []string
}

func newKeptCell(t *testing.T) *keptCell {
	h := newHarness(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}})
	k := &keptCell{harness: h, t: t, fake: h.server.Identity.(*fakeIdentity), clock: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	h.server.Actions = &store.Memory{}
	h.server.Now = func() time.Time { return k.clock }
	h.server.Identity = h.server.Noting(k.fake)
	k.fake.policy = keycloak.LoginPolicy{SecondFactorRequired: true, PasswordMinLength: 12}
	k.fake.users = map[string]keycloak.User{}
	for _, n := range []string{"ann", "jon"} {
		k.fake.users[n] = keycloak.User{Username: n, Name: strings.ToUpper(n[:1]) + n[1:], Email: n + "@example.org", Groups: []string{GroupAdmins}, Active: true}
	}
	k.fake.users["bob"] = keycloak.User{Username: "bob", Name: "Bob Miller", Email: "bob@example.org", Active: true}
	k.fake.groups[GroupAdmins] = nil
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		k.sent = append(k.sent, strings.Join(to, ",")+"|"+subject+"|"+body)
		return nil
	}
	k.watch = h.server.watchSignIn()
	return k
}

// told are the mails after so many minutes, a look at each.
func (k *keptCell) told(minutes int) string {
	k.t.Helper()
	k.sent = nil
	for range minutes {
		k.clock = k.clock.Add(time.Minute)
		if err := errors.Join(k.watch(context.Background()), k.server.warnSecurity(context.Background())); err != nil {
			k.t.Fatal(err)
		}
	}
	slices.Sort(k.sent)
	return strings.Join(k.sent, "\n===\n")
}

func (k *keptCell) none(when string, minutes int) {
	k.t.Helper()
	if got := k.told(minutes); got != "" {
		k.t.Fatalf("%s: told\n%s", when, got)
	}
}

func (k *keptCell) changed() map[string]any {
	k.t.Helper()
	code, v := k.do("GET", "/v0/login-policy", "admin", nil)
	if code != 200 {
		k.t.Fatalf("read: %d %v", code, v)
	}
	m, _ := v.(map[string]any)
	c, _ := m["changed"].(map[string]any)
	return c
}

// Somebody turns the second factor off past the platform: the admins hear of
// it once, with since when, and one call puts it back (E-1783).
func TestLoginPolicyChangedPastThePlatform(t *testing.T) {
	k := newKeptCell(t)
	k.none("a cell from before E-1783", 3)
	set := func(required bool, length int) {
		t.Helper()
		if code, v := k.do("PUT", "/v0/login-policy", "admin", map[string]any{"secondFactorRequired": required, "passwordMinLength": length}); code != 200 {
			t.Fatalf("set: %d %v", code, v)
		}
	}
	set(false, 12)
	k.none("turned off by an admin", 3)
	set(true, 12)
	k.none("turned on by an admin", 3)

	k.fake.policy.SecondFactorRequired = false
	k.fake.policyChanged = &keycloak.PolicyChange{At: time.Date(2026, 12, 25, 14, 3, 0, 0, time.UTC), Key: true}
	k.none("the first look, it may be under way", 1)
	if c := k.changed(); c != nil {
		t.Fatalf("said before it is sure: %v", c)
	}
	got := k.told(5)
	if strings.Count(got, "Did you know?") != 1 || !strings.HasPrefix(got, "ann@example.org,jon@example.org|Did you know? Two-factor sign-in is not required any more, changed outside the platform by somebody with the platform's own key|") {
		t.Fatalf("told:\n%s", got)
	}
	for _, want := range []string{"2026-12-25 14:03 UTC", "Turn it back on", "https://console.example.org/access", "tell the Ops agent right away"} {
		if !strings.Contains(got, want) {
			t.Errorf("the mail misses %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ask somebody") {
		t.Errorf("asks nobody:\n%s", got)
	}
	c := k.changed()
	if c == nil || c["at"] != "2026-12-25T14:03:00Z" || fmt.Sprint(c["was"]) != "map[passwordMinLength:12 secondFactorRequired:true]" {
		t.Fatalf("changed: %v", c)
	}
	k.watch = k.server.watchSignIn() // the API starts again
	k.none("told already", 5)

	set(true, 12)
	if c := k.changed(); c != nil {
		t.Errorf("put back, and still changed: %v", c)
	}
	k.none("put back", 3)

	// Again, and it is kept this time: what is there counts from now on.
	k.fake.policy.SecondFactorRequired = false
	if got := k.told(3); strings.Count(got, "Did you know?") != 1 {
		t.Fatalf("the second time:\n%s", got)
	}
	set(false, 12)
	k.none("kept", 3)

	// By name, both rules at once, and back in the identity itself.
	k.fake.policy = keycloak.LoginPolicy{SecondFactorRequired: true, PasswordMinLength: 8}
	k.fake.policyChanged = &keycloak.PolicyChange{At: k.clock, By: "jon"}
	got = k.told(3)
	if !strings.HasPrefix(got, "ann@example.org|Did you know? The sign-in rules were changed outside the platform by Jon: two-factor sign-in required; passwords of 8 characters, 12 before|") ||
		!strings.Contains(got, "ask Jon") || strings.Contains(got, "Turn it back on") {
		t.Fatalf("by name:\n%s", got)
	}
	k.fake.policy = keycloak.LoginPolicy{PasswordMinLength: 12}
	k.none("back in the identity", 3)
	k.fake.policy.PasswordMinLength, k.fake.policyChanged = 8, nil
	if got := k.told(3); !strings.Contains(got, "by an admin of the identity: passwords of 8 characters, 12 before|") {
		t.Fatalf("nobody knows who, the same as before:\n%s", got)
	}
}

// A change through the platform that is under way, or fails halfway, is no
// change past it.
func TestLoginPolicyUnderWay(t *testing.T) {
	k := newKeptCell(t)
	k.none("the first look", 1)
	k.fake.policyFails = errors.New("connection reset")
	if code, _ := k.do("PUT", "/v0/login-policy", "admin", map[string]any{"secondFactorRequired": false, "passwordMinLength": 12}); code < 500 {
		t.Fatalf("a failed set: %d", code)
	}
	k.fake.policy.SecondFactorRequired = false // some of it went through
	k.none("failed halfway", 4)
}

// An account becomes an admin past the platform (E-1783).
func TestAdminMadePastThePlatform(t *testing.T) {
	k := newKeptCell(t)
	k.none("a cell from before E-1783", 3)
	ctx := context.Background()
	join := func(name string) {
		u := k.fake.users[name]
		u.Groups = []string{GroupAdmins}
		k.fake.users[name] = u
	}
	// Through the platform, by whatever way.
	if _, err := k.server.Identity.ChangeGroupMembers(ctx, GroupAdmins, []string{"bob"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := k.server.Identity.CreateUser(ctx, keycloak.User{Username: "Eve", Email: "eve@example.org", Groups: []string{GroupAdmins}}, ""); err != nil {
		t.Fatal(err)
	}
	k.none("made admins by the platform", 15)

	if _, err := k.server.Identity.ChangeGroupMembers(ctx, GroupAdmins, nil, []string{"bob"}); err != nil {
		t.Fatal(err)
	}
	k.none("no admin any more", 1)
	join("bob")
	at := k.clock.Add(-26 * time.Hour)
	k.fake.adminMade = map[string]*keycloak.AdminChange{"id-bob": {ID: "e1", At: at, Kind: keycloak.AdminJoined, User: "bob", Key: true}}
	got := k.told(5)
	if strings.Count(got, "Did you know?") != 1 || !strings.Contains(got, "|Did you know? Bob Miller is a new admin, added by somebody with the platform's own key|") || !strings.Contains(got, at.Format(cell.Stamp)) || strings.Contains(got, "bob@example.org") {
		t.Fatalf("told:\n%s", got)
	}

	// The identity's own console: its event tells it already (E-264).
	k.fake.users["lea"] = keycloak.User{Username: "lea", Name: "Lea Hoffmann", Email: "lea@example.org", Active: true}
	join("lea")
	ch := keycloak.AdminChange{ID: "e2", At: k.clock, By: "jon", Kind: keycloak.AdminJoined, User: "lea"}
	k.fake.changes = []keycloak.AdminChange{ch}
	k.fake.adminMade["id-lea"] = &ch
	if got := k.told(5); strings.Count(got, "Did you know?") != 1 || !strings.Contains(got, "Lea Hoffmann is a new admin, added by Jon|") {
		t.Fatalf("from the console:\n%s", got)
	}
}
