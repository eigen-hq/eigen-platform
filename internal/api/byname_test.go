package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An AI calls people, groups, apps and days as its person does (E-1219).
func TestAsSaid(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.Title = "Team notes"
	h := newHarness(t, notes, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "erp"}, Spec: cellv1.AppSpec{Title: "Eigen ERP"}})
	for _, p := range [][2]string{{"lea", "Lea Hoffmann"}, {"paul.winter", "Paul Winter"}, {"paul.sommer", "Paul Sommer"}} {
		if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": p[0], "name": p[1], "email": p[0] + "@example.com"}); code != 201 {
			t.Fatal(code, body)
		}
	}
	if code, body := h.do("POST", "/v0/groups", "admin", map[string]any{"name": "sales", "title": "Vertrieb", "kind": "department"}); code != 201 {
		t.Fatal(code, body)
	}
	said := func(as *Caller, id string, p planOperation) (string, error) {
		op, err := callableOf(id)
		if err != nil {
			t.Fatal(err)
		}
		err = h.server.asSaid(context.Background(), as, op, &p)
		out, _ := json.Marshal(map[string]any{"path": p.Path, "query": p.Query, "body": p.Body})
		return string(out), err
	}
	body := func(raw string) map[string]json.RawMessage {
		var b map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	admin := &Caller{Username: "admin", Role: RoleAdmin, Via: ViaAssistant}
	for _, c := range []struct {
		op         string
		path, body string
		want       string // in what the API gets, or in the refusal
	}{
		{"getApp", "Eigen ERP", "", `"name":"erp"`},
		{"getApp", "erp", "", `"name":"erp"`},
		{"changeGroupMembers", "Vertrieb", `{"add":["Lea Hoffmann","paul.winter"],"remove":["Sommer"]}`, `{"add":["lea","paul.winter"],"remove":["paul.sommer"]},"path":{"name":"sales"}`},
		{"changeGroupMembers", "vertrieb ", `{"add":["LEA@example.com"]}`, `"add":["lea"]`},
		{"changeGroupMembers", "Admins", `{"add":["Lea"]}`, `"name":"cell-admins"`},
		{"changeGroupMembers", "Vertrieb", `{"add":["Paul"]}`, "Nobody here is called Paul"},
		{"changeGroupMembers", "Vertrieb Nord", `{}`, "There is no group called Vertrieb Nord"},
		{"createUser", "", `{"name":"Mia Berg","groups":["Vertrieb"]}`, `"groups":["sales"]`},
		{"createUser", "", `{"name":"Mia Berg","groups":null,"guest":true,"apps":["Eigen ERP"]}`, `"apps":["erp"],"groups":null`},
		{"updateApp", "Eigen ERP", `{"patch":{"title":"Büro","access":{"groups":["Vertrieb","*"]}}}`, `"access":{"groups":["sales","*"]}`},
		{"setAccess", "Eigen ERP", `{"people":{"add":["Lea Hoffmann"]}}`, `"people":{"add":["lea"]}`},
		{"createTask", "", `{"kind":"package","app":"My Tool"}`, `"app":"My Tool"`},
		{"createTask", "", `{"app":"Eigen ERP","input":"Eigen ERP is slow"}`, `"app":"erp","input":"Eigen ERP is slow"`},
		{"runPlan", "", `{"steps":[{"group":{"name":"night","title":"Nacht"}},{"members":{"group":"Nacht","add":["Lea Hoffmann"]}},{"access":{"app":"Eigen ERP","groups":["Vertrieb"]}},{"person":{"username":"eva","name":"Eva","until":"2099-01-31"}}]}`,
			`{"members":{"add":["lea"],"group":"Nacht"}},{"access":{"app":"erp","groups":["sales"]}},{"person":{"name":"Eva","until":"2099-01-31T23:59:59Z","username":"eva"}}`},
		{"setLeave", "Lea Hoffmann", `{"at":"2099-12-31"}`, `{"at":"2099-12-31T23:59:59Z"},"path":{"name":"lea"}`},
		{"setLeave", "lea", `{"at":"2099-12-31T17:00"}`, `"at":"2099-12-31T17:00:00Z"`},
		{"setLeave", "lea", `{"at":"2099-12-31T17:00:00+01:00"}`, `"at":"2099-12-31T17:00:00+01:00"`},
		{"setLeave", "lea", `{"at":"end of the year"}`, "The platform cannot read this time"},
		{"restoreDatabase", "Eigen ERP", `{"at":"2026-12-24"}`, "A day alone is not enough here"},
	} {
		p := planOperation{Path: strs{}, Query: strs{}, Body: map[string]json.RawMessage{}}
		if c.path != "" {
			p.Path["name"] = c.path
		}
		if c.body != "" {
			p.Body = body(c.body)
		}
		got, err := said(admin, c.op, p)
		if err != nil {
			got = err.Error()
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s %q %s: %s\nwant %s", c.op, c.path, c.body, got, c.want)
		}
	}
	// A day is one in the cell's zone, a span starts with its first one.
	if err := h.kube.Create(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}, Data: map[string]string{"timeZone": "Europe/Berlin"}}); err != nil {
		t.Fatal(err)
	}
	h.server.zoned.Store(nil) // set beside the API, which reads it once a minute
	if got, err := said(admin, "listActions", planOperation{Query: strs{"since": "2026-12-24", "until": "2026-12-24", "before": "12"}}); err != nil ||
		!strings.Contains(got, `"since":"2026-12-23T23:00:00Z","until":"2026-12-24T22:59:59Z"`) {
		t.Errorf("a day in Berlin: %s %v", got, err)
	}
	if got, err := said(admin, "appUsage", planOperation{Path: strs{"name": "erp"}, Query: strs{"end": time.Now().Add(time.Hour * 48).Format(time.DateOnly)}}); err != nil || strings.Contains(got, "22:59:59Z") {
		t.Errorf("a reading of the future: %s %v", got, err)
	}
	// Who may not list people learns nothing here, and neither does a program.
	for _, as := range []*Caller{{Username: "ben", Role: RoleNone, Via: ViaAssistant}, {Username: "admin", Role: RoleAdmin, Via: ViaApp}, {Username: "admin", Role: RoleAdmin}} {
		if got, err := said(as, "setLeave", planOperation{Path: strs{"name": "Lea Hoffmann"}}); err != nil || !strings.Contains(got, "Lea Hoffmann") {
			t.Errorf("%+v: %s %v", as, got, err)
		}
	}
	// All the way through an assistant's call.
	if _, body := h.do("POST", "/v0/operations/changeGroupMembers", "assistant", map[string]any{"path": map[string]any{"name": "Vertrieb"}, "body": map[string]any{"add": []string{"Lea Hoffmann"}}}); !strings.Contains(fmt.Sprint(body), "lea") {
		t.Errorf("through callOperation: %v", body)
	}
	// A field beside its place finds it: in another part, or in none.
	for _, args := range []map[string]any{
		{"operation": "changeGroupMembers", "name": "Vertrieb", "add": []string{"Lea Hoffmann"}},
		{"operation": "changeGroupMembers", "body": map[string]any{"name": "Vertrieb", "add": []string{"Lea Hoffmann"}}},
		{"operation": "changeGroupMembers", "path": map[string]any{"name": "Vertrieb"}, "query": nil, "add": []string{"Lea Hoffmann"}},
		// Under the word for it, and one person without the list (E-1282).
		{"operation": "changeGroupMembers", "group": "Vertrieb", "add": "Lea Hoffmann"},
	} {
		if text, refused := h.useTool("assistant", "callOperation", args); refused || !strings.Contains(text, `"lea"`) {
			t.Errorf("%v: %s", args, text)
		}
	}
	if text, refused := h.useTool("assistant", "callOperation", map[string]any{"operation": "changeGroupMembers", "name": "Vertrieb", "adds": []string{"Lea"}}); !refused || !strings.Contains(text, "takes no adds") {
		t.Errorf("a field nothing takes: %s", text)
	}
	// What the one missing field holds may stand beside it, and a field it does
	// not have is refused as one of its own.
	for args, want := range map[string]string{
		`{"operation":"updateApp","app":"Team notes","title":"Notes of the team"}`: `"action":"update"`,
		`{"operation":"updateApp","app":"Team notes","versoin":"2"}`:               `versoin`,
		`{"operation":"readUser","user":"lea"}`:                                    `readUser`,
		`{"operation":"getUser","user":"Lea Hoffmann"}`:                            `"username":"lea"`,
	} {
		var in map[string]any
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			t.Fatal(err)
		}
		if text, _ := h.useTool("assistant", "callOperation", in); !strings.Contains(text, want) {
			t.Errorf("%s: %s, want %s", args, text, want)
		}
	}
	// An agent's own tools take them too, in a call without callOperation.
	if code, body := h.doRaw("GET", "/v0/apps/Team%20notes", "agent", nil); code != 200 || field(body, "name") != "notes" {
		t.Errorf("an agent looks at Team notes: %d %v", code, body)
	}
	if code, body := h.doRaw("PATCH", "/v0/apps/Team%20notes", "agent", []byte(`{"reason":"asked","patch":{"access":{"groups":["Vertrieb"]}}}`)); code != 202 || !strings.Contains(fmt.Sprint(body), "sales") {
		t.Errorf("an agent opens Team notes to Vertrieb: %d %v", code, body)
	}
}

// One person, with every app they open and what lets them in (E-1281).
func TestGetUser(t *testing.T) {
	app := func(name, title string, groups ...string) *cellv1.App {
		a := installed(name, "oidc")
		a.Spec.Title, a.Spec.Access.Groups = title, groups
		return a
	}
	own := app("notes-lea", "Lea's notes")
	own.Spec.Owner = "lea"
	// One that is being installed: the sign-in does not know it yet.
	soon := app("soon", "Soon")
	soon.Status.Phase = cellv1.PhaseInstalling
	h := newHarness(t, soon, app("wiki", "Wiki"), app("crm", "Eigen CRM", "sales"), app("erp", "Eigen ERP", "erp-users"), app("hr", "Eigen HR", "office"), app("desk", "Desk", "north", "office"), own)
	id := h.server.Identity.(*fakeIdentity)
	id.structure = map[string]keycloak.Group{"sales": {Name: "sales", Title: "Vertrieb", Kind: keycloak.KindDepartment}, "north": {Name: "north", Kind: keycloak.KindTeam, Parent: "sales"}, "erp-users": {Name: "erp-users", App: "erp"}}
	id.groups = map[string][]string{"sales": {}, "north": {"lea"}, "office": {}, "erp-users": {"lea"}}
	id.users["lea"] = keycloak.User{UID: "lea-id", Username: "lea", Name: "Lea Hoffmann", Active: true, Groups: []string{"north", "erp-users"}}
	id.access, id.starting = map[[2]string]bool{}, map[string]bool{"soon": true}
	for _, a := range []string{"wiki", "crm", "erp", "desk"} {
		id.access[[2]string{"lea", a}] = true
	}
	code, body := h.do("GET", "/v0/users/lea", "auditor", nil)
	got := []string{}
	opens, _ := field(body, "opens").([]any)
	for _, o := range opens {
		got = append(got, fmt.Sprint(field(o, "title"), " ", field(o, "by"), " ", field(o, "groups")))
	}
	if want := []string{"Desk group [north]", "Eigen CRM group [sales]", "Eigen ERP person <nil>", "Wiki everyone <nil>"}; code != 200 || !slices.Equal(got, want) {
		t.Errorf("Lea opens %q, want %q (%d %v)", got, want, code, body)
	}
	if own, _ := field(body, "ownApps").([]any); len(own) != 1 {
		t.Errorf("her own app: %v", body)
	}
	// Nor does it take their other apps from people, or tell them to ask for it.
	for _, op := range [][2]string{{"GET", "/v0/me/apps"}, {"GET", "/v0/me/software?for=wiki"}, {"POST", "/v0/me/data"}} {
		if code, body := h.do(op[0], op[1], "admin", nil); code >= 300 {
			t.Errorf("%s while an app is being installed: %d %v", op[1], code, body)
		}
	}
	if _, body := h.do("GET", "/v0/me/software?for=soon", "admin", nil); !strings.Contains(fmt.Sprint(body), "It is just being changed") || strings.Contains(fmt.Sprint(body), "kind:access") {
		t.Errorf("an app that is being installed is there to ask for, or not there at all: %v", body)
	}
	for _, op := range []struct {
		method, path string
		body         any
	}{{"GET", "/v0/apps/soon/tools", nil}, {"POST", "/v0/me/requests", map[string]any{"kind": "access", "app": "soon"}}} {
		if code, body := h.do(op.method, op.path, "admin", op.body); code != 409 || !strings.Contains(fmt.Sprint(body), "soon does not open right now") {
			t.Errorf("%s of an app that is being installed: %d %v", op.path, code, body)
		}
	}
	// What somebody's own app is called stays theirs here too.
	id.starting["notes-lea"] = true
	if _, body := h.do("GET", "/v0/apps/notes-lea/tools", "none", nil); strings.Contains(fmt.Sprint(body), "Lea's notes") {
		t.Errorf("someone else reads what her app is called: %v", body)
	}
	if code, body := h.do("GET", "/v0/users/nobody", "admin", nil); code != 404 || !strings.Contains(fmt.Sprint(body), "Nobody and no group of this name") {
		t.Errorf("nobody: %d %v", code, body)
	}
	for _, who := range []string{"viewer", "none"} {
		if code, _ := h.do("GET", "/v0/users/lea", who, nil); code != 403 {
			t.Errorf("%s reads her: %d", who, code)
		}
	}
}

// A guest opens an open app (one with no sign-in of the cell's) like everyone
// else, not because they were let in: its "by" stays "everyone", never
// "person" (E-1352). An app with the cell's sign-in they were invited to shows
// "person".
func TestGuestOpensOpenAppForEveryone(t *testing.T) {
	open := installed("status", "none") // no cell sign-in: open to all
	open.Spec.Title = "Status"
	gated := installed("erp", "oidc") // the cell's sign-in, invited per person
	gated.Spec.Title = "Eigen ERP"
	h := newHarness(t, open, gated)
	id := h.server.Identity.(*fakeIdentity)
	id.users["gus"] = keycloak.User{Username: "gus", Name: "Gus Extern", Active: true, Groups: []string{GroupGuests}}
	id.access = map[[2]string]bool{{"gus", "erp"}: true}
	code, body := h.do("GET", "/v0/users/gus", "admin", nil)
	by := map[string]string{}
	opens, _ := field(body, "opens").([]any)
	for _, o := range opens {
		by[fmt.Sprint(field(o, "title"))] = fmt.Sprint(field(o, "by"))
	}
	if code != 200 || by["Status"] != "everyone" || by["Eigen ERP"] != "person" {
		t.Errorf("guest opens %v, want Status everyone and Eigen ERP person (%d %v)", by, code, body)
	}
}
