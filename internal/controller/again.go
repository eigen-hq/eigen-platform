package controller

import (
	"context"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// passAgain is when a pass that failed is made again where the next is further
// away. The first one often comes before the operator knows its objects: one a
// day would then wait a day, and never come where the operator starts daily.
const passAgain = 5 * time.Minute

// again makes a pass now and every so often until ctx ends, and logs one that
// fails under what it does. The manager runs it on the leader.
func again(ctx context.Context, every time.Duration, what string, pass func(context.Context) error) error {
	rest := every
	return againAfter(ctx, func() time.Duration { return rest }, what, func(ctx context.Context) error {
		rest = min(every, passAgain) // for one that panics too
		err := pass(ctx)
		if err == nil {
			rest = every
		}
		return err
	})
}

// againAfter is again with a rest the pass itself decides on. A pass ends after
// passLimit: here and not in cell.Every, as the API's go on for hours where
// they copy an export or follow the tasks.
func againAfter(ctx context.Context, rest func() time.Duration, what string, pass func(context.Context) error) error {
	cell.Every(ctx, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, passLimit)
		defer cancel()
		return pass(ctx)
	}, rest, func(err error) { ctrl.Log.Error(err, what) })
	return nil
}
