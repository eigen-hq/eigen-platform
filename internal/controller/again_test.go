package controller

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A pass that waits for somebody who never answers is cut off, by the clock
// and for an object, and the next one comes: else it would be the last (E-1244).
func TestEveryPassEnds(t *testing.T) {
	mgr, err := ctrl.NewManager(restCfg, ManagerOptions(k8s.Scheme()))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		options controller.Options
		least   time.Duration
	}{
		"plain": {least: 3 * directTimeout},
		// As many hooks as an app may have, each as long as it may take.
		"hooks": {withHooks, 8 * 300 * time.Second},
	} {
		silent, err := ctrl.NewControllerManagedBy(mgr).Named("silent-" + name).For(&cellv1.Backup{}).WithOptions(c.options).
			Build(unanswered{})
		if err != nil {
			t.Fatal(err)
		}
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			_, err := silent.Reconcile(t.Context(), ctrl.Request{})
			if took := time.Since(start); err == nil || took < c.least || took > time.Hour {
				t.Errorf("%s: %v after %s, want it disconnected between %s and an hour", name, err, took, c.least)
			}
		})
	}
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		passes := 0
		_ = again(ctx, time.Minute, "waiting", func(ctx context.Context) error {
			if passes++; passes == 2 {
				cancel()
			}
			<-ctx.Done()
			return ctx.Err()
		})
		if passes != 2 {
			t.Errorf("%d passes, want the one after the silence", passes)
		}
	})
}

// The first pass of a day's work finds the operator still starting: what built
// images leave behind was then never cleaned up where it starts daily.
func TestAPassThatFailedComesAgainSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		start, at := time.Now(), []time.Duration{}
		_ = again(ctx, 24*time.Hour, "failing at first", func(context.Context) error {
			switch at = append(at, time.Since(start)); len(at) {
			case 1:
				return errors.New("Kind=Deploy is not cached")
			case 2:
				panic("not yet")
			case 4:
				cancel()
			}
			return nil
		})
		if want := []time.Duration{0, passAgain, 2 * passAgain, 2*passAgain + 24*time.Hour}; !slices.Equal(at, want) {
			t.Errorf("passes at %v, want %v", at, want)
		}
	})
}

// unanswered is a reconciler that asks somebody who never answers.
type unanswered struct{}

func (unanswered) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	<-ctx.Done()
	return ctrl.Result{}, ctx.Err()
}
