package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

type leaveHarness struct {
	*harness
	t    *testing.T
	now  time.Time
	mail *fakeMailboxes
	mem  *store.Memory
}

// newLeaveHarness is a cell on a Tuesday noon with a mail server and lea,
// jonas and mia, who have mailboxes.
func newLeaveHarness(t *testing.T) *leaveHarness {
	h := &leaveHarness{harness: newHarness(t), t: t, now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), mail: &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}, mem: &store.Memory{}}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = "cell-system", cell.OwnMail
	cm.Data = map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}
	if err := h.kube.Create(context.Background(), cm); err != nil {
		t.Fatal(err)
	}
	h.server.Now = func() time.Time { return h.now }
	h.server.Mailboxes, h.server.Actions = h.mail, h.mem
	for name, full := range map[string]string{"lea": "Lea Vogt", "jonas": "Jonas Keller", "mia": "Mia Brandt"} {
		h.want("POST", "/v0/users", "admin", map[string]any{"username": name, "name": full}, 201)
		h.want("POST", "/v0/users/"+name+"/mailbox", "admin", nil, 201)
	}
	return h
}

func (h *leaveHarness) want(method, path, token string, body any, code int) any {
	h.t.Helper()
	got, answer := h.do(method, path, token, body)
	if got != code {
		h.t.Fatalf("%s %s as %s: %d %v, want %d", method, path, token, got, answer, code)
	}
	return answer
}

func (h *leaveHarness) set(token string, in time.Duration, more map[string]any, code int) any {
	h.t.Helper()
	body := map[string]any{"at": h.now.Add(in).Format(time.RFC3339)}
	for k, v := range more {
		body[k] = v
	}
	return h.want("PUT", "/v0/users/lea/leave", token, body, code)
}

func (h *leaveHarness) user(name string) keycloak.User {
	f := h.server.Identity.(*fakeIdentity)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.users[name]
}

func (h *leaveHarness) change(name string, by func(*keycloak.User)) {
	f := h.server.Identity.(*fakeIdentity)
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[name]
	by(&u)
	f.users[name] = u
}

// told are the platform's own records of leaves, oldest first.
func (h *leaveHarness) told() []string {
	h.t.Helper()
	all, err := h.mem.Actions(context.Background(), store.ActionFilter{Limit: 100})
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, a := range slices.Backward(all) {
		if a.Action == leaveAction {
			out = append(out, a.Outcome+": "+a.Detail)
		}
	}
	return out
}

func TestLeaveSetMoveCancel(t *testing.T) {
	h := newLeaveHarness(t)
	for _, c := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{}, 400},
		{map[string]any{"at": "2026-12-22T11:59:00Z"}, 400},
		{map[string]any{"at": "2036-12-31T17:00:00Z"}, 400},
		{map[string]any{"at": "2026-12-31T17:00:00Z", "mailbox": "shared"}, 400},
		{map[string]any{"at": "2026-12-31T17:00:00Z", "reader": "jonas"}, 400},
		{map[string]any{"at": "2026-12-31T17:00:00Z", "mailbox": "shared", "reader": "lea"}, 404},
		{map[string]any{"at": "2026-12-31T17:00:00Z", "mailbox": "shared", "reader": "nobody"}, 404},
	} {
		h.want("PUT", "/v0/users/lea/leave", "admin", c.body, c.code)
	}
	// Who may remove a person may set the date, and nobody else.
	for _, who := range []string{"viewer", "auditor", "manager:sales"} {
		h.set(who, time.Hour, nil, 403)
		h.want("DELETE", "/v0/users/lea/leave", who, nil, 403)
	}
	h.want("DELETE", "/v0/users/lea/leave", "agent", nil, 403)
	h.want("PUT", "/v0/users/admin-user/leave", "admin", map[string]any{"at": "2026-12-31T17:00:00Z"}, 400)
	h.want("PUT", "/v0/users/admin/leave", "admin", map[string]any{"at": "2026-12-31T17:00:00Z"}, 403)

	v := h.want("PUT", "/v0/users/lea/leave", "admin", map[string]any{"at": "2026-12-31T18:00:00+01:00", "mailbox": "shared", "reader": "jonas"}, 200)
	if field(v, "leave", "at") != "2026-12-31T17:00:00Z" || field(v, "leave", "by") != "admin-user" || field(v, "leave", "reader") != "jonas" || field(v, "active") != true {
		t.Fatalf("set: %v", v)
	}
	if v = h.set("admin", 48*time.Hour, nil, 200); field(v, "leave", "at") != "2026-12-24T12:00:00Z" || field(v, "leave", "mailbox") != "stays" {
		t.Fatalf("moved: %v", v)
	}
	h.want("DELETE", "/v0/users/lea/leave", "admin", nil, 204)
	h.now = h.now.Add(72 * time.Hour)
	if err := h.server.runLeaves(context.Background()); err != nil {
		t.Fatal(err)
	}
	if u := h.user("lea"); !u.Active || u.Removed != nil || u.Leave != nil || len(h.told()) > 0 {
		t.Fatalf("a cancelled leave ran: %+v %v", u, h.told())
	}
}

// On the date the platform does what the goodbye does now: closed at once,
// the mailbox with its reader, gone 20 days later, told once.
func TestLeaveRuns(t *testing.T) {
	h := newLeaveHarness(t)
	h.set("admin", time.Hour, map[string]any{"mailbox": "shared", "reader": "jonas"}, 200)
	run := func() {
		t.Helper()
		if err := h.server.runLeaves(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	h.now = h.now.Add(time.Hour - time.Second)
	if run(); !h.user("lea").Active {
		t.Fatal("closed before the time")
	}
	// The cell was off when the time came: the next pass catches up.
	h.now = h.now.Add(5 * time.Hour)
	run()
	run()
	u := h.user("lea")
	if u.Active || u.Leave != nil || u.Removed == nil || !u.Removed.Equal(h.now) {
		t.Fatalf("after the date: %+v", u)
	}
	if got := h.told(); len(got) != 1 || !strings.HasPrefix(got[0], "succeeded: ") || !strings.Contains(got[0], "Jonas Keller reads their mailbox") {
		t.Fatalf("told %q", got)
	}
	if got := h.mail.access["lea"].Readers; !slices.Equal(got, []string{"jonas"}) {
		t.Fatalf("the mailbox is read by %v", got)
	}
	h.set("admin", time.Hour, nil, 409)
	if v := h.want("POST", "/v0/users/lea/unlock", "admin", nil, 200); field(v, "active") != true || field(v, "leave") != nil {
		t.Fatalf("restored: %v", v)
	}
}

// What fails after the access is closed is told once, stays on the person
// and is tried again; it never keeps a door open.
func TestLeaveRetries(t *testing.T) {
	ctx := context.Background()
	h := newLeaveHarness(t)
	h.set("admin", time.Hour, map[string]any{"mailbox": "shared", "reader": "jonas"}, 200)
	// Someone new has the username of the reader by now.
	h.change("jonas", func(u *keycloak.User) { u.UID = "uid-another" })
	h.now = h.now.Add(2 * time.Hour)
	for range 2 {
		if err := h.server.runLeaves(ctx); err == nil {
			t.Fatal("no error for a mailbox nobody can read")
		}
	}
	u := h.user("lea")
	if u.Active || u.Leave == nil || !u.Leave.Closed || !strings.Contains(u.Leave.Failed, "is not handed over") {
		t.Fatalf("after a failed step: %+v %+v", u, u.Leave)
	}
	if h.mail.shared["lea"] != nil {
		t.Fatal("shared with someone else of that name")
	}
	if got := h.told(); len(got) != 1 || !strings.HasPrefix(got[0], "failed: ") {
		t.Fatalf("told %q", got)
	}
	h.change("jonas", func(j *keycloak.User) { j.UID = u.Leave.ReaderID })
	if err := h.server.runLeaves(ctx); err != nil {
		t.Fatal(err)
	}
	if got := h.told(); h.user("lea").Leave != nil || len(got) != 2 || !strings.HasPrefix(got[1], "succeeded: ") {
		t.Fatalf("after the retry: %q", got)
	}
}

// A mailbox that is on its way to a shared one is told as that, and the
// platform finishes it without being asked again: an error before the
// address moved, one after, and an API that ended before it noted the shared
// mailbox.
func TestSharingGoesOn(t *testing.T) {
	ctx := context.Background()
	h := newLeaveHarness(t)
	h.mail.shareErr = errors.New("no room")
	v := h.want("POST", "/v0/users/mia/mailbox/share", "admin", map[string]any{"description": "Orders"}, 502)
	if s, _ := field(v, "detail").(string); !strings.Contains(s, "works as before") || h.mail.boxes["mia"] == nil {
		t.Fatalf("before the address moved: %v", v)
	}
	if err := h.server.finishShares(ctx); err != nil || h.mail.boxes["mia"] == nil {
		t.Fatalf("shared without being asked: %v", err)
	}
	h.mail.shareErr = fmt.Errorf("%w: gone away", stalwart.ErrSharing)
	if v := h.want("POST", "/v0/users/mia/mailbox/share", "admin", map[string]any{"description": "Orders"}, 502); field(v, "code") != "mailbox-half-shared" {
		t.Fatalf("after the address moved: %v", v)
	}
	if err := h.server.finishShares(ctx); err != nil {
		t.Fatal(err)
	}
	records, err := h.server.sharedRecords(ctx)
	if _, ok := records["mia"]; err != nil || !ok || h.mail.boxes["mia"] != nil || h.mail.shared["mia"].Description != "Orders" {
		t.Fatalf("not finished: %v %v %+v", err, records, h.mail.shared["mia"])
	}

	h.set("admin", time.Hour, map[string]any{"mailbox": "shared", "reader": "jonas"}, 200)
	if _, err := h.mail.ShareMailbox(ctx, "lea", "Lea Vogt"); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(2 * time.Hour)
	if err := h.server.runLeaves(ctx); err != nil {
		t.Fatal(err)
	}
	if got := h.told(); len(got) != 1 || !strings.Contains(got[0], "Jonas Keller reads their mailbox") || !slices.Equal(h.mail.access["lea"].Readers, []string{"jonas"}) {
		t.Fatalf("told %q, read by %v", got, h.mail.access["lea"].Readers)
	}
}

// Whoever set the date was an admin then. If the person is the only one
// left when it comes, they keep their access until there is another.
func TestLeaveOfTheOnlyAdmin(t *testing.T) {
	ctx := context.Background()
	h := newLeaveHarness(t)
	h.change("lea", func(u *keycloak.User) { u.Groups = []string{GroupAdmins} })
	h.set("admin", time.Hour, nil, 200)
	h.change("admin-user", func(u *keycloak.User) { u.Active = false })
	h.now = h.now.Add(2 * time.Hour)
	if err := h.server.runLeaves(ctx); err == nil || !strings.Contains(err.Error(), "nobody else is an admin") {
		t.Fatalf("the only admin: %v", err)
	}
	if u := h.user("lea"); !u.Active || u.Leave == nil || u.Leave.Failed == "" {
		t.Fatalf("the only admin left: %+v", u)
	}
	h.change("mia", func(u *keycloak.User) { u.Groups = []string{GroupAdmins} })
	if err := h.server.runLeaves(ctx); err != nil {
		t.Fatal(err)
	}
	if u := h.user("lea"); u.Active || u.Leave != nil {
		t.Fatalf("with another admin: %+v", u)
	}
}

// The identity takes no note for a superuser: the admins hear of it anyway, once.
func TestLeaveOfASuperuser(t *testing.T) {
	h := newLeaveHarness(t)
	h.set("admin", time.Hour, nil, 200)
	h.change("lea", func(u *keycloak.User) { u.Superuser = true })
	h.now = h.now.Add(2 * time.Hour)
	for range 2 {
		if err := h.server.runLeaves(context.Background()); err == nil {
			t.Fatal("a superuser left")
		}
	}
	if got := h.told(); len(got) != 1 || !strings.HasPrefix(got[0], "failed: Lea Vogt still has access") {
		t.Fatalf("told %q", got)
	}
}

// A mail server that is away keeps nobody's access open: the mail passwords
// go once it is back, as with a removal now (E-215).
func TestLeaveWithoutTheMailServer(t *testing.T) {
	h := newLeaveHarness(t)
	h.set("admin", time.Hour, map[string]any{"mailbox": "goes"}, 200)
	h.now = h.now.Add(2 * time.Hour)
	h.mail.revokeErr = errors.New("no answer")
	if err := h.server.runLeaves(context.Background()); err != nil {
		t.Fatal(err)
	}
	u := h.user("lea")
	if u.Active || !u.DropMailbox || u.Leave != nil {
		t.Fatalf("with the mail server away: %+v", u)
	}

	// One that runs and does not answer may still take the passwords: only the
	// next try can end that, and it is said once that there is one.
	h = newLeaveHarness(t)
	h.set("admin", time.Hour, map[string]any{"mailbox": "goes"}, 200)
	h.now = h.now.Add(2 * time.Hour)
	h.mail.revokeErr = errors.New("no answer")
	if err := h.kube.Create(context.Background(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "mail-1", Labels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}}}); err != nil {
		t.Fatal(err)
	}
	if err := h.server.runLeaves(context.Background()); err == nil {
		t.Fatal("no error for mail passwords that may still work")
	}
	if u = h.user("lea"); u.Active || u.Leave == nil || !strings.HasSuffix(u.Leave.Failed, "The platform tries again every minute.") || strings.Contains(u.Leave.Failed, "Next: ") {
		t.Fatalf("with a mail server that does not answer: %+v %+v", u, u.Leave)
	}
	h.mail.revokeErr = nil
	if err := h.server.runLeaves(context.Background()); err != nil {
		t.Fatal(err)
	}
	if u = h.user("lea"); u.Active || u.Leave != nil {
		t.Fatalf("once it answers: %+v", u)
	}
}

// An agent prepares a leave; it stands once an admin approved it.
func TestLeaveProposed(t *testing.T) {
	h := newLeaveHarness(t)
	v := h.set("agent", 9*24*time.Hour, nil, 202)
	if field(v, "operation") != "setLeave" || h.user("lea").Leave != nil {
		t.Fatalf("proposed: %v, leave %v", v, h.user("lea").Leave)
	}
	brief := []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}
	if err := h.server.Transcripts.Append(context.Background(), "uid-"+agentWork, 0, brief); err != nil {
		t.Fatal(err)
	}
	h.phase(agentWork, cellv1.RunWaitingForInput, "")
	h.want("POST", "/v0/tasks/"+agentWork+"/proposal/approve", "admin", map[string]any{"step": field(v, "step")}, 200)
	if l := h.user("lea").Leave; l == nil || l.By != "admin-user" || !l.At.Equal(h.now.Add(9*24*time.Hour)) {
		t.Fatalf("approved: %+v", l)
	}
}
