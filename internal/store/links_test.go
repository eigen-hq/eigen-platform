package store

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

type linkIndex interface {
	appIndex
	ContextLinks(ctx context.Context, ids []int64) ([]ContextLink, error)
	ConnectContext(ctx context.Context, a, b int64, author, authorID string) error
	DisconnectContext(ctx context.Context, a, b int64, author, authorID string) error
}

func TestMemoryLinks(t *testing.T) { testLinks(t, &Memory{Console: "https://console.cell.example"}) }

func TestDBLinks(t *testing.T) {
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
	if _, err := db.pool.Exec(ctx, "drop table if exists history, context_words, traces_sent, task_ratings, device_codes, devices, live_turns, rate_buckets, web_seen, shared_state, promises, database_sizes, traffic, dns_lookups, expected_hosts, context_vectors, quarantine_pieces, quarantine, task_steps, gateway_usage, attachments, model_usage, context_links, context_keys, context_apps, context_entries, actions, notes, task_items, task_headers, cell_identity, schema_version"); err != nil {
		t.Fatal(err)
	}
	db.Console = "https://console.cell.example"
	testLinks(t, db)
	// A release with other rules: what was linked before goes by them.
	if _, err := db.pool.Exec(ctx, "delete from context_keys; delete from context_links where kind not in ('connected', 'removed')"); err != nil {
		t.Fatal(err)
	}
	before, _ := db.ContextLinks(ctx, allIDs(t, db))
	if err := db.RelinkContext(ctx); err != nil {
		t.Fatal(err)
	}
	if after, err := db.ContextLinks(ctx, allIDs(t, db)); err != nil || len(after) <= len(before) {
		t.Errorf("made anew: %d links, %d before, %v", len(after), len(before), err)
	}
}

func allIDs(t *testing.T, s linkIndex) []int64 {
	t.Helper()
	es, err := s.ContextEntries(context.Background(), ContextQuery{User: "a1", Principals: []string{ReadersAll}, NoBody: true, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, e := range es {
		if e.Body != "" {
			t.Errorf("%s came with its body", e.Title)
		}
		ids = append(ids, e.ID)
	}
	return ids
}

// What belongs together is linked by what the two entries say, and the
// links follow every change of either (E-466).
func testLinks(t *testing.T, s linkIndex) {
	ctx := context.Background()
	doc := func(id, kind, title, body, ref string, refs ...string) ContextEntry {
		return ContextEntry{ExternalID: id, Kind: kind, Title: title, Body: body, Ref: ref, Refs: refs, Owner: "alice", OwnerID: "a1", Readers: []string{ReadersAll}}
	}
	put := func(app string, gone []string, es ...ContextEntry) {
		t.Helper()
		if _, err := s.PutAppEntries(ctx, app, es, gone); err != nil {
			t.Fatal(err)
		}
	}
	byTitle := func(title string) ContextEntry {
		t.Helper()
		es, err := s.ContextEntries(ctx, ContextQuery{User: "a1", Principals: []string{ReadersAll}, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(es, func(e ContextEntry) bool { return e.Title == title })
		if i < 0 {
			t.Fatalf("no entry %q", title)
		}
		return es[i]
	}
	// The links of all entries, as "from kind to", sorted.
	links := func() string {
		t.Helper()
		es, err := s.ContextEntries(ctx, ContextQuery{User: "a1", Principals: []string{ReadersAll}, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		name := map[int64]string{}
		for _, e := range es {
			name[e.ID], _, _ = strings.Cut(e.Title, " ")
		}
		ls, err := s.ContextLinks(ctx, allIDs(t, s))
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, l := range ls {
			a, b := name[l.From], name[l.To]
			if l.Kind == LinkConnected || l.Kind == LinkPage || l.Kind == LinkSame {
				a, b = min(a, b), max(a, b)
			}
			out = append(out, fmt.Sprintf("%s %s %s", a, l.Kind, b))
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	expect := func(when, want string) {
		t.Helper()
		if got := links(); got != want {
			t.Errorf("%s:\n got %s\nwant %s", when, got, want)
		}
	}

	// A ticket that came before what it names.
	put("desk", nil, doc("T-100", "ticket", "Late delivery", "Nordwind Logistics GmbH asks about INV-2041; see https://files.example/contracts/12/. Not INV-20419.", ""))
	expect("the ticket alone", "")
	put("crm", nil,
		doc("7", "company", "Nordwind Logistics GmbH", "Customer since 2019.", "https://crm.example/c/7"),
		doc("8", "person", "Anna Berg", "Purchasing. Anna@nordwind.example", "https://crm.example/p/8", "7"))
	put("books", nil, doc("INV-2041", "document", "Invoice of March", "Paid.", "https://books.example/i/2041"), doc("INV-20", "document", "Old invoice", "Paid.", "https://books.example/i/20"))
	put("files", nil, doc("c12", "document", "Contract", "Signed by anna@nordwind.example.", "https://files.example/contracts/12"), doc("c1", "document", "Draft", "Nothing.", "https://files.example/contracts/1"))
	all := "Anna refs Nordwind, Contract person Anna, Late address Contract, Late number Invoice, Late person Nordwind"
	expect("what names what", all)

	// The front page of a site, one word and another case say nothing.
	put("desk", nil, doc("T-101", "ticket", "Question", "Nordwind logistics gmbh, Nordwind, https://files.example/ and inv-2041. Anna. Berg has it.", "https://files.example"))
	expect("what is too little", all)

	// A person in two apps, and a person's entry that leads to the same page.
	put("desk", nil, doc("u1", "person", "A. Berg", "anna@nordwind.example", ""))
	note, err := s.AddContextEntry(ctx, ContextEntry{Title: "Terms agreed", Body: "Thirty days.", Ref: "http://FILES.example/contracts/12#top", Owner: "alice", OwnerID: "a1", Readers: []string{ReadersAll}})
	if err != nil {
		t.Fatal(err)
	}
	more := "A. same Anna, Anna refs Nordwind, Contract page Terms, Contract person A., Contract person Anna, Late address Contract, Late address Terms, Late number Invoice, Late person Nordwind"
	expect("the same person, the same page", more)

	// An entry named by its own page in the console.
	if _, err := s.AddContextEntry(ctx, ContextEntry{Title: "Minutes", Body: fmt.Sprintf("As in https://console.cell.example/knowledge/%d.", note.ID), Owner: "alice", OwnerID: "a1", Readers: []string{ReadersAll}}); err != nil {
		t.Fatal(err)
	}
	expect("by the console's page", "A. same Anna, Anna refs Nordwind, Contract page Terms, Contract person A., Contract person Anna, Late address Contract, Late address Terms, Late number Invoice, Late person Nordwind, Minutes address Terms")

	// The links follow a change, a replacement and a deletion.
	note.Ref = ""
	if note, err = s.UpdateContextEntry(ctx, note); err != nil {
		t.Fatal(err)
	}
	put("desk", []string{"u1"}, doc("T-100", "ticket", "Late delivery", "Solved. INV-2041 was right.", ""))
	expect("after the changes", "Anna refs Nordwind, Contract person Anna, Late number Invoice, Minutes address Terms")
	if err := s.DeleteContextEntry(ctx, note.ID, "a1"); err != nil {
		t.Fatal(err)
	}
	expect("after the deletion", "Anna refs Nordwind, Contract person Anna, Late number Invoice")

	// A person connects and takes apart; what they took apart, no rule
	// links again until a person does.
	late, invoice, anna := byTitle("Late delivery").ID, byTitle("Invoice of March").ID, byTitle("Anna Berg").ID
	for range 2 {
		if err := s.ConnectContext(ctx, late, anna, "bob", "b1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DisconnectContext(ctx, invoice, late, "bob", "b1"); err != nil {
		t.Fatal(err)
	}
	put("desk", nil, doc("T-100", "ticket", "Late delivery", "INV-2041 again.", ""))
	expect("after the rule ran again", "Anna connected Late, Anna refs Nordwind, Contract person Anna")
	if err := s.DisconnectContext(ctx, invoice, late, "bob", "b1"); err != nil {
		t.Errorf("taking apart what is apart: %v", err)
	}
	if err := s.ConnectContext(ctx, late, invoice, "bob", "b1"); err != nil {
		t.Fatal(err)
	}
	expect("connected again", "Anna connected Late, Anna refs Nordwind, Contract person Anna, Invoice connected Late, Late number Invoice")

	// The links of one entry, with those that make a number mean nothing.
	put("shop", nil, doc("INV-2041", "document", "Order", "Sent.", ""))
	ls, err := s.ContextLinks(ctx, []int64{invoice})
	if err != nil || len(ls) != 3 {
		t.Errorf("of the invoice: %+v, %v", ls, err)
	}
	// An app that goes takes its entries' links along.
	if _, err := s.DropAppEntries(ctx, []string{"crm", "files"}); err != nil {
		t.Fatal(err)
	}
	expect("after the apps went", "Anna refs Nordwind, Contract person Anna")
}

func TestLinkKeys(t *testing.T) {
	for raw, want := range map[string]string{
		"https://A.example:443/x/": "a.example/x", "http://a.example/x#y": "a.example/x", "https://a.example/?id=3": "a.example?id=3",
		"https://a.example/": "", "ftp://a.example/x": "", "": "",
	} {
		if got := address(raw); got != want {
			t.Errorf("address %q: %q, want %q", raw, got, want)
		}
	}
	for title, want := range map[string]string{
		"Anna van der Berg": "Anna van der Berg", "Müller & Söhne GmbH": "Müller & Söhne GmbH", "Nordwind": "", "Berg, Anna": "", "notes of Anna": "",
		"Anna Maria Berg Meier Von Alt": "",
	} {
		if got := fullName(title); got != want {
			t.Errorf("name %q: %q, want %q", title, got, want)
		}
	}
	if got := fullNames("With (Anna Berg's) and Müller & Söhne GmbH. Then"); !slices.Contains(got, "Anna Berg") || !slices.Contains(got, "Müller & Söhne GmbH") || slices.Contains(got, "GmbH Then") {
		t.Errorf("names in a text: %q", got)
	}
	if got := trimURL("https://a.example/x_(y))."); got != "https://a.example/x_(y))" {
		t.Errorf("trimmed: %q", got)
	}
}
