package sensor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// An app that runs many programs at long paths must not make a post the
// API refuses: that post would come back on every flush and hold up the
// hits behind it.
func TestRelayPostsLongHitsWithinTheAPILimit(t *testing.T) {
	var got atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var hits []Hit // as internal/api/alerts.go reads it
		if err := json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(&hits); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		got.Add(int64(len(hits)))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	r := Relay{API: srv.URL, HTTP: srv.Client()}
	long := strings.Repeat("a", 4000)
	for i := range 500 {
		r.Found(Hit{Rule: RuleNewProgram, Container: "c", Program: fmt.Sprintf("/%d/%s", i, long), Parent: long, File: long})
	}
	var hits []Hit
	for _, h := range r.pending {
		hits = append(hits, *h)
	}
	if _, err := r.post(context.Background(), hits); err != nil {
		t.Fatal(err)
	}
	if got.Load() != 500 {
		t.Fatalf("the API got %d hits, want 500", got.Load())
	}
}

// When a later batch fails, only its hits come back for the next flush:
// the batches the API took must not be counted twice.
func TestRelayKeepsOnlyTheHitsTheAPIDidNotTake(t *testing.T) {
	var posts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if posts.Add(1) > 1 {
			http.Error(w, "restarting", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	r := Relay{API: srv.URL, HTTP: srv.Client(), Log: slog.New(slog.DiscardHandler)}
	for i := range 600 {
		r.Found(Hit{Rule: RuleNewProgram, Container: "c", Program: fmt.Sprintf("/p%d", i)})
	}
	r.flush(context.Background())
	if n := len(r.pending); n != 100 {
		t.Fatalf("%d hits wait for the next flush, want the 100 the API did not take", n)
	}
}
