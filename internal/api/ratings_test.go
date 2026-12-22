package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/types"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A person says whether an answer helped (E-771): only what the agent said
// can be rated, each person sees their own rating alone, and an agent
// rates nothing.
func TestRatings(t *testing.T) {
	tk := pendingTask("wiki-ask-1")
	tk.UID = types.UID("u-1")
	tk.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount}
	h := newHarness(t, tk)
	h.agentTask = ""
	mem := &store.Memory{}
	h.server.Transcripts = mem
	var items []json.RawMessage
	for _, it := range []string{
		`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"is the wiki up?"}]}`,
		`{"type":"function_call","callId":"c1","name":"getApp"}`,
		`{"type":"function_call","callId":"c2","name":"answer"}`,
	} {
		items = append(items, json.RawMessage(it))
	}
	if err := mem.Append(context.Background(), "u-1", 0, items); err != nil {
		t.Fatal(err)
	}
	if err := mem.Rate(context.Background(), store.Rating{Task: "u-1", Seq: 2, PersonID: "someone-else", Up: true}); err != nil {
		t.Fatal(err)
	}
	path := "/v0/tasks/wiki-ask-1/ratings/"
	for _, tc := range []struct {
		who, at string
		body    map[string]any
		code    int
	}{
		{"admin", "2", map[string]any{"rating": "up"}, 204},
		{"admin", "2", map[string]any{"rating": "down", "comment": " the wrong app "}, 204},
		{"admin", "2", map[string]any{"rating": "maybe"}, 400},
		{"admin", "2", map[string]any{"rating": "up", "comment": strings.Repeat("x", 1001)}, 400},
		{"admin", "0", map[string]any{"rating": "up"}, 404},
		{"admin", "1", map[string]any{"rating": "up"}, 404},
		{"admin", "9", map[string]any{"rating": "up"}, 404},
		{"admin", "x", map[string]any{"rating": "up"}, 400},
		{"viewer", "2", map[string]any{"rating": "up"}, 403},
		{"agent", "2", map[string]any{"rating": "up"}, 403},
	} {
		if code, body := h.do("PUT", path+tc.at, tc.who, tc.body); code != tc.code {
			t.Errorf("%s rates %s %v: %d %v, want %d", tc.who, tc.at, tc.body, code, body, tc.code)
		}
	}
	mine := func() string {
		_, body := h.do("GET", "/v0/tasks/wiki-ask-1", "admin", nil)
		return fmt.Sprint(field(body, "ratings"))
	}
	if got := mine(); got != "[map[at:2 comment:the wrong app rating:down]]" {
		t.Errorf("own ratings: %s", got)
	}
	if code, body := h.do("DELETE", path+"2", "admin", nil); code != 204 {
		t.Errorf("take it back: %d %v", code, body)
	}
	if got := mine(); got != "<nil>" {
		t.Errorf("after it was taken back: %s", got)
	}
}
