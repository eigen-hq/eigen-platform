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
	return f.policyChanged, f.eventsFail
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
	return f.adminMade[id], f.eventsFail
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
	reads := k.fake.policyReads // each asks for the sign-in of every app
	if code, v := k.do("GET", "/v0/login-policy", "admin", nil); code != 200 || fmt.Sprint(v) != "map[passwordMinLength:12 secondFactorRequired:false]" || k.fake.policyReads != reads {
		t.Errorf("the page: %d %v, asked the identity %d times", code, v, k.fake.policyReads-reads)
	}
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
	if got := k.told(3); !strings.Contains(got, "by someone: passwords of 8 characters, 12 before|") || strings.Contains(got, "ask someone") || !strings.Contains(got, "the identity does not say by whom") {
		t.Fatalf("nobody knows who, the same as before:\n%s", got)
	}
	// Others after it, and then those again: news each time.
	k.fake.policy.PasswordMinLength = 9
	if got := k.told(3); strings.Count(got, "Did you know?") != 1 {
		t.Fatalf("others:\n%s", got)
	}
	k.fake.policy.PasswordMinLength = 8
	if got := k.told(3); strings.Count(got, "Did you know?") != 1 {
		t.Fatalf("those again:\n%s", got)
	}
}

// aged is what the API pods share, a day later: whatever ends by itself did.
type aged struct{ Shared }

func (a aged) PruneShared(ctx context.Context, prefix string, _ time.Duration) error {
	return a.Shared.PruneShared(ctx, prefix, -time.Hour)
}

// What was noted stays until something else is, and is this cell's alone.
func TestNotedSignInStays(t *testing.T) {
	k := newKeptCell(t)
	k.server.Shared = aged{&store.Memory{}}
	k.none("the first look", 1)
	k.fake.policy.SecondFactorRequired = false
	k.fake.users["bob"] = keycloak.User{Username: "bob", Name: "Bob Miller", Groups: []string{GroupAdmins}, Active: true}
	if err := k.server.PruneShared(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := k.told(3); strings.Count(got, "Did you know?") != 2 {
		t.Fatalf("told:\n%s", got)
	}
	if err := k.server.PruneShared(context.Background()); err != nil {
		t.Fatal(err)
	}
	if k.changed() == nil {
		t.Fatal("the way back is gone the next morning")
	}
	// The database of a lost cell in a new one: both start from what is there.
	k.server.cellIDs.Store("another cell")
	if c := k.changed(); c != nil {
		t.Fatalf("the lost cell's: %v", c)
	}
	k.fake.policy.PasswordMinLength = 10
	k.fake.users["lea"] = keycloak.User{Username: "lea", Name: "Lea Hoffmann", Groups: []string{GroupAdmins}, Active: true}
	k.none("restored into a new cell", 3)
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

	// A look that read the rules just before somebody set them.
	k.fake.policyFails = nil
	set := func(required bool) int {
		code, _ := k.do("PUT", "/v0/login-policy", "admin", map[string]any{"secondFactorRequired": required, "passwordMinLength": 12})
		return code
	}
	set(true)
	k.fake.policy.SecondFactorRequired = false
	k.none("read before it was set", 1)
	k.fake.policy.SecondFactorRequired = true
	k.none("set", 3)

	// Turning it back on fails: they still know, and it still goes back.
	k.fake.policy.SecondFactorRequired = false
	if got := k.told(3); strings.Count(got, "Did you know?") != 1 {
		t.Fatalf("told:\n%s", got)
	}
	k.fake.policyFails = errors.New("connection reset")
	if code := set(true); code < 500 {
		t.Fatalf("a failed way back: %d", code)
	}
	k.none("the way back failed", 3)
	if k.changed() == nil {
		t.Fatal("the way back is gone")
	}
	k.fake.policyFails = nil
	if set(true); k.changed() != nil {
		t.Fatal("it is back, and still changed")
	}

	// An API pod of an older version sets them during an update: it notes
	// nothing, but records it. What comes after counts from there.
	k.fake.policy.SecondFactorRequired = false
	k.record("setLoginPolicy", "", nil)
	k.none("set by an older version", 3)
	k.fake.policy.PasswordMinLength = 8
	if got := k.told(3); strings.Count(got, "passwords of 8 characters, 12 before") == 0 || strings.Contains(got, "not required") {
		t.Fatalf("after it:\n%s", got)
	}

	// The identity answers, but not who it was; then not at all.
	k.fake.policy.PasswordMinLength = 9
	k.fake.eventsFail = fmt.Errorf("%w: it starts", keycloak.ErrAway)
	k.clock = k.clock.Add(time.Minute)
	_ = k.watch(context.Background())
	if err := k.watch(context.Background()); !errors.Is(err, keycloak.ErrAway) {
		t.Fatalf("away: %v", err)
	}
	k.fake.eventsFail = errors.New("403 Forbidden")
	if got := k.told(3); strings.Count(got, "Did you know?") != 1 || !strings.Contains(got, "by someone") {
		t.Fatalf("no word of who:\n%s", got)
	}
}

// record is what Jon did through the platform just now, as an API pod of any
// version writes it down.
func (k *keptCell) record(action, detail string, parts []store.Part, targets ...string) {
	k.t.Helper()
	end := k.clock.Add(time.Second)
	if _, err := k.server.Actions.RecordAction(context.Background(), store.Action{Key: fmt.Sprint(action, k.clock), ActorKind: store.ByPerson, Actor: "jon", Action: action, Detail: detail,
		Targets: targets, Parts: parts, Outcome: store.Succeeded, StartedAt: k.clock.Add(time.Millisecond), EndedAt: &end}); err != nil {
		k.t.Fatal(err)
	}
}

// An account becomes an admin past the platform (E-1783).
func TestAdminMadePastThePlatform(t *testing.T) {
	k := newKeptCell(t)
	ctx := context.Background()
	// Made one while the first look is under way: it read the admins before.
	if err := k.server.NoteAdmins(ctx, "Kim"); err != nil {
		t.Fatal(err)
	}
	k.none("a cell from before E-1783", 1)
	k.fake.users["kim"] = keycloak.User{Username: "kim", Name: "Kim Berg", Groups: []string{GroupAdmins}, Active: true}
	k.none("a cell from before E-1783", 3)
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
	if strings.Count(got, "Did you know?") != 1 || !strings.Contains(got, "|Did you know? Bob Miller is a new admin, added by somebody with the platform's own key|") || !strings.Contains(got, at.Format(cell.Stamp)) || strings.Contains(got, "bob@example.org") || !strings.Contains(got, "https://console.example.org/team/bob") {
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

	// Taken away and given again, and the identity has no word of the second
	// time: the first one is no answer.
	leave := func(name string) {
		u := k.fake.users[name]
		u.Groups = nil
		k.fake.users[name] = u
	}
	k.fake.changes = nil
	leave("bob")
	k.none("no admin any more", 15)
	join("bob")
	if got := k.told(5); strings.Count(got, "Did you know?") != 1 || !strings.Contains(got, "Bob Miller is a new admin, added by someone|") {
		t.Fatalf("the second time:\n%s", got)
	}

	// By an API pod of an older version during an update, which notes nothing:
	// its own record tells it, with who it was.
	for name, record := range map[string]func(){
		"max": func() { k.record("changeGroupMembers", "added max", nil, "group/"+GroupAdmins, "user/max") },
		"zoe": func() {
			k.record("runPlan", "", []store.Part{{Action: partJoins, Targets: []string{"user/zoe", "group/" + GroupAdmins}}})
		},
	} {
		k.fake.users[name] = keycloak.User{Username: name, Name: name, Active: true}
		join(name)
		record()
		k.fake.adminMade["id-"+name] = &keycloak.AdminChange{ID: "own-" + name, At: k.clock.Add(300 * time.Millisecond), Kind: keycloak.AdminJoined, User: name, Key: true}
		if got := k.told(5); strings.Count(got, "Did you know?") != 1 || !strings.Contains(got, name+" is a new admin, added by Jon|") {
			t.Fatalf("%s, by an older version:\n%s", name, got)
		}
	}
}
