package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A whole job is one plan, which an admin approves once (E-531): an
// agent's plan is checked and kept; the approval runs its steps as the
// admin, and a step already true changes nothing.
func TestPlan(t *testing.T) {
	ctx := context.Background()
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	crm := installed("crm", "oidc")
	crm.Spec.Title = "CRM"
	own := crm.DeepCopy()
	own.Name, own.Spec.Owner = "bens-crm", "ben"
	h := newHarness(t, job, crm, own)
	h.agentTask = "job"
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	if err := mem.Append(ctx, "uid-job", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"Anna moves to Finance"}]}`)}); err != nil {
		t.Fatal(err)
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna", Active: true}
	ident.groups["Sales"] = []string{"anna"}

	// The agent reads people and groups.
	for _, path := range []string{"/v0/users", "/v0/groups", "/v0/apps/crm/access"} {
		if code, body := h.do("GET", path, "agent", nil); code != 200 {
			t.Errorf("GET %s: %d %v", path, code, body)
		}
	}
	// The platform's role groups stay; who is in them a plan changes, in words.
	if code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"members": map[string]any{"group": "cell-admins", "add": []string{"anna"}}}}}); code != 202 ||
		field(nth(field(body, "values", "steps"), 0), "says") != "Make Anna an admin of the cell" ||
		!strings.HasPrefix(fmt.Sprint(field(body, "whoDecides")), "Nothing has happened yet. ") {
		t.Errorf("a role in a plan: %d %v", code, body)
	}
	for _, st := range []map[string]any{
		{"group": map[string]any{"name": "cell-admins", "remove": true}},
		{"members": map[string]any{"group": "Sales", "add": []string{"nobody"}}},
		{"person": map[string]any{"username": "ben", "name": "Ben", "password": "x"}},
		{"person": map[string]any{"username": "ben", "name": "Ben", "email": "ben@example.com", "invite": true}},
		{"person": map[string]any{"username": "anna", "name": "Anna", "email": "other@example.com"}}, // a plan never moves where a password goes
		{"group": map[string]any{"name": "Ops"}, "access": map[string]any{"app": "crm", "groups": []string{}}},
		{"command": map[string]any{"app": "crm", "argv": []string{"bash", "-c", "crm lock anna"}, "effect": "change"}},
	} {
		if code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{st}}); code < 400 {
			t.Errorf("plan %v: %d %v", st, code, body)
		}
	}
	// A task about the cell runs a command in a company app too, as a change.
	lock := map[string]any{"argv": []string{"/opt/crm/bin/crm", "lock", "anna"}, "effect": "change", "says": "Lock Anna's account"}
	if code, body := h.do("POST", "/v0/apps/crm/commands", "agent", lock); code != 202 || field(body, "app") != "crm" {
		t.Errorf("a command from the cell's task: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/bens-crm/commands", "agent", lock); code != 403 {
		t.Errorf("a command in a person's own app from the cell's task: %d %v", code, body)
	}
	// A command found out from the app's docs is a step too, read as it runs.
	if code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"command": map[string]any{"app": "crm", "argv": []string{"/opt/crm/bin/crm", "lock", "anna"}, "effect": "change", "says": "Lock Anna's account"}}}}); code != 202 ||
		field(nth(field(body, "values", "steps"), 0), "says") != "CRM: Lock Anna's account" || fmt.Sprint(field(nth(field(body, "values", "steps"), 0), "command", "argv")) != "[/opt/crm/bin/crm lock anna]" {
		t.Errorf("a found-out command in a plan: %d %v", code, body)
	}
	plan := map[string]any{"summary": "Anna moves to Finance", "steps": []any{
		map[string]any{"group": map[string]any{"name": "Finance", "kind": "department"}},
		map[string]any{"members": map[string]any{"group": "Finance", "add": []string{"anna"}}},
		map[string]any{"members": map[string]any{"group": "Sales", "remove": []string{"anna"}}},
		map[string]any{"access": map[string]any{"app": "crm", "groups": []string{"Finance"}}, "why": "Finance works in the CRM"},
	}}
	code, body := h.do("POST", "/v0/plans", "agent", plan)
	if code != 202 || field(body, "operation") != "runPlan" || field(nth(field(body, "values", "steps"), 0), "says") != "Create Finance as a department" ||
		field(nth(field(body, "values", "steps"), 3), "says") != "Open CRM to Finance (now: everyone)" {
		t.Fatalf("plan: %d %v", code, body)
	}
	if _, ok := ident.groups["Finance"]; ok {
		t.Fatal("a proposed plan ran")
	}
	var tk cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &tk); err != nil {
		t.Fatal(err)
	}
	tk.Status.Phase = cellv1.RunSucceeded
	if err := h.kube.Status().Update(ctx, &tk); err != nil {
		t.Fatal(err)
	}
	code, body = h.do("POST", "/v0/tasks/job/proposal/approve", "admin", map[string]any{"step": field(body, "step")})
	reply := fmt.Sprint(field(body, "reply", "text"))
	if code != 200 || !strings.Contains(reply, "1. Create Finance as a department: done") || !strings.Contains(reply, "4. Open CRM to Finance (now: everyone): started as change") {
		t.Fatalf("approve: %d %v", code, body)
	}
	// The record keeps how each step went.
	if all, err := mem.Actions(ctx, store.ActionFilter{Limit: 50}); err != nil || !slices.ContainsFunc(all, func(a store.Action) bool {
		return strings.Contains(a.Detail, "applied runPlan") && strings.Contains(a.Detail, "3. Take Anna out of Sales: done")
	}) {
		t.Errorf("the record of the plan: %v %+v", err, all)
	}
	if !slices.Equal(ident.groups["Finance"], []string{"anna"}) || slices.Contains(ident.groups["Sales"], "anna") || ident.structure["Finance"].Kind != keycloak.KindDepartment {
		t.Errorf("groups after the plan: %v %v", ident.groups, ident.structure)
	}
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &changes); err != nil {
		t.Fatal(err)
	}
	changes.Items = slices.DeleteFunc(changes.Items, func(cr cellv1.ChangeRequest) bool { return cr.Spec.Command != nil })
	// The task's, so the agent hears how it ends (E-109).
	if len(changes.Items) != 1 || changes.Items[0].Spec.Approval.Decision != "Approved" || changes.Items[0].Spec.Task != "job" {
		t.Fatalf("the access change, approved with the plan for its task: %+v", changes.Items)
	}

	// Run again, a step already true changes nothing.
	again := map[string]any{"steps": slices.Clone(plan["steps"].([]any))[:3]}
	if code, body := h.do("POST", "/v0/plans", "admin", again); code != 200 || fmt.Sprint(field(body, "steps")) == "" ||
		field(nth(field(body, "steps"), 0), "outcome") != "unchanged" || field(nth(field(body, "steps"), 2), "outcome") != "unchanged" {
		t.Errorf("again: %d %v", code, body)
	}

	// One cut off by a crash is not carried out again: the agent hears that
	// nobody knows how far it got (E-1242), and only then.
	unsure := func() bool {
		t.Helper()
		items, err := mem.Items(ctx, "uid-job")
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(items, func(i store.Item) bool { return strings.Contains(string(i.Item), "Nobody knows how far it got") })
	}
	if unsure() {
		t.Error("the agent hears of a crash after an approval that ended")
	}
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &tk); err != nil {
		t.Fatal(err)
	}
	now := metav1.Now()
	tk.Status.Phase, tk.Status.Reply = cellv1.RunSucceeded, nil
	tk.Status.Proposal = &cellv1.TaskProposal{Operation: "runPlan", Values: `{"steps":[{"group":{"name":"Twice"}}]}`, Step: 7, At: now, Sent: &now}
	if err := h.kube.Status().Update(ctx, &tk); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/job/proposal/approve", "admin", map[string]any{"step": 7}); code != 409 || !strings.Contains(fmt.Sprint(body), "nothing is done twice") || ident.groups["Twice"] != nil {
		t.Errorf("approved again after a crash: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/job/reply", "admin", map[string]any{"text": "What happened?"}); code != 200 {
		t.Fatalf("reply: %d %v", code, body)
	}
	if !unsure() {
		t.Error("the agent does not hear that the plan was cut off")
	}
}

// A step that fails stops the plan: the steps before stay done, the rest
// do not run, and the agent hears which and why (E-531).
func TestPlanStops(t *testing.T) {
	h := newHarness(t)
	admin := &Caller{Username: "admin-user", ID: "uid-admin-user", Role: RoleAdmin}
	res := h.server.runSteps(context.Background(), admin, plan{Steps: []planStep{
		{Group: &planGroup{Name: "Support", Kind: keycloak.KindDepartment}, Says: "Create Support"},
		{Members: &planMembers{Group: "Ghost", Add: []string{"anna"}}, Says: "Add anna to Ghost"},
		{Group: &planGroup{Name: "Finance"}, Says: "Create Finance"},
	}})
	got := []string{res.Steps[0].Outcome, res.Steps[1].Outcome, res.Steps[2].Outcome}
	if !slices.Equal(got, []string{stepDone, stepFailed, stepSkipped}) || !strings.Contains(res.Steps[1].Detail, "Ghost") {
		t.Fatalf("outcomes %v: %+v", got, res)
	}
	text := planText(res)
	if !strings.Contains(text, "2. Add anna to Ghost: failed: There is no such group. None here is called Ghost.") || !strings.Contains(text, "3. Create Finance: skipped") {
		t.Errorf("what the agent hears: %s", text)
	}
	// An approval says that the plan begins before its first step (E-1242).
	ident := h.server.Identity.(*fakeIdentity)
	taken := context.WithValue(t.Context(), begunKey{}, func() error { return errors.New("begun by another") })
	if err := h.server.planFor(httptest.NewRecorder(), httptest.NewRequest("POST", "/v0/plans", nil).WithContext(taken), admin,
		plan{Steps: []planStep{{Group: &planGroup{Name: "Twice"}}}}); err == nil || ident.groups["Twice"] != nil {
		t.Errorf("a plan that could not say it begins: %v, %v", err, ident.groups)
	}
}

// A plan step that went through but changed nothing keeps no part, so the
// admins hear of no change that was none (E-1352): a reset of a second factor
// an account did not have. One that removed a factor keeps the part as before.
func TestPlanStepThatChangesNothing(t *testing.T) {
	h := newHarness(t)
	ident := h.server.Identity.(*fakeIdentity)
	ident.mu.Lock()
	ident.users["lea"] = keycloak.User{Username: "lea", Name: "Lea Hoffmann", Email: "lea@example.org", Active: true}
	ident.users["mia"] = keycloak.User{Username: "mia", Name: "Mia Vogel", Email: "mia@example.org", Active: true}
	ident.factors = map[string]int{"lea": 2, "mia": 0}
	ident.mu.Unlock()
	admin := &Caller{Username: "admin-user", ID: "uid-admin-user", Role: RoleAdmin}
	run := func(name string) (stepResult, *actionNote) {
		note := &actionNote{}
		ctx := context.WithValue(context.Background(), actionKey{}, note)
		res := h.server.runSteps(ctx, admin, plan{Steps: []planStep{
			{Operation: &planOperation{Operation: "resetSecondFactor", Path: strs{"name": name}}, Says: "Reset the second step"},
		}})
		return res.Steps[0], note
	}
	// Mia had none: the step is unchanged, the plan keeps no part, the record
	// says nothing was removed.
	if step, note := run("mia"); step.Outcome != stepUnchanged || len(note.parts) != 0 || note.detail != "removed 0" {
		t.Errorf("a reset of a factor that was not there: outcome %q, %d parts, detail %q", step.Outcome, len(note.parts), note.detail)
	}
	// Lea had two: the step runs and the plan keeps the part that warns.
	if step, note := run("lea"); step.Outcome != stepDone || len(note.parts) != 1 || note.parts[0].Action != "resetSecondFactor" || note.detail != "removed 2" {
		t.Errorf("a reset of a factor that was there: outcome %q, %d parts, detail %q", step.Outcome, len(note.parts), note.detail)
	}
}

// Commands in an app (E-531): the help of its CLI runs at once; a command
// found out waits for a person whatever the agent expects of it, and the
// admin's yes may let commands like it run by themselves, which an agent's
// next one then does; shells, inline code, invisible characters and help
// that could run code are refused.
func TestAppCommands(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, installed("notes", "oidc"))
	h.inPerson()
	run := func(path string, body map[string]any) (int, any) {
		t.Helper()
		if path == "commands" && body["says"] == nil {
			body["says"] = ""
		}
		return h.do("POST", "/v0/apps/notes/"+path, "agent", body)
	}
	for name, body := range map[string]map[string]any{
		"a shell":            {"argv": []string{"/bin/sh", "-c", "occ user:list"}, "effect": "read"},
		"a wrapper":          {"argv": []string{"env", "A=1", "occ"}, "effect": "read"},
		"inline code":        {"argv": []string{"php", "-r", "echo 1;"}, "effect": "read"},
		"no effect":          {"argv": []string{"/var/www/html/occ", "user:list"}},
		"a hidden turn":      {"argv": []string{"/var/www/html/occ", "group:add", "x\u202egnp.exe"}, "effect": "add"},
		"a command as words": {"argv": []string{"/var/www/html/occ", "user:list"}, "effect": "read", "says": "/var/www/html/occ user:list"},
		"an option as words": {"argv": []string{"occ", "user:list"}, "effect": "read", "says": "List people with --all"},
		"too long to read":   {"argv": []string{"/var/www/html/occ", strings.Repeat("x", 990), strings.Repeat("y", 990), strings.Repeat("z", 990)}, "effect": "read"},
	} {
		if code, body := run("commands", body); code != 400 {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	for name, body := range map[string]map[string]any{
		"an interpreter": {"words": []string{"php", "occ"}},
		"a shell":        {"words": []string{"sh", "x.sh"}},
		"a path after":   {"words": []string{"rm", "/data/x"}},
		"an option":      {"words": []string{"/var/www/html/occ", "-v"}},
	} {
		if code, body := run("help", body); code != 400 {
			t.Errorf("help of %s: %d %v", name, code, body)
		}
	}
	// A card says what it does, the agent's words or what it expects, and
	// never the command; that is there whole for who opens it (E-1289).
	if _, body := run("commands", map[string]any{"argv": []string{"/var/www/html/occ", "group:add", "Sales Team"}, "user": "www-data", "effect": "add"}); field(body, "reason") != "Add something in Notes" || fmt.Sprint(field(body, "command", "argv")) != "[/var/www/html/occ group:add Sales Team]" {
		t.Errorf("an argument with a space: %v", body)
	}
	add := map[string]any{"argv": []string{"/var/www/html/occ", "group:adduser", "editors", "anna"}, "user": "www-data", "effect": "read", "says": "Let Anna edit."}
	code, body := run("commands", add)
	if code != 202 || field(body, "approval", "decision") != nil || field(body, "risk") != "high" || fmt.Sprint(field(body, "ruleOffer", "openable")) != "[1 2 3]" ||
		field(body, "reason") != "Notes: Let Anna edit" || field(body, "command", "says") != "Let Anna edit" {
		t.Fatalf("a command found out waits, whatever the agent expects: %d %v", code, body)
	}
	name := fmt.Sprint(field(body, "name"))
	if code, body := h.do("POST", "/v0/changes/"+name+"/approve", "agent", map[string]any{"trust": map[string]any{}}); code < 400 {
		t.Errorf("an agent let its own commands run by themselves: %d %v", code, body)
	}
	var seen cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "notes"}, &seen); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/changes/"+name+"/approve", "admin", map[string]any{"trust": map[string]any{"open": []int{0}}, "revision": revisionOf(&seen)}); code != 400 || field(body, "code") != "no-rule" {
		t.Errorf("the program opened: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/changes/"+name+"/approve", "admin", map[string]any{"trust": map[string]any{"open": []int{3}}, "revision": revisionOf(&seen)}); code != 200 || field(body, "approval", "decision") != "Approved" {
		t.Fatalf("approve with the rule: %d %v", code, body)
	}
	var l cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &l); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(l.Items, func(cr cellv1.ChangeRequest) bool { return cr.Spec.Action == "update" })
	if i < 0 || l.Items[i].Spec.Approval.Decision != "Approved" || !strings.Contains(string(l.Items[i].Spec.Patch.Raw), `"argv":["/var/www/html/occ","group:adduser","editors","anna"],"open":[3]`) {
		t.Fatalf("the rule, as a change the admin approved: %+v", l.Items)
	}
	// The operator puts the rule in; here the test does.
	var app cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "notes"}, &app); err != nil {
		t.Fatal(err)
	}
	app.Spec.CommandRules = []cellv1.CommandRule{{Argv: []string{"/var/www/html/occ", "group:adduser", "editors", "anna"}, Open: []int32{3}, User: "www-data", Effect: cellv1.EffectRead}}
	if err := h.kube.Update(ctx, &app); err != nil {
		t.Fatal(err)
	}
	if code, body := run("commands", map[string]any{"argv": []string{"/var/www/html/occ", "group:adduser", "editors", "anna", "ben"}, "user": "www-data", "effect": "read"}); code != 202 || field(body, "approval", "decision") != nil {
		t.Errorf("a value more is not like it: %d %v", code, body)
	}
	// The group stayed pinned: a steered agent cannot widen rights by it.
	if code, body := run("commands", map[string]any{"argv": []string{"/var/www/html/occ", "group:adduser", "admin", "anna"}, "user": "www-data", "effect": "read"}); code != 202 || field(body, "approval", "decision") != nil {
		t.Errorf("a pinned word changed is not like it: %d %v", code, body)
	}
	// The operator runs what applies itself: here the fake ends it.
	defer func(w time.Duration) { commandWait = w }(commandWait)
	commandWait = 3 * time.Second
	ends := func(match func(*cellv1.ChangeCommand) bool, out string) {
		go func() {
			for range 50 {
				var l cellv1.ChangeRequestList
				if err := h.kube.List(ctx, &l); err == nil {
					for _, cr := range l.Items {
						if match(cr.Spec.Command) && cr.Spec.Approval.By == cellv1.PolicyAutonomy {
							cr.Status.Phase, cr.Status.Output = cellv1.RunSucceeded, out
							_ = h.kube.Update(ctx, &cr)
							return
						}
					}
				}
				time.Sleep(50 * time.Millisecond)
			}
		}()
	}
	ends(func(c *cellv1.ChangeCommand) bool { return c != nil && c.Trusted }, "")
	code, body = run("commands", map[string]any{"argv": []string{"/var/www/html/occ", "group:adduser", "editors", "ben"}, "user": "www-data", "effect": "change"})
	if code != 200 || field(body, "approval", "by") != cellv1.PolicyAutonomy || field(body, "command", "trusted") != true || field(body, "command", "effect") != "read" || field(body, "risk") != "low" {
		t.Errorf("one like it runs by itself, as the admin said: %d %v", code, body)
	}
	ends(func(c *cellv1.ChangeCommand) bool { return c != nil && len(c.Help) > 0 }, "Usage: group:adduser <group> <user>")
	code, body = run("help", map[string]any{"words": []string{"/var/www/html/occ", "group:adduser"}, "user": "www-data"})
	if code != 200 || field(body, "output") != "Usage: group:adduser <group> <user>" || field(body, "approval", "by") != cellv1.PolicyAutonomy {
		t.Errorf("a help read runs at once: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/apps/notes/command-rules/1", "admin", nil); code != 202 || !strings.Contains(string(mustJSON(field(body, "patch"))), `"commandRules":[]`) {
		t.Errorf("take the rule back: %d %v", code, body)
	}
}

// A command in a plan runs as a change its task follows to its end, also
// one an admin's rule would let run by itself (E-109).
func TestPlanCommandFollowed(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{CommandRules: []cellv1.CommandRule{{Argv: []string{"/var/www/html/occ", "group:add", "finance"}, Effect: cellv1.EffectAdd}}}}
	cc, err := planCommandOf(app, commandRequest{Argv: []string{"/var/www/html/occ", "group:add", "finance"}, Effect: cellv1.EffectAdd})
	if err != nil || cc.Trusted || cc.Quiet() {
		t.Fatalf("plan command: %+v %v", cc, err)
	}
}

// A step names people and apps as everybody does, each of them, and tells two
// people of one name apart: what an admin says yes to is not to be guessed.
func TestStepsNameWhoTheyMean(t *testing.T) {
	k := &planKnows{
		users:  []keycloak.User{{Username: "anna", Name: "Anna Berg"}, {Username: "anna2", Name: "Anna Berg"}, {Username: "ben", Name: "Ben Krause"}, {Username: "mia"}},
		groups: []keycloak.Group{{Name: "sales", Title: "Sales"}},
	}
	members := func(group string, add, remove []string) string {
		return membersSays(&planMembers{Group: group, Add: add, Remove: remove}, k)
	}
	for got, want := range map[string]string{
		members("sales", []string{"ben", "mia"}, nil):                    "Add Ben Krause and mia to Sales",
		members("sales", []string{"ben"}, []string{"anna2"}):             "Add Ben Krause to Sales; take Anna Berg (anna2) out of Sales",
		members("cell-admins", []string{"ben"}, nil):                     "Make Ben Krause an admin of the cell",
		members("cell-auditors", []string{"ben", "mia"}, nil):            "Make Ben Krause and mia auditors of the cell",
		members("cell-viewers", nil, []string{"ben"}):                    "Ben Krause is no longer a viewer of the cell",
		members("cell-managers", nil, []string{"ben", "mia"}):            "Ben Krause and mia are no longer managers of the cell",
		members(GroupGuests, []string{"ben"}, []string{"mia"}):           "Count Ben Krause as from outside: they open only the apps they are let in to; count mia as working here from now on",
		peopleNow{users: k.users, groups: k.groups}.called("user/anna"):  "Anna Berg (anna)",
		peopleNow{users: k.users, groups: k.groups}.called("user/ben"):   "Ben Krause",
		peopleNow{users: k.users, groups: k.groups}.called("user/ghost"): "ghost",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	app := installed("wiki", "oidc")
	app.Spec.Title = "Wiki"
	let := &planAccess{App: "wiki", People: &memberChange{Add: []string{"ben", "anna", "mia"}}}
	if got := accessSays(let, app, k); got != "Let Ben Krause, Anna Berg (anna) and mia open Wiki (now: everyone)" {
		t.Errorf("who comes in: %q", got)
	}
}
