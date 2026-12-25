package format

import (
	"strings"
	"testing"
)

// A document that would fill the memory of who reads it is refused by its size
// (E-1075): 400 KB of tiny fields take 60 MB. One that names itself again and
// again is refused as well, by the parser.
func TestTooLargeToRead(t *testing.T) {
	app := "apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata: {name: ok}\nspec: {version: \"1\", source: {image: {repository: ghcr.io/o/x}}, access: {port: 80, auth: {mode: none}}}\n"
	again := "a: &a [x,x,x,x,x,x,x,x,x,x]\n"
	for i := range 16 {
		from, to := string(rune('a'+i)), string(rune('b'+i))
		again += to + ": &" + to + " [" + strings.TrimSuffix(strings.Repeat("*"+from+",", 10), ",") + "]\n"
	}
	for what, doc := range map[string]string{
		"tiny fields":  `{"x":[` + strings.Repeat(`{"a":1},`, 20_000) + `1]}`,
		"tiny lines":   "x:\n" + strings.Repeat("- a\n", 30_000),
		"nested lists": "x: " + strings.Repeat("- ", 60_000) + "a",
		"a long text":  app + "# " + strings.Repeat("x", 300<<10),
		"names itself": again,
	} {
		if _, err := AppJSON([]byte(doc)); err == nil {
			t.Errorf("%s: read", what)
		}
	}
	// A script of 200 KB in a manifest is a manifest.
	script := app + "# " + strings.Repeat("echo \"so many lines, so many words\"\n# ", 5_000)
	for _, doc := range []string{app, script} {
		if _, err := AppJSON([]byte(doc)); err != nil {
			t.Errorf("%d KB: %v", len(doc)>>10, err)
		}
	}
}
