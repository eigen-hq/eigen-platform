package api

import (
	"fmt"
	"strings"
	"testing"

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

	h.server.ContextIndex = &store.Memory{}
	h.as("admin", "POST", "/v0/context", map[string]any{"title": "Holidays", "body": "Ask Mia.", "readers": []string{"*"}}, 201)
	if e := nth(h.as("person:cai", "GET", "/v0/context?q=holidays", nil, 200), 0); field(e, "owner") != "admin-user" || field(e, "ownerName") != "Anna Weber" {
		t.Errorf("who wrote it: %v", e)
	}
}
