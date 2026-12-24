package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// index is the API's side: what it holds of the app, and the last report.
type index struct {
	docs   map[string]Document
	report report
	calls  int
	// places are the last it heard of, written how many documents came.
	places  []Place
	written int
	// refuse is an id the API does not take.
	refuse string
}

func (x *index) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodGet {
		versions := map[string]string{}
		for id, d := range x.docs {
			versions[id] = d.Version
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ids": slices.Sorted(maps.Keys(versions)), "versions": versions})
		return
	}
	var req struct {
		Documents []Document `json:"documents"`
		Deleted   []string   `json:"deleted"`
		Report    report     `json:"report"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Documents) > 100 ||
		slices.ContainsFunc(req.Documents, func(d Document) bool { return d.ID == x.refuse }) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	x.calls++
	for _, d := range req.Documents {
		x.docs[d.ID] = d
	}
	for _, id := range req.Deleted {
		delete(x.docs, id)
	}
	x.report, x.written = req.Report, x.written+len(req.Documents)
	if len(req.Report.Places) > 0 {
		x.places = req.Report.Places
	}
	_, _ = w.Write([]byte(`{"written":0,"deleted":0}`))
}

// wiki is a BookStack of two pages, the second one only Anna's.
type wiki struct {
	pages  map[int]map[string]any
	status int
	// limited answers 429 once.
	limited bool
	read    []string
	// broken is the page it fails on, at its own address.
	broken, at string
}

func (b *wiki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	say := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if b.status != 0 {
		w.WriteHeader(b.status)
		return
	}
	if r.URL.Path == "/cell/may-read" {
		var req struct {
			ID  string   `json:"id"`
			IDs []string `json:"ids"`
		}
		if r.Header.Get("Authorization") != "Bearer secret" || json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		say(map[string]any{"ids": slices.DeleteFunc(req.IDs, func(id string) bool { return id == "page/4" && req.ID != "anna" })})
		return
	}
	if r.Header.Get("Authorization") != "Token cell-connector:secret" || r.Method != http.MethodGet {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if b.limited {
		b.limited = false
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	rows := map[string][]map[string]any{
		"/api/books":    {{"id": 1, "name": "Handbook", "slug": "handbook", "description": "How we work", "updated_at": "2026-12-01T09:00:00Z"}},
		"/api/chapters": {{"id": 2, "name": "People", "slug": "people", "book_id": 1, "book_slug": "handbook", "updated_at": "2026-12-01T09:00:00Z"}},
	}
	for _, id := range slices.Sorted(maps.Keys(b.pages)) {
		p := maps.Clone(b.pages[id])
		if r.URL.Path == fmt.Sprint("/api/pages/", id) {
			if b.broken == fmt.Sprint(id) {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			b.read = append(b.read, fmt.Sprint(id))
			say(p)
			return
		}
		delete(p, "raw_html")
		rows["/api/pages"] = append(rows["/api/pages"], p)
	}
	list, ok := rows[r.URL.Path]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// One row at a time, after the id asked for.
	var data []map[string]any
	for _, row := range list {
		if fmt.Sprintf("%03d", row["id"]) > fmt.Sprintf("%03s", r.URL.Query().Get("filter[id:gt]")) {
			data = append(data, row)
			break
		}
	}
	say(map[string]any{"data": data, "total": len(list)})
}

func page(id int, name, html string) map[string]any {
	return map[string]any{"id": id, "name": name, "slug": strings.ToLower(name), "book_id": 1, "chapter_id": 2, "book_slug": "handbook", "updated_at": "2026-12-02T09:00:00Z",
		"raw_html": html, "html": html + "THE INCLUDED SECRET", "tags": []map[string]string{{"name": "Policy", "value": ""}, {"name": "Owner", "value": "HR"}}}
}

func setup(t *testing.T) (*Connector, *wiki, *index) {
	t.Helper()
	b := &wiki{pages: map[int]map[string]any{
		3: page(3, "Travel", `<h2>Before</h2><p>Trains, see <a href="https://wiki.example.org/link/4">bands</a>.</p>{{@7#bkmrk-x}}<table><tbody><tr><td><p>Hotel</p></td><td>Price</td></tr><tr><td><p>Night</p><p>in Berlin</p></td><td>120</td></tr></tbody></table>`),
		4: page(4, "Bands", "<p>Secret figures</p>"),
	}}
	x := &index{docs: map[string]Document{}}
	app, api := httptest.NewServer(b), httptest.NewServer(x)
	t.Cleanup(app.Close)
	t.Cleanup(api.Close)
	b.at = app.URL
	part, err := New("bookstack", app.URL, "https://wiki.example.org/", "secret")
	if err != nil {
		t.Fatal(err)
	}
	return &Connector{App: part, Documents: api.URL, Key: "key", Log: slog.New(slog.DiscardHandler)}, b, x
}

func TestRound(t *testing.T) {
	c, b, x := setup(t)
	ctx := context.Background()
	b.limited = true
	if total, err := c.round(ctx); err != nil || total != 4 || x.report.Total != 4 {
		t.Fatalf("first round: %d %v, report %+v", total, err, x.report)
	}
	if got := slices.Sorted(maps.Keys(x.docs)); !slices.Equal(got, []string{"book/1", "chapter/2", "page/3", "page/4"}) {
		t.Fatalf("brought %v", got)
	}
	d := x.docs["page/3"]
	if d.URL != "https://wiki.example.org/books/handbook/page/travel" || !d.Check || !slices.Equal(d.Refs, []string{"chapter/2", "page/7", "page/4"}) {
		t.Errorf("travel: %+v", d)
	}
	if strings.Contains(d.Body, "SECRET") || strings.Contains(d.Body, "{{@") || !strings.HasPrefix(d.Body, "Tags: Policy, Owner: HR\n\n## Before") || !strings.Contains(d.Body, "| Hotel | Price |\n|---|---|\n| Night in Berlin | 120 |") {
		t.Errorf("its text: %q", d.Body)
	}
	if b := x.docs["book/1"]; b.Body != "How we work" || b.URL != "https://wiki.example.org/books/handbook" {
		t.Errorf("the book: %+v", b)
	}

	// Nothing changed: nothing read, but it says that it looked.
	b.read, x.calls = nil, 0
	if _, err := c.round(ctx); err != nil || len(b.read) != 0 || x.calls != 1 {
		t.Errorf("a quiet round: %v, read %v, %d calls", err, b.read, x.calls)
	}
	// One changed, one deleted.
	b.pages[3]["name"] = "Travelling"
	delete(b.pages, 4)
	if _, err := c.round(ctx); err != nil || !slices.Equal(b.read, []string{"3"}) || x.docs["page/3"].Title != "Travelling" || x.docs["page/4"].ID != "" {
		t.Errorf("a change and a deletion: %v, read %v, %v", err, b.read, x.docs)
	}
	// One the API does not take, or the app does not give, keeps no other
	// out, nor a deletion, and is reported.
	b.pages[7], b.pages[8], b.pages[9] = page(7, "Broken", ""), page(8, "Odd", "<p>x</p>"), page(9, "Even", "<p>y</p>")
	delete(b.pages, 3)
	b.broken, x.refuse = "7", "page/8"
	if _, err := c.round(ctx); err == nil || x.docs["page/9"].ID == "" || x.docs["page/3"].ID != "" || len(x.docs) != 3 {
		t.Errorf("one refused, one broken: %v, %v", err, x.docs)
	}
	// At a new address every link is new.
	b.broken, x.refuse = "", ""
	c.App, _ = New("bookstack", b.at, "https://wiki.example.com", "secret")
	if _, err := c.round(ctx); err != nil || x.docs["page/9"].URL != "https://wiki.example.com/books/handbook/page/even" {
		t.Errorf("after a move: %v, %v", err, x.docs["page/9"])
	}
}

// While the app is away or lets the connector in no more, what the index
// holds stays, and the app's page says which it is.
func TestTrouble(t *testing.T) {
	c, b, x := setup(t)
	ctx := context.Background()
	if _, err := c.round(ctx); err != nil {
		t.Fatal(err)
	}
	for status, want := range map[int]error{503: ErrAway, 401: ErrRefused, 404: ErrRefused} {
		b.status = status
		if _, err := c.round(ctx); !errors.Is(err, want) || len(x.docs) != 4 {
			t.Errorf("%d: %v, left %d", status, err, len(x.docs))
		}
	}
}

func TestCheck(t *testing.T) {
	c, b, _ := setup(t)
	ask := func(key, body string) (int, string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/check", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	const ids = `"ids":["page/3","page/4"]}`
	for _, k := range []struct{ key, body, want string }{
		{"key", `{"id":"anna","user":"anna","groups":["hr"],` + ids, `{"ids":["page/3","page/4"]}`},
		{"key", `{"id":"ben","user":"ben","groups":null,` + ids, `{"ids":["page/3"]}`},
		// No account: the app is not even asked.
		{"key", `{"id":"","user":"x",` + ids, `{"ids":[]}`},
	} {
		if code, got := ask(k.key, k.body); code != 200 || got != k.want {
			t.Errorf("%s: %d %s", k.body, code, got)
		}
	}
	if code, _ := ask("other", `{"id":"anna",`+ids); code != 401 {
		t.Errorf("a wrong key: %d", code)
	}
	b.status = 500
	if code, _ := ask("key", `{"id":"anna",`+ids); code != 502 {
		t.Errorf("an app that fails: %d", code)
	}
}

// shelf is an app read without an adapter: long texts, places, looks.
type shelf struct {
	items  []Item
	unsure string
}

func (s *shelf) List(context.Context) ([]Item, error) { return slices.Clone(s.items), nil }
func (s *shelf) Read(_ context.Context, d *Document) error {
	d.Kind, d.Title, d.Body, d.More = "document", "Long", "one", []string{"two", "three"}
	return nil
}
func (s *shelf) MayRead(context.Context, Person, []string) ([]string, error) { return nil, nil }
func (s *shelf) Places() []Place {
	return []Place{{Name: "notes", Kind: "table", Title: "Notes", Found: 1, Read: 1}}
}
func (s *shelf) Unsure(id string) bool { return s.unsure != "" && strings.HasPrefix(id, s.unsure) }
func (s *shelf) Look(_ context.Context, l Look) (*Looked, error) {
	if l.Place != "notes" {
		return nil, BadLook("there is no place")
	}
	return &Looked{Place: l.Place, Total: 1, Rows: []map[string]any{{"title": "Long"}}}, nil
}

// An app read from its own data (E-920): a text too long for one entry is
// several, the page hears what it is made of, and what could not be looked at
// this time stays.
func TestShelf(t *testing.T) {
	ctx := context.Background()
	x := &index{docs: map[string]Document{}}
	srv := httptest.NewServer(x)
	t.Cleanup(srv.Close)
	s := &shelf{items: []Item{{Partial: true, Document: Document{ID: "notes/1", Version: "a"}}}}
	c := &Connector{App: s, Documents: srv.URL, Key: "key", Log: slog.New(slog.DiscardHandler)}
	round := func() []string {
		t.Helper()
		if _, err := c.round(ctx); err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(maps.Keys(x.docs))
	}
	all := []string{"notes/1", "notes/1 ¶2", "notes/1 ¶3"}
	if got := round(); !slices.Equal(got, all) || x.docs["notes/1 ¶3"].Body != "three" || x.docs["notes/1 ¶3"].Title != "Long (part 3)" || !slices.Equal(x.docs["notes/1 ¶2"].Refs, []string{"notes/1"}) {
		t.Errorf("a long text: %v %+v", got, x.docs)
	}
	if len(x.places) != 1 || x.places[0].Name != "notes" {
		t.Errorf("its places: %+v", x.places)
	}
	before := x.written
	if got := round(); !slices.Equal(got, all) || x.written != before {
		t.Errorf("nothing changed: %v, %d written", got, x.written-before)
	}
	s.items, s.unsure = nil, "notes/"
	if got := round(); !slices.Equal(got, all) {
		t.Errorf("not looked at: %v", got)
	}
	s.unsure = ""
	if got := round(); len(got) != 0 {
		t.Errorf("gone from the app: %v", got)
	}
	for _, q := range []struct {
		key, body string
		code      int
	}{{"other", `{"place":"notes"}`, 401}, {"key", `{"place":"users"}`, 422}, {"key", `{`, 400}, {"key", `{"place":"notes"}`, 200}} {
		r := httptest.NewRequest(http.MethodPost, "/look", strings.NewReader(q.body))
		r.Header.Set("Authorization", "Bearer "+q.key)
		w := httptest.NewRecorder()
		c.ServeLook(w, r)
		if w.Code != q.code || q.code == 200 && !strings.Contains(w.Body.String(), `"total":1`) {
			t.Errorf("a look %s with key %s: %d %s", q.body, q.key, w.Code, w.Body)
		}
	}
}
