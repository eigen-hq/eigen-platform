package api

import (
	"encoding/json"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What the platform keeps about a person for them alone goes with their
// account: nobody else may read it, so nobody could ever delete it (GDPR
// Art. 5 and 17), and their keys for apps work on without the account. What
// they shared stays the company's.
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

		// What an agent read for ben alone, one he passed on, and one anybody
		// who runs the IT reads.
		for name, how := range map[string]func(*cellv1.Task){"alone": func(x *cellv1.Task) { x.Status.Private = true }, "open": func(*cellv1.Task) {},
			"passed-on": func(x *cellv1.Task) { x.Status.Private, x.Annotations[shownAnnotation] = true, "admins" }} {
			talk := askOf(name, "ben", "What do I earn?", cellv1.RunSucceeded)
			how(talk)
			if err := h.kube.Create(ctx, talk); err != nil {
				t.Fatal(err)
			}
			if err := mem.Append(ctx, "uid-"+name, 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"What do I earn?"}]}`)}); err != nil {
				t.Fatal(err)
			}
		}

		h.server.Actions = &store.Memory{}
		if err := h.server.setSignIn(ctx, "uid-ben", "bens-refresh-token"); err != nil {
			t.Fatal(err)
		}
		if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.AppKeys},
			Data: map[string][]byte{cell.AppKeyName("notes", "uid-ben"): []byte("{}"), cell.AppKeyName("notes", "uid-anna"): []byte("{}")}}); err != nil {
			t.Fatal(err)
		}

		gone(h)

		if _, there := h.server.Identity.(*fakeIdentity).users["ben"]; there {
			t.Fatalf("%s: the account is still there", how)
		}
		for name, want := range map[string]int{SignIns: 0, cell.AppKeys: 1} {
			var left corev1.Secret
			if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &left); err != nil || len(left.Data) != want {
				t.Errorf("%s: %d entries in %s, want %d (%v)", how, len(left.Data), name, want, err)
			}
		}
		if notes, err := mem.Notes(ctx, []store.Scope{store.PersonScope("uid-ben")}, true); err != nil || len(notes) != 0 {
			t.Errorf("%s: what an agent noted about ben stays: %v %v", how, notes, err)
		}
		mine, err := mem.ContextEntries(ctx, store.ContextQuery{User: "uid-ben", Principals: []string{store.ReadersAll}})
		if err != nil || len(mine) != 1 || mine[0].Title != "How we ship" {
			t.Errorf("%s: knowledge kept: %v %v, want only what ben shared", how, mine, err)
		}
		for name, want := range map[string]int{"alone": 0, "open": 1, "passed-on": 1} {
			err := h.kube.Get(ctx, client.ObjectKey{Name: name}, &cellv1.Task{})
			if n := messagesKept(t, mem, "uid-"+name); n != want || (err == nil) != (want == 1) {
				t.Errorf("%s: %d messages of the conversation %q stay (%v), want %d", how, n, name, err, want)
			}
		}
		if rated, err := mem.Ratings(ctx, "uid-talk"); err != nil || len(rated) != 0 {
			t.Errorf("%s: ben's rating stays with his name: %v %v", how, rated, err)
		}
	}
}
