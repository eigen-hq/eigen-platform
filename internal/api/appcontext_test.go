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
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An own app writes its documents with its key; its word names author and
// readers, in the cell's accounts and groups (E-239).
func TestAppDocuments(t *testing.T) {
	app := func(name string, context bool, mode string, groups ...string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.AppSpec{Needs: cellv1.Needs{Context: context}, Access: cellv1.Access{Groups: groups, Auth: cellv1.Auth{Mode: mode}}}}
	}
	key := func(app, k string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + app, Name: cell.AppContextSecret}, Data: map[string][]byte{cell.AppContextKey: []byte(k)}}
	}
	h := newHarness(t, app("wiki", true, "oidc", "sales"), key("wiki", "wiki-key"), app("plain", false, "oidc"), key("plain", "plain-key"),
		app("local", true, "none"), key("local", "local-key"))
	ix := &store.Memory{}
	h.server.ContextIndex = ix
	id := h.server.Identity.(*fakeIdentity)
	id.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true}
	id.groups["sales"] = []string{}
	doc := func(id, kind, title, author string, readers ...string) map[string]any {
		return map[string]any{"id": id, "kind": kind, "title": title, "body": title + " text.", "author": author, "readers": readers}
	}
	put := func(app, k string, body map[string]any) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/apps/"+app+"/documents", k, body)
	}

	one := map[string]any{"documents": []any{doc("1", "document", "Onboarding", "viewer-user", "*")}}
	for _, c := range []struct{ app, key string }{{"wiki", ""}, {"wiki", "plain-key"}, {"plain", "plain-key"}, {"gone", "wiki-key"}} {
		if code, _ := put(c.app, c.key, one); code != 401 {
			t.Errorf("app %s with key %q: %d", c.app, c.key, code)
		}
	}
	if code, body := put("wiki", "wiki-key", map[string]any{"documents": []any{doc("1", "page", "Onboarding", "")}}); code != 400 {
		t.Errorf("an unknown kind: %d %v", code, body)
	}
	code, body := put("wiki", "wiki-key", map[string]any{"documents": []any{
		doc("1", "document", "Onboarding", "viewer-user", "*"),
		doc("2", "ticket", "Payroll", "ghost", "user:ghost", "group:nope"),
		doc("3", "person", "Bob", "admin-user", "user:viewer-user", "group:sales"),
	}})
	if code != 200 || field(body, "written") != float64(3) {
		t.Fatalf("write: %d %v", code, body)
	}
	es, _ := ix.ContextEntries(context.Background(), store.ContextQuery{Apps: []string{"wiki"}, Principals: []string{"*", "group:sales", "user:uid-viewer-user"}, User: "app:wiki", Limit: 10})
	got := map[string]store.ContextEntry{}
	for _, e := range es {
		got[e.ExternalID] = e
	}
	if e := got["1"]; e.OwnerID != "uid-viewer-user" || !slices.Equal(e.Readers, []string{"group:sales"}) || e.Kind != "document" {
		t.Errorf("everyone in an app of sales: %+v", e)
	}
	if e := got["2"]; e.Owner != "app:wiki" || e.OwnerID != "app:wiki" || len(e.Readers) != 0 {
		t.Errorf("an unknown author and readers: %+v", e)
	}
	if e := got["3"]; e.OwnerID != "uid-admin-user" || !slices.Equal(e.Readers, []string{"group:sales", "user:uid-viewer-user"}) {
		t.Errorf("a person and a group: %+v", e)
	}
	// An app with accounts of its own names no one of the cell.
	if code, body := put("local", "local-key", map[string]any{"documents": []any{doc("1", "document", "Notes", "admin-user", "*", "user:viewer-user", "group:sales")}}); code != 200 {
		t.Fatalf("local write: %d %v", code, body)
	}
	if es, _ := ix.ContextEntries(context.Background(), store.ContextQuery{Apps: []string{"local"}, Principals: []string{"*"}, User: "app:local", Limit: 10}); len(es) != 1 ||
		es[0].OwnerID != "app:local" || !slices.Equal(es[0].Readers, []string{"*"}) {
		t.Errorf("an app's own names: %+v", es)
	}
	if code, body := put("local", "local-key", map[string]any{"deleted": []string{"1"}}); code != 200 || field(body, "deleted") != float64(1) {
		t.Errorf("local delete: %d %v", code, body)
	}
	// Its author reads it and changes nothing of it.
	code, body = h.do("GET", "/v0/context", "viewer", nil)
	if code != 200 || len(body.([]any)) != 2 || field(body.([]any)[0], "mine") != false || field(body.([]any)[0], "externalId") == nil {
		t.Fatalf("the author's search: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/context/"+field(body.([]any)[1], "id").(string), "viewer", nil); code != 404 {
		t.Errorf("the author deleted the app's entry: %d", code)
	}
	// While the app waits for its setup nobody but an admin (TestReadApp)
	// finds or opens what it wrote, whoever its entries name (E-420).
	pending := func(on bool) {
		t.Helper()
		var w cellv1.App
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "wiki"}, &w); err != nil {
			t.Fatal(err)
		}
		w.Spec.FirstSignIn = &cellv1.FirstSignIn{Way: "wizard", Pending: on}
		if err := h.kube.Update(context.Background(), &w); err != nil {
			t.Fatal(err)
		}
	}
	pending(true)
	entry := "/v0/context/" + field(body.([]any)[1], "id").(string)
	if code, body := h.do("GET", "/v0/context", "viewer", nil); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("before its setup the viewer finds: %d %v", code, body)
	}
	if code, _ := h.do("GET", entry, "viewer", nil); code != 404 {
		t.Errorf("before its setup the viewer opens an entry: %d", code)
	}
	pending(false)
	if code, _ := h.do("GET", entry, "viewer", nil); code != 200 {
		t.Errorf("after its setup the viewer opens an entry: %d", code)
	}
	if code, body := put("wiki", "wiki-key", map[string]any{"deleted": []string{"1", "9"}}); code != 200 || field(body, "deleted") != float64(1) {
		t.Errorf("delete: %d %v", code, body)
	}
	// An app that no longer writes takes its entries along.
	var w cellv1.App
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "wiki"}, &w); err != nil {
		t.Fatal(err)
	}
	w.Spec.Needs.Context = false
	if err := h.kube.Update(context.Background(), &w); err != nil {
		t.Fatal(err)
	}
	if err := h.server.sweepAppEntries(context.Background()); err != nil {
		t.Fatal(err)
	}
	if es, _ := ix.ContextEntries(context.Background(), store.ContextQuery{User: "app:wiki", Principals: []string{"*", "group:sales"}, Limit: 10}); len(es) != 0 {
		t.Errorf("left after the sweep: %+v", es)
	}
}

// An app that cannot say who reads a document marks it check; at each
// read the API asks the app, at its manifest's address, which the person
// may read, and leaves out the rest, all of them if it does not answer
// (E-241).
func TestAppDocumentsChecked(t *testing.T) {
	notes := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Context: true},
		Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}, ContextCheck: &cellv1.ContextCheck{Path: "/check"}}}
	plain := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "plain"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Context: true}, Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}}}
	key := func(app, k string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + app, Name: cell.AppContextSecret}, Data: map[string][]byte{cell.AppContextKey: []byte(k)}}
	}
	h := newHarness(t, notes, key("notes", "notes-key"), plain, key("plain", "plain-key"))
	ix := &store.Memory{}
	h.server.ContextIndex = ix
	h.server.Identity.(*fakeIdentity).users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true}
	// The app lets viewer-user read 1 and admin-user 2; it also names an id
	// it was not asked about.
	var asked []string
	broken := false
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			User string   `json:"user"`
			IDs  []string `json:"ids"`
		}
		if r.URL.Path != "/check" || r.Header.Get("Authorization") != "Bearer notes-key" || json.NewDecoder(r.Body).Decode(&req) != nil || broken {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		asked = append(asked, req.User)
		may := map[string][]string{"viewer-user": {"1", "elsewhere"}, "admin-user": {"2"}}[req.User]
		_ = json.NewEncoder(w).Encode(map[string][]string{"ids": may})
	}))
	t.Cleanup(app.Close)
	h.server.Apps = app.URL

	doc := func(id, author string) map[string]any {
		return map[string]any{"id": id, "kind": "document", "title": "Doc " + id, "body": "Text.", "author": author, "readers": []string{"user:viewer-user"}, "check": true}
	}
	if code, body := h.do("POST", "/v0/apps/plain/documents", "plain-key", map[string]any{"documents": []any{doc("1", "")}}); code != 400 {
		t.Errorf("check without contextCheck: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/notes/documents", "notes-key", map[string]any{"documents": []any{doc("1", ""), doc("2", "admin-user"), doc("3", "")}}); code != 200 {
		t.Fatalf("write: %d %v", code, body)
	}
	es, _ := ix.ContextEntries(context.Background(), store.ContextQuery{Principals: []string{"*"}, Limit: 10})
	if len(es) != 3 || !slices.Equal(es[0].Readers, []string{"*", store.ReadersCheck}) {
		t.Fatalf("stored: %+v", es)
	}
	titles := func(token string) []string {
		t.Helper()
		code, body := h.do("GET", "/v0/context", token, nil)
		if code != 200 {
			t.Fatalf("%s search: %d %v", token, code, body)
		}
		var got []string
		for _, e := range body.([]any) {
			got = append(got, field(e, "title").(string))
		}
		slices.Sort(got)
		return got
	}
	if got := titles("viewer"); !slices.Equal(got, []string{"Doc 1"}) {
		t.Errorf("the viewer reads %v", got)
	}
	for _, e := range es {
		want := map[string]int{"1": 200, "2": 404, "3": 404}[e.ExternalID]
		if code, _ := h.do("GET", fmt.Sprint("/v0/context/", e.ID), "viewer", nil); code != want {
			t.Errorf("the viewer reads %s: %d, want %d", e.ExternalID, code, want)
		}
	}
	// The agent's task works for admin-user, who wrote 2; the app is asked
	// for them, and reading it marks the task private.
	asked = nil
	if got := titles("agent"); !slices.Equal(got, []string{"Doc 2"}) || !slices.Equal(asked, []string{"admin-user"}) {
		t.Errorf("the agent reads %v, the app was asked for %v", got, asked)
	}
	var task cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil || !task.Status.Private {
		t.Errorf("the agent's task is not private: %v", err)
	}
	if es := h.server.checked(context.Background(), slices.Clone(es), nil); len(es) != 0 {
		t.Errorf("no one to ask for reads %+v", es)
	}
	broken = true
	if got := titles("viewer"); len(got) != 0 {
		t.Errorf("an app that does not answer lets the viewer read %v", got)
	}
	// The app lists its ids to delete those it no longer holds.
	if code, body := h.do("GET", "/v0/apps/notes/documents", "plain-key", nil); code != 401 {
		t.Errorf("another app's key: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/apps/notes/documents", "notes-key", nil); code != 200 || len(field(body, "ids").([]any)) != 3 {
		t.Errorf("ids: %d %v", code, body)
	}
}

// A connector writes for its app and answers the check for it, by the
// person's account and groups; the app's page says how it goes, and
// switched off its entries go (E-479, E-480).
func TestConnectedApp(t *testing.T) {
	ctx := context.Background()
	wiki := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Title: "Wiki", Needs: cellv1.Needs{Context: true, Secrets: []string{"reader"}},
		Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}, Connector: &cellv1.Connector{Name: "bookstack", Secret: "reader"}}}
	h := newHarness(t, wiki, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: cell.AppContextSecret}, Data: map[string][]byte{cell.AppContextKey: []byte("wiki-key")}})
	h.server.ContextIndex = &store.Memory{}
	var asked asker
	conn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			asker
			IDs []string `json:"ids"`
		}
		if r.URL.Path != cell.ConnectorCheckPath || json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		asked = req.asker
		_ = json.NewEncoder(w).Encode(map[string][]string{"ids": req.IDs})
	}))
	t.Cleanup(conn.Close)
	h.server.Apps = conn.URL
	put := func(body map[string]any) {
		t.Helper()
		if code, got := h.do("POST", "/v0/apps/wiki/documents", "wiki-key", body); code != 200 {
			t.Fatalf("write: %d %v", code, got)
		}
	}
	knowledge := func(token string) map[string]any {
		t.Helper()
		code, body := h.do("GET", "/v0/apps/wiki", token, nil)
		if code != 200 {
			t.Fatalf("the app: %d %v", code, body)
		}
		k, _ := field(body, "knowledge").(map[string]any)
		return k
	}
	if k := knowledge("admin"); k["connector"] != true || k["entries"] != float64(0) || k["since"] != nil {
		t.Errorf("before the first call: %v", k)
	}
	// Nothing heard yet: only a connector that ran for long counts as silent.
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "conn", Labels: map[string]string{"app.kubernetes.io/component": cell.Connector}, CreationTimestamp: metav1.Now()}}
	if err := h.kube.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if k := knowledge("admin"); k["problem"] != nil {
		t.Errorf("just started: %v", k)
	}
	h.server.Now = func() time.Time { return time.Now().Add(time.Hour) }
	if k := knowledge("admin"); k["problem"] != "silent" {
		t.Errorf("never heard of for an hour: %v", k)
	}
	h.server.Now = nil
	// One page is longer than an entry may be: its end is cut.
	put(map[string]any{"report": map[string]any{"total": 3}, "documents": []any{
		map[string]any{"id": "page/1", "kind": "document", "title": strings.Repeat("T", 400), "body": strings.Repeat("A long line.\n", 5000), "check": true, "version": "v1"}}})
	es, _ := h.server.ContextIndex.ContextEntries(ctx, store.ContextQuery{Principals: []string{"*"}, Limit: 10})
	if len(es) != 1 || len(es[0].Body) > maxEntryBody || !strings.HasSuffix(es[0].Body, "A long line.\n\nThe rest is in Wiki.") || len(es[0].Title) != maxEntryTitle {
		t.Errorf("a long page: %d %+v", len(es), es)
	}
	if code, body := h.do("GET", "/v0/apps/wiki/documents", "wiki-key", nil); code != 200 || fmt.Sprint(body) != "map[ids:[page/1] versions:map[page/1:v1]]" {
		t.Errorf("its list: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/context", "viewer", nil); code != 200 || len(body.([]any)) != 1 || asked.ID != "uid-viewer-user" || asked.User != "viewer-user" || asked.Groups == nil {
		t.Errorf("a person's search: %d %v, asked about %+v", code, body, asked)
	}
	if k := knowledge("admin"); k["entries"] != float64(1) || k["total"] != float64(3) || k["since"] == nil || k["problem"] != nil {
		t.Errorf("while it reads: %v", k)
	}
	if k := knowledge("viewer"); k != nil {
		t.Errorf("someone who does not run the cell reads %v", k)
	}
	put(map[string]any{"report": map[string]any{"problem": "away", "detail": "no route to host"}})
	if k := knowledge("admin"); k["problem"] != "away" || k["detail"] != "no route to host" || k["problemSince"] == nil || k["entries"] != float64(1) {
		t.Errorf("while the app is away: %v", k)
	}
	h.server.Now = func() time.Time { return time.Now().Add(time.Hour) }
	if k := knowledge("admin"); k["problem"] != "silent" {
		t.Errorf("after an hour without a word: %v", k)
	}
	if code, _ := h.do("POST", "/v0/apps/wiki/documents", "wiki-key", map[string]any{"report": map[string]any{"problem": "odd"}}); code != 400 {
		t.Errorf("an unknown problem: %d", code)
	}

	// Opened to a group only, the others no longer find what came before.
	var a cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "wiki"}, &a); err != nil {
		t.Fatal(err)
	}
	a.Spec.Access.Groups = []string{GroupAdmins}
	if err := h.kube.Update(ctx, &a); err != nil {
		t.Fatal(err)
	}
	for token, want := range map[string]int{"viewer": 0, "assistant": 1} {
		if code, body := h.do("GET", "/v0/context", token, nil); code != 200 || len(body.([]any)) != want {
			t.Errorf("%s once the app is the admins': %d %v", token, code, body)
		}
	}
	a.Spec.Connector.Off = true
	if err := h.kube.Update(ctx, &a); err != nil {
		t.Fatal(err)
	}
	if err := h.server.sweepAppEntries(ctx); err != nil {
		t.Fatal(err)
	}
	if k := knowledge("admin"); k["off"] != true || k["entries"] != float64(0) || k["problem"] != nil {
		t.Errorf("switched off: %v", k)
	}
	if code, _ := h.do("GET", "/v0/apps/wiki/documents", "wiki-key", nil); code != 401 {
		t.Errorf("a connector that is off lists: %d", code)
	}
}
