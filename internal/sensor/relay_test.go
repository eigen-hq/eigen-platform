package sensor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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
	if err := r.post(context.Background(), hits); err != nil {
		t.Fatal(err)
	}
	if got.Load() != 500 {
		t.Fatalf("the API got %d hits, want 500", got.Load())
	}
}
