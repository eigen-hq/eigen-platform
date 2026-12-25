package appdata

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/connector"
)

// An app in which people keep things to themselves gives Knowledge what
// everyone in it sees and nothing else (E-1194), and what becomes private
// goes with all that belongs to it.
func TestShared(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	for _, name := range []string{"plan", "pay", "stray"} {
		if err := os.MkdirAll(filepath.Join(root, "data/files"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "data/files", name+".txt"), []byte("The words of "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "data/app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	run := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	run(`create table folder(id integer primary key, folder_id integer references folder(id), name text, private boolean);
		create table label(id integer primary key, name text, private boolean);
		create table document(id integer primary key, folder_id integer references folder(id), label_id integer references label(id), title text, note text, file text, qr_token text, private boolean, deleted_at datetime);
		create table comment(id integer primary key, document_id integer references document(id), text text);
		create table reaction(id integer primary key, comment_id integer references comment(id), text text);
		create table diary(id integer primary key, text text);
		insert into folder values(1, null, 'Everyone', 0), (2, null, 'Mine', 1), (3, 2, 'In mine', 0), (4, 3, 'In that', 0), (5, 4, 'And deeper', 0);
		insert into label values(1, 'Urgent', 0), (2, 'Divorce lawyer', 1);
		insert into document values(1, 1, 2, 'Plan', 'How we move to the new office', 'plan.txt', 'x', 0, null), (2, 1, 1, 'Pay', 'What the new colleague earns', 'pay.txt', 'x', 1, null),
			(3, 2, 1, 'Mine', 'Kept in a folder of my own', null, 'x', 0, null), (4, 5, 1, 'Deeper', 'Kept in a folder far below it', null, 'x', 0, null), (5, null, 1, 'Unsaid', 'Nobody said who sees this one', null, 'x', null, null);
		insert into comment values(1, 1, 'We need more boxes for that'), (2, 2, 'That is far too much money'), (3, null, 'This one belongs to nothing');
		insert into reaction values(1, 1, 'I can bring some of them'), (2, 2, 'I would not say that aloud');
		insert into diary values(1, 'Today was a very long day');`)
	const in = "data/app.db|"
	not := "private = 0"
	r := New(Config{Volumes: root, Tmp: t.TempDir(), Shared: []Shared{{Table: in + "folder", Where: not}, {Table: in + "label", Where: not, Alone: true},
		{Table: in + "document", Where: not + " or 1 = 0", Files: []SharedFiles{{In: "files:data/files", Column: "file"}}}}})
	t.Cleanup(r.Close)
	read := func() (ids []string, all string) {
		t.Helper()
		items, err := r.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			d := it.Document
			if err := r.Read(ctx, &d); err != nil {
				t.Fatalf("%s: %v", d.ID, err)
			}
			ids, all = append(ids, strings.TrimPrefix(d.ID, in)), all+d.Title+d.Body
		}
		slices.Sort(ids)
		return ids, all
	}
	ids, all := read()
	if want := []string{"comment/1", "document/1", "files:data/files/plan.txt", "reaction/1"}; !slices.Equal(ids, want) || strings.Contains(all, "Divorce") {
		t.Errorf("reads %q, want %q: %s", ids, want, all)
	}
	total := func(place string) int {
		t.Helper()
		out, err := r.Look(ctx, connector.Look{Place: place})
		if err != nil {
			return -1
		}
		return out.Total
	}
	if d, c, l, x, f := total(in+"document"), total(in+"comment"), total(in+"label"), total(in+"diary"), total("files:data"); d != 1 || c != 1 || l != 1 || x != -1 || f != 1 {
		t.Errorf("a look finds %d documents, %d comments, %d labels, %d in the diary, %d files", d, c, l, x, f)
	}

	// Private from now on: a look says so at once, the next round takes it
	// out, and a round that cannot tell keeps nothing of it.
	run(`update document set private = 1 where id = 1`)
	if d, c, f := total(in+"document"), total(in+"comment"), total("files:data"); d != 0 || c != 0 || f > 0 {
		t.Errorf("private by now, a look still finds %d documents, %d comments, %d files", d, c, f)
	}
	if ids, _ := read(); len(ids) != 0 || r.Unsure("files:data/files/plan.txt") {
		t.Errorf("private by now, it still reads %q", ids)
	}
	run(`update document set private = 0 where id = 1; alter table document rename column private to hidden`)
	if ids, _ := read(); len(ids) != 0 || r.Unsure(in+"document/1") {
		t.Errorf("when nobody can say what is shared it reads %q", ids)
	}
}
