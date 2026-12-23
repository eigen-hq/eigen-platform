package cell

import (
	"encoding/json"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Who comes by every weekday is not missed on a Sunday, and one visit says
// nothing about a rhythm yet.
func TestDutyRhythm(t *testing.T) {
	friday := time.Date(2026, 12, 18, 7, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		before, now time.Duration
		rhythm      time.Duration
		missing     bool
	}{
		"the first visit":            {0, 2 * 24 * time.Hour, 24 * time.Hour, false},
		"every hour, away for a day": {time.Hour, 24 * time.Hour, time.Hour, false},
		"workdays, on Sunday":        {24 * time.Hour, 60 * time.Hour, 24 * time.Hour, false},
		"every hour, away four days": {time.Hour, 96 * time.Hour, time.Hour, true},
		"weekly, ten days ago":       {7 * 24 * time.Hour, 10 * 24 * time.Hour, 7 * 24 * time.Hour, false},
		"weekly, three weeks ago":    {7 * 24 * time.Hour, 21 * 24 * time.Hour, 7 * 24 * time.Hour, true},
	} {
		d := Duty{Last: friday}
		if c.before > 0 {
			d.Before = friday.Add(-c.before)
		}
		if got := d.Rhythm(); got != c.rhythm {
			t.Errorf("%s: comes every %s, want %s", name, got, c.rhythm)
		}
		if got := d.Missing(friday.Add(c.now)); got != c.missing {
			t.Errorf("%s: missing %v", name, got)
		}
	}
}

// A round comes for whoever does the agents' work: their own model, or
// somebody's assistant while they have none.
func TestRoundsWithDuty(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, cellv1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops"}, Spec: cellv1.AgentSpec{Kinds: []string{cellv1.TaskRound}, Apps: []string{"*"}}}
	config := func(name, key string, v any) *corev1.ConfigMap {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: SystemNamespace, Name: name}, Data: map[string]string{key: string(raw)}}
	}
	duty := config(DutyConfig, DutyKey, Duty{ID: "1", Name: "anna", Last: time.Now()})
	alone := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ops).Build()
	if why, err := makesRounds(t.Context(), alone); err != nil || why == "" {
		t.Errorf("nobody thinks, and yet a round comes: %q %v", why, err)
	}
	served := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ops, duty).Build()
	if why, err := makesRounds(t.Context(), served); err != nil || why != "" {
		t.Errorf("somebody is on duty: %q %v", why, err)
	}
	if d, err := OnDuty(t.Context(), served); err != nil || d == nil || d.Name != "anna" {
		t.Errorf("on duty: %v %v", d, err)
	}
	both := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ops, duty, config(ModelsStatus, ModelsStatusKey, ModelsView{Configured: true})).Build()
	if d, err := OnDuty(t.Context(), both); err != nil || d != nil {
		t.Errorf("the agents think for themselves, nobody depends on it: %v %v", d, err)
	}
}
