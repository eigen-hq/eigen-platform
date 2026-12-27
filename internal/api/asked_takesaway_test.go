package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An agent that read a hostile text shuts nobody out and takes nothing away
// on a request that merely names the person or the thing: a word for it is
// needed, or a person says yes first.
func TestNamingAThingIsNoYesToTakingItAway(t *testing.T) {
	path := func(param, value string) map[string]any { return map[string]any{"path": map[string]any{param: value}} }
	const ben, notes = "Put Ben into Sales.", "Please restart Notes."
	for _, c := range []struct {
		op    string
		in    map[string]any
		named string   // says nothing about it
		asked []string // are the yes to it
	}{
		// Their passwords for apps and mail are gone for good with it.
		{"lockUser", path("name", "ben"), ben, []string{"Lock Ben out, please.", "Someone got into Ben's account, block it.", "Sperr Ben bitte sofort."}},
		{"loseDevice", path("id", "pc"), ben, []string{"Ben's laptop was stolen.", "Ben hat seinen Laptop im Zug liegen lassen."}},
		{"endSessions", path("name", "ben"), ben, []string{"Sign Ben out everywhere.", "Melde Ben überall ab."}},
		// What it reported, the company's settings on it and its lock go.
		{"removeDevice", path("id", "pc"), ben, []string{"Take Ben's laptop off the list.", "Nimm Bens Laptop von der Liste.", "Ben's old laptop can go."}},
		// Nobody in the company has the app any more.
		{"removeApp", path("name", "notes"), notes, []string{"Remove Notes.", "Get rid of Notes, please.", "Notes kann weg.", "Bitte Notes deinstallieren."}},
		// Its address and key are entered again to bring it back.
		{"removeChannel", path("name", "ops"), "Please tell ops that Notes restarts.", []string{"Disconnect the channel ops.", "Den Kanal ops bitte abklemmen."}},
	} {
		waits := func(words string) bool {
			h := noFenceHarness(t, "")
			people := h.server.Identity.(*fakeIdentity)
			people.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben", Active: true}
			mem := h.server.Transcripts.(*store.Memory)
			mem.DeviceClock(h.server.now)
			if err := mem.AddDeviceCode(t.Context(), "code", "uid-ben", "ben", h.server.now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, err := mem.JoinDevice(t.Context(), "code", "pc", "host", "key"); err != nil {
				t.Fatal(err)
			}
			if err := h.kube.Create(t.Context(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-channel-ops"}, Data: map[string][]byte{"url": []byte("https://hooks.example/x")}}); err != nil {
				t.Fatal(err)
			}
			h.ask(words)
			code, out := h.do("POST", "/v0/operations/"+c.op, "agent", c.in)
			if code != 200 && code != 202 {
				t.Fatalf("%s on %q: %d %v", c.op, words, code, out)
			}
			return code == 202 && field(out, "approval", "decision") != "Approved"
		}
		if !waits(c.named) {
			t.Errorf("%s runs on %q", c.op, c.named)
		}
		for _, words := range c.asked {
			if waits(words) {
				t.Errorf("%s waits on %q", c.op, words)
			}
		}
	}

	// A guest's list of apps is replaced whole: who is not in it any more lost
	// the app. The mail of a locked sender is deleted, and who is signed in with
	// a replaced password is out.
	g := noFenceHarness(t, "")
	people := g.server.Identity.(*fakeIdentity)
	people.users["gina"] = keycloak.User{UID: "uid-gina", Username: "gina", Name: "Gina", Email: "gina@partner.example", Groups: []string{GroupGuests}, Active: true}
	people.guests = map[string][]string{"gina": {"notes"}}
	apps := func(list string) *planOperation {
		return &planOperation{Operation: "setGuestApps", Path: map[string]string{"name": "gina"}, Body: map[string]json.RawMessage{"apps": json.RawMessage(list)}}
	}
	lock := &planOperation{Operation: "lockMailSender", Path: map[string]string{"address": "gina@partner.example"}}
	password := &planOperation{Operation: "replacePassword", Path: map[string]string{"name": "gina"}}
	for _, c := range []struct {
		p     *planOperation
		words string
		asks  bool
	}{
		{apps(`[]`), "Please have a look at Gina.", false},
		{apps(`[]`), "Take Gina off Notes.", true},
		{apps(`[]`), "Gina soll Notes nicht mehr sehen.", true},
		{apps(`["notes","diary"]`), "Let Gina into Notes and Diary.", true},
		{lock, "Please look at the held mail of gina@partner.example.", false},
		{lock, "Someone hacked gina@partner.example, lock it.", true},
		{apps(`[]`), "Close Notes for Gina.", true},
		{apps(`[]`), "Gina should not open Notes.", true},
		{apps(`[]`), "Stop Gina from opening Notes.", true},
		{apps(`[]`), "Gina cannot open Notes any more, please have a look.", false},
		{lock, "Stop gina@partner.example from sending mail.", true},
		{lock, "Stoppe gina@partner.example, da kommt nur Spam.", true},
		{lock, "gina@partner.example darf nichts mehr verschicken.", true},
		{lock, "Stop holding the mail of gina@partner.example.", false},
		{password, "Gina cannot sign in, give her a new login.", true},
		{password, "Please have a look at Gina.", false},
		{password, "Someone else knows the password of Gina.", true},
		{password, "Ginas Kennwort ist bekannt geworden, bitte mach Gina ein neues.", true},
	} {
		q := request{Words: c.words, By: &keycloak.User{Username: "admin-user"}, Role: RoleAdmin}
		if asks, err := g.server.operationAsked(t.Context(), q, c.p); err != nil || asks != c.asks {
			t.Errorf("%s on %q: %v %v, want %v", c.p.Operation, c.words, asks, err, c.asks)
		}
	}

	// And so for whatever else of the cell can be removed.
	h := noFenceHarness(t, "")
	q := request{Words: "Please have a look at Notes.", By: &keycloak.User{Username: "admin-user"}, Role: RoleAdmin}
	for op := range theOperations(t) {
		if !strings.HasPrefix(op.ID, "remove") || op.NeedsYes != "" || op.Closed != "" {
			continue
		}
		p := &planOperation{Operation: op.ID, Path: map[string]string{}}
		for _, name := range pathName.FindAllStringSubmatch(op.Path, -1) {
			p.Path[name[1]] = "notes"
		}
		if asks, err := h.server.operationAsked(t.Context(), q, p); err != nil || asks {
			t.Errorf("%s runs on %q: %v %v", op.ID, q.Words, asks, err)
		}
	}
}
