package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"sigs.k8s.io/yaml"

	apidoc "github.com/eigen-hq/eigen-platform/api"
)

// maxResult caps what one tool call hands the model.
const maxResult = 30000

// tool is a function the model may call.
type tool struct {
	Name, Description string
	// Params is the JSON schema of the arguments.
	Params map[string]any
	Run    func(ctx context.Context, args json.RawMessage) (string, error)
}

// operation is an operation of the platform API that api/openapi.yaml
// marks x-agent: the contract is the one source of the agents' tools.
type operation struct {
	Name, Description, Method, Path string
	// Params is the JSON schema of the arguments: the operation's path and
	// query parameters and the properties of its JSON body, side by side.
	Params map[string]any
	in     map[string]string // where an argument goes: path, query or body
	body   bool              // the operation takes a JSON body
}

// answerSchema is the answer tool's arguments: TaskAnswer of the contract.
var answerSchema = sync.OnceValues(func() (map[string]any, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(apidoc.OpenAPI, &doc); err != nil {
		return nil, fmt.Errorf("openapi.yaml: %w", err)
	}
	s, err := apidoc.Inline(doc, map[string]any{"$ref": "#/components/schemas/TaskAnswer"}, 0)
	if err != nil {
		return nil, fmt.Errorf("openapi.yaml: %w", err)
	}
	m, _ := s.(map[string]any)
	delete(m, "description") // the tool's own
	props, _ := m["properties"].(map[string]any)
	delete(props, "sources") // the platform's to fill
	return m, nil
})

// operations are the agents' tools in the contract, sorted by name so the
// start of every prompt stays the same for the gateway's cache.
var operations = sync.OnceValues(func() ([]operation, error) { return parseOperations(apidoc.OpenAPI) })

func parseOperations(spec []byte) ([]operation, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		return nil, fmt.Errorf("openapi.yaml: %w", err)
	}
	paths, _ := doc["paths"].(map[string]any)
	var ops []operation
	for path, item := range paths {
		item, _ := item.(map[string]any)
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			o, ok := item[method].(map[string]any)
			if !ok || o["x-agent"] != true {
				continue
			}
			op, err := parseOperation(doc, strings.ToUpper(method), path, item, o)
			if err != nil {
				return nil, fmt.Errorf("openapi.yaml: %s %s: %w", method, path, err)
			}
			ops = append(ops, op)
		}
	}
	slices.SortFunc(ops, func(a, b operation) int { return strings.Compare(a.Name, b.Name) })
	return ops, nil
}

// offer is an operation of the API any AI may call (E-710), in one sentence.
type offer struct {
	Name, Path, Says string
	// Tool says that it is a tool of the agents already.
	Tool bool
}

// everything is all the platform can do for a person, sorted by name: the
// operations of the contract that are not closed to an AI.
var everything = sync.OnceValues(func() ([]offer, error) {
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := yaml.Unmarshal(apidoc.OpenAPI, &doc); err != nil {
		return nil, fmt.Errorf("openapi.yaml: %w", err)
	}
	var out []offer
	for path, item := range doc.Paths {
		for _, o := range item {
			// What a path has beside its operations holds no operationId.
			o, _ := o.(map[string]any)
			name, _ := o["operationId"].(string)
			if says, _ := o["description"].(string); name != "" && o["x-closed"] == nil {
				out = append(out, offer{Name: name, Path: path, Says: firstSentence(says), Tool: o["x-agent"] == true})
			}
		}
	}
	slices.SortFunc(out, func(a, b offer) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
})

// askedFor is the argument of every tool a person's request is the yes for
// (x-asked-for in the contract, E-690); it goes in AskedForHeader.
const (
	askedFor     = "askedFor"
	askedForSays = "The person's own words that ask for exactly this, copied from their message, names included, or their answer to your question about it: their yes."
)

func parseOperation(doc map[string]any, method, path string, item, o map[string]any) (operation, error) {
	op := operation{Method: method, Path: path, in: map[string]string{}}
	op.Name, _ = o["operationId"].(string)
	op.Description, _ = o["description"].(string)
	if op.Description = strings.TrimSpace(op.Description); op.Name == "" || op.Description == "" {
		return op, errors.New("a tool needs an operationId and a description")
	}
	props, required := map[string]any{}, []string{}
	add := func(name, in string, schema any, req bool) error {
		if _, dup := op.in[name]; dup || name == "" {
			return fmt.Errorf("argument %q is empty or twice", name)
		}
		op.in[name], props[name] = in, schema
		if req {
			required = append(required, name)
		}
		return nil
	}
	params, _ := item["parameters"].([]any)
	more, _ := o["parameters"].([]any)
	for _, p := range append(slices.Clone(params), more...) {
		if raw, _ := p.(map[string]any); raw["x-agent"] == false {
			continue // for people only
		}
		p, err := apidoc.Inline(doc, p, 0)
		if err != nil {
			return op, err
		}
		pm, _ := p.(map[string]any)
		name, _ := pm["name"].(string)
		in, _ := pm["in"].(string)
		if in != "path" && in != "query" {
			return op, fmt.Errorf("parameter %q in %q: only path and query become arguments", name, in)
		}
		schema, _ := pm["schema"].(map[string]any)
		if schema == nil {
			schema = map[string]any{}
		}
		if d, ok := pm["description"].(string); ok {
			schema["description"] = d
		}
		req, _ := pm["required"].(bool)
		if err := add(name, in, schema, in == "path" || req); err != nil {
			return op, err
		}
	}
	if rb, ok := o["requestBody"]; ok {
		rb, err := apidoc.Inline(doc, rb, 0)
		if err != nil {
			return op, err
		}
		rbm, _ := rb.(map[string]any)
		content, _ := rbm["content"].(map[string]any)
		js, _ := content["application/json"].(map[string]any)
		schema, _ := js["schema"].(map[string]any)
		if schema == nil {
			return op, errors.New("a request body other than JSON")
		}
		op.body = true
		bodyProps, _ := schema["properties"].(map[string]any)
		bodyReq, _ := schema["required"].([]any)
		for name, s := range bodyProps {
			if err := add(name, "body", s, slices.Contains(bodyReq, any(name))); err != nil {
				return op, err
			}
		}
	}
	if o["x-asked-for"] == true {
		if err := add(askedFor, "header", map[string]any{"type": "string", "maxLength": 1000, "description": askedForSays}, false); err != nil {
			return op, err
		}
	}
	slices.Sort(required)
	op.Params = map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		op.Params["required"] = required
	}
	return op, nil
}

// listed is args with each list a model wrote as text made one: the list as
// JSON in a string, or its only item (E-937). Everything else stays as sent,
// for the API to judge.
func listed(schema map[string]any, args json.RawMessage) json.RawMessage {
	props, _ := schema["properties"].(map[string]any)
	var in map[string]json.RawMessage
	if json.Unmarshal(args, &in) != nil {
		return args
	}
	mended := false
	for name, raw := range in {
		p, _ := props[name].(map[string]any)
		var s string
		if p["type"] != "array" || json.Unmarshal(raw, &s) != nil {
			continue
		}
		var list []json.RawMessage
		items, _ := p["items"].(map[string]any)
		switch s = strings.TrimSpace(s); {
		case json.Unmarshal([]byte(s), &list) == nil:
			in[name] = json.RawMessage(s)
		case s == "":
			in[name] = json.RawMessage("[]")
		case items["type"] == "string":
			in[name], _ = json.Marshal([]string{s})
		default:
			continue
		}
		mended = true
	}
	if !mended {
		return args
	}
	out, err := json.Marshal(in)
	if err != nil {
		return args
	}
	return out
}

// numbered tells whether the contract takes a whole number for the argument.
func (op operation) numbered(name string) bool {
	props, _ := op.Params["properties"].(map[string]any)
	schema, _ := props[name].(map[string]any)
	return schema["type"] == "integer"
}

// request turns the arguments of a call into the API's path and body.
func (op operation) request(args json.RawMessage) (string, any, error) {
	var in map[string]json.RawMessage
	if len(bytes.TrimSpace(args)) > 0 { // some models send no arguments at all
		if err := json.Unmarshal(args, &in); err != nil {
			return "", nil, fmt.Errorf("arguments: %w", err)
		}
	}
	path, query, body := op.Path, url.Values{}, map[string]json.RawMessage{}
	for name, raw := range in {
		switch op.in[name] {
		case "body":
			body[name] = raw
		case "query":
			if string(raw) == "null" {
				continue
			}
			var s string
			if json.Unmarshal(raw, &s) != nil {
				s = string(raw) // a number or a boolean as the model wrote it
			}
			query.Set(name, s)
		case "path", "header":
		default:
			return "", nil, fmt.Errorf("unknown argument %q; %s takes %s", name, op.Name, strings.Join(slices.Sorted(maps.Keys(op.in)), ", "))
		}
	}
	for name, where := range op.in {
		if where != "path" {
			continue
		}
		// An empty name would call another operation (/v0/apps/ lists
		// apps), and so would . or .., which the router cleans away.
		var s string
		err := json.Unmarshal(in[name], &s)
		// A to-do's number comes as one, or in quotes as some models write it.
		if op.numbered(name) {
			n, bad := strconv.ParseUint(cmp.Or(s, string(bytes.TrimSpace(in[name]))), 10, 32)
			if bad != nil {
				return "", nil, fmt.Errorf("argument %q: a number is required", name)
			}
			s, err = strconv.FormatUint(n, 10), nil
		}
		if err != nil || s == "" || s == "." || s == ".." {
			return "", nil, fmt.Errorf("argument %q: a name is required", name)
		}
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(s))
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	if !op.body {
		return path, nil, nil
	}
	return path, body, nil
}

// tools are the agent's tools in task, the ones its Agent names (* for
// all, E-97) but those an admin took away (E-224), and those an admin gave
// it when it asked (E-462): each is one call of the platform API, which
// records it as a step of the task and decides whether the agent may make
// it. requestRight lists the ones it lacks. answer and ask come last, for
// every agent.
func (a *Agent) tools(task string, names, without, given []string) ([]tool, error) {
	ops, err := operations()
	if err != nil {
		return nil, err
	}
	answerParams, err := answerSchema()
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if n != "*" && !slices.ContainsFunc(ops, func(op operation) bool { return op.Name == n }) {
			return nil, fmt.Errorf("the agent's Agent names %s, which is no tool of the API", n)
		}
	}
	var tools []tool
	lacks := ""
	for _, op := range ops {
		if (!slices.Contains(names, "*") && !slices.Contains(names, op.Name) || slices.Contains(without, op.Name)) && !slices.Contains(given, op.Name) {
			lacks += "\n- " + op.Name + ": " + firstSentence(op.Description)
			continue
		}
		tools = append(tools, tool{Name: op.Name, Description: op.Description, Params: op.Params,
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				path, body, err := op.request(args)
				if err != nil {
					return "", err
				}
				if op.in[askedFor] != "" {
					var in map[string]any
					_ = json.Unmarshal(args, &in)
					ctx = context.WithValue(ctx, askedForKey{}, in[askedFor])
				}
				return a.call(ctx, op.Method, path, task, body)
			}})
	}
	if i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == "requestRight" }); i >= 0 && lacks != "" {
		tools[i].Description += "\n\nThe tools you do not have:" + lacks
	}
	if i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == callOperationName }); i >= 0 {
		// The API would only say "call it directly" (E-795).
		through := tools[i].Run
		tools[i].Run = func(ctx context.Context, args json.RawMessage) (string, error) {
			if own, flat, ok := directly(tools, args); ok {
				return own.Run(ctx, flat)
			}
			return through(ctx, args)
		}
	}
	finish := "/v0/tasks/" + url.PathEscape(task) + "/finish"
	answer := tool{Name: answerName, Description: answerDescription, Params: answerParams,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			code, body, err := a.API.Do(ctx, http.MethodPost, finish, "", map[string]any{"answer": args, "check": true})
			if err != nil {
				return "", err
			}
			if code != http.StatusOK {
				return "", fmt.Errorf("the platform refused the answer: HTTP %d: %s", code, body)
			}
			return "Checked; the task ends with this answer after this turn.", nil
		}}
	return append(tools, answer, ask), nil
}

// callOperationName is the tool that calls any operation of the API.
const callOperationName = "callOperation"

// directly is the agent's own tool that a call of callOperation names, with
// that tool's arguments: the path, query and body of an operation have no
// name twice (parseOperation).
func directly(tools []tool, args json.RawMessage) (tool, json.RawMessage, bool) {
	var in struct {
		Operation string                     `json:"operation"`
		Path      map[string]json.RawMessage `json:"path"`
		Query     map[string]json.RawMessage `json:"query"`
		Body      map[string]json.RawMessage `json:"body"`
		Enter     []string                   `json:"enter"`
		AskedFor  json.RawMessage            `json:"askedFor"`
	}
	// A model may forget to name one. The list has empty places at its end
	// once a run took tools out of it, and "" would find those.
	if json.Unmarshal(args, &in) != nil || in.Operation == "" || in.Operation == callOperationName || len(in.Enter) > 0 {
		return tool{}, nil, false
	}
	i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == in.Operation })
	if i < 0 {
		return tool{}, nil, false
	}
	flat := map[string]json.RawMessage{}
	for _, part := range []map[string]json.RawMessage{in.Path, in.Query, in.Body} {
		maps.Copy(flat, part)
	}
	props, _ := tools[i].Params["properties"].(map[string]any)
	if _, takes := props[askedFor]; takes && len(in.AskedFor) > 0 {
		flat[askedFor] = in.AskedFor
	}
	raw, err := json.Marshal(flat)
	return tools[i], raw, err == nil
}

// firstSentence is the start of a tool's description on one line, enough to
// know what the tool is for.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.IndexAny(s, ".:"); i > 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "..."
	}
	return s
}

// answerName is the tool that ends a task with the answer in parts (E-100).
const answerName = "answer"

const answerDescription = "End the task with your answer: the summary, what you understood, what you found with the steps that show it, where your investigation stopped, the readings and the things of the cell to show as blocks (the person acts on those right there), and the options. " +
	"Call it alone in your last turn, once the results it names are in; the task ends after this call's turn. " +
	"The platform checks the answer against the task: an error says what to fix, then call it again."

// briefWords is how long an answer to a person is before the agent reads it
// once more (E-938): the prompt asks for 80 words and a model that means well
// writes 200.
const briefWords = 120

const briefNote = "Your answer has %d words, and they read it between two things. Say it again in at most 80: the answer first, then the one or two things that help most. Leave out how the platform works, what is fine and what they did not ask; what proves it goes into findings. Did they ask for every detail, give it once more as it was."

// brevity sends a long answer to a person back once in a run: they read it in
// a hurry, or not at all. The second one counts as it is, since some questions
// do need more. Who set long answers for themselves gets them.
type brevity struct{ done atomic.Bool }

func brevityFor(t task) *brevity {
	b := &brevity{}
	b.done.Store(t.Kind != "ask" || t.Parent != "" || t.Person != nil && t.Person.Length == "long")
	return b
}

// note is what to tell the agent about text, "" when it may stay.
func (b *brevity) note(text string) string {
	n := len(strings.Fields(text))
	if n <= briefWords || b.done.Swap(true) {
		return ""
	}
	return fmt.Sprintf(briefNote, n)
}

// watch has the answer tool among tools look at the length.
func (b *brevity) watch(tools []tool) {
	i := slices.IndexFunc(tools, func(x tool) bool { return x.Name == answerName })
	if i < 0 {
		return
	}
	check := tools[i].Run
	tools[i].Run = func(ctx context.Context, args json.RawMessage) (string, error) {
		out, err := check(ctx, args)
		var in struct {
			Summary string `json:"summary"`
		}
		if err == nil && json.Unmarshal(args, &in) == nil {
			if n := b.note(in.Summary); n != "" {
				return "", errors.New(n)
			}
		}
		return out, err
	}
}

// call makes one API call in task and returns its body for the model.
func (a *Agent) call(ctx context.Context, method, path, task string, in any) (string, error) {
	step, body, err := a.answer(ctx, method, path, task, in)
	if err != nil {
		return "", err
	}
	return step + noneFor(path, body) + forModel(body, maxResult), nil
}

// noneFor says of an empty list that a filter made it so, or "": a model
// takes nothing found for nothing there (E-845).
func noneFor(path string, body []byte) string {
	_, query, _ := strings.Cut(path, "?")
	var list []json.RawMessage
	if query == "" || json.Unmarshal(body, &list) != nil || list == nil || len(list) > 0 {
		return ""
	}
	if q, err := url.QueryUnescape(query); err == nil {
		query = q
	}
	return "[nothing found with " + query + ". That does not show that it is not there: call this without it and look through all before you say so]\n"
}

// answer makes one API call in task: the line that names its step, and its
// whole body.
func (a *Agent) answer(ctx context.Context, method, path, task string, in any) (string, []byte, error) {
	code, body, h, err := a.API.do(ctx, method, path, task, in)
	if err != nil {
		return "", nil, err
	}
	// After the cut, so the step stays first: the answer names it (E-100).
	step := ""
	if n, err := strconv.Atoi(h.Get(StepHeader)); err == nil {
		step = "[step " + strconv.Itoa(n) + "]\n"
	}
	if code >= 300 {
		return "", nil, fmt.Errorf("%sHTTP %d: %s", step, code, cutMiddle(string(body), maxResult))
	}
	return step, body, nil
}

// forModel is an answer of the API as the model reads it, about n bytes at
// most. How many entries a list has, or each list of an object, stands
// before it, so the number is the platform's and not the model's count. A list too long keeps every entry
// and loses its largest fields instead: with the middle cut out, the agent
// would speak for apps it never saw.
func forModel(body []byte, n int) string {
	var list []json.RawMessage
	if json.Unmarshal(body, &list) != nil || list == nil {
		return countsOf(body) + cutMiddle(string(body), n)
	}
	said := fmt.Sprintf("[%d in this list]\n", len(list))
	if len(body) <= n {
		return said + string(body)
	}
	entries, size := make([]map[string]json.RawMessage, len(list)), map[string]int{}
	for i, raw := range list {
		if json.Unmarshal(raw, &entries[i]) != nil {
			return said + cutMiddle(string(body), n)
		}
		for k, v := range entries[i] {
			size[k] += len(v)
		}
	}
	var left []string
	for len(body) > n && len(size) > 1 {
		big := ""
		for k := range size {
			if big == "" || size[k] > size[big] || size[k] == size[big] && k < big {
				big = k
			}
		}
		delete(size, big)
		left = append(left, big)
		for _, e := range entries {
			delete(e, big)
		}
		short, err := json.Marshal(entries)
		if err != nil {
			return said + cutMiddle(string(body), n)
		}
		body = short
	}
	return said + "[too long, so every entry is here without: " + strings.Join(left, ", ") + ". Read one alone for those]\n" + cutMiddle(string(body), n)
}

// countsOf says how many entries each longer list of a JSON object has, or
// "": a few entries a model counts right, and most objects are one thing
// with short lists of its own.
func countsOf(body []byte) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return ""
	}
	var counts []string
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		var list []json.RawMessage
		if json.Unmarshal(fields[k], &list) == nil && len(list) > 4 {
			counts = append(counts, fmt.Sprintf("%d in %s", len(list), k))
		}
	}
	if len(counts) == 0 {
		return ""
	}
	return "[" + strings.Join(counts, ", ") + "]\n"
}

// cutMiddle keeps at most n bytes of s: a third of them from its start and
// the rest from its end, where logs and lists matter most, cut on whole
// characters, with a line between that says how many bytes it left out.
func cutMiddle(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// The marker for all of s is the longest one the cut can need.
	keep := n - len(fmt.Sprintf("\n[%d bytes left out]\n", len(s)))
	i, j := keep/3, len(s)-(keep-keep/3)
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	for j < len(s) && !utf8.RuneStart(s[j]) {
		j++
	}
	return fmt.Sprintf("%s\n[%d bytes left out]\n%s", s[:i], j-i, s[j:])
}
