package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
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

// A connection that moves goes on as long as it moves; one where nothing
// moves fails after the idle time (E-520).
func TestIdle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hang" {
			<-r.Context().Done()
			return
		}
		for range 10 {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer srv.Close()
	c := Idle(200 * time.Millisecond)
	resp, err := c.Get(srv.URL + "/slow")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || len(b) != 10 {
		t.Errorf("a slow answer that moves: %q %v", b, err)
	}
	start := time.Now()
	if _, err := c.Get(srv.URL + "/hang"); !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Errorf("a request that hangs: %v after %v", err, time.Since(start))
	}
}

// A server that fails for a moment is asked again; what it refuses is not.
func TestAsksAgain(t *testing.T) {
	was := waits
	waits = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { waits = was }()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/b/refused":
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/b/down" || asked < 3:
			w.WriteHeader(http.StatusInternalServerError)
		case string(b) != "hello":
			t.Errorf("the last try brought %q", b)
		}
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, KeyID: "k", Secret: "s"}
	for _, tc := range []struct {
		key  string
		asks int
		ok   bool
	}{{"moment", 3, true}, {"refused", 1, false}, {"down", 3, false}} {
		asked = 0
		if err := c.PutBytes(context.Background(), "b", tc.key, []byte("hello")); (err == nil) != tc.ok || asked != tc.asks {
			t.Errorf("%s: %v after %d requests", tc.key, err, asked)
		}
	}
}

// A rule of the bucket counts when it takes away what lies under the folder,
// and the soonest of them (E-1064).
func TestTakes(t *testing.T) {
	rule := func(inner string) string { return "<Rule><Status>Enabled</Status>" + inner + "</Rule>" }
	for _, c := range []struct{ name, rules, want string }{
		{"none", "", ""},
		{"all of them", rule("<Filter/><Expiration><Days>30</Days></Expiration>"), "deletes every file 30 days after it was written"},
		{"the older form", rule("<Prefix></Prefix><Expiration><Days>1</Days></Expiration>"), "deletes every file a day after it was written"},
		{"the folder it lies in", rule("<Filter><Prefix>acme</Prefix></Filter><Expiration><Date>2027-03-01T00:00:00Z</Date></Expiration>"), "deletes every file on 2027-03-01"},
		{"a folder in it, with more", rule("<Filter><And><Prefix>acme.example/wiki/</Prefix><ObjectSizeGreaterThan>1</ObjectSizeGreaterThan></And></Filter><Expiration><Days>9</Days></Expiration>"), "deletes every file 9 days after it was written"},
		{"another folder", rule("<Filter><Prefix>logs/</Prefix></Filter><Expiration><Days>30</Days></Expiration>"), ""},
		{"switched off", strings.Replace(rule("<Filter/><Expiration><Days>30</Days></Expiration>"), "Enabled", "Disabled", 1), ""},
		{"only what has a tag", rule("<Filter><Tag><Key>a</Key><Value>b</Value></Tag></Filter><Expiration><Days>30</Days></Expiration>"), ""},
		{"only what was deleted or never finished", rule("<Filter/><Expiration><ExpiredObjectDeleteMarker>true</ExpiredObjectDeleteMarker></Expiration><NoncurrentVersionExpiration><NoncurrentDays>7</NoncurrentDays></NoncurrentVersionExpiration><AbortIncompleteMultipartUpload><DaysAfterInitiation>7</DaysAfterInitiation></AbortIncompleteMultipartUpload>"), ""},
		{"a slow archive, a quick one", rule("<Filter/><Transition><Days>30</Days><StorageClass>STANDARD_IA</StorageClass></Transition><Transition><Days>90</Days><StorageClass>GLACIER</StorageClass></Transition>"), "moves every file to a slow archive 90 days after it was written"},
		{"the soonest that deletes", rule("<Filter/><Transition><Days>9</Days><StorageClass>DEEP_ARCHIVE</StorageClass></Transition>") + rule("<Filter/><Expiration><Days>90</Days></Expiration>") + rule("<Filter/><Expiration><Days>60</Days></Expiration>"), "deletes every file 60 days after it was written"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, asked := r.URL.Query()["lifecycle"]; r.URL.Path != "/bkt" || !asked {
				t.Errorf("asked for %s", r.URL)
			}
			if c.rules == "" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, "<Error><Code>NoSuchLifecycleConfiguration</Code></Error>")
				return
			}
			_, _ = io.WriteString(w, `<LifecycleConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">`+c.rules+"</LifecycleConfiguration>")
		}))
		r, err := (&Client{URL: srv.URL}).Takes(context.Background(), "bkt", "acme.example/")
		srv.Close()
		got := ""
		if r != nil {
			got = r.String()
		}
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		}
	}
	refuses := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer refuses.Close()
	if r, err := (&Client{URL: refuses.URL}).Takes(context.Background(), "bkt", ""); r != nil || err == nil {
		t.Errorf("a key that may not read them: %v %v", r, err)
	}
}
