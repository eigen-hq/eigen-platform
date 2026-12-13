package v1alpha1

import "testing"

func TestPlaceholderAllowsOnlyFieldReads(t *testing.T) {
	for _, s := range []string{"{{ .app.name }}", "db-{{.database.host}}:5432", "{{- .a -}}", "plain"} {
		if _, err := Placeholder(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{
		"{{range 3}}x{{end}}",
		"{{range 2000000000}}{{range 2000000000}}{{end}}{{end}}",
		`{{printf "%0*d" 100000000 0}}`,
		`{{define "a"}}{{template "a"}}{{end}}{{template "a"}}`,
		"{{if .a}}x{{end}}",
		"{{ $x := .a }}",
		"{{ . }}",
	} {
		if _, err := Placeholder(s); err == nil {
			t.Errorf("%q: allowed", s)
		}
	}
}

func TestServiceNameRefusesLoops(t *testing.T) {
	if _, err := ServiceName("{{range 3}}x{{end}}", "a"); err == nil {
		t.Fatal("a loop in the service name was run")
	}
	if got, err := ServiceName("{{ .app.name }}-web", "a"); err != nil || got != "a-web" {
		t.Fatalf("got %q, %v", got, err)
	}
}
