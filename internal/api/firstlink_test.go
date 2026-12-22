package api

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The link an installation ends with makes one account that runs the cell,
// as often as its person needs before their first sign-in, and nothing after
// it (E-681).
func TestFirstLink(t *testing.T) {
	ctx := context.Background()
	made := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h := newHarness(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FirstLink, CreationTimestamp: metav1.NewTime(made)},
		Data: map[string][]byte{cell.FirstLinkToken: []byte("the-token")}})
	now := made.Add(time.Hour)
	h.server.Now = func() time.Time { return now }
	mem := &store.Memory{}
	h.server.Actions = mem
	id := h.server.Identity.(*fakeIdentity)
	clear(id.users)
	id.users["admin"] = keycloak.User{Username: "admin", Active: true, LastLogin: &made, Groups: []string{GroupAdmins}}
	call := func(method, token, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, h.srv.URL+"/v0/first-account", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		out, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(out)
	}
	over := func(what, token string) {
		t.Helper()
		for _, m := range []string{"GET", "POST"} {
			body := ""
			if m == "POST" {
				body = `{"name":"Eve","email":"eve@example.com"}`
			}
			if code, out := call(m, token, body); code != 404 || !strings.Contains(out, "link-over") {
				t.Errorf("%s, %s: %d %s", what, m, code, out)
			}
		}
	}

	over("no token", "")
	over("another token", "the-toke")
	if code, out := call("GET", "the-token", ""); code != 200 || strings.Contains(out, "email") {
		t.Errorf("a fresh link: %d %s", code, out)
	}
	for _, body := range []string{`{"name":"","email":"anna@example.com"}`, `{"name":"Anna","email":"anna"}`, `{"name":"<b>Anna","email":"anna@example.com"}`} {
		if code, out := call("POST", "the-token", body); code != 400 {
			t.Errorf("%s: %d %s", body, code, out)
		}
	}

	// A typo, then the right address, then the same once more.
	for _, email := range []string{"ana@example.com", "anna@example.com", "Anna@example.com"} {
		if code, out := call("POST", "the-token", `{"name":" Anna  Example ","email":"`+email+`"}`); code != 201 || !strings.Contains(out, "username") {
			t.Fatalf("%s: %d %s", email, code, out)
		}
	}
	if u := id.users["anna"]; len(id.users) != 2 || u.Name != "Anna Example" || !u.First || !slices.Equal(u.Groups, []string{GroupAdmins}) {
		t.Errorf("the accounts: %+v", id.users)
	}
	if code, out := call("GET", "the-token", ""); code != 200 || !strings.Contains(out, "anna@example.com") {
		t.Errorf("a link opened again: %d %s", code, out)
	}
	var did []string
	for _, a := range actionsOf(t, mem) {
		did = append(did, a.Action)
	}
	if slices.Sort(did); !slices.Equal(did, []string{"createUser", "createUser", "deleteUser", "inviteUser", "inviteUser", "inviteUser"}) {
		t.Errorf("the record: %v", did)
	}

	// An address someone has who does not run the cell is not the link's.
	id.users["tom"] = keycloak.User{Username: "tom", Email: "tom@example.com", Active: true}
	if code, out := call("POST", "the-token", `{"name":"Tom","email":"tom@example.com"}`); code != 409 {
		t.Errorf("someone else's address: %d %s", code, out)
	}

	key := client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FirstLink}
	if err := h.server.endFirstLink(ctx); err != nil || h.server.Kube.Get(ctx, key, &corev1.Secret{}) != nil {
		t.Errorf("the link went before anyone came in: %v", err)
	}
	now = made.Add(cell.FirstLinkValid + time.Minute)
	over("after a week", "the-token")

	now = made.Add(2 * time.Hour)
	id.users["anna"] = keycloak.User{Username: "anna", Name: "Anna Example", Email: "anna@example.com", Active: true, Groups: []string{GroupAdmins}, LastLogin: &now}
	over("someone runs the cell", "the-token")
	for range 2 {
		if err := h.server.endFirstLink(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.server.Kube.Get(ctx, key, &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Errorf("the link is still there: %v", err)
	}
	over("a used link", "the-token")
}
