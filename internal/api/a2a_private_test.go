package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A conversation that read what only its person reads stays between them
// and the agent (E-892), whichever door an admin asks at.
func TestPrivateConversationStaysOverA2A(t *testing.T) {
	asks := func(name, by string, phase cellv1.RunPhase) *cellv1.Task {
		return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, UID: "uid-x"},
			Spec:   cellv1.TaskSpec{Kind: "ask", Agent: "ops", Input: "Sum up my mail", Requester: cellv1.Requester{Kind: "Human", Name: by, ID: "uid-" + by}},
			Status: cellv1.TaskStatus{Phase: phase, Assignee: opsAccount, Private: true, Result: "Your doctor wrote about the results."}}
	}
	h := yesHarness(t, asks("ben-asks", "ben", cellv1.RunSucceeded), asks("ben-waits", "ben", cellv1.RunWaitingForInput), asks("mine", "admin-user", cellv1.RunSucceeded))
	if code, body := h.do("GET", "/v0/tasks/ben-asks", "admin", nil); code != 200 || strings.Contains(fmt.Sprint(body), "doctor") {
		t.Fatalf("the console: %d %v", code, body)
	}
	for method, params := range map[string]map[string]any{
		"GetTask":                          {"id": "ben-asks-1"},
		"ListTasks":                        {"includeArtifacts": true, "contextId": "ben-asks"},
		"CancelTask":                       {"id": "ben-waits-1"},
		"CreateTaskPushNotificationConfig": {"taskId": "ben-waits-1", "url": "https://hooks.example.com/a2a"},
	} {
		got := h.rpc("ops", "admin", method, params)
		if strings.Contains(fmt.Sprint(got), "doctor") {
			t.Errorf("%s tells an admin what ben's private conversation says: %v", method, got)
		}
		if method != "ListTasks" && rpcCode(got) != float64(a2aTaskNotFound) {
			t.Errorf("%s finds ben's private conversation: %v", method, got)
		}
	}
	// A stream that opens stays open: a look at how it begins.
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", h.srv.URL+"/v0/agents/ops/a2a", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"SubscribeToTask","params":{"id":"ben-waits-1"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if first, _ := bufio.NewReader(resp.Body).ReadString('\n'); strings.Contains(first, "doctor") {
		t.Errorf("SubscribeToTask tells an admin what ben's private conversation says: %s", first)
	}
	if got := fmt.Sprint(h.rpc("ops", "admin", "GetTask", map[string]any{"id": "mine-1"})); !strings.Contains(got, "doctor") {
		t.Errorf("their own: %s", got)
	}
}

// Nor does an address an admin gave hear the answer of a conversation that
// became private after they gave it.
func TestPrivateConversationIsPushedToItsPersonAlone(t *testing.T) {
	h := yesHarness(t, &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "ben-asks", UID: "uid-x"},
		Spec:   cellv1.TaskSpec{Kind: "ask", Agent: "ops", Input: "Sum up my mail", Requester: cellv1.Requester{Kind: "Human", Name: "ben", ID: "uid-ben"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}})
	var got []string
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		got = append(got, r.Header.Get("X-A2A-Notification-Token")+string(data))
	}))
	defer hook.Close()
	saved := pushClient
	pushClient = hook.Client()
	defer func() { pushClient = saved }()

	if body := h.rpc("ops", "admin", "CreateTaskPushNotificationConfig", map[string]any{"taskId": "ben-asks-1", "url": "https://hooks.example.com/a2a", "by": "uid-ben"}); field(body, "error") != nil {
		t.Fatalf("an admin follows ben's conversation: %v", body)
	}
	task, err := h.server.task(t.Context(), "ben-asks")
	if err != nil {
		t.Fatal(err)
	}
	var set []map[string]any
	if err := json.Unmarshal([]byte(task.Annotations[pushAnnotation]), &set); err != nil || len(set) != 1 {
		t.Fatalf("configs: %v %v", set, err)
	}
	// Ben follows it too, with an agent of his.
	set[0]["url"] = hook.URL
	his := maps.Clone(set[0])
	his["id"], his["by"], his["token"] = "his", "uid-ben", "ben:"
	task.Annotations[pushAnnotation] = jsonOf(append(set, his))
	if err := h.kube.Update(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	task.Status.Private, task.Status.Phase, task.Status.Result = true, cellv1.RunSucceeded, "Your doctor wrote about the results."
	if err := h.kube.Status().Update(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	h.server.push(t.Context(), task, pushSent{})
	if len(got) != 1 || !strings.HasPrefix(got[0], "ben:") || !strings.Contains(got[0], "doctor") {
		t.Errorf("posted: %v, want the answer to ben's address alone", got)
	}
}
