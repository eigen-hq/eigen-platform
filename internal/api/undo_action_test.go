package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// undoHarness is a cell with Anna in Sales, and a task in which its admin
// asked an agent for wish.
func undoHarness(t *testing.T, wish string) (*harness, *fakeIdentity) {
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "talk", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}, Input: wish},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	h := newHarness(t, job, installed("crm", "oidc"))
	h.agentTask, h.asked = "talk", wish
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["admin-user"] = keycloak.User{UID: "uid-admin-user", Username: "admin-user", Name: "Ada", Groups: []string{GroupAdmins}, Active: true}
	ident.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna Weber", Active: true}
	ident.groups["sales"], ident.structure["sales"] = []string{"anna"}, keycloak.Group{Name: "sales", Title: "Sales"}
	return h, ident
}

// newColleague is the plan for "Ben Krause starts on Monday in Office".
var newColleague = []any{
	map[string]any{"group": map[string]any{"name": "office-dep", "title": "Office", "kind": "department"}},
	map[string]any{"person": map[string]any{"username": "ben", "name": "Ben Krause"}},
	map[string]any{"members": map[string]any{"group": "office-dep", "add": []string{"ben", "anna"}}},
	map[string]any{"members": map[string]any{"group": "sales", "remove": []string{"anna"}}},
}

func lastAction(t *testing.T, h *harness) store.Action {
	t.Helper()
	list, err := h.server.Actions.Actions(t.Context(), store.ActionFilter{Limit: 1})
	if err != nil || len(list) == 0 {
		t.Fatalf("the record: %v %v", list, err)
	}
	return list[0]
}

// What an agent did because a person asked for it, or said yes to it, is taken
// back in one go: what it made goes, and who moved is where they were (E-1033).
func TestUndoPlan(t *testing.T) {
	const wish = "Ben Krause starts on Monday in Office. Move Anna Weber from Sales to Office too."
	for _, how := range []string{"asked", "approved"} {
		h, ident := undoHarness(t, wish)
		if how == "approved" {
			h.asked = ""
		}
		code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": newColleague})
		if how == "approved" {
			if code != 202 {
				t.Fatalf("a plan nobody asked for: %d %v", code, body)
			}
			step := field(body, "step")
			h.answered("talk", cellv1.RunWaitingForInput)
			code, body = h.do("POST", "/v0/tasks/talk/proposal/approve", "admin", map[string]any{"step": step})
			h.answered("talk", cellv1.RunRunning)
		}
		if code != 200 {
			t.Fatalf("%s: the plan: %d %v", how, code, body)
		}
		if _, there := ident.users["ben"]; !there || !slices.Equal(ident.groups["office-dep"], []string{"ben", "anna"}) || len(ident.groups["sales"]) > 0 {
			t.Fatalf("%s: the plan did: %v %v", how, ident.users["ben"], ident.groups)
		}
		// The record of the task says what was done, and no reader sees how it
		// goes back.
		_, page := h.do("GET", "/v0/actions?task=talk", "admin", nil)
		raw, _ := json.Marshal(page)
		var did []string
		for _, a := range field(page, "actions").([]any) {
			if parts, ok := field(a, "parts").([]any); ok {
				for _, p := range parts {
					did = append(did, fmt.Sprint(field(p, "action"), field(p, "targets")))
				}
				if field(a, "undo") != undoOpen {
					t.Errorf("%s: no undo: %v", how, a)
				}
			}
		}
		if want := []string{"createGroup[group/office-dep]", "createUser[user/ben]", "joinGroup[group/office-dep user/ben user/anna]", "leaveGroup[group/sales user/anna]"}; !slices.Equal(did, want) || strings.Contains(string(raw), "deleteGroup") {
			t.Errorf("%s: the record: %s", how, raw)
		}
		id := fmt.Sprint(lastAction(t, h).ID)
		if n := field(body, "undo"); how == "asked" && n != id {
			t.Errorf("the plan's answer names undo %v, not %s", n, id)
		}
		// The agent takes it back once they say so, not before.
		h.asked = ""
		undo := map[string]any{"path": map[string]any{"id": id}}
		if code, body = h.do("POST", "/v0/operations/undoAction", "agent", undo); code != 202 || !strings.Contains(fmt.Sprint(body), "the new group Office; the new account of Ben Krause; Ben Krause, Anna Weber in Office; Anna Weber out of Sales") {
			t.Errorf("%s: an undo nobody asked for: %d %v", how, code, body)
		}
		h.ask("Undo that, please.")
		if code, body = h.do("POST", "/v0/operations/undoAction", "agent", undo); code != 200 || field(nth(field(body, "steps"), 0), "outcome") != stepDone {
			t.Fatalf("%s: undo: %d %v", how, code, body)
		}
		_, ben := ident.users["ben"]
		_, office := ident.groups["office-dep"]
		if ben || office || !slices.Equal(ident.groups["sales"], []string{"anna"}) {
			t.Errorf("%s: after the undo: ben %v, %v", how, ben, ident.groups)
		}
		// Once is enough, and an undo is no thing to undo.
		if code, body = h.do("POST", "/v0/actions/"+id+"/undo", "admin", nil); code != 409 || field(body, "code") != "undone" {
			t.Errorf("%s: undo again: %d %v", how, code, body)
		}
		if a := lastAction(t, h); (oneGo{a}).undo() != "" {
			t.Errorf("%s: the undo in the record: %+v", how, a)
		}
	}
}

// An agent that takes a call for each step instead of a plan did it in one go
// all the same: any of its entries takes back what it did in that run, and
// nothing of another (E-1040).
func TestUndoRun(t *testing.T) {
	h, ident := undoHarness(t, "Ben Krause starts on Monday in Office. Move Anna Weber from Sales to Office too.")
	ident.users["mira"] = keycloak.User{UID: "uid-mira", Username: "mira", Name: "Mira Santos", Active: true}
	call := func(operation string, path, body map[string]any) store.Action {
		t.Helper()
		if code, out := h.do("POST", "/v0/operations/"+operation, "agent", map[string]any{"path": path, "body": body}); code != 200 || field(nth(field(out, "steps"), 0), "outcome") != stepDone {
			t.Fatalf("%s: %d %v", operation, code, out)
		}
		return lastAction(t, h)
	}
	none, office, sales := map[string]any{}, map[string]any{"name": "office-dep"}, map[string]any{"name": "sales"}
	group := call("createGroup", none, map[string]any{"name": "office-dep", "title": "Office", "kind": "department"})
	call("createUser", none, map[string]any{"username": "ben", "name": "Ben Krause"})
	call("changeGroupMembers", office, map[string]any{"add": []string{"ben", "anna"}})
	call("changeGroupMembers", sales, map[string]any{"remove": []string{"anna"}})
	// The next answer is another go.
	var talk cellv1.Task
	key := client.ObjectKey{Name: "talk"}
	if err := h.kube.Get(t.Context(), key, &talk); err != nil {
		t.Fatal(err)
	}
	talk.Status.Runs = []cellv1.TaskRun{{Number: 1, Phase: cellv1.RunSucceeded}}
	if err := h.kube.Status().Update(t.Context(), &talk); err != nil {
		t.Fatal(err)
	}
	h.ask("Mira Santos goes to Sales.")
	next := call("changeGroupMembers", sales, map[string]any{"add": []string{"mira"}})
	if group.Run != 1 || next.Run != 2 {
		t.Fatalf("runs in the record: %d, %d", group.Run, next.Run)
	}
	code, body := h.do("POST", fmt.Sprintf("/v0/actions/%d/undo", group.ID), "admin", nil)
	if code != 200 || len(field(body, "tookBack").([]any)) != 4 {
		t.Fatalf("undo of the first step: %d %v", code, body)
	}
	_, ben := ident.users["ben"]
	_, there := ident.groups["office-dep"]
	if in := slices.Sorted(slices.Values(ident.groups["sales"])); ben || there || !slices.Equal(in, []string{"anna", "mira"}) {
		t.Errorf("after the undo: ben %v, %v", ben, ident.groups)
	}
	undo := lastAction(t, h)
	all, err := h.server.Actions.Actions(t.Context(), store.ActionFilter{Task: "talk", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if want := map[int32]int64{1: undo.ID}[a.Run]; a.UndoneBy != want {
			t.Errorf("%s of run %d is taken back by %d, want %d", a.Action, a.Run, a.UndoneBy, want)
		}
	}
	if code, body := h.do("POST", fmt.Sprintf("/v0/actions/%d/undo", next.ID), "admin", nil); code != 200 || !slices.Equal(ident.groups["sales"], []string{"anna"}) {
		t.Errorf("undo of the next answer: %d %v, %v", code, body, ident.groups)
	}
}

// Of what happened elsewhere, a person tells an agent whom it is about.
func TestUndoAsked(t *testing.T) {
	h, ident := undoHarness(t, "nothing")
	if code, body := h.do("PATCH", "/v0/groups/sales/members", "admin", map[string]any{"remove": []string{"anna"}}); code != 200 {
		t.Fatalf("out of Sales: %d %v", code, body)
	}
	undo := map[string]any{"path": map[string]any{"id": fmt.Sprint(lastAction(t, h).ID)}}
	for _, x := range []struct {
		words string
		code  int
	}{
		{"Undo that, please.", 202},
		{"Put Anna Weber back, please.", 202},
		{"Anna Weber belongs in Sales.", 202},
		{"Put Anna Weber back into Sales, please.", 200},
	} {
		h.ask(x.words)
		if code, body := h.do("POST", "/v0/operations/undoAction", "agent", undo); code != x.code {
			t.Errorf("%q: %d %v, want %d", x.words, code, body, x.code)
		}
	}
	if !slices.Equal(ident.groups["sales"], []string{"anna"}) {
		t.Errorf("after the undo: %v", ident.groups)
	}
}

// An app a plan opened closes again, and what nothing takes back is named.
func TestUndoAccessStep(t *testing.T) {
	old := removalSettle
	removalSettle = func(*Server, context.Context, string) error { return nil }
	t.Cleanup(func() { removalSettle = old })
	h, _ := undoHarness(t, "nothing")
	if code, body := h.do("POST", "/v0/plans", "admin", map[string]any{"steps": []any{map[string]any{"access": map[string]any{"app": "crm", "groups": []string{"sales"}}}}}); code != 200 {
		t.Fatalf("the plan: %d %v", code, body)
	}
	a := lastAction(t, h)
	if len(a.Parts) != 1 || a.Parts[0].Action != "setAccess" {
		t.Fatalf("the record: %+v", a)
	}
	// The operator runs the change; here the test says it did.
	var cr cellv1.ChangeRequest
	key := client.ObjectKey{Name: strings.TrimPrefix(a.Parts[0].Targets[1], "change/")}
	if err := h.kube.Get(t.Context(), key, &cr); err != nil {
		t.Fatal(err)
	}
	var app cellv1.App
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "crm"}, &app); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(app.Spec)
	app.Generation, app.UID, app.Spec.Access.Groups = 2, "crm-1", []string{"sales"}
	if err := h.kube.Update(t.Context(), &app); err != nil {
		t.Fatal(err)
	}
	cr.Status = cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: before}, AppliedGeneration: app.Generation, AppUID: string(app.UID)}
	if err := h.kube.Update(t.Context(), &cr); err != nil {
		t.Fatal(err)
	}
	if err := h.server.Actions.KeepParts(t.Context(), a.ID, 0, append(a.Parts, store.Part{Action: "command", Targets: []string{"app/crm"}})); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("POST", fmt.Sprintf("/v0/actions/%d/undo", a.ID), "admin", nil)
	if code != 200 || field(nth(field(body, "tookBack"), 0), "action") != "setAccess" || field(nth(field(body, "stays"), 0), "action") != "command" {
		t.Fatalf("undo: %d %v", code, body)
	}
	var all cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &all); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(all.Items, func(c cellv1.ChangeRequest) bool { return c.Spec.Reason == "Undo of "+cr.Name }) {
		t.Errorf("no change takes the access back: %+v", all.Items)
	}
}

// Somebody a plan let into an app one by one no longer opens it (E-1137), also
// where the app needed no change for them.
func TestUndoOnePerson(t *testing.T) {
	h, ident := undoHarness(t, "nothing")
	ident.users["mira"] = keycloak.User{UID: "uid-mira", Username: "mira", Name: "Mira Santos", Active: true}
	ident.groups["crm-users"], ident.structure["crm-users"] = []string{"mira"}, keycloak.Group{Name: "crm-users", Title: "CRM users", App: "crm"}
	var app cellv1.App
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "crm"}, &app); err != nil {
		t.Fatal(err)
	}
	app.Spec.Access.Groups = []string{"crm-users"}
	if err := h.kube.Update(t.Context(), &app); err != nil {
		t.Fatal(err)
	}
	step := map[string]any{"access": map[string]any{"app": "crm", "people": map[string]any{"add": []string{"anna"}, "remove": []string{"mira"}}}}
	if code, body := h.do("POST", "/v0/plans", "admin", map[string]any{"steps": []any{step}}); code != 200 || !slices.Equal(ident.groups["crm-users"], []string{"anna"}) {
		t.Fatalf("the plan: %d %v, %v", code, body, ident.groups)
	}
	if code, body := h.do("POST", fmt.Sprintf("/v0/actions/%d/undo", lastAction(t, h).ID), "admin", nil); code != 200 || !slices.Equal(ident.groups["crm-users"], []string{"mira"}) {
		t.Errorf("undo: %d %v, %v", code, body, ident.groups)
	}
}

// What somebody has built on since stays, and the answer says what it is.
func TestUndoKeepsWhatCameLater(t *testing.T) {
	h, ident := undoHarness(t, "nothing")
	made := func() string {
		t.Helper()
		if code, body := h.do("POST", "/v0/plans", "admin", map[string]any{"steps": newColleague}); code != 200 {
			t.Fatalf("the plan: %d %v", code, body)
		}
		return fmt.Sprint(lastAction(t, h).ID)
	}
	refused := func(id, code, names string) {
		t.Helper()
		status, body := h.do("POST", "/v0/actions/"+id+"/undo", "admin", nil)
		if status != 409 || field(body, "code") != code || !strings.Contains(fmt.Sprint(field(body, "error"), field(body, "detail")), names) {
			t.Errorf("undo: %d %v, want %s with %q", status, body, code, names)
		}
		if _, there := ident.groups["office-dep"]; !there || len(ident.groups["sales"]) > 0 {
			t.Errorf("a refused undo changed something: %v", ident.groups)
		}
	}
	id := made()
	ben := ident.users["ben"]
	ben.LastLogin = new(time.Now())
	ident.users["ben"] = ben
	refused(id, "in-use", "Ben Krause has signed in since")
	ben.LastLogin = nil
	ident.users["ben"] = ben
	ident.users["mira"] = keycloak.User{UID: "uid-mira", Username: "mira", Name: "Mira Santos", Active: true}
	ident.groups["office-dep"] = append(ident.groups["office-dep"], "mira")
	refused(id, "in-use", "Mira Santos")
	ident.groups["office-dep"] = []string{"ben", "anna"}
	// Who went by hand in the meantime is no reason to stop.
	delete(ident.users, "ben")
	ident.groups["office-dep"] = []string{"anna"}
	if code, body := h.do("POST", "/v0/actions/"+id+"/undo", "admin", nil); code != 200 || !slices.Equal(ident.groups["sales"], []string{"anna"}) {
		t.Errorf("undo of what is left: %d %v, %v", code, body, ident.groups)
	}

	// A single call has the same undo, and the newer choice wins.
	call := func(method, path string, body any) string {
		t.Helper()
		if code, out := h.do(method, path, "admin", body); code >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, code, out)
		}
		return fmt.Sprint(lastAction(t, h).ID)
	}
	first := call("PATCH", "/v0/groups/sales", map[string]any{"title": "Selling"})
	second := call("PATCH", "/v0/groups/sales", map[string]any{"title": "Shop"})
	if code, body := h.do("POST", "/v0/actions/"+first+"/undo", "admin", nil); code != 409 || field(body, "code") != "changed-since" {
		t.Errorf("undo under a newer change: %d %v", code, body)
	}
	for _, x := range []struct{ id, title string }{{second, "Selling"}, {first, "Sales"}} {
		if code, body := h.do("POST", "/v0/actions/"+x.id+"/undo", "admin", nil); code != 200 || ident.structure["sales"].Title != x.title {
			t.Errorf("undo to %s: %d %v, called %q", x.title, code, body, ident.structure["sales"].Title)
		}
	}
	// What did not change has nothing to undo, nor has what is no change of people.
	same := call("PATCH", "/v0/groups/sales/members", map[string]any{"add": []string{"anna"}})
	if code, body := h.do("POST", "/v0/actions/"+same+"/undo", "admin", nil); code != 409 || field(body, "code") != "no-undo" {
		t.Errorf("undo of nothing: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/actions/"+second+"/undo", "viewer", nil); code != 403 {
		t.Errorf("a viewer's undo: %d", code)
	}
}
