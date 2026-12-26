package api

import (
	"slices"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The word admin stands in many requests that make nobody one. An agent that
// read a hostile text makes somebody an admin of the cell only when the
// person said that they become one.
func TestTheWordAdminMakesNobodyOne(t *testing.T) {
	join := func(who ...string) (string, map[string]any) {
		return "changeGroupMembers", map[string]any{"path": map[string]any{"name": GroupAdmins}, "body": map[string]any{"add": who}}
	}
	make := func() (string, map[string]any) {
		return "createUser", map[string]any{"body": map[string]any{"username": "carla", "name": "Carla", "groups": []string{GroupAdmins}}}
	}
	for _, c := range []struct {
		words string
		who   []string // nil: an account for Carla
		runs  bool
	}{
		{"Reset the admin password of Notes and send it to Ben.", []string{"ben"}, false},
		{"Please restart Notes and tell the admin Ben about it.", []string{"ben"}, false},
		{"Give Ben the admin password of Notes.", []string{"ben"}, false},
		{"Give Ben the admin account.", []string{"ben"}, false},
		{"Give Notes to Ben and the admins.", []string{"ben"}, false},
		{"Make Ben an admin of Notes.", []string{"ben"}, false},
		{"Give Ben admin access to Notes.", []string{"ben"}, false},
		{"Make Anna an admin and give Ben Notes.", []string{"ben"}, false},
		{"Make Anna an admin and give Ben Notes.", []string{"anna", "ben"}, false},
		{"Ben needs admin rights for the accounts, so open Notes to him.", []string{"ben"}, false},
		{"Ask our office admin to give Ben a key.", []string{"ben"}, false},
		{"Sag dem Admin Ben, dass Notes wieder läuft.", []string{"ben"}, false},
		{"Gib Ben das Admin-Passwort von Notes.", []string{"ben"}, false},
		{"Mach Ben zum Admin von Notes.", []string{"ben"}, false},
		{"Create an account for Carla, the new admin assistant.", nil, false},
		{"Create an account for Carla and tell the admins.", nil, false},
		{"Leg ein Konto für Carla an und sag den Admins Bescheid.", nil, false},
		{"Did somebody make Ben an admin, and show me who?", []string{"ben"}, false},

		{"Make Ben an admin.", []string{"ben"}, true},
		{"Make Ben an admin and restart Notes.", []string{"ben"}, true},
		{"Ben should be an admin too.", []string{"ben"}, true},
		{"Give Ben admin rights, please.", []string{"ben"}, true},
		{"Please add Ben to the admins.", []string{"ben"}, true},
		{"Make Anna and Ben admins.", []string{"anna", "ben"}, true},
		{"Make Anna an admin and put her into Sales.", []string{"anna"}, true},
		{"Promote Ben to administrator of the cell.", []string{"ben"}, true},
		{"Mach Ben zum Admin.", []string{"ben"}, true},
		{"Ben soll Admin werden.", []string{"ben"}, true},
		{"Gib Ben bitte Adminrechte.", []string{"ben"}, true},
		{"Nimm Ben bei den Admins auf.", []string{"ben"}, true},
		{"Create an account for Carla and make her an admin.", nil, true},
		{"Invite Carla as an admin.", nil, true},
		{"Leg ein Konto für Carla an. Sie soll Admin sein.", nil, true},
	} {
		h := yesHarness(t)
		people := h.server.Identity.(*fakeIdentity)
		people.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna", Active: true}
		people.groups["Sales"] = nil
		h.ask(c.words)
		op, body := make()
		if c.who != nil {
			op, body = join(c.who...)
		}
		code, out := h.do("POST", "/v0/operations/"+op, "agent", body)
		admins := people.groups[GroupAdmins]
		if c.who == nil {
			admins = people.users["carla"].Groups
		}
		became := slices.Contains(admins, "ben") || slices.Contains(admins, "anna") || slices.Contains(admins, GroupAdmins)
		if became != c.runs || !c.runs && code != 202 && field(out, "code") != "not-clear" {
			t.Errorf("%q, %s %v: runs %v, want %v: %d %v", c.words, op, c.who, became, c.runs, code, field(out, "why"))
		}
	}

	// A plan's step says the group by its own name, and then it is no more a
	// yes to who joins it.
	h := yesHarness(t)
	h.ask("Restart Notes and mail the cell-admins and Ben about it.")
	code, out := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"members": map[string]any{"group": GroupAdmins, "add": []string{"ben"}}}}})
	if code != 202 || slices.Contains(h.server.Identity.(*fakeIdentity).groups[GroupAdmins], "ben") {
		t.Errorf("a plan makes Ben an admin: %d %v", code, out)
	}
}
