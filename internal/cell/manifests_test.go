package cell

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// Every manifest the installer applies parses as kubectl parses it. The
// installer fills in the ${VARIABLES}: a value (${VARIABLE:-word} with word
// while it is empty), or alone on its line a mapping such as a volume's
// source, or in a list its items.
func TestManifestsParse(t *testing.T) {
	files, err := filepath.Glob("../../deploy/base/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no manifests: %v", err)
	}
	block := regexp.MustCompile(`^(\s*)\$\{[A-Z][A-Z0-9_]*\}\s*$`)
	vars := regexp.MustCompile(`\$\{[A-Z][A-Z0-9_]*(:-[^}]*)?\}`)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		item := ""
		for i, l := range lines {
			if m := block.FindStringSubmatch(l); m != nil {
				lines[i] = m[1] + "x: x"
				if strings.HasPrefix(item, m[1]+"- ") {
					lines[i] = m[1] + "- x"
				}
			} else if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
				item = l
			}
		}
		for i, doc := range strings.Split(vars.ReplaceAllString(strings.Join(lines, "\n"), "x"), "\n---\n") {
			var obj map[string]any
			if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
				t.Errorf("%s, document %d: %v", f, i+1, err)
			}
		}
	}
}
