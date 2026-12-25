package modeltext

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// Lean is the schema of a tool's arguments with what helps a model to write
// them. What only the API checks goes: it says itself what does not fit, and
// every call of the model carries all of its tools. A text says once what it
// says of several properties.
func Lean(schema map[string]any) map[string]any { return lean(schema, map[string]bool{}) }

func lean(schema map[string]any, said map[string]bool) map[string]any {
	out := map[string]any{}
	// In the order the model reads them, so the first place keeps the text.
	for _, k := range slices.Sorted(maps.Keys(schema)) {
		v := schema[k]
		switch k {
		case "minLength", "uniqueItems", "multipleOf":
			continue
		case "description":
			text, _ := v.(string)
			if len(text) > shortest && said[text] {
				continue
			}
			said[text] = true
		case "default", "example", "enum", "const": // values, no schemas
			out[k] = v
			continue
		case "additionalProperties":
			if _, says := v.(bool); says {
				continue
			}
		case "pattern":
			if schema["description"] != nil {
				continue
			}
		case "format":
			if schema["type"] == "integer" {
				continue
			}
		case "maxLength":
			// A name's limit is Kubernetes' own, and nobody reaches a large one.
			if n := number(v); n < shortest || n > longest || n == 253 {
				continue
			}
		case "properties":
			props, _ := v.(map[string]any)
			of := make(map[string]any, len(props))
			for _, name := range slices.Sorted(maps.Keys(props)) {
				of[name] = props[name]
				if p, ok := props[name].(map[string]any); ok {
					of[name] = lean(p, said)
				}
			}
			out[k] = of
			continue
		}
		switch of := v.(type) {
		case map[string]any: // items, additionalProperties
			v = lean(of, said)
		case []any: // oneOf, anyOf
			list := make([]any, len(of))
			for i, p := range of {
				list[i] = p
				if p, ok := p.(map[string]any); ok {
					list[i] = lean(p, said)
				}
			}
			v = list
		}
		out[k] = v
	}
	return out
}

// shortest and longest are the limits of a text a model hears of beforehand:
// it writes to them.
const shortest, longest = 80, 600

func number(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

// Shape is a JSON schema the way a model reads it with the fewest words: as
// a type, with what each field is for behind it (E-1201).
//
//	{title: string /* What people call it. */, groups?: string[], mode?: 'auto' | 'on'}
//
// A part that comes again is told once. More than n bytes, n not 0, lose what
// is deepest first, so the fields someone starts with are always there; cut
// says that something is missing.
func Shape(schema map[string]any, n int) (text string, cut bool) {
	text = shape(schema, -1, map[string]string{}, "")
	for depth := 2; n > 0 && len(text) > n && depth >= 0; depth-- {
		text, cut = shape(schema, depth, map[string]string{}, ""), true
	}
	return text, cut
}

// Place says where in schema a field stands that somebody looked for at its
// top as name: one spelled nearly the same, or one of that name further in,
// such as change.seller.city. It is empty where there is none, or too many
// to be of help.
func Place(schema map[string]any, name string) string {
	props, _ := schema["properties"].(map[string]any)
	var at []string
	for _, p := range slices.Sorted(maps.Keys(props)) {
		if alike(p, name) {
			at = append(at, p)
		}
	}
	if at == nil {
		at = inside(schema, name, "", 4)
	}
	if len(at) > 3 {
		return ""
	}
	return strings.Join(at, " or ")
}

// inside are the paths of the fields called name below schema.
func inside(schema map[string]any, name, at string, depth int) []string {
	if depth == 0 {
		return nil
	}
	if items, ok := schema["items"].(map[string]any); ok {
		return inside(items, name, at+"[]", depth)
	}
	props, _ := schema["properties"].(map[string]any)
	var out []string
	for _, p := range slices.Sorted(maps.Keys(props)) {
		here := strings.TrimPrefix(at+"."+p, ".")
		if p == name {
			out = append(out, here)
		}
		if in, ok := props[p].(map[string]any); ok {
			out = append(out, inside(in, name, here, depth-1)...)
		}
	}
	return out
}

// alike tells whether two names mean the same field: they differ in case or
// in what joins their words, in the order of letters, or in what follows.
func alike(a, b string) bool {
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	a, b = letters(a), letters(b)
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || len(a) >= 4 && (strings.HasPrefix(b, a) || strings.HasSuffix(b, a) ||
		slices.Equal(slices.Sorted(slices.Values([]rune(a))), slices.Sorted(slices.Values([]rune(b)))))
}

// startOf is how much of what a field is for stays where a schema is cut.
const startOf = 160

// toldOnce is from how many bytes on a part that comes again is not repeated.
const toldOnce = 60

// shape writes schema as a type; from depth 0 on, an object is only {…}. told
// are the parts so far and the field each stands at.
func shape(schema map[string]any, depth int, told map[string]string, at string) string {
	if of, ok := schema["oneOf"].([]any); ok {
		return either(of, depth, told, at)
	}
	if of, ok := schema["anyOf"].([]any); ok {
		return either(of, depth, told, at)
	}
	if of, ok := schema["enum"].([]any); ok {
		var out []string
		for _, v := range of {
			out = append(out, literal(v))
		}
		return strings.Join(out, " | ")
	}
	switch t := schema["type"].(type) {
	case []any:
		var out []string
		for _, one := range t {
			as := maps.Clone(schema)
			as["type"] = one
			out = append(out, shape(as, depth, told, at))
		}
		return strings.Join(out, " | ")
	case string:
		switch t {
		case "array":
			items, _ := schema["items"].(map[string]any)
			of := shape(items, depth, told, at)
			if strings.Contains(of, " | ") && !strings.HasPrefix(of, "{") {
				of = "(" + of + ")"
			}
			return of + "[]"
		case "object":
			return object(schema, depth, told, at)
		}
		return t
	}
	if schema["properties"] != nil {
		return object(schema, depth, told, at)
	}
	return "any"
}

func either(of []any, depth int, told map[string]string, at string) string {
	var out []string
	for _, v := range of {
		one, _ := v.(map[string]any)
		out = append(out, shape(one, depth, told, at))
	}
	return strings.Join(out, " | ")
}

func literal(v any) string {
	if s, ok := v.(string); ok {
		return "'" + s + "'"
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

func object(schema map[string]any, depth int, told map[string]string, at string) string {
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		if of, ok := schema["additionalProperties"].(map[string]any); ok && len(of) > 0 {
			return "{[name]: " + shape(of, depth, told, at) + "}"
		}
		return "object"
	}
	if depth == 0 {
		return "{…}"
	}
	raw, _ := json.Marshal(props)
	if first, ok := told[string(raw)]; ok {
		return "same as " + first
	}
	required, _ := schema["required"].([]any)
	var out []string
	// What it needs comes first.
	names := slices.SortedFunc(maps.Keys(props), func(a, b string) int {
		if x, y := slices.Contains(required, any(a)), slices.Contains(required, any(b)); x != y {
			if x {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, name := range names {
		p, _ := props[name].(map[string]any)
		field := name
		if !slices.Contains(required, any(name)) {
			field += "?"
		}
		field += ": " + shape(p, depth-1, told, name)
		if says := about(p, depth); says != "" {
			field += " /* " + says + " */"
		}
		out = append(out, field)
	}
	text := "{" + strings.Join(out, ", ") + "}"
	if len(text) > toldOnce && at != "" {
		told[string(raw)] = at
	}
	return text
}

// about is what a field is for and what it may hold.
func about(p map[string]any, depth int) string {
	var out []string
	if s, _ := p["description"].(string); s != "" {
		s = strings.Join(strings.Fields(Description(s)), " ")
		if depth >= 0 {
			s = Start(s, startOf)
		}
		out = append(out, strings.TrimSuffix(s, "."))
	}
	if v, ok := p["default"]; ok {
		out = append(out, literal(v)+" by default")
	}
	least, most := p["minimum"], p["maximum"]
	switch {
	case least != nil && most != nil:
		out = append(out, literal(least)+" to "+literal(most))
	case least != nil:
		out = append(out, literal(least)+" or more")
	case most != nil:
		out = append(out, literal(most)+" at most")
	}
	// How long a text or a list may be is seldom in the way, and then the
	// API says so.
	if s, _ := p["pattern"].(string); s != "" {
		out = append(out, "matches "+s)
	}
	if s, _ := p["format"].(string); s != "" && s != "int32" && s != "int64" {
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}
