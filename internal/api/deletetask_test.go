package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// talkHarness is colleagueHarness with a database: Mia's conversation "talk"
// runs, has words in it, a promise and work it asked another agent for, and
// "past" is one of hers that left the cluster long ago.
func talkHarness(t *testing.T) (*harness, *store.Memory) {
	t.Helper()
	h, ctx := colleagueHarness(t), t.Context()
	mem := h.server.Transcripts.(*store.Memory)
	h.server.Promises, h.server.History, h.server.Headers, h.server.Actions = mem, mem, mem, &store.Memory{}
	child := askOf("child", "none-user", "Read the log of Notes.", cellv1.RunRunning)
	child.Spec.Parent = "talk"
	if err := h.kube.Create(ctx, child); err != nil {
		t.Fatal(err)
	}
	mia := func(x *cellv1.Task) {
		x.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "none-user", ID: "uid-none-user"}
	}
	var past []store.Past
	for _, x := range []*cellv1.Task{oldTask("past", "ask", "", 90, mia), oldTask("past-child", "ask", "", 90, mia, func(x *cellv1.Task) { x.Spec.Parent = "past" })} {
		raw, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		past = append(past, store.Past{Kind: store.PastTask, UID: string(x.UID), Name: x.Name, Person: "uid-none-user", Created: x.CreationTimestamp.Time, Ended: x.Status.FinishedAt.Time, Object: raw})
	}
	if err := mem.KeepPast(ctx, past, historyNow); err != nil {
		t.Fatal(err)
	}
	for _, uid := range []string{"uid-talk", "uid-child", "uid-admins", "uid-past", "uid-past-child"} {
		if err := mem.Append(ctx, uid, 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"I am in hospital on Monday"}]}`)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"talk", "admins"} {
		if _, err := mem.AddPromise(ctx, store.Promise{Task: name, Agent: opsAccount, What: "look again", Due: h.server.now()}); err != nil {
			t.Fatal(err)
		}
	}
	return h, mem
}

// messagesKept is how many messages are kept of the task uid.
func messagesKept(t *testing.T, mem *store.Memory, uid string) int {
	t.Helper()
	items, err := mem.Items(t.Context(), uid)
	if err != nil {
		t.Fatal(err)
	}
	return len(items)
}

// Whoever a conversation is with deletes it, whatever their role, and nothing
// of it is left (GDPR Art. 17): no word, no work it asked for, no promise. An
// admin deletes what they can read; the audit log says so and quotes nothing.
func TestDeleteConversation(t *testing.T) {
	h, mem := talkHarness(t)
	names := func(who string) (out []string) {
		_, all := h.do("GET", "/v0/tasks", who, nil)
		for _, v := range all.([]any) {
			out = append(out, field(v, "name").(string))
		}
		return out
	}
	for _, c := range []struct {
		task, who string
		code      int
		says      string
	}{
		{"admins", "none", 403, "not yours"},
		{"admins", "viewer", 403, "not yours"},
		{"talk", "agent", 403, ""},
		{"never", "none", 404, "not there any more"},
		{"talk", "none", 204, ""}, // it runs
		{"talk", "none", 404, "not there any more"},
		{"past", "none", 204, ""}, // it left the cluster
		{"past", "none", 404, "not there any more"},
	} {
		if code, body := h.do("DELETE", "/v0/tasks/"+c.task, c.who, nil); code != c.code || !strings.Contains(fmt.Sprint(body), c.says) {
			t.Errorf("%s deletes %s: %d %v, want %d %q", c.who, c.task, code, body, c.code, c.says)
		}
	}
	for uid, want := range map[string]int{"uid-talk": 0, "uid-child": 0, "uid-past": 0, "uid-past-child": 0, "uid-admins": 1} {
		if n := messagesKept(t, mem, uid); n != want {
			t.Errorf("%s: %d messages kept, want %d", uid, n, want)
		}
	}
	for _, name := range []string{"talk", "child"} {
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cellv1.Task{}); client.IgnoreNotFound(err) != nil || err == nil {
			t.Errorf("the task %s is still there: %v", name, err)
		}
	}
	if left := names("none"); len(left) != 0 {
		t.Errorf("their conversations: %v", left)
	}
	if ps, err := mem.Promises(t.Context(), store.PromiseFilter{}); err != nil || len(ps) != 1 || ps[0].Task != "admins" {
		t.Errorf("promises: %v %v, want only the other conversation's", ps, err)
	}

	// Somebody else's an admin deletes as far as they can read it.
	private := askOf("private", "none-user", "What does HR know about my illness?", cellv1.RunSucceeded)
	private.Status.Private = true
	if err := h.kube.Create(t.Context(), private); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("DELETE", "/v0/tasks/private", "admin", nil); code != 403 || !strings.Contains(fmt.Sprint(body), "stays between none-user and the agent") {
		t.Errorf("an admin deletes what they cannot read: %d %v", code, body)
	}
	private.Annotations[shownAnnotation] = "admins"
	if err := h.kube.Update(t.Context(), private); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("DELETE", "/v0/tasks/private", "admin", nil); code != 204 {
		t.Errorf("an admin deletes what was passed on to them: %d %v", code, body)
	}
	_, log := h.do("GET", "/v0/actions", "admin", nil)
	var rows []string
	for _, a := range field(log, "actions").([]any) {
		if field(a, "action") == "deleteTask" && field(a, "outcome") == "succeeded" {
			rows = append(rows, fmt.Sprint(field(a, "actor"), " ", field(a, "targets"), " ", field(a, "detail")))
		}
	}
	if want := []string{"admin-user [task/private] the conversation of none-user", "none-user [task/past task/past-child] <nil>", "none-user [task/talk task/child] <nil>"}; !slices.Equal(rows, want) {
		t.Errorf("the audit log: %q, want %q", rows, want)
	}
	for _, words := range []string{"illness", "since this morning"} {
		if strings.Contains(fmt.Sprint(log), words) {
			t.Errorf("the audit log quotes a deleted conversation: %v", log)
		}
	}
}

// What still rests on a conversation keeps it until it is done, and says what
// that is, before anyone is asked for a yes.
func TestConversationStillNeeded(t *testing.T) {
	h, mem := talkHarness(t)
	ctx := t.Context()
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "restart-1"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restart", Risk: "low", Reason: "stuck", Task: "child", AskedFor: "Restart Notes, please.",
		Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Required: true}}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	if err := h.kube.Create(ctx, cr); err != nil {
		t.Fatal(err)
	}
	refused := func(says string) {
		t.Helper()
		if code, body := h.do("DELETE", "/v0/tasks/talk", "none", nil); code != 409 || !strings.Contains(fmt.Sprint(body), says) {
			t.Errorf("delete: %d %v, want %q", code, body, says)
		}
		if messagesKept(t, mem, "uid-talk") != 1 || h.taskNow("talk").Status.Phase != cellv1.RunRunning {
			t.Error("a refused deletion touched the conversation")
		}
	}
	refused("waits for approval")
	cr.Status.Phase = cellv1.RunRunning
	if err := h.kube.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	refused("not done yet")
	cr.Status.Phase = cellv1.RunSucceeded
	if err := h.kube.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	ask := &cellv1.Request{ObjectMeta: metav1.ObjectMeta{Name: "request-1"}, Status: cellv1.RequestStatus{State: cellv1.RequestLooking, Task: "talk"}}
	if err := h.kube.Create(ctx, ask); err != nil {
		t.Fatal(err)
	}
	refused("still works with this conversation")
	if err := h.kube.Delete(ctx, ask); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("DELETE", "/v0/tasks/talk", "none", nil); code != 204 {
		t.Fatalf("delete: %d %v", code, body)
	}
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "restart-1"}, cr); err != nil || cr.Spec.AskedFor != "Restart Notes, please." {
		t.Errorf("the change lost what it rests on: %q %v", cr.Spec.AskedFor, err)
	}
}

// The AI deletes one when its person says so (E-710): their yes comes after
// they heard which one it is, and is not asked for in vain. Never the one the
// two are in.
func TestAgentsDeleteConversations(t *testing.T) {
	h := noFenceHarness(t, "")
	call := func(who, task string, confirmed bool) (int, string) {
		code, body := h.do("POST", "/v0/operations/deleteTask", who, map[string]any{"path": map[string]any{"name": task}, "confirmed": confirmed})
		return code, fmt.Sprint(body)
	}
	if code, body := call("agent", "talk", false); code != 403 || !strings.Contains(body, "This is the conversation we are in") {
		t.Errorf("the agent deletes the conversation it is in: %d %s", code, body)
	}
	if code, body := call("agent", "other", false); code != 202 || !strings.Contains(body, "Delete the conversation “Is Notes well?”") {
		t.Errorf("the agent deletes another one: %d %s, want it to wait for approval", code, body)
	}
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "other"}, &cellv1.Task{}); err != nil {
		t.Fatalf("it is gone without a yes: %v", err)
	}
	if code, body := call("assistant", "other", false); code != 409 || !strings.Contains(body, "Delete the conversation “Is Notes well?”") || !strings.Contains(body, "nothing restores them") {
		t.Errorf("their assistant, without a yes: %d %s", code, body)
	}
	if code, body := call("assistant", "never", false); code != 404 {
		t.Errorf("a yes is asked for one that is not there: %d %s", code, body)
	}
	if code, body := call("assistant", "other", true); code != 200 && code != 204 {
		t.Errorf("their assistant, once approved: %d %s", code, body)
	}
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "other"}, &cellv1.Task{}); client.IgnoreNotFound(err) != nil || err == nil {
		t.Errorf("it is still there: %v", err)
	}
}
