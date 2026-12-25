package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

type breaches interface {
	OpenBreach(ctx context.Context, b Breach) (Breach, bool, error)
	Breaches(ctx context.Context) ([]Breach, error)
	ChangeBreach(ctx context.Context, id int64, change func(*Breach) error) (Breach, error)
}

func TestMemoryBreaches(t *testing.T) { testBreaches(t, &Memory{}) }

func TestDBBreaches(t *testing.T) {
	d := testDB(t)
	testBreaches(t, d)
	// A decided case goes with the record, an open one never.
	if err := d.Forget(t.Context(), time.Date(2031, 1, 2, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if all, err := d.Breaches(t.Context()); err != nil || len(all) != 1 || all[0].State != BreachOpen {
		t.Errorf("after years: %+v %v", all, err)
	}
}

// What the platform opens it opens once, what people open each time; a change
// that is refused changes nothing (E-1263).
func testBreaches(t *testing.T, s breaches) {
	ctx := t.Context()
	at := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	first, opened, err := s.OpenBreach(ctx, Breach{Key: "alert/a", Opened: at, Kind: "attack", State: BreachOpen})
	if err != nil || !opened {
		t.Fatalf("first: %v %v", opened, err)
	}
	if _, opened, err := s.OpenBreach(ctx, Breach{Key: "alert/a", Opened: at.Add(time.Hour), State: BreachOpen}); err != nil || opened {
		t.Fatalf("again: %v %v", opened, err)
	}
	for range 2 {
		if _, opened, err := s.OpenBreach(ctx, Breach{Opened: at.Add(-time.Hour), Kind: "told", What: "a mail", State: BreachOpen}); err != nil || !opened {
			t.Fatalf("told: %v %v", opened, err)
		}
	}
	all, err := s.Breaches(ctx)
	if err != nil || len(all) != 3 || all[0].ID != first.ID || all[0].Kind != "attack" || !all[0].Opened.Equal(at) || all[2].What != "a mail" {
		t.Fatalf("all: %+v %v", all, err)
	}
	no := errors.New("no")
	if _, err := s.ChangeBreach(ctx, first.ID, func(b *Breach) error { b.People = "Staff"; return no }); !errors.Is(err, no) {
		t.Fatal(err)
	}
	for _, b := range all[:2] {
		got, err := s.ChangeBreach(ctx, b.ID, func(b *Breach) error {
			if b.People != "" {
				t.Error("a refused change stayed")
			}
			b.State, b.Closed = BreachReported, &at
			return nil
		})
		if err != nil || got.State != BreachReported || got.Closed == nil {
			t.Fatalf("closed: %+v %v", got, err)
		}
	}
	if _, err := s.ChangeBreach(ctx, 999, func(*Breach) error { return nil }); !errors.Is(err, ErrNoBreach) {
		t.Errorf("one that is not there: %v", err)
	}
}
