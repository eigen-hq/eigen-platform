package store

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

type made interface {
	StartMade(ctx context.Context, m Made, may func(others []Made) error) error
	NoteMade(ctx context.Context, id, model, job string, micros int64) error
	EndMade(ctx context.Context, m Made, model string, data []byte) (bool, error)
	MadeOf(ctx context.Context, id string, whole bool) (Made, []byte, error)
	Making(ctx context.Context) ([]Made, error)
	Book(ctx context.Context, m Made, model string) error
	PruneMade(ctx context.Context, now time.Time) error
	GatewaySpent(ctx context.Context, since time.Time) ([]GatewayUsage, error)
}

func TestMemoryMade(t *testing.T) { testMade(t, &Memory{}) }

func TestDBMade(t *testing.T) { testMade(t, testDB(t)) }

// Each one is paid for once, however often its end is told, and nobody has
// more under way than they may.
func testMade(t *testing.T, db made) {
	ctx := t.Context()
	start := func(id, account string) bool {
		t.Helper()
		enough := errors.New("enough")
		err := db.StartMade(ctx, Made{ID: id, Account: account, Owner: "lea", Kind: "image", Model: "one/a", Micros: 5}, func(others []Made) error {
			n := 0
			for _, o := range others {
				if o.Account == account && o.Micros == 5 {
					n++
				}
			}
			if n >= 2 {
				return enough
			}
			return nil
		})
		if err != nil && !errors.Is(err, enough) {
			t.Fatal(err)
		}
		return err == nil
	}
	if !start("1", "app-a") || !start("2", "app-a") || start("3", "app-a") || !start("4", "app-b") {
		t.Fatal("two at once for each, and no third")
	}
	// The same one by another model stays one.
	if !start("2", "app-a") {
		t.Fatal("it counts beside itself")
	}
	if err := db.NoteMade(ctx, "2", "two/b", "job-9", 7); err != nil {
		t.Fatal(err)
	}
	under, err := db.Making(ctx)
	if err != nil || len(under) != 3 || under[1].Job != "job-9" || under[1].Model != "two/b" || under[1].Micros != 7 {
		t.Fatalf("under way: %+v %v", under, err)
	}
	end := Made{ID: "1", Account: "app-a", Model: "one/a", State: MadeDone, Micros: 40000, Type: "image/png"}
	for i, want := range []bool{true, false} {
		if ended, err := db.EndMade(ctx, end, "made/one/a", []byte("png")); err != nil || ended != want {
			t.Fatalf("end %d: %v %v", i, ended, err)
		}
	}
	if ended, err := db.EndMade(ctx, Made{ID: "2", Account: "app-a", State: MadeFailed, Why: "refused"}, "made/two/b", nil); err != nil || !ended {
		t.Fatalf("a failed one: %v %v", ended, err)
	}
	used, err := db.GatewaySpent(ctx, time.Now().Add(-time.Hour))
	if err != nil || len(used) != 1 || used[0].Account != "app-a" || used[0].Model != "made/one/a" || used[0].Output != 40000 {
		t.Fatalf("paid: %+v %v", used, err)
	}
	if m, data, err := db.MadeOf(ctx, "1", true); err != nil || m.State != MadeDone || m.Type != "image/png" || m.Owner != "lea" || !bytes.Equal(data, []byte("png")) {
		t.Fatalf("read: %+v %q %v", m, data, err)
	}
	// What nothing is kept of is booked all the same, each time.
	for range 2 {
		if err := db.Book(ctx, Made{Account: "person-lea", Micros: 90}, "made/one/whisper"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Book(ctx, Made{Account: "person-lea"}, "made/one/whisper"); err != nil {
		t.Fatal(err)
	}
	used, err = db.GatewaySpent(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var heard int64
	for _, u := range used {
		if u.Account == "person-lea" && u.Model == "made/one/whisper" {
			heard += u.Output
		}
	}
	if heard != 180 {
		t.Errorf("booked %d of 180: %+v", heard, used)
	}
	if err := db.PruneMade(ctx, time.Now().Add(MadeKept+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.MadeOf(ctx, "1", false); !errors.Is(err, ErrNoMade) {
		t.Errorf("a week later: %v", err)
	}
	if _, _, err := db.MadeOf(ctx, "4", false); err != nil {
		t.Errorf("one being made stays: %v", err)
	}
}
