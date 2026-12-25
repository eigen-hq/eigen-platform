package api

import (
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What a colleague made for themselves is nobody else's business: who
// guesses its technical name does not hear what it is called, from no call
// and through no agent (E-189, E-892).
func TestNobodyHearsOfSomeonesOwnApp(t *testing.T) {
	h := noFenceHarness(t, "")
	h.server.Identity.(*fakeIdentity).users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Name: "Nora", Active: true}
	at := metav1.NewTime(h.server.now())
	talk := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "noras", CreationTimestamp: at, Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "What is money?", Requester: cellv1.Requester{Kind: "Human", Name: "none-user", ID: "uid-none-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, StartedAt: &at, For: RoleNone}}
	own := installed("money", "proxy")
	own.Spec.Title, own.Spec.Owner = "My way out of debt", "ben"
	if err := h.kube.Create(t.Context(), talk); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Create(t.Context(), own); err != nil {
		t.Fatal(err)
	}
	at1 := map[string]any{"name": "money"}
	for _, c := range []struct {
		id, method, path string
		body             any
	}{
		{"describeAppData", "GET", "/v0/apps/money/data", nil},
		{"queryAppData", "POST", "/v0/apps/money/data", map[string]any{"sql": "select 1"}},
		{"findAppApi", "GET", "/v0/apps/money/api", nil},
		{"callAppApi", "POST", "/v0/apps/money/api", map[string]any{"method": "GET", "path": "/"}},
		{"callAppApi", "POST", "/v0/apps/money/api", map[string]any{"method": "DELETE", "path": "/all"}},
		{"listAppTools", "GET", "/v0/apps/money/tools", nil},
		{"listMyApps", "GET", "/v0/me/apps?for=money", nil},
		{"createTask", "POST", "/v0/tasks", map[string]any{"kind": "ask", "app": "money", "input": "What is this?"}},
		{"createMyRequest", "POST", "/v0/me/requests", map[string]any{"kind": "access", "app": "money", "for": "me"}},
	} {
		in := map[string]any{"path": at1}
		if c.body != nil {
			in["body"] = c.body
		}
		if !strings.Contains(c.path, "/money") {
			delete(in, "path")
		}
		h.agentTask, h.asked = "noras", ""
		for who, answer := range map[string]func() (int, any){
			"a colleague":    func() (int, any) { return h.do(c.method, c.path, "none", c.body) },
			"their agent":    func() (int, any) { return h.do("POST", "/v0/operations/"+c.id, "agent", in) },
			"their own tool": func() (int, any) { return h.do(c.method, c.path, "agent", c.body) },
		} {
			if code, body := answer(); strings.Contains(fmt.Sprint(body), own.Spec.Title) {
				t.Errorf("%s hears of it from %s: %d %v", who, c.id, code, body)
			}
		}
	}
}
