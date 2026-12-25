package store

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"
)

type usage interface {
	RecordUsage(ctx context.Context, u Usage) error
	Spent(ctx context.Context, since time.Time) ([]Spend, error)
	RecordGatewayUsage(ctx context.Context, us []GatewayUsage) error
	GatewaySpent(ctx context.Context, since time.Time) ([]GatewayUsage, error)
	UsageByDay(ctx context.Context, since time.Time, loc *time.Location) ([]DayUsage, error)
	UsageByTask(ctx context.Context, since time.Time) ([]TaskUsage, error)
}

func TestMemoryUsage(t *testing.T) { testUsage(t, &Memory{}) }

func TestDBUsage(t *testing.T) {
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
	testUsage(t, db)
}

// A call recorded twice counts once, another call at the same position
// counts; spend sums per agent and model.
func testUsage(t *testing.T, s usage) {
	ctx := context.Background()
	start := time.Now().Add(-time.Minute)
	for _, u := range []Usage{
		{Task: "t1", Seq: 1, Agent: "ops", Model: "m", Input: 100, Output: 10},
		{Task: "t1", Seq: 1, Agent: "ops", Model: "m", Input: 100, Output: 10},
		{Task: "t1", Seq: 4, Agent: "ops", Model: "m", Input: 200, Cached: 120, Output: 20},
		{Task: "t1", Seq: 4, Call: "again", Agent: "ops", Model: "m", Input: 1, Output: 1},
		{Task: "t1", Seq: 4, Call: "again", Agent: "ops", Model: "m", Input: 1, Output: 1},
		{Task: "t2", Seq: 1, Agent: "ops", Model: "n", Input: 5, Output: 1},
		{Task: "t3", Seq: 1, Agent: "aide", Model: "m", Input: 7, Output: 2},
		// A person's task: its spend counts for them too (E-284).
		{Task: "t4", Seq: 1, Agent: "ops", Model: "m", Input: 3, Output: 1, Requester: "ann"},
	} {
		if err := s.RecordUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Spent(ctx, start)
	want := []Spend{{"aide", "", "m", 7, 0, 2}, {"ops", "", "m", 301, 120, 31}, {"ops", "", "n", 5, 0, 1}, {"ops", "ann", "m", 3, 0, 1}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("spent: %v %v, want %v", got, err, want)
	}
	if got, err := s.Spent(ctx, time.Now().Add(time.Minute)); err != nil || len(got) != 0 {
		t.Errorf("spent since later: %v %v", got, err)
	}

	// Per task, for what each cost (E-772).
	byTask, err := s.UsageByTask(ctx, start)
	if want := []TaskUsage{{"t1", "m", 301, 120, 31}, {"t2", "n", 5, 0, 1}, {"t3", "m", 7, 0, 2}, {"t4", "m", 3, 0, 1}}; err != nil || !slices.Equal(byTask, want) {
		t.Errorf("by task: %v %v, want %v", byTask, err, want)
	}

	// What the gateway counted sums per account and model (E-232).
	for _, us := range [][]GatewayUsage{
		{{Account: "client-laptop", Model: "m", Input: 10, Output: 1}, {Account: "client-ci", Model: "m", Input: 3}},
		{{Account: "client-laptop", Model: "m", Input: 5, Output: 2}},
	} {
		if err := s.RecordGatewayUsage(ctx, us); err != nil {
			t.Fatal(err)
		}
	}
	gw, err := s.GatewaySpent(ctx, start)
	for i := range gw {
		gw[i].At = time.Time{}
	}
	if want := []GatewayUsage{{Account: "client-ci", Model: "m", Input: 3}, {Account: "client-laptop", Model: "m", Input: 15, Output: 3}}; err != nil || !slices.Equal(gw, want) {
		t.Fatalf("gateway spent: %v %v, want %v", gw, err, want)
	}
	if got, err := s.GatewaySpent(ctx, time.Now().Add(time.Minute)); err != nil || len(got) != 0 {
		t.Errorf("gateway spent since later: %v %v", got, err)
	}

	// Per day, the day starting at midnight in the zone asked for (E-533).
	loc, _ := time.LoadLocation("Asia/Karachi") // the cell names its zone so, never by offset
	y, mo, d := time.Now().In(loc).Date()
	day := time.Date(y, mo, d, 0, 0, 0, 0, loc)
	days, err := s.UsageByDay(ctx, start, loc)
	for i := range days {
		if days[i].Day.Equal(day) {
			days[i].Day = time.Time{}
		}
	}
	if want := []DayUsage{{Account: "client-ci", Model: "m", Input: 3}, {Account: "client-laptop", Model: "m", Input: 15, Output: 3},
		{Agent: "aide", Model: "m", Input: 7, Output: 2}, {Agent: "ops", Model: "m", Input: 304, Cached: 120, Output: 32}, {Agent: "ops", Model: "n", Input: 5, Output: 1}}; err != nil || !slices.Equal(days, want) {
		t.Errorf("by day: %v %v, want %v", days, err, want)
	}
}
