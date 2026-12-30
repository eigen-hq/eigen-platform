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

// Asked while the cell has no AI, a question waits (E-1870): the admins hear
// of it once and without its words, whoever asked gets the answer by mail
// too, and once an AI is connected nothing asks for one any more.
func TestAskedWithoutAI(t *testing.T) {
	ctx := context.Background()
	asked := func(name, person string) *cellv1.Task {
		q := askedBy(name, person)
		q.Status = cellv1.TaskStatus{Phase: cellv1.RunPending}
		return q
	}
	h := newHarness(t, asked("own", "admin-user"), config("cell-config", map[string]string{"domain": "example.org"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: map[string][]byte{"host": []byte("mail.example.com"), "port": []byte("587"), "from": []byte("cell@example.com")}})
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"admin-user": {UID: "uid-admin-user", Username: "admin-user", Email: "admin@example.com", Groups: []string{GroupAdmins}, Active: true},
		"ben":        {UID: "uid-ben", Username: "ben", Name: "Ben Koch", Email: "ben@example.com", Active: true},
		"clara":      {UID: "uid-clara", Username: "clara", Name: "Clara Vogt", Email: "clara@example.com", Active: true}}
	var mails []string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		mails = append(mails, strings.Join(to, ",")+"|"+subject+"|"+body)
		return nil
	}
	waits := func() map[string]any {
		t.Helper()
		_, body := h.do("GET", "/v0/inbox", "admin", nil)
		items, _ := field(body, "items").([]any)
		for _, x := range items {
			if i := x.(map[string]any); i["kind"] == "ai" {
				return i
			}
		}
		return nil
	}
	tell := func(want int) {
		t.Helper()
		if err := h.server.tellAI(ctx); err != nil || len(mails) != want {
			t.Fatalf("%d mails, want %d: %v %q", len(mails), want, err, mails)
		}
	}

	// An admin connects one where they asked.
	tell(0)
	if i := waits(); i != nil {
		t.Errorf("their own question asks the admin again: %v", i)
	}

	for _, q := range []*cellv1.Task{asked("first", "ben"), asked("second", "clara")} {
		if err := h.kube.Create(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	tell(1)
	tell(1)
	if m := mails[0]; !strings.HasPrefix(m, "admin@example.com|") || !strings.Contains(m, "console.example.org/ai") || strings.Contains(m, "leave do I have") {
		t.Errorf("the mail: %s", m)
	}
	for _, name := range []string{"first", "second"} {
		if h.taskNow(name).Annotations[newsAnnotation] == "" {
			t.Errorf("the answer to %s does not reach them by mail", name)
		}
	}
	if i := waits(); i == nil || !strings.Contains(i["means"].(string), "Ben Koch") || !strings.Contains(i["means"].(string), "Clara Vogt") {
		t.Errorf("the inbox: %v", i)
	}

	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus},
		Data: map[string]string{cell.ModelsStatusKey: `{"configured":true,"model":"anthropic/m1","providers":[{"name":"anthropic","provider":"anthropic","model":"m1"}]}`}}); client.IgnoreAlreadyExists(err) != nil {
		t.Fatal(err)
	}
	if i := waits(); i != nil {
		t.Errorf("with an AI it still asks: %v", i)
	}
}
