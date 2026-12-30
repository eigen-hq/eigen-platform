// Package s3 is the few S3 calls the platform makes itself, signed with
// AWS Signature Version 4: object storage of any provider (E-434), the
// cell's own (Garage) and the backup gateway (E-507).
package s3

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound: no such object or bucket.
var ErrNotFound = errors.New("not found")

// Client reaches one S3 endpoint with one key, path style.
type Client struct {
	// URL is the endpoint, such as http://backup-gateway.cell-system.svc:8080.
	URL           string
	Region        string
	KeyID, Secret string
	HTTP          *http.Client
	// PartSize is the size of an upload's parts (default 16 MiB); an
	// object below it is put in one request.
	PartSize int
}

// Object is one entry of a listing.
type Object struct {
	Key     string    `xml:"Key"`
	Size    int64     `xml:"Size"`
	Changed time.Time `xml:"LastModified"`
}

// Buckets lists the buckets the key sees.
func (c *Client) Buckets(ctx context.Context) ([]string, error) {
	var out struct {
		Names []string `xml:"Buckets>Bucket>Name"`
	}
	err := c.call(ctx, http.MethodGet, "", "", nil, nil, &out)
	return out.Names, err
}

// List lists every object of bucket under prefix.
func (c *Client) List(ctx context.Context, bucket, prefix string) ([]Object, error) {
	var all []Object
	if err := c.Each(ctx, bucket, prefix, func(o Object) error { all = append(all, o); return nil }); err != nil {
		return nil, err
	}
	return all, nil
}

// Each calls fn for every object of bucket under prefix, a page at a time
// as the listing comes, and stops at fn's first error.
func (c *Client) Each(ctx context.Context, bucket, prefix string, fn func(Object) error) error {
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		var page struct {
			Contents  []Object `xml:"Contents"`
			Truncated bool     `xml:"IsTruncated"`
			Next      string   `xml:"NextContinuationToken"`
		}
		if err := c.call(ctx, http.MethodGet, bucket, "", q, nil, &page); err != nil {
			return err
		}
		for _, o := range page.Contents {
			if err := fn(o); err != nil {
				return err
			}
		}
		if !page.Truncated || page.Next == "" {
			return nil
		}
		token = page.Next
	}
}

// Get opens an object; the caller closes it.
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error) {
	resp, err := c.do(ctx, http.MethodGet, bucket, key, nil, nil, nil)
	if err != nil {
		return nil, 0, err
	}
	return resp.Body, resp.ContentLength, nil
}

// ReadAll reads a small object whole, at most limit bytes.
func (c *Client) ReadAll(ctx context.Context, bucket, key string, limit int64) ([]byte, error) {
	body, _, err := c.Get(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err == nil && int64(len(b)) > limit {
		return nil, fmt.Errorf("%s/%s is larger than %d bytes", bucket, key, limit)
	}
	return b, err
}

// Put writes r as an object and returns its size: in one request below the
// part size, else as a multipart upload, each part signed with its hash.
func (c *Client) Put(ctx context.Context, bucket, key string, r io.Reader) (int64, error) {
	size := c.PartSize
	if size <= 0 {
		size = 16 << 20
	}
	buf := make([]byte, size)
	n, err := io.ReadFull(r, buf)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return int64(n), c.call(ctx, http.MethodPut, bucket, key, nil, buf[:n], nil)
	}
	if err != nil {
		return 0, err
	}
	var start struct {
		UploadID string `xml:"UploadId"`
	}
	if err := c.call(ctx, http.MethodPost, bucket, key, url.Values{"uploads": {""}}, nil, &start); err != nil {
		return 0, err
	}
	type part struct {
		Number int    `xml:"PartNumber"`
		ETag   string `xml:"ETag"`
	}
	var parts []part
	total := int64(0)
	abort := func(err error) (int64, error) {
		_ = c.call(context.WithoutCancel(ctx), http.MethodDelete, bucket, key, url.Values{"uploadId": {start.UploadID}}, nil, nil)
		return 0, err
	}
	for {
		q := url.Values{"partNumber": {strconv.Itoa(len(parts) + 1)}, "uploadId": {start.UploadID}}
		resp, err := c.do(ctx, http.MethodPut, bucket, key, q, nil, buf[:n])
		if err != nil {
			return abort(err)
		}
		_ = resp.Body.Close()
		parts = append(parts, part{len(parts) + 1, resp.Header.Get("ETag")})
		total += int64(n)
		n, err = io.ReadFull(r, buf)
		if err == io.EOF {
			break
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			return abort(err)
		}
	}
	body, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Parts   []part   `xml:"Part"`
	}{Parts: parts})
	if err != nil {
		return abort(err)
	}
	if err := c.call(ctx, http.MethodPost, bucket, key, url.Values{"uploadId": {start.UploadID}}, body, nil); err != nil {
		return abort(err)
	}
	return total, nil
}

// PutBytes writes a small object.
func (c *Client) PutBytes(ctx context.Context, bucket, key string, b []byte) error {
	_, err := c.Put(ctx, bucket, key, bytes.NewReader(b))
	return err
}

// Delete removes an object; one that is gone is done.
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	err := c.call(ctx, http.MethodDelete, bucket, key, nil, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// MakeBucket makes a bucket; one that is there is fine.
func (c *Client) MakeBucket(ctx context.Context, bucket string) error {
	err := c.call(ctx, http.MethodPut, bucket, "", nil, nil, nil)
	if err != nil && strings.Contains(err.Error(), "BucketAlreadyOwnedByYou") || strings.Contains(fmt.Sprint(err), "BucketAlreadyExists") {
		return nil
	}
	return err
}

// call sends one request and decodes an XML answer into out.
func (c *Client) call(ctx context.Context, method, bucket, key string, q url.Values, body []byte, out any) error {
	resp, err := c.do(ctx, method, bucket, key, q, nil, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	return xml.Unmarshal(raw, out)
}

// waits are how long a request waits before its next try: every S3 server
// answers 500 or 503 now and then and expects to be asked again.
var waits = []time.Duration{500 * time.Millisecond, 2 * time.Second, 5 * time.Second}

// do sends one signed request, again when the server had a moment of
// trouble; an answer of 300 or more is an error with what the server said.
func (c *Client) do(ctx context.Context, method, bucket, key string, q url.Values, h http.Header, body []byte) (*http.Response, error) {
	for _, wait := range waits {
		resp, trouble, err := c.once(ctx, method, bucket, key, q, h, body)
		if !trouble {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(wait):
		}
	}
	resp, _, err := c.once(ctx, method, bucket, key, q, h, body)
	return resp, err
}

// once sends a request one time; trouble says that the server failed, not
// the request.
func (c *Client) once(ctx context.Context, method, bucket, key string, q url.Values, h http.Header, body []byte) (*http.Response, bool, error) {
	path := "/"
	if bucket != "" {
		path += bucket
		if key != "" {
			path += "/" + key
		}
	}
	u := strings.TrimRight(c.URL, "/") + Escape(path)
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	if body == nil {
		req.Body, req.ContentLength = http.NoBody, 0
	}
	maps.Copy(req.Header, h)
	Sign(req, body, c.KeyID, c.Secret, c.Region, time.Now())
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("object storage: %w", err)
	}
	if resp.StatusCode < 300 {
		return resp, false, nil
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var e struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	_ = xml.Unmarshal(raw, &e)
	what := strings.TrimPrefix(path, "/")
	if resp.StatusCode == http.StatusNotFound || e.Code == "NoSuchKey" || e.Code == "NoSuchBucket" {
		return nil, false, fmt.Errorf("object storage: %s: %w", what, ErrNotFound)
	}
	msg := strings.TrimSpace(e.Code + " " + e.Message)
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
	}
	return nil, resp.StatusCode >= 500, fmt.Errorf("object storage: %s %s: %s: %s", method, what, resp.Status, msg)
}

// Escape encodes a path as Signature Version 4 wants: every byte but the
// unreserved ones and the slash.
func Escape(p string) string {
	var b strings.Builder
	for i := range len(p) {
		ch := p[i]
		if 'A' <= ch && ch <= 'Z' || 'a' <= ch && ch <= 'z' || '0' <= ch && ch <= '9' || strings.IndexByte("-_.~/", ch) >= 0 {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

// Sign adds the date, the payload hash and the Authorization header of
// Signature Version 4, signing the host and every header set so far.
func Sign(req *http.Request, body []byte, keyID, secret, region string, now time.Time) {
	now = now.UTC()
	date, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	payload := sha256.Sum256(body)
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", hex.EncodeToString(payload[:]))
	headers := map[string]string{"host": req.URL.Host}
	for k, v := range req.Header {
		headers[strings.ToLower(k)] = strings.TrimSpace(strings.Join(v, ","))
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canon strings.Builder
	for _, k := range names {
		canon.WriteString(k + ":" + headers[k] + "\n")
	}
	signed := strings.Join(names, ";")
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	// url.Values.Encode sorts by key and escapes all but unreserved
	// characters, as the canonical query wants; S3 wants %20, not +.
	query := strings.ReplaceAll(req.URL.Query().Encode(), "+", "%20")
	req.URL.RawQuery = query
	request := strings.Join([]string{req.Method, path, query, canon.String(), signed, hex.EncodeToString(payload[:])}, "\n")
	scope := date + "/" + region + "/s3/aws4_request"
	hashed := sha256.Sum256([]byte(request))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(hashed[:])
	key := []byte("AWS4" + secret)
	for _, part := range []string{date, region, "s3", "aws4_request"} {
		key = hmacSHA256(key, part)
	}
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%x",
		keyID, scope, signed, hmacSHA256(key, toSign)))
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// Idle is an HTTP client whose connections fail once nothing moved on
// them for d (E-520): a request that makes progress takes as long as it
// needs, one that hangs ends with os.ErrDeadlineExceeded.
func Idle(d time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &idleConn{Conn: c, d: d}, nil
	}
	return &http.Client{Transport: tr}
}

// idleConn moves its deadline on with every read and write.
type idleConn struct {
	net.Conn
	d time.Duration
}

func (c *idleConn) Read(b []byte) (int, error) {
	if err := c.SetDeadline(time.Now().Add(c.d)); err != nil {
		return 0, err
	}
	return c.Conn.Read(b)
}

func (c *idleConn) Write(b []byte) (int, error) {
	if err := c.SetDeadline(time.Now().Add(c.d)); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}
