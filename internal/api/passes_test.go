package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// noUpkeep is a platform database with nothing to clean up.
type noUpkeep struct{}

func (noUpkeep) RelinkContext(context.Context) error     { return nil }
func (noUpkeep) PruneAttachments(context.Context) error  { return nil }
func (noUpkeep) PruneQuarantine(context.Context) error   { return nil }
func (noUpkeep) EndCutOff(context.Context) error         { return nil }
func (noUpkeep) Forget(context.Context, time.Time) error { return nil }

// How often a minute the passes may ask the cluster and the stores of logs and
// metrics while nothing happens in the cell. Both only fall, but for what looks
// at something new: the entrance, twice a minute (E-1258).
const (
	quietReads   = 50
	quietQueries = 4
)

// Every pass goes over a cell in which nothing happens without an error, and
// asks little: what it asks, it asks all day.
func TestPassesOverAQuietCell(t *testing.T) {
	var mu sync.Mutex // a pass may ask for several things at once
	var reads, queries float64
	kinds := map[string]int{}
	count := func(ctx context.Context, o runtime.Object) {
		if _, list := o.(client.ObjectList); list && fromMemory(ctx, o) {
			return // costs the cluster nothing
		}
		_, kind, _ := strings.Cut(fmt.Sprintf("%T", o), ".")
		mu.Lock()
		defer mu.Unlock()
		reads++
		kinds[kind]++
	}
	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.test"}}
	h := newHarnessWith(t, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			count(ctx, o)
			return c.Get(ctx, key, o, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			count(ctx, l)
			return c.List(ctx, l, opts...)
		},
	}, config, installed("notes", "oidc"), installed("wiki", "oidc"), installed("files", "oidc"))
	stores := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries++
		mu.Unlock()
		if strings.Contains(r.URL.Path, "stats_query") {
			_, _ = io.WriteString(w, `{"status":"success","data":{"result":[]}}`)
		}
	}))
	defer stores.Close()
	mem := &store.Memory{}
	s := h.server
	s.Logs, s.Metrics, s.ModelsMetrics, s.Domain, s.Now = stores.URL, stores.URL, stores.URL, "cell.test", nil
	s.Transcripts, s.Notes, s.Usage, s.Actions, s.ContextIndex, s.Attachments, s.Finds, s.Lookups, s.Traffic = mem, mem, mem, mem, mem, mem, mem, mem, mem
	var allReads, allQueries float64
	for _, p := range s.passes(noUpkeep{}) {
		if p.what == s.pushes().what {
			continue // it watches until the watch ends
		}
		// The first finds what it needs to know, the second is one of many.
		for round := range 2 {
			reads, queries = 0, 0
			clear(kinds)
			if err := p.run(p.in(t.Context())); err != nil {
				t.Errorf("%s, round %d: %v", p.what, round, err)
			}
		}
		times := float64(time.Minute) / float64(p.every)
		allReads, allQueries = allReads+reads*times, allQueries+queries*times
		if reads+queries > 0 {
			t.Logf("%5.1f reads %5.1f queries a minute: %s %v", reads*times, queries*times, p.what, kinds)
		}
	}
	t.Logf("%5.1f reads %5.1f queries a minute in all", allReads, allQueries)
	if allReads > quietReads || allQueries > quietQueries {
		t.Errorf("while nothing happens, the passes read the cluster %.0f times a minute (at most %d) and ask the stores %.0f times (at most %d)", allReads, quietReads, allQueries, quietQueries)
	}
}
