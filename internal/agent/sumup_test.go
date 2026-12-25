package agent

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// look is a call that differs from the one before it.
func look(i int) agenttest.Call {
	return agenttest.Call{Tool: "searchEverything", Input: map[string]any{"q": fmt.Sprintf("question %d", i)}}
}

// A task takes as many steps as it needs (E-890): past the first sixty the
// agent takes stock and goes on to its answer.
func TestLongRun(t *testing.T) {
	turns, stock := 0, 0
	c := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		if turns++; turns > 130 {
			return agenttest.Turn{Text: "Done."}, nil
		}
		for _, n := range conv.Notes {
			if strings.HasPrefix(n, "You have made") {
				stock++
			}
		}
		return agenttest.Turn{Calls: []agenttest.Call{look(turns)}}, nil
	}, askTask("Go through everything."))
	c.once(t)
	if got, calls := c.task(t, "board-ask-1"); got.Status.Result != "Done." || len(calls) != 130 || stock != 2 {
		t.Errorf("%d steps, stock taken %d times, task %+v", len(calls), stock, got.Status)
	}
}

// One that makes the same call with the same answer again and again is told
// so, and stopped when that changes nothing.
func TestCircles(t *testing.T) {
	turns, told := 0, 0
	c := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		turns++
		for _, n := range conv.Notes {
			if strings.HasPrefix(n, "The last 4 turns made the same calls") {
				told = turns
			}
		}
		return agenttest.Turn{Calls: []agenttest.Call{{Tool: "getApp", Input: map[string]any{"name": "board"}}}}, nil
	}, board.DeepCopy(), askTask("Which version runs?"))
	c.once(t)
	got, _ := c.task(t, "board-ask-1")
	if turns != circles || told != circling+1 || got.Status.Phase != cellv1.RunFailed || !strings.HasPrefix(got.Status.Result, "I stopped because I was going in circles") {
		t.Errorf("%d turns, told at %d, task %+v", turns, told, got.Status)
	}
}

// A conversation that outgrows the window is summed up by the agent: it goes
// on from its own note, people's words stay, and a later reply reads on from
// there (E-890).
func TestSumUp(t *testing.T) {
	defer func(w int) { window = w }(window)
	sums, after := 0, 0
	c := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		note := ""
		if len(conv.Notes) > 0 {
			note = conv.Notes[len(conv.Notes)-1]
		}
		switch {
		case note == sumUpAsk:
			sums++
			return agenttest.Turn{Text: "Version 1.0 runs [step 1]. Next: say so."}, nil
		case strings.Contains(note, "Your own note on the work so far") && strings.Contains(note, "Version 1.0 runs [step 1]"):
			after++
			if err := want(conv.Task == "Which version runs?" && conv.Turn == 0 && len(conv.Results) == 0, "after the summary: task %q, turn %d, results %d", conv.Task, conv.Turn, len(conv.Results)); err != nil {
				return agenttest.Turn{}, err
			}
			return agenttest.Turn{Text: "It is 1.0."}, nil
		case note == "Thanks. And who may open it?":
			if err := want(conv.Task == "Which version runs?" && conv.Turn == 1, "a reply starts after %d turns", conv.Turn); err != nil {
				return agenttest.Turn{}, err
			}
			return agenttest.Turn{Text: "Everyone."}, nil
		}
		// The first call's prompt is the base the window is set by.
		window = len(conv.System) + 1500
		return agenttest.Turn{Text: strings.Repeat("Let me look. ", 200), Calls: []agenttest.Call{{Tool: "getApp", Input: map[string]any{"name": "board"}}}}, nil
	}, board.DeepCopy(), askTask("Which version runs?"))
	c.once(t)
	got, _ := c.task(t, "board-ask-1")
	if got.Status.Result != "It is 1.0." || sums != 1 || after != 1 {
		t.Fatalf("%d summaries, %d turns after, task %+v", sums, after, got.Status)
	}
	if tr := c.transcript(t, "board-ask-1"); !slices.Contains(tr, "compaction:") || !slices.Contains(tr, "function_call:getApp") {
		t.Errorf("the transcript keeps all and the summary: %q", tr)
	}
	c.reply(t, "board-ask-1", "alice", "Thanks. And who may open it?")
	c.once(t)
	if got, _ := c.task(t, "board-ask-1"); got.Status.Result != "Everyone." {
		t.Errorf("after the reply: %+v", got.Status)
	}
}

// What people wrote stays word for word, the newest first where not all of
// it fits; the harness's own notes and an older summary go.
func TestSummedUp(t *testing.T) {
	defer func(w int) { window = w }(window)
	window = 400
	msgs := []message{
		{Role: "user", Text: "brief"},
		summary("old"),
		{Role: "user", Name: "alice", Text: strings.Repeat("long ", 30)},
		{Role: "user", Text: fmt.Sprintf(cutNote, "length")},
		{Role: "assistant", Calls: []toolCall{{ID: "1", Name: "a"}}},
		{Role: "tool", CallID: "1", Text: "out"},
		{Role: "user", Name: "alice", Text: "Delete it, please."},
		summary("new"),
	}
	var got []string
	for _, m := range summedUp(msgs) {
		got = append(got, strings.TrimPrefix(m.Text, sumHead))
	}
	if !slices.Equal(got, []string{"brief", "Delete it, please.", "new"}) {
		t.Errorf("kept %q", got)
	}
	if out := messagesOf([]item{{Type: "message", Role: "user", Parts: []part{{MediaType: "text/plain", Text: "brief"}}}, {Type: "function_call", CallID: "1", Name: "a"}, {Type: "function_call_output", CallID: "1", Output: "out"}, itemsOf(summary("new"))[0]}); len(out) != 2 || !out[1].Sum || out[1].Text != sumHead+"new" {
		t.Errorf("read back: %+v", out)
	}
}

// A model the cell runs takes a small part of what a provider's does (E-890).
func TestLocalRoom(t *testing.T) {
	v := modelsStatus{Model: "cell/cell-qwen", Context: 32768}
	if _, _, fits := v.call("default", false); fits != (32768-answerRoom)*3 {
		t.Errorf("fits %d", fits)
	}
	if _, _, fits := (modelsStatus{Model: "a/b"}).call("default", false); fits != window {
		t.Errorf("a provider's fits %d", fits)
	}
}
