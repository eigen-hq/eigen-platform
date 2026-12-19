package api

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

// compress answers a GET in gzip where the client takes it (E-585): JSON,
// and the console's own files. Everything else leaves as it was written:
// streams and followed logs, downloads, and answers that hold a secret,
// which say Cache-Control: no-store. Compressing a secret next to text an
// outsider chose would tell them about it by the answer's length (BREACH).
// What is not a GET is never compressed: those answers hand out new
// passwords and keys.
func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Range") != "" || !accepts(r, "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		z := &gzipWriter{ResponseWriter: w}
		// A handler that panics breaks its answer off: it gets no clean end.
		next.ServeHTTP(z, r)
		z.end()
	})
}

// accepts tells whether who asks reads answers in the encoding.
func accepts(r *http.Request, encoding string) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, q, _ := strings.Cut(part, ";")
		if strings.TrimSpace(name) == encoding {
			return strings.ReplaceAll(q, " ", "") != "q=0"
		}
	}
	return false
}

// worthGzip are the types worth it; the console's images and fonts are
// compressed already.
var worthGzip = map[string]bool{"application/json": true, "application/manifest+json": true,
	"text/html": true, "text/css": true, "text/javascript": true, "image/svg+xml": true}

// small is an answer that fits one packet either way.
const small = 1400

// gzipWriters are reused: each holds about a megabyte.
var gzipWriters = sync.Pool{New: func() any {
	gz, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return gz
}}

// gzipWriter decides at the first piece of the body, so a stream, which
// sends its headers alone, and a small answer stay as they are.
type gzipWriter struct {
	http.ResponseWriter
	status int
	begun  bool
	gz     *gzip.Writer
}

func (z *gzipWriter) WriteHeader(status int) {
	if z.status == 0 {
		z.status = status
	}
}

func (z *gzipWriter) begin(first int) {
	if z.begun {
		return
	}
	z.begun = true
	h := z.Header()
	kind, _, _ := strings.Cut(h.Get("Content-Type"), ";")
	if worthGzip[kind] && h.Get("Content-Encoding") == "" {
		h.Add("Vary", "Accept-Encoding")
		if first > small && (z.status == 0 || z.status == http.StatusOK) && h.Get("Content-Disposition") == "" && !strings.Contains(h.Get("Cache-Control"), "no-store") {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			h.Del("Accept-Ranges")
			z.gz = gzipWriters.Get().(*gzip.Writer)
			z.gz.Reset(z.ResponseWriter)
		}
	}
	if z.status != 0 {
		z.ResponseWriter.WriteHeader(z.status)
	}
}

func (z *gzipWriter) Write(p []byte) (int, error) {
	z.begin(len(p))
	if z.gz != nil {
		return z.gz.Write(p)
	}
	return z.ResponseWriter.Write(p)
}

func (z *gzipWriter) Flush() { _ = z.FlushError() }

// FlushError tells a stream that its client is gone.
func (z *gzipWriter) FlushError() error {
	z.begin(0)
	if z.gz != nil {
		if err := z.gz.Flush(); err != nil {
			return err
		}
	}
	return http.NewResponseController(z.ResponseWriter).Flush()
}

// Unwrap lets a handler reach the connection (http.ResponseController).
func (z *gzipWriter) Unwrap() http.ResponseWriter { return z.ResponseWriter }

func (z *gzipWriter) end() {
	z.begin(0)
	if z.gz != nil {
		_ = z.gz.Close() // fails only when the client is gone
		gzipWriters.Put(z.gz)
	}
}
