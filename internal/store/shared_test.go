package store

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"
)

type sharedStore interface {
	Tell(ctx context.Context, msg string) error
	Listen(ctx context.Context, heard func(string), lost func(error))
	Say(ctx context.Context, task, message, text, reasoning string, max int) error
	EndTurn(ctx context.Context, task string) error
	Step(ctx context.Context, task string, n int, call string) error
	StepDone(ctx context.Context, task string, n int) error
	Turn(ctx context.Context, task string) (Turn, error)
	Spend(ctx context.Context, key string, every time.Duration, burst int) (time.Duration, error)
	Saw(ctx context.Context, task string, urls []string) error
	Seen(ctx context.Context, task string, urls []string) (bool, error)
	PutState(ctx context.Context, name string, value []byte) error
	State(ctx context.Context, name string) ([]byte, error)
	TakeState(ctx context.Context, name string) ([]byte, error)
	ChangeState(ctx context.Context, name string, change func([]byte) ([]byte, error)) error
	States(ctx context.Context, prefix string) (map[string][]byte, error)
	PruneShared(ctx context.Context, prefix string, age time.Duration) error
}

func TestMemoryShared(t *testing.T) { testShared(t, &Memory{}) }

func TestDBShared(t *testing.T) { testShared(t, testDB(t)) }

// What every API pod reads alike (E-620).
func testShared(t *testing.T, s sharedStore) {
	ctx := context.Background()
	heard := make(chan string, 10)
	lctx, stop := context.WithCancel(ctx)
	lost := make(chan error, 1)
	go s.Listen(lctx, func(m string) { heard <- m }, func(err error) {
		if lctx.Err() != nil {
			lost <- err
		}
	})
	// A listener that connects later hears only what comes after: tell
	// until it hears.
	for got := ""; got != "hello"; {
		if err := s.Tell(ctx, "hello"); err != nil {
			t.Fatal(err)
		}
		select {
		case got = <-heard:
		case <-time.After(100 * time.Millisecond):
		}
	}
	stop()
	if err := <-lost; err == nil {
		t.Error("the listener ended without a cause")
	}

	// A turn: its text grows, a new message starts it again, past max it
	// grows no more, steps come and go, and it ends.
	for _, say := range [][3]string{{"m1", "Hel", "hm"}, {"m1", "lo", ""}} {
		if err := s.Say(ctx, "u1", say[0], say[1], say[2], 8); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Step(ctx, "u1", 3, "GET /v0/apps"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Turn(ctx, "u1"); err != nil || got.Message != "m1" || got.Text != "Hello" || got.Reasoning != "hm" || got.Steps[3] != "GET /v0/apps" {
		t.Fatalf("turn %+v %v", got, err)
	}
	if err := s.Say(ctx, "u1", "m1", "-too-long", "", 8); err != nil {
		t.Fatal(err)
	}
	if err := s.Say(ctx, "u1", "m2", "Hi", "", 8); err != nil {
		t.Fatal(err)
	}
	if err := s.StepDone(ctx, "u1", 3); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Turn(ctx, "u1"); err != nil || got.Message != "m2" || got.Text != "Hi" || got.Reasoning != "" || len(got.Steps) != 0 {
		t.Fatalf("turn again %+v %v", got, err)
	}
	if err := s.EndTurn(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Turn(ctx, "u1"); err != nil || got.Message != "" || got.Text != "" || got.Steps == nil {
		t.Fatalf("ended %+v %v", got, err)
	}
	if got, err := s.Turn(ctx, "none"); err != nil || got.Message != "" || got.Steps == nil {
		t.Fatalf("no turn %+v %v", got, err)
	}

	// A bucket of three, one a minute: three at once, then a wait of about
	// a minute; another key is full.
	for i := range 3 {
		if wait, err := s.Spend(ctx, "calls | a", time.Minute, 3); wait != 0 || err != nil {
			t.Fatalf("call %d: %s %v", i+1, wait, err)
		}
	}
	if wait, err := s.Spend(ctx, "calls | a", time.Minute, 3); err != nil || wait < 59*time.Second || wait > time.Minute {
		t.Fatalf("fourth call waits %s %v", wait, err)
	}
	if wait, err := s.Spend(ctx, "calls | b", time.Minute, 3); wait != 0 || err != nil {
		t.Fatalf("another key: %s %v", wait, err)
	}

	if err := s.Saw(ctx, "u1", []string{"https://a.example/", "https://b.example/x"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Saw(ctx, "u1", []string{"https://a.example/"}); err != nil {
		t.Fatal(err)
	}
	for urls, want := range map[[2]string]bool{{"https://b.example/x", "x"}: true, {"https://c.example/", "y"}: false} {
		if ok, err := s.Seen(ctx, "u1", urls[:]); ok != want || err != nil {
			t.Errorf("seen %v: %v %v", urls, ok, err)
		}
	}
	if ok, err := s.Seen(ctx, "u2", []string{"https://a.example/"}); ok || err != nil {
		t.Errorf("another task's: %v %v", ok, err)
	}

	// Everyone who adds at the same time is counted, from the first on.
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if err := s.ChangeState(ctx, "count/x", func(v []byte) ([]byte, error) {
				n, _ := strconv.Atoi(string(v))
				return []byte(strconv.Itoa(n + 1)), nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if got, err := s.States(ctx, "count/"); err != nil || len(got) != 1 || string(got["count/x"]) != "8" {
		t.Fatalf("counted %s %v", got, err)
	}
	if err := s.PutState(ctx, "signin/x", []byte(`{"user":"a"}`)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.State(ctx, "signin/x"); err != nil || string(got) != `{"user": "a"}` && string(got) != `{"user":"a"}` {
		t.Fatalf("state %s %v", got, err)
	}
	if got, err := s.TakeState(ctx, "signin/x"); err != nil || got == nil {
		t.Fatalf("take %s %v", got, err)
	}
	if got, err := s.TakeState(ctx, "signin/x"); err != nil || got != nil {
		t.Fatalf("taken twice %s %v", got, err)
	}
	if err := s.PutState(ctx, "signin/y", []byte(`1`)); err != nil {
		t.Fatal(err)
	}
	if err := s.PutState(ctx, "keep", []byte(`2`)); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneShared(ctx, "signin/", -time.Second); err != nil {
		t.Fatal(err)
	}
	if got, err := s.State(ctx, "signin/y"); err != nil || got != nil {
		t.Errorf("pruned: %s %v", got, err)
	}
	if got, err := s.State(ctx, "keep"); err != nil || string(got) != "2" {
		t.Errorf("kept: %s %v", got, err)
	}
	if err := s.PutState(ctx, "keep", nil); err != nil {
		t.Fatal(err)
	}
	if got, err := s.State(ctx, "keep"); err != nil || got != nil {
		t.Errorf("removed: %s %v", got, err)
	}
}

// A task's pages go with its header alone, never those of a task newer
// than the list; a restored database forgets what the lost cell's pods
// shared.
func TestDBSharedKept(t *testing.T) {
	ctx := context.Background()
	d := testDB(t)
	if _, err := d.AdoptCell(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	for _, task := range []string{"u1", "u2"} {
		if err := d.Saw(ctx, task, []string{"https://a.example/"}); err != nil {
			t.Fatal(err)
		}
	}
	h := Header{UID: "u1", Name: "a", Task: []byte(`{}`)}
	if err := d.KeepTasks(ctx, "old", []Header{h}, []string{"u1"}); err != nil {
		t.Fatal(err)
	}
	if err := d.KeepTasks(ctx, "old", nil, []string{}); err != nil {
		t.Fatal(err)
	}
	if hit, err := d.Seen(ctx, "u1", []string{"https://a.example/"}); err != nil || hit {
		t.Errorf("deleted task's page: %v %v", hit, err)
	}
	if hit, err := d.Seen(ctx, "u2", []string{"https://a.example/"}); err != nil || !hit {
		t.Errorf("newer task's page: %v %v", hit, err)
	}
	if err := d.PutState(ctx, "models-saved", []byte(`1`)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AdoptCell(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	if got, err := d.State(ctx, "models-saved"); err != nil || got != nil {
		t.Errorf("after a restore: %s %v", got, err)
	}
}
