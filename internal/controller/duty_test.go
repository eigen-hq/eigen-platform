package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// Whoever counts on an assistant that comes by hears once when it stays
// away, and warnings wait for its next visit while it comes (E-893).
func TestDutyStaysAway(t *testing.T) {
	ctx := context.Background()
	last := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	raw, _ := json.Marshal(cell.Duty{ID: "uid-anna", Name: "anna", Since: last.Add(-240 * time.Hour), Before: last.Add(-6 * time.Hour), Last: last})
	config := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	models := config(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: `{"configured":false,"providers":[]}`})
	c := fakeClient(healthScheme(), config("cell-config", map[string]string{"domain": "example.com"}), config(cell.DutyConfig, map[string]string{cell.DutyKey: string(raw)}), models,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-mail"}, Data: m.Data()})
	var mails []string
	h := &HealthChecker{Client: c, Reader: c,
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "anna@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
			mails = append(mails, subject+"\n"+body)
			return nil
		}}
	check := func(at time.Time) health.Status {
		t.Helper()
		if err := h.Check(ctx, at); err != nil {
			t.Fatal(err)
		}
		st, err := health.Load(ctx, c, at)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	missing := func(st health.Status) bool {
		for _, f := range st.Findings {
			if f.ID == health.DutyID {
				return true
			}
		}
		return false
	}

	w := &WarningReconciler{Client: c, Reader: c}
	if st := check(last.Add(48 * time.Hour)); missing(st) || len(mails) != 0 {
		t.Fatalf("two days away is a weekend: %v", mails)
	}
	if p, err := w.patience(ctx, "memory/notes", last.Add(time.Hour)); err != nil || p != 7*time.Hour {
		t.Errorf("a warning waits for the next visit: %s, %v", p, err)
	}
	if p, _ := w.patience(ctx, "backup/notes", last.Add(time.Hour)); p != warnFor {
		t.Errorf("data at risk waits for nobody: %s", p)
	}

	if says, _ := looksInto(ctx, c, "The Ops agent", last.Add(time.Hour)); !strings.HasPrefix(says, "The AI assistant of anna looks into it on its next visit") {
		t.Errorf("who looks into it: %q", says)
	}

	late := last.Add(73 * time.Hour)
	if st := check(late); !missing(st) || len(mails) != 1 || !strings.Contains(mails[0], "The AI assistant of anna looked after the cell's work.") {
		t.Fatalf("it stays away: %v", mails)
	}
	if check(late.Add(time.Minute)); len(mails) != 1 {
		t.Errorf("told twice: %v", mails)
	}
	if p, _ := w.patience(ctx, "memory/notes", late); p != warnFor {
		t.Errorf("nobody comes, so nobody is waited for: %s", p)
	}
	if says, _ := looksInto(ctx, c, "The Ops agent", late); !strings.HasPrefix(says, "Nobody looks into it") {
		t.Errorf("a mail promises somebody who stays away: %q", says)
	}
	// With a model of its own the cell misses nobody.
	models.Data[cell.ModelsStatusKey] = `{"configured":true,"providers":[]}`
	if err := c.Update(ctx, models); err != nil {
		t.Fatal(err)
	}
	if st := check(late.Add(2 * time.Minute)); missing(st) {
		t.Error("it misses an assistant it does not need")
	}
	if says, _ := looksInto(ctx, c, "The Ops agent", late); !strings.HasPrefix(says, "The Ops agent is already looking into it") {
		t.Errorf("the agents think for themselves: %q", says)
	}
}
