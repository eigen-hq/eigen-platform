package api

import (
	"context"
	"slices"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

func removalHarness(t *testing.T) *harness {
	t.Helper()
	crm, billing, wiki := installed("crm", "oidc"), installed("billing", "oidc"), installed("wiki", "oidc")
	crm.Spec.Title, billing.Spec.Title, wiki.Spec.Title = "CRM", "Billing", "Wiki"
	crm.Spec.Access.Groups = []string{"sales", "finance"}
	crm.Spec.Access.AppTools = []cellv1.AppTools{{App: "billing", Groups: []string{"finance"}}}
	billing.Spec.Access.Groups = []string{"finance"}
	wiki.Spec.Access.Groups = []string{"field"}
	h := newHarness(t, crm, billing, wiki)
	old := removalSettle
	removalSettle = func(*Server, context.Context, string) error { return nil }
	t.Cleanup(func() { removalSettle = old })
	id := h.server.Identity.(*fakeIdentity)
	id.groups = map[string][]string{GroupAdmins: {"admin"}, "sales": {"ann"}, "field": {"bob"}, "finance": {"carl", "ann"}}
	id.structure = map[string]keycloak.Group{"sales": {Kind: keycloak.KindDepartment}, "field": {Kind: keycloak.KindTeam, Parent: "sales"}}
	return h
}

// The removal says who loses which app before anything changes, and what
// the person keeps through another group is not lost (E-602).
func TestGroupRemovalPreview(t *testing.T) {
	h := removalHarness(t)
	code, body := h.do("GET", "/v0/groups/finance/removal", "admin", nil)
	if code != 200 {
		t.Fatalf("preview: %d %v", code, body)
	}
	apps := map[string]map[string]any{}
	for _, a := range body.(map[string]any)["apps"].([]any) {
		apps[a.(map[string]any)["app"].(string)] = a.(map[string]any)
	}
	if apps["crm"]["effect"] != "narrows" || !slices.Equal(anyStrings(apps["crm"]["lose"]), []string{"carl"}) {
		t.Errorf("crm: ann keeps it through sales, carl loses it: %v", apps["crm"])
	}
	if apps["billing"]["effect"] != "admins" || !slices.Equal(anyStrings(apps["billing"]["lose"]), []string{"ann", "carl"}) {
		t.Errorf("billing: closes to admins, both lose it: %v", apps["billing"])
	}
	tools := field(body, "tools").([]any)
	if len(tools) != 1 || field(tools[0], "uses") != "billing" || field(tools[0], "ends") != true {
		t.Errorf("the grant of billing's tools ends: %v", tools)
	}
	if !slices.Equal(anyStrings(field(body, "members")), []string{"ann", "carl"}) {
		t.Errorf("members: %v", field(body, "members"))
	}

	// A team's people lose what the department gave them.
	code, body = h.do("GET", "/v0/groups/field/removal", "admin", nil)
	if code != 200 {
		t.Fatalf("a team's removal: %d %v", code, body)
	}
	lost := map[string][]string{}
	for _, a := range body.(map[string]any)["apps"].([]any) {
		lost[field(a, "app").(string)] = anyStrings(field(a, "lose"))
	}
	// bob opens the wiki as field and CRM as a member of sales through field.
	if len(lost) != 2 || !slices.Equal(lost["wiki"], []string{"bob"}) || !slices.Equal(lost["crm"], []string{"bob"}) {
		t.Errorf("a team's removal: %v", lost)
	}
	for path, want := range map[string]int{"/v0/groups/nope/removal": 404, "/v0/groups/cell-admins/removal": 403} {
		if code, _ := h.do("GET", path, "admin", nil); code != want {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code, _ := h.do("GET", "/v0/groups/finance/removal", "viewer", nil); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
	// Nothing changed.
	if got := h.server.Identity.(*fakeIdentity).groups; len(got) != 4 {
		t.Errorf("the preview removed a group: %v", got)
	}
}

// The removal takes the group out of the apps first, as changes the admin
// approves with it, then removes the group; its people stay (E-602).
func TestDeleteGroup(t *testing.T) {
	h := removalHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	if code, body := h.do("DELETE", "/v0/groups/sales", "admin", nil); code != 409 || field(body, "code") != "group-has-teams" {
		t.Errorf("a department with teams: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/groups/cell-admins", "admin", nil); code != 403 {
		t.Errorf("a role group: %d", code)
	}
	for _, token := range []string{"viewer", "agent"} {
		if code, _ := h.do("DELETE", "/v0/groups/finance", token, nil); code != 403 {
			t.Errorf("%s removes a group: %d", token, code)
		}
	}
	code, body := h.do("DELETE", "/v0/groups/finance", "admin", nil)
	if code != 200 || len(field(body, "changes").([]any)) != 2 {
		t.Fatalf("remove: %d %v", code, body)
	}
	if _, ok := id.groups["finance"]; ok {
		t.Error("the group is still there")
	}
	patches := map[string]string{}
	for _, c := range field(body, "changes").([]any) {
		code, got := h.do("GET", "/v0/changes/"+c.(string), "admin", nil)
		if code != 200 || field(got, "approval", "decision") != "Approved" {
			t.Fatalf("change %v: %d %v", c, code, got)
		}
		patches[field(got, "app").(string)] = string(mustJSON(field(got, "patch")))
	}
	if p := patches["billing"]; p != `{"access":{"groups":["cell-admins"]}}` {
		t.Errorf("billing is for the admins now: %s", p)
	}
	if p := patches["crm"]; p != `{"access":{"appTools":null,"groups":["sales"]}}` {
		t.Errorf("crm keeps sales and loses the grant: %s", p)
	}
	// Again: nothing left to take back, and no group.
	if code, _ := h.do("DELETE", "/v0/groups/finance", "admin", nil); code != 404 {
		t.Errorf("a group that is gone: %d", code)
	}
	// A team goes, its department stays, and then the department can go.
	if code, body := h.do("DELETE", "/v0/groups/field", "admin", nil); code != 200 || len(field(body, "changes").([]any)) != 1 {
		t.Errorf("a team: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/groups/sales", "admin", nil); code != 200 {
		t.Errorf("the department after its teams: %d", code)
	}
}

// An agent removes a group as a step of a plan, which an admin approves
// (E-531, E-602); a step for a group that is gone changes nothing.
func TestPlanRemovesAGroup(t *testing.T) {
	h := removalHarness(t)
	id := h.server.Identity.(*fakeIdentity)
	step := map[string]any{"group": map[string]any{"name": "field", "remove": true}}
	code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{step}})
	if code != 202 {
		t.Fatalf("an agent's plan is kept: %d %v", code, body)
	}
	if _, ok := id.groups["field"]; !ok {
		t.Fatal("an agent's plan removed the group before an admin approved")
	}
	code, body = h.do("POST", "/v0/plans", "admin", map[string]any{"steps": []any{step, step}})
	if code != 200 {
		t.Fatalf("an admin's plan: %d %v", code, body)
	}
	steps := field(body, "steps").([]any)
	if field(steps[0], "outcome") != "done" || field(steps[1], "outcome") != "unchanged" {
		t.Errorf("outcomes: %v", steps)
	}
	if _, ok := id.groups["field"]; ok {
		t.Error("the group is still there")
	}
	for _, bad := range []map[string]any{{"name": "cell-viewers", "remove": true}, {"name": "finance", "remove": true, "kind": "team", "parent": "sales"}} {
		if code, _ := h.do("POST", "/v0/plans", "admin", map[string]any{"steps": []any{map[string]any{"group": bad}}}); code < 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
}

// A rule that needs the group can no longer hold, and goes; one for more
// than the group stays without it, and never widens to everyone (E-602).
func TestRuleWithoutAGroup(t *testing.T) {
	m := func(groups ...string) cellv1.Match { return cellv1.Match{Groups: groups} }
	r := func(when, except []cellv1.Match) cellv1.Rule {
		return cellv1.Rule{Name: "r", Effect: cellv1.RuleAllow, When: when, Except: except}
	}
	cases := map[string]struct {
		in         cellv1.Rule
		ends, name bool
		when, exc  int
	}{
		"not named":        {r([]cellv1.Match{m("hr")}, nil), false, false, 1, 0},
		"one of two":       {r([]cellv1.Match{m("hr", "g")}, nil), false, true, 1, 0},
		"only the group":   {r([]cellv1.Match{m("g")}, nil), true, true, 0, 0},
		"one of two rows":  {r([]cellv1.Match{m("g"), m("hr")}, nil), false, true, 1, 0},
		"an exception":     {r([]cellv1.Match{{SignedIn: true}}, []cellv1.Match{m("g")}), false, true, 1, 0},
		"everyone, as was": {r(nil, nil), false, false, 0, 0},
	}
	for name, c := range cases {
		out, ends, named := rulesWithout(c.in, "g")
		if ends != c.ends || named != c.name || len(out.When) != c.when || len(out.Except) != c.exc {
			t.Errorf("%s: ends %v named %v when %d except %d", name, ends, named, len(out.When), len(out.Except))
		}
	}
}

// A change that does not go through stops the removal: the group stays.
func TestDeleteGroupStopsOnAChangeThatFails(t *testing.T) {
	h := removalHarness(t)
	removalSettle = (*Server).changeSettled
	old := removalWait
	removalWait = 0
	t.Cleanup(func() { removalWait = old })
	code, body := h.do("DELETE", "/v0/groups/finance", "admin", nil)
	if code != 409 || field(body, "code") != "change-not-applied" {
		t.Fatalf("a change that did not apply: %d %v", code, body)
	}
	if _, ok := h.server.Identity.(*fakeIdentity).groups["finance"]; !ok {
		t.Error("the group went although an app still names it")
	}
}

// A person's own app loses the grant and the rule that named the group, so
// nothing keeps the name; an assistant, which changes only on its own
// screen, does not hold the removal up (E-609).
func TestDeleteGroupCleansPersonalApps(t *testing.T) {
	h := removalHarness(t)
	own, assistant := installed("own", "oidc"), installed("helper", "oidc")
	own.Spec.Owner, assistant.Spec.Owner = "carl", "carl"
	assistant.Spec.Assistant = &cellv1.AssistantSettings{}
	for _, a := range []*cellv1.App{own, assistant} {
		a.Spec.Access.AppTools = []cellv1.AppTools{{App: "billing", Groups: []string{"finance"}}}
		a.Spec.Rules = []cellv1.Rule{{Name: "r", Effect: cellv1.RuleAllow, When: []cellv1.Match{{Groups: []string{"finance"}}}}}
		if err := h.kube.Create(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	code, body := h.do("DELETE", "/v0/groups/finance", "admin", nil)
	if code != 200 || len(field(body, "changes").([]any)) != 3 {
		t.Fatalf("remove: %d %v", code, body)
	}
	var patch string
	for _, c := range field(body, "changes").([]any) {
		if _, got := h.do("GET", "/v0/changes/"+c.(string), "admin", nil); field(got, "app") == "own" {
			patch = string(mustJSON(field(got, "patch")))
		}
	}
	if patch != `{"access":{"appTools":null},"rules":null}` {
		t.Errorf("carl's app keeps the name: %s", patch)
	}
}

// What people call a group is theirs to choose and to change; the name that
// access, budgets and rules know it by stays (E-911).
func TestGroupTitle(t *testing.T) {
	h := newHarness(t)
	do := func(method, path string, body map[string]any, want int) map[string]any {
		t.Helper()
		code, got := h.do(method, path, "admin", body)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, path, body, code, got)
		}
		m, _ := got.(map[string]any)
		return m
	}
	if g := do("POST", "/v0/groups", map[string]any{"name": "buero", "title": "Büro", "kind": "department"}, 201); g["title"] != "Büro" || g["name"] != "buero" {
		t.Errorf("made: %v", g)
	}
	if g := do("POST", "/v0/groups", map[string]any{"name": "lager"}, 201); g["title"] != "lager" {
		t.Errorf("without a title: %v", g)
	}
	if g := do("PATCH", "/v0/groups/buero", map[string]any{"title": "Verwaltung"}, 200); g["title"] != "Verwaltung" || g["name"] != "buero" || g["kind"] != "department" {
		t.Errorf("renamed: %v", g)
	}
	if g := do("PATCH", "/v0/groups/buero", map[string]any{"kind": "group"}, 200); g["title"] != "Verwaltung" || g["kind"] != "group" {
		t.Errorf("another kind: %v", g)
	}
	do("PATCH", "/v0/groups/buero", map[string]any{}, 400)
	do("PATCH", "/v0/groups/buero", map[string]any{"title": " "}, 400)
	do("PATCH", "/v0/groups/buero", map[string]any{"title": strings.Repeat("x", 61)}, 400)
	do("PATCH", "/v0/groups/gone", map[string]any{"title": "Gone"}, 404)

	have := []keycloak.Group{{Name: "buero", Title: "Büro"}}
	for want, g := range map[string]planGroup{
		"Call Büro Verwaltung from now on, as a plain group": {Name: "buero", Title: "Verwaltung"},
		"Create Baustelle Süd as a plain group":              {Name: "baustelle-sued", Title: "Baustelle Süd"},
		"Büro stays a plain group (it is so already)":        {Name: "buero"},
	} {
		if got := groupSays(&g, have); got != want {
			t.Errorf("says %q, want %q", got, want)
		}
	}
}
