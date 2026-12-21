package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The use case of E-608: an admin approves a call in a plan and lets calls
// like it run by themselves; a later, similar call applies itself as the
// task's person and is in the change log, and one that is not like it, or
// that the platform never learns, still waits for a person.
func TestLearnedCallRule(t *testing.T) {
	ctx := context.Background()
	h, reqs, _ := appHarness(t, okJSON)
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
	h.server.signIns.set("uid-admin-user", "r1")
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
	// The plan offers a rule for the call and none for the delete.
	plan := map[string]any{"steps": []any{
		map[string]any{"call": map[string]any{"app": "tasks", "method": "PUT", "path": "/api/v1/users/jonas/enable"}},
		map[string]any{"call": map[string]any{"app": "tasks", "method": "DELETE", "path": "/api/v1/users/jonas/sessions"}},
	}}
	code, body := h.do("POST", "/v0/plans", "agent", plan)
	steps := field(body, "values", "steps")
	if code != 202 || toJSON(field(nth(steps, 0), "offer", "openable")) != `["path/0","path/1","path/2","path/3","path/4"]` ||
		!strings.Contains(field(nth(steps, 1), "offer", "never").(string), "deletes") {
		t.Fatalf("propose: %d %v", code, body)
	}
	step := field(body, "step")
	setPhase(cellv1.RunWaitingForInput)
	h.agentTask = ""
	approve := func(trust ...map[string]any) (int, any) {
		return h.do("POST", "/v0/tasks/"+agentWork+"/proposal/approve", "admin", map[string]any{"step": step, "trust": trust})
	}
	// A rule the step does not offer is refused before anything runs.
	for _, bad := range []map[string]any{{"step": 2}, {"step": 1, "open": []string{"body/x"}}, {"step": 3}} {
		if code, body := approve(bad); code != 400 || field(body, "code") != "no-rule" {
			t.Errorf("%v: %d %v", bad, code, body)
		}
	}
	if len(*reqs) != 0 {
		t.Fatalf("%d calls reached the app before the approval", len(*reqs))
	}
	if code, body := approve(map[string]any{"step": 1, "open": []string{"path/3"}}); code != 200 {
		t.Fatalf("approve: %d %v", code, body)
	}
	if len(*reqs) != 2 || (*reqs)[0].Method != "PUT" || (*reqs)[1].Method != "DELETE" {
		t.Fatalf("the plan: %d calls", len(*reqs))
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
	var app cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "tasks"}, &app); err != nil {
		t.Fatal(err)
	}
	next, _, err := list.Items[i].Spec.Next(&app)
	if err != nil || len(next.CommandRules) != 1 || next.CommandRules[0].Call == nil || !slices.Equal(next.CommandRules[0].Places, []string{"path/3"}) {
		t.Fatalf("the rule: %+v %v", next.CommandRules, err)
	}
	app.Spec.CommandRules = next.CommandRules
	if err := h.kube.Update(ctx, &app); err != nil {
		t.Fatal(err)
	}

	// A call like it applies itself, as the person (with the sign-in their
	// approval kept), in the change log.
	setPhase(cellv1.RunRunning)
	h.agentTask = agentWork
	code, body = call("/api/v1/users/mia/enable")
	if code != 200 || field(body, "status") != float64(200) || field(body, "rule") != "PUT /api/v1/users/<any>/enable" || field(body, "change") == nil {
		t.Fatalf("by the rule: %d %v", code, body)
	}
	if r := (*reqs)[2]; r.URL.Path != "/api/v1/users/mia/enable" || r.Header.Get("Authorization") != "Bearer tasks-token-of:access-of:refresh-of:admin" {
		t.Errorf("app got %s with %q", r.URL.Path, r.Header.Get("Authorization"))
	}
	cr, err := h.server.change(ctx, field(body, "change").(string))
	if err != nil || cr.Spec.Action != "call" || cr.Spec.Approval.By != cellv1.PolicyAutonomy || cr.Spec.Call.Path != "/api/v1/users/mia/enable" ||
		cr.Annotations[cellv1.AnnotationCallOutcome] != `{"status":200}` || cr.Spec.Task != agentWork {
		t.Fatalf("its change: %+v %v", cr, err)
	}
	// Not like it, or one it never learns: a person approves it.
	if code, body := call("/api/v1/users/mia/disable"); code != 403 || field(body, "code") != "propose-step" {
		t.Errorf("not like it: %d %v", code, body)
	}
	if code, body := call("/api/v1/users/admin/enable"); code != 403 || !strings.Contains(field(body, "detail").(string), "more rights") {
		t.Errorf("a never word in an open place: %d %v", code, body)
	}
	if len(*reqs) != 3 {
		t.Errorf("%d calls reached the app, want 3", len(*reqs))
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
}

// A tool the app does not mark harmless runs by a rule like a call; one
// whose name says it deletes, or that the app marks destructive, never.
func TestToolByRule(t *testing.T) {
	ctx := context.Background()
	h, _, bodies := toolsHarness(t, true)
	var app cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "notes"}, &app); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"archive_note", "wipe", "reset_cache"} {
		app.Spec.CommandRules = append(app.Spec.CommandRules, cellv1.CommandRule{Call: &cellv1.AppCall{Tool: tool, Arguments: `{"id":1}`}, Places: []string{"arguments/id"}, Effect: cellv1.EffectChange})
	}
	if err := h.kube.Update(ctx, &app); err != nil {
		t.Fatal(err)
	}
	use := func(tool string, id any) (int, any) {
		return h.do("POST", "/v0/apps/notes/tools/"+tool, "agent", map[string]any{"arguments": map[string]any{"id": id}})
	}
	code, body := use("archive_note", 7)
	if code != 200 || field(body, "isError") != false || field(body, "rule") != `the tool archive_note with {"id":"<any>"}` || field(body, "change") == nil {
		t.Fatalf("by the rule: %d %v", code, body)
	}
	last := (*bodies)[len(*bodies)-1]
	if params, _ := last["params"].(map[string]any); last["method"] != "tools/call" || params["name"] != "archive_note" || field(params, "arguments", "id") != float64(7) {
		t.Errorf("the app got %v", last)
	}
	if cr, err := h.server.change(ctx, field(body, "change").(string)); err != nil || cr.Spec.Call.Tool != "archive_note" || cr.Spec.Call.Arguments != `{"id":7}` {
		t.Errorf("its change: %+v %v", cr, err)
	}
	for _, c := range []struct {
		tool string
		id   any
		why  string
	}{{"archive_note", "a/b", "MCP counts such a tool"}, {"wipe", 7, "deletes"}, {"reset_cache", 7, "marks the tool as one that may destroy data"}} {
		if code, body := use(c.tool, c.id); code != 403 || field(body, "code") != "propose-step" || !strings.Contains(field(body, "detail").(string), c.why) {
			t.Errorf("%s: %d %v", c.tool, code, body)
		}
	}
}
