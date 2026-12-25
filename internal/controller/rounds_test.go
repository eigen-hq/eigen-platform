package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An agent looks after the cell on Monday morning without anyone asking, and
// its letter goes to IT once (E-891).
func TestRounds(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = cellv1.AddToScheme(scheme)
	system := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	monday := time.Date(2026, 12, 21, 5, 2, 0, 0, time.UTC) // 06:02 in Berlin
	models := system(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: `{"configured":false}`})
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops"}, Spec: cellv1.AgentSpec{Kinds: []string{"ask", "round"}, Apps: []string{"*"}, Tools: []string{"*"}}}
	c := fakeClient(scheme, models, ops,
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki", CreationTimestamp: metav1.NewTime(monday.AddDate(0, -1, 0))}},
		&cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "round-20261214", CreationTimestamp: metav1.NewTime(monday.AddDate(0, 0, -7))}, Spec: cellv1.TaskSpec{Kind: cellv1.TaskRound}, Status: cellv1.TaskStatus{Phase: cellv1.RunFailed}},
		system("cell-config", map[string]string{"domain": "cell.example.com"}),
		system(cell.Updates, map[string]string{"timeZone": "Europe/Berlin"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-mail"}, Data: cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}.Data()})
	type mail struct{ subject, body string }
	var sent []mail
	r := &Rounds{Client: c, Reader: c,
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
			sent = append(sent, mail{subject, body})
			return nil
		}}
	look := func(now time.Time) *cellv1.Task {
		t.Helper()
		if err := r.Look(ctx, now); err != nil {
			t.Fatal(err)
		}
		var list cellv1.TaskList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		for i := range list.Items {
			if list.Items[i].Name == "round-20261221" {
				return &list.Items[i]
			}
		}
		return nil
	}
	if look(monday) != nil {
		t.Fatal("a round without an AI")
	}
	models.Data[cell.ModelsStatusKey] = `{"configured":true}`
	if err := c.Update(ctx, models); err != nil {
		t.Fatal(err)
	}
	if look(monday.Add(-10*time.Minute)) != nil {
		t.Fatal("a round before six")
	}
	task := look(monday)
	if task == nil || task.Spec.Requester.Kind != "Operator" || task.Spec.App != "" || task.Annotations[cellv1.AnnotationAssistant] != "false" {
		t.Fatalf("Monday's round: %+v", task)
	}
	look(monday.Add(5 * time.Minute))
	if len(sent) != 0 {
		t.Fatalf("a mail without a letter: %v", sent)
	}

	// Somebody answered it before the mail went out, in private: the others
	// get the letter as it was written (E-1039).
	at := metav1.NewTime(monday.Add(20 * time.Minute))
	task.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Private: true, SaidBy: &cellv1.Requester{Kind: "Human", Name: "anna", ID: "uid-anna"},
		Answer: &cellv1.TaskAnswer{Summary: "Your doctor wrote."}, Letter: &cellv1.TaskLetter{Run: 1, At: at, Answer: cellv1.TaskAnswer{
			Summary:  "All runs. **Paperless** fills its disk by the end of January [step 4].",
			Findings: []cellv1.TaskFinding{{Claim: "I gave the wiki more memory [steps 7, 8].", Status: "confirmed"}, {Claim: "Nobody broke in.", Status: "ruledOut"}},
			Options:  []cellv1.TaskOption{{Title: "Give Paperless 20 GB more", Why: "Else it takes no scans from then on."}}}}}
	if err := c.Status().Update(ctx, task); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		look(at.Add(5 * time.Minute))
	}
	if len(sent) != 1 || sent[0].subject != "I looked after your IT and recommend something" {
		t.Fatalf("the letter: %v", sent)
	}
	for _, want := range []string{"All runs. Paperless fills its disk by the end of January.", "- I gave the wiki more memory.", "- Give Paperless 20 GB more. Else it takes no scans from then on.", "https://console.cell.example.com/agents/round-20261221"} {
		if !strings.Contains(sent[0].body, want) {
			t.Errorf("the letter lacks %q:\n%s", want, sent[0].body)
		}
	}
	// One somebody asked for is read where they asked (E-943).
	asked := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "round-now", CreationTimestamp: metav1.NewTime(at.Add(time.Hour)), Annotations: map[string]string{cellv1.AnnotationAskedBy: "anna"}},
		Spec: task.Spec, Status: *task.Status.DeepCopy()}
	if err := c.Create(ctx, asked); err != nil {
		t.Fatal(err)
	}
	if look(at.Add(65 * time.Minute)); len(sent) != 1 {
		t.Errorf("a letter somebody asked for went out by mail: %v", sent[1:])
	}
	if strings.Contains(sent[0].body, "broke in") || strings.Contains(sent[0].body, "[step") || strings.Contains(sent[0].body, "doctor") {
		t.Errorf("the letter:\n%s", sent[0].body)
	}
}
