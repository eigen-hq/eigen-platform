package api

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Where the agent cannot go on, a person comes in with what was found
// (E-556): the cell's other admins, or the host's support; with what to do
// instead where neither can be reached.
func TestHandOver(t *testing.T) {
	stuck := pendingTask("ask-mail")
	stuck.Spec.Kind, stuck.Spec.Input = "ask", "Something is wrong with the mails\nsince Monday"
	stuck.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	stuck.Status = cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount, Answer: &cellv1.TaskAnswer{
		Summary: "Mail runs; I could not find the cause.", Understood: "A mail did not arrive.",
		Findings: []cellv1.TaskFinding{{Claim: "No mail bounced today", Status: "ruledOut"}}}}
	h := newHarness(t, stuck, config("cell-config", map[string]string{"domain": "example.org"}))
	var sent [][2]string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		sent = append(sent, [2]string{strings.Join(to, ",") + " " + subject, body})
		return nil
	}
	hand := func(token string, body map[string]any) (int, any) {
		t.Helper()
		return h.do("POST", "/v0/tasks/ask-mail/handover", token, body)
	}
	if code, body := hand("admin", map[string]any{"to": "admins"}); code != 409 || field(body, "code") != "no-mail" {
		t.Errorf("without mail: %d %v", code, body)
	}
	if err := h.kube.Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}); err != nil {
		t.Fatal(err)
	}
	if code, body := hand("admin", map[string]any{"to": "admins"}); code != 409 || field(body, "code") != "no-admin" {
		t.Errorf("the only admin: %d %v", code, body)
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["jonas"] = keycloak.User{UID: "uid-jonas", Username: "jonas", Name: "Jonas Kraemer", Email: "jonas@example.org", Active: true, Groups: []string{GroupAdmins}}
	ident.users["lea"] = keycloak.User{UID: "uid-lea", Username: "lea", Email: "lea@example.org", Active: true}
	code, body := hand("admin", map[string]any{"to": "admins", "note": "She needs it today."})
	if code != 200 || field(body, "names").([]any)[0] != "Jonas Kraemer" || len(sent) != 1 {
		t.Fatalf("to admins: %d %v %v", code, body, sent)
	}
	if !strings.HasPrefix(sent[0][0], "jonas@example.org admin-user needs your help: Something is wrong with the mails") ||
		!strings.Contains(sent[0][1], "How the agent understood it: A mail did not arrive.") || !strings.Contains(sent[0][1], "- Not the reason: No mail bounced today") ||
		!strings.Contains(sent[0][1], "admin-user adds: She needs it today.") || !strings.Contains(sent[0][1], "/agents/ask-mail") {
		t.Errorf("the mail: %q", sent[0])
	}
	if code, body := hand("admin", map[string]any{"to": "support"}); code != 409 || field(body, "code") != "no-support" {
		t.Errorf("nobody hosts it: %d %v", code, body)
	}
	if err := h.kube.Create(context.Background(), config(cell.HostingProfile, map[string]string{"supportName": "Example support", "supportEmail": "help@hosting.example"})); err != nil {
		t.Fatal(err)
	}
	if code, body := hand("admin", map[string]any{"to": "support"}); code != 200 || field(body, "names").([]any)[0] != "Example support" ||
		!strings.HasPrefix(sent[1][0], "help@hosting.example ") || !strings.Contains(sent[1][1], "ask an admin of the cell to let you in") {
		t.Errorf("to support: %d %v %v", code, body, sent[1:])
	}
	// The task's own agent says what it checked: mid-run the answer is
	// not written yet. Support is a person's call.
	h.agentTask = "ask-mail"
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "ask-mail"}, stuck); err != nil {
		t.Fatal(err)
	}
	stuck.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	if err := h.kube.Status().Update(context.Background(), stuck); err != nil {
		t.Fatal(err)
	}
	code, body = hand("agent", map[string]any{"to": "admins", "understood": "Mail to one customer does not arrive.", "checked": []string{"Test mail out arrived (step 2)"}})
	if code != 200 || len(sent) != 3 || !strings.Contains(sent[2][1], "How the agent understood it: Mail to one customer does not arrive.") ||
		!strings.Contains(sent[2][1], "- Test mail out arrived (step 2)") {
		t.Errorf("the agent's handover: %d %v %q", code, body, sent[2:])
	}
	if code, _ := hand("agent", map[string]any{"to": "support"}); code != 403 {
		t.Errorf("the agent to support: %d", code)
	}
	h.agentTask = agentWork
	if code, _ := hand("agent", map[string]any{"to": "admins"}); code != 403 {
		t.Errorf("another task's agent: %d", code)
	}
	// A private task is its person's to hand over.
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "ask-mail"}, stuck); err != nil {
		t.Fatal(err)
	}
	stuck.Spec.Requester = cellv1.Requester{Kind: "Human", Name: "jonas", ID: "uid-jonas"}
	metav1.SetMetaDataAnnotation(&stuck.ObjectMeta, cellv1.PrivateAnnotation, "true")
	if err := h.kube.Update(context.Background(), stuck); err != nil {
		t.Fatal(err)
	}
	if code, _ := hand("admin", map[string]any{"to": "admins"}); code != 403 {
		t.Errorf("another's private task: %d", code)
	}
	if code, _ := hand("viewer", map[string]any{"to": "admins"}); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
}
