// Package formattest guards what a cell stores (E-670): each format's
// shape lies in internal/format/shapes, and a test compares it with the
// code's. An addition is noted there by the test itself; what older data
// would not survive fails the test, with the step to write.
package formattest

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/format"
)

// Shape is a format: each path with what it holds, such as "string",
// "array", "string enum=a|b" or "object required".
type Shape map[string]string

// Names is the shape of a set of names: settings, tools, objects.
func Names(names ...string) Shape {
	s := Shape{}
	for _, n := range names {
		s[n] = "name"
	}
	return s
}

// Schema is the shape of an OpenAPI schema, from path on.
func Schema(path string, schema map[string]any) Shape {
	s := Shape{}
	s.schema(path, schema, false)
	return s
}

func (s Shape) schema(path string, m map[string]any, required bool) {
	typ, _ := m["type"].(string)
	if typ == "" || m["x-kubernetes-preserve-unknown-fields"] == true {
		typ = "any"
	}
	if list, ok := m["enum"].([]any); ok {
		words := make([]string, len(list))
		for i, w := range list {
			words[i] = fmt.Sprint(w)
		}
		slices.Sort(words)
		typ += " enum=" + strings.Join(words, "|")
	}
	if _, ok := m["default"]; required && !ok {
		typ += " required"
	}
	s[path] = typ
	must, _ := m["required"].([]any)
	props, _ := m["properties"].(map[string]any)
	for name, p := range props {
		if p, ok := p.(map[string]any); ok {
			s.schema(path+"."+name, p, slices.Contains(must, any(name)))
		}
	}
	if items, ok := m["items"].(map[string]any); ok {
		s.schema(path+"[]", items, false)
	}
	if values, ok := m["additionalProperties"].(map[string]any); ok {
		s.schema(path+"{}", values, false)
	}
}

// Type is the shape of v's type as encoding/json writes it. A list at the
// top is the shape of its items, as steps see it.
func Type(v any) Shape {
	s := Shape{}
	t := reflect.TypeOf(v)
	for t.Kind() == reflect.Slice || t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	s.fields("", t, nil)
	return s
}

func (s Shape) typ(path string, t reflect.Type, over []reflect.Type) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	own := func(i reflect.Type) bool { return t.Implements(i) || reflect.PointerTo(t).Implements(i) }
	switch {
	case own(reflect.TypeFor[json.Marshaler]()) || own(reflect.TypeFor[encoding.TextMarshaler]()) || t.Kind() == reflect.Interface:
		s[path] = "any"
		return
	case t.Kind() == reflect.Struct:
		s[path] = "object"
	case t.Kind() == reflect.Map:
		s[path] = "object"
	case t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 || t.Kind() == reflect.String:
		s[path] = "string"
	case t.Kind() == reflect.Slice || t.Kind() == reflect.Array:
		s[path] = "array"
	case t.Kind() == reflect.Bool:
		s[path] = "boolean"
	case t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64:
		s[path] = "number"
	default:
		s[path] = "integer"
	}
	s.fields(path, t, over)
}

func (s Shape) fields(path string, t reflect.Type, over []reflect.Type) {
	if slices.Contains(over, t) {
		return // a type within itself
	}
	over = append(slices.Clip(over), t)
	switch t.Kind() {
	case reflect.Map:
		s.typ(path+"{}", t.Elem(), over)
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() != reflect.Uint8 {
			s.typ(path+"[]", t.Elem(), over)
		}
	case reflect.Struct:
		for f := range t.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			switch {
			case name == "-":
			case f.Anonymous && name == "":
				e := f.Type
				if e.Kind() == reflect.Pointer {
					e = e.Elem()
				}
				s.fields(path, e, over)
			case f.IsExported():
				if name == "" {
					name = f.Name
				}
				s.typ(strings.TrimPrefix(path+"."+name, "."), f.Type, over)
			}
		}
	}
}

const how = `
This cell stores it, and cells and exports made by the release before still hold it the old way.
Add one step at the end of internal/format/steps.go, for example:
%s
Then run this again. Nothing else is needed: the update of a cell and every read of an export run it.`

// Keep compares the shape of kind (as the steps name it) with the one in
// main and notes it.
func Keep(t *testing.T, kind string, now Shape) {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	file := filepath.Join(filepath.Dir(here), "..", "shapes", strings.NewReplacer("/", "~", "*", "each").Replace(kind)+".txt")
	noted, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	was := noted
	if main, ok := inMain(file); ok {
		was = main // what a branch added and took back again was never stored
	}
	for _, p := range compare(kind, parse(was), now) {
		t.Errorf("%s\n"+how, p.what, "\t"+p.step)
	}
	for _, p := range format.Retired(kind) {
		if _, ok := now[p]; ok {
			t.Errorf("%s of %s was renamed or dropped by a step, which also runs on today's data: give it another name", p, kind)
		}
	}
	for from, to := range format.Renamed(kind) {
		if _, ok := now[to]; !ok && !slices.Contains(format.Retired(kind), to) {
			t.Errorf("a step renames %s of %s to %s, which there is not", from, kind, to)
		}
	}
	if t.Failed() {
		return
	}
	var b bytes.Buffer
	for _, p := range slices.Sorted(maps.Keys(now)) {
		fmt.Fprintf(&b, "%s %s\n", p, now[p])
	}
	if !bytes.Equal(b.Bytes(), noted) {
		if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("noted the new shape of %s in %s: commit it", kind, filepath.Base(file))
	}
}

// inMain is the file as the branch left main; ok is false outside Git.
func inMain(file string) (raw []byte, ok bool) {
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", filepath.Dir(file)}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	base, err := git("merge-base", "HEAD", "origin/main")
	if err != nil {
		return nil, false
	}
	if out, err := git("ls-tree", "--name-only", base, "--", filepath.Base(file)); err != nil || out == "" {
		return nil, err == nil
	}
	raw, err = exec.Command("git", "-C", filepath.Dir(file), "show", base+":./"+filepath.Base(file)).Output()
	return raw, err == nil
}

func parse(raw []byte) Shape {
	s := Shape{}
	for l := range strings.Lines(string(raw)) {
		if path, what, ok := strings.Cut(strings.TrimSpace(l), " "); ok {
			s[path] = what
		}
	}
	return s
}

type problem struct{ what, step string }

// compare says what data of shape was would not survive in now.
func compare(kind string, was, now Shape) []problem {
	var out []problem
	add := func(step, what string, args ...any) {
		out = append(out, problem{fmt.Sprintf(what, args...), step})
	}
	for _, p := range slices.Sorted(maps.Keys(was)) {
		before := parts(was[p])
		is, there := now[p]
		after := parts(is)
		switch {
		case !there:
			if up := parent(p); up != "" {
				if _, had := was[up]; had {
					if _, has := now[up]; !has {
						continue // said for the object above it
					}
				}
			}
			if !format.Covers(kind, p) {
				add(fmt.Sprintf("{Rename(%q, %q, \"<its new name>\")},   or, when nothing of value is lost: {Drop(%[1]q, %[2]q)},", kind, p), "%s of %s is gone.", p, kind)
			}
		case before.typ != after.typ && before.typ != "any" && after.typ != "any":
			if !format.Covers(kind, p) {
				add(fmt.Sprintf("{Custom(%q, []string{%q}, func(doc map[string]any) error { ... })},", kind, p), "%s of %s was %s and is %s now.", p, kind, before.typ, after.typ)
			}
		default:
			if len(after.enum) == 0 {
				continue
			}
			for _, w := range before.enum {
				if !slices.Contains(after.enum, w) && !format.CoversValue(kind, p, w) {
					add(fmt.Sprintf("{Value(%q, %q, %q, %q)},", kind, p, w, after.enum[0]), "%s of %s no longer takes %q.", p, kind, w)
				}
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(now)) {
		if !parts(now[p]).required || parts(was[p]).required || format.Covers(kind, p) {
			continue
		}
		if up := parent(p); up == "" || was[up] != "" {
			add(fmt.Sprintf("{Default(%q, %q, <value>)},   or give the field a +kubebuilder:default", kind, p), "%s of %s must be there now, and stored ones may lack it.", p, kind)
		}
	}
	return out
}

type what struct {
	typ      string
	enum     []string
	required bool
}

func parts(s string) what {
	w := what{}
	if s, w.required = strings.CutSuffix(s, " required"); s == "" {
		return w
	}
	typ, enum, _ := strings.Cut(s, " enum=")
	w.typ = typ
	if enum != "" {
		w.enum = strings.Split(enum, "|")
	}
	return w
}

// parent is the path of the object that holds p.
func parent(p string) string {
	if i := strings.LastIndexAny(p, ".[{"); i > 0 {
		return p[:i]
	}
	return ""
}
