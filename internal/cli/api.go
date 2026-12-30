package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// contract is what the command needs of the cell's OpenAPI document. It comes
// from the cell itself, so every operation works here on the day it exists.
type contract struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas    map[string]schema `json:"schemas"`
		Parameters map[string]param  `json:"parameters"`
	} `json:"components"`
	all []*operation
}

type schema struct {
	Ref         string            `json:"$ref"`
	Type        any               `json:"type"`
	Description string            `json:"description"`
	Properties  map[string]schema `json:"properties"`
	Required    []string          `json:"required"`
	Enum        []any             `json:"enum"`
	AllOf       []schema          `json:"allOf"`
	Items       *schema           `json:"items"`
	Credential  bool              `json:"x-credential"`
}

type param struct {
	Ref         string `json:"$ref"`
	Name        string `json:"name"`
	In          string `json:"in"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Schema      schema `json:"schema"`
}

type operation struct {
	ID          string          `json:"operationId"`
	Summary     string          `json:"summary"`
	Description string          `json:"description"`
	Parameters  []param         `json:"parameters"`
	NeedsYes    json.RawMessage `json:"x-needs-yes"`
	Body        *struct {
		Required bool `json:"required"`
		Content  map[string]struct {
			Schema schema `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`

	method, path string
	takesBody    bool
}

var verbs = []string{"get", "post", "put", "patch", "delete"}

func (c *client) contract(ctx context.Context) (*contract, error) {
	path := strings.TrimSuffix(c.cachePath(), ".json") + ".api.json"
	kept, _ := os.ReadFile(path)
	tag, body, _ := strings.Cut(string(kept), "\n")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/openapi.json", nil)
	if err != nil {
		return nil, err
	}
	if body != "" {
		req.Header.Set("If-None-Match", tag)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, c.unreachable(err)
	}
	if resp.StatusCode >= 400 {
		return nil, refusal(resp)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNotModified {
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, c.unreachable(err)
		}
		body = string(b)
		if t := resp.Header.Get("ETag"); t != "" {
			_ = writePrivate(path, []byte(t+"\n"+body))
		}
	}
	var doc contract
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	for p, ms := range doc.Paths {
		for m, raw := range ms {
			if !slices.Contains(verbs, m) {
				continue
			}
			op := &operation{method: strings.ToUpper(m), path: p}
			if err := json.Unmarshal(raw, op); err != nil {
				return nil, err
			}
			if common, ok := ms["parameters"]; ok {
				var more []param
				if err := json.Unmarshal(common, &more); err != nil {
					return nil, err
				}
				op.Parameters = append(more, op.Parameters...)
			}
			for i, x := range op.Parameters {
				if x.Ref != "" {
					op.Parameters[i] = doc.Components.Parameters[filepath.Base(x.Ref)]
				}
			}
			op.takesBody = op.Body != nil
			doc.all = append(doc.all, op)
		}
	}
	slices.SortFunc(doc.all, func(x, y *operation) int { return cmp.Compare(x.ID, y.ID) })
	return &doc, nil
}

func (d *contract) byID(id string) *operation {
	for _, o := range d.all {
		if o.ID == id {
			return o
		}
	}
	return nil
}

// byPath finds what answers a path; one said in full goes before {name}.
func (d *contract) byPath(method, path string) *operation {
	have := strings.Split(strings.Trim(path, "/"), "/")
	var best *operation
	most := -1
	for _, o := range d.all {
		want := strings.Split(strings.Trim(o.path, "/"), "/")
		if o.method != method || len(want) != len(have) {
			continue
		}
		same, fits := 0, true
		for i := range want {
			if want[i] == have[i] {
				same++
			} else if !strings.HasPrefix(want[i], "{") {
				fits = false
			}
		}
		if fits && same > most {
			best, most = o, same
		}
	}
	return best
}

// fields are a body's, with what it is made of put together.
func (d *contract) fields(s schema) (map[string]schema, []string) {
	out, need := map[string]schema{}, []string{}
	if s.Ref != "" {
		return d.fields(d.Components.Schemas[filepath.Base(s.Ref)])
	}
	for _, x := range s.AllOf {
		f, n := d.fields(x)
		for k, v := range f {
			out[k] = v
		}
		need = append(need, n...)
	}
	for k, v := range s.Properties {
		out[k] = v
	}
	return out, append(need, s.Required...)
}

func (d *contract) kind(s schema) string {
	if s.Ref != "" {
		return d.kind(d.Components.Schemas[filepath.Base(s.Ref)])
	}
	switch t := s.Type.(type) {
	case string:
		return t
	case []any:
		for _, x := range t {
			if x != "null" {
				return fmt.Sprint(x)
			}
		}
	}
	if len(s.Enum) > 0 {
		return "string"
	}
	return "object"
}

// apiCmd calls any operation: what no command of its own does yet.
func (a *app) apiCmd() *cobra.Command {
	var method, input, out string
	c := &cobra.Command{Use: "api <operation|path> [name=value]...", Short: say("Call any operation of the API"), Args: cobra.ArbitraryArgs,
		Long:    say("Everything the platform can do, also what has no command of its own.\nname=value goes where the operation wants it: into the address or the body. Lists and objects are JSON."),
		Example: Name + " api find \"stolen laptop\"\n" + Name + " api show createUser\n" + Name + " api getApp name=nextcloud\n" + Name + " api /v0/apps --jq '.[].name'\n" + Name + " api createUser --input person.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			ctx := cmd.Context()
			c, err := a.connect(ctx)
			if err != nil {
				return err
			}
			doc, err := c.contract(ctx)
			if err != nil {
				return err
			}
			var body map[string]any
			var file []byte
			if input != "" {
				if file, err = a.read(input); err != nil {
					return err
				}
			}
			op, method, path, query, err := pickOperation(doc, method, args[0], file != nil)
			if err != nil {
				return err
			}
			var fields map[string]schema
			kind := ""
			if op.Body != nil {
				for k, x := range op.Body.Content {
					if kind == "" || k == "application/json" {
						kind = k
						fields, _ = doc.fields(x.Schema)
					}
				}
			}
			if file != nil && kind == "application/json" {
				if err := json.Unmarshal(file, &body); err != nil {
					return &failure{code: exitUsage, Title: say("%s holds no JSON object", input), Raw: err.Error()}
				}
			}
			if path, body, err = given(doc, op, fields, args[1:], path, query, body); err != nil {
				return err
			}
			if i := strings.Index(path, "{"); i >= 0 {
				return missing(cmd, path[i+1:i+strings.Index(path[i:], "}")])
			}
			if yes := strings.Trim(string(op.NeedsYes), `"`); yes != "" && yes != "null" && yes != "false" {
				if err := a.sure(say("Do %s?", op.ID), firstSentence(op.Description)); err != nil {
					return err
				}
			}
			var send any
			switch {
			case kind == "" || method == http.MethodGet:
			case kind != "application/json":
				send = strings.NewReader(string(file))
			case body != nil:
				send = body
			case op.Body.Required:
				send = map[string]any{}
			}
			if len(query) > 0 {
				path += "?" + query.Encode()
			}
			resp, err := c.send(ctx, method, path, send, kind)
			if err != nil {
				return err
			}
			defer func() { _ = resp.Body.Close() }()
			return a.apiAnswer(c, resp, out)
		}}
	c.Flags().StringVarP(&method, "method", "X", "", say("GET, POST, PUT, PATCH or DELETE, with a path"))
	c.Flags().StringVar(&input, "input", "", say("The body as a `file`; - reads the input"))
	c.Flags().StringVarP(&out, "output", "o", "", say("Write the answer into this `file`"))
	c.AddCommand(ops(a.apiFindCmd(), "findOperation"), a.apiShowCmd())
	return c
}

// pickOperation is the operation called by its name or by an address.
func pickOperation(doc *contract, method, what string, sends bool) (*operation, string, string, url.Values, error) {
	if !strings.HasPrefix(what, "/") {
		if op := doc.byID(what); op != nil {
			return op, op.method, op.path, url.Values{}, nil
		}
		var names []string
		for _, o := range doc.all {
			names = append(names, o.ID)
		}
		f := noSuch(say("The API has no operation %s", quote(what)), what, names, Name+" api find <"+say("words")+">")
		f.code = exitUsage
		return nil, "", "", nil, f
	}
	if method == "" {
		method = http.MethodGet
		if sends {
			method = http.MethodPost
		}
	}
	method = strings.ToUpper(method)
	u, err := url.Parse(what)
	if err != nil {
		return nil, "", "", nil, &failure{code: exitUsage, Title: say("%s is no address of the API", quote(what))}
	}
	op := doc.byPath(method, u.EscapedPath())
	if op == nil {
		return nil, "", "", nil, &failure{code: exitUsage, Title: say("The API has no %s", method+" "+u.EscapedPath()), Next: []step{{Command: Name + " api find <" + say("words") + ">"}}}
	}
	return op, method, u.EscapedPath(), u.Query(), nil
}

// given puts each name=value where the operation wants it.
func given(doc *contract, op *operation, fields map[string]schema, pairs []string, path string, query url.Values, body map[string]any) (string, map[string]any, error) {
	for _, pair := range pairs {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			return "", nil, &failure{code: exitUsage, Title: say("%s is no name=value", quote(pair))}
		}
		if i := slices.IndexFunc(op.Parameters, func(p param) bool { return p.Name == k && p.In != "header" }); i >= 0 {
			if op.Parameters[i].In == "path" {
				path = strings.ReplaceAll(path, "{"+k+"}", at("{x}", v))
			} else {
				query.Add(k, v)
			}
			continue
		}
		f, known := fields[k]
		if !known {
			return "", nil, &failure{code: exitUsage, Title: say("%s takes no %s", op.ID, quote(k)), Next: []step{{Command: Name + " api show " + op.ID}}}
		}
		if f.Credential {
			return "", nil, &failure{code: exitUsage, Title: say("%s is secret and would stay in the history of your shell", k), Next: []step{{Text: say("Give it in a file or through the input:"), Command: "--input -"}}}
		}
		var x any = v
		if t := doc.kind(f); t != "string" {
			if err := json.Unmarshal([]byte(v), &x); err != nil {
				if t != "array" || strings.HasPrefix(v, "[") {
					return "", nil, &failure{code: exitUsage, Title: say("%s has to be JSON: %s", k, t)}
				}
				x = strings.Split(v, ",")
			}
		}
		if body == nil {
			body = map[string]any{}
		}
		body[k] = x
	}
	return path, body, nil
}

// apiAnswer gives on what the API said: JSON, a text, or a file.
func (a *app) apiAnswer(c *client, resp *http.Response, out string) error {
	if out != "" {
		f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, resp.Body)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		return a.own(map[string]string{"file": out}, func() error { return nil })
	}
	if kind := resp.Header.Get("Content-Type"); kind != "" && !strings.Contains(kind, "json") {
		if !a.json {
			err := a.pour(resp.Body)
			return err
		}
		if !strings.HasPrefix(kind, "text/") {
			return &failure{code: exitUsage, Title: say("This answer is a file"), Detail: say("Add -o and where it goes.")}
		}
		text, err := io.ReadAll(resp.Body)
		if err != nil {
			return c.unreachable(err)
		}
		return a.own(map[string]string{"text": string(text)}, nil)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return c.unreachable(err)
	}
	if len(raw) == 0 {
		return a.own(nil, func() error { return nil })
	}
	a.json = true
	return a.answer(raw, nil)
}

func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}

func (a *app) apiFindCmd() *cobra.Command {
	return &cobra.Command{Use: "find <words>...", Short: say("Find the operation for a job, in your own words"), Args: cobra.ArbitraryArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return missing(cmd, say("words"))
		}
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var got struct {
			Found []struct {
				Operation string `json:"operation"`
				Says      string `json:"says"`
			} `json:"found"`
		}
		raw, err := c.get(cmd.Context(), with("/v0/operations", "for", strings.Join(args, " ")), &got)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			if len(got.Found) == 0 {
				a.tell("%s", say("Nothing found. Try fewer words, or English ones."))
				return nil
			}
			var rows [][]cell
			for _, f := range got.Found {
				rows = append(rows, []cell{sty(hue, f.Operation), txt(firstSentence(f.Says))})
			}
			a.table([]string{say("OPERATION"), say("WHAT IT DOES")}, rows)
			a.hint(Name + " api show " + got.Found[0].Operation)
			return nil
		})
	}}
}

func (a *app) apiShowCmd() *cobra.Command {
	return &cobra.Command{Use: "show <operation>", Short: say("What an operation takes"), Args: takes(1), RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return missing(cmd, say("operation"))
		}
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		doc, err := c.contract(cmd.Context())
		if err != nil {
			return err
		}
		op := doc.byID(args[0])
		if op == nil {
			var names []string
			for _, o := range doc.all {
				names = append(names, o.ID)
			}
			return noSuch(say("The API has no operation %s", quote(args[0])), args[0], names, Name+" api find <"+say("words")+">")
		}
		type field struct {
			Name     string `json:"name"`
			In       string `json:"in"`
			Type     string `json:"type"`
			Required bool   `json:"required"`
			Secret   bool   `json:"secret,omitempty"`
			Values   []any  `json:"values,omitempty"`
			Says     string `json:"description,omitempty"`
		}
		var takes []field
		add := func(name, in string, need bool, s schema, says string) {
			if s.Ref != "" {
				says = cmp.Or(says, doc.Components.Schemas[filepath.Base(s.Ref)].Description)
				s.Enum = doc.Components.Schemas[filepath.Base(s.Ref)].Enum
			}
			takes = append(takes, field{name, in, doc.kind(s), need, s.Credential, s.Enum, strings.Join(strings.Fields(cmp.Or(says, s.Description)), " ")})
		}
		for _, p := range op.Parameters {
			if p.In != "header" {
				add(p.Name, p.In, p.Required, p.Schema, p.Description)
			}
		}
		if op.Body != nil {
			for _, x := range op.Body.Content {
				fs, need := doc.fields(x.Schema)
				var names []string
				for k := range fs {
					names = append(names, k)
				}
				slices.SortFunc(names, func(x, y string) int {
					if n, m := slices.Contains(need, x), slices.Contains(need, y); n != m {
						if n {
							return -1
						}
						return 1
					}
					return cmp.Compare(x, y)
				})
				for _, k := range names {
					add(k, "body", slices.Contains(need, k), fs[k], "")
				}
				break
			}
		}
		raw, err := json.Marshal(map[string]any{"operation": op.ID, "method": op.method, "path": op.path, "description": op.Description, "takes": takes})
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			a.tellOut("%s  %s\n\n%s\n", a.paint(bold, op.ID), a.paint(dim, op.method+" "+op.path), wrap(strings.Join(strings.Fields(op.Description), " "), a.lineWidth()))
			var rows [][]cell
			for _, f := range takes {
				t := f.Type
				if len(f.Values) > 0 {
					t = strings.Trim(strings.ReplaceAll(fmt.Sprint(f.Values), " ", "|"), "[]")
				}
				need := ""
				if f.Required {
					need = say("needed")
				}
				rows = append(rows, []cell{sty(hue, f.Name), txt(t), sty(care, need), sty(dim, f.Says)})
			}
			if len(rows) > 0 {
				a.table([]string{say("NAME"), say("KIND"), "", ""}, rows)
			}
			return nil
		})
	}}
}
