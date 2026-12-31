package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// People are read at once and shared by those who ask in the same moment,
// never past a change; a group with none below it is not asked for them
// (E-585).
func TestListUsers(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]int{}
	hold := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/admin/realms/cell/")
		mu.Lock()
		asked[path]++
		mu.Unlock()
		var v any = []any{}
		switch path {
		case "users/1":
			v = map[string]any{"id": "1", "username": "ann", "enabled": true}
		case "users/1/groups":
			v = []map[string]any{{"id": "g1", "name": "Sales"}}
		case "users/hidden":
			v = map[string]any{"id": "hidden", "username": "service-account-crm", "enabled": true}
		case "users/gone", "users/gone/groups":
			http.Error(w, `{"error":"User not found"}`, http.StatusNotFound)
			return
		case "users/no-realm", "users/no-realm/groups":
			http.Error(w, `{"error":"Realm not found."}`, http.StatusNotFound)
			return
		case "users":
			<-hold
			mu.Lock()
			v = []map[string]any{{"id": "1", "username": "ann", "enabled": true}, {"id": "2", "username": "bob", "enabled": true}}
			mu.Unlock()
		case "groups":
			v = []map[string]any{{"id": "g1", "name": "Sales", "subGroupCount": 1}, {"id": "g2", "name": "HR", "subGroupCount": 0}}
		case "groups/g1/children":
			v = []map[string]any{{"id": "g3", "name": "Sales North", "parentId": "g1", "subGroupCount": 0}}
		case "groups/g1/members", "groups/g3/members":
			v = []map[string]any{{"id": "1", "username": "ann"}}
		case "clients":
			v = []map[string]any{{"id": "rm", "clientId": "realm-management"}}
		case "clients/rm/roles/realm-admin/groups":
			v = []map[string]any{{"id": "g1"}}
		case "events":
			if r.URL.Query().Get("user") == "1" {
				v = []map[string]any{{"time": 2000, "type": "LOGIN", "userId": "1"}}
			}
		}
		_ = json.NewEncoder(w).Encode(v)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}

	// One account is read without everyone else's; one that is gone, hidden
	// or has no id is none.
	if u, err := c.Account(t.Context(), "1"); err != nil || u == nil || u.Username != "ann" || !u.Active || !slices.Equal(u.Groups, []string{"Sales"}) {
		t.Errorf("one account: %+v, %v", u, err)
	}
	if asked["users/1"] != 1 || asked["users/1/groups"] != 1 || len(asked) != 2 {
		t.Errorf("one account took %v", asked)
	}
	for _, id := range []string{"gone", "hidden", ""} {
		if u, err := c.Account(t.Context(), id); err != nil || u != nil {
			t.Errorf("account %q: %+v, %v", id, u, err)
		}
	}
	if u, err := c.Account(t.Context(), "no-realm"); err == nil {
		t.Errorf("an identity without its realm says that somebody is gone: %+v", u)
	}
	mu.Lock()
	clear(asked)
	mu.Unlock()

	type answer struct {
		users []User
		err   error
	}
	got := make(chan answer)
	ask := func() { us, err := c.ListUsers(t.Context()); got <- answer{us, err} }
	go ask()
	go ask()
	for { // both wait for the same answer once the accounts are asked for
		mu.Lock()
		n := asked["users"]
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	// One who asks after a change gets an answer of their own.
	if err := c.do(t.Context(), http.MethodPut, "users/1", map[string]any{}, nil); err != nil {
		t.Fatal(err)
	}
	go ask()
	time.Sleep(20 * time.Millisecond)
	close(hold)
	for range 3 {
		a := <-got
		if a.err != nil {
			t.Fatal(a.err)
		}
		ann, bob := a.users[0], a.users[1]
		if !slices.Equal(ann.Groups, []string{"Sales", "Sales North"}) || !ann.Superuser || ann.LastLogin == nil || !ann.LastLogin.Equal(time.UnixMilli(2000)) {
			t.Errorf("ann: %+v", ann)
		}
		if len(bob.Groups) > 0 || bob.Superuser || bob.LastLogin != nil {
			t.Errorf("bob: %+v", bob)
		}
	}
	if asked["users"] != 2 {
		t.Errorf("the accounts were read %d times for two who share and one after a change", asked["users"])
	}
	if asked["groups/g2/children"]+asked["groups/g3/children"] > 0 {
		t.Error("groups with none below them were asked for them")
	}
}

// Sign-ins are asked per client; an agent's sign-in is left out, a failed
// try under any name counts (E-533).
func TestSignIns(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mu.Lock()
		asked = append(asked, q.Get("client")+" "+q.Get("type")+","+q["type"][1])
		mu.Unlock()
		events := []map[string]any{}
		if q.Get("client") == "notes" {
			events = append(events, map[string]any{"time": 2000, "type": "LOGIN", "userId": "ann", "details": map[string]string{"username": "ann"}},
				map[string]any{"time": 3000, "type": "LOGIN_ERROR", "details": map[string]string{"username": "bob"}},
				map[string]any{"time": 4000, "type": "LOGIN", "userId": "a1", "details": map[string]string{"username": "cell-agent-ops.ops-1"}},
				map[string]any{"time": 5000, "type": "LOGIN_ERROR", "details": map[string]string{"username": "cell-agent-ops"}})
		}
		_ = json.NewEncoder(w).Encode(events)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}

	got, err := c.SignIns(t.Context(), []string{ConsoleClient, "notes"}, time.UnixMilli(1000))
	if err != nil {
		t.Fatal(err)
	}
	want := []SignIn{{At: time.UnixMilli(2000).UTC(), Client: "notes", UserID: "ann"}, {At: time.UnixMilli(3000).UTC(), Client: "notes", Failed: true},
		{At: time.UnixMilli(5000).UTC(), Client: "notes", Failed: true}}
	slices.Sort(asked)
	if !slices.Equal(asked, []string{ConsoleClient + " LOGIN,LOGIN_ERROR", "notes LOGIN,LOGIN_ERROR"}) || !slices.Equal(got, want) {
		t.Errorf("asked %q, got %+v", asked, got)
	}
}

// A person without an address gets firstname.lastname@ the mail domain,
// numbered when taken, their mailbox's address when they have one, and a
// given one follows the mail domain; an address they entered, machine and
// support accounts stay as they are. The marked one is the apps', never
// the platform's (E-540).
func TestGiveAddresses(t *testing.T) {
	users := map[string]map[string]any{
		"1": {"id": "1", "username": "admin", "firstName": "Admin"},
		"2": {"id": "2", "username": "anna", "firstName": "Anna Schmidt", "email": "anna@example.com"},
		"3": {"id": "3", "username": "bob", "firstName": "Bob", "email": "bob.lee@old.test", "attributes": map[string]any{addressAttr: []string{"true"}}},
		"4": {"id": "4", "username": "script", "attributes": map[string]any{machineAttr: []string{"true"}}},
		"5": {"id": "5", "username": "help", "attributes": map[string]any{supportAttr: []string{"{}"}}},
		"6": {"id": "6", "username": "jw", "firstName": "Jürgen Weiß"},
		"7": {"id": "7", "username": "jw2", "firstName": "Jürgen Weiß"},
		"8": {"id": "8", "username": "root", "firstName": "Root"},
		// One given before the platform vouched for addresses, and one the
		// person changed at the identity itself: nobody proved that.
		"11": {"id": "11", "username": "eva", "firstName": "Eva Lang", "email": "eva.lang@cell.test", "attributes": map[string]any{addressAttr: []string{"true"}}},
		"12": {"id": "12", "username": "eve", "firstName": "Eve", "email": "boss@cell.test", "attributes": map[string]any{addressAttr: []string{"true"}}},
		// The address mo took away an hour ago is forgotten.
		"9": {"id": "9", "username": "mo", "firstName": "Mo Ali", "attributes": map[string]any{newAddressAttr: []string{`{"address":"mo@home.test","until":"2020-01-01T00:00:00Z"}`}}},
		// Their mailbox became the shared contact@ (E-573).
		"10": {"id": "10", "username": "contact", "firstName": "Contact", "email": "contact@cell.test", "attributes": map[string]any{addressAttr: []string{"true"}}},
	}
	var put []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		switch {
		case r.Method == http.MethodGet && id == "users":
			all := []map[string]any{}
			for _, k := range slices.Sorted(maps.Keys(users)) {
				all = append(all, users[k])
			}
			_ = json.NewEncoder(w).Encode(all)
		case r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(users[id])
		case r.Method == http.MethodPut:
			var rep map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rep)
			users[id] = rep
			put = append(put, id)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}

	if err := c.GiveAddresses(t.Context(), "cell.test", []string{"root@cell.test", "contact@cell.test"}, []string{"mo"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"1": "admin@cell.test", "2": "anna@example.com", "3": "bob.lee@cell.test", "4": "", "5": "",
		"6": "juergen.weiss@cell.test", "7": "juergen.weiss2@cell.test", "8": "root2@cell.test", "9": "mo@cell.test", "10": "contact2@cell.test",
		"11": "eva.lang@cell.test", "12": "boss@cell.test"}
	for id, w := range want {
		if got, _ := users[id]["email"].(string); got != w {
			t.Errorf("%s: %q, want %q", users[id]["username"], got, w)
		}
		// Apps take the cell's word for an address it gave (E-1000).
		if vouched, _ := users[id]["emailVerified"].(bool); vouched != (w != "" && id != "2" && id != "12") {
			t.Errorf("%s: vouched for %v", users[id]["username"], vouched)
		}
	}
	n := len(put)
	if err := c.GiveAddresses(t.Context(), "cell.test", []string{"root@cell.test", "contact@cell.test"}, []string{"mo"}); err != nil || len(put) != n {
		t.Fatalf("a second pass changed %v: %v", put[n:], err)
	}
	raw, _ := json.Marshal(users["6"])
	var jw kuser
	_ = json.Unmarshal(raw, &jw)
	if v := jw.view(nil, false, nil); v.Email != "" || v.Address != "juergen.weiss@cell.test" {
		t.Errorf("jw: email %q, address %q", v.Email, v.Address)
	}
	// Mail goes to a mailbox on the cell (E-785), and nowhere once it is gone.
	mo := func() User {
		raw, _ := json.Marshal(users["9"])
		var k kuser
		_ = json.Unmarshal(raw, &k)
		return k.view(nil, false, nil)
	}
	if v := mo(); v.Email != "mo@cell.test" || !v.AtMailbox || strings.Contains(fmt.Sprint(users["9"]), "home.test") {
		t.Errorf("mo with a mailbox: %+v, %v", v, users["9"])
	}
	if err := c.GiveAddresses(t.Context(), "new.test", nil, []string{"mo"}); err != nil || mo().Email != "mo@new.test" {
		t.Errorf("mo's mailbox moved: %+v %v", mo(), err)
	}
	if err := c.GiveAddresses(t.Context(), "new.test", nil, nil); err != nil || mo().Email != "" || mo().Address != "mo@new.test" {
		t.Errorf("mo's mailbox is gone: %+v %v", mo(), err)
	}
}

func TestLocalPart(t *testing.T) {
	for name, want := range map[string]string{
		"Peter Otto": "peter.otto", "  Anna-Lena  Müller ": "anna.lena.mueller", "José García": "jose.garcia",
		"Søren Ødegård": "soeren.oedegaard", "O'Brien": "o.brien", "李雷": "ll", "": "ll",
	} {
		if got := LocalPart(name, "ll"); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

// Who asks hears whether the identity is away or refused (E-1056).
func TestAway(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
			return
		}
		w.WriteHeader(status)
	}))
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	if err := c.do(t.Context(), "GET", "users/u1", nil, nil); err != nil {
		t.Fatal(err)
	}
	for code, away := range map[int]bool{404: false, 409: false, 500: true, 503: true} {
		status = code
		if err := c.do(t.Context(), "GET", "users/u1", nil, nil); err == nil || errors.Is(err, ErrAway) != away {
			t.Errorf("HTTP %d: %v, away %v", code, err, away)
		}
		if _, err := c.Discovery(t.Context()); err == nil || errors.Is(err, ErrAway) != away {
			t.Errorf("metadata, HTTP %d: %v, away %v", code, err, away)
		}
	}
	srv.Close()
	if err := c.do(t.Context(), "GET", "users/u1", nil, nil); !errors.Is(err, ErrAway) {
		t.Errorf("no connection: %v", err)
	}
	if _, err := (&Client{BaseURL: srv.URL, HTTP: srv.Client()}).ListUsers(t.Context()); !errors.Is(err, ErrAway) {
		t.Errorf("no connection for the platform's token: %v", err)
	}
}

// A token that takes long holds up nobody longer than they wait themselves,
// and everyone gets the one asked for.
func TestTokenTogether(t *testing.T) {
	var asked atomic.Int32
	come := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			asked.Add(1)
			<-come
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	patient := make(chan error, 2)
	for range cap(patient) {
		go func() { patient <- c.do(t.Context(), "GET", "users/u1", nil, nil) }()
	}
	soon, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := c.do(soon, "GET", "users/u1", nil, nil); !errors.Is(err, ErrAway) || time.Since(start) > 5*time.Second {
		t.Errorf("someone in a hurry: %v after %s", err, time.Since(start))
	}
	close(come)
	for range cap(patient) {
		if err := <-patient; err != nil {
			t.Error(err)
		}
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("%d tokens asked for, want 1", n)
	}
}

// A read that fails inside the identity has it empty its cache once and is
// asked again; a change is not, and neither is one that is only away (E-1903).
func TestUnstick(t *testing.T) {
	var emptied, reads atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/admin/realms/cell/") {
		case "clear-realm-cache":
			emptied.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "groups":
			reads.Add(1)
			if r.Method != http.MethodGet || emptied.Load() == 0 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte("[]"))
		case "always":
			w.WriteHeader(http.StatusInternalServerError)
		case "away":
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	ctx := t.Context()
	for path, method := range map[string]string{"groups": http.MethodPost, "away": http.MethodGet} {
		if err := c.do(ctx, method, path, nil, nil); !errors.Is(err, ErrAway) || emptied.Load() != 0 {
			t.Errorf("%s %s: %v, emptied %d times", method, path, err, emptied.Load())
		}
	}
	reads.Store(0)
	if _, err := c.groups(ctx); err != nil || emptied.Load() != 1 || reads.Load() != 2 {
		t.Errorf("the groups: %v after %d reads, emptied %d times", err, reads.Load(), emptied.Load())
	}
	for range 3 {
		if err := c.do(ctx, http.MethodGet, "always", nil, nil); !errors.Is(err, ErrAway) || emptied.Load() != 1 {
			t.Errorf("one that always fails: %v, emptied %d times", err, emptied.Load())
		}
	}
}

// A role whose client is gone keeps its group from being read, also with an
// empty cache: the client comes back for a moment and takes it along (E-1907).
// One that is there, and one of a group that can be read, stay as they are.
func TestGiveBack(t *testing.T) {
	var mu sync.Mutex
	var did []string
	mended := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := strings.TrimPrefix(r.URL.Path, "/admin/realms/cell/")
		if r.Method != http.MethodGet && path != "clear-realm-cache" {
			b, _ := io.ReadAll(r.Body)
			did = append(did, r.Method+" "+path+" "+string(b))
			mended = mended || r.Method == http.MethodDelete && path == "clients/gone"
			return
		}
		switch path {
		case "groups", "groups/sales":
			if !mended {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte("[]"))
		case "clients/gone", "clients/other":
			w.WriteHeader(http.StatusNotFound)
		case "admin-events":
			_, _ = w.Write([]byte(`[{"resourcePath":"groups/staff/role-mappings/clients/other"},{"resourcePath":"users/u1/role-mappings/clients/other"},` +
				`{"resourcePath":"groups/sales/role-mappings/clients/wiki"},{"resourcePath":"groups/sales/role-mappings/clients/gone"},{"resourcePath":"groups/sales/role-mappings/clients/gone"}]`))
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	if _, err := c.groups(t.Context()); err != nil {
		t.Errorf("the groups: %v", err)
	}
	if want := []string{`POST clients {"clientId":"gone-gone","enabled":false,"id":"gone"}`, "DELETE clients/gone "}; !slices.Equal(did, want) {
		t.Errorf("%q, want %q", did, want)
	}
}
