package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Whose account was closed while their page is open reads that, and who can
// open it again. "Your sign-in ran out" would send them to a sign-in that
// refuses them.
func TestSignedOutSaysAnAccountIsClosed(t *testing.T) {
	gone := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	admins := []string{GroupAdmins}
	anna := keycloak.User{Username: "anna", UID: "u-anna", Name: "Anna Weber", Active: true, Groups: admins}
	jonas := keycloak.User{Username: "jonas", UID: "u-jonas", Name: "Jonas Klein", Active: true, Groups: admins}
	tom := keycloak.User{Username: "tom", UID: "u-tom", Name: "Tom Berg", Groups: []string{"site"}}
	petra := keycloak.User{Username: "petra", UID: "u-petra", Name: "Petra Lang", Groups: []string{GroupGuests}, Invite: &keycloak.InviteNote{By: "anna"}}
	with := func(u keycloak.User, f func(*keycloak.User)) keycloak.User { f(&u); return u }
	removed := func(u *keycloak.User) { u.Removed = &gone }
	noAdmin := with(anna, func(u *keycloak.User) { u.Groups = nil })
	for name, tt := range map[string]struct {
		was    keycloak.User
		users  []keycloak.User
		code   string
		says   []string
		people []string
	}{
		"who left": {tom, []keycloak.User{anna, jonas, with(tom, removed)}, "account-closed",
			[]string{"Your account here is closed", "The apps of Mueller Bau no longer open for you.", "If that is a mistake, ask Anna Weber or Jonas Klein, who can open it again until 14 January 2027."}, []string{"Anna Weber", "Jonas Klein"}},
		"deleted for good":                          {tom, []keycloak.User{anna}, "account-closed", []string{"ask Anna Weber, who can invite you again."}, []string{"Anna Weber"}},
		"an admin who left is not sent to themself": {anna, []keycloak.User{jonas, with(anna, removed)}, "account-closed", []string{"ask Jonas Klein, who can"}, []string{"Jonas Klein"}},
		"locked":                                 {tom, []keycloak.User{anna, tom}, "account-locked", []string{"Your account is locked for now", "Ask Anna Weber to unlock it."}, []string{"Anna Weber"}},
		"a guest's day":                          {petra, []keycloak.User{jonas, anna, with(petra, removed)}, "guest-closed", []string{"Your time as a guest here is over", "ask Anna Weber, who invited you and can let you in again."}, []string{"Anna Weber"}},
		"a guest of someone who is no admin now": {petra, []keycloak.User{jonas, noAdmin, with(petra, removed)}, "guest-closed", []string{"ask Jonas Klein, who can let you in again."}, []string{"Jonas Klein"}},
		"a guest whose host left":                {petra, []keycloak.User{jonas, with(anna, removed), with(petra, removed)}, "guest-closed", []string{"ask Jonas Klein, who can let you in again."}, []string{"Jonas Klein"}},
		"a locked guest":                         {petra, []keycloak.User{jonas, anna, petra}, "account-locked", []string{"Ask Anna Weber to unlock it."}, []string{"Anna Weber"}},
		"nobody runs it":                         {tom, []keycloak.User{with(tom, removed)}, "account-closed", []string{"ask whoever looks after the IT here, who can"}, nil},
		"still here":                             {anna, []keycloak.User{anna}, "signed-out", []string{"Your sign-in ran out", "Sign in again."}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Company}, Data: map[string]string{"name": "Mueller Bau"}})
			f := h.server.Identity.(*fakeIdentity)
			f.users = map[string]keycloak.User{}
			for _, u := range tt.users {
				f.users[u.Username] = u
			}
			h.server.Authenticate = func(context.Context, string) (*Caller, error) {
				return nil, &endedToken{was: Caller{ID: tt.was.UID, Username: tt.was.Username, Groups: tt.was.Groups, Role: RoleOf(tt.was.Groups)}}
			}
			status, body := h.do("GET", "/v0/me/apps", "old", nil)
			var e errorBody
			b, _ := json.Marshal(body)
			if err := json.Unmarshal(b, &e); err != nil || status != http.StatusUnauthorized {
				t.Fatalf("%d %s: %v", status, b, err)
			}
			var people []string
			said := e.Error + " | " + e.Detail
			for _, n := range e.Next {
				said += " | " + n.Text
				people = append(people, n.People...)
			}
			if e.Code != tt.code || !slices.Equal(people, tt.people) {
				t.Errorf("code %s, people %v: %s", e.Code, people, said)
			}
			for _, want := range tt.says {
				if !strings.Contains(said, want) {
					t.Errorf("%q is missing in: %s", want, said)
				}
			}
			if w := machineWords.FindString(said); w != "" {
				t.Errorf("%q is a word for machines: %s", w, said)
			}
		})
	}
}

// Only a token that was somebody's tells whose account it is about: one the
// platform never saw is told nothing.
func TestTokenThatEnded(t *testing.T) {
	on := true
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !on {
			_, _ = w.Write([]byte(`{"active":false}`))
			return
		}
		_, _ = w.Write([]byte(`{"active":true,"typ":"Bearer","sub":"u-tom","preferred_username":"tom","azp":"cell-console","exp":9999999999,"aud":"cell-platform"}`))
	}))
	defer identity.Close()
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	tokens := &Tokens{Introspect: identity.URL, ClientIDs: []string{"cell-console"}, HTTP: identity.Client(), TTL: 30 * time.Second, Now: func() time.Time { return now }}
	if _, err := tokens.Check(t.Context(), "tom's"); err != nil {
		t.Fatal(err)
	}
	on, now = false, now.Add(time.Minute)
	var ended *endedToken
	if _, err := tokens.Check(t.Context(), "tom's"); !errors.As(err, &ended) || ended.was.ID != "u-tom" || ended.was.Username != "tom" {
		t.Errorf("a token that ended: %v, %+v", err, ended)
	}
	if _, err := tokens.Check(t.Context(), "made up"); err == nil || errors.As(err, &ended) {
		t.Errorf("a token never seen: %v", err)
	}
}
