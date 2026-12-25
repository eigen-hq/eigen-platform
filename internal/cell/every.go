package cell

import (
	"context"
	"fmt"
	"time"

	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
)

// Every makes a pass now, and again after each rest, until ctx ends. A pass
// that takes long is never followed by the next one at once, and one that
// fails, also with a panic, is told to failed and followed like any other.
func Every(ctx context.Context, pass func(context.Context) error, rest func() time.Duration, failed func(error)) {
	for {
		if err := Try(ctx, pass); err != nil && ctx.Err() == nil {
			failed(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(rest()):
		}
	}
}

// Try runs f and makes a panic in it an error, with its stack in the log: one
// step gone wrong ends neither the process nor what else it does. The same as
// controller-runtime does for a reconciler (RecoverPanic).
func Try(ctx context.Context, f func(context.Context) error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			for _, tell := range utilruntime.PanicHandlers {
				tell(ctx, p)
			}
			err = fmt.Errorf("panic: %v [recovered]", p)
		}
	}()
	return f(ctx)
}
