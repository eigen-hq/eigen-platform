package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/docs/guide"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The guide lands in the context index as the platform's, with the cell's
// addresses, for everyone (E-406): a second start changes nothing,
// another domain rewrites it in place, a section the release no longer
// has goes, the sweep of apps' entries leaves it, and nobody changes it.
func TestGuide(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	auth := h.server.Authenticate
	h.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
		c, err := auth(ctx, token)
		if err == nil {
			c.ID = "uid-" + c.Username
		}
		return c, err
	}
	id := h.server.Identity.(*fakeIdentity)
	id.users["admin-user"] = keycloak.User{UID: "uid-admin-user", Username: "admin-user", Active: true, Groups: []string{GroupAdmins}}
	ix := &store.Memory{}
	h.server.ContextIndex = ix
	sections, err := guide.Sections("cell.example.com")
	if err != nil {
		t.Fatal(err)
	}
	// A section of an earlier release.
	if _, err := ix.PutAppEntries(ctx, "", []store.ContextEntry{{Title: "Guide: Retired", Body: "Gone.", Owner: guideOwner, OwnerID: guideOwner, Readers: []string{"*"}, ExternalID: "retired", Kind: guideKind}}, nil); err != nil {
		t.Fatal(err)
	}
	all := func() map[string]store.ContextEntry {
		t.Helper()
		es, err := ix.ContextEntries(ctx, store.ContextQuery{User: guideOwner, Limit: 1000})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]store.ContextEntry{}
		for _, e := range es {
			if e.Kind == guideKind {
				out[e.ExternalID] = e
			}
		}
		return out
	}

	if err := h.server.WriteGuide(ctx, "cell.example.com"); err != nil {
		t.Fatal(err)
	}
	first := all()
	if len(first) != 2*len(sections) || first["retired"].ID != 0 {
		t.Fatalf("%d entries for %d sections: %v", len(first), len(sections), first)
	}
	// The contract's reference, for more depth.
	q := store.ContextQuery{User: guideOwner, Text: "reference backup-target getBackupTarget", Limit: 5}
	ref, _ := ix.ContextEntries(ctx, q)
	ref = q.Nearest(ref)
	if len(ref) != 1 || ref[0].Kind != referenceKind || ref[0].ExternalID != "api-backup-target" {
		t.Errorf("the reference of the backup target: %+v", ref)
	}
	a := first["assistant"]
	if a.Owner != guideOwner || a.App != "" || a.Kind != guideKind || len(a.Readers) != 1 || a.Readers[0] != "*" ||
		!strings.Contains(a.Body, "claude mcp add --transport http cell https://mcp.cell.example.com/mcp") {
		t.Errorf("the assistant's section: %+v", a)
	}
	if err := h.server.WriteGuide(ctx, "cell.example.com"); err != nil {
		t.Fatal(err)
	}
	if again := all(); !again["assistant"].UpdatedAt.Equal(a.UpdatedAt) {
		t.Errorf("an unchanged section was written again: %v then %v", a.UpdatedAt, again["assistant"].UpdatedAt)
	}
	if err := h.server.WriteGuide(ctx, "office.example.org"); err != nil {
		t.Fatal(err)
	}
	if moved := all()["assistant"]; moved.ID != a.ID || !strings.Contains(moved.Body, "https://mcp.office.example.org/mcp") || strings.Contains(moved.Body, "cell.example.com") {
		t.Errorf("after the domain changed: %+v", moved)
	}
	if err := h.server.sweepAppEntries(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(all()); n != 2*len(sections) {
		t.Errorf("%d sections left after the sweep of apps' entries", n)
	}

	// The words people ask with find it: an agent in an admin's task, an
	// admin and a person without a role. The test's index ranks nothing,
	// so it reads as many as the API answers.
	for _, token := range []string{"agent", "admin", "none"} {
		for q, want := range map[string]string{"guide+claude+code": "assistant", "guide+invite": "people", "guide+restore+yesterday": "restore", "guide+add+machine": "machines"} {
			code, body := h.do("GET", "/v0/context?limit=20&q="+q, token, nil)
			found := false
			for _, e := range body.([]any) {
				found = found || field(e, "externalId") == want && field(e, "kind") == guideKind && field(e, "mine") == false
			}
			if code != 200 || !found {
				t.Errorf("%s searching %s: %d %v", token, q, code, body)
			}
		}
	}
	// Who reads German searches and reads the guide in German (E-1620), an
	// agent finds it for them by the word its tools name, and a page has one
	// name in both.
	german := func(token, path string) any {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept-Language", "de")
		res, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var body any
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %d %v %v", path, res.StatusCode, err, body)
		}
		return body
	}
	for _, q := range []string{"anleitung+gestern+wiederherstellen", "guide+restore+yesterday"} {
		n := 0
		for _, e := range german("admin", "/v0/context?limit=20&q="+q).([]any) {
			if field(e, "kind") != guideKind {
				continue
			}
			if !strings.HasPrefix(field(e, "title").(string), "Anleitung: ") || strings.Contains(field(e, "externalId").(string), "/") {
				t.Errorf("%s: %v", q, e)
			}
			if field(e, "externalId") == "restore" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s finds the page %d times", q, n)
		}
	}
	for _, id := range []int64{first["restore"].ID, first["de/restore"].ID} {
		e := german("admin", "/v0/context/"+strconv.FormatInt(id, 10))
		if field(e, "externalId") != "restore" || !strings.HasPrefix(field(e, "title").(string), "Anleitung: ") || strings.Contains(field(e, "body").(string), "Guide: ") {
			t.Errorf("the page in German: %v", e)
		}
	}
	page := german("admin", "/v0/guide?section=restore")
	if field(page, "language") != "de" || field(page, "sections").([]any)[0].(map[string]any)["title"] == "" {
		t.Errorf("the guide in German: %v", page)
	}
	path := "/v0/context/" + strconv.FormatInt(a.ID, 10)
	if code, body := h.do("GET", path, "agent", nil); code != 200 || !strings.Contains(field(body, "body").(string), "https://mcp.office.example.org/mcp") {
		t.Errorf("an agent reads the section: %d %v", code, body)
	}
	// An agent sends no language: it reads in the one of its task's person.
	u := id.users["admin-user"]
	u.Preferences.Language = "de"
	id.users["admin-user"] = u
	for _, id := range []int64{first["restore"].ID, first["de/restore"].ID} {
		if code, e := h.do("GET", "/v0/context/"+strconv.FormatInt(id, 10), "agent", nil); code != 200 || !strings.HasPrefix(field(e, "title").(string), "Anleitung: ") || strings.Contains(field(e, "body").(string), "Guide: ") {
			t.Errorf("an agent reads for somebody with German: %d %v", code, e)
		}
	}
	if code, _ := h.do("PUT", path, "admin", map[string]any{"title": "Mine", "body": "x", "readers": []string{"*"}, "updatedAt": a.UpdatedAt}); code != 404 {
		t.Errorf("an admin changes the guide: %d", code)
	}
	if code, _ := h.do("DELETE", path, "admin", nil); code != 404 {
		t.Errorf("an admin deletes the guide: %d", code)
	}
}
