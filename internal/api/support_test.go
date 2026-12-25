package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func (f *fakeIdentity) Support(_ context.Context, username string) (*keycloak.SupportGrant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u := f.users[username]; u.Active {
		return u.Support, nil
	}
	return nil, nil
}

func (f *fakeIdentity) GrantSupport(_ context.Context, username string, g keycloak.SupportGrant) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	u.Active, u.Support = true, &g
	f.users[username] = u
	return u, nil
}

func (f *fakeIdentity) EndSupport(_ context.Context, username string) (keycloak.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return u, err
	}
	u.Active, u.Support = false, nil
	f.users[username] = u
	return u, nil
}

func actionsOf(t *testing.T, mem *store.Memory) []store.Action {
	t.Helper()
	as, err := mem.Actions(context.Background(), store.ActionFilter{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	return as
}

// supportHarness has one locked support account, sam.
func supportHarness(t *testing.T, objs ...client.Object) (*harness, *store.Memory) {
	h := newHarness(t, append([]client.Object{installed("notes", "oidc")}, objs...)...)
	id := h.server.Identity.(*fakeIdentity)
	id.users["sam"] = keycloak.User{Username: "sam", UID: "uid-sam", Name: "Sam Support", Groups: []string{GroupSupport}}
	id.groups[GroupSupport] = []string{"sam"}
	mem := &store.Memory{}
	h.server.Actions = mem
	h.server.SupportGate.Store(true)
	return h, mem
}

// A support account is locked until an admin lets it in; then it reads
// as a viewer does, fixes only at the fix level, and its grant ends at its
// time for the token it holds. Its reads are in the record.
func TestSupportAccess(t *testing.T) {
	h, mem := supportHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	const sam = "support:sam"

	if code, _ := h.do("GET", "/v0/apps", sam, nil); code != 403 {
		t.Errorf("support before any grant reads apps: %d", code)
	}
	h.server.SupportGate.Store(false)
	if code, _ := h.do("POST", "/v0/support", "admin", map[string]any{"reason": "x"}); code != 503 {
		t.Errorf("grant before the gate stands: %d", code)
	}
	h.server.SupportGate.Store(true)
	if code, body := h.do("POST", "/v0/support", "admin", map[string]any{"level": "look"}); code != 400 {
		t.Errorf("grant without a reason: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/support", "admin", map[string]any{"reason": "x", "minutes": 4321}); code != 400 {
		t.Errorf("grant past 72 hours: %d %v", code, body)
	}
	code, body := h.do("POST", "/v0/support", "admin", map[string]any{"reason": "the wiki is slow", "minutes": 60})
	if code != 200 || field(body, "open") != true || field(body, "level") != "look" || field(body, "username") != "sam" || field(body, "by") != "admin-user" {
		t.Fatalf("grant: %d %v", code, body)
	}
	if until := field(body, "until"); until != "2026-11-19T13:00:00Z" {
		t.Errorf("until %v", until)
	}
	if inv, _ := field(body, "invite").(string); !strings.HasPrefix(inv, "no invite went out: the cell sends no mail") {
		t.Errorf("invite without mail: %q", inv)
	}

	if code, _ := h.do("GET", "/v0/apps", sam, nil); code != 200 {
		t.Errorf("support looks at apps: %d", code)
	}
	if code, _ := h.do("GET", "/v0/users", sam, nil); code != 403 {
		t.Errorf("support reads people: %d", code)
	}
	if code, _ := h.do("POST", "/v0/apps/notes/restart", sam, map[string]any{}); code != 403 {
		t.Errorf("support at look restarts: %d", code)
	}
	reads := false
	for _, a := range actionsOf(t, mem) {
		if a.Actor == "sam" && a.Action == "listApps" && strings.Contains(a.Detail, "support (look until 2026-11-19 13:00 UTC, let in by admin-user)") {
			reads = true
		}
	}
	if !reads {
		t.Errorf("support's read is not in the record: %v", actionsOf(t, mem))
	}

	h.do("POST", "/v0/support", "admin", map[string]any{"account": "sam", "reason": "restart the wiki", "level": "fix", "minutes": 30})
	if code, body := h.do("POST", "/v0/apps/notes/restart", sam, map[string]any{}); code/100 != 2 {
		t.Errorf("support at fix restarts: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/support", sam, map[string]any{"account": "sam", "reason": "longer"}); code != 403 {
		t.Errorf("support lets itself in for longer: %d", code)
	}

	// Past its time the same token reads nothing, and the sweep locks it.
	h.server.Now = func() time.Time { return time.Date(2026, 11, 19, 12, 31, 0, 0, time.UTC) }
	if code, _ := h.do("GET", "/v0/apps", sam, nil); code != 403 {
		t.Errorf("support past its grant: %d", code)
	}
	if err := h.server.expireSupport(context.Background()); err != nil {
		t.Fatal(err)
	}
	if u := id.users["sam"]; u.Active || u.Support != nil {
		t.Errorf("after the sweep: %+v", u)
	}
	ended := false
	for _, a := range actionsOf(t, mem) {
		ended = ended || a.Action == "endSupport" && a.Detail == "support access ended at 2026-11-19 12:30 UTC"
	}
	if !ended {
		t.Error("the sweep's lock is not in the record")
	}

	// Only support access opens a support account; an admin ends it early.
	if code, _ := h.do("POST", "/v0/users/sam/unlock", "admin", nil); code != 409 {
		t.Errorf("plain unlock of a support account: %d", code)
	}
	// A removed one stays removed: restored, it would bring back a grant
	// still running.
	id = h.server.Identity.(*fakeIdentity)
	u := id.users["sam"]
	removed := time.Now()
	u.Removed = &removed
	id.users["sam"] = u
	if code, _ := h.do("POST", "/v0/users/sam/unlock", "admin", nil); code != 409 {
		t.Errorf("restoring a removed support account: %d", code)
	}
	if code, body := h.do("POST", "/v0/support", "admin", map[string]any{"reason": "x"}); code != 409 || !strings.Contains(fmt.Sprint(body), "Delete it now") {
		t.Errorf("letting a removed support account in: %d %v", code, body)
	}
	u.Removed = nil
	id.users["sam"] = u
	// With mail, the grant mails the invite.
	id.setMail(keycloak.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"})
	u = id.users["sam"]
	u.Email = "sam@example.org"
	id.users["sam"] = u
	if _, body := h.do("POST", "/v0/support", "admin", map[string]any{"reason": "again"}); field(body, "invite") != "an invite went to sam@example.org, valid until the access ends" {
		t.Errorf("invite with mail: %v", body)
	}
	if code, body := h.do("POST", "/v0/support/sam/end", "admin", nil); code != 200 || field(body, "open") != false {
		t.Errorf("end: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/support", "auditor", nil); code != 200 || len(body.([]any)) != 1 {
		t.Errorf("auditor lists support: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/support", "viewer", nil); code != 403 {
		t.Errorf("viewer lists support: %d", code)
	}
}

// The log of an app that reads credentials people entered may print them:
// support reads it no more than an agent does, an admin does (E-392).
func TestSupportCredentialLogs(t *testing.T) {
	keys := installed("keys", "oidc")
	keys.Spec.Needs.Credentials = []cellv1.Credential{{Name: "API_KEY"}}
	pod := func(app string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: app + "-0", Namespace: "app-" + app},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: app}}}}
	}
	h, _ := supportHarness(t, keys, pod("notes"), pod("keys"))
	if code, body := h.do("POST", "/v0/support", "admin", map[string]any{"reason": "the wiki is slow"}); code != 200 {
		t.Fatalf("grant: %d %v", code, body)
	}
	for _, read := range []struct {
		token, app string
		want       int
	}{{"support:sam", "notes", 200}, {"support:sam", "keys", 403}, {"admin", "keys", 200}} {
		if code, body := h.do("GET", "/v0/apps/"+read.app+"/logs", read.token, nil); code != read.want {
			t.Errorf("%s reads the log of %s: %d %v", read.token, read.app, code, body)
		}
	}
	// Support reads the other logs as an agent does: their end, without
	// secrets; a follow it asks for is the end too.
	if code, body := h.do("GET", "/v0/apps/notes/logs?follow=true", "support:sam", nil); code != 200 {
		t.Errorf("support follows a log: %d %v", code, body)
	}
	for role, want := range map[string]bool{RoleSupportLook: true, RoleSupportFix: true, RoleAgent: true, RoleAdmin: false} {
		if withholds(&Caller{Role: role}) != want {
			t.Errorf("%s withholds secrets: %v", role, !want)
		}
	}
}

// The sweep also locks a support account open without a grant.
func TestSupportSweepLocksUngranted(t *testing.T) {
	h, _ := supportHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	u := id.users["sam"]
	u.Active = true
	id.users["sam"] = u
	// An admin, a machine account and a superuser put in the group stay
	// what they are: open, and no support account.
	id.users["ada"] = keycloak.User{Username: "ada", Active: true, Groups: []string{GroupSupport, GroupAdmins}}
	id.users["bot"] = keycloak.User{Username: "bot", Active: true, Machine: true, Groups: []string{GroupSupport}}
	id.users["root"] = keycloak.User{Username: "root", Active: true, Superuser: true, Groups: []string{GroupSupport}}
	id.groups[GroupSupport] = append(id.groups[GroupSupport], "ada", "bot", "root")
	if err := h.server.expireSupport(context.Background()); err != nil {
		t.Fatal(err)
	}
	if id.users["sam"].Active {
		t.Error("an open support account without a grant stays open")
	}
	for _, name := range []string{"ada", "bot", "root"} {
		if !id.users[name].Active {
			t.Errorf("the sweep locked %s", name)
		}
	}
	if code, body := h.do("POST", "/v0/support", "admin", map[string]any{"account": "ada", "reason": "x"}); code != 404 {
		t.Errorf("letting an admin in as support: %d %v", code, body)
	}
}

// Nothing a support role may call outlives its grant: no people, rights,
// agents, tokens, settings or support access. Writes are an allowlist.
func TestSupportRoutes(t *testing.T) {
	h := newHarness(t)
	forbidden := []string{"/v0/users", "/v0/groups", "/v0/sso-clients", "/v0/login-policy", "/v0/support", "/v0/agents", "/v0/actions", "/v0/context", "/v0/me"}
	var writes []string
	for _, rt := range h.server.routes() {
		for _, role := range []string{RoleSupportLook, RoleSupportFix} {
			// A public route asks for no token at all.
			if rt.role == "" || !supportMay(role, rt) {
				continue
			}
			call := rt.method + " " + rt.path
			if slices.ContainsFunc(forbidden, func(p string) bool { return rt.path == p || strings.HasPrefix(rt.path, p+"/") }) {
				t.Errorf("%s may call %s", role, call)
			}
			if rt.method != http.MethodGet {
				writes = append(writes, role+" "+call)
			}
		}
	}
	slices.Sort(writes)
	// serveTools is the way of an assistant's calls, each checked for itself.
	want := []string{"support-fix POST /v0/apps/{name}/backups", "support-fix POST /v0/apps/{name}/restart", "support-fix POST /v0/apps/{name}/restore",
		"support-fix POST " + toolsPath, "support-look POST " + toolsPath}
	if !slices.Equal(writes, want) {
		t.Errorf("support writes %v, want %v", writes, want)
	}
}

// A support account reads no context index, not even what the company
// shares with everyone, and once its grant ends it calls nothing but
// whoami, writes open to everyone signed in included (E-405).
func TestSupportNoContext(t *testing.T) {
	h, _ := supportHarness(t)
	const sam = "support:sam"
	h.do("POST", "/v0/support", "admin", map[string]any{"reason": "the wiki is slow", "level": "fix", "minutes": 30})
	if code, _ := h.do("GET", "/v0/context", sam, nil); code != 403 {
		t.Errorf("support searches the context: %d", code)
	}
	if code, _ := h.do("GET", "/v0/whoami", sam, nil); code != 200 {
		t.Errorf("support asks who it is: %d", code)
	}
	h.server.Now = func() time.Time { return time.Date(2026, 11, 19, 12, 31, 0, 0, time.UTC) }
	if code, _ := h.do("POST", "/v0/context", sam, map[string]any{"title": "x", "body": "y"}); code != 403 {
		t.Errorf("support past its grant writes context: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/me/assistants", sam, nil); code != 403 {
		t.Errorf("support past its grant signs out assistants: %d", code)
	}
	if code, _ := h.do("GET", "/v0/whoami", sam, nil); code != 200 {
		t.Errorf("support past its grant asks who it is: %d", code)
	}
}
