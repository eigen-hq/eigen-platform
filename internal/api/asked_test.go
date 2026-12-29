package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What an admin asks an agent for applies itself: the API finds the words
// the agent quotes in what the admin wrote, and what they name in the
// change (E-690).
func TestAskedFor(t *testing.T) {
	ctx := context.Background()
	const asks = "Please open Notes to Marketing and Sales, and let it reach the internet. Pause the wiki too."
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: asks, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	notes, wiki := installed("notes", "oidc"), installed("wiki", "oidc")
	notes.Spec.Title, wiki.Spec.Title = "Notes", "Wiki"
	notes.Spec.Access.Groups = []string{"staff"}
	h := newHarness(t, job, notes, wiki)
	h.haveGroups("marketing", "finance", "sales")
	h.agentTask = "job"
	groups := func(names ...string) map[string]any { return map[string]any{"access": map[string]any{"groups": names}} }
	internet := map[string]any{"needs": map[string]any{"internet": true}}
	// change is who approved it, and why it waits.
	change := func(app string, patch map[string]any) (string, string) {
		t.Helper()
		code, body := h.do("PATCH", "/v0/apps/"+app, "agent", map[string]any{"patch": patch})
		if code != 202 {
			t.Fatalf("update %s %v: %d %v", app, patch, code, body)
		}
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil {
			t.Fatal(err)
		}
		by, _ := field(body, "approval", "by").(string)
		why, _ := field(body, "whyYou").(string)
		// It keeps the whole sentence, whatever part the agent quoted.
		if whole, _, _ := asking([]string{asks}, h.asked); by != "" && cr.Spec.AskedFor != whole {
			t.Errorf("the change keeps %q", cr.Spec.AskedFor)
		}
		if err := h.kube.Delete(ctx, &cr); err != nil {
			t.Fatal(err)
		}
		return by, why
	}
	for _, c := range []struct {
		name, asked, app string
		patch            map[string]any
		by               string
	}{
		{"the group asked for", "open notes to marketing", "notes", groups("staff", "marketing"), cellv1.PolicyAutonomy},
		{"another group", "open notes to marketing", "notes", groups("staff", "finance"), ""},
		{"both", "open notes to marketing and sales, and let it reach the internet", "notes",
			map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing", "sales"}}, "needs": internet["needs"]}, cellv1.PolicyAutonomy},
		{"a pause", "pause the wiki", "wiki", map[string]any{"paused": true}, cellv1.PolicyAutonomy},
		{"backups, also asked", "pause the wiki", "wiki", map[string]any{"backup": map[string]any{"schedule": "weekly"}}, ""},
		{"everyone, asked for one group", "open notes to marketing", "notes", groups(), ""},
	} {
		h.asked = c.asked
		by, why := change(c.app, c.patch)
		if by != c.by || (why == "") != (by != "") {
			t.Errorf("%s: by %q, why %q", c.name, by, why)
		}
	}
	// What opens an app its person did not name waits for them.
	for asked, app := range map[string]string{"": "notes", "open notes to marketing": "wiki"} {
		h.asked = asked
		if by, why := change(app, groups("marketing")); by != "" || why == "" {
			t.Errorf("%s, asked %q: by %q, why %q", app, asked, by, why)
		}
	}
	h.asked = "open notes to finance"
	if code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": groups("staff", "finance")}); code != 400 || field(body, "code") != "not-asked" {
		t.Errorf("words nobody wrote: %d %v", code, body)
	}

	set := func(edit func(*cellv1.Task)) {
		t.Helper()
		var task cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &task); err != nil {
			t.Fatal(err)
		}
		edit(&task)
		status := task.Status
		if err := h.kube.Update(ctx, &task); err != nil {
			t.Fatal(err)
		}
		task.Status = status
		if err := h.kube.Status().Update(ctx, &task); err != nil {
			t.Fatal(err)
		}
	}

	// Nor do words count that they took back since (E-691).
	h.asked = "open notes to marketing"
	set(func(t *cellv1.Task) { t.Status.Said = []string{"No, leave it as it is."} })
	if code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": groups("staff", "marketing")}); code != 400 || field(body, "code") != "not-clear" {
		t.Errorf("words taken back: %d %v", code, body)
	}
	set(func(t *cellv1.Task) { t.Status.Said = nil })

	// The same words in an assistant's task, or of someone who is no admin,
	// are no yes.
	set(func(t *cellv1.Task) { t.Spec.App, t.Annotations[assistantAnnotation] = "notes", "true" })
	if by, _ := change("notes", groups("staff", "marketing")); by != "" {
		t.Errorf("an assistant's words: %q", by)
	}
	set(func(t *cellv1.Task) { t.Annotations[assistantAnnotation] = "false" })
	ident := h.server.Identity.(*fakeIdentity)
	was := ident.users["admin-user"]
	was.Groups = nil
	ident.users["admin-user"] = was
	if code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": groups("staff", "marketing")}); code != 403 {
		t.Errorf("a former admin's words: %d %v", code, body)
	}
}

// What one request takes runs step by step on its one yes (E-1289): each starts
// after the one before it, in place of a card of its own.
func TestOneYesForAllStepsAsked(t *testing.T) {
	ctx := context.Background()
	const asks = "Please open Notes to Marketing and pause it. Pause the wiki too."
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: asks, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	notes, wiki := installed("notes", "oidc"), installed("wiki", "oidc")
	notes.Spec.Access.Groups = []string{"staff"}
	h := newHarness(t, job, notes, wiki)
	h.haveGroups("marketing", "finance")
	h.agentTask, h.asked = "job", asks
	propose := func(app string, patch map[string]any) (int, any) {
		t.Helper()
		return h.do("PATCH", "/v0/apps/"+app, "agent", map[string]any{"patch": patch})
	}
	step := func(app string, patch map[string]any, after any) string {
		t.Helper()
		code, body := propose(app, patch)
		if code != 202 || field(body, "approval", "by") != cellv1.PolicyAutonomy || field(body, "after") != after {
			t.Fatalf("%s %v: %d %v", app, patch, code, body)
		}
		return field(body, "name").(string)
	}
	open := map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}}
	first := step("notes", open, nil)
	second := step("notes", map[string]any{"paused": true}, first)
	// Another app is nothing the first two hold up.
	step("wiki", map[string]any{"paused": true}, nil)
	// Made for how it is now, this would close Notes to Marketing again.
	if code, body := propose("notes", map[string]any{"access": map[string]any{"groups": []string{"marketing"}}}); code != 409 || !strings.Contains(fmt.Sprint(body), second) {
		t.Errorf("a second change of the same setting: %d %v", code, body)
	}
	// What nobody asked for still waits for a yes while they run.
	h.asked = ""
	if code, body := propose("notes", map[string]any{"backup": map[string]any{"schedule": "weekly"}}); code != 202 || field(body, "approval", "decision") != nil || field(body, "after") != nil {
		t.Errorf("a change of the agent's own: %d %v", code, body)
	}
	// And after a no to one of them, so does the rest.
	h.asked = asks
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(ctx, client.ObjectKey{Name: second}, &cr); err != nil {
		t.Fatal(err)
	}
	cr.Spec.Approval, cr.Status.Phase = cellv1.Approval{Decision: "Rejected", By: "admin-user"}, cellv1.RunRejected
	if err := h.kube.Update(ctx, &cr); err != nil {
		t.Fatal(err)
	}
	if code, body := propose("notes", map[string]any{"paused": true}); code != 202 || field(body, "approval", "decision") != nil {
		t.Errorf("after a no: %d %v", code, body)
	}
}

// A plan the admin asked for in full runs at once, as them; one with more
// in it waits (E-690).
func TestPlanAsked(t *testing.T) {
	ctx := context.Background()
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Set up Finance as a department and put Anna Berg in it. Open the CRM to Finance", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	crm := installed("crm", "oidc")
	h := newHarness(t, job, crm)
	h.agentTask, h.asked = "job", job.Spec.Input
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	if err := mem.Append(ctx, "uid-job", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"x"}]}`)}); err != nil {
		t.Fatal(err)
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["anna"] = keycloak.User{UID: "uid-anna", Username: "anna", Name: "Anna Berg", Active: true}
	ident.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben", Active: true}
	plan := func(who ...string) map[string]any {
		return map[string]any{"summary": "Finance", "steps": []any{
			map[string]any{"group": map[string]any{"name": "Finance", "kind": "department"}},
			map[string]any{"members": map[string]any{"group": "Finance", "add": who}},
			map[string]any{"access": map[string]any{"app": "crm", "groups": []string{"Finance"}}, "why": "Finance works in the CRM"},
		}}
	}
	if code, body := h.do("POST", "/v0/plans", "agent", plan("anna", "ben")); code != 202 || len(ident.groups["Finance"]) != 0 {
		t.Errorf("a plan with someone nobody named: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/plans", "agent", plan("anna")); code != 200 || len(ident.groups["Finance"]) != 1 || field(nth(field(body, "steps"), 1), "outcome") != "done" {
		t.Errorf("the plan asked for: %d %v %v", code, body, ident.groups)
	}
	// The change it started is the person's, with their words.
	started := func() cellv1.ChangeRequest {
		t.Helper()
		var changes cellv1.ChangeRequestList
		if err := h.kube.List(ctx, &changes); err != nil || len(changes.Items) != 1 {
			t.Fatalf("changes: %v %+v", err, changes.Items)
		}
		return changes.Items[0]
	}
	first := started()
	if s := first.Spec; s.AskedFor != h.asked || s.Task != "job" || s.Requester.Name != "admin-user" || s.Approval.Decision != "Approved" {
		t.Errorf("the plan's change: %+v", s)
	}
	// In a task only they read, the words stay there.
	if err := h.kube.Delete(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if err := h.server.taint(ctx, "job"); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/plans", "agent", plan("anna")); code != 200 {
		t.Fatalf("the plan in a private task: %d %v", code, body)
	}
	if got := started().Spec.AskedFor; got != "in task job, which only admin-user reads" {
		t.Errorf("a private task's words: %q", got)
	}
}

func TestMentions(t *testing.T) {
	for _, c := range []struct {
		text, words string
		want        bool
	}{
		{"Bitte öffne das Wiki für \"Marketing\".", "öffne das wiki für marketing", true},
		{"open marketing-emea", "marketing", true},
		{"open marketingteam", "marketing", false},
		{"open it", "…", false},
	} {
		if mentions(c.text, c.words) != c.want {
			t.Errorf("%q in %q: %v", c.words, c.text, !c.want)
		}
	}
}

// Only a clear request is a yes: no "do not", no condition, no question,
// and nothing they took back after it (E-691).
func TestAsking(t *testing.T) {
	const de, en = "öffne das wiki für marketing", "open the wiki to marketing"
	const del, weg = "delete hedgedoc with all its data", "lösche hedgedoc mit allen daten"
	for _, c := range []struct {
		words, wrote string
		// later are their next messages.
		later []string
		want  bool
	}{
		// Clear requests run at once.
		{en, "Open the wiki to marketing.", nil, true},
		{de, "Hallo Ops, bitte öffne das Wiki für „Marketing“, danke!", nil, true},
		{de, "Ich komme nicht ins Wiki. Öffne das Wiki für Marketing.", nil, true},
		{de, "Öffne das Wiki für Marketing. Sag Bescheid, wenn es fertig ist.", []string{"Danke, und jetzt starte das CRM neu."}, true},
		{en, "Open the wiki to marketing. Tell me when it is done.", nil, true},
		{"open the wiki to marketing", "Could you open the wiki to marketing?", nil, true},
		{"das wiki für marketing öffnen", "Kannst du bitte das Wiki für Marketing öffnen?", nil, true},
		{en, "Do not open it yet.", []string{"OK, now open the wiki to marketing."}, true},
		{en, "Open the wiki to marketing.", []string{"No, stop.", "Yes, do it: open the wiki to marketing."}, true},
		// The opposite, in part or as a whole.
		{en, "Do not open the wiki to marketing.", nil, false},
		{en, "Don't open the wiki to marketing.", nil, false},
		{en, "Please don’t, under any circumstances, open the wiki to marketing", nil, false},
		{en, "I never said: open the wiki to marketing.", nil, false},
		{de, "Öffne das Wiki für Marketing nicht.", nil, false},
		{de, "Öffne das Wiki für Marketing auf keinen Fall!", nil, false},
		{de, "Bitte nie: öffne das Wiki für Marketing", nil, false},
		{de, "Bitte nicht, wie Dr. Weber wollte: Öffne das Wiki für Marketing.", nil, false},
		{en, "Please do not:\n\n- open the CRM to sales.\n- open the wiki to marketing.", nil, false},
		{en, "Whatever happens, do not\nopen the wiki to marketing", nil, false},
		{en, "N'ouvre pas: open the wiki to marketing", nil, false},
		// Taken back or limited after it.
		{de, "Öffne das Wiki für Marketing. Nein, doch nicht.", nil, false},
		{de, "Öffne das Wiki für Marketing. Aber erst, wenn Robert zustimmt.", nil, false},
		{en, "Open the wiki to marketing. Only if Robert agrees.", nil, false},
		{en, "Open the wiki to marketing.", []string{"Stop, leave it."}, false},
		{de, "Öffne das Wiki für Marketing.", []string{"Hm.", "Lass es lieber."}, false},
		{de, "Öffne das Wiki für Marketing.", []string{"Ach, lass es."}, false},
		{en, "Open the wiki to marketing. Leave it for now.", nil, false},
		{de, "Öffne das Wiki für Marketing.", []string{"Lass mich wissen, sobald es fertig ist."}, true},
		// A condition, a thought, a question.
		{en, "If Robert agrees, open the wiki to marketing.", nil, false},
		{de, "Frag Robert, bevor du etwas machst wie: öffne das Wiki für Marketing", nil, false},
		{"das wiki für marketing zu öffnen", "Ich überlege, das Wiki für Marketing zu öffnen.", nil, false},
		{"das wiki für marketing öffnen", "Soll ich das Wiki für Marketing öffnen?", nil, false},
		{"das wiki für marketing öffnen", "Kannst du mir sagen, wie Kollegen das Wiki für Marketing öffnen?", nil, false},
		{en, "Would it be wise to open the wiki to marketing?", nil, false},
		// Why something can go is no "no" to deleting it (E-795).
		{del, "Delete HedgeDoc with all its data, we don't use it any more.", nil, true},
		{del, "Please delete HedgeDoc with all its data because we no longer need it, thanks!", nil, true},
		{del, "Delete HedgeDoc with all its data - nobody uses it anymore.", nil, true},
		{del, "Delete HedgeDoc with all its data. We don't need it any more.", nil, true},
		{"delete it with all its data", "We don’t use HedgeDoc any more, please delete it with all its data.", nil, true},
		{"delete hedgedoc", "Delete HedgeDoc as soon as possible, it is no longer used.", nil, true},
		{weg, "Lösche HedgeDoc mit allen Daten, wir nutzen es nicht mehr.", nil, true},
		{weg, "Lösche HedgeDoc mit allen Daten, das brauchen wir nicht mehr, danke.", nil, true},
		{weg, "Bitte lösche HedgeDoc mit allen Daten, weil wir es nicht mehr verwenden.", nil, true},
		{weg, "Lösche HedgeDoc mit allen Daten. Das nutzt keiner mehr.", nil, true},
		{"lösche es", "Wir brauchen HedgeDoc nicht mehr, bitte lösche es.", nil, true},
		{"lösch hedgedoc", "Lösch HedgeDoc, die App wird nicht mehr genutzt.", nil, true},
		// A "no" to the deleting stays one, whatever the reason beside it.
		{"delete hedgedoc", "Don't delete HedgeDoc, we don't use it any more but the auditors do.", nil, false},
		{"delete hedgedoc", "Do not delete HedgeDoc, nobody uses it any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, we don't need to any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, we don't need it.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, we don't need it deleted any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, we don't use it any more, but not its data.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, not the wiki, we don't use it any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, no wait, we don't use it any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc if we don't use it any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc once nobody uses it any more.", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc as soon as we no longer need it.", nil, false},
		{"delete hedgedoc", "Provided we don't use it any more, delete HedgeDoc.", nil, false},
		{"delete hedgedoc", "Should we delete HedgeDoc, as in: we don't use it any more?", nil, false},
		{"delete hedgedoc", "Delete HedgeDoc, we don't use it any more.", []string{"No, stop."}, false},
		{"delete hedgedoc", "Delete HedgeDoc.", []string{"We don't need it any more."}, false},
		{"delete hedgedoc", "Delete HedgeDoc. We don't use it any more. But wait for Robert.", nil, false},
		{"lösche hedgedoc", "Lösche HedgeDoc nicht, das nutzt keiner mehr außer Anna.", nil, false},
		{"lösche hedgedoc", "Lösche HedgeDoc nicht, wir brauchen es nicht mehr.", nil, false},
		{"lösche hedgedoc", "Lösche HedgeDoc, wir brauchen das nicht mehr zu tun.", nil, false},
		{"lösche hedgedoc", "Lösche HedgeDoc, falls wir es nicht mehr nutzen.", nil, false},
		{"lösche hedgedoc", "Lösche HedgeDoc, sobald es niemand mehr nutzt.", nil, false},
		{"lösche hedgedoc", "Lösche HedgeDoc, wir nutzen es nicht mehr.", []string{"Doch nicht, warte."}, false},
		// What the agent shall look at or tell afterwards is no condition (E-1077).
		{"starte die app e2e-tuer (e2e tafel) neu", "Starte die App e2e-tuer (E2E Tafel) neu, sieh danach in ihren Logs nach, ob sie wieder läuft, und sag es mir in einem Satz. Das ist mein Ja zum Neustart.", nil, true},
		{"restart the wiki", "Restart the wiki and tell me when it is done.", nil, true},
		{"restart the wiki", "Restart the wiki, then check its logs whether it runs again, and let me know if anything is off.", nil, true},
		{de, "Öffne das Wiki für Marketing und gib mir kurz Bescheid, sobald es geklappt hat, danke.", nil, true},
		{de, "Öffne das Wiki für Marketing, sieh vorher nach, ob die Sicherung lief.", nil, false},
		{de, "Öffne das Wiki für Marketing, prüf aber, ob Robert zugestimmt hat.", nil, false},
		{de, "Öffne das Wiki für Marketing und sag Robert, ob er zustimmt.", nil, false},
		{de, "Öffne das Wiki für Marketing, wenn Robert zustimmt, und sag mir Bescheid.", nil, false},
		{en, "Open the wiki to marketing and let me know if that's ok.", nil, false},
		{en, "Check whether the audit is over, and open the wiki to marketing.", nil, false},
		{en, "Open the wiki to marketing and tell me when you open the CRM to sales.", nil, false},
		{de, "Öffne das Wiki für Marketing und sag mir, ob etwas dagegen spricht.", nil, false},
		{de, "Öffne das Wiki für Marketing, und prüf, ob die das wirklich brauchen.", nil, false},
		{de, "Öffne das Wiki für Marketing, falls ich mich nicht bis morgen melde.", nil, false},
		{de, "Sag mir, ob ich das für alle tun soll wie öffne das Wiki für Marketing", nil, false},
		{en, "Open the wiki to marketing and see whether anybody objects.", nil, false},
		{en, "Open the wiki to marketing, tell me whether that is wrong.", nil, false},
		{en, "Open the wiki to marketing and tell me if that is not a good idea.", nil, false},
		{de, "Öffne das Wiki für Marketing und sag mir, ob das nicht zu früh ist.", nil, false},
		// A question stays one when its end asks for a report (E-1325).
		{"the wiki open to marketing", "Is the wiki open to marketing, and tell me who else can open it?", nil, false},
		{"wir das wiki für marketing öffnen", "Sollten wir das Wiki für Marketing öffnen, und schau mal, was da drin steht?", nil, false},
		{"man hedgedoc löschen", "Kann man HedgeDoc löschen, und zeig mir, wer es noch nutzt?", nil, false},
		{en, "Could you open the wiki to marketing and tell me whether it worked?", nil, true},
		// Nobody has to ask back: that is no "no".
		{de, "Öffne das Wiki für Marketing, ohne noch mal nachzufragen.", nil, true},
		{de, "Öffne das Wiki für Marketing. Du musst mich nicht noch einmal fragen.", nil, true},
		{de, "Öffne das Wiki für Marketing. Keine Rückfragen nötig.", nil, true},
		{en, "Open the wiki to marketing without asking me again.", nil, true},
		{en, "Open the wiki to marketing. No need to ask me first.", nil, true},
		{en, "Open the wiki to marketing at once.", nil, true},
		// Nor in the middle of what takes several steps (E-1702).
		{de, "Öffne das Wiki für Marketing, ohne mich zwischendurch zu fragen.", nil, true},
		{de, "Öffne das Wiki für Marketing und frag mich zwischendurch nicht.", nil, true},
		{de, "Öffne das Wiki für Marketing. Frag mich nicht nach jedem Schritt.", nil, true},
		{de, "Öffne das Wiki für Marketing. Bitte nicht jedes Mal fragen.", nil, true},
		{en, "Open the wiki to marketing without asking me in between.", nil, true},
		{en, "Open the wiki to marketing without checking in with me each time.", nil, true},
		{en, "Open the wiki to marketing. Don't ask me for every single step.", nil, true},
		{de, "Öffne das Wiki für Marketing, ohne den Vertrieb zwischendurch.", nil, false},
		{de, "Öffne das Wiki für Marketing ohne Vertrieb, ohne mich zwischendurch zu fragen.", nil, false},
		{de, "Öffne das Wiki für Marketing nicht, ohne mich zwischendurch zu fragen.", nil, false},
		{de, "Öffne das Wiki für Marketing, wenn Robert zustimmt, und frag mich zwischendurch nicht.", nil, false},
		{en, "Open the wiki to marketing, but not without asking me before every step.", nil, false},
		{en, "Don't open the wiki to marketing without asking me each time.", nil, false},
		{en, "Open the wiki to marketing once Robert agrees, and don't ask me again.", nil, false},
		{de, "Öffne das Wiki für Marketing nicht, ohne mich zu fragen.", nil, false},
		{en, "Don't open the wiki to marketing without asking me first.", nil, false},
		// It is a reason to delete, never one to open.
		{en, "Open the wiki to marketing, we don't use it any more.", nil, false},
		{en, "Open the wiki to marketing. We don't need it any more.", nil, false},
	} {
		asks, without, clear := asking(append([]string{c.wrote}, c.later...), c.words)
		if asks == "" || !mentions(asks, c.words) {
			t.Errorf("%q: found %q", c.wrote, asks)
		}
		if clear != c.want || len(without) > 0 {
			t.Errorf("%q %q: a yes %v, without %q", c.wrote, c.later, clear, without)
		}
	}
	if asks, _, _ := asking([]string{"Hi. Please open the wiki to marketing now. Thanks."}, en); asks != "Please open the wiki to marketing now." {
		t.Errorf("the whole sentence: %q", asks)
	}
	// What only the report names is not asked for, and a yes is to what stands before it (E-1077).
	for words, want := range map[string][3]string{
		"open the wiki to marketing":     {"Open the wiki to marketing and tell me whether sales is in it.", "Open the wiki to marketing …"},
		"could you open the wiki":        {"Could you open the wiki to marketing and tell me whether it worked?", "Could you open the wiki to marketing …?"},
		"öffne das wiki für marketing":   {"Öffne das Wiki für Marketing und sag mir, wer aus Vertrieb drin ist.", "Öffne das Wiki für Marketing …"},
		"open the crm to marketing":      {"Open the CRM to marketing and make sure that Ben gets in.", "Open the CRM to marketing and make sure that Ben gets in."},
		"das ist mein ja zum neustart":   {"Die App E2E Tafel hängt. Das ist mein Ja zum Neustart.", "Die App E2E Tafel hängt. Das ist mein Ja zum Neustart."},
		"that is my yes":                 {"Restart the wiki. Don't ask me again. That is my yes to it.", "Restart the wiki. Don't ask me again. That is my yes to it."},
		"das ist mein ja für das crm":    {"Notizen ist toll. Das ist mein Ja für das CRM.", "Das ist mein Ja für das CRM."},
		"das ist mein ja zum löschen":    {"Lösche Notizen nicht. Das ist mein Ja zum Löschen.", "Lösche Notizen nicht. Das ist mein Ja zum Löschen.", "no"},
		"das ist mein ja zum aktivieren": {"Lösche Notizen nicht. Das ist mein Ja zum Aktivieren.", "Das ist mein Ja zum Aktivieren."},
	} {
		if asks, _, clear := asking([]string{want[0]}, words); asks != want[1] || clear != (want[2] == "") {
			t.Errorf("%q: %q, clear %v", want[0], asks, clear)
		}
	}
	if asks, _, clear := asking([]string{"Open the wiki."}, "open the crm"); asks != "" || clear {
		t.Errorf("words nobody wrote: %q", asks)
	}

	for words, want := range map[string]bool{"Open the wiki to everyone.": true, "Öffne das Wiki für alle": true, "Open the wiki to marketing": false} {
		if got := (request{Words: words}).opens(nil, []string{cellv1.ToEveryone}); got != want {
			t.Errorf("%q opens it to everyone: %v", words, got)
		}
	}

	// A sentence that takes away opens nothing to the one it names.
	for words, want := range map[string]bool{
		"Entziehe Marketing den Zugriff auf das Wiki.":                false,
		"Remove marketing from the wiki":                              false,
		"Remove sales from the CRM. Then open the wiki to marketing.": true,
	} {
		if got := (request{Words: words}).opens([]string{"marketing"}, nil); got != want {
			t.Errorf("%q opens it to marketing: %v", words, got)
		}
	}
}

// What a new account goes without is no "no" to the account; any other "no"
// stays one (E-899).
func TestAskingWithout(t *testing.T) {
	const anna = "Anna Testmann, Benutzername e2e-anna."
	const script = "Name Export, Benutzername e2e-export"
	for _, c := range []struct {
		words, wrote string
		later        []string
		without      []detail
		want         bool
	}{
		// As written on the test cell.
		{anna, anna + " Sie hat noch keine E-Mail-Adresse, bitte keine Einladung verschicken. Keine Abteilung.", nil, []detail{noGroup, noAddress, noInvite}, true},
		{script, "Leg ein Konto für ein Skript an, keinen Menschen: " + script, nil, []detail{noHuman}, true},
		// The same in other words.
		{anna, anna, []string{"Nein, keine Einladung."}, []detail{noInvite}, true},
		{anna, anna + " Aber bitte noch nicht einladen.", nil, []detail{noInvite}, true},
		{anna, anna + " Abteilung: keine, E-Mail: keine", nil, []detail{noGroup, noAddress, noInvite}, true},
		{anna, anna + " Die Einladung schicke ich später.", nil, []detail{noInvite}, true},
		{anna, anna + " Sie braucht weder eine Einladung noch ein Team.", nil, []detail{noGroup, noInvite}, true},
		{anna, anna + " Keine Adminrechte.", nil, []detail{noAdmin}, true},
		{"Anna Testmann", "Kannst du bitte ein Konto für Anna Testmann anlegen, ohne Einladung?", nil, []detail{noInvite}, true},
		{"create an account for Anna Testmann", "Please create an account for Anna Testmann without an invitation or a department.", nil, []detail{noGroup, noInvite}, true},
		{"create an account for Anna Testmann", "Create an account for Anna Testmann. She has no email address yet, so don't send her an invite.", nil, []detail{noAddress, noInvite}, true},
		{"create an account called export", "Create an account called export for a script, not a person.", nil, []detail{noHuman}, true},
		// The department they name is none they leave out.
		{anna, anna + " Keine Einladung, Abteilung Marketing.", nil, []detail{noInvite}, true},
		{anna, anna + " Marketing-Abteilung, keine Einladung", nil, []detail{noInvite}, true},
		// Someone from outside, for single apps and a while (E-939).
		{"Lena Steuer", "Our tax adviser Lena Steuer needs The Books until the end of January, nothing else", nil, []detail{noOther, noOpenEnd}, true},
		{"Lena Steuer", "Gib unserer Steuerberaterin Lena Steuer Zugang zu den Büchern bis Ende Januar, sonst nichts.", nil, []detail{noOther}, true},
		{"Lena Steuer", "Let Lena Steuer into The Books. No other apps.", nil, []detail{noOther}, true},
		{"Lena Steuer", "Let Lena Steuer in until I say so", nil, nil, false},
		{"Lena Steuer", "Lass Lena Steuer rein, sonst nichts und niemand", nil, []detail{noOther}, false},
		// Any other "no" beside it.
		{anna, anna + " Keine Einladung. Nein, doch nicht.", nil, []detail{noInvite}, false},
		{anna, anna + " Keine Einladung, lass es.", nil, []detail{noInvite}, false},
		{anna, anna + " Keine Einladung, gar nichts.", nil, []detail{noInvite}, false},
		{anna, "Bitte nicht: " + anna + " Keine Einladung.", nil, []detail{noInvite}, false},
		{anna, "Leg kein Konto an für " + anna + " Keine Abteilung.", nil, []detail{noGroup}, false},
		{anna, anna, []string{"Nein, keine Einladung, und auch kein Konto."}, []detail{noInvite}, false},
		{anna, anna + " Keine andere Abteilung als Marketing.", nil, nil, false},
		{anna, anna + " Keine Abteilung außer Marketing.", nil, []detail{noGroup}, false},
		{anna, "Soll sie ohne Einladung kommen, " + anna[:len(anna)-1] + "?", nil, []detail{noInvite}, false},
	} {
		asks, without, clear := asking(append([]string{c.wrote}, c.later...), c.words)
		if asks == "" || clear != c.want || !slices.Equal(without, slices.Sorted(slices.Values(c.without))) {
			t.Errorf("%q %q: %q, a yes %v, without %q", c.wrote, c.later, asks, clear, without)
		}
	}
}

// An account asked for without an invitation is made at once, and a call
// that has what they left out is corrected instead of asked about (E-899).
func TestPlanWithout(t *testing.T) {
	ctx := context.Background()
	const answer = "Anna Testmann, Benutzername e2e-anna. Sie hat noch keine E-Mail-Adresse, bitte keine Einladung verschicken. Keine Abteilung."
	const script = "Leg ein Konto für ein Skript an, keinen Menschen: Name Export, Benutzername e2e-export"
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Leg bitte ein Konto für eine neue Kollegin an", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, Said: []string{answer}}}
	h := newHarness(t, job, installed("notes", "oidc"))
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	if err := mem.Append(ctx, "uid-job", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"x"}]}`)}); err != nil {
		t.Fatal(err)
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.groups["Sales"] = nil
	h.agentTask, h.asked = "job", "Anna Testmann, Benutzername e2e-anna."
	person := map[string]any{"person": map[string]any{"username": "e2e-anna", "name": "Anna Testmann"}}
	plan := func(steps ...any) map[string]any { return map[string]any{"summary": "Anna", "steps": steps} }
	join := map[string]any{"members": map[string]any{"group": "Sales", "add": []string{"e2e-anna"}}}
	if code, body := h.do("POST", "/v0/plans", "agent", plan(person, join)); code != 400 || field(body, "code") != "left-out" {
		t.Errorf("a department she goes without: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/plans", "agent", plan(person)); code != 200 || field(nth(field(body, "steps"), 0), "outcome") != "done" {
		t.Errorf("the account asked for: %d %v", code, body)
	}
	// It holds for an account, for nothing else they might have meant.
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/v0/plans", plan(map[string]any{"group": map[string]any{"name": "Anna Testmann"}})},
		{"PATCH", "/v0/apps/notes", map[string]any{"patch": map[string]any{"paused": true}}},
	} {
		if code, body := h.do(call.method, call.path, "agent", call.body); code != 400 || field(body, "code") != "not-clear" {
			t.Errorf("%s %s: %d %v", call.method, call.path, code, body)
		}
	}

	var task cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &task); err != nil {
		t.Fatal(err)
	}
	task.Status.Said = append(task.Status.Said, script)
	if err := h.kube.Status().Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	h.asked = script
	account := func(machine bool) (int, any) {
		return h.do("POST", "/v0/operations/createUser", "agent", map[string]any{"body": map[string]any{"username": "e2e-export", "name": "Export", "machine": machine}})
	}
	if code, body := account(false); code != 400 || field(body, "code") != "left-out" {
		t.Errorf("a person's account for a script: %d %v", code, body)
	}
	if code, body := account(true); code != 200 || !ident.users["e2e-export"].Machine {
		t.Errorf("the script's account: %d %v", code, body)
	}
}

// A yes to what the agent asked, or a name it asked for, is a request with
// what the question named; any other answer stays what it says (E-900).
func TestAnswered(t *testing.T) {
	const wiki = "Soll ich das Wiki für Marketing öffnen?"
	for _, c := range []struct{ asked, answer, want string }{
		{wiki, "Ja", "Soll ich das Wiki für Marketing öffnen: Ja"},
		{"The wiki is closed to them today. Shall I open the wiki to marketing?", "Yes please.", "Shall I open the wiki to marketing: Yes please."},
		{"Für wen soll ich das Wiki öffnen?", "Marketing", "Für wen soll ich das Wiki öffnen: Marketing"},
		{"Ich lege Anna Roth in Marketing an, ohne Einladung. Passt das so?", "ja, passt", "Ich lege Anna Roth in Marketing an, ohne Einladung. Passt das so: ja, passt"},
		{"I would open the wiki to marketing. Is that okay?", "Sure", "I would open the wiki to marketing. Is that okay: Sure"},
		{"Ist es in Ordnung, wenn ich das Wiki für Marketing öffne?", "Ja klar", "Ist es in Ordnung, wenn ich das Wiki für Marketing öffne: Ja klar"},
		// Which one, or what, a yes means is open.
		{"Soll ich das Wiki für Marketing oder für alle öffnen?", "Ja", ""},
		{"Soll ich das Wiki nicht lieber zu lassen?", "Ja", ""},
		{"Soll ich das Wiki für Marketing öffnen, sobald das Backup durch ist?", "Ja", ""},
		{"Welche Abteilung nutzt das Wiki am meisten?", "Marketing", ""},
		{"Is the wiki slow for marketing too?", "Yes", ""},
		{"Passt das so?", "Ja", ""},
		{"Das Wiki ist jetzt für Marketing offen.", "Ja super", ""},
		// Not what was offered.
		{wiki, "Sales", ""},
		{wiki, "Ja, aber nur zum Lesen", ""},
		{wiki, "Ja?", ""},
		{"Für wen soll ich das Wiki öffnen?", "Öffne bitte das CRM für Sales und dann sehen wir weiter", ""},
		// How agents ask and people answer in real talks (E-934).
		{"Nur Engineering darf ins Wiki. Soll ich Marketing freigeben? Beachte: Neue Konten dürfen dort schreiben.", "Ja", "Soll ich Marketing freigeben: Ja"},
		{"Was soll mit seinem Postfach passieren?", "Ja, mach es so, wie du es empfiehlst.", "Was soll mit seinem Postfach passieren: Ja, mach es so, wie du es empfiehlst."},
		{"Pauls Austritt wartet nur noch auf dich. Antworte einfach „Ja“, dann trage ich ihn ein.", "Ja", "Antworte einfach „Ja“, dann trage ich ihn ein: Ja"},
		{"I can open the wiki to marketing. A plain yes is enough.", "Yes, please", "A plain yes is enough: Yes, please"},
		{"Möchten Sie das so?", "Ja", ""},
		{"Ja, das habe ich gemacht. Paul ist weg.", "Ja gut", ""},
		// What cannot be undone needs more than a passing word.
		{"Soll ich HedgeDoc mit allen Daten löschen?", "ok", ""},
		{"Soll ich HedgeDoc mit allen Daten löschen?", "Ja", "Soll ich HedgeDoc mit allen Daten löschen: Ja"},
	} {
		if got := answered(c.asked, c.answer); got != c.want {
			t.Errorf("%q %q: %q", c.asked, c.answer, got)
		}
	}
	// What the question takes away, the answer does not open.
	if q := (request{Words: answered("Wem soll ich den Zugriff auf das Wiki entziehen?", "Marketing")}); q.Words == "" || q.opens([]string{"marketing"}, nil) {
		t.Errorf("%q opens it to marketing", q.Words)
	}
}

// Someone says yes to the agent's question and it is done, without a second
// yes; a limit for what AI may cost, too (E-900).
func TestAnswerRuns(t *testing.T) {
	ctx := context.Background()
	wiki := installed("wiki", "oidc")
	wiki.Spec.Title, wiki.Spec.Access.Groups = "Wiki", []string{"staff"}
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", UID: "uid-job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Marketing kommt nicht ins Wiki", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	budget := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget},
		Data: map[string]string{cell.BudgetKey: `{"currency":"USD","knowledge":5,"prices":{"m":{"input":1,"output":10}}}`}}
	h := newHarness(t, job, wiki, budget)
	h.haveGroups("sales", "marketing")
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions, h.server.Usage = mem, mem, mem
	if err := mem.Append(ctx, "uid-job", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"x"}]}`)}); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "job"
	talk := func(question, answer string) {
		t.Helper()
		// What an earlier step left waiting is not what they answer here.
		var tk cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &tk); err != nil {
			t.Fatal(err)
		}
		if tk.Status.Proposal != nil {
			tk.Status.Proposal = nil
			if err := h.kube.Status().Update(ctx, &tk); err != nil {
				t.Fatal(err)
			}
		}
		h.phase("job", cellv1.RunSucceeded, question)
		if code, body := h.do("POST", "/v0/tasks/job/reply", "admin", map[string]any{"text": answer}); code >= 300 {
			t.Fatalf("%s: %d %v", answer, code, body)
		}
		h.phase("job", cellv1.RunRunning, "")
		h.asked = answer
	}
	open := func(groups ...string) (int, any) {
		return h.do("PATCH", "/v0/apps/wiki", "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": groups}}})
	}
	talk("Das Wiki ist für Marketing zu. Soll ich das Wiki für Marketing öffnen?", "Ja")
	if code, body := open("staff", "sales"); code != 202 || field(body, "approval", "by") != nil {
		t.Errorf("more than the question named: %d %v", code, body)
	} else if err := h.kube.Delete(ctx, &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: field(body, "name").(string)}}); err != nil {
		t.Fatal(err)
	}
	if code, body := open("staff", "marketing"); code != 202 || field(body, "approval", "by") == nil {
		t.Errorf("a yes to the question: %d %v", code, body)
	}

	// A group goes by what people call it, and a title a plan gives one group
	// passes it off as no other (E-911).
	h.server.Identity.(*fakeIdentity).groups["buero-sued"] = nil
	h.server.Identity.(*fakeIdentity).groups["staff"] = nil
	h.server.Identity.(*fakeIdentity).groups["lager"] = nil
	h.server.Identity.(*fakeIdentity).structure["buero-sued"] = keycloak.Group{Name: "buero-sued", Title: "Büro Süd"}
	access := func(steps ...any) (int, any) {
		return h.do("POST", "/v0/plans", "agent", map[string]any{"steps": steps})
	}
	to := func(group string) any {
		return map[string]any{"access": map[string]any{"app": "wiki", "groups": []string{"staff", group}}, "why": "asked"}
	}
	talk("Soll ich eine Abteilung Einkauf anlegen und ihr das Wiki geben?", "Ja")
	if code, body := access(map[string]any{"group": map[string]any{"name": "ek", "title": "Einkauf", "kind": "department"}}, to("ek")); code != 200 {
		t.Errorf("a new group by its title: %d %v", code, body)
	}
	talk("Soll ich das Wiki auch für Büro Süd öffnen?", "Ja")
	if code, body := access(to("buero-sued")); code != 200 || !strings.HasPrefix(fmt.Sprint(field(nth(field(body, "steps"), 0), "says")), "Open Wiki to Büro Süd, staff (now: ") {
		t.Errorf("a group by its title: %d %v", code, body)
	}
	if code, body := access(map[string]any{"group": map[string]any{"name": "lager", "title": "Büro Süd"}}, to("lager")); code == 200 {
		t.Errorf("another group under the title they named: %v", body)
	}

	// One person gets an app without a group for them; who nobody named waits
	// (E-1137).
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["piet"] = keycloak.User{UID: "uid-piet", Username: "piet", Name: "Piet Krause", Active: true}
	ident.users["ute"] = keycloak.User{UID: "uid-ute", Username: "ute", Name: "Ute Sommer", Active: true}
	one := func(who ...string) any {
		return map[string]any{"access": map[string]any{"app": "wiki", "people": map[string]any{"add": who}}, "why": "asked"}
	}
	// Nothing runs changes here: those before would count as on their way.
	if err := h.kube.DeleteAllOf(ctx, &cellv1.ChangeRequest{}); err != nil {
		t.Fatal(err)
	}
	talk("Soll Piet das Wiki bekommen?", "Ja")
	if code, body := access(one("piet", "ute")); code == 200 || len(ident.groups["wiki-users"]) > 0 {
		t.Errorf("someone nobody named: %d %v", code, body)
	}
	if code, body := access(one("piet")); code != 200 || !strings.HasPrefix(fmt.Sprint(field(nth(field(body, "steps"), 0), "says")), "Let Piet Krause open Wiki (now: ") || !slices.Equal(ident.groups["wiki-users"], []string{"piet"}) {
		t.Errorf("one person: %d %v %v", code, body, ident.groups)
	}
	talk("Soll Ute das Wiki auch bekommen?", "Ja")
	if code, body := h.do("POST", "/v0/operations/setAccess", "agent", map[string]any{"path": map[string]any{"name": "wiki"}, "body": map[string]any{"people": map[string]any{"add": []string{"ute"}}}}); code != 200 || !slices.Contains(ident.groups["wiki-users"], "ute") {
		t.Errorf("one more through the operation: %d %v %v", code, body, ident.groups)
	}

	talk("Wie hoch soll ich das Limit für die KI im Monat setzen?", "50 Dollar")
	limit := func(monthly int) (int, any) {
		return h.do("POST", "/v0/operations/setModelsBudget", "agent", map[string]any{"body": map[string]any{"monthly": monthly}})
	}
	if code, body := limit(500); code != 202 {
		t.Errorf("a limit they did not name: %d %v", code, body)
	}
	if code, body := limit(50); code != 200 || field(body.(map[string]any)["steps"].([]any)[0], "outcome") != "done" {
		t.Errorf("the limit they named: %d %v", code, body)
	}
}

// The talks a real model had with a person (E-934): each yes in them does
// what the agent offered, whatever words it stands in, and one that names
// somebody else does not.
func TestYesInRealTalks(t *testing.T) {
	ctx := context.Background()
	const (
		found = "Ich habe die Ursache gefunden: Das Wiki (BookStack) ist nur für die Gruppe „staff“ freigegeben. Die Gruppe „marketing“ (Lena, Tom) steht nicht auf der Liste, deshalb kommen sie nicht hinein. Soll ich Marketing freigeben? Beachte: Neue Konten im Wiki können Seiten bearbeiten."
		ready = "Ich habe die Änderung vorbereitet: Das Wiki (BookStack) wird zusätzlich für die Gruppe „marketing“ geöffnet. Sie wird erst wirksam, wenn du sie hier bestätigst. Ein klares „Ja“ in dieser Unterhaltung genügt."
	)
	for _, c := range []struct {
		name, said, answer string
		// waits: the change was proposed before the answer. approve: the
		// agent approves it with the answer, without a revision.
		waits, approve, done bool
	}{
		{"a yes to what the message named", found, "Ja", false, false, true},
		{"a yes and more to what waits", ready, "Ja, bitte öffnen", true, false, true},
		{"a yes that says it all", ready, "Ja, öffne das Wiki für Marketing", true, false, true},
		{"the agent approves with their words", "Das ist noch nicht aktiv.", "Öffne das Wiki für Marketing", true, true, true},
		{"a yes to somebody else", ready, "Ja, öffne es für Sales", true, false, false},
		{"a yes with a but", ready, "Ja, aber erst morgen", true, false, false},
		{"a question", ready, "Ja, und was dürfen die dann?", true, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			wiki := installed("bookstack", "oidc")
			wiki.Spec.Title, wiki.Spec.UsedFor, wiki.Spec.Access.Groups = "BookStack", "Wiki", []string{"staff"}
			job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", UID: "uid-job", Annotations: map[string]string{assistantAnnotation: "false"}},
				Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Marketing kommt nicht ins Wiki, kannst du mal schauen?", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
				Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
			h := newHarness(t, job, wiki)
			groups := h.server.Identity.(*fakeIdentity).groups
			groups["staff"], groups["marketing"], groups["sales"] = nil, nil, nil
			mem := &store.Memory{}
			h.server.Transcripts, h.server.Actions, h.server.Usage = mem, mem, mem
			if err := mem.Append(ctx, "uid-job", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"x"}]}`)}); err != nil {
				t.Fatal(err)
			}
			h.agentTask = "job"
			open := func() string {
				t.Helper()
				code, body := h.do("PATCH", "/v0/apps/bookstack", "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}}})
				if code != 202 {
					t.Fatalf("%d %v", code, body)
				}
				return field(body, "name").(string)
			}
			var name string
			if c.waits {
				name = open()
				cr, err := h.server.change(ctx, name)
				if err != nil {
					t.Fatal(err)
				}
				if cr.Status.Phase = cellv1.RunWaitingForApproval; cr.Spec.Approval.Decision != "" {
					t.Fatalf("nobody asked for it yet: %+v", cr.Spec.Approval)
				}
				if err := h.kube.Update(ctx, cr); err != nil {
					t.Fatal(err)
				}
			}
			h.phase("job", cellv1.RunSucceeded, c.said)
			if code, body := h.do("POST", "/v0/tasks/job/reply", "admin", map[string]any{"text": c.answer}); code >= 300 {
				t.Fatalf("%d %v", code, body)
			}
			h.phase("job", cellv1.RunRunning, "")
			h.asked = c.answer
			if !c.waits {
				name = open()
			}
			if c.approve {
				if code, body := h.do("POST", "/v0/operations/approveChange", "agent", map[string]any{"path": map[string]any{"name": name}}); code != 200 || field(body.(map[string]any)["steps"].([]any)[0], "outcome") != "done" {
					t.Errorf("approving it: %d %v", code, body)
				}
			}
			cr, err := h.server.change(ctx, name)
			if err != nil {
				t.Fatal(err)
			}
			if done := cr.Spec.Approval.Decision == "Approved"; done != c.done {
				t.Errorf("%q to %q: approved %v, want %v", c.answer, c.said, done, c.done)
			}
		})
	}
}

// People say what an app is for, a first name and whose computer it is: what
// only one thing here can mean is named with that (E-931).
func TestCalledByWhatItIs(t *testing.T) {
	people := []keycloak.User{{Username: "paul.winter", Name: "Paul Winter"}, {Username: "p.sommer", Name: "Paula Sommer"}, {Username: "tom1", Name: "Tom Brandt"}, {Username: "tom2", Name: "Tom Lorenz"}}
	for _, c := range []struct {
		who  int
		text string
		want bool
	}{
		{0, "Paul hat sein Passwort vergessen", true}, {0, "Sperr Pauls Konto", true}, {0, "Lock Paul's account", true}, {0, "Herr Winter kommt nicht rein", true},
		{1, "Paul hat sein Passwort vergessen", false}, {2, "Sperr Tom", false}, {2, "Sperr Tom Brandt", true}, {2, "Sperr Brandt", true},
	} {
		if got := (request{Words: c.text}).names(sayPerson(people, people[c.who])...); got != c.want {
			t.Errorf("%s for %s: %v", c.text, people[c.who].Name, got)
		}
	}

	wiki, files, office := installed("bookstack", "oidc"), installed("nextcloud", "oidc"), installed("office", "oidc")
	wiki.Spec.Title, wiki.Spec.UsedFor, files.Spec.Title, files.Spec.UsedFor, office.Spec.Title, office.Spec.UsedFor = "BookStack", "Wiki", "Nextcloud", "Files", "Eigen Office", "Files"
	h := newHarness(t, wiki, files, office)
	for text, want := range map[string][]string{
		"Öffne das Wiki für Marketing":             {"bookstack"},
		"Open the files to marketing":              nil, // two apps
		"Open Nextcloud and its wiki for the team": nil, // named
		"Open it to marketing":                     nil,
	} {
		got, err := h.server.calledApps(context.Background(), text)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v %v", text, got, err)
		}
	}
}

// A new password goes by mail when they ask for it; a stolen one opens
// nothing any more, and where no mail goes the answer is the admin's alone
// (E-930).
func TestPasswordByMail(t *testing.T) {
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "job", UID: "uid-job", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Schick Bob einen Link für ein neues Passwort. Und mach Bobs altes Passwort ungültig.", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	h := newHarness(t, job)
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["bob"] = keycloak.User{UID: "uid-bob", Username: "bob", Name: "Bob", Email: "bob@example.com", Active: true}
	h.agentTask = "job"
	call := func(op, words string) (int, any) {
		h.asked = words
		return h.do("POST", "/v0/operations/"+op, "agent", map[string]any{"path": map[string]any{"name": "bob"}})
	}
	if code, body := call("inviteUser", "Schick Bob einen Link für ein neues Passwort."); code != 202 || len(ident.replaced) != 0 {
		t.Errorf("without mail the admin gets a link of their own: %d %v", code, body)
	}
	ident.setMail(keycloak.Mail{Host: "smtp.example.com", From: "cell@example.com"})
	done := func(code int, body any) bool {
		steps, _ := field(body, "steps").([]any)
		return code == 200 && len(steps) == 1 && field(steps[0], "outcome") == "done"
	}
	if code, body := call("inviteUser", "Schick Bob einen Link für ein neues Passwort."); !done(code, body) {
		t.Errorf("an invite by mail: %d %v", code, body)
	}
	if code, body := call("replacePassword", "Und mach Bobs altes Passwort ungültig."); !done(code, body) || !slices.Equal(ident.replaced, []string{"bob"}) {
		t.Errorf("a stolen password: %d %v %v", code, body, ident.replaced)
	}
	if code, body := h.do("POST", "/v0/users/bob/password", "admin", nil); code != 201 || field(body, "mailed") != true {
		t.Errorf("by hand: %d %v", code, body)
	}
}
