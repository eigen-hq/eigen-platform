package scim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeApp keeps users as an app's SCIM endpoint does (RFC 7644): pages,
// the externalId filter, POST, PUT, DELETE.
type fakeApp struct {
	mu    sync.Mutex
	users map[string]User
	next  int
	calls []string
}

func (f *fakeApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer token" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"wrong token"}`))
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/scim/v2/Users/")
	f.calls = append(f.calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/scim/v2"))
	var in User
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	write := func(v any) { w.Header().Set("Content-Type", contentType); _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/scim/v2/Users":
		ids := make([]string, 0, len(f.users))
		for k := range f.users {
			ids = append(ids, k)
		}
		slices.Sort(ids)
		var all []User
		for _, k := range ids {
			all = append(all, f.users[k])
		}
		if q := r.URL.Query().Get("filter"); q != "" {
			m := regexp.MustCompile(`^externalId eq "(.*)"$`).FindStringSubmatch(q)
			if m == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			all = slices.DeleteFunc(all, func(u User) bool { return u.ExternalID != m[1] })
		}
		start, _ := strconv.Atoi(cmp.Or(r.URL.Query().Get("startIndex"), "1"))
		count, _ := strconv.Atoi(cmp.Or(r.URL.Query().Get("count"), "100"))
		count = min(count, 2) // small pages, so paging is exercised
		page := all[min(start-1, len(all)):min(start-1+count, len(all))]
		write(map[string]any{"totalResults": len(all), "Resources": page})
	case r.Method == http.MethodPost && in.ExternalID == "bad":
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail":"no address"}`))
	case r.Method == http.MethodPost:
		for _, u := range f.users {
			if u.ExternalID == in.ExternalID {
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		f.next++
		in.ID = fmt.Sprint("u", f.next)
		f.users[in.ID] = in
		w.WriteHeader(http.StatusCreated)
		write(in)
	case r.Method == http.MethodPut:
		if _, ok := f.users[id]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		in.ID = id
		f.users[id] = in
		write(in)
	case r.Method == http.MethodDelete:
		if _, ok := f.users[id]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.users, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// The app ends up as the identity has its people: created, changed,
// locked and deleted, its own entries left alone, nothing written twice.
func TestSync(t *testing.T) {
	ctx := context.Background()
	app := &fakeApp{users: map[string]User{
		"a1": Person("ann", "ann@old.example", "Ann", "", true),
		"a2": Person("gone", "gone@example.com", "Gone", "", true),
		"a3": {ExternalID: "", UserName: "local@example.com", Active: true},
		"a4": Person("bob", "bob@example.com", "Bob", "", true),
		"a5": Person("cy", "cy@example.com", "Cy", "", true),
		"a6": Person("zoe", "zoe@example.com", "Zoe", "en", true),
	}, next: 10}
	for id, u := range app.users {
		u.ID = id
		app.users[id] = u
	}
	srv := httptest.NewServer(app)
	defer srv.Close()
	c := &Client{Base: srv.URL + "/scim/v2", Token: "token"}

	known := map[string]bool{"ann": true, "bob": true, "cy": true, "dee": true, "eve": true, "zoe": true}
	want := []User{
		Person("ann", "ann@example.com", "Ann", "", true),   // a new address
		Person("bob", "bob@example.com", "Bob", "", false),  // locked
		Person("cy", "cy@example.com", "Cy", "de", true),    // the app keeps no language
		Person("zoe", "zoe@example.com", "Zoe", "de", true), // reads German now
		Person("dee", "dee@example.com", "Dee", "", true),   // new
		Person("eve", "eve@example.com", "Eve", "", false),  // locked and never there
	}
	if err := c.Sync(ctx, func(id string) bool { return known[id] }, want); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, u := range app.users {
		got[cmp.Or(u.ExternalID, "-")] = strings.TrimSpace(fmt.Sprintf("%s %v %s", u.Email(), u.Active, u.Language))
	}
	wantGot := map[string]string{"ann": "ann@example.com true", "bob": "bob@example.com false", "cy": "cy@example.com true",
		"dee": "dee@example.com true", "zoe": "zoe@example.com true de", "-": "local@example.com true"}
	if fmt.Sprint(got) != fmt.Sprint(wantGot) {
		t.Errorf("users\n got %v\nwant %v", got, wantGot)
	}
	if d := slices.Index(app.calls, "DELETE /Users/a2"); d < 0 || d > slices.Index(app.calls, "POST /Users") {
		t.Errorf("the gone person is deleted first: %v", app.calls)
	}

	// A second pass only reads.
	app.calls = nil
	if err := c.Sync(ctx, func(id string) bool { return known[id] }, want); err != nil {
		t.Fatal(err)
	}
	for _, call := range app.calls {
		if !strings.HasPrefix(call, "GET ") {
			t.Errorf("a pass with nothing to change wrote: %v", app.calls)
			break
		}
	}

	// Someone who signed in between the list and the push is matched by
	// subject and written over, not created twice.
	app.users["a9"] = User{ID: "a9", ExternalID: "fay", UserName: "fay@example.com", Active: true}
	if f, err := c.Find(ctx, "fay"); err != nil || f == nil || f.ID != "a9" {
		t.Fatalf("find: %+v, %v", f, err)
	}
	if f, err := c.Find(ctx, `no"one`); err != nil || f != nil {
		t.Fatalf("find nobody: %+v, %v", f, err)
	}

	// One person the app refuses holds up nobody after them.
	known["bad"], known["gus"] = true, true
	err := c.Sync(ctx, func(id string) bool { return known[id] }, append(want, Person("bad", "bad", "", "", true), Person("gus", "gus@example.com", "Gus", "", true)))
	if err == nil || !strings.Contains(err.Error(), "creating bad: HTTP 400: no address") {
		t.Errorf("a refused person: %v", err)
	}
	if f, _ := c.Find(ctx, "gus"); f == nil {
		t.Error("the person after a refused one was not created")
	}

	bad := &Client{Base: srv.URL + "/scim/v2", Token: "wrong"}
	if _, err := bad.List(ctx); err == nil || !strings.Contains(err.Error(), "401: wrong token") {
		t.Errorf("a refused token: %v", err)
	}
}

// An app that always has one more page, and more people to come, is read to an
// end (E-1075).
func TestListEnds(t *testing.T) {
	page := `{"totalResults":1000000000,"Resources":[` + strings.TrimSuffix(strings.Repeat(`{"id":"u"},`, pageSize), ",") + `]}`
	pages := 0
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		pages++
		_, _ = w.Write([]byte(page))
	}))
	defer app.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if _, err := (&Client{Base: app.URL, Token: "t", HTTP: app.Client()}).List(ctx); err == nil || ctx.Err() != nil || pages != maxUsers/pageSize {
		t.Errorf("after %d pages: %v", pages, err)
	}
}
