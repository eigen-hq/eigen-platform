// Package format brings what an earlier release stored into today's form
// (E-670): the cell's own objects and settings when the cell is updated, and
// what comes from elsewhere (an export, a backup, a manifest in a
// repository) when it is read.
//
// The whole cell has one format number. It rises by one with each step in
// steps.go; a change that only adds something needs no step. Every step is
// a pure change of JSON and may run on a document that has it already, so a
// document whose format nobody noted simply takes all of them.
package format

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// First is the oldest format a cell reads: the first with a number, that of
// exports since they hold each app's keys (E-521).
const First = 2

// Current is the format this release writes.
var Current = First + len(steps)

// Annotation on a manifest that leaves the cell (an export's or a backup's
// app.yaml) is the format it was written in.
var Annotation = cellv1.GroupVersion.Group + "/format"

// Kinds that are no kind of the cell's API.
const (
	// Settings holds the installer's saved settings (/etc/cell/install.env);
	// deploy/lib.sh renames them (renamed_settings).
	Settings = "install.env"
	// Operation is an operation of the API as agents' tool lists name it.
	Operation = "operation"
	// Base is an object the installer puts into every cell (deploy/base).
	Base = "base"
)

// Change is one change of a step.
type Change struct {
	// Kind of the documents it changes: a kind of the cell's API (App), a
	// setting (ConfigMap/cell-budget/budget.json, or ConfigMap/cell-mail-dns
	// for one whose keys hold plain text; * stands for every key), or a file
	// of an export (export/people/people.json).
	Kind string
	// Paths it takes away or fills, for the guard test.
	Paths []string
	// To is where Rename puts it.
	To string

	op    op
	value any
	from  any
	f     func(map[string]any) error
}

type op int

const (
	rename op = iota
	drop
	fill
	value
	custom
)

// Rename moves a field: Rename("App", "spec.needs.db", "spec.needs.database").
// [] in a path is every item of a list, {} every value of a map; both paths
// share theirs. A field that is there under the new name already wins.
func Rename(kind, from, to string) Change {
	return Change{Kind: kind, Paths: []string{from}, To: to, op: rename}
}

// Drop says that a field, a setting, a tool or an object of the cell went
// for good and nothing of value is lost with it.
func Drop(kind, path string) Change { return Change{Kind: kind, Paths: []string{path}, op: drop} }

// Default fills a field that documents must have now and older ones lack,
// where the object around it is there.
func Default(kind, path string, v any) Change {
	return Change{Kind: kind, Paths: []string{path}, op: fill, value: v}
}

// Value replaces a field's value from by to: a word of an enum that went.
func Value(kind, path, from, to string) Change {
	return Change{Kind: kind, Paths: []string{path}, op: value, from: from, value: to}
}

// Custom is for what the others cannot do. f changes the document in place
// and leaves one that has its new form alone; paths are the fields it
// covers.
func Custom(kind string, paths []string, f func(doc map[string]any) error) Change {
	return Change{Kind: kind, Paths: paths, op: custom, f: f}
}

// embedded are the fields that hold an App's spec inside another kind; a
// partial one is a merge patch, which takes no defaults.
var embedded = map[string][]struct {
	path    string
	partial bool
}{
	"ChangeRequest": {{"spec.patch", true}, {"spec.proposed", true}, {"spec.manifest", false}, {"spec.replace", false}, {"status.previousSpec", false}},
	"Deploy":        {{"spec.manifest", false}, {"status.manifest", false}},
}

// convert runs steps, in order, on a document of kind.
func convert(steps [][]Change, kind string, doc map[string]any) error {
	for i, s := range steps {
		for _, c := range s {
			if err := c.on(kind, doc); err != nil {
				return fmt.Errorf("step %d on %s: %w", i+1, kind, err)
			}
		}
	}
	return nil
}

func (c Change) on(kind string, doc map[string]any) error {
	switch {
	case c.Kind == kind:
		return c.apply(doc, false)
	case c.Kind == Operation && kind == "Agent":
		c.Kind = kind
		for _, list := range []string{"spec.tools", "spec.withoutTools"} {
			c.tools(doc, list)
		}
	case c.Kind == "App":
		for _, e := range embedded[kind] {
			for _, spec := range at(doc, split(e.path)) {
				m, ok := spec.(map[string]any)
				if !ok {
					continue
				}
				app := map[string]any{"spec": m}
				if err := c.apply(app, e.partial); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// tools renames an operation in a list of tools, or takes it out.
func (c Change) tools(doc map[string]any, list string) {
	keys := split(list)
	for _, p := range at(doc, keys[:len(keys)-1]) {
		m, ok := p.(map[string]any)
		if !ok {
			continue
		}
		was, ok := m[keys[len(keys)-1]].([]any)
		if !ok {
			continue
		}
		now := make([]any, 0, len(was))
		seen := map[any]bool{}
		for _, t := range was {
			if t == c.Paths[0] {
				if c.op != rename {
					continue
				}
				t = c.To
			}
			if !seen[t] {
				now = append(now, t)
			}
			seen[t] = true
		}
		m[keys[len(keys)-1]] = now
	}
}

func (c Change) apply(doc map[string]any, partial bool) error {
	switch c.op {
	case custom:
		return c.f(doc)
	case rename:
		from, to := c.split(c.Paths[0]), c.split(c.To)
		n := 0 // the parents both paths share
		for n < len(from)-1 && n < len(to)-1 && from[n] == to[n] {
			n++
		}
		for _, p := range at(doc, from[:n]) {
			m, ok := p.(map[string]any)
			if !ok {
				continue
			}
			v, ok := take(m, from[n:])
			if ok {
				put(m, to[n:], v)
			}
		}
		return nil
	}
	path := c.split(c.Paths[0])
	last := path[len(path)-1]
	for _, p := range at(doc, path[:len(path)-1]) {
		if list, ok := p.([]any); ok && last == "[]" && c.op == value {
			for i := range list {
				if list[i] == c.from {
					list[i] = c.value
				}
			}
			continue
		}
		m, ok := p.(map[string]any)
		if !ok {
			continue
		}
		switch c.op {
		case drop:
			delete(m, last)
		case fill:
			if v, ok := m[last]; !partial && (!ok || v == nil) {
				m[last] = c.value
			}
		case value:
			if last == "{}" {
				for k := range m {
					if m[k] == c.from {
						m[k] = c.value
					}
				}
			} else if m[last] == c.from {
				m[last] = c.value
			}
		}
	}
	return nil
}

// split takes a path apart. The keys of a setting that holds plain text may
// have dots, so there a path is one key.
func (c Change) split(path string) []string {
	if plain(c.Kind) {
		return []string{path}
	}
	return split(path)
}

func split(path string) []string {
	path = strings.ReplaceAll(strings.ReplaceAll(path, "[]", ".[]"), "{}", ".{}")
	return strings.Split(strings.ReplaceAll(strings.TrimPrefix(path, "."), "..", "."), ".")
}

// plain tells a ConfigMap or Secret whose keys hold plain text.
func plain(kind string) bool {
	return (strings.HasPrefix(kind, "ConfigMap/") || strings.HasPrefix(kind, "Secret/")) && strings.Count(kind, "/") == 1
}

// at are the values at path, [] and {} opened.
func at(v any, path []string) []any {
	if len(path) == 0 {
		return []any{v}
	}
	var out []any
	switch t := v.(type) {
	case map[string]any:
		if path[0] == "{}" {
			for _, x := range t {
				out = append(out, at(x, path[1:])...)
			}
		} else if x, ok := t[path[0]]; ok {
			out = at(x, path[1:])
		}
	case []any:
		if path[0] == "[]" {
			for _, x := range t {
				out = append(out, at(x, path[1:])...)
			}
		}
	}
	return out
}

// take removes the value at path and the objects it leaves empty.
func take(m map[string]any, path []string) (any, bool) {
	v, ok := m[path[0]]
	if !ok {
		return nil, false
	}
	if len(path) == 1 {
		delete(m, path[0])
		return v, true
	}
	in, isMap := v.(map[string]any)
	if !isMap {
		return nil, false
	}
	v, ok = take(in, path[1:])
	if ok && len(in) == 0 {
		delete(m, path[0])
	}
	return v, ok
}

// put sets the value at path unless one is there.
func put(m map[string]any, path []string, v any) {
	for _, k := range path[:len(path)-1] {
		in, ok := m[k].(map[string]any)
		if !ok {
			in = map[string]any{}
			m[k] = in
		}
		m = in
	}
	if _, ok := m[path[len(path)-1]]; !ok {
		m[path[len(path)-1]] = v
	}
}

// Newer is the error for a document of a format this cell does not know.
// Its text says nothing of the number: a person acts on the version.
type Newer struct{ Format int }

func (e Newer) Error() string {
	return "it is from a newer version of the platform than this cell runs: update this cell first"
}

// App reads an App as a file holds it, YAML or JSON, written by this or an
// earlier release. A field no release knows is an error.
func App(raw []byte) (*cellv1.App, error) {
	js, err := AppJSON(raw)
	if err != nil {
		return nil, err
	}
	var app cellv1.App
	if err := yaml.UnmarshalStrict(js, &app); err != nil {
		return nil, err
	}
	return &app, nil
}

// A manifest or Compose file from people, apps and repositories holds at most
// this (E-1075). What it takes in memory follows its parts, up to 300 times its
// size for many tiny ones, and the operator and the API have 256 MiB each. The
// largest in the catalog has 20 KiB.
const (
	maxDoc   = 256 << 10
	maxParts = 50_000
)

// Parts are how many fields and entries a YAML or JSON document has at most.
func Parts(raw []byte) int {
	n := 0
	for _, c := range []string{"{", "[", ",", ":", "\n", "-"} {
		n += bytes.Count(raw, []byte(c))
	}
	return n
}

// TooLarge refuses a document that is no manifest or Compose file by its size
// alone, before it is read.
func TooLarge(raw []byte) error {
	if len(raw) > maxDoc || Parts(raw) > maxParts {
		return fmt.Errorf("it is too large to read: at most %d KiB with %d fields and entries", maxDoc>>10, maxParts)
	}
	return nil
}

// AppJSON is the App or the bare App spec in raw (YAML or JSON) in today's
// form, as JSON.
func AppJSON(raw []byte) ([]byte, error) { return appJSON(steps, raw) }

func appJSON(steps [][]Change, raw []byte) ([]byte, error) {
	if err := TooLarge(raw); err != nil {
		return nil, err
	}
	js, err := yaml.YAMLToJSON(raw)
	if err != nil {
		return nil, err
	}
	doc, err := object(js)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return js, nil
	}
	if meta, ok := doc["metadata"].(map[string]any); ok {
		if notes, ok := meta["annotations"].(map[string]any); ok {
			if n, err := strconv.Atoi(fmt.Sprint(notes[Annotation])); err == nil && n > First+len(steps) {
				return nil, Newer{n}
			}
		}
	}
	if _, ok := doc["spec"]; ok {
		err = convert(steps, "App", doc)
	} else {
		err = convert(steps, "App", map[string]any{"spec": doc})
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// JSON is the document raw of kind, a file of an export say, in today's
// form. A list of objects takes the steps item by item.
func JSON(kind string, raw []byte) ([]byte, error) { return convertJSON(steps, kind, raw) }

// Stored is one object as a cell stored it (JSON), in today's form: of the
// cell's API, or a ConfigMap or Secret with settings. The backup of the
// settings holds them (E-872).
func Stored(raw []byte) (*unstructured.Unstructured, error) { return storedIn(steps, raw) }

func storedIn(steps [][]Change, raw []byte) (*unstructured.Unstructured, error) {
	v, err := object(raw)
	if err != nil {
		return nil, err
	}
	d := doc{Object: v}
	d.Kind, _ = v["kind"].(string)
	if d.Kind != "ConfigMap" && d.Kind != "Secret" {
		d.Resource = d.Kind
	}
	if err := d.convert(steps); err != nil {
		return nil, err
	}
	js, err := json.Marshal(d.Object)
	if err != nil {
		return nil, err
	}
	o := &unstructured.Unstructured{}
	if err := o.UnmarshalJSON(js); err != nil {
		return nil, err
	}
	return o, nil
}

func convertJSON(steps [][]Change, kind string, raw []byte) ([]byte, error) {
	if len(steps) == 0 || len(bytes.TrimSpace(raw)) == 0 {
		return raw, nil
	}
	v, err := decode(raw)
	if err != nil {
		return nil, err
	}
	docs, isList := v.([]any)
	if !isList {
		docs = []any{v}
	}
	for _, d := range docs {
		if m, ok := d.(map[string]any); ok {
			if err := convert(steps, kind, m); err != nil {
				return nil, err
			}
		}
	}
	return json.Marshal(v)
}

func object(js []byte) (map[string]any, error) {
	v, err := decode(js)
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	return m, nil
}

// decode keeps numbers as they are written: an int64 stays exact.
func decode(js []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(js))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("more than one JSON value")
	}
	return v, nil
}

// setting runs steps on the ConfigMap or Secret obj (kind ConfigMap or
// Secret, as JSON) of the system namespace.
func setting(steps [][]Change, kind, name string, obj map[string]any) error {
	data, ok := obj["data"].(map[string]any)
	if !ok {
		return nil
	}
	secret := kind == "Secret"
	text := func(v any) (string, error) {
		s, _ := v.(string)
		if !secret {
			return s, nil
		}
		b, err := base64.StdEncoding.DecodeString(s)
		return string(b), err
	}
	stored := func(s string) string {
		if secret {
			return base64.StdEncoding.EncodeToString([]byte(s))
		}
		return s
	}
	whole := kind + "/" + name
	for i := range steps {
		one := steps[i : i+1]
		texts := make(map[string]any, len(data))
		for k, v := range data {
			s, err := text(v)
			if err != nil {
				return fmt.Errorf("%s, key %s: %w", whole, k, err)
			}
			texts[k] = s
		}
		if err := convert(one, whole, texts); err != nil {
			return err
		}
		for k, v := range texts {
			for _, doc := range []string{whole + "/" + k, whole + "/*"} {
				if !touches(one, doc) {
					continue
				}
				js, err := convertJSON(one, doc, []byte(fmt.Sprint(v)))
				if err != nil {
					return fmt.Errorf("%s: %w", doc, err)
				}
				texts[k] = string(js)
			}
		}
		clear(data)
		for k, v := range texts {
			data[k] = stored(fmt.Sprint(v))
		}
	}
	return nil
}

func touches(steps [][]Change, kind string) bool {
	for _, s := range steps {
		for _, c := range s {
			if c.Kind == kind {
				return true
			}
		}
	}
	return false
}

// Covers tells whether a step takes care of path of kind: it moves, drops,
// fills or converts it, or an object above it.
func Covers(kind, path string) bool { return covers(steps, kind, path) }

func covers(steps [][]Change, kind, path string) bool {
	for _, s := range steps {
		for _, c := range s {
			if c.Kind != kind || c.op == value {
				continue
			}
			for _, p := range append([]string{c.To}, c.Paths...) {
				if p != "" && (path == p || strings.HasPrefix(path, p) && strings.ContainsRune(".[{", rune(path[len(p)]))) {
					return true
				}
			}
		}
	}
	return false
}

// CoversValue tells whether a step replaces the value word at path.
func CoversValue(kind, path, word string) bool {
	for _, s := range steps {
		for _, c := range s {
			if c.Kind == kind && c.op == value && c.Paths[0] == path && c.from == word {
				return true
			}
		}
	}
	return Covers(kind, path)
}

// Retired are the paths of kind that steps took away: none may come back,
// as the steps also run on documents of today.
func Retired(kind string) []string {
	var out []string
	for _, s := range steps {
		for _, c := range s {
			if c.Kind == kind && (c.op == rename || c.op == drop) {
				out = append(out, c.Paths[0])
			}
		}
	}
	return out
}

// Renamed are the names of kind that got another one, old to new.
func Renamed(kind string) map[string]string {
	out := map[string]string{}
	for _, s := range steps {
		for _, c := range s {
			if c.Kind == kind && c.op == rename {
				out[c.Paths[0]] = c.To
			}
		}
	}
	return out
}

// Kinds are the kinds the steps name.
func Kinds() []string {
	var out []string
	for _, s := range steps {
		for _, c := range s {
			out = append(out, c.Kind)
		}
	}
	return out
}
