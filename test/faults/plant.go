//go:build linux

package main

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// helper is what the planted code calls. It is laid into the module of the
// tested code for the build alone (go's -overlay), never into its folder.
//
//go:embed helper.txt
var helper string

const helperDir = "internal/zzfault"

// fault is one small mistake somebody could make.
type fault struct {
	ID   int    `json:"id"`
	File string `json:"file"` // below the module
	Line int    `json:"line"`
	Func string `json:"func"`
	Kind string `json:"kind"`
	Code string `json:"code"`
}

type edit struct {
	at, end int // what it replaces; the same for an insertion
	text    string
	suffix  bool
	depth   int
	fault   int // goes with it when the compiler refuses it
}

type planter struct {
	pkg    *packages.Package
	root   string
	faults []fault
	refuse map[int]bool // faults the compiler does not take

	src   []byte
	file  *token.File
	name  string
	fn    string
	sig   *types.Signature
	edits []edit
	depth int
}

// load reads a package with its types, the tests of it as well.
func load(dir, pattern string) (pkg *packages.Package, module, root string, err error) {
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule | packages.NeedImports | packages.NeedDeps | packages.NeedTypesSizes}, pattern)
	if err != nil {
		return nil, "", "", err
	}
	if len(pkgs) != 1 || len(pkgs[0].Errors) > 0 {
		return nil, "", "", fmt.Errorf("%s: %d packages, %v", pattern, len(pkgs), pkgs[0].Errors)
	}
	return pkgs[0], pkgs[0].Module.Path, pkgs[0].Module.Dir, nil
}

var generated = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

// plant writes the package with every fault in it, each one asleep.
func (p *planter) plant(f *ast.File, path string) ([]byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if generated.Match(src) {
		return nil, nil
	}
	p.src, p.file, p.edits = src, p.pkg.Fset.File(f.Pos()), nil
	if p.name, err = filepath.Rel(p.root, path); err != nil {
		return nil, err
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		p.fn = fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			p.fn = "(" + p.text(fn.Recv.List[0].Type) + ")." + p.fn
		}
		obj, _ := p.pkg.TypesInfo.Defs[fn.Name].(*types.Func)
		if obj == nil {
			continue
		}
		p.sig = obj.Signature()
		p.block(fn.Body.List)
	}
	if len(p.edits) == 0 {
		return nil, nil
	}
	return p.apply(f, "zzfault"), nil
}

// apply writes the edits into the source, and the import right after the
// package's name, so that every line keeps its number.
func (p *planter) apply(f *ast.File, _ string) []byte {
	at := p.file.Offset(f.Name.End())
	p.edits = append(p.edits, edit{at: at, end: at, text: fmt.Sprintf("; import zzfault %q", p.pkg.Module.Path+"/"+helperDir)})
	slices.SortStableFunc(p.edits, func(a, b edit) int {
		if a.at != b.at {
			return cmp.Compare(a.at, b.at)
		}
		if a.suffix != b.suffix {
			if a.suffix {
				return -1
			}
			return 1
		}
		if a.suffix {
			return cmp.Compare(b.depth, a.depth)
		}
		return cmp.Compare(a.depth, b.depth)
	})
	var out bytes.Buffer
	last := 0
	for _, e := range p.edits {
		if p.refuse[e.fault] {
			continue
		}
		out.Write(p.src[last:e.at])
		out.WriteString(e.text)
		last = e.end
	}
	out.Write(p.src[last:])
	return out.Bytes()
}

func (p *planter) text(n ast.Node) string {
	return string(p.src[p.file.Offset(n.Pos()):p.file.Offset(n.End())])
}

func (p *planter) add(n ast.Node, kind string) int {
	code := strings.Join(strings.Fields(p.text(n)), " ")
	if len(code) > 160 {
		code = code[:160] + " …"
	}
	p.faults = append(p.faults, fault{ID: len(p.faults) + 1, File: p.name, Line: p.file.Line(n.Pos()), Func: p.fn, Kind: kind, Code: code})
	return len(p.faults)
}

func (p *planter) around(id int, n ast.Node, before, after string) {
	p.edits = append(p.edits, edit{at: p.file.Offset(n.Pos()), end: p.file.Offset(n.Pos()), text: before, depth: p.depth, fault: id},
		edit{at: p.file.Offset(n.End()), end: p.file.Offset(n.End()), text: after, suffix: true, depth: p.depth, fault: id})
}

func (p *planter) block(list []ast.Stmt) {
	for _, s := range list {
		p.stmt(s, true)
	}
}

// quiet are calls whose absence no test should have to notice, or without
// which a test only hangs.
var quiet = regexp.MustCompile(`(?i)(^|\.)(lock|unlock|rlock|runlock|wait|done|add|info|warn|error|debug|printf?|println|fprintf|fprintln|log|close|stop|cancel|panic|fatal|fatalf|exit|sleep|gosched|flush|reset|release|recordevent|event|eventf|observe|inc|set)$`)

func (p *planter) stmt(s ast.Stmt, whole bool) {
	p.depth++
	defer func() { p.depth-- }()
	switch s := s.(type) {
	case *ast.BlockStmt:
		p.block(s.List)
	case *ast.LabeledStmt:
		p.stmt(s.Stmt, false)
	case *ast.IfStmt:
		if s.Init != nil {
			p.stmt(s.Init, false)
		}
		p.cond(s.Cond, true, true)
		p.block(s.Body.List)
		if s.Else != nil {
			p.stmt(s.Else, false)
		}
	case *ast.ForStmt:
		if s.Cond != nil {
			p.exprs(s.Cond)
		}
		p.block(s.Body.List)
	case *ast.RangeStmt:
		p.exprs(s.X)
		p.block(s.Body.List)
	case *ast.SwitchStmt:
		if s.Init != nil {
			p.stmt(s.Init, false)
		}
		if s.Tag != nil {
			p.exprs(s.Tag)
		}
		for _, c := range s.Body.List {
			c := c.(*ast.CaseClause)
			if s.Tag == nil {
				for _, e := range c.List {
					p.cond(e, true, true)
				}
			}
			p.block(c.Body)
		}
	case *ast.TypeSwitchStmt:
		for _, c := range s.Body.List {
			p.block(c.(*ast.CaseClause).Body)
		}
	case *ast.SelectStmt:
		for _, c := range s.Body.List {
			p.block(c.(*ast.CommClause).Body)
		}
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if ok && whole && !quiet.MatchString(strings.TrimSpace(p.text(call.Fun))) {
			id := p.add(s, "left out")
			p.around(id, s, fmt.Sprintf("if !zzfault.On(%d) { ", id), " }")
		}
		p.exprs(s.X)
	case *ast.AssignStmt:
		if s.Tok != token.DEFINE && whole && !blank(s.Lhs) {
			id := p.add(s, "left out")
			p.around(id, s, fmt.Sprintf("if !zzfault.On(%d) { ", id), " }")
		}
		for _, e := range s.Rhs {
			p.exprs(e)
		}
	case *ast.IncDecStmt:
		if whole {
			id := p.add(s, "left out")
			p.around(id, s, fmt.Sprintf("if !zzfault.On(%d) { ", id), " }")
		}
	case *ast.DeferStmt:
		p.exprs(s.Call)
	case *ast.GoStmt:
		p.exprs(s.Call)
	case *ast.ReturnStmt:
		p.returns(s)
	case *ast.DeclStmt:
		if d, ok := s.Decl.(*ast.GenDecl); ok && d.Tok == token.VAR {
			for _, sp := range d.Specs {
				for _, e := range sp.(*ast.ValueSpec).Values {
					p.exprs(e)
				}
			}
		}
	}
}

func blank(list []ast.Expr) bool {
	for _, e := range list {
		if id, ok := e.(*ast.Ident); !ok || id.Name != "_" {
			return false
		}
	}
	return true
}

func (p *planter) constant(e ast.Expr) bool { return p.pkg.TypesInfo.Types[e].Value != nil }

func (p *planter) typeOf(e ast.Expr) types.Type { return p.pkg.TypesInfo.TypeOf(e) }

func isBool(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && (b.Kind() == types.Bool || b.Kind() == types.UntypedBool)
}

func isNil(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

// anError tells "err != nil" apart: that a program goes on after an error
// nobody made in a test is not what the tests are for.
func (p *planter) anError(e ast.Expr) bool {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	return ok && b.Op == token.NEQ && isNil(b.Y) && types.Identical(p.typeOf(b.X), types.Universe.Lookup("error").Type())
}

// cond plants what a condition can be wrong in: always true, always false,
// and each part of an "and" or "or" that does not count.
func (p *planter) cond(e ast.Expr, always, never bool) {
	p.depth++
	defer func() { p.depth-- }()
	bare := ast.Unparen(e)
	if p.constant(e) || !isBool(p.typeOf(e)) {
		return
	}
	if p.anError(e) {
		never = false
	}
	b, both := bare.(*ast.BinaryExpr)
	both = both && (b.Op == token.LAND || b.Op == token.LOR)
	if both {
		and := b.Op == token.LAND
		always, never = always && !and, never && and
	}
	yes, no := 0, 0
	if always {
		yes = p.add(e, "always")
	}
	if never {
		no = p.add(e, "never")
	}
	if yes+no > 0 {
		p.around(max(yes, no), e, fmt.Sprintf("zzfault.B(%d, %d, ", yes, no), ")")
	}
	if both {
		and := b.Op == token.LAND
		for _, part := range []ast.Expr{b.X, b.Y} {
			if q, ok := ast.Unparen(part).(*ast.BinaryExpr); ok && q.Op == b.Op {
				p.parts(q, and)
				continue
			}
			p.cond(part, and, !and)
		}
		return
	}
	p.exprs(bare)
}

func (p *planter) parts(b *ast.BinaryExpr, and bool) {
	for _, part := range []ast.Expr{b.X, b.Y} {
		if q, ok := ast.Unparen(part).(*ast.BinaryExpr); ok && q.Op == b.Op {
			p.parts(q, and)
			continue
		}
		p.cond(part, and, !and)
	}
}

func ordered(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsInteger|types.IsFloat) != 0 && b.Info()&types.IsUntyped == 0
}

// exprs plants what is wrong inside an expression: a limit one off, plus for
// minus, and all that stands in a function written in place.
func (p *planter) exprs(e ast.Expr) {
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			was := p.sig
			p.sig, _ = p.typeOf(n).(*types.Signature)
			if p.sig != nil {
				p.block(n.Body.List)
			}
			p.sig = was
			return false
		case *ast.BinaryExpr:
			if p.constant(n) {
				return false
			}
			var call string
			switch n.Op {
			case token.LSS, token.LEQ, token.GTR, token.GEQ:
				call = map[token.Token]string{token.LSS: "Lt", token.LEQ: "Le", token.GTR: "Gt", token.GEQ: "Ge"}[n.Op]
			case token.ADD, token.SUB:
				call = map[token.Token]string{token.ADD: "Plus", token.SUB: "Minus"}[n.Op]
			}
			x, y := p.typeOf(n.X), p.typeOf(n.Y)
			if call == "" || !ordered(x) && !ordered(y) {
				return true
			}
			t := x
			if !ordered(x) {
				t = y
			}
			name := types.TypeString(t, p.qualify)
			if strings.Contains(name, "?") {
				return true
			}
			p.depth++
			id := p.add(n, map[bool]string{true: "limit", false: "sum"}[call[0] == 'L' || call[0] == 'G'])
			p.around(id, n, fmt.Sprintf("zzfault.%s[%s](%d, ", call, name, id), ")")
			at := p.file.Offset(n.OpPos)
			p.edits = append(p.edits, edit{at: at, end: at + len(n.Op.String()), text: ",", depth: p.depth, fault: id})
			p.exprs(n.X)
			p.exprs(n.Y)
			p.depth--
			return false
		}
		return true
	})
}

// qualify names a type as the file at hand can write it; "?" if it cannot.
func (p *planter) qualify(o *types.Package) string {
	if o == p.pkg.Types {
		return ""
	}
	for _, f := range p.pkg.Syntax {
		if p.pkg.Fset.File(f.Pos()) != p.file {
			continue
		}
		for _, im := range f.Imports {
			if strings.Trim(im.Path.Value, `"`) == o.Path() {
				if im.Name != nil {
					return im.Name.Name
				}
				return o.Name()
			}
		}
	}
	return "?"
}

// returns plants an answer that is empty, the other way round, or without
// its error.
func (p *planter) returns(s *ast.ReturnStmt) {
	res := p.sig.Results()
	if res.Len() != len(s.Results) {
		for _, e := range s.Results {
			p.exprs(e)
		}
		return
	}
	for i, e := range s.Results {
		want, have := res.At(i).Type(), p.typeOf(e)
		p.depth++
		switch {
		case isNil(e) || have == nil:
		case !calls(e) && slices.ContainsFunc(s.Results, calls):
			// "return doc, json.Unmarshal(b, &doc)" lives on the call going first.
		case types.Identical(want, types.Universe.Lookup("error").Type()):
			if id, ok := ast.Unparen(e).(*ast.Ident); ok && id.Name == "err" {
				break // handing on what went wrong elsewhere
			}
			id := p.add(e, "no error")
			p.around(id, e, fmt.Sprintf("zzfault.Z[error](%d, ", id), ")")
		case isBool(want) && isBool(have):
			id := p.add(e, "opposite")
			p.around(id, e, fmt.Sprintf("zzfault.N(%d, ", id), ")")
		case types.Identical(want, have) && !p.constant(e) && !empty(e):
			id := p.add(e, "empty")
			p.around(id, e, fmt.Sprintf("zzfault.Z(%d, ", id), ")")
		}
		p.exprs(e)
		p.depth--
	}
}

func calls(e ast.Expr) (yes bool) {
	ast.Inspect(e, func(n ast.Node) bool {
		_, is := n.(*ast.CallExpr)
		yes = yes || is
		return !yes
	})
	return yes
}

// empty is an answer that is nothing already.
func empty(e ast.Expr) bool {
	c, ok := ast.Unparen(e).(*ast.CompositeLit)
	return ok && len(c.Elts) == 0
}

// hook lets the helper know when a test begins and ends.
func hook(src []byte, f *ast.File, file *token.File, module string) []byte {
	p := planter{src: src, file: file, pkg: &packages.Package{Module: &packages.Module{Path: module}}}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Name.Name == "TestMain" || len(fn.Type.Params.List) != 1 {
			continue
		}
		if len(fn.Type.Params.List[0].Names) != 1 || !strings.HasSuffix(p.text(fn.Type.Params.List[0].Type), "testing.T") {
			continue
		}
		t := fn.Type.Params.List[0].Names[0]
		name := t.Name
		if name == "_" {
			name = "zzt"
			at := file.Offset(t.Pos())
			p.edits = append(p.edits, edit{at: at, end: at + 1, text: name})
		}
		at := file.Offset(fn.Body.Lbrace) + 1
		p.edits = append(p.edits, edit{at: at, end: at, text: " if !zzfault.Test(" + name + ") { return }; "})
	}
	// One after the other, or nobody knows which test a fault was reached by.
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.ExprStmt); ok {
			if c, ok := s.X.(*ast.CallExpr); ok && len(c.Args) == 0 && strings.HasSuffix(p.text(c.Fun), ".Parallel") {
				p.edits = append(p.edits, edit{at: file.Offset(s.Pos()), end: file.Offset(s.End()), text: "zzfault.Alone(" + strings.TrimSuffix(p.text(c.Fun), ".Parallel") + ")"})
			}
		}
		return true
	})
	if len(p.edits) == 0 {
		return nil
	}
	return p.apply(f, "zzfault")
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
