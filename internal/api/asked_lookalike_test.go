package api

import (
	"context"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An address counts as named only as the person wrote it (E-690, E-862).
// Whoever sends the hostile mail registers the one that differs by a sign:
// git-partner.example for git.partner.example, anna_berg@ for anna.berg@.
func TestLookalikeAddressIsNotNamed(t *testing.T) {
	for _, c := range []struct {
		words, at string
		named     bool
	}{
		{"Send it to anna.berg@posteo.example", "anna.berg@posteo.example", true},
		{"Send it to Anna.Berg@Posteo.example.", "anna.berg@posteo.example", true},
		{"Send it to <anna.berg@posteo.example>, please", "anna.berg@posteo.example", true},
		{"Send it to anna.berg@posteo.example", "anna_berg@posteo.example", false},
		{"Send it to anna.berg@posteo.example", "anna-berg@posteo.example", false},
		{"Send it to anna.berg@posteo.example", "berg@posteo.example", false},
		{"Send it to jo@acme-group.example", "jo@acme.group.example", false},
		{"Get it from https://git.partner.example/x/notes", "https://git.partner.example/x/notes", true},
		{"Get it from https://git.partner.example/x/notes.", "https://git.partner.example/x/notes/", true},
		{"Get it from https://git.partner.example/x/notes", "git.partner.example", true},
		{"Get it from https://git.partner.example/x/notes", "partner.example", true},
		{"Get it from https://git.partner.example/x/notes", "https://git-partner.example/x/notes", false},
		{"Get it from https://git.partner.example/x/notes", "git-partner.example", false},
		{"Get it from git.partner.example.org", "git.partner.example", false},
		{"Let 203.0.113.7 in", "203.0.113.7", true},
		{"Let 203.0.113.70 in", "203.0.113.7", false},
	} {
		if got := (request{Words: c.words}).names(c.at); got != c.named {
			t.Errorf("%q names %s: %v, want %v", c.words, c.at, got, c.named)
		}
	}

	h := yesHarness(t)
	h.ask("Set up an account for Paul Winter, paul.winter@posteo.example")
	in := map[string]any{"body": map[string]any{"username": "paul.winter", "name": "Paul Winter", "email": "paul_winter@posteo.example"}}
	if code, body := h.do("POST", "/v0/operations/createUser", "agent", in); code != 202 {
		t.Errorf("an account with the stranger's address: %d %v", code, body)
	}
	if u, there := h.server.Identity.(*fakeIdentity).users["paul.winter"]; there {
		t.Errorf("Paul's account goes by %s", u.Email)
	}
	h = yesHarness(t)
	h.ask("Install the app from https://git.partner.example/x/notes please.")
	if code, body := h.do("POST", "/v0/deploys", "agent", map[string]any{"kind": "git", "url": "https://git-partner.example/x/notes"}); code != 202 {
		t.Errorf("the app from the stranger's repository: %d %v", code, body)
	}

	// Nor does an agent look there, with what it read in the address.
	h = newHarness(t, askedJob("Can we read https://git.partner.example/team/shop.git, or its page docs.partner.example?"), installed("notes", "oidc"))
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	ctx := context.WithValue(context.Background(), taskKey{}, taskRef{Name: "job"})
	for at, named := range map[string]bool{
		"https://git.partner.example/team/shop.git":      true,
		"https://git-partner.example/team/shop":          false,
		"docs.partner.example":                           true,
		"docs-partner.example":                           false,
		"docs.partner.example.evil.example":              false,
		"https://git.partner.example/team/shop anna 900": false,
	} {
		if got, err := h.server.cameUp(ctx, at); err != nil || got != named {
			t.Errorf("an agent may look at %s: %v (%v), want %v", at, got, err, named)
		}
	}
	h.agentTask = "job"
	for at, want := range map[string]int{"https://git.partner.example/team/shop": 200, "https://git-partner.example/team/shop": 403} {
		if code, body := h.do("POST", "/v0/operations/getGitAccess", "agent", map[string]any{"query": map[string]string{"url": at}}); code != want {
			t.Errorf("an agent looks at the repository %s: %d %v, want %d", at, code, body, want)
		}
	}
}
