package api

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestCompress: JSON leaves in gzip where the client takes it; a secret, a
// download, a stream and what is not a GET never do, and a stream's events
// arrive one by one (E-585).
func TestCompress(t *testing.T) {
	long := strings.Repeat("the cell's changes ", 1000)
	next := make(chan struct{})
	mux := http.NewServeMux()
	answer := func(headers ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			for i := 0; i < len(headers); i += 2 {
				w.Header().Set(headers[i], headers[i+1])
			}
			writeJSON(w, http.StatusOK, long)
		}
	}
	mux.HandleFunc("/json", answer())
	mux.HandleFunc("/secret", answer("Cache-Control", "no-store"))
	mux.HandleFunc("/download", answer("Content-Disposition", "attachment"))
	mux.HandleFunc("/small", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, "ok") })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/stream", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for i := range 2 {
			_, _ = fmt.Fprintf(w, "data: %d %s\n\n", i, long)
			w.(http.Flusher).Flush()
			<-next
		}
	})
	srv := httptest.NewServer(compress(mux))
	defer srv.Close()
	call := func(method, path, accept string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", accept) // set by hand, so the client leaves the answer as it came
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = res.Body.Close() })
		return res
	}
	for _, c := range []struct {
		method, path, accept string
		gzip                 bool
	}{
		{"GET", "/json", "br, gzip;q=0.8", true},
		{"GET", "/json", "identity", false},
		{"GET", "/json", "gzip;q=0", false},
		{"POST", "/json", "gzip", false},
		{"GET", "/secret", "gzip", false},
		{"GET", "/download", "gzip", false},
	} {
		res := call(c.method, c.path, c.accept)
		var body io.Reader = res.Body
		if got := res.Header.Get("Content-Encoding") == "gzip"; got != c.gzip {
			t.Errorf("%s %s (%s): in gzip %v", c.method, c.path, c.accept, got)
		} else if got {
			gz, err := gzip.NewReader(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			body = gz
			if v := res.Header.Values("Vary"); !slices.Contains(v, "Accept-Encoding") || !slices.Contains(v, "Accept-Language") {
				t.Errorf("%s: Vary %q", c.path, v)
			}
		}
		var got string
		if err := json.NewDecoder(body).Decode(&got); err != nil || got != long {
			t.Errorf("%s %s (%s): %d characters, %v", c.method, c.path, c.accept, len(got), err)
		}
	}
	// Who has the answer hears so, until it is another one (E-1230).
	again := func(path, known string) *http.Response {
		t.Helper()
		req, err := http.NewRequest("GET", srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set("If-None-Match", known)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = res.Body.Close() })
		return res
	}
	tag := call("GET", "/json", "gzip").Header.Get("ETag")
	if res := again("/json", tag); tag == "" || res.StatusCode != http.StatusNotModified || res.ContentLength > 0 || res.Header.Get("Content-Encoding") != "" {
		t.Errorf("asked again with %q: %v %v", tag, res.Status, res.Header)
	}
	if res := again("/json", `W/"another"`); res.StatusCode != http.StatusOK || res.Header.Get("ETag") != tag {
		t.Errorf("asked again with another one: %v %v", res.Status, res.Header)
	}
	for _, path := range []string{"/secret", "/download", "/small"} {
		if res := again(path, tag); res.StatusCode != http.StatusOK || res.Header.Get("ETag") != "" {
			t.Errorf("%s: %v %v", path, res.Status, res.Header)
		}
	}
	if res := call("GET", "/small", "gzip"); res.Header.Get("Content-Encoding") != "" || res.StatusCode != 200 {
		t.Errorf("small: %v %v", res.Status, res.Header)
	}
	if res := call("GET", "/gone", "gzip"); res.StatusCode != http.StatusNoContent {
		t.Errorf("no content: %v", res.Status)
	}
	res := call("GET", "/stream", "gzip")
	if res.Header.Get("Content-Encoding") != "" {
		t.Error("the stream is compressed")
	}
	first := make([]byte, len("data: 0 "))
	done := make(chan error, 1)
	go func() { _, err := io.ReadFull(res.Body, first); done <- err }()
	select {
	case err := <-done:
		if err != nil || string(first) != "data: 0 " {
			t.Errorf("the first event: %q, %v", first, err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the first event waits for the second")
	}
	close(next)
}
