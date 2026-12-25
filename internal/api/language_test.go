package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

func (f *fakeIdentity) SetLanguage(_ context.Context, username, language string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.fakePerson(username)
	if err != nil {
		return err
	}
	u.Preferences.Language = language
	f.users[username] = u
	return nil
}

func (f *fakeIdentity) EnsureCompany(_ context.Context, name, language string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.company = name + ", " + language
	return nil
}

// Someone's language is their browser's when they first come by, and the
// first admin's becomes the company's (E-1130). After that both are what
// people say: another browser changes neither, and an assistant's call or an
// agent's teaches nothing. A task's claim says what its readers read.
func TestLanguage(t *testing.T) {
	asked, alert := pendingTask("ask-lang"), pendingTask("alert-lang")
	asked.Spec.Kind, asked.Spec.Requester = "ask", cellv1.Requester{Kind: "Human", Name: "viewer-user", ID: "uid-viewer-user"}
	board := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board"}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	board.Spec.Source.Image = &cellv1.ImageSource{Env: []corev1.EnvVar{{Name: "TITLE", Value: "{{ .cell.company }}"}}}
	far := (time.Now().UTC().Hour() + 12) % 24
	night := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: cell.Updates, Namespace: cell.SystemNamespace}, Data: map[string]string{"start": strconv.Itoa(far), "hours": "1"}}
	h := newHarness(t, asked, alert, board, night, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: cell.Company, Namespace: cell.SystemNamespace}, Data: map[string]string{"name": "Mueller Bau"}})
	f := h.server.Identity.(*fakeIdentity)
	f.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true, Groups: []string{GroupViewers}}
	comesBy := func(token, reads string) {
		t.Helper()
		req, _ := http.NewRequest("GET", h.srv.URL+"/v0/whoami", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept-Language", reads)
		resp, err := h.srv.Client().Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %v %v", token, resp, err)
		}
		_ = resp.Body.Close()
	}
	company := func() any {
		t.Helper()
		code, body := h.do("GET", "/v0/company", "admin", nil)
		if code != http.StatusOK || field(body, "name") != "Mueller Bau" {
			t.Fatalf("company: %d %v", code, body)
		}
		return field(body, "language")
	}

	comesBy("viewer", "en-US,en;q=0.9")
	if got := f.users["viewer-user"].Preferences.Language; got != "en" || company() != nil {
		t.Errorf("a viewer's first visit: %q, the company %v", got, company())
	}
	comesBy("assistant", "de")
	comesBy("admin", "fr-FR")
	if got := f.users["admin-user"].Preferences.Language; got != "" || company() != nil {
		t.Errorf("an assistant's call, a browser in French: %q, the company %v", got, company())
	}
	comesBy("admin", "de-DE,de;q=0.9,en;q=0.8")
	if got := f.users["admin-user"].Preferences.Language; got != "de" || company() != "de" || f.company != "Mueller Bau, de" {
		t.Errorf("the first admin: %q, the company %v, the sign-in %q", got, company(), f.company)
	}

	h.agentTask = ""
	for name, want := range map[string]string{"ask-lang": "en", "alert-lang": "de"} {
		if code, body := h.do("POST", "/v0/tasks/"+name+"/claim", "agent", nil); code != http.StatusOK || field(body, "language") != want {
			t.Errorf("claim of %s: %d %v", name, code, field(body, "language"))
		}
	}

	set := map[string]any{"length": "short", "words": "plain", "quietFrom": 0, "quietUntil": 0, "emergency": "mail", "language": "en"}
	if code, body := h.do("PUT", "/v0/me/preferences", "admin", set); code != http.StatusOK || field(body, "language") != "en" {
		t.Errorf("their own choice: %d %v", code, body)
	}
	for _, c := range []struct {
		body map[string]any
		code int
		want any
	}{
		{map[string]any{"name": "Mueller Bau", "language": "en"}, http.StatusOK, "en"},
		{map[string]any{"name": "Mueller Bau"}, http.StatusOK, "en"},
		{map[string]any{"name": "Mueller Bau", "language": "fr"}, http.StatusBadRequest, "en"},
	} {
		if code, body := h.do("PUT", "/v0/company", "admin", c.body); code != c.code || company() != c.want {
			t.Errorf("%v: %d %v, the company %v", c.body, code, body, company())
		}
	}

	// An app that shows the name starts anew for it, so it waits for the
	// night, and the answer says when that is (E-1247).
	if _, body := h.do("PUT", "/v0/company", "admin", map[string]any{"name": "Mueller Bau", "language": "de"}); field(body, "appsFrom") != nil {
		t.Errorf("no app speaks the company's language, and one waits: %v", body)
	}
	if _, body := h.do("PUT", "/v0/company", "admin", map[string]any{"name": "Mueller"}); !strings.Contains(fmt.Sprint(field(body, "appsFrom")), fmt.Sprintf("T%02d:00:00Z", far)) {
		t.Errorf("the app takes the name on at %v, not when the window opens", field(body, "appsFrom"))
	}
}
