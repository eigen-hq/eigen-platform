package store

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

type actions interface {
	StartAction(ctx context.Context, a Action) (int64, error)
	EndAction(ctx context.Context, id int64, at time.Time, outcome, detail string, targets []string) error
	AddTargets(ctx context.Context, id int64, targets []string) error
	RecordAction(ctx context.Context, a Action) (bool, error)
	Actions(ctx context.Context, f ActionFilter) ([]Action, error)
}

func TestMemoryActions(t *testing.T) { testActions(t, &Memory{}) }

func TestDBActions(t *testing.T) {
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
	if err := db.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "truncate actions"); err != nil {
		t.Fatal(err)
	}
	testActions(t, db)
}

// What an API process was doing when it went is ended by another one, once
// nobody spoke for it for a while; what still runs stays open, or opens again,
// also after the database was away, and an end it did not take is written
// later. One it never takes holds up no other (E-1056).
func TestDBCutOff(t *testing.T) {
	here, ctx := testDB(t), t.Context()
	start := func(db *DB, name string, targets ...string) int64 {
		t.Helper()
		id, err := db.StartAction(ctx, Action{ActorKind: ByPerson, Actor: "ann", Action: name, Targets: targets, StartedAt: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	there, gone := &DB{pool: here.pool}, &DB{pool: here.pool}
	runs, late, slow := start(here, "runs", "app/wiki"), start(here, "late", "app/wiki"), start(there, "slow", "app/wiki")
	unheard, never := start(there, "unheard", "app/wiki"), start(here, "never")
	lost, fresh := start(gone, "lost"), start(gone, "fresh")
	left, leave := context.WithCancel(ctx)
	leave()
	if err := here.EndAction(left, late, time.Now(), Succeeded, "done\x00\xff", []string{"app/\x00"}); err == nil {
		t.Fatal("an end without a database")
	}
	if err := here.EndAction(ctx, never, time.Now(), "no outcome", "", nil); err == nil {
		t.Fatal("an end the database does not take")
	}
	if _, err := here.pool.Exec(ctx, "update actions set alive_at = now() - interval '6 minutes' where id <> $1", fresh); err != nil {
		t.Fatal(err)
	}
	if err := here.EndCutOff(ctx); err == nil {
		t.Error("nothing said of the end that was not written")
	}
	if err := errors.Join(there.EndAction(ctx, slow, time.Now(), Accepted, "after all", nil), there.KeepActions(ctx)); err != nil {
		t.Fatal(err)
	}
	_ = here.EndCutOff(ctx)
	all, err := here.Actions(ctx, ActionFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][2]string{runs: {"", ""}, late: {Succeeded, "done\uFFFD\uFFFD"}, slow: {Accepted, "after all"}, unheard: {"", ""},
		never: {Failed, cutOff}, lost: {Failed, cutOff}, fresh: {"", ""}}
	for _, a := range all {
		if got := [2]string{a.Outcome, a.Detail}; got != want[a.ID] {
			t.Errorf("%s: %q, want %q", a.Action, got, want[a.ID])
		}
		if a.ID == lost && !slices.Equal(a.Targets, []string{"cell"}) {
			t.Errorf("lost: targets %v", a.Targets)
		}
	}
}

func testActions(t *testing.T, s actions) {
	ctx := context.Background()
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	id, err := s.StartAction(ctx, Action{ActorKind: ByPerson, Actor: "alice", Action: "createUser", Targets: []string{"cell"}, StartedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	// An open action has no outcome yet.
	if got, _ := s.Actions(ctx, ActionFilter{Limit: 10}); len(got) != 1 || got[0].Outcome != "" || got[0].EndedAt != nil {
		t.Fatalf("open action: %+v", got)
	}
	// A target added while it is open is there at once, and only once.
	if err := s.AddTargets(ctx, id, []string{"user/bob"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Actions(ctx, ActionFilter{Target: "user/bob", Limit: 10}); len(got) != 1 {
		t.Fatalf("by target: %+v", got)
	}
	if got, _ := s.Actions(ctx, ActionFilter{Task: "other", Target: "user/bob", Limit: 10}); len(got) != 0 {
		t.Fatalf("by another task: %+v", got)
	}
	if err := s.EndAction(ctx, id, at.Add(time.Second), Succeeded, "", []string{"user/bob", "cell"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddTargets(ctx, id, []string{"user/carol"}); !errors.Is(err, ErrNoAction) {
		t.Errorf("targets of an ended action: %v", err)
	}
	if err := s.EndAction(ctx, id, at.Add(time.Second), Failed, "again", nil); !errors.Is(err, ErrNoAction) {
		t.Errorf("second end: %v", err)
	}
	got, _ := s.Actions(ctx, ActionFilter{Limit: 10})
	if len(got) != 1 || got[0].Outcome != Succeeded || !slices.Equal(got[0].Targets, []string{"cell", "user/bob"}) || !got[0].EndedAt.Equal(at.Add(time.Second)) {
		t.Fatalf("ended action: %+v", got)
	}

	// A run is recorded once by its key, also when it is written again.
	run := Action{Key: "change/uid-1", ActorKind: ByOperator, Actor: "cell-operator", Action: "restart", Targets: []string{"app/wiki"},
		Task: "t-1", Outcome: RolledBack, Detail: "health check failed", StartedAt: at.Add(-time.Hour), EndedAt: new(at.Add(-time.Hour + time.Minute))}
	for i, want := range []bool{true, false} {
		if added, err := s.RecordAction(ctx, run); err != nil || added != want {
			t.Fatalf("record %d: %v, %v", i, added, err)
		}
	}
	for i := range 3 {
		if _, err := s.StartAction(ctx, Action{ActorKind: ByAgent, Actor: "ops", Action: "createNote", Targets: []string{"cell"}, StartedAt: at.Add(time.Duration(i+1) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}

	// Newest start first, so a run recorded late sorts by when it ran; pages
	// follow on from the last id of the page before.
	all, _ := s.Actions(ctx, ActionFilter{Limit: 10})
	if len(all) != 5 || all[0].Action != "createNote" || all[4].Key != "change/uid-1" || all[4].Task != "t-1" {
		t.Fatalf("all: %+v", all)
	}
	page, _ := s.Actions(ctx, ActionFilter{Limit: 2, Before: all[1].ID})
	if len(page) != 2 || page[0].ID != all[2].ID || page[1].ID != all[3].ID {
		t.Errorf("second page: %+v", page)
	}
	since, _ := s.Actions(ctx, ActionFilter{Limit: 10, Since: at, Until: at.Add(2 * time.Minute)})
	if len(since) != 2 || since[0].Action != "createNote" || since[1].Action != "createUser" {
		t.Errorf("period: %+v", since)
	}

	// Machines are actors too; a key prefix picks runs of one kind.
	join := Action{Key: "join/uid-2", ActorKind: ByMachine, Actor: "n2", Action: "join", Targets: []string{"node/n2"},
		Outcome: Succeeded, StartedAt: at, EndedAt: &at}
	if added, err := s.RecordAction(ctx, join); err != nil || !added {
		t.Fatalf("join: %v, %v", added, err)
	}
	if joins, _ := s.Actions(ctx, ActionFilter{Limit: 10, KeyPrefix: "join/"}); len(joins) != 1 || joins[0].Actor != "n2" {
		t.Errorf("joins: %+v", joins)
	}
}
