package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Nobody but the API can tell that the operator stopped (E-1054): once, also
// when the API starts anew, not while an update replaces it or right after the
// cell was off, and once more when it is back for good.
func TestStoppedOperatorIsTold(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	object := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	checked := func(at time.Time) map[string]string {
		raw, _ := json.Marshal(health.Status{State: health.StateOK, Checked: at})
		return map[string]string{health.Key: string(raw)}
	}
	state := object(health.ConfigMap, checked(t0.Add(-24*time.Hour)))
	run, _ := json.Marshal(cell.PlatformUpdateResult{State: cell.PlatformUpdating, At: t0})
	update := object(cell.PlatformUpdates, map[string]string{"result": string(run)})
	h := newHarness(t, state, update, object("cell-config", map[string]string{"domain": "example.org"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()})
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"ann": {Username: "ann", Email: "ann@example.org", Groups: []string{cell.AdminGroup}, Active: true},
	}
	var sent []string
	var down error
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		if down == nil {
			sent = append(sent, strings.Join(to, ",")+"|"+subject+"|"+body)
		}
		return down
	}
	watch := h.server.watchChecks()
	// pass looks every minute from one time to another, and says what went out.
	pass := func(from, to int, alive bool) string {
		t.Helper()
		sent = nil
		for m := from; m <= to; m++ {
			now := t0.Add(time.Duration(m) * time.Minute)
			h.server.Now = func() time.Time { return now }
			if alive {
				state.Data = checked(now)
				if err := h.kube.Update(ctx, state); err != nil {
					t.Fatal(err)
				}
			}
			if err := watch(ctx); err != nil && down == nil {
				t.Fatal(err)
			}
		}
		return strings.Join(sent, "\n")
	}
	if got := pass(0, 60, false); got != "" {
		t.Fatalf("while an update runs: %s", got)
	}
	update.Data = nil
	if err := h.kube.Update(ctx, update); err != nil {
		t.Fatal(err)
	}
	watch = h.server.watchChecks()
	if got := pass(61, 72, false); got != "" {
		t.Fatalf("the API just started, the operator may too: %s", got)
	}
	// The mail server is away as well: it gets the news from here, as the
	// operator brings nobody anything now.
	down = errors.New("connection refused")
	if got := pass(73, 75, false); got != "" {
		t.Fatal(got)
	}
	down = nil
	if got := pass(76, 200, false); len(sent) != 1 || !strings.HasPrefix(got, "ann@example.org|Your cell has stopped looking after itself|") ||
		!strings.Contains(got, "Since 2026-12-22 22:00 UTC your cell has not checked itself.") || !strings.Contains(got, "restart the cell's first machine") {
		t.Fatalf("a stopped operator: %q", sent)
	}
	watch = h.server.watchChecks()
	if got := pass(201, 260, false); got != "" {
		t.Fatalf("told again after the API started anew: %s", got)
	}
	const week = 7 * 24 * 60
	if pass(week+70, week+90, false); len(sent) != 1 || !strings.Contains(sent[0], "has stopped looking after itself|") {
		t.Fatalf("a week later: %q", sent)
	}
	if got := pass(week+261, week+265, true) + pass(week+266, week+270, false); got != "" {
		t.Fatalf("back for a moment: %s", got)
	}
	if got := pass(week+271, week+300, true); len(sent) != 1 || !strings.HasPrefix(got, "ann@example.org|Your cell looks after itself again|") {
		t.Fatalf("back: %q", sent)
	}
	if got := pass(week+301, week+311, false); got != "" {
		t.Fatalf("a short stop: %s", got)
	}
	if pass(week+312, week+330, false); len(sent) != 1 {
		t.Fatalf("a new stop is told anew: %q", sent)
	}
}
