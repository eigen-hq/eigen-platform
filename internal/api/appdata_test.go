package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/connector"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An app a person turned Knowledge on for (E-920) is found and looked into
// by whoever may open it, and by an agent for them; by no one else, from the
// moment its groups change, and by nobody once it is off again.
func TestReadApp(t *testing.T) {
	ctx := context.Background()
	tasks := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "tasks"}, Spec: cellv1.AppSpec{Title: "Tasks", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
		Needs: cellv1.Needs{Database: &cellv1.Database{}}, Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}}}
	empty := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "empty"}, Spec: cellv1.AppSpec{Title: "Empty", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}, Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}}}
	h := newHarness(t, tasks, empty, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-tasks", Name: cell.AppContextSecret}, Data: map[string][]byte{cell.AppContextKey: []byte("tasks-key")}})
	h.server.ContextIndex = &store.Memory{}
	var looked connector.Look
	conn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		looked = connector.Look{}
		if r.URL.Path != cell.ConnectorLookPath || r.Header.Get("Authorization") != "Bearer tasks-key" || json.NewDecoder(r.Body).Decode(&looked) != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if looked.Place != "tasks" {
			http.Error(w, "there is no place \"users\"; there are tasks", http.StatusUnprocessableEntity)
			return
		}
		_ = json.NewEncoder(w).Encode(connector.Looked{Place: "tasks", Total: 1, Rows: []map[string]any{{"title": "Offer for Miller"}}})
	}))
	t.Cleanup(conn.Close)
	h.server.Apps = conn.URL
	// The agent is in a conversation of the admin's.
	id := h.server.Identity.(*fakeIdentity)
	opens := func(who ...string) {
		id.access = map[[2]string]bool{}
		for _, u := range who {
			id.access[[2]string{u, "tasks"}] = true
		}
		h.server.rights.m = nil // what it was a moment ago
	}
	opens("admin-user", "viewer-user")
	var task cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Annotations[assistantAnnotation] = "false"
	if err := h.kube.Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	change := func(f func(*cellv1.App)) {
		t.Helper()
		var a cellv1.App
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "tasks"}, &a); err != nil {
			t.Fatal(err)
		}
		f(&a)
		if err := h.kube.Update(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}
	look := func(token, place string) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/apps/tasks/data", token, map[string]any{"place": place, "where": []any{map[string]any{"column": "done", "is": "is", "value": "no"}}})
	}

	// Off until a person says so: the page offers it, and nothing comes in.
	_, body := h.do("GET", "/v0/apps/tasks", "admin", nil)
	if k := field(body, "knowledge"); field(k, "data") != true || field(k, "off") != true {
		t.Errorf("before: %v", k)
	}
	if code, body := look("admin", "tasks"); code != 409 || !strings.Contains(fmt.Sprint(field(body, "next")), "updateApp") {
		t.Errorf("a look before: %d %v", code, body)
	}
	docs := map[string]any{"report": map[string]any{"total": 1, "places": []any{map[string]any{"name": "tasks", "kind": "table", "title": "Tasks", "found": 1, "read": 1, "columns": []any{map[string]any{"name": "done", "kind": "yesno"}}},
		map[string]any{"name": "salaries", "kind": "table", "title": "Salaries", "found": 9, "read": 0, "skipped": "leftOut"}}},
		"documents": []any{map[string]any{"id": "tasks/1", "kind": "document", "title": "Offer for Miller", "body": "Due: Friday", "version": "a"}}}
	if code, _ := h.do("POST", "/v0/apps/tasks/documents", "tasks-key", docs); code != 401 {
		t.Errorf("it writes before: %d", code)
	}

	// Turning it on is a change of its own, for an app that holds something.
	if code, body := h.do("PATCH", "/v0/apps/empty", "admin", map[string]any{"patch": map[string]any{"knowledge": map[string]any{"read": true}}}); code != 409 || !strings.Contains(fmt.Sprint(body), "nothing here") {
		t.Errorf("an app without data: %d %v", code, body)
	}
	if code, body := h.do("PATCH", "/v0/apps/tasks", "admin", map[string]any{"patch": map[string]any{"knowledge": map[string]any{"read": true}}}); code != 202 {
		t.Fatalf("turning it on: %d %v", code, body)
	}
	change(func(a *cellv1.App) { a.Spec.Knowledge = &cellv1.Knowledge{Read: true} })
	if code, body := h.do("POST", "/v0/apps/tasks/documents", "tasks-key", docs); code != 200 {
		t.Fatalf("write: %d %v", code, body)
	}
	_, body = h.do("GET", "/v0/apps/tasks", "admin", nil)
	if k := field(body, "knowledge"); field(k, "off") != false || field(k, "entries") != float64(1) || len(field(k, "places").([]any)) != 2 || field(field(k, "places").([]any)[0], "columns") != nil {
		t.Errorf("its page: %v", k)
	}
	finds := func(want map[string]int) {
		t.Helper()
		for token, n := range want {
			code, body := h.do("GET", "/v0/context?q=Miller", token, nil)
			if code != 200 || len(body.([]any)) != n {
				t.Errorf("%s finds %v (%d), want %d", token, body, code, n)
			}
			if code, body := look(token, "tasks"); code != map[bool]int{true: 200, false: 403}[n > 0] || code == 200 && field(body, "total") != float64(1) {
				t.Errorf("%s looks: %d %v", token, code, body)
			}
		}
	}
	finds(map[string]int{"viewer": 1, "assistant": 1, "agent": 1})
	if !slices.Equal(looked.Where, []connector.Where{{Column: "done", Is: "is", Value: "no"}}) {
		t.Errorf("the app was asked %+v", looked)
	}
	// What an agent read for one person is not for the other admins.
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil || !task.Status.Private {
		t.Errorf("the agent's task is not private: %v", err)
	}
	code, body := h.do("GET", "/v0/apps/tasks/data", "viewer", nil)
	if places := field(body, "places").([]any); code != 200 || len(places) != 1 || field(places[0], "columns") == nil {
		t.Errorf("what it is made of: %d %v", code, body)
	}
	if code, body := look("viewer", "users"); code != 400 || !strings.Contains(fmt.Sprint(body), "there are tasks") {
		t.Errorf("a place that is not there: %d %v", code, body)
	}

	// While it waits for its setup it opens to the admins alone, whoever it
	// is for later, and so does what is in it (E-420).
	opens("admin-user")
	change(func(a *cellv1.App) { a.Spec.FirstSignIn = &cellv1.FirstSignIn{Way: "wizard", Pending: true} })
	finds(map[string]int{"viewer": 0, "assistant": 1, "agent": 1})
	opens("admin-user", "viewer-user")
	change(func(a *cellv1.App) { a.Spec.FirstSignIn.Pending = false })
	finds(map[string]int{"viewer": 1, "assistant": 1})

	// Only the admins' from now on: the others lose it at once.
	change(func(a *cellv1.App) { a.Spec.Access.Groups = []string{GroupAdmins} })
	opens("admin-user")
	finds(map[string]int{"viewer": 0, "assistant": 1, "agent": 1})

	// Paused it stands still, and what was read stays.
	change(func(a *cellv1.App) { a.Spec.Paused = true })
	if code, _ := look("admin", "tasks"); code != 409 {
		t.Errorf("a look while it is paused: %d", code)
	}
	if err := h.server.sweepAppEntries(ctx); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("GET", "/v0/context?q=Miller", "assistant", nil); len(body.([]any)) != 1 {
		t.Errorf("while it is paused: %v", body)
	}
	change(func(a *cellv1.App) { a.Spec.Paused, a.Spec.Knowledge = false, nil })
	if _, body := h.do("GET", "/v0/context?q=Miller", "assistant", nil); len(body.([]any)) != 0 {
		t.Errorf("turned off: %v", body)
	}
	if err := h.server.sweepAppEntries(ctx); err != nil {
		t.Fatal(err)
	}
	if w, _ := h.server.ContextIndex.AppWriting(ctx, "tasks"); w != nil && w.Entries > 0 {
		t.Errorf("left after it was turned off: %+v", w)
	}
}
