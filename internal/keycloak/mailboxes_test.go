package keycloak

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeScope struct {
	role
	Attributes map[string]string `json:"attributes"`
}

// fakeMailRealm is the part of a realm the mailbox access uses (E-446):
// realm roles and their holders, client scopes with mappers and role
// mappings, and clients' default scopes.
type fakeMailRealm struct {
	mu       sync.Mutex
	roles    map[string]bool
	scopes   []fakeScope
	mappers  map[string][]string
	scoped   map[string][]string // scope id: realm roles mapped
	users    []kuser
	holders  map[string]bool     // user id: holds cell-mailbox
	defaults map[string][]string // client id: default scope ids
}

func (f *fakeMailRealm) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/admin/realms/"+Realm+"/")
	parts := strings.Split(p, "/")
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "roles":
		if !f.roles[parts[1]] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		answer(role{ID: "r-" + parts[1], Name: parts[1]})
	case r.Method == http.MethodPost && p == "roles":
		var x role
		_ = json.NewDecoder(r.Body).Decode(&x)
		f.roles[x.Name] = true
		w.Header().Set("Location", "/roles/"+x.Name)
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodGet && p == "client-scopes":
		answer(f.scopes)
	case r.Method == http.MethodPost && p == "client-scopes":
		var x fakeScope
		_ = json.NewDecoder(r.Body).Decode(&x)
		x.ID = "s" + x.Name
		f.scopes = append(f.scopes, x)
		w.Header().Set("Location", "/client-scopes/"+x.ID)
		w.WriteHeader(http.StatusCreated)
	case len(parts) == 4 && parts[0] == "client-scopes" && parts[2] == "protocol-mappers":
		if r.Method == http.MethodGet {
			out := []role{}
			for _, n := range f.mappers[parts[1]] {
				out = append(out, role{ID: n, Name: n})
			}
			answer(out)
			return
		}
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		f.mappers[parts[1]] = append(f.mappers[parts[1]], m["name"].(string))
		w.Header().Set("Location", "/x/"+m["name"].(string))
		w.WriteHeader(http.StatusCreated)
	case len(parts) == 5 && parts[0] == "client-scopes" && parts[2] == "protocol-mappers" && r.Method == http.MethodPut:
		// A mapper of the name is replaced: nothing to count.
	case len(parts) == 4 && parts[0] == "client-scopes" && parts[2] == "scope-mappings":
		if r.Method == http.MethodGet {
			out := []role{}
			for _, n := range f.scoped[parts[1]] {
				out = append(out, role{Name: n})
			}
			answer(out)
			return
		}
		var rs []role
		_ = json.NewDecoder(r.Body).Decode(&rs)
		for _, x := range rs {
			f.scoped[parts[1]] = append(f.scoped[parts[1]], x.Name)
		}
	case r.Method == http.MethodGet && strings.HasPrefix(p, "roles/"+mailboxRole+"/users"):
		out := []kuser{}
		for _, u := range f.users {
			if f.holders[u.ID] {
				out = append(out, u)
			}
		}
		answer(out)
	case r.Method == http.MethodGet && p == "users":
		answer(f.users)
	case len(parts) == 4 && parts[0] == "users" && parts[2] == "role-mappings":
		f.holders[parts[1]] = r.Method == http.MethodPost
	case len(parts) == 3 && parts[0] == "clients" && parts[2] == "default-client-scopes" && r.Method == http.MethodGet:
		out := []role{}
		for _, id := range f.defaults[parts[1]] {
			i := slices.IndexFunc(f.scopes, func(s fakeScope) bool { return s.ID == id })
			out = append(out, f.scopes[i].role)
		}
		answer(out)
	case len(parts) == 4 && parts[0] == "clients" && parts[2] == "default-client-scopes":
		f.defaults[parts[1]] = slices.DeleteFunc(f.defaults[parts[1]], func(id string) bool { return id == parts[3] })
		if r.Method == http.MethodPut {
			f.defaults[parts[1]] = append(f.defaults[parts[1]], parts[3])
		}
	default:
		http.Error(w, "unexpected "+r.Method+" "+p, http.StatusTeapot)
	}
}

// The mailbox role goes to exactly the people named and leaves everyone
// else; the scope that carries mail access maps the role, so Keycloak
// leaves it out of anyone else's token, and carries the mail server's
// audience. A login client gets the scope while its app needs mailboxes
// and loses it after (E-446).
func TestMailboxAccess(t *testing.T) {
	f := &fakeMailRealm{roles: map[string]bool{}, mappers: map[string][]string{}, scoped: map[string][]string{},
		holders: map[string]bool{"u-tom": true}, defaults: map[string][]string{},
		users: []kuser{{ID: "u-anna", Username: "anna"}, {ID: "u-tom", Username: "tom"}, {ID: "u-mira", Username: "mira"}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	ctx := t.Context()

	for range 2 {
		if err := c.SetMailboxes(ctx, []string{"u-anna", "u-mira", "u-gone"}); err != nil {
			t.Fatal(err)
		}
	}
	if !f.holders["u-anna"] || !f.holders["u-mira"] || f.holders["u-tom"] {
		t.Errorf("holders %v, want anna and mira only", f.holders)
	}
	if len(f.scopes) != 1 || f.scopes[0].Name != MailScope {
		t.Fatalf("scopes %v", f.scopes)
	}
	sid := f.scopes[0].ID
	if !slices.Equal(f.scoped[sid], []string{mailboxRole}) || !slices.Equal(f.mappers[sid], []string{"mail audience"}) {
		t.Errorf("scope maps %v with mappers %v, want the mailbox role and the audience once", f.scoped[sid], f.mappers[sid])
	}

	if err := c.mailboxScope(ctx, "c1", true); err != nil {
		t.Fatal(err)
	}
	if err := c.mailboxScope(ctx, "c1", true); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.defaults["c1"], []string{sid}) {
		t.Errorf("default scopes %v, want the mail scope once", f.defaults["c1"])
	}
	if err := c.mailboxScope(ctx, "c1", false); err != nil {
		t.Fatal(err)
	}
	if len(f.defaults["c1"]) != 0 {
		t.Errorf("default scopes %v after the need went", f.defaults["c1"])
	}
}
