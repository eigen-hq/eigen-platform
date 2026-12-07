// Package guide is the platform's guide for the people who run a cell
// (E-406): one Markdown file per task, embedded in the release so it
// matches the cell's version, and written into the context index at the
// API's start with the cell's own addresses filled in.
package guide

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed *.md
var files embed.FS

// Placeholder stands for the cell's domain in the files.
const Placeholder = "{{domain}}"

// Section is one task of the guide: its file's name without .md, the
// title from its first line and the rest as its body.
type Section struct {
	Slug, Title, Body string
}

// Sections are the guide's sections, in file order, with domain filled in.
func Sections(domain string) ([]Section, error) {
	names, err := fs.Glob(files, "*.md")
	if err != nil {
		return nil, err
	}
	out := make([]Section, 0, len(names))
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		first, body, _ := strings.Cut(string(data), "\n")
		title, ok := strings.CutPrefix(first, "# ")
		if !ok {
			return nil, fmt.Errorf("%s: its first line is no # title", name)
		}
		out = append(out, Section{
			Slug:  strings.TrimSuffix(name, ".md"),
			Title: strings.ReplaceAll(title, Placeholder, domain),
			Body:  strings.TrimSpace(strings.ReplaceAll(body, Placeholder, domain)),
		})
	}
	return out, nil
}
