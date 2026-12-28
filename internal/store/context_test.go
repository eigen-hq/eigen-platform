package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

type contextIndex interface {
	ContextEntries(ctx context.Context, q ContextQuery) ([]ContextEntry, error)
	AddContextEntry(ctx context.Context, e ContextEntry) (ContextEntry, error)
	UpdateContextEntry(ctx context.Context, e ContextEntry) (ContextEntry, error)
	DeleteContextEntry(ctx context.Context, id int64, owner string) error
}

type appIndex interface {
	contextIndex
	PutAppEntries(ctx context.Context, app string, es []ContextEntry, gone []string) (int64, error)
	DropAppEntries(ctx context.Context, keep []string) (int64, error)
	AppVersions(ctx context.Context, app string) (map[string]string, error)
	ReportApp(ctx context.Context, app string, w AppWriting) error
	AppWriting(ctx context.Context, app string) (*AppWriting, error)
}

func TestMemoryContext(t *testing.T) {
	m := &Memory{}
	testContext(t, m)
	testAppEntries(t, &Memory{})
	testClockBack(t, m, func(id int64) {
		m.entries[slices.IndexFunc(m.entries, func(e ContextEntry) bool { return e.ID == id })].UpdatedAt = time.Now().Add(time.Hour)
	})
}

func TestDBContext(t *testing.T) {
	db, ctx := testDB(t), t.Context()
	if _, err := db.AddContextEntry(ctx, ContextEntry{Title: "No id", Body: "x", Owner: "alice", Readers: []string{}}); err == nil {
		t.Error("an entry without an owner id was added")
	}
	testContext(t, db)
	// The database ranks a title match first and cuts a snippet without markup.
	got, err := db.ContextEntries(ctx, ContextQuery{Text: "vpn", User: "a1", Limit: 10})
	if err != nil || len(got) != 2 || got[0].Title != "VPN setup" || !strings.HasPrefix(got[1].Snippet, "Backups run nightly; the VPN") {
		t.Fatalf("ranked: %+v, %v", got, err)
	}
	// A query of only punctuation finds nothing and fails nothing.
	// The page whose title was asked for comes before a long one that holds the
	// words more often (E-1286); what is written exactly stays first.
	long := strings.Repeat("How do I connect my own assistant, remove a machine, add one, or read INV-2041? ", 60)
	for title, body := range map[string]string{
		"Guide: Connect your own assistant": "In the settings.", "Guide: Remove a machine": long + "add", "Guide: Add a machine": "One command.",
		"Guide: Everything": long, "INV-2041": "Paid.", "Invoices like INV 2040": long,
	} {
		if _, err := db.AddContextEntry(ctx, ContextEntry{Title: title, Body: body, Owner: "tina", OwnerID: "t1", Readers: []string{}}); err != nil {
			t.Fatal(err)
		}
	}
	for text, want := range map[string]string{
		"connect your own assistant": "Guide: Connect your own assistant", "how do I connect my own assistant": "Guide: Connect your own assistant",
		"add a machine": "Guide: Add a machine", "remove machine": "Guide: Remove a machine", "INV-2041": "INV-2041",
	} {
		if got, err := db.ContextEntries(ctx, ContextQuery{Text: text, User: "t1", Limit: 1}); err != nil || len(got) != 1 || got[0].Title != want {
			t.Errorf("%q finds first %+v, %v, want %s", text, got, err, want)
		}
	}
	if got, err := db.ContextEntries(ctx, ContextQuery{Text: "!!", User: "a1", Limit: 10}); err != nil || len(got) != 0 {
		t.Fatalf("punctuation: %+v, %v", got, err)
	}
	if _, err := db.pool.Exec(ctx, "delete from context_entries"); err != nil {
		t.Fatal(err)
	}
	testAppEntries(t, db)
	testClockBack(t, db, func(id int64) {
		if _, err := db.pool.Exec(ctx, "update context_entries set updated_at = now() + interval '1 hour' where id = $1", id); err != nil {
			t.Fatal(err)
		}
	})
}

// A change moves the version on even when the clock repeats or went back
// (ahead puts an entry's last change in the future), so a stale change
// made on the same version is refused.
func testClockBack(t *testing.T, s contextIndex, ahead func(id int64)) {
	ctx := context.Background()
	e, err := s.AddContextEntry(ctx, ContextEntry{Title: "Clock", Body: "x", Owner: "alice", OwnerID: "a1", Readers: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	ahead(e.ID)
	read, err := s.ContextEntries(ctx, ContextQuery{User: "a1", ID: e.ID, Limit: 1})
	if err != nil || len(read) != 1 {
		t.Fatalf("read: %+v, %v", read, err)
	}
	finer := read[0]
	finer.UpdatedAt = finer.UpdatedAt.Add(time.Nanosecond)
	if _, err := s.UpdateContextEntry(ctx, finer); !errors.Is(err, ErrStaleEntry) {
		t.Errorf("a change on the version read plus a nanosecond: %v", err)
	}
	if got, err := s.UpdateContextEntry(ctx, read[0]); err != nil || !got.UpdatedAt.After(read[0].UpdatedAt) {
		t.Fatalf("a change after the clock went back: %+v, %v", got, err)
	}
	if _, err := s.UpdateContextEntry(ctx, read[0]); !errors.Is(err, ErrStaleEntry) {
		t.Errorf("a stale change after the clock went back: %v", err)
	}
	if err := s.DeleteContextEntry(ctx, e.ID, "a1"); err != nil {
		t.Fatal(err)
	}
}

func testContext(t *testing.T, s contextIndex) {
	ctx := context.Background()
	add := func(e ContextEntry) ContextEntry {
		t.Helper()
		out, err := s.AddContextEntry(ctx, e)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	titles := func(q ContextQuery) string {
		t.Helper()
		q.Limit = 10
		es, err := s.ContextEntries(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, e := range es {
			if !e.Similar { // it holds only some of the words
				out = append(out, e.Title)
			}
		}
		return strings.Join(out, ",")
	}
	// Accounts are keyed by id: a1 is alice, b1 bob, b2 a later bob.
	vpn := add(ContextEntry{Title: "VPN setup", Body: "Install the client, then sign in.", Owner: "alice", OwnerID: "a1", Readers: []string{Group("sales")}, ReviewBy: "2026-01-31"})
	if got, err := s.ContextEntries(ctx, ContextQuery{User: "a1", ID: vpn.ID, Limit: 1}); err != nil || len(got) != 1 || got[0].ReviewBy != "2026-01-31" {
		t.Errorf("review-by read back: %+v, %v", got, err)
	}
	add(ContextEntry{Title: "Backups", Body: "Backups run nightly; the VPN stays up.", Owner: "alice", OwnerID: "a1", Readers: []string{ReadersAll}})
	add(ContextEntry{Title: "Wiki theme", Body: "Blue.", App: "wiki", Owner: "bob", OwnerID: "b1", Readers: []string{Group("design")}})
	private := add(ContextEntry{Title: "Private", Body: "Mine.", Owner: "bob", OwnerID: "b1", Readers: []string{}})

	everyone := []string{ReadersAll}
	for _, c := range []struct {
		q    ContextQuery
		want string
	}{
		{ContextQuery{Principals: everyone, User: "d1"}, "Backups"},
		{ContextQuery{Principals: append(everyone, Group("sales")), User: "d1"}, "Backups,VPN setup"},
		{ContextQuery{Principals: append(everyone, Group("design")), User: "c1"}, "Wiki theme,Backups"},
		{ContextQuery{Principals: everyone, User: "b1"}, "Private,Wiki theme,Backups"},
		// A later account of a name owns nothing of the earlier one.
		{ContextQuery{Principals: everyone, User: "b2"}, "Backups"},
		// Words match as prefixes, every word must.
		{ContextQuery{Text: "backup", Principals: everyone, User: "d1"}, "Backups"},
		{ContextQuery{Text: "backup install", User: "a1"}, ""},
		{ContextQuery{Text: "install sign", User: "a1"}, "VPN setup"},
		// Scope by app.
		{ContextQuery{User: "b1", Apps: []string{""}}, "Private"},
		{ContextQuery{User: "b1", Apps: []string{"", "wiki"}}, "Private,Wiki theme"},
		{ContextQuery{User: "b1", App: "wiki"}, "Wiki theme"},
		{ContextQuery{User: "a1", ID: vpn.ID}, "VPN setup"},
		// Only what some accounts own.
		{ContextQuery{Principals: everyone, Owners: []string{}}, ""},
		{ContextQuery{Principals: everyone, Owners: []string{"b1"}}, ""},
		{ContextQuery{Principals: everyone, Owners: []string{"a1", "b1"}}, "Backups"},
		{ContextQuery{User: "d1", Principals: everyone, ID: vpn.ID}, ""},
	} {
		if got := titles(c.q); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.q, got, c.want)
		}
	}

	// Only the owner's account changes or deletes an entry, not a later
	// account of the same name.
	private.OwnerID, private.Body = "b2", "Taken."
	if _, err := s.UpdateContextEntry(ctx, private); !errors.Is(err, ErrNoEntry) {
		t.Errorf("update by a later bob: %v", err)
	}
	if err := s.DeleteContextEntry(ctx, private.ID, "b2"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("delete by a later bob: %v", err)
	}
	vpn.OwnerID, vpn.Readers, vpn.Body = "b1", []string{ReadersAll}, "Hijacked."
	if _, err := s.UpdateContextEntry(ctx, vpn); !errors.Is(err, ErrNoEntry) {
		t.Errorf("update by another: %v", err)
	}
	if err := s.DeleteContextEntry(ctx, vpn.ID, "b1"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("delete by another: %v", err)
	}
	vpn.OwnerID = "a1"
	got, err := s.UpdateContextEntry(ctx, vpn)
	if err != nil || got.Body != "Hijacked." || got.UpdatedAt.Before(got.CreatedAt) {
		t.Fatalf("update: %+v, %v", got, err)
	}
	// A change made on what the entry said before the last one is refused.
	if _, err := s.UpdateContextEntry(ctx, vpn); !errors.Is(err, ErrStaleEntry) {
		t.Errorf("a stale update: %v", err)
	}
	if got := titles(ContextQuery{Principals: everyone, User: "d1"}); got != "Backups,VPN setup" {
		t.Errorf("after sharing with everyone: %q", got)
	}
	if got := titles(ContextQuery{Text: "hijack", User: "a1"}); got != "VPN setup" {
		t.Errorf("the search reads the new body: %q", got)
	}
	if err := s.DeleteContextEntry(ctx, vpn.ID, "a1"); err != nil {
		t.Fatal(err)
	}
	if got := titles(ContextQuery{User: "a1"}); got != "Backups" {
		t.Errorf("after the deletion: %q", got)
	}
	// Put back for the ranking check of the database.
	add(ContextEntry{Title: "VPN setup", Body: "Install the client.", Owner: "alice", OwnerID: "a1", Readers: []string{}})
}

// An app writes its entries by its own ids, replaces and deletes them;
// no person changes them, and they go with the app (E-239).
func testAppEntries(t *testing.T, s appIndex) {
	ctx := context.Background()
	doc := func(id, title string) ContextEntry {
		return ContextEntry{ExternalID: id, Kind: "document", Title: title, Body: "text of " + title, Owner: "alice", OwnerID: "a1", Readers: []string{ReadersAll}}
	}
	all := ContextQuery{Principals: []string{ReadersAll}, Limit: 10}
	if _, err := s.PutAppEntries(ctx, "wiki", []ContextEntry{doc("1", "Onboarding"), doc("2", "Payroll")}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutAppEntries(ctx, "tickets", []ContextEntry{{ExternalID: "1", Kind: "ticket", Title: "VPN down", Body: "x", Owner: "app:tickets", OwnerID: "app:tickets", Readers: []string{}, Refs: []string{"7"}}}, nil); err != nil {
		t.Fatal(err)
	}
	was, err := s.ContextEntries(ctx, ContextQuery{Text: "onboarding", Principals: []string{ReadersAll}, Limit: 10})
	if err != nil || len(was) != 1 || was[0].App != "wiki" || was[0].ExternalID != "1" || was[0].Kind != "document" {
		t.Fatalf("written: %+v %v", was, err)
	}
	// The same id again replaces the entry; ids are per app.
	n, err := s.PutAppEntries(ctx, "wiki", []ContextEntry{doc("1", "Onboarding guide")}, []string{"2", "9"})
	if err != nil || n != 1 {
		t.Fatalf("replace and delete: %d %v", n, err)
	}
	if vs, err := s.AppVersions(ctx, "wiki"); err != nil || !maps.Equal(vs, map[string]string{"1": ""}) {
		t.Fatalf("ids: %v %v", vs, err)
	}
	next := doc("1", "Onboarding guide")
	next.Version = "v2"
	if _, err := s.PutAppEntries(ctx, "wiki", []ContextEntry{next}, nil); err != nil {
		t.Fatal(err)
	}
	if vs, err := s.AppVersions(ctx, "wiki"); err != nil || !maps.Equal(vs, map[string]string{"1": "v2"}) {
		t.Fatalf("versions: %v %v", vs, err)
	}
	got, err := s.ContextEntries(ctx, all)
	if err != nil || len(got) != 1 || got[0].ID != was[0].ID || got[0].Title != "Onboarding guide" || !got[0].UpdatedAt.After(was[0].UpdatedAt) {
		t.Fatalf("after: %+v %v", got, err)
	}
	if got, err := s.ContextEntries(ctx, ContextQuery{User: "app:tickets", Limit: 10}); err != nil || len(got) != 1 || !slices.Equal(got[0].Refs, []string{"7"}) {
		t.Fatalf("ticket: %+v %v", got, err)
	}
	// Its author changes nothing of it.
	e := got[0]
	if _, err := s.UpdateContextEntry(ctx, ContextEntry{ID: was[0].ID, OwnerID: "a1", Title: "Mine now", Body: "x", Readers: []string{}, UpdatedAt: e.UpdatedAt}); !errors.Is(err, ErrNoEntry) {
		t.Errorf("a person changed an app's entry: %v", err)
	}
	if err := s.DeleteContextEntry(ctx, was[0].ID, "a1"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("a person deleted an app's entry: %v", err)
	}
	// How its writing goes: a problem keeps its start while it lasts.
	report := func(w AppWriting) AppWriting {
		t.Helper()
		if err := s.ReportApp(ctx, "tickets", w); err != nil {
			t.Fatal(err)
		}
		got, err := s.AppWriting(ctx, "tickets")
		if err != nil || got == nil || got.Entries != 1 || got.Total != w.Total || got.Problem != w.Problem || got.Detail != w.Detail || (got.ProblemSince != nil) != (w.Problem != "") {
			t.Fatalf("report %+v: %+v %v", w, got, err)
		}
		return *got
	}
	if w, err := s.AppWriting(ctx, "tickets"); err != nil || w != nil {
		t.Fatalf("before the first report: %+v %v", w, err)
	}
	first := report(AppWriting{Total: 1})
	away := report(AppWriting{Problem: "away", Detail: "no route"})
	still := report(AppWriting{Problem: "away", Detail: "timeout"})
	if !still.ProblemSince.Equal(*away.ProblemSince) || !still.Since.Equal(first.Since) || !still.At.After(first.At) {
		t.Errorf("first %+v, away %+v, still %+v", first, away, still)
	}
	report(AppWriting{Total: 2, Places: []byte(`[{"name":"tasks"}]`)})
	// What the app is made of stays until it is said anew (E-920).
	if got := report(AppWriting{Total: 2}); !strings.Contains(string(got.Places), "tasks") {
		t.Errorf("places %s", got.Places)
	}
	person, err := s.AddContextEntry(ctx, ContextEntry{Title: "Mine", Body: "x", Owner: "alice", OwnerID: "a1", Readers: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.DropAppEntries(ctx, []string{"tickets"}); err != nil || n != 1 {
		t.Fatalf("drop: %d %v", n, err)
	}
	if n, err := s.DropAppEntries(ctx, nil); err != nil || n != 1 {
		t.Fatalf("drop all: %d %v", n, err)
	}
	if w, err := s.AppWriting(ctx, "tickets"); err != nil || w != nil {
		t.Fatalf("after the drop: %+v %v", w, err)
	}
	if got, err := s.ContextEntries(ctx, ContextQuery{User: "a1", Principals: []string{ReadersAll}, Limit: 10}); err != nil || len(got) != 1 || got[0].ID != person.ID {
		t.Fatalf("left: %+v %v", got, err)
	}
	// The platform's guide is there once a language: a search and a list hold
	// the reader's, one page by its ID is there in any (E-1620).
	guide := func(id, title string) ContextEntry {
		return ContextEntry{ExternalID: id, Kind: "guide", Title: title, Body: "Start.", Owner: "platform", OwnerID: "platform", Readers: []string{ReadersAll}}
	}
	if _, err := s.PutAppEntries(ctx, "", []ContextEntry{guide("restore", "Guide: Start again"), guide("de/restore", "Anleitung: Start von vorn")}, nil); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for lang, want := range map[string]int{"": 2, "en": 1, "de": 1} {
		for _, text := range []string{"", "start"} {
			got, err := s.ContextEntries(ctx, ContextQuery{Text: text, Lang: lang, Principals: []string{ReadersAll}, Owners: []string{"platform"}, Limit: 10})
			if err != nil || len(got) != want || want == 1 && GuideLang(got[0]) != lang {
				t.Fatalf("%q in %q: %+v %v", text, lang, got, err)
			}
			ids[lang] = got[0].ID
		}
	}
	if got, err := s.ContextEntries(ctx, ContextQuery{ID: ids["en"], Lang: "de", Principals: []string{ReadersAll}, Limit: 1}); err != nil || len(got) != 1 {
		t.Fatalf("a page by its ID: %+v %v", got, err)
	}
}
