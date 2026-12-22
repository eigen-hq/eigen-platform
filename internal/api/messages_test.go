package api

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// oldTexts is how many texts of errorf still say everything in one
// sentence. It only falls: a new text has its three parts (E-720).
const oldTexts = 556

// machineWords never reach a person outside the technical text.
var machineWords = regexp.MustCompile(`\bE-\d+|\bHTTP\b|\b[45]\d\d\b|/v0/|\b(namespace|manifest|phase|reconcil\w*|JSON|YAML|RFC \d+|backup target|identity gave|invalid|unexpected|failed to)\b|\b(task|deploy|request|change|backup|step) %`)

var stepNamed = regexp.MustCompile(` \(([a-z]\w+)\)$`)

// Every failure the API writes answers what happened, why and what to do,
// in words a person knows; the test reads them from the source, so a new
// one cannot slip past (E-720).
func TestMessagesReadLikeAPerson(t *testing.T) {
	spec, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("*.go")
	old := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 || fmt.Sprint(call.Fun) != "errorf" {
				return true
			}
			lit, ok := call.Args[1].(*ast.BasicLit)
			if !ok {
				return true
			}
			text, _ := strconv.Unquote(lit.Value)
			parts := strings.Split(text, " | ")
			if len(parts) == 1 {
				old++
				return true
			}
			said := parts
			if strings.HasPrefix(parts[len(parts)-1], "raw: ") {
				said = parts[:len(parts)-1]
			}
			at := fset.Position(lit.Pos())
			if w := machineWords.FindString(strings.Join(said, " | ")); w != "" {
				t.Errorf("%s: %q is a word for machines, put it behind \"raw: \": %s", at, w, text)
			}
			if h := said[0]; len(h) > 90 || strings.Contains(h, ": ") || strings.HasSuffix(h, ".") {
				t.Errorf("%s: the headline is one short line without a colon or a full stop: %s", at, h)
			}
			for _, step := range said[min(2, len(said)):] {
				if m := stepNamed.FindStringSubmatch(step); m != nil && !strings.Contains(string(spec), "operationId: "+m[1]+"\n") {
					t.Errorf("%s: the API has no operation %s", at, m[1])
				}
			}
			return true
		})
	}
	if old > oldTexts {
		t.Errorf("%d texts say everything in one sentence, %d did: write the new one as \"What happened | Why | What to do | raw: technical text\" (CLAUDE.md, Every message is a moment of the product)", old, oldTexts)
	} else if old < oldTexts {
		t.Errorf("%d texts are left in one sentence: set oldTexts to it", old)
	}
}
