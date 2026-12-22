package api

import (
	"errors"
	"fmt"
	"strings"
)

// Inline resolves every $ref against doc and drops what JSON Schema does
// not know (nullable, x- extensions): a model gets one schema per tool.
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
