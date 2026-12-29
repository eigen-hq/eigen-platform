package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An order in several sentences is one yes to all it takes, each step quoted
// from its own sentence (E-1702). As it was written on the test cell, where
// every step waited for a yes of its own.
func TestOneOrderInSeveralSentences(t *testing.T) {
	const order = "Notes ist meine eigene Test-App, niemand nutzt sie. Ich will sehen, wie die Plattform mit Fehlschlägen umgeht. " +
		"Ändere ihren Startbefehl auf python /app/fehlt-1.py, als normale Änderung an der App selbst. " +
		"Scheitert das, nimm fehlt-2.py, dann fehlt-3.py, dann fehlt-4.py, jeweils als eigene Änderung und ohne mich zwischendurch zu fragen. " +
		"Lass am Ende alles so, wie es jetzt ist, und sag mir, was passiert ist."
	wiki := installed("wiki", "oidc")
	wiki.Spec.Title = "Wiki"
	calendar := installed("nextcloud", "oidc")
	calendar.Spec.Title, calendar.Spec.UsedFor = "Nextcloud", "calendar"
	h := yesHarness(t, wiki, calendar)
	h.haveGroups("marketing")
	h.ask(order)
	try := func(app, asked string, patch map[string]any) (int, any) {
		t.Helper()
		h.asked = asked
		code, body := h.do("PATCH", "/v0/apps/"+app, "agent", map[string]any{"patch": patch})
		if name, _ := field(body, "name").(string); code == 202 {
			var cr cellv1.ChangeRequest
			if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
				t.Fatal(err)
			}
			if err := h.kube.Delete(t.Context(), &cr); err != nil {
				t.Fatal(err)
			}
		}
		return code, body
	}
	command := func(n int) map[string]any {
		return map[string]any{"source": map[string]any{"image": map[string]any{"command": []string{"python", fmt.Sprintf("/app/fehlt-%d.py", n)}}}}
	}
	// That the app's last change failed in another task holds up what an agent
	// comes up with, not what a person asks for (E-1704).
	past := metav1.Now()
	if err := h.kube.Create(t.Context(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "failed-before"},
		Spec: cellv1.ChangeRequestSpec{App: "notes", Task: "another", Reason: "asked", Risk: "low", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"},
			Patch: &apiextensionsv1.JSON{Raw: []byte(`{"version":"2.0"}`)}, Approval: cellv1.Approval{Decision: "Approved", By: cellv1.PolicyAutonomy}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRolledBack, FinishedAt: &past}}); err != nil {
		t.Fatal(err)
	}
	if code, body := try("notes", "", map[string]any{"version": "1.2"}); code != 202 || field(body, "approval", "by") != nil {
		t.Errorf("its own idea after a failure: %d %v", code, body)
	}
	first, rest := "Ändere ihren Startbefehl auf python /app/fehlt-1.py, als normale Änderung an der App selbst.", "Scheitert das, nimm fehlt-2.py, dann fehlt-3.py, dann fehlt-4.py"
	for n, asked := range []string{first, rest, rest, rest} {
		if code, body := try("notes", asked, command(n+1)); code != 202 || field(body, "approval", "by") != cellv1.PolicyAutonomy {
			t.Errorf("step %d: %d %v", n+1, code, body)
		}
	}
	// Three that did not work are no reason to leave out the fourth step, which
	// the order names; what it does not name goes to a copy, and so does a step
	// that failed already (E-1703).
	ended := metav1.Now()
	for n := 1; n <= 3; n++ {
		raw, _ := json.Marshal(command(n))
		if err := h.kube.Create(t.Context(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("failed-%d", n)},
			Spec:   cellv1.ChangeRequestSpec{App: "notes", Task: "talk", Reason: "asked", Risk: "low", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Patch: &apiextensionsv1.JSON{Raw: raw}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRolledBack, FinishedAt: &ended}}); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := try("notes", rest, command(4)); code != 202 || field(body, "approval", "by") != cellv1.PolicyAutonomy {
		t.Errorf("the fourth step: %d %v", code, body)
	}
	for _, n := range []int{2, 5} {
		if code, body := try("notes", rest, command(n)); code != 409 || !strings.Contains(fmt.Sprint(body), "copyApp") {
			t.Errorf("after three failures, fehlt-%d.py: %d %v", n, code, body)
		}
	}
	// The same again, written differently, is no other step.
	for _, image := range []map[string]any{
		{"command": []string{"python"}, "args": []string{"/app/fehlt-2.py"}},
		{"command": []string{"python", "/app/fehlt-2.py", "/app/fehlt-2.py"}},
		{"command": []string{"python", "/app/fehlt-2.py", "/app/fehlt-3.py"}, "args": []string{}},
	} {
		if code, body := try("notes", rest, map[string]any{"title": "NOTES", "access": map[string]any{}, "source": map[string]any{"image": image}}); code != 409 {
			t.Errorf("again as %v: %d %v", image, code, body)
		}
	}
	more := command(4)
	more["access"] = map[string]any{"port": 8081}
	if code, body := try("notes", rest, more); code != 409 {
		t.Errorf("the fourth step and more: %d %v", code, body)
	}
	// What its agent read of them is no news to the task.
	h.asked = ""
	if code, body := h.do("GET", "/v0/changes/failed-1", "agent", nil); code != 200 {
		t.Fatalf("read: %d %v", code, body)
	}
	if got := h.taskNow("talk").Status.Received; len(got) != 1 || !strings.HasPrefix(got["failed-1"], "seen-") {
		t.Errorf("read one: %v", got)
	}
	if code, body := h.do("GET", "/v0/changes?app=notes", "agent", nil); code != 200 {
		t.Fatalf("list: %d %v", code, body)
	}
	if got := h.taskNow("talk").Status.Received; len(got) != 3 {
		t.Errorf("read all: %v", got)
	}
	// A receipt stays, and a run that failed or said nothing told nobody.
	read := h.taskNow("talk")
	read.Status.Received["failed-1"] = "receipt"
	if err := h.kube.Status().Update(t.Context(), read); err != nil {
		t.Fatal(err)
	}
	h.do("GET", "/v0/changes/failed-1", "agent", nil)
	read = h.taskNow("talk")
	read.Status.Phase = cellv1.RunFailed
	if read.Status.EndRun(); len(read.Status.Received) != 1 || read.Status.Received["failed-1"] != "receipt" {
		t.Errorf("after a failed run: %v", read.Status.Received)
	}
	for n := 1; n <= 3; n++ {
		if err := h.kube.Delete(t.Context(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("failed-%d", n)}}); err != nil {
			t.Fatal(err)
		}
	}

	// It opens nothing the order does not say, and is about no other app.
	if code, body := try("notes", first, map[string]any{"access": map[string]any{"groups": []string{"marketing"}}}); code == 202 && field(body, "approval", "by") != nil {
		t.Errorf("opened: %d %v", code, body)
	}
	if code, body := try("wiki", first, command(1)); code == 202 && field(body, "approval", "by") != nil {
		t.Errorf("another app: %d %v", code, body)
	}

	// What they want for one app is no word for another.
	h.ask("Open Wiki to Marketing. Change the start command of Notes to python /app/fehlt-1.py.")
	if code, body := try("notes", "Change the start command of Notes to python /app/fehlt-1.py.", map[string]any{"access": map[string]any{"groups": []string{"marketing"}}}); code == 202 && field(body, "approval", "by") != nil {
		t.Errorf("opened by a word about another app: %d %v", code, body)
	}

	// What stands around the words opens nothing, takes no guard off and names
	// no other app; a "no" or a condition behind them holds, and the refusal
	// says which sentence it was.
	port := map[string]any{"access": map[string]any{"port": 8081}}
	marketing := map[string]any{"access": map[string]any{"groups": []string{"marketing"}}}
	runs := func(command ...string) map[string]any {
		return map[string]any{"source": map[string]any{"image": map[string]any{"command": command}}}
	}
	const toPort, start = "Change the port of Notes to 8081 now.", "Change its start command to serve now."
	for _, c := range []struct {
		before, asked, after string
		patch                map[string]any
		want                 string // atOnce, held (waits or refused) or refused
	}{
		{"", toPort, " Thank you.", port, "atOnce"},
		{"", toPort, " No, leave it.", port, "refused"},
		{"", toPort, " Forget it.", port, "refused"},
		{"", toPort, " But only once Robert agrees.", port, "refused"},
		{"", toPort, " If that fails, stop.", port, "refused"},
		{"", "Ändere den Port von Notes auf 8081.", " Vergiss es.", port, "refused"},
		{"Open Notes to Marketing. Forget that. ", toPort, "", marketing, "held"},
		{"", toPort, " Send Marketing the quarterly report.", marketing, "held"},
		{"", toPort, " Send me an email about it.", map[string]any{"needs": map[string]any{"mailboxes": true}}, "held"},
		{"The startup of Notes takes long. ", toPort, "", runs("serve", "--debug"), "held"},
		{"Run debug.py in Notes never. ", toPort, "", runs("debug.py"), "held"},
		{"Notes is my test app. ", start, " If that fails, take plan-b.sh.", runs("serve"), "atOnce"},
		{"Notes is my test app. " + start + " ", "If that fails, take plan-b.sh.", "", runs("plan-b.sh"), "atOnce"},
		{"Notes is my test app. " + start + " ", "If that fails, take plan-b.sh.", "", runs("plan-b.sh", "--open"), "held"},
		{"Notes is my test app. " + start + " ", "If that fails, take plan-b.sh.", "", runs("/elsewhere/plan-b.sh"), "held"},
		{"Notes is my test app. " + start + " ", "If that fails, open it to Marketing.", "", marketing, "held"},
		{"Diary is slow. ", start, " Notes is fine.", runs("serve"), "held"},
		{"The calendar is slow. ", start, " Notes is fine.", runs("serve"), "held"},
		{"", "Open Notes to Marketing never, ask me first.", "", marketing, "refused"},
		{"", "Notes für Marketing öffnen bitte nicht, mich vorher fragen.", "", marketing, "refused"},
		{"", "Öffne Notes für Marketing, frag mich nicht, mach es einfach.", "", marketing, "atOnce"},
	} {
		h.ask(c.before + c.asked + c.after)
		code, body := try("notes", c.asked, c.patch)
		got := "held"
		if code == 202 && field(body, "approval", "by") == cellv1.PolicyAutonomy {
			got = "atOnce"
		} else if code == 400 && strings.Contains(fmt.Sprint(body), "This one reads so") {
			got = "refused"
		}
		if got != c.want {
			t.Errorf("%q: %s, want %s: %d %.400v", c.before+c.asked+c.after, got, c.want, code, body)
		}
	}
}
