package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// DutyConfig is the ConfigMap that says whose own assistant comes by to do
// the agents' work (E-893), DutyKey its entry.
const (
	DutyConfig = "cell-duty"
	DutyKey    = "duty.json"
)

// Duty is who sends their own AI assistant to do the work of the cell's
// agents, on the AI subscription they have (E-893), and when it came.
type Duty struct {
	// ID and Name are the admin whose assistant it is.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Since is its first visit, Last its latest, Before the one before that.
	Since  time.Time `json:"since"`
	Last   time.Time `json:"last"`
	Before time.Time `json:"before,omitzero"`
	// Done counts the work it ended.
	Done int `json:"done"`
}

// ReadDuty is the cell's duty, nil when nobody's assistant ever came.
func ReadDuty(ctx context.Context, c client.Reader) (*Duty, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: DutyConfig}, &cm); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	raw := cm.Data[DutyKey]
	if raw == "" {
		return nil, nil
	}
	var d Duty
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, fmt.Errorf("ConfigMap %s: %w", DutyConfig, err)
	}
	return &d, nil
}

// WhoThinks tells who does the thinking for the cell's agents: a model of
// their own, or else the assistant that comes by for their work (nil when
// nobody's does).
func WhoThinks(ctx context.Context, c client.Reader) (model bool, duty *Duty, err error) {
	m, err := toldModels(ctx, c)
	if err != nil || m.Configured || m.Pending {
		return err == nil, nil, err
	}
	duty, err = ReadDuty(ctx, c)
	return false, duty, err
}

// OnDuty is the duty the cell's agents depend on now: nil when they think
// for themselves, or nobody comes.
func OnDuty(ctx context.Context, c client.Reader) (*Duty, error) {
	_, d, err := WhoThinks(ctx, c)
	return d, err
}

// toldModels is what the operator tells about the providers, empty before
// it told anything.
func toldModels(ctx context.Context, c client.Reader) (ModelsView, error) {
	var v ModelsView
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: ModelsStatus}, &cm); err != nil {
		return v, client.IgnoreNotFound(err)
	}
	if raw := cm.Data[ModelsStatusKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return v, fmt.Errorf("ConfigMap %s: %w", ModelsStatus, err)
		}
	}
	return v, nil
}

// Rhythm is how often it comes, from its last two visits: at least an hour,
// at most a week, and a day while there was only one.
func (d Duty) Rhythm() time.Duration {
	if d.Before.IsZero() {
		return 24 * time.Hour
	}
	return min(max(d.Last.Sub(d.Before), time.Hour), 7*24*time.Hour)
}

// Missing tells that it did not come when it should have. A weekend of a plan
// for workdays is no alarm.
func (d Duty) Missing(now time.Time) bool {
	return now.Sub(d.Last) > max(2*d.Rhythm(), 72*time.Hour)
}
