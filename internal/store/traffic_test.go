package store

import (
	"context"
	"os"
	"testing"
	"time"
)

type traffic interface {
	RecordTraffic(ctx context.Context, ts []Traffic) error
	TrafficSince(ctx context.Context, since time.Time) ([]Traffic, error)
	TrafficReadTo(ctx context.Context, kind string) (time.Time, error)
	RecordAction(ctx context.Context, a Action) (bool, error)
	AgentWork(ctx context.Context, since time.Time) ([]Work, error)
}

func TestMemoryTraffic(t *testing.T) { testTraffic(t, &Memory{}) }

func TestDBTraffic(t *testing.T) {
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
	testTraffic(t, db)
}

// Traffic of the same hour, source, target and kind adds up, its peak is
// the highest; a span sums its hours and names the newest; the newest read
// of a kind is where its meter goes on; agents' actions count per target
// (E-530).
func testTraffic(t *testing.T, s traffic) {
	ctx := context.Background()
	hour := time.Now().UTC().Truncate(time.Hour)
	read := hour.Add(10 * time.Minute)
	if err := s.RecordTraffic(ctx, []Traffic{
		{Hour: hour, Source: "app/reports", Target: "app/data", Kind: TrafficConnections, N: 2, Peak: 5, ReadTo: read},
		{Hour: hour.Add(-time.Hour), Source: "app/reports", Target: "app/shop", Kind: TrafficCalls, N: 10, ReadTo: read.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTraffic(ctx, []Traffic{
		{Hour: hour, Source: "app/reports", Target: "app/data", Kind: TrafficConnections, N: 1, Peak: 3, ReadTo: read.Add(time.Minute)},
		{Hour: hour, Source: "app/reports", Target: "app/shop", Kind: TrafficCalls, N: 4, ReadTo: read},
	}); err != nil {
		t.Fatal(err)
	}
	ts, err := s.TrafficSince(ctx, hour.Add(-time.Hour))
	if err != nil || len(ts) != 2 {
		t.Fatalf("%v %+v", err, ts)
	}
	if c := ts[0]; c.Target != "app/data" || c.N != 3 || c.Peak != 5 || !c.Hour.Equal(hour) {
		t.Errorf("connections %+v", c)
	}
	if c := ts[1]; c.Target != "app/shop" || c.N != 14 || !c.Hour.Equal(hour) {
		t.Errorf("calls %+v", c)
	}
	if ts, _ := s.TrafficSince(ctx, hour); len(ts) != 2 || ts[1].N != 4 {
		t.Errorf("the last hour: %+v", ts)
	}
	if at, err := s.TrafficReadTo(ctx, TrafficCalls); err != nil || !at.Equal(read) {
		t.Errorf("calls read to %v %v", at, err)
	}
	if at, err := s.TrafficReadTo(ctx, TrafficTools); err != nil || !at.IsZero() {
		t.Errorf("tools read to %v %v", at, err)
	}
	for _, a := range []Action{
		{ActorKind: ByAgent, Actor: "ops", Action: "restartApp", Targets: []string{"app/shop", "change/c1"}, StartedAt: hour},
		{ActorKind: ByAgent, Actor: "ops", Action: "callAppTool", Targets: []string{"app/shop"}, StartedAt: hour},
		{ActorKind: ByAgent, Actor: "ops", Action: "restartApp", Targets: []string{"app/shop"}, StartedAt: hour.Add(-48 * time.Hour)},
		{ActorKind: ByPerson, Actor: "ada", Action: "restartApp", Targets: []string{"app/shop"}, StartedAt: hour},
	} {
		if _, err := s.RecordAction(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	work, err := s.AgentWork(ctx, hour.Add(-time.Hour))
	if err != nil || len(work) != 2 || work[0] != (Work{Agent: "ops", Target: "app/shop", N: 2}) || work[1].Target != "change/c1" {
		t.Errorf("%v %+v", err, work)
	}
}
