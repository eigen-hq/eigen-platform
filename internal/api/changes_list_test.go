package api

import (
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// TestLeanLists: the change log and the list of tasks leave out what only
// one change or task shows whole, and nothing of what is still open (E-585).
func TestLeanLists(t *testing.T) {
	manifest := &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.1","digests":{"1.1":"sha256:ab"},"needs":{"database":{"size":"1Gi"}}}`)}
	change := func(name, action string, phase cellv1.RunPhase) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(time.Now())},
			Spec:   cellv1.ChangeRequestSpec{App: "notes", Action: action, Risk: "low", Patch: manifest, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user"}},
			Status: cellv1.ChangeRequestStatus{Phase: phase, Output: "what it printed"}}
	}
	long := strings.Repeat("a\u00e4", 1000) // 3000 bytes
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "asked"}, Spec: cellv1.TaskSpec{Kind: "ask", Input: long + long, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Result: long, Answer: &cellv1.TaskAnswer{Summary: long, Understood: "it",
			Findings: []cellv1.TaskFinding{{Claim: "c", Status: "confirmed"}}, Receipt: &cellv1.TaskReceipt{Change: "done", Outcome: "worked"}}}}
	left := change("left", "update", cellv1.RunRolledBack)
	left.Spec.App = "removed"
	open := task.DeepCopy()
	open.Name, open.Status = "open", cellv1.TaskStatus{Phase: cellv1.RunPending}
	h := newHarness(t, installed("notes", "oidc"), task, open, left, change("done", "install", cellv1.RunSucceeded), change("waits", "install", cellv1.RunWaitingForApproval),
		change("updated", "update", cellv1.RunSucceeded), change("ran", "command", cellv1.RunSucceeded), change("restored", "restore", cellv1.RunSucceeded))
	list := func(path string) map[string]any {
		t.Helper()
		code, body := h.do("GET", path, "admin", nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", path, code, body)
		}
		out := map[string]any{}
		for _, x := range body.([]any) {
			out[field(x, "name").(string)] = x
		}
		return out
	}
	changes := list("/v0/changes")
	if p := field(changes["done"], "patch").(map[string]any); len(p) != 2 || p["version"] != "1.1" || field(p, "digests", "1.1") != "sha256:ab" {
		t.Errorf("an ended install lists %v", p)
	}
	if field(changes["done"], "rollback") != nil || field(changes["ran"], "output") != nil {
		t.Errorf("ended: %v %v", changes["done"], changes["ran"])
	}
	for _, name := range []string{"waits", "updated"} {
		if field(changes[name], "patch", "needs", "database", "size") != "1Gi" {
			t.Errorf("%s lists %v", name, field(changes[name], "patch"))
		}
	}
	if field(changes["left"], "gone") != true || field(changes["updated"], "gone") != nil {
		t.Errorf("gone: %v, %v", changes["left"], changes["updated"])
	}
	if field(changes["waits"], "rollback") == nil || field(changes["restored"], "output") != "what it printed" {
		t.Errorf("waits: %v, restored: %v", changes["waits"], changes["restored"])
	}
	if _, whole := h.do("GET", "/v0/changes/done", "admin", nil); field(whole, "patch", "needs", "database", "size") != "1Gi" || field(whole, "output") != "what it printed" || field(whole, "rollback") == nil {
		t.Errorf("the change itself: %v", whole)
	}

	tasks := list("/v0/tasks")
	if field(tasks["open"], "input") != long+long {
		t.Error("the input of an open task is cut: its agent chooses the model by it")
	}
	short := tasks["asked"]
	for _, at := range [][]string{{"input"}, {"result"}, {"answer", "summary"}} {
		if s := field(short, at...).(string); len(s) > 4010 || at[0] != "input" && len(s) > 310 || !strings.HasSuffix(s, "\u2026") || !strings.HasPrefix(long+long, strings.TrimSuffix(s, "\u2026")) {
			t.Errorf("%v lists %d bytes: %.20q", at, len(s), s)
		}
	}
	if field(short, "answer", "receipt", "outcome") != "worked" || field(short, "answer", "findings") != nil {
		t.Errorf("the answer lists %v", field(short, "answer"))
	}
	if _, whole := h.do("GET", "/v0/tasks/asked", "admin", nil); field(whole, "result") != long || field(whole, "answer", "summary") != long || field(whole, "answer", "understood") != "it" {
		t.Error("the task itself is cut")
	}
}
