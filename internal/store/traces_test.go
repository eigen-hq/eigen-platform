package store

import (
	"context"
	"os"
	"testing"
)

type traces interface {
	TraceWasSent(ctx context.Context, t TraceSent) error
	TracesSent(ctx context.Context, app string) ([]TraceSent, error)
	RecordUsage(ctx context.Context, u Usage) error
	UsageOf(ctx context.Context, task string) ([]Usage, error)
}

func TestMemoryTraces(t *testing.T) { testTraces(t, &Memory{}) }

func TestDBTraces(t *testing.T) {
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
	testTraces(t, db)
}

// What an app got is kept once per answer, apart from what others got; a
// task's model calls come in the order of its transcript.
func testTraces(t *testing.T, db traces) {
	ctx := context.Background()
	for _, s := range []TraceSent{{App: "a", Task: "t", Run: 1}, {App: "a", Task: "t", Run: 1}, {App: "a", Task: "t", Run: 2}, {App: "b", Task: "t", Run: 1}} {
		if err := db.TraceWasSent(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.TracesSent(ctx, "a")
	if err != nil || len(got) != 2 || got[0].Run != 1 || got[1].Run != 2 || got[1].At.IsZero() {
		t.Errorf("sent to a: %v, %v", got, err)
	}
	for _, u := range []Usage{{Task: "t", Seq: 4, Agent: "ops", Model: "m", Input: 9, Cached: 6, Output: 1}, {Task: "t", Seq: 1, Agent: "ops", Model: "m", Input: 5}, {Task: "x", Seq: 1, Agent: "ops", Model: "m", Input: 5}} {
		if err := db.RecordUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	us, err := db.UsageOf(ctx, "t")
	if err != nil || len(us) != 2 || us[0].Seq != 1 || us[1].Cached != 6 || us[1].Output != 1 || us[1].At.IsZero() {
		t.Errorf("calls of t: %+v, %v", us, err)
	}
}
