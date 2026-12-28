package api

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/eigen-hq/eigen-platform/docs/guide"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Every page of the guide, in each language, fits the database a cell has,
// and a search finds it there (E-1620): they go in together, so one the
// table refuses would leave Knowledge without any (make db-test).
func TestDBGuide(t *testing.T) {
	uri := os.Getenv("CELL_TEST_DATABASE")
	if uri == "" {
		t.Skip("CELL_TEST_DATABASE is not set")
	}
	ctx := context.Background()
	// A database of its own: the store's tests empty theirs meanwhile.
	admin, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	for _, q := range []string{"drop database if exists guide", "create database guide"} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/guide"
	db, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	h := newHarness(t)
	h.server.ContextIndex = db
	if err := h.server.WriteGuide(ctx, "cell.example.com"); err != nil {
		t.Fatal(err)
	}
	for lang, word := range map[string]string{"en": "restore", "de": "wiederherstellen"} {
		sections, err := guide.In(lang, "cell.example.com")
		if err != nil {
			t.Fatal(err)
		}
		pages, err := db.ContextEntries(ctx, store.ContextQuery{User: guideOwner, Limit: 1000})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range pages {
			if e.Kind == guideKind && store.GuideLang(e) == lang {
				n++
			}
		}
		if n != len(sections) {
			t.Errorf("%s: %d of %d pages", lang, n, len(sections))
		}
		found, err := db.ContextEntries(ctx, store.ContextQuery{Principals: []string{store.ReadersAll}, Lang: lang, Text: word, Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		if len(found) == 0 || found[0].Kind != guideKind || store.GuideLang(found[0]) != lang {
			t.Errorf("%s: searching %q finds no page of the guide first: %d found", lang, word, len(found))
		}
	}
}
