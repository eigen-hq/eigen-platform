package cell

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sync/singleflight"
)

// TestTogether: those who ask at the same moment share one answer, and one
// who goes away takes it from nobody (E-592).
func TestTogether(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g singleflight.Group
		var asked atomic.Int32
		ask := func(ctx context.Context) (int, error) {
			return Together(ctx, &g, "pods", func(ctx context.Context) (int, error) {
				asked.Add(1)
				select {
				case <-ctx.Done():
					return 0, ctx.Err()
				case <-time.After(time.Second):
					return 7, nil
				}
			})
		}
		leaving, leave := context.WithCancel(t.Context())
		first := make(chan error, 1)
		go func() { _, err := ask(leaving); first <- err }()
		synctest.Wait()
		second := make(chan int, 1)
		go func() {
			n, err := ask(t.Context())
			if err != nil {
				t.Error(err)
			}
			second <- n
		}()
		synctest.Wait()
		leave()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Errorf("the one who left: %v", err)
		}
		if n := <-second; n != 7 || asked.Load() != 1 {
			t.Errorf("the one who stayed: %d, asked %d times", n, asked.Load())
		}
		if n, err := ask(t.Context()); n != 7 || err != nil || asked.Load() != 2 {
			t.Errorf("a later one: %d, %v, asked %d times", n, err, asked.Load())
		}
	})
}
