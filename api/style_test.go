package api

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const knownFile = "style_known.txt"

var (
	kebab  = regexp.MustCompile(`^(\.?[a-z0-9]+([.-][a-z0-9]+)*|\{[a-z][A-Za-z]*\}.*)?$`)
	aRead  = regexp.MustCompile(`^(get|list|find|search|download|stream|watch)[A-Z]`)
	aList  = regexp.MustCompile(`^(list|find|search)[A-Z]`)
	aTime  = regexp.MustCompile(`^(at|since|until|from|to)$|(At|Since|Until|From|To)$`)
	itsJob = regexp.MustCompile(`^(get|post|put|patch|delete)$`)
)

// One thing has one name in the whole contract (docs/api-rules.md, E-1900):
// whoever knows one operation guesses the next. What was there before the
// rule stands in style_known.txt, and that list only gets shorter.
func TestNamesFollowTheRules(t *testing.T) {
	var doc map[string]any
	if err := Contract(&doc); err != nil {
		t.Fatal(err)
	}
	found := map[string]string{} // what, and what to do about it
	for path, item := range doc["paths"].(map[string]any) {
		for _, part := range strings.Split(path, "/") {
			if !kebab.MatchString(part) {
				found["path "+path] = "a path is written in small letters with hyphens: /backup-places"
			}
		}
		for method, o := range item.(map[string]any) {
			op, _ := o.(map[string]any)
			id, _ := op["operationId"].(string)
			if !itsJob.MatchString(method) || id == "" {
				continue
			}
			if method == "get" && !aRead.MatchString(id) {
				found["read "+id] = "what reads is called get… for one thing, list… for many, find… or search… for a question"
			} else if method == "get" && many(op) && !aList.MatchString(id) {
				found["list "+id] = "it answers with a list, so it is called list…, find… or search…"
			}
			times(id, op, found)
		}
	}
	for name, s := range doc["components"].(map[string]any)["schemas"].(map[string]any) {
		times(name, s, found)
	}

	b, err := os.ReadFile(knownFile)
	if err != nil {
		t.Fatal(err)
	}
	var known, stay []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l == "" || l[0] == '#' {
			stay = append(stay, l)
			continue
		}
		what, _, _ := strings.Cut(l, " # ")
		known = append(known, what)
		if found[what] != "" {
			stay = append(stay, l)
		} else if os.Getenv("KNOWN") == "" {
			t.Errorf("%s: gone, well done. Take it out of api/%s (KNOWN=write go test ./api)", what, knownFile)
		}
	}
	for what, rule := range found {
		if !slices.Contains(known, what) {
			t.Errorf("%s: %s. A standard calls it so? Then add the line to api/%s with its reason after \" # \"", what, rule, knownFile)
		}
	}
	if os.Getenv("KNOWN") == "write" {
		if err := os.WriteFile(knownFile, []byte(strings.Join(stay, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// many tells whether an operation answers with a list.
func many(op map[string]any) bool {
	for code, r := range op["responses"].(map[string]any) {
		if code[0] != '2' {
			continue
		}
		content, _ := r.(map[string]any)["content"].(map[string]any)
		body, _ := content["application/json"].(map[string]any)
		schema, _ := body["schema"].(map[string]any)
		if schema["type"] == "array" {
			return true
		}
	}
	return false
}

// times finds the moments whose name does not say that they are one.
func times(at string, x any, found map[string]string) {
	switch x := x.(type) {
	case []any:
		for _, v := range x {
			times(at, v, found)
		}
	case map[string]any:
		fields, _ := x["properties"].(map[string]any)
		for name, f := range fields {
			if f, _ := f.(map[string]any); f["format"] == "date-time" && !aTime.MatchString(name) {
				found[fmt.Sprintf("time %s.%s", at, name)] = "a moment ends in At (createdAt, expiresAt); at alone is when the thing itself happened, since, until, from and to bound a span"
			}
			times(at+"."+name, f, found)
		}
		for k, v := range x {
			if k != "properties" {
				times(at, v, found)
			}
		}
	}
}
