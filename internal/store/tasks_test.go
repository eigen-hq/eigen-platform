package store

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

type headers interface {
	KeepTasks(ctx context.Context, cell string, changed []Header, live []string) error
	TasksBefore(ctx context.Context, cell string) ([]Header, error)
	AdoptCell(ctx context.Context, cell string) (bool, error)
	StartAction(ctx context.Context, a Action) (int64, error)
	Actions(ctx context.Context, f ActionFilter) ([]Action, error)
}

func testDB(t *testing.T) *DB {
	t.Helper()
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
	return db
}

func TestMemoryTaskHeaders(t *testing.T) { testTaskHeaders(t, &Memory{}) }

func TestDBTaskHeaders(t *testing.T) { testTaskHeaders(t, testDB(t)) }

// A cell keeps its tasks' headers and drops a deleted task's; a database
// restored into another cell keeps the lost cell's as they were and has
// their running actions closed (E-537).
func testTaskHeaders(t *testing.T, s headers) {
	ctx := context.Background()
	task := func(uid, name, rv string) Header {
		raw, _ := json.Marshal(map[string]any{"metadata": map[string]any{"uid": uid, "name": name, "resourceVersion": rv,
			"creationTimestamp": time.Now().UTC().Format(time.RFC3339)}})
		return Header{UID: uid, Name: name, Task: raw}
	}
	if restored, err := s.AdoptCell(ctx, "old"); err != nil || restored {
		t.Fatalf("first cell: %v %v", restored, err)
	}
	running, err := s.StartAction(ctx, Action{ActorKind: "person", Actor: "ann", Action: "PUT /v0/apps/{name}", Targets: []string{"app/wiki"}, StartedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.KeepTasks(ctx, "old", []Header{task("u1", "task-a", "1"), task("u2", "task-b", "1")}, []string{"u1", "u2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.KeepTasks(ctx, "old", []Header{task("u1", "task-a", "2")}, []string{"u1"}); err != nil {
		t.Fatal(err)
	}
	if hs, err := s.TasksBefore(ctx, "old"); err != nil || len(hs) != 0 {
		t.Fatalf("the cell's own tasks are no restored ones: %v %v", hs, err)
	}
	// Restored into a new cell.
	if restored, err := s.AdoptCell(ctx, "new"); err != nil || !restored {
		t.Fatalf("a database of another cell: %v %v", restored, err)
	}
	if restored, err := s.AdoptCell(ctx, "new"); err != nil || restored {
		t.Fatalf("adopted twice: %v %v", restored, err)
	}
	hs, err := s.TasksBefore(ctx, "new")
	if err != nil || len(hs) != 1 || hs[0].Name != "task-a" {
		t.Fatalf("restored tasks %v %v, want task-a alone (task-b was deleted)", hs, err)
	}
	var kept map[string]map[string]string
	if err := json.Unmarshal(hs[0].Task, &kept); err != nil || kept["metadata"]["resourceVersion"] != "2" {
		t.Errorf("kept %s", hs[0].Task)
	}
	// The new cell's own tasks never delete the lost cell's.
	if err := s.KeepTasks(ctx, "new", []Header{task("u9", "task-z", "1")}, []string{"u9"}); err != nil {
		t.Fatal(err)
	}
	if hs, err := s.TasksBefore(ctx, "new"); err != nil || len(hs) != 1 {
		t.Errorf("after the new cell's pass: %v %v", hs, err)
	}
	actions, err := s.Actions(ctx, ActionFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actions {
		if a.ID == running && (a.Outcome != Failed || a.EndedAt == nil) {
			t.Errorf("the lost cell's running action: %+v", a)
		}
	}
}

// One process holds a name at a time; another waits or is told no (E-537).
func TestDBLocks(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	unlock, err := db.Lock(ctx, "structure")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := db.TryLock(ctx, "structure"); ok || err != nil {
		t.Fatalf("a second holder: %v %v", ok, err)
	}
	other, ok, err := db.TryLock(ctx, "policy")
	if !ok || err != nil {
		t.Fatalf("another name: %v %v", ok, err)
	}
	other()
	got := make(chan error, 1)
	go func() {
		u, err := db.Lock(ctx, "structure")
		if err == nil {
			u()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("took a held lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter never got the lock")
	}
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	held, err := db.Lock(ctx, "structure")
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	if _, err := db.Lock(short, "structure"); err == nil {
		t.Fatal("a wait past its context took the lock")
	}
}
