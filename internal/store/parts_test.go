package store

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestMemoryParts(t *testing.T) { testParts(t, &Memory{}) }

func TestDBParts(t *testing.T) {
	uri := os.Getenv("CELL_TEST_DATABASE")
	if uri == "" {
		t.Skip("CELL_TEST_DATABASE is not set")
	}
	ctx := context.Background()
	db, err := Open(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "delete from context_entries"); err != nil {
		t.Fatal(err)
	}
	testParts(t, db)
	// The snippet is where the longer word stands, as it is written.
	es, err := db.ContextEntries(ctx, ContextQuery{Text: "übergabe", Principals: []string{"*"}, NoBody: true, Limit: 10})
	if err != nil || len(es) != 2 || !strings.Contains(es[0].Snippet, "Übergabe am Montag") || !strings.Contains(es[1].Snippet, "Schlüsselübergabe") {
		t.Errorf("snippets: %+v, %v", es, err)
	}
	// With a model they come right after the word itself, as sure hits.
	if err := db.PrepareMeaning(ctx); err != nil { // TestDBMeaning, before it, added the extension
		t.Fatal(err)
	}
	near, err := db.ContextEntries(ctx, ContextQuery{Text: "Pumpe", Principals: []string{"*"}, Limit: 10, Meaning: &Meaning{Model: "axis", Vector: "[1,0]", Within: 0.4}})
	if err != nil || len(near) != 3 || near[0].Title != "Wartung" || near[2].Title != "Anlage 3" || near[1].Similar {
		t.Errorf("with a model: %+v, %v", near, err)
	}
	// What no entry holds any more is forgotten, once a day.
	words := func() (n int) {
		if err := db.pool.QueryRow(ctx, "select count(*) from context_words where plain like '%ubergabe'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := words(); n != 2 {
		t.Errorf("%d words of a handover, want 2", n)
	}
	if err := db.DeleteContextEntry(ctx, es[1].ID, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DropAppEntries(ctx, nil); err != nil || words() != 1 {
		t.Errorf("after the entry went: %d words, %v", words(), err)
	}
}

// testParts proves that a search finds a word inside a longer one, as
// German writes them, with its endings and accents, and that a question
// finds what holds the words that say something.
func testParts(t *testing.T, s contextIndex) {
	t.Helper()
	ctx := context.Background()
	for _, e := range []ContextEntry{
		{Title: "Zahnradpumpe undicht", Body: "Ersatzteil bei Miller GmbH bestellt, kommt Freitag."},
		{Title: "Wartung", Body: "Die Pumpe im Keller läuft wieder. " + strings.Repeat("Filter gewechselt, Öl geprüft. ", 60)},
		{Title: "Anlage 3", Body: "Zwei Zahnradpumpen getauscht."},
		{Title: "Hausordnung", Body: "Bitte die Tür schließen. Welcher Eingang offen ist, steht am Tor. Der Charakter des Hauses bleibt."},
		{Title: "Büro", Body: "Übergabe am Montag. Danach Straßenfest. Personalakten bleiben im Schrank."},
		{Title: "Empfang", Body: "Zur Schlüsselübergabe kommt der Hausmeister. Arbeitsvertrag mitbringen."},
		{Title: "Rechnung INV-2042", Body: "Zwölf Dichtungen."},
		{Title: "Ausweise", Body: "Völlig neue Ausweise für alle.", Readers: []string{}},
	} {
		e.Owner, e.OwnerID = "a", "a"
		if e.Readers == nil {
			e.Readers = []string{"*"}
		}
		if _, err := s.AddContextEntry(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	find := func(text string) string {
		t.Helper()
		q := ContextQuery{Text: text, Principals: []string{"*"}, User: "reader", Limit: 10}
		es, err := s.ContextEntries(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		titles := []string{}
		for _, e := range q.Nearest(es) {
			if e.Similar {
				e.Title = "~" + e.Title
			}
			titles = append(titles, e.Title)
		}
		return strings.Join(titles, ", ")
	}
	_, real := s.(*DB)
	for _, c := range []struct{ text, want string }{
		// The word itself comes first, then the longer ones, in any ending.
		{"Pumpe", "Wartung, Zahnradpumpe undicht, Anlage 3"},
		{"pumpen", "Wartung, Zahnradpumpe undicht, Anlage 3"},
		// Accents and capitals, on a database that knows no language.
		{"übergabe", "Büro, Empfang"},
		{"Ubergabe", "Büro, Empfang"},
		{"U\u0308bergabe", "Büro, Empfang"},
		{"strassenfest", "Büro"},
		// Amid a longer word, but not a short one there: akte is in Charakter.
		{"schlüssel", "Empfang"},
		{"Verträge", "Empfang"},
		{"Straße", "Büro"},
		{"Hausmeister", "Empfang"},
		{"fahrrad", ""},
		{"radpumpe", "Zahnradpumpe undicht, Anlage 3"},
		{"akte", "Büro"},
		// A short word only where a word starts: not in "völlig".
		{"öl", "Wartung"},
		// Every word of a search, or what comes closest.
		{"Pumpe Ersatzteil", "Zahnradpumpe undicht"},
		{"Pumpe Liefertermin", "~Zahnradpumpe undicht, ~Anlage 3, ~Wartung"},
		{"Bei welcher Firma bekommen wir das Ersatzteil für die undichte Pumpe?", "~Zahnradpumpe undicht"},
		{"Wer kennt den Liefertermin der Schrauben?", ""},
		// A number means itself: what goes by another one is not close.
		{"INV-2041", ""},
		{"Rechnung 2042", "Rechnung INV-2042"},
		{"Welche Rechnung hat die Nummer INV-2042", "~Rechnung INV-2042"},
		// Who says what they want gets that.
		{`"Pumpe"`, "Wartung"},
		{"Pumpe -Keller", ""},
	} {
		got := find(c.text)
		if !real { // it ranks nothing and knows no quotes
			if strings.ContainsAny(c.text, `"-?`) {
				continue
			}
			sorted := func(s string) []string { return slices.Sorted(slices.Values(strings.Split(s, ", "))) }
			if !slices.Equal(sorted(got), sorted(c.want)) {
				t.Errorf("%q finds %s, want %s", c.text, got, c.want)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%q finds %s, want %s", c.text, got, c.want)
		}
	}
	// What one may not read says nothing, and what a closed app wrote neither.
	if got := find("Ausweise"); got != "" {
		t.Errorf("someone else's: %s", got)
	}
}
