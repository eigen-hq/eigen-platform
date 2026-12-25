package source

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Entry is a sentence in a words file with what its translator should know.
type Entry struct {
	Key, Text string
	// Notes tell what an argument can be.
	Notes []string
}

// File is a words file.
type File struct{ Entries []Entry }

// Common holds what several Go files say.
const Common = "common.txt"

// FileOf is the words file of a Go file: api/deploys.go.txt for
// internal/api/deploys.go.
func FileOf(goFile string) string {
	return strings.TrimPrefix(goFile, "internal/") + ".txt"
}

// Files puts the platform's texts into words files, with the translations
// that are there already. A sentence of several Go files stands in the common
// one. A translation stays when only the names of the arguments changed.
func Files(texts []Text, had map[string]string) map[string]*File {
	known := map[string]string{}
	shapes := map[string][2]string{}
	for _, content := range had {
		key := ""
		for line := range strings.SplitSeq(content, "\n") {
			switch {
			case line == "" || strings.HasPrefix(line, "// "):
			case strings.HasPrefix(line, "  "):
				if text := strings.TrimSpace(line); text != "?" {
					known[key] = text
					shapes[shape(key)] = [2]string{key, text}
				}
			default:
				key = line
			}
		}
	}
	in := map[string]map[string]bool{}
	for _, t := range texts {
		if in[t.Key] == nil {
			in[t.Key] = map[string]bool{}
		}
		in[t.Key][t.File] = true
	}
	out := map[string]*File{}
	at := map[string]int{}
	for _, t := range texts {
		name := FileOf(t.File)
		if len(in[t.Key]) > 1 {
			name = Common
		}
		if out[name] == nil {
			out[name] = &File{}
		}
		f := out[name]
		i, ok := at[t.Key]
		if !ok {
			text := known[t.Key]
			if text == "" {
				text = carry(shapes[shape(t.Key)], t.Key)
			}
			if text == "" {
				text = "?"
			}
			i = len(f.Entries)
			at[t.Key] = i
			f.Entries = append(f.Entries, Entry{Key: t.Key, Text: text})
		}
		for _, n := range t.notes() {
			if !slices.Contains(f.Entries[i].Notes, n) {
				f.Entries[i].Notes = append(f.Entries[i].Notes, n)
			}
		}
	}
	if f := out[Common]; f != nil {
		slices.SortFunc(f.Entries, func(a, b Entry) int { return strings.Compare(a.Key, b.Key) })
	}
	return out
}

// notes tell what the platform's own words in an argument can be.
func (t Text) notes() []string {
	var names, out []string
	for name := range t.Holds {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		var short []string
		longer := 0
		for _, h := range t.Holds[name] {
			if h == "…" || len(h) > 40 {
				longer++
			} else {
				short = append(short, strings.ReplaceAll(h, "\n", `\n`))
			}
		}
		if len(short) > 12 {
			longer, short = longer+len(short)-12, short[:12]
		}
		if longer > 0 {
			short = append(short, "…")
		}
		out = append(out, "{"+name+"}: "+strings.Join(short, " | "))
	}
	return out
}

func (f *File) String() string {
	var b strings.Builder
	for i, e := range f.Entries {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, n := range e.Notes {
			fmt.Fprintf(&b, "// %s\n", n)
		}
		fmt.Fprintf(&b, "%s\n  %s\n", e.Key, e.Text)
	}
	return b.String()
}

// argument is one of a sentence's, with its kind and name, once hide took the
// braces that are text out of the way.
var argument = regexp.MustCompile(`\{([#@&/~]*)([\p{L}\p{N}]+)\}`)

func hide(key string) string { return strings.ReplaceAll(key, `\{`, "\x00") }
func show(key string) string { return strings.ReplaceAll(key, "\x00", `\{`) }

// shape is a sentence without the names of its arguments.
func shape(key string) string { return argument.ReplaceAllString(hide(key), "{}") }

// carry takes a translation over to the same sentence with other names.
func carry(from [2]string, to string) string {
	if from[1] == "" {
		return ""
	}
	if from[1] == "=" {
		return "="
	}
	old, now := argument.FindAllStringSubmatch(hide(from[0]), -1), argument.FindAllStringSubmatch(hide(to), -1)
	names := map[string]string{}
	for i := range old {
		names[old[i][2]] = now[i][2]
	}
	return regexp.MustCompile(`\{([\p{L}\p{N}]+)([|}])`).ReplaceAllStringFunc(from[1], func(s string) string {
		name, end := s[1:len(s)-1], s[len(s)-1:]
		if n := names[name]; n != "" {
			name = n
		}
		return "{" + name + end
	})
}
