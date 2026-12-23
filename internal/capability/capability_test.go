package capability

import (
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/api"
)

// The list is one: the contract's enum, which is the packer's choice, has
// the same jobs in the same order and says what each is.
func TestContractHasTheList(t *testing.T) {
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Enum        []string `json:"enum"`
				Description string   `json:"description"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := yaml.Unmarshal(api.OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.Components.Schemas["Capability"]
	if !slices.Equal(got.Enum, IDs()) {
		t.Errorf("Capability in api/openapi.yaml: %v, want %v", got.Enum, IDs())
	}
	seen := map[string]bool{}
	for _, c := range List {
		if seen[c.ID] || !slices.ContainsFunc(Groups, func(g Group) bool { return g.ID == c.Group }) {
			t.Errorf("%s is twice or in no group: %q", c.ID, c.Group)
		}
		seen[c.ID] = true
		if !strings.Contains(got.Description, "- "+c.ID+": "+c.Says+"\n") {
			t.Errorf("the contract does not say what %s is", c.ID)
		}
	}
}

// People name a job in their words or by a product they know.
func TestFor(t *testing.T) {
	for text, want := range map[string]string{
		"something like Trello":                    "projects",
		"I want to write an invoice":               "invoices",
		"file-storage":                             "file-storage",
		"a wiki or handbook":                       "wiki",
		"To-do list for the team":                  "projects",
		"https://github.com/mattermost/focalboard": "",
		"https://codeberg.org/team/wiki":           "wiki", "ghcr.io/team/wiki:2.1": "wiki", "ci/cd": "builds",
		"Mattermost": "chat",
		"something like Google Analytics, without cookies": "analytics",
		"charts and reports from our numbers":              "dashboards",
		"something like LangSmith":                         "ai-quality",
		"who visits our website?":                          "website analytics",
		"formula one":                                      "",
		"":                                                 "",
	} {
		if got := strings.Join(For(text), " "); got != want {
			t.Errorf("For(%q) = %q, want %q", text, got, want)
		}
	}
	if !Names("is there a Vikunja already?", "vikunja") || Names("vikunjas", "Vikunja") || Names("x", "") {
		t.Error("Names goes by whole words")
	}
}

// IDs are the ids of List.
func IDs() []string {
	out := make([]string, len(List))
	for i, c := range List {
		out[i] = c.ID
	}
	return out
}

// People call an app by its title or a part of it (E-845).
func TestCalled(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"notes", true}, {"Notes", true}, {"e2e", true}, {"where is our notes app?", true}, {"wo ist unsere Notes-App", true}, {"note", true}, {"notes e2e", true}, {"shop", true},
		{"sales notes", false}, {"no", false}, {"otes", false}, {"the app", false}, {"", false},
	} {
		if got := Called(tc.text, "e2e-shop", "E2E notes"); got != tc.want {
			t.Errorf("Called(%q) = %v", tc.text, got)
		}
	}
	if !Called("wikis", "wiki") {
		t.Error("a plural finds the word")
	}
}
