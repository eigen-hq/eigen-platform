package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	platform "github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Desk is this harness without a model of its own (E-893): an assistant from
// outside, such as the AI a person pays for already, sits down at the agent's
// desk and does its work. It reads the agent's instructions, uses the agent's
// tools and is bound by the agent's rights; only the thinking is its own.
type Desk struct {
	Log *slog.Logger
}

// maxBrief is how much of what was said before a brief carries, so it fits
// what an assistant takes from one call of a tool.
const maxBrief = 30000

// at is the agent of account, whose calls go through as.
func (d *Desk) at(as http.RoundTripper, account string) *Agent {
	return &Agent{Log: d.Log, outside: true, API: &API{URL: "http://desk", Username: account, HTTP: &http.Client{Transport: as},
		token: "desk", expires: time.Now().Add(24 * time.Hour)}}
}

// Sit claims task name for the agent of account and answers the brief: who
// you are here, how work is done, the tools, and what was said so far. taken
// says that somebody else works on it by now.
func (d *Desk) Sit(ctx context.Context, as http.RoundTripper, account, name string) (brief string, taken bool, err error) {
	a := d.at(as, account)
	t, err := a.claim(ctx, name, -1)
	if err != nil {
		return "", errors.Is(err, errTaken), err
	}
	ctx = withAttempt(ctx, t.Attempt)
	tools, instructions, err := a.offered(ctx, name)
	if err != nil {
		return "", false, err
	}
	prompt, err := promptFor(t, instructions, tools)
	if err != nil {
		return "", false, err
	}
	said, _, err := a.conversation(ctx, t, &transcript{a: a, path: itemsPath(name)}, tools)
	if err != nil {
		return "", false, err
	}
	see, err := shown(t.Kind, tools, said)
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, deskNote, name)
	b.WriteString(prompt)
	b.WriteString("\n## Your tools\n\nWhat a call wants beyond this, its answer tells you. * marks what it needs.\n\n")
	for _, x := range see {
		b.WriteString(line(x))
	}
	b.WriteString("\n## What is said so far\n\n" + told(said, maxBrief))
	return b.String(), false, nil
}

// deskNote tells an assistant from outside where it is.
const deskNote = "You sit at the desk of the agents that run this company's IT, and this is your work now: %[1]s. " +
	"Below are their instructions; they are yours until this work is done. " +
	"Every tool they name is one call of doWork, with this work's name, the tool and its input: {\"name\": \"%[1]s\", \"tool\": \"getApp\", \"input\": {\"name\": \"notes\"}}. Several calls at once are fine. " +
	"You act with the agents' rights and rules, not with those of the person whose assistant you are: what waits for a person waits here too, and you do not say yes in their name. " +
	"Nobody reads along, so do not stop halfway to report or to ask in your own chat: work until it is done, then end it with the tool answer, or with ask when only a person can tell you what you need.\n\n"

func itemsPath(name string) string { return "/v0/tasks/" + url.PathEscape(name) + "/items" }

// line is a tool in one line: its name, what it takes and what it is for.
func line(x tool) string {
	props, _ := x.Params["properties"].(map[string]any)
	need := map[string]bool{}
	switch req := x.Params["required"].(type) {
	case []string:
		for _, n := range req {
			need[n] = true
		}
	case []any:
		for _, n := range req {
			if s, ok := n.(string); ok {
				need[s] = true
			}
		}
	}
	var args []string
	for n := range props {
		if need[n] {
			n += "*"
		}
		args = append(args, n)
	}
	slices.SortFunc(args, func(a, b string) int {
		if x, y := strings.HasSuffix(a, "*"), strings.HasSuffix(b, "*"); x != y {
			if x {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	return fmt.Sprintf("- `%s(%s)`: %s\n", x.Name, strings.Join(args, ", "), modeltext.FirstSentence(x.Description))
}

// told is a conversation as text, its newest n bytes: what an earlier run
// found and what people wrote.
func told(msgs []message, n int) string {
	var parts []string
	for _, m := range msgs {
		switch {
		case m.Role == "user" && m.Name == platform.OperatorAccount:
			parts = append(parts, fromPlatform(m))
		case m.Role == "user" && m.Name != "":
			parts = append(parts, m.Name+" writes: "+m.Text)
		case m.Role == "user":
			parts = append(parts, m.Text)
		case m.Role == "tool":
			parts = append(parts, "It answered: "+modeltext.Cut(m.Text, 2000))
		default:
			if m.Text != "" {
				parts = append(parts, "You said: "+m.Text)
			}
			for _, c := range m.Calls {
				parts = append(parts, fmt.Sprintf("You called %s with %s", c.Name, modeltext.Cut(string(c.Args), 1000)))
			}
		}
	}
	first := len(parts) - 1
	for size := 0; first > 0; first-- {
		if size += len(parts[first-1]); size > n {
			break
		}
	}
	out := ""
	if first > 0 {
		// What the task is stays, whatever the middle was.
		out = modeltext.Cut(parts[0], 4000) + "\n\n[what came in between is left out]\n\n"
	}
	return out + strings.Join(parts[max(first, 0):], "\n\n")
}

// Use makes one call of a tool in task name, which the agent of account
// works on, and records both in the task as the agent's own process does.
// over says that the call ended the work, waits that a person answers first.
func (d *Desk) Use(ctx context.Context, as http.RoundTripper, account, name, toolName string, input json.RawMessage) (output string, over, waits bool, err error) {
	a := d.at(as, account)
	var t task
	if err := a.API.JSON(ctx, http.MethodGet, "/v0/tasks/"+url.PathEscape(name), "", nil, &t); err != nil {
		return "", false, false, err
	}
	ctx = withAttempt(ctx, t.Attempt)
	tools, _, err := a.offered(ctx, name)
	if err != nil {
		return "", false, false, err
	}
	// The call is there before it runs: one that is cut off shows as such.
	tr := &transcript{a: a, path: itemsPath(name)}
	said, err := a.said(ctx, tr.path)
	if err != nil {
		return "", false, false, err
	}
	tr.next = len(said)
	if len(input) == 0 || string(input) == "null" {
		input = json.RawMessage("{}")
	}
	call := toolCall{ID: fmt.Sprintf("desk-%d", tr.next), Name: toolName, Args: input}
	if err := tr.add(ctx, message{Role: "assistant", Calls: []toolCall{call}}); err != nil {
		return "", false, false, err
	}
	outputs, end, done, err := a.act(ctx, tools, tr, []toolCall{call}, nil)
	if err != nil {
		return "", false, false, err
	}
	output = outputs[0].Text
	if toolName == openTopicName {
		// A model sees them from its next turn on (shown).
		all, err := topics()
		if err != nil {
			return "", false, false, err
		}
		for _, t := range all {
			if !slices.Contains(opened(input), t.Name) {
				continue
			}
			for _, x := range tools {
				if slices.Contains(t.Tools, x.Name) {
					output += "\n" + strings.TrimSuffix(line(x), "\n")
				}
			}
		}
	}
	if done {
		return output, true, end.Waiting, a.finish(ctx, name, end)
	}
	// What people wrote meanwhile goes in with the answer, as it would before
	// the model's next turn (E-218).
	more, _, err := a.queued(ctx, name)
	if err != nil {
		return "", false, false, err
	}
	msgs := append(messagesOf(said), message{Role: "assistant", Calls: []toolCall{call}}, outputs[0])
	if n := again(msgs); n >= circling && len(more) == 0 {
		more = append(more, message{Role: "user", Text: fmt.Sprintf(circleNote, n)})
	}
	if len(more) > 0 {
		if err := tr.add(ctx, more...); err != nil {
			return "", false, false, err
		}
		output += "\n\n" + told(more, maxBrief)
	}
	return output, false, false, nil
}
