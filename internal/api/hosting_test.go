package api

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func config(name string, data map[string]string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
}

func configData(t *testing.T, h *harness, name string) map[string]string {
	t.Helper()
	var cm corev1.ConfigMap
	if err := h.server.Kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &cm); err != nil {
		t.Fatal(err)
	}
	return cm.Data
}

// A hosted cell says where its plan is managed; any other says nothing of
// it, and a wrong profile is an error, not a missing link (E-473).
func TestHosting(t *testing.T) {
	h := newHarness(t)
	if code, body := h.do("GET", "/v0/hosting", "admin", nil); code != 200 || field(body, "plan") != nil {
		t.Errorf("a cell without a profile: %d %v", code, body)
	}
	h = newHarness(t, config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": "https://hosting.example/account"}))
	if code, body := h.do("GET", "/v0/hosting", "viewer", nil); code != 200 || field(body, "plan", "name") != "Example Hosting" || field(body, "plan", "url") != "https://hosting.example/account" {
		t.Errorf("a hosted cell: %d %v", code, body)
	}
	h = newHarness(t, config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": "https://hosting.example/account",
		"machinePrice": "9", "machineCurrency": "EUR", "machineDisk": "160Gi"}))
	if code, body := h.do("GET", "/v0/hosting", "viewer", nil); code != 200 || field(body, "plan", "machine", "price") != 9.0 || field(body, "plan", "machine", "disk") != float64(160<<30) {
		t.Errorf("a hosted cell with the price of a machine: %d %v", code, body)
	}
	h = newHarness(t, config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": "http://hosting.example"}))
	if code, _ := h.do("GET", "/v0/hosting", "admin", nil); code != 500 {
		t.Errorf("a wrong profile: %d", code)
	}
}

// The profile's support account comes once and locked, recorded; one an
// admin removed stays away (E-473).
func TestProfileSupport(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, config(cell.HostingProfile, map[string]string{"supportName": "Example support", "supportEmail": "support@hosting.example"}))
	id, mem := h.server.Identity.(*fakeIdentity), &store.Memory{}
	clear(id.users)
	h.server.Actions = mem
	for range 2 {
		if err := h.server.profileSupport(ctx); err != nil {
			t.Fatal(err)
		}
	}
	u, ok := id.users["support"]
	if !ok || len(id.users) != 1 || u.Active || u.Support != nil || u.Name != "Example support" || !slices.Equal(u.Groups, []string{GroupSupport}) {
		t.Errorf("the support account: %+v of %v", u, id.users)
	}
	if as := actionsOf(t, mem); len(as) != 1 || as[0].Action != "createUser" || as[0].Actor != operator {
		t.Errorf("the record: %v", as)
	}
	delete(id.users, "support")
	if err := h.server.profileSupport(ctx); err != nil || len(id.users) != 0 {
		t.Errorf("a removed support account is back: %v %v", id.users, err)
	}
}

// A host that hands the cell over leaves nothing of its own behind: the
// support account and the whole profile go, and an account the company made
// its own since stays (E-651).
func TestEndHosting(t *testing.T) {
	ctx := context.Background()
	profile := map[string]string{"over": "true", "supportAccount": "support", "machinePrice": "9"}
	for _, group := range []string{GroupSupport, GroupAdmins} {
		h := newHarness(t, config(cell.HostingProfile, profile))
		id := h.server.Identity.(*fakeIdentity)
		clear(id.users)
		id.users["support"] = keycloak.User{Username: "support", Groups: []string{group}}
		if code, body := h.do("GET", "/v0/hosting", "admin", nil); code != 200 || field(body, "plan") != nil {
			t.Errorf("while it is handed over: %d %v", code, body)
		}
		for range 2 {
			if err := h.server.profileSupport(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if _, stays := id.users["support"]; stays != (group == GroupAdmins) || len(configData(t, h, cell.HostingProfile)) != 0 {
			t.Errorf("%s: %v, profile %v", group, id.users, configData(t, h, cell.HostingProfile))
		}
	}
}

// The first person gets an admin account and the invite when the installer
// asks, and a new link while they have not come in (E-474).
func TestInviteFirst(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // the fake's invites start here
	first := func(t *testing.T, email string) (*harness, *fakeIdentity, func() map[string]string) {
		h := newHarness(t, config(cell.FirstAdminConfig, map[string]string{"email": email, "name": "Anna Example", "asked": now.Format(time.RFC3339)}))
		h.server.Now = func() time.Time { return now }
		id := h.server.Identity.(*fakeIdentity)
		clear(id.users)
		return h, id, func() map[string]string { return configData(t, h, cell.FirstAdminConfig) }
	}
	at := func(h *harness, d time.Duration) {
		h.server.Now = func() time.Time { return now.Add(d) }
	}

	t.Run("invited once, with the address the mail server takes", func(t *testing.T) {
		h, id, status := first(t, "anna@example.com")
		mem := &store.Memory{}
		h.server.Actions = mem
		if err := h.server.inviteFirst(ctx); err == nil || status()["answered"] != "" || !strings.Contains(status()["error"], "no mail server") {
			t.Errorf("without a mail server: %v %v", err, status())
		}
		id.setMail(keycloak.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"})
		for range 2 {
			if err := h.server.inviteFirst(ctx); err != nil {
				t.Fatal(err)
			}
		}
		u := id.users["anna"]
		if s := status(); len(id.users) != 1 || !u.First || !u.Active || !slices.Equal(u.Groups, []string{GroupAdmins}) ||
			s["answered"] != s["asked"] || s["invites"] != "1" || s["error"] != "" || s["username"] != "anna" || s["expires"] == "" {
			t.Errorf("%+v %v", u, s)
		}
		var did []string
		for _, a := range actionsOf(t, mem) {
			did = append(did, a.Action)
		}
		if slices.Sort(did); !slices.Equal(did, []string{"createUser", "inviteUser"}) {
			t.Errorf("the record: %v", did)
		}

		// Nobody came: a new link when the last one ended, four in all.
		for week := 1; week <= 6; week++ {
			at(h, time.Duration(week)*inviteValid+time.Minute)
			if err := h.server.inviteFirst(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if s := status(); s["invites"] != "4" || s["done"] != "false" {
			t.Errorf("after six weeks: %v", s)
		}
	})

	t.Run("in already", func(t *testing.T) {
		h, id, status := first(t, "anna@example.com")
		id.users["anna"] = keycloak.User{Username: "anna", Email: "Anna@example.com", Active: true, LastLogin: &now}
		if err := h.server.inviteFirst(ctx); err != nil || status()["done"] != "true" || status()["answered"] == "" || status()["invites"] != "0" {
			t.Errorf("%v %v", err, status())
		}
	})

	t.Run("another address takes the place of a wrong one", func(t *testing.T) {
		h, id, status := first(t, "ana@example.com")
		id.setMail(keycloak.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"})
		if err := h.server.inviteFirst(ctx); err != nil {
			t.Fatal(err)
		}
		if err := h.server.patchConfig(ctx, cell.FirstAdminConfig, map[string]string{"email": "anna@example.com", "asked": now.Add(time.Minute).Format(time.RFC3339)}); err != nil {
			t.Fatal(err)
		}
		if err := h.server.inviteFirst(ctx); err != nil {
			t.Fatal(err)
		}
		if _, old := id.users["ana"]; old || len(id.users) != 1 || status()["username"] != "anna" || status()["invites"] != "1" {
			t.Errorf("%v %v", id.users, status())
		}
	})

	t.Run("an old request is not tried for ever", func(t *testing.T) {
		h, id, status := first(t, "anna@example.com")
		at(h, 2*time.Hour)
		if err := h.server.inviteFirst(ctx); err != nil || len(id.users) != 0 || status()["answered"] != "" {
			t.Errorf("%v %v %v", err, id.users, status())
		}
	})

	t.Run("an account an admin removed stays away", func(t *testing.T) {
		h, id, status := first(t, "anna@example.com")
		id.setMail(keycloak.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"})
		if err := h.server.inviteFirst(ctx); err != nil {
			t.Fatal(err)
		}
		delete(id.users, "anna")
		at(h, inviteValid+time.Minute)
		if err := h.server.inviteFirst(ctx); err != nil || len(id.users) != 0 || status()["done"] != "true" {
			t.Errorf("%v %v %v", err, id.users, status())
		}
	})
}

func TestUsernameFor(t *testing.T) {
	users := []keycloak.User{{Username: "admin"}, {Username: "anna"}, {Username: "anna.example"}}
	for address, want := range map[string]string{
		"ben@example.com":                           "ben",
		"Ben.Miller@example.com":                    "ben.miller",
		"admin@example.com":                         "admin.example",
		"anna@example.com":                          "anna.example-2",
		"al@example.com":                            "al.example",
		"anna+cell@other.example":                   "anna.other",
		"'@x.example":                               "person",
		"o'neill@example.com":                       "o-neill",
		"a-very-long-local-part-indeed@example.com": "a-very-long-local-part-in",
	} {
		if got := usernameFor(address, users); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
}
