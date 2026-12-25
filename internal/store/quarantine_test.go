package store

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

type quarantine interface {
	Hold(ctx context.Context, q Quarantined, content io.Reader, room int64) (Quarantined, error)
	Quarantine(ctx context.Context) ([]Quarantined, error)
	Quarantined(ctx context.Context, id string) (Quarantined, error)
	FindCopy(ctx context.Context, id string, w io.Writer) error
	Decide(ctx context.Context, id, state, by string, drop bool) (Quarantined, error)
}

func TestMemoryQuarantine(t *testing.T) { testQuarantine(t, &Memory{}) }

func TestDBQuarantine(t *testing.T) {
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
	testQuarantine(t, db)
	// A release outlives its copy and the time of the others.
	if _, err := db.pool.Exec(ctx, "update quarantine set at = at - interval '91 days', last = last - interval '91 days'"); err != nil {
		t.Fatal(err)
	}
	if err := db.PruneQuarantine(ctx); err != nil {
		t.Fatal(err)
	}
	var pieces int
	if err := db.pool.QueryRow(ctx, "select count(*) from quarantine_pieces").Scan(&pieces); err != nil || pieces != 0 {
		t.Errorf("copies after their time: %d %v", pieces, err)
	}
	if l, err := db.Quarantine(ctx); err != nil || len(l) != 1 || l[0].State != FindReleased {
		t.Errorf("finds after their time: %+v %v", l, err)
	}
}

func testQuarantine(t *testing.T, q quarantine) {
	ctx := context.Background()
	const room = 5 << 20
	hold := func(id, path, hash, content string) Quarantined {
		t.Helper()
		var r io.Reader
		if content != "" {
			r = strings.NewReader(content)
		}
		got, err := q.Hold(ctx, Quarantined{ID: id, App: "cloud", ScanFind: cell.ScanFind{Kind: cell.ScanFile, Path: path, Size: int64(len(content)),
			Files: []cell.ScannedFile{{SHA256: hash, Threat: "Test.Bad"}}}}, r, room)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	content := func(id string) string {
		var b bytes.Buffer
		if err := q.FindCopy(ctx, id, &b); err != nil && !errors.Is(err, ErrNoFind) {
			t.Fatal(err)
		}
		return b.String()
	}
	big := strings.Repeat("0123456789abcdef", 160<<10) // 2.5 MiB: three pieces
	if got := hold("a", "x/offer.pdf", "h1", big); got.State != FindHeld || !got.Kept || got.Times != 1 || content("a") != big {
		t.Fatalf("first: %+v", got)
	}
	// The same file tried again is the same find.
	if got := hold("b", "x/offer.pdf", "h1", big); got.ID != "a" || got.Times != 2 || !got.Kept {
		t.Errorf("again: %+v", got)
	}
	if got := hold("c", "y/copy.pdf", "h1", "small"); got.ID != "c" {
		t.Errorf("elsewhere: %+v", got)
	}
	// Released content passes everywhere; the copy stays for a download.
	if got, err := q.Decide(ctx, "a", FindReleased, "ada", false); err != nil || got.State != FindReleased || got.By != "ada" || got.Decided == nil || !got.Kept {
		t.Errorf("release: %+v %v", got, err)
	}
	state := func(id string) string {
		f, err := q.Quarantined(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return f.State
	}
	if state("c") != FindReleased {
		t.Error("the same file elsewhere still waits for a decision")
	}
	if got := hold("d", "z/offer.pdf", "h1", big); got.State != FindReleased {
		t.Errorf("after the release: %+v", got)
	}
	// Two contents, one of them released: stopped.
	if got, err := q.Hold(ctx, Quarantined{ID: "m", ScanFind: cell.ScanFind{Kind: cell.ScanMail, Files: []cell.ScannedFile{{SHA256: "h1"}, {SHA256: "h2"}}}}, nil, room); err != nil || got.State != FindHeld || got.Kept {
		t.Errorf("half released: %+v %v", got, err)
	}
	// Deleted content stays stopped, and its find says it came again.
	if got, err := q.Decide(ctx, "c", FindDeleted, "ada", false); err != nil || got.Kept || content("c") != "" {
		t.Errorf("delete: %+v %v", got, err)
	}
	// Taking one release back takes back all that let the content through.
	if state("a") != FindDeleted || content("a") != "" {
		t.Error("the content still passes by its other release")
	}
	if got := hold("e", "y/copy.pdf", "h1", "small"); got.ID != "c" || got.State != FindDeleted || got.Times != 2 {
		t.Errorf("after the deletion: %+v", got)
	}
	// The oldest copies go when the room is full.
	hold("f", "1", "h3", big)
	hold("g", "2", "h4", big)
	if got := hold("h", "3", "h5", big); !got.Kept || content("f") != "" || content("g") == "" {
		t.Errorf("room: %+v, f %d bytes, g %d", got, len(content("f")), len(content("g")))
	}
	if f, err := q.Quarantined(ctx, "f"); err != nil || f.Kept || f.State != FindHeld {
		t.Errorf("without its copy: %+v %v", f, err)
	}
	if _, err := q.Quarantined(ctx, "nope"); !errors.Is(err, ErrNoFind) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := q.Decide(ctx, "nope", FindReleased, "ada", false); !errors.Is(err, ErrNoFind) {
		t.Errorf("unknown: %v", err)
	}
	if l, err := q.Quarantine(ctx); err != nil || len(l) != 6 || l[0].ID != "h" {
		t.Errorf("list: %d %v", len(l), err)
	}
	if _, err := q.Decide(ctx, "g", FindReleased, "ada", false); err != nil {
		t.Error(err)
	}
}
