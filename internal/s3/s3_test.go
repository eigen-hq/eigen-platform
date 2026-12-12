package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// The signature of AWS's own examples (GET object with a range, and a
// listing with a query).
func TestSign(t *testing.T) {
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct{ url, header, want string }{
		{"https://examplebucket.s3.amazonaws.com/test.txt", "bytes=0-9", "f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"},
		{"https://examplebucket.s3.amazonaws.com/?max-keys=2&prefix=J", "", "34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"},
	} {
		req := httptest.NewRequest(http.MethodGet, c.url, nil)
		req.Header = http.Header{}
		if c.header != "" {
			req.Header.Set("Range", c.header)
		}
		Sign(req, nil, "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "us-east-1", at)
		if got := req.Header.Get("Authorization"); !strings.HasSuffix(got, "Signature="+c.want) {
			t.Errorf("%s: %s", c.url, got)
		}
	}
}

// TestLiveRclone runs the client against rclone's S3 server, which the
// backup gateway is: docker run -p 18082:8080 rclone/rclone:<as pinned>
// serve s3 /data --addr :8080 --auth-key cell-exports,s3cret, with
// S3_TEST_URL=http://localhost:18082.
func TestLiveRclone(t *testing.T) {
	url := os.Getenv("S3_TEST_URL")
	if url == "" {
		t.Skip("S3_TEST_URL is not set")
	}
	ctx := context.Background()
	c := &Client{URL: url, Region: "us-east-1", KeyID: "cell-exports", Secret: "s3cret", HTTP: http.DefaultClient, PartSize: 5 << 20}
	bucket := fmt.Sprintf("example.org-%d", time.Now().Unix())
	if err := c.MakeBucket(ctx, bucket); err != nil {
		t.Fatal(err)
	}
	if err := c.MakeBucket(ctx, bucket); err != nil {
		t.Errorf("a bucket that is there: %v", err)
	}
	big := bytes.Repeat([]byte("0123456789abcdef"), 12<<16) // 12 MiB: three parts
	if n, err := c.Put(ctx, bucket, "mail/ada/Inbox.mbox", bytes.NewReader(big)); err != nil || n != int64(len(big)) {
		t.Fatalf("multipart: %d %v", n, err)
	}
	if got, err := c.ReadAll(ctx, bucket, "mail/ada/Inbox.mbox", 20<<20); err != nil || !bytes.Equal(got, big) {
		t.Fatalf("read back: %d bytes, %v", len(got), err)
	}
	for i := range 1100 {
		if err := c.PutBytes(ctx, bucket, fmt.Sprintf("apps/notes/files/data/f %04d.txt", i), []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	all, err := c.List(ctx, bucket, "")
	if err != nil || len(all) != 1101 {
		t.Fatalf("listed %d: %v", len(all), err)
	}
	if names, err := c.Buckets(ctx); err != nil || !slices.Contains(names, bucket) {
		t.Errorf("buckets %v %v", names, err)
	}
	if _, err := c.ReadAll(ctx, bucket, "export.json", 10); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing object: %v", err)
	}
	for _, o := range all {
		if err := c.Delete(ctx, bucket, o.Key); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Delete(ctx, bucket, ""); err != nil {
		t.Errorf("the bucket: %v", err)
	}
	if names, _ := c.Buckets(ctx); slices.Contains(names, bucket) {
		t.Error("the bucket stayed")
	}
}
