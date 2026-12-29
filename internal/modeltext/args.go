package modeltext

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Args is args with what a model wrote in another form than schema takes put
// right, at every depth, where only one thing can be meant: a list or object
// written as text, a list's only item without the list, a whole number or
// true and false in quotes, null for a field that takes none or that there is
// none of, which says that it is left out (E-937, E-1213), and the words to
// look for under another of their names (E-1215), and an id named nearly as
// it is (E-1642). Everything else stays as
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

// OwnArgs is Args for a tool of the platform's own, where two names that
// models often give are sure: the words of a job to look for, which are called
// for (in an app's tool that may be a person), and the thing itself, such as
// app where the tool calls it name and says "The app's name".
func OwnArgs(schema map[string]any, args json.RawMessage) json.RawMessage {
	props, _ := schema["properties"].(map[string]any)
	var in map[string]json.RawMessage
	if json.Unmarshal(args, &in) != nil {
		return Args(schema, args)
	}
	mended := false
	for _, given := range slices.Sorted(maps.Keys(in)) {
		if as := OwnName(props, func(name string) bool { return in[name] != nil }, given); as != "" {
			in[as], mended = in[given], true
			delete(in, given)
		}
	}
	if out, err := json.Marshal(in); mended && err == nil {
		args = out
	}
	return Args(schema, args)
}

// things are other words for what the platform's paths name.
var things = map[string]string{"user": "person", "username": "person", "account": "person", "node": "machine", "server": "machine", "computer": "machine"}

// OwnName is what a tool or an operation of the platform with the fields
// props calls what it was given under given, which it does not know; "" when
// it is not sure. has tells the names that were given.
func OwnName(props map[string]any, has func(name string) bool, given string) string {
	if props[given] != nil {
		return ""
	}
	free := func(name string) map[string]any {
		p, _ := props[name].(map[string]any)
		if p["type"] != "string" || p["enum"] != nil || has(name) {
			return nil
		}
		return p
	}
	if (slices.Contains(Words, given) || given == "what" || given == "job") && free("for") != nil && !slices.ContainsFunc(Words, func(w string) bool { return props[w] != nil }) {
		return "for"
	}
	thing := cmp.Or(things[given], given)
	if says, _ := free("name")["description"].(string); strings.HasPrefix(says, "The "+thing+"'s name") || strings.HasPrefix(says, "The "+thing+"'s account") {
		return "name"
	}
	return ""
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

// nearlyNamed is what schema calls a value that in has under name, which it
// does not know: thread for thread_id or threadId, and the other way round
// (E-1642), but no words for an id, which may be a name. It is "" when it is not sure: where more than one could be meant,
// it is given already, it takes another kind of value, or the tool may take a
// field it does not name and misses none.
func nearlyNamed(schema, in map[string]any, name string) string {
	props, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]any)
	of := ""
	for p := range props {
		if bare(p) != bare(name) {
			continue
		}
		takes, _ := props[p].(map[string]any)
		_, given := in[p]
		kind := kindOf(in[name])
		if of != "" || given || kind == "string" && isID(p) && !isID(name) || !slices.Contains(Kinds(takes), kind) ||
			schema["additionalProperties"] != false && !slices.Contains(required, any(p)) {
			return ""
		}
		of = p
	}
	// Two given that both could be it.
	for other := range in {
		if other != name && props[other] == nil && bare(other) == bare(name) {
			return ""
		}
	}
	return of
}

// isID tells whether a field's name ends with id, as a word of its own.
func isID(name string) bool {
	return len(name) > 2 && (strings.HasSuffix(name, "_id") || strings.HasSuffix(name, "-id") || strings.HasSuffix(name, "Id") || strings.HasSuffix(name, "ID"))
}

// bare is a field's name without what joins its words, and without the id at
// its end.
func bare(name string) string {
	s := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(name))
	if isID(name) {
		s = strings.TrimSuffix(s, "id")
	}
	return s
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
		if within := wrapper(props, required, in); within != "" {
			inside := map[string]any{}
			for _, name := range slices.Collect(maps.Keys(in)) {
				if props[name] == nil {
					inside[name] = in[name]
					delete(in, name)
				}
			}
			in[within], mended = inside, true
		}
		for _, name := range slices.Collect(maps.Keys(in)) {
			has := in[name]
			p, _ := props[name].(map[string]any)
			as := wordsNamed(props, in, name)
			if as == "" && p == nil {
				as = nearlyNamed(schema, in, name)
			}
			if p == nil && as != "" {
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

// wrapper is the one field the tool needs that holds what in has beside it:
// {name, rate} for a tool that takes {change: {name, rate}}. It is "" where a
// field given is not in there, or more than one could hold them all.
func wrapper(props map[string]any, required []any, in map[string]any) string {
	var loose []string
	for name := range in {
		if props[name] == nil {
			loose = append(loose, name)
		}
	}
	of := ""
	for _, r := range required {
		name, _ := r.(string)
		p, _ := props[name].(map[string]any)
		fields, _ := p["properties"].(map[string]any)
		// One without fields of its own takes any, such as a patch.
		open := p["properties"] == nil && p["additionalProperties"] != false
		if _, given := in[name]; given || !slices.Contains(Kinds(p), "object") || !open && slices.ContainsFunc(loose, func(l string) bool { return fields[l] == nil }) {
			continue
		}
		if of != "" {
			return ""
		}
		of = name
	}
	if len(loose) == 0 {
		return ""
	}
	return of
}

// digits are a number in quotes that is the same in every language.
var digits = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// sizes are "240 GB", "1.5 TB" or "8Gi": a GB is a GiB, as in the console.
var sizes = regexp.MustCompile(`^(?i)([0-9]+(?:\.[0-9]+)?) ?([kmgt])(?:i|i?b)$`)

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
		if kind == "object" && byName(schema) {
			return map[string]any{"name": s}, true
		}
		if items, _ := schema["items"].(map[string]any); kind == "array" && items["type"] == "string" {
			return []any{v}, true
		}
	case "integer", "number":
		if digits.MatchString(s) {
			return json.Number(s), true
		}
		// A size, as answers say it, goes back in bytes (E-1285).
		if m := sizes.FindStringSubmatch(s); m != nil {
			n, _ := strconv.ParseFloat(m[1], 64)
			return json.Number(strconv.FormatFloat(n*float64(int64(1)<<(10*(1+strings.Index("KMGT", strings.ToUpper(m[2]))))), 'f', 0, 64)), true
		}
	case "boolean":
		if s == "true" || s == "false" {
			return s == "true", true
		}
	}
	return v, false
}

// byName tells whether a name alone makes a thing of schema, such as a customer.
func byName(schema map[string]any) bool {
	props, _ := schema["properties"].(map[string]any)
	name, _ := props["name"].(map[string]any)
	required, _ := schema["required"].([]any)
	return slices.Contains(Kinds(name), "string") && !slices.ContainsFunc(required, func(r any) bool { return r != "name" })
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
