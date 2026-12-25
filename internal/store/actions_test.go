package store

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"testing"
	"time"
)

type actions interface {
	StartAction(ctx context.Context, a Action) (int64, error)
	EndAction(ctx context.Context, id int64, at time.Time, outcome, detail string, targets []string) error
	AddTargets(ctx context.Context, id int64, targets []string) error
	RecordAction(ctx context.Context, a Action) (bool, error)
	KeepParts(ctx context.Context, id int64, run int32, parts []Part) error
	TakeBack(ctx context.Context, ids []int64, by int64) (bool, error)
	Actions(ctx context.Context, f ActionFilter) ([]Action, error)
}

func TestMemoryActions(t *testing.T) { testActions(t, &Memory{}) }

func TestDBActions(t *testing.T) { testActions(t, testDB(t)) }

// A database that takes the call and stays silent: what somebody wants to do is
// refused after a moment, also behind a pass that has all the time (E-1244).
func TestSilentDatabase(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0") // the kernel takes the call
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	db, err := Open(t.Context(), "postgres://cell@"+silent.Addr().String()+"/cell?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	startLimit = 200 * time.Millisecond
	defer func() { startLimit = 10 * time.Second }()
	pass, stop := context.WithCancel(t.Context())
	passed := make(chan error, 1)
	go func() { passed <- db.EndCutOff(pass) }()
	defer func() { stop(); <-passed }()
	for len(db.turn) == 0 {
		time.Sleep(time.Millisecond)
	}
	clicked := make(chan error, 1)
	go func() {
		_, err := db.StartAction(t.Context(), Action{ActorKind: ByPerson, Actor: "ann", Action: "restartApp"})
		clicked <- err
	}()
	select {
	case err := <-clicked:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("a silent database: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("still waiting for a database that says nothing")
	}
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
	there, gone := newDB(here.pool), newDB(here.pool)
	runs, late, slow := start(here, "runs", "app/wiki"), start(here, "late", "app/wiki"), start(there, "slow", "app/wiki")
	unheard, never := start(there, "unheard", "app/wiki"), start(here, "never")
	lost, fresh := start(gone, "lost"), start(gone, "fresh")
	if _, err := here.RecordAction(ctx, Action{Key: "incident/app/wiki@1", ActorKind: ByOperator, Actor: "cell-operator", Action: "lasts", StartedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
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
		// What lasts is no process's: it stays open (E-1038).
		if got := [2]string{a.Outcome, a.Detail}; got != want[a.ID] || a.Key != "" && a.EndedAt != nil {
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
	if got, _ := s.Actions(ctx, ActionFilter{Person: "bob", Limit: 10}); len(got) != 1 {
		t.Errorf("done to bob's account: %+v", got)
	}
	if got, _ := s.Actions(ctx, ActionFilter{Person: "nobody", Limit: 10}); len(got) != 0 {
		t.Errorf("of nobody: %+v", got)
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

	// What an action did is kept with the way back; one that comes second
	// takes nothing back, and a way back that did not get through opens again.
	// Several go together or not at all (E-1040).
	parts := []Part{{Action: "createGroup", Targets: []string{"group/sales"}, Back: json.RawMessage(`{"operation": "deleteGroup"}`)}, {Action: "inviteUser", Targets: []string{"user/bob"}}}
	other := all[0].ID
	for _, x := range []int64{id, other} {
		if err := s.KeepParts(ctx, x, 2, parts); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct {
		ids  []int64
		by   int64
		took bool
		now  [2]int64
	}{{[]int64{id}, 7, true, [2]int64{7, 0}}, {[]int64{other, id}, 8, false, [2]int64{7, 0}}, {[]int64{id}, 0, true, [2]int64{}},
		{[]int64{other, id}, 8, true, [2]int64{8, 8}}, {[]int64{other}, 9, false, [2]int64{8, 8}}} {
		if took, err := s.TakeBack(ctx, x.ids, x.by); err != nil || took != x.took {
			t.Errorf("take back %v by %d: %v, %v", x.ids, x.by, took, err)
		}
		all, _ := s.Actions(ctx, ActionFilter{Run: 2, Limit: 5})
		if len(all) != 2 || all[1].ID != id || [2]int64{all[1].UndoneBy, all[0].UndoneBy} != x.now || len(all[1].Parts) != 2 || string(all[1].Parts[0].Back) != string(parts[0].Back) ||
			all[1].Parts[1].Back != nil || !slices.Equal(all[1].Parts[1].Targets, []string{"user/bob"}) {
			t.Errorf("after take back %v by %d: %+v", x.ids, x.by, all)
		}
	}
	if err := s.KeepParts(ctx, 1<<40, 0, parts); !errors.Is(err, ErrNoAction) {
		t.Errorf("parts of no action: %v", err)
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

	// A run that lasts takes what changed until it ends, and nothing after (E-1038).
	outage := Action{Key: "incident/app/wiki@1", ActorKind: ByOperator, Actor: "cell-operator", Action: "noticeProblem", Targets: []string{"app/wiki"}, StartedAt: at.Add(-2 * time.Hour)}
	worse, late := outage, outage
	worse.Action, worse.Task = "noticeOutage", "t-2"
	over := worse
	over.EndedAt, over.Outcome = new(at.Add(-time.Hour)), Succeeded
	late.Detail = "too late"
	for i, x := range []struct {
		write  Action
		took   bool
		lasts  int
		action string
	}{{outage, true, 1, "noticeProblem"}, {worse, true, 1, "noticeOutage"}, {over, true, 0, "noticeOutage"}, {late, false, 0, "noticeOutage"}} {
		if took, err := s.RecordAction(ctx, x.write); err != nil || took != x.took {
			t.Errorf("write %d: %v, %v", i, took, err)
		}
		if lasts, _ := s.Actions(ctx, ActionFilter{Limit: 10, KeyPrefix: "incident/", EndedAfter: at.Add(-time.Hour)}); len(lasts) != x.lasts {
			t.Errorf("lasting after write %d: %+v", i, lasts)
		}
		all, _ := s.Actions(ctx, ActionFilter{Limit: 10, KeyPrefix: "incident/", EndedAfter: at.Add(-time.Hour - time.Second)})
		if len(all) != 1 || all[0].Action != x.action || all[0].Detail != "" || !all[0].StartedAt.Equal(outage.StartedAt) {
			t.Errorf("after write %d: %+v", i, all)
		}
	}
}
