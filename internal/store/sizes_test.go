package store

import (
	"context"
	"os"
	"testing"
	"time"
)

type sizes interface {
	RecordDatabaseSizes(ctx context.Context, sizes []DatabaseSize) error
	DatabaseSizes(ctx context.Context, since time.Time) ([]DatabaseSize, error)
}

func TestMemorySizes(t *testing.T) { testSizes(t, &Memory{}) }

func TestDBSizes(t *testing.T) {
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
	testSizes(t, db)
}

// A day keeps its app's newest size; the samples come by app, oldest
// first, from since on (E-534).
func testSizes(t *testing.T, s sizes) {
	ctx := context.Background()
	day := time.Now().UTC().Truncate(24 * time.Hour)
	if err := s.RecordDatabaseSizes(ctx, []DatabaseSize{
		{App: "shop", Bytes: 100, At: day.Add(-48 * time.Hour)},
		{App: "shop", Bytes: 150, At: day.Add(time.Hour)},
		{App: "wiki", Bytes: 7, At: day.Add(time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordDatabaseSizes(ctx, []DatabaseSize{{App: "shop", Bytes: 160, At: day.Add(2 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.DatabaseSizes(ctx, day.Add(-72*time.Hour))
	if err != nil || len(got) != 3 || got[0].Bytes != 100 || got[1].Bytes != 160 || !got[1].At.Equal(day.Add(2*time.Hour)) || got[2].App != "wiki" {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := s.DatabaseSizes(ctx, day); err != nil || len(got) != 2 {
		t.Errorf("since today: %v %+v", err, got)
	}
}
