package guide

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The guide says the same in German (E-1620): every page is there, follows
// the English one as it is now, has its parts in the same order, and names
// the console's labels in the words the console has in German.
func TestGerman(t *testing.T) {
	english, err := Sections(Placeholder)
	if err != nil {
		t.Fatal(err)
	}
	slugs := map[string]bool{}
	for _, s := range english {
		slugs[s.Slug] = true
		if _, err := files.ReadFile("de/" + s.Slug + ".md"); err != nil {
			t.Errorf("%s.md has no German page: write docs/guide/de/%s.md (docs/guide/README.md, In German)", s.Slug, s.Slug)
		}
	}
	names, err := fs.Glob(files, "de/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if slug := strings.TrimSuffix(filepath.Base(name), ".md"); !slugs[slug] {
			t.Errorf("%s: the guide has no page %s.md any more; delete it here too", name, slug)
		}
	}
	if t.Failed() {
		return
	}
	german, err := In("de", Placeholder)
	if err != nil {
		t.Fatal(err)
	}

	words := germanConsole(t)
	fence := regexp.MustCompile("(?s)```.*?```")
	label := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	code := regexp.MustCompile("`([^`\n]+)`")
	parts := []struct {
		what string
		is   *regexp.Regexp
	}{
		{"headings", regexp.MustCompile(`(?m)^## `)},
		{"steps", regexp.MustCompile(`(?m)^ *\d+\. `)},
		{"list items", regexp.MustCompile(`(?m)^ *- `)},
		{"command blocks", fence},
	}
	marks := map[string]string{"Note: ": "Hinweis: ", "Tip: ": "Tipp: ", "Warning: ": "Achtung: ", "Before you start: ": "Bevor du anfängst: ", "Result: ": "Ergebnis: ", "## If it does not work\n": "## Wenn es nicht klappt\n", "## Details\n": "## Details\n"}
	console, err := os.ReadFile("../../console/i18n/de/lib/guidemarks.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range append(slices.Collect(maps.Values(marks)), Mark["de"]) {
		if mark = strings.TrimSpace(strings.TrimPrefix(mark, "## ")); !strings.Contains(string(console), `"`+mark) {
			t.Errorf("the German console does not know the mark %q (console/i18n/de/lib/guidemarks.ts)", mark)
		}
	}
	for _, area := range Areas {
		if !strings.Contains(string(console), `"`+area+`": "`) && !strings.Contains(string(console), "\n  "+area+`: "`) {
			t.Errorf("the German console has no word for the area %q (console/i18n/de/lib/guidemarks.ts)", area)
		}
	}
	titles := map[string]string{}
	for i, s := range german {
		e, f := english[i], "docs/guide/de/"+s.Slug+".md"
		if other := titles[s.Title]; other != "" || strings.Contains(s.Title, ":") {
			t.Errorf("%s: the title %q has a colon or is that of %s too", f, s.Title, other)
		}
		titles[s.Title] = s.Slug
		page, err := files.ReadFile(e.Slug + ".md")
		if err != nil {
			t.Fatal(err)
		}
		its, err := files.ReadFile("de/" + s.Slug + ".md")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(its), "\nenglish: "+State(page)+"\n") {
			t.Errorf("%s follows an older %s.md: bring over what changed (git log -p docs/guide/%s.md), then run: go run ./docs/guide/follow %s", f, s.Slug, s.Slug, s.Slug)
			continue
		}
		// What an agent reads at once holds 30,000 bytes; German is longer.
		if n := len(s.Summary) + len(s.Body); n >= 24000 {
			t.Errorf("%s: %d bytes, more than an agent reads at once", f, n)
		}
		for _, p := range parts {
			if a, b := len(p.is.FindAllString(e.Body, -1)), len(p.is.FindAllString(s.Body, -1)); a != b {
				t.Errorf("%s has %d %s, the English page %d", f, b, p.what, a)
			}
		}
		for en, de := range marks {
			if a, b := strings.Count("\n"+e.Body, "\n"+en), strings.Count("\n"+s.Body, "\n"+de); a != b {
				t.Errorf("%s has %q %d times, the English page %q %d times", f, strings.TrimSpace(de), b, strings.TrimSpace(en), a)
			}
		}
		values := func(body string) (out []string) {
			for _, m := range code.FindAllStringSubmatch(fence.ReplaceAllString(body, ""), -1) {
				// A value with a space is often a text of its own.
				if !strings.Contains(m[1], " ") {
					out = append(out, m[1])
				}
			}
			slices.Sort(out)
			return slices.Compact(out)
		}
		have, want := values(s.Body), values(e.Body)
		for _, v := range want {
			if operation.MatchString("`"+v+"`") && !slices.Contains(have, v) {
				t.Errorf("%s does not name the operation %s, the English page does", f, v)
			}
		}
		for _, v := range have {
			if operation.MatchString("`"+v+"`") && !slices.Contains(want, v) {
				t.Errorf("%s names the operation %s, the English page does not", f, v)
			}
		}
		labels := map[string]bool{}
		for _, m := range label.FindAllStringSubmatch(e.Body, -1) {
			labels[m[1]] = true
		}
		for _, m := range label.FindAllStringSubmatch(s.Body, -1) {
			if !labels[m[1]] && !shows(words, m[1]) {
				t.Errorf("%s names the console label %q, which the console does not show in German", f, m[1])
			}
		}
		if a, b := Refs(e, english), Refs(s, german); !slices.Equal(a, b) {
			t.Errorf("%s names the pages %v, the English page %v", f, b, a)
		}
		if strings.Contains(s.Body, "Guide: ") {
			t.Errorf("%s names a page with Guide:, in German it is Anleitung:", f)
		}
		for _, part := range strings.Split(s.Body, "Anleitung: ")[1:] {
			if !slices.ContainsFunc(german, func(o Section) bool { return strings.HasPrefix(part, o.Title) }) {
				line, _, _ := strings.Cut(part, "\n")
				t.Errorf("%s names the page %.80q, which the guide does not have in German", f, "Anleitung: "+line)
			}
		}
	}
}

// operation is an operation of the API in a page: `createUser`.
var operation = regexp.MustCompile("^`[a-z]+[A-Z][A-Za-z]*`$")

// germanConsole are the lines the console shows in German.
func germanConsole(t *testing.T) []string {
	t.Helper()
	var out []string
	if err := filepath.WalkDir("../../console/i18n/de", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		for line := range strings.Lines(string(data)) {
			// Its words stand below the English ones, two spaces in.
			if strings.HasPrefix(line, "  ") {
				out = append(out, strings.ReplaceAll(strings.TrimSpace(line), "\u00a0", " "))
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// shows says whether a line has the label; … in it stands for what the
// console fills in: "Auf … aktualisieren".
func shows(lines []string, label string) bool {
	label = strings.ReplaceAll(label, "\u00a0", " ")
	return slices.ContainsFunc(lines, func(line string) bool {
		for _, part := range strings.Split(label, " … ") {
			_, rest, ok := strings.Cut(line, part)
			if !ok {
				return false
			}
			line = rest
		}
		return true
	})
}
