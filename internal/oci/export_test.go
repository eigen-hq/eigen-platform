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

// A pull token that runs out during a long export is taken anew: Docker
// Hub's last 5 minutes, less than a large image takes on a slow line.
func TestExportRenewsItsToken(t *testing.T) {
	cfg, layer := []byte(`{"os":"linux"}`), []byte("layer")
	image := fmt.Appendf(nil, `{"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q,"size":%d},"layers":[{"digest":%q,"size":%d}]}`,
		digest(cfg), len(cfg), digest(layer), len(layer))
	tokens := 0
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokens++
			_, _ = fmt.Fprintf(w, `{"token":"t%d"}`, tokens)
			return
		}
		// The first token runs out after the manifest and the config.
		want := "Bearer t1"
		if strings.HasSuffix(r.URL.Path, digest(layer)) {
			want = "Bearer t2"
		}
		if r.Header.Get("Authorization") != want {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="registry"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		answer := map[string][]byte{"manifests/1": image, "blobs/" + digest(cfg): cfg, "blobs/" + digest(layer): layer}[strings.TrimPrefix(r.URL.Path, "/v2/o/app/")]
		if answer == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(answer)
	}))
	defer srv.Close()
	res := &Resolver{Client: srv.Client()}
	if err := res.Export(context.Background(), strings.TrimPrefix(srv.URL, "https://")+"/o/app:1", "amd64", io.Discard, 1<<20); err != nil {
		t.Fatal(err)
	}
}
