package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A new cell started from a lost cell's platform database shows the lost
// cell's conversations read-only (E-537): listed, readable with their
// transcript, and refused to anything that would run them again.
func TestRestoredTasks(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config", UID: "cell-new"}})
	mem := &store.Memory{}
	h.server.Headers, h.server.Transcripts = mem, mem
	old := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "task-old", UID: "uid-old", CreationTimestamp: metav1.Now()},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "why is the wiki slow?", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := mem.KeepTasks(ctx, "cell-old", []store.Header{{UID: "uid-old", Name: "task-old", Task: raw}}, []string{"uid-old"}); err != nil {
		t.Fatal(err)
	}
	if err := mem.Append(ctx, "uid-old", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"assistant","parts":[{"mediaType":"text/plain","text":"said before"}]}`)}); err != nil {
		t.Fatal(err)
	}
	// The new cell's pass keeps its own task and leaves the lost cell's.
	if err := h.server.keepHeaders(ctx, map[string]string{}, new(bool)); err != nil {
		t.Fatal(err)
	}
	code, list := h.do("GET", "/v0/tasks", "admin", nil)
	if code != 200 {
		t.Fatalf("list: %d %v", code, list)
	}
	var seen, live bool
	for _, v := range list.([]any) {
		switch field(v, "name") {
		case "task-old":
			seen = true
			if field(v, "readOnly") != true || field(v, "phase") != "Failed" || !strings.Contains(fmt.Sprint(field(v, "result")), "Ended with the cell") {
				t.Errorf("restored task %v", v)
			}
		case agentWork:
			live = field(v, "readOnly") == nil
		}
	}
	if !seen || !live {
		t.Errorf("restored listed %v, live one writable %v: %v", seen, live, list)
	}
	if code, v := h.do("GET", "/v0/tasks/task-old", "admin", nil); code != 200 || field(v, "readOnly") != true || field(v, "input") != "why is the wiki slow?" {
		t.Errorf("get: %d %v", code, v)
	}
	if code, items := h.do("GET", "/v0/tasks/task-old/items", "admin", nil); code != 200 || !strings.Contains(fmt.Sprint(items), "said before") {
		t.Errorf("transcript: %d %v", code, items)
	}
	if code, body := h.do("POST", "/v0/tasks/task-old/reply", "admin", map[string]any{"text": "go on"}); code != 409 || field(body, "code") != "task-read-only" {
		t.Errorf("reply: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/task-old/claim", "agent", nil); code != 409 {
		t.Errorf("claim: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/tasks/task-gone", "admin", nil); code != 404 {
		t.Errorf("a task nobody kept: %d %v", code, body)
	}
}
