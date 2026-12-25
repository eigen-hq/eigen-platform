package store

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestMemoryForgetsAPerson(t *testing.T) { testForgetPerson(t, &Memory{}) }

func TestDBForgetsAPerson(t *testing.T) {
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
	// From scratch, as the other tests here.
	if _, err := db.pool.Exec(ctx, "drop table if exists context_words, traces_sent, task_ratings, device_codes, devices, live_turns, rate_buckets, web_seen, shared_state, promises, database_sizes, traffic, dns_lookups, expected_hosts, context_vectors, quarantine_pieces, quarantine, task_steps, gateway_usage, attachments, model_usage, context_links, context_keys, context_apps, context_entries, actions, notes, task_items, task_headers, cell_identity, schema_version"); err != nil {
		t.Fatal(err)
	}
	testForgetPerson(t, db)
}

// What is kept about a person for them alone goes; what they shared, and
// what is about others or nobody, stays.
func testForgetPerson(t *testing.T, db interface {
	notes
	contextIndex
	ratings
	promises
	ForgetPerson(ctx context.Context, id string) error
}) {
	ctx := context.Background()
	for _, id := range []string{"ben", "anna"} {
		if _, err := db.AddNote(ctx, Note{Scope: PersonScope(id), Kind: KindFact, Text: "Works from home on Mondays", WriterKind: ByAgent, Writer: "ops"}); err != nil {
			t.Fatal(err)
		}
		for title, readers := range map[string][]string{"My own": {}, "For all": {ReadersAll}} {
			if _, err := db.AddContextEntry(ctx, ContextEntry{Title: title, Body: "x", Owner: id, OwnerID: id, Readers: readers}); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Rate(ctx, Rating{Task: "a", Seq: 1, PersonID: id, Person: id, Comment: "wrong"}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.AddPromise(ctx, Promise{Task: "a", Agent: "ops", Person: id, PersonID: id, What: "Look again", Due: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.AddPromise(ctx, Promise{Task: "a", Agent: "ops", What: "Look at the backups", Due: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	kept := func(id string) (n, own, shared, rated, promised int) {
		ns, err := db.Notes(ctx, []Scope{PersonScope(id)}, true)
		if err != nil {
			t.Fatal(err)
		}
		es, err := db.ContextEntries(ctx, ContextQuery{User: id, Principals: []string{ReadersAll}, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			switch {
			case e.OwnerID != id:
			case len(e.Readers) == 0:
				own++
			default:
				shared++
			}
		}
		rs, err := db.Ratings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rs {
			if r.PersonID == id {
				rated++
			}
		}
		ps, err := db.Promises(ctx, PromiseFilter{PersonID: id})
		if err != nil {
			t.Fatal(err)
		}
		return len(ns), own, shared, rated, len(ps)
	}
	for range 2 { // again, and for nobody: no error, nothing more
		if err := db.ForgetPerson(ctx, "ben"); err != nil {
			t.Fatal(err)
		}
		if err := db.ForgetPerson(ctx, ""); err != nil {
			t.Fatal(err)
		}
	}
	if n, own, shared, rated, promised := kept("ben"); n+own+rated+promised != 0 || shared != 1 {
		t.Errorf("of ben stay %d notes, %d own and %d shared entries, %d ratings, %d promises", n, own, shared, rated, promised)
	}
	if n, own, shared, rated, promised := kept("anna"); n != 1 || own != 1 || shared != 1 || rated != 1 || promised != 1 {
		t.Errorf("of anna stay %d notes, %d own and %d shared entries, %d ratings, %d promises", n, own, shared, rated, promised)
	}
	if ps, err := db.Promises(ctx, PromiseFilter{Unowned: true, PersonID: "ben"}); err != nil || len(ps) != 1 {
		t.Errorf("promises to nobody: %+v %v", ps, err)
	}
}
