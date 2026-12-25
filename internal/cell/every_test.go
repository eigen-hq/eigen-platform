package cell

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// A pass that panics is a failed pass: it is told, and the next one comes.
func TestEvery(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var told []string
	n := 0
	Every(ctx, func(context.Context) error {
		switch n++; n {
		case 1:
			panic("a nil map")
		case 2:
			return errors.New("not yet")
		case 4:
			cancel()
			return ctx.Err() // the end is no failure
		}
		return nil
	}, func() time.Duration { return time.Millisecond }, func(err error) { told = append(told, fmt.Sprint(n, " ", err)) })
	if want := []string{"1 panic: a nil map [recovered]", "2 not yet"}; n != 4 || !slices.Equal(told, want) {
		t.Errorf("%d passes, told %q, want %q", n, told, want)
	}
}
