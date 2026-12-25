package api

import (
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What the platform keeps about a person for them alone goes with their
// account: nobody else may read it, so nobody could ever delete it (GDPR
// Art. 5 and 17). What they shared stays the company's.
func TestNothingOfAPersonAloneStaysBehind(t *testing.T) {
	for how, gone := range map[string]func(h *harness){
		"deleted at once": func(h *harness) {
			if code, body := h.do("DELETE", "/v0/users/ben?now=true", "admin", nil); code != 200 && code != 204 {
				t.Fatalf("delete: %d %v", code, body)
			}
		},
		"20 days later": func(h *harness) {
			if code, body := h.do("DELETE", "/v0/users/ben", "admin", nil); code != 200 {
				t.Fatalf("remove: %d %v", code, body)
			}
			later := h.server.now().Add(removeAfter + time.Hour)
			h.server.Now = func() time.Time { return later }
			if err := h.server.deleteRemoved(t.Context()); err != nil {
				t.Fatal(err)
			}
		},
	} {
		h := noFenceHarness(t, "")
		mem, ctx := h.server.Transcripts.(*store.Memory), t.Context()
		h.server.Identity.(*fakeIdentity).users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben Falk", Email: "ben@example.com", Active: true}
		add := func(e store.ContextEntry) {
			if _, err := mem.AddContextEntry(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		add(store.ContextEntry{Title: "My salary talk", Body: "alone", Owner: "ben", OwnerID: "uid-ben"})
		add(store.ContextEntry{Title: "How we ship", Body: "for all", Owner: "ben", OwnerID: "uid-ben", Readers: []string{store.ReadersAll}})
		if _, err := mem.AddNote(ctx, store.Note{Scope: store.PersonScope("uid-ben"), Kind: store.KindFact, Text: "Ben is at the doctor on Mondays", WriterKind: store.ByAgent, Writer: opsAccount}); err != nil {
			t.Fatal(err)
		}
		if err := mem.Rate(ctx, store.Rating{Task: "uid-talk", Seq: 1, PersonID: "uid-ben", Person: "ben", Comment: "Wrong about my divorce"}); err != nil {
			t.Fatal(err)
		}

		gone(h)

		if _, there := h.server.Identity.(*fakeIdentity).users["ben"]; there {
			t.Fatalf("%s: the account is still there", how)
		}
		if notes, err := mem.Notes(ctx, []store.Scope{store.PersonScope("uid-ben")}, true); err != nil || len(notes) != 0 {
			t.Errorf("%s: what an agent noted about ben stays: %v %v", how, notes, err)
		}
		mine, err := mem.ContextEntries(ctx, store.ContextQuery{User: "uid-ben", Principals: []string{store.ReadersAll}})
		if err != nil || len(mine) != 1 || mine[0].Title != "How we ship" {
			t.Errorf("%s: knowledge kept: %v %v, want only what ben shared", how, mine, err)
		}
		if rated, err := mem.Ratings(ctx, "uid-talk"); err != nil || len(rated) != 0 {
			t.Errorf("%s: ben's rating stays with his name: %v %v", how, rated, err)
		}
	}
}
