package controller

import (
	"context"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// again makes a pass now and every so often until ctx ends, and logs one that
// fails under what it does. The manager runs it on the leader.
func again(ctx context.Context, every time.Duration, what string, pass func(context.Context) error) error {
	cell.Every(ctx, pass, func() time.Duration { return every }, func(err error) { ctrl.Log.Error(err, what) })
	return nil
}
