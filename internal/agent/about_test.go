package agent

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// An ask about one item starts from the platform's data of that item
// (E-628), read as the agent's own first step; what the agent has no tool
// for stays unread and is said.
func TestAskAboutItem(t *testing.T) {
	node := func(name string) *corev1.Node { return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}} }
	ops := func(tools ...string) *cellv1.Agent {
		return &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"ask"}, Apps: []string{"*"}, Tools: tools}}
	}
	for _, c := range []struct {
		name      string
		agent     *cellv1.Agent
		has, not  []string
		wantCalls int
	}{
		{"read", ops("*"), []string{"is it well?", `"Machine two"`, "[step 1]", `"machine-2"`}, []string{`"machine-1"`}, 1},
		{"no tool", ops("getApp"), []string{"is it well?", "could not be read", "listNodes"}, []string{"[step 1]"}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "ask-1"}, Spec: cellv1.TaskSpec{Kind: "ask", Input: "is it well?",
				Requester: cellv1.Requester{Kind: "Human", Name: "alice", ID: "uid-alice"},
				About:     &cellv1.TaskAbout{Operation: "listNodes", Item: "machine-2", Title: "Machine two"}}}
			var brief string
			cell := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
				brief = conv.Task
				return agenttest.Turn{Text: "It is well."}, nil
			}, c.agent, node("machine-1"), node("machine-2"), task)
			if err := cell.agent.Once(context.Background()); err != nil {
				t.Fatal(err)
			}
			for _, s := range c.has {
				if !strings.Contains(brief, s) {
					t.Errorf("brief lacks %s: %s", s, brief)
				}
			}
			for _, s := range c.not {
				if strings.Contains(brief, s) {
					t.Errorf("brief holds %s: %s", s, brief)
				}
			}
			if _, calls := cell.task(t, "ask-1"); len(calls) != c.wantCalls {
				t.Errorf("calls %q", calls)
			}
		})
	}
}

func TestEntry(t *testing.T) {
	for _, c := range []struct{ name, body, by, want string }{
		{"in a list", `[{"name":"a"},{"name":"b","x":1}]`, "", `{"name":"b","x":1}`},
		{"in an object", `{"finds":[{"id":"b"}]}`, "id", `{"id":"b"}`},
		{"the outer one", `[{"name":"b","disks":[{"name":"b"}]}]`, "", `{"disks":[{"name":"b"}],"name":"b"}`},
		{"none", `[{"name":"a"}]`, "", ""},
		{"several", `[{"name":"b","x":1},{"name":"b","x":2}]`, "", ""},
		{"no JSON", `b`, "", ""},
	} {
		if got := string(entry([]byte(c.body), &cellv1.TaskAbout{Item: "b", By: c.by})); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
