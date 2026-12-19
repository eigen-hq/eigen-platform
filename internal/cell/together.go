package cell

import (
	"context"
	"time"

	"golang.org/x/sync/singleflight"
)

// Together runs f once for everyone who asks for key at the same moment:
// the parts of one page do. Each waits only as long as their own request
// lives, and the others still get the answer when the first one goes away.
// They share the value, so nobody may change it.
func Together[T any](ctx context.Context, g *singleflight.Group, key string, f func(context.Context) (T, error)) (T, error) {
	ch := g.DoChan(key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		return f(ctx)
	})
	var none T
	select {
	case <-ctx.Done():
		return none, ctx.Err()
	case r := <-ch:
		if r.Err != nil {
			return none, r.Err
		}
		return r.Val.(T), nil
	}
}
