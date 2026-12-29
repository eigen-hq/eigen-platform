package controller

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What applied itself goes to IT once a day, each change once; a quiet
// cell mails nothing (E-237); times are in the cell's time zone (E-416).
func TestSummary(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	change := func(name, by string, ended time.Duration) *cellv1.ChangeRequest {
		at := metav1.NewTime(now.Add(-ended))
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.ChangeRequestSpec{App: "wiki", Action: "restart", Task: "t-1", Reason: "It\n\nhung.",
				Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Decision: "Approved", By: by}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, FinishedAt: &at}}
	}
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	c := fakeClient(change("recent", cellv1.PolicyAutonomy, time.Hour), change("decided", "admin-user", 30*time.Hour),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.com"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.Updates}, Data: map[string]string{"timeZone": "Australia/Sydney"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-mail"}, Data: m.Data()})
	sydney, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	s := &Summary{Client: c, Reader: c,
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, _, body string) error {
			bodies = append(bodies, body)
			return nil
		}}
	if err := s.Summarize(ctx, now); err != nil || len(bodies) != 0 {
		t.Fatalf("with the oldest an hour old: %v %v", err, bodies)
	}
	if err := c.Create(ctx, change("old", cellv1.PolicyAutonomy, 25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// The same update of many apps is one line (E-1641).
	for i, app := range []string{"mika-a", "mika-b", "mika-c", "mika-d", "mika-e", "mika-f", "mika-a"} {
		cr := change("update-"+strconv.Itoa(i), cellv1.PolicyUpdates, 2*time.Hour)
		cr.Spec.App, cr.Spec.Reason, cr.Labels = app, "Update "+app+" from 1.1.1 to 1.1.2", map[string]string{cell.LabelUpdateTo: "1.1.2"}
		if err := c.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Summarize(ctx, now); err != nil || len(bodies) != 1 {
		t.Fatalf("with one a day old: %v %v", err, bodies)
	}
	if b := bodies[0]; !strings.Contains(b, "- wiki (") || !strings.Contains(b, "\n  Restarted. By the agent ops. It hung. 2 times.\n") ||
		strings.Count(b, "\n- ") != 1 || !strings.Contains(b, "- mika-a, mika-b, mika-c, mika-d and 2 more (") || !strings.Contains(b, "\n  Updated to version 1.1.2. 7 times.\n") ||
		!strings.Contains(b, "https://console.cell.example.com/changes") || strings.Contains(b, "t-1") ||
		// The time as the office in Sydney reads it, UTC beside it (E-426).
		!strings.Contains(b, now.Add(-time.Hour).In(sydney).Format("2006-01-02 15:04 MST")+" (") {
		t.Errorf("summary: %s", b)
	}
	for _, name := range []string{"recent", "old"} {
		var cr cellv1.ChangeRequest
		if err := c.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil || cr.Annotations[SummarizedAnnotation] == "" {
			t.Errorf("%s not marked: %v %v", name, cr.Annotations, err)
		}
	}
	if err := s.Summarize(ctx, now.Add(48*time.Hour)); err != nil || len(bodies) != 1 {
		t.Errorf("listed again: %v %v", err, bodies)
	}
}

// The summary's first pass runs as the operator starts, before any
// controller has asked the operator's cache for ChangeRequests: it reads
// them from the API server, not from that cache.
func TestSummaryBeforeTheCache(t *testing.T) {
	ca, err := cache.New(restCfg, cache.Options{Scheme: k8s.Scheme(), ReaderFailOnMissingInformer: true})
	if err != nil {
		t.Fatal(err)
	}
	cached, err := client.New(restCfg, client.Options{Scheme: k8s.Scheme(), Cache: &client.CacheOptions{Reader: ca}})
	if err != nil {
		t.Fatal(err)
	}
	s := &Summary{Client: cached, Reader: k8s, Recipients: func(context.Context) ([]cell.Reader, error) { return nil, nil }}
	if err := s.Summarize(context.Background(), time.Now()); err != nil {
		t.Error(err)
	}
}
