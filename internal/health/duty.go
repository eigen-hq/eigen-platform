package health

import (
	"context"
	"fmt"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// DutyID is the finding that nobody does the agents' work any more: the
// assistant that came by for it stays away (E-893).
const DutyID = "duty"

// checkDuty warns when the AI assistant of an admin that does the agents'
// work stopped coming, and no model of the cell's own does it instead. A
// cell nobody ever came by for has nothing to miss: its AI page says so.
func checkDuty(ctx context.Context, rd client.Reader, now time.Time) []Result {
	r := Result{ID: DutyID, Layer: Platform, Component: "agents", Severity: OK}
	d, err := cell.OnDuty(ctx, rd)
	switch {
	case err != nil:
		r.Severity, r.Detail = Warn, err.Error()
	case d == nil:
		return nil
	case d.Missing(now):
		r.Severity, r.Detail = Warn, fmt.Sprintf("the assistant of %s last came by on %s", d.Name, d.Last.UTC().Format(cell.Stamp))
	default:
		r.Detail = "the assistant of " + d.Name + " comes by"
	}
	return []Result{r}
}
