package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Text is something the platform says: a sentence, more that always stand
// together, or a word that stands alone.
type Text struct {
	// File is where it stands, below the repository.
	File string
	Line int
	// Key is the text with its arguments: {title} is a name or whatever else
	// stays as it is, {#n} a number, {@at} a time or a duration, {~why} words
	// of the platform's own, {&names} and {/names} lists of names.
	Key string
	// Holds are the texts an argument can be, by its name.
	Holds map[string][]string
	// Raw are the arguments that show a value as a machine writes it: 512Mi,
	// 5m0s, 2026-12-27T20:30:19Z.
	Raw []string
}

type part struct {
	lit   string
	arg   ast.Expr
	in    *call
	sigil string
}

var (
	wordy     = regexp.MustCompile(`\p{L}{2,}`)
	verb      = regexp.MustCompile(`%[-+# 0]*(?:\[(\d+)\])?(?:\d+|\*)?(?:\.(?:\d+|\*))?([a-zA-Z%])`)
	operation = regexp.MustCompile(` \(([a-z][A-Za-z0-9]+)\)$`)
)

// parts takes a text apart: its words, and what goes in between.
func (t *Tree) parts(e ast.Expr, in *call, by filled) []part {
	e = ast.Unparen(e)
	if s, ok := t.constant(e); ok {
		if by.by != nil {
			return t.format(s, by)
		}
		return []part{{lit: s}}
	}
	switch x := e.(type) {
	case *ast.BinaryExpr:
		return append(t.parts(x.X, in, by), t.parts(x.Y, in, filled{})...)
	case *ast.Ident:
		if v := t.slot(x); v != nil {
			if in != nil {
				if g, ok := in.gives(v); ok && len(g) == 1 {
					if _, ok := t.constant(g[0].x); ok {
						return t.parts(g[0].x, in.up, filled{})
					}
				}
			}
			if g := t.given[v]; len(g) == 1 && !v.IsField() && v.Parent() != v.Pkg().Scope() {
				if s, ok := t.constant(g[0].x); ok && g[0].call == nil {
					return []part{{lit: s}}
				}
			}
		}
	case *ast.CallExpr:
		if f, _ := t.callee(x); f != nil && f.FullName() == "fmt.Sprintf" {
			if s, ok := t.constant(x.Args[0]); ok {
				return t.format(s, filled{x, 0, in})
			}
		}
	}
	return []part{{arg: e, in: in, sigil: t.sigil(e)}}
}

// format is parts for a format and what fills it.
func (t *Tree) format(f string, by filled) []part {
	var out []part
	next, at := 0, 0
	args := by.by.Args[by.at+1:]
	for _, m := range verb.FindAllStringSubmatchIndex(f, -1) {
		out = append(out, part{lit: f[at:m[0]]})
		at = m[1]
		v := f[m[4]:m[5]]
		if v == "%" {
			out = append(out, part{lit: "%"})
			continue
		}
		if m[2] >= 0 {
			n, _ := strconv.Atoi(f[m[2]:m[3]])
			next = n - 1
		}
		var arg ast.Expr = ast.NewIdent("x")
		if next < len(args) && by.by.Ellipsis == 0 {
			arg = args[next]
		}
		next++
		switch v {
		case "d", "f", "g", "e":
			out = append(out, part{arg: arg, in: by.in, sigil: "#"})
		case "q":
			out = append(append(append(out, part{lit: `"`}), t.parts(arg, by.in, filled{})...), part{lit: `"`})
		default:
			out = append(out, t.parts(arg, by.in, filled{})...)
		}
	}
	return append(out, part{lit: f[at:]})
}

// sigil tells what an argument is by its type and by what makes it; whether
// it holds words is for holds.
func (t *Tree) sigil(e ast.Expr) string { return t.made(e, 3) }

// made is sigil, looking so many variables and functions back.
func (t *Tree) made(e ast.Expr, back int) string {
	if b, ok := under(t.info.TypeOf(e)).(*types.Basic); ok && b.Info()&types.IsNumeric != 0 {
		return "#"
	}
	var from *types.Var
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		if from = t.slot(e); from == nil || from.IsField() {
			return ""
		}
	} else if f, s := t.callee(c); f == nil || s.Results().Len() == 0 {
		return ""
	} else if t.bodies[s] != nil {
		from = s.Results().At(0)
	}
	if s := t.makes(c); s != "" || from == nil || back == 0 {
		return s
	}
	// What a variable or a function has from one of these is one; the rest is
	// words, which holds finds.
	out := ""
	for _, g := range t.given[from] {
		if s := t.made(g.x, back-1); s == "&" || s == "/" || s == "@" {
			out = s
		}
	}
	return out
}

// raw tells how an argument is written if only a machine writes it so, looking
// so many variables and functions back.
func (t *Tree) raw(e ast.Expr, back int) string {
	e = ast.Unparen(e)
	if form := rawTypes[typeName(t.info.TypeOf(e))]; form != "" {
		return form
	}
	var from *types.Var
	c, ok := e.(*ast.CallExpr)
	if !ok {
		if from = t.slot(e); from == nil || from.IsField() {
			return ""
		}
	} else if f, s := t.callee(c); f == nil || s.Results().Len() == 0 {
		return ""
	} else {
		switch f.FullName() {
		case "(time.Time).Format":
			if at, _ := t.constant(c.Args[0]); strings.HasPrefix(at, "2006-01-02T") {
				return rawTypes["time.Time"]
			}
			return ""
		case "(time.Time).String", "(time.Duration).String", "(*k8s.io/apimachinery/pkg/api/resource.Quantity).String":
			return t.raw(ast.Unparen(c.Fun).(*ast.SelectorExpr).X, 0)
		}
		if t.bodies[s] == nil {
			return ""
		}
		from = s.Results().At(0)
	}
	if back == 0 || !isString(from.Type()) {
		return ""
	}
	for _, g := range t.given[from] {
		if g.x != nil && g.nth == 0 {
			if form := t.raw(g.x, back-1); form != "" {
				return form
			}
		}
	}
	return ""
}

// rawTypes are the types whose values print for machines, and what helps.
var rawTypes = map[string]string{
	"k8s.io/apimachinery/pkg/api/resource.Quantity": "a size such as 512Mi, say it with inwords.Size",
	"time.Time": "a time such as 2026-12-27T20:30:19Z, say it with cell.Stamp",
	"k8s.io/apimachinery/pkg/apis/meta/v1.Time": "a time such as 2026-12-27T20:30:19Z, say it with cell.Stamp",
	"time.Duration": "a duration such as 5m0s, say it with cell.Took",
}

func typeName(x types.Type) string {
	if p, ok := x.(*types.Pointer); ok {
		x = p.Elem()
	}
	if n, ok := types.Unalias(x).(*types.Named); ok && n.Obj().Pkg() != nil {
		return n.Obj().Pkg().Path() + "." + n.Obj().Name()
	}
	return ""
}

// makes tells of the calls that make numbers, times and lists.
func (t *Tree) makes(c *ast.CallExpr) string {
	if c == nil {
		return ""
	}
	f, _ := t.callee(c)
	switch f.FullName() {
	case "strconv.Itoa", "strconv.FormatInt", "strconv.FormatFloat":
		return "#"
	case "(time.Time).Format":
		return "@"
	}
	switch f.Name() {
	case "Took":
		return "@"
	case "AndList":
		return "&"
	case "orList":
		return "/"
	}
	return ""
}

var (
	// named is what the code calls something that holds a name. Only words the
	// same function puts there ("an app that is gone") are then the platform's.
	named = regexp.MustCompile(`(?i)^(title|name|displayname|username|email|mail|host|hostname|url|address|domain|version|image|id|uid|key|path|user|owner|model|namespace|repo|ref|branch|commit|file|folder|raw|output|label|tag|app|agent|person|by|group|server|machine|site|bucket|port|error|err|size|email|currency|country|subject|quote)s?(of)?$`)
	// plain is a word people read, not one of the code.
	plain = regexp.MustCompile(`^(\p{Lu}\p{Ll}*([-'’]\p{L}+)?[.,!?…]?|\p{Ll}+)$`)
	// item starts one of a list.
	item = regexp.MustCompile(`^\s*(- |\d+\. )?`)
	// heading is a word of the code before a text, tail what ties a text to
	// one before it: the engine takes them apart there.
	heading = regexp.MustCompile(`^[a-z]+: `)
	tail    = regexp.MustCompile(`^[.,;]? *((and|or) )?`)
	// joins is a text that only puts others together; the engine does that.
	joins = regexp.MustCompile(`^[…,; ]*(and|or)?[…,; ]*$`)
	// written is a text in a language of machines.
	written = regexp.MustCompile(`(?s)\b(SELECT|INSERT|UPDATE \w+ SET|DELETE FROM|CREATE|ALTER)\b.*\b(FROM|INTO|SET|TABLE|ON|ROLE)\b|^\s*[<{\[(#$]|^https?:|\$\(|=\{|\n  \S+:|^\S+[:=]\S*$`)
)

// Texts are all the platform says, each once per file.
func (t *Tree) Texts() []Text {
	var out []Text
	known := map[[2]string]int{}
	seen := map[spring]bool{}
	var queue []spring
	add := func(s spring) { queue = append(queue, s) }
	w := t.walk(func(s spring) {
		// A word in small letters says nothing by itself.
		if c, ok := t.constant(s.x); !ok || strings.Contains(c, " ") || strings.ToLower(c) != c {
			add(s)
		}
	})
	for _, v := range t.exits() {
		w.open(v, nil)
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if seen[s] {
			continue
		}
		seen[s] = true
		next := add
		if s.near {
			next = func(spring) {}
		}
		for _, x := range t.said(s, next) {
			at := [2]string{x.File, x.Key}
			i, ok := known[at]
			if !ok {
				known[at] = len(out)
				out = append(out, x)
				continue
			}
			out[i].holds(x.Holds)
			out[i].Raw = append(out[i].Raw, x.Raw...)
		}
	}
	slices.SortStableFunc(out, func(a, b Text) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return once(out)
}

// once gives sentences that differ only in what the code calls an argument,
// or in its kind, one key: they read the same, and so does their German.
func once(texts []Text) []Text {
	same := map[string][]int{}
	for i, x := range texts {
		s := shape(x.Key)
		same[s] = append(same[s], i)
	}
	for _, all := range same {
		args := make([][][]string, len(all))
		for i, at := range all {
			args[i] = argument.FindAllStringSubmatch(hide(texts[at].Key), -1)
		}
		var names, kinds []string
		for n := range args[0] {
			name, kind := "", ""
			for i := range args {
				a := args[i][n]
				if i == 0 {
					name, kind = a[2], a[1]
					continue
				}
				name, kind = better(name, a[2], a[1]), both(kind, a[1])
			}
			for slices.Contains(names, name) {
				name += "2"
			}
			names, kinds = append(names, name), append(kinds, kind)
		}
		for i, at := range all {
			n := -1
			texts[at].Key = show(argument.ReplaceAllStringFunc(hide(texts[at].Key), func(string) string {
				n++
				return "{" + kinds[n] + names[n] + "}"
			}))
			holds := map[string][]string{}
			for n, a := range args[i] {
				if h := texts[at].Holds[a[2]]; h != nil {
					holds[names[n]] = h
				}
			}
			texts[at].Holds = holds
		}
	}
	// What is one now stands once in a file.
	var out []Text
	at := map[[2]string]int{}
	for _, x := range texts {
		i, ok := at[[2]string{x.File, x.Key}]
		if !ok {
			at[[2]string{x.File, x.Key}] = len(out)
			out = append(out, x)
			continue
		}
		out[i].holds(x.Holds)
		out[i].Raw = append(out[i].Raw, x.Raw...)
	}
	return out
}

// holds adds what the arguments of the same sentence can be elsewhere.
func (x *Text) holds(more map[string][]string) {
	for name, words := range more {
		all := append(slices.Clone(x.Holds[name]), words...)
		slices.Sort(all)
		x.Holds[name] = slices.Compact(all)
	}
}

// narrow are names of arguments that say little, or that the engine takes for
// a value without a space (say.codes).
var narrow = regexp.MustCompile(`^(x|s|p|n|string|masked|email|url|host|hostname|path|id|username|domain|image|port)\d*$`)

// better is the name that says more of two, the same whichever comes first.
func better(a, b, kind string) string {
	rank := func(name string) int {
		switch {
		case name == "name", kind == "#" && name == "n":
			return 0
		case narrow.MatchString(name):
			return 2
		}
		return 1
	}
	if ra, rb := rank(a), rank(b); ra != rb {
		if ra < rb {
			return a
		}
		return b
	}
	return min(a, b)
}

// both is the kind of an argument that has the one here and the other there.
func both(a, b string) string {
	if a == b {
		return a
	}
	a, b = strings.TrimSuffix(a, "~"), strings.TrimSuffix(b, "~")
	switch {
	case a == "#", b == "#":
		return "~"
	case a == b, b == "":
		return a + "~"
	case a == "":
		return b + "~"
	}
	return "~"
}

// exits are where texts leave the platform: marked fields and what the say
// package is asked to say.
func (t *Tree) exits() []*types.Var {
	var out []*types.Var
	for _, f := range t.Fields() {
		if f.Mark != "" && f.Mark != "-" {
			out = append(out, f.v)
		}
	}
	for path, p := range t.own {
		if !strings.HasSuffix(path, sayPackage) {
			continue
		}
		for _, name := range p.Scope().Names() {
			f, ok := p.Scope().Lookup(name).(*types.Func)
			if !ok || !f.Exported() {
				continue
			}
			for v := range f.Signature().Params().Variables() {
				if v.Name() == "text" || v.Name() == "texts" {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

// Field is a field of a struct that goes out as JSON.
type Field struct {
	// Name is type.field, as the code has it.
	Name string
	// Mark is its `said` tag.
	Mark string
	JSON string
	v    *types.Var
	t    *Tree
}

// Fields are all fields with text that JSON shows.
func (t *Tree) Fields() []Field {
	var out []Field
	for _, f := range t.files {
		var names []string
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				names = names[:len(names)-1]
				return true
			}
			name := ""
			switch n := n.(type) {
			case *ast.TypeSpec:
				name = n.Name.Name
			case *ast.FuncDecl:
				name = n.Name.Name + "()"
			case *ast.StructType:
				s, ok := t.info.TypeOf(n).(*types.Struct)
				if !ok {
					break
				}
				of := ""
				for _, x := range names {
					if x != "" {
						of = x
					}
				}
				for i := range s.NumFields() {
					tag := reflect.StructTag(s.Tag(i))
					if textual(s.Field(i).Type()) && (tag.Get("json") != "" || tag.Get("said") != "") {
						out = append(out, Field{Name: f.Name.Name + "." + of + "." + s.Field(i).Name(), Mark: tag.Get("said"), JSON: tag.Get("json"), v: s.Field(i), t: t})
					}
				}
			}
			names = append(names, name)
			return true
		})
	}
	return out
}

// Pos is where the field is declared.
func (f Field) Pos() token.Position { return f.t.set.Position(f.v.Pos()) }

// Texts are the ones that reach a field.
func (f Field) Texts() []Text {
	var out []Text
	seen := map[string]bool{}
	w := f.t.walk(func(s spring) {
		for _, x := range f.t.said(s, nil) {
			if !seen[x.Key] {
				seen[x.Key] = true
				out = append(out, x)
			}
		}
	})
	w.open(f.v, nil)
	return out
}

// said are the texts of a spring: the parts of a message (E-730) one by one,
// without the technical one, and in them each line by itself. What else its
// arguments say goes to more.
func (t *Tree) said(s spring, more func(spring)) []Text {
	ps := t.parts(s.x, s.in, s.by)
	file, line := t.place(s.x.Pos())
	var pieces [][]part
	cur := []part{}
	for _, p := range ps {
		if p.arg != nil {
			cur = append(cur, p)
			continue
		}
		for i, lit := range strings.Split(p.lit, " | ") {
			if i > 0 {
				pieces, cur = append(pieces, cur), nil
			}
			cur = append(cur, part{lit: lit})
		}
	}
	pieces = append(pieces, cur)
	var out []Text
	for i, p := range pieces {
		if len(pieces) == 1 && forPrograms(t, s, p) {
			return nil
		}
		if len(p) == 0 || strings.HasPrefix(p[0].lit, "raw: ") || written.MatchString(bare(p)) {
			continue
		}
		for _, l := range lines(p) {
			for _, s := range t.alone(l, more) {
				if x, ok := t.text(s, i > 1, more); ok {
					x.File, x.Line = file, line
					out = append(out, x)
				}
			}
		}
	}
	return out
}

var (
	ends   = regexp.MustCompile(`[.?!]["”)]? $`)
	begins = regexp.MustCompile(`^ [("“]?\p{Lu}`)
	closes = regexp.MustCompile(`^[.?!] [("“]?\p{Lu}`)
)

// alone takes the arguments out of a text that are sentences of their own, as
// in "It is not safe yet. {why} After that day it stays closed.": each is said
// for itself.
func (t *Tree) alone(ps []part, more func(spring)) [][]part {
	if more == nil {
		return [][]part{ps}
	}
	full := []part{}
	for _, p := range ps {
		if n := len(full); p.arg == nil && n > 0 && full[n-1].arg == nil {
			full[n-1].lit += p.lit
		} else if p.arg != nil || p.lit != "" {
			full = append(full, p)
		}
	}
	sentence := func(i int) bool {
		p := full[i]
		return p.arg != nil && p.sigil == "" && (!named.MatchString(last(p.arg)) || len(t.holds(p, more, true)) > 0)
	}
	// Whether an argument has the end of a sentence before it, and the start
	// of one behind it.
	before, behind := make([]bool, len(full)), make([]bool, len(full))
	for i := range full {
		before[i] = sentence(i) && (i == 0 || before[i-1] || ends.MatchString(full[i-1].lit) || i > 1 && full[i-1].lit == " " && before[i-2])
	}
	for i := len(full) - 1; i >= 0; i-- {
		behind[i] = sentence(i) && (i == len(full)-1 || begins.MatchString(full[i+1].lit) || i+2 < len(full) && full[i+1].lit == " " && behind[i+2])
	}
	out, cur := [][]part{}, []part{}
	for i, p := range full {
		switch {
		case before[i] && behind[i]:
			out, cur = append(out, cur, []part{p}), nil
		case i > 0 && before[i-1] && closes.MatchString(p.lit):
			// "{what}. One cell that floods …"
			out, cur = append(out, cur), []part{{lit: p.lit[1:]}}
		default:
			cur = append(cur, p)
		}
	}
	return append(out, cur)
}

// technical starts the part of a message that only IT reads (say.In).
const technical = " Details: "

// lines takes a text apart where a new line begins, without what starts an
// item of a list and without what only IT reads.
func lines(ps []part) [][]part {
	var out [][]part
	cur := []part{}
	for _, p := range ps {
		if p.arg != nil {
			cur = append(cur, p)
			continue
		}
		for i, lit := range strings.Split(p.lit, "\n") {
			if i > 0 {
				out, cur = append(out, cur), nil
			}
			cur = append(cur, part{lit: lit})
		}
	}
	out = append(out, cur)
	for i, l := range out {
		if len(l) > 0 {
			l[0].lit = item.ReplaceAllString(l[0].lit, "")
		}
		for j, p := range l {
			if said, _, ok := strings.Cut(p.lit, technical); ok {
				out[i] = append(l[:j:j], part{lit: said})
				break
			}
		}
	}
	return out
}

// bare is a text without its arguments.
func bare(ps []part) string {
	var b strings.Builder
	for _, p := range ps {
		if p.arg != nil {
			b.WriteString("…")
		} else {
			b.WriteString(p.lit)
		}
	}
	return b.String()
}

// forPrograms tells of an error in one piece that starts small: it names a
// field to whoever writes a program (E-730 calls them the old ones).
func forPrograms(t *Tree, s spring, p []part) bool {
	if s.by.by == nil {
		return false
	}
	f, _ := t.callee(s.by.by)
	if f == nil || f.Name() != "errorf" && f.Name() != "rpcErr" {
		return false
	}
	r := []rune(p[0].lit)
	return len(r) == 0 || !unicode.IsUpper(r[0])
}

func (t *Tree) text(ps []part, step bool, more func(spring)) (Text, bool) {
	if len(ps) == 0 {
		return Text{}, false
	}
	// "mail: " in front of a cause is for code, which goes by it.
	ps[0].lit = heading.ReplaceAllString(ps[0].lit, "")
	if ps[0].arg == nil {
		ps[0].lit = tail.ReplaceAllString(ps[0].lit, "")
	}
	// A step ends in the operation that does it, which the API takes off.
	if end := &ps[len(ps)-1]; step && operation.MatchString(end.lit) {
		end.lit = operation.ReplaceAllString(end.lit, "") + "."
	}
	words := false
	for _, p := range ps {
		words = words || wordy.MatchString(p.lit)
	}
	x := Text{Holds: map[string][]string{}}
	var key strings.Builder
	used := map[string]int{}
	for _, p := range ps {
		if p.arg == nil {
			key.WriteString(strings.ReplaceAll(p.lit, "{", `\{`))
			continue
		}
		name := t.name(p.arg)
		if form := t.raw(p.arg, 3); form != "" && !slices.Contains(x.Raw, name+": "+form) {
			x.Raw = append(x.Raw, name+": "+form)
		}
		if used[name]++; used[name] > 1 {
			name += strconv.Itoa(used[name])
		}
		sigil := p.sigil
		if _, call := ast.Unparen(p.arg).(*ast.CallExpr); more != nil && sigil != "#" && (sigil != "@" || !call) {
			holds := t.holds(p, more, named.MatchString(last(p.arg)))
			if len(holds) > 0 {
				sigil += "~"
				x.Holds[name] = holds
			}
		}
		key.WriteString("{" + sigil + name + "}")
	}
	x.Key = strings.TrimSpace(key.String())
	return x, words && !joins.MatchString(bare(ps)) && (strings.Contains(x.Key, " ") || plain.MatchString(x.Key))
}

// holds are the texts an argument can be; near looks only in the function it
// stands in.
func (t *Tree) holds(p part, more func(spring), near bool) []string {
	at := visited{x: p.arg, in: p.in}
	if out, ok := t.held[at]; ok {
		return out
	}
	var out []string
	var w *walk
	w = t.walk(func(s spring) {
		c, ok := t.constant(s.x)
		if ok && s.by.by == nil {
			c, _, _ = strings.Cut(c, technical)
			if near && !strings.Contains(c, " ") || !strings.Contains(c, " ") && !plain.MatchString(c) || written.MatchString(c) {
				return
			}
			out = append(out, c)
		} else if len(t.said(s, nil)) > 0 {
			out = append(out, "…")
		} else if ps := t.parts(s.x, s.in, s.by); joins.MatchString(bare(ps)) {
			// What puts others together (cell.AndList) holds what they do.
			for _, p := range ps {
				if p.arg != nil {
					w.value(p.arg, p.in, filled{})
				}
			}
		}
		s.near = near
		more(s)
	})
	w.near = near
	w.value(p.arg, p.in, filled{})
	slices.Sort(out)
	out = slices.Compact(out)
	t.held[at] = out
	return out
}

// name is what the code calls an argument: title of a.Spec.Title.
func (t *Tree) name(e ast.Expr) string {
	if c, ok := e.(*ast.CallExpr); ok && len(c.Args) > 0 {
		f, _ := t.callee(c)
		if t.info.Types[c.Fun].IsType() || f == nil || f.Pkg() == nil || t.own[f.Pkg().Path()] == nil || f.Name() == "Took" || f.Name() == "AndList" || f.Name() == "orList" {
			if f != nil && f.FullName() == "(time.Time).Format" {
				return t.name(ast.Unparen(c.Fun).(*ast.SelectorExpr).X)
			}
			return t.name(c.Args[0])
		}
	}
	s := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, last(e))
	if s == "" {
		return "x"
	}
	r := []rune(s)
	for i := range r {
		if i > 0 && i+1 < len(r) && unicode.IsLower(r[i+1]) {
			break
		}
		r[i] = unicode.ToLower(r[i])
	}
	return string(r)
}

// last is the name an expression ends in.
func last(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.CallExpr:
		return last(e.Fun)
	case *ast.IndexExpr:
		return last(e.X)
	case *ast.SliceExpr:
		return last(e.X)
	case *ast.StarExpr:
		return last(e.X)
	case *ast.UnaryExpr:
		return last(e.X)
	case *ast.ParenExpr:
		return last(e.X)
	case *ast.TypeAssertExpr:
		return last(e.X)
	}
	return ""
}
