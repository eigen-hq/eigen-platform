package store

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// Real sentences with the vectors the cell's own model made of them.
//
//go:embed testdata/meaning.json
var meaningJSON []byte

type sentence struct {
	Title, Body, Text, Vector string
}

func (s sentence) vector(t *testing.T) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s.Vector)
	if err != nil {
		t.Fatal(err)
	}
	v := make([]float32, len(raw))
	for i, b := range raw {
		v[i] = float32(int8(b))
	}
	return Vector(v)
}

func TestPassages(t *testing.T) {
	if got := Passages("Only a link", ""); len(got) != 1 || got[0] != (Passage{At: 1, Text: "Only a link\n"}) {
		t.Errorf("no body: %+v", got)
	}
	body := strings.Repeat("Übung macht den Meister. ", 70) + "\n\n" + strings.Repeat("漢", 1500)
	got, runes, at := Passages("T", body), []rune(body), 1
	for _, p := range got {
		if p.At != at || p.Text != "T\n"+string(runes[p.At-1:p.At-1+p.Len]) || len(p.Text) > maxPassage+2 {
			t.Errorf("passage at %d of %d characters, %d bytes, want it at %d", p.At, p.Len, len(p.Text), at)
		}
		at += p.Len
	}
	if at != len(runes)+1 || len(got) < 5 || !strings.HasSuffix(strings.TrimSpace(got[0].Text), "Meister.") {
		t.Errorf("%d passages up to character %d of %d, the first ends %q", len(got), at, len(runes), got[0].Text[len(got[0].Text)-20:])
	}
}

func TestDBMeaning(t *testing.T) {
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
	if _, err := db.pool.Exec(ctx, "drop table if exists history, context_words, traces_sent, task_ratings, device_codes, devices, live_turns, rate_buckets, web_seen, shared_state, promises, database_sizes, traffic, dns_lookups, expected_hosts, context_vectors, quarantine_pieces, quarantine, task_steps, gateway_usage, attachments, model_usage, context_links, context_keys, context_apps, context_entries, actions, notes, task_items, task_headers, cell_identity, schema_version; drop extension if exists vector"); err != nil {
		t.Fatal(err)
	}
	// The platform's login may not add the extension: everything else runs
	// without it, and the vectors start once it is there.
	if err := db.PrepareMeaning(ctx); !errors.Is(err, ErrNoVectors) {
		t.Fatalf("without the extension: %v", err)
	}
	if _, err := db.pool.Exec(ctx, "create extension vector"); err != nil {
		t.Fatal(err)
	}
	db.pool.Reset()
	testMeaning(t, db)

	// A changed entry is read again, one sent again as it was is not.
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	toRead := func() []string {
		t.Helper()
		es, err := db.ContextToRead(ctx, "m", 100)
		must(err)
		titles := []string{}
		for _, e := range es {
			titles = append(titles, e.Title)
		}
		return titles
	}
	doc := ContextEntry{Title: "Doc", Body: "One.", Owner: "a", OwnerID: "a", Readers: []string{"*"}, ExternalID: "1", Kind: "document"}
	_, err = db.PutAppEntries(ctx, "wiki", []ContextEntry{doc}, nil)
	must(err)
	es, err := db.ContextToRead(ctx, "m", 1)
	must(err)
	old := es[0]
	ps := Passages(old.Title, old.Body)
	must(db.SetMeaning(ctx, old, "m", ps, []string{Vector(make([]float32, 384))}))
	_, err = db.PutAppEntries(ctx, "wiki", []ContextEntry{doc}, nil)
	must(err)
	if got := toRead(); len(got) != 0 {
		t.Errorf("unchanged, to read again: %v", got)
	}
	doc.Body = "Two."
	_, err = db.PutAppEntries(ctx, "wiki", []ContextEntry{doc}, nil)
	must(err)
	if got := toRead(); !slices.Equal(got, []string{"Doc"}) {
		t.Errorf("changed, to read again: %v", got)
	}
	// Vectors of the text before do not count for the one now.
	must(db.SetMeaning(ctx, old, "m", ps, []string{Vector(make([]float32, 384))}))
	if got := toRead(); !slices.Equal(got, []string{"Doc"}) {
		t.Errorf("vectors of an earlier text were taken: %v", got)
	}
	// The vectors go with their entry.
	_, err = db.PutAppEntries(ctx, "wiki", nil, []string{"1"})
	must(err)
	var left int
	must(db.pool.QueryRow(ctx, "select count(*) from context_vectors v where not exists (select 1 from context_entries e where e.id = v.entry_id and e.embedded = 'm')").Scan(&left))
	if left != 0 {
		t.Errorf("%d vectors without their entry", left)
	}
	// Another model with longer vectors: entries the old one read are near
	// to nothing, and nothing fails while the new one reads on.
	es, err = db.ContextToRead(ctx, "n", 1)
	must(err)
	must(db.SetMeaning(ctx, es[0], "n", Passages(es[0].Title, es[0].Body), []string{"[1,0,0,0]"}))
	got, err := db.ContextEntries(ctx, ContextQuery{Text: "anything", Principals: []string{"*"}, User: "owner", Limit: 10, Meaning: &Meaning{Model: "n", Vector: "[1,0,0,0]", Within: 0.5}})
	if err != nil || len(got) != 1 || got[0].ID != es[0].ID {
		t.Errorf("while another model reads: %+v, %v", got, err)
	}
}

func TestMemoryMeaning(t *testing.T) { testMeaning(t, &Memory{}) }

func TestDBNearest(t *testing.T) {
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
	// TestDBMeaning, before it, added the extension.
	if err := db.PrepareMeaning(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "delete from context_entries"); err != nil {
		t.Fatal(err)
	}
	testNearest(t, db)
}

func TestMemoryNearest(t *testing.T) { testNearest(t, &Memory{}) }

// testNearest proves that the nearest comes first, not the long page that
// has every "what", "to" and "on": on the test cell twelve pages of the
// guide hid the one policy a question was about.
func testNearest(t *testing.T, ix interface {
	contextIndex
	PutAppEntries(ctx context.Context, app string, es []ContextEntry, gone []string) (int64, error)
	ContextToRead(ctx context.Context, model string, limit int) ([]ContextEntry, error)
	SetMeaning(ctx context.Context, e ContextEntry, model string, ps []Passage, vectors []string) error
	PrepareMeaning(ctx context.Context) error
}) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// How far each is from the search, which looks along the first axis.
	far := map[string]float64{"Absence": 0.30, "Guide: Machines": 0.28, "Guide: Roles": 0.33, "Handbook": 0.44, "INV-2041": 0.60}
	const filler = "What to do on a day you leave: what to do, what to do on it, and to whom you leave it."
	_, err := ix.PutAppEntries(ctx, "", []ContextEntry{
		{Title: "Guide: Machines", Body: filler, Owner: "platform", OwnerID: "platform", Readers: []string{"*"}, ExternalID: "machines", Kind: "guide"},
		{Title: "Guide: Roles", Body: filler, Owner: "platform", OwnerID: "platform", Readers: []string{"*"}, ExternalID: "roles", Kind: "guide"},
		{Title: "API reference", Body: filler + " A sick app.", Owner: "platform", OwnerID: "platform", Readers: []string{"*"}, ExternalID: "api-apps", Kind: "reference"}}, nil)
	must(err)
	for _, e := range []ContextEntry{
		{Title: "Absence", Body: "Wer krank ist, meldet sich bis neun Uhr."},
		{Title: "Handbook", Body: filler + " A sick battery takes no charge."},
		{Title: "INV-2041", Body: "Twelve seals."},
	} {
		e.Owner, e.OwnerID, e.Readers = "a", "a", []string{"*"}
		_, err := ix.AddContextEntry(ctx, e)
		must(err)
	}
	es, err := ix.ContextToRead(ctx, "axis", 10)
	must(err)
	for _, e := range es {
		x := 1 - far[e.Title]
		must(ix.SetMeaning(ctx, e, "axis", Passages(e.Title, e.Body), []string{fmt.Sprintf("[%f,%f]", x, math.Sqrt(1-x*x))}))
	}
	find := func(text string) string {
		t.Helper()
		vector := "[1,0]"
		if strings.Contains(text, "app") {
			vector = "[-1,0]"
		}
		m := &Meaning{Model: "axis", Vector: vector, Within: 0.45, Guide: 0.03, Beyond: 0.1}
		es, err := ix.ContextEntries(ctx, ContextQuery{Text: text, Principals: []string{"*"}, User: "reader", Limit: 10, Meaning: m})
		must(err)
		titles := []string{}
		for _, e := range (ContextQuery{Meaning: m}).Nearest(es) {
			if e.Similar {
				e.Title = "~" + e.Title
			}
			titles = append(titles, e.Title)
		}
		return strings.Join(titles, ", ")
	}
	for text, want := range map[string]string{
		// Between two about as near the company's own comes first, the guide
		// after it. The handbook has every word by chance: as a fourth it is
		// too far from the nearest, and so is the API's reference, which has
		// them too and which no model reads.
		"what to do on sick leave": "~Absence, ~Guide: Machines, ~Guide: Roles",
		// Nothing is near, and the reference has every word by chance.
		"a sick app to leave": "",
		// Who searches for words gets what holds them first.
		"sick leave": "Handbook, API reference, ~Absence, ~Guide: Machines, ~Guide: Roles",
	} {
		if got := find(text); got != want {
			t.Errorf("%q finds %s, want %s", text, got, want)
		}
	}
	if _, ok := ix.(*DB); ok {
		if got, want := find("what to do about INV-2041"), "INV-2041, ~Absence, ~Guide: Machines, ~Guide: Roles"; got != want {
			t.Errorf("a number in a question finds %s, want %s", got, want)
		}
	}
}

// testMeaning proves the order of a search on real sentences, and that
// what one may not read changes nothing in it.
func testMeaning(t *testing.T, ix interface {
	contextIndex
	ContextToRead(ctx context.Context, model string, limit int) ([]ContextEntry, error)
	SetMeaning(ctx context.Context, e ContextEntry, model string, ps []Passage, vectors []string) error
	ContextMeaning(ctx context.Context, id int64, model string) (string, error)
	ContextRead(ctx context.Context, model, owner string) (Reading, error)
	ContextLinks(ctx context.Context, ids []int64) ([]ContextLink, error)
	ConnectContext(ctx context.Context, a, b int64, author, authorID string) error
	DisconnectContext(ctx context.Context, a, b int64, author, authorID string) error
	PrepareMeaning(ctx context.Context) error
}) {
	t.Helper()
	ctx := context.Background()
	if err := ix.PrepareMeaning(ctx); err != nil {
		t.Fatal(err)
	}
	var data struct{ Entries, Searches []sentence }
	if err := json.Unmarshal(meaningJSON, &data); err != nil {
		t.Fatal(err)
	}
	ids, vectors := map[string]int64{}, map[string]string{}
	for _, s := range data.Entries {
		e, err := ix.AddContextEntry(ctx, ContextEntry{Title: s.Title, Body: s.Body, Owner: "owner", OwnerID: "owner", Readers: []string{"*"}})
		if err != nil {
			t.Fatal(err)
		}
		ids[s.Title], vectors[s.Title] = e.ID, s.vector(t)
	}
	// The same complaint once more, for the sales team alone.
	secret, err := ix.AddContextEntry(ctx, ContextEntry{Title: "Secret complaint", Body: data.Entries[2].Body, Owner: "owner", OwnerID: "owner", Readers: []string{"group:sales"}})
	if err != nil {
		t.Fatal(err)
	}
	vectors["Secret complaint"] = vectors[data.Entries[2].Title]
	for {
		es, err := ix.ContextToRead(ctx, "m", 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(es) == 0 {
			break
		}
		if err := ix.SetMeaning(ctx, es[0], "m", Passages(es[0].Title, es[0].Body), []string{vectors[es[0].Title]}); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := ix.ContextRead(ctx, "m", "platform"); err != nil || r.Read != r.All || r.All != 10 || !r.Shared || r.Bytes < 100 {
		t.Errorf("read %+v, %v", r, err)
	}
	searches := map[string]string{}
	for _, s := range data.Searches {
		searches[s.Text] = s.vector(t)
	}
	find := func(text string, groups ...string) []ContextEntry {
		t.Helper()
		es, err := ix.ContextEntries(ctx, ContextQuery{Text: text, Principals: append([]string{"*"}, groups...), User: "reader", Limit: 5,
			Meaning: &Meaning{Model: "m", Vector: searches[text], Within: 0.7}})
		if err != nil {
			t.Fatal(err)
		}
		return es
	}
	for text, want := range map[string]string{
		"sick leave":         "Abwesenheit im Betrieb",
		"customer complaint": "Ticket 4711: Nordlicht GmbH",
		"Datensicherung":     "How our data is kept safe",
		"Mietvertrag":        "Office lease Harbour Street",
		"lunch":              "Mittagessen",
	} {
		if got := find(text); len(got) == 0 || got[0].Title != want || !got[0].Similar {
			t.Errorf("%q finds %+v, want %s first, by its meaning", text, got, want)
		}
	}
	if got := find("quantum chromodynamics"); len(got) != 0 {
		t.Errorf("what nobody wrote about finds %+v", got)
	}
	if _, ok := ix.(*DB); ok {
		// The number names one invoice, though all words are in neither and
		// the other says almost the same.
		got := find("what is the status of INV-2041")
		if len(got) == 0 || got[0].Title != "INV-2041 Nordlicht GmbH" || got[0].Similar {
			t.Errorf("a number in a question: %+v", got)
		}
		// Words come before all that only means the same.
		searches["customer angry"] = searches["customer complaint"]
		if got := find("customer angry"); got[0].Title != "Call with the pump customer" || got[0].Similar || got[0].Snippet == "" ||
			len(got) < 2 || got[1].Title != "Ticket 4711: Nordlicht GmbH" || !got[1].Similar || !strings.HasPrefix(got[1].Snippet, "The pump hums") {
			t.Errorf("words first: %+v", got)
		}
	}
	// The sales team finds its own too; for anyone else nothing differs
	// from a cell where it was never written.
	if got := find("customer complaint", "group:sales"); !slices.ContainsFunc(got, func(e ContextEntry) bool { return e.ID == secret.ID }) {
		t.Errorf("the sales team: %+v", got)
	}
	with := find("customer complaint")
	beside := func(id int64, groups ...string) []string {
		t.Helper()
		v, err := ix.ContextMeaning(ctx, id, "m")
		if err != nil || v == "" {
			t.Fatalf("the meaning of %d: %q, %v", id, v, err)
		}
		es, err := ix.ContextEntries(ctx, ContextQuery{Principals: append([]string{"*"}, groups...), User: "reader", Limit: 3,
			Meaning: &Meaning{Model: "m", Vector: v, Within: 0.5, Beside: id}})
		if err != nil {
			t.Fatal(err)
		}
		titles := []string{}
		for _, e := range es {
			titles = append(titles, e.Title)
		}
		return titles
	}
	ticket, call := ids["Ticket 4711: Nordlicht GmbH"], ids["Call with the pump customer"]
	if got := beside(call, "group:sales"); len(got) != 2 {
		t.Errorf("beside the call, for the sales team: %v", got)
	}
	if got := beside(call); !slices.Equal(got, []string{"Ticket 4711: Nordlicht GmbH"}) {
		t.Errorf("beside the call: %v", got)
	}
	if err := ix.DeleteContextEntry(ctx, secret.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if without := find("customer complaint"); fmt.Sprint(with) != fmt.Sprint(without) {
		t.Errorf("an entry nobody else reads changed the search: %+v, without it %+v", with, without)
	}
	// What a person took apart is not offered again.
	if err := ix.ConnectContext(ctx, ticket, call, "a", "a"); err != nil {
		t.Fatal(err)
	}
	if err := ix.DisconnectContext(ctx, ticket, call, "a", "a"); err != nil {
		t.Fatal(err)
	}
	if got := beside(call); len(got) != 0 {
		t.Errorf("taken apart, offered again: %v", got)
	}
}

func TestNumbers(t *testing.T) {
	for text, want := range map[string]string{
		"status of INV-2041?":           "INV-2041",
		"holiday rules for 2026":        "",
		"Q4 plan, 14 days":              "",
		"ticket 4711 from (2026-12-11)": "4711 2026-12-11",
	} {
		if got := strings.Join(numbers(text), " "); got != want {
			t.Errorf("%q names %q, want %q", text, got, want)
		}
	}
}
