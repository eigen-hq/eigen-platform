package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const installThat = "Installier das. Name e2e-zip, nur für die Gruppe cell-admins"

// talkDeploy is a deploy the conversation "talk" asked for, once read.
func talkDeploy(t *testing.T, h *harness, asked string) {
	t.Helper()
	ctx := context.Background()
	groups := h.server.Identity.(*fakeIdentity).groups
	groups[GroupAdmins], groups["hr"] = nil, nil
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-x", Annotations: map[string]string{talkAnnotation: "talk"}},
		Spec:   cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "upload"}, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployReading, Name: "menu", Detected: &cellv1.DeployDetected{Kind: "language", Port: 80}}}
	if err := h.kube.Create(ctx, d); err != nil {
		t.Fatal(err)
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": asked}); code != 200 {
		t.Fatalf("reply: %d %v", code, body)
	}
	h.answered("talk", cellv1.RunSucceeded)
}

// "Install that" is the yes to the whole install, and the platform wakes the
// conversation's agent at each step (E-895).
func TestInstallGoesOnByItself(t *testing.T) {
	h := yesHarness(t)
	ctx := context.Background()
	talkDeploy(t, h, installThat)
	stage := func(change func(*cellv1.Deploy)) {
		t.Helper()
		var d cellv1.Deploy
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "deploy-x"}, &d); err != nil {
			t.Fatal(err)
		}
		change(&d)
		if err := h.kube.Update(ctx, &d); err != nil {
			t.Fatal(err)
		}
	}
	// hears is what the conversation hears of it, once for each step.
	hears := func(want string) {
		t.Helper()
		before := ""
		if r := h.taskNow("talk").Status.Reply; r != nil {
			before = r.Text
		}
		for range 2 {
			if err := h.server.tellDeploys(ctx); err != nil {
				t.Fatal(err)
			}
			got := ""
			if r := h.taskNow("talk").Status.Reply; r != nil && r.Text != before {
				got = r.Text
			}
			if (want == "") != (got == "") || !strings.Contains(got, want) {
				t.Errorf("heard %q, want %q", got, want)
			}
			if want != "" {
				h.answered("talk", cellv1.RunSucceeded)
				before, want = got, ""
			}
		}
	}
	// reads is what its agent reads there of how it goes on (E-943).
	reads := func(want string) {
		t.Helper()
		_, body := h.do("GET", "/v0/deploys/deploy-x", "agent", nil)
		if got, _ := field(body, "goesOn").(string); !strings.Contains(got, want) {
			t.Errorf("how it goes on: %v, want %q", body, want)
		}
		if _, body := h.do("GET", "/v0/deploys/deploy-x", "admin", nil); field(body, "goesOn") != nil {
			t.Errorf("a person reads what is for the agent: %v", body)
		}
	}
	h.phase("talk", cellv1.RunRunning, "")
	reads("wakes you here once it is read, and start it then. Their asking for it was the yes to all of it: say what happens now, and name no approval")
	h.answered("talk", cellv1.RunSucceeded)
	hears("")
	stage(func(d *cellv1.Deploy) {
		d.Status.Stage, d.Status.Summary = cellv1.DeployUnderstood, "A static site."
	})
	h.phase("talk", cellv1.RunRunning, "")
	hears("") // its agent is at work
	h.answered("talk", cellv1.RunSucceeded)
	hears("The install of menu (deploy deploy-x) is read.")

	start := func(words string, body map[string]any) bool {
		t.Helper()
		h.asked = words
		defer func() { h.asked = "" }()
		code, got := h.do("POST", "/v0/operations/startDeploy", "agent", map[string]any{"path": map[string]any{"name": "deploy-x"}, "body": body})
		if code == 200 {
			if step := nth(field(got, "steps"), 0); field(step, "outcome") != "done" {
				t.Fatalf("start: %v", got)
			}
		} else if code != 202 {
			t.Fatalf("start: %d %v", code, got)
		}
		task := h.taskNow("talk")
		if task.Status.Proposal != nil {
			task.Status.Proposal = nil
			if err := h.kube.Status().Update(ctx, task); err != nil {
				t.Fatal(err)
			}
		}
		return code == 200
	}
	h.phase("talk", cellv1.RunRunning, "")
	for why, body := range map[string]map[string]any{
		"open to all, though it is for one group": {"name": "e2e-zip", "mode": "company"},
		"another group": {"name": "e2e-zip", "mode": "company", "groups": []string{GroupAdmins, "hr"}},
		"no sign-in":    {"name": "e2e-zip", "mode": "company", "groups": []string{GroupAdmins}, "setup": map[string]any{"login": "none"}},
	} {
		if start("Installier das", body) {
			t.Errorf("%s: started without a yes", why)
		}
	}
	// Whatever part of the message the agent quotes.
	if !start("Installier das", map[string]any{"name": "e2e-zip", "mode": "company", "groups": []string{GroupAdmins}}) {
		t.Error("the request is the yes to start it")
	}
	reads("wakes you here once it runs or needs something")
	h.answered("talk", cellv1.RunSucceeded)
	hears("")

	spec := installed("e2e-zip", "proxy").Spec
	spec.Access.Groups = []string{GroupAdmins}
	spec.Source.Image.Repository = cell.AppRegistry + "/apps/e2e-zip" // built of the archive
	install := func(name string, change func(*cellv1.AppSpec)) {
		t.Helper()
		next := *spec.DeepCopy()
		change(&next)
		raw, err := json.Marshal(next)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.kube.Create(ctx, &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.Now(), Labels: map[string]string{cellv1.LabelDeploy: "deploy-x"}},
			Spec: cellv1.ChangeRequestSpec{App: "e2e-zip", Action: "install", Patch: &apiextensionsv1.JSON{Raw: raw}, Reason: "deploy",
				Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}, Approval: cellv1.Approval{Required: true}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}); err != nil {
			t.Fatal(err)
		}
	}
	install("plain", func(s *cellv1.AppSpec) { yes := true; s.Needs.Internet = &yes }) // as read
	install("packed", func(s *cellv1.AppSpec) { s.Needs.Database = &cellv1.Database{Engine: "postgres"}; s.UsedFor = "Menu" })
	var packed cellv1.ChangeRequest // the packer worked it out in a task of its own
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "packed"}, &packed); err != nil {
		t.Fatal(err)
	}
	packed.Spec.Requester, packed.Spec.Task = cellv1.Requester{Kind: "Agent", Name: "packer"}, "deploy-x-package"
	if err := h.kube.Update(ctx, &packed); err != nil {
		t.Fatal(err)
	}
	install("ports", func(s *cellv1.AppSpec) { s.Access.Ports = []cellv1.Port{{Port: 2222}} })
	install("everyone", func(s *cellv1.AppSpec) { s.Access.Groups = nil })
	install("mail", func(s *cellv1.AppSpec) { s.Needs.Mailboxes = true })
	stage(func(d *cellv1.Deploy) {
		d.Status.Stage, d.Status.Change = cellv1.DeployWaitingForApproval, "plain"
	})
	hears("The install of e2e-zip (deploy deploy-x) is prepared as change plain.")
	h.phase("talk", cellv1.RunRunning, "")
	for change, want := range map[string]bool{"plain": true, "packed": true, "ports": false, "everyone": false, "mail": false} {
		h.asked = installThat
		code, body := h.do("POST", "/v0/operations/approveChange", "agent", map[string]any{"path": map[string]any{"name": change}})
		h.asked = ""
		cr, err := h.server.change(ctx, change)
		if err != nil {
			t.Fatal(err)
		}
		if got := cr.Spec.Approval.Decision == "Approved"; got != want || !want && (code != 409 || !strings.Contains(string(mustJSON(body)), "a clear yes here is enough")) {
			t.Errorf("%s: approved %v, want %v: %d %v", change, got, want, code, body)
		}
	}
	h.answered("talk", cellv1.RunSucceeded)
	stage(func(d *cellv1.Deploy) {
		d.Status.Stage, d.Status.URL = cellv1.DeployReady, "https://e2e-zip.cell.test"
	})
	hears("it runs at https://e2e-zip.cell.test")
	stage(func(d *cellv1.Deploy) {
		if len(d.Annotations) != 0 {
			t.Errorf("it is over: %v", d.Annotations)
		}
	})
	if h.taskNow("talk").Annotations[newsAnnotation] == "" {
		t.Error("the end reaches a person who is away")
	}
}

// A yes typed there installs what waits.
func TestYesToAnInstall(t *testing.T) {
	h := yesHarness(t)
	ctx := context.Background()
	talkDeploy(t, h, "Installier das")
	raw := mustJSON(installed("menu", "proxy").Spec)
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits", CreationTimestamp: metav1.NewTime(time.Now().Add(time.Hour)), Labels: map[string]string{cellv1.LabelDeploy: "deploy-x"}},
		Spec:   cellv1.ChangeRequestSpec{App: "menu", Action: "install", Patch: &apiextensionsv1.JSON{Raw: raw}, Reason: "deploy", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}, Approval: cellv1.Approval{Required: true}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	if err := h.kube.Create(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": "Ja"}); code != 200 {
		t.Fatalf("yes: %d %v", code, body)
	}
	if got, err := h.server.change(ctx, "waits"); err != nil || got.Spec.Approval.Decision != "Approved" {
		t.Errorf("a yes installs it: %+v %v", got.Spec.Approval, err)
	}
}
