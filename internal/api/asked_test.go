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
		if by != "" && cr.Spec.AskedFor != h.asked {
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

	// The same words in an assistant's task, or of someone who is no admin,
	// are no yes.
	h.asked = "open notes to marketing"
	set := func(edit func(*cellv1.Task)) {
		t.Helper()
		var task cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "job"}, &task); err != nil {
			t.Fatal(err)
		}
		edit(&task)
		if err := h.kube.Update(ctx, &task); err != nil {
			t.Fatal(err)
		}
	}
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
