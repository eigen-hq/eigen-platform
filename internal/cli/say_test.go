package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every text of the command has its German, with the same places in it.
func TestEverythingIsSaidInGerman(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", nil, 0) //nolint:staticcheck // no build tags to mind here
	if err != nil {
		t.Fatal(err)
	}
	places := regexp.MustCompile(`%(\[\d\])?[sd]`)
	n := 0
	for _, f := range pkgs["cli"].Files {
		ast.Inspect(f, func(x ast.Node) bool {
			call, ok := x.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "say" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok {
				return true
			}
			n++
			text, _ := strconv.Unquote(lit.Value)
			de, ok := german[text]
			if !ok {
				t.Errorf("%s: no German for %q", fset.Position(lit.Pos()), text)
				return true
			}
			kinds := func(s string) (k []string) {
				for _, m := range places.FindAllString(s, -1) {
					k = append(k, m[len(m)-1:])
				}
				slices.Sort(k)
				return k
			}
			if !slices.Equal(kinds(text), kinds(de)) {
				t.Errorf("%q and %q hold different places", text, de)
			}
			if strings.Count(text, "`") != strings.Count(de, "`") {
				t.Errorf("%q names its value otherwise in German", text)
			}
			return true
		})
	}
	if n < 300 {
		t.Fatalf("only %d texts found", n)
	}
}
