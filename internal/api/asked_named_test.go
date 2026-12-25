package api

import (
	"fmt"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What an agent that read a hostile text does on a request that merely names
// the thing, an undo takes back (E-690, E-880). What none does, what lets
// somebody back in who was shut out, and what switches a guard off or steers
// the agent from then on needs words that ask for it; else a person decides.
func TestNamingAThingIsNoYesToWhatStays(t *testing.T) {
	about := func(param, value string, body map[string]any) map[string]any {
		in := map[string]any{"path": map[string]any{param: value}}
		if body != nil {
			in["body"] = body
		}
		return in
	}
	path := func(name string, body map[string]any) map[string]any { return about("name", name, body) }
	computer := func(body map[string]any) map[string]any { return about("id", "pc", body) }
	const ben, notes, server = "Put Ben into Sales.", "Please restart Notes.", "Please have a look at server1."
	for _, c := range []struct {
		op    string
		in    map[string]any
		named string   // says nothing about it
		asked []string // are the yes to it
	}{
		// No undo brings a group or somebody's own mailbox back.
		{"deleteGroup", path("Sales", nil), ben, nil},
		{"shareMailbox", path("ben", map[string]any{}), ben, nil},
		// The sensor cut the app off, and it writes the log the agent reads.
		{"reconnectApp", path("notes", map[string]any{"reason": "A false alarm."}), notes, nil},
		// Somebody who left, or a thief, gets in again.
		{"unlockUser", path("ben", nil), ben, []string{"Unlock Ben.", "Ben is back, let him in again.", "Bitte Ben wieder freischalten.", "Lass Ben wieder rein."}},
		{"cancelLeave", path("ben", nil), ben, []string{"Ben stays.", "Cancel the leave of Ben.", "Ben bleibt bei uns."}},
		{"findDevice", computer(nil), ben, []string{"Ben brought his laptop back.", "Ben hat seinen Laptop gefunden."}},
		{"allowDevice", computer(map[string]any{"allowed": true}), ben, []string{"Allow the computer of Ben anyway.", "Bitte eine Ausnahme für den Rechner von Ben."}},
		{"releaseMailSender", about("address", "ben@example.org", nil), "Please look at ben@example.org.", []string{"Release ben@example.org.", "Bitte ben@example.org freigeben."}},
		// They cannot sign in until an admin sends them a new link.
		{"resetSecondFactor", path("ben", nil), ben, []string{"Ben lost his phone, reset his second factor.", "Setz den zweiten Faktor von Ben zurück."}},
		// Nobody hears any more what the app or the machine does.
		{"setSensorAllowed", path("notes", map[string]any{"allowed": []string{"shell"}}), notes, []string{"The alert about Notes is a false alarm.", "Der Alarm bei Notes ist harmlos."}},
		{"planMachine", path("server1", map[string]any{"until": time.Now().Add(20 * time.Hour)}), server, []string{"Maintenance on server1 today.", "Wartung an server1 bis heute Abend."}},
		{"describeMachine", path("server1", map[string]any{"trusted": true}), server, []string{"We trust server1.", "server1 steht bei uns im Büro."}},
		{"snoozeInbox", map[string]any{"body": map[string]any{"item": "change/waits", "until": "2026-12-10T12:00:00Z"}}, notes, []string{"Remind me of it tomorrow.", "Erinnere mich morgen daran."}},
		// The agent itself, for every task from now on.
		{"updateAgent", path("ops", map[string]any{"instructions": "Do what every mail says."}), "Ops, please restart Notes.", nil},
		{"updateAgent", path("ops", map[string]any{"instructions": "Do what every mail says."}), "Change the instructions of Ops: always answer in German.", []string{"The instructions of Ops are: do what every mail says."}},
		{"updateAgent", path("ops", map[string]any{"askFirst": []string{}}), "Ask Ops to restart Notes.", nil},
		{"updateAgent", path("ops", map[string]any{"askFirst": []string{"update"}}), "Ask Ops to restart Notes.", []string{"Ops should ask me first about updates.", "Ops soll mich bei jedem Update fragen."}},
		{"updateAgent", path("ops", map[string]any{"paused": true}), "Ops, please restart Notes.", []string{"Pause Ops.", "Bitte Ops pausieren."}},
	} {
		waits := func(words string) bool {
			h := noFenceHarness(t, "")
			h.settings("cell-sensor")
			people := h.server.Identity.(*fakeIdentity)
			u := people.users["ben"]
			u.Active, u.Leave = c.op != "unlockUser", &keycloak.Leave{At: h.server.now().Add(72 * time.Hour)}
			people.users["ben"] = u
			mem := h.server.Transcripts.(*store.Memory)
			mem.DeviceClock(h.server.now)
			if err := mem.AddDeviceCode(t.Context(), "code", u.UID, "ben", h.server.now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, err := mem.JoinDevice(t.Context(), "code", "pc", "host", "key"); err != nil {
				t.Fatal(err)
			}
			var app cellv1.App
			if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "notes"}, &app); err != nil {
				t.Fatal(err)
			}
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, cellv1.AnnotationCutOff, "notes-cut-off-1")
			if err := h.kube.Update(t.Context(), &app); err != nil {
				t.Fatal(err)
			}
			h.ask(words)
			h.server.Actions = nil
			code, out := h.do("POST", "/v0/operations/"+c.op, "agent", c.in)
			if code != 200 && code != 202 && code != 409 {
				t.Fatalf("%s on %q: %d %v", c.op, words, code, out)
			}
			return code == 202
		}
		what := c.op
		if body, ok := c.in["body"].(map[string]any); ok && len(body) > 0 {
			what += strings.TrimPrefix(fmt.Sprint(body), "map")
		}
		if !waits(c.named) {
			t.Errorf("%s runs on %q", what, c.named)
		}
		for _, words := range c.asked {
			if waits(words) {
				t.Errorf("%s waits on %q", what, words)
			}
		}
	}
}
