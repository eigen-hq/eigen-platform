package guide

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/api"
)

// Each section fills in the domain everywhere, starts its title with
// "Guide:" so a search for guide lists them all, and fits an entry of the
// context index (20,000 bytes) with a long domain.
func TestSections(t *testing.T) {
	domain := strings.Repeat("long-name.", 20) + "example.com"
	sections, err := Sections(domain)
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) < 8 {
		t.Fatalf("%d sections", len(sections))
	}
	for _, s := range sections {
		if strings.Contains(s.Title+s.Summary+s.Body, "{{") {
			t.Errorf("%s: a placeholder is left", s.Slug)
		}
		if n := len(s.Summary) + len(s.Body); n >= 19000 {
			t.Errorf("%s: %d bytes, more than an entry holds", s.Slug, n)
		}
	}
	assistant := sections[slices.IndexFunc(sections, func(s Section) bool { return s.Slug == "assistant" })]
	for _, want := range []string{"https://mcp." + domain + "/mcp", "claude mcp add --transport http cell https://mcp." + domain + "/mcp"} {
		if !strings.Contains(assistant.Body, want) {
			t.Errorf("the assistant's section misses %q", want)
		}
	}
}

// The guide names only what exists: the API's operations (in backticks,
// camelCase), the console's pages (by their address) and its labels (in
// bold). A change that renames or removes one fails here until the guide
// follows (see CLAUDE.md).
func TestReferences(t *testing.T) {
	ops := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*operationId:\s*(\w+)`).FindAllSubmatch(api.OpenAPI, -1) {
		ops[string(m[1])] = true
	}
	// The tools of people's assistants that only read, beside the operations
	// they call (E-1200).
	ops["readOperation"], ops["readAppApi"] = true, true
	// The router names the pages it serves; the sidebar's table names its areas and tabs.
	var routes []byte
	for _, f := range []string{"../../console/src/App.svelte", "../../console/src/shell/nav.ts"} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		routes = append(routes, data...)
	}
	pages := map[string]bool{"/": true}
	for _, m := range regexp.MustCompile(`section === "(/[a-z-]+)"|href: "(/[a-z-]*)"|"(/[a-z-]+)": \{ page`).FindAllStringSubmatch(string(routes), -1) {
		pages[m[1]+m[2]+m[3]] = true
	}
	var console strings.Builder
	if err := filepath.WalkDir("../../console/src", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".svelte") && !strings.HasSuffix(path, ".ts") {
			return err
		}
		data, err := os.ReadFile(path)
		console.Write(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// The console calls the agents that come with the cell by the names they have there.
	agents, err := os.ReadFile("../../deploy/base/agent.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`(?m)^kind: Agent\nmetadata:\n  name: (\w)(\w+)$`).FindAllStringSubmatch(string(agents), -1) {
		console.WriteString("\n" + strings.ToUpper(m[1]) + m[2])
	}

	operation := regexp.MustCompile("`([a-z]+[A-Z][A-Za-z]*)`")
	page := regexp.MustCompile(`https://console\.` + regexp.QuoteMeta(Placeholder) + `(/[a-z-]*)`)
	label := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	var nOps, nPages, nLabels int
	icons, err := os.ReadFile("../../console/src/lib/ui/icons.ts")
	if err != nil {
		t.Fatal(err)
	}
	pictures, err := os.ReadFile("../../console/src/pages/guide/Picture.svelte")
	if err != nil {
		t.Fatal(err)
	}
	sections, err := Sections(Placeholder)
	if err != nil {
		t.Fatal(err)
	}
	titles, slugs := map[string]bool{}, map[string]bool{}
	for _, s := range sections {
		titles[s.Title], slugs[s.Slug] = true, true
	}
	// Another page by its exact title (titles have no colon), followed by
	// the end of the sentence or more words.
	ref := regexp.MustCompile(`Guide: ([^.:;()\n]+)`)
	for _, s := range sections {
		f, text := s.Slug+".md", s.Summary+"\n"+s.Body
		if s.Page != "" {
			text += "\nhttps://console." + Placeholder + s.Page
		}
		if !strings.Contains(string(icons), "\n  "+s.Icon+": ") {
			t.Errorf("%s: the console has no icon %q", f, s.Icon)
		}
		if s.Picture != "" && !strings.Contains(string(pictures), `"`+s.Picture+`"`) {
			t.Errorf("%s: the console draws no picture %q", f, s.Picture)
		}
		for _, m := range ref.FindAllStringSubmatch(text, -1) {
			known := false
			for title := range titles {
				known = known || strings.HasPrefix(m[1], title)
			}
			if !known {
				t.Errorf("%s names the page %q, which the guide does not have", f, "Guide: "+m[1])
			}
		}
		for _, m := range operation.FindAllStringSubmatch(text, -1) {
			nOps++
			if !ops[m[1]] {
				t.Errorf("%s names the operation %s, which the API does not have", f, m[1])
			}
		}
		for _, m := range page.FindAllStringSubmatch(text, -1) {
			nPages++
			if !pages[m[1]] {
				t.Errorf("%s names the console page %s, which the console does not have", f, m[1])
			}
		}
		for _, m := range label.FindAllStringSubmatch(text, -1) {
			nLabels++
			if !strings.Contains(console.String(), m[1]) {
				t.Errorf("%s names the console label %q, which the console does not show", f, m[1])
			}
		}
	}
	// A problem listed by the message in quotes: the product still says it.
	// Three dots and <names> stand for what differs.
	said := strings.ToLower(messages(t))
	gap := regexp.MustCompile(`\.\.\.|…|<[^>]+>|` + regexp.QuoteMeta(Placeholder))
	for _, s := range sections {
		_, problems, _ := strings.Cut(s.Body, "\n## If it does not work\n")
		for _, m := range regexp.MustCompile(`(?m)^- "([^"\n]+)"`).FindAllStringSubmatch(problems, -1) {
			for _, part := range gap.Split(m[1], -1) {
				if part = strings.ToLower(strings.Trim(part, " .,:")); len(part) > 5 && !strings.Contains(said, part) {
					t.Errorf("%s.md quotes the message %q, which nothing in the product says: quote today's, or describe it without quotes", s.Slug, m[1])
					break
				}
			}
		}
	}
	// Every link of the console into the guide opens a page the guide has.
	for _, m := range regexp.MustCompile(`href="/guide/([a-z-]+)"`).FindAllStringSubmatch(console.String(), -1) {
		if !slugs[m[1]] {
			t.Errorf("the console links to the guide's page %s, which the guide does not have", m[1])
		}
	}
	if nOps == 0 || nPages == 0 || nLabels == 0 {
		t.Errorf("found %d operations, %d pages and %d labels: the patterns no longer match the guide", nOps, nPages, nLabels)
	}
}

// messages is all source a person's message may come from.
func messages(t *testing.T) string {
	var all strings.Builder
	for _, root := range []string{"../../console/src", "../../internal", "../../deploy"} {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
				return err
			}
			switch filepath.Ext(path) {
			case ".go", ".ts", ".svelte", ".sh", ".yaml":
				data, err := os.ReadFile(path)
				all.Write(data)
				return err
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	return all.String()
}

// The pages a page names are its links in the context index (E-466): the
// longest title that fits, each once, never itself.
func TestRefs(t *testing.T) {
	all := []Section{{Slug: "a", Title: "Back up"}, {Slug: "b", Title: "Back up now"}, {Slug: "c", Title: "Restore"}}
	s := Section{Slug: "c", Body: "First (Guide: Back up now), then Guide: Back up. See Guide: Back up now or Guide: Restore or Guide: Nothing."}
	if got := Refs(s, all); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("refs: %v", got)
	}
}
