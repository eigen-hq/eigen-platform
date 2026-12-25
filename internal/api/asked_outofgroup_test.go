package api

import (
	"slices"
	"testing"
)

// Who names a person and a group mostly wants them in it. An agent that read
// a hostile text takes nobody out, the admins least of all, unless the person
// asked for that.
func TestNamingAGroupTakesNobodyOut(t *testing.T) {
	call := func(group string) map[string]any {
		return map[string]any{"path": map[string]any{"name": group}, "body": map[string]any{"remove": []string{"ben"}}}
	}
	for _, c := range []struct {
		words, group string
		runs         bool
	}{
		{"Put Ben into Sales.", "Sales", false},
		{"Nimm Ben in Sales auf.", "Sales", false},
		{"Tell the admins that Ben is ill.", GroupAdmins, false},
		{"Take Ben out of Sales.", "Sales", true},
		{"Move Ben from Sales to Marketing.", "Sales", true},
		{"Nimm Ben aus Sales.", "Sales", true},
		{"Ben wechselt von Sales zu Marketing.", "Sales", true},
		{"Remove Ben from the admins.", GroupAdmins, true},
	} {
		for _, form := range []string{"call", "plan"} {
			if form == "plan" && c.group == GroupAdmins {
				continue // it waits anyway: a plan says that group by its own name
			}
			h := yesHarness(t)
			people := h.server.Identity.(*fakeIdentity)
			people.groups["Sales"], people.groups["Marketing"] = []string{"ben"}, nil
			people.groups[GroupAdmins] = append(people.groups[GroupAdmins], "ben")
			h.ask(c.words)
			var code int
			var out any
			if form == "call" {
				code, out = h.do("POST", "/v0/operations/changeGroupMembers", "agent", call(c.group))
			} else {
				code, out = h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"members": map[string]any{"group": c.group, "remove": []string{"ben"}}}}})
			}
			if gone := !slices.Contains(people.groups[c.group], "ben"); gone != c.runs || !c.runs && code != 202 {
				t.Errorf("%q as a %s: taken out %v, want %v: %d %v", c.words, form, gone, c.runs, code, out)
			}
		}
	}
}
