package cell

import (
	"context"
	"time"
)

// Every makes a pass now, and again after each rest the pass gives, until ctx
// ends. A pass that takes long is never followed by the next one at once.
func Every(ctx context.Context, pass func(context.Context) (rest time.Duration)) {
	for {
		rest := pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(rest):
		}
	}
}
