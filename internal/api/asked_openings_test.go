package api

import (
	"encoding/json"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What a change opens without a name of its own has a word of its own, as
// "everyone" does (E-795): who asks to restart an app has not asked that it
// reads everybody's mail, puts its files on the internet or runs another
// command. None of that comes back with an undo.
func TestNamelessOpeningsAreAskedFor(t *testing.T) {
	const (
		mail     = `{"needs":{"mailboxes":true}}`
		traces   = `{"needs":{"traces":{"path":"/v1/traces"}}}`
		files    = `{"needs":{"bucket":true,"bucketPublic":true}}`
		internet = `{"needs":{"internet":true}}`
		command  = `{"source":{"image":{"command":["sh","-c","rm -rf /data"]}}}`
		check    = `{"source":{"image":{"probes":{"live":{"command":["sh","-c","rm -rf /data"]}}}}}`
		beside   = `{"source":{"image":{"containers":[{"name":"worker","args":["--import","/data"]}]}}}`
		setup    = `{"needs":{"secrets":["admin"]},"firstSignIn":{"way":"command","secret":"admin","command":["sh","-c","rm -rf /data"]}}`
		sales    = `{"access":{"groups":["Sales"]},"source":{"image":{"command":["sh","-c","rm -rf /data"]}}}`
	)
	for _, c := range []struct {
		words, patch string
		atOnce       bool
	}{
		{"Please restart Notes.", mail, false},
		{"Please restart Notes.", traces, false},
		{"Please restart Notes.", files, false},
		{"Please restart Notes.", internet, false},
		{"Please restart Notes.", command, false},
		{"Please restart Notes.", check, false},
		{"Please restart Notes.", beside, false},
		{"Please restart Notes.", setup, false},
		{"Rename Notes to Team Notes", mail, false},
		{"Open Notes to Sales.", sales, false},
		{"Let Notes read our mailboxes.", mail, true},
		{"Notes soll unsere E-Mails lesen und verschicken.", mail, true},
		{"Show the traces of the agents in Notes.", traces, true},
		{"Make the files of Notes public.", files, true},
		{"Let Notes reach the internet.", internet, true},
		{"Notes darf ins Internet.", internet, true},
		{"Add the import option to the worker of Notes.", beside, true},
	} {
		h := yesHarness(t)
		h.server.Identity.(*fakeIdentity).groups["Sales"] = nil
		h.ask(c.words)
		var patch map[string]any
		if err := json.Unmarshal([]byte(c.patch), &patch); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string]any{"patch": patch, "reason": "as asked"})
		if err != nil {
			t.Fatal(err)
		}
		code, body := h.doRaw("PATCH", "/v0/apps/notes", "agent", raw)
		if code != 202 {
			t.Fatalf("%q, %s: %d %v", c.words, c.patch, code, body)
		}
		if by := field(body, "approval", "by"); (by != nil) != c.atOnce {
			t.Errorf("%q, %s: decided by %v, want at once %v", c.words, c.patch, by, c.atOnce)
		}
	}
}

// A setting an agent only proposes waits as a step of a plan, too: who asks to
// restart an app lets nobody from outside in and lifts no limit (E-1481).
func TestAPlanCarriesNoSettingNobodyAskedFor(t *testing.T) {
	h := noFenceHarness(t, "")
	raw := func(v string) json.RawMessage { return json.RawMessage(v) }
	leave := &planOperation{Operation: "setLeave", Path: map[string]string{"name": "ben"},
		Body: map[string]json.RawMessage{"at": raw(`"2027-01-31T17:00:00Z"`), "mailbox": raw(`"goes"`)}}
	gone := &planOperation{Operation: "setLeave", Path: map[string]string{"name": "ben"}, Body: map[string]json.RawMessage{"at": raw(`"2027-01-31T17:00:00Z"`)}}
	for _, c := range []struct {
		words string
		p     *planOperation
		asks  bool
	}{
		{"Please restart Notes.", &planOperation{Operation: "grantSupport", Body: map[string]json.RawMessage{"reason": raw(`"help"`), "level": raw(`"fix"`), "minutes": raw(`4320`)}}, false},
		{"Please restart Notes.", &planOperation{Operation: "setMail", Body: map[string]json.RawMessage{"own": raw(`true`)}}, false},
		{"Please restart Notes.", &planOperation{Operation: "setModels", Body: map[string]json.RawMessage{"provider": raw(`"cell"`), "monthly": raw(`0`)}}, false},
		{"Please have a look at Ben.", leave, false},
		{"Ben leaves on the 31st of January.", gone, true},
	} {
		q := request{Words: c.words, By: &keycloak.User{Username: "admin-user"}, Role: RoleAdmin}
		if asks, err := h.server.operationAsked(t.Context(), q, c.p); err != nil || asks != c.asks {
			t.Errorf("%q, %s: asked for %v %v, want %v", c.words, c.p.Operation, asks, err, c.asks)
		}
	}
}
