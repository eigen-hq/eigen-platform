package store

import (
	"context"
	"testing"
)

type ratings interface {
	Rate(ctx context.Context, r Rating) error
	Unrate(ctx context.Context, task string, seq int, personID string) error
	Ratings(ctx context.Context, tasks ...string) ([]Rating, error)
}

func TestMemoryRatings(t *testing.T) { testRatings(t, &Memory{}) }

func TestDBRatings(t *testing.T) { testRatings(t, testDB(t)) }

// A person has one rating per answer: the last they gave.
func testRatings(t *testing.T, db ratings) {
	ctx := context.Background()
	for _, r := range []Rating{
		{Task: "a", Seq: 3, PersonID: "1", Person: "sarah", Up: true},
		{Task: "a", Seq: 3, PersonID: "2", Person: "jonas", Up: true},
		{Task: "b", Seq: 1, PersonID: "1", Person: "sarah", Up: true},
		{Task: "a", Seq: 3, PersonID: "1", Person: "sarah", Comment: "wrong app"},
	} {
		if err := db.Rate(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Unrate(ctx, "a", 3, "2"); err != nil {
		t.Fatal(err)
	}
	if err := db.Unrate(ctx, "none", 0, "2"); err != nil {
		t.Fatal(err)
	}
	got, err := db.Ratings(ctx, "a")
	if err != nil || len(got) != 1 || got[0].Up || got[0].Comment != "wrong app" || got[0].Person != "sarah" || got[0].At.IsZero() {
		t.Errorf("ratings of a: %+v %v", got, err)
	}
	if got, err := db.Ratings(ctx); err != nil || len(got) != 2 {
		t.Errorf("every rating: %+v %v", got, err)
	}
}
