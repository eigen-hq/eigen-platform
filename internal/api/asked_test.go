package api

import (
	"context"
	"encoding/json"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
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
		if whole, _ := asking([]string{asks}, h.asked); by != "" && cr.Spec.AskedFor != whole {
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
	// A task about the cell changes only the app its person named.
	for asked, app := range map[string]string{"": "notes", "open notes to marketing": "wiki"} {
		h.asked = asked
		if code, body := h.do("PATCH", "/v0/apps/"+app, "agent", map[string]any{"patch": groups("marketing")}); code != 403 {
			t.Errorf("%s, asked %q: %d %v", app, asked, code, body)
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
		// It is a reason to delete, never one to open.
		{en, "Open the wiki to marketing, we don't use it any more.", nil, false},
		{en, "Open the wiki to marketing. We don't need it any more.", nil, false},
	} {
		asks, clear := asking(append([]string{c.wrote}, c.later...), c.words)
		if asks == "" || !mentions(asks, c.words) {
			t.Errorf("%q: found %q", c.wrote, asks)
		}
		if clear != c.want {
			t.Errorf("%q %q: a yes %v", c.wrote, c.later, clear)
		}
	}
	if asks, _ := asking([]string{"Hi. Please open the wiki to marketing now. Thanks."}, en); asks != "Please open the wiki to marketing now." {
		t.Errorf("the whole sentence: %q", asks)
	}
	if asks, clear := asking([]string{"Open the wiki."}, "open the crm"); asks != "" || clear {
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
