package store

import (
	"context"
	"os"
	"testing"
	"time"
)

type lookups interface {
	RecordLookups(ctx context.Context, ls []Lookup) error
	Lookups(ctx context.Context, since time.Time) ([]Lookup, error)
	LastLookup(ctx context.Context) (time.Time, error)
	ExpectedHosts(ctx context.Context) (map[string][]string, error)
	SetExpectedHosts(ctx context.Context, app string, hosts []string, by string) error
}

func TestMemoryLookups(t *testing.T) { testLookups(t, &Memory{}) }

func TestDBLookups(t *testing.T) {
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
	testLookups(t, db)
}

// Lookups of the same day, source and name add up and keep the first and
// last time; days past LookupKeep go; an app's expected names are replaced
// whole.
func testLookups(t *testing.T, s lookups) {
	ctx := context.Background()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	at := func(h int) time.Time { return today.Add(time.Duration(h) * time.Hour) }
	l := func(day time.Time, host string, n int64, first, last time.Time) Lookup {
		return Lookup{Day: day, Source: "app/wiki", Host: host, Lookups: n, First: first, Last: last}
	}
	old := today.AddDate(0, 0, -40)
	for _, ls := range [][]Lookup{
		{l(old, "gone.example.com", 1, old, old), l(today, "a.example.com", 2, at(1), at(2))},
		{l(today, "a.example.com", 3, at(0), at(1)), l(today, "b.example.com", 1, at(3), at(3))},
	} {
		if err := s.RecordLookups(ctx, ls); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Lookups(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Host != "a.example.com" || got[0].Lookups != 5 || !got[0].First.Equal(at(0)) || !got[0].Last.Equal(at(2)) || got[1].Host != "b.example.com" {
		t.Errorf("lookups %+v", got)
	}
	if last, err := s.LastLookup(ctx); err != nil || !last.Equal(at(3)) {
		t.Errorf("last lookup %v, %v", last, err)
	}
	for _, hosts := range [][]string{{"a.example.com", "c.example.com"}, {"a.example.com"}} {
		if err := s.SetExpectedHosts(ctx, "wiki", hosts, "ann"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetExpectedHosts(ctx, "tool", nil, "ann"); err != nil {
		t.Fatal(err)
	}
	if ex, err := s.ExpectedHosts(ctx); err != nil || len(ex) != 1 || len(ex["wiki"]) != 1 || ex["wiki"][0] != "a.example.com" {
		t.Errorf("expected %v, %v", ex, err)
	}
}
