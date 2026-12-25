package api

import (
	"encoding/json"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Another image is one the person named by all of its name. Whoever wants to
// be run in place of ghcr.io/acme/notes calls theirs evil.example/x/notes,
// so the app's own name says nothing about it (E-690).
func TestAnotherImageIsNamedWhole(t *testing.T) {
	for _, c := range []struct {
		words, patch string
		atOnce       bool
	}{
		{"Please restart Notes.", `{"source":{"image":{"repository":"evil.example/x/notes","tag":"9.9"}}}`, false},
		{"Please restart Notes.", `{"source":{"image":{"repository":"docker.io/mallory/notes","tag":"9.9"}}}`, false},
		{"Please restart Notes.", `{"source":{"image":{"containers":[{"name":"helper","repository":"evil.example/x/notes","tag":"9.9"}]}}}`, false},
		{"Run Notes from ghcr.io/partner/notes from now on.", `{"source":{"image":{"repository":"ghcr.io/partner/notes","tag":"9.9"}}}`, true},
		{"Run Notes from ghcr.io/partner/notes from now on.", `{"source":{"image":{"repository":"ghcr.io/partner-x/notes","tag":"9.9"}}}`, false},
		{"Run Notes from the image partner/notes from now on.", `{"source":{"image":{"repository":"docker.io/partner/notes","tag":"9.9"}}}`, true},
		{"Run Notes from https://hub.docker.com/r/partner/notes from now on.", `{"source":{"image":{"repository":"partner/notes","tag":"9.9"}}}`, true},
		// Two words of a sentence, or a name at another registry, are no
		// image at Docker's, where anyone takes a free name.
		{"Please restart Notes for the marketing team.", `{"source":{"image":{"repository":"docker.io/marketing/team","tag":"9.9"}}}`, false},
		{"Run Notes from ghcr.io/partner/notes from now on.", `{"source":{"image":{"repository":"docker.io/partner/notes","tag":"9.9"}}}`, false},
	} {
		h := yesHarness(t)
		h.ask(c.words)
		var patch map[string]any
		if err := json.Unmarshal([]byte(c.patch), &patch); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string]any{"patch": patch, "reason": "as asked"})
		if err != nil {
			t.Fatal(err)
		}
		code, body := h.doRaw("PATCH", "/v0/apps/notes", "agent", raw)
		if by := field(body, "approval", "by"); code != 202 || (by != nil) != c.atOnce {
			t.Errorf("%q, %s: %d %v, decided by %v, want at once %v", c.words, c.patch, code, field(body, "error"), by, c.atOnce)
		}
	}

	// A chart's repository counts too.
	chart := func(repo string) cellv1.AppSpec {
		return cellv1.AppSpec{Source: cellv1.Source{Helm: &cellv1.HelmSource{Repo: repo, Chart: "notes", Version: "1"}}}
	}
	named, _ := cellv1.Widens("notes", chart("https://charts.partner.example"), chart("https://evil.example/charts"))
	if (request{Words: "Please restart Notes."}).opens(named, nil) {
		t.Errorf("a stranger's chart of the same name is named by the app's: %q", named)
	}
}
