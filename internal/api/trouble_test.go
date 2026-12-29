package api

import (
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

func TestTroubleReadsLikeAPerson(t *testing.T) {
	app := func(version string, conds ...metav1.Condition) *cellv1.App {
		return &cellv1.App{Spec: cellv1.AppSpec{Title: "Vikunja"}, Status: cellv1.AppStatus{Phase: cellv1.PhaseNeedsAttention, Version: version, Conditions: conds}}
	}
	at := metav1.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	down := metav1.Condition{LastTransitionTime: at, Type: "Ready", Status: metav1.ConditionFalse, Reason: "Unhealthy", Message: `object storage: Get "http://cell-s3:3903": connection refused`}
	failed := metav1.Condition{Type: "LastChangeSucceeded", Status: metav1.ConditionFalse, Reason: "ChangeFailed", Message: "change vikunja-u1: RolledBack (The update of Vikunja stopped after 5 minutes. Details: exit 1)"}
	up := metav1.Condition{Type: "Ready", Status: metav1.ConditionTrue}
	waits := metav1.Condition{Type: "PartsReady", Status: metav1.ConditionFalse, Reason: "Waiting", Message: "mail: not ready"}
	for name, c := range map[string]struct {
		app  *cellv1.App
		want *trouble
	}{
		"never ran":                       {app("", down, failed), &trouble{Error: "Vikunja did not start", Detail: "The cell's file storage does not answer. The cell keeps trying by itself, and Vikunja opens as soon as that works.", Raw: `Get "http://cell-s3:3903": connection refused`}},
		"down":                            {app("2", down), &trouble{Error: "Vikunja is down", Detail: "The cell's file storage does not answer. Its data stays where it is, and the cell keeps trying by itself.", Raw: `Get "http://cell-s3:3903": connection refused`}},
		"a change":                        {app("2", up, failed), &trouble{Error: "The last change to Vikunja did not go through", Detail: "The update of Vikunja stopped after 5 minutes. It still runs.", Change: "vikunja-u1", Raw: "exit 1"}},
		"a part of it is missing":         {app("2", up, waits), &trouble{Error: "Vikunja runs, but a part of it is missing", Detail: "The cell's mail server did not set up its mail. Vikunja still runs, and the cell keeps trying by itself.", Raw: "not ready"}},
		"a certificate has its own words": {app("2", metav1.Condition{Type: "Ready", Status: metav1.ConditionFalse, Reason: "CertificatePending", Message: "certificate: x"}), nil},
	} {
		got := troubleOf(c.app)
		if got != nil {
			// Only an app that stopped says since when (E-906).
			if stopped := got.Change == "" && !strings.Contains(got.Error, " runs, "); stopped != (got.Since != nil && got.Since.Equal(at.Time)) {
				t.Errorf("%s: since %v", name, got.Since)
			}
			got.Since = nil
		}
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
