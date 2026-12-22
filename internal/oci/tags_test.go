package oci

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// The tags of a repository come page by page, and never from another
// repository than the one asked for.
func TestTags(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path != "/v2/o/app/tags/list":
			http.NotFound(w, r)
		case r.URL.Query().Get("last") == "":
			w.Header().Set("Link", `<https://elsewhere.example/v2/o/other/tags/list?last=1.1&n=1000>; rel="next"`)
			_, _ = w.Write([]byte(`{"name":"o/app","tags":["1.0","1.1"]}`))
		default:
			_, _ = w.Write([]byte(`{"name":"o/app","tags":["1.2"]}`))
		}
	}))
	defer srv.Close()
	r := &Resolver{Client: srv.Client()}
	got, err := r.Tags(context.Background(), strings.TrimPrefix(srv.URL, "https://")+"/o/app")
	if err != nil || !slices.Equal(got, []string{"1.0", "1.1", "1.2"}) {
		t.Errorf("tags %v, %v", got, err)
	}
	if _, err := r.Tags(context.Background(), strings.TrimPrefix(srv.URL, "https://")+"/o/gone"); err == nil {
		t.Error("a repository that is not there has tags")
	}
	for link, want := range map[string]string{
		``: "", `</v2/o/app/tags/list?last=b&n=2>; rel=next`: "tags/list?last=b&n=2",
		`</v2/o/app/tags/list?last=b>; rel="prev"`: "", `</v2/o/app/tags/list>; rel="next"`: "",
	} {
		if got := nextPage(link); got != want {
			t.Errorf("nextPage(%q) = %q, want %q", link, got, want)
		}
	}
}
