package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/agent"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// opened is a task the platform opened itself, with nobody on it.
func opened(name, kind, app, input string, ago time.Duration) *cellv1.Task {
	return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(time.Now().Add(-ago)), Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec: cellv1.TaskSpec{Kind: kind, App: app, Input: input, Requester: cellv1.Requester{Kind: "Operator", Name: "cell-operator"}}}
}

// nobodyOnDuty is the setting as the installation makes it.
func nobodyOnDuty() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.DutyConfig}}
}

// An admin's own AI assistant comes by and does the work of the cell's
// agents, with their tools and rights (E-893).
func TestOnDuty(t *testing.T) {
	notes := installed("notes", "oidc")
	theirs := askOf("ask-mia", "none-user", "What does my contract say?", "")
	h := newHarness(t, notes, nobodyOnDuty(), installed("wiki", "oidc"), opened("diagnose-wiki", "diagnose", "wiki", "wiki restarted 4 times", 2*time.Hour),
		opened("diagnose-notes", "diagnose", "notes", "notes does not answer", 3*time.Hour), theirs)
	h.server.Desk = &agent.Desk{Log: slog.New(slog.DiscardHandler)}
	actions := &store.Memory{}
	h.server.Actions = actions
	ctx := t.Context()
	take := func() (string, map[string]any) {
		t.Helper()
		code, body := h.do("POST", "/v0/duty/work", "assistant", nil)
		if code != http.StatusOK {
			t.Fatalf("takeWork: %d %v", code, body)
		}
		name, _ := field(body, "name").(string)
		return name, body.(map[string]any)
	}
	do := func(name, tool string, input any) map[string]any {
		t.Helper()
		code, body := h.do("POST", "/v0/duty/steps", "assistant", map[string]any{"name": name, "tool": tool, "input": input})
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", tool, code, body)
		}
		return body.(map[string]any)
	}
	if _, body := h.do("GET", "/v0/duty", "admin", nil); field(body, "needed") != true || field(body, "waits") != float64(2) || field(body, "by") != nil || !strings.Contains(field(body, "ask").(string), "takeWork") {
		t.Errorf("before anyone came: %v", body)
	}
	name, work := take()
	brief := work["brief"].(string)
	if name != "diagnose-notes" || work["left"] != float64(1) {
		t.Fatalf("the oldest comes first: %v", work)
	}
	for _, want := range []string{"diagnose-notes", "notes does not answer", "doWork", "`getApp(name*)`", "`restartApp(", "`answer(", "## Topics"} {
		if !strings.Contains(brief, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	if len(brief) > 60_000 {
		t.Errorf("the brief has %d characters", len(brief))
	}
	if out := do(name, "getApp", map[string]any{"name": "notes"})["output"].(string); !strings.HasPrefix(out, "[step 1]") || !strings.Contains(out, `"notes"`) {
		t.Errorf("getApp: %q", out)
	}
	if out := do(name, "nonsense", map[string]any{})["output"].(string); !strings.HasPrefix(out, "ERROR no tool") {
		t.Errorf("no such tool: %q", out)
	}
	if out := do(name, "openTopic", map[string]any{"topics": []string{"mail"}})["output"].(string); !strings.Contains(out, "## mail") || !strings.Contains(out, "`getMail(") {
		t.Errorf("a topic comes with its tools: %q", out)
	}
	// A restart is the agent's own to do, and in its name.
	do(name, "restartApp", map[string]any{"name": "notes", "reason": "It does not answer."})
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &changes); err != nil || len(changes.Items) != 1 || changes.Items[0].Spec.Requester.Kind != "Agent" || changes.Items[0].Spec.Task != name {
		t.Fatalf("the restart: %v %+v", err, changes.Items)
	}
	as, _ := actions.Actions(ctx, store.ActionFilter{Task: name, Limit: 50})
	if len(as) == 0 || as[0].Actor != opsAccount || !strings.HasPrefix(as[0].Detail, "by the assistant of ") {
		t.Errorf("the record says whose assistant it was: %+v", as)
	}
	// While it works, the agent's own process keeps off, and so does someone else.
	if d := field(mustGet(t, h, "/v0/tasks/"+name), "desk"); field(d, "by") == nil {
		t.Errorf("the task does not say who works on it: %v", d)
	}
	if code, body := h.do("POST", "/v0/duty/steps", "admin", map[string]any{"name": "ask-mia", "tool": "getApp"}); code != http.StatusConflict || field(body, "code") != "not-your-work" {
		t.Errorf("work nobody gave: %d %v", code, body)
	}
	end := do(name, "answer", map[string]any{"summary": "Notes answers again after a restart.", "understood": "Notes did not answer."})
	if end["over"] != true || !strings.Contains(end["says"].(string), "takeWork") {
		t.Errorf("the end: %v", end)
	}
	if now := h.taskNow(name); now.Status.Phase != cellv1.RunSucceeded || now.Status.Answer == nil || now.Status.Answer.Summary != "Notes answers again after a restart." {
		t.Errorf("the task after it: %+v", now.Status)
	}
	// The second, then nothing: what somebody else asked is not for it.
	if name, _ = take(); name != "diagnose-wiki" {
		t.Fatalf("the second is %q", name)
	}
	if end := do(name, "ask", map[string]any{"question": "Did you change the wiki's theme yesterday?"}); end["over"] != true || strings.Contains(end["says"].(string), "takeWork") {
		t.Errorf("a question ends it: %v", end)
	}
	if name, work := take(); name != "" || work["left"] != float64(0) {
		t.Errorf("nothing waits any more: %v", work)
	}
	if _, body := h.do("GET", "/v0/duty", "admin", nil); field(body, "by") == nil || field(body, "done") != float64(2) || field(body, "waits") != float64(0) || field(body, "late") != nil {
		t.Errorf("after the visit: %v", body)
	}
	// Everything that asks whether somebody thinks here counts it.
	if _, body := h.do("GET", "/v0/whoami", "admin", nil); field(body, "onDuty") != field(mustGet(t, h, "/v0/duty"), "by") || field(body, "agentReady") != false {
		t.Errorf("whoami: %v", body)
	}
	if _, body := h.do("GET", "/v0/whoami", "none", nil); field(body, "onDuty") != nil {
		t.Errorf("whoami tells everyone: %v", body)
	}
	for _, step := range field(mustGet(t, h, "/v0/setup"), "steps").([]any) {
		if field(step, "id") == "models" && field(step, "state") != "done" {
			t.Errorf("the first setup still asks for an AI: %v", step)
		}
	}
	changeAgents(t, h, func(a *cellv1.Agent) { a.Spec.Kinds = append(a.Spec.Kinds, cellv1.TaskRequest) })
	if ok, err := h.server.preparer(ctx); err != nil || !ok {
		t.Errorf("requests for software wait for nobody: %v %v", ok, err)
	}
	// What people ask for goes to it, unless its agent rests.
	req := opened("request-crm", cellv1.TaskRequest, "", "Mia wants a CRM", 0)
	req.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "none-user", ID: "none-id"}
	if err := h.kube.Create(ctx, req); err != nil {
		t.Fatal(err)
	}
	if d := mustGet(t, h, "/v0/duty"); field(d, "waits") != float64(1) {
		t.Errorf("a request for software: %v", d)
	}
	changeAgents(t, h, func(a *cellv1.Agent) { a.Spec.Paused = true })
	if d := mustGet(t, h, "/v0/duty"); field(d, "waits") != float64(0) {
		t.Errorf("a paused agent's work: %v", d)
	}
	if code, body := h.do("POST", "/v0/duty/work", "viewer", nil); code != http.StatusForbidden {
		t.Errorf("a viewer: %d %v", code, body)
	}
	if code, _ := h.do("DELETE", "/v0/duty", "admin", nil); code != http.StatusNoContent {
		t.Errorf("ending it: %d", code)
	}
	if _, body := h.do("GET", "/v0/duty", "admin", nil); field(body, "by") != nil {
		t.Errorf("after ending it: %v", body)
	}
}

// Work an assistant left halfway goes on with whoever comes next.
func TestLeftAtTheDesk(t *testing.T) {
	h := newHarness(t, nobodyOnDuty(), installed("notes", "oidc"), opened("diagnose-notes", "diagnose", "notes", "notes does not answer", time.Hour))
	h.server.Desk = &agent.Desk{Log: slog.New(slog.DiscardHandler)}
	ctx := t.Context()
	now := time.Now()
	h.server.Now = func() time.Time { return now }
	if code, body := h.do("POST", "/v0/duty/work", "assistant", nil); code != http.StatusOK || field(body, "name") != "diagnose-notes" {
		t.Fatalf("takeWork: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/duty/steps", "assistant", map[string]any{"name": "diagnose-notes", "tool": "getApp", "input": map[string]any{"name": "notes"}}); code != http.StatusOK {
		t.Fatal(code)
	}
	now = now.Add(30 * time.Minute)
	if err := h.server.clearDesks(ctx); err != nil || h.taskNow("diagnose-notes").Status.Phase != cellv1.RunRunning {
		t.Fatalf("half an hour is no reason: %v", err)
	}
	now = now.Add(20 * time.Minute)
	if err := h.server.clearDesks(ctx); err != nil {
		t.Fatal(err)
	}
	if left := h.taskNow("diagnose-notes"); left.Status.Phase != cellv1.RunPending || deskOf(left) != nil {
		t.Fatalf("it waits again: %+v", left.Status)
	}
	if code, body := h.do("POST", "/v0/duty/steps", "assistant", map[string]any{"name": "diagnose-notes", "tool": "getApp"}); code != http.StatusConflict {
		t.Errorf("the one who left: %d %v", code, body)
	}
	_, body := h.do("POST", "/v0/duty/work", "assistant", nil)
	brief, _ := field(body, "brief").(string)
	for _, want := range []string{"notes does not answer", "You called getApp", leftHalfway} {
		if !strings.Contains(brief, want) {
			t.Errorf("the next one does not read %q", want)
		}
	}
	// With a model of the agents' own, theirs come first.
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: `{"configured":true,"providers":[]}`}}); err != nil {
		t.Fatal(err)
	}
	fresh := opened("diagnose-new", "diagnose", "notes", "again", 0)
	fresh.CreationTimestamp = metav1.NewTime(now)
	if err := h.kube.Create(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("POST", "/v0/duty/work", "assistant", nil); field(body, "name") != nil {
		t.Errorf("taken from under the agent: %v", body)
	}
	// Whoever sits down at work that waited since yesterday has their time.
	yesterday, from := metav1.NewTime(now.Add(-24*time.Hour)), int32(0)
	old := opened("diagnose-old", "diagnose", "notes", "slow", 24*time.Hour)
	old.Status = cellv1.TaskStatus{Phase: cellv1.RunPending, Assignee: h.taskNow("diagnose-notes").Status.Assignee, StartedAt: &yesterday, From: &from, Waits: &cellv1.TaskWaits{Reason: cellv1.WaitAway, Since: yesterday, Until: metav1.NewTime(now)}}
	if err := h.kube.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("POST", "/v0/duty/work", "assistant", nil); field(body, "name") != "diagnose-old" {
		t.Fatalf("takeWork: %v", body)
	}
	if err := h.server.clearDesks(ctx); err != nil || h.taskNow("diagnose-old").Status.Phase != cellv1.RunRunning {
		t.Errorf("taken back at once: %v", err)
	}
}

func changeAgents(t *testing.T, h *harness, change func(*cellv1.Agent)) {
	t.Helper()
	var agents cellv1.AgentList
	if err := h.kube.List(t.Context(), &agents); err != nil {
		t.Fatal(err)
	}
	for i := range agents.Items {
		change(&agents.Items[i])
		if err := h.kube.Update(t.Context(), &agents.Items[i]); err != nil {
			t.Fatal(err)
		}
	}
}

func mustGet(t *testing.T, h *harness, path string) any {
	t.Helper()
	code, body := h.do("GET", path, "admin", nil)
	if code != http.StatusOK {
		raw, _ := json.Marshal(body)
		t.Fatalf("GET %s: %d %s", path, code, raw)
	}
	return body
}
