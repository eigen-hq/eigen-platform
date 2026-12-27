package passon

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A server that answers before the proxy has seen the request's end: the
// answer still comes whole.
func TestWholeAnswers(t *testing.T) {
	begun, looked := make(chan struct{}), make(chan struct{})
	behind := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.CopyN(io.Discard, r.Body, r.ContentLength); err != nil {
			t.Error(err)
		}
		_, _ = io.WriteString(w, "first, ")
		_ = http.NewResponseController(w).Flush()
		<-looked
		select {
		case <-r.Context().Done(): // the proxy hung up
		case <-time.After(100 * time.Millisecond):
		}
		_, _ = io.WriteString(w, "second")
	}))
	t.Cleanup(behind.Close)
	to, err := url.Parse(behind.URL)
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = &lateEnd{ReadCloser: r.Body, left: r.ContentLength, begun: begun, looked: looked}
		Whole(httputil.NewSingleHostReverseProxy(to), w, r)
	}))
	t.Cleanup(front.Close)
	res, err := http.Post(front.URL, "text/plain", strings.NewReader("a question"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got := make([]byte, len("first, "))
	if _, err := io.ReadFull(res.Body, got); err != nil {
		t.Fatal(err)
	}
	close(begun)
	if rest, err := io.ReadAll(res.Body); err != nil || string(got)+string(rest) != "first, second" {
		t.Errorf("answered %q and then %q, %v", got, rest, err)
	}
}

// lateEnd is a body whose end is looked for only once the answer has begun.
type lateEnd struct {
	io.ReadCloser
	left          int64
	begun, looked chan struct{}
}

func (b *lateEnd) Read(p []byte) (int, error) {
	if b.left > 0 {
		n, _ := b.ReadCloser.Read(p[:min(int64(len(p)), b.left)])
		b.left -= int64(n)
		return n, nil
	}
	<-b.begun
	defer close(b.looked)
	return b.ReadCloser.Read(p)
}
