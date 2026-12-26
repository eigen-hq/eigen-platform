package say

import (
	"embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The lines that say what an operation does, one file per language, each with
// the same lines in the same order. The words command of the console writes
// them from the words its record is told in (console/src/lib/told.ts).
//
//go:embed deeds
var deedFiles embed.FS

// deedLines are the lines of each operation in a language: the first names
// all it can, the others leave names out.
func deedLines(lang string) (map[string][]string, error) {
	b, err := deedFiles.ReadFile("deeds/" + lang + ".txt")
	if err != nil {
		return nil, err
	}
	out, op := map[string][]string{}, ""
	for i, l := range strings.Split(string(b), "\n") {
		text, line := strings.CutPrefix(l, "  ")
		switch {
		case l == "" || strings.HasPrefix(l, "// "):
		case !line:
			op = l
		case op == "":
			return nil, fmt.Errorf("deeds/%s.txt: line %d belongs to no operation", lang, i+1)
		default:
			out[op] = append(out[op], text)
		}
	}
	return out, nil
}

var english = sync.OnceValue(func() map[string][]string {
	out, _ := deedLines("en")
	return out
})

// Deed is what an operation of the contract does, in a line without a period:
// "Restart Nextcloud". names are what it is on: "on" for all of it together,
// or "user", "group", "app", "agent", "mailbox" and "others", as told.ts
// calls them. It is "" for an operation without words.
func Deed(operation string, names map[string]string) string {
	for _, l := range english()[operation] {
		if ps, err := read(l); err == nil && !slices.ContainsFunc(ps, func(p piece) bool { return p.name != "" && names[p.name] == "" }) {
			var b strings.Builder
			for _, p := range ps {
				b.WriteString(p.text + names[p.name])
			}
			return b.String()
		}
	}
	return ""
}

// deedEntries are the lines with how a language says them.
func deedEntries(lang string) ([]Entry, error) {
	theirs, err := deedLines(lang)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for op, ls := range english() {
		if len(theirs[op]) != len(ls) {
			return nil, fmt.Errorf("deeds/%s.txt: %s has %d lines, in English %d", lang, op, len(theirs[op]), len(ls))
		}
		for i, l := range ls {
			out = append(out, Entry{Key: l, Text: theirs[op][i]})
		}
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}
