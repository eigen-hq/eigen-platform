package api

import (
	"context"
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
	if len(first) != len(sections) || first["retired"].ID != 0 {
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
	if n := len(all()); n != len(sections) {
		t.Errorf("%d sections left after the sweep of apps' entries", n)
	}

	// The words people ask with find it: an agent in an admin's task, an
	// admin and a person without a role. The test's index ranks nothing,
	// so it reads as many as the API answers.
	for _, token := range []string{"agent", "admin", "none"} {
		for q, want := range map[string]string{"guide+claude+code": "assistant", "guide+invite": "people", "guide+restore+yesterday": "restore", "guide+machine": "machines"} {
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
	path := "/v0/context/" + strconv.FormatInt(a.ID, 10)
	if code, body := h.do("GET", path, "agent", nil); code != 200 || !strings.Contains(field(body, "body").(string), "https://mcp.office.example.org/mcp") {
		t.Errorf("an agent reads the section: %d %v", code, body)
	}
	if code, _ := h.do("PUT", path, "admin", map[string]any{"title": "Mine", "body": "x", "readers": []string{"*"}, "updatedAt": a.UpdatedAt}); code != 404 {
		t.Errorf("an admin changes the guide: %d", code)
	}
	if code, _ := h.do("DELETE", path, "admin", nil); code != 404 {
		t.Errorf("an admin deletes the guide: %d", code)
	}
}
