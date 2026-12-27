package controller

import (
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"path/filepath"
	"slices"
	"strings"
)

// needServer names the tests that reach the test API server: they, or a helper
// they call, use its client for more than its scheme. All others need nothing but
// Go, so make check runs them.
func needServer() (tests []string, err error) {
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		return nil, err
	}
	names := map[string][]string{} // function -> what it names
	for _, file := range files {
		f, err := parser.ParseFile(gotoken.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectorExpr:
					x, ok := n.X.(*ast.Ident)
					return !ok || x.Name != "k8s" || n.Sel.Name != "Scheme"
				case *ast.Ident:
					names[fn.Name.Name] = append(names[fn.Name.Name], n.Name)
				}
				return true
			})
		}
	}
	need := map[string]bool{"k8s": true, "restCfg": true}
	for more := true; more; {
		more = false
		for fn, uses := range names {
			if fn != "TestMain" && !need[fn] && slices.ContainsFunc(uses, func(n string) bool { return need[n] }) {
				need[fn], more = true, true
			}
		}
	}
	for fn := range need {
		if strings.HasPrefix(fn, "Test") {
			tests = append(tests, fn)
		}
	}
	slices.Sort(tests)
	return tests, nil
}
