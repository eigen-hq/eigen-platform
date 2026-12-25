package store

import (
	"context"
	"os"
	"testing"
)

type ratings interface {
	Rate(ctx context.Context, r Rating) error
	Unrate(ctx context.Context, task string, seq int, personID string) error
	Ratings(ctx context.Context, tasks ...string) ([]Rating, error)
}

func TestMemoryRatings(t *testing.T) { testRatings(t, &Memory{}) }

func TestDBRatings(t *testing.T) {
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
	// From scratch: another test leaves the schema at a version from the
	// future.
	if _, err := db.pool.Exec(ctx, "drop table if exists history, context_words, traces_sent, task_ratings, device_codes, devices, live_turns, rate_buckets, web_seen, shared_state, promises, database_sizes, traffic, dns_lookups, expected_hosts, context_vectors, quarantine_pieces, quarantine, task_steps, gateway_usage, attachments, model_usage, context_links, context_keys, context_apps, context_entries, actions, notes, task_items, task_headers, cell_identity, schema_version"); err != nil {
		t.Fatal(err)
	}
	testRatings(t, db)
}

// A person has one rating per answer: the last they gave.
func testRatings(t *testing.T, db ratings) {
	ctx := context.Background()
	for _, r := range []Rating{
		{Task: "a", Seq: 3, PersonID: "1", Person: "sarah", Up: true},
		{Task: "a", Seq: 3, PersonID: "2", Person: "jonas", Up: true},
		{Task: "b", Seq: 1, PersonID: "1", Person: "sarah", Up: true},
		{Task: "a", Seq: 3, PersonID: "1", Person: "sarah", Comment: "wrong app"},
	} {
		if err := db.Rate(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Unrate(ctx, "a", 3, "2"); err != nil {
		t.Fatal(err)
	}
	if err := db.Unrate(ctx, "none", 0, "2"); err != nil {
		t.Fatal(err)
	}
	got, err := db.Ratings(ctx, "a")
	if err != nil || len(got) != 1 || got[0].Up || got[0].Comment != "wrong app" || got[0].Person != "sarah" || got[0].At.IsZero() {
		t.Errorf("ratings of a: %+v %v", got, err)
	}
	if got, err := db.Ratings(ctx); err != nil || len(got) != 2 {
		t.Errorf("every rating: %+v %v", got, err)
	}
}
