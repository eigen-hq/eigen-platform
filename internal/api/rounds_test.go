package api

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// roundTask is a round the platform started, at work.
func roundTask() *cellv1.Task {
	return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "round-1", CreationTimestamp: metav1.NewTime(time.Now().Add(-time.Hour)), Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: cellv1.TaskRound, Requester: cellv1.Requester{Kind: "Operator", Name: "cell-operator"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
}

// How often the agent looks after everything, what it said last, and a look
// right now (E-891).
func TestRounds(t *testing.T) {
	ctx := context.Background()
	system := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	done, at := roundTask(), metav1.NewTime(time.Now().Add(-30*time.Minute))
	letter := cellv1.TaskAnswer{Summary: "**All** is well.", Options: []cellv1.TaskOption{{Title: "Pause the old wiki"}}}
	done.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, FinishedAt: &at, Result: "All is well.", Answer: &letter, Letter: &cellv1.TaskLetter{Run: 1, At: at, Answer: letter}}
	h := newHarness(t, done, installed("wiki", "oidc"), system(cell.Rounds, nil), system(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: `{"configured":true}`}))
	agent := func(edit func(*cellv1.AgentSpec)) {
		t.Helper()
		var a cellv1.Agent
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &a); err != nil {
			t.Fatal(err)
		}
		edit(&a.Spec)
		if err := h.kube.Update(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := h.do("GET", "/v0/rounds", "admin", nil); code != 200 || field(body, "every") != "week" || field(body, "next") != nil || field(body, "why") == "" {
		t.Errorf("with no agent for it: %d %v", code, body)
	}
	agent(func(a *cellv1.AgentSpec) { a.Kinds = append(a.Kinds, cellv1.TaskRound) })
	code, body := h.do("GET", "/v0/rounds", "admin", nil)
	if code != 200 || field(body, "next") == nil || field(body, "why") != nil || field(body, "letter", "summary") != "All is well." || field(body, "letter", "recommends") != 1.0 {
		t.Errorf("the rounds: %d %v", code, body)
	}
	// The letter is for the admins, as the tasks are.
	if code, _ := h.do("GET", "/v0/rounds", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads the letter: %d", code)
	}
	if code, body := h.do("PUT", "/v0/rounds", "admin", map[string]any{"every": "off"}); code != 200 || field(body, "every") != "off" || field(body, "next") != nil {
		t.Errorf("off: %d %v", code, body)
	}

	// Asked for now, it starts from the last letter; asked for twice, it is one.
	code, first := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "round"})
	if code != 201 || field(first, "input") == "" {
		t.Fatalf("a look right now: %d %v", code, first)
	}
	// The fake cluster gives no time of creation.
	var now cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: field(first, "name").(string)}, &now); err != nil {
		t.Fatal(err)
	}
	now.CreationTimestamp = metav1.Now()
	if err := h.kube.Update(ctx, &now); err != nil {
		t.Fatal(err)
	}
	if code, again := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "round"}); code != 201 || field(again, "name") != field(first, "name") {
		t.Errorf("asked for twice: %d %v", code, again)
	}
	if _, body := h.do("GET", "/v0/rounds", "admin", nil); field(body, "running") != field(first, "name") {
		t.Errorf("under way: %v", body)
	}
}

// On its round the agent reads and changes the company's apps, never a
// person's own, installs nothing nobody asked for, and sees what waits for
// the admins (E-891).
func TestRoundReach(t *testing.T) {
	ctx := context.Background()
	mine := installed("mine", "oidc")
	mine.Spec.Owner = "anna"
	h := newHarness(t, roundTask(), installed("wiki", "oidc"), mine,
		&cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits"}, Spec: cellv1.ChangeRequestSpec{App: "wiki", Action: "restart", Requester: cellv1.Requester{Kind: "Human", Name: "anna"}, Reason: "x"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}})
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil {
		t.Fatal(err)
	}
	ops.Spec.Kinds = append(ops.Spec.Kinds, cellv1.TaskRound)
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "round-1"
	if code, body := h.do("GET", "/v0/apps/wiki/events", "agent", nil); code != 200 {
		t.Errorf("reads the wiki: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/apps/mine/events", "agent", nil); code != 403 {
		t.Errorf("reads a person's own app: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/inbox", "agent", nil); code != 200 || field(body, "count") != 1.0 {
		t.Errorf("what waits: %d %v", code, body)
	}
	more := map[string]any{"patch": map[string]any{"source": map[string]any{"image": map[string]any{"resources": map[string]any{"limits": map[string]any{"memory": "2Gi"}}}}}, "reason": "It ran out twice."}
	if code, body := h.do("PATCH", "/v0/apps/wiki", "agent", more); code != 202 || field(body, "approval", "by") != cellv1.PolicyAutonomy {
		t.Errorf("more memory: %d %v", code, body)
	}
	if code, body := h.do("PATCH", "/v0/apps/mine", "agent", more); code != 403 {
		t.Errorf("changes a person's own app: %d %v", code, body)
	}
	install := map[string]any{"catalog": "notes", "groups": []string{"staff"}, "reason": "They could use it."}
	if code, body := h.do("POST", "/v0/apps", "agent", install); code != 403 || field(body, "code") != "not-asked" {
		t.Errorf("an app nobody asked for: %d %v", code, body)
	}
}

// The admin who answers in a task the platform opened is its person from
// then on: what they ask for there needs no second yes (E-891).
func TestAnswerToPlatform(t *testing.T) {
	ctx := context.Background()
	round, at := roundTask(), metav1.Now()
	round.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, StartedAt: &at, FinishedAt: &at, Assignee: opsAccount, Answer: &cellv1.TaskAnswer{Summary: "All is well."}}
	wiki := installed("wiki", "oidc")
	wiki.Spec.Title, wiki.Spec.Access.Groups = "Wiki", []string{"staff"}
	h := newHarness(t, round, wiki)
	h.haveGroups("staff", "marketing")
	h.server.Identity.(*fakeIdentity).users["boss"] = keycloak.User{UID: "uid-boss", Username: "boss", Active: true, Groups: []string{GroupAdmins}}
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil {
		t.Fatal(err)
	}
	ops.Spec.Kinds = append(ops.Spec.Kinds, cellv1.TaskRound)
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	const asks = "Open the wiki to marketing"
	if code, body := h.do("POST", "/v0/tasks/round-1/reply", "admin", map[string]any{"text": asks}); code != 200 {
		t.Fatalf("the reply: %d %v", code, body)
	}
	var task cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "round-1"}, &task); err != nil {
		t.Fatal(err)
	}
	if by := task.Person(); by.Name != "admin-user" || task.Spec.Requester.Kind != "Operator" || len(task.Status.Said) != 1 {
		t.Fatalf("whose it is: %+v, said %q", by, task.Status.Said)
	}
	task.Status.Phase = cellv1.RunRunning
	if err := h.kube.Status().Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	h.agentTask, h.asked = "round-1", asks
	if code, body := h.do("PATCH", "/v0/apps/wiki", "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}}, "reason": "Asked for."}); code != 202 || field(body, "approval", "by") != cellv1.PolicyAutonomy {
		t.Errorf("what they asked for: %d %v", code, body)
	}

	// Another admin's word takes the place of the first one's.
	keepSaid(ctx, &task, &Caller{ID: "uid-boss", Username: "boss", Role: RoleAdmin}, "Leave it closed.", time.Now())
	if by := task.Person(); by.Name != "boss" || len(task.Status.Said) != 1 || task.Status.Said[0] != "Leave it closed." {
		t.Errorf("after another admin: %+v, said %q", by, task.Status.Said)
	}
}

// What a round recommends for two apps is no choice between them: a yes to
// one leaves the other waiting (E-891).
func TestRoundOptionsStandAlone(t *testing.T) {
	ctx := context.Background()
	change := func(name, app string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: app, Action: "restart", Task: "round-1", Risk: "low", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Reason: "x"},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	}
	// Also once the agent answered what somebody wrote back (E-1039).
	round := roundTask()
	round.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Answer: &cellv1.TaskAnswer{Summary: "Gladly."}, Runs: []cellv1.TaskRun{{Number: 1}},
		Letter: &cellv1.TaskLetter{Run: 1, Answer: cellv1.TaskAnswer{Summary: "x", Options: []cellv1.TaskOption{{Title: "a", Change: "one"}, {Title: "b", Change: "same-app"}, {Title: "c", Change: "other-app"}}}}}
	h := newHarness(t, round, installed("wiki", "oidc"), installed("crm", "oidc"), change("one", "wiki"), change("same-app", "wiki"), change("other-app", "crm"))
	if code, body := h.approve("one", "admin"); code != 200 {
		t.Fatalf("the yes: %d %v", code, body)
	}
	for name, want := range map[string]string{"same-app": "Rejected", "other-app": ""} {
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil || cr.Spec.Approval.Decision != want {
			t.Errorf("%s: %q, want %q (%v)", name, cr.Spec.Approval.Decision, want, err)
		}
	}
}

// A round somebody asked for is the platform's own like Monday's (E-943):
// it reads nothing with their hands, so it writes its notes, and its letter
// holds nothing private.
func TestLookNow(t *testing.T) {
	ctx := context.Background()
	at := metav1.Now()
	secret := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "talk", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec: cellv1.TaskSpec{Kind: "ask", Input: "What does my doctor write?", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, StartedAt: &at, FinishedAt: &at, Assignee: opsAccount, For: RoleAdmin, Private: true, Result: "The appointment is on Friday.",
			Answer: &cellv1.TaskAnswer{Summary: "The appointment is on Friday."}}}
	h := newHarness(t, secret, installed("wiki", "oidc"))
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil {
		t.Fatal(err)
	}
	ops.Spec.Kinds = append(ops.Spec.Kinds, cellv1.TaskRound)
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "round"})
	if code != 201 || field(body, "requester", "kind") != "Operator" || field(body, "askedBy") != "admin-user" || field(body, "effort") != "medium" {
		t.Fatalf("look now: %d %v", code, body)
	}
	round := func() (r cellv1.Task) {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := round()
	r.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, StartedAt: &at, Assignee: opsAccount}
	if err := h.kube.Status().Update(ctx, &r); err != nil {
		t.Fatal(err)
	}
	h.agentTask, h.server.Notes = r.Name, &store.Memory{}
	call := func(op string, path map[string]any) string {
		t.Helper()
		code, got := h.do("POST", "/v0/operations/"+op, "agent", map[string]any{"path": path})
		return fmt.Sprint(code, got)
	}
	if got := call("listTasks", map[string]any{}); !strings.Contains(got, "withheld:true") {
		t.Errorf("the conversations: %s", got)
	}
	for _, got := range []string{call("listTasks", map[string]any{}), call("getTask", map[string]any{"name": "talk"}), call("listTaskItems", map[string]any{"name": "talk"})} {
		if strings.Contains(got, "doctor") || strings.Contains(got, "Friday") {
			t.Errorf("reads a private conversation: %s", got)
		}
	}
	if code, got := h.do("POST", "/v0/notes", "agent", map[string]any{"text": "The wiki needs more memory after each import."}); code != 201 {
		t.Errorf("its note: %d %v", code, got)
	}
	if now := round(); now.IsPrivate() {
		t.Error("the round is private")
	}

	// Somebody who writes into it while it works goes on with their own hands:
	// what it reads then makes no letter for the other admins (E-1039).
	r = round()
	r.Status.SaidBy, r.Status.Private = &cellv1.Requester{Kind: "Human", Name: "boss", ID: "uid-boss"}, true
	if err := h.kube.Status().Update(ctx, &r); err != nil {
		t.Fatal(err)
	}
	if code, got := h.do("POST", "/v0/tasks/"+r.Name+"/finish", "agent", map[string]any{"answer": map[string]any{"summary": "Your doctor wrote."}}); code != 200 {
		t.Fatalf("the answer: %d %v", code, got)
	}
	if _, got := h.do("GET", "/v0/rounds", "admin", nil); field(got, "letter") != nil {
		t.Errorf("another admin reads the letter: %v", got)
	}
	if r = round(); strings.Contains(cell.RoundInput(&r), "doctor") {
		t.Errorf("the next round starts from %q", cell.RoundInput(&r))
	}
}

// A letter stays as it was written when somebody answers it (E-1039): each
// thing it recommends can still be taken up, and every admin reads it, also
// where what followed is between one of them and the agent.
func TestLetterStays(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, roundTask(), installed("wiki", "oidc"), installed("crm", "oidc"), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: `{"configured":true}`}},
		&cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "crm-1"}, Spec: cellv1.ChangeRequestSpec{App: "crm", Action: "restart", Task: "round-1", Risk: "low", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Reason: "x"},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}})
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil {
		t.Fatal(err)
	}
	ops.Spec.Kinds = append(ops.Spec.Kinds, cellv1.TaskRound)
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "round-1"
	finish := func(answer map[string]any) {
		t.Helper()
		if code, body := h.do("POST", "/v0/tasks/round-1/finish", "agent", map[string]any{"answer": answer}); code != 200 {
			t.Fatalf("the answer: %d %v", code, body)
		}
	}
	say := func(text string) {
		t.Helper()
		if code, body := h.do("POST", "/v0/tasks/round-1/reply", "admin", map[string]any{"text": text}); code != 200 {
			t.Fatalf("%q: %d %v", text, code, body)
		}
	}
	// stands checks the letter in its task and in the rounds.
	stands := func(when string, taken []any, recommends float64) {
		t.Helper()
		_, task := h.do("GET", "/v0/tasks/round-1", "admin", nil)
		if l := field(task, "letter"); field(l, "answer", "summary") != "All runs." || len(field(l, "answer", "options").([]any)) != 3 || !reflect.DeepEqual(field(l, "taken"), taken) {
			t.Errorf("%s: the letter is %v", when, l)
		}
		if _, r := h.do("GET", "/v0/rounds", "admin", nil); field(r, "letter", "summary") != "All runs." || field(r, "letter", "recommends") != recommends || field(r, "running") != nil {
			t.Errorf("%s: the rounds say %v", when, r)
		}
	}

	finish(map[string]any{"summary": "All runs.", "options": []map[string]any{{"title": "Close the wiki to guests", "recommended": true}, {"title": "Lock Ben's account"}, {"title": "Restart the CRM", "change": "crm-1"}}})
	if _, body := h.do("GET", "/v0/tasks/round-1", "admin", nil); field(body, "letter") != nil || field(body, "answer", "summary") != "All runs." {
		t.Errorf("before anybody answers, the answer is the letter: %v", body)
	}
	say("Go with option 1: Close the wiki to guests")
	stands("while the agent is on the first", []any{1.0}, 2)
	if code, body := h.do("POST", "/v0/tasks/round-1/claim", "agent", nil); code != 200 {
		t.Fatalf("the agent takes it: %d %v", code, body)
	}
	finish(map[string]any{"summary": "Guests are out.", "options": []map[string]any{{"title": "Tell them why"}, {"title": "Write to Ben"}}})
	say("Go with option 2: Write to Ben")
	stands("after a yes to something newer", []any{1.0}, 2)
	if code, body := h.approve("crm-1", "admin"); code != 200 {
		t.Fatalf("the yes to the change: %d %v", code, body)
	}
	say("Go with option 2: Lock Ben's account")
	stands("after a yes to all of it", []any{1.0, 2.0}, 0)

	// What followed becomes private: the letter is still for every admin.
	now := h.taskNow("round-1")
	now.Status.SaidBy, now.Status.Private = &cellv1.Requester{Kind: "Human", Name: "boss", ID: "uid-boss"}, true
	if err := h.kube.Status().Update(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("GET", "/v0/tasks/round-1", "admin", nil); field(body, "withheld") != true || field(body, "answer") != nil {
		t.Errorf("what followed: %v", body)
	}
	stands("in private", []any{1.0, 2.0}, 0)
	// A look right now is a new round, not this conversation.
	if code, body := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "round"}); code != 201 || field(body, "name") == "round-1" || !strings.Contains(fmt.Sprint(field(body, "input")), "Lock Ben's account (somebody said yes to this)") {
		t.Errorf("a look right now: %d %v", code, body)
	}
}
