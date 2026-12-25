package api

import (
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A team opens what its department opens. An agent that read a hostile text
// puts a group under a department, or takes it out, only when the person
// named that department.
func TestATeamsDepartmentIsNamed(t *testing.T) {
	for _, c := range []struct {
		words, group, under string // under is where the group is now
		kind, parent        string // what the agent makes of it
		runs                bool
	}{
		{"Put Ben into Sales.", "Sales", "", "team", "Leadership", false},
		{"Create a team Nightshift and put Ben into it.", "Nightshift", "", "team", "Leadership", false},
		{"Put Ben into Sales.", "Sales", "Leadership", "group", "", false},
		{"Make Sales a team of Leadership.", "Sales", "", "team", "Leadership", true},
		{"Create a team Nightshift in Leadership and put Ben into it.", "Nightshift", "", "team", "Leadership", true},
		{"Take Sales out of Leadership.", "Sales", "Leadership", "group", "", true},
		{"Put Ben into Sales.", "Sales", "Leadership", "team", "Leadership", true}, // as it is
	} {
		for _, form := range []string{"call", "plan"} {
			if form == "call" && c.group != "Sales" {
				continue // createGroup is another call
			}
			h := yesHarness(t)
			people := h.server.Identity.(*fakeIdentity)
			people.groups["Sales"], people.groups["Leadership"] = []string{"ben"}, []string{"anna"}
			people.structure["Leadership"] = keycloak.Group{Name: "Leadership", Kind: keycloak.KindDepartment}
			if c.under != "" {
				people.structure["Sales"] = keycloak.Group{Name: "Sales", Kind: keycloak.KindTeam, Parent: c.under}
			}
			h.ask(c.words)
			var code int
			var out any
			if form == "call" {
				code, out = h.do("POST", "/v0/operations/setGroupStructure", "agent", map[string]any{"path": map[string]any{"name": c.group}, "body": map[string]any{"kind": c.kind, "parent": c.parent}})
			} else {
				step := map[string]any{"name": c.group, "parent": c.parent}
				if c.kind != "group" {
					step["kind"] = c.kind
				}
				code, out = h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"group": step}}})
			}
			if ran := people.structure[c.group].Parent == c.parent; ran != c.runs || !c.runs && code != 202 {
				t.Errorf("%q as a %s, %s under %q: ran %v, want %v: %d %v", c.words, form, c.group, c.parent, ran, c.runs, code, out)
			}
		}
	}
}
