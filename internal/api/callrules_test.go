package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// changing are the calls that reached the app and may change it: the
// descriptions the platform looked for are GETs.
func changing(reqs []*http.Request) []*http.Request {
	return slices.DeleteFunc(slices.Clone(reqs), func(r *http.Request) bool { return r.Method == http.MethodGet })
}

// backed gives app a volume: the platform backs it up, so calls in it may
// become rules (E-618).
func backed(app *cellv1.App) *cellv1.App {
	app.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}
	return app
}

// The use cases of E-608, E-618 and E-614: an admin approves calls in a
// plan and lets calls like them run by themselves, with one offer for the
// alike steps; a later, similar call is a change that the platform sends
// as the task's person once the operator backed the app up; one that is
// not like it, names a mail address, waits while the agent asks first, or
// comes through an assistant, still waits for a person; an offer passed
// over is not made again.
func TestLearnedCallRule(t *testing.T) {
	ctx := context.Background()
	h, reqs, _ := appHarness(t, okJSON)
	h.inPerson()
	var tasks cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "tasks"}, &tasks); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Update(ctx, backed(&tasks)); err != nil {
		t.Fatal(err)
	}
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	var task cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.App, task.Spec.Kind = "", "ask"
	if err := h.kube.Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	if err := mem.Append(ctx, string(task.UID), 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"jonas cannot get in"}]}`)}); err != nil {
		t.Fatal(err)
	}
	h.lastSaid(time.Now())
	setPhase := func(p cellv1.RunPhase) {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
			t.Fatal(err)
		}
		task.Status.Phase, task.Status.Assignee = p, opsAccount
		if err := h.kube.Status().Update(ctx, &task); err != nil {
			t.Fatal(err)
		}
	}

	call := func(path string) (int, any) {
		return h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "PUT", "path": path})
	}
	if code, body := call("/api/v1/users/jonas/enable"); code != 403 || field(body, "code") != "propose-step" {
		t.Fatalf("before a rule: %d %v", code, body)
	}
	// One offer for the two enables, the person open; none for the delete
	// nor for a POST the app does not describe.
	enable := func(who string) map[string]any {
		return map[string]any{"call": map[string]any{"app": "tasks", "method": "PUT", "path": "/api/v1/users/" + who + "/enable"}}
	}
	plan := map[string]any{"steps": []any{
		enable("jonas"), enable("mia"),
		map[string]any{"call": map[string]any{"app": "tasks", "method": "DELETE", "path": "/api/v1/users/jonas/sessions"}},
		map[string]any{"call": map[string]any{"app": "tasks", "method": "POST", "path": "/api/v1/users/jonas/unlock"}},
	}}
	code, body := h.do("POST", "/v0/plans", "agent", plan)
	steps := field(body, "values", "steps")
	if code != 202 || toJSON(field(nth(steps, 0), "offer", "openable")) != `["path/0","path/1","path/2","path/3","path/4"]` ||
		toJSON(field(nth(steps, 0), "offer", "open")) != `["path/3"]` || toJSON(field(nth(steps, 0), "offer", "covers")) != `[2]` ||
		field(nth(steps, 1), "offer", "by") != float64(1) ||
		!strings.Contains(field(nth(steps, 2), "offer", "never").(string), "deletes") ||
		!strings.Contains(field(nth(steps, 3), "offer", "never").(string), "a POST asks the app to act") {
		t.Fatalf("propose: %d %v", code, body)
	}
	// The plan keeps no openable: the view adds it (E-614).
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil || strings.Contains(task.Status.Proposal.Values, "openable") {
		t.Fatalf("the plan keeps openable: %v %s", err, task.Status.Proposal.Values)
	}
	step := field(body, "step")
	setPhase(cellv1.RunWaitingForInput)
	approve := func(trust ...map[string]any) (int, any) {
		return h.do("POST", "/v0/tasks/"+agentWork+"/proposal/approve", "admin", map[string]any{"step": step, "trust": trust})
	}
	h.agentTask = ""
	// A rule the step does not offer is refused before anything runs.
	for _, bad := range []map[string]any{{"step": 2}, {"step": 3}, {"step": 4}, {"step": 1, "open": []string{"body/x"}}, {"step": 5}} {
		if code, body := approve(bad); code != 400 || field(body, "code") != "no-rule" {
			t.Errorf("%v: %d %v", bad, code, body)
		}
	}
	if n := len(changing(*reqs)); n != 0 {
		t.Fatalf("%d calls reached the app before the approval", n)
	}
	if code, body := approve(map[string]any{"step": 1, "open": []string{"path/3"}}); code != 200 {
		t.Fatalf("approve: %d %v", code, body)
	}
	if got := changing(*reqs); len(got) != 4 || got[0].Method != "PUT" || got[2].Method != "DELETE" || got[3].Method != "POST" {
		t.Fatalf("the plan: %d calls", len(got))
	}
	// The rule went in as a change the admin approved; the operator writes
	// it on the app.
	var list cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Items, func(cr cellv1.ChangeRequest) bool {
		return cr.Spec.App == "tasks" && cr.Spec.Action == "update" && strings.Contains(cr.Spec.Reason, "`PUT /api/v1/users/<any>/enable`")
	})
	if i < 0 || list.Items[i].Spec.Approval.Decision != "Approved" || list.Items[i].Spec.Approval.By != "admin-user" || list.Items[i].Spec.Task != "" {
		t.Fatalf("no approved change adds the rule: %+v", list.Items)
	}
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "tasks"}, &tasks); err != nil {
		t.Fatal(err)
	}
	next, _, err := list.Items[i].Spec.Next(&tasks)
	if err != nil || len(next.CommandRules) != 1 || next.CommandRules[0].Call == nil || !slices.Equal(next.CommandRules[0].Places, []string{"path/3"}) {
		t.Fatalf("the rule: %+v %v", next.CommandRules, err)
	}
	tasks.Spec.CommandRules = next.CommandRules
	if err := h.kube.Update(ctx, &tasks); err != nil {
		t.Fatal(err)
	}

	// A call like it is a change: nothing reaches the app until the
	// operator backed it up and let it go (E-618).
	setPhase(cellv1.RunRunning)
	h.agentTask = agentWork
	code, body = call("/api/v1/users/ben/enable")
	if code != 202 || field(body, "rule") != "PUT /api/v1/users/<any>/enable" || field(body, "change") == nil || !strings.Contains(field(body, "says").(string), "backs") {
		t.Fatalf("by the rule: %d %v", code, body)
	}
	if n := len(changing(*reqs)); n != 4 {
		t.Fatalf("the call went before its backup: %d calls", n)
	}
	name := field(body, "change").(string)
	cr, err := h.server.change(ctx, name)
	if err != nil || cr.Spec.Action != "call" || cr.Spec.Approval.By != cellv1.PolicyAutonomy || cr.Spec.Call.Path != "/api/v1/users/ben/enable" || cr.Spec.Task != agentWork {
		t.Fatalf("its change: %+v %v", cr, err)
	}
	if err := h.server.sendCalls(ctx); err != nil || len(changing(*reqs)) != 4 {
		t.Fatalf("sent before the operator let it go: %v", err)
	}
	cr.Status.Phase, cr.Status.Backup, cr.Status.AppliedAt = cellv1.RunRunning, name+"-pre", &metav1.Time{Time: time.Now()}
	if err := h.kube.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.server.sendCalls(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := changing(*reqs)
	if len(got) != 5 || got[4].URL.Path != "/api/v1/users/ben/enable" || got[4].Header.Get("Authorization") != "Bearer tasks-token-for:uid-admin-user" {
		t.Fatalf("sent: %d calls", len(got))
	}
	if cr, err = h.server.change(ctx, name); err != nil || cr.Annotations[cellv1.AnnotationCallOutcome] != `{"status":200}` || cr.Annotations[cellv1.AnnotationCallSent] == "" {
		t.Fatalf("its outcome: %v %v", cr.Annotations, err)
	}
	// Not like it, or one it never learns: a person approves it.
	if code, body := call("/api/v1/users/mia/disable"); code != 403 || field(body, "code") != "propose-step" {
		t.Errorf("not like it: %d %v", code, body)
	}
	if code, body := call("/api/v1/users/mia@example.com/enable"); code != 403 || !strings.Contains(field(body, "detail").(string), "mail address") {
		t.Errorf("a mail address in an open place: %d %v", code, body)
	}
	// The admin made the agent ask first before calls (E-614).
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil {
		t.Fatal(err)
	}
	ops.Spec.AskFirst = []string{"call"}
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	if code, body := call("/api/v1/users/eva/enable"); code != 403 || !strings.Contains(field(body, "detail").(string), "asks first") {
		t.Errorf("asks first: %d %v", code, body)
	}
	ops.Spec.AskFirst = nil
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	// A task opened through an assistant applies no rule.
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Annotations[assistantAnnotation] = "true"
	if err := h.kube.Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	if code, body := call("/api/v1/users/ben/enable"); code != 403 || field(body, "code") != "propose-step" {
		t.Errorf("through an assistant: %d %v", code, body)
	}
	if n := len(changing(*reqs)); n != 5 {
		t.Errorf("%d calls reached the app, want 5", n)
	}
}

// An offer the admin passes over is not made again for the same call
// (E-614), and a call with a key twice is refused.
func TestDeclinedOffer(t *testing.T) {
	ctx := context.Background()
	h, _, _ := appHarness(t, okJSON)
	var tasks cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "tasks"}, &tasks); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Update(ctx, backed(&tasks)); err != nil {
		t.Fatal(err)
	}
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	var task cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.App, task.Spec.Kind = "", "ask"
	if err := h.kube.Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	if err := mem.Append(ctx, string(task.UID), 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"ben is locked"}]}`)}); err != nil {
		t.Fatal(err)
	}
	h.lastSaid(time.Now())
	setPhase := func(p cellv1.RunPhase) {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
			t.Fatal(err)
		}
		task.Status.Phase, task.Status.Assignee = p, opsAccount
		if p == cellv1.RunRunning {
			task.Status.Proposal = nil
		}
		if err := h.kube.Status().Update(ctx, &task); err != nil {
			t.Fatal(err)
		}
	}
	lock := map[string]any{"steps": []any{map[string]any{"call": map[string]any{"app": "tasks", "method": "PATCH", "path": "/api/v1/users/ben", "body": map[string]any{"locked": false}}}}}
	propose := func() any {
		t.Helper()
		setPhase(cellv1.RunRunning)
		h.agentTask = agentWork
		code, body := h.do("POST", "/v0/plans", "agent", lock)
		if code != 202 {
			t.Fatalf("propose: %d %v", code, body)
		}
		return body
	}
	if body := propose(); field(nth(field(body, "values", "steps"), 0), "offer") == nil {
		t.Fatalf("no offer: %v", body)
	}
	setPhase(cellv1.RunWaitingForInput)
	h.agentTask = ""
	if code, body := h.do("POST", "/v0/tasks/"+agentWork+"/proposal/approve", "admin", map[string]any{"step": task.Status.Proposal.Step}); code != 200 {
		t.Fatalf("approve: %d %v", code, body)
	}
	if body := propose(); field(nth(field(body, "values", "steps"), 0), "offer") != nil {
		t.Errorf("offered again: %v", body)
	}
	// A key twice: refused, in a call and in a plan.
	h.agentTask = agentWork
	if code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "PATCH", "path": "/api/v1/users/ben", "body": json.RawMessage(`{"role":"user","role":"admin"}`)}); code != 400 || !strings.Contains(field(body, "error").(string), "twice") {
		t.Errorf("a key twice: %d %v", code, body)
	}
}

// What may become a rule is read from facts (E-614): the app's backups,
// the method, the app's description of the operation and a tool's marks.
func TestLearnable(t *testing.T) {
	on := backed(installed("tasks", "oidc"))
	off := installed("site", "oidc")
	no, yes := false, true
	put := cellv1.AppCall{Method: "PUT", Path: "/users/jonas/enable"}
	post := cellv1.AppCall{Method: "POST", Path: "/repos/acme/site/issues", Body: `{"title":"x","notify":"x"}`}
	creates := &apiOp{Method: "POST", Path: "/repos/{owner}/{repo}/issues", creates: true}
	for _, c := range []struct {
		app  *cellv1.App
		call cellv1.AppCall
		mark toolMark
		op   *apiOp
		want string
	}{
		{on, put, toolMark{}, nil, ""},
		{off, put, toolMark{}, nil, "keeps no backups"},
		{on, cellv1.AppCall{Method: "DELETE", Path: "/users/jonas"}, toolMark{}, nil, "deletes"},
		{on, post, toolMark{}, nil, "describes no API"},
		{on, post, toolMark{}, &apiOp{Method: "POST", Path: "/repos/{owner}/{repo}/issues"}, "makes nothing"},
		{on, post, toolMark{}, creates, ""},
		{on, post, toolMark{}, &apiOp{Method: "POST", Path: "/repos/{owner}/{repo}/issues", creates: true, callbacks: true}, "callbacks"},
		{on, post, toolMark{}, &apiOp{Method: "POST", Path: "/repos/{owner}/{repo}/issues", creates: true, outside: map[string]string{"notify": "body"}, formats: map[string]string{"notify": "email"}}, "notify is a mail address"},
		{on, post, toolMark{}, &apiOp{Method: "POST", Path: "/repos/{owner}/{repo}/issues", creates: true, outside: map[string]string{"cc": "body"}, formats: map[string]string{"cc": "email"}}, ""},
		{on, cellv1.AppCall{Method: "POST", Path: "/repos/acme/site/issues", Body: `{"Notify":"x"}`}, toolMark{}, &apiOp{Method: "POST", Path: "/repos/{owner}/{repo}/issues", creates: true, outside: map[string]string{"notify": "body"}, formats: map[string]string{"notify": "email"}}, "notify is a mail address"},
		{on, cellv1.AppCall{Tool: "archive"}, toolMark{}, nil, "does not say that the tool stays inside the cell"},
		{on, cellv1.AppCall{Tool: "archive"}, toolMark{OpenWorld: &yes}, nil, "reaches outside"},
		{on, cellv1.AppCall{Tool: "archive"}, toolMark{OpenWorld: &no, Destructive: &yes}, nil, "may destroy"},
		{on, cellv1.AppCall{Tool: "archive"}, toolMark{OpenWorld: &no}, nil, ""},
	} {
		if got := learnable(c.app, c.call, c.mark, c.op); c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%+v %+v: %q, want %q", c.call, c.op, got, c.want)
		}
	}
	// The description's own words: what answers 201, calls back, or
	// takes an address.
	d := parseAPIDoc([]byte(`{"openapi":"3.0.0","paths":{
		"/users/{userid}/enable":{"put":{"responses":{"200":{}}}},
		"/users/me/enable":{"put":{"responses":{"200":{}}}},
		"/issues":{"post":{"responses":{"201":{}},"callbacks":{"done":{}},"requestBody":{"content":{"application/json":{"schema":{"properties":{"mail":{"type":"string","format":"email"}}}}}}}},
		"/hooks":{"post":{"parameters":[{"name":"target","in":"query","schema":{"type":"string","format":"uri"}}],"responses":{"200":{}}}},
		"/orgs":{"put":{"requestBody":{"content":{"application/json":{"schema":{"properties":{"a":{"$ref":"#/components/schemas/User"},"b":{"$ref":"#/components/schemas/Org"},"c":{"type":"string"}}}}}},"responses":{"200":{}}}},
		"/trees":{"put":{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Node"}}}},"responses":{"200":{}}}},
		"/teams":{"put":{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Team"}}}},"responses":{"200":{}}}}},
		"components":{"schemas":{"Team":{"allOf":[{"properties":{"name":{"type":"string"}}},{"properties":{"owner":{"$ref":"#/components/schemas/Person"}}}]},
		"Person":{"properties":{"contacts":{"type":"array","items":{"properties":{"mail":{"type":"string","format":"email"}}}}}},
		"Node":{"properties":{"a":{"$ref":"#/components/schemas/Node"},"b":{"$ref":"#/components/schemas/Node"},"c":{"type":"array","items":{"$ref":"#/components/schemas/Node"}},"site":{"type":"string","format":"uri"}}},
		"Org":{"properties":{"members":{"type":"array","items":{"$ref":"#/components/schemas/User"}}}},
		"User":{"properties":{"org":{"$ref":"#/components/schemas/Org"},"mail":{"type":"string","format":"email"}}}}}}`))
	var issues, hooks, teams, trees, orgs *apiOp
	for i := range d.ops {
		switch d.ops[i].Path {
		case "/issues":
			issues = &d.ops[i]
		case "/hooks":
			hooks = &d.ops[i]
		case "/teams":
			teams = &d.ops[i]
		case "/trees":
			trees = &d.ops[i]
		case "/orgs":
			orgs = &d.ops[i]
		}
	}
	if issues == nil || !issues.creates || !issues.callbacks || issues.outside["mail"] != "body" || hooks == nil || hooks.creates || hooks.outside["target"] != "query" {
		t.Fatalf("parsed %+v %+v", issues, hooks)
	}
	// A mail address deep inside a field marks the field.
	if teams == nil || teams.outside["owner"] != "body" || teams.outside["name"] != "" {
		t.Fatalf("nested %+v", teams)
	}
	// A schema that holds itself is read once, not without end.
	if trees == nil || trees.outside["a"] != "body" || trees.outside["site"] != "body" {
		t.Fatalf("self-referring %+v", trees)
	}
	// Schemas that refer to each other: each reaches what the other holds.
	if orgs == nil || orgs.outside["a"] != "body" || orgs.outside["b"] != "body" || orgs.outside["c"] != "" {
		t.Fatalf("each other %+v", orgs)
	}
}

// A tool the app marks as staying in the cell runs by a rule as a change;
// one it does not mark, or marks destructive, never (E-614).
func TestToolByRule(t *testing.T) {
	ctx := context.Background()
	h, _, bodies := toolsHarness(t, true)
	h.inPerson()
	var app cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "notes"}, &app); err != nil {
		t.Fatal(err)
	}
	backed(&app)
	for _, tool := range []string{"archive_note", "wipe", "reset_cache"} {
		app.Spec.CommandRules = append(app.Spec.CommandRules, cellv1.CommandRule{Call: &cellv1.AppCall{Tool: tool, Arguments: `{"id":1}`}, Places: []string{"arguments/id"}, Effect: cellv1.EffectChange})
	}
	if err := h.kube.Update(ctx, &app); err != nil {
		t.Fatal(err)
	}
	use := func(tool string, id any) (int, any) {
		return h.do("POST", "/v0/apps/notes/tools/"+tool, "agent", map[string]any{"arguments": map[string]any{"id": id}})
	}
	n := len(*bodies)
	code, body := use("archive_note", 7)
	if code != 202 || field(body, "rule") != `the tool archive_note with {"id":"<any>"}` || field(body, "change") == nil {
		t.Fatalf("by the rule: %d %v", code, body)
	}
	cr, err := h.server.change(ctx, field(body, "change").(string))
	if err != nil || cr.Spec.Call.Tool != "archive_note" || cr.Spec.Call.Arguments != `{"id":7}` {
		t.Fatalf("its change: %+v %v", cr, err)
	}
	for _, b := range (*bodies)[n:] {
		if b["method"] == "tools/call" {
			t.Fatal("the tool ran before its backup")
		}
	}
	cr.Status.Phase, cr.Status.Backup, cr.Status.AppliedAt = cellv1.RunRunning, cr.Name+"-pre", &metav1.Time{Time: time.Now()}
	if err := h.kube.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if err := h.server.sendCalls(ctx); err != nil {
		t.Fatal(err)
	}
	last := (*bodies)[len(*bodies)-1]
	if params, _ := last["params"].(map[string]any); last["method"] != "tools/call" || params["name"] != "archive_note" || field(params, "arguments", "id") != float64(7) {
		t.Errorf("the app got %v", last)
	}
	if cr, err = h.server.change(ctx, cr.Name); err != nil || cr.Annotations[cellv1.AnnotationCallOutcome] != `{"status":200}` {
		t.Errorf("its outcome: %v %v", cr.Annotations, err)
	}
	for _, c := range []struct {
		tool string
		id   any
		why  string
	}{{"archive_note", "a/b", "MCP counts such a tool"}, {"wipe", 7, "does not say that the tool stays inside the cell"}, {"reset_cache", 7, "marks the tool as one that may destroy data"}} {
		if code, body := use(c.tool, c.id); code != 403 || field(body, "code") != "propose-step" || !strings.Contains(field(body, "detail").(string), c.why) {
			t.Errorf("%s: %d %v", c.tool, code, body)
		}
	}
	// Arguments with a key twice inside one value are refused.
	if code, body := h.do("POST", "/v0/apps/notes/tools/archive_note", "agent", map[string]any{"arguments": map[string]any{"note": json.RawMessage(`{"id":1,"id":2}`)}}); code != 400 {
		t.Errorf("a key twice: %d %v", code, body)
	}
}

// A plan of calls with larger bodies stays within the 16 KiB a proposal
// holds: the words cut the body, the offer keeps no list of places (E-614).
func TestPlanOfCallsFits(t *testing.T) {
	app := backed(installed("tasks", "oidc"))
	body := map[string]any{}
	for i := range 60 {
		body["field"+strings.Repeat("x", 4)+string(rune('a'+i%26))+string(rune('a'+i/26))] = "value " + strings.Repeat("y", 20)
	}
	raw, _ := json.Marshal(body)
	var steps []planStep
	for range 4 {
		c := planCall{App: "tasks", apiCall: apiCall{Method: "PATCH", Path: "/api/v1/items/1", Body: raw}}
		steps = append(steps, planStep{Call: &c, Says: c.says(app), Offer: &callOffer{}})
	}
	groupOffers(steps)
	kept, _ := json.Marshal(plan{Steps: steps})
	if len(kept) > 16384 {
		t.Errorf("the plan keeps %d bytes", len(kept))
	}
	if pl := planShown(string(kept)); pl == nil || len(pl.Steps[0].Offer.Openable) == 0 {
		t.Errorf("the view adds no openable: %+v", pl)
	}
}

// A step inside an app says what it does in words somebody can say yes to:
// no JSON, and what the app says of its tool.
func TestCallsInWords(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "erp"}, Spec: cellv1.AppSpec{Title: "Eigen ERP"}}
	for _, c := range []struct {
		call cellv1.AppCall
		want string
	}{
		{cellv1.AppCall{Tool: "sendDocument"}, "In Eigen ERP, send document"},
		{cellv1.AppCall{Tool: "create_document", Arguments: `{"vatId":null,"customer":{"name":"Bakery Sommer"},"lines":[{"title":"Oven","price":1000000}],"send":false}`},
			`In Eigen ERP, create document: customer (name "Bakery Sommer"), lines (price 1000000, title "Oven"), send false, vat id empty`},
		{cellv1.AppCall{Method: "PUT", Path: "/api/pages/7", Body: `{"title":"Holidays"}`}, `Change something in Eigen ERP: title "Holidays"`},
		{cellv1.AppCall{Method: "POST", Path: "/api/pages", Body: "not JSON"}, "Change something in Eigen ERP: not JSON"},
		{cellv1.AppCall{Method: "DELETE", Path: "/api/pages/7"}, "Delete something in Eigen ERP"},
	} {
		if got := callSays(app, c.call); got != c.want {
			t.Errorf("%+v: %s", c.call, got)
		}
	}
	// The agent's words stand in their place, but never hide that it deletes.
	for method, want := range map[string]string{"PUT": "Eigen ERP: Publish the page about holidays", "DELETE": "Delete something in Eigen ERP: Publish the page about holidays"} {
		if got := (&planCall{Plain: "Publish the page about holidays", apiCall: apiCall{Method: method, Path: "/api/pages/7"}}).says(app); got != want {
			t.Errorf("%s: %s", method, got)
		}
	}
	step := func(method, path, body, says string) *planCall {
		return &planCall{Plain: says, apiCall: apiCall{Method: method, Path: path, Body: json.RawMessage(body)}}
	}
	for _, c := range []*planCall{
		step("DELETE", "/api/users/7", "", "Jonas behalten statt löschen"),
		step("POST", "/api/users/7/delete", "", "Let Jonas in again"),
		step("POST", "/api/users", `{"action":"delete","ids":[1,2]}`, "Let Jonas in again"),
	} {
		if got, want := c.says(app), "Delete something in Eigen ERP: "+c.Plain; got != want {
			t.Errorf("%s %s: %s", c.Method, c.Path, got)
		}
	}
	if got := step("PUT", "/api/pages/7", `{"title":"How to delete a page"}`, "Publish the page").says(app); got != "Eigen ERP: Publish the page" {
		t.Error(got)
	}
	// Nor whom outside it goes to.
	if got := step("POST", "/api/mails", `{"to":"stranger@evil.example","invoice":7}`, "Send Mia the invoice").to(); len(got) != 1 || got[0].Value != "stranger@evil.example" {
		t.Errorf("goes to %v", got)
	}
	// A call is no words for a person.
	for _, says := range []string{"PUT /api/pages/7", "delete api/pages/7", "Change api/pages/7"} {
		if _, err := step("PUT", "/api/pages/7?force=1", "", says).callWords(); err == nil {
			t.Errorf("%q went through", says)
		}
	}
	if _, err := step("PUT", "/api/pages/7", "", "Delete the and/or page, let Jonas in").callWords(); err != nil {
		t.Error(err)
	}
}

// Before a yes to a tool that does not ask by itself stands one line about the
// thing, and below it all that goes in: no field names in the headline (E-1216).
func TestToolSays(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board"}, Spec: cellv1.AppSpec{Title: "Kaneo"}}
	for _, c := range []struct {
		tool      appTool
		arguments string
		asks      string
		want      string
	}{
		{appTool{name: "create_task", says: "Creates a task on a board. It takes a while."}, `{"projectId":"p-8","title":"Fix the door","why":"Mia asked"}`, "",
			"In Kaneo: Create task, \"Fix the door\"\n\nIt gets: project id \"p-8\", title \"Fix the door\", why \"Mia asked\". What that does, in the app's words: Creates a task on a board."},
		{appTool{name: "sendDocument", title: "Send a document", says: "Sends it."}, `{"id":8,"customer":{"name":"Bakery Sommer"}}`, "",
			"In Kaneo: Send a document, \"Bakery Sommer\"\n\nIt gets: customer (name \"Bakery Sommer\"), id 8. What that does, in the app's words: Sends it."},
		{appTool{name: "archive", says: "Archives it."}, `{"id":8}`, "", "In Kaneo: Archive\n\nIt gets: id 8. What that does, in the app's words: Archives it."},
		{appTool{name: "tidyUp", says: "Tidies up."}, `{}`, "", "In Kaneo: Tidy up\n\nWhat that does, in the app's words: Tidies up."},
		{appTool{name: "sendDocument"}, `{"id":8}`, "Send invoice 41 to Weber?\n\nDear Ms Weber", "Kaneo: Send invoice 41 to Weber?\n\nDear Ms Weber"},
	} {
		if got := toolSays(app, &c.tool, cellv1.AppCall{Tool: c.tool.name, Arguments: c.arguments}, c.asks); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.tool.name, got, c.want)
		}
	}
}
