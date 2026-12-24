package appdata

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/connector"
)

// anApp lays out an app's volume: an SQLite file and documents beside the
// program's own.
func anApp(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(name, text string) {
		at := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("data/files/Reisekosten.md", "# Reisekosten\n\nHotel bis 120 Euro pro Nacht.")
	write("data/files/cache/seen.md", "What the program keeps for itself.")
	write("data/app/index.php", "<?php")
	write("data/app/manual.html", "<p>The program's own words about itself.</p>")
	write("data/app/uploads/Vertrag.txt", "Vertrag mit der Müller GmbH\nLaufzeit zwei Jahre")
	db, err := sql.Open("sqlite", filepath.Join(root, "data/app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`
		create table project(id integer primary key, name text, description text);
		create table task(id integer primary key, project_id integer, title text, note text, api_token text, done boolean, due_at integer, priority integer, is_deleted boolean default 0, updated_at datetime);
		create table event(id integer primary key, card blob);
		create table user(id integer primary key, name text, password_hash text);
		create table session(id text primary key, data text);
		create table label(id integer primary key, name text);
		insert into project values(1, 'Umzug', 'Alles zum Umzug ins neue Büro. Übergabe im März'), (2, 'Inbox', '');
		insert into task values(1, 1, 'Umzugsfirma beauftragen', '<p>Drei Angebote <b>einholen</b> und vergleichen</p>', 'very-secret-1234', 0, 1800000000, 0, 0, '2026-12-01 10:00:00'),
			(2, 1, 'Alt', 'Das kann nun wirklich weg', '', 0, null, 0, 1, '2026-12-01 10:00:00');
		insert into event values(1, cast('BEGIN:VCALENDAR' || char(10) || 'BEGIN:VEVENT' || char(10) || 'SUMMARY:Baubesprechung Lager' || char(10) || 'DTSTART:20270112T090000Z' || char(10) || 'END:VEVENT' || char(10) || 'END:VCALENDAR' as blob));
		insert into user values(1, 'anna', 'x');
		insert into session values('a', 'some words of the program here');
		insert into label values(1, 'wichtig');`); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestReadsWhatPeopleWrote(t *testing.T) {
	ctx := context.Background()
	root := anApp(t)
	r := New(Config{URL: "https://app.example", Volumes: root, Tmp: t.TempDir()})
	t.Cleanup(r.Close)
	read := func() map[string]connector.Document {
		t.Helper()
		items, err := r.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]connector.Document{}
		for _, it := range items {
			d := it.Document
			if err := r.Read(ctx, &d); err != nil {
				t.Fatalf("%s: %v", d.ID, err)
			}
			out[d.ID] = d
		}
		return out
	}
	docs := read()
	want := []string{"data/app.db|event/1", "data/app.db|project/1", "data/app.db|task/1", "files:data/app/uploads/Vertrag.txt", "files:data/files/Reisekosten.md"}
	if got := slices.Sorted(maps.Keys(docs)); !slices.Equal(got, want) {
		t.Fatalf("read %q, want %q", got, want)
	}
	task := docs["data/app.db|task/1"]
	if task.Kind != "ticket" || task.Title != "Umzugsfirma beauftragen" || !slices.Equal(task.Refs, []string{"data/app.db|project/1"}) || task.URL != "https://app.example" {
		t.Errorf("the task reads %+v", task)
	}
	if want := "Drei Angebote **einholen** und vergleichen\n\nProject: Umzug\nDone: no\nDue: 2027-01-15 08:00 UTC"; task.Body != want {
		t.Errorf("the task says %q, want %q", task.Body, want)
	}
	if d := docs["data/app.db|event/1"]; d.Title != "Baubesprechung Lager" || !strings.Contains(d.Body, "Start: 2027-01-12 09:00 UTC") {
		t.Errorf("the appointment reads %+v", d)
	}

	// Only what changed gets another version, and what a person leaves out
	// goes.
	db, err := sql.Open("sqlite", filepath.Join(root, "data/app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`update task set note = 'Vier Angebote einholen' where id = 1`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	again := read()
	for id, d := range again {
		if changed := d.Version != docs[id].Version; changed != (id == "data/app.db|task/1") {
			t.Errorf("%s changed: %v", id, changed)
		}
	}
	r.cfg.LeaveOut = []string{"data/app.db|project", "files:data/app"}
	if got := read(); len(got) != 3 {
		t.Errorf("with two places left out it still reads %q", slices.Sorted(maps.Keys(got)))
	}
	i := slices.IndexFunc(r.Places(), func(p connector.Place) bool { return p.Name == "data/app.db|project" })
	if i < 0 || r.Places()[i].Skipped != skipLeft {
		t.Errorf("the places do not name what is left out: %+v", r.Places())
	}
}

func TestLook(t *testing.T) {
	ctx := context.Background()
	r := New(Config{Volumes: anApp(t), Tmp: t.TempDir()})
	t.Cleanup(r.Close)
	if _, err := r.List(ctx); err != nil {
		t.Fatal(err)
	}
	const task = "data/app.db|task"
	for name, c := range map[string]struct {
		look  connector.Look
		total int
		has   string
		bad   string
	}{
		"open tasks":        {look: connector.Look{Place: task, Where: []connector.Where{{Column: "done", Is: "is", Value: "no"}}}, total: 1, has: "1 (Umzug)"},
		"the bin too":       {look: connector.Look{Place: task, Where: []connector.Where{{Column: "is_deleted", Is: "is", Value: "yes"}}}, total: 1, has: "Alt"},
		"words":             {look: connector.Look{Place: task, Search: "angebote vergleichen"}, total: 1, has: "Drei Angebote"},
		"a capital umlaut":  {look: connector.Look{Place: "data/app.db|project", Search: "übergabe büro"}, total: 1, has: "Übergabe im März"},
		"files":             {look: connector.Look{Place: "files:data", Search: "vertrag"}, total: 1, has: "app/uploads/Vertrag.txt"},
		"a file":            {look: connector.Look{Place: "files:data", File: "files/Reisekosten.md"}, total: 1, has: "120 Euro"},
		"a secret":          {look: connector.Look{Place: task, Columns: []string{"api_token"}}, bad: "no column"},
		"a secret by where": {look: connector.Look{Place: task, Where: []connector.Where{{Column: "api_token", Is: "contains", Value: "v"}}}, bad: "no column"},
		"SQL as a column":   {look: connector.Look{Place: task, Sort: "id; drop table task"}, bad: "no column"},
		"SQL as a value":    {look: connector.Look{Place: task, Search: "' or 1=1 --"}},
		"the accounts":      {look: connector.Look{Place: "data/app.db|user"}, bad: "no place"},
		"out of the volume": {look: connector.Look{Place: "files:data", File: "../../etc/passwd"}, bad: "no file"},
	} {
		got, err := r.Look(ctx, c.look)
		if c.bad != "" {
			if _, ok := err.(connector.BadLook); !ok || !strings.Contains(err.Error(), c.bad) {
				t.Errorf("%s: got %v and %v, want refused with %q", name, got, err, c.bad)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		text := got.Text
		for _, row := range got.Rows {
			for _, v := range row {
				if s, ok := v.(string); ok {
					text += "\n" + s
				}
			}
		}
		if got.Total != c.total || !strings.Contains(text, c.has) || strings.Contains(text, "very-secret") {
			t.Errorf("%s: %d found, %q; want %d with %q", name, got.Total, text, c.total, c.has)
		}
	}
}

// A look between two rounds, or within one, hides nothing the app wrote since.
func TestLookBetweenRounds(t *testing.T) {
	ctx := context.Background()
	root := anApp(t)
	r := New(Config{Volumes: root, Tmp: t.TempDir()})
	t.Cleanup(r.Close)
	versions := func() map[string]string {
		t.Helper()
		items, err := r.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, it := range items {
			out[it.ID] = it.Version
		}
		return out
	}
	const task = "data/app.db|task/1"
	before := versions()
	db, err := sql.Open("sqlite", filepath.Join(root, "data/app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`update task set note = 'Vier Angebote einholen' where id = 1`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if _, err := r.Look(ctx, connector.Look{Place: "data/app.db|task"}); err != nil {
		t.Fatal(err)
	}
	d := connector.Document{ID: task}
	if err := r.Read(ctx, &d); err != nil {
		t.Errorf("a listed row after a look: %v", err)
	}
	if after := versions(); after[task] == before[task] {
		t.Error("the next round misses what the app wrote before the look")
	}
	d = connector.Document{ID: task}
	if err := r.Read(ctx, &d); err != nil || !strings.Contains(d.Body, "Vier Angebote") {
		t.Errorf("the row in the next round: %q %v", d.Body, err)
	}
}

func TestText(t *testing.T) {
	var docx bytes.Buffer
	z := zip.NewWriter(&docx)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>Hotel bis </w:t></w:r><w:r><w:t>120 Euro</w:t></w:r></w:p><w:p><w:r><w:t>Danke</w:t></w:r></w:p></w:body></w:document>`))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	// A font that names its letters only in /ToUnicode, as browsers write
	// it, and a Tj that moves by hand instead of a space.
	page := "BT /F1 10 Tf 1 0 0 1 40 700 Tm [<010203> -300 <0405>] TJ ET"
	cmap := "1 begincodespacerange <00> <FF> endcodespacerange 5 beginbfchar <01> <0048> <02> <0061> <03> <006C> <04> <006C> <05> <006F> endbfchar"
	var file bytes.Buffer
	var at []int
	file.WriteString("%PDF-1.4\n")
	for i, o := range []string{
		"<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Kids [3 0 R] /Count 1>>",
		"<</Type /Page /Parent 2 0 R /Contents 4 0 R /Resources <</Font <</F1 5 0 R>>>>>>",
		stream(page), "<</Type /Font /Subtype /Type3 /ToUnicode 6 0 R /Encoding <</Type /Encoding /Differences [0 /g0 /g1]>>>>", stream(cmap),
	} {
		at = append(at, file.Len())
		file.WriteString(itoa(i+1) + " 0 obj\n" + o + "\nendobj\n")
	}
	xref := file.Len()
	file.WriteString("xref\n0 7\n0000000000 65535 f \n")
	for _, a := range at {
		file.WriteString(strings.Repeat("0", 10-len(itoa(a))) + itoa(a) + " 00000 n \n")
	}
	file.WriteString("trailer\n<</Size 7 /Root 1 0 R>>\nstartxref\n" + itoa(xref) + "\n%%EOF")

	for name, c := range map[string]struct{ raw, want string }{
		"a.docx": {docx.String(), "Hotel bis 120 Euro\nDanke"},
		"a.pdf":  {file.String(), "Hal lo"},
		"a.html": {"<h1>Urlaub</h1><p>Leitung fragen</p>", "# Urlaub\n\nLeitung fragen"},
		"a.txt":  {"Gr\xfc\xdfe", "Grüße"},
	} {
		if got, err := Text(name, strings.NewReader(c.raw)); err != nil || got != c.want {
			t.Errorf("%s reads %q (%v), want %q", name, got, err, c.want)
		}
	}
	if got, err := Text("a.jpg", strings.NewReader("\xff\xd8")); err == nil {
		t.Errorf("a picture reads %q", got)
	}
}

func stream(s string) string {
	return "<</Length " + itoa(len(s)) + ">>\nstream\n" + s + "\nendstream"
}

func itoa(n int) string { return strconv.Itoa(n) }
