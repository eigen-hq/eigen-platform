package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The prompt ends with how the task's person wants answers (E-554), and
// names each note's kind and a person's notes as theirs (E-558).
func TestPersonPrompt(t *testing.T) {
	p, err := promptFor(task{Person: &person{Name: "Anna  Berg", Length: "short", Words: "technical"}}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "## The person of this task\n\nAnna Berg set in their settings how they want answers: short: the summary in one or two sentences, findings only as far as they back it, no more than the answer needs, in technical words: name versions, limits, resources and log lines as they are, and do not explain the terms. Write your answer and your questions so. They have no assistant of their own in the cell: if they speak of theirs, say so, and never take someone else's. getMyAssistant says how they get one.\n") {
		t.Errorf("prompt ends:\n%s", p[max(0, len(p)-400):])
	}
	var own person
	if err := json.Unmarshal([]byte(`{"name":"Anna","length":"short","words":"plain","assistant":{"app":"assistant-anna","name":"Ada"}}`), &own); err != nil {
		t.Fatal(err)
	}
	if s := personPrompt(&own); !strings.Contains(s, `Their own assistant is the app assistant-anna, which they call "Ada"`) || !strings.Contains(s, "updateMyAssistant") || strings.Contains(s, "no assistant of their own") {
		t.Errorf("their assistant: %q", s)
	}
	if s := personPrompt(&person{Name: "x", Length: "huge", Words: "plain"}); s != "" {
		t.Errorf("an unknown length: %q", s)
	}
	if p, err := promptFor(task{}, "", nil); err != nil || personPrompt(nil) != "" || strings.Contains(p, "## The person") {
		t.Error("a task without a person")
	}
	// The language of who reads the answer (E-1130), none while unknown.
	for _, c := range []struct {
		t    task
		says string
	}{
		{task{Language: "de", Person: &person{Name: "Anna", Length: "short", Words: "plain"}}, "This person reads German."},
		{task{Language: "de"}, "The people of this company read German."},
		{task{}, ""},
		{task{Language: "tlh"}, ""},
		{task{Person: &person{Name: "Anna", Length: "short", Words: "plain"}}, "in the language of their own words"},
	} {
		if s := languagePrompt(c.t); !strings.Contains(s, c.says) || (s == "") != (c.says == "") {
			t.Errorf("language %q: %q", c.t.Language, s)
		}
	}
	// The platform's news is English to everyone, and no word of theirs.
	for _, m := range []message{{Name: "cell-operator"}, {Name: "anna"}, {Name: "anna", Platform: true}} {
		text, by, own := "Your change board-restart ended: Succeeded.", m.Name, m.Name == "anna" && !m.Platform
		m.Role, m.Text = "user", text
		if got := content(m, nil); (got == text) != own || !strings.HasSuffix(fmt.Sprint(got), text) {
			t.Errorf("a message by %s: %q", by, got)
		}
	}
	n := note{ID: "7", Kind: "word", Text: "The cloud is Files.", WriterKind: "person", Writer: "anna", CreatedAt: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)}
	n.Scope.Kind = "person"
	if got := notesPrompt([]note{n}); !strings.Contains(got, "- note 7 (word, the person of this task; a person, anna, 2026-12-14): The cloud is Files.\n") {
		t.Errorf("notes: %s", got)
	}
}
