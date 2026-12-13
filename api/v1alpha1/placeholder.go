package v1alpha1

import (
	"fmt"
	"text/template"
	"text/template/parse"
)

// Placeholder parses s, a manifest string with placeholders such as
// {{ .database.host }}. Manifests come from people's own apps, company
// repositories and the packer agent, so only plain field reads are
// allowed: range, if, with, define, template and function calls could
// spin or fill memory in the operator and the API.
func Placeholder(s string) (*template.Template, error) {
	t, err := template.New("").Option("missingkey=error").Parse(s)
	if err != nil {
		return nil, err
	}
	if len(t.Templates()) > 1 {
		return nil, fmt.Errorf("only placeholders such as {{ .app.name }} are allowed")
	}
	if t.Tree == nil {
		return t, nil
	}
	for _, n := range t.Root.Nodes {
		if !plainNode(n) {
			return nil, fmt.Errorf("only placeholders such as {{ .app.name }} are allowed, not %q", n.String())
		}
	}
	return t, nil
}

func plainNode(n parse.Node) bool {
	switch n := n.(type) {
	case *parse.TextNode:
		return true
	case *parse.ActionNode:
		p := n.Pipe
		if p == nil || len(p.Decl) > 0 || len(p.Cmds) != 1 || len(p.Cmds[0].Args) != 1 {
			return false
		}
		_, ok := p.Cmds[0].Args[0].(*parse.FieldNode)
		return ok
	}
	return false
}
