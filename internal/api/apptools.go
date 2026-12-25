package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// appToolsClient calls the gateway's listener for the API. A tool may take a
// while; it does not follow redirects.
var appToolsClient = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// listAppTools lists the tools of an app's MCP endpoint (E-143), a page
// at a time: the answer's nextCursor is the next call's cursor.
func (s *Server) listAppTools(w http.ResponseWriter, r *http.Request, c *Caller) error {
	params := map[string]any{}
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		params["cursor"] = cursor
	}
	res, err := s.appTool(r, c, "tools/list", params)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

// callAppTool calls one tool of an app's MCP endpoint (E-143).
func (s *Server) callAppTool(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var body struct {
		// Raw, so that a large number reaches the tool as it was written.
		Arguments map[string]json.RawMessage `json:"arguments"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if body.Arguments == nil {
		body.Arguments = map[string]json.RawMessage{}
	}
	if err := oneKeyEach(body.Arguments); err != nil {
		return err
	}
	tool := r.PathValue("tool")
	if c.Role == RoleAgent {
		read, mark, err := s.harmless(r, c, tool, body.Arguments)
		if e := (*Error)(nil); errors.As(err, &e) && e.Code == "propose-step" {
			return s.toolByRule(w, r, c, tool, body.Arguments, mark, e)
		}
		if err != nil {
			return err
		}
		// A read repeats after a restart; a tool that adds runs once (E-184).
		if ran := taskOf(r.Context()).Ran; ran != "" && !read {
			return errorf(http.StatusConflict, "%s", ran)
		}
	}
	res, err := s.appTool(r, c, "tools/call", map[string]any{"name": tool, "arguments": body.Arguments})
	if err != nil {
		return err
	}
	// The tool ran and said it failed: the caller gets its answer, the
	// record says it failed.
	if toolFailed(res) {
		actionFailed(r.Context())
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

// toolByRule records a call of a tool that may change the app as a
// change when a rule of the app covers it (E-608, E-618), else answers
// propose.
func (s *Server) toolByRule(w http.ResponseWriter, r *http.Request, c *Caller, tool string, args map[string]json.RawMessage, mark toolMark, propose *Error) error {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	return s.byRule(w, ctx, c, app, toolCall(tool, args), mark, propose)
}

// harmless refuses a tool the app does not mark as read-only or as only
// adding: an agent does not destroy data, a person decides that (E-95), and
// one that reaches outside the cell (E-862).
// Without the marks MCP counts a tool as destructive. The marks are the
// app's own, the app that runs the tool anyway. read tells a tool that
// only reads; mark is what the app says of it, also when it is refused.
func (s *Server) harmless(r *http.Request, c *Caller, tool string, args map[string]json.RawMessage) (read bool, mark toolMark, err error) {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return false, mark, err
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return false, mark, err
	}
	tools, err := s.toolsOf(ctx, app, p, tool)
	if err != nil {
		return false, mark, err
	}
	mark, ok := tools[tool]
	if !ok {
		return false, mark, errorf(http.StatusNotFound, "%s cannot do this | It offers no tool called %s. | See on its page what agents can do with it.", app.Name, tool)
	}
	step, _ := json.Marshal(map[string]any{"tool": map[string]any{"app": app.Name, "tool": tool, "arguments": args}})
	if mark.ReadOnly || mark.Destructive != nil && !*mark.Destructive {
		// Reading outside is as looking on the web: no task does it that
		// read what only its person reads (E-236, E-862).
		out := mark.outward(toolCall(tool, args))
		if mark.ReadOnly && out {
			if out = mark.OpenWorld != nil; out {
				if out, err = s.readPrivately(ctx, taskOf(ctx).Name); err != nil {
					return false, mark, err
				}
			}
		}
		if !out {
			return mark.ReadOnly, mark, nil
		}
		return false, mark, &Error{Status: http.StatusForbidden, Code: "propose-step",
			Msg:    fmt.Sprintf("Tool %s of %s reaches outside the cell, so a person says where to", tool, app.Name),
			Detail: "The app says so of it, or the call names an address there. It runs at once when the person named every address it goes to.",
			Next:   []Step{{Text: "Propose it as a step of a plan, with their words in askedFor if they asked for exactly this: " + string(step), Operation: "runPlan"}}}
	}
	return false, mark, &Error{Status: http.StatusForbidden, Code: "propose-step",
		Msg:    fmt.Sprintf("Tool %s of %s may change or destroy data, so a person approves it", tool, app.Name),
		Detail: "The app marks it neither read-only nor only adding; MCP counts such a tool as destructive.",
		Next:   []Step{{Text: "Propose it as a step of a plan, with the other changes of the job: " + string(step), Operation: "runPlan"}}}
}

// appTool sends one MCP request to the app as the person the call is for:
// an agent's requester, or the caller (E-143, E-535).
func (s *Server) appTool(r *http.Request, c *Caller, method string, params any) (json.RawMessage, error) {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return nil, err
	}
	return s.mcpCall(ctx, app, p, method, params)
}

// mcpCall sends one MCP request to app's endpoint as p, through the
// gateway's listener for the API: the API sets who the person is (asPerson),
// only the API reaches the listener, and the gateway speaks MCP to the app.
func (s *Server) mcpCall(ctx context.Context, app *cellv1.App, p whom, method string, params any) (json.RawMessage, error) {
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
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	how, err := s.asPerson(ctx, req, app, p, app.Spec.MCP.Path)
	if err != nil {
		return nil, err
	}
	if method == "tools/call" {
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
	data, err := mcpBody(res, 1<<20)
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "App %s did not answer as it should", app.Name)
	}
	if res.StatusCode == http.StatusUnauthorized && signedIn(app) {
		return nil, refusedSignIn(app, p.Username, res.StatusCode, how)
	}
	if res.StatusCode/100 != 2 {
		return nil, errorf(http.StatusBadGateway, "The app %s did not do this | It answered with an error of its own. | Try again in a minute. | raw: HTTP %d: %.200s", app.Name, res.StatusCode, data)
	}
	msg, ok := mcpMessage(res.Header.Get("Content-Type"), data)
	if !ok {
		return nil, errorf(http.StatusBadGateway, "The app %s sent an answer nobody can read | It does not speak MCP, the language agents use tools in. | See on its page whether an update waits.", app.Name)
	}
	if msg.Error != nil {
		return nil, errorf(http.StatusBadGateway, "%s could not do this | The app itself said no: %s | Try again with other values. | raw: code %d", app.Name, msg.Error.Message, msg.Error.Code)
	}
	return msg.Result, nil
}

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
