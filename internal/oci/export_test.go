package oci

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Export writes an image as docker save does, for the machine's own
// processor, and refuses one over the size limit or with a forged layer.
func TestExport(t *testing.T) {
	cfg, layer, forged := []byte(`{"os":"linux"}`), []byte("layer"), []byte("other")
	image := func(size int) []byte {
		return fmt.Appendf(nil, `{"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q,"size":%d},"layers":[{"digest":%q,"size":%d}]}`,
			digest(cfg), len(cfg), digest(layer), size)
	}
	ok, huge := image(len(layer)), image(1<<40)
	index := fmt.Appendf(nil, `{"mediaType":%q,"manifests":[
		{"digest":%q,"platform":{"os":"linux","architecture":"arm64"}},
		{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, mediaIndex, digest(huge), digest(ok))
	serve := layer
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := map[string][]byte{"manifests/1": index, "manifests/" + digest(ok): ok, "manifests/" + digest(huge): huge,
			"blobs/" + digest(cfg): cfg, "blobs/" + digest(layer): serve}[strings.TrimPrefix(r.URL.Path, "/v2/o/app/")]
		if answer == nil {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/v2/o/app/manifests/1" {
			w.Header().Set("Content-Type", mediaIndex)
		}
		_, _ = w.Write(answer)
	}))
	defer srv.Close()
	res := &Resolver{Client: srv.Client()}
	ref := strings.TrimPrefix(srv.URL, "https://") + "/o/app:1"
	var b bytes.Buffer
	if err := res.Export(context.Background(), ref, "amd64", &b, 1<<20); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for tr := tar.NewReader(&b); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		c, _ := io.ReadAll(tr)
		files[h.Name] = string(c)
	}
	name := strings.TrimPrefix(digest(layer), "sha256:") + ".tar.gz"
	if files[name] != "layer" || !strings.Contains(files["manifest.json"], name) {
		t.Errorf("files %v", files)
	}
	if err := res.Export(context.Background(), ref, "arm64", io.Discard, 1<<20); !errors.Is(err, ErrPermanent) {
		t.Errorf("a giant image: %v", err)
	}
	serve = forged
	if err := res.Export(context.Background(), ref, "amd64", io.Discard, 1<<20); !errors.Is(err, ErrPermanent) {
		t.Errorf("a forged layer: %v", err)
	}
}
