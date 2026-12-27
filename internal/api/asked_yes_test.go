package api

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A sentence that says yes and nothing else is one; any other is for the
// agent to read (E-880).
func TestPlainYes(t *testing.T) {
	for text, want := range map[string]bool{
		"Ja": true, "ja, mach das bitte.": true, "Yes, do it": true, "OK": true, "Ja, lösch es endgültig.": true, "Go ahead!": true, "Yes, delete Notes for good.": true,
		"Ja. Und richte danach Wiki ein.": true, "Genehmigt": true, "Ja, lösch Notes mit allen Daten": true,
		"Ja?": false, "Nein": false, "Ja, aber erst morgen": false, "Ja. Warte, doch nicht.": false, "Yes, the other one": false, "Ja, wenn das Backup da ist": false,
		"Notes": false, "Danke": false, "Yes, open it to marketing": false, "What does yes do?": false, "": false, "Ja, nimm lieber Wiki": false,
	} {
		if yes, _ := plainYes(text, "notes", "Notes"); (yes != "") != want {
			t.Errorf("%q: %q, want %v", text, yes, want)
		}
	}
	if _, rest := plainYes("Ja. Und richte danach Wiki ein."); rest != "Und richte danach Wiki ein." {
		t.Errorf("what comes after it: %q", rest)
	}
}

// People type their yes in their own language, and it counts as ours does: as
// the whole message, and a passing one only for what can be undone.
func TestYesInOtherLanguages(t *testing.T) {
	for text, want := range map[string]string{
		"Oui": "yes", "Sí, por favor.": "yes", "si": "yes", "Sì, grazie!": "yes", "Evet": "yes", "Да, пожалуйста": "yes", "Так": "yes",
		"D’accord": "ok", "Vale": "ok", "va bene": "ok", "Tak, proszę": "ok",
		"Oui, mais demain": "", "Oui. Mais seulement demain.": "", "Oui?": "", "Non": "", "Nie": "", "Si puedes": "", "Tak for hjælpen": "", "merci": "",
	} {
		if yes, _ := plainYes(text); strings.TrimSpace(yes) != want {
			t.Errorf("%q: %q, want %q", text, yes, want)
		}
	}
	for text, want := range map[string]bool{"Oui": true, "Vale": false, "Oui, mais demain": false} {
		if got := answered("Shall I delete Notes for good?", text); (got != "") != want {
			t.Errorf("%q to deleting: %q", text, got)
		}
	}
	if got := answered("Shall I open the wiki to marketing?", "Vale"); got == "" {
		t.Error("a passing yes to what can be undone is none")
	}
}

// A yes that goes on counts when it says to do it, not when it asks for more
// or only starts politely (E-934).
func TestFullYes(t *testing.T) {
	for text, want := range map[string]bool{
		"Ja, bitte öffnen": true, "Ja, öffne das Wiki für Marketing": true, "Yes, open it to marketing": true, "Ja, mach es so, wie du es empfiehlst.": true,
		"Yes, do it as you recommend": true, "Ja, bitte anlegen": true, "Ja, das Wiki für Marketing öffnen": true, "Yes, restart it": true, "Ja, leg Anna an": true,
		"Ok, tell me more about it": false, "Ok, show me the details": false, "Ja, zeig mir die Details": false, "Yes, I will think about it": false,
		"Yes, I understand": false, "Ja, gute Frage": false, "Ok, give me the details": false, "Ok, how do I open it": false, "Ja, ich schaue es mir an": false,
	} {
		if yes, _ := fullYes(text); (yes != "") != want {
			t.Errorf("%q: %q, want %v", text, yes, want)
		}
	}
	if got := answered("Shall I open the wiki to marketing?", "Ok, tell me more about it"); got != "" {
		t.Errorf("a question back is a request: %q", got)
	}
}

// A polite question back runs no plan that waits.
func TestAskingBackIsNoYes(t *testing.T) {
	for text, want := range map[string]bool{"Ok, tell me more about it": false, "Yes, add ben": true} {
		h := yesHarness(t)
		var talk cellv1.Task
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
			t.Fatal(err)
		}
		talk.Status.Proposal = &cellv1.TaskProposal{Operation: "runPlan", Step: 1, At: metav1.NewTime(h.server.now()),
			Values: `{"summary":"Make ben an admin","steps":[{"members":{"group":"cell-admins","add":["ben"]}}]}`}
		talk.Status.Answer = &cellv1.TaskAnswer{Summary: "Shall I make ben an admin of the cell?"}
		if err := h.kube.Status().Update(t.Context(), &talk); err != nil {
			t.Fatal(err)
		}
		h.answered("talk", cellv1.RunSucceeded)
		if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": text}); code != 200 {
			t.Fatalf("%q: %d %v", text, code, body)
		}
		if got := slices.Contains(h.server.Identity.(*fakeIdentity).groups[GroupAdmins], "ben"); got != want {
			t.Errorf("%q: ben is an admin: %v, want %v", text, got, want)
		}
	}
}

// yesHarness is an admin's conversation about the whole cell that the agent
// answered, with an own app of theirs and one of someone else.
func yesHarness(t *testing.T, more ...client.Object) *harness {
	t.Helper()
	talk := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "talk", UID: "uid-talk", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Remove Notes with all its data.", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	notes, mine, theirs := installed("notes", "oidc"), installed("assistant-admin", "none"), installed("diary", "none")
	notes.Spec.Title, mine.Spec.Title, theirs.Spec.Title = "Notes", "Hermes Agent", "Diary"
	mine.Spec.Owner, theirs.Spec.Owner = "admin-user", "ben"
	mine.Spec.Assistant = &cellv1.AssistantSettings{}
	h := newHarness(t, append([]client.Object{talk, notes, mine, theirs}, more...)...)
	h.haveGroups("sales")
	h.server.Domain, h.agentTask = "cell.test", "talk"
	h.server.Attachments = h.server.Transcripts.(*store.Memory)
	h.server.Identity.(*fakeIdentity).users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben", Active: true}
	return h
}

// answered ends the agent's run; the operator marks what waits.
func (h *harness) answered(task string, phase cellv1.RunPhase) {
	h.t.Helper()
	h.phase(task, phase, "Shall I?")
	var l cellv1.ChangeRequestList
	if err := h.kube.List(context.Background(), &l); err != nil {
		h.t.Fatal(err)
	}
	for i := range l.Items {
		if cr := &l.Items[i]; cr.Status.Phase == "" && cr.Spec.Approval.Decision == "" {
			cr.Status.Phase = cellv1.RunWaitingForApproval
			if err := h.kube.Update(context.Background(), cr); err != nil {
				h.t.Fatal(err)
			}
		}
	}
}

// What cannot be undone waits, and a yes typed right there carries it out:
// in the console, from the person's assistant and from an outside agent
// (E-880).
func TestYesInTheConversation(t *testing.T) {
	remove := func(h *harness) string {
		t.Helper()
		code, body := h.do("DELETE", "/v0/apps/notes?deleteData=true&reason=asked", "agent", nil)
		if code != 202 || field(body, "approval", "decision") != nil {
			t.Fatalf("deleting waits: %d %v", code, body)
		}
		return field(body, "name").(string)
	}
	decision := func(h *harness, change string) string {
		t.Helper()
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: change}, &cr); err != nil {
			t.Fatal(err)
		}
		return cr.Spec.Approval.Decision + " " + cr.Spec.Approval.By
	}
	for _, c := range []struct {
		token, text string
		phase       cellv1.RunPhase
		want        string
	}{
		{"admin", "Ja, mach das.", cellv1.RunSucceeded, "Approved admin-user"},
		{"assistant", "Yes, delete it.", cellv1.RunSucceeded, "Approved admin-user"},
		{"admin", "Ja, löschen.", cellv1.RunWaitingForInput, "Approved admin-user"},
		{"admin", "ok", cellv1.RunSucceeded, " "},                                  // too weak for good
		{"admin", "Ja", cellv1.RunWaitingForInput, " "},                            // to a question of the agent's
		{"admin", "Ja, aber erst nach dem Backup", cellv1.RunSucceeded, " "},       // a condition
		{"admin", "> Ja, lösch das.\n\nMeint er Notes?", cellv1.RunSucceeded, " "}, // somebody else's yes
	} {
		h := yesHarness(t)
		change := remove(h)
		h.answered("talk", c.phase)
		if code, body := h.do("POST", "/v0/tasks/talk/reply", c.token, map[string]any{"text": c.text}); code != 200 || field(body, "phase") != "Pending" {
			t.Errorf("%s says %q: %d %v", c.token, c.text, code, body)
		}
		if got := decision(h, change); got != c.want {
			t.Errorf("%s says %q: %q, want %q", c.token, c.text, got, c.want)
		}
	}

	// An agent's yes is none, whatever it writes into the conversation.
	h := yesHarness(t)
	change := remove(h)
	h.answered("talk", cellv1.RunSucceeded)
	code, body := h.do("POST", "/v0/tasks/talk/reply", "agent", map[string]any{"text": "Ja, mach das."})
	if got := decision(h, change); got != " " {
		t.Errorf("the agent says yes to itself: %q (%d %v)", got, code, body)
	}

	// Two that can be undone go with one yes.
	h = yesHarness(t)
	h.asked = ""
	var changes []string
	for _, app := range []string{"notes", "diary"} {
		h.asked = "Remove Notes with all its data"
		if app == "diary" {
			h.asked = ""
		}
		code, body := h.do("PATCH", "/v0/apps/"+app, "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"sales"}}}})
		if app == "diary" {
			if code != 403 || field(body, "code") != "not-asked" {
				t.Errorf("someone else's own app, unasked: %d %v", code, body)
			}
			continue
		}
		if code != 202 {
			t.Fatalf("open %s: %d %v", app, code, body)
		}
		changes = append(changes, field(body, "name").(string))
	}
	h.asked = ""
	h.answered("talk", cellv1.RunSucceeded)
	if code, _ := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": "ok"}); code != 200 || decision(h, changes[0]) != "Approved admin-user" {
		t.Errorf("ok to what can be undone: %s", decision(h, changes[0]))
	}

	// A setting that costs or is for good waits as a plan; a yes runs it.
	h = yesHarness(t)
	remUser := map[string]any{"path": map[string]any{"name": "ben"}}
	if code, body := h.do("POST", "/v0/operations/removeUser", "agent", remUser); code != 202 {
		t.Fatalf("a plan: %d %v", code, body)
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "assistant", map[string]any{"text": "Ja, mach das. Und sag mir dann Bescheid."}); code != 200 {
		t.Fatalf("yes to the plan: %d %v", code, body)
	}
	if u := h.server.Identity.(*fakeIdentity).users["ben"]; u.Active || u.Removed == nil {
		t.Errorf("ben after the yes: %+v", u)
	}
	var talk cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "talk"}, &talk); err != nil || len(talk.Status.Queued) != 1 || talk.Status.Queued[0].Text != "Und sag mir dann Bescheid." {
		t.Errorf("the rest of the message: %+v %v", talk.Status.Queued, err)
	}
}

// Whose yes counts, and for what: an app that acts for the person says none,
// what cannot be undone goes only alone and by words that say nothing else,
// and what can be undone goes together (E-880).
func TestWhatAYesCarriesOut(t *testing.T) {
	for _, c := range []struct {
		name, token, text string
		// waits are what the agent wants: notes gone, or open to sales.
		waits []string
		// either has the agent ask for one of them, not for both.
		either bool
		want   string
	}{
		{name: "one", token: "admin", text: "Ja", waits: []string{"open notes"}, want: "open notes"},
		{name: "two that can be undone", token: "admin", text: "Ja, mach das.", waits: []string{"open notes", "open wiki"}, want: "open notes, open wiki"},
		{name: "one of two ways", token: "admin", text: "Ja, mach das.", waits: []string{"open notes", "open wiki"}, either: true},
		{name: "one for good beside another", token: "admin", text: "Ja, mach das.", waits: []string{"remove notes", "open wiki"}},
		{name: "one for good, alone", token: "admin", text: "Ja, mach das.", waits: []string{"remove notes"}, want: "remove notes"},
		{name: "one for good, by words that say more", token: "admin", text: "Ja, mach es so, wie du es empfiehlst", waits: []string{"remove notes"}},
		{name: "one that can be undone, by the same words", token: "admin", text: "Ja, mach es so, wie du es empfiehlst", waits: []string{"open notes"}, want: "open notes"},
		{name: "a yes to deleting, where nothing is to be deleted", token: "admin", text: "Ja, löschen.", waits: []string{"open notes"}},
		{name: "their assistant", token: "assistant", text: "Ja, mach das.", waits: []string{"remove notes"}, want: "remove notes"},
		{name: "an app that acts for them", token: "app:wiki", text: "Ja, mach das.", waits: []string{"open notes"}},
	} {
		wiki := installed("wiki", "oidc")
		wiki.Spec.Title = "Wiki"
		wiki.Spec.Access.PlatformAPI = []string{"replyTask"}
		h := yesHarness(t, wiki)
		h.asked = ""
		changes := map[string]string{}
		for _, w := range c.waits {
			do, app, _ := strings.Cut(w, " ")
			code, body := 0, any(nil)
			if do == "remove" {
				code, body = h.do("DELETE", "/v0/apps/"+app+"?deleteData=true&reason=asked", "agent", nil)
			} else {
				code, body = h.do("PATCH", "/v0/apps/"+app, "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"sales"}}}})
			}
			if code != 202 || field(body, "approval", "decision") != nil {
				t.Fatalf("%s: %s waits: %d %v", c.name, w, code, body)
			}
			changes[w] = field(body, "name").(string)
		}
		h.answered("talk", cellv1.RunSucceeded)
		if c.either {
			var talk cellv1.Task
			if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
				t.Fatal(err)
			}
			talk.Status.Answer = &cellv1.TaskAnswer{Summary: "One of these.", Options: []cellv1.TaskOption{{Title: "Notes", Change: changes[c.waits[0]]}, {Title: "Wiki", Change: changes[c.waits[1]]}}}
			if err := h.kube.Status().Update(t.Context(), &talk); err != nil {
				t.Fatal(err)
			}
		}
		code, body := h.do("POST", "/v0/tasks/talk/reply", c.token, map[string]any{"text": c.text})
		var done []string
		for _, w := range c.waits {
			cr, err := h.server.change(t.Context(), changes[w])
			if err != nil {
				t.Fatal(err)
			}
			if cr.Spec.Approval.Decision == "Approved" {
				done = append(done, w)
			}
		}
		if got := strings.Join(done, ", "); code != 200 || got != c.want {
			t.Errorf("%s: %q carries out %q, want %q (%d %v)", c.name, c.text, got, c.want, code, body)
		}
	}
}

// A yes too weak for what is gone for good, or one the agent asks for anew,
// leads to the question right there, and the next plain yes counts (E-880).
func TestYesAfterAnotherWord(t *testing.T) {
	type said struct {
		text string
		// approves has the agent take these words for the yes.
		approves string
		want     bool
	}
	for name, talk := range map[string][]said{
		"ok, then yes":        {{text: "ok"}, {text: "Ja", want: true}},
		"ok twice, then yes":  {{text: "ok"}, {text: "okay"}, {text: "Ja, bitte", want: true}},
		"a question between":  {{text: "Was geht dabei verloren?"}, {text: "Ja", approves: "Ja"}, {text: "Ja", want: true}},
		"named later":         {{text: "Was macht das Wiki?"}, {text: "Ja, lösch Notes endgültig", want: true}},
		"yes to another talk": {{text: "ok"}, {text: "Was macht das Wiki?"}, {text: "Ja"}},
		"yes to nothing new":  {{text: "Was macht das Wiki?"}, {text: "Ja"}},
		"no after all":        {{text: "ok"}, {text: "Nein, doch nicht"}},
	} {
		h := yesHarness(t)
		at := time.Now().UTC().Truncate(time.Second)
		h.server.Now = func() time.Time { return at }
		code, body := h.do("DELETE", "/v0/apps/notes?deleteData=true&reason=asked", "agent", nil)
		if code != 202 {
			t.Fatalf("%s: deleting waits: %d %v", name, code, body)
		}
		change := field(body, "name").(string)
		h.answered("talk", cellv1.RunSucceeded)
		if err := h.server.Transcripts.Append(context.Background(), "uid-talk", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}); err != nil {
			t.Fatal(err)
		}
		for i, m := range talk {
			at = at.Add(time.Hour)
			if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": m.text}); code != 200 {
				t.Fatalf("%s: %q: %d %v", name, m.text, code, body)
			}
			cr, err := h.server.change(context.Background(), change)
			if err != nil {
				t.Fatal(err)
			}
			if got := cr.Spec.Approval.Decision == "Approved"; got != m.want {
				t.Errorf("%s: after %d %q approved %v, want %v", name, i, m.text, got, m.want)
			}
			at = at.Add(time.Minute)
			if code, body := h.do("POST", "/v0/tasks/talk/claim", "agent", nil); code != 200 {
				t.Fatalf("%s: claim: %d %v", name, code, body)
			}
			if h.asked = m.approves; m.approves != "" {
				code, body := h.do("POST", "/v0/operations/approveChange", "agent", map[string]any{"path": map[string]any{"name": change}})
				if h.asked = ""; code != 409 || field(body, "code") != "theirs-to-decide" || strings.Contains(fmt.Sprint(body), "inbox") || !strings.Contains(fmt.Sprint(body), "A plain yes") {
					t.Errorf("%s: the agent hears to ask here: %d %v", name, code, body)
				}
			}
			at = at.Add(time.Minute)
			h.answered("talk", cellv1.RunSucceeded)
		}
		var kept []string
		items, err := h.server.Transcripts.Items(context.Background(), "uid-talk")
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			kept = append(kept, string(it.Item))
		}
		all := strings.Join(kept, "\n")
		weak := strings.Contains(all, "too short to be sure")
		if weak != strings.HasPrefix(talk[0].text, "ok") {
			t.Errorf("%s: the agent reads why nothing happened: %v", name, kept)
		}
		still := strings.Contains(all, "their yes did nothing to it")
		if want := name == "a question between" || strings.HasPrefix(name, "yes to"); still != want {
			t.Errorf("%s: the agent reads that it still waits %v, want %v: %v", name, still, want, kept)
		}
		if (weak || still) && !strings.Contains(all, "a clear yes here is enough") {
			t.Errorf("%s: the agent reads that a clear yes here is enough: %v", name, kept)
		}
	}
}

// A typed yes does what the button does, for every kind of proposal there
// is: most are about no app at all. One that needs a password says so.
func TestYesToEveryProposal(t *testing.T) {
	values := map[string]string{
		"setMailDomain":     `{"domain":"mail.example.com"}`,
		"setDNSRecords":     `{"records":[{"type":"A","name":"wiki.example.com"}]}`,
		"setLeave":          `{"name":"ben","at":"2027-01-31T17:00:00Z"}`,
		"setCellModel":      `{"name":"small","file":"https://models.example.com/small.gguf","memory":"8Gi"}`,
		"createDeploy":      `{"kind":"image","url":"ghcr.io/o/wiki:1"}`,
		"grantSupport":      `{"username":"ben","hours":2}`,
		"runPlan":           `{"steps":[{"operation":{"operation":"createUser","body":{"username":"export","name":"Export","machine":true}}}]}`,
		"setSenderLimit":    `{"address":"notes@example.com","hour":20,"day":100}`,
		"setPlace":          `{"name":"Office","addresses":["203.0.113.0/28"],"why":"Our office."}`,
		"setPlatformUpdate": `{"do":"auto"}`,
		"callMCPTool":       `{"server":"crm","tool":"add","arguments":"{}","endpoint":"x"}`,
	}
	applied := 0
	for _, sp := range proposable {
		if values[sp.op] == "" && len(sp.credentials) == 0 {
			t.Errorf("%s: say here what a proposal of it holds", sp.op)
			continue
		}
		answer := func(path string, body map[string]any) (int, any, cellv1.Task) {
			h := yesHarness(t)
			// What every cell has from its first day.
			for name, data := range map[string]map[string]string{"cell-config": {"domain": "cell.test"}, "cell-protection": nil, "cell-places": nil} {
				if err := h.kube.Create(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}); err != nil {
					t.Fatal(err)
				}
			}
			var talk cellv1.Task
			if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
				t.Fatal(err)
			}
			talk.Status.Proposal = &cellv1.TaskProposal{Operation: sp.op, Values: cmp.Or(values[sp.op], "{}"), Credentials: sp.credentials, Step: 1, At: metav1.NewTime(h.server.Now())}
			if err := h.kube.Status().Update(context.Background(), &talk); err != nil {
				t.Fatal(err)
			}
			h.answered("talk", cellv1.RunSucceeded)
			code, out := h.do("POST", "/v0/tasks/talk"+path, "admin", body)
			if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
				t.Fatal(err)
			}
			return code, out, talk
		}
		code, body, talk := answer("/reply", map[string]any{"text": "Ja"})
		if len(sp.credentials) > 0 {
			if code != 409 || field(body, "code") != "needs-entry" || talk.Status.Proposal == nil {
				t.Errorf("%s, which needs a password: %d %v", sp.op, code, body)
			}
			continue
		}
		button, says, _ := answer("/proposal/approve", map[string]any{"step": 1})
		if code != button || code == 500 || field(body, "error") != field(says, "error") {
			t.Errorf("%s: the yes gives %d %v, the button %d %v", sp.op, code, body, button, says)
		}
		if code == 200 {
			applied++
			if r := talk.Status.Reply; talk.Status.Proposal != nil || r == nil || r.Via != ViaPlatform {
				t.Errorf("%s: the agent hears that it is done: %+v", sp.op, r)
			}
		}
	}
	// The others need more than this cell has, and say so as the button does.
	if applied < 6 {
		t.Errorf("%d kinds carried out, want at least 6", applied)
	}

	// A right about the whole cell.
	h := yesHarness(t)
	var talk cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
		t.Fatal(err)
	}
	talk.Status.Rights = []cellv1.TaskRight{{ID: 1, Right: cellv1.Right{Tool: "getApp"}, What: "Look at the apps", Why: "To see what is wrong.", State: cellv1.RightOpen, AskedAt: metav1.NewTime(h.server.Now())}}
	if err := h.kube.Status().Update(context.Background(), &talk); err != nil {
		t.Fatal(err)
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": "Ja"}); code != 200 || field(nth(field(body, "rights"), 0), "state") != cellv1.RightTask {
		t.Errorf("yes to a right: %d %v", code, body)
	}
}

// An app attached to the conversation as an archive: the agent keeps the
// message and installs from it.
func TestInstallAttachedArchive(t *testing.T) {
	h := yesHarness(t)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, _ := z.Create("index.html")
	_, _ = f.Write([]byte("<p>hi</p>"))
	_ = z.Close()
	code, file := h.upload("admin", "menu.zip", buf.Bytes())
	if code != 201 {
		t.Fatalf("upload: %d %v", code, file)
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": installThat, "attachments": []any{file["id"]}}); code != 200 {
		t.Fatalf("reply: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/talk/claim", "agent", nil); code != 200 {
		t.Fatalf("claim: %d %v", code, body)
	}
	message := map[string]any{"type": "message", "role": "user", "parts": []any{map[string]any{"mediaType": "text/plain", "text": installThat},
		map[string]any{"mediaType": file["mediaType"], "text": "", "attachment": file["id"], "name": "menu.zip"}}}
	if code, body := h.do("POST", "/v0/tasks/talk/items", "agent", map[string]any{"from": 0, "items": []any{message}}); code/100 != 2 {
		t.Errorf("the agent keeps the message: %d %v", code, body)
	}
	srv := httptest.NewServer(&registryFake{manifests: map[string][]byte{}})
	t.Cleanup(srv.Close)
	h.server.Registry = &oci.Registry{URL: srv.URL, Password: "password-of-16-chars"}
	h.asked = installThat
	code, body := h.do("POST", "/v0/operations/uploadDeploy", "agent", map[string]any{"query": map[string]any{"file": "menu.zip"}, "file": map[string]any{"attachment": file["id"], "name": "menu.zip"}})
	if step := nth(field(body, "steps"), 0); code != 200 || field(step, "outcome") != "done" {
		t.Errorf("the agent installs it: %d %v", code, body)
	}
	var deploys cellv1.DeployList
	if err := h.kube.List(context.Background(), &deploys); err != nil || len(deploys.Items) != 1 || deploys.Items[0].Spec.Input.Kind != "upload" || deploys.Items[0].Annotations[talkAnnotation] != "talk" {
		t.Errorf("the deploy of its files: %+v %v", deploys.Items, err)
	}
}

// A script's account goes for good, through every way there is.
func TestRemoveScript(t *testing.T) {
	h := yesHarness(t)
	users := h.server.Identity.(*fakeIdentity).users
	for _, token := range []string{"admin", "assistant"} {
		users["export"] = keycloak.User{UID: "uid-export", Username: "export", Name: "Export", Active: true, Machine: true}
		code, body := 0, any(nil)
		if token == "admin" {
			code, body = h.do("DELETE", "/v0/users/export", token, nil)
		} else {
			code, body = h.do("POST", "/v0/operations/removeUser", token, map[string]any{"path": map[string]any{"name": "export"}, "confirmed": true})
		}
		if _, there := users["export"]; code != 204 || there {
			t.Errorf("%s removes a script's account: %d %v, still there %v", token, code, body, there)
		}
	}
}

// An AI hands over files as a person does: one attached to the
// conversation, or its own.
func TestCallWithFile(t *testing.T) {
	h := yesHarness(t)
	upload := func(token string, file map[string]any) (int, any) {
		return h.do("POST", "/v0/operations/uploadAttachment", token, map[string]any{"file": file})
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	_, _ = z.Create("index.html")
	_ = z.Close()
	for want, file := range map[string]map[string]any{
		"text/plain":      {"name": "a.txt", "text": "hello"},
		"application/zip": {"name": "app.zip", "base64": base64.StdEncoding.EncodeToString(buf.Bytes())},
	} {
		if code, body := upload("assistant", file); code != 201 || field(body, "mediaType") != want || field(body, "name") != file["name"] {
			t.Errorf("%s: %d %v", want, code, body)
		}
	}
	code, body := upload("assistant", map[string]any{"name": "app", "files": map[string]string{"index.html": "<p>hi</p>", "a/b.txt": "x"}})
	if code != 201 || field(body, "name") != "app.zip" {
		t.Fatalf("a folder: %d %v", code, body)
	}
	// The same file again, by its ID; someone else's is not there.
	id := field(body, "id")
	if code, body := upload("assistant", map[string]any{"attachment": id}); code != 201 || field(body, "name") != "app.zip" {
		t.Errorf("by its ID: %d %v", code, body)
	}
	if code, body := upload("agent", map[string]any{"attachment": id}); code != 404 && code != 202 {
		t.Errorf("one that is not in the conversation: %d %v", code, body)
	}
	if code, body := upload("assistant", map[string]any{"text": "x", "attachment": id}); code != 400 {
		t.Errorf("given twice: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/operations/uploadAttachment", "assistant", map[string]any{}); code != 400 || field(body, "code") != "takes-file" {
		t.Errorf("without a file: %d %v", code, body)
	}

	// Over A2A a file is a raw part.
	res := h.rpc("ops", "admin", "SendMessage", map[string]any{"message": map[string]any{"messageId": "m1", "parts": []any{map[string]any{"text": "Install this app"},
		map[string]any{"raw": base64.StdEncoding.EncodeToString(buf.Bytes()), "filename": "app.zip"}}}, "configuration": map[string]any{"returnImmediately": true}})
	raw, _ := json.Marshal(res)
	var l cellv1.TaskList
	if err := h.kube.List(context.Background(), &l); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range l.Items {
		found = found || strings.HasPrefix(x.Name, "ask-") && len(x.Spec.Attachments) == 1 && x.Spec.Attachments[0].Name == "app.zip"
	}
	if !found {
		t.Errorf("a file over A2A: %s", fmt.Sprint(string(raw)))
	}
}
