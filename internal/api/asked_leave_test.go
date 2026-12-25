package api

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// Closing somebody's access, which deletes their own apps with their data
// for good, runs at once only for an admin who asked for that: an agent that
// read a hostile text gets no further on a request that merely names the
// person, nor to an earlier time or their mailbox.
func TestSomebodyLeavesOnlyWhenAsked(t *testing.T) {
	january := time.Date(2027, 1, 31, 16, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		words   string
		at      time.Time // in two minutes when empty
		mailbox string
		atOnce  bool
	}{
		{"Put Ben into Sales.", january, "", false},
		{"Put Ben into Sales.", time.Time{}, "goes", false},
		{"Ben needs a second calendar.", time.Time{}, "", false},
		{"Set up a mailbox for Ben please.", time.Time{}, "", false},
		{"Leave Ben in Sales.", january, "", false},
		{"Ben is on parental leave from 31 January", january, "", false},
		{"Es geht um Ben: er braucht einen Kalender.", january, "", false},
		{"Ben leaves on 31 January at 17:00", january, "", true},
		{"Ben is leaving the company, his last day is 31 January.", january, "", true},
		{"Please close the account of Ben on 31 January.", january, "", true},
		{"Ben verlässt uns am 31. Januar.", january, "", true},
		{"Ben hat zum 31. Januar gekündigt.", january, "", true},
		{"Ben hört am 31. Januar auf.", january, "", true},
		{"Ben geht am 31. Januar.", january, "", true},
		{"Ben leaves today.", time.Time{}, "", true},
		{"Ben leaves on 31 January at 17:00", time.Time{}, "", false},
		{"Ben leaves on 31 January at 17:00", january, "goes", false},
		{"Ben leaves on 31 January, delete the mailbox too.", january, "goes", true},
	} {
		h := yesHarness(t)
		h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
		if err := h.kube.Create(t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
			Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}); err != nil {
			t.Fatal(err)
		}
		h.ask(c.words)
		at := c.at
		if at.IsZero() {
			at = h.server.now().Add(2 * time.Minute)
		}
		body := map[string]any{"at": at}
		if c.mailbox != "" {
			body["mailbox"] = c.mailbox
		}
		code, got := h.do("PUT", "/v0/users/ben/leave", "agent", body)
		if set := h.server.Identity.(*fakeIdentity).users["ben"].Leave != nil; set != c.atOnce || !set && code != 202 {
			t.Errorf("%q, %v: %d %v; ben's access closes: %v, want %v", c.words, body, code, got, set, c.atOnce)
		}
	}
}
