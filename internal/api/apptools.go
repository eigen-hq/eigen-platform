package api

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// appToolsClient calls the gateway's listener for the API. A tool may take a
// while; it does not follow redirects.
var appToolsClient = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// appToolPath is callAppTool's path.
const appToolPath = "/v0/apps/{name}/tools/{tool}"

// listAppTools lists what an app's MCP endpoint offers (E-143), each tool in a
// line: findOperation says what one takes (E-1204).
func (s *Server) listAppTools(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	p, err := s.personOf(ctx, c)
	if err != nil {
		return err
	}
	app, err := s.workplace(ctx, r.PathValue("name"), p)
	if err != nil {
		return err
	}
	o, err := s.offerOf(ctx, app, p)
	if err != nil {
		return err
	}
	tools := []toolFound{}
	for i := range o.tools {
		tools = append(tools, o.tools[i].short(app.Name))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": tools})
	return nil
}

// callAppTool calls one tool of an app's MCP endpoint (E-143).
func (s *Server) callAppTool(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var body struct {
		// Raw, so that a large number reaches the tool as it was written.
		Arguments map[string]json.RawMessage `json:"arguments"`
	}
	if err := readJSONUpTo(r, &body, maxCallBody); err != nil {
		return err
	}
	if body.Arguments == nil {
		body.Arguments = map[string]json.RawMessage{}
	}
	if err := oneKeyEach(body.Arguments); err != nil {
		return err
	}
	ctx, tool := r.Context(), r.PathValue("tool")
	p, err := s.personOf(ctx, c)
	if err != nil {
		return err
	}
	app, err := s.workplace(ctx, r.PathValue("name"), p)
	if err != nil {
		return err
	}
	t, err := s.toolOf(ctx, app, p, tool)
	if err != nil {
		return err
	}
	tool = t.name
	if body.Arguments, err = t.fits(app, body.Arguments); err != nil {
		return err
	}
	ask := canAsk(ctx)
	if c.Role == RoleAgent {
		// Its person answers what the app asks on the card of a plan, so one
		// that asks by itself needs no question of the platform's before it.
		if ask = (&askBack{}); !t.mark.Asks {
			err := s.harmless(ctx, app, t, body.Arguments)
			if e := (*Error)(nil); errors.As(err, &e) && e.Code == "propose-step" {
				return s.byRule(w, ctx, c, app, toolCall(tool, body.Arguments), t.mark, e)
			}
			if err != nil {
				return err
			}
		}
		// A read repeats after a restart; a tool that adds runs once (E-184).
		if ran := taskOf(ctx).Ran; ran != "" && !t.reads() {
			return errorf(http.StatusConflict, "%s", ran)
		}
	}
	res, err := s.useTool(ctx, app, p, t, body.Arguments, ask)
	if err != nil {
		return err
	}
	if q := questionOf(res); q != nil && c.Role == RoleAgent {
		return proposeAsked(app, t, body.Arguments, q)
	}
	s.usedTool(ctx, c, app.Name)
	// The tool ran and said it failed: the caller gets its answer, the
	// record says it failed.
	if toolFailed(res) {
		actionFailed(ctx)
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

// oneKeyEach refuses tool arguments with a key twice inside one of their
// values: the app may read the other of the two than the platform's checks
// did (E-614). Twice at the top the decoder already made one.
func oneKeyEach(args map[string]json.RawMessage) error {
	for k, v := range args {
		if dup := cellv1.DuplicateKey(string(v)); dup != "" {
			return errorf(http.StatusBadRequest, "argument %s has the key %s twice: send each key once", k, dup)
		}
	}
	return nil
}

// toolFailed tells a tool's answer that says it failed.
func toolFailed(res json.RawMessage) bool {
	var out struct {
		IsError bool `json:"isError"`
	}
	return json.Unmarshal(res, &out) == nil && out.IsError
}

// maxNear is how many tools with a name like the one asked for are named.
const maxNear = 20

// noTool is the answer to a call of a tool app does not have, with those it
// has: the name was close, mostly.
func noTool(app *cellv1.App, tool string, o *appTools) error {
	names := make([]string, len(o.tools))
	for i := range o.tools {
		names[i] = o.tools[i].name
	}
	// Those about the same thing stand first: saveProject for createProject.
	of := strings.Fields(apart(tool))
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(alikeIn(b, of), alikeIn(a, of)), strings.Compare(a, b))
	})
	text := "Take one it has: " + modeltext.Start(strings.Join(names, ", "), maxNames) + "."
	if far := slices.IndexFunc(names, func(n string) bool { return alikeIn(n, of) == 0 }); far > 0 {
		text = fmt.Sprintf("Take one it has: %s. It has %d more, which listAppTools names.", strings.Join(names[:min(far, maxNear)], ", "), len(names)-min(far, maxNear))
	}
	return &Error{Status: http.StatusNotFound, Code: "no-tool", Msg: fmt.Sprintf("%s has no tool %s", titleOf(app), tool), Detail: "Nothing was done.",
		Next: []Step{{Text: text, Operation: callTool}}}
}

// alikeIn is how many of the words of a tool's name the tool called name has.
func alikeIn(name string, words []string) (n int) {
	has := stems(apart(name))
	for _, w := range words {
		if slices.Contains(has, stem(strings.ToLower(w))) {
			n++
		}
	}
	return n
}

// harmless refuses a tool the app does not mark as read-only or as only
// adding: an agent does not destroy data, a person decides that (E-95), and
// one that reaches outside the cell (E-862).
// Without the marks MCP counts a tool as destructive. The marks are the
// app's own, the app that runs the tool anyway.
func (s *Server) harmless(ctx context.Context, app *cellv1.App, t *appTool, args map[string]json.RawMessage) error {
	tool, mark := t.name, t.mark
	step, _ := json.Marshal(map[string]any{"tool": map[string]any{"app": app.Name, "tool": tool, "arguments": args}})
	if mark.ReadOnly || mark.Destructive != nil && !*mark.Destructive {
		// Reading outside is as looking on the web: no task does it that
		// read what only its person reads (E-236, E-862).
		out := mark.outward(toolCall(tool, args))
		if mark.ReadOnly && out {
			if out = mark.OpenWorld != nil; out {
				var err error
				if out, err = s.readPrivately(ctx, taskOf(ctx).Name); err != nil {
					return err
				}
			}
		}
		if !out {
			return nil
		}
		return &Error{Status: http.StatusForbidden, Code: "propose-step",
			Msg:    fmt.Sprintf("Tool %s of %s reaches outside the cell, so a person says where to", tool, app.Name),
			Detail: "The app says so of it, or the call names an address there. It runs at once when the person named every address it goes to.",
			Next:   []Step{{Text: "Propose it as a step of a plan, with their words in askedFor if they asked for exactly this: " + string(step), Operation: "runPlan"}}}
	}
	return &Error{Status: http.StatusForbidden, Code: "propose-step",
		Msg:    fmt.Sprintf("Tool %s of %s may change or destroy data, so a person approves it", tool, app.Name),
		Detail: "The app marks it neither read-only nor only adding; MCP counts such a tool as destructive.",
		Next:   []Step{{Text: "Propose it as a step of a plan, with the other changes of the job: " + string(step), Operation: "runPlan"}}}
}

// mcpCall sends one MCP request to app's endpoint as p, through the
// gateway's listener for the API: the API sets who the person is (asPerson),
// only the API reaches the listener, and the gateway speaks MCP to the app.
// h holds what MCP 2026-07-28 wants in headers; without it the request is one
// of the version before, which has no session either at the gateway.
func (s *Server) mcpCall(ctx context.Context, app *cellv1.App, p whom, method string, params map[string]any, h http.Header) (json.RawMessage, error) {
	if isOutside(app) {
		return s.callOutside(ctx, app, p, method, params)
	}
	if app.Spec.MCP == nil || app.Status.MCPEndpoint == "" {
		return nil, &Error{Status: http.StatusNotFound, Code: "no-mcp", Msg: fmt.Sprintf("%s offers no MCP tools", calledTo(p.Username, app)),
			Next: []Step{{Text: "Use its own API: find the operation in the description it serves, then call it.", Operation: "findAppApi"},
				{Text: "Or its CLI.", Operation: "readAppHelp"}}}
	}
	base := s.AppTools
	if base == "" {
		base = fmt.Sprintf("http://cell-mcp.%s.svc.cluster.local:%d", cell.SystemNamespace, cell.AppToolsPort)
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/apps/"+app.Name+"/mcp", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if h != nil {
		req.Header = h
	} else {
		req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	how, err := s.asPerson(ctx, req, app, p, app.Spec.MCP.Path)
	if err != nil {
		return nil, err
	}
	if method == "tools/call" && ctx.Value(untold{}) == nil {
		if err := s.readsAs(ctx, app); err != nil {
			return nil, err
		}
	}
	actionDetail(ctx, "for "+p.Username+", with "+how)
	res, err := appToolsClient.Do(req)
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "App %s did not answer as it should", app.Name)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := mcpBody(res, maxToolResult)
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "App %s did not answer as it should", app.Name)
	}
	if res.StatusCode == http.StatusUnauthorized && signedIn(app) {
		return nil, refusedSignIn(app, p.Username, res.StatusCode, how)
	}
	if res.StatusCode == http.StatusNotFound && bytes.HasPrefix(data, []byte("route not found")) {
		// The gateway does not know the app yet: its settings take a minute.
		return nil, &Error{Status: http.StatusServiceUnavailable, Code: notReady, Msg: titleOf(app) + " is not ready for this yet",
			Detail: "It was set up or changed only just now.", Next: []Step{{Text: "Try again in a minute."}}}
	}
	if res.StatusCode == http.StatusForbidden {
		e := errorf(res.StatusCode, "%s turned %s away | It hears a moment later who was let in, and some apps have rights of their own besides. | Try again in a moment. If it stays so, someone who looks after %s gives them their rights there. | raw: HTTP %d: %.200s", titleOf(app), p.Username, titleOf(app), res.StatusCode, data)
		e.Code = codeTurnedAway
		return nil, e
	}
	if res.StatusCode/100 != 2 {
		return nil, errorf(http.StatusBadGateway, "%s did not do this | It answered with an error of its own. | Try again in a minute. | raw: HTTP %d: %.200s", titleOf(app), res.StatusCode, data)
	}
	msg, ok := mcpMessage(res.Header.Get("Content-Type"), data)
	if !ok {
		return nil, errorf(http.StatusBadGateway, "%s sent an answer nobody can read | It does not speak MCP, the language agents use tools in. | See on its page whether an update waits.", titleOf(app))
	}
	if msg.Error != nil {
		return nil, errorf(http.StatusBadGateway, "%s could not do this | The app itself said no: %s | Try again with other values. | raw: code %d", titleOf(app), msg.Error.Message, msg.Error.Code)
	}
	return msg.Result, nil
}

// notReady is the code of an app the gateway does not know yet.
const notReady = "not-ready"

// codeTurnedAway is the code of an app that is there and lets the person in
// for nothing. Nobody keeps that: it may the next moment (E-1459).
const codeTurnedAway = "app-turned-away"

func turnedAway(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == codeTurnedAway
}

// maxToolResult is the most an app's tool answers: a file it hands over
// comes inside the answer.
const maxToolResult = 16 << 20

// mcpBody reads at most limit bytes of an MCP server's answer. A server
// may keep an event stream open after its answer, so reading stops there.
func mcpBody(res *http.Response, limit int64) ([]byte, error) {
	r := &io.LimitedReader{R: res.Body, N: limit}
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		return io.ReadAll(r)
	}
	var data []byte
	event := 0 // where the event being read starts
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, int(limit)+1)
	for sc.Scan() {
		data = append(append(data, sc.Bytes()...), '\n')
		if len(sc.Bytes()) > 0 {
			continue
		}
		if _, ok := mcpMessage("text/event-stream", data[event:]); ok {
			break
		}
		event = len(data)
	}
	return data, sc.Err()
}

// mcpAnswer is an MCP server's answer to a request: a result or an error.
type mcpAnswer struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// mcpMessage reads an MCP server's answer. A streamable HTTP endpoint may
// answer as an event stream, with notifications before the answer: the
// answer is the first event whose data, its data lines joined, carries a
// result or an error.
func mcpMessage(contentType string, data []byte) (mcpAnswer, bool) {
	answer := func(data []byte) (mcpAnswer, bool) {
		var msg mcpAnswer
		return msg, json.Unmarshal(data, &msg) == nil && (msg.Result != nil || msg.Error != nil)
	}
	if !strings.HasPrefix(contentType, "text/event-stream") {
		return answer(data)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, len(data)+1)
	var lines []string
	for {
		more := sc.Scan()
		if more && sc.Text() != "" {
			if rest, ok := strings.CutPrefix(sc.Text(), "data:"); ok {
				lines = append(lines, strings.TrimPrefix(rest, " "))
			}
			continue
		}
		// An event ends with an empty line, the last one with the stream.
		if msg, ok := answer([]byte(strings.Join(lines, "\n"))); ok {
			return msg, true
		}
		if !more {
			return mcpAnswer{}, false
		}
		lines = nil
	}
}
