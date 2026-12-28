package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Everything a person can do in the cell, an AI does for them (E-710):
// people's assistants over MCP and the cell's agents find any operation of
// the contract with findOperation and call it with callOperation. The
// contract says what is not open, and why.

// callPath is callOperation's path.
const callPath = "/v0/operations/{operation}"

// callable is an operation as callOperation takes it.
type callable struct {
	operation
	Method, Path string
	// takes are the JSON schemas of its path, query and body.
	takes map[string]any
	// enter are the fields of its body only a person enters; one that
	// holds several by name ends in ".<name>".
	enter []string
	// file is a body that is no JSON.
	file bool
	// changes says that it answers a change of an app, which may wait.
	changes bool
}

// callables are the contract's operations by their name.
var callables = sync.OnceValues(func() (map[string]*callable, error) {
	var doc map[string]any
	if err := apidoc.Contract(&doc); err != nil {
		return nil, err
	}
	ops, err := operations()
	if err != nil {
		return nil, err
	}
	paths, _ := doc["paths"].(map[string]any)
	out := map[string]*callable{}
	for key, op := range ops {
		if op.ID == "" {
			continue
		}
		c := &callable{operation: op}
		c.Method, c.Path, _ = strings.Cut(key, " ")
		item, _ := paths[c.Path].(map[string]any)
		o, _ := item[strings.ToLower(c.Method)].(map[string]any)
		if err := c.read(doc, item, o); err != nil {
			return nil, fmt.Errorf("openapi.yaml: %s: %w", op.ID, err)
		}
		out[op.ID] = c
	}
	return out, nil
})

// read takes what o, an operation of path item, takes from the contract.
func (op *callable) read(doc, item, o map[string]any) error {
	op.takes = map[string]any{}
	shared, _ := item["parameters"].([]any)
	own, _ := o["parameters"].([]any)
	for _, p := range slices.Concat(shared, own) {
		if raw, _ := p.(map[string]any); raw["x-agent"] == false {
			continue // for people only
		}
		name, in, schema, required, err := apidoc.Param(doc, p, op.Path)
		if err != nil {
			return err
		}
		if in != "path" && in != "query" {
			continue
		}
		at, _ := op.takes[in].(map[string]any)
		if at == nil {
			at = map[string]any{"type": "object", "properties": map[string]any{}, "required": []any{}}
			op.takes[in] = at
		}
		at["properties"].(map[string]any)[name] = schema
		if required {
			at["required"] = append(at["required"].([]any), name)
		}
	}
	responses, _ := o["responses"].(map[string]any)
	for _, code := range []string{"200", "201", "202"} {
		answer, _ := responses[code].(map[string]any)
		if answer["$ref"] == "#/components/responses/Change" || jsonBody(answer)["$ref"] == "#/components/schemas/ChangeRequest" {
			op.changes = true
		}
	}
	if o["requestBody"] == nil {
		return nil
	}
	schema := jsonBody(o["requestBody"])
	if schema == nil {
		op.file = true
		return nil
	}
	body, err := apidoc.Inline(doc, schema, 0)
	if err != nil {
		return err
	}
	op.takes["body"] = body
	if ref, ok := schema["$ref"].(string); ok {
		components, _ := doc["components"].(map[string]any)
		schemas, _ := components["schemas"].(map[string]any)
		schema, _ = schemas[strings.TrimPrefix(ref, "#/components/schemas/")].(map[string]any)
	}
	props, _ := schema["properties"].(map[string]any)
	for name, v := range props {
		p, _ := v.(map[string]any)
		switch {
		case p["x-credential"] != true:
		case p["type"] == "object":
			op.enter = append(op.enter, name+".<name>")
		default:
			op.enter = append(op.enter, name)
		}
	}
	slices.Sort(op.enter)
	return nil
}

// jsonBody is the schema of the JSON a request or an answer of the contract
// holds.
func jsonBody(v any) map[string]any {
	m, _ := v.(map[string]any)
	content, _ := m["content"].(map[string]any)
	js, _ := content["application/json"].(map[string]any)
	schema, _ := js["schema"].(map[string]any)
	return schema
}

// credential tells whether name is a field of the body only a person
// enters.
func (op *callable) credential(name string) bool {
	return slices.ContainsFunc(op.enter, func(e string) bool {
		of, ok := strings.CutSuffix(e, "<name>")
		return e == name || ok && len(name) > len(of) && strings.HasPrefix(name, of)
	})
}

// callableOf is operation id of the contract.
func callableOf(id string) (*callable, error) {
	ops, err := callables()
	if err != nil {
		return nil, err
	}
	if op := ops[id]; op != nil {
		return op, nil
	}
	return nil, &Error{Status: http.StatusNotFound, Code: "no-operation", Msg: fmt.Sprintf("There is no operation %q", id),
		Next: []Step{{Text: "Look for it with a few English words of the job." + near(ops, id), Operation: "findOperation"}}}
}

// near names the operations that do what id sounds like.
func near(ops map[string]*callable, id string) string {
	if strings.ContainsRune(id, ' ') {
		return "" // an app and its tool
	}
	var names []string
	hits, _ := found(ops, apart(id), nil)
	for _, op := range hits {
		if len(names) < maxTakes {
			names = append(names, op.ID)
		}
	}
	if names == nil {
		return ""
	}
	return " These come close: " + strings.Join(names, ", ") + "."
}

// strs are names to values, which a model may write as numbers.
type strs map[string]string

func (w *strs) UnmarshalJSON(raw []byte) error {
	var in map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil {
		return err
	}
	*w = strs{}
	for k, v := range in {
		switch v := v.(type) {
		case nil:
		case string:
			(*w)[k] = v
		case json.Number, bool:
			(*w)[k] = fmt.Sprint(v)
		default:
			return &json.UnmarshalTypeError{Value: "list or an object", Field: k}
		}
	}
	return nil
}

// planOperation is one operation of the platform's API, as a plan's step
// makes it for the person who approves the plan (E-710).
type planOperation struct {
	Operation string                     `json:"operation"`
	Path      strs                       `json:"path,omitempty"`
	Query     strs                       `json:"query,omitempty"`
	Body      map[string]json.RawMessage `json:"body,omitempty"`
	File      *callFile                  `json:"file,omitempty"`
}

type operationCall struct {
	Path      strs                       `json:"path"`
	Query     strs                       `json:"query"`
	Body      map[string]json.RawMessage `json:"body"`
	File      *callFile                  `json:"file"`
	Enter     []string                   `json:"enter"`
	Confirmed bool                       `json:"confirmed"`
}

// ofApp makes a call of "erp createDocument" the call of that tool of the app
// (E-1287): findOperation takes and names tools so, and no operation has a
// space in its name. The arguments come as the call's body or in its arguments.
func (p *planOperation) ofApp() {
	id := strings.TrimSpace(p.Operation)
	i := strings.LastIndexByte(id, ' ')
	if i < 0 {
		return // an operation
	}
	args := p.Body
	if in := map[string]json.RawMessage(nil); len(args) == 1 && json.Unmarshal(args["arguments"], &in) == nil && in != nil {
		args = in
	}
	args = maps.Clone(args)
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	for _, in := range []strs{p.Path, p.Query} {
		for name, v := range in {
			if args[name] == nil && !slices.Contains([]string{"name", "app", "tool"}, name) {
				args[name], _ = json.Marshal(v)
			}
		}
	}
	raw, _ := json.Marshal(args)
	*p = planOperation{Operation: callTool, Path: strs{"name": strings.TrimSpace(id[:i]), "tool": id[i+1:]}, Body: map[string]json.RawMessage{"arguments": raw}, File: p.File}
}

// place puts each field of p that stands in the wrong part of the call into
// the one that takes it (E-1219): an operation has no name twice, and where
// an address ends and a body begins is nothing to know. A field no part takes
// stays, and check says so.
func (op *callable) place(p *planOperation) {
	if p.Path == nil {
		p.Path = strs{}
	}
	if p.Query == nil {
		p.Query = strs{}
	}
	if p.Body == nil {
		p.Body = map[string]json.RawMessage{}
	}
	moves := func(in, name string, v json.RawMessage) bool {
		i := slices.IndexFunc([]string{"path", "query", "body"}, func(part string) bool { return op.takesIn(part, name) })
		text, err := asText(v)
		switch {
		case i == 0 && in != "path" && p.Path[name] == "" && err == nil:
			p.Path[name] = text
		case i == 1 && in != "query" && p.Query[name] == "" && err == nil:
			p.Query[name] = text
		case i == 2 && in != "body" && p.Body[name] == nil:
			p.Body[name] = v
		default:
			return false
		}
		return true
	}
	// What the operation knows under another name: app for its name, in the
	// right part too.
	known := func(in, name string, v json.RawMessage) bool {
		for _, part := range []string{"path", "query"} {
			schema, _ := op.takes[part].(map[string]any)
			props, _ := schema["properties"].(map[string]any)
			has := func(name string) bool { return p.Path[name] != "" || p.Query[name] != "" }
			if as := modeltext.OwnName(props, has, name); as != "" && !op.takesIn("body", name) && moves("", as, v) {
				return true
			}
		}
		return moves(in, name, v)
	}
	text := func(in string) func(name, v string) bool {
		return func(name, v string) bool {
			raw, err := json.Marshal(v)
			return err == nil && known(in, name, raw)
		}
	}
	maps.DeleteFunc(p.Path, text("path"))
	maps.DeleteFunc(p.Query, text("query"))
	maps.DeleteFunc(p.Body, func(name string, v json.RawMessage) bool { return known("body", name, v) })
	// The rest as a tool of its own takes it: a list's only item without the
	// list, a number in quotes, what belongs into the one field that is not
	// there. A field only the person enters is refused as it was given.
	if schema, _ := op.takes["body"].(map[string]any); schema != nil && len(p.Body) > 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(p.Body)), op.credentialField) {
		if raw, err := json.Marshal(p.Body); err == nil {
			var body map[string]json.RawMessage
			if json.Unmarshal(modeltext.OwnArgs(schema, raw), &body) == nil {
				p.Body = body
			}
		}
	}
}

// takesIn tells whether the operation takes name in this part of a call.
func (op *callable) takesIn(part, name string) bool {
	schema, _ := op.takes[part].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	return props[name] != nil
}

// check refuses a call that does not fit op, before anyone is asked for it.
// enter are the fields the person enters later.
func (op *callable) check(p planOperation, enter []string) error {
	misfit := func(format string, args ...any) error {
		var takes []string
		for _, in := range slices.Sorted(maps.Keys(op.takes)) {
			text, _ := modeltext.Shape(op.takes[in].(map[string]any), maxTakesAgain)
			takes = append(takes, in+" "+text)
		}
		return &Error{Status: http.StatusBadRequest, Code: "misfit", Msg: op.ID + ": " + fmt.Sprintf(format, args...),
			Detail: "It takes: " + cmp.Or(strings.Join(takes, "; "), "nothing")}
	}
	switch {
	case p.File != nil && !op.file:
		return misfit("it takes no file")
	case p.File != nil:
		if err := p.File.check(); err != nil {
			return err
		}
	case op.file:
		return &Error{Status: http.StatusBadRequest, Code: "takes-file", Msg: op.ID + " takes a file: give it in file",
			Next: []Step{{Text: "Name one the person attached here (attachment), or give its text, its bytes (base64) or a folder of texts (files). If you have none, ask the person to attach it."}}}
	}
	given := map[string][]string{"path": slices.Collect(maps.Keys(p.Path)), "query": slices.Collect(maps.Keys(p.Query)), "body": slices.Collect(maps.Keys(p.Body))}
	for _, in := range []string{"path", "query", "body"} {
		schema, _ := op.takes[in].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		for _, name := range given[in] {
			if in == "body" && op.credentialField(name) {
				return errorf(http.StatusBadRequest, "%s: only the person enters it; name it in enter, and they get a link", name)
			}
			if _, ok := props[name]; !ok && (props != nil || schema == nil) {
				return misfit("it takes no %s in %s%s", name, in, modeltext.Meant(schema, name))
			}
		}
		required, _ := schema["required"].([]any)
		for _, r := range required {
			name, _ := r.(string)
			if slices.Contains(given[in], name) || slices.ContainsFunc(enter, func(e string) bool { return e == name || strings.HasPrefix(e, name+".") }) {
				continue
			}
			if in == "body" && op.credentialField(name) {
				return errorf(http.StatusBadRequest, "%s needs %s, which only the person enters: name it in enter (%s)", op.ID, name, strings.Join(op.enter, ", "))
			}
			return misfit("%s is missing in %s", name, in)
		}
	}
	for name, v := range p.Path {
		// An empty name would call another operation, and so would . or ..
		if v == "" || v == "." || v == ".." {
			return misfit("%s is missing in path", name)
		}
	}
	for _, e := range enter {
		if !op.credential(e) {
			return errorf(http.StatusBadRequest, "enter: %s is no field of %s a person enters; those are: %s", e, op.ID, cmp.Or(strings.Join(op.enter, ", "), "none"))
		}
	}
	return nil
}

// credentialField tells whether the body's field name holds what a person
// enters.
func (op *callable) credentialField(name string) bool {
	return slices.Contains(op.enter, name) || slices.Contains(op.enter, name+".<name>")
}

// request is the call of op as the API takes it.
func (op *callable) request(ctx context.Context, p planOperation) (*http.Request, error) {
	path := op.Path
	for k, v := range p.Path {
		path = strings.ReplaceAll(path, "{"+k+"}", url.PathEscape(v))
	}
	q := url.Values{}
	for k, v := range p.Query {
		q.Set(k, v)
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var body io.Reader
	if op.takes["body"] != nil {
		if p.Body == nil {
			p.Body = map[string]json.RawMessage{}
		}
		raw, err := json.Marshal(p.Body)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(ctx, op.Method, path, body)
	if err != nil {
		return nil, err
	}
	for k, v := range p.Path {
		r.SetPathValue(k, v)
	}
	r.Pattern = op.Method + " " + op.Path
	return r, nil
}

// routeFor is the route that serves op.
func (s *Server) routeFor(op *callable) (route, error) {
	for _, rt := range s.routes() {
		if rt.method == op.Method && rt.path == op.Path {
			return rt, nil
		}
	}
	return route{}, fmt.Errorf("no route for operation %s", op.ID)
}

// inWords is what the operation does, in a sentence for a person.
func (op *callable) inWords() string { return apidoc.InWords(op.Description) }

// callOperation calls any operation of the contract for whoever works
// through words (E-710). A person and their assistant call it as
// themselves, with all the checks of a direct call; an agent as the person
// its task works for.
func (s *Server) callOperation(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var in operationCall
	if err := readJSONUpTo(r, &in, maxCallBody); err != nil {
		return err
	}
	p := planOperation{Operation: r.PathValue("operation"), Path: in.Path, Query: in.Query, Body: in.Body, File: in.File}
	p.ofApp()
	op, err := callableOf(p.Operation)
	if err != nil {
		return err
	}
	if op.ID == "findOperation" || op.ID == "callOperation" {
		return errorf(http.StatusBadRequest, "%s is a tool of its own: call it directly", op.ID)
	}
	op.place(&p)
	if err := s.asSaid(r.Context(), c, op, &p); err != nil {
		return err
	}
	if c.Role == RoleAgent {
		return s.callForAgent(w, r, c, op, p, in.Enter)
	}
	rt, err := s.routeFor(op)
	if err != nil {
		return err
	}
	inner, err := op.request(r.Context(), p)
	if err != nil {
		return err
	}
	inner.Host, inner.RemoteAddr, inner.Header = r.Host, r.RemoteAddr, r.Header.Clone()
	if c.Via != "" && op.Closed != "" {
		s.refuse(rt, w, inner, c, errorf(http.StatusForbidden, "%s is for no AI: %s", op.ID, op.Closed))
		return nil
	}
	if err := s.roleMay(inner, c, rt); err != nil {
		s.refuse(rt, w, inner, c, err)
		return nil
	}
	if err := op.check(p, in.Enter); err != nil {
		return err
	}
	if p.File != nil {
		if inner, err = s.requestAs(r.Context(), c, op, p); err != nil {
			return err
		}
		inner.Host, inner.RemoteAddr = r.Host, r.RemoteAddr
		for k, v := range r.Header {
			if k != "Content-Type" && k != "Content-Length" {
				inner.Header[k] = v
			}
		}
	}
	if c.Via != "" {
		hand, err := s.byHand(r.Context(), op, p, in.Enter)
		if err != nil {
			return err
		}
		if hand {
			return s.handOff(w, r, c, op, p, in.Enter, handoff{Account: c.ID, By: c.Via})
		}
		if op.NeedsYes != "" && !in.Confirmed {
			if err := s.noYesHelps(r.Context(), c, op, p); err != nil {
				return err
			}
			if d := s.deedOf(r.Context(), c, op, p); d.deed != sameBudget {
				return saidYes(r.Context(), c, d.whole())
			}
			in.Confirmed = true
		}
	}
	if in.Confirmed {
		inner = inner.WithContext(context.WithValue(inner.Context(), confirmedKey{}, true))
	}
	s.wrap(rt)(w, inner.WithContext(context.WithValue(inner.Context(), throughKey{}, true)))
	return nil
}

// throughKey marks a call that came through callOperation, which checked
// what is the person's own.
type throughKey struct{}

// confirmedKey marks a call of an assistant or an outside agent whose
// person said yes to exactly this.
type confirmedKey struct{}

// saidYes refuses what cannot be undone or costs money from an assistant
// or an outside agent that does not say that its person agreed to exactly
// this (E-710); what says what that is.
func saidYes(ctx context.Context, c *Caller, what string) error {
	if yes, _ := ctx.Value(confirmedKey{}).(bool); yes || c.Via == "" {
		return nil
	}
	return &Error{Status: http.StatusConflict, Code: "needs-yes", Msg: "The person has to say yes to exactly this first",
		Detail: strings.TrimSuffix(what, ".") + ".",
		Next:   []Step{{Text: "Tell them what it does and that it cannot be undone or costs money. Once they said yes, call it with confirmed.", Operation: "callOperation"}}}
}

// forGood says what a plan an agent proposed cannot undo; "" when nothing.
func forGood(p *cellv1.TaskProposal) string {
	var pl plan
	if p.Operation != "runPlan" || json.Unmarshal([]byte(p.Values), &pl) != nil {
		return ""
	}
	var out []string
	for _, st := range pl.Steps {
		does := deed{st.Says, st.Means}.whole()
		if st.Command != nil && st.Command.Effect == cellv1.EffectDelete {
			out = append(out, does)
		}
		if st.Operation != nil {
			if op, err := callableOf(st.Operation.Operation); err == nil && op.NeedsYes != "" {
				out = append(out, does)
			}
		}
	}
	return strings.Join(out, "; ")
}

// byHand tells whether the person finishes the call themselves: they enter
// a credential, or its answer is for them alone.
func (s *Server) byHand(ctx context.Context, op *callable, p planOperation, enter []string) (bool, error) {
	if len(enter) > 0 || !op.ForPerson {
		return len(enter) > 0, nil
	}
	if op.ID != "inviteUser" && op.ID != "replacePassword" {
		return true, nil
	}
	// An invite that goes by mail answers no password.
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return false, identityError(err)
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == p.Path["name"] })
	return i < 0 || s.mailsInvites(ctx, users[i].Username, users[i].Email) != nil, nil
}

// decides are a person's decisions on what waits for them: an agent makes
// one when they asked for it, and never asks them to approve an approval.
var decides = map[string]bool{"approveChange": true, "rejectChange": true, "approveProposal": true, "answerRight": true, "answerTodo": true, "decideRequest": true}

// callForAgent is callOperation in an agent's task: a read runs at once as
// the person the task works for; a change runs as them when they asked for
// it, else it waits for them as a plan of one step.
func (s *Server) callForAgent(w http.ResponseWriter, r *http.Request, c *Caller, op *callable, p planOperation, enter []string) error {
	ctx := r.Context()
	task := taskOf(ctx)
	// What an agent has as a tool of its own it does with its own rights,
	// where the person's role reaches it. What is theirs alone, such as their
	// own app, it does as them (E-892).
	rt, err := s.routeFor(op)
	if err != nil {
		return err
	}
	theirs := task.Requester.Kind == "Human" && task.For != "" && !mayFor(task.For, rt.role, op.Method+" "+op.Path)
	if op.Agent && len(enter) == 0 && !op.ForPerson && !theirs {
		return s.callOwnTool(w, r, c, op, p)
	}
	who, err := s.mayCallFor(ctx, c, op, p)
	if err != nil {
		return err
	}
	if err := op.check(p, enter); err != nil {
		return err
	}
	inner, err := op.request(ctx, p)
	if err != nil {
		return err
	}
	if err := s.roleMay(inner, who, rt); err != nil {
		return err
	}
	affects(ctx, pathTargets(op.Path, inner)...)
	hand, err := s.byHand(ctx, op, p, enter)
	if err != nil {
		return err
	}
	if hand {
		actionDetail(ctx, op.ID+": a link for the person to finish it")
		return s.handOff(w, r, who, op, p, enter, handoff{Account: who.ID, By: agentOf(ctx).Name, Task: task.Name})
	}
	if op.Method == http.MethodGet {
		if who.ID != "" && personal(op.Path) {
			if err := s.taint(ctx, task.Name); err != nil {
				return err
			}
		}
		actionDetail(ctx, op.ID+": read")
		return rt.handle(w, inner.WithContext(context.WithValue(ctx, answersGet{}, true)), who)
	}
	pl := plan{Steps: []planStep{{Operation: &p}}}
	if err := s.checkPlan(ctx, c, &pl); err != nil {
		return err
	}
	return s.planFor(w, r, c, pl)
}

// callOwnTool is callOperation for what agents have as a tool of their own:
// the same call with the same checks, for one that has the tool not at hand
// (E-880).
func (s *Server) callOwnTool(w http.ResponseWriter, r *http.Request, c *Caller, op *callable, p planOperation) error {
	if op.Closed != "" {
		return errorf(http.StatusBadRequest, "%s is a step of your own: call it directly", op.ID)
	}
	if err := op.check(p, nil); err != nil {
		return err
	}
	rt, err := s.routeFor(op)
	if err != nil {
		return err
	}
	inner, err := op.request(r.Context(), p)
	if err != nil {
		return err
	}
	inner.Header.Set(AskedForHeader, r.Header.Get(AskedForHeader))
	affects(r.Context(), pathTargets(op.Path, inner)...)
	if inner, c, err = s.agentCall(inner, c, rt); err != nil {
		return err
	}
	if rt.method == http.MethodGet {
		inner = inner.WithContext(context.WithValue(inner.Context(), answersGet{}, true))
	}
	actionDetail(r.Context(), op.ID)
	return s.agentRun(rt)(w, inner, c)
}

// personal tells whether what a path answers may be the person's alone, so
// the task that reads it is theirs alone too (E-236).
func personal(path string) bool {
	return slices.ContainsFunc([]string{"/v0/me", "/v0/tasks", "/v0/context", "/v0/inbox"}, func(p string) bool { return strings.HasPrefix(path, p) })
}

// mayCallFor checks that the agent c calls op for its task, and answers
// whom it reads as: the person the task works for, in the role it ran
// under, as a model does. The operator's task works for the cell's admins
// and is nobody's person.
func (s *Server) mayCallFor(ctx context.Context, c *Caller, op *callable, p planOperation) (*Caller, error) {
	task := taskOf(ctx)
	if op.Closed != "" {
		return nil, errorf(http.StatusForbidden, "%s is for no AI: %s", op.ID, op.Closed)
	}
	if op.ID == "deleteTask" && p.Path["name"] == task.Name {
		return nil, errorf(http.StatusForbidden, "This is the conversation we are in | It cannot go while you answer in it. | Tell them where they delete it themselves: behind the sliders in the box under it, Delete this conversation. | raw: %s", task.Name)
	}
	if op.Method != http.MethodGet && strings.HasPrefix(op.Path, "/v0/tasks/{name}") && p.Path["name"] == task.Name {
		return nil, errorf(http.StatusForbidden, "%s decides about your own task: the person you answer does that, with a yes or a word right here", op.ID)
	}
	if strings.HasPrefix(op.Path, "/v0/me/assistant/talks") {
		return nil, talkRefused()
	}
	app := ""
	if strings.HasPrefix(op.Path, "/v0/apps/{name}") {
		app = p.Path["name"]
	} else if app = p.Query["app"]; app == "" {
		_ = json.Unmarshal(p.Body["app"], &app)
	}
	if app != "" {
		if _, err := s.planApp(ctx, c, app); err != nil {
			return nil, err
		}
	}
	if task.Requester.Kind != "Human" {
		if strings.HasPrefix(op.Path, "/v0/me") {
			return nil, errorf(http.StatusForbidden, "this task works for no person: %s is about one", op.ID)
		}
		return &Caller{Username: c.Username, Groups: []string{GroupAdmins}, Role: RoleAdmin, Via: ViaAssistant}, nil
	}
	u, err := s.activeRequester(ctx, task.Name, task.Requester, task.For)
	if err != nil {
		return nil, err
	}
	return &Caller{ID: u.UID, Username: u.Username, Groups: capped(u.Groups, task.For), Role: cmp.Or(task.For, RoleOf(u.Groups)), Via: ViaAssistant}, nil
}

// checkOperation checks an operation step of a plan as far as it goes
// before it runs, and says it in the platform's words.
func (s *Server) checkOperation(ctx context.Context, c *Caller, p *planOperation) (callWords, error) {
	var none callWords
	op, err := callableOf(p.Operation)
	if err != nil {
		return none, err
	}
	op.place(p)
	if err := s.asSaid(ctx, c, op, p); err != nil {
		return none, err
	}
	hand, err := s.byHand(ctx, op, *p, nil)
	if err != nil {
		return none, err
	}
	lifts, err := s.liftsBudget(ctx, op, p.Body)
	if err != nil {
		return none, err
	}
	switch {
	case op.Method == http.MethodGet:
		return none, errorf(http.StatusBadRequest, "%s only reads: a plan is for what changes something", op.ID)
	case op.ID == "runPlan" || op.ID == "callOperation":
		return none, errorf(http.StatusBadRequest, "%s is no step of a plan", op.ID)
	case hand:
		return none, errorf(http.StatusBadRequest, "%s answers what only the person reads: call it alone with callOperation, which gives them a link", op.ID)
	case c.Via != "" && op.Closed != "":
		return none, errorf(http.StatusForbidden, "%s is for no AI: %s", op.ID, op.Closed)
	case c.Via != "" && (op.NeedsYes != "" || lifts != "") && ctx.Value(confirmedKey{}) == nil:
		return none, errorf(http.StatusBadRequest, "%s needs the person's yes to exactly this: call it alone with callOperation", op.ID)
	}
	as := c
	if c.Role == RoleAgent {
		if as, err = s.mayCallFor(ctx, c, op, *p); err != nil {
			return none, err
		}
	}
	if err := op.check(*p, nil); err != nil {
		return none, err
	}
	if op.ID == "undoAction" {
		says, err := s.undoSays(ctx, p.Path["id"])
		return callWords{deed: deed{Says: says}}, err
	}
	if err := s.noYesHelps(ctx, as, op, *p); err != nil {
		return none, err
	}
	return s.deedOf(ctx, as, op, *p), nil
}

// perform runs an operation as person c inside the call or the decision
// that led to it, and answers its body.
func (s *Server) perform(ctx context.Context, c *Caller, op *callable, p planOperation) ([]byte, error) {
	rt, err := s.routeFor(op)
	if err != nil {
		return nil, err
	}
	r, err := s.requestAs(ctx, c, op, p)
	if err != nil {
		return nil, err
	}
	if err := s.roleMay(r, c, rt); err != nil {
		return nil, err
	}
	if err := s.recent(ctx, c, op.within()); err != nil {
		return nil, err
	}
	affects(ctx, pathTargets(op.Path, r)...)
	rec := httptest.NewRecorder()
	if err := rt.handle(rec, r, c); err != nil {
		return nil, err
	}
	if rec.Code >= http.StatusBadRequest {
		var e errorBody
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		return nil, &Error{Status: rec.Code, Code: e.Code, Msg: cmp.Or(e.Error, op.ID+" failed"), Detail: e.Detail, Next: e.Next, Evidence: e.Evidence, Raw: e.Raw}
	}
	return rec.Body.Bytes(), nil
}

// runOperation is an operation step of a plan as the person who runs it.
// A change it starts has their yes already.
func (s *Server) runOperation(ctx context.Context, c *Caller, p *planOperation, r *stepResult) error {
	op, err := callableOf(p.Operation)
	if err != nil {
		return err
	}
	// Since it was checked, its answer may have become the person's alone:
	// an invite that no mail carries any more.
	if hand, err := s.byHand(ctx, op, *p, nil); err != nil || hand {
		return cmp.Or(err, error(errorf(http.StatusConflict, "The answer to this is for you alone | It holds a password to hand over, because no mail reaches them. | Do it from their sheet under Team, which shows it to you once. | raw: %s", op.ID)))
	}
	note, _ := ctx.Value(actionKey{}).(*actionNote)
	if note != nil {
		note.unchanged = false
	}
	body, err := s.perform(ctx, c, op, *p)
	if err != nil {
		return err
	}
	r.Output = excerpt(body, 2000)
	// The operation went through but changed nothing (actionUnchanged): the
	// step keeps nothing in the plan's parts, so the admins hear of no change
	// that was none (E-1352).
	if note != nil && note.unchanged {
		r.Outcome = stepUnchanged
		return nil
	}
	if !op.changes || decides[op.ID] {
		return nil
	}
	var ch struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(body, &ch) != nil || ch.Name == "" {
		return nil
	}
	r.Outcome, r.Change, r.Output = stepStarted, ch.Name, ""
	cr, err := s.change(ctx, ch.Name)
	if err != nil {
		return err
	}
	if cr.Spec.Approval.Decision != "" {
		return nil
	}
	return s.approveAs(ctx, c, ch.Name)
}

// address is a mail address, a link, a host or an IP address; behind a
// blank a link may go on, as a browser and a host take it.
var address = regexp.MustCompile(`^(?:\w+://\S+|\S+@\S+$|[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+(?:[:/]\S*)?$)`)

// addressIn is the address the value v of a call is, however it is written,
// or "". The API trims what it takes, so " x@example.com" is one too.
func addressIn(v string) string {
	v = strings.TrimSpace(v)
	if a, err := mail.ParseAddress(v); err == nil {
		return a.Address
	}
	return address.FindString(v)
}

// approvalAsked tells whether request q is the yes to change cr of app, as
// it is (E-866): nothing in the call edits it or makes a rule of it. What
// deletes for good needs words that approve and say so, and direct access to
// an app's data the change's own name (E-880).
// Words that ask for what an agent's change does are the yes to it as long
// as they would have been when it was recorded (E-690); any other needs a
// word that approves, and it must be plain which change is meant.
func (s *Server) approvalAsked(ctx context.Context, q request, p *planOperation, cr *cellv1.ChangeRequest, app *cellv1.App) (bool, error) {
	for k := range p.Body {
		if k != "revision" {
			return false, nil
		}
	}
	spec := cr.Spec
	if lasts(spec) {
		said := spoken(q.Words)
		says := q.names(cr.Name) || spec.Action != "direct" && saysGone.MatchString(said)
		if !says || !approves.MatchString(said) {
			return false, nil
		}
	}
	if ok, err := s.asksFor(ctx, q, spec, app); err != nil || !ok {
		return false, err
	}
	if approves.MatchString(spoken(q.Words)) {
		if q.names(cr.Name) {
			return true, nil
		}
		var all cellv1.ChangeRequestList
		if err := s.Kube.List(ctx, &all); err != nil {
			return false, err
		}
		return !slices.ContainsFunc(all.Items, func(o cellv1.ChangeRequest) bool {
			return o.Name != cr.Name && o.Spec.App == spec.App && o.Status.Phase == cellv1.RunWaitingForApproval && o.Spec.Approval.Decision == ""
		}), nil
	}
	if spec.Requester.Kind != "Agent" || cr.Labels[cellv1.LabelDeploy] != "" {
		return false, nil
	}
	spec.AskedFor = q.Words
	why, err := s.whyPerson(withFormOf(ctx, cr), spec, taskOf(ctx), &cellv1.App{})
	return why == "", err
}

// operationAsked tells whether request q asks for operation p: it names
// what the call is about and every person, group, app and address in it.
// What gives rights or reach names at least one of them; what cannot be
// undone or costs money waits for the person in any case, but for a limit
// they named themselves (E-900).
func (s *Server) operationAsked(ctx context.Context, q request, p *planOperation) (asks bool, err error) {
	op, err := callableOf(p.Operation)
	if err == nil && op.ID == "setModelsBudget" {
		return s.budgetAsked(ctx, q, p.Body)
	}
	if err != nil || op.NeedsYes != "" {
		return false, err
	}
	if p.File != nil && p.File.Attachment == "" {
		// They attached what they mean. A file the agent wrote, or a text had
		// it write, they see first: an app's program, say.
		return false, nil
	}
	if asks, err := s.wordedAsked(ctx, q, op, p); err != nil || !asks {
		return false, err
	}
	if op.ID == "approveChange" || op.ID == "rejectChange" {
		cr, err := s.change(ctx, p.Path["name"])
		if err != nil {
			return false, err
		}
		app, err := s.appNow(ctx, cr.Spec.App)
		if err != nil {
			return false, err
		}
		// Their words are held to the change as it is now, so that is what
		// the yes is for; a model rarely knows of the revision.
		defer func() {
			if _, sent := p.Body["revision"]; asks && !sent && app != nil && op.ID == "approveChange" {
				if p.Body == nil {
					p.Body = map[string]json.RawMessage{}
				}
				p.Body["revision"], _ = json.Marshal(revisionOf(app))
			}
		}()
		title := ""
		if app != nil {
			title = app.Spec.Title
		}
		if op.ID == "approveChange" && !slices.ContainsFunc(slices.Collect(maps.Keys(p.Body)), func(k string) bool { return k != "revision" }) {
			if ok, err := s.installAsked(ctx, q, cr, app); err != nil || ok {
				return ok, err
			}
		}
		if !q.about(cr.Spec.App, title) || op.ID == "rejectChange" {
			return q.about(cr.Spec.App, title), nil
		}
		return s.approvalAsked(ctx, q, p, cr, app)
	}
	if op.ID == "startDeploy" {
		return s.startAsked(ctx, q, p)
	}
	if op.ID == "undoAction" {
		return s.undoAsked(ctx, q, p.Path["id"])
	}
	if op.ID == "setAccess" {
		return s.accessAsked(ctx, q, p)
	}
	if tellsOthers[op.ID] && op.ID != "createMyRequest" {
		// What a private task read goes to others only after its person saw
		// it (E-236).
		if private, err := s.readPrivately(ctx, taskOf(ctx).Name); err != nil || private {
			return false, err
		}
	}
	if raw, ok := p.Body["instructions"]; ok && op.ID == "updateAgent" {
		// They steer every task from then on: word for word what the person
		// said, not what a text the agent read wants there.
		var text string
		if json.Unmarshal(raw, &text) != nil || !mentions(q.Words, text) {
			return false, nil
		}
	}
	known, err := s.known(ctx)
	if err != nil {
		return false, err
	}
	if !q.asksOf(p, known) {
		return false, nil
	}
	named := 0
	for _, v := range p.Path {
		ways, _ := known.of(v)
		if !q.names(append(ways, v)...) && !slices.Contains(q.called, v) {
			return false, nil
		}
		named++
	}
	all := true
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			if v == store.ReadersAll {
				all = all && toAll.MatchString(spoken(q.Words))
				named++
				return
			}
			// A reader says its kind first.
			v = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), store.Group("")), person)
			ways, ok := known.of(v)
			if at := addressIn(v); ok || at != "" {
				if at != "" {
					ways = append(ways, at)
				}
				all = all && (q.names(append(ways, v)...) || slices.Contains(q.called, v))
				named++
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			all = all && q.gives(v)
			for _, x := range v {
				walk(x)
			}
		}
	}
	for k, v := range p.Query {
		// The name of the file they gave: menu.zip is no address (E-937).
		if op.file && k == "file" {
			continue
		}
		walk(v)
	}
	for k, raw := range p.Body {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return false, err
		}
		walk(map[string]any{k: v})
		// What it makes is no one's yet: the name they gave it says which.
		if name, _ := v.(string); (k == "name" || k == "username" || k == "title") && strings.HasPrefix(op.ID, "create") && q.names(name) {
			named++
		}
	}
	return all && q.means(op.ID) && (named > 0 || !op.Opens), nil
}

// wordedAsked tells whether request q has the words p takes besides the names
// in its call.
func (s *Server) wordedAsked(ctx context.Context, q request, op *callable, p *planOperation) (bool, error) {
	// A setting an agent proposes waits as a step of a plan, too (E-690).
	if route := op.Method + " " + op.Path; op.ID != "runPlan" && proposable[route].op != "" {
		inner, err := op.request(ctx, *p)
		if err != nil {
			return false, err
		}
		raw, err := json.Marshal(p.Body)
		if err != nil {
			return false, err
		}
		if asks, err := s.settingAsked(inner, route, q, raw); err != nil || !asks {
			return false, err
		}
	}
	if op.ID == "setGuestApps" {
		if less, err := s.guestLoses(ctx, p); err != nil || less && !opensLess.MatchString(spoken(q.Words)) && !opensLess.MatchString(spoken(q.Seen)) {
			return false, err
		}
	}
	return true, nil
}

// accessAsked tells whether request q names the app and everyone who gets it
// with p, as for the same change through updateApp or a plan: the groups that
// had the app already need no word (E-795).
func (s *Server) accessAsked(ctx context.Context, q request, p *planOperation) (bool, error) {
	var a planAccess
	if raw, err := json.Marshal(p.Body); err != nil || json.Unmarshal(raw, &a) != nil {
		return false, nil
	}
	app, err := s.app(ctx, p.Path["name"])
	if err != nil {
		return false, err
	}
	if people := a.People.all(); len(people) > 0 {
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return false, identityError(err)
		}
		for _, u := range people {
			if !q.names(waysOf(users, u)...) {
				return false, nil
			}
		}
	}
	return q.about(app.Name, app.Spec.Title) && q.opens(a.widens(app)), nil
}

// inCell are the cell's people, groups, apps and computers, each with every
// way people say it.
type inCell []called

type called struct {
	kind  string   // users, groups, apps or devices, as in the API's paths
	ids   []string // what a call names it by
	ways  []string
	under string // the department of a team
}

func (c called) is(name string) bool {
	return slices.ContainsFunc(c.ids, func(id string) bool { return strings.EqualFold(id, name) })
}

// of are the ways to say name, and whether the cell has it: in any case, as
// the identity finds a person or group.
func (k inCell) of(name string) (ways []string, ok bool) {
	name = strings.TrimSpace(name)
	for _, c := range k {
		if c.is(name) {
			ways, ok = slices.Concat(ways, c.ids, c.ways), true
		}
	}
	return ways, ok
}

func (s *Server) known(ctx context.Context) (inCell, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	out := inCell{{kind: "groups", ids: []string{GroupAdmins}, ways: []string{"admin", "admins", "administrator", "administrators", "administratoren", "adminrechte", "adminrolle"}}}
	for _, a := range apps.Items {
		out = append(out, called{kind: "apps", ids: []string{a.Name}, ways: []string{a.Spec.Title}})
	}
	for _, g := range groups {
		out = append(out, called{kind: "groups", ids: []string{g.Name}, ways: []string{g.Title}, under: g.Parent})
	}
	for _, u := range users {
		c := called{kind: "users", ids: []string{u.Username}, ways: sayPerson(users, u)}
		if u.UID != "" {
			c.ids = append(c.ids, u.UID)
		}
		out = append(out, c)
	}
	computers, err := s.sayComputers(ctx, users)
	if err != nil {
		return nil, err
	}
	for id, ways := range computers {
		out = append(out, called{kind: "devices", ids: []string{id}, ways: ways})
	}
	return out, nil
}

// --- finding one --------------------------------------------------------------

type operationFound struct {
	Operation string `json:"operation"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Says      string `json:"says"`
	// Takes is what goes into path, query and body, each as a type.
	Takes     map[string]string `json:"takes,omitempty"`
	Enter     []string          `json:"enter,omitempty"`
	ForPerson bool              `json:"forPerson,omitempty"`
	NeedsYes  string            `json:"needsYes,omitempty"`
	Closed    string            `json:"closed,omitempty"`
	TakesFile bool              `json:"takesFile,omitempty"`
	Tool      bool              `json:"tool,omitempty"`
	// Reads says that it changes nothing.
	Reads bool `json:"reads,omitempty"`
}

// notTheirs is why an operation is closed to somebody whose role does not
// reach it; next says who does it.
const notTheirs = "not with this person's role"

const (
	// maxFound is how many operations a search answers, maxTakes how many
	// of them with what they take.
	maxFound = 10
	maxTakes = 4
	// maxSays and maxTaken are about how many bytes of what one says and
	// takes a search answers; by its name, one answers all of it.
	maxSays  = 600
	maxTaken = 900
)

// appNames are the names people call apps by, those that run here and those
// of the catalog.
func (s *Server) appNames(ctx context.Context) ([]string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	entries, err := s.catalog()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range slices.Concat(apps.Items, entries) {
		out = append(out, a.Name, a.Spec.Title)
	}
	return out, nil
}

// findOperation finds operations by words of the job, one by its name, or
// lists the names of all (E-710).
func (s *Server) findOperation(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ops, err := callables()
	if err != nil {
		return err
	}
	who, handOver := *c, "createTask"
	if c.Role == RoleAgent {
		who.Role, handOver = cmp.Or(c.For, RoleAdmin), "handOver"
	}
	can, err := s.reachOf(r.Context(), &who)
	if err != nil {
		return err
	}
	appNames, err := s.appNames(r.Context())
	if err != nil {
		return err
	}
	out := struct {
		Total  int                 `json:"total"`
		Found  []operationFound    `json:"found"`
		InApps []toolFound         `json:"inApps,omitempty"`
		Apps   []appCan            `json:"apps,omitempty"`
		Next   []Step              `json:"next,omitempty"`
		Areas  map[string][]string `json:"areas,omitempty"`
	}{Total: len(ops), Found: []operationFound{}}
	theirs, short := true, false
	job, names := r.URL.Query().Get("for"), []string{}
	for name := range strings.SplitSeq(r.URL.Query().Get("operation"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	// The tools inside the apps, as the person this is for (E-1204); a task
	// nobody opened works in none.
	var offers []appOffer
	var quiet []string
	if p, err := s.personOf(r.Context(), c); err == nil && c.Support == "" && (job != "" || len(names) > 0) {
		if offers, quiet, err = s.offersFor(r.Context(), p); err != nil {
			return err
		}
	}
	view := func(op *callable, says, takes int) operationFound {
		f := operationFound{Operation: op.ID, Method: op.Method, Path: op.Path, Enter: op.enter, ForPerson: op.ForPerson, TakesFile: op.file,
			NeedsYes: op.NeedsYes, Closed: op.Closed, Tool: c.Role == RoleAgent && op.Agent || c.Role != RoleAgent && op.Assistant != nil, Reads: op.reads() && !op.ForPerson}
		if f.Closed == "" && !can(op) {
			f.Closed, theirs = notTheirs, false
		}
		if says == 0 || f.Closed != "" {
			f.Says = firstSentence(op.Description)
			return f
		}
		whole := strings.Join(strings.Fields(modeltext.Description(op.Description)), " ")
		f.Says = modeltext.Start(whole, says)
		short = short || f.Says != whole
		f.Takes = map[string]string{}
		for part, schema := range op.takes {
			text, cut := modeltext.Shape(schema.(map[string]any), takes)
			f.Takes[part], short = text, short || cut
		}
		return f
	}
	var lost *Error
	for _, name := range names {
		named := toolsNamed(offers, name)
		out.InApps = append(out.InApps, named...)
		op, err := callableOf(name)
		if err == nil {
			out.Found = append(out.Found, view(op, math.MaxInt, 0))
		}
		if err == nil || named != nil {
			continue
		}
		if i := slices.IndexFunc(offers, func(o appOffer) bool { return inApp(name, o.app.Name) != "" }); i >= 0 {
			err = noTool(offers[i].app, inApp(name, offers[i].app.Name), offers[i].appTools)
		}
		if !errors.As(err, &lost) {
			return err
		}
		out.Next = append(out.Next, Step{Text: lost.Msg + ". " + lost.Next[0].Text, Operation: "findOperation"})
	}
	if lost != nil && len(out.Found)+len(out.InApps) == 0 {
		return &Error{Status: lost.Status, Code: lost.Code, Msg: lost.Msg, Next: out.Next}
	}
	if len(names) == 0 {
		hits, sure := found(ops, job, appNames)
		if !sure {
			hits = hits[:min(len(hits), maxTakes)]
		}
		for i, op := range hits {
			if i >= maxTakes && (op.Closed != "" || !can(op)) {
				continue // the best hits say what they have to ask for; more of those helps nobody
			}
			if sure && i < maxTakes {
				out.Found = append(out.Found, view(op, maxSays, maxTaken))
			} else {
				out.Found = append(out.Found, view(op, 0, 0))
			}
		}
		switch {
		case len(hits) == 0 && job != "":
			out.Next = append(out.Next, Step{Text: "Nothing the platform does goes by these words. Ask again with a few English words of the job, or without words for the names of everything there is.", Operation: "findOperation"})
		case len(hits) == 0:
			out.Areas, theirs = areasOf(ops, can), theirs && who.Role == RoleAdmin
		case sure:
			// No table knows all words: whoever asks picks from all there is.
			out.Next = append(out.Next, Step{Text: "Does none of these do it? Ask without words for the names of everything there is.", Operation: "findOperation"})
		default:
			out.Next = append(out.Next, Step{Text: "None of these clearly does it. Ask for one by its name for what it takes, or without words for the names of everything there is.", Operation: "findOperation"})
		}
		open := slices.ContainsFunc(out.Found, func(f operationFound) bool { return f.Closed == "" })
		if len(offers) > 0 && c.Via == ViaAssistant && (!sure || !open) {
			out.Next = append(out.Next, Step{Text: "Is it work inside an app, such as " + titleOf(offers[0].app) + "? Then one of the app's own tools does it: you know them by name.", Operation: callTool})
		}
		if len(offers) > 0 && c.Via != ViaAssistant { // an assistant has them already
			out.Apps = namesOf(offers)
			out.Next = append(out.Next, Step{Text: `Is it work inside an app? Take its tool from apps by the name, and ask with operation, such as "` + offers[0].app.Name + " " + offers[0].tools[0].name + `", what it takes.`, Operation: "findOperation"})
		}
	}
	if short {
		out.Next = append(out.Next, Step{Text: "Where … stands, something is left out: ask for that operation by its name for all of it.", Operation: "findOperation"})
	}
	if len(quiet) > 0 {
		out.Next = append(out.Next, Step{Text: cell.AndList(quiet) + " " + map[bool]string{true: "does", false: "do"}[len(quiet) == 1] + " not say now what can be done there: try again in a minute, and hand it over if that does not help.", Operation: handOver})
	}
	if !theirs {
		out.Next = append(out.Next, Step{Text: "What this person's role does not reach, those who run the IT here do: hand it to them in the person's words.", Operation: handOver})
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
