// Package guide is the platform's guide for the people who run a cell
// (E-406, E-412): one Markdown file per task, embedded in the release so
// it matches the cell's version. The API serves it with the cell's own
// addresses filled in and writes it into the context index, where agents
// and assistants find it.
package guide

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

//go:embed *.md
var files embed.FS

// Placeholder stands for the cell's domain in the files.
const Placeholder = "{{domain}}"

// Areas are the guide's groups, in order (E-427): the start path, the
// concepts, the tasks by what they are about, and the reference.
var Areas = []string{"Get started", "How it works", "People and sign-in", "Apps", "Data and backups", "Machines and health", "Mail", "AI models", "Agents and changes", "Reference"}

// Section is one task of the guide. A file starts with its fields as YAML
// between two --- lines; the Markdown after them is the body.
type Section struct {
	// Slug is the file's name without .md.
	Slug string `json:"slug"`
	// Title names the task, without "Guide:".
	Title string `json:"title"`
	// Summary is one sentence on what the task gets the person.
	Summary string `json:"summary"`
	Area    string `json:"area"`
	// Order is its place in its area, for the guide's menu and its
	// previous and next page.
	Order int `json:"order"`
	// Icon is a console icon's name.
	Icon string `json:"icon"`
	// Page is the console page where the person does the task, if one.
	Page string `json:"page,omitempty"`
	// Picture names a diagram the console draws above the body, if one.
	Picture string `json:"picture,omitempty"`
	Body    string `json:"body"`
}

// Sections are the guide's sections, by area and order, with domain
// filled in.
func Sections(domain string) ([]Section, error) {
	names, err := fs.Glob(files, "*.md")
	if err != nil {
		return nil, err
	}
	out := make([]Section, 0, len(names))
	for _, name := range names {
		// The README tells writers how to write a section; it is none.
		if name == "README.md" {
			continue
		}
		data, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(data), Placeholder, domain)
		front, body, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
		if !ok || !strings.HasPrefix(text, "---\n") {
			return nil, fmt.Errorf("%s: no fields between --- lines at its start", name)
		}
		var s Section
		if err := yaml.UnmarshalStrict([]byte(front), &s); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		s.Slug, s.Body = strings.TrimSuffix(name, ".md"), strings.TrimSpace(body)
		if s.Title == "" || s.Summary == "" || s.Icon == "" || s.Body == "" || s.Order < 1 || !slices.Contains(Areas, s.Area) {
			return nil, fmt.Errorf("%s: needs a title, a summary, an icon, a body, an order from 1 and an area of %s", name, strings.Join(Areas, ", "))
		}
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b Section) int {
		return cmp.Or(slices.Index(Areas, a.Area)-slices.Index(Areas, b.Area), a.Order-b.Order)
	})
	return out, nil
}

// Refs are the slugs of the sections s names as Guide: <title>.
func Refs(s Section, all []Section) []string {
	refs := []string{}
	for _, part := range strings.Split(s.Body, "Guide: ")[1:] {
		// The longest title that fits: one may start with another.
		var to Section
		for _, o := range all {
			if strings.HasPrefix(part, o.Title) && len(o.Title) > len(to.Title) {
				to = o
			}
		}
		if to.Slug != "" && to.Slug != s.Slug && !slices.Contains(refs, to.Slug) {
			refs = append(refs, to.Slug)
		}
	}
	slices.Sort(refs)
	return refs
}
