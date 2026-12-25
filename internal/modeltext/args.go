package modeltext

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Args is args with what a model wrote in another form than schema takes put
// right, at every depth, where only one thing can be meant: a list or object
// written as text, a list's only item without the list, a whole number or
// true and false in quotes, null for a field that takes none or that there is
// none of, which says that it is left out (E-937, E-1213), and the words to
// look for under another of their names (E-1215). Everything else stays as
// sent, for whoever takes it to judge: "1.200" is one thing in English and another in
// German, and a number for a postal code has lost its zero.
func Args(schema map[string]any, args json.RawMessage) json.RawMessage {
	v, err := decode(args)
	if err != nil {
		return args
	}
	v, mended := mend(schema, v)
	if !mended {
		return args
	}
	out, err := json.Marshal(v)
	if err != nil {
		return args
	}
	return out
}

// Words are the names tools give the words they look for, the usual first.
var Words = []string{"query", "q", "text", "words", "search", "term", "keywords"}

// wordsNamed is what schema calls the words to look for, where in has them
// under name, which it does not know; "" when it is not sure.
func wordsNamed(props map[string]any, in map[string]any, name string) string {
	if !slices.Contains(Words, name) {
		return ""
	}
	of := ""
	for _, w := range Words {
		p, _ := props[w].(map[string]any)
		if p == nil {
			continue
		}
		if _, given := in[w]; given || of != "" || !slices.Contains(Kinds(p), "string") {
			return ""
		}
		of = w
	}
	return of
}

func decode(raw json.RawMessage) (v any, err error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return v, dec.Decode(&v)
}

func mend(schema map[string]any, v any) (_ any, mended bool) {
	if takes := Kinds(schema); len(takes) == 1 {
		v, mended = as(takes[0], schema, v)
	}
	switch in := v.(type) {
	case []any:
		items, _ := schema["items"].(map[string]any)
		for i := range in {
			if one, ok := mend(items, in[i]); ok {
				in[i], mended = one, true
			}
		}
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, name := range slices.Collect(maps.Keys(in)) {
			has := in[name]
			p, _ := props[name].(map[string]any)
			if as := wordsNamed(props, in, name); p == nil && as != "" {
				delete(in, name)
				in[as], name, mended = has, as, true
				p, _ = props[name].(map[string]any)
			}
			takes := Kinds(p)
			none := p == nil && schema["additionalProperties"] == false || takes != nil && !slices.Contains(takes, "null")
			if has == nil && none && !slices.Contains(required, any(name)) {
				delete(in, name)
				mended = true
			} else if one, ok := mend(p, has); ok {
				in[name], mended = one, true
			}
		}
	}
	return v, mended
}

// digits are a number in quotes that is the same in every language.
var digits = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// as is v as the kind schema takes, if v is that in another form.
func as(kind string, schema map[string]any, v any) (_ any, mended bool) {
	s, text := v.(string)
	if !text {
		if _, ok := v.(map[string]any); ok && kind == "array" {
			return []any{v}, true
		}
		return v, false
	}
	s = strings.TrimSpace(s)
	switch kind {
	case "array", "object":
		if s == "" {
			return map[string]any{"array": []any{}, "object": map[string]any{}}[kind], true
		}
		if in, err := decode(json.RawMessage(s)); err == nil && kindOf(in) == kind {
			return in, true
		}
		if items, _ := schema["items"].(map[string]any); kind == "array" && items["type"] == "string" {
			return []any{v}, true
		}
	case "integer", "number":
		if digits.MatchString(s) {
			return json.Number(s), true
		}
	case "boolean":
		if s == "true" || s == "false" {
			return s == "true", true
		}
	}
	return v, false
}

// Kinds are the kinds of value schema takes, nil where it does not say.
func Kinds(schema map[string]any) []string {
	switch t := schema["type"].(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, one := range t {
			if s, ok := one.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// kindOf is what kind of value v is, as JSON Schema calls it.
func kindOf(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case []any:
		return "array"
	case json.Number:
		if f, err := v.Float64(); err == nil && f == float64(int64(f)) {
			return "integer"
		}
		return "number"
	}
	return "object"
}

// inWords is a kind of value the way a refusal says it.
var inWords = map[string]string{"null": "null", "boolean": "true or false", "string": "text", "array": "a list", "object": "an object",
	"number": "a number", "integer": "a whole number"}

// maxMisfits is how many misfits are told: the rest is often the same again.
const maxMisfits = 6

// Misfits says what in value does not fit schema, each at its place, such as
// lines[0].price: a field that is missing or that there is none of, a value
// of another kind, and one that is none of the choices. What schema says in
// ways this does not read (a pattern, a limit, a reference) counts as
// fitting: whoever takes the value knows.
func Misfits(schema map[string]any, value json.RawMessage) []string {
	v, err := decode(value)
	if err != nil {
		return []string{"this is no JSON"}
	}
	out := misfits(schema, v, "")
	if n := len(out) - maxMisfits; n > 0 {
		out = append(out[:maxMisfits], fmt.Sprintf("and %d more", n))
	}
	return out
}

func misfits(schema map[string]any, v any, at string) []string {
	kind := kindOf(v)
	takesIt := func(schema map[string]any) bool {
		takes := Kinds(schema)
		return takes == nil || slices.Contains(takes, kind) || kind == "integer" && slices.Contains(takes, "number")
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		of, ok := schema[key].([]any)
		if !ok {
			continue
		}
		// Where several of the forms can be meant, there is nothing sure to say.
		var meant []map[string]any
		var takes []string
		for _, one := range of {
			form, _ := one.(map[string]any)
			if takesIt(form) {
				meant = append(meant, form)
			}
			takes = append(takes, Kinds(form)...)
		}
		switch len(meant) {
		case 0:
			return []string{notOf(at, kind, takes)}
		case 1:
			return misfits(meant[0], v, at)
		}
		return nil
	}
	here := func(name string) string { return strings.TrimPrefix(at+"."+name, ".") }
	if !takesIt(schema) {
		return []string{notOf(at, kind, Kinds(schema))}
	}
	if of, ok := schema["enum"].([]any); ok && !slices.ContainsFunc(of, func(one any) bool { return literal(one) == literal(v) }) {
		var words []string
		for _, one := range of {
			words = append(words, literal(one))
		}
		// Data: both are others' words, which stay as they are in German too.
		var theirs struct{ Data [2]string }
		theirs.Data = [2]string{Start(literal(v), 60), Start(strings.Join(words, ", "), 300)}
		is, takes := theirs.Data[0], theirs.Data[1]
		return []string{fmt.Sprintf("%s is %s, not one of %s", cmp.Or(at, "this"), is, takes)}
	}
	var out []string
	switch v := v.(type) {
	case []any:
		items, _ := schema["items"].(map[string]any)
		for i, one := range v {
			out = append(out, misfits(items, one, fmt.Sprintf("%s[%d]", at, i))...)
		}
	case map[string]any:
		required, _ := schema["required"].([]any)
		for _, r := range required {
			if name, _ := r.(string); name != "" {
				if _, ok := v[name]; !ok {
					out = append(out, here(name)+" is missing")
				}
			}
		}
		props, _ := schema["properties"].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if p, ok := props[name].(map[string]any); ok {
				out = append(out, misfits(p, v[name], here(name))...)
			} else if _, ok := props[name]; !ok && schema["additionalProperties"] == false {
				out = append(out, "there is no "+here(name)+meant(schema, name, at))
			}
		}
	}
	return out
}

// notOf says that the value at a place is of another kind than it takes.
func notOf(at, kind string, takes []string) string {
	words := make([]string, len(takes))
	for i, t := range takes {
		words[i] = inWords[t]
	}
	return cmp.Or(at, "this") + " is " + inWords[kind] + ", not " + strings.Join(words, " or ")
}

// meant is where in schema, which stands at, the field stands that was given
// as name, in brackets.
func meant(schema map[string]any, name, at string) string {
	if place := Place(schema, name); place != "" {
		if at != "" {
			place = at + "." + strings.ReplaceAll(place, " or ", " or "+at+".")
		}
		return " (did you mean " + place + "?)"
	}
	return ""
}

// Meant is where in schema a field stands that was given as name at its top,
// in brackets, or "" (Place).
func Meant(schema map[string]any, name string) string { return meant(schema, name, "") }
