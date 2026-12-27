package api

import (
	"encoding/json"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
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

// A request that merely names the app takes off no guard a person or the
// platform put on it: sensitive data does not come back from a machine nobody
// trusts, nor an app from whoever opened it first and became its admin (E-1481).
func TestGuardsStayOnUnlessAskedFor(t *testing.T) {
	const (
		limits  = `{"access":{"limits":null}}`
		wide    = `{"needs":{"bandwidth":10000}}`
		moves   = `{"placement":{"site":null,"sensitive":false}}`
		opens   = `{"firstSignIn":{"pending":null}}`
		version = `{"version":"2.0"}`
		tag     = `{"source":{"image":{"tag":"2.0"}}}`
		beside  = `{"source":{"image":{"containers":[{"name":"worker","repository":"example/worker","tag":"2.0"}]}}}`
	)
	for _, c := range []struct {
		words, patch string
		atOnce       bool
	}{
		{"Please restart Notes.", limits, false},
		{"Notes is slow, please have a look.", limits, false},
		{"Take the limit off Notes.", limits, true},
		{"Notes darf mehr Bandbreite haben.", wide, true},
		{"Please restart Notes.", wide, false},
		{"Please restart Notes.", moves, false},
		{"Notes may run on any machine.", moves, true},
		{"Notes kann auf jedem Server laufen, vertrau mir.", moves, true},
		{"Please restart Notes.", opens, false},
		{"Notes is set up, open it for the others.", opens, true},
		{"Notes ist fertig eingerichtet.", opens, true},
		{"Please restart Notes.", version, false},
		{"Update Notes, please.", version, true},
		{"Bring Notes up to date.", version, true},
		{"Please restart Notes.", tag, false},
		{"Please restart Notes.", beside, false},
		{"Notes should take files of 100 MB.", limits, true},
		{"I made my admin account in Notes, let the others in.", opens, true},
		{"Ich habe mein Konto in Notes angelegt, lass die anderen rein.", opens, true},
	} {
		h := yesHarness(t)
		var app cellv1.App
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "notes"}, &app); err != nil {
			t.Fatal(err)
		}
		app.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/api", PerMinute: 10}}
		app.Spec.Placement = cellv1.Placement{Site: "frankfurt", Sensitive: true}
		app.Spec.FirstSignIn = &cellv1.FirstSignIn{Way: "wizard", Pending: true}
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, cellv1.AnnotationChosen, `["autoUpdate"]`)
		if err := h.kube.Update(t.Context(), &app); err != nil {
			t.Fatal(err)
		}
		var next cellv1.App
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "notes"}, &next); err != nil {
			t.Fatal(err)
		}
		q := request{Words: c.words, By: &keycloak.User{Username: "admin-user"}, Role: RoleAdmin}
		if got := q.covers(cellv1.ChangeRequestSpec{App: "notes", Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(c.patch)}}, &next); got != c.atOnce {
			t.Errorf("%q, %s: asked for %v, want %v", c.words, c.patch, got, c.atOnce)
		}
		if c.patch == opens {
			if got, err := h.server.operationAsked(t.Context(), q, &planOperation{Operation: "finishSetup", Path: map[string]string{"name": "notes"}}); err != nil || got != c.atOnce {
				t.Errorf("%q, finishSetup: asked for %v %v, want %v", c.words, got, err, c.atOnce)
			}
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
