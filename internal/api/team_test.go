package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// People read who decides on what they asked for and who wrote what they
// found, by the names they call each other (E-1135).
func TestNamesPeopleSay(t *testing.T) {
	h := newRequests(t)
	h.id.users["admin-user"] = keycloak.User{UID: "uid-admin-user", Username: "admin-user", Name: "Anna Weber", Active: true, Groups: []string{GroupAdmins}}
	h.id.users["jonas"] = keycloak.User{UID: "uid-jonas", Username: "jonas", Name: "Jonas Keller", Active: true, Groups: []string{GroupAdmins}}
	ask := func(token string) map[string]any {
		return h.as(token, "POST", "/v0/me/requests", map[string]any{"kind": "app", "what": "Plan our trade fair"}, 201).(map[string]any)
	}
	q := ask("person:cai")
	if fmt.Sprint(q["deciders"]) != "[Anna Weber Jonas Keller]" || !strings.HasPrefix(q["says"].(string), "Sent. Anna Weber or Jonas Keller decides about it. ") {
		t.Errorf("who decides: %v", q)
	}
	id := q["id"].(string)
	h.as("admin", "POST", "/v0/requests/"+id+"/decision", map[string]any{"outcome": "ask", "text": "For how many people?"}, 200)
	if q = h.mine("cai", id); q["says"] != "Anna Weber asks: For how many people?" || field(nth(q["messages"], 0), "name") != "Anna Weber" || q["deciders"] != nil {
		t.Errorf("a question: %v", q)
	}
	if q = ask("admin"); fmt.Sprint(q["deciders"]) != "[Jonas Keller]" || !strings.HasPrefix(q["says"].(string), "Sent. You are an admin and can decide about it yourself. ") {
		t.Errorf("an admin asks: %v", q)
	}
	for names, want := range map[string]string{"": "", "A": "A", "A B": "A or B", "A B C": "A, B or C", "A B C D": "A, B or another admin"} {
		if got := oneOf(strings.Fields(names)); got != want {
			t.Errorf("one of %q: %q", names, got)
		}
	}

	// A new colleague goes by their name from their first moment on.
	h.id.users["lea"] = keycloak.User{UID: "uid-lea", Username: "lea", Name: "Lea Hoffmann", Active: true}
	h.as("person:lea", "GET", "/v0/me/requests", nil, 200)
	if got := h.server.team(t.Context()).called("lea"); got != "Lea Hoffmann" {
		t.Errorf("a new colleague is called %q", got)
	}

	h.server.ContextIndex = &store.Memory{}
	h.as("admin", "POST", "/v0/context", map[string]any{"title": "Holidays", "body": "Ask Mia.", "readers": []string{"*"}}, 201)
	if e := nth(h.as("person:cai", "GET", "/v0/context?q=holidays", nil, 200), 0); field(e, "owner") != "admin-user" || field(e, "ownerName") != "Anna Weber" {
		t.Errorf("who wrote it: %v", e)
	}
	h.id.structure = map[string]keycloak.Group{"sales": {Title: "Field sales"}}
	id = field(h.as("admin", "POST", "/v0/context", map[string]any{"title": "Prices", "body": "Ask Mia.", "readers": []string{"group:sales", "user:jonas"}}, 201), "id").(string)
	e := h.as("admin", "GET", "/v0/context/"+id, nil, 200)
	var read []string
	for _, r := range field(e, "readers").([]any) {
		read = append(read, fmt.Sprint(field(e, "readerNames", r.(string))))
	}
	if slices.Sort(read); !slices.Equal(read, []string{"Field sales", "Jonas Keller"}) {
		t.Errorf("who reads it: %v", e)
	}
}

// A group goes by the name people gave it, the platform's own by who is in
// it, and an app's single people by theirs (E-911, E-1137). The name
// underneath reaches nobody.
func TestGroupsPeopleSay(t *testing.T) {
	h := newRequests(t)
	h.id.structure = map[string]keycloak.Group{"sales": {Title: "Field sales"}, "kaneo-users": {Title: "kaneo users", App: "kaneo"}, "wiki-users": {Title: "wiki users", App: "wiki"}}
	h.id.groups[GroupViewers], h.id.groups["kaneo-users"], h.id.groups["wiki-users"] = nil, []string{"ana"}, nil
	ana := h.id.users["ana"]
	ana.Name = "Ana Kovac"
	h.id.users["ana"] = ana
	want := map[string]string{"sales": "Field sales", GroupViewers: "Viewers", "kaneo-users": "Ana Kovac", "wiki-users": "Nobody yet"}
	for _, g := range h.as("admin", "GET", "/v0/groups", nil, 200).([]any) {
		if name := field(g, "name").(string); want[name] != "" && field(g, "title") != want[name] {
			t.Errorf("%s is called %v, want %s", name, field(g, "title"), want[name])
		}
	}
	for name, title := range want {
		if got := h.server.titled(t.Context())([]string{name}); got[0] != title {
			t.Errorf("%s in a sentence: %q, want %s", name, got[0], title)
		}
	}
	var whom []any
	for _, a := range field(h.as("person:ana", "GET", "/v0/me/software?for=boards", nil, 200), "audiences").([]any) {
		whom = append(whom, field(a, "title"))
	}
	if fmt.Sprint(whom) != "[Just me Field sales Everyone in the company]" {
		t.Errorf("whom Ana may ask for: %v", whom)
	}
	no := h.as("person:cai", "POST", "/v0/me/requests", map[string]any{"kind": "app", "what": "Boards", "for": "groups", "groups": []string{"sales"}}, 400)
	if field(no, "error") != "You are not in Field sales" {
		t.Errorf("a group of others: %v", no)
	}
	groups, _ := h.id.ListGroups(t.Context())
	spec := &cellv1.AppSpec{Access: cellv1.Access{AppTools: []cellv1.AppTools{{App: "notes", Groups: []string{"sales"}}}}}
	for _, g := range gains("crm", spec, (&requestDesk{groups: groups}).groupsCalled) {
		if strings.HasPrefix(g.ID, "apptools/") && (g.ID != "apptools/notes/sales" || !strings.HasSuffix(g.Says, "for Field sales")) {
			t.Errorf("an app's tools: %+v", g)
		}
	}
}
