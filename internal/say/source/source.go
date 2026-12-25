// Package source finds in the Go source what the platform says to people
// (E-1134). It starts where a text leaves the platform, a field marked with
// `said` or a call of the say package, and goes back to every literal that
// can get there: through variables, parameters, results and fields. Logs,
// queries, technical errors and what only agents read never come up, because
// nothing of them leads there.
//
// Only the words command and a test use it; no program of the platform does.
package source

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"sigs.k8s.io/yaml"

	apidoc "github.com/eigen-hq/eigen-platform/api"
)

// Tree is the platform's source, read and type-checked.
type Tree struct {
	root  string
	set   *token.FileSet
	info  *types.Info
	files []*ast.File
	own   map[string]*types.Package
	// given holds what a variable, a field, a parameter or a result gets;
	// keyed are the variables that stand for annotations.
	given map[*types.Var][]gift
	keyed map[string]*types.Var
	// bodies are the functions of the tree, by their signature.
	bodies map[*types.Signature]ast.Node
	// entered and held keep what was asked for before.
	entered map[visited]*call
	held    map[visited][]string
	// contract are the sentences of the API's operations (apidoc.InWords).
	contract []ast.Expr
}

// gift is one thing a variable gets: an expression, the nth value of a call,
// the argument at a place of a call, or what another variable gets.
type gift struct {
	x    ast.Expr
	nth  int
	call *ast.CallExpr
	at   int
	of   *types.Var
}

type byPath func(string) (*types.Package, error)

func (f byPath) Import(path string) (*types.Package, error) { return f(path) }

// sayPackage is where texts are said in another language.
const sayPackage = "/internal/say"

// Load reads the packages below internal and api of the repository at root.
func Load(root string) (*Tree, error) {
	list := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Export,Dir,GoFiles,Module", "./internal/...", "./api/...")
	list.Dir = root
	var said bytes.Buffer
	list.Stderr = &said
	out, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, said.String())
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	t := &Tree{
		root: root, set: token.NewFileSet(), own: map[string]*types.Package{},
		info:  &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Implicits: map[ast.Node]types.Object{}},
		given: map[*types.Var][]gift{}, keyed: map[string]*types.Var{}, bodies: map[*types.Signature]ast.Node{}, entered: map[visited]*call{}, held: map[visited][]string{},
	}
	exports := map[string]string{}
	others := importer.ForCompiler(t.set, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	check := types.Config{Importer: byPath(func(path string) (*types.Package, error) {
		if p := t.own[path]; p != nil {
			return p, nil
		}
		return others.Import(path)
	})}
	// A package comes after those it uses.
	for d := json.NewDecoder(bytes.NewReader(out)); ; {
		var p struct {
			ImportPath, Export, Dir string
			GoFiles                 []string
			Module                  *struct{ Main bool }
		}
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return t, t.readContract()
		} else if err != nil {
			return nil, err
		}
		if p.Module == nil || !p.Module.Main {
			exports[p.ImportPath] = p.Export
			continue
		}
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(t.set, filepath.Join(p.Dir, name), nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		if t.own[p.ImportPath], err = check.Check(p.ImportPath, t.set, files, t.info); err != nil {
			return nil, err
		}
		if strings.HasSuffix(p.ImportPath, sayPackage) {
			continue // its own words are German already
		}
		t.files = append(t.files, files...)
		for _, f := range files {
			t.read(f, nil)
		}
	}
}

// readContract takes what the API's contract says to people: what an
// operation does, for whoever decides on it or reads what an app may do, and
// why one needs their yes. Reads the platform makes by itself never show.
func (t *Tree) readContract() error {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := yaml.Unmarshal(apidoc.OpenAPI, &doc); err != nil {
		return fmt.Errorf("openapi.yaml: %w", err)
	}
	src := string(apidoc.OpenAPI)
	file := t.set.AddFile(filepath.Join(t.root, "api", "openapi.yaml"), -1, len(src))
	file.SetLinesForContent(apidoc.OpenAPI)
	literal := func(s string, after int) ast.Expr {
		x := &ast.BasicLit{ValuePos: file.Pos(after), Kind: token.STRING, Value: strconv.Quote(s)}
		t.info.Types[x] = types.TypeAndValue{Type: types.Typ[types.String], Value: constant.MakeString(s)}
		return x
	}
	// In order, so that a sentence said twice always has the same place.
	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		item := doc.Paths[path]
		for _, method := range slices.Sorted(maps.Keys(item)) {
			raw := item[method]
			var op struct {
				ID          string `json:"operationId"`
				Description string `json:"description"`
				Closed      string `json:"x-closed"`
				NeedsYes    string `json:"x-needs-yes"`
				Assistant   bool   `json:"x-assistant"`
				App         bool   `json:"x-app"`
				ForPerson   bool   `json:"x-for-person"`
			}
			if method == "parameters" || json.Unmarshal(raw, &op) != nil || op.ID == "" || op.Closed != "" {
				continue
			}
			at := max(0, strings.Index(src, "operationId: "+op.ID+"\n"))
			if method != "get" || op.Assistant || op.App || op.ForPerson {
				t.contract = append(t.contract, literal(apidoc.InWords(op.Description), at))
			}
			if op.NeedsYes != "" {
				t.needsYes(literal(op.NeedsYes, at))
			}
		}
	}
	slices.SortFunc(t.contract, func(a, b ast.Expr) int { return int(a.Pos() - b.Pos()) })
	return nil
}

// needsYes gives x to the fields that hold why an operation needs a yes.
func (t *Tree) needsYes(x ast.Expr) {
	for _, o := range t.info.Defs {
		if v, ok := o.(*types.Var); ok && v.IsField() && v.Name() == "NeedsYes" {
			t.give(v, gift{x: x})
		}
	}
}

// place is the file below the root and the line of a position.
func (t *Tree) place(p token.Pos) (string, int) {
	at := t.set.Position(p)
	rel, err := filepath.Rel(t.root, at.Filename)
	if err != nil {
		return at.Filename, at.Line
	}
	return filepath.ToSlash(rel), at.Line
}

// read notes what everything below a node is given; in is the function the
// node stands in.
func (t *Tree) read(n ast.Node, in *types.Signature) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if f, ok := t.info.Defs[n.Name].(*types.Func); ok && n.Body != nil {
				t.bodies[f.Signature()] = n
				t.read(n.Body, f.Signature())
			}
			return false
		case *ast.FuncLit:
			if s, ok := t.info.TypeOf(n).(*types.Signature); ok {
				t.bodies[s] = n
				t.read(n.Body, s)
			}
			return false
		case *ast.AssignStmt:
			t.assign(n.Lhs, n.Rhs)
		case *ast.ValueSpec:
			to := make([]ast.Expr, len(n.Names))
			for i, name := range n.Names {
				to[i] = name
			}
			t.assign(to, n.Values)
		case *ast.RangeStmt:
			for _, to := range []ast.Expr{n.Key, n.Value} {
				if to != nil && textual(t.info.TypeOf(to)) {
					t.give(t.slot(to), gift{x: n.X})
				}
			}
		case *ast.ReturnStmt:
			if in == nil {
				return true
			}
			for i := range in.Results().Len() {
				switch {
				case len(n.Results) == in.Results().Len():
					t.give(in.Results().At(i), gift{x: n.Results[i]})
				case len(n.Results) == 1:
					t.give(in.Results().At(i), gift{x: n.Results[0], nth: i})
				}
			}
		case *ast.CompositeLit:
			t.fields(n)
		case *ast.CallExpr:
			t.arguments(n)
		}
		return true
	})
}

func (t *Tree) give(v *types.Var, g gift) {
	if v != nil {
		t.given[v] = append(t.given[v], g)
		t.pass(v.Type(), g.x)
	}
}

// pass ties a function handed on as a value to the type it is then called
// by: it gets what such a call gives, and the call answers what it returns.
func (t *Tree) pass(to types.Type, x ast.Expr) {
	as, ok := to.Underlying().(*types.Signature)
	if !ok || x == nil {
		return
	}
	own := t.function(x)
	if own == nil || own == as || own.Params().Len() != as.Params().Len() || own.Results().Len() != as.Results().Len() {
		return
	}
	for i := range as.Params().Len() {
		if isString(as.Params().At(i).Type()) {
			t.given[own.Params().At(i)] = append(t.given[own.Params().At(i)], gift{of: as.Params().At(i)})
		}
	}
	for i := range as.Results().Len() {
		if isString(as.Results().At(i).Type()) {
			t.given[as.Results().At(i)] = append(t.given[as.Results().At(i)], gift{of: own.Results().At(i)})
		}
	}
}

func isString(x types.Type) bool {
	b, ok := x.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// function is the signature of the function an expression names or holds.
func (t *Tree) function(x ast.Expr) *types.Signature {
	x = ast.Unparen(x)
	var o types.Object
	switch x := x.(type) {
	case *ast.Ident:
		o = t.info.Uses[x]
	case *ast.SelectorExpr:
		o = t.info.Uses[x.Sel]
	}
	if f, ok := o.(*types.Func); ok {
		return f.Origin().Signature()
	}
	if t.info.TypeOf(x) == nil {
		return nil
	}
	s, _ := t.info.TypeOf(x).Underlying().(*types.Signature)
	return s
}

// below is the variable that stands for an annotation: what one part writes
// there another reads. Its key has a / in it, or a variable of a package
// holds it.
func (t *Tree) below(key ast.Expr) *types.Var {
	s, ok := t.constant(key)
	if v := t.slot(key); !ok && v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
		s = v.Pkg().Path() + "." + v.Name()
	}
	if !strings.Contains(s, "/") {
		return nil
	}
	if t.keyed[s] == nil {
		t.keyed[s] = types.NewVar(token.NoPos, nil, s, types.Typ[types.String])
	}
	return t.keyed[s]
}

func (t *Tree) assign(to, from []ast.Expr) {
	for i, l := range to {
		if x, ok := l.(*ast.IndexExpr); ok && len(from) == len(to) {
			t.give(t.below(x.Index), gift{x: from[i]})
		}
		switch {
		case len(from) == len(to):
			t.give(t.slot(l), gift{x: from[i]})
		case len(from) == 1:
			t.give(t.slot(l), gift{x: from[0], nth: i})
		}
	}
}

// slot is the variable an expression reads or sets: a field, or whatever
// holds the element it means.
func (t *Tree) slot(e ast.Expr) *types.Var {
	switch e := e.(type) {
	case *ast.Ident:
		if v, ok := t.info.ObjectOf(e).(*types.Var); ok {
			return v.Origin()
		}
	case *ast.SelectorExpr:
		o := t.info.Uses[e.Sel]
		if s := t.info.Selections[e]; s != nil {
			o = s.Obj()
		}
		if v, ok := o.(*types.Var); ok {
			return v.Origin()
		}
	case *ast.IndexExpr:
		return t.slot(e.X)
	case *ast.SliceExpr:
		return t.slot(e.X)
	case *ast.StarExpr:
		return t.slot(e.X)
	case *ast.ParenExpr:
		return t.slot(e.X)
	case *ast.UnaryExpr:
		return t.slot(e.X)
	}
	return nil
}

// fields notes what a struct written out gives its fields, and a map its
// keys.
func (t *Tree) fields(n *ast.CompositeLit) {
	s, ok := under(t.info.TypeOf(n)).(*types.Struct)
	if !ok {
		for _, el := range n.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok && textual(t.info.TypeOf(kv.Value)) {
				t.give(t.below(kv.Key), gift{x: kv.Value})
			}
		}
		return
	}
	for i, el := range n.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if name, ok := kv.Key.(*ast.Ident); ok {
				t.give(t.slot(name), gift{x: kv.Value})
			}
		} else if i < s.NumFields() {
			t.give(s.Field(i).Origin(), gift{x: el})
		}
	}
}

func under(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	return t.Underlying()
}

// callee is the function a call names, if it names one, and its signature.
func (t *Tree) callee(c *ast.CallExpr) (*types.Func, *types.Signature) {
	fun := ast.Unparen(c.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	var o types.Object
	switch x := fun.(type) {
	case *ast.Ident:
		o = t.info.Uses[x]
	case *ast.SelectorExpr:
		o = t.info.Uses[x.Sel]
	}
	if f, ok := o.(*types.Func); ok {
		f = f.Origin()
		return f, f.Signature()
	}
	if at := t.info.Types[c.Fun]; at.IsType() || at.IsBuiltin() {
		return nil, nil
	}
	s, _ := under(t.info.TypeOf(c.Fun)).(*types.Signature)
	return nil, s
}

// arguments notes what a call gives the parameters of its function, and what
// it writes into a text that is put together piece by piece.
func (t *Tree) arguments(c *ast.CallExpr) {
	f, s := t.callee(c)
	if s == nil {
		return
	}
	for i := range c.Args {
		t.give(parameter(s, i), gift{x: c.Args[i], call: c, at: i})
	}
	sel, _ := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if sel != nil && s.Recv() != nil {
		t.give(s.Recv(), gift{x: sel.X})
	}
	if f == nil || f.Pkg() == nil || len(c.Args) == 0 {
		return
	}
	switch f.FullName() {
	case "k8s.io/apimachinery/pkg/apis/meta/v1.SetMetaDataAnnotation":
		t.give(t.below(c.Args[1]), gift{x: c.Args[2]})
	case "(*strings.Builder).WriteString", "(*bytes.Buffer).WriteString":
		t.give(t.slot(sel.X), gift{x: c.Args[0]})
	case "fmt.Fprintf", "fmt.Fprint", "fmt.Fprintln", "io.WriteString":
		for i := 1; i < len(c.Args); i++ {
			t.give(t.slot(c.Args[0]), gift{x: c.Args[i], call: c, at: i})
		}
	}
}

// parameter is the one the ith argument goes to.
func parameter(s *types.Signature, i int) *types.Var {
	n := s.Params().Len()
	if n == 0 || i >= n && !s.Variadic() {
		return nil
	}
	return s.Params().At(min(i, n-1))
}

// textual tells whether values of a type hold text: strings, errors, and
// lists and maps of them.
func textual(x types.Type) bool {
	if x == nil {
		return false
	}
	switch u := x.Underlying().(type) {
	case *types.Basic:
		return u.Info()&types.IsString != 0
	case *types.Slice:
		return textual(u.Elem())
	case *types.Array:
		return textual(u.Elem())
	case *types.Map:
		return textual(u.Elem())
	case *types.Pointer:
		return textual(u.Elem())
	case *types.Interface:
		return true
	}
	return false
}

// constant is the text an expression always has.
func (t *Tree) constant(e ast.Expr) (string, bool) {
	v := t.info.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(v), true
}

// ---- back to the literals ----

// call is the one a function was entered by: its parameters are then what
// this call gives, not what any call gives.
type call struct {
	of   *ast.CallExpr
	sig  *types.Signature
	body ast.Node
	up   *call
	deep int
}

// filled is the call whose arguments fill a format, if one does.
type filled struct {
	by *ast.CallExpr
	at int
	in *call
}

// spring is where a text comes from: an expression that says something.
type spring struct {
	x  ast.Expr
	in *call
	by filled
	// near is one that what holds a name can be: its own words count, not
	// what others put into it.
	near bool
}

type visited struct {
	v  *types.Var
	in *call
	x  ast.Expr
}

// walk goes back from a value to the texts it can hold.
type walk struct {
	*Tree
	seen  map[visited]bool
	found func(spring)
	// near stays with the variables of functions.
	near bool
}

// names are fields that hold a name or a value of the code: no sentence
// comes from there.
var names = regexp.MustCompile(`^(Name|GenerateName|Namespace|ID|UID|Username|Email|Mail|Host|Hostname|URL|Address|Domain|Version|Image|Digest|Key|Path|Repo|Ref|Branch|Commit|File|Folder|Tag|Labels|Annotations|Subdomain|Phase|Kind|Type|APIVersion|Data|StringData|Command|Args|Operation|Code|Raw)$`)

const deepest = 3

func (w *walk) variable(v *types.Var, in *call) {
	if v == nil || w.seen[visited{v: v, in: in}] || v.IsField() && len(w.seen) > 0 && (w.near || names.MatchString(v.Name())) {
		return
	}
	w.open(v, in)
}

// open is variable for a field that is known to hold more than a name.
func (w *walk) open(v *types.Var, in *call) {
	w.seen[visited{v: v, in: in}] = true
	// A variable of a function around the one that was called belongs to the
	// call before.
	for in != nil && (v.Pos() < in.body.Pos() || v.Pos() > in.body.End()) {
		in = in.up
	}
	if in != nil {
		if gifts, ok := in.gives(v); ok {
			for _, g := range gifts {
				w.gift(g, in.up)
			}
			return
		}
	}
	for _, g := range w.given[v] {
		if g.call == nil || !w.near {
			w.gift(g, in)
		}
	}
}

// gives is what a call gives a parameter of its function.
func (c *call) gives(v *types.Var) ([]gift, bool) {
	if v == c.sig.Recv() {
		if sel, ok := ast.Unparen(c.of.Fun).(*ast.SelectorExpr); ok {
			return []gift{{x: sel.X}}, true
		}
	}
	n := c.sig.Params().Len()
	for i := range n {
		if c.sig.Params().At(i) != v {
			continue
		}
		var out []gift
		for j := i; j < len(c.of.Args) && (j == i || i == n-1 && c.sig.Variadic()); j++ {
			out = append(out, gift{x: c.of.Args[j], call: c.of, at: j})
		}
		return out, true
	}
	return nil, false
}

func (w *walk) gift(g gift, in *call) {
	if g.of != nil {
		w.variable(g.of, nil)
		return
	}
	var by filled
	if g.call != nil && w.formats(g.call, g.at) {
		by = filled{g.call, g.at, in}
	}
	if c, ok := ast.Unparen(g.x).(*ast.CallExpr); ok && g.nth > 0 {
		w.result(c, g.nth, in, by)
		return
	}
	w.value(g.x, in, by)
}

// formats tells whether an argument of a call is a format for those after it.
func (t *Tree) formats(c *ast.CallExpr, at int) bool {
	_, s := t.callee(c)
	if s == nil || !s.Variadic() || at != s.Params().Len()-2 {
		return false
	}
	rest, ok := s.Params().At(at + 1).Type().Underlying().(*types.Slice)
	if !ok {
		return false
	}
	_, any := rest.Elem().Underlying().(*types.Interface)
	return any
}

func (w *walk) value(e ast.Expr, in *call, by filled) {
	e = ast.Unparen(e)
	if s, ok := w.constant(e); ok {
		// "%d %s" has its words from what fills it.
		if wordy.MatchString(s) || by.by != nil && strings.Contains(s, "%s") {
			w.found(spring{x: e, in: in, by: by})
		}
		return
	}
	switch x := e.(type) {
	case *ast.BinaryExpr:
		if x.Op == token.ADD && textual(w.info.TypeOf(x)) {
			w.found(spring{x: x, in: in, by: by})
		}
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.StarExpr:
		if v := w.slot(x); v != nil {
			if i, ok := x.(*ast.IndexExpr); ok && v.IsField() && names.MatchString(v.Name()) {
				w.variable(w.below(i.Index), in)
				return
			}
			// A format in a variable is filled by the call that uses it.
			if by.by != nil {
				w.through(v, in, by)
				return
			}
			w.variable(v, in)
		} else if i, ok := x.(*ast.IndexExpr); ok {
			w.value(i.X, in, by)
		}
	case *ast.UnaryExpr:
		w.value(x.X, in, by)
	case *ast.TypeAssertExpr:
		w.value(x.X, in, by)
	case *ast.CallExpr:
		w.result(x, 0, in, by)
	case *ast.CompositeLit:
		if _, ok := under(w.info.TypeOf(x)).(*types.Struct); ok {
			w.speaks(w.info.TypeOf(x))
			return
		}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			w.value(el, in, by)
		}
	}
}

// through is variable for a format, whose filling stays with it unless a
// parameter brings its own.
func (w *walk) through(v *types.Var, in *call, by filled) {
	at := visited{v: v, in: in, x: by.by}
	if w.seen[at] {
		return
	}
	w.seen[at] = true
	gifts := w.given[v]
	up := in
	if in != nil {
		if own, ok := in.gives(v); ok {
			gifts, up = own, in.up
		}
	}
	for _, g := range gifts {
		if g.call != nil && w.formats(g.call, g.at) || g.nth > 0 || g.of != nil {
			w.gift(g, up)
		} else {
			w.value(g.x, up, by)
		}
	}
}

// speaks goes on with what an error of the platform's says.
func (w *walk) speaks(x types.Type) {
	if p, ok := x.(*types.Pointer); ok {
		x = p.Elem()
	}
	o, _, _ := types.LookupFieldOrMethod(types.NewPointer(x), true, nil, "Error")
	if f, ok := o.(*types.Func); ok && w.bodies[f.Origin().Signature()] != nil {
		w.variable(f.Origin().Signature().Results().At(0), nil)
	}
}

// result goes on with the nth value of a call.
func (w *walk) result(c *ast.CallExpr, nth int, in *call, by filled) {
	if w.info.Types[c.Fun].IsType() {
		w.value(c.Args[0], in, by)
		return
	}
	f, s := w.callee(c)
	if s == nil {
		// What comes with the language: append, min, max.
		for _, a := range c.Args {
			if textual(w.info.TypeOf(a)) {
				w.value(a, in, by)
			}
		}
		return
	}
	if f != nil && f.FullName() == "github.com/eigen-hq/eigen-platform/api.InWords" {
		for _, x := range w.contract {
			w.value(x, nil, filled{})
		}
		return
	}
	if body := w.bodies[s]; body != nil && nth < s.Results().Len() {
		w.variable(s.Results().At(nth), w.enter(c, s, body, in))
		return
	}
	if f == nil && nth < s.Results().Len() {
		// A function in a variable: whichever it can be.
		w.variable(s.Results().At(nth), nil)
		return
	}
	if f == nil || f.Pkg() == nil {
		// What an error says, whoever made it.
		if f != nil && f.Name() == "Error" {
			w.value(ast.Unparen(c.Fun).(*ast.SelectorExpr).X, in, filled{})
		}
		return
	}
	name := f.FullName()
	switch f.Pkg().Path() {
	case "errors":
		// An error with a sentence of ours is for people; those of the code
		// start small.
		if said, ok := w.constant(c.Args[0]); f.Name() == "New" && (!ok || sentenced(said)) {
			w.value(c.Args[0], in, filled{})
		}
		return
	case "fmt":
		switch f.Name() {
		case "Sprintf":
			w.value(c.Args[0], in, filled{c, 0, in})
			return
		case "Errorf":
			if said, ok := w.constant(c.Args[0]); ok && sentenced(said) {
				w.value(c.Args[0], in, filled{c, 0, in})
			}
			return
		case "Sprint", "Sprintln":
		default:
			return
		}
	case "strings", "bytes", "cmp", "slices", "maps", "html", "unicode/utf8", "strconv", "encoding/json":
		if sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok && (name == "(*strings.Builder).String" || name == "(*bytes.Buffer).String" || name == "(*bytes.Buffer).Bytes") {
			w.variable(w.slot(sel.X), in)
			return
		}
	default:
		return
	}
	if strings.HasSuffix(name, ".Replace") || strings.HasSuffix(name, ".ReplaceAll") || strings.HasSuffix(name, ".Join") {
		w.value(c.Args[0], in, by)
		return
	}
	for _, a := range c.Args {
		if textual(w.info.TypeOf(a)) {
			w.value(a, in, by)
		}
	}
}

// sentenced tells of a text that starts as a sentence does.
func sentenced(s string) bool {
	r := []rune(s)
	return len(r) > 1 && unicode.IsUpper(r[0]) && !unicode.IsUpper(r[1]) && !strings.HasPrefix(s, "ConfigMap ")
}

// enter is a call as the way into its function, the same one each time.
func (w *walk) enter(c *ast.CallExpr, s *types.Signature, body ast.Node, in *call) *call {
	deep := 0
	if in != nil {
		deep = in.deep + 1
	}
	if deep > deepest {
		return nil
	}
	at := visited{x: c, in: in}
	if w.entered[at] == nil {
		w.entered[at] = &call{of: c, sig: s, body: body, up: in, deep: deep}
	}
	return w.entered[at]
}

func (t *Tree) walk(found func(spring)) *walk {
	return &walk{Tree: t, seen: map[visited]bool{}, found: found}
}
