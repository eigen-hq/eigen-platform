package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
	platform "github.com/eigen-hq/eigen-platform/internal/cell"
)

// run1 runs code over tools that answer from what.
func run1(t *testing.T, ctx context.Context, code string, what map[string]string) (string, error) {
	t.Helper()
	var tools []tool
	step := 0
	for name, body := range what {
		tools = append(tools, tool{Name: name, raw: func(ctx context.Context, args json.RawMessage) (int, []byte, error) {
			step++
			if body == "" {
				return step, nil, errors.New("HTTP 404: there is no such app")
			}
			key, _ := ctx.Value(callKey{}).(string)
			return step, []byte(strings.NewReplacer("$args", string(args), "$key", key).Replace(body)), nil
		}})
	}
	tools = append(tools, ask)
	return script(ctx, tools, code)
}

// A script works through whole answers, and what goes wrong in it is told the
// way a failed call is (E-1700).
func TestScript(t *testing.T) {
	long, _ := json.Marshal(strings.Repeat("ok\n", maxResult) + "ERROR disk full\n" + strings.Repeat("ok\n", maxResult))
	what := map[string]string{
		"listApps": `[{"name":"wiki","used":3},{"name":"crm","used":4}]`,
		"appLogs":  string(long),
		"echo":     `{"got":$args,"key":"$key"}`,
		"plain":    "no JSON",
		"getApp":   "",
	}
	ctx := withCall(context.Background(), 7)
	for name, c := range map[string]struct{ code, want, fails string }{
		"counts":         {`return call("listApps").reduce((n, a) => n + a.used, 0)`, "[step 1]\n7", ""},
		"all of a log":   {`return call("appLogs", {}).split("\n").filter(l => l.includes("ERROR"))`, "[step 1]\n" + `["ERROR disk full"]`, ""},
		"own keys":       {`return [call("echo", {name: "a", n: 1}), call("echo", {name: "b"})]`, "[steps 1-2]\n" + `[{"got":{"n":1,"name":"a"},"key":"7.1"},{"got":{"name":"b"},"key":"7.2"}]`, ""},
		"prints":         {`console.log("apps", call("listApps").length); console.log({a: 1})`, "[step 1]\napps 2\n{\"a\":1}\n", ""},
		"text":           {`return call("plain").toUpperCase()`, "[step 1]\nNO JSON", ""},
		"await":          {`const a = await call("listApps"); return a[0].name`, "[step 1]\nwiki", ""},
		"catches":        {`try { call("getApp", {name: "x"}) } catch (e) { return "no: " + e.message }`, "[step 1]\nno: HTTP 404: there is no such app", ""},
		"nothing":        {`call("listApps")`, "[step 1]\n[it ran and gave nothing back: return or print what you want to read]", ""},
		"a failed call":  {`return call("getApp", {name: "x"})`, "", "HTTP 404: there is no such app"},
		"not written so": {`return call(`, "", "SyntaxError"},
		"no such tool":   {`return call("lockUser", {})`, "", "findOperation with the name says what it takes"},
		"not in there":   {`return call("ask", {question: "?"})`, "", "ask works only outside a script"},
		"never settles":  {`await new Promise(() => {})`, "", "something that never comes"},
		"throws a thing": {`console.log("so far"); throw Object.create(null)`, "", "so far\nwhat the script returned or threw cannot be read"},
		"unreadable":     {`call("listApps"); return {toJSON() { throw 1 }, toString() { throw 2 }}`, "", "[step 1]\nwhat the script returned or threw cannot be read"},
		"own JSON":       {`JSON = undefined; return call("listApps").length`, "[step 1]\n2", ""},
		"no way out":     {`return typeof require + typeof process + typeof fetch`, "undefinedundefinedundefined", ""},
	} {
		got, err := run1(t, ctx, c.code, what)
		if c.fails != "" {
			if err == nil || !strings.Contains(err.Error(), c.fails) {
				t.Errorf("%s: %q, %v; want it to fail with %q", name, got, err, c.fails)
			}
		} else if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}

// One that runs away is stopped, and the agent lives on.
func TestScriptRunsAway(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := run1(t, ctx, `for (;;) {}`, nil); err == nil || !strings.Contains(err.Error(), "took too long") {
		t.Errorf("an endless loop: %v", err)
	}
	if _, err := run1(t, context.Background(), `const all = []; for (;;) all.push("x".repeat(1000) + all.length)`, nil); err == nil || !strings.Contains(err.Error(), "too much memory") {
		t.Errorf("one that fills the memory: %v", err)
	}
	// After a restart in the middle it is not run again by itself.
	x := (&Agent{}).runScript(nil)
	if _, err := x.Run(context.WithValue(context.Background(), resumedKey{}, true), json.RawMessage(`{"code":"return 1"}`)); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Errorf("one a restart cut off: %v", err)
	}
}

func TestStepsLine(t *testing.T) {
	if got := stepsLine([]int{9, 3, 4, 5}); got != "[steps 3-5, 9]\n" || stepMark.ReplaceAllString(got+"x", "") != "x" {
		t.Errorf("%q", got)
	}
}

// Who waits again and again goes in no circle.
func TestWaitingIsNoCircle(t *testing.T) {
	turn := func(name string) (msgs []message) {
		for range circles {
			msgs = append(msgs, message{Role: "assistant", Calls: []toolCall{{ID: "1", Name: name, Args: json.RawMessage(`{"seconds":300}`)}}}, message{Role: "tool", CallID: "1", Text: "300 seconds have passed."})
		}
		return msgs
	}
	if w, o := again(turn(waitName)), again(turn("getApp")); w != 0 || o != circles {
		t.Errorf("waiting counts %d, another call %d", w, o)
	}
}

// refuseOnce answers the first real finish of a task as if the task had
// changed since its answer was checked.
type refuseOnce struct {
	to   http.RoundTripper
	done bool
}

func (r *refuseOnce) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/finish") && !r.done {
		b, _ := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(b))
		if !bytes.Contains(b, []byte(`"check":true`)) {
			r.done = true
			return &http.Response{StatusCode: http.StatusConflict, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":"the change is gone"}`)), Request: req}, nil
		}
	}
	return r.to.RoundTrip(req)
}

// An answer that passed its check and is refused at the end goes back to the
// model, whole turn and why, and the next one counts.
func TestRefusedAnswerGoesBack(t *testing.T) {
	turns := 0
	c := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		if turns++; turns == 2 && !strings.Contains(conv.Last, "the change is gone") {
			return agenttest.Turn{}, fmt.Errorf("not told: %q", conv.Last)
		}
		return agenttest.Turn{Calls: []agenttest.Call{{Tool: "answer", Input: map[string]any{"summary": fmt.Sprintf("Answer %d.", turns)}}}}, nil
	}, askTask("Does it run?"))
	hc := *c.agent.API.HTTP
	to := hc.Transport
	if to == nil {
		to = http.DefaultTransport
	}
	hc.Transport = &refuseOnce{to: to}
	c.agent.API.HTTP = &hc
	c.once(t)
	if got, _ := c.task(t, "board-ask-1"); turns != 2 || got.Status.Phase != cellv1.RunSucceeded || got.Status.Result != "Answer 2." {
		t.Errorf("%d turns, task %+v", turns, got.Status)
	}
}

// In a task a script's calls are the task's steps, through callOperation too,
// and a wait gives the turn back.
func TestScriptAndWaitInATask(t *testing.T) {
	c := newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		switch conv.Turn {
		case 0:
			if !slices.Contains(conv.Tools, runScriptName) || !slices.Contains(conv.Tools, waitName) {
				return agenttest.Turn{}, fmt.Errorf("tools %v", conv.Tools)
			}
			return agenttest.Turn{Calls: []agenttest.Call{
				{Tool: runScriptName, Input: map[string]any{"code": `return call("getApp", {name: "board"}).name + call("callOperation", {operation: "getApp", path: {name: "board"}}).name`}},
				{Tool: waitName, Input: map[string]any{"seconds": 1}},
			}}, nil
		default:
			if !strings.HasSuffix(conv.Results[0], "[steps 1-2]\nboardboard") || conv.Results[1] != "1 seconds have passed." {
				return agenttest.Turn{}, fmt.Errorf("results %q", conv.Results)
			}
			return agenttest.Turn{Text: "Done."}, nil
		}
	}, board.DeepCopy(), askTask("Which version runs?"))
	c.once(t)
	if got, calls := c.task(t, "board-ask-1"); got.Status.Phase != cellv1.RunSucceeded || len(calls) != 2 {
		t.Errorf("%d calls, task %+v", len(calls), got.Status)
	}
}

// Who asks while the agent waits hears it at once, and the work goes on: the
// wait ends early and starts again only after a word to them (E-1701).
func TestQuestionInBetween(t *testing.T) {
	var c *cell
	c = newCell(t, func(conv agenttest.Conversation) (agenttest.Turn, error) {
		wait := agenttest.Call{Tool: waitName, Input: map[string]any{"seconds": 200}}
		switch conv.Turn {
		case 0:
			if err := c.send("board-ask-1", "How long does it take?"); err != nil {
				return agenttest.Turn{}, err
			}
			return agenttest.Turn{Calls: []agenttest.Call{wait}}, nil
		case 1:
			if !strings.HasPrefix(conv.Results[0], "Somebody wrote to you") || !slices.Contains(conv.Notes, "How long does it take?") {
				return agenttest.Turn{}, fmt.Errorf("results %q, notes %q", conv.Results, conv.Notes)
			}
			return agenttest.Turn{Calls: []agenttest.Call{wait}}, nil
		case 2:
			if !strings.HasPrefix(conv.Results[len(conv.Results)-1], "ERROR somebody wrote to you") {
				return agenttest.Turn{}, fmt.Errorf("results %q", conv.Results)
			}
			return agenttest.Turn{Calls: []agenttest.Call{{Tool: tellName, Input: map[string]any{"text": "About five minutes."}}, {Tool: waitName, Input: map[string]any{"seconds": 1}}}}, nil
		}
		if got := conv.Results[len(conv.Results)-1]; got != "1 seconds have passed." {
			return agenttest.Turn{}, fmt.Errorf("results %q", conv.Results)
		}
		return agenttest.Turn{Text: "The backup is through."}, nil
	}, board.DeepCopy(), askTask("Back it up and tell me when it is through."))
	c.once(t)
	got, _ := c.task(t, "board-ask-1")
	if got.Status.Phase != cellv1.RunSucceeded || got.Status.Result != "The backup is through." || len(got.Status.Runs) != 0 {
		t.Errorf("task %+v", got.Status)
	}
	during := itemsOf(message{Role: "user", Name: "anna", Text: "And now?", During: true})
	if m := messagesOf(during); !owed(m) || owed(append(m, message{Role: "assistant", Calls: []toolCall{{Name: tellName}}})) || owed([]message{{Role: "user", Name: platform.OperatorAccount, During: true}}) {
		t.Error("who waits for a word")
	}
	// The answer at the end was the word: the next run waits as it likes. So does one after a summary, which leaves out what was told.
	asked := message{Role: "user", Name: "anna", Text: "And now?", During: true}
	if owed([]message{asked, {Role: "assistant", Text: "Done, both."}, {Role: "user", Name: "anna", Text: "One more"}, {Role: "user", Text: "It is ten."}}) || owed([]message{asked, {Role: "user", Text: "So far", Sum: true}}) || !owed([]message{asked, {Role: "user", Text: "It is ten."}}) {
		t.Error("who waits for a word after the run they asked in")
	}
	// A refused wait again and again is a circle.
	var stuck []message
	for range circles {
		stuck = append(stuck, message{Role: "assistant", Calls: []toolCall{{ID: "w", Name: waitName}}}, message{Role: "tool", CallID: "w", Text: "ERROR somebody wrote"})
	}
	if n := again(stuck); n != circles {
		t.Errorf("%d refused waits count as %d", circles, n)
	}
}
