package appdata

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// tableOf reads "wp_posts: ID* number, author number > wp_users, title": a
// star marks the key, an arrow what the value points to, and a column that
// says nothing of its kind holds text.
func tableOf(s string) *table {
	name, cols, _ := strings.Cut(s, ": ")
	t := &table{name: name}
	for _, c := range strings.Split(cols, ", ") {
		c, of, _ := strings.Cut(c, " > ")
		col, k, typed := strings.Cut(c, " ")
		if !typed {
			k = string(kindText)
		}
		if strings.HasSuffix(col, "*") {
			col = strings.TrimSuffix(col, "*")
			t.key = append(t.key, col)
		}
		t.cols = append(t.cols, column{name: col, kind: kind(strings.TrimPrefix(k, "array")), of: of})
	}
	return t
}

// TestWhatOfATableGoesToEveryone goes through tables as real apps have them:
// what the company's knowledge takes from each, and what never leaves the app,
// because it is a secret, an account or the program's own.
func TestWhatOfATableGoesToEveryone(t *testing.T) {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	words := "Der Kunde wünscht eine Lieferung vor Weihnachten."
	for _, c := range []struct {
		name, table string
		row         []any
		named       bool
		want        string
	}{
		{name: "a post, its columns called after the table",
			table: "wp_posts: ID* number, post_author number > wp_users, post_title, post_content, post_status, post_password, post_date time",
			row:   []any{1, 1, "Neue Preise", words, "publish", "x", day},
			want:  "title post_title; texts post_content; facts post_author post_status post_date; never asked post_password"},
		{name: "customers without a text",
			table: "customers: id* number, name, email, city, logo_url, avatar bytes, tags array, created_at time, updated_at time, deleted_at time",
			row:   []any{1, "Winter GmbH", "info@winter.example", "Leipzig", "https://winter.example/logo.png", []byte{1}, nil, day, day, nil},
			want:  "title name; facts email city created_at; newest by updated_at; bin deleted_at; never asked avatar tags"},
		{name: "invoices named by a number alone",
			table: "invoice: id* number, number number, total number, due time",
			row:   []any{1, 4711, 1190, day},
			want:  "title number; facts total due"},
		{name: "articles named by a code",
			table: "product: id* number, code, price number",
			row:   []any{1, "4711", 20},
			want:  "title code; facts price"},
		{name: "a name that is no word gives way to the next one",
			table: "document: id* number, title, filename, note",
			row:   []any{1, "0", "Vertrag Winter", words},
			want:  "title filename; texts note; facts title"},
		{name: "a text in the shape of a page",
			table: "page: id* number, name, content data, settings data",
			row:   []any{1, "Willkommen", `{"blocks":[{"text":"` + words + `"}]}`, `{"color":"red"}`},
			want:  "title name; texts content"},
		{name: "an appointment in a calendar's own words",
			table: "calendar_entry: id* number, entry",
			row:   []any{1, "BEGIN:VCALENDAR\nBEGIN:VEVENT\nSUMMARY:Treffen\nEND:VEVENT\nEND:VCALENDAR"},
			want:  "texts entry"},
		{name: "a short word in a column for text",
			table: "work_item: id* number, title, description, due time, owner",
			row:   []any{1, "Angebot", "eilt", day, "Mira"},
			want:  "title title; texts description; facts due owner"},
		{name: "labels: their names stand where they are used",
			table: "label: id* number, name, color",
			row:   []any{1, "wichtig", "red"},
			want:  "left out as names; title name"},
		{name: "labels that say who made them",
			table: "label: id* number, name, owner",
			row:   []any{1, "wichtig", "Mira"},
			want:  "left out as names; title name; facts owner"},
		{name: "facts without a name",
			table: "measurement: id* number, amount number, status",
			row:   []any{1, 12, "ok"},
			want:  "left out as names; facts amount status"},
		{name: "a link that opens something",
			table: "invite_link: id* number, name, token, email",
			row:   []any{1, "Winter GmbH", "k3J9", "info@winter.example"},
			want:  "left out as machine; title name; facts email; never asked token"},
		{name: "a text beside a secret, which stays where it is",
			table: "wifi: id* number, name, note, secret",
			row:   []any{1, "Büro", words, "hunter2 is what it says"},
			want:  "title name; texts note; never asked secret"},
		{name: "a secret as the name",
			table: "note: id* number, title_token, subject, body",
			row:   []any{1, "k3J9", "Umzug", words},
			want:  "title subject; texts body; never asked title_token"},
		{name: "accounts",
			table: "user: id* number, name, email, city",
			row:   []any{1, "Anna Müller", "anna@winter.example", "Leipzig"},
			want:  "left out as machine; title name; facts email city"},
		{name: "accounts with a password, whatever they say of themselves",
			table: "user: id* number, name, about, password_hash",
			row:   []any{1, "Anna Müller", words, "$2y$10$abc"},
			want:  "left out as machine; title name; texts about; never asked password_hash"},
		{name: "people who say something of themselves",
			table: "user: id* number, name, about",
			row:   []any{1, "Anna Müller", words},
			want:  "title name; texts about"},
		{name: "the program's own diary",
			table: "audit_log: id* number, title, message",
			row:   []any{1, "Anmeldung", words},
			want:  "left out as machine; title title; texts message"},
		{name: "one the app's manifest names",
			table: "audit_log: id* number, title, message", named: true,
			row:  []any{1, "Anmeldung", words},
			want: "title title; texts message"},
		{name: "rows without a key, named or not",
			table: "report: title, message", named: true,
			row:  []any{"Anmeldung", words},
			want: "left out as machine; title title; texts message"},
		{name: "nothing in it yet",
			table: "task: id* number, title, note",
			want:  "left out as empty; title title; facts note"},
		{name: "a key that is a secret or bytes is still how a row is found",
			table: "note: token* bytes, title, body, attachment bytes",
			row:   []any{"a", "Umzug", words, nil},
			want:  "title title; texts body; never asked attachment"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tab := tableOf(c.table)
			var sample []map[string]any
			if c.row != nil {
				row := map[string]any{}
				for i, v := range c.row {
					row[tab.cols[i].name] = v
				}
				sample = append(sample, row)
			}
			r, asked := decide(tab, sample, c.named), tab.asked()
			var never []string
			for _, c := range tab.cols {
				if !slices.Contains(asked, c.name) {
					never = append(never, c.name)
				}
			}
			var got []string
			for _, p := range []struct {
				what string
				cols []string
			}{{"left out as", []string{r.skip}}, {"title", []string{r.title}}, {"texts", r.texts}, {"facts", r.facts}, {"newest by", []string{r.changed}}, {"bin", r.deleted}, {"never asked", never}} {
				if says := strings.Join(p.cols, " "); says != "" {
					got = append(got, p.what+" "+says)
				}
			}
			if got := strings.Join(got, "; "); got != c.want {
				t.Errorf("read as\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}
