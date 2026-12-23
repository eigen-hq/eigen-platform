package agent

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A topic is what an agent cannot know about one part of the platform, and
// the tools for it (E-760). Every model call carries prompt.md, the tools no
// topic has and one line per topic; the agent opens a topic when its task
// needs it. So a new tool without a topic is there from the start, and
// TestLean says when that gets too much.
type topic struct {
	Name  string   `json:"-"`
	When  string   `json:"when"`
	Tools []string `json:"tools"`
	// Covers are the parts of the API the topic is about, as the start of
	// their paths, "*" for a name in it: what they hold beyond the tools is
	// listed when the topic opens, straight from the contract, so an agent
	// knows everything the platform can do there (E-894).
	Covers []string `json:"covers"`
	Text   string   `json:"-"`
}

//go:embed topics/*.md
var topicFiles embed.FS

// topics are the files in topics/, by name.
var topics = sync.OnceValues(func() ([]topic, error) {
	files, err := topicFiles.ReadDir("topics")
	if err != nil {
		return nil, err
	}
	var out []topic
	for _, f := range files {
		b, err := topicFiles.ReadFile("topics/" + f.Name())
		if err != nil {
			return nil, err
		}
		head, text, ok := strings.Cut(strings.TrimPrefix(string(b), "---\n"), "\n---\n")
		t := topic{Name: strings.TrimSuffix(path.Base(f.Name()), ".md"), Text: strings.TrimSpace(text)}
		if err := yaml.UnmarshalStrict([]byte(head), &t); err != nil || !ok || t.When == "" || len(t.Tools) == 0 || t.Text == "" {
			return nil, fmt.Errorf("topic %s: it needs when, tools and a text: %w", t.Name, err)
		}
		out = append(out, t)
	}
	return out, nil
})

// startsWith are the topics a kind of task has open from the start.
var startsWith = map[string][]string{
	"diagnose":         {"diagnose"},
	"package":          {"package", "manifest"},
	cellv1.TaskAlert:   {"alert"},
	cellv1.TaskRequest: {"request"},
	cellv1.TaskRound:   {"round", "diagnose"},
}

// reportProblem is the tool only a conversation with someone who is no admin
// has (E-892): its topic is open there from the start, and nowhere else.
const (
	reportProblem  = "reportProblem"
	colleagueTopic = "colleague"
)

func withColleague(tools []tool) bool {
	return slices.ContainsFunc(tools, func(t tool) bool { return t.Name == reportProblem })
}

// startsFor are the topics open from the start.
func startsFor(kind string, tools []tool) []string {
	if withColleague(tools) {
		return append(slices.Clone(startsWith[kind]), colleagueTopic)
	}
	return startsWith[kind]
}

// topicsFor are the topics of a task of kind whose agent has tools: those
// open from the start, and those it may open. A topic without a tool the
// agent has is none of its business.
func topicsFor(kind string, tools []tool) (open, more []topic, err error) {
	all, err := topics()
	if err != nil {
		return nil, nil, err
	}
	starts := startsFor(kind, tools)
	for _, t := range all {
		switch {
		case slices.Contains(starts, t.Name):
			open = append(open, t)
		// What an app or a colleague wrote steers these two: nothing but
		// their one decision is open to them (E-496, E-517).
		case kind == cellv1.TaskAlert, kind == cellv1.TaskRequest, t.Name == cellv1.TaskAlert, t.Name == cellv1.TaskRequest:
		case slices.ContainsFunc(tools, func(x tool) bool { return slices.Contains(t.Tools, x.Name) }):
			more = append(more, t)
		}
	}
	return open, more, nil
}

const openTopicName = "openTopic"

// openTopic hands the model topics and, from its next turn on, their tools.
// With reachesAll it says what else the platform can do there, for
// callOperation. It reaches nothing but this process.
func openTopic(more []topic, reachesAll bool) tool {
	names := make([]string, len(more))
	for i, t := range more {
		names[i] = t.Name
	}
	return tool{Name: openTopicName,
		Description: "Opens topics from the list in your instructions: what is special about them on this platform, and their tools, which you have from your next turn on. Open what the task needs, several at once if you like.",
		Params: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"topics"}, "properties": map[string]any{
			"topics": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string", "enum": names}}}},
		Run: func(_ context.Context, args json.RawMessage) (string, error) {
			asked := opened(args)
			if len(asked) == 0 {
				return "", errors.New("name the topics to open: " + strings.Join(names, ", "))
			}
			var b strings.Builder
			for _, n := range asked {
				i := slices.Index(names, n)
				if i < 0 {
					return "", fmt.Errorf("no topic %q; there are %s", n, strings.Join(names, ", "))
				}
				fmt.Fprintf(&b, "## %s\n\n%s\n\nTools: %s\n\n", n, more[i].Text, strings.Join(more[i].Tools, ", "))
				if reachesAll {
					if err := more[i].rest(&b); err != nil {
						return "", err
					}
				}
			}
			return strings.TrimSpace(b.String()), nil
		}}
}

// rest writes what the platform can do in t beyond the agents' tools.
func (t topic) rest(b *strings.Builder) error {
	all, err := everything()
	if err != nil {
		return err
	}
	head := "What else the platform does here: findOperation with the name says what one takes, callOperation calls it.\n"
	for _, op := range all {
		if op.Tool || !t.covers(op.Path) {
			continue
		}
		fmt.Fprintf(b, "%s- %s: %s\n", head, op.Name, op.Says)
		head = ""
	}
	if head == "" {
		b.WriteByte('\n')
	}
	return nil
}

// covers says whether path, of the API, is in a part of it t is about.
func (t topic) covers(path string) bool {
	return slices.ContainsFunc(t.Covers, func(part string) bool { return partOf(path, part) })
}

// partOf says whether path starts with part, whose "*" is a name. "apps/*"
// is one app itself, not all there is below it.
func partOf(path, part string) bool {
	has, want := strings.Split(strings.TrimPrefix(path, "/v0/"), "/"), strings.Split(part, "/")
	if len(has) < len(want) || want[len(want)-1] == "*" && len(has) > len(want) || part == "apps" && len(has) > 1 {
		return false
	}
	for i, w := range want {
		if w != has[i] && (w != "*" || !strings.HasPrefix(has[i], "{")) {
			return false
		}
	}
	return true
}

// opened are the topics a call of openTopic names.
func opened(args json.RawMessage) []string {
	var in struct {
		Topics []string `json:"topics"`
	}
	_ = json.Unmarshal(args, &in)
	return in.Topics
}

// fewTools is how many tools an agent may have that sees them all at once.
const fewTools = 30

// shown are the tools the model sees at its next call: those no topic has,
// and those of the topics open by now, which msgs tells, so a run taken up
// again after a restart sees the same. They come after the others in the
// order they were opened, so what the provider cached stays. A tool it does
// not see runs all the same when it calls it by name, and is shown from then
// on.
func shown(kind string, tools []tool, msgs []message) ([]tool, error) {
	if len(tools) <= fewTools {
		return tools, nil
	}
	all, err := topics()
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, t := range all {
		for _, n := range t.Tools {
			in[n] = true
		}
	}
	var out []tool
	for _, t := range tools {
		if !in[t.Name] {
			out = append(out, t)
		}
	}
	add := func(name string) {
		i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == name })
		if i >= 0 && !slices.ContainsFunc(out, func(t tool) bool { return t.Name == name }) {
			out = append(out, tools[i])
		}
	}
	open := func(name string) {
		if i := slices.IndexFunc(all, func(t topic) bool { return t.Name == name }); i >= 0 {
			for _, n := range all[i].Tools {
				add(n)
			}
		}
	}
	for _, n := range startsFor(kind, tools) {
		open(n)
	}
	for _, m := range msgs {
		for _, c := range m.Calls {
			if c.Name == openTopicName {
				for _, n := range opened(c.Args) {
					open(n)
				}
			}
			add(c.Name)
			// The API answers a call of a tool of its own through
			// callOperation, or a look for it, with "call it directly".
			var in struct {
				Operation string `json:"operation"`
			}
			_ = json.Unmarshal(c.Args, &in)
			add(in.Operation)
		}
	}
	return out, nil
}

// topicsPrompt is what the prompt says of a task's topics: those open from
// the start in full, the others in a line each.
func topicsPrompt(open, more []topic) string {
	var b strings.Builder
	if len(more) > 0 {
		b.WriteString("\n\n## Topics\n\nMore on each part of the platform, with its tools, is one call of openTopic away:\n\n")
		for _, t := range more {
			fmt.Fprintf(&b, "- `%s`: %s\n", t.Name, t.When)
		}
	}
	for _, t := range open {
		fmt.Fprintf(&b, "\n\n## Your task: %s\n\n%s\n", t.When, t.Text)
	}
	return strings.TrimRight(b.String(), "\n")
}
