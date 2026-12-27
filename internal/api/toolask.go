package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// An app that asks before it does something (E-1205). Only the app can say
// what a call does in words a person can judge: "Send invoice 2026-041 to
// Weber Architects", where the platform sees sendDocument with id 1. MCP has
// a way to ask since 2026-07-28: the app answers a call with a question
// (elicitation/create) and does nothing, and the caller sends the call again
// with the answer. So the platform puts the app's question on the card, and
// the person's yes answers it: one yes, to what the app really does.
//
// MCP has no way yet to know beforehand which tools ask, nor to hear the
// question without the risk that the tool runs. Two keys in _meta, the place
// MCP has for what it does not say itself, fill that gap; docs/app-manifest.md
// documents them for every app.
const (
	// metaAsks marks a tool that asks its person by itself before anything
	// leaves the app or is gone.
	metaAsks = "cell.internal/asks"
	// metaAskOnly in a call of such a tool wants to hear only what it would
	// ask: the app does nothing.
	metaAskOnly = "cell.internal/ask-only"

	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaClient       = "io.modelcontextprotocol/clientInfo"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"

	// maxQuestion is how long a question may be: a person reads all of it.
	maxQuestion = 2000
)

// askBack is a call whose app may ask back: there is somebody to put a
// question to.
type askBack struct {
	// only wants the question and nothing done.
	only bool
	// responses and state answer the question of the call before.
	responses any
	state     string
}

// modernParams are params as MCP 2026-07-28 wants them, where each request
// says who asks and what the caller can do.
func modernParams(params map[string]any, ask *askBack) map[string]any {
	can := map[string]any{}
	meta := map[string]any{metaVersion: mcpVersions[0], metaClient: mcpClient, metaCapabilities: can}
	params = maps.Clone(params)
	params["_meta"] = meta
	if ask != nil {
		can["elicitation"] = map[string]any{"form": map[string]any{}}
		if ask.only {
			meta[metaAskOnly] = true
		}
		if ask.responses != nil {
			params["inputResponses"] = ask.responses
		}
		if ask.state != "" {
			params["requestState"] = ask.state
		}
	}
	return params
}

// modernHeader repeats a request's version, method and tool, as MCP
// 2026-07-28 wants them, for what stands on the way.
func modernHeader(method, tool string) http.Header {
	h := http.Header{"Mcp-Protocol-Version": {mcpVersions[0]}, "Mcp-Method": {method}}
	if tool != "" {
		h.Set("Mcp-Name", mcpHeaderValue(tool))
	}
	return h
}

// useTool calls t of app as p. With ask the app may answer with a question
// instead of doing it (questionOf); one that does not speak that version of
// MCP never does.
func (s *Server) useTool(ctx context.Context, app *cellv1.App, p whom, t *appTool, args map[string]json.RawMessage, ask *askBack) (json.RawMessage, error) {
	if !t.reads() {
		defer s.waits.forget(app.Name) // it may have settled what waited there
	}
	params := map[string]any{"name": t.name, "arguments": args}
	if ask == nil || !t.modern {
		return s.mcpCall(ctx, app, p, "tools/call", params, nil)
	}
	h := modernHeader("tools/call", t.name)
	paths, err := mcpParams(t.schema())
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "App %s describes its tool %s in a way nobody can read", app.Name, t.name)
	}
	for name, path := range paths {
		if v, ok := mcpArg(args, path); ok {
			h.Set("Mcp-Param-"+name, mcpHeaderValue(v))
		}
	}
	return s.mcpCall(ctx, app, p, "tools/call", modernParams(params, ask), h)
}

// toolQuestion is what an app's tool asks before it does anything.
type toolQuestion struct {
	Asks map[string]struct {
		Method string `json:"method"`
		Params struct {
			Mode    string `json:"mode"`
			Message string `json:"message"`
			Schema  struct {
				Required []string `json:"required"`
			} `json:"requestedSchema"`
		} `json:"params"`
	} `json:"inputRequests"`
	State string `json:"requestState"`
}

// questionOf is the question in a tool's answer; nil when it did its work.
func questionOf(res json.RawMessage) *toolQuestion {
	var out struct {
		Type string `json:"resultType"`
		toolQuestion
	}
	if json.Unmarshal(res, &out) != nil || out.Type != "input_required" {
		return nil
	}
	return &out.toolQuestion
}

// says is the question in the app's words.
func (q *toolQuestion) says() string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(q.Asks)) {
		if m := strings.TrimSpace(q.Asks[k].Params.Message); m != "" {
			out = append(out, m)
		}
	}
	return strings.Join(out, " ")
}

// plain tells whether a yes answers the question, and nothing has to be
// filled in.
func (q *toolQuestion) plain() bool {
	says := q.says()
	for _, a := range q.Asks {
		if a.Method != "elicitation/create" || a.Params.Mode != "" && a.Params.Mode != "form" || len(a.Params.Schema.Required) > 0 {
			return false
		}
	}
	return says != "" && len(says) <= maxQuestion
}

// yes answers it.
func (q *toolQuestion) yes() *askBack {
	responses := map[string]any{}
	for k := range q.Asks {
		responses[k] = map[string]any{"action": "accept", "content": map[string]any{}}
	}
	return &askBack{responses: responses, state: q.State}
}

// wantsMore refuses a call whose question a yes does not answer.
func wantsMore(app *cellv1.App, q *toolQuestion) error {
	return &Error{Status: http.StatusConflict, Code: "wants-more", Msg: titleOf(app) + " wants to know more before it does this",
		Detail: inSentences("Nothing was done", q.says()),
		Next: []Step{{Text: "Where the tool takes it as an argument, ask them and call it again with that.", Operation: callTool},
			{Text: "Otherwise it is done in " + titleOf(app) + " itself."}}}
}

// wouldAsk is what a tool of app would ask of p before it does this, "" for
// nothing. Nothing is done.
func (s *Server) wouldAsk(ctx context.Context, app *cellv1.App, p whom, t *appTool, args map[string]json.RawMessage) (string, error) {
	res, err := s.useTool(ctx, app, p, t, args, &askBack{only: true})
	if err != nil {
		return "", err
	}
	if toolFailed(res) {
		return "", saidNo(app, modeltext.Tool(res))
	}
	q := questionOf(res)
	switch {
	case q == nil:
		return "", nil
	case !q.plain():
		return "", wantsMore(app, q)
	}
	return q.says(), nil
}

// saidNo is what app answered to a step it did not do: its own words for the
// person, all of it as evidence.
func saidNo(app *cellv1.App, body []byte) error {
	return &Error{Status: http.StatusBadGateway, Code: "app-said-no", Msg: titleOf(app) + " did not do this step",
		Detail: inSentences("It says: " + appSays(body)), Raw: excerpt(body, 2000),
		Next: []Step{{Text: "Let an agent adjust the plan."}}}
}

// appSays is what an app's answer says to a person: of an object the parts
// that are written for one, and else its text.
func appSays(body []byte) string {
	parts := func(body []byte, keys ...[]string) (out []string) {
		var o map[string]json.RawMessage
		if json.Unmarshal(body, &o) != nil {
			return nil
		}
		for _, names := range keys {
			for _, k := range names {
				var text string
				if json.Unmarshal(o[k], &text) == nil && text != "" {
					out = append(out, text)
					break
				}
			}
		}
		return out
	}
	says := parts(body, []string{"error", "title", "message"}, []string{"detail"})
	if len(says) == 0 {
		var o struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(body, &o) == nil {
			says = parts(o.Error, []string{"message", "title"}, []string{"detail"})
		}
	}
	return cmp.Or(inSentences(says...), excerpt(body, 500))
}

// proposeAsked makes the app's question the step a person says yes to.
func proposeAsked(app *cellv1.App, t *appTool, args map[string]json.RawMessage, q *toolQuestion) error {
	if !q.plain() {
		return wantsMore(app, q)
	}
	step, _ := json.Marshal(planStep{Tool: &planTool{App: app.Name, Tool: t.name, Arguments: args}})
	return &Error{Status: http.StatusForbidden, Code: "propose-step", Msg: fmt.Sprintf("%s asks first: %s", titleOf(app), q.says()),
		Detail: "The app wants a person's approval before it does this. Nothing was done.",
		Next:   []Step{{Text: "Propose it as a step of a plan, with the other changes of the job. They see the app's words, and their yes does it: " + string(step), Operation: "runPlan"}}}
}

// useAsked runs a plan's tool step whose person said yes to what the app
// asked, as the step keeps it. A question they did not see is none they
// answered.
func (s *Server) useAsked(ctx context.Context, app *cellv1.App, p whom, st *planTool) (json.RawMessage, error) {
	t, err := s.toolOf(ctx, app, p, st.Tool)
	if err != nil {
		return nil, err
	}
	args := argsOf(st.Arguments)
	res, err := s.useTool(ctx, app, p, t, args, &askBack{})
	if err != nil {
		return nil, err
	}
	q := questionOf(res)
	// One that does not say beforehand that it asks gets the yes to the call
	// itself: the person saw it whole.
	unforeseen := st.Asks == "" && !t.mark.Asks
	switch {
	case q == nil:
		return res, nil
	case !q.plain():
		return nil, wantsMore(app, q)
	case !unforeseen && st.Asks != q.says():
		return nil, asksAnew(app, st.Asks, q)
	}
	if res, err = s.useTool(ctx, app, p, t, args, q.yes()); err != nil {
		return nil, err
	}
	if q := questionOf(res); q != nil {
		return nil, asksAnew(app, st.Asks, q)
	}
	return res, nil
}

// asksAnew stops where the app asks for something else than the person said
// yes to.
func asksAnew(app *cellv1.App, before string, q *toolQuestion) error {
	why := "Nobody has seen its question yet"
	if before != "" {
		why = "Something changed since they approved: " + before
	}
	return &Error{Status: http.StatusConflict, Code: "asks-anew", Msg: fmt.Sprintf("%s asks first: %s", titleOf(app), q.says()),
		Detail: inSentences(why, "Nothing was done"),
		Next:   []Step{{Text: "Propose the step once more: they see it as it is now, and their yes does it.", Operation: "runPlan"}}}
}

// argsOf are the arguments of a step, which an app wants to see also when there
// are none.
func argsOf(args map[string]json.RawMessage) map[string]json.RawMessage {
	if args == nil {
		return map[string]json.RawMessage{}
	}
	return args
}

type askingKey struct{}

// canAsk is the call of an assistant whose app can put a question to its
// person: what the app asks goes to them as it is, and their answer back.
func canAsk(ctx context.Context) *askBack {
	a, _ := ctx.Value(askingKey{}).(*askBack)
	return a
}

// asks tells what the request of an assistant says of questions: nil when
// nobody is there to answer one.
func (in *toolRequest) asks() *askBack {
	var p struct {
		Meta struct {
			Can struct {
				Ask map[string]json.RawMessage `json:"elicitation"`
			} `json:"io.modelcontextprotocol/clientCapabilities"`
		} `json:"_meta"`
		Responses json.RawMessage `json:"inputResponses"`
		State     string          `json:"requestState"`
	}
	if in.modern() == "" || json.Unmarshal(in.Params, &p) != nil || p.Meta.Can.Ask == nil || len(p.Meta.Can.Ask) > 0 && p.Meta.Can.Ask["form"] == nil {
		return nil
	}
	a := &askBack{state: p.State}
	if len(p.Responses) > 0 {
		a.responses = p.Responses
	}
	return a
}
