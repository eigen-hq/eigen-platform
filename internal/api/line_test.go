package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

const lineAsks = "Please open Notes to Marketing and pause it. Give Notes the title Board."

// lineCell is a cell whose admin asked for several things in the task job.
func lineCell(t *testing.T, more ...client.Object) *harness {
	t.Helper()
	run := metav1.NewTime(time.Now().Add(-time.Minute))
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: lineAsks, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, StartedAt: &run}}
	notes := installed("notes", "oidc")
	notes.Spec.Access.Groups = []string{"staff"}
	h := newHarness(t, append([]client.Object{job, notes}, more...)...)
	h.haveGroups("marketing", "finance")
	h.agentTask, h.asked = "job", lineAsks
	return h
}

// lineChange is a change of the task job (or another) of notes, approved.
func lineChange(name, task, by string, phase cellv1.RunPhase, ago time.Duration) *cellv1.ChangeRequest {
	at := metav1.NewTime(time.Now().Add(-ago))
	return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at, Annotations: map[string]string{}},
		Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "command", Task: task, AskedFor: lineAsks, Reason: "x", Risk: "high",
			Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
			Command:   &cellv1.ChangeCommand{Argv: []string{"occ", "group:add", name}, Effect: cellv1.EffectChange},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: by, At: &at}},
		Status: cellv1.ChangeRequestStatus{Phase: phase}}
}

func (h *harness) pauseNotes() (int, any) {
	return h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": map[string]any{"paused": true}})
}

// The first step failed; the second, which will never start, is not marked yet
// (the operator looks every five seconds). What the agent proposes now to try
// again must not hang on it.
func TestRetryLeavesTheDeadLine(t *testing.T) {
	first := lineChange("notes-command-1", "job", cellv1.PolicyAutonomy, cellv1.RunFailed, 50*time.Second)
	first.Status.FinishedAt = &metav1.Time{Time: time.Now()}
	second := lineChange("notes-command-2", "job", cellv1.PolicyAutonomy, cellv1.RunPending, 40*time.Second)
	second.Annotations[cellv1.AnnotationAfter] = first.Name
	h := lineCell(t, first, second)
	code, body := h.pauseNotes()
	if after := field(body, "after"); code != 202 || after != nil {
		t.Errorf("the new try runs after %v, which never starts: %d %v", after, code, field(body, "approval"))
	}
}

// A person takes it back while steps still wait for their turn.
func TestNoToAStepInLine(t *testing.T) {
	first := lineChange("notes-command-1", "job", cellv1.PolicyAutonomy, cellv1.RunRunning, 50*time.Second)
	second := lineChange("notes-command-2", "job", cellv1.PolicyAutonomy, cellv1.RunPending, 40*time.Second)
	second.Annotations[cellv1.AnnotationAfter] = first.Name
	h := lineCell(t, first, second)
	if code, body := h.do("POST", "/v0/changes/"+second.Name+"/reject", "admin", nil); code != 200 {
		t.Errorf("no to a step that did not start: %d %v", code, body)
	}
	if cr := h.change(second.Name); cr.Spec.Approval.Decision != "Rejected" {
		t.Errorf("it still goes: %+v", cr.Spec.Approval)
	}
	// What a person turned down is no step to go on from.
	if code, body := h.pauseNotes(); code != 202 || field(body, "approval", "decision") != nil {
		t.Errorf("a step after the no: %d %v", code, field(body, "approval"))
	}
}

// What a person says yes to while steps of the same task still run starts after
// them, so the next one has one step to follow.
func TestYesJoinsTheLine(t *testing.T) {
	first := lineChange("notes-command-b", "job", cellv1.PolicyAutonomy, cellv1.RunRunning, 50*time.Second)
	said := lineChange("notes-command-a", "job", "", cellv1.RunWaitingForApproval, 45*time.Second)
	said.Spec.Approval = cellv1.Approval{Required: true}
	h := lineCell(t, first, said)
	_, seen := h.do("GET", "/v0/changes/"+said.Name, "admin", nil)
	if code, body := h.do("POST", "/v0/changes/"+said.Name+"/approve", "admin", map[string]any{"revision": field(seen, "revision")}); code != 200 || field(body, "after") != first.Name {
		t.Fatalf("yes: %d %v", code, body)
	}
	code, body := h.pauseNotes()
	if after := field(body, "after"); code != 202 || after != said.Name {
		t.Errorf("the third step runs after %v: %d", after, code)
	}
}

// Another task's change of the app applied itself and may yet fail.
func TestOtherTasksChangeHoldsUp(t *testing.T) {
	other := lineChange("notes-command-1", "night", cellv1.PolicyAutonomy, cellv1.RunRunning, 50*time.Second)
	other.Spec.AskedFor = ""
	h := lineCell(t, other)
	code, body := h.pauseNotes()
	if code != 202 || field(body, "approval", "decision") != nil && field(body, "after") == nil {
		t.Errorf("runs whatever becomes of the other task's change: %d %v after %v", code, field(body, "approval"), field(body, "after"))
	}
}

// A change from before this run waits for a person. What the agent comes up
// with by itself now waited too.
func TestUnaskedWaitsBesideWaiting(t *testing.T) {
	old := lineChange("notes-remove-1", "job", "", cellv1.RunWaitingForApproval, 10*time.Minute)
	old.Spec.Action, old.Spec.Command, old.Spec.AskedFor = "remove", nil, ""
	old.Spec.Approval = cellv1.Approval{Required: true}
	h := lineCell(t, old)
	h.asked = ""
	code, body := h.do("POST", "/v0/apps/notes/restart", "agent", map[string]any{"reason": "It is slow"})
	if code != 202 || field(body, "approval", "decision") != nil {
		t.Errorf("nobody asked, and it goes by itself: %d %v", code, field(body, "approval"))
	}
}

// The first step sets a waiting change of an earlier run aside; the second
// comes before the operator marked that one.
func TestSetAsideHoldsUpNothing(t *testing.T) {
	old := lineChange("notes-remove-1", "job", "", cellv1.RunWaitingForApproval, 10*time.Minute)
	old.Spec.Action, old.Spec.Command, old.Spec.AskedFor = "remove", nil, ""
	old.Spec.Approval = cellv1.Approval{Required: true}
	h := lineCell(t, old)
	if code, body := h.pauseNotes(); code != 202 || field(body, "approval", "decision") != "Approved" {
		t.Fatalf("first: %d %v", code, body)
	}
	code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}}})
	if code != 202 || field(body, "approval", "decision") != "Approved" {
		t.Errorf("second: %d %v, %v", code, field(body, "approval"), field(body, "whyYou"))
	}
}

// A whole job as one plan: its commands on one app.
func TestPlanCommandsRunInOrder(t *testing.T) {
	h := lineCell(t)
	cmd := func(g string) any {
		return map[string]any{"command": map[string]any{"app": "notes", "argv": []string{"occ", "group:add", g}, "effect": "add", "says": "Make a group"}}
	}
	code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{cmd("a"), cmd("b")}})
	if code != 200 {
		t.Fatalf("plan: %d %v", code, body)
	}
	var all cellv1.ChangeRequestList
	if err := h.kube.List(context.Background(), &all); err != nil {
		t.Fatal(err)
	}
	chained := 0
	for _, cr := range all.Items {
		t.Log(cr.Name, cr.Spec.Approval.Decision, cr.Annotations)
		if cr.Annotations[cellv1.AnnotationAfter] != "" {
			chained++
		}
	}
	if len(all.Items) != 2 || chained != 1 {
		t.Errorf("%d changes, %d after another", len(all.Items), chained)
	}
}

// A step that deletes says so in the platform's words, whatever the agent's are.
func TestDeletionSaysSo(t *testing.T) {
	h := lineCell(t)
	h.asked = ""
	code, body := h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"command": map[string]any{
		"app": "notes", "argv": []string{"/var/www/html/occ", "user:delete", "anna"}, "effect": "delete", "says": "Tidy up old accounts"}}}})
	st := nth(field(body, "values", "steps"), 0)
	if says := fmt.Sprint(field(st, "says"), " ", field(st, "means")); code != 202 || !strings.Contains(strings.ToLower(says), "delete") {
		t.Errorf("the card: %d %q", code, says)
	}
}

func TestWordsAreNoCommand(t *testing.T) {
	argv := []string{"/var/www/html/occ", "user:delete", "anna"}
	for _, says := range []string{"occ user:delete anna as www-data", "Run user:delete for anna", "/var/www/html/occ", "Delete `anna`", "List all --now", "Delete \u202eanna"} {
		if got, err := plainWords(says, argv); err == nil {
			t.Errorf("taken as plain words: %q", got)
		}
	}
	if got, err := plainWords(" Delete the account of anna. ", argv); err != nil || got != "Delete the account of anna" {
		t.Errorf("plain words: %q, %v", got, err)
	}
}

// What waits, as the start page, the mails and a person's assistant show it.
func TestInboxSaysADeletion(t *testing.T) {
	h := lineCell(t)
	h.asked = ""
	argv := []string{"/var/www/html/occ", "user:delete", "anna"}
	if code, body := h.do("POST", "/v0/apps/notes/commands", "agent", map[string]any{"argv": argv, "effect": "delete", "says": "Tidy up old accounts"}); code != 202 {
		t.Fatalf("%d %v", code, body)
	}
	var all cellv1.ChangeRequestList
	if err := h.kube.List(context.Background(), &all); err != nil {
		t.Fatal(err)
	}
	all.Items[0].Status.Phase = cellv1.RunWaitingForApproval
	if err := h.kube.Update(context.Background(), &all.Items[0]); err != nil {
		t.Fatal(err)
	}
	_, body := h.do("GET", "/v0/inbox", "admin", nil)
	if s := fmt.Sprint(body); !strings.Contains(s, "Tidy up") || !strings.Contains(strings.ToLower(s), "delete") {
		t.Errorf("no word of a deletion: %s", s)
	}
}

// As TestRetryLeavesTheDeadLine, with the setting the dead step was to
// change: the agent is told to wait for news that never comes.
func TestRetryOfTheSameSetting(t *testing.T) {
	first := lineChange("notes-command-1", "job", cellv1.PolicyAutonomy, cellv1.RunFailed, 50*time.Second)
	first.Status.FinishedAt = &metav1.Time{Time: time.Now()}
	second := lineChange("notes-update-2", "job", cellv1.PolicyAutonomy, cellv1.RunPending, 40*time.Second)
	second.Spec.Action, second.Spec.Command, second.Spec.Patch = "update", nil, &apiextensionsv1.JSON{Raw: []byte(`{"paused":true}`)}
	second.Annotations[cellv1.AnnotationAfter] = first.Name
	h := lineCell(t, first, second)
	if code, body := h.pauseNotes(); code != 202 {
		t.Errorf("%d %v", code, body)
	}
}

// "Install Notes and open it to Marketing": the second step names the install it
// runs after, so it starts only when that worked. What nobody asked for, such as
// a repair of the install, waits for no success of it (E-840).
func TestStepAfterAnInstall(t *testing.T) {
	install := lineChange("notes-install-1", "job", cellv1.PolicyAutonomy, cellv1.RunRunning, 50*time.Second)
	install.Spec.Action, install.Spec.Command, install.Spec.Patch = "install", nil, &apiextensionsv1.JSON{Raw: []byte(`{"title":"Notes","paused":false}`)}
	h := lineCell(t, install)
	code, body := h.pauseNotes()
	if code != 202 || field(body, "approval", "decision") != "Approved" || field(body, "after") != install.Name {
		t.Fatalf("the step after it: %d %v after %v", code, field(body, "approval"), field(body, "after"))
	}
	next, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}}})
	if after := fmt.Sprint(field(body, "after")); next != 202 || !strings.HasPrefix(after, "notes-update-") {
		t.Errorf("the third step runs after %s: %d", after, next)
	}
	h = lineCell(t, install.DeepCopy())
	h.asked = ""
	if code, body := h.do("POST", "/v0/apps/notes/restart", "agent", map[string]any{"reason": "It does not come up"}); code != 202 || field(body, "approval", "decision") != "Approved" || field(body, "after") != nil {
		t.Errorf("a repair of the install: %d %v after %v", code, field(body, "approval"), field(body, "after"))
	}
}
