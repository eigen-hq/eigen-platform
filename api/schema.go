package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Param is a parameter of an operation on path as a model reads it: its name,
// where it stands, and what it holds.
func Param(doc map[string]any, p any, path string) (name, in string, schema map[string]any, required bool, err error) {
	v, err := Inline(doc, p, 0)
	if err != nil {
		return "", "", nil, false, err
	}
	m, _ := v.(map[string]any)
	name, _ = m["name"].(string)
	in, _ = m["in"].(string)
	if schema, _ = m["schema"].(map[string]any); schema == nil {
		schema = map[string]any{}
	}
	if d, ok := m["description"].(string); ok {
		schema["description"] = d
	}
	required, _ = m["required"].(bool)
	if raw, _ := p.(map[string]any); raw["$ref"] == "#/components/parameters/name" {
		schema = map[string]any{"type": "string", "description": named(path)}
	}
	return name, in, schema, required || in == "path", nil
}

// named says whose name stands in path's {name}. The contract describes it
// once for all paths; a model that has just one of them wants to know which
// name goes there.
func named(path string) string {
	before, _, _ := strings.Cut(path, "/{name}")
	of := strings.TrimSuffix(before[strings.LastIndex(before, "/")+1:], "s")
	switch of {
	case "catalog":
		return "The app's name in the catalog."
	case "user":
		return "The person's account, by its username."
	case "node":
		return "The machine's name, as listNodes has it."
	case "update":
		return "The app's name."
	}
	return "The " + strings.ReplaceAll(of, "-", " ") + "'s name."
}

// Inline resolves every $ref against doc and drops what JSON Schema does
// not know (nullable, x- extensions) and what is no help to a model (the
// numbers of decisions): it gets one schema per tool.
func Inline(doc map[string]any, v any, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("schema nested too deep (a $ref cycle?)")
	}
	switch v := v.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			if !strings.HasPrefix(ref, "#/") {
				return nil, fmt.Errorf("$ref %s: only references inside the document", ref)
			}
			var target any = doc
			for key := range strings.SplitSeq(ref[2:], "/") {
				m, _ := target.(map[string]any)
				if target = m[key]; target == nil {
					return nil, fmt.Errorf("$ref %s not found", ref)
				}
			}
			return Inline(doc, target, depth+1)
		}
		out := make(map[string]any, len(v))
		for k, x := range v {
			if k == "nullable" || strings.HasPrefix(k, "x-") {
				continue
			}
			// What only the API's answers carry, and a credential only a
			// person enters (E-202), is no argument.
			if props, ok := x.(map[string]any); ok && k == "properties" {
				kept := map[string]any{}
				for name, p := range props {
					if m, _ := p.(map[string]any); m["readOnly"] != true && m["x-credential"] != true {
						kept[name] = p
					}
				}
				x = kept
			}
			if says, ok := x.(string); ok && k == "description" {
				out[k] = modeltext.Description(says)
				continue
			}
			x, err := Inline(doc, x, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = x
		}
		return out, nil
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			x, err := Inline(doc, x, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = x
		}
		return out, nil
	}
	return v, nil
}
