package controller

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// slowChecks is from when on a pass over the cell says in the operator's log
// what took its time: every few of them and the cell counts as unchecked
// (health.StaleAfter), and afterwards nobody could tell why (E-1258).
const slowChecks = time.Minute

// timed is a reader that notes how long its answers took, by what was asked.
type timed struct {
	client.Reader
	mu   sync.Mutex
	took map[string]time.Duration
}

func (t *timed) Get(ctx context.Context, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
	defer t.note(fmt.Sprintf("%T", o), o.GetObjectKind().GroupVersionKind().Kind, time.Now())
	return t.Reader.Get(ctx, key, o, opts...)
}

func (t *timed) List(ctx context.Context, l client.ObjectList, opts ...client.ListOption) error {
	defer t.note(fmt.Sprintf("%T", l), l.GetObjectKind().GroupVersionKind().Kind, time.Now())
	return t.Reader.List(ctx, l, opts...)
}

func (t *timed) note(typ, kind string, began time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.took == nil {
		t.took = map[string]time.Duration{}
	}
	t.took[cmp.Or(kind, typ[strings.LastIndexByte(typ, '.')+1:])] += time.Since(began)
}

// slowest names the three kinds that took longest.
func (t *timed) slowest() string {
	kinds := slices.SortedFunc(maps.Keys(t.took), func(a, b string) int { return cmp.Compare(t.took[b], t.took[a]) })
	out := make([]string, 0, 3)
	for _, k := range kinds[:min(3, len(kinds))] {
		out = append(out, k+" "+t.took[k].Round(time.Second/10).String())
	}
	return strings.Join(out, ", ")
}

// tell logs a pass that took whole, checks of it for the checks, if that was
// long.
func (t *timed) tell(ctx context.Context, checks, whole time.Duration) {
	if whole >= slowChecks {
		ctrl.LoggerFrom(ctx).Info("checking the cell took long", "took", whole.Round(time.Second).String(), "checks", checks.Round(time.Second).String(), "slowest", t.slowest())
	}
}
