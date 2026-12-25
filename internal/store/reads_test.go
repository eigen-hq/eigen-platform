package store

import (
	"context"
	"testing"
	"time"
)

type talkReads interface {
	NoteRead(ctx context.Context, task, reader, name string, at time.Time) error
	ReadsOf(ctx context.Context, tasks []string) ([]TalkRead, error)
	DropTalks(ctx context.Context, uids, names []string) error
}

func TestMemoryReads(t *testing.T) { testReads(t, &Memory{}) }

func TestDBReads(t *testing.T) { testReads(t, testDB(t)) }

// Who looked is kept once per reader and day, with the latest moment, newest
// first, and goes with the conversation.
func testReads(t *testing.T, db talkReads) {
	ctx := context.Background()
	day := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	for _, r := range []struct {
		task, reader, name string
		at                 time.Time
	}{
		{"a", "anna", "anna", day},
		{"a", "anna", "anna", day.Add(3 * time.Hour)}, // same reader, same day, later
		{"a", "support", "support", day.Add(time.Hour)},
		{"a", "anna", "anna", day.Add(26 * time.Hour)}, // next day: a second row
		{"b", "anna", "anna", day},
	} {
		if err := db.NoteRead(ctx, r.task, r.reader, r.name, r.at); err != nil {
			t.Fatal(err)
		}
	}
	// A conversation's own UID, an empty reader: nobody looking.
	if err := db.NoteRead(ctx, "a", "", "", day); err != nil {
		t.Fatal(err)
	}
	got, err := db.ReadsOf(ctx, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	// Anna twice (two days) and support once: three rows, newest first.
	if len(got) != 3 {
		t.Fatalf("reads of a: %+v", got)
	}
	if !got[0].At.After(got[1].At) || !got[1].At.After(got[2].At) {
		t.Errorf("not newest first: %+v", got)
	}
	if got[0].Reader != "anna" || !got[0].At.Equal(day.Add(26*time.Hour)) {
		t.Errorf("newest read wrong: %+v", got[0])
	}
	// Same reader and day stays one row with the later moment.
	for _, r := range got {
		if r.Reader == "anna" && r.At.Equal(day) {
			t.Errorf("earlier same-day moment kept: %+v", r)
		}
	}
	if got, err := db.ReadsOf(ctx, nil); err != nil || len(got) != 0 {
		t.Errorf("reads of none: %+v %v", got, err)
	}
	// Reads go with the conversation.
	if err := db.DropTalks(ctx, []string{"a"}, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if got, err := db.ReadsOf(ctx, []string{"a", "b"}); err != nil || len(got) != 1 || got[0].Task != "b" {
		t.Errorf("after drop: %+v %v", got, err)
	}
}
