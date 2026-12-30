package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"

	"github.com/eigen-hq/eigen-platform/internal/modeltext"

	platform "github.com/eigen-hq/eigen-platform/internal/cell"
)

// Two tools of the harness itself (E-1700). They reach nothing an agent does
// not reach without them: a script makes the agent's own calls, each a step
// of the task under the same rules, and a wait makes none.

const (
	runScriptName = "runScript"
	waitName      = "wait"
	tellName      = "tell"
)

// scriptHeap is how much more memory than before a script may bring the agent
// to use. The agent's other tasks live in the same process.
// ponytail: it counts the whole process, so a big task beside it counts too,
// and one huge allocation between two looks still ends the agent: the task
// then goes on without the script (resumedKey).
const scriptHeap = 192 << 20

// resumedKey marks the calls a restart cut off, as they are made again.
type resumedKey struct{}

// runScript lets the model work through answers with code instead of reading
// them: all of a long one, several joined, counted or added up.
func (a *Agent) runScript(tools []tool) tool {
	return tool{Name: runScriptName,
		Description: "Runs JavaScript you write over your own tools. call(\"listUsers\", {...}) makes a call and returns its whole answer as data, however long; times are in UTC there and sizes in bytes. " +
			"Good for what is too much to read or to work out in your head: a whole log or list of which you saw only a part, the same look at every app, two lists joined, counts, sums and dates. " +
			"You read what the code returns and what it prints with console.log. A call that fails throws what the platform said. " +
			"Each call is a step of the task under the same rules as without a script. There is no internet and no file system in it.",
		Params: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"code"}, "properties": map[string]any{
			"code": map[string]any{"type": "string", "description": "The body of a function: end it with return. For example: return call(\"listApps\", {}).filter(a => a.phase !== \"Ready\").map(a => a.name)"}}},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("arguments: %w", err)
			}
			if strings.TrimSpace(in.Code) == "" {
				return "", errors.New("code is empty")
			}
			if ctx.Value(resumedKey{}) != nil {
				return "", errors.New("interrupted: the agent restarted while this script ran, and the calls it made by then stand. If it held a lot at once, go through less at a time")
			}
			return script(ctx, tools, in.Code)
		}}
}

func script(ctx context.Context, tools []tool, code string) (told string, err error) {
	vm := goja.New()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go guard(ctx, vm)

	var steps []int
	var printed strings.Builder
	// What a script leaves behind can fail as it is read, such as a toString
	// of its own: its fault, and told as one, with what it did by then.
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%s%s", modeltext.Cut(stepsLine(steps)+printed.String(), maxResult), modeltext.Cut(fmt.Sprint("what the script returned or threw cannot be read: ", p), maxResult))
		}
	}()
	// Taken before the script runs, which may put its own in their place.
	parse, _ := goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("parse"))
	stringify, _ := goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("stringify"))
	made := 0
	at, _ := ctx.Value(callKey{}).(string)
	throw := func(err error) { panic(vm.NewGoError(err)) }
	err = errors.Join(
		vm.Set("call", func(name string, args goja.Value) goja.Value {
			made++
			raw := json.RawMessage("{}")
			if args != nil && !goja.IsUndefined(args) && !goja.IsNull(args) {
				b, err := json.Marshal(args.Export())
				if err != nil {
					throw(err)
				}
				raw = b
			}
			i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == name })
			if i < 0 {
				throw(errors.New(noTool(name)))
			}
			if tools[i].raw == nil {
				throw(fmt.Errorf("%s works only outside a script", name))
			}
			// A key of its own for each, so the API runs a change once though
			// the agent restarts (E-184).
			step, body, err := tools[i].raw(context.WithValue(ctx, callKey{}, at+"."+strconv.Itoa(made)), modeltext.OwnArgs(tools[i].Params, raw))
			if step > 0 {
				steps = append(steps, step)
			}
			if err != nil {
				throw(err)
			}
			return data(vm, parse, body)
		}),
		vm.Set("print", func(c goja.FunctionCall) goja.Value {
			for i, v := range c.Arguments {
				if i > 0 {
					printed.WriteByte(' ')
				}
				printed.WriteString(written(stringify, v))
			}
			printed.WriteByte('\n')
			return goja.Undefined()
		}),
	)
	if err != nil {
		return "", err
	}
	if _, err := vm.RunString("var console = {log: print, info: print, warn: print, error: print}"); err != nil {
		return "", err
	}
	out, err := vm.RunString("(async function () {\n" + code + "\n})()")
	if err == nil {
		// Nothing in here waits, so what is not settled by now never will be.
		p, _ := out.Export().(*goja.Promise)
		switch {
		case p == nil || p.State() == goja.PromiseStatePending:
			err = errors.New("the script waits for something that never comes: call answers at once, without a callback")
		case p.State() == goja.PromiseStateRejected:
			err = errors.New(p.Result().String())
		default:
			out = p.Result()
		}
	}
	says := stepsLine(steps) + printed.String()
	if err != nil {
		var stopped *goja.InterruptedError
		if errors.As(err, &stopped) {
			err = fmt.Errorf("%v", stopped.Value())
		}
		return "", fmt.Errorf("%s%s", modeltext.Cut(says, maxResult), modeltext.Cut(err.Error(), maxResult))
	}
	if !goja.IsUndefined(out) {
		says += written(stringify, out)
	} else if printed.Len() == 0 {
		says += "[it ran and gave nothing back: return or print what you want to read]"
	}
	return modeltext.Cut(says, maxResult), nil
}

// guard ends a script that runs out of time or takes the memory the agent's
// other work needs.
func guard(ctx context.Context, vm *goja.Runtime) {
	heap := func() uint64 {
		s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		metrics.Read(s)
		return s[0].Value.Uint64()
	}
	before := heap()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			vm.Interrupt("the script took too long; what it did by then stands. Go through less at a time")
			return
		case <-tick.C:
			if heap() > before+scriptHeap {
				vm.Interrupt("the script needed too much memory and was stopped; what it did by then stands. Keep only the fields you need of each answer, or go through less at a time")
				return
			}
		}
	}
}

// data is an answer as the script gets it: what it holds, or its text.
func data(vm *goja.Runtime, parse goja.Callable, body []byte) goja.Value {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return vm.ToValue(string(body))
	}
	// Parsed in there, so that it is made of the script's own objects.
	out, err := parse(goja.Undefined(), vm.ToValue(string(body)))
	if err != nil {
		return vm.ToValue(string(body))
	}
	return out
}

// written is a value as the model reads it.
func written(stringify goja.Callable, v goja.Value) string {
	if _, ok := v.Export().(string); ok {
		return v.String()
	}
	if s, err := stringify(goja.Undefined(), v); err == nil && !goja.IsUndefined(s) {
		return s.String()
	}
	return v.String()
}

// stepsLine names the steps a script's calls became, for the answer to point
// at: "[steps 3-7, 9]".
func stepsLine(steps []int) string {
	if len(steps) == 0 {
		return ""
	}
	slices.Sort(steps)
	var parts []string
	for i := 0; i < len(steps); {
		j := i
		for j+1 < len(steps) && steps[j+1] == steps[j]+1 {
			j++
		}
		part := strconv.Itoa(steps[i])
		if j > i {
			part += "-" + strconv.Itoa(steps[j])
		}
		parts, i = append(parts, part), j+1
	}
	word := "steps"
	if len(steps) == 1 {
		word = "step"
	}
	return "[" + word + " " + strings.Join(parts, ", ") + "]\n"
}

// longestWait is the most one wait takes, below toolLimit: what takes longer
// is for a promise or the platform's news, which hold no place of another task.
const longestWait = 5 * time.Minute

// owedKey marks the calls of a turn made while a person waits for a word.
type owedKey struct{}

// owed tells whether a person wrote while the run worked and heard nothing
// since: tell is the one way to them that does not end the run (E-1701).
func owed(msgs []message) bool {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if slices.ContainsFunc(m.Calls, func(c toolCall) bool { return c.Name == tellName }) {
			return false
		}
		if m.Sum || m.Name != "" && !m.During {
			return false // what comes before began an earlier run, or is summed up
		}
		if m.During {
			return !m.Platform && m.Name != platform.OperatorAccount && !strings.HasPrefix(m.Name, platform.AgentPrefix)
		}
	}
	return false
}

// tellTool lets the model talk while it works: its answer ends the run, so
// without it a question in between had to wait for the end (E-1701).
func tellTool() tool {
	return tool{Name: tellName,
		Description: "Says something to the person now, and you go on with your work: the answer to what they ask in between, or what they gain from knowing before you are done. They read it at once. Your answer at the end does not repeat it.",
		Params: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"text"}, "properties": map[string]any{
			"text": map[string]any{"type": "string", "description": "What they read, in their language. Light Markdown."}}},
		Run: func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("arguments: %w", err)
			}
			if strings.TrimSpace(in.Text) == "" {
				return "", errors.New("text: what should they read?")
			}
			return "They read it now.", nil
		}}
}

// waitTool lets the model let time pass, as for a backup it started: without
// it, it could only ask again and again.
func (a *Agent) waitTool(task string) tool {
	most := int(longestWait.Seconds())
	return tool{Name: waitName,
		Description: "Lets time pass and gives you the turn back, for what is done in a moment: a backup that runs, an app that starts, a log that should stay quiet. Returns early when somebody writes to you. " +
			"For longer, end your turn: the platform wakes you when a change of yours ends, and createPromise at a time you name.",
		Params: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"seconds"}, "properties": map[string]any{
			"seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": most}}},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Seconds float64 `json:"seconds"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("arguments: %w", err)
			}
			if in.Seconds <= 0 {
				return "", fmt.Errorf("seconds: 1 to %d", most)
			}
			if ctx.Value(owedKey{}) != nil {
				return "", errors.New("somebody wrote to you while you work and waits for a word: answer them with tell, then wait on")
			}
			began := time.Now()
			end := began.Add(min(time.Duration(in.Seconds*float64(time.Second)), longestWait))
			for {
				left := time.Until(end)
				if left <= 0 {
					return fmt.Sprintf("%d seconds have passed.", int(time.Since(began).Seconds())), nil
				}
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(min(left, cmp.Or(a.Poll, 5*time.Second), 5*time.Second)):
				}
				var t struct {
					Phase  string            `json:"phase"`
					Queued []json.RawMessage `json:"queued"`
				}
				// One that cannot be read tells nothing: it goes on waiting.
				if err := a.API.JSON(ctx, http.MethodGet, "/v0/tasks/"+url.PathEscape(task), "", nil, &t); err != nil {
					continue
				}
				if len(t.Queued) > 0 || t.Phase != "Running" {
					return fmt.Sprintf("Somebody wrote to you after %d seconds: their words come next. tell answers them, and you go on.", int(time.Since(began).Seconds())), nil
				}
			}
		}}
}

// noTool says what to do about a name that is no tool of the agent's.
func noTool(name string) string {
	all, _ := everything()
	if slices.ContainsFunc(all, func(o offer) bool { return o.Name == name && !o.Tool }) {
		return "no tool " + name + ", but the platform does it: findOperation with the name says what it takes, callOperation calls it"
	}
	return "no tool " + name + " of yours: findOperation finds what the platform can do by a few words"
}
