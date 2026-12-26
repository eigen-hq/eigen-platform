package say

import (
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// The words files: one per Go file below de, and de/common.txt for what
// several files say. How they read is in README.md.
//
//go:embed de
var files embed.FS

// Entry is a sentence of a words file and how the other language says it.
type Entry struct {
	Key, Text string
	Line      int
}

const (
	// Open waits for its translation.
	Open = "?"
	// Same stays as it is in English: a name, or what only agents read.
	Same = "="
)

// Entries reads a words file.
func Entries(content string) ([]Entry, error) {
	var out []Entry
	for i, line := range strings.Split(content, "\n") {
		switch {
		case strings.TrimSpace(line) == "", strings.HasPrefix(line, "// "):
		case strings.HasPrefix(line, "  "):
			if len(out) == 0 || out[len(out)-1].Text != "" {
				return nil, fmt.Errorf("line %d belongs to no sentence", i+1)
			}
			out[len(out)-1].Text = strings.TrimSpace(line)
		default:
			if len(out) > 0 && out[len(out)-1].Text == "" {
				return nil, fmt.Errorf("line %d: nothing stands below it", i)
			}
			out = append(out, Entry{Key: line, Line: i + 1})
		}
	}
	return out, nil
}

// Files are the words files of a language, by their path below it.
func Files(lang string) (map[string]string, error) {
	out := map[string]string{}
	err := fs.WalkDir(files, lang, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".txt" {
			return err
		}
		b, err := files.ReadFile(p)
		out[strings.TrimPrefix(p, lang+"/")] = string(b)
		return err
	})
	return out, err
}

// tables are the languages besides English, read when the first person needs
// one.
var tables = map[string]func() *table{
	"de": sync.OnceValue(func() *table {
		all, _ := Files("de")
		t := &table{whole: map[string]*sentence{}, open: map[string][]*sentence{}, rows: map[string]int{}, grammar: german}
		var entries []Entry
		for _, name := range slices.Sorted(maps.Keys(all)) {
			e, _ := Entries(all[name])
			entries = append(entries, e...)
		}
		// The source's own sentences come first: they know more of the matter.
		more, _ := deedEntries("de")
		_ = t.add(slices.Concat(entries, slices.DeleteFunc(more, func(m Entry) bool {
			return slices.ContainsFunc(entries, func(e Entry) bool { return e.Key == m.Key })
		})))
		return t
	}),
}

func tableOf(lang string) *table {
	if t := tables[lang]; t != nil {
		return t()
	}
	return nil
}

// Speaks tells whether the platform can say its texts in a language.
func Speaks(lang string) bool { return tables[lang] != nil }

// Languages are the ones besides English.
func Languages() []string { return slices.Sorted(maps.Keys(tables)) }

// add takes sentences into the table; what does not fit is left out and told.
func (t *table) add(entries []Entry) []error {
	var wrong []error
	var open []*sentence
	pairs, words := map[string]int{}, map[string]int{}
	for _, e := range entries {
		if e.Text == Open || e.Text == Same {
			continue
		}
		s, err := newSentence(e.Key, e.Text)
		if err != nil {
			wrong = append(wrong, err)
			continue
		}
		if n := len(sentences(e.Key)); n > 1 {
			first := ""
			if s.pieces[0].name == "" && strings.ContainsFunc(s.pieces[0].text, func(r rune) bool { return !isWord(r) }) {
				first = firstWord(s.pieces[0].text)
			}
			t.rows[first], t.row = max(t.rows[first], n), max(t.row, n)
		}
		if len(s.pieces) == 1 && s.pieces[0].name == "" {
			t.whole[s.pieces[0].text] = s
			continue
		}
		open = append(open, s)
		if startsWith(e.Key, unicode.IsLower) && slices.ContainsFunc(s.pieces, func(p piece) bool { return p.name == "" && strings.Contains(p.text, ", ") }) {
			t.commas = append(t.commas, s)
		}
		ps, ws := s.anchors()
		for _, p := range ps {
			pairs[p]++
		}
		for _, w := range ws {
			words[w]++
		}
	}
	// The rarest words of a sentence find it with the least to try.
	for _, s := range open {
		ps, ws := s.anchors()
		at := rarest(ps, pairs)
		if at == "" {
			at = rarest(ws, words)
		}
		if at == "" {
			wrong = append(wrong, fmt.Errorf("%q has no word of its own to find it by", s.key))
			continue
		}
		t.open[at] = append(t.open[at], s)
	}
	return wrong
}

func rarest(of []string, count map[string]int) string {
	best := ""
	for _, w := range of {
		if best == "" || count[w] < count[best] {
			best = w
		}
	}
	return best
}
