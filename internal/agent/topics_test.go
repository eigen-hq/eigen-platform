package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// Topics name only tools that exist, and point to topics that do.
func TestTopics(t *testing.T) {
	all, err := topics()
	if err != nil {
		t.Fatal(err)
	}
	ops, err := operations()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tp := range all {
		names[tp.Name] = true
		for _, n := range tp.Tools {
			if !slices.ContainsFunc(ops, func(op operation) bool { return op.Name == n }) {
				t.Errorf("topic %s names %s, which is no tool", tp.Name, n)
			}
		}
	}
	for kind, starts := range startsWith {
		for _, n := range starts {
			if !names[n] {
				t.Errorf("a %s task starts with %s, which is no topic", kind, n)
			}
		}
	}
}

// adminsTools are an agent's tools in a conversation with an admin.
func adminsTools(t *testing.T) []tool {
	t.Helper()
	tools, err := (&Agent{}).tools("x", []string{"*"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(tools, func(x tool) bool { return x.Name == reportProblem })
}

// What every call of a task carries stays small (E-760): it was 248,000
// characters before there were topics. When this fails, a new tool or a new
// paragraph belongs into a topic, or can go.
func TestLean(t *testing.T) {
	tools := adminsTools(t)
	_, more, err := topicsFor("ask", tools)
	if err != nil {
		t.Fatal(err)
	}
	tools = append(tools, openTopic(more, true))
	prompt, err := promptFor(task{Kind: "ask", Name: "ask-1"}, "", tools)
	if err != nil {
		t.Fatal(err)
	}
	see, err := shown("ask", tools, nil)
	if err != nil {
		t.Fatal(err)
	}
	size, names := 0, []string{}
	for _, x := range see {
		b, _ := json.Marshal(x.Params)
		size += len(x.Name) + len(x.Description) + len(b)
		names = append(names, x.Name)
	}
	t.Logf("prompt %d characters, %d tools %d characters: %s", len(prompt), len(see), size, strings.Join(names, " "))
	if len(prompt) > 9_000 || size > 50_000 {
		t.Errorf("a simple question carries a prompt of %d characters and %d of tools", len(prompt), size)
	}
}

// An agent opens a topic and has its tools from the next turn on; a tool of
// a topic it did not open runs all the same when it calls it.
func TestOpenTopic(t *testing.T) {
	tk := askTask("Does our mail arrive?")
	c := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		has := func(n string) bool { return slices.Contains(conv.Tools, n) }
		switch conv.Turn {
		case 0:
			if err := want(!has("getMail") && !has("listPlaces") && has("getApp") && strings.Contains(conv.System, "- `mail`: ") && conv.Task == "Does our mail arrive?",
				"task %q, tools %q", conv.Task, conv.Tools); err != nil {
				return agenttest.Turn{}, err
			}
			return agenttest.Turn{Calls: []agenttest.Call{{Tool: openTopicName, Input: map[string]any{"topics": []string{"mail"}}}, {Tool: openTopicName, Input: map[string]any{"topics": []string{"cooking"}}}}}, nil
		case 1:
			if err := want(has("getMail") && !has("listPlaces") && strings.Contains(conv.Results[0], "MX goes last") && strings.HasPrefix(conv.Results[1], `ERROR no topic "cooking"`),
				"tools %q, results %q", conv.Tools, conv.Results); err != nil {
				return agenttest.Turn{}, err
			}
			return agenttest.Turn{Calls: []agenttest.Call{{Tool: "listPlaces", Input: map[string]any{}}, {Tool: "callOperation", Input: map[string]any{"operation": "getModels"}}}}, nil
		}
		if err := want(has("getMail") && has("listPlaces") && has("getModels") && !strings.Contains(conv.Results[0], "no tool"), "tools %q, results %q", conv.Tools, conv.Results); err != nil {
			return agenttest.Turn{}, err
		}
		return agenttest.Turn{Text: "It does."}, nil
	}, tk)
	if err := c.agent.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.task(t, tk.Name); got.Status.Result != "It does." {
		t.Errorf("task %+v", got.Status)
	}
}

// A task that text of an app or a colleague steers opens no topics.
func TestNoTopicsForAlerts(t *testing.T) {
	tools, err := (&Agent{}).tools("x", cellv1.AlertCalls, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	open, more, err := topicsFor(cellv1.TaskAlert, tools)
	if err != nil || len(more) > 0 || len(open) != 1 || open[0].Name != "alert" {
		t.Errorf("open %v, more %v, %v", open, more, err)
	}
}

// Who talks with someone who is no admin knows it from the start, and only
// there (E-892).
func TestColleagueTopic(t *testing.T) {
	theirs, err := (&Agent{}).tools("x", []string{reportProblem, "listMyApps", "getSetup"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tools []tool
		want  bool
	}{{theirs, true}, {adminsTools(t), false}} {
		prompt, err := promptFor(task{Kind: "ask", Name: "ask-1"}, "", c.tools)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(prompt, "They want a human: handOver.") && strings.Contains(prompt, "comes from someone who works here and is no admin"); got != c.want {
			t.Errorf("a colleague's conversation: %v, want %v\n%s", got, c.want, prompt)
		}
		if c.want == strings.Contains(prompt, "comes from an admin") {
			t.Error("the prompt says it comes from an admin")
		}
	}
}

// Everything the platform can do for a person is in a topic (E-894): there
// an agent learns that it exists. A new part of the API goes into the
// `covers` of the topic a person's request for it would open.
func TestTopicsCoverAll(t *testing.T) {
	all, err := topics()
	if err != nil {
		t.Fatal(err)
	}
	ops, err := everything()
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, op := range ops {
		in := op.Tool
		for _, tp := range all {
			for _, part := range tp.Covers {
				if partOf(op.Path, part) {
					in, used[tp.Name+" "+part] = true, true
				}
			}
		}
		if !in && strings.HasPrefix(op.Path, "/v0/") {
			t.Errorf("no topic covers %s (%s): an agent never learns that the platform can do it", op.Name, op.Path)
		}
	}
	for _, tp := range all {
		for _, part := range tp.Covers {
			if !used[tp.Name+" "+part] {
				t.Errorf("topic %s covers %s, where nothing is", tp.Name, part)
			}
		}
		var b strings.Builder
		if err := tp.rest(&b); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d characters", tp.Name, b.Len())
		if b.Len() > 9_000 {
			t.Errorf("topic %s lists %d characters of operations: split it", tp.Name, b.Len())
		}
		if tp.Name == "people" && !strings.Contains(b.String(), "- createUser: Makes an account of the cell for a person, or a machine account for a program") {
			t.Errorf("nobody learns of accounts for programs:\n%s", b.String())
		}
	}
}
