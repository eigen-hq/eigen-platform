package v1alpha1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Calls inside an app that an admin lets run by themselves (E-608): the
// call they approved, every part pinned but the places they opened, as a
// CommandRule is for a command (E-531).

// AppCall is one call inside an app as a person (E-535): of its own API
// (method, path with its query, headers, body) or of one of its MCP tools
// (tool, arguments). Only one that may change is ever kept: reads apply
// themselves anyway, and a DELETE is never learned.
// +kubebuilder:validation:XValidation:rule="has(self.tool) != has(self.method)",message="a call is of the app's API (method and path) or of one of its tools (tool)"
// +kubebuilder:validation:XValidation:rule="has(self.method) == has(self.path)",message="a call of the app's API has a method and a path"
// +kubebuilder:validation:XValidation:rule="!has(self.tool) || !has(self.headers) && !has(self.body)",message="a tool takes arguments, not headers or a body"
// +kubebuilder:validation:XValidation:rule="has(self.tool) || !has(self.arguments)",message="only a tool takes arguments"
type AppCall struct {
	// +kubebuilder:validation:Enum=POST;PUT;PATCH
	// +optional
	Method string `json:"method,omitempty"`
	// Path is the app's own path with its query.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Path string `json:"path,omitempty"`
	// +kubebuilder:validation:MaxProperties=8
	// +optional
	Headers map[string]string `json:"headers,omitempty"`
	// Body is the call's JSON body as text; a JSON string is sent as it is.
	// +kubebuilder:validation:MaxLength=8192
	// +optional
	Body string `json:"body,omitempty"`
	// Tool is one of the app's MCP tools.
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_.-]{1,128}$`
	// +optional
	Tool string `json:"tool,omitempty"`
	// Arguments are the tool's, as a JSON object in text.
	// +kubebuilder:validation:MaxLength=8192
	// +optional
	Arguments string `json:"arguments,omitempty"`
}

// openValue tells whether an open place of a call may take v: a word, a name
// or an id of up to 200 characters, never a path, a query, a link or markup.
// Written out, as the regular expression with every script's letters took 4 MB
// in each program that knows apps (E-992).
func openValue(v string) bool {
	n := 0
	for _, r := range v {
		plain := unicode.IsLetter(r) || unicode.IsNumber(r)
		if n++; n > 200 || !plain && (n == 1 || !strings.ContainsRune(" ._@:+=,-", r)) {
			return false
		}
	}
	return n > 0
}

// openNumber is what an open number may take: a whole number, an id.
var openNumber = regexp.MustCompile(`^[0-9]{1,15}$`)

// callParts is a call taken apart: what a rule pins whole (shape: the
// method or tool, the path's length, the query's keys, the headers, the
// structure of the body or arguments) and each place a rule may open,
// with its value as JSON decodes it (string, json.Number, bool, nil).
type callParts struct {
	shape  string
	places []string
	values map[string]any
}

// pointer escapes a JSON object key for a place (RFC 6901).
var pointer = strings.NewReplacer("~", "~0", "/", "~1")

func partsOf(c AppCall) (callParts, error) {
	p := callParts{values: map[string]any{}}
	put := func(place string, v any) {
		p.places = append(p.places, place)
		p.values[place] = v
	}
	var shape bytes.Buffer
	if c.Tool != "" {
		shape.WriteString("tool " + c.Tool + "\n")
	} else {
		path, query, _ := strings.Cut(c.Path, "?")
		segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
		fmt.Fprintf(&shape, "%s %d\n", c.Method, len(segs))
		for i, s := range segs {
			put("path/"+strconv.Itoa(i), s)
		}
		q, err := url.ParseQuery(query)
		if err != nil {
			return p, err
		}
		for _, k := range slices.Sorted(maps.Keys(q)) {
			fmt.Fprintf(&shape, "query %q %d\n", k, len(q[k]))
			if len(q[k]) == 1 {
				put("query/"+pointer.Replace(k), q[k][0])
				continue
			}
			for i, v := range q[k] {
				put("query/"+pointer.Replace(k)+"/"+strconv.Itoa(i), v)
			}
		}
		h := map[string]string{}
		for k, v := range c.Headers {
			h[strings.ToLower(k)] = v
		}
		b, err := json.Marshal(h)
		if err != nil {
			return p, err
		}
		shape.Write(b)
		shape.WriteByte('\n')
	}
	for _, part := range []struct{ name, text string }{{"body", c.Body}, {"arguments", c.Arguments}} {
		if part.text == "" {
			continue
		}
		// What the checker reads must be what the app reads: with a key
		// twice the two may read different values (E-614).
		if k := DuplicateKey(part.text); k != "" {
			return p, fmt.Errorf("%s: the key %s comes twice", part.name, k)
		}
		dec := json.NewDecoder(strings.NewReader(part.text))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return p, fmt.Errorf("%s: %w", part.name, err)
		}
		skel := walk(v, part.name, put)
		b, err := json.Marshal(skel)
		if err != nil {
			return p, err
		}
		shape.WriteString(part.name + " ")
		shape.Write(b)
		shape.WriteByte('\n')
	}
	p.shape = shape.String()
	return p, nil
}

// walk puts each scalar of v as a place under at and returns v's
// structure, its scalars as their kind.
func walk(v any, at string, put func(string, any)) any {
	switch x := v.(type) {
	case map[string]any:
		skel := map[string]any{}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			skel[k] = walk(x[k], at+"/"+pointer.Replace(k), put)
		}
		return skel
	case []any:
		skel := make([]any, len(x))
		for i, e := range x {
			skel[i] = walk(e, at+"/"+strconv.Itoa(i), put)
		}
		return skel
	}
	put(at, v)
	return fmt.Sprintf("%T", v)
}

// fits tells whether got may stand in an open place that held want: a
// plain value of the same kind.
func fits(want, got any) bool {
	switch want.(type) {
	case string:
		s, ok := got.(string)
		return ok && openValue(s)
	case json.Number:
		n, ok := got.(json.Number)
		return ok && openNumber.MatchString(string(n))
	}
	return false
}

// Openable are the places of c an admin's yes may open in a rule: each
// segment of its path, value of its query and field of its body or
// arguments that holds a plain value or a whole number. A body sent as
// text is one payload and stays whole. With template, the path of the
// operation the app's description gives the call (/users/{id}/enable),
// only the segments it names as parameters open: every run then reaches
// the same operation (E-614).
func (c AppCall) Openable(template string) []string {
	p, err := partsOf(c)
	if err != nil {
		return nil
	}
	params, _ := PathParams(template, c.Path)
	out := []string{}
	for _, place := range p.places {
		if place == "body" || !fits(p.values[place], p.values[place]) {
			continue
		}
		if i, ok := strings.CutPrefix(place, "path/"); ok && template != "" {
			if n, _ := strconv.Atoi(i); !slices.Contains(params, n) {
				continue
			}
		}
		out = append(out, place)
	}
	return out
}

// PathParams matches path, its query left aside, to template, the path of
// an operation in an app's API description: the indexes of the segments
// the template names as parameters, and whether the path is one of it.
func PathParams(template, path string) ([]int, bool) {
	if template == "" {
		return nil, false
	}
	path, _, _ = strings.Cut(path, "?")
	want := strings.Split(strings.TrimPrefix(template, "/"), "/")
	got := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(want) != len(got) {
		return nil, false
	}
	var params []int
	for i, w := range want {
		switch {
		case strings.Contains(w, "{"):
			if got[i] == "" {
				return nil, false
			}
			params = append(params, i)
		case w != got[i]:
			return nil, false
		}
	}
	return params, true
}

// Rule is the rule an admin's yes on call c makes with the places they
// opened: every other part stays as approved (E-608). Effect is always
// change: what a call does only the app knows, and one that only reads
// applies itself anyway. Template is as for Openable.
func (c AppCall) Rule(places []string, template string) (CommandRule, bool) {
	can := c.Openable(template)
	if can == nil || slices.ContainsFunc(places, func(p string) bool { return !slices.Contains(can, p) }) {
		return CommandRule{}, false
	}
	places = slices.Compact(slices.Sorted(slices.Values(places)))
	if len(places) == 0 {
		places = nil
	}
	call := c
	return CommandRule{Call: &call, Places: places, Effect: EffectChange}, true
}

// MatchesCall tells whether c is a call like the rule's: the same shape,
// each place as approved, an open one any plain value of the same kind.
func (r CommandRule) MatchesCall(c AppCall) bool {
	if r.Call == nil {
		return false
	}
	want, err1 := partsOf(*r.Call)
	got, err2 := partsOf(c)
	if err1 != nil || err2 != nil || want.shape != got.shape {
		return false
	}
	for _, place := range want.places {
		if slices.Contains(r.Places, place) {
			if !fits(want.values[place], got.values[place]) {
				return false
			}
		} else if !reflect.DeepEqual(want.values[place], got.values[place]) {
			return false
		}
	}
	return true
}

// Differs are the places where o holds another value than c, when o is a
// call of the same shape (E-614: a plan's alike steps); false when not.
func (c AppCall) Differs(o AppCall) ([]string, bool) {
	a, err1 := partsOf(c)
	b, err2 := partsOf(o)
	if err1 != nil || err2 != nil || a.shape != b.shape {
		return nil, false
	}
	var out []string
	for _, place := range a.places {
		if !reflect.DeepEqual(a.values[place], b.values[place]) {
			out = append(out, place)
		}
	}
	return out, true
}

// CallRule is the app's rule an agent's call runs by, if any (E-608).
func (s *AppSpec) CallRule(c AppCall) (CommandRule, bool) {
	i := slices.IndexFunc(s.CommandRules, func(r CommandRule) bool { return r.MatchesCall(c) })
	if i < 0 {
		return CommandRule{}, false
	}
	return s.CommandRules[i], true
}

// like is c as a person reads it, <any> in each open place.
func (c AppCall) like(open []string) string {
	isOpen := func(place string) bool { return slices.Contains(open, place) }
	var b strings.Builder
	if c.Tool != "" {
		b.WriteString("the tool " + c.Tool)
	} else {
		path, query, _ := strings.Cut(c.Path, "?")
		segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
		for i := range segs {
			if isOpen("path/" + strconv.Itoa(i)) {
				segs[i] = "<any>"
			}
		}
		b.WriteString(c.Method + " /" + strings.Join(segs, "/"))
		if query != "" {
			pairs := strings.Split(query, "&")
			for i, kv := range pairs {
				k, _, _ := strings.Cut(kv, "=")
				if key, err := url.QueryUnescape(k); err == nil && isOpen("query/"+pointer.Replace(key)) {
					pairs[i] = k + "=<any>"
				}
			}
			b.WriteString("?" + strings.Join(pairs, "&"))
		}
	}
	for _, part := range []struct{ name, text string }{{"body", c.Body}, {"arguments", c.Arguments}} {
		if part.text == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(part.text))
		dec.UseNumber()
		var v any
		if dec.Decode(&v) != nil {
			b.WriteString(" with " + part.text)
			continue
		}
		v = openIn(v, part.name, isOpen)
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		if enc.Encode(v) == nil {
			b.WriteString(" with " + strings.TrimSpace(out.String()))
		}
	}
	return b.String()
}

// openIn is v with <any> in each open place under at.
func openIn(v any, at string, open func(string) bool) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = openIn(e, at+"/"+pointer.Replace(k), open)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = openIn(e, at+"/"+strconv.Itoa(i), open)
		}
		return x
	}
	if open(at) {
		return "<any>"
	}
	return v
}

// mailAddress is a value an app may write to.
var mailAddress = regexp.MustCompile(`[^@\s]+@[^@\s]+\.[\p{L}]{2,}`)

// Never says why calls like c are never learned from the call alone, ""
// when nothing in it says so (E-614): a DELETE, which a backup brings back
// only with the whole app; a body that does not read as JSON or has a key
// twice; a link or a mail address among its values, which reach outside
// the cell. What its method and the app's description of it say decides
// the rest (internal/api, learnable).
func (c AppCall) Never() string {
	if c.Method == "DELETE" {
		return "it deletes (DELETE), and a backup brings that back only with the whole app"
	}
	p, err := partsOf(c)
	if err != nil {
		return "it does not read as JSON with each key once (" + err.Error() + ")"
	}
	for _, place := range p.places {
		s, ok := p.values[place].(string)
		if !ok {
			continue
		}
		switch {
		case strings.Contains(s, "://"):
			return fmt.Sprintf("it names a place outside the cell (%s)", s)
		case mailAddress.MatchString(s):
			return fmt.Sprintf("it names a mail address (%s), which the app may write to", s)
		}
	}
	return ""
}

// DuplicateKey is the first key that comes twice in one object of the
// JSON text, as a pointer (/user/name), or "" when none does or the text
// is not JSON.
func DuplicateKey(text string) string {
	dec := json.NewDecoder(strings.NewReader(text))
	var walk func(at string) (string, bool)
	walk = func(at string) (string, bool) {
		t, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for dec.More() {
				k, err := dec.Token()
				key, ok := k.(string)
				if err != nil || !ok {
					return "", false
				}
				if seen[key] {
					return at + "/" + pointer.Replace(key), true
				}
				seen[key] = true
				if dup, ok := walk(at + "/" + pointer.Replace(key)); dup != "" || !ok {
					return dup, ok
				}
			}
			_, err = dec.Token()
			return "", err == nil
		case json.Delim('['):
			for i := 0; dec.More(); i++ {
				if dup, ok := walk(at + "/" + strconv.Itoa(i)); dup != "" || !ok {
					return dup, ok
				}
			}
			_, err = dec.Token()
			return "", err == nil
		}
		return "", true
	}
	dup, _ := walk("")
	return dup
}

// CallOutcome is how a call a rule let run by itself went (E-608): the
// app's HTTP status, 200 for a tool that ran, and why it failed, "" when
// it worked. NotSent says it never went (E-618): nothing changed.
type CallOutcome struct {
	Status  int    `json:"status,omitempty"`
	Failure string `json:"failure,omitempty" said:"platform"`
	NotSent bool   `json:"notSent,omitempty"`
}
