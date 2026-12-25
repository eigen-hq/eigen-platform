package controller

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// An AI provider that refuses the cell is one finding and one mail with what
// to do (E-1055), no task for an agent, and gone once it answers again.
func TestProviderRefuses(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	config := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	refused := config(cell.ModelsRefused, map[string]string{"first": `{"reason":"refused","since":"2026-12-21T08:00:00Z","last":"2026-12-21T08:00:00Z"}`, "removed": `{"reason":"refused"}`})
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	c := fakeClient(healthScheme(), config("cell-config", map[string]string{"domain": "example.com"}), refused,
		config(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: `{"configured":true,"providers":[{"name":"first"},{"name":"second"}]}`}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-mail"}, Data: m.Data()})
	var mails []string
	h := &HealthChecker{Client: c, Reader: c,
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "anna@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
			mails = append(mails, subject+"\n"+body)
			return nil
		}}
	check := func() []health.Finding {
		t.Helper()
		now = now.Add(time.Minute)
		if err := h.Check(ctx, now); err != nil {
			t.Fatal(err)
		}
		st, err := health.Load(ctx, c, now)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(st.Needs(), func(f health.Finding) bool { return !strings.HasPrefix(f.ID, health.ModelsID) })
	}
	for range 2 {
		if f := check(); len(f) != 1 || f[0].Component != "first" || len(mails) != 1 || !strings.HasPrefix(mails[0], "The AI provider first refuses the cell\n") {
			t.Fatalf("the key is refused: %+v, mails %q", f, mails)
		}
	}
	for _, want := range []string{"no longer takes the key", "second answers in its place", "make a new key", "https://console.example.com/ai"} {
		if !strings.Contains(mails[0], want) {
			t.Errorf("the mail does not say %q: %s", want, mails[0])
		}
	}
	// Nobody else is left, and another reason.
	refused.Data = map[string]string{"first": `{"reason":"credit","last":"2026-12-21T09:00:00Z"}`, "second": `{"reason":"unknown","last":"2026-12-21T09:00:00Z"}`}
	if err := c.Update(ctx, refused); err != nil {
		t.Fatal(err)
	}
	if f := check(); len(f) != 2 || len(mails) != 2 || !strings.Contains(mails[1], "choose another model for second") || !strings.Contains(f[0].Detail, "add credit") || !strings.Contains(f[0].Detail, "waits") {
		t.Errorf("both refuse: %+v, mails %q", f, mails)
	}
	// One answers again, and nobody called the other for a day.
	refused.Data = map[string]string{"first": `{"reason":"credit","last":"2026-12-20T09:00:00Z"}`}
	if err := c.Update(ctx, refused); err != nil {
		t.Fatal(err)
	}
	if f := check(); len(f) != 0 || len(mails) != 2 {
		t.Errorf("neither refuses now: %+v, mails %q", f, mails)
	}
	var tasks cellv1.TaskList
	if err := c.List(ctx, &tasks); err != nil || slices.ContainsFunc(tasks.Items, func(t cellv1.Task) bool {
		return strings.Contains(t.Annotations[cellv1.AnnotationFinding], health.ModelsID)
	}) {
		t.Errorf("an agent looks into it: %v", err)
	}
}
