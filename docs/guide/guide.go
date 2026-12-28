// Package guide is the platform's guide for the people who run a cell
// (E-406, E-412): one Markdown file per task, embedded in the release so
// it matches the cell's version. The API serves it with the cell's own
// addresses filled in and writes it into the context index, where agents
// and assistants find it.
//
// Below de stands each page in German (E-1620). A page there holds its title,
// its summary and its body; the rest comes from the English one, and english
// says which state of that it follows.
package guide

import (
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

//go:embed *.md de/*.md
var files embed.FS

// Mark is what a text names another page with, by language: "Guide: Add a
// person".
var Mark = map[string]string{"": "Guide: ", "de": "Anleitung: "}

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

// said is a page in another language.
type said struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// English is the state of the English page this one follows (State).
	English string `json:"english"`
}

// State is a short name for what a page says right now: another text,
// another name.
func State(page []byte) string {
	sum := sha256.Sum256(page)
	return hex.EncodeToString(sum[:6])
}

// split takes a page's fields into front and gives its body.
func split(name string, data []byte, domain string, front any) (string, error) {
	text := strings.ReplaceAll(string(data), Placeholder, domain)
	fields, body, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(text, "---\n") {
		return "", fmt.Errorf("%s: no fields between --- lines at its start", name)
	}
	if err := yaml.UnmarshalStrict([]byte(fields), front); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return strings.TrimSpace(body), nil
}

// In are the guide's sections in a language: those of Sections, with the
// words of the language where it has them.
func In(lang, domain string) ([]Section, error) {
	sections, err := Sections(domain)
	if err != nil || lang == "" || Mark[lang] == "" {
		return sections, err
	}
	for i := range sections {
		name := lang + "/" + sections[i].Slug + ".md"
		data, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var its said
		body, err := split(name, data, domain, &its)
		if err != nil {
			return nil, err
		}
		if its.Title == "" || its.Summary == "" || body == "" {
			return nil, fmt.Errorf("%s: needs a title, a summary and a body", name)
		}
		sections[i].Title, sections[i].Summary, sections[i].Body = its.Title, its.Summary, body
	}
	return sections, nil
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
		var s Section
		body, err := split(name, data, domain, &s)
		if err != nil {
			return nil, err
		}
		s.Slug, s.Body = strings.TrimSuffix(name, ".md"), body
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

// Refs are the slugs of the sections s names, by the mark of either
// language: Guide: <title>.
func Refs(s Section, all []Section) []string {
	refs := []string{}
	for _, mark := range Mark {
		for _, part := range strings.Split(s.Body, mark)[1:] {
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
	}
	slices.Sort(refs)
	return refs
}
